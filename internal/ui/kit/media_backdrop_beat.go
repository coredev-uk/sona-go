package kit

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// How far the music moves a Backdrop (BackdropOpts.Beat), each band at its
// full loudness. The pose (scale and offset) and a glow of the picture's own
// colours change; the scrim over them never does, and nothing is drawn over
// it: the scrim is the contrast floor of the text. The picture's pose stays
// inside its margin (beatGuard) and nothing changes faster than the bass
// envelope below.
const (
	// beatScale is the bass's: the wash swells by 5.5% on a kick, from its
	// centre.
	beatScale = 0.055
	// beatPushX is the mids': the picture slides towards the end edge by
	// 3% of the box's width.
	beatPushX = 0.03
	// beatLiftY is the highs': the picture rises by 2.5% of the box's
	// height.
	beatLiftY = 0.025
	// beatGlow is the bass's other effect: on a kick the picture is drawn
	// a second time, under the scrim, in a lighter (or deeper) version of
	// its own colours at up to 70%, so the fraction of the wash that the
	// scrim passes (14% in dark, 8% in light) visibly brightens (or
	// deepens) and settles. 70% keeps the largest change of any pixel under
	// a tenth of the full range, below what a general flash is (WCAG
	// 2.3.1), however often it comes.
	beatGlow = 0.7
	// beatGuard is how much of the box (its width and height) the picture
	// keeps beyond its edges, however it is posed: the blur leaves the
	// picture's own edges darker, and they must not show.
	beatGuard = 0.02
)

// beatTau are the time constants of each band's envelope (bass, mids,
// highs), up and down: the loudness already rises in 10 ms and falls in
// 90 ms (the meter's own), and these ease it again so that the wash swells
// and settles instead of flickering. The bass is the quickest, 70 ms up and
// 300 ms down, a beat at 120 a minute breathing in and out; the mids and the
// highs are slower still, so they read as the wash drifting with the
// music, not as a second pulse.
var beatTau = [levels.NBands]struct{ up, down time.Duration }{
	{70 * time.Millisecond, 300 * time.Millisecond},
	{160 * time.Millisecond, 500 * time.Millisecond},
	{240 * time.Millisecond, 800 * time.Millisecond},
}

const (
	// beatStep caps the time an envelope moves by in one paint: a wash
	// that was not painted for a while (covered, off screen) eases to the
	// levels of now instead of jumping.
	beatStep = 100 * time.Millisecond
	// beatWait is how often a wash that waits for sound looks for it: the
	// first levels come without a build, and a wash that has not moved
	// asks for no frames while it waits.
	beatWait = 100 * time.Millisecond
	// beatRest is the envelope below which the wash is at rest again: it
	// would move the picture by a fraction of a device pixel.
	beatRest = 0.002
)

// beatEnv is the smoothed loudness of each band, as the wash shows it.
type beatEnv struct {
	l  [levels.NBands]float32
	at time.Time // when l was last moved; zero at rest
}

// follow moves the envelope from where it was at its last paint towards the
// loudness l, as of now.
func (e *beatEnv) follow(now time.Time, l levels.Levels) {
	dt := time.Second / 60 // the first paint of a swell
	if !e.at.IsZero() {
		dt = min(max(now.Sub(e.at), 0), beatStep)
	}
	e.at = now
	for i, v := range l {
		tau := beatTau[i].down
		if v > e.l[i] {
			tau = beatTau[i].up
		}
		e.l[i] += (v - e.l[i]) * float32(1-math.Exp(-float64(dt)/float64(tau)))
	}
	if e.atRest() {
		*e = beatEnv{}
	}
}

// atRest reports whether every band is too quiet to move the picture.
func (e *beatEnv) atRest() bool {
	for _, v := range e.l {
		if v >= beatRest {
			return false
		}
	}
	return true
}

// pose is the picture's extra scale about the centre of r and its offset in
// DIPs: 1, 0, 0 at rest.
func (e *beatEnv) pose(r ui.Rect) (s, dx, dy float32) {
	return 1 + beatScale*e.l[0], beatPushX * r.W * e.l[1], -beatLiftY * r.H * e.l[2]
}

// glowing reports whether the beat's second drawing is lighter than the
// picture, as it is where the scrim is dark (and deeper where it is light).
func glowing(scrim style.Color) bool { return theme.Luminance(scrim) < 0.4 }

// glow is the opacity of the picture's second, lighter (or deeper) drawing:
// 0 at rest.
func (e *beatEnv) glow() float32 { return beatGlow * e.l[0] }

