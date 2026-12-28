package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// SeekOpts are what a SeekDrag follows.
type SeekOpts struct {
	// Playing tells whether the song plays and Length how long it is (0 when
	// unknown); Live is the position now, the clock's (store.Playback's
	// Position). All three are read where they change, in bindings.
	Playing func() bool
	Length  func() time.Duration
	Live    func() time.Duration
	// Commit is called, once, with the position to seek to when the pointer
	// lets go of the slider (or a key moved it).
	Commit func(to time.Duration)
	// Motion says whether the page is covered (nil: never): a covered bar
	// asks for no frames, and shows the position at each second.
	Motion *MotionPolicy
	// Visible tells whether the window shows (a function, followed); while
	// it does not (closed to the tray, a mini player hidden) the bar's
	// second timer is not armed, and it is armed again, the position shown
	// at once, as the window shows. Nil takes Motion's Visible when Motion
	// is set, else the window always shows.
	Visible func() bool
}

// SeekDrag is a seek bar while the user drags it: the position shown is the
// dragged one, and the seek is made once, when the pointer lets go (or a key
// moved the slider). The bar, the mini player and the video view each hold
// one, made with NewSeekDrag where their view is.
type SeekDrag struct {
	o      SeekOpts
	value  *ui.Signal[float64] // the slider's value, in seconds
	active *ui.Signal[bool]    // the user moves the slider, the seek not yet committed
	tick   *ui.Signal[int]     // counts the seconds the song plays through, while it does
	held   bool                // the pointer holds the slider
	cancel func()              // the timer of the next second
}

// NewSeekDrag makes the follower of a seek bar. Make it where the bar is.
func NewSeekDrag(o SeekOpts) *SeekDrag {
	c := ui.Current()
	d := &SeekDrag{o: o, active: ui.NewSignal(false), tick: ui.NewSignal(0)}
	d.value = ui.NewSignal(ui.Untrack(func() float64 { return o.Live().Seconds() }))
	// The slider shows where the song is, unless the user moves it.
	ui.Watch(func() float64 { d.tick.Get(); return o.Live().Seconds() }, func(secs, _ float64) {
		if !d.active.Peek() {
			d.value.Set(secs)
		}
	})
	visible := func() bool {
		switch {
		case o.Visible != nil:
			return o.Visible()
		case o.Motion != nil:
			return o.Motion.Visible()
		}
		return true
	}
	// A timer for the next second, while the song plays, nobody drags and the
	// window shows.
	shown := true
	ui.WatchFunc(func() bool {
		o.Playing()
		o.Length()
		d.active.Get()
		d.tick.Get()
		return visible()
	}, func(vis, _ bool) {
		if d.cancel != nil {
			d.cancel()
			d.cancel = nil
		}
		if !vis {
			shown = false
			return
		}
		if !shown {
			// The window shows again: the position it shows is the clock's now.
			shown = true
			d.tick.Set(d.tick.Peek() + 1)
			return
		}
		pos, dur := o.Live(), o.Length()
		if !o.Playing() || d.active.Peek() || (dur > 0 && pos >= dur) {
			return
		}
		// A millisecond past the boundary: the position is whole
		// milliseconds, and a timer is never early but the clock it is read
		// against may be.
		d.cancel = c.After(time.Second-pos%time.Second+time.Millisecond, func() {
			d.cancel = nil
			d.tick.Set(d.tick.Peek() + 1)
		})
	}, nil)
	ui.OnCleanup(func() {
		if d.cancel != nil {
			d.cancel()
		}
	})
	return d
}

// Active reports whether the slider is being dragged (or has a move that is
// not yet committed), followed.
func (d *SeekDrag) Active() bool { return d.active.Get() }

// Pos is the position to show: the dragged one, or live. It is followed: it
// changes as the song plays through each second, and as the user drags.
func (d *SeekDrag) Pos() time.Duration {
	d.tick.Get()
	if d.active.Get() {
		return time.Duration(d.value.Get() * float64(time.Second))
	}
	return d.o.Live()
}

// commit ends a drag with the seek.
func (d *SeekDrag) commit() {
	if !d.active.Peek() {
		return
	}
	to := time.Duration(d.value.Peek() * float64(time.Second))
	d.active.Set(false)
	if d.o.Commit != nil {
		d.o.Commit(to)
	}
}

