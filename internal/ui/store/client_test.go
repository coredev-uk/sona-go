package store

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// hangGuard bounds a wait that is always satisfied by an event: it only turns
// a hang into a failure, and is long enough for a shared, loaded runner.
const hangGuard = 30 * time.Second

// fakeClock is the Client's clock, moved by hand. It is also the Client's
// poster: what a fetch publishes is queued, and runs on the test's goroutine
// (the tester's thread, where signals are written) when the test drains it.
type fakeClock struct {
	mu    sync.Mutex
	t     time.Time
	queue []func()
	posts int
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// post queues fn for drain. Any goroutine.
func (c *fakeClock) post(fn func()) {
	c.mu.Lock()
	c.queue = append(c.queue, fn)
	c.posts++
	c.mu.Unlock()
}

// postCount is how many functions were ever posted.
func (c *fakeClock) postCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.posts
}

// drain runs what was posted so far, on the calling goroutine.
func (c *fakeClock) drain() {
	c.mu.Lock()
	q := c.queue
	c.queue = nil
	c.mu.Unlock()
	for _, fn := range q {
		fn()
	}
}

func newTestClient() (*Client, *fakeClock) {
	clk := &fakeClock{t: time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)}
	cl := NewClient(clk.post)
	cl.now = clk.now
	return cl, clk
}

// fetching reports whether key's query has a fetch in flight, without
// reading it (a read could start one).
func fetching(cl *Client, key Key) bool {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	e := cl.entries[key.id()]
	return e != nil && e.fetching
}

// readers is how many owners hold key's query now; -1 when it has no entry.
func readers(cl *Client, key Key) int {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if e := cl.entries[key.id()]; e != nil {
		return e.readers
	}
	return -1
}

// kept reports whether key's query is still cached.
func kept(cl *Client, key Key) bool {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	return cl.entries[key.id()] != nil
}

// eventually polls cond: fetches run on goroutines. The deadline only guards
// a hang.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(hangGuard)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// counter is a fetch that counts its runs and answers with the count.
type counter struct{ n atomic.Int32 }

func (c *counter) fetch(context.Context) (int, error) { return int(c.n.Add(1)), nil }

// harness is a window whose readers read queries the way views do: each
// reader is a binding inside a Show, so it has an owner that holds what it
// reads. Hiding a reader (show) lets go of its queries; frames makes every
// shown binding run again, as a window does when what it follows changes.
type harness struct {
	t     *testing.T
	cl    *Client
	clk   *fakeClock
	tt    *ui.Tester
	tick  *ui.Signal[int]
	shown []*ui.Signal[bool]
}

func newHarness(t *testing.T) *harness {
	cl, clk := newTestClient()
	t.Cleanup(func() {
		cl.mu.Lock()
		defer cl.mu.Unlock()
		if cl.timer != nil {
			cl.timer.Stop()
		}
	})
	return &harness{t: t, cl: cl, clk: clk, tick: ui.NewSignal(0)}
}

// mount makes the window; each read runs in a binding of its own, shown from
// the start, and again whenever a query it read changes or frames runs.
func (h *harness) mount(reads ...func()) *harness {
	for range reads {
		h.shown = append(h.shown, ui.NewSignal(true))
	}
	h.tt = ui.NewTester(func() {
		ui.Column().Children(func() {
			for i, read := range reads {
				ui.Show(h.shown[i], func() {
					ui.Text(func() string {
						h.tick.Get()
						read()
						return ""
					})
				})
			}
		})
	}, 320, 240)
	return h
}

// settle publishes what fetches posted and draws the frame that follows.
func (h *harness) settle() {
	h.clk.drain()
	h.tt.Frame()
}

// eventually settles until cond holds.
func (h *harness) eventually(what string, cond func() bool) {
	h.t.Helper()
	eventually(h.t, what, func() bool {
		h.settle()
		return cond()
	})
}

