package kit

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// How far the music moves a Backdrop (BackdropOpts.Beat), each band at its
// full loudness. All of it is the picture's pose (scale and offset), which
// the scrim over it never follows: the scrim is the contrast floor of the
// text, so it stays where it is and the wash never lightens. The pose
// changes little (the edges of the 110% picture stay far out of sight) and
// never faster than the bass envelope below.
const (
	// beatScale is the bass's: the wash swells by 2% on a kick, from its
	// centre.
	beatScale = 0.02
	// beatPushX is the mids': the picture slides towards the end edge by
	// 0.6% of the box's width.
	beatPushX = 0.006
	// beatLiftY is the highs': the picture rises by 0.5% of the box's
	// height.
	beatLiftY = 0.005
)

// beatTau are the time constants of each band's envelope (bass, mids,
// highs), up and down: the loudness already rises in 10 ms and falls in
// 90 ms (the meter's own), and these ease it again so that the wash swells
// and settles instead of flickering. The bass is the quickest, 60 ms up and
// 240 ms down, a beat at 120 a minute breathing in and out; the mids and the
// highs are slower still, so they read as the wash drifting with the
// music, not as a second pulse.
var beatTau = [levels.NBands]struct{ up, down time.Duration }{
	{60 * time.Millisecond, 240 * time.Millisecond},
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

// beatOn reports whether a wash may follow the music now: its policy lets
// ambient motion run (the window shows; Reduce effects, reduced motion and
// battery, unless the user keeps motion on battery, all say no) and a GPU
// draws the window. On the CPU a moving wash is a whole window rasterised and
// presented per frame (30 a second took 29% of a core: AnimationFrames), a
// price for decoration; there the wash keeps to its slow drift.
func beatOn(pt *ui.Painter, p *MotionPolicy) bool {
	return p.Ambient() && accelerated(pt)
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
		pt.After(beatWait)
	}
	if e.atRest() {
		return
	}
	e.follow(now, levels.Levels{})
	if !e.atRest() {
		AmbientFrames(pt)
	}
}
