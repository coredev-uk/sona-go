package library

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/devstate"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// railFrame is the view state of a page with a letter rail: the scroll place
// that lasts between visits, and the marker of where the list's body starts
// in the scroll container's content, which the rail reads (as the last frame
// laid it out) to scroll an item to the top.
type railFrame struct {
	// Pos is the scroll place, made by the first scrollRail.
	Pos    *ui.ScrollState
	pane   *kit.Pane
	anchor ui.Element
	// shown is what the page listed when it was last made.
	shown string
}

// scrollRail is kit.PageFrame.Scroll with a letter rail standing at the
// page's right edge, outside the scroll container so that it stays while the
// list scrolls: rail builds it (it makes what comes and goes itself). The
// rail keeps its place whether or not there is one (a list ordered another
// way, a gate in place of the list), so the page's controls and list never
// move when the rail comes or goes: the rail is the rest of the right
// gutter. The page goes back to the top when identity changes.
func (l *library) scrollRail(f *railFrame, identity func() string, rail func(), body func(pane *kit.Pane)) {
	if f.Pos == nil {
		f.Pos = ui.NewScrollState()
	}
	ui.Watch(identity, func(id, _ string) {
		if f.shown != "" && id != f.shown {
			f.Pos.ScrollTo(0, 0)
		}
		f.shown = id
	})
	ui.Row().Key("railed").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
		devstate.Scroll(f.Pos) // dev builds: the offset survives a restart
		sc := ui.ScrollView().TrackScroll(f.Pos).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.MinWidth(0))
		size := sc.Size()
		gutter := func() float32 { return kit.PageGutter(size.Get().Width) } // the narrow gutters follow the width
		sc.Children(func() {
			scrollbar := theme.Current().Metric["scrollbar"]
			ui.Column().Style(s.Dynamic(func() s.Attr {
				return s.Padding(kit.PagePadTop, 8+scrollbar, kit.PagePadBottom, gutter())
			})).Children(func() {
				body(&kit.Pane{Pos: f.Pos, Bounds: sc.Bounds})
			})
		})
		ui.Column().Key("rail-slot").Style(s.NoShrink(true), s.Width(func() float32 { return max(gutter(), railWidth) }),
			s.Padding(kit.PagePadTop+4, 0, 0, 0)).Children(rail)
	})
}

// gridAnchor marks where a list's body starts in the page's column: a
// zero-height box, read back by gridAt once the frame is laid out. A page
// with a letter rail builds it just before the list.
func (f *railFrame) gridAnchor(pane *kit.Pane) {
	f.pane = pane
	ui.Box().Key("anchor").Style(s.Width(s.Fill), s.Height(0)).Ref(&f.anchor)
}

// gridAt is where the list's body starts in the scroll container's content
// and how wide it is, as the last frame laid it out. Not followed: for the
// rail's handlers.
func (f *railFrame) gridAt() (top, width float32) {
	b := f.anchor.Bounds()
	return b.Y - f.pane.Bounds().Y + f.Pos.Y(), b.W
}

// sortSelect is the Sort select of a list's header: it changes the URL to
// the new sort (and its natural order) when the user chose another. cur is
// the URL's query.
func (l *library) sortSelect(spec listSpec, cur *ui.Memo[listQuery]) {
	items := make([]kit.SelectItem, len(spec.sorts))
	for i, o := range spec.sorts {
		items[i] = kit.SelectOption(o.key, o.label())
	}
	value := ui.NewSignal(cur.Peek().sort)
	ui.Watch(func() string { return cur.Get().sort }, func(sort, _ string) { value.Set(sort) })
	kit.Select(value, items, kit.SelectOpts{Small: true, Width: 160, A11yLabel: i18n.T("Sort")})
	ui.Watch(value.Get, func(sort, _ string) {
		if q := cur.Peek(); sort != q.sort {
			q.sort = sort
			q.desc = startsDesc(sort)
			l.env.Nav.Replace(spec.location(q))
		}
	})
}
