package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ShelfOpts are the options of Shelf.
type ShelfOpts struct {
	// Title heads the section and names it for assistive technology.
	Title string
	// First leaves out the 40 DIPs above: the first shelf of a page.
	First bool
	// More is "See all": it opens the section's full list as its own page.
	// Nil: no link.
	More func()
	// Actions makes extra controls at the right of the heading (a
	// ShelfToggle).
	Actions func()
}

// asString reads a StringValue (a string, or a function, signal or memo of
// one) as a function.
func asString(v any) func() string {
	switch x := v.(type) {
	case string:
		return func() string { return x }
	case func() string:
		return x
	case *ui.Signal[string]:
		return x.Get
	case *ui.Memo[string]:
		return x.Get
	}
	return func() string { return "" }
}

// shelfControl styles a heading-row control: "See all", "Show all".
func shelfControl(e ui.Element) ui.Element {
	tk := theme.Current()
	e.Style(s.Height(28), s.PaddingX(6), s.MarginEnd(-4), s.Gap(2), s.Radius(tk.Radius["md"]),
		s.Background(s.Transparent), s.TextColor(theme.C("ink-muted")), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(theme.C("hover")), s.TextColor(theme.C("ink"))), theme.FadeStyle("feedback"))
	return e
}

// ShelfToggle is a heading-row button that opens the shelf's content in
// place: "Show all", "Show fewer". open is what it shows now (a bool, or a
// function, signal or memo of one) and label its text (a string, or a
// function, signal or memo of one); give it .OnClick to flip it.
func ShelfToggle(label, open any) ui.Element {
	return shelfToggle(label, open, false)
}

// ShelfDisclosure is ShelfToggle with a chevron that turns over when open.
func ShelfDisclosure(label, open any) ui.Element {
	return shelfToggle(label, open, true)
}

func shelfToggle(label, open any, chevron bool) ui.Element {
	isOpen, text := asBool(open), asString(label)
	e := shelfControl(ui.ButtonBase())
	e.Role(ui.RoleDisclosure).Expanded(isOpen).Label(text)
	e.Children(func() {
		// Tabular figures: the proportional one sits so close to "all" that
		// "Show all 15" reads "all15".
		theme.FiguresOf(text, "sub").Style(s.SingleLine(true))
		if !chevron {
			return
		}
		ic := theme.Glyph("chevron-down", 14, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true})
		ic.Style(s.Rotate(func() float32 {
			if isOpen() {
				return 180
			}
			return 0
		}))
		if !theme.ReducedMotion() {
			m := theme.Current().Motion["press"]
			ic.Style(ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}}))
		}
	})
	return e
}

// ShelfSeeAll is a heading-row "See all" link: it runs open on a click.
func ShelfSeeAll(key string, open func()) {
	see := shelfControl(ui.ButtonBase()).Role(ui.RoleLink)
	see.Children(func() {
		theme.Text(i18n.T("See all"), "sub").Style(s.SingleLine(true))
		theme.Glyph("chevron-right", 14, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true})
	})
	see.OnClick(open)
}

// Shelf is a titled section of a page (v0.2.0's Shelf): the heading at 16/600
// with "See all" (or other controls) at its right, then the content. Shelves
// stack 40 DIPs apart (the first has none above).
func Shelf(o ShelfOpts, content func()) {
	sec := ui.Column().Role(ui.RoleGroup).Label(o.Title)
	if !o.First {
		sec.Style(s.Margin(40, 0, 0, 0))
	}
	sec.Children(func() {
		ui.Row().Style(s.MinHeight(28), s.Margin(0, 0, 12, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
			theme.StyleText(ui.Text(o.Title), "heading").
				Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Role(ui.RoleHeading).Level(2)
			ui.Row().Style(s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
				if o.Actions != nil {
					o.Actions()
				}
				if o.More != nil {
					ShelfSeeAll("kit.shelf.more", o.More)
				}
			})
		})
		content()
	})
}

// CoverShelfState is the state of a CoverShelf.
type CoverShelfState struct {
	// Row is the tiles' state (selection, navigation); its Columns say how
	// many tiles fit in a row.
	Row CoverState

	ver  store.Version
	open bool
}

// IsOpen reports whether the shelf shows every row of tiles instead of one. It
// is followed.
func (st *CoverShelfState) IsOpen() bool {
	st.ver.Track()
	return st.open
}

// SetOpen opens or closes the shelf; call it from a handler.
func (st *CoverShelfState) SetOpen(open bool) {
	if st.open != open {
		st.open = open
		st.ver.Bump()
	}
}

// CoverShelfOpts are the options of CoverShelf.
type CoverShelfOpts struct {
	CoverOpts
	// First: see ShelfOpts.
	First bool
	// More is "See all" to the section's page; without one, "Show all"
	// opens the rest in place when more were sent than fit.
	More func()
}

// CoverShelf is a titled shelf of cover tiles: one row that fits the width,
// with "See all" to the section's page, or "Show all" in place when more
// were sent than fit. It makes nothing while the list is empty. items is a
// slice, or a function, signal or memo of one, which the shelf follows.
func CoverShelf[V ui.ListValue[CoverItem]](st *CoverShelfState, title string, items V, o CoverShelfOpts) {
	get := listOf[CoverItem](items)
	if o.Min == 0 && o.Video {
		o.Min = 240
	}
	keptShow(func() bool { return len(get()) > 0 }, func() {
		so := ShelfOpts{Title: title, First: o.First, More: o.More}
		if o.More == nil {
			so.Actions = func() {
				keptShow(func() bool { return st.Row.Columns() > 0 && len(get()) > st.Row.Columns() }, func() {
					ShelfToggle(func() string {
						if st.IsOpen() {
							return i18n.T("Show fewer")
						}
						return i18n.T("Show all")
					}, st.IsOpen).OnClick(func() { st.SetOpen(!st.open) })
				})
			}
		}
		Shelf(so, func() {
			ro := CoverRowOpts{CoverOpts: o.CoverOpts, All: st.IsOpen}
			ro.Label = title
			CoverRow(&st.Row, get, ro)
		})
	})
}
