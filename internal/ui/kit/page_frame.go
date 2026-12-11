package kit

import (
	"github.com/coredev-uk/sona-go/internal/ui/devstate"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The page geometry, from the reference page (AppShell's main) in DIPs.
const (
	PagePadTop    = 28  // pt-7
	PagePadBottom = 48  // pb-12
	PageNarrow    = 960 // the gutters shrink below this width
)

// PageGutter is the page's side padding at a width: 32, 24 under PageNarrow
// (0 reads as wide: nothing was laid out yet).
func PageGutter(width float32) float32 {
	m := theme.Current().Metric
	if width > 0 && width < PageNarrow {
		return m["gutter-narrow"]
	}
	return m["gutter"]
}

// PageScroll makes a page's frame: one scroll container tracking pos (dev
// builds keep the offset across restarts) holding a column inside the
// shell's gutters, gutter followed; the right one leaves room for the scroll
// bar, as WebKitGTK's took 12 DIPs of the page. body makes the page into it
// with the Pane virtual lists are built in. It returns the container, whose
// Bounds and Size are as laid out.
func PageScroll(pos *ui.ScrollState, gutter func() float32, body func(pane *Pane)) ui.Element {
	return pageScroll(pos, gutter, body, nil)
}

// pageScroll is PageScroll telling made the container as soon as it exists,
// before its content is made, so that a gutter reading its size follows it.
func pageScroll(pos *ui.ScrollState, gutter func() float32, body func(pane *Pane), made func(sc ui.Element)) ui.Element {
	devstate.Scroll(pos)
	sc := ui.ScrollView().TrackScroll(pos).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.MinWidth(0))
	if made != nil {
		made(sc)
	}
	sc.Children(func() {
		scrollbar := theme.Current().Metric["scrollbar"]
		ui.Column().Style(s.Dynamic(func() s.Attr {
			g := gutter()
			return s.Padding(PagePadTop, g+scrollbar, PagePadBottom, g)
		})).Children(func() {
			body(&Pane{Pos: pos, Bounds: sc.Bounds})
		})
	})
	return sc
}

// PageFrame is the view state of a scroll page: the scroll place and the
// scroll container as laid out, which the gutter and columns follow. Embed it
// in a page's own view state; the zero value is ready.
type PageFrame struct {
	// Pos is the scroll place, made by the first Scroll.
	Pos  *ui.ScrollState
	box  ui.Element
	dims *ui.Signal[ui.Size] // the container's size, followed from the container's creation
}

// Width and Height are the scroll container's size, zero until a frame laid
// it out. Followed.
func (f *PageFrame) Width() float32 { return f.sized().Width }

// Height is the scroll container's height. Followed.
func (f *PageFrame) Height() float32 { return f.sized().Height }

// Top is the container's place in the window, as last laid out. Not followed:
// read it in a handler.
func (f *PageFrame) Top() float32 { return f.box.Bounds().Y }

// sized is the container's size. Followed, even by a binding made before the
// container exists: it reads a signal the container's size is copied into.
func (f *PageFrame) sized() ui.Size {
	f.init()
	return f.dims.Get()
}

func (f *PageFrame) init() {
	if f.dims == nil {
		f.dims = ui.NewSignal(ui.Size{})
	}
}

// Gutter is the page's side padding at the width of the container. Followed.
func (f *PageFrame) Gutter() float32 { return PageGutter(f.Width()) }

// Inner is the width of the page's content at the container's width.
// Followed.
func (f *PageFrame) Inner() float32 {
	return f.Width() - 2*f.Gutter() - theme.Current().Metric["scrollbar"]
}

// Scroll makes the page: PageScroll over Pos, starting from the top when
// identity (what the page lists) changes. body is given the Pane and the
// gutter, a reader that follows the container's width.
func (f *PageFrame) Scroll(identity func() string, body func(pane *Pane, gutter func() float32)) {
	if f.Pos == nil {
		f.Pos = ui.NewScrollState()
	}
	ui.Watch(identity, func(id, prev string) {
		if prev != "" && id != prev {
			f.Pos.ScrollTo(0, 0)
		}
	})
	f.box = pageScroll(f.Pos, f.Gutter, func(pane *Pane) { body(pane, f.Gutter) }, func(sc ui.Element) {
		f.init()
		size := sc.Size()
		ui.Watch(size.Get, func(sz, _ ui.Size) { f.dims.Set(sz) })
	})
}
