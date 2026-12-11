package kit

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// delayTester builds view in a small window; the view draws nothing, the
// tests read what it was told.
func delayTester(view func()) *ui.Tester {
	return ui.NewTester(func() {
		view()
		ui.Box().Style(s.Width(10), s.Height(10))
	}, 100, 100)
}

func TestDebounceSettlesOnceTheTextHasRested(t *testing.T) {
	typed, moves := ui.NewSignal("a"), 0
	var d *Debounce
	tt := delayTester(func() { d = NewDebounce(typed.Get, func(string) { moves++ }) })
	settled := func() string { return d.settled.Peek() }
	if settled() != "a" || moves != 0 {
		t.Fatalf("it settled on %q with %d moves, want the text it was given and none", settled(), moves)
	}

	typed.Set("ab")
	tt.Frame()
	tt.Advance(TypingRest - 40*time.Millisecond)
	if settled() != "a" {
		t.Fatalf("settled on %q before the text had rested", settled())
	}

	// A keystroke inside the wait starts it again.
	typed.Set("abc")
	tt.Frame()
	tt.Advance(TypingRest - 40*time.Millisecond)
	if settled() != "a" || moves != 0 {
		t.Fatalf("a keystroke did not move the wait on: settled %q, %d moves", settled(), moves)
	}
	tt.Advance(10 * time.Millisecond)
	if settled() != "abc" || moves != 1 {
		t.Fatalf("settled on %q with %d moves after the rest, want %q and 1", settled(), moves, "abc")
	}

	// The move is reported once, not on every frame after it.
	tt.Advance(time.Second)
	tt.Frame()
	if moves != 1 {
		t.Errorf("%d moves reported, want 1", moves)
	}

	// Typing back to what is settled is no move.
	typed.Set("abcd")
	tt.Frame()
	typed.Set("abc")
	tt.Frame()
	tt.Advance(2 * TypingRest)
	if settled() != "abc" || moves != 1 {
		t.Errorf("settled %q with %d moves after typing back to the settled text, want %q and 1", settled(), moves, "abc")
	}
}

func TestSlowLoadShowsOnlyAfterTheDelayAndKeepsItsClock(t *testing.T) {
	loading := ui.NewSignal(true)
	var l *SlowLoad
	tt := delayTester(func() { l = NewSlowLoad(loading.Get) })
	shown := func() bool { return l.shown.Peek() }
	if shown() {
		t.Fatal("the loading state showed in the frame the load began")
	}
	tt.Advance(LoadingDelay - 50*time.Millisecond)
	if shown() {
		t.Fatal("the loading state showed before the delay")
	}
	tt.Advance(10 * time.Millisecond)
	if !shown() {
		t.Fatal("a load past the delay did not show its state")
	}

	// The load goes on: the state stays, frame after frame.
	for range 5 {
		tt.Advance(time.Second)
		tt.Frame()
		if !shown() {
			t.Fatal("the loading state went while the load went on")
		}
	}

	// A load that ends takes the state with it, and the next waits afresh.
	loading.Set(false)
	tt.Frame()
	if shown() {
		t.Fatal("the loading state stayed after the load ended")
	}
	loading.Set(true)
	tt.Frame()
	tt.Advance(LoadingDelay - 50*time.Millisecond)
	if shown() {
		t.Fatal("the next load showed its state before the delay")
	}
	tt.Advance(10 * time.Millisecond)
	if !shown() {
		t.Fatal("the next load did not show its state past the delay")
	}
}

func TestSlowLoadNeverShowsForALoadThatEndsInTime(t *testing.T) {
	loading, ever := ui.NewSignal(true), false
	var l *SlowLoad
	tt := delayTester(func() { l = NewSlowLoad(loading.Get) })
	for range 10 {
		tt.Advance(LoadingDelay - 60*time.Millisecond)
		loading.Set(false)
		tt.Frame()
		loading.Set(true)
		tt.Frame()
		if l.shown.Peek() {
			ever = true
		}
	}
	if ever {
		t.Error("a load that ends inside the delay showed its state")
	}
}
