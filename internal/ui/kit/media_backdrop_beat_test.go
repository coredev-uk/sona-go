package kit

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// edgeArt is an art source whose backdrop is a grey picture, dark up to the
// edge of its 12th (or 8th) pixel of 16 and light after it, across (columns)
// or down (rows): where that edge lies in the window shows how the wash is
// posed, to a fraction of a pixel.
type edgeArt struct {
	*fakeArt
	at   int
	rows bool
}

func (e edgeArt) Backdrop(context.Context, string) ([]byte, error) {
	img := image.NewGray(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if v := map[bool]int{false: x, true: y}[e.rows]; v >= e.at {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 100})
	return b.Bytes(), err
}

// beatApp is a wash of the edge picture, 200 DIPs square, with a page around
// it that counts its builds and whole paints.
type beatApp struct {
	l             *ArtLoader
	opts          BackdropOpts
	builds, whole int
	held          int // paints of what the wash holds
}

func (a *beatApp) view() {
	a.builds++
	theme.Apply()
	Backdrop(a.l, a.opts, func() {
		ui.Box().Key("held").Style(style.Width(10), style.Height(10)).Draw(func(*ui.Painter, ui.Rect) { a.held++ })
	}).Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Style(style.Width(200), style.Height(200))
	ui.Box().Key("page").Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Style(style.Width(1), style.Height(1)).Draw(func(*ui.Painter, ui.Rect) { a.whole++ })
}

// beatRig is a wash on a GPU's window (ProbeFrames) whose picture has
// decoded and faded in, and the policy that says what is heard.
func beatRig(t *testing.T, art edgeArt, set ...func(*BackdropOpts)) (*beatApp, *ui.Tester, *levelsPolicy, *FrameProbe) {
	t.Helper()
	theme.SetMode(theme.ModeLight)
	t.Cleanup(func() {
		theme.SetMode(theme.ModeSystem)
		theme.SetReducedMotion(false)
		theme.SetReduceEffects(false)
	})
	probe, stop := ProbeFrames(true)
	t.Cleanup(stop)
	lp := newLevelsPolicy(t)
	mt := newMainThread()
	art.fakeArt = &fakeArt{}
	a := &beatApp{l: newArtLoader(art, mt.post, 2), opts: BackdropOpts{Src: "/art/k1/backdrop.jpg", Tone: ToneGround, Scrim: 0.01, Beat: lp.MotionPolicy}}
	t.Cleanup(a.l.Close)
	for _, f := range set {
		f(&a.opts)
	}
	tt := ui.NewTester(a.view, 200, 200)
	tt.Frame()
	mt.run(t, 1)
	tt.Frame()
	tt.Advance(time.Second) // the picture has faded in
	probe.Asked = nil
	lp.asked = nil
	a.builds, a.whole, a.held = 0, 0, 0
	return a, tt, lp, probe
}

// edge is where the picture crosses half way from dark to light along the
// middle line of the window, in pixels from its start.
func edge(tt *ui.Tester, rows bool) float64 {
	img := tt.Image()
	lum := func(i int) float64 {
		if rows {
			return float64(img.RGBAAt(100, i).R)
		}
		return float64(img.RGBAAt(i, 100).R)
	}
	mid := (lum(2) + lum(197)) / 2
	for i := 2; i < 197; i++ {
		if lum(i) < mid && lum(i+1) >= mid {
			return float64(i) + (mid-lum(i))/(lum(i+1)-lum(i))
		}
	}
	return math.NaN()
}

// run paints for d, a frame at a time.
func run(tt *ui.Tester, d time.Duration) {
	for at := time.Duration(0); at < d; at += time.Second / 60 {
		frame60(tt)
	}
}

// The mids and the highs slide the wash: the mids towards the end by 3% of
// its width (6 DIPs of 200), the highs up by 2.5% of its height (5 DIPs). It
// follows where the levels say, and no further. (The bass swells the picture
// and lights it: see TestBackdropBeatGlowsUnderTheScrim and
// TestBeatEnvPoseStaysInsideThePicturesMargin.)
func TestBackdropBeatSlidesTheWashByMidsAndHighs(t *testing.T) {
	for _, c := range []struct {
		name string
		art  edgeArt
		l    levels.Levels
		want float64 // how far the edge moves, in DIPs; positive towards the end
	}{
		{"mids slide towards the end", edgeArt{at: 8}, levels.Levels{0, 1, 0}, 6},
		{"highs lift", edgeArt{at: 8, rows: true}, levels.Levels{0, 0, 1}, -5},
		{"quiet leaves the wash alone", edgeArt{at: 12}, levels.Levels{}, 0},
		{"half the loudness half the move", edgeArt{at: 8}, levels.Levels{0, 0.5, 0}, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, tt, lp, _ := beatRig(t, c.art)
			rest := edge(tt, c.art.rows)
			lp.set(true, c.l)
			tt.Frame()             // the view is built as the music starts
			run(tt, 3*time.Second) // long enough for the slowest envelope to arrive
			if got := edge(tt, c.art.rows) - rest; math.Abs(got-c.want) > 0.8 {
				t.Errorf("the edge moved by %.2f DIPs from %.2f, want %.1f", got, rest, c.want)
			}
		})
	}
}

