package kit

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// ItemShelfOpts are the options of ItemShelf.
type ItemShelfOpts struct {
	// First leaves out the 40 DIPs above: the first shelf of a page.
	First bool
	// More is the section's own "See all" page, as a route path; without
	// one, extra items open in place.
	More string
	// Min is the smallest tile width (default 160; feature shelves use
	// larger tiles).
	Min float32
	// Rows is how many rows show before "Show all" (default 1).
	Rows int
}

// ItemShelf is a titled row of item tiles (v0.2.0's ItemShelf): as many as
// fit, never scrolling sideways. A section with its own page links "See all"
// there; otherwise a "Show all {count}" toggle opens the rest of its items in
// place when there are more than the rows show. The row is labelled by the
// title ("Items" when it has none); the tile row is 16:9 only when every item
// is a video. It makes nothing for an empty list. items is a slice, or a
// function, signal or memo of one, which the shelf follows.
func ItemShelf[V ui.ListValue[services.Item]](st *CoverShelfState, title string, items V, ctx ItemsCtx, o ItemShelfOpts) {
	get := listOf[services.Item](items)
	rows := o.Rows
	if rows <= 0 {
		rows = 1
	}
	// The shelf's own menu over its own selection: the page's one menu
	// cannot act on every shelf's selection. It draws its own popup.
	ctx.Menus, ctx.NoPopup = st.Row.menusOver(ctx.Menus), false
	keptShow(func() bool { return len(get()) > 0 }, func() {
		so := ShelfOpts{Title: title, First: o.First}
		if o.More != "" {
			so.More = func() { ctx.nav(o.More) }
		} else {
			so.Actions = func() {
				cols := st.Row.Columns
				keptShow(func() bool { return (cols() > 0 && len(get()) > cols()*rows) || st.IsOpen() }, func() {
					ShelfToggle(func() string {
						if st.IsOpen() {
							return i18n.T("Show fewer")
						}
						return i18n.T("Show all {count}", "count", len(get()))
					}, st.IsOpen).OnClick(func() { st.SetOpen(!st.IsOpen()) })
				})
			}
		}
		Shelf(so, func() {
			label := title
			if label == "" {
				label = i18n.T("Items")
			}
			// Make only the tiles that show: a row, or every one when open; and
			// a row more of covers only, which CoverRow has the loader decode
			// ahead.
			tiles := ui.NewMemoFunc(func() []CoverItem {
				list := get()
				shown, n := len(list), len(list)
				if !st.IsOpen() {
					if cols := st.Row.Columns(); cols > 0 {
						shown = min(shown, cols*rows)
						n = min(n, cols*(rows+1))
					}
				}
				out := make([]CoverItem, n)
				for i := range out {
					if i < shown {
						out[i] = CoverItemOf(list[i], ctx, i)
					} else {
						out[i] = itemAheadTile(list[i])
					}
				}
				return out
			}, nil)
			// The tiles are 16:9 only when every item is a video: the row is
			// made anew if that changes.
			keptDynamicOn(func() bool { return RowAspect(get()) == AspectVideo }, func(video bool) {
				ro := CoverRowOpts{CoverOpts: ctx.coverOpts(label, o.Min, video), Rows: rows, All: st.IsOpen}
				CoverRow(&st.Row, tiles, ro)
			})
		})
	})
}

// ItemGridState is the state of an ItemGrid: its tiles' selection and
// navigation, and the tiles made for the items.
type ItemGridState struct {
	CoverState
	built map[int]*CoverItem
}

// ItemGridOpts are the options of ItemGrid.
type ItemGridOpts struct {
	// Label names the grid for assistive technology.
	Label string
	// Min is the smallest tile width (default 160).
	Min float32
	// Pane is the scroll container the grid sits in (see CoverGridOpts).
	Pane *Pane
	// OnRange reports the tiles made, first to last (inclusive), when they
	// change: for paged loading.
	OnRange func(start, end int)
}

// ItemGrid is every item as a tile grid (v0.2.0's ItemGrid: rooms, "See all"
// pages, charts), virtualised (CoverGrid). count and at, followed, say how many
// items there are and give item i, nil for one whose page is still loading (a
// loading tile); the tiles' aspect is RowAspect of the loaded ones.
func ItemGrid(st *ItemGridState, count func() int, at func(i int) *services.Item, ctx ItemsCtx, o ItemGridOpts) {
	if st.built == nil {
		st.built = map[int]*CoverItem{}
	}
	// The aspect is RowAspect of the loaded items: video when there are some
	// and every one is a video frame.
	isVideo := func() bool {
		video, loaded := true, false
		for i := range count() {
			if it := at(i); it != nil {
				loaded = true
				if !ItemVideo(*it) {
					return false
				}
			}
		}
		return video && loaded
	}
	tile := func(i int) *CoverItem {
		if t, ok := st.built[i]; ok {
			return t
		}
		var t *CoverItem
		if it := at(i); it != nil {
			ci := CoverItemOf(*it, ctx, i)
			t = &ci
		}
		st.built[i] = t
		return t
	}
	// The tiles are made again as the items are asked for again.
	n := func() int {
		clear(st.built)
		return count()
	}
	keptDynamicOn(isVideo, func(video bool) {
		g := CoverGridOpts{CoverOpts: ctx.coverOpts(o.Label, o.Min, video), Pane: o.Pane, OnRange: o.OnRange}
		g.Ahead = func(i int) *CoverItem {
			if it := at(i); it != nil {
				t := itemAheadTile(*it)
				return &t
			}
			return nil
		}
		CoverGrid(&st.CoverState, n, tile, g)
	})
}
