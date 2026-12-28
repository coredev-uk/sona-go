package kit

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	eqBarW   = 4  // DIPs
	eqGap    = 3  // DIPs: bars and gaps are whole DIPs and the group is 18 wide, even, so centred in an even cover every edge is on a device pixel at 1x and 2x
	eqHeight = 12 // DIPs
	// eqLowest is the shortest a moving bar gets, as a scale of eqHeight;
	// the tallest is eqHeight itself.
	eqLowest = 0.25
	// eqFloor is a paused bar, as a scale of eqHeight: dropped to a 2 DIP
	// stub, as short as the corners allow, so the row keeps its mark.
	eqFloor  = 2.0 / eqHeight
	eqRadius = 1 // DIPs: the bars' corners
	// eqSettle is how long the bars take to drop as the track pauses, or to
	// rise into their movement as it plays again.
	eqSettle = 300 * time.Millisecond
)

// eqMode is what the bars are doing: moving, following the audio, standing
// at rest or dropped.
type eqMode uint8

const (
	eqLive  eqMode = iota // playing, moving on their own
	eqMeter               // playing, following the loudness of the audio (levels)
	eqWait                // playing or loading, before any sound: low and still
	eqRest                // playing, still: covered or motion reduced
	eqDown                // paused
)

// eqWant is what the bars are meant to do: the mode, and whether they are held
// still (the page is covered or motion is reduced).
type eqWant struct {
	mode  eqMode
	still bool
}

// eqState is what the bars keep from paint to paint: the mode they last
// showed, when it began and the heights it began from, so that a change of
// mode eases from where the bars stood rather than jumping.
type eqState struct {
	mode  eqMode
	since time.Time // zero: the mode the bars were built in, settled
	from  [len(eqBars)]float32
	last  [len(eqBars)]float32
}

// eqBars are the bars' height at rest, as a scale of eqHeight (index.css:
// 60%, 100%, 40%), and how long each takes to go up and back down while the
// track plays and no levels are known. The periods are not multiples of one
// another, so the three bars drift in and out of step and the pattern takes
// minutes to come round again, though each bar's own movement is smooth and
// regular: no randomness, so nothing flickers. The bars are, left to right,
// the bass, the mids and the highs (levels.Bass, levels.Mid, levels.High).
var eqBars = [3]struct {
	rest   float32
	period time.Duration
}{{0.6, 1100 * time.Millisecond}, {1, 800 * time.Millisecond}, {0.4, 950 * time.Millisecond}}

// eqLevel is how tall a bar is at time t, as a scale of eqHeight: eqLowest to
// 1 and back over period. Each leg is a smootherstep: the bar lingers a
// moment at the top and the bottom and is quick through the middle, where
// the eye reads the movement.
func eqLevel(period, t time.Duration) float32 {
	t %= period
	if t < 0 {
		t += period
	}
	u := float64(t) / float64(period) // 0 to 1 over the cycle
	s := 1 - math.Abs(2*u-1)          // 0, up to 1 at the half, back to 0
	s = s * s * s * (s*(s*6-15) + 10) // smootherstep
	return eqLowest + (1-eqLowest)*float32(s)
}

// eqMetered is how tall a bar is for a loudness of l (0 to 1), as a scale of
// eqHeight: eqLowest, as a moving bar's least, to 1.
func eqMetered(l float32) float32 { return eqLowest + (1-eqLowest)*min(max(l, 0), 1) }

// eqEase is an ease-out: quick to leave, slow to land, as a bar that drops
// and settles.
func eqEase(u float32) float32 {
	v := 1 - u
	return 1 - v*v*v
}