// frames makes the shown bindings run n times, d of fake time apart.
func (h *harness) frames(n int, d time.Duration) {
	for range n {
		h.clk.advance(d)
		h.tick.Update(func(v int) int { return v + 1 })
		h.tt.Frame()
	}
}

// show shows reader i again, or hides it (its owner goes: it lets go of
// what it read).
func (h *harness) show(i int, on bool) {
	h.shown[i].Set(on)
	h.tt.Frame()
}

// remount hides reader i, lets gap pass, and shows it again: a view made
// again, which is a new mount when the gap is over mountGap.
func (h *harness) remount(i int, gap time.Duration) {
	h.show(i, false)
	h.clk.advance(gap)
	h.show(i, true)
}

func TestReadFetchesOnceAndCaches(t *testing.T) {
	h := newHarness(t)
	var c counter
	key := Key{"library", "albums"}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, key, c.fetch, Options{Stale: Forever}) })
	if r.HasData {
		t.Error("data before the fetch returned")
	}
	h.eventually("the first fetch", func() bool { return r.HasData })
	h.frames(20, 0)
	if !r.HasData || r.Data != 1 || r.Loading || r.Fetching || r.Err != nil {
		t.Errorf("result %+v", r)
	}
	if n := c.n.Load(); n != 1 {
		t.Errorf("fetched %d times, want once", n)
	}
}

func TestReadReportsLoadingThenData(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	fetch := func(context.Context) (string, error) { <-release; return "x", nil }
	var r Result[string]
	h.mount(func() { r = Use(h.cl, Key{"a"}, fetch) })
	if !r.Loading || !r.Fetching || r.HasData {
		t.Errorf("while fetching: %+v", r)
	}
	close(release)
	h.eventually("the data", func() bool { return r.HasData })
	if r.Data != "x" || r.Loading {
		t.Errorf("after: %+v", r)
	}
}

func TestReadsDedupeFetchesInFlight(t *testing.T) {
	h := newHarness(t)
	var runs atomic.Int32
	release := make(chan struct{})
	fetch := func(context.Context) (int, error) { runs.Add(1); <-release; return 1, nil }
	var r Result[int]
	h.mount(func() { r = Use(h.cl, Key{"slow"}, fetch) })
	h.frames(50, 0)
	close(release)
	h.eventually("the data", func() bool { return r.HasData })
	if n := runs.Load(); n != 1 {
		t.Errorf("%d fetches for one key", n)
	}
}

// A binding that runs again lets go of what it read and takes it again at
// once: that is one reader the whole time, not a view made anew, so stale
// data is not fetched again however long the window has been up.
func TestABindingRerunIsNotAMount(t *testing.T) {
	h := newHarness(t)
	var c counter
	key := Key{"q"}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, key, c.fetch) }) // stale at once
	h.eventually("the first result", func() bool { return r.HasData })
	for range 10 {
		h.clk.advance(time.Hour)
		h.frames(1, 0)
		if n := readers(h.cl, key); n != 1 {
			t.Fatalf("%d readers after a re-run, want 1", n)
		}
	}
	if fetching(h.cl, key) || c.n.Load() != 1 {
		t.Errorf("a re-run counted as a mount: %d fetches", c.n.Load())
	}
	if !r.HasData || r.Data != 1 {
		t.Errorf("result %+v", r)
	}
}