// Slider makes the seek bar: a Slider of the song's length in seconds,
// whose fill and thumb follow the clock between builds (Playhead) while the
// song plays, and the pointer while it is dragged. The seek is made once, as
// the pointer lets go (or at once for a key). o's Playhead is filled in.
func (d *SeekDrag) Slider(o SliderOpts) ui.Element {
	o.Playhead = d.playhead()
	sl := Slider(d.value, 0, func() float64 { return d.o.Length().Seconds() }, o)
	// These run before the slider's own: a key moves it from where the song
	// is, and a press or release tells whether the pointer holds it.
	sl.OnKey(func(ui.KeyEvent) bool {
		if !d.active.Peek() {
			d.value.Set(d.o.Live().Seconds())
		}
		return false
	})
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				d.held = true
			}
		case ui.PointerRelease, ui.PointerCancel:
			d.held = false
			d.commit()
		}
	})
	sl.OnChange(func() {
		d.active.Set(true)
		if !d.held {
			d.commit()
		}
	})
	return sl
}

// Playhead is where a seek bar's song is, frame by frame. A bar that read
// the position when the view was built could move only as often as the view
// was built, and each build is the whole window's work; a Playhead is read
// in the slider's Draw callback instead, which asks for the next frame
// (AmbientFrames: 60 a second on a GPU; the view is not built nor laid
// out for it) and paints the fill and the thumb at the clock's position
// through a transform, which the device's pixels do not round (Painter.Fill
// rounds a rectangle's edges to whole pixels: the edge of a fill sized each
// frame would move in steps of one). The zero Playhead is a bar that does
// not move by itself, as for a value that is not a song's position.
type Playhead struct {
	drag *SeekDrag
}

// playhead is the playhead of d's bar: it follows the playback position now
// (SeekOpts.Live, a function of the clock alone), only while the song plays,
// its length is known and nobody drags (which it finds out as it paints).
func (d *SeekDrag) playhead() Playhead { return Playhead{drag: d} }

// Playhead is the playhead of d's bar, for a seek bar drawn by hand: call
// Frac, Fill and Travel in the Draw callback of the element Slider returns
// (a Draw given to it replaces the slider's own paint).
func (d *SeekDrag) Playhead() Playhead { return d.playhead() }

// moving reports whether the bar follows the clock now: its song plays and
// nobody drags. The drag is read as the frame is painted, after the
// slider's own update of it, so the first frame of a drag already shows
// the pointer.
func (h Playhead) moving() bool {
	if h.drag == nil {
		return false
	}
	o := h.drag.o
	return o.Playing() && o.Length() > 0 && o.Live != nil && !h.drag.active.Peek()
}

// follow reads what decides whether the bar moves, followed: the slider
// repaints as it changes.
func (h Playhead) follow() {
	if h.drag == nil {
		return
	}
	h.drag.o.Playing()
	h.drag.o.Length()
	h.drag.active.Get()
}

// Frac is how far along the bar the song is, from 0 to 1, in the frame pt
// paints: at when the playhead does not follow the clock (the position the
// view was built with), else the clock's. Call it in the Draw callback; it
// asks for the next frame while the bar moves, unless motion is reduced or
// the page is covered.
func (h Playhead) Frac(pt *ui.Painter, at float32) float32 {
	if !h.moving() {
		return at
	}
	o := h.drag.o
	span := max(o.Length().Seconds(), 1)
	secs := o.Live().Seconds()
	if secs < span && !theme.ReducedMotion() && !o.Motion.Covered() {
		AmbientFrames(pt)
	}
	return float32(min(max(secs/span, 0), 1))
}

// Fill paints the filled part of a bar: full is the fill at its longest, k
// (0 to 1) how much of its length is filled, from its left edge, or from its
// right one when fromRight. While the bar moves, full is drawn whole and
// squeezed by k from the edge it grows from, so that its far edge moves by
// fractions of a pixel; still, the shortened rectangle is filled and its
// edges are whole pixels, crisp.
func (h Playhead) Fill(pt *ui.Painter, full ui.Rect, k float32, fromRight bool, color s.Color, radius float32) {
	if k <= 0 || full.W <= 0 {
		return
	}
	if !h.moving() {
		r := full
		r.W *= k
		if fromRight {
			r.X = full.X + full.W - r.W
		}
		pt.Fill(r, color, radius)
		return
	}
	ox := full.X
	if fromRight {
		ox += full.W
	}
	pt.Transform(ui.Scaling(k, 1).Around(ox, full.Y), func() { pt.Fill(full, color, radius) })
}

// Travel draws a mark (a thumb) that has moved dx along the bar from where
// it rests at the bar's start. draw paints it, given the distance it has to
// move itself: all of dx while the bar is still, where the mark's edges are
// whole pixels, none while it moves (the mark is moved by a transform instead,
// to a fraction of a pixel).
func (h Playhead) Travel(pt *ui.Painter, dx float32, draw func(off float32)) {
	if !h.moving() {
		draw(dx)
		return
	}
	pt.Transform(ui.Translation(dx, 0).Around(0, 0), func() { draw(0) })
}
