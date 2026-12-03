package kit

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Plate is one picture of a Plates layer, placed in the layer's box in DIPs.
// A cover is square: it is decoded at Rect.W (Rect.H is Rect.W), so it is
// never resampled while painting, and a plate of the same Src and size as an
// Artwork on screen shares its bitmap. With Blur it is the cover's
// pre-blurred backdrop instead (BackdropURL of Src, a few kilobytes made in
// Go), stretched over Rect at backdropZoom and cropped to it, as Backdrop
// draws one: a field of the cover's colours, never a recognisable picture.
type Plate struct {
	Src   string
	Rect  ui.Rect
	Alpha float32
	Blur  bool
}

// PlatesOpts are the options of Plates.
type PlatesOpts struct {
	Plates []Plate
	// In is when the layer began to fade in, Out when it began to fade out,
	// each over the backdrop's 300 ms; zero for none (shown whole, staying).
	In, Out time.Time
	// Hold builds the layer and asks for its pictures but draws nothing: it
	// waits to be shown (the caller then sets In).
	Hold bool
	// Drift, when set, moves every plate together, slowly to and fro.
	Drift *PlateDrift
	// Scrim, when above 0, lays the ground token over the whole box after
	// the plates, at Scrim once the layer is whole. While the layer fades
	// it is σ = S·f / (1 − S + S·f) at the fade f, the least that keeps the
	// colour under it no further from the ground than 1 − S of any cover:
	// what lay under the layer was a wash at S (or the ground), and the
	// plates are drawn at f. Text over it therefore keeps the contrast it
	// has over a Backdrop all through the fade, with no step as it begins.
	// It is not masked: lay it as a layer of its own over plates that are.
	Scrim float32
}

// PlateDrift is the layer's slow motion: a linear move to (X, Y) DIPs over
// Period, then back over the next, from Start; whole pictures only
// translate. Set it only where MotionPolicy.Ambient allows.
type PlateDrift struct {
	Start  time.Time
	Period time.Duration
	X, Y   float32
}

// at is the offset at now in DIPs, on whole device pixels, and how long
// until it moves by the next device pixel.
func (d *PlateDrift) at(now time.Time, scale float32) (dx, dy float32, next time.Duration) {
	travel := max(abs32(d.X), abs32(d.Y)) * max(scale, 1)
	if d.Period <= 0 || travel <= 0 {
		return 0, 0, time.Hour
	}
	ph := float64(now.Sub(d.Start)) / float64(d.Period)
	ph -= 2 * math.Floor(ph/2) // 0..2: out, then back
	if ph > 1 {
		ph = 2 - ph
	}
	px := func(v float32) float32 {
		if scale <= 0 {
			return v
		}
		return float32(math.Round(float64(v*scale))) / scale
	}
	e := float32(ph)
	return px(d.X * e), px(d.Y * e), max(time.Duration(float64(d.Period)/float64(travel)), time.Second/framesAmbient)
}

// plateFade is a layer's opacity at now, faded in from in and out from out
// (zero: none) over backdropFade, eased as a backdrop fades, and whether it
// is still changing.
func plateFade(now, in, out time.Time, ease ui.Easing) (f float32, moving bool) {
	part := func(from time.Time) (float32, bool) {
		if from.IsZero() {
			return 1, false
		}
		k := float32(now.Sub(from)) / float32(backdropFade)
		if k >= 1 {
			return 1, false
		}
		k = max(k, 0)
		if ease != nil {
			k = ease(k)
		}
		return k, true
	}
	fin, a := part(in)
	f = fin
	if !out.IsZero() {
		fo, b := part(out)
		f, a = fin*(1-fo), a || b
	}
	return min(max(f, 0), 1), a
}

// plateScrim is the scrim's opacity over a layer at fade f, for a scrim of
// s once whole (PlatesOpts.Scrim).
func plateScrim(s, f float32) float32 {
	if s <= 0 || f <= 0 {
		return 0
	}
	return s * f / (1 - s + s*f)
}

type platesState struct {
	built bool
	// known: the plate's picture was ready in a build; ready: when it
	// arrived, if after the layer showed (it fades in from then), else zero.
	known []bool
	ready []time.Time
}