// The owner that read a query holds it while it lives: a Show that hides the
// reader lets go, and a reader shown again after the gap is a new mount.
func TestAShowHidingTheReaderReleasesIt(t *testing.T) {
	h := newHarness(t)
	var c counter
	key := Key{"q"}
	o := Options{Keep: time.Minute} // stale at once
	var r Result[int]
	h.mount(func() { r = Use(h.cl, key, c.fetch, o) })
	h.eventually("the first result", func() bool { return r.HasData })
	if n := readers(h.cl, key); n != 1 {
		t.Fatalf("%d readers while shown", n)
	}

	h.show(0, false)
	if n := readers(h.cl, key); n != 0 {
		t.Fatalf("%d readers after the Show hid the reader", n)
	}
	// Back within the gap: the same mount.
	h.clk.advance(mountGap / 2)
	h.show(0, true)
	if fetching(h.cl, key) || c.n.Load() != 1 {
		t.Errorf("shown again within the gap fetched: %d", c.n.Load())
	}
	if n := readers(h.cl, key); n != 1 {
		t.Fatalf("%d readers after showing again", n)
	}
	// Hidden past the gap: a new mount, which refetches stale data and
	// shows the old meanwhile.
	h.remount(0, 2*mountGap)
	if !r.HasData || r.Data != 1 || !r.Fetching {
		t.Errorf("stale data must show while it refetches: %+v", r)
	}
	h.eventually("the refetch", func() bool { return r.Data == 2 })

	// Held, it is never dropped, however long nothing changes; let go of,
	// it is dropped after Keep.
	h.clk.advance(time.Hour)
	h.cl.sweepNow()
	if !kept(h.cl, key) {
		t.Fatal("a query an owner holds was dropped")
	}
	h.show(0, false)
	h.clk.advance(time.Minute - time.Second)
	h.cl.sweepNow()
	if !kept(h.cl, key) {
		t.Fatal("dropped before Keep")
	}
	h.clk.advance(time.Second)
	if h.cl.sweepNow(); kept(h.cl, key) {
		t.Error("a query nobody holds survived Keep")
	}
}

func TestStaleDataRefetchesWhenAViewMounts(t *testing.T) {
	h := newHarness(t)
	var c counter
	o := Options{Stale: 10 * time.Second}
	key := Key{"q"}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, key, c.fetch, o) })
	h.eventually("the first result", func() bool { return r.HasData })

	// Runs of the same mount, even long after the data went stale, don't fetch.
	h.frames(5, 200*time.Millisecond)
	h.clk.advance(30 * time.Second) // stale now, but the page stays
	h.frames(1, 0)
	if c.n.Load() != 1 {
		t.Fatalf("fetched %d times", c.n.Load())
	}
	// A view made again after a gap is a new mount; the data is over 30 s
	// old, so it refetches.
	h.remount(0, 5*time.Second)
	if !r.HasData || r.Data != 1 || !r.Fetching || r.Loading {
		t.Errorf("stale data must show while it refetches: %+v", r)
	}
	h.eventually("the refetch", func() bool { return r.Data == 2 })

	// A mount within Stale keeps the data.
	h.remount(0, 5*time.Second)
	if fetching(h.cl, key) { // a refetch would be marked in flight by now
		t.Error("a mount within Stale started a fetch")
	}
	if c.n.Load() != 2 {
		t.Errorf("fresh data refetched: %d", c.n.Load())
	}
}

func TestForeverNeverRefetchesOnAMountAndZeroAlwaysDoes(t *testing.T) {
	h := newHarness(t)
	var f, z counter
	var rf, rz Result[int]
	h.mount(
		func() { rf = Use(h.cl, Key{"forever"}, f.fetch, Options{Stale: Forever, Keep: 3 * time.Hour}) },
		func() { rz = Use(h.cl, Key{"zero"}, z.fetch) },
	)
	for i := 1; i <= 3; i++ {
		h.eventually("forever data", func() bool { return rf.HasData })
		h.eventually("zero data", func() bool { return rz.Data == i })
		h.remount(0, time.Hour)
		h.remount(1, 2*time.Second)
	}
	if f.n.Load() != 1 {
		t.Errorf("Forever fetched %d times", f.n.Load())
	}
}

