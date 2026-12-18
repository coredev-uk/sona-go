package kit

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// levelsPolicy is a policy whose levels are l while ok, and otherwise what
// none says (HeardUnknown unless set), and how many times and at what times
// it was asked.
type levelsPolicy struct {
	*MotionPolicy
	l     levels.Levels
	ok    bool
	none  Heard
	asked []time.Time
}

func newLevelsPolicy(t *testing.T) *levelsPolicy {
	t.Helper()
	lp := &levelsPolicy{}
	lp.MotionPolicy = NewMotionPolicy(nil, nil, MotionOptions{Levels: func(now time.Time) (levels.Levels, Heard) {
		lp.asked = append(lp.asked, now)
		if lp.ok {
			return lp.l, HeardLevels
		}
		return levels.Levels{}, lp.none
	}})
	t.Cleanup(lp.Close)
	return lp
}

// set changes what is heard, and tells what follows the music, as the app does
// when playback starts, pauses or loses its levels.
func (lp *levelsPolicy) set(ok bool, l levels.Levels) {
	lp.ok, lp.l = ok, l
	lp.HeardChanged()
}

// heights are what bars of loudness l stand at, in DIPs.
func heights(l levels.Levels) (h [3]float64) {
	for i := range h {
		h[i] = eqHeight * float64(eqMetered(l[i]))
	}
	return h
}

func barsWithin(got, want [3]float64, tol float64) bool {
	for i := range got {
		if math.Abs(got[i]-want[i]) > tol {
			return false
		}
	}
	return true
}

// The bars are a meter: left to right the bass, the mids and the highs,
// each as tall as its loudness says (a quarter of the height at 0, all of it
// at 1), following the levels as they change from frame to frame, with the
// view neither built nor painted whole.
func TestEqualiserBarsFollowTheLevels(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	lp := newLevelsPolicy(t)
	lp.set(true, levels.Levels{1, 0.5, 0})
	a := &mediaEqApp{playing: true, p: lp.MotionPolicy}
	var n barsPaintedAlone
	tt := ui.NewTester(func() {
		n.builds++
		a.view()
		ui.Box().Key("page").Style(s.Position(s.Absolute), s.Left(0), s.Top(0)).Style(s.Width(1), s.Height(1)).Draw(func(*ui.Painter, ui.Rect) { n.whole++ })
	}, 60, 40)
	tt.Frame()
	if got, want := mediaBarCoverage(tt, 1), heights(lp.l); !barsWithin(got, want, 0.6) {
		t.Fatalf("bars at %.1f, want %.1f (bass 1, mids 0.5, highs 0)", got, want)
	}
	n = barsPaintedAlone{}

	// The levels change with every frame, and the bars with them.
	steps := []levels.Levels{{0, 1, 0.5}, {0.25, 0.25, 1}, {1, 0, 0}, {0, 0, 0}, {1, 1, 1}}
	for _, l := range steps {
		lp.set(lp.ok, l)
		frame60(tt)
		if got, want := mediaBarCoverage(tt, 1), heights(l); !barsWithin(got, want, 0.6) {
			t.Errorf("levels %v: bars at %.1f, want %.1f", l, got, want)
		}
	}
	if n.builds != 0 || n.whole != 0 {
		t.Errorf("following the levels built the view %d times and painted the page whole %d times, want 0 and 0", n.builds, n.whole)
	}
	if !framePending(tt) {
		t.Error("bars that follow the audio ask for no further frames")
	}
	// They are asked the time of the frame they paint.
	for i := 1; i < len(lp.asked); i++ {
		if d := lp.asked[i].Sub(lp.asked[i-1]); d < 0 || d > 100*time.Millisecond {
			t.Fatalf("levels asked at %v then %v", lp.asked[i-1], lp.asked[i])
		}
	}
}

// With no levels (no source, or none for what is heard) the bars move on
// their own as they always did; if the levels run out they carry on from
// where they stood, and when they return the bars follow them again, never
// jumping.
func TestEqualiserBarsMoveOnTheirOwnWithoutLevelsAndEaseBetween(t *testing.T) {
	_, stop := ProbeFrames(true) // a GPU draws the window: the bars are painted at 60 a second
	t.Cleanup(stop)
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	for name, p := range map[string]*MotionPolicy{
		"no policy":   nil,
		"no source":   NewMotionPolicy(nil, nil, MotionOptions{}),
		"none for it": newLevelsPolicy(t).MotionPolicy,
	} {
		tt := ui.NewTester((&mediaEqApp{playing: true, p: p}).view, 60, 40)
		tt.Frame()
		first := mediaBarHeights(tt)
		moved := false
		for range 20 {
			tt.Advance(100 * time.Millisecond)
			moved = moved || mediaBarHeights(tt) != first
		}
		if !moved {
			t.Errorf("%s: the bars stand still while playing", name)
		}
	}

	lp := newLevelsPolicy(t)
	lp.set(true, levels.Levels{1, 1, 1})
	tt := ui.NewTester((&mediaEqApp{playing: true, p: lp.MotionPolicy}).view, 60, 40)
	tt.Frame()
	frame60(tt)
	if got := mediaBarCoverage(tt, 1); !barsWithin(got, [3]float64{12, 12, 12}, 0.6) {
		t.Fatalf("bars at %.1f with every band at 1, want 12", got)
	}
	// The levels run out: the bars leave where they stood for their own
	// movement over eqSettle, a step of no more than a frame's share at a time.
	lp.set(false, lp.l)
	tt.Frame() // paints the change, as a build did: the bars start from where they stood
	prev := mediaBarCoverage(tt, 1)
	for at := time.Duration(0); at < eqSettle+100*time.Millisecond; at += time.Second / 60 {
		frame60(tt)
		cur := mediaBarCoverage(tt, 1)
		for i := range cur {
			if math.Abs(cur[i]-prev[i]) > 2 {
				t.Fatalf("bar %d jumped from %.1f to %.1f when the levels ran out", i, prev[i], cur[i])
			}
		}
		prev = cur
	}
	// And they return: the bars follow them again.
	lp.set(true, levels.Levels{0, 0, 0})
	for at := time.Duration(0); at < eqSettle+100*time.Millisecond; at += time.Second / 60 {
		frame60(tt)
	}
	if got := mediaBarCoverage(tt, 1); !barsWithin(got, heights(levels.Levels{}), 0.6) {
		t.Errorf("bars at %.1f after the levels returned at 0, want %.1f", got, heights(levels.Levels{}))
	}
}

