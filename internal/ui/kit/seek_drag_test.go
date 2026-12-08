package kit

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// seekOver is a SeekDrag over a 100 s song that plays or not, at live, which
// records the commits.
func seekOver(playing bool, live func() time.Duration, commits *[]time.Duration, visible ...func() bool) *SeekDrag {
	var shows func() bool
	if len(visible) > 0 {
		shows = visible[0]
	}
	return NewSeekDrag(SeekOpts{
		Visible: shows,
		Playing: func() bool { return playing },
		Length:  func() time.Duration { return seekAppDur },
		Live:    live,
		Commit:  func(to time.Duration) { *commits = append(*commits, to) },
	})
}

func TestSeekDragShowsTheDraggedPositionAndCommitsOnceOnRelease(t *testing.T) {
	var d *SeekDrag
	var commits []time.Duration
	live := 10 * time.Second
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40)).Children(func() {
			d = seekOver(false, func() time.Duration { return live }, &commits)
			d.Slider(SliderOpts{A11yLabel: "Seek", Width: 200})
		})
	}, 400, 300)
	tt.Frame()
	if shown := d.Pos(); shown != live || d.Active() {
		t.Fatalf("idle: shown %v active %v, want the live position", shown, d.Active())
	}
	tt.Press(ui.Point{X: 60, Y: 48}, 0)
	tt.MoveTo(ui.Point{X: 120, Y: 48})
	tt.Frame()
	if shown := d.Pos(); !d.Active() || shown == live {
		t.Errorf("while dragging: active %v shown %v, want the dragged position", d.Active(), shown)
	}
	if len(commits) != 0 {
		t.Fatalf("%d commits while the pointer is held", len(commits))
	}
	tt.Release(ui.Point{X: 120, Y: 48})
	tt.Frame()
	tt.Frame()
	if len(commits) != 1 {
		t.Fatalf("%d commits after the release, want 1", len(commits))
	}
	if want := time.Duration(d.value.Peek() * float64(time.Second)); commits[0] != want || want == live {
		t.Errorf("committed %v, want the slider's %v (moved from %v)", commits[0], want, live)
	}
	if d.Active() {
		t.Error("still dragging after the commit")
	}
}

func TestSeekDragCommitsAKeyboardMoveOnce(t *testing.T) {
	var d *SeekDrag
	var commits []time.Duration
	live := 20 * time.Second
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(40)).Children(func() {
			d = seekOver(false, func() time.Duration { return live }, &commits)
			d.Slider(SliderOpts{A11yLabel: "Seek", Step: 5, Width: 200})
		})
	}, 400, 300)
	tt.Frame()
	tt.SetFocused(true)
	tt.Key(0, ui.KeyTab) // onto the slider
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Frame()
	if len(commits) != 1 {
		t.Fatalf("%d commits after one arrow key, want 1", len(commits))
	}
	if want := live + 5*time.Second; commits[0] != want {
		t.Errorf("committed %v from %v, want the moved value %v", commits[0], live, want)
	}
	tt.Frame()
	if len(commits) != 1 || d.Active() {
		t.Errorf("the commit repeated or the drag stayed active: %d commits, active %v", len(commits), d.Active())
	}
}

// seekApp is a slider over a 100 s song whose position starts at start and
// goes on with the window's clock, and counts how often what shows the
// position's text runs.
type seekApp struct {
	drag     *SeekDrag
	win      *ui.Context
	t0       time.Time
	playing  bool
	dragging bool
	visible  *ui.Signal[bool] // nil: always
	start    time.Duration    // the song's position at t0
	builds   int
}

const seekAppDur = 100 * time.Second

// live is the song's position now.
func (a *seekApp) live() time.Duration { return a.start + a.win.Now().Sub(a.t0) }

func (a *seekApp) view() {
	theme.Apply()
	a.win = ui.Current()
	a.t0 = a.win.Now()
	var commits []time.Duration
	var shows []func() bool
	if a.visible != nil {
		shows = append(shows, a.visible.Get)
	}
	a.drag = seekOver(a.playing, a.live, &commits, shows...)
	ui.Column().Style(s.Padding(10)).Children(func() {
		a.drag.Slider(SliderOpts{Width: 300, Range: theme.C("amber")})
		ui.Text(func() string {
			a.builds++
			return a.drag.Pos().String()
		})
	})
}

// seekFill is how much of the slider's centre row is amber, in device pixels,
// partly covered pixels counted by their saturation.
func seekFill(tt *ui.Tester, scale float64) float64 {
	img := tt.Image()
	amber := theme.C("amber")
	satAmber := float64(max(amber.R, amber.G, amber.B) - min(amber.R, amber.G, amber.B))
	y := int(18 * scale) // 10 DIP of padding and half of the 16 high slider
	var sum float64
	for x := 0; x < img.Bounds().Dx(); x++ {
		c := img.RGBAAt(x, y)
		sum += min(float64(max(c.R, c.G, c.B)-min(c.R, c.G, c.B))/satAmber, 1)
	}
	return sum
}