func TestInvalidateFollowsKeyPrefixes(t *testing.T) {
	h := newHarness(t)
	var albums, songs, lists counter
	keys := []struct {
		key Key
		c   *counter
	}{
		{Key{"library", "albums", "title"}, &albums},
		{Key{"library", "songs"}, &songs},
		{Key{"playlists"}, &lists},
	}
	h.mount(func() {
		for _, k := range keys {
			Use(h.cl, k.key, k.c.fetch, Options{Stale: Forever})
		}
	})
	settle := func(want int32) {
		t.Helper()
		// A fetch counts as run before its answer is published, and an
		// Invalidate in between would cancel it: wait until none is in flight.
		h.eventually("settled fetches", func() bool {
			for _, k := range keys {
				if k.c.n.Load() < want || fetching(h.cl, k.key) {
					return false
				}
			}
			return true
		})
	}
	// quiet waits until no query has a fetch in flight (a fetch counts as run
	// before its answer is published).
	quiet := func(what string) {
		t.Helper()
		h.eventually(what, func() bool {
			for _, k := range keys {
				if fetching(h.cl, k.key) {
					return false
				}
			}
			return true
		})
	}
	counts := func() [3]int32 { return [3]int32{albums.n.Load(), songs.n.Load(), lists.n.Load()} }
	settle(1)
	if counts() != [3]int32{1, 1, 1} {
		t.Fatalf("start %v", counts())
	}

	h.cl.Invalidate(Key{"library", "albums"})
	h.eventually("the albums refetch", func() bool { return albums.n.Load() == 2 })
	if counts() != [3]int32{2, 1, 1} {
		t.Errorf("a longer prefix: %v", counts())
	}

	h.cl.Invalidate(Key{"library"})
	h.eventually("the library refetch", func() bool { return albums.n.Load() == 3 && songs.n.Load() == 2 })
	if lists.n.Load() != 1 {
		t.Errorf("a sibling refetched: %v", counts())
	}

	quiet("the library refetch") // one still in flight would look like a fetch the next Invalidate started
	h.cl.Invalidate(Key{"libr"}, Key{"library", "albums", "title", "more"}, Key{"nothing"})
	for _, k := range keys { // an Invalidate that started a fetch has marked it in flight
		if fetching(h.cl, k.key) {
			t.Errorf("non-prefixes started a fetch of %v", k.key)
		}
	}
	if counts() != [3]int32{3, 2, 1} {
		t.Errorf("non-prefixes matched: %v", counts())
	}

	h.cl.Invalidate() // everything
	h.eventually("everything", func() bool { return counts() == [3]int32{4, 3, 2} })
	quiet("everything")

	// A query nobody reads for a while is only marked: it refetches when read again.
	h.show(0, false)
	h.clk.advance(10 * time.Minute)
	before := counts()
	h.cl.Invalidate(Key{"playlists"})
	if fetching(h.cl, Key{"playlists"}) {
		t.Error("an idle query started a fetch")
	}
	if counts() != before {
		t.Errorf("an idle query refetched at once: %v", counts())
	}
}

func TestInvalidatedIdleQueryRefetchesWhenReadAgain(t *testing.T) {
	h := newHarness(t)
	var c counter
	o := Options{Stale: Forever, Keep: time.Hour}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, Key{"q"}, c.fetch, o) })
	h.eventually("data", func() bool { return r.HasData })
	h.show(0, false)
	h.clk.advance(5 * time.Minute)
	h.cl.Invalidate(Key{"q"})
	h.show(0, true)
	if !r.HasData || r.Data != 1 || !r.Fetching {
		t.Errorf("old data shows while it refetches: %+v", r)
	}
	h.eventually("refetch", func() bool { return r.Data == 2 })
}