// EqualiserBars is the now-playing mark: three amber bars (60, 100 and 40% of
// 12 DIPs at rest, 4 wide, 3 apart), moving while the track plays. They are a
// level meter: left to right the loudness of the bass, the mids and the highs
// of what is heard, each rising at once and falling quickly (the measurement
// is the audio engine's: internal/playback/levels), between a quarter of the
// height and all of it. The order is the meter's, not the text's, so it is
// the same in right-to-left languages. Before there is sound (the track
// loading, or just started with its first levels on their way: HeardNothing)
// the bars wait, level and still at a quarter of the height, and follow the
// levels the moment they arrive. Where nothing measures what plays (the
// engine cannot, a lane it cannot follow: HeardUnknown) each bar rises and
// falls on a period of its own instead, quick through the middle and slow at
// the turns.
// Paused, the bars drop to 2 DIP stubs over eqSettle from wherever they
// stood, and rise back into their movement as the track plays again. They
// hold still at rest height while playing under Now Playing or full-screen
// lyrics (an unseen loop still costs every frame) or with motion reduced,
// where a pause drops them at once. The bars are painted at up to 60 a
// second (AmbientFrames) by painting this element alone again: the view is
// not built nor laid out for it, so a long list around it costs nothing per
// frame, and an element that is off screen is not painted, so it asks for
// no frame; the levels are read while painting, from the engine's own store
// of them, and never go through the playback state or the event bus. Settled
// and paused, they ask for none. It replaces a row's index wherever the
// playing track appears, and playing is true only for the row of the item
// that is playing: the levels are those of the item the playback has
// current, so the bars of any other row would show its. It is an image named
// "Now playing" or "Paused".
// playing is a bool, or a function, signal or memo of one: the bars follow it,
// and ease from where they stand as it changes. p says whether the page is
// covered (nil: never) and where the levels come from (nil: nowhere).
func EqualiserBars(playing any, p *MotionPolicy) ui.Element {
	playingOf := getter[bool](playing)
	// What the bars are meant to do: it follows the track playing or paused, a
	// cover over the page and the look's reduced motion.
	want := ui.NewMemo(func() eqWant {
		still := p.Covered() || theme.ReducedMotion()
		w := eqWant{mode: eqDown, still: still}
		if playingOf() {
			w.mode = eqLive
			if still {
				w.mode = eqRest
			}
		}
		return w
	})
	amber := theme.C("amber")
	width := float32(len(eqBars))*eqBarW + float32(len(eqBars)-1)*eqGap
	box := ui.Box().Style(style.Width(width), style.Height(eqHeight)).Role(ui.RoleImage).Label(func() string {
		if playingOf() {
			return i18n.T("Now playing")
		}
		return i18n.T("Paused")
	})
	st := eqState{mode: want.Peek().mode}
	ui.Effect(func() {
		want.Get()
		p.follow() // what is heard changed (MotionPolicy.HeardChanged)
		box.Repaint()
	})
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		w := want.Peek()
		mode, still := w.mode, w.still
		at := pt.Now()
		// What the bars do now: following the audio's loudness where it is
		// known for this frame, waiting where nothing is heard yet (loading,
		// the first levels on their way), else moving on their own.
		shown := mode
		var heard levels.Levels
		if mode == eqLive {
			switch l, h := p.Levels(at); h {
			case HeardLevels:
				shown, heard = eqMeter, l
			case HeardNothing:
				shown = eqWait
			}
		}
		switch {
		case st.mode == shown:
		case st.since.IsZero() && st.mode == mode && shown == eqMeter:
			// Painted for the first time (a row built, scrolled into view) while
			// the audio's levels are known: start there, not from nothing.
			st.mode = shown
		default:
			st.mode, st.since, st.from = shown, at, st.last
		}
		k := float32(1) // how far the bars are from where the mode began to where it puts them
		if d := at.Sub(st.since); !still && !st.since.IsZero() && d < eqSettle {
			k = eqEase(float32(d) / float32(eqSettle))
		}
		now := time.Duration(at.UnixNano()) // any steady origin will do: only the cycles matter
		bottom := r.Y + r.H
		for i, b := range eqBars {
			to := float32(eqFloor)
			switch shown {
			case eqLive:
				to = eqLevel(b.period, now)
			case eqMeter:
				to = eqMetered(heard[i])
			case eqWait:
				to = eqLowest
			case eqRest:
				to = b.rest
			}
			level := st.from[i] + (to-st.from[i])*k
			st.last[i] = level
			x := r.X + float32(i)*(eqBarW+eqGap)
			if k == 1 && shown != eqLive && shown != eqMeter {
				h := eqHeight * level
				pt.Fill(ui.Rect{X: x, Y: bottom - h, W: eqBarW, H: h}, amber, eqRadius)
				continue
			}
			// A bar is drawn whole and squeezed from its foot: Fill rounds a
			// rectangle's edges to whole device pixels, so a bar sized each
			// frame would move its top a pixel at a time, a few times a
			// second at 1x; a transform is applied to the pixels, and the
			// top edge's partial coverage shows as it is.
			pt.Transform(ui.Scaling(1, level).Around(x, bottom), func() {
				pt.Fill(ui.Rect{X: x, Y: bottom - eqHeight, W: eqBarW, H: eqHeight}, amber, eqRadius)
			})
		}
		// Waiting asks for frames too: the levels that end the wait arrive
		// without a build.
		if shown == eqLive || shown == eqMeter || shown == eqWait || k < 1 {
			AmbientFrames(pt)
		}
	})
	return box
}
