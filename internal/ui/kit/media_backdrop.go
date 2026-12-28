package kit

import (
	"image"
	"math"
	"regexp"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// backdropSize is the "<w>x<h>.jpg" a Go-served art path ends in.
var backdropSize = regexp.MustCompile(`/\d+(?:x\d+)?\.jpg($|\?)`)

// BackdropURL is the pre-blurred backdrop of a cover: its art path with the
// size part replaced by "backdrop.jpg" ("" for no art). It is the Src of a
// Backdrop.
func BackdropURL(art string) string {
	if art == "" {
		return ""
	}
	return backdropSize.ReplaceAllString(art, "/backdrop.jpg$1")
}

// BackdropTone is the token a Backdrop's scrim is mixed from.
type BackdropTone int

const (
	// ToneSurface: the bar sits on --surface (the default).
	ToneSurface BackdropTone = iota
	// ToneGround: headers and views sit on --ground.
	ToneGround
)

// BackdropOpts are the options of Backdrop.
type BackdropOpts struct {
	// Src is the pre-blurred tiny JPEG of the cover (the DTO's backdrop
	// URL, "/art/<key>/backdrop.jpg"): the artwork cache makes it in Go,
	// the UI never blurs. A string, or a function, signal or memo of one: a
	// new source fades in over the last.
	Src any
	// Color is the cover's dominant colour ("#rrggbb"), drawn at once while
	// the image decodes. A string, or a function, signal or memo of one.
	Color any
	// Tone is the scrim's token: ToneSurface or ToneGround.
	Tone BackdropTone
	// Scrim is the scrim's opacity where it is not the theme's
	// (--backdrop-scrim): full-screen lyrics are dark in a light theme, and
	// take the dark theme's. 0 is the theme's.
	Scrim float32
	// Drift, when set, moves the wash slowly to and fro. It is worked out in
	// the wash's own paint, which asks for its next paint only when the picture
	// has moved by about a device pixel (Painter.After), so the window repaints
	// a few times a second, not at the display's rate. The caller sets it only
	// where MotionPolicy.Ambient allows.
	Drift *BackdropDrift
	// Beat, when set, has the wash follow the music, so that it is seen: the
	// bass swells the picture by up to 5.5% from its centre and draws it a
	// second time over itself, lighter under a dark scrim and deeper under
	// a light one, at up to 70% (so the part of the wash the scrim passes
	// brightens or deepens and settles); the mids slide it by up to 3% of
	// its width and the highs lift it by up to 2.5% of its height, never
	// nearer an edge of the box than the picture's margin allows. Each band
	// goes through an envelope that eases its loudness (70 ms up and 300 ms
	// down for the bass, slower for the others: see beatTau), so the wash
	// breathes and never flickers. The scrim is never lowered and nothing
	// is drawn over it, and the glow stops at white or black, the covers the
	// text's contrast is worked out against, so the text keeps its contrast.
	// The loudness is read from the policy's Levels while painting; the wash
	// paints itself alone at up to 60 frames a second (AmbientFrames) while
	// there are levels and until the envelope has settled, and is never
	// rebuilt for it. With no sound, a pause or a track nothing measures, it
	// is the wash it was, and asks for no frames. It follows only where
	// MotionPolicy.Ambient allows (so the caller may set it wherever the
	// view shows) and a GPU draws the window: on the CPU each frame would
	// present the whole window. What is painted to match the wash reads the
	// same glow (MotionPolicy.BeatGlow, Wash.AtGlow). Nil: the wash does
	// not follow the music.
	Beat *MotionPolicy
}

// BackdropDrift is the wash's slow motion: a ping-pong between rest and a
// pose scaled by Scale about the centre and moved by (X, Y) of the box's
// width and height, Period each way, eased in and out.
type BackdropDrift struct {
	Start  time.Time
	Period time.Duration
	Scale  float32
	X, Y   float32
}

// at is the pose at now: the extra scale and the offset in DIPs, and the
// time until the picture has moved by a device pixel at the fastest.
func (d *BackdropDrift) at(now time.Time, r ui.Rect, scale float32) (s, dx, dy float32, next time.Duration) {
	if d.Period <= 0 {
		return 1, 0, 0, time.Hour
	}
	ph := float64(now.Sub(d.Start)) / float64(d.Period)
	ph -= 2 * math.Floor(ph/2) // 0..2: out, then back
	if ph > 1 {
		ph = 2 - ph
	}
	e := float32(0.5 - 0.5*math.Cos(math.Pi*ph))
	s, dx, dy = 1+(d.Scale-1)*e, d.X*r.W*e, d.Y*r.H*e
	// The edge that moves furthest, and the peak speed of the eased path.
	travel := max(r.W*(d.Scale-1)/2+abs32(d.X*r.W), r.H*(d.Scale-1)/2+abs32(d.Y*r.H)) * max(scale, 1)
	next = max(time.Duration(float64(d.Period)/(float64(travel)*math.Pi/2)), time.Second/60)
	return s, dx, dy, next
}

func abs32(v float32) float32 { return max(v, -v) }

// backdropZoom is how much larger than its box the tiny image is drawn:
// its edges, which the blur leaves darker, stay out of sight.
const backdropZoom = 1.1

// backdropFade is how long a new image takes to fade in over the last.
const backdropFade = 300 * time.Millisecond

// backdropState is what a Backdrop's paint draws: the image shown, and the one
// it fades over. The main thread's: effects write it and the paint reads it.
type backdropState struct {
	cur, prev *cover // the image shown, and the one it fades over
	// look is what the paint needs of the theme and the options, read again
	// when the look or the colour change.
	hasColour bool
	colour    style.Color
	scrim     style.Color
	lighter   bool
	reduced   bool // Reduce effects: the wash is not drawn
}

// Backdrop is a box whose background is a wash of the cover behind children:
// the cover's dominant colour at once, then the Go pre-blurred tiny image
// scaled to 110% (the GPU's bilinear upscaling gives the softness, nothing is
// blurred live) fading in over 300 ms, under a solid scrim of the surface or
// ground token at the theme's backdrop-scrim opacity (92% light, 86% dark),
// so text keeps 4.5:1 over any cover. Size and place the returned element as
// any box; what it holds draws over the wash.
//
// o.Src and o.Color are strings or functions, signals or memos of one, and
// follow: a new source is decoded before it replaces the last, so a track
// change never flashes an empty frame, and fades in over it. With neither
// image nor colour it draws nothing. Reduce effects hides the wash entirely.
// It is decoration: no role, no input.
//
// The wash's pose is its own paint's: Drift moves it slowly and Beat moves it
// with the music (see BackdropOpts). Both only change where the picture is
// drawn, under the same scrim, and neither builds or lays out the view.
func Backdrop(l *ArtLoader, o BackdropOpts, children func()) ui.Element {
	c := ui.Current()
	box := ui.Box()
	var st backdropState
	srcOf, colourOf := getter[string](o.Src), getter[string](o.Color)
	tone := "surface"
	if o.Tone == ToneGround {
		tone = "ground"
	}

	// The theme and the colour, as the paint needs them. The effect runs again
	// after any theme.Scope around the Backdrop closed, so it keeps its scopes.
	ui.Effect(theme.Keep(func() {
		look := theme.CurrentLook()
		st.reduced = look.ReduceEffects
		st.colour, st.hasColour = ParseHex(colourOf())
		alpha := theme.Current().Scalar["backdrop-scrim"]
		if o.Scrim > 0 {
			alpha = o.Scrim
		}
		st.scrim = theme.C(tone).Alpha(alpha)
		// The beat's second drawing is lighter where the scrim is dark and
		// deeper where it is light: towards the cover the contrast floor is
		// worked out against, white under a dark scrim and black under a light.
		st.lighter = glowing(theme.C(tone))
		box.Repaint()
	}))

	// The cover asked for, and held while the source is.
	pending := ui.NewSignal[*cover](nil)
	ui.Watch(func() string {
		if theme.CurrentLook().ReduceEffects {
			return ""
		}
		return srcOf()
	}, func(src, _ string) {
		cv := l.backdrop(src)
		if cv == nil {
			st.cur, st.prev = nil, nil
			box.Repaint()
		} else {
			l.hold(cv, c)
			ui.OnCleanup(func() { l.release(cv, c) })
		}
		pending.Set(cv)
	})

	// The image shown: a cover replaces the last once it has decoded, and
	// fades in from nothing over it.
	fade := ui.NewAnimated(1, ui.Animation{})
	ui.Watch(func() *cover {
		cv := pending.Get()
		if cv == nil {
			return nil
		}
		cv.ver.Track()
		if cv.bitmap() == nil {
			return nil
		}
		return cv
	}, func(cv, _ *cover) {
		if cv == nil || cv == st.cur {
			return
		}
		l.hold(cv, c)
		ui.OnCleanup(func() { l.release(cv, c) })
		st.prev, st.cur = st.cur, cv
		fade.Jump(0) // each image fades in from nothing, Play goes on from where the value stands
		fade.Play([]ui.Keyframe{{At: 0, Value: 0}, {At: backdropFade, Value: 1, Ease: theme.Current().Motion["backdrop"].Ease}})
		box.Repaint()
	})
	ui.Effect(func() {
		fade.Get()
		box.Repaint()
	})

	drift, beat := o.Drift, o.Beat
	if beat != nil {
		// The wash paints itself alone, asking for frames by what it hears: it
		// looks again when the policy changes (MotionPolicy.HeardChanged).
		ui.Effect(func() {
			beat.follow()
			box.Repaint()
		})
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if st.reduced || (st.cur == nil && !st.hasColour) {
			return
		}
		shown := fade.Peek()
		if shown >= 1 {
			st.prev = nil
		}
		cur, prev := st.cur, st.prev
		if st.hasColour {
			p.Fill(r, st.colour, 0)
		}
		img := r
		var glow float32
		if drift != nil || beat != nil {
			s, dx, dy := float32(1), float32(0), float32(0)
			if drift != nil {
				var next time.Duration
				s, dx, dy, next = drift.at(p.Now(), r, p.Scale())
				p.RepaintAfter(next)
			}
			if beat != nil && (cur != nil || prev != nil) {
				e := beat.followBeat(p)
				bs, bx, by := e.pose(r)
				s, dx, dy = s*bs, dx+bx, dy+by
				mx, my := beatReach(r, s)
				dx, dy = min(max(dx, -mx), mx), min(max(dy, -my), my)
				glow = e.glow()
			}
			img = ui.Rect{X: r.X + r.W*(1-s)/2 + dx, Y: r.Y + r.H*(1-s)/2 + dy, W: r.W * s, H: r.H * s}
		}
		p.Clip(r, 0, func() {
			if prev != nil {
				drawBackdropImage(p, img, prev, 1)
			}
			if cur != nil {
				drawBackdropImage(p, img, cur, shown)
				if glow >= 1.0/255 {
					if gb := cur.pulse(st.lighter); gb != nil {
						drawBackdropBitmap(p, img, gb, glow*shown)
					}
				}
			}
		})
		p.Fill(r, st.scrim, 0)
	})
	if children != nil {
		box.Children(children)
	}
	return box
}