func TestInvalidateCancelsAFetchInFlightAndIgnoresItsResult(t *testing.T) {
	h := newHarness(t)
	var runs atomic.Int32
	first := make(chan struct{})
	cancelled := make(chan struct{})
	fetch := func(ctx context.Context) (string, error) {
		if runs.Add(1) == 1 {
			select {
			case <-ctx.Done():
				close(cancelled)
			case <-first:
			}
			return "old", nil
		}
		return "new", nil
	}
	var r Result[string]
	h.mount(func() { r = Use(h.cl, Key{"q"}, fetch) })
	eventually(t, "the first fetch", func() bool { return runs.Load() == 1 })
	posts := h.clk.postCount()
	h.cl.Invalidate(Key{"q"})
	select {
	case <-cancelled:
	case <-time.After(hangGuard):
		t.Fatal("the fetch in flight was not cancelled")
	}
	h.eventually("the new result", func() bool { return r.Data == "new" })
	close(first)
	// The Invalidate's wake-up, the cancelled fetch's answer and the new
	// one's were all published; the cancelled one's is dropped.
	eventually(t, "the cancelled fetch's answer", func() bool { return h.clk.postCount() >= posts+3 })
	h.settle()
	if r.Data != "new" {
		t.Error("the cancelled fetch's result replaced the new one")
	}
}

func (cl *Client) sweepNow() int {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	cl.sweepLocked()
	return len(cl.entries)
}

func TestKeepDropsUnreadQueriesAndCancelsTheirFetch(t *testing.T) {
	h := newHarness(t)
	started := make(chan struct{})
	gone := make(chan struct{})
	var once, onceGone sync.Once
	fetch := func(ctx context.Context) (int, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		onceGone.Do(func() { close(gone) })
		return 0, ctx.Err()
	}
	o := Options{Keep: time.Minute}
	var c counter
	od := Options{Keep: time.Minute, Stale: Forever}
	var rSlow, rDone Result[int]
	h.mount(
		func() { rSlow = Use(h.cl, Key{"slow"}, fetch, o) },
		func() { rDone = Use(h.cl, Key{"done"}, c.fetch, od) },
	)
	<-started
	h.eventually("the other query", func() bool { return rDone.HasData })
	h.show(0, false) // the page of "slow" is left; "done" stays in use

	h.frames(58, time.Second)
	h.cl.sweepNow()
	select {
	case <-gone:
		t.Fatal("dropped before Keep")
	default:
	}

	h.frames(3, time.Second)
	n := h.cl.sweepNow()
	select {
	case <-gone:
	case <-time.After(hangGuard):
		t.Fatal("the dropped query's context was not cancelled")
	}
	if n != 1 {
		t.Errorf("%d queries kept, want only the one in use", n)
	}
	// Read again, a dropped query fetches anew.
	h.show(0, true)
	if rSlow.HasData {
		t.Errorf("dropped data came back: %+v", rSlow)
	}
}

// Nothing runs between frames of an idle window, and what its owners hold is
// still on screen: only what no owner holds is dropped when the timer sweeps.
func TestTheTimerSweepsOnlyUnreadQueries(t *testing.T) {
	h := newHarness(t)
	var c counter
	o := Options{Keep: 5 * time.Second, Stale: Forever}
	var rA, rB Result[int]
	h.mount(
		func() { rA = Use(h.cl, Key{"a"}, c.fetch, o) },
		func() { rB = Use(h.cl, Key{"b"}, c.fetch, o) },
	)
	h.eventually("both", func() bool { return rA.HasData && rB.HasData })
	h.show(0, false)
	h.clk.advance(time.Hour) // an idle window: no frames
	h.cl.tick()
	if kept(h.cl, Key{"a"}) {
		t.Error("an entry unread past Keep survived the sweep")
	}
	if !kept(h.cl, Key{"b"}) {
		t.Fatal("an idle window lost a query it shows")
	}
	h.frames(1, 0)
	if !rB.HasData {
		t.Error("an idle window lost its data")
	}
	h.cl.mu.Lock()
	rearmed := h.cl.timer != nil
	h.cl.mu.Unlock()
	if !rearmed {
		t.Error("the timer stopped while queries are kept")
	}
}