// beatReach is how far the picture, at scale s, may be moved from the middle
// of its box in each direction (in DIPs) before its edge, drawn at
// backdropZoom, comes within beatGuard of the box's: the scale and the zoom
// are margin, and the guard is left over.
func beatReach(r ui.Rect, s float32) (x, y float32) {
	k := max((backdropZoom-1)/2*s+(s-1)/2-beatGuard, 0)
	return r.W * k, r.H * k
}

// pulseOf is a colour channel (0 to 1) as the beat's second drawing shows it:
// 1-(1-c)^3 (lighter) or c^3 (deeper).
func pulseOf(c float64, lighter bool) float64 {
	if lighter {
		return 1 - (1-c)*(1-c)*(1-c)
	}
	return c * c * c
}

// pulse is the cover's picture as the beat's second drawing shows it: each
// colour brought towards white (lighter) or black (deeper) as 1-(1-c)^3 or
// c^3, so that its hues stay and the lighter picture is never brighter than
// white nor the deeper never darker than black, the covers the contrast
// floor of the text is worked out against. It is made from the pixels the
// cover keeps (a 64 px picture) the first time a kick asks, on the main
// thread, and nil where they are not kept.
func (cv *cover) pulse(lighter bool) *ui.Bitmap {
	i := 0
	if lighter {
		i = 1
	}
	if cv.pulses[i] != nil || cv.tiny == nil {
		return cv.pulses[i]
	}
	b := cv.tiny.Bounds()
	out := image.NewRGBA(b)
	cube := func(v uint32) uint8 { return uint8(pulseOf(float64(v)/0xffff, lighter)*255 + 0.5) }
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := cv.tiny.At(x, y).RGBA()
			out.SetRGBA(x, y, color.RGBA{cube(r), cube(g), cube(bl), 255})
		}
	}
	cv.pulses[i] = ui.NewBitmap(out)
	return cv.pulses[i]
}

// beatOn reports whether a wash may follow the music now: its policy lets
// ambient motion run (the window shows; Reduce effects, reduced motion and
// battery, unless the user keeps motion on battery, all say no) and a GPU
// draws the window. On the CPU a moving wash is a whole window rasterised and
// presented per frame (30 a second took 29% of a core: AnimationFrames), a
// price for decoration; there the wash keeps to its slow drift.
func beatOn(pt *ui.Painter, p *MotionPolicy) bool {
	return p.ambient() && accelerated(pt)
}

// paint is what a wash does for the music in each paint: it reads the
// loudness of what is heard (lock-free, no allocation) and eases its
// envelope to it, and asks for the next frame by what it shows. While the
// levels are live that is every frame (AmbientFrames: at most 60 a second).
// Before there is sound (HeardNothing: loading, the first levels on their
// way) and where nothing is known (HeardUnknown, a pause: the view is not
// rebuilt for it) the envelope eases back to rest and, where it still moves,
// asks for frames until it has arrived; a wash waiting for sound looks
// again after beatWait, and one at rest asks for nothing, so the wash of a
// paused or unmeasured track is exactly the slow drift alone.
func (e *beatEnv) paint(pt *ui.Painter, p *MotionPolicy, now time.Time) {
	var l levels.Levels
	heard := HeardUnknown
	if beatOn(pt, p) {
		l, heard = p.Levels(now)
	}
	switch heard {
	case HeardLevels:
		e.follow(now, l)
		AmbientFrames(pt)
		return
	case HeardNothing:
		pt.RepaintAfter(beatWait)
	}
	if e.atRest() {
		return
	}
	e.follow(now, levels.Levels{})
	if !e.atRest() {
		AmbientFrames(pt)
	}
}

// followBeat eases the policy's envelope to the levels of the frame pt is
// painting and asks for the frames it needs (see paint). Every drawing that
// follows the music reads the one envelope, so that they agree to the pixel:
// the wash and what is painted to match it. Called twice in a frame it moves
// nothing the second time. Nil for a nil policy.
func (p *MotionPolicy) followBeat(pt *ui.Painter) *beatEnv {
	if p == nil {
		return nil
	}
	p.beat.paint(pt, p, pt.Now())
	return &p.beat
}

// BeatGlow is the opacity of the Backdrop's second drawing now, for what is
// painted to match the wash and must follow it (Wash.AtGlow): call it in the
// Draw that paints, which then asks for frames as the wash does. 0 where the
// wash does not follow the music (nil policy included).
func (p *MotionPolicy) BeatGlow(pt *ui.Painter) float32 {
	if e := p.followBeat(pt); e != nil {
		return e.glow()
	}
	return 0
}
