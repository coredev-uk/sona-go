package replay

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// The compositions' geometry (DIPs), against the width of the chart's
// content.
const (
	// leadArt is Top Artists' number one, leadArtNarrow under leadBeside,
	// where the running order goes under it.
	leadArt       = 160
	leadArtNarrow = 120
	leadBeside    = 900
	// leadGap is the room between the lead and the running order.
	leadGap = 32
	// songColumnsFrom is the width from which Top Songs is two columns.
	songColumnsFrom = 1000
	songGap         = 32
	// pairFrom is the width from which Top Playlists and Top Stations sit
	// side by side; pairGap is the room between them.
	pairFrom = 900
	pairGap  = 48
)

// places is a chart's places, as the chart's kind is set. shown is the places
// to show, followed.
func (r *replay) places(st *chartState, ch services.ReplayChart, shown func() []services.ReplayEntry, title string, ctx kit.ItemsCtx) {
	switch ch.Kind {
	case services.ReplayGenres:
		r.genreRun(shown, title)
	case services.ReplayArtists:
		r.aSide(&st.rows, ch.Kind, shown, title, ctx)
	case services.ReplaySongs:
		r.trackColumns(&st.rows, ch.Kind, shown, title, st.pending, ctx)
	case services.ReplayAlbums:
		r.coverTiles(&st.rows, ch.Kind, shown, title, ctx)
	default:
		root := ui.Box().Key("rows."+ch.View).Style(s.Columns(s.Repeat(1, s.Fr(1))), s.Margin(0, -rowPadX, 0, -rowPadX))
		r.list(&st.rows, root, ch.Kind, title, shown, oneCol, ctx, func(int, int) placeOpts { return placeOpts{shape: shapeCompact} })
	}
}

// aSide is Top Artists as Home's A-side: the number one large in a lead
// column (its round art, the rank and the movement, the name, the minutes),
// the rest the running order beside it, a hairline under each row; under
// leadBeside the lead's art is smaller and beside its words, and the order
// runs under it. The lead is the list's first place, so the chart is still
// one list in rank order.
func (r *replay) aSide(rs *rowsState, kind string, shown func() []services.ReplayEntry, title string, ctx kit.ItemsCtx) {
	root := ui.Box().Key("a-side").Style(s.Margin(0, -rowPadX, 0, -rowPadX))
	width := rs.width.Track(root)
	wide := func() bool {
		w := width() - 2*rowPadX
		return w <= 0 || w >= leadBeside
	}
	root.Style(s.Dynamic(func() s.Attr {
		if wide() {
			return s.Of(s.Columns(s.Tracks(s.Fixed(leadArt+2*rowPadX), s.Fr(1))), s.GapX(leadGap))
		}
		return s.Columns(s.Repeat(1, s.Fr(1)))
	}))
	r.list(rs, root, kind, title, shown, oneCol, ctx, func(i, _ int) placeOpts {
		w := wide()
		switch {
		case i == 0 && w:
			return placeOpts{shape: shapeLead, art: leadArt, wide: true, col: 1, row: 1, span: true}
		case i == 0:
			return placeOpts{shape: shapeLead, art: leadArtNarrow}
		case w:
			return placeOpts{shape: shapeRow, col: 2, row: i, rule: true}
		}
		return placeOpts{shape: shapeRow, rule: true}
	})
}

// trackColumns is Top Songs as a track list: from songColumnsFrom two
// columns, the first half of the places down the left and the rest down the
// right (1–5 and 6–10; open, the same halves of every place), one column
// under it. It is one list read in rank order: the arrows go 5, 6, 7 from the
// foot of the left column to the head of the right. While an open chart is
// still loading (pending) the two columns keep the ten they had, since every
// page that lands would move the halves.
func (r *replay) trackColumns(rs *rowsState, kind string, shown func() []services.ReplayEntry, title string, pending func() bool, ctx kit.ItemsCtx) {
	root := ui.Box().Key("tracks").Style(s.Margin(0, -rowPadX, 0, -rowPadX))
	width := rs.width.Track(root)
	two := func() bool { return width()-2*rowPadX >= songColumnsFrom && len(shown()) > 1 }
	root.Style(s.Dynamic(func() s.Attr {
		if two() {
			return s.Of(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(songGap))
		}
		return s.Columns(s.Repeat(1, s.Fr(1)))
	}))
	held := func() []services.ReplayEntry {
		list := shown()
		if two() && pending() {
			list = list[:min(len(list), chartPlaces)]
		}
		return list
	}
	r.list(rs, root, kind, title, held, oneCol, ctx, func(i, n int) placeOpts {
		if !two() {
			return placeOpts{shape: shapeRow}
		}
		half := (n + 1) / 2
		return placeOpts{shape: shapeRow, col: i/half + 1, row: i%half + 1}
	})
}

// tileColumns is how many cover tiles a row of a chart width wide holds (the
// page's width before the chart has laid out).
func (r *replay) tileColumns(width float32) int {
	if width <= 0 {
		width = r.inner() + 2*tilePad
	}
	cols, _ := kit.CoverColumns(width, kit.TileMin+2*tilePad)
	return cols
}

// coverTiles is Top Albums as cover tiles, as a cover shelf's (160 at the
// least, as many as fit a row, growing to fill it), wrapping: under each
// cover the rank and the movement, the title, the artist and the minutes.
// Up and Down move by a row of tiles.
func (r *replay) coverTiles(rs *rowsState, kind string, shown func() []services.ReplayEntry, title string, ctx kit.ItemsCtx) {
	root := ui.Box().Key("tiles").Style(s.GapX(kit.TileGapX), s.GapY(kit.TileGapY-2*tilePad), s.Margin(0, -tilePad, 0, -tilePad))
	width := rs.width.Track(root)
	wide := func() float32 {
		w := width()
		if w <= 0 {
			w = r.inner() + 2*tilePad
		}
		return w
	}
	cols := ui.NewMemo(func() int { return r.tileColumns(wide()) })
	art := ui.NewMemo(func() float32 {
		n := cols.Get()
		return tileArtFor((wide() - kit.TileGapX*float32(n-1)) / float32(n))
	})
	// The closed chart's count follows the columns (closedPlaces).
	ui.Watch(cols.Get, func(n, _ int) { rs.cols.Set(n) })
	root.Style(s.Dynamic(func() s.Attr { return s.Columns(s.Repeat(cols.Get(), s.Fr(1))) }))
	r.list(rs, root, kind, title, shown, cols.Get, ctx, func(int, int) placeOpts {
		return placeOpts{shape: shapeTile, art: art.Get()}
	})
}