func TestEveryQueryOfAPageSurvivesAnIdlePause(t *testing.T) {
	h := newHarness(t)
	var c counter
	o := Options{Keep: time.Minute, Stale: Forever}
	var a, b Result[int]
	h.mount(func() {
		a = Use(h.cl, Key{"a"}, c.fetch, o)
		b = Use(h.cl, Key{"b"}, c.fetch, o)
	})
	h.eventually("both", func() bool { return a.HasData && b.HasData })
	h.clk.advance(10 * time.Minute) // no frames
	h.cl.tick()
	h.frames(1, 0) // the first frame after the pause
	if !a.HasData || !b.HasData {
		t.Fatalf("a query was dropped by the pause: a %+v, b %+v", a, b)
	}
}

func TestAPageLeftPastKeepIsDroppedWhileOthersAreRead(t *testing.T) {
	h := newHarness(t)
	var c counter
	o := Options{Keep: time.Minute, Stale: Forever}
	var left, other Result[int]
	h.mount(
		func() { left = Use(h.cl, Key{"left"}, c.fetch, o) },
		func() { other = Use(h.cl, Key{"other"}, c.fetch, o) },
	)
	h.eventually("both", func() bool { return left.HasData && other.HasData })
	h.show(0, false)
	h.frames(90, time.Second)
	h.cl.sweepNow()
	if kept(h.cl, Key{"left"}) {
		t.Error("a page left for more than Keep survived while another was read")
	}
	if !kept(h.cl, Key{"other"}) {
		t.Error("the page in use was dropped")
	}
}

func TestErrorsKeepDataAndRetrySlowly(t *testing.T) {
	h := newHarness(t)
	boom := errors.New("boom")
	var runs atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	fetch := func(context.Context) (int, error) {
		runs.Add(1)
		if fail.Load() {
			return 0, boom
		}
		return 7, nil
	}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, Key{"q"}, fetch) })
	h.eventually("the failure", func() bool { return r.Err != nil })
	if r.HasData || r.Loading || !errors.Is(r.Err, boom) {
		t.Errorf("failed: %+v", r)
	}
	h.frames(100, 40*time.Millisecond) // runs of the binding: no hot loop on a broken service
	if runs.Load() != 1 {
		t.Fatalf("%d fetches in a burst of runs", runs.Load())
	}
	fail.Store(false)
	h.clk.advance(errorRetry)
	h.frames(1, 0) // the binding runs again after errorRetry
	h.eventually("the retry", func() bool { return r.Data == 7 })
	if r.Err != nil {
		t.Errorf("error stays after success: %v", r.Err)
	}

	// Data survives a later failure.
	fail.Store(true)
	h.cl.Invalidate(Key{"q"})
	h.eventually("second failure", func() bool { return r.Err != nil })
	if r.Data != 7 || !r.HasData {
		t.Errorf("data lost on error: %+v", r)
	}
}

// Nothing runs a binding again by itself when its query failed: the client's
// timer asks again, while an owner still reads the query.
func TestAFailedQueryIsAskedAgainByTimerWhileRead(t *testing.T) {
	h := newHarness(t)
	var runs atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	fetch := func(context.Context) (int, error) {
		runs.Add(1)
		if fail.Load() {
			return 0, errors.New("boom")
		}
		return 7, nil
	}
	key := Key{"q"}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, key, fetch) })
	h.eventually("the failure", func() bool { return r.Err != nil })
	h.cl.mu.Lock()
	e := h.cl.entries[key.id()]
	timer := e.retry
	h.cl.mu.Unlock()
	if timer == nil {
		t.Fatal("no retry timer set for a failed query that is read")
	}
	timer.Stop() // the test fires it by hand: errorRetry is real time
	fail.Store(false)
	h.cl.retryFailed(e)
	if !fetching(h.cl, key) {
		t.Fatal("the retry did not fetch")
	}
	h.eventually("the retry's data", func() bool { return r.Data == 7 })
	if runs.Load() != 2 || r.Err != nil {
		t.Errorf("runs %d, result %+v", runs.Load(), r)
	}
}

