package levels

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	// keep is how much of one item's levels a Holder keeps: the newest
	// batch's, and this much before them. The output holds well under a
	// second between what the mixer measured and what is heard, so a few
	// seconds cover the position being heard with room to spare, and a
	// seek back over what was just played finds it.
	keep = 3 * time.Second
	// maxItems is how many items a Holder keeps levels of at once: the
	// current one, the one queued to follow it (whose first windows arrive
	// while the current one's last are still heard) and one spare.
	maxItems = 3
	// holdOver is how long past its newest window a ring still answers, with
	// that window: a batch that comes a little late must not make the bars
	// fall back to their own motion and back again.
	holdOver = 3 * Window
	// names is how many track generations a Holder remembers the item of.
	names = 16
)

// Holder keeps the latest levels of the items playing or about to, for the
// UI to read while it paints. Put, Name and Reset are for the one goroutine
// that receives the child's batches and the engine's control calls (they
// take a lock between them); At takes none: it reads an immutable snapshot
// that a Put replaces, so painting never waits for the pipe, and nothing
// here goes through the store, the event bus or a rebuild of the view. The
// zero value is not usable; call NewHolder. A nil *Holder holds nothing.
type Holder struct {
	mu  sync.Mutex
	ids map[uint64]string // item of each track generation, by Name
	cur atomic.Pointer[snapshot]
}

// snapshot is what At reads: never changed once published.
type snapshot struct {
	rings []*ring // oldest first
}

// ring is one item's levels: windows of step from start.
type ring struct {
	id    string
	start time.Duration
	step  time.Duration
	lv    []byte
}

func (r *ring) windows() int       { return len(r.lv) / NBands }
func (r *ring) end() time.Duration { return r.start + time.Duration(r.windows())*r.step }
func (r *ring) at(i int) (l Levels) {
	for b := range NBands {
		l[b] = float32(r.lv[i*NBands+b]) / 255
	}
	return l
}

// NewHolder returns an empty Holder.
func NewHolder() *Holder { return &Holder{ids: map[uint64]string{}} }

// Name says that track generation tok is item id: the batches of tok are
// those of id from now on. The engine calls it wherever it hands the host
// a track.
func (h *Holder) Name(tok uint64, id string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ids[tok] = id
	for t := range h.ids {
		if t+names < tok {
			delete(h.ids, t)
		}
	}
}

// Put adds a batch the child sent. A batch of a track no Name was given for
// is dropped. One that continues the item's last starts where it ended;
// anything else (a seek, the item played again) replaces what the item had.
func (h *Holder) Put(b Batch) {
	if h == nil || !b.Valid() {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	id, ok := h.ids[b.Track]
	if !ok {
		return
	}
	var old []*ring
	if s := h.cur.Load(); s != nil {
		old = s.rings
	}
	next := make([]*ring, 0, maxItems)
	var prev *ring
	for _, r := range old {
		if r.id == id {
			prev = r
		} else {
			next = append(next, r)
		}
	}
	nr := &ring{id: id, start: b.Start, step: b.Step, lv: b.Levels}
	if d := b.Start - prev.endOr(b.Start); prev != nil && prev.step == b.Step && d > -b.Step/2 && d < b.Step/2 {
		// Continues the ring: its windows (from the start the keep span
		// allows) and the batch's.
		skip := 0
		if over := b.End() - keep - prev.start; over > 0 {
			skip = min(int(over/prev.step), prev.windows())
		}
		lv := make([]byte, 0, len(prev.lv)-skip*NBands+len(b.Levels))
		lv = append(append(lv, prev.lv[skip*NBands:]...), b.Levels...)
		nr = &ring{id: id, start: prev.start + time.Duration(skip)*prev.step, step: prev.step, lv: lv}
	} else {
		nr.lv = append([]byte(nil), b.Levels...)
	}
	next = append(next, nr)
	if len(next) > maxItems {
		next = next[len(next)-maxItems:]
	}
	h.cur.Store(&snapshot{rings: next})
}

// endOr is the end of r, or def when r is nil.
func (r *ring) endOr(def time.Duration) time.Duration {
	if r == nil {
		return def
	}
	return r.end()
}

// Reset forgets every item's levels: the playback host went away, or
// nothing plays.
func (h *Holder) Reset() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cur.Store(nil)
}

// At returns the levels of item id at position pos of its timeline: the
// window that holds pos, blended with the next towards its end. It reports
// false when the Holder has none: another item's, a position before what it
// kept or past it by more than holdOver, or nothing yet. A position past
// the newest window by up to holdOver gets that window. It takes no lock
// and does not allocate.
func (h *Holder) At(id string, pos time.Duration) (Levels, bool) {
	if h == nil {
		return Levels{}, false
	}
	s := h.cur.Load()
	if s == nil {
		return Levels{}, false
	}
	for _, r := range s.rings {
		if r.id != id {
			continue
		}
		n := r.windows()
		switch off := pos - r.start; {
		case off < 0:
			return Levels{}, false
		case pos >= r.end():
			if pos-r.end() > holdOver {
				return Levels{}, false
			}
			return r.at(n - 1), true
		default:
			i := int(off / r.step)
			l := r.at(i)
			if i+1 < n {
				f := float32(off%r.step) / float32(r.step)
				nx := r.at(i + 1)
				for b := range l {
					l[b] += (nx[b] - l[b]) * f
				}
			}
			return l, true
		}
	}
	return Levels{}, false
}