func TestPlayheadMovesTheFillBetweenBuilds(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	for _, scale := range []float32{1, 2} {
		a := &seekApp{playing: true, start: 20 * time.Second}
		tt := ui.NewTester(a.view, 340, 40)
		tt.SetScale(scale)
		tt.Frame()
		tt.Advance(time.Second) // what the first frames set going has run out
		tt.Frame()
		a.builds = 0
		prev, first := seekFill(tt, float64(scale)), seekFill(tt, float64(scale))
		changed, widest := 0, 0.0
		// 62 frames of 16 ms: a second. Software drawing (the Tester's) asks
		// for 30 frames a second, so every other frame paints the fill, and
		// a fill that grows 0.05 device pixels a frame changes a pixel's
		// 8-bit coverage in one of three or four.
		for range 62 {
			tt.Frame()
			f := seekFill(tt, float64(scale))
			if f > prev+0.001 {
				changed++
			}
			widest = max(widest, f-prev)
			prev = f
		}
		// 288 DIP of track in 100 s: 2.88 DIP a second, a 4 DIP step (the
		// old 250 ms tick was 0.7 of one) is a pixel at 1x.
		want := 288.0 / 100 * float64(scale)
		if math.Abs(prev-first-want) > 0.15*want+0.3 {
			t.Errorf("scale %v: the fill grew %.2f device pixels in a second, want about %.2f", scale, prev-first, want)
		}
		if changed < 14 {
			t.Errorf("scale %v: the fill changed in %d of 62 frames: it moves in steps", scale, changed)
		}
		if widest > 0.2*want+0.3 {
			t.Errorf("scale %v: the fill grew %.2f device pixels in one frame, want about %.2f", scale, widest, want/30)
		}
		if a.builds > 2 {
			t.Errorf("scale %v: the position's text was made again %d times in 62 frames", scale, a.builds)
		}
	}
}

func TestPlayheadAsksForFramesOnlyWhileItMoves(t *testing.T) {
	// painted is how many frames a second of a bar painted: the Tester's
	// frames with nothing to do count none.
	painted := func(a *seekApp) int {
		tt := ui.NewTester(a.view, 340, 40)
		tt.Frame()
		tt.Advance(time.Second)
		if a.dragging {
			a.drag.active.Set(true)
			tt.Frame()
		}
		before := tt.Stats().Frames
		for range 20 {
			tt.Advance(50 * time.Millisecond)
		}
		return tt.Stats().Frames - before
	}
	// A bar that follows the clock is painted 30 times a second; the text
	// beside it changes once a second.
	if n := painted(&seekApp{playing: true}); n < 20 {
		t.Errorf("a playing song's bar was painted in %d frames of a second", n)
	}
	if n := painted(&seekApp{}); n > 3 {
		t.Errorf("a paused song's bar was painted in %d frames of a second", n)
	}
	a := &seekApp{playing: true}
	theme.SetReducedMotion(true)
	defer theme.SetReducedMotion(false)
	if n := painted(a); n > 6 {
		t.Errorf("a bar under reduced motion was painted in %d frames of a second", n)
	}
	// A bar being dragged shows the pointer's value, not the clock's.
	b := &seekApp{playing: true, dragging: true}
	theme.SetReducedMotion(false)
	if n := painted(b); n > 3 {
		t.Errorf("a bar being dragged was painted in %d frames of a second", n)
	}
}

// The text beside the bar is made again when the second it shows changes,
// not four times a second.
func TestTickBuildsAgainAtEachSecond(t *testing.T) {
	a := &seekApp{playing: true, start: 20400 * time.Millisecond}
	tt := ui.NewTester(a.view, 340, 40)
	a.builds = 0
	var at []time.Duration
	for a.win.Now().Sub(a.t0) <= 3*time.Second {
		before := a.builds
		tt.Frame()
		if a.builds != before {
			at = append(at, a.win.Now().Sub(a.t0))
		}
	}
	// The clock reads 21, 22 and 23 s after 600, 1600 and 2600 ms.
	if len(at) != 3 {
		t.Fatalf("made at %v in three seconds, want at each second boundary: three times", at)
	}
	for i, want := range []time.Duration{600, 1600, 2600} {
		if d := at[i] - want*time.Millisecond; d < 0 || d > 40*time.Millisecond {
			t.Errorf("text %d made at %v, want just after %v ms", i, at[i], want)
		}
	}
}

// A window that does not show arms no second timer for its seek bar, and the
// bar shows the clock's position as soon as the window shows again.
func TestSeekBarArmsNoTimerWhileTheWindowIsHidden(t *testing.T) {
	a := &seekApp{playing: true, visible: ui.NewSignal(true)}
	tt := ui.NewTester(a.view, 340, 40)
	tt.Frame()
	if tt.Timers() == 0 {
		t.Fatal("a playing bar in a shown window has no second timer")
	}
	a.visible.Set(false)
	tt.Frame()
	a.builds = 0
	// (The Tester paints a hidden window's bar; a real one does not.) No
	// second passes through the bar's text while hidden.
	tt.Advance(5 * time.Second)
	if a.builds != 0 {
		t.Fatalf("the position's text was made %d times while the window is hidden", a.builds)
	}
	a.builds = 0
	a.visible.Set(true)
	tt.Frame()
	if a.builds == 0 {
		t.Error("the position was not shown again as the window showed")
	}
	tt.Advance(2 * time.Second)
	if a.builds < 2 {
		t.Errorf("the second timer did not run again once the window showed: %d", a.builds)
	}
}
