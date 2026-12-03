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

func (a *beatApp) view(c *ui.Context) {
	a.builds++
	theme.Apply(c)
	Backdrop(c.Key("wash"), a.l, a.opts, func() {
		ui.Box(c.Key("held")).Size(10, 10).Draw(func(*ui.Painter, ui.Rect) { a.held++ })
	}).Absolute().Left(0).Top(0).Size(200, 200)
	ui.Box(c.Key("page")).Absolute().Left(0).Top(0).Size(1, 1).Draw(func(*ui.Painter, ui.Rect) { a.whole++ })
}

// beatRig is a wash on a GPU's window (ProbeFrames) whose picture has
// decoded and faded in, and the policy that says what is heard.
func beatRig(t *testing.T, art edgeArt) (*beatApp, *ui.Tester, *levelsPolicy, *FrameProbe) {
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
		tt.Advance(time.Second / 60)
	}
}

// Each band moves the wash its own way and a little: the bass swells it from
// its centre by 2% (an edge 55 DIPs off the centre of the picture, drawn at
// 110%, moves 1.1), the mids slide it towards the end by 0.6% of its width
// (1.2 DIPs), the highs lift it by 0.5% of its height (1 DIP). It follows
// where the levels say, and no further.
func TestBackdropBeatMovesTheWashByBand(t *testing.T) {
	for _, c := range []struct {
		name string
		art  edgeArt
		l    levels.Levels
		want float64 // how far the edge moves, in DIPs; positive towards the end
	}{
		{"bass swells from the centre", edgeArt{at: 12}, levels.Levels{1, 0, 0}, 1.1},
		{"mids slide towards the end", edgeArt{at: 8}, levels.Levels{0, 1, 0}, 1.2},
		{"highs lift", edgeArt{at: 8, rows: true}, levels.Levels{0, 0, 1}, -1},
		{"the bass alone leaves the centre where it is", edgeArt{at: 8}, levels.Levels{1, 0, 0}, 0},
		{"quiet leaves the wash alone", edgeArt{at: 12}, levels.Levels{}, 0},
		{"half the loudness half the move", edgeArt{at: 8}, levels.Levels{0, 0.5, 0}, 0.6},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, tt, lp, _ := beatRig(t, c.art)
			rest := edge(tt, c.art.rows)
			lp.ok, lp.l = true, c.l
			tt.Frame()             // the view is built as the music starts
			run(tt, 3*time.Second) // long enough for the slowest envelope to arrive
			if got := edge(tt, c.art.rows) - rest; math.Abs(got-c.want) > 0.6 {
				t.Errorf("the edge moved by %.2f DIPs from %.2f, want %.1f", got, rest, c.want)
			}
		})
	}
}