// drawBackdropImage draws the cover's bitmap over r at backdropZoom, filling
// it (cropped to r's shape) at opacity a.
func drawBackdropImage(p *ui.Painter, r ui.Rect, cv *cover, a float32) {
	bmp := cv.bitmap()
	if bmp == nil {
		return
	}
	cv.drawn()
	drawBackdropBitmap(p, r, bmp, a)
}

// drawBackdropBitmap is drawBackdropImage for a bitmap of the cover's shape.
func drawBackdropBitmap(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, a float32) {
	if a <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	w, h := bmp.Size()
	if w == 0 || h == 0 {
		return
	}
	// The part of the bitmap that covers r.
	src := ui.Rect{W: float32(w), H: float32(h)}
	if bw, bh := float32(w)/float32(h), r.W/r.H; bw > bh {
		src.W = float32(h) * r.W / r.H
		src.X = (float32(w) - src.W) / 2
	} else {
		src.H = float32(w) * r.H / r.W
		src.Y = (float32(h) - src.H) / 2
	}
	dst := ui.Rect{
		X: r.X - r.W*(backdropZoom-1)/2, Y: r.Y - r.H*(backdropZoom-1)/2,
		W: r.W * backdropZoom, H: r.H * backdropZoom,
	}
	var tint style.Color
	if a < 1 {
		tint = style.RGBA(255, 255, 255, a)
	}
	p.ImageRegion(bmp, src, dst, ui.ImageOptions{Tint: tint})
}

