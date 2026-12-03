package app

import (
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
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
		l, h := a.env.Motion.Levels(now)
		return l[levels.Mid] * 255, h == kit.HeardLevels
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
	// Past what was measured, long after the track began: nothing known (the
	// bars move on their own).
	if _, h := a.env.Motion.Levels(t0.Add(5 * time.Second)); h != kit.HeardUnknown {
		t.Errorf("five seconds past the newest measurement: %v, want unknown", h)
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

// Before there is sound the bars wait: while the track loads, and for its
// first moments of playing while its levels are on their way. A track that
// plays on with none is unknown, and the bars move on their own.
func TestMotionWaitsForSoundBeforeTheLevels(t *testing.T) {
	a, _ := newShell(t, Options{Levels: levels.NewHolder()})
	t0 := time.Unix(1_700_000_000, 0)
	seed := func(st string) {
		s := store.EmptyState()
		s.State, s.At = st, t0.UnixMilli()
		s.Current = &services.QueueItem{ID: "A", PlaybackID: "A"}
		a.env.Play.Seed(s, services.QueueState{Index: -1})
	}
	heard := func(at time.Duration) kit.Heard {
		_, h := a.env.Motion.Levels(t0.Add(at))
		return h
	}
	seed(store.StateLoading)
	if h := heard(0); h != kit.HeardNothing {
		t.Errorf("loading: %v, want nothing heard", h)
	}
	if h := heard(10 * time.Second); h != kit.HeardNothing {
		t.Errorf("loading for ten seconds: %v, want nothing heard", h)
	}
	seed(store.StatePlaying)
	if h := heard(11 * time.Second); h != kit.HeardNothing {
		t.Errorf("just started playing, no levels yet: %v, want nothing heard", h)
	}
	if h := heard(11*time.Second + levelsGrace); h != kit.HeardUnknown {
		t.Errorf("playing %v with no levels: %v, want unknown", levelsGrace, h)
	}
}

// With no engine to measure (Options.Levels nil) a playing track is unknown
// at once, and the bars move on their own; a loading one still waits.
func TestMotionHasNoLevelsWithoutASource(t *testing.T) {
	a, _ := newShell(t, Options{})
	s := store.EmptyState()
	s.State = store.StatePlaying
	s.Current = &services.QueueItem{PlaybackID: "A"}
	a.env.Play.Seed(s, services.QueueState{Index: -1})
	if _, h := a.env.Motion.Levels(time.Now()); h != kit.HeardUnknown {
		t.Errorf("playing without a source: %v, want unknown", h)
	}
	s.State = store.StateLoading
	a.env.Play.Seed(s, services.QueueState{Index: -1})
	if _, h := a.env.Motion.Levels(time.Now()); h != kit.HeardNothing {
		t.Errorf("loading without a source: %v, want nothing heard", h)
	}
}
