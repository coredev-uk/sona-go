package kit

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// mediaRefresh is a 60 Hz display's frame, the step of the clock below.
const mediaRefresh = 16700 * time.Microsecond

// frame60 moves a tester on by one 60 Hz frame. Advance ends with a frame that
// moves the clock on by the tester's own refresh (16 ms) more, so a step of d
// takes d + 16 ms: 16.7 ms is the next frame of a 60 Hz rate (Painter.AnimationFrameRate).
func frame60(tt *ui.Tester) { tt.Advance(700 * time.Microsecond) }

// mediaPlay runs d of the window's time in steps of one refresh, giving the
// decoder goroutine a moment of real time in each (the Tester's clock does not
// wait for it), and returns the colours the cover's centre showed and how many
// times the view was built.
func mediaPlay(tt *ui.Tester, a *mediaCoverApp, at func() color.RGBA, d time.Duration) (seen map[color.RGBA]int, builds int) {
	seen = map[color.RGBA]int{}
	before := a.builds
	for range int(d / mediaRefresh) {
		frame60(tt)
		a.e.pump()
		time.Sleep(time.Millisecond)
		seen[at()]++
	}
	return seen, a.builds - before
}

// TestMotionCoverPaintsItsFramesWithoutBuildingTheView: the GIF's frames last
// 100 ms, which is ten a second, and each of them paints the cover again;
// none builds the view (a ui.Video did, ten builds a second) or lays it out.
func TestMotionCoverPaintsItsFramesWithoutBuildingTheView(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Advance(motionFade + 50*time.Millisecond) // the fade-in, which animates the view
	centre := func() color.RGBA { return at(tt, 60, 60) }

	seen, builds := mediaPlay(tt, a, centre, time.Second)
	t.Logf("%d builds in a second of a 10 fps video", builds)
	if builds > 2 {
		t.Errorf("%d builds in a second of a 10 fps video, want at most 2", builds)
	}
	var red, blue int
	for c, n := range seen {
		switch {
		case near(c, mediaGifRed):
			red += n
		case near(c, mediaGifBlue):
			blue += n
		}
	}
	// Each picture lasts 100 ms of the second's 59 refreshes: about 6 of each.
	if red < 3 || blue < 3 {
		t.Errorf("the picture showed red in %d refreshes and blue in %d: %v", red, blue, seen)
	}
}

// TestMotionCoverStandsStillWhilePausedAndPlaysOnAgain: a cover that is
// covered, or whose window is hidden, asks for no frames, and goes on when it
// shows again.
func TestMotionCoverStandsStillWhilePausedAndPlaysOnAgain(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Advance(motionFade + 50*time.Millisecond)
	centre := func() color.RGBA { return at(tt, 60, 60) }
	if seen, _ := mediaPlay(tt, a, centre, 400*time.Millisecond); len(seen) < 2 {
		t.Fatalf("the video does not move: %v", seen)
	}

	release := e.p.Cover()
	e.pump()
	tt.Frame() // the view says the page is covered
	seen, builds := mediaPlay(tt, a, centre, time.Second)
	if len(seen) != 1 || builds != 0 {
		t.Errorf("covered: %d pictures and %d builds in a second, want one picture and no builds: %v", len(seen), builds, seen)
	}

	release()
	e.pump()
	tt.Frame()
	if seen, builds := mediaPlay(tt, a, centre, time.Second); len(seen) < 2 || builds > 2 {
		t.Errorf("uncovered: %d pictures and %d builds in a second, want the video to move again with at most 2 builds: %v", len(seen), builds, seen)
	}

	e.p.SetVisible(false)
	e.pump()
	tt.Frame()
	if seen, builds := mediaPlay(tt, a, centre, time.Second); len(seen) != 1 || builds != 0 {
		t.Errorf("hidden: %d pictures and %d builds in a second, want one picture and no builds: %v", len(seen), builds, seen)
	}
}

// TestMotionCoverStopsAtReducedMotion: the desktop asks for less motion while
// the video plays: the still replaces it and nothing asks for a frame.
func TestMotionCoverStopsAtReducedMotion(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Advance(motionFade + 50*time.Millisecond)
	centre := func() color.RGBA { return at(tt, 60, 60) }
	if seen, _ := mediaPlay(tt, a, centre, 400*time.Millisecond); len(seen) < 2 {
		t.Fatalf("the video does not move: %v", seen)
	}

	theme.SetReducedMotion(true)
	tt.Frame()
	e.pump() // the decoder goes, and the video's layer with it
	tt.Frame()
	seen, builds := mediaPlay(tt, a, centre, time.Second)
	if builds != 0 {
		t.Errorf("%d builds in a second of reduced motion", builds)
	}
	for c := range seen {
		if near(c, mediaGifRed) || near(c, mediaGifBlue) {
			t.Errorf("the video still shows under reduced motion: %v", c)
		}
	}
}

// shotTester is a Tester that paints the element it shows again on every
// frame: a Draw does not follow what it reads, and these tests move the clock
// it paints from (a variable) between frames.
type shotTester struct {
	*ui.Tester
	box *ui.Element
}

// newShot is ui.NewTester of view, whose element *box is the one painted from
// the test's clock (the view gives it with Ref).
func newShot(box *ui.Element, view func(), w, h float32) *shotTester {
	return &shotTester{Tester: ui.NewTester(view, w, h), box: box}
}

// Frame paints the box again, and runs a frame.
func (s *shotTester) Frame() {
	s.box.Repaint()
	s.Tester.Frame()
}

// Advance paints the box again, and moves the clock on.
func (s *shotTester) Advance(d time.Duration) {
	s.box.Repaint()
	s.Tester.Advance(d)
}
