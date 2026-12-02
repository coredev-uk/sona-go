package replay

import (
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

// places is a chart's places, as the chart's kind is set.
func (r *replay) places(c *ui.Context, st *chartState, ch services.ReplayChart, shown []services.ReplayEntry, title string, ctx kit.ItemsCtx) {
	switch ch.Kind {
	case services.ReplayGenres:
		r.genreRun(c, shown, title)
	case services.ReplayArtists:
		r.aSide(c, &st.rows, ch.Kind, shown, title, ctx)
	case services.ReplaySongs:
		r.trackColumns(c, &st.rows, ch.Kind, shown, title, st.pending(), ctx)
	case services.ReplayAlbums:
		r.coverTiles(c, &st.rows, ch.Kind, shown, title, ctx)
	default:
		root := ui.Grid(c.Key("rows."+ch.View)).Columns(1).Margin(0, -rowPadX, 0, -rowPadX)
		r.list(c, &st.rows, root, ch.Kind, title, shown, 1, ctx, func(int) placeOpts { return placeOpts{shape: shapeCompact} })
	}
}

// aSide is Top Artists as Home's A-side: the number one large in a lead
// column (its round art, the rank and the movement, the name, the minutes),
// the rest the running order beside it, a hairline under each row; under
// leadBeside the lead's art is smaller and beside its words, and the order
// runs under it. The lead is the list's first place, so the chart is still
// one list in rank order.
func (r *replay) aSide(c *ui.Context, rs *rowsState, kind string, shown []services.ReplayEntry, title string, ctx kit.ItemsCtx) {
	root := ui.Grid(c.Key("a-side")).Margin(0, -rowPadX, 0, -rowPadX)
	width := rs.width.Track(c, root) - 2*rowPadX
	wide := width <= 0 || width >= leadBeside
	if wide {
		root.ColumnTracks(ui.Fixed(leadArt+2*rowPadX), ui.Fr(1)).GapX(leadGap)
	} else {
		root.Columns(1)
	}
	order := max(1, len(shown)-1)
	r.list(c, rs, root, kind, title, shown, 1, ctx, func(i int) placeOpts {
		switch {
		case i == 0 && wide:
			return placeOpts{shape: shapeLead, art: leadArt, wide: true, col: 1, row: 1, span: order}
		case i == 0:
			return placeOpts{shape: shapeLead, art: leadArtNarrow}
		case wide:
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
func (r *replay) trackColumns(c *ui.Context, rs *rowsState, kind string, shown []services.ReplayEntry, title string, pending bool, ctx kit.ItemsCtx) {
	root := ui.Grid(c.Key("tracks")).Margin(0, -rowPadX, 0, -rowPadX)
	width := rs.width.Track(c, root) - 2*rowPadX
	two := width >= songColumnsFrom && len(shown) > 1
	if two && pending {
		shown = shown[:min(len(shown), chartPlaces)]
	}
	half := (len(shown) + 1) / 2
	if two {
		root.Columns(2).GapX(songGap)
	} else {
		root.Columns(1)
	}
	r.list(c, rs, root, kind, title, shown, 1, ctx, func(i int) placeOpts {
		if !two {
			return placeOpts{shape: shapeRow}
		}
		return placeOpts{shape: shapeRow, col: i/half + 1, row: i%half + 1}
	})
}

// tileColumns is how many cover tiles a row of a chart width wide holds (the
// page's width before the chart has laid out).
func (r *replay) tileColumns(width float32) int {
	if width <= 0 {
		width = r.frame.Inner() + 2*tilePad
	}
	cols, _ := kit.CoverColumns(width, kit.TileMin+2*tilePad)
	return cols
}

// coverTiles is Top Albums as cover tiles, as a cover shelf's (160 at the
// least, as many as fit a row, growing to fill it), wrapping: under each
// cover the rank and the movement, the title, the artist and the minutes.
// Up and Down move by a row of tiles.
func (r *replay) coverTiles(c *ui.Context, rs *rowsState, kind string, shown []services.ReplayEntry, title string, ctx kit.ItemsCtx) {
	root := ui.Grid(c.Key("tiles")).GapX(kit.TileGapX).GapY(kit.TileGapY-2*tilePad).Margin(0, -tilePad, 0, -tilePad)
	width := rs.width.Track(c, root)
	if width <= 0 {
		width = r.frame.Inner() + 2*tilePad
	}
	cols := r.tileColumns(width)
	rs.cols = cols // the closed chart's count follows it (closedPlaces)
	colW := (width - kit.TileGapX*float32(cols-1)) / float32(cols)
	art := tileArtFor(colW)
	root.Columns(cols)
	r.list(c, rs, root, kind, title, shown, cols, ctx, func(int) placeOpts {
		return placeOpts{shape: shapeTile, art: art}
	})
}