// A bar that is not playing, still, or under a page is never driven by the
// levels: paused bars lie dropped, and covered or reduced ones stand at rest.
func TestEqualiserBarsIgnoreTheLevelsWhenNotMoving(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	lp := newLevelsPolicy(t)
	lp.set(true, levels.Levels{1, 0, 1})
	floor := [3]float64{eqFloor * eqHeight, eqFloor * eqHeight, eqFloor * eqHeight}
	rest := [3]float64{}
	for i, b := range eqBars {
		rest[i] = eqHeight * float64(b.rest)
	}

	tt := ui.NewTester((&mediaEqApp{playing: false, p: lp.MotionPolicy}).view, 60, 40)
	tt.Frame()
	tt.Advance(time.Second)
	if got := mediaBarCoverage(tt, 1); !barsWithin(got, floor, 0.6) {
		t.Errorf("paused bars at %.1f, want the stubs %.1f", got, floor)
	}
	if framePending(tt) {
		t.Error("paused bars ask for frames")
	}

	release := lp.Cover()
	tt = ui.NewTester((&mediaEqApp{playing: true, p: lp.MotionPolicy}).view, 60, 40)
	tt.Frame()
	tt.Advance(time.Second)
	if got := mediaBarCoverage(tt, 1); !barsWithin(got, rest, 0.6) {
		t.Errorf("covered bars at %.1f, want rest %.1f", got, rest)
	}
	if framePending(tt) {
		t.Error("covered bars ask for frames")
	}
	release()

	theme.SetReducedMotion(true)
	defer theme.SetReducedMotion(false)
	tt = ui.NewTester((&mediaEqApp{playing: true, p: lp.MotionPolicy}).view, 60, 40)
	tt.Frame()
	tt.Advance(time.Second)
	if got := mediaBarCoverage(tt, 1); !barsWithin(got, rest, 0.6) {
		t.Errorf("bars under reduced motion at %.1f, want rest %.1f", got, rest)
	}
}

// Bars that are first painted while the levels are known start there, and do
// not rise from nothing each time a row is built.
func TestEqualiserBarsStartAtTheLevelsWhenFirstPainted(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	lp := newLevelsPolicy(t)
	lp.set(true, levels.Levels{1, 0, 1})
	tt := ui.NewTester((&mediaEqApp{playing: true, p: lp.MotionPolicy}).view, 60, 40)
	tt.Frame()
	if got, want := mediaBarCoverage(tt, 1), heights(lp.l); !barsWithin(got, want, 0.6) {
		t.Errorf("first frame at %.1f, want %.1f", got, want)
	}
}

// Before there is sound (the track loading, its first levels on their way)
// the bars wait: low, level and still, not moving on their own. They keep
// asking for frames, so the first levels, which come without a build, are
// followed the moment they arrive.
func TestEqualiserBarsWaitForSound(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	lp := newLevelsPolicy(t)
	lp.none = HeardNothing
	tt := ui.NewTester((&mediaEqApp{playing: true, p: lp.MotionPolicy}).view, 60, 40)
	tt.Frame()
	tt.Advance(eqSettle + 100*time.Millisecond)
	low := [3]float64{eqHeight * eqLowest, eqHeight * eqLowest, eqHeight * eqLowest}
	first := mediaBarCoverage(tt, 1)
	if !barsWithin(first, low, 0.6) {
		t.Fatalf("waiting bars at %.1f, want %.1f", first, low)
	}
	for range 20 {
		tt.Advance(100 * time.Millisecond)
		if got := mediaBarCoverage(tt, 1); !barsWithin(got, first, 0.1) {
			t.Fatalf("waiting bars moved from %.1f to %.1f", first, got)
		}
	}
	if !framePending(tt) {
		t.Fatal("waiting bars ask for no frame, so arriving levels would go unseen")
	}
	lp.set(true, levels.Levels{1, 0.5, 1})
	for at := time.Duration(0); at < eqSettle+100*time.Millisecond; at += time.Second / 60 {
		frame60(tt)
	}
	if got, want := mediaBarCoverage(tt, 1), heights(lp.l); !barsWithin(got, want, 0.6) {
		t.Errorf("bars at %.1f once the levels arrived, want %.1f", got, want)
	}
}

func TestEqMeteredMapsLoudnessToHeight(t *testing.T) {
	for _, c := range []struct{ in, want float32 }{{0, eqLowest}, {1, 1}, {0.5, (eqLowest + 1) / 2}, {-1, eqLowest}, {2, 1}} {
		if got := eqMetered(c.in); math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("eqMetered(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