// solidRig is a wash of a solid blue picture (30, 60, 200) under a scrim of
// 1%, which shows the picture's colour as the beat's second drawing lightens
// or deepens it, ready for sound.
func solidRig(t *testing.T, dark bool, opts func(*BackdropOpts)) (*beatApp, *ui.Tester, *levelsPolicy) {
	t.Helper()
	theme.SetMode(theme.ModeLight)
	t.Cleanup(func() {
		theme.SetMode(theme.ModeSystem)
		theme.SetReducedMotion(false)
		theme.SetReduceEffects(false)
	})
	probe, stop := ProbeFrames(true)
	_ = probe
	t.Cleanup(stop)
	lp := newLevelsPolicy(t)
	mt := newMainThread()
	a := &beatApp{l: newArtLoader(&fakeArt{}, mt.post, 2), opts: BackdropOpts{Src: "/art/k1/backdrop.jpg", Tone: ToneGround, Scrim: 0.01, Beat: lp.MotionPolicy}}
	if opts != nil {
		opts(&a.opts)
	}
	t.Cleanup(a.l.Close)
	tt := ui.NewTester(a.view, 200, 200)
	if dark {
		theme.SetMode(theme.ModeDark)
		tt.SetDark(true)
	}
	tt.Frame()
	mt.run(t, 1)
	tt.Frame()
	tt.Advance(time.Second)
	return a, tt, lp
}

// A kick lights the wash under the scrim where the scrim is dark and deepens
// it where it is light, by the opacity of the glow at most: to the picture
// brought towards white (1-(1-c)^3) or black (c^3) and no further, the covers
// the text's contrast is worked out against. What a fade painted to match the
// wash reads (Wash.AtGlow) is the colour drawn.
func TestBackdropBeatGlowsUnderTheScrim(t *testing.T) {
	blue := [3]float64{30, 60, 200}
	for _, c := range []struct {
		name    string
		dark    bool
		lighter bool
	}{{"light scrim deepens", false, false}, {"dark scrim lights", true, true}} {
		t.Run(c.name, func(t *testing.T) {
			a, tt, lp := solidRig(t, c.dark, nil)
			rest := at(tt, 100, 100)
			lp.set(true, levels.Levels{1, 0, 0})
			tt.Frame()
			run(tt, 3*time.Second)
			got := at(tt, 100, 100)
			g := float64(lp.beat.glow())
			if want := beatGlow * float64(lp.beat.l[0]); math.Abs(g-want) > 1e-6 || g < 0.69 {
				t.Fatalf("the glow after a long kick is %v, want %v (nearly %v)", g, want, beatGlow)
			}
			for i, ch := range []uint8{got.R, got.G, got.B} {
				f := blue[i] / 255
				want := 255 * (f + (pulseOf(f, c.lighter)-f)*g) // the 1% scrim is a little of the ground's
				ground := theme.C("ground")
				want = want*0.99 + 0.01*float64([]uint8{ground.R, ground.G, ground.B}[i])
				if math.Abs(float64(ch)-want) > 4 {
					t.Errorf("channel %d is %d, want %.0f (rest %v)", i, ch, want, rest)
				}
				// Never past white (lighter) or black (deeper): the covers the
				// contrast floor is worked out against.
				if c.lighter && float64(ch) < blue[i]-3 || !c.lighter && float64(ch) > blue[i]+3 {
					t.Errorf("channel %d went the wrong way: %d from %v", i, ch, blue[i])
				}
			}
			// What is painted to match the wash follows it.
			w := a.l.WashOf(a.opts)
			if m := w.AtGlow(ui.Rect{W: 200, H: 200}, 100, 100, float32(g)); !mediaWithin(color.RGBA{m.R, m.G, m.B, 255}, got, 4) {
				t.Errorf("Wash.AtGlow is %v, the wash draws %v", m, got)
			}
			if m := w.At(ui.Rect{W: 200, H: 200}, 100, 100); !mediaWithin(color.RGBA{m.R, m.G, m.B, 255}, rest, 4) {
				t.Errorf("Wash.At is %v, the wash at rest draws %v", m, rest)
			}
		})
	}
}

