package kit

import (
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/style"
)

// CoverGridOpts are the options of CoverGrid.
type CoverGridOpts struct {
	CoverOpts
	// Pane is the scroll container the grid sits in when the page scrolls as
	// a whole: the grid is as tall as its rows and makes only those that
	// show, and the pane is how it scrolls to a tile that is not made (the
	// focus moving far). Nil when the grid scrolls itself in the room its
	// parent leaves (Grow it): its rows are bounded by that.
	Pane *Pane
	// OnRange reports the tiles made, first to last (inclusive), when they
	// change: for paged loading.
	OnRange func(start, end int)
	// Ahead returns tile i with at least its Art, Round and Video, for the
	// covers the grid has the loader decode before their rows are made: a
	// cheaper stand-in for at. Nil: at.
	Ahead func(i int) *CoverItem
}

// coverChunk is one row of tiles of a grid, as an item of the list that makes
// only the rows showing: the tiles it holds and the width they are laid out
// at, so that a row is made anew when either changes and kept when neither
// does.
type coverChunk struct {
	row   int
	start int
	tiles []*CoverItem
	size  float32
	count int
}

// CoverGrid is a grid of cover tiles (v0.2.0's CoverGrid): tiles at least
// o.Min wide, 24 DIPs across and 28 down, growing to fill the row, at an
// exact width so artwork is decoded at the size it shows. A click opens a
// tile; Ctrl+click and Shift+click (or Shift+arrows, Ctrl+A) select tiles;
// arrows move between them; right-click or Shift+F10 opens the tile's menu,
// which acts on the whole selection when the tile is in it; tiles drag onto
// playlists, pins and the queue. count is how many tiles there are and at
// returns tile i, nil for one whose page is still loading; both are read in
// bindings and followed.
//
// The grid takes the width of its parent and its height from its rows. It is a
// ui.List of rows of tiles: only the rows showing and three beyond are made
// (those that show inside the scroll containers around it, in a pane), and the
// loader decodes the covers of the two rows after those; the same tiles stay
// at the top when the columns change with the width. A grid in a page that
// scrolls as a whole makes at most 4,096 rows; give a longer one a parent that
// bounds it and Grow it.
func CoverGrid(st *CoverState, count func() int, at func(i int) *CoverItem, o CoverGridOpts) {
	root := ui.Column().Style(style.Width(style.Fill)).Role(ui.RoleTable).Label(o.Label)
	width := st.width.Track(root)
	cols := ui.NewMemo(func() int {
		w := width()
		if w <= 0 {
			return 0
		}
		c, _ := CoverColumns(w, o.Min)
		return c
	})
	tile := ui.NewMemo(func() float32 {
		_, t := CoverColumns(width(), o.Min)
		return t
	})
	// Whether the covers are 16:9 may change as the tiles load, which the
	// row height follows.
	rowH := ui.NewMemo(func() float32 { return CoverRowHeight(tile.Get(), o.Video) })
	// The columns are recorded outside the memos that read them.
	ui.Watch(cols.Get, func(c, _ int) { st.setColumns(c) })
	chunks := ui.NewMemoFunc(func() []coverChunk {
		n, c := count(), cols.Get()
		st.setRows(n, at, o.Menus, o.Hold)
		if c <= 0 || n <= 0 {
			return nil
		}
		size := tile.Get()
		out := make([]coverChunk, 0, (n+c-1)/c)
		for r := 0; r*c < n; r++ {
			ch := coverChunk{row: r, start: r * c, size: size, count: n}
			for i := r * c; i < min(n, (r+1)*c); i++ {
				ch.tiles = append(ch.tiles, at(i))
			}
			out = append(out, ch)
		}
		return out
	}, nil)

	var built builtRange
	report := func() {
		c := cols.Peek()
		first, last, ok := built.span(func(r int) bool {
			d := drag.owner.Peek()
			if d.scope != st || d.key == nil {
				return false
			}
			for i := r * c; i < min(st.rows.n, (r+1)*c); i++ {
				if st.rows.Key(i) == d.key {
					return true
				}
			}
			return false
		})
		if !ok {
			return
		}
		n := count()
		if o.OnRange != nil && n > 0 && built.changed(first, last) {
			o.OnRange(first*c, min(n, (last+1)*c)-1)
		}
		// The rows just past the made ones: their covers decode before a
		// scroll brings them in.
		ahead := at
		if o.Ahead != nil {
			ahead = o.Ahead
		}
		size := tile.Peek()
		for r := last + 1; r <= min((n+c-1)/c-1, last+coverAhead); r++ {
			for i := r * c; i < min(n, (r+1)*c); i++ {
				st.prefetch(&o.CoverOpts, ahead(i), size)
			}
		}
	}

	root.Children(func() {
		list := ui.List(chunks, func(ch coverChunk) int { return ch.row }, kept2(func(ch coverChunk, r ui.ListRow) {
			built.made(ch.row, true, report)
			ui.OnCleanup(func() { built.made(ch.row, false, report) })
			r.Element().Role(ui.RoleRow)
			ui.Row().Style(style.Gap(TileGapX), style.Align(style.Start)).Children(func() {
				for j, it := range ch.tiles {
					st.tile(&o.CoverOpts, it, ch.start+j, ch.count, ch.size)
				}
			})
		})).MadeWhileShown(func(coverChunk) bool { return true }).Overscan(coverOverscan).
			Style(style.Width(style.Fill), style.Gap(0), style.Margin(0, 0, -TileGapY, 0)).
			Role(ui.RoleNone) // the table holds the rows
		ui.Watch(rowH.Get, func(h, _ float32) { list.RowHeight(h) })
		// The same tiles stay at the top when the columns change with the width.
		ui.Watch(func() [2]float32 { return [2]float32{float32(cols.Get()), rowH.Get()} }, func(v, prev [2]float32) {
			pc, ph, c, h := int(prev[0]), prev[1], int(v[0]), v[1]
			if pc <= 0 || c <= 0 || pc == c {
				return
			}
			if p := o.Pane; p != nil {
				top := p.top(list.Bounds())
				if y := p.Pos.Y(); y > top {
					item := int((y-top)/ph) * pc
					p.Pos.ScrollTo(0, top+float32(item/c)*h)
				}
				return
			}
			first, _ := list.Visible()
			list.ScrollTo(first*pc/c, style.Start)
		})
		// The row a move of the focus asks for is scrolled to, so it gets made.
		st.nav.ScrollTo = func(i int) {
			c := max(1, st.nav.Columns)
			r := i / c
			if o.Pane == nil {
				list.ScrollTo(r, 0)
				return
			}
			h := rowH.Peek()
			top := o.Pane.top(list.Bounds()) + float32(r)*h
			o.Pane.reveal(top, top+h-TileGapY, 8)
		}
		st.Sel.OutsidePress(root)
		if o.Menus != nil && !o.NoPopup {
			o.Menus.Popup()
		}
	})
}

// coverOverscan is how many rows beyond the ones showing a long grid makes.
const coverOverscan = 3
