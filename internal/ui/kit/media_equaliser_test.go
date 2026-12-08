package kit

import (
	"bytes"
	"fmt"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

func TestEqLevelEasesBetweenLowestAndFull(t *testing.T) {
	near := func(got, want float32) bool { return got-want < 0.001 && want-got < 0.001 }
	for _, b := range eqBars {
		p := b.period
		for _, w := range []struct {
			at    time.Duration
			scale float32
		}{
			{0, eqLowest},
			{p / 2, 1},
			{p, eqLowest}, // the cycle repeats
			{p / 4, (eqLowest + 1) / 2},
			{3 * p / 4, (eqLowest + 1) / 2},
			{-p / 2, 1},
			{37*p + p/2, 1},
		} {
			if got := eqLevel(p, w.at); !near(got, w.scale) {
				t.Errorf("period %v: eqLevel(%v) = %v, want %v", p, w.at, got, w.scale)
			}
		}
		// Rising to the half, falling after it, never lower than eqLowest nor
		// higher than 1, and never a jump of more than 6% of the full height in a
		// 60 Hz frame: moving, not stepping. It is quick through the middle
		// and slow at the turns.
		const frame = time.Second / 60
		prev, fastest, turning := eqLevel(p, 0), float32(0), float32(0)
		middle := float32(0)
		for at := frame; at <= p; at += frame {
			l := eqLevel(p, at)
			if (at <= p/2) != (l >= prev) && !near(l, prev) {
				t.Errorf("period %v: eqLevel is %v then %v at %v, not rising then falling", p, prev, l, at)
			}
			if l < eqLowest-0.001 || l > 1.001 {
				t.Errorf("period %v: eqLevel(%v) = %v, outside %v to 1", p, at, l, eqLowest)
			}
			d := l - prev
			if d < 0 {
				d = -d
			}
			if d > 0.06 {
				t.Errorf("period %v: eqLevel jumps %v in a frame at %v", p, d, at)
			}
			fastest = max(fastest, d)
			if u := float64(at) / float64(p); u <= 0.1 || u >= 0.9 || (u >= 0.4 && u <= 0.6) { // turning at the bottom or the top
				turning = max(turning, d)
			} else if (u >= 0.15 && u <= 0.35) || (u >= 0.65 && u <= 0.85) { // a stroke's middle
				middle = max(middle, d)
			}
			prev = l
		}
		if fastest < 0.04 || turning > fastest/2 || middle < 0.95*fastest {
			t.Errorf("period %v: %v of the range a frame at the quickest, %v at the turns, %v in the middle: want quick through the middle and slow at the turns", p, fastest, turning, middle)
		}
	}
}

// The bars' periods are each between 0.7 and 1.2 s and none divides another,
// so the three drift in and out of step and the pattern does not visibly
// repeat.
func TestEqBarsHaveTheirOwnPeriods(t *testing.T) {
	for i, a := range eqBars {
		if a.period < 700*time.Millisecond || a.period > 1200*time.Millisecond {
			t.Errorf("bar %d: period %v, want 0.7 to 1.2 s", i, a.period)
		}
		for j, b := range eqBars {
			if i != j && a.period%b.period == 0 {
				t.Errorf("bar %d's period %v is a multiple of bar %d's, %v", i, a.period, j, b.period)
			}
		}
	}
}

type mediaEqApp struct {
	playing bool
	p       *MotionPolicy
	sig     *ui.Signal[bool] // playing, which the bars follow
}

func (a *mediaEqApp) view() {
	theme.Apply()
	a.sig = ui.NewSignal(a.playing)
	ui.Box().Style(style.Padding(10)).Children(func() {
		EqualiserBars(a.sig, a.p)
	})
}

// setPlaying plays or pauses the track.
func (a *mediaEqApp) setPlaying(on bool) {
	a.playing = on
	a.sig.Set(on)
}

// mediaBarHeights are the amber pixels in each bar's column, from the bottom.
func mediaBarHeights(tt *ui.Tester) [3]int {
	amber := theme.C("amber")
	var h [3]int
	img := tt.Image()
	for i := range h {
		x := 10 + i*(eqBarW+eqGap) + 1
		for y := 0; y < 40; y++ {
			c := img.RGBAAt(x, y)
			if c.R == amber.R && c.G == amber.G && c.B == amber.B {
				h[i]++
			}
		}
	}
	return h
}

// mediaBarCoverage is how tall each bar is in device pixels, partly covered
// pixels counted by how much of them is amber: a top edge that sits between
// two pixels is a fraction, not a whole number.
func mediaBarCoverage(tt *ui.Tester, scale float64) [3]float64 {
	amber := theme.C("amber")
	img := tt.Image()
	bg := img.RGBAAt(0, 0)
	span := float64(bg.B) - float64(amber.B)
	var h [3]float64
	for i := range h {
		x := int((10 + float64(i)*(eqBarW+eqGap) + eqBarW/2) * scale)
		for y := 0; y < int(40*scale); y++ {
			h[i] += min(max((float64(bg.B)-float64(img.RGBAAt(x, y).B))/span, 0), 1)
		}
	}
	return h
}

// Paused, the bars lie dropped to 2 DIP stubs; playing under reduced motion
// they stand still at 60, 100 and 40% of 12 DIPs. Neither moves.
func TestEqualiserBarsAreStillWhenPausedOrReduced(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	for _, w := range []struct {
		playing, reduced bool
		name             string
		want             [][3]int // any of: exact pixel heights are Linux's rasteriser (as the goldens are)
	}{
		{false, false, "Paused", [][3]int{{2, 2, 2}}},
		{true, true, "Now playing", [][3]int{{7, 12, 5}, {8, 12, 5}, {7, 12, 4}}},
	} {
		theme.SetReducedMotion(w.reduced)
		tt := ui.NewTester((&mediaEqApp{playing: w.playing}).view, 60, 40)
		tt.Frame()
		if _, ok := tt.Find(w.name); !ok {
			t.Errorf("playing=%v: not named %s", w.playing, w.name)
		}
		h := mediaBarHeights(tt)
		if runtime.GOOS == "linux" && !slices.Contains(w.want, h) {
			t.Errorf("playing=%v reduced=%v: bar heights %v, want about %v", w.playing, w.reduced, h, w.want[0])
		}
		tt.Advance(time.Second)
		tt.Frame()
		if got := mediaBarHeights(tt); got != h {
			t.Errorf("playing=%v reduced=%v: a still equaliser moved: %v then %v", w.playing, w.reduced, h, got)
		}
	}
	theme.SetReducedMotion(false)
}

// Pausing drops the bars from where they stood to their stubs over
// eqSettle, falling every frame and never jumping, and then the glyph asks
// for no more frames. Playing again lifts them from the stubs, not from a
// jump to wherever the cycle is.
func TestEqualiserBarsDropWhenPausedAndRiseWhenPlayed(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	a := &mediaEqApp{playing: true}
	tt := ui.NewTester(a.view, 60, 40)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	before := mediaBarCoverage(tt, 1)
	const floor = eqFloor * eqHeight

	a.setPlaying(false)
	tt.Frame()
	prev := mediaBarCoverage(tt, 1)
	for i := range prev {
		if math.Abs(prev[i]-before[i]) > 0.9 {
			t.Errorf("bar %d jumped from %.1f to %.1f as the track paused", i, before[i], prev[i])
		}
	}
	for at := time.Duration(0); at < eqSettle; at += time.Second / 60 {
		frame60(tt)
		cov := mediaBarCoverage(tt, 1)
		for i := range cov {
			if cov[i] > prev[i]+0.05 {
				t.Errorf("bar %d rose from %.2f to %.2f while dropping", i, prev[i], cov[i])
			}
		}
		prev = cov
	}
	tt.Advance(eqSettle)
	for i, h := range mediaBarCoverage(tt, 1) {
		if math.Abs(h-floor) > 0.5 {
			t.Errorf("bar %d settled at %.1f pixels, want the %v DIP stub", i, h, floor)
		}
	}
	if framePending(tt) {
		t.Error("dropped bars still ask for frames")
	}

	a.setPlaying(true)
	tt.Frame()
	for i, h := range mediaBarCoverage(tt, 1) {
		if math.Abs(h-floor) > 0.9 {
			t.Errorf("bar %d jumped to %.1f pixels as the track played again, want it to rise from the stub", i, h)
		}
	}
	tt.Advance(eqSettle + time.Second/2)
	for i, h := range mediaBarCoverage(tt, 1) {
		if h < eqLowest*eqHeight-0.5 {
			t.Errorf("bar %d is %.1f pixels after playing again, want it back in its movement", i, h)
		}
	}
}

// barsPaintedAlone counts what a page around the bars builds and paints
// whole, over the seconds the bars play: a frame that paints the bars again
// alone builds nothing and runs none of the page's own Draw callbacks.
type barsPaintedAlone struct{ builds, whole int }

func TestEqualiserBarsMoveSmoothlyByPaintingThemselvesAlone(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	// At 1x the short bar's top travels a few pixels in half a second: a top
	// edge rounded to whole pixels moves a handful of times a second and
	// reads as stutter at any frame rate. The edge must move by fractions of
	// a pixel instead, so that every frame is a new picture, at 1x and at 2x.
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("scale %v", scale), func(t *testing.T) {
			// A GPU draws the window: the bars ask for 60 frames a second (a
			// tester draws in memory, where they ask for 30).
			_, stop := ProbeFrames(true)
			t.Cleanup(stop)
			a := &mediaEqApp{playing: true}
			var n barsPaintedAlone
			tt := ui.NewTester(func() {
				n.builds++
				a.view()
				ui.Box().Key("page").Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Style(style.Width(1), style.Height(1)).Draw(func(*ui.Painter, ui.Rect) { n.whole++ })
			}, 60, 40)
			tt.SetScale(scale)
			tt.Frame()
			if _, ok := tt.Find("Now playing"); !ok {
				t.Error("not named Now playing")
			}
			n = barsPaintedAlone{}
			s := float64(scale)
			const frames = 120 // two seconds at 60 Hz, with no frame asked for from outside
			changes, fractional := 0, 0
			prevPix := append([]byte(nil), tt.Image().Pix...)
			prev := mediaBarCoverage(tt, s)
			lowest, highest := prev, prev
			var widest float64
			for range frames {
				frame60(tt)
				if pix := tt.Image().Pix; !bytes.Equal(pix, prevPix) {
					changes++
					prevPix = append(prevPix[:0], pix...)
				}
				cov := mediaBarCoverage(tt, s)
				for i := range cov {
					if f := cov[i] - math.Floor(cov[i]); f > 0.1 && f < 0.9 {
						fractional++
					}
					widest = max(widest, math.Abs(cov[i]-prev[i]))
					lowest[i], highest[i] = min(lowest[i], cov[i]), max(highest[i], cov[i])
				}
				prev = cov
			}
			if n.builds != 0 || n.whole != 0 {
				t.Errorf("playing bars built the view %d times and painted the page whole %d times in two seconds, want 0 and 0", n.builds, n.whole)
			}
			if changes < frames*9/10 {
				t.Errorf("%d new pictures in %d frames, want one nearly every frame: the bars are stepping", changes, frames)
			}
			if fractional < frames {
				t.Errorf("a bar's top edge sat between two pixels %d times in %d bar-frames, want it to move by fractions of a pixel", fractional, 3*frames)
			}
			// 0.9 DIPs is the most a bar travels in a 60 Hz frame.
			if widest > 0.9*s {
				t.Errorf("a top edge moved %.2f device pixels in one frame, want at most %.2f", widest, 0.9*s)
			}
			for i := range lowest {
				if lowest[i] > 0.35*eqHeight*s || highest[i] < 0.95*eqHeight*s {
					t.Errorf("bar %d went only from %.1f to %.1f device pixels, want about %.1f to %.1f", i, lowest[i], highest[i], eqLowest*eqHeight*s, eqHeight*s)
				}
			}
		})
	}
}