// However the picture is posed (the drift at its far end, every band at its
// loudest) its edge never comes into the box: the colour behind it, red here,
// does not show anywhere along the box's edges.
func TestBackdropBeatNeverShowsThePicturesEdge(t *testing.T) {
	a, tt, lp := solidRig(t, true, func(o *BackdropOpts) {
		o.Color = "#ff0000"
		o.Drift = &BackdropDrift{Period: time.Hour, Scale: 1.08, X: -0.01, Y: -0.015}
	})
	a.opts.Drift.Start = time.Unix(1_000_000, 0).Add(-time.Hour) // the far end of its path
	tt.Frame()
	for _, l := range []levels.Levels{{1, 1, 1}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}} {
		lp.set(true, l)
		tt.Frame()
		run(tt, 3*time.Second)
		for _, pt := range [][2]int{{0, 0}, {199, 0}, {0, 199}, {199, 199}, {100, 0}, {100, 199}, {0, 100}, {199, 100}} {
			if c := at(tt, pt[0], pt[1]); c.R > 120 {
				t.Errorf("levels %v: the box's edge at %v shows what is behind the picture: %v", l, pt, c)
			}
		}
	}
}

// The wash follows the levels frame by frame and paints itself alone: the
// view is not built, the page around it is not painted whole and nor is what
// the wash holds (Now Playing's wash is the root of its view). It asks for
// frames at no more than 60 a second (the ambient rate) and the levels are
// asked with the time of the frame painted.
func TestBackdropBeatPaintsItselfAloneAtTheAmbientRate(t *testing.T) {
	a, tt, lp, probe := beatRig(t, edgeArt{at: 12})
	lp.set(true, levels.Levels{1, 0, 0})
	tt.Frame() // the view is built as the music starts
	a.builds, a.whole, a.held = 0, 0, 0
	for _, l := range []levels.Levels{{1, 0, 0}, {0, 1, 0.5}, {0.25, 0.25, 1}, {1, 1, 1}, {0, 0, 0}} {
		lp.set(lp.ok, l)
		run(tt, 300*time.Millisecond)
	}
	if a.builds != 0 || a.whole != 0 {
		t.Errorf("following the levels built the view %d times and painted the page whole %d times, want 0 and 0", a.builds, a.whole)
	}
	if a.held != 0 {
		t.Errorf("what the wash holds (Now Playing's whole view) was painted %d times with it", a.held)
	}
	if !framePending(tt) {
		t.Error("a wash that follows the audio asks for no further frames")
	}
	if len(probe.Asked) == 0 {
		t.Fatal("the wash asked for no frames")
	}
	for _, fps := range probe.Asked {
		if fps != framesAmbient {
			t.Fatalf("the wash asked for %v frames a second, want the ambient rate %d: %v", fps, framesAmbient, probe.Asked[:5])
		}
	}
	if len(lp.asked) == 0 {
		t.Fatal("the levels were never asked")
	}
	for i := 1; i < len(lp.asked); i++ {
		if d := lp.asked[i].Sub(lp.asked[i-1]); d < 0 || d > 100*time.Millisecond {
			t.Fatalf("levels asked at %v then %v", lp.asked[i-1], lp.asked[i])
		}
	}
}

// Nothing heard (a pause, a track no engine measures) is the wash as it was:
// the same picture as a wash with no Beat, and no frames asked for.
func TestBackdropBeatWithNoSoundIsTheWashAsItWas(t *testing.T) {
	plainApp, plain, _, _ := beatRig(t, edgeArt{at: 12})
	plainApp.opts.Beat = nil
	plain.Frame()
	plainImg := append([]byte(nil), plain.Image().Pix...)

	a, tt, lp, probe := beatRig(t, edgeArt{at: 12})
	lp.none = HeardUnknown
	a.opts.Beat = lp.MotionPolicy
	tt.Frame()
	run(tt, 2*time.Second)
	if !bytes.Equal(tt.Image().Pix, plainImg) {
		t.Error("with no levels the wash is not the picture it was")
	}
	if len(probe.Asked) != 0 {
		t.Errorf("a wash with nothing to follow asked for %d frames", len(probe.Asked))
	}
	if framePending(tt) {
		t.Error("a wash with nothing to follow asks for a frame")
	}
}

