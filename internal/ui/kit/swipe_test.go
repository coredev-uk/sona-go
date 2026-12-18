package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// swipeEvents drives a Swipe with the events of a trackpad as MyGo reports
// them: a gesture from ScrollBegan to ScrollEnded, the momentum after it, DX
// negative for fingers moving right.
type swipeEvents struct {
	t          *testing.T
	s          *Swipe
	back, fwds int
}

func newSwipeEvents(t *testing.T) *swipeEvents {
	e := &swipeEvents{t: t}
	e.s = NewSwipe(func() { e.back++ }, func() { e.fwds++ })
	e.s.Enabled = true
	return e
}

// touch is the fingers touching the touchpad: a gesture begins.
func (e *swipeEvents) touch() bool {
	return e.s.Input(ui.ScrollEvent{Precise: true, Phase: ui.ScrollBegan})
}

// lift is the fingers leaving it: the gesture ends.
func (e *swipeEvents) lift() bool {
	return e.s.Input(ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
}

// scroll sends n moves of the fingers of (dx, dy) each, and returns what
// Input said of the last.
func (e *swipeEvents) scroll(n int, dx, dy float32) bool {
	return e.send(n, ui.ScrollEvent{DX: dx, DY: dy, Precise: true, Phase: ui.ScrollMoved})
}

// coast sends n events of the momentum after the lift.
func (e *swipeEvents) coast(n int, dx, dy float32) bool {
	return e.send(n, ui.ScrollEvent{DX: dx, DY: dy, Precise: true, Momentum: true})
}

func (e *swipeEvents) send(n int, ev ui.ScrollEvent) bool {
	var took bool
	for range n {
		took = e.s.Input(ev)
	}
	return took
}

func (e *swipeEvents) want(back, fwds int) {
	e.t.Helper()
	if e.back != back || e.fwds != fwds {
		e.t.Fatalf("went back %d and forward %d times, want %d and %d", e.back, e.fwds, back, fwds)
	}
}

// The fingers lifting leaves momentum, which carries on for a second as the
// swipe's own: it neither goes another page nor scrolls the page under it.
// The next touch is a new swipe.
func TestSwipeMomentumNeitherCountsNorLeavesTheGesture(t *testing.T) {
	e := newSwipeEvents(t)
	e.touch()
	e.scroll(10, -8, 0) // 80: short of a page
	e.lift()
	e.want(0, 0)
	e.coast(100, -20, 0) // coasting a long way
	e.want(0, 0)
	e.touch()
	e.scroll(10, -8, 0) // a new gesture: 80 again
	e.want(0, 0)
	e.scroll(10, -8, 0) // 160: back
	e.want(1, 0)
	if !e.lift() {
		t.Error("the lift of a swipe that went a page is left to the page")
	}
	if !e.coast(1, -20, 0) {
		t.Error("momentum after a swipe that went a page scrolls the page under it")
	}
	e.want(1, 0)

	// A new gesture starts with the next touch, momentum or not.
	e.touch()
	e.scroll(10, 40, 0)
	e.want(1, 1)
}

// A gesture runs from the touch to the lift, however long the fingers rest
// on the way, and the next touch starts another.
func TestSwipeGestureRunsFromTouchToLift(t *testing.T) {
	e := newSwipeEvents(t)
	e.touch()
	e.scroll(10, -8, 0)
	e.scroll(5, 0, 0) // resting: the same gesture
	e.scroll(10, -8, 0)
	e.want(1, 0)
	e.scroll(30, -8, 0) // still the one gesture: one page
	e.lift()
	e.want(1, 0)

	e.touch()
	e.scroll(10, -8, 0) // 80 of a new gesture, not more of the old
	e.want(1, 0)
	e.scroll(10, -8, 0)
	e.want(2, 0)
}

// The events of a vertical gesture, a mouse, a held modifier and a precise
// scroll outside any gesture are left to what scrolls, and so are all that a
// container that scrolls sideways has claimed.
func TestSwipeLeavesOtherScrollingAlone(t *testing.T) {
	e := newSwipeEvents(t)
	e.touch()
	if e.scroll(30, -1, 30) {
		t.Error("a vertical gesture is taken")
	}
	e.lift()
	for _, ev := range []ui.ScrollEvent{
		{DX: -400, Precise: false},
		{DX: -400, Precise: true, Phase: ui.ScrollMoved, Mods: ui.Shift},
		{DX: -400, Precise: true}, // no phase, no momentum: no gesture
	} {
		if e.s.Input(ev) {
			t.Errorf("%+v is taken", ev)
		}
	}
	e.want(0, 0)

	// A shelf that scrolls that way claims the gesture whole: not a
	// page, even where it reaches the shelf's end.
	e.touch()
	sidewaysClaim = true
	e.scroll(1, -20, 0)
	if took := e.scroll(40, -20, 0); took {
		t.Error("a claimed gesture is taken")
	}
	e.lift()
	e.want(0, 0)

	// A claim that is not followed by an event is not carried to the next.
	e.s.Enabled = false
	sidewaysClaim = true
	e.scroll(1, -20, 0)
	if sidewaysClaim {
		t.Error("Input left the claim")
	}
}

// Disabled, it keeps nothing: turned on halfway, a gesture starts there.
func TestSwipeOffTakesNothing(t *testing.T) {
	e := newSwipeEvents(t)
	e.s.Enabled = false
	e.touch()
	if e.scroll(100, -20, 0) {
		t.Error("a disabled swipe takes events")
	}
	e.want(0, 0)
	e.s.Enabled = true
	e.scroll(10, -8, 0)
	e.want(0, 0)
	e.scroll(10, -8, 0)
	e.want(1, 0)
}