// Wash is what a Backdrop of some options shows, as colours can be read from
// it: the cover's colour under the scrim.
type Wash struct {
	base   style.Color // the tone's own colour, where the Backdrop draws nothing
	under  style.Color // the colour behind the image, when there is one
	hasCol bool        // under is set
	tiny   image.Image // the image's pixels, once decoded
	scrim  float32
}

// WashOf is the Wash of a Backdrop with o: it asks the loader for the backdrop
// and reads the options as they are now. Read in a binding it is followed: it
// runs again when o's source or colour change and when the backdrop arrives.
// What fades into the wash (a sheet of text, say) fades to its colour, so the
// edge does not show.
func (l *ArtLoader) WashOf(o BackdropOpts) Wash {
	tone := "surface"
	if o.Tone == ToneGround {
		tone = "ground"
	}
	w := Wash{base: theme.C(tone), scrim: theme.Current().Scalar["backdrop-scrim"]}
	if o.Scrim > 0 {
		w.scrim = o.Scrim
	}
	if theme.ReduceEffects() {
		return w // the Backdrop draws nothing
	}
	if c, ok := ParseHex(getter[string](o.Color)()); ok {
		w.under, w.hasCol = c, true
	}
	if cv := l.backdrop(getter[string](o.Src)()); cv != nil {
		cv.ver.Track()
		if cv.state == coverReady {
			w.tiny = cv.tiny
		}
	}
	return w
}