// Before there is sound (loading, the first levels on their way) the wash
// waits where it was without asking for frames of the display's rate, looks
// again a few times a second, and follows the levels once they arrive.
func TestBackdropBeatWaitsForSoundWithoutFrames(t *testing.T) {
	_, tt, lp, probe := beatRig(t, edgeArt{at: 8})
	rest := edge(tt, false)
	lp.none = HeardNothing
	lp.HeardChanged() // the track starts loading
	tt.Frame()
	run(tt, 2*time.Second)
	if len(probe.Asked) != 0 {
		t.Errorf("a waiting wash asked for %d frames", len(probe.Asked))
	}
	if got := edge(tt, false); got != rest {
		t.Errorf("a waiting wash moved from %v to %v", rest, got)
	}
	if n := len(lp.asked); n < 10 || n > 30 {
		t.Errorf("a waiting wash looked for sound %d times in 2 s, want about 10 a second", n)
	}
	lp.set(true, levels.Levels{0, 1, 0}) // no build: the levels come in their own time
	run(tt, 3*time.Second)
	if got := edge(tt, false) - rest; got < 0.6 {
		t.Errorf("the wash moved by %.2f once the sound arrived", got)
	}
}

// When the sound stops (a pause, the levels run out) the wash settles back
// to its rest over about a second, never jumping, and then asks for nothing.
func TestBackdropBeatSettlesWhenTheSoundStops(t *testing.T) {
	_, tt, lp, probe := beatRig(t, edgeArt{at: 8})
	rest := edge(tt, false)
	lp.set(true, levels.Levels{1, 1, 1})
	tt.Frame()
	run(tt, 3*time.Second)
	high := edge(tt, false)
	lp.set(false, lp.l) // HeardUnknown: a pause
	frame60(tt)
	if got := edge(tt, false); math.Abs(got-high) > 0.7 {
		t.Errorf("the wash jumped from %.2f to %.2f the frame the sound stopped", high, got)
	}
	run(tt, 8*time.Second)
	if got := edge(tt, false); got != rest {
		t.Errorf("the wash settled at %.2f, want its rest %.2f", got, rest)
	}
	probe.Asked = nil
	run(tt, time.Second)
	if len(probe.Asked) != 0 || framePending(tt) {
		t.Errorf("a settled wash asks for frames (%d asked, pending %v)", len(probe.Asked), framePending(tt))
	}
}

// The wash follows the music only where ambient motion may run and a GPU
// draws the window: under reduced motion, with the window hidden, on the CPU
// renderer and with no policy it never even reads the levels, and stays put.
func TestBackdropBeatFollowsOnlyWhereMotionMayRun(t *testing.T) {
	for _, c := range []struct {
		name string
		stop func(t *testing.T, a *beatApp, lp *levelsPolicy)
		opts func(*BackdropOpts) // the wash is made with
	}{
		{"reduced motion", func(t *testing.T, _ *beatApp, _ *levelsPolicy) { theme.SetReducedMotion(true) }, nil},
		{"the window hidden", func(t *testing.T, _ *beatApp, lp *levelsPolicy) { lp.SetVisible(false) }, nil},
		{"the CPU renderer", func(t *testing.T, _ *beatApp, _ *levelsPolicy) {
			_, stop := ProbeFrames(false)
			t.Cleanup(stop)
		}, nil},
		{"no policy", func(*testing.T, *beatApp, *levelsPolicy) {}, func(o *BackdropOpts) { o.Beat = nil }},
	} {
		t.Run(c.name, func(t *testing.T) {
			var set []func(*BackdropOpts)
			if c.opts != nil {
				set = append(set, c.opts)
			}
			a, tt, lp, _ := beatRig(t, edgeArt{at: 8}, set...)
			rest := edge(tt, false)
			c.stop(t, a, lp)
			lp.set(true, levels.Levels{1, 1, 1})
			tt.Frame()
			lp.asked = nil
			run(tt, 2*time.Second)
			if len(lp.asked) != 0 {
				t.Errorf("the levels were read %d times", len(lp.asked))
			}
			if got := edge(tt, false); got != rest {
				t.Errorf("the wash moved from %.2f to %.2f", rest, got)
			}
			if framePending(tt) {
				t.Error("the wash asks for frames")
			}
		})
	}
}

// A wash that was following when the setting turned off eases back and
// stops, whether or not the view is built again.
func TestBackdropBeatEasesBackWhenMotionIsTurnedOff(t *testing.T) {
	_, tt, lp, _ := beatRig(t, edgeArt{at: 8})
	rest := edge(tt, false)
	lp.set(true, levels.Levels{1, 1, 1})
	tt.Frame()
	run(tt, 3*time.Second)
	if edge(tt, false)-rest < 0.6 {
		t.Fatal("the wash did not follow")
	}
	theme.SetReducedMotion(true)
	run(tt, 8*time.Second)
	if got := edge(tt, false); got != rest {
		t.Errorf("the wash stands at %.2f, want %.2f", got, rest)
	}
}

