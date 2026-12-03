package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// delayTester builds view in a small window; the view draws nothing, the
// tests read what it was told.
func delayTester(view func(c *ui.Context)) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		view(c)
		ui.Box(c).Size(10, 10)
	}, 100, 100)
}

func TestDebounceSettlesOnceTheTextHasRested(t *testing.T) {
	var d Debounce
	typed, settled, moves := "a", "", 0
	tt := delayTester(func(c *ui.Context) {
		text, moved := d.Follow(c, typed)
		settled = text
		if moved {
			moves++
		}
	})
	if settled != "a" || moves != 0 {
		t.Fatalf("the first call settled on %q with %d moves, want the text it was given and none", settled, moves)
	}

	typed = "ab"
	tt.Frame()
	tt.Advance(TypingRest - time.Millisecond)
	if settled != "a" {
		t.Fatalf("settled on %q before the text had rested", settled)
	}

	// A keystroke inside the wait starts it again.
	typed = "abc"
	tt.Frame()
	tt.Advance(TypingRest - time.Millisecond)
	if settled != "a" || moves != 0 {
		t.Fatalf("a keystroke did not move the wait on: settled %q, %d moves", settled, moves)
	}
	tt.Advance(2 * time.Millisecond)
	if settled != "abc" || moves != 1 {
		t.Fatalf("settled on %q with %d moves after the rest, want %q and 1", settled, moves, "abc")
	}

	// The move is reported once, not on every frame after it.
	tt.Advance(time.Second)
	tt.Frame()
	if moves != 1 {
		t.Errorf("%d moves reported, want 1", moves)
	}

	// Typing back to what is settled is no move.
	typed = "abcd"
	tt.Frame()
	typed = "abc"
	tt.Frame()
	tt.Advance(2 * TypingRest)
	if settled != "abc" || moves != 1 {
		t.Errorf("settled %q with %d moves after typing back to the settled text, want %q and 1", settled, moves, "abc")
	}
}

func TestSlowLoadShowsOnlyAfterTheDelayAndKeepsItsClock(t *testing.T) {
	var s SlowLoad
	loading, shown := true, false
	tt := delayTester(func(c *ui.Context) { shown = s.Show(c, loading) })
	if shown {
		t.Fatal("the loading state showed in the frame the load began")
	}
	tt.Advance(LoadingDelay - time.Millisecond)
	if shown {
		t.Fatal("the loading state showed before the delay")
	}
	tt.Advance(2 * time.Millisecond)
	if !shown {
		t.Fatal("a load past the delay did not show its state")
	}

	// The load goes on: the state stays, frame after frame.
	for range 5 {
		tt.Advance(time.Second)
		tt.Frame()
		if !shown {
			t.Fatal("the loading state went while the load went on")
		}
	}

	// A load that ends takes the state with it, and the next waits afresh.
	loading = false
	tt.Frame()
	if shown {
		t.Fatal("the loading state stayed after the load ended")
	}
	loading = true
	tt.Frame()
	tt.Advance(LoadingDelay - time.Millisecond)
	if shown {
		t.Fatal("the next load showed its state before the delay")
	}
	tt.Advance(2 * time.Millisecond)
	if !shown {
		t.Fatal("the next load did not show its state past the delay")
	}
}

func TestSlowLoadNeverShowsForALoadThatEndsInTime(t *testing.T) {
	var s SlowLoad
	loading, ever := true, false
	tt := delayTester(func(c *ui.Context) {
		if s.Show(c, loading) {
			ever = true
		}
	})
	for range 10 {
		tt.Advance(LoadingDelay - 10*time.Millisecond)
		loading = false
		tt.Frame()
		loading = true
		tt.Frame()
	}
	if ever {
		t.Error("a load that ends inside the delay showed its state")
	}
}