func TestAFailedQueryNoOneReadsIsNotAskedAgain(t *testing.T) {
	h := newHarness(t)
	var runs atomic.Int32
	fetch := func(context.Context) (int, error) { runs.Add(1); return 0, errors.New("boom") }
	key := Key{"q"}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, key, fetch) })
	h.eventually("the failure", func() bool { return r.Err != nil })
	h.cl.mu.Lock()
	e := h.cl.entries[key.id()]
	timer := e.retry
	h.cl.mu.Unlock()
	if timer == nil {
		t.Fatal("no retry timer set")
	}
	timer.Stop()
	h.show(0, false)
	h.cl.retryFailed(e)
	if fetching(h.cl, key) || runs.Load() != 1 {
		t.Errorf("a query nothing reads was asked again: %d runs", runs.Load())
	}
}

func TestAPanickingFetchIsAnError(t *testing.T) {
	h := newHarness(t)
	fetch := func(context.Context) (int, error) { panic("oops") }
	var r Result[int]
	h.mount(func() { r = Use(h.cl, Key{"p"}, fetch) })
	h.eventually("the error", func() bool { return r.Err != nil })
}

func TestSetWritesDataAndWakesWhatReadsIt(t *testing.T) {
	h := newHarness(t)
	var c counter
	key := Key{"library", "counts"}
	Set(h.cl, key, 42)
	if h.clk.postCount() == 0 {
		t.Error("a Set must wake its readers")
	}
	h.clk.drain()
	var r, mixed Result[int]
	h.mount(
		func() { r = Use(h.cl, key, c.fetch, Options{Stale: Forever}) },
		// A value of another type is not the query's data.
		func() { mixed = Use(h.cl, Key{"mixed"}, c.fetch, Options{Stale: Forever}) },
	)
	if !r.HasData || r.Data != 42 || r.Fetching {
		t.Errorf("Set data: %+v", r)
	}
	Set(h.cl, key, 43)
	h.settle()
	if r.Data != 43 {
		t.Errorf("a reader did not see a later Set: %+v", r)
	}
	// Set from another goroutine reaches the reader on the next drain.
	done := make(chan struct{})
	go func() { Set(h.cl, key, 44); close(done) }()
	<-done
	h.settle()
	if r.Data != 44 {
		t.Errorf("a reader did not see a Set from a goroutine: %+v", r)
	}

	Set(h.cl, Key{"mixed"}, "text")
	h.settle()
	if mixed.HasData && mixed.Data == 0 {
		t.Errorf("a string was read as an int: %+v", mixed)
	}
}

func TestResetDropsEverythingAndCancels(t *testing.T) {
	h := newHarness(t)
	started, gone := make(chan struct{}), make(chan struct{})
	var runs atomic.Int32
	fetchA := func(ctx context.Context) (int, error) {
		if runs.Add(1) > 1 {
			return 5, nil
		}
		close(started)
		<-ctx.Done()
		close(gone)
		return 0, ctx.Err()
	}
	var c counter
	Set(h.cl, Key{"b"}, 1)
	var ra, rb Result[int]
	h.mount(func() {
		ra = Use(h.cl, Key{"a"}, fetchA)
		rb = Use(h.cl, Key{"b"}, c.fetch, Options{Stale: Forever})
	})
	<-started
	if !rb.HasData {
		t.Fatalf("data set before the window: %+v", rb)
	}
	h.cl.Reset()
	select {
	case <-gone:
	case <-time.After(hangGuard):
		t.Fatal("Reset left a fetch running")
	}
	// What read the dropped queries runs again and reads empty ones.
	h.settle()
	if rb.HasData {
		t.Errorf("data survived Reset: %+v", rb)
	}
	h.eventually("the queries fetched again", func() bool { return ra.Data == 5 && rb.HasData })
	if runs.Load() != 2 {
		t.Errorf("a: %d fetches, want one before Reset and one after", runs.Load())
	}
}

