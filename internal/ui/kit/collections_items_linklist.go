package kit

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// LinkListState is the state of a LinkList: the width its columns follow.
type LinkListState struct{ width WidthTracker }

// LinkListOpts are the options of LinkList.
type LinkListOpts struct {
	// Title heads the list; an untitled one continues the list above it
	// (Apple splits a long list in two, the second untitled), 24 DIPs under
	// it, and is named "More links".
	Title string
	// First leaves out the 40 DIPs above a titled list: the first section
	// of a page.
	First bool
}

// LinkList is links to editorial pages as a wall of buttons in even columns,
// in Apple's order down each column (its genre lists are alphabetical;
// itemsLinkGrid); web-only links say so (v0.2.0's LinkList). Each link is a
// `hover` tile, 44 DIPs at least, the name in ink (two lines before it is cut)
// and an arrow out at the end of the one that leaves Sona. In light a 1 DIP
// `line` border sets the tile off the ground; in dark the fill alone does.
func LinkList[V ui.ListValue[services.Item]](st *LinkListState, items V, ctx ItemsCtx, o LinkListOpts) {
	tk := theme.Current()
	get := listOf[services.Item](items)
	label := o.Title
	if label == "" {
		label = i18n.T("More links")
	}
	sec := ui.Column().Role(ui.RoleGroup).Label(label)
	switch {
	case o.Title == "":
		sec.Style(s.Margin(24, 0, 0, 0))
	case !o.First:
		sec.Style(s.Margin(40, 0, 0, 0))
	}
	sec.Children(func() {
		if o.Title != "" {
			theme.StyleText(ui.Text(o.Title), "heading").
				Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Margin(0, 0, 12, 0)).Role(ui.RoleHeading).Level(2)
		}
		indexed := ui.NewMemoFunc(func() []indexedItem {
			list := get()
			out := make([]indexedItem, len(list))
			for i, it := range list {
				out[i] = indexedItem{i, it}
			}
			return out
		}, nil)
		grid := ui.Box().Style(s.Gap(itemsLinkGap)).Role(ui.RoleList).Label(label)
		width := st.width.Track(grid)
		// The columns the width fits and the rows the fullest holds.
		layout := ui.NewMemo(func() [2]int {
			cols, rows := 1, 1
			if w := width(); w > 0 {
				cols, rows = itemsLinkGrid(w, len(get()))
			}
			return [2]int{cols, rows}
		})
		grid.Style(s.Columns(func() s.TrackList { return s.Repeat(layout.Get()[0], s.Fr(1)) }))
		grid.Children(func() {
			// The first frame measures; the next makes the links.
			keptShow(func() bool { return width() > 0 }, func() {
				keptFor(indexed, func(x indexedItem) string { return strconv.Itoa(x.i) + ":" + x.it.Name }, func(x indexedItem) {
					// Filled top to bottom, so Tab follows the eye.
					ui.Row().Role(ui.RoleListItem).Style(
						s.ColumnStart(func() int { return x.i/layout.Get()[1] + 1 }),
						s.RowStart(func() int { return x.i%layout.Get()[1] + 1 }),
					).Children(func() {
						itemsLinkTile(x.it, ctx, tk)
					})
				})
			})
		})
	})
}

// indexedItem is an item and its place in its list.
type indexedItem struct {
	i  int
	it services.Item
}

// itemsLinkTile is one destination as a button: a link to its Sona page, or a
// button that opens it without one.
func itemsLinkTile(it services.Item, ctx ItemsCtx, tk *theme.Tokens) {
	link := ItemLink(it)
	plays := PlaysWhenOpened(it, ctx.Players)
	web := OpensInBrowser(it, ctx.Players)
	routed := link == "" || ctx.HasRoute == nil || ctx.HasRoute(link)
	var tile ui.Element
	if routed {
		tile = ui.ButtonBase()
	} else {
		tile = ui.Box() // its page is not routed: nothing to open, so no button, tab stop or hover
	}
	tile.Style(s.Grow(1), s.MinHeight(44), s.PaddingX(16), s.PaddingY(8), s.Gap(12),
		s.Justify(s.SpaceBetween), s.Radius(tk.Radius["md"]),
		s.BorderWidth(1), s.BorderColor(theme.C("link-tile-border")), s.Background(theme.C("hover")), theme.FadeStyle("feedback"))
	var hot func() bool
	if routed {
		tile.Style(s.Hover(s.Background(theme.C("active"))))
		hov := hoverOf(tile)
		hot = func() bool { return hov() || tile.Focused() }
	}
	switch {
	case (link != "" && routed) || web:
		tile.Role(ui.RoleLink) // a web link is named by its text and the cue after it
	case plays:
		// Named by its text, with the action after it.
		tile.Label(func() string { return StationLabel(it, ctx) })
	}
	tile.Children(func() {
		theme.Text(it.Name, "ui").Style(s.FontWeight(500), s.TextColor(theme.C("ink")), s.MaxLines(2), s.TextAlign(s.Start), s.Grow(1), s.MinWidth(0))
		if web {
			WebCue()
		}
		if plays {
			show := hot
			if show == nil {
				show = func() bool { return false }
			}
			StationCue(func() bool { return StationPlaying(it, ctx) }, show)
		}
	})
	if routed {
		ClickOnce(tile, func() {
			ctx.opened(it)
			if link != "" {
				ctx.nav(link)
			} else {
				OpenWithoutPage(it, ctx)
			}
		})
	}
}