// The envelope rises to a loudness in the bass's 60 ms and falls in 240 ms,
// the mids and highs slower, never overshooting; it takes what a paint
// missed in steps of no more than beatStep; and it is exactly at rest once
// it is nearly there.
func TestBeatEnvFollowsEachBandAtItsOwnPace(t *testing.T) {
	t0 := time.Unix(1000, 0)
	var e beatEnv
	e.follow(t0, levels.Levels{1, 1, 1}) // the first paint: one frame's worth
	if got := e.l[0]; got < 0.18 || got > 0.26 {
		t.Errorf("the bass after one frame is %v, want about 0.21", got)
	}
	for i := 1; i < 3; i++ {
		if e.l[i] >= e.l[i-1] {
			t.Errorf("band %d (%v) is as quick as band %d (%v)", i, e.l[i], i-1, e.l[i-1])
		}
	}
	e = beatEnv{l: [3]float32{1, 1, 1}, at: t0}
	e.follow(t0.Add(time.Hour), levels.Levels{}) // a paint after a long wait: one capped step
	if want := float32(math.Exp(-float64(beatStep) / float64(beatTau[0].down))); math.Abs(float64(e.l[0]-want)) > 1e-4 {
		t.Errorf("a paint after an hour moved the bass to %v, want %v (one capped step)", e.l[0], want)
	}
	for range 400 {
		e.follow(e.at.Add(time.Second/60), levels.Levels{})
	}
	if e != (beatEnv{}) {
		t.Errorf("the envelope has not come to rest: %+v", e)
	}
}

// However loud, the wash never moves further than its few percent, and not
// out of its picture's margin: at any loudness the pose keeps the picture's
// edge beatGuard beyond the box's (beatReach).
func TestBeatEnvPoseStaysInsideThePicturesMargin(t *testing.T) {
	r := ui.Rect{W: 1920, H: 1080}
	s, dx, dy := (&beatEnv{l: [3]float32{1, 1, 1}}).pose(r)
	if s > 1+beatScale+1e-6 || dx > beatPushX*r.W+1e-3 || dy < -beatLiftY*r.H-1e-3 || dy > 0 {
		t.Errorf("the loudest pose is scale %v, offset %v, %v", s, dx, dy)
	}
	if beatScale > 0.06 || beatPushX > 0.04 || beatLiftY > 0.04 {
		t.Errorf("the pose is no longer small: %v, %v, %v", beatScale, beatPushX, beatLiftY)
	}
	for _, drift := range []float32{1, 1.04, 1.08} {
		for bass := float32(0); bass <= 1; bass += 0.25 {
			e := beatEnv{l: [3]float32{bass, 1, 1}}
			bs, bx, by := e.pose(r)
			sc := drift * bs
			mx, my := beatReach(r, sc)
			// The drift moves the other way, so the beat's own slide is what
			// can come near the margin.
			if bx > mx+1e-3 || -by > my+1e-3 {
				t.Errorf("scale %v: the slide %v, %v is past the reach %v, %v", sc, bx, by, mx, my)
			}
		}
	}
	s, dx, dy = (&beatEnv{}).pose(r)
	if s != 1 || dx != 0 || dy != 0 || (&beatEnv{}).glow() != 0 {
		t.Errorf("at rest the pose is %v, %v, %v", s, dx, dy)
	}
}

// The bass rises in no more than 80 ms to its first 63%, and falls over about
// 300 ms: a kick swells the wash and settles, a beat at a time.
func TestBeatEnvBassRisesFastAndFallsSlowly(t *testing.T) {
	if beatTau[0].up > 80*time.Millisecond || beatTau[0].down < 250*time.Millisecond || beatTau[0].down > 350*time.Millisecond {
		t.Errorf("the bass takes %v up and %v down", beatTau[0].up, beatTau[0].down)
	}
	for i := 1; i < 3; i++ {
		if beatTau[i].up < beatTau[0].up || beatTau[i].down < beatTau[0].down {
			t.Errorf("band %d is quicker than the bass", i)
		}
	}
}

// framePending reports whether the window will paint again by itself: a frame
// was asked for, or a paint is due at a rate (Painter.AnimationFrameRate,
// RepaintAfter), which the tester keeps as a timer.
func framePending(tt *ui.Tester) bool { return tt.FrameRequested() || tt.Timers() > 0 }
