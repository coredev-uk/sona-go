package kit

import (
	"math"
	"regexp"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ArtOpts are the options of Artwork.
type ArtOpts struct {
	// Radius rounds the corners in DIPs; 0 is the theme's artwork radius
	// (4), Round makes a circle.
	Radius float32
	// Round is a circle (people, artists) with the person glyph as the
	// placeholder.
	Round bool
	// Edge draws the 1px line at 6% ink inside the edge, so pale covers do
	// not dissolve into the ground (docs/design.md, "Artwork").
	Edge bool
	// Placeholder is the Lucide glyph shown while there is no picture: "music"
	// (and "user" for Round) by default.
	Placeholder string
	// Fallback replaces the glyph and its --hover square while there is no
	// picture: it builds elements that fill the cover's box (PersonAvatar's
	// initials), once each time the picture goes. The picture still shows
	// when it arrives.
	Fallback func()
	// A11yLabel names a cover that matters for assistive technology; covers
	// are decorations without it.
	A11yLabel string
	// Aspect is the box's width over its height (16.0/9 for a video frame);
	// 0 is square. size is the width. The height is rounded to whole DIPs
	// (ArtBox), so any ratio, raw or worked out, lands on whole pixels.
	Aspect float32
	// Contain shows the whole picture inside the box at its own shape, read
	// from the "<w>x<h>.jpg" of the URL (a banner stays wide), where the
	// default fills the box (Apple crops artwork to the box asked for). The
	// picture is decoded at the contained size.
	Contain bool
}

// sizePart is the "<w>x<h>.jpg" (or "<n>.jpg", n×n) a Go-served art URL
// ends in: the shape Apple serves the artwork in (lib/art.ts).
var sizePart = regexp.MustCompile(`/(\d+)(?:x(\d+))?\.jpg(?:$|\?)`)

// ArtAspect is the width over the height of the artwork behind a Go URL; 1
// when it names no size. A caller that must place a picture it has not
// decoded yet (a list's thumbnail) reads the shape from it.
func ArtAspect(src string) float32 {
	m := sizePart.FindStringSubmatch(src)
	if m == nil {
		return 1
	}
	w, _ := strconv.Atoi(m[1])
	h := w
	if m[2] != "" {
		h, _ = strconv.Atoi(m[2])
	}
	if w <= 0 || h <= 0 {
		return 1
	}
	return float32(w) / float32(h)
}

// containBox is the largest box of the given aspect that fits w×h.
func containBox(w, h, aspect float32) (float32, float32) {
	if aspect >= w/h {
		return w, w / aspect
	}
	return h * aspect, h
}

// Artwork shows a cover at an exact size: src is the artwork's Go-served
// URL from a DTO ("/art/<key>/…", the size in it ignored) or an Apple
// template, size the box's width in DIPs. The picture is fetched from the
// artwork cache and decoded at size × the window's scale device pixels off
// the main thread (ArtLoader), so it is never resampled while painting; a
// --hover square with a 40%-ink glyph shows until it is ready, and stays if
// it fails (it is asked for again after 5 s and 30 s). The CPU copy of the
// pixels is dropped once the cover has been drawn twice. It runs once: a
// cover that changes is made anew (ui.DynamicOn on its src), and it holds the
// cover until it goes.
func Artwork(l *ArtLoader, src string, size float32, o ArtOpts) ui.Element {
	w, h := ArtBox(size, o.Aspect)
	return artFrame(l, src, w, h, o, false)
}

// FluidArtwork is a cover that fills its container's width (grid tiles) at
// the aspect of o (square, or 16:9 for a music video's frame). size is the
// largest width it renders at: the picture is decoded for it, so the request
// stays exact, and the box scales it down to the width it gets. The
// placeholder glyph is 40% of size.
func FluidArtwork(l *ArtLoader, src string, size float32, o ArtOpts) ui.Element {
	w, h := ArtBox(size, o.Aspect)
	return artFrame(l, src, w, h, o, true)
}

// PrefetchArtwork has the loader fetch and decode the cover that Artwork would
// show for the same arguments before anything shows it: a lead that is about to
// rotate in, the tiles a list will scroll to. It builds nothing and draws
// nothing. The cover comes after every cover on screen or built into the
// page, and like them it is called off when what asked for it goes: call it in
// a component's body, or in a ui.Watch's apply for a cover that changes, for
// as long as the cover is worth having.
func PrefetchArtwork(l *ArtLoader, src string, size float32, o ArtOpts) {
	if l == nil {
		return
	}
	w, h := ArtBox(size, o.Aspect)
	pw, ph := artPicture(src, w, h, o)
	c := ui.Current()
	v := l.view()
	ui.Watch(func() float32 {
		l.scaleVer.Track()
		return l.scaleOf(v)
	}, func(float32, float32) {
		cv := l.cover(v, rankAhead, src, pw, ph)
		l.hold(cv, c)
		ui.OnCleanup(func() { l.release(cv, c) })
	})
}

// ArtBox is the box Artwork and FluidArtwork build for a cover size wide at
// aspect (width over height; 0 is square): its height is rounded to whole
// DIPs, so the picture, asked for at the box, lands on whole pixels and is
// not resampled. A caller that frames the cover in a box of its own sizes it
// with this.
func ArtBox(size, aspect float32) (w, h float32) {
	if aspect <= 0 {
		return size, size
	}
	return size, float32(math.Round(float64(size / aspect)))
}

// artPicture is the size the picture of src is asked for in a box of w×h: the
// box, or for Contain the artwork's own shape inside it.
func artPicture(src string, w, h float32, o ArtOpts) (float32, float32) {
	if o.Contain {
		return containBox(w, h, ArtAspect(src))
	}
	return w, h
}

func artFrame(l *ArtLoader, src string, w, h float32, o ArtOpts, fluid bool) ui.Element {
	tk := theme.Current()
	radius := o.Radius
	if radius == 0 {
		radius = tk.Radius["sm"]
	}
	if o.Round {
		radius = tk.Radius["full"]
	}

	// The picture is asked for at the box, or for Contain at the artwork's
	// own shape inside it, at the scale the window paints at: the scale is
	// only learned from a paint, so the first ask may be at the wrong one and
	// is made again (the Watch follows scaleVer). The cover is held while the
	// element lives and followed through its Version.
	pw, ph := artPicture(src, w, h, o)
	c := ui.Current()
	v := l.view()
	cur := ui.NewSignal[*cover](nil)
	bmp := ui.NewMemo(func() *ui.Bitmap {
		cv := cur.Get()
		if cv == nil {
			return nil
		}
		cv.ver.Track()
		return cv.bitmap()
	})
	attrs := []s.Attr{s.Radius(radius), s.Overflow(s.Clip)}
	if fluid {
		attrs = append(attrs, s.Width(s.Fill), s.AspectRatio(w/h))
	} else {
		attrs = append(attrs, s.Width(w), s.Height(h))
	}
	if o.Fallback == nil {
		hover := theme.C("hover")
		attrs = append(attrs, s.Background(func() s.Color {
			if bmp.Get() == nil {
				return hover
			}
			return s.Transparent
		}))
	}
	box := ui.Box().Style(attrs...)
	if o.A11yLabel != "" {
		box.Label(o.A11yLabel)
	}
	// It is wanted first when the box showed in the last frame.
	inView := box.InView(ui.InViewOptions{})
	ui.Watch(func() float32 {
		l.scaleVer.Track()
		return l.scaleOf(v)
	}, func(float32, float32) {
		r := rankBuilt
		if inView.Peek() {
			r = rankView
		}
		cv := l.cover(v, r, src, pw, ph)
		l.hold(cv, c)
		ui.OnCleanup(func() { l.release(cv, c) })
		cur.Set(cv)
	})
	ui.Watch(inView.Get, func(in, _ bool) {
		if cv := cur.Peek(); in && cv != nil {
			l.want(cv, rankView)
		}
	})
	box.Draw(func(p *ui.Painter, _ ui.Rect) {
		l.noteScale(v, p.Scale())
		if cv := cur.Peek(); cv != nil && bmp.Peek() != nil {
			cv.drawn() // the CPU pixels go once the GPU has them
		}
	})
	box.Children(func() {
		keptShow(func() bool { return bmp.Get() != nil }, func() {
			fit := ui.Cover
			if o.Contain {
				fit = ui.Contain
			}
			// (A Draw callback on the image would replace its own painting: the
			// box's counts the frames the cover shows in.)
			img := ui.Image(func() ui.ImageSource {
				if b := bmp.Get(); b != nil {
					return b
				}
				return nil
			}).Fit(fit)
			if fluid {
				img.Style(s.Radius(radius), s.Width(s.Fill), s.Height(s.Fill))
			} else {
				img.Style(s.Radius(radius), s.Width(w), s.Height(h))
			}
		}, func() {
			if o.Fallback != nil {
				o.Fallback()
				return
			}
			placeholder(w, h, o, fluid)
		})
	})
	if o.Edge {
		// Over the picture (or the fallback), inside its edge, as an
		// outline with a -1px offset (a border would take room from it,
		// and the picture is decoded for the whole box).
		edge := theme.C("edge")
		box.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if bmp.Peek() != nil || o.Fallback != nil {
				p.Border(r, edge, 1, radius)
			}
		})
		ui.Effect(func() {
			bmp.Get()
			box.Repaint()
		})
	}
	return box
}

// placeholder is the missing-art glyph, centred: 40% ink, 1.5 stroke, 40%
// of the box (at least 12) on a --hover square.
func placeholder(w, h float32, o ArtOpts, fluid bool) {
	name := o.Placeholder
	if name == "" {
		name = "music"
		if o.Round {
			name = "user"
		}
	}
	glyph := max(12, min(w, h)*0.4)
	attrs := []s.Attr{s.Align(s.Center), s.Justify(s.Center)}
	if fluid {
		attrs = append(attrs, s.Width(s.Fill), s.Height(s.Fill))
	} else {
		attrs = append(attrs, s.Width(w), s.Height(h))
	}
	ui.Row().Style(attrs...).Children(func() {
		ui.Icon(theme.Icon(name)).Style(s.FontSize(glyph), s.TextColor(theme.C("ink").Alpha(0.4)))
	})
}
