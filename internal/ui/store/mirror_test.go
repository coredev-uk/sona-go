package store

import "testing"

func TestMirrorFollowsEventsAndTheSnapshotOnlyFillsAnEmptyMirror(t *testing.T) {
	inline := func(fn func()) { fn() }
	key := Key{"mirror-test"}

	// An empty mirror takes the snapshot, then every event.
	cl, clk := newTestClient()
	b := NewBus(nil)
	b.SetPoster(inline)
	Mirror(b, cl, clk.post, key, func() int { return 1 }, "a", "b")
	eventually(t, "the snapshot fills the mirror", func() bool {
		clk.drain()
		v, ok := Peek[int](cl, key)
		return ok && v == 1
	})
	b.Emit("a", 2)
	b.Emit("b", 3)
	if v, _ := Peek[int](cl, key); v != 3 {
		t.Errorf("mirror %d after events a and b, want 3", v)
	}

	// An event that lands before the snapshot's answer wins.
	cl, clk = newTestClient()
	b = NewBus(nil)
	b.SetPoster(inline)
	release := make(chan struct{})
	seeded := make(chan struct{})
	Mirror(b, cl, func(fn func()) { clk.post(fn); close(seeded) }, key, func() int { <-release; return 1 }, "a")
	b.Emit("a", 9)
	close(release)
	<-seeded
	clk.drain()
	if v, _ := Peek[int](cl, key); v != 9 {
		t.Errorf("mirror %d, want the event's 9", v)
	}
}