func TestKeyPrefixSemantics(t *testing.T) {
	type opts struct {
		Sort string
		Desc bool
	}
	k := Key{"library", "albums", opts{"title", false}, 3}
	for _, tc := range []struct {
		prefix Key
		want   bool
	}{
		{nil, true},
		{Key{"library"}, true},
		{Key{"library", "albums"}, true},
		{Key{"library", "albums", opts{"title", false}}, true},
		{Key{"library", "albums", opts{"title", true}}, false},
		{Key{"library", "albums", opts{"title", false}, 3}, true},
		{Key{"library", "albums", opts{"title", false}, 3, "x"}, false},
		{Key{"lib"}, false},
		{Key{"albums"}, false},
		{Key{"library", "albums", opts{"title", false}, int64(3)}, false},
	} {
		if got := k.hasPrefix(tc.prefix); got != tc.want {
			t.Errorf("%v has prefix %v: %v, want %v", k, tc.prefix, got, tc.want)
		}
	}
	// Elements that cannot be compared with == still compare.
	if !(Key{[]string{"a"}}).hasPrefix(Key{[]string{"a"}}) || (Key{[]string{"a"}}).hasPrefix(Key{[]string{"b"}}) {
		t.Error("slice elements")
	}
	if (Key{"a", 1}).id() == (Key{"a", "1"}).id() {
		t.Error("1 and \"1\" are one key")
	}
	// The fast path's types stay apart from each other and from their
	// named and unnamed kin, and a string's quotes cannot forge another key.
	type name string
	keys := []Key{
		{1},
		{int64(1)},
		{uint64(1)},
		{"1"},
		{name("1")},
		{true},
		{"true"},
		{"a", "b"},
		{"a\x00string:\"b\""},
		{`a" "b`},
		{opts{"a", false}},
		{[]string{"a"}},
	}
	seen := map[string]Key{}
	for _, k := range keys {
		if o, dup := seen[k.id()]; dup {
			t.Errorf("%#v and %#v are one key", o, k)
		}
		seen[k.id()] = k
		if k.id() != Key(append(Key(nil), k...)).id() {
			t.Errorf("%#v: the id is not stable", k)
		}
	}
}

func TestNoRetryKeepsTheErrorUntilInvalidateOrRemount(t *testing.T) {
	h := newHarness(t)
	boom := errors.New("boom")
	var runs atomic.Int32
	fetch := func(context.Context) (int, error) { runs.Add(1); return 0, boom }
	o := Options{NoRetry: true}
	key := Key{"q"}
	var r Result[int]
	h.mount(func() { r = Use(h.cl, key, fetch, o) })
	h.eventually("the failure", func() bool { return r.Err != nil })
	h.cl.mu.Lock()
	timer := h.cl.entries[key.id()].retry
	h.cl.mu.Unlock()
	if timer != nil {
		t.Error("a NoRetry query set a retry timer")
	}
	// A view that keeps showing it (a run every 200 ms for a minute) never
	// asks again: the 5 s retry of a plain query does not apply.
	h.frames(300, 200*time.Millisecond)
	if runs.Load() != 1 {
		t.Fatalf("a NoRetry query was asked %d times while on screen", runs.Load())
	}
	if !errors.Is(r.Err, boom) || r.HasData {
		t.Errorf("error not kept: %+v", r)
	}
	// Invalidate asks again.
	h.cl.Invalidate(key)
	// Wait for the fetch to finish, not just start: a mount while it is in
	// flight asks nothing, and nothing would ask again.
	h.eventually("the refetch after Invalidate", func() bool {
		return runs.Load() == 2 && !r.Fetching
	})
	// So does a view that mounts it again after a gap.
	h.remount(0, 10*time.Second)
	h.eventually("the refetch on a new mount", func() bool { return runs.Load() == 3 })
}
