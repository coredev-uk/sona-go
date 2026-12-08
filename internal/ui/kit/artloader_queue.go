package kit

import (
	"context"
	"slices"

	"github.com/egoist/mygo/ui"
)

// artRank is what a cover is wanted for, which decides the order the workers
// take them in: the smallest first.
type artRank uint8

const (
	// rankView: on screen, as the last frame laid it out.
	rankView artRank = iota
	// rankBuilt: built into the view but not known to be on screen: the
	// page below the fold, the rows a long list builds beyond its window, a
	// first frame the layout has not placed yet.
	rankBuilt
	// rankAhead: asked for before the view needs it (PrefetchArtwork). It
	// never starts while a cover on screen is being worked on.
	rankAhead
	// rankStale: nothing holds it any more. It is called off by the next
	// sweep unless something holds it again first, and like rankAhead it
	// waits for the covers on screen.
	rankStale
)

// artWindow is what the loader knows of one window: the device pixels per DIP
// its paints told. Windows keep a scale of their own because the mini player
// may sit on a screen of another density than the main window.
type artWindow struct {
	scale pixelScale
}

// view is the state of the window being made or run, nil for no window. The
// loader keeps it as long as it lives: windows are few.
func (l *ArtLoader) view() *artWindow {
	c := ui.Current()
	v := l.windows[c]
	if v == nil {
		if l.windows == nil {
			l.windows = map[*ui.Context]*artWindow{}
		}
		v = &artWindow{}
		l.windows[c] = v
	}
	return v
}

// hold is an element's claim on a cover: the loader keeps working on a cover
// that something holds, and never trims it. c is the window of the element (nil
// for none): its clock times the cover's retries and the sweep. Pair it with
// release (an element's ui.OnCleanup); a cover asked for without holding
// (Failed, a caller outside a view) is never called off.
func (l *ArtLoader) hold(cv *cover, c *ui.Context) {
	if cv == nil {
		return
	}
	cv.holders++
	cv.orphan = false
	cv.win = c
	if cv.state == coverQueued {
		l.jobs.Lock()
		if cv.rank == rankStale {
			cv.rank = rankBuilt // wanted again
		}
		l.jobs.Unlock()
	}
}

// release ends a claim. A cover that is still queued or in flight and has no
// holder left is nobody's any more, but a page that is made again asks for it
// again in the same breath: it falls to the back of the queue now, and is
// called off by the next sweep, once whatever made the page anew has held it.
func (l *ArtLoader) release(cv *cover, c *ui.Context) {
	if cv == nil {
		return
	}
	cv.holders--
	if cv.holders > 0 || cv.state != coverQueued {
		return
	}
	cv.orphan = true
	l.jobs.Lock()
	cv.rank = rankStale
	l.jobs.Unlock()
	if l.sweeping {
		return
	}
	l.sweeping = true
	if c != nil {
		c.After(0, l.sweep)
		return
	}
	l.sweep()
}

// sweep calls off the covers that lost their last holder and were not held
// again. All of it is called off under one hold of the jobs lock: cancelling
// the cover in flight frees its worker, which would otherwise take the next
// cover before its turn to be called off came, and start a request only to
// cancel it.
func (l *ArtLoader) sweep() {
	l.sweeping = false
	if len(l.live) == 0 {
		return
	}
	l.jobs.Lock()
	defer l.jobs.Unlock()
	for cv := range l.live {
		if cv.orphan && cv.holders == 0 {
			cv.orphan = false
			l.callOff(cv)
		}
	}
}

// want raises a queued or running cover to r, if r is more than it has.
func (l *ArtLoader) want(cv *cover, r artRank) {
	if r >= cv.rank {
		return
	}
	l.jobs.Lock()
	cv.rank = r
	l.jobs.cond.Signal() // a worker that waited for it to be worth starting
	l.jobs.Unlock()
}

// callOff stops working on a cover nobody asks for: out of the queue if it
// is waiting, its context cancelled if a worker has it (the artwork cache
// stops downloading it unless another cover shares the source). A later ask
// starts it again; an answer to the old request is dropped. The jobs lock
// is held.
func (l *ArtLoader) callOff(cv *cover) {
	if i := slices.Index(l.jobs.queue, cv); i >= 0 {
		l.jobs.queue = slices.Delete(l.jobs.queue, i, i+1)
	} else if cv.cancel != nil {
		cv.cancel()
	}
	cv.gen++
	cv.rank = rankBuilt
	cv.state = coverIdle
	delete(l.live, cv)
}

// job is a request a worker took.
type job struct {
	cv       *cover
	gen      uint64
	key      artKey
	template string
	ctx      context.Context
	cancel   context.CancelFunc
	onScreen bool // it was wanted for the screen when taken: see ArtLoader.jobs.onScreen
}

// pick is the index in the queue of the cover to start next: the most wanted,
// the earliest asked of its rank; -1 for none, which is also the answer while
// only covers nobody needs yet are queued and a cover on screen is being
// worked on, so that prefetching does not take the network or the CPUs from
// what the user is waiting for. The jobs lock is held.
func (l *ArtLoader) pick() int {
	best := -1
	for i, cv := range l.jobs.queue {
		if best < 0 {
			best = i
			continue
		}
		b := l.jobs.queue[best]
		if cv.rank < b.rank || cv.rank == b.rank && cv.seq < b.seq {
			best = i
		}
	}
	if best >= 0 && l.jobs.queue[best].rank >= rankAhead && l.jobs.onScreen > 0 {
		return -1
	}
	return best
}

// take blocks for the cover to start next (pick); false when the loader is
// closed.
func (l *ArtLoader) take() (job, bool) {
	l.jobs.Lock()
	defer l.jobs.Unlock()
	best := l.pick()
	for best < 0 && !l.jobs.closed {
		l.jobs.cond.Wait()
		best = l.pick()
	}
	if l.jobs.closed {
		return job{}, false
	}
	cv := l.jobs.queue[best]
	l.jobs.queue = slices.Delete(l.jobs.queue, best, best+1)
	j := job{cv: cv, gen: cv.gen, key: cv.key, template: cv.template, onScreen: cv.rank == rankView}
	if j.onScreen {
		l.jobs.onScreen++
	}
	j.ctx, j.cancel = context.WithCancel(l.ctx)
	cv.cancel = j.cancel
	return j, true
}

// done is a worker finishing a job: what it held back is worth starting if it
// was the last cover on screen.
func (l *ArtLoader) done(j job) {
	j.cancel()
	if !j.onScreen {
		return
	}
	l.jobs.Lock()
	l.jobs.onScreen--
	l.jobs.cond.Broadcast()
	l.jobs.Unlock()
}

// work is a worker: it takes the most wanted request, fetches and decodes it.
func (l *ArtLoader) work() {
	for {
		j, ok := l.take()
		if !ok {
			return
		}
		d, err := l.load(j.ctx, j.key, j.template)
		l.done(j)
		l.post(func() { l.finish(j.cv, j.gen, d, err) })
	}
}