// The wash follows the levels frame by frame and paints itself alone: the
// view is not built, the page around it is not painted whole and nor is what
// the wash holds (Now Playing's wash is the root of its view). It asks for
// frames at no more than 60 a second (the ambient rate) and the levels are
// asked with the time of the frame painted.
func TestBackdropBeatPaintsItselfAloneAtTheAmbientRate(t *testing.T) {
	a, tt, lp, probe := beatRig(t, edgeArt{at: 12})
	lp.ok, lp.l = true, levels.Levels{1, 0, 0}
	tt.Frame() // the view is built as the music starts
	a.builds, a.whole, a.held = 0, 0, 0
	for _, l := range []levels.Levels{{1, 0, 0}, {0, 1, 0.5}, {0.25, 0.25, 1}, {1, 1, 1}, {0, 0, 0}} {
		lp.l = l
		run(tt, 300*time.Millisecond)
	}
	if a.builds != 0 || a.whole != 0 {
		t.Errorf("following the levels built the view %d times and painted the page whole %d times, want 0 and 0", a.builds, a.whole)
	}
	if a.held != 0 {
		t.Errorf("what the wash holds (Now Playing's whole view) was painted %d times with it", a.held)
	}
	if !tt.FramePending() {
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
	if tt.FramePending() {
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
	tt.Frame() // the view is built as the track starts loading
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
	lp.ok, lp.l = true, levels.Levels{0, 1, 0} // no build: the levels come in their own time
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
	lp.ok, lp.l = true, levels.Levels{1, 1, 1}
	tt.Frame()
	run(tt, 3*time.Second)
	high := edge(tt, false)
	lp.ok = false // HeardUnknown: a pause
	tt.Advance(time.Second / 60)
	if got := edge(tt, false); math.Abs(got-high) > 0.7 {
		t.Errorf("the wash jumped from %.2f to %.2f the frame the sound stopped", high, got)
	}
	run(tt, 8*time.Second)
	if got := edge(tt, false); got != rest {
		t.Errorf("the wash settled at %.2f, want its rest %.2f", got, rest)
	}
	probe.Asked = nil
	run(tt, time.Second)
	if len(probe.Asked) != 0 || tt.FramePending() {
		t.Errorf("a settled wash asks for frames (%d asked, pending %v)", len(probe.Asked), tt.FramePending())
	}
}

// The wash follows the music only where ambient motion may run and a GPU
// draws the window: under reduced motion, with the window hidden, on the CPU
// renderer and with no policy it never even reads the levels, and stays put.
func TestBackdropBeatFollowsOnlyWhereMotionMayRun(t *testing.T) {
	for _, c := range []struct {
		name string
		stop func(t *testing.T, a *beatApp, lp *levelsPolicy)
	}{
		{"reduced motion", func(t *testing.T, _ *beatApp, _ *levelsPolicy) { theme.SetReducedMotion(true) }},
		{"the window hidden", func(t *testing.T, _ *beatApp, lp *levelsPolicy) { lp.SetVisible(false) }},
		{"the CPU renderer", func(t *testing.T, _ *beatApp, _ *levelsPolicy) {
			_, stop := ProbeFrames(false)
			t.Cleanup(stop)
		}},
		{"no policy", func(_ *testing.T, a *beatApp, _ *levelsPolicy) { a.opts.Beat = nil }},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, tt, lp, _ := beatRig(t, edgeArt{at: 8})
			rest := edge(tt, false)
			c.stop(t, a, lp)
			lp.ok, lp.l = true, levels.Levels{1, 1, 1}
			tt.Frame()
			lp.asked = nil
			run(tt, 2*time.Second)
			if len(lp.asked) != 0 {
				t.Errorf("the levels were read %d times", len(lp.asked))
			}
			if got := edge(tt, false); got != rest {
				t.Errorf("the wash moved from %.2f to %.2f", rest, got)
			}
			if tt.FramePending() {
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
	lp.ok, lp.l = true, levels.Levels{1, 1, 1}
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
	if got := e.l[0]; got < 0.2 || got > 0.3 {
		t.Errorf("the bass after one frame is %v, want about 0.24", got)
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

// However loud, the wash never moves further than its few percent: far less
// than the margin its picture is drawn with (backdropZoom).
func TestBeatEnvPoseIsSmall(t *testing.T) {
	r := ui.Rect{W: 1920, H: 1080}
	e := beatEnv{l: [3]float32{1, 1, 1}}
	s, dx, dy := e.pose(r)
	if s > 1.0201 || dx > 0.0061*r.W || dy < -0.0051*r.H || dy > 0 {
		t.Errorf("the loudest pose is scale %v, offset %v, %v", s, dx, dy)
	}
	if margin := (backdropZoom - 1) / 2; float64(dx/r.W) > margin/2 || float64(-dy/r.H) > margin/2 {
		t.Errorf("the pose offset %v, %v eats into the picture's margin", dx, dy)
	}
	s, dx, dy = (&beatEnv{}).pose(r)
	if s != 1 || dx != 0 || dy != 0 {
		t.Errorf("at rest the pose is %v, %v, %v", s, dx, dy)
	}
}