func TestEqualiserBarsCostNoFramesWhenPausedOrReduced(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	for _, reduced := range []bool{false, true} {
		theme.SetReducedMotion(reduced)
		a := &mediaEqApp{playing: reduced} // reduced motion: playing, but still
		var n barsPaintedAlone
		tt := ui.NewTester(func() {
			n.builds++
			a.view()
			ui.Box().Key("page").Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Style(style.Width(1), style.Height(1)).Draw(func(*ui.Painter, ui.Rect) { n.whole++ })
		}, 60, 40)
		tt.Frame()
		n = barsPaintedAlone{}
		tt.Advance(2 * time.Second)
		if n != (barsPaintedAlone{}) || framePending(tt) {
			t.Errorf("reduced=%v playing=%v: a still glyph drew frames: %+v", reduced, a.playing, n)
		}
	}
	theme.SetReducedMotion(false)
}

func TestEqualiserBarsStopWhenCoveredOrMotionIsReduced(t *testing.T) {
	e := newMediaMotionEnv(t)
	a := &mediaEqApp{playing: true, p: e.p}
	tt := ui.NewTester(a.view, 60, 40)
	moves := func() bool {
		tt.Frame()
		first := mediaBarHeights(tt)
		for range 20 {
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
			if mediaBarHeights(tt) != first {
				return true
			}
		}
		return false
	}
	if !moves() {
		t.Fatal("the bars do not move while playing")
	}
	release := e.p.Cover()
	e.mt.run(t, 0) // the policy wakes what follows it through its Poster
	if moves() {
		t.Error("the bars move under Now Playing")
	}
	release()
	e.mt.run(t, 0)
	if !moves() {
		t.Error("the bars did not resume")
	}
	theme.SetReducedMotion(true)
	defer theme.SetReducedMotion(false)
	if moves() {
		t.Error("the bars move under reduced motion")
	}
}