// At is the colour the Backdrop shows at (x, y) when laid over box (both in
// window DIPs): the image under the scrim as it draws it, the tone's own
// colour where it draws nothing (no image or colour yet, or reduce effects).
func (w Wash) At(box ui.Rect, x, y float32) style.Color { return w.AtGlow(box, x, y, 0) }

// AtGlow is At for a wash whose beat has its second drawing at opacity glow
// (MotionPolicy.BeatGlow): what is painted to match the wash follows it, so
// that its edge does not show while the wash breathes.
func (w Wash) AtGlow(box ui.Rect, x, y, glow float32) style.Color {
	under := w.under
	switch {
	case w.tiny != nil && box.W > 0 && box.H > 0:
		under = sampleBackdrop(w.tiny, box, x, y)
		if glow > 0 {
			lighter := glowing(w.base)
			mix := func(c uint8) uint8 {
				f := float64(c) / 255
				return uint8((f+(pulseOf(f, lighter)-f)*float64(glow))*255 + 0.5)
			}
			under = style.RGB(mix(under.R), mix(under.G), mix(under.B))
		}
	case !w.hasCol:
		return w.base
	}
	mix := func(over, under uint8) uint8 { return uint8(w.scrim*float32(over) + (1-w.scrim)*float32(under) + 0.5) }
	return style.RGB(mix(w.base.R, under.R), mix(w.base.G, under.G), mix(w.base.B, under.B))
}

// sampleBackdrop is the picture's colour at (x, y) of box when drawn as
// drawBackdropImage draws it: filling box, cropped to its shape, at
// backdropZoom, sampled bilinearly as the GPU does.
func sampleBackdrop(img image.Image, box ui.Rect, x, y float32) style.Color {
	b := img.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	if w == 0 || h == 0 {
		return style.Color{}
	}
	src := ui.Rect{W: w, H: h}
	if bw, bh := w/h, box.W/box.H; bw > bh {
		src.W = h * box.W / box.H
		src.X = (w - src.W) / 2
	} else {
		src.H = w * box.H / box.W
		src.Y = (h - src.H) / 2
	}
	dw, dh := box.W*backdropZoom, box.H*backdropZoom
	u := min(max((x-(box.X-box.W*(backdropZoom-1)/2))/dw, 0), 1)
	v := min(max((y-(box.Y-box.H*(backdropZoom-1)/2))/dh, 0), 1)
	// Texel centres sit half a texel in.
	sx, sy := src.X+u*src.W-0.5, src.Y+v*src.H-0.5
	x0, y0 := int(math.Floor(float64(sx))), int(math.Floor(float64(sy)))
	fx, fy := sx-float32(x0), sy-float32(y0)
	at := func(ix, iy int) [3]float32 {
		ix, iy = min(max(ix, 0), b.Dx()-1), min(max(iy, 0), b.Dy()-1)
		r, g, bl, _ := img.At(b.Min.X+ix, b.Min.Y+iy).RGBA()
		return [3]float32{float32(r >> 8), float32(g >> 8), float32(bl >> 8)}
	}
	c00, c10, c01, c11 := at(x0, y0), at(x0+1, y0), at(x0, y0+1), at(x0+1, y0+1)
	var out [3]uint8
	for i := range out {
		top := c00[i]*(1-fx) + c10[i]*fx
		bot := c01[i]*(1-fx) + c11[i]*fx
		out[i] = uint8(top*(1-fy) + bot*fy + 0.5)
	}
	return style.RGB(out[0], out[1], out[2])
}
