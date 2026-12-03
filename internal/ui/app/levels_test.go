package app

import (
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// The bars' levels are those of the item playing, at the position the
// playback mirror has extrapolated to by the frame's time, keyed by the ID
// the engine knows the item by, and only while it plays.
func TestMotionLevelsFollowThePlayingItemAtItsExtrapolatedPosition(t *testing.T) {
	hold := levels.NewHolder()
	hold.Name(1, "A")
	// Window i of a second's worth holds i+1 in every band (so 0 is quiet).
	lv := make([]byte, 0, 150)
	for i := range 50 {
		lv = append(lv, byte(i+1), byte(i+1), byte(i+1))
	}
	hold.Put(levels.Batch{Track: 1, Start: 10 * time.Second, Step: levels.Window, Levels: lv})

	a, _ := newShell(t, Options{Levels: hold})
	t0 := time.Unix(1_700_000_000, 0)
	state := func(st string, id string) services.PlaybackState {
		s := store.EmptyState()
		s.State = st
		s.PositionMs, s.At = 10_000, t0.UnixMilli()
		if id != "" {
			s.Current = &services.QueueItem{ID: "lib." + id, PlaybackID: id}
		}
		return s
	}
	level := func(now time.Time) (float32, bool) {
		l, ok := a.env.Motion.Levels(now)
		return l[levels.Mid] * 255, ok
	}
	near := func(got, want float32) bool { return got > want-0.01 && got < want+0.01 }

	a.env.Play.Seed(state(store.StatePlaying, "A"), services.QueueState{Index: -1})
	if v, ok := level(t0); !ok || !near(v, 1) {
		t.Fatalf("at the start of the window: %v %v, want 1", v, ok)
	}
	// 500 ms later the mirror is at 10.5 s: window 25, which holds 26.
	if v, ok := level(t0.Add(500 * time.Millisecond)); !ok || !near(v, 26) {
		t.Errorf("500 ms on: %v %v, want 26", v, ok)
	}
	// Halfway between two windows is blended.
	if v, ok := level(t0.Add(510 * time.Millisecond)); !ok || !near(v, 26.5) {
		t.Errorf("510 ms on: %v %v, want 26.5", v, ok)
	}
	// Past what was measured: none (the bars move on their own).
	if _, ok := level(t0.Add(5 * time.Second)); ok {
		t.Error("levels five seconds past the newest measurement")
	}

	// The levels belong to the item by its playback ID; another item, a
	// paused, loading or idle state, and no item have none.
	for name, s := range map[string]services.PlaybackState{
		"another item": state(store.StatePlaying, "B"),
		"paused":       state(store.StatePaused, "A"),
		"loading":      state(store.StateLoading, "A"),
		"idle":         state(store.StateIdle, "A"),
		"no item":      state(store.StatePlaying, ""),
	} {
		a.env.Play.Seed(s, services.QueueState{Index: -1})
		if v, ok := level(t0); ok {
			t.Errorf("%s: levels %v", name, v)
		}
	}
	// An item whose snapshot has no playback ID (an older core) has none.
	s := state(store.StatePlaying, "A")
	s.Current.PlaybackID = ""
	a.env.Play.Seed(s, services.QueueState{Index: -1})
	if _, ok := level(t0); ok {
		t.Error("levels for an item with no playback ID")
	}
}

// With no engine to measure (Options.Levels nil) the policy has no levels.
func TestMotionHasNoLevelsWithoutASource(t *testing.T) {
	a, _ := newShell(t, Options{})
	s := store.EmptyState()
	s.State = store.StatePlaying
	s.Current = &services.QueueItem{PlaybackID: "A"}
	a.env.Play.Seed(s, services.QueueState{Index: -1})
	if _, ok := a.env.Motion.Levels(time.Now()); ok {
		t.Error("levels without a source")
	}
}
