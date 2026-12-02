package store

import "testing"

// fakeHold counts the holds taken and given back, and the reasons given.
type fakeHold struct {
	taken, released int
	reasons         []string
}

func (f *fakeHold) hold(reason string) func() {
	f.taken++
	f.reasons = append(f.reasons, reason)
	return func() { f.released++ }
}

func TestKeepScreenOnUnboundDoesNothing(t *testing.T) {
	w := NewWindow()
	w.KeepScreenOn("lyrics", "Showing lyrics", true)
	w.KeepScreenOn("lyrics", "Showing lyrics", false)
	w.ReleaseScreen()
}

func TestKeepScreenOnTakesOneHoldAndReleasesOnce(t *testing.T) {
	f := &fakeHold{}
	w := NewWindow()
	w.BindScreen(f.hold)

	w.KeepScreenOn("lyrics", "Showing lyrics", false) // off while off is nothing
	if f.taken != 0 || f.released != 0 {
		t.Fatalf("off while off: taken %d, released %d", f.taken, f.released)
	}
	w.KeepScreenOn("lyrics", "Showing lyrics", true)
	w.KeepScreenOn("lyrics", "Showing lyrics", true)
	if f.taken != 1 || f.released != 0 {
		t.Fatalf("on twice: taken %d, released %d, want 1 and 0", f.taken, f.released)
	}
	w.KeepScreenOn("lyrics", "Showing lyrics", false)
	w.KeepScreenOn("lyrics", "Showing lyrics", false)
	if f.taken != 1 || f.released != 1 {
		t.Fatalf("off twice: taken %d, released %d, want 1 and 1", f.taken, f.released)
	}
	w.KeepScreenOn("lyrics", "Showing lyrics", true)
	if f.taken != 2 {
		t.Fatalf("on again took %d holds in all, want 2", f.taken)
	}
}

// A view that turns its hold off every frame while it is closed never takes
// another view's hold away.
func TestKeepScreenOnHoldsForEachViewApart(t *testing.T) {
	f := &fakeHold{}
	w := NewWindow()
	w.BindScreen(f.hold)
	w.KeepScreenOn("replay-reel", "Showing the highlight reel", true)
	w.KeepScreenOn("lyrics", "Showing lyrics", false)
	if f.taken != 1 || f.released != 0 {
		t.Fatalf("another view's off: taken %d, released %d, want 1 and 0", f.taken, f.released)
	}
	w.KeepScreenOn("lyrics", "Showing lyrics", true)
	if f.taken != 2 || f.reasons[0] != "Showing the highlight reel" || f.reasons[1] != "Showing lyrics" {
		t.Fatalf("two views: taken %d with reasons %q", f.taken, f.reasons)
	}
	w.ReleaseScreen()
	if f.released != 2 {
		t.Fatalf("quitting released %d holds, want 2", f.released)
	}
	w.ReleaseScreen()
	if f.released != 2 {
		t.Fatalf("releasing again released %d holds in all, want 2", f.released)
	}
}

func TestKeepScreenOnNilReleaseStillCounts(t *testing.T) {
	taken := 0
	w := NewWindow()
	w.BindScreen(func(string) func() { taken++; return nil })
	w.KeepScreenOn("lyrics", "Showing lyrics", true)
	w.KeepScreenOn("lyrics", "Showing lyrics", true)
	w.KeepScreenOn("lyrics", "Showing lyrics", false)
	if taken != 1 {
		t.Fatalf("took %d holds, want 1", taken)
	}
}