// Plates is a layer of whole pictures, decoration under a page: each plate's
// cover at its size (or its pre-blurred backdrop with Blur) at its opacity,
// in one element whose Draw paints them all, cropped to the box. Size and
// place the returned element as any box, and mask it (MaskLinearGradient,
// Masks) to dissolve it where words will stand.
//
// Pictures are decoded once, at the size they show, off the main thread by
// the loader, and kept; nothing is blurred, scaled or composed while
// painting. A picture that has not arrived shows nothing (never a
// placeholder); one that arrives after the layer showed fades in (at once
// under reduced motion). The layer fades in and out over 300 ms from In and
// Out, and drifts from the clock in its paint (Drift), asking for its next
// paint only when a picture has moved by a device pixel (kit.AmbientFrames
// at the most), never a build. Reduce effects draws nothing. It takes no
// input and is hidden from assistive technology.
func Plates(c *ui.Context, l *ArtLoader, o PlatesOpts) ui.Element {
	box := ui.Box(c).IgnoreInput(true).AccessHidden(true)
	if theme.ReduceEffects() || l == nil {
		return box
	}
	v := l.view(c)
	st := ui.Local(box, "plates", func() platesState { return platesState{} })
	n := len(o.Plates)
	if len(st.known) != n {
		// Other plates (the window's size changed): what is ready shows
		// whole, as on a first build.
		st.known, st.ready, st.built = make([]bool, n), make([]time.Time, n), false
	}
	rank := rankBuilt
	if box.InView() {
		rank = rankView
	}
	now := c.Now()
	covers := make([]*cover, n)
	for i, pl := range o.Plates {
		var cv *cover
		switch {
		case pl.Src == "":
		case pl.Blur:
			cv = l.backdrop(c, BackdropURL(pl.Src))
		default:
			cv = l.cover(v, rank, pl.Src, pl.Rect.W, pl.Rect.W)
		}
		covers[i] = cv
		if !st.known[i] && cv.bitmap() != nil {
			st.known[i] = true
			if st.built && !o.Hold && !theme.ReducedMotion() {
				st.ready[i] = now
			}
		}
	}
	if !o.Hold {
		st.built = true
	}
	plates, known, ready := o.Plates, slices.Clone(st.known), slices.Clone(st.ready)
	in, out, hold, drift, scrim := o.In, o.Out, o.Hold, o.Drift, o.Scrim
	ease := theme.Current().Motion["backdrop"].Ease
	ground := theme.C("ground")
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		l.painted(v, p.Scale())
		if hold {
			return
		}
		at := p.Now()
		f, fading := plateFade(at, in, out, ease)
		if f <= 0 && !fading {
			return
		}
		var dx, dy float32
		if drift != nil {
			var next time.Duration
			dx, dy, next = drift.at(at, p.Scale())
			if next <= time.Second/framesSoftware {
				AmbientFrames(p)
			} else {
				p.After(next)
			}
		}
		p.Clip(r, 0, func() {
			for i, pl := range plates {
				cv := covers[i]
				if !known[i] || cv.bitmap() == nil {
					continue
				}
				a := pl.Alpha * f
				if t := ready[i]; !t.IsZero() {
					k, moving := plateFade(at, t, time.Time{}, ease)
					a *= k
					fading = fading || moving
				}
				if a <= 0 {
					continue
				}
				dst := ui.Rect{X: r.X + pl.Rect.X + dx, Y: r.Y + pl.Rect.Y + dy, W: pl.Rect.W, H: pl.Rect.H}
				if pl.Blur {
					p.Clip(dst, 0, func() { drawBackdropImage(p, dst, cv, a) })
					continue
				}
				dst.H = dst.W
				drawPlate(p, dst, cv, a)
			}
		})
		if s := plateScrim(scrim, f); s > 0 {
			p.Fill(r, ground.Alpha(s), 0)
		}
		if fading {
			AnimationFrames(p)
		}
	})
	return box
}

// drawPlate draws a cover's bitmap, decoded at dst's size, over dst at
// opacity a.
func drawPlate(p *ui.Painter, dst ui.Rect, cv *cover, a float32) {
	bmp := cv.bitmap()
	if bmp == nil {
		return
	}
	cv.drawn()
	var tint ui.Color
	if a < 1 {
		tint = ui.Color{R: 255, G: 255, B: 255, A: max(1, uint8(a*255+0.5))}
	}
	p.ImageRegion(bmp, ui.Rect{}, dst, ui.ImageOptions{Tint: tint})
}

// PrefetchPlates has the loader fetch and decode the pictures of plates
// before a Plates shows them, as PrefetchArtwork does for Artwork: the same
// sizes, so showing them asks for nothing more. Call it in every build
// while they are worth having.
func PrefetchPlates(c *ui.Context, l *ArtLoader, plates []Plate) {
	if l == nil || theme.ReduceEffects() {
		return
	}
	v := l.view(c)
	l.begin(v)
	for _, pl := range plates {
		switch {
		case pl.Src == "":
		case pl.Blur:
			if src := BackdropURL(pl.Src); src != "" {
				l.ask(v, artKey{src: src}, rankAhead)
			}
		default:
			l.cover(v, rankAhead, pl.Src, pl.Rect.W, pl.Rect.W)
		}
	}
}
