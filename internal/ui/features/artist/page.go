package artist

import (
	"context"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// shelfState is a cover shelf's state with its own item menu: several shelves
// share a page, and a menu over one selection draws its popup once.
type shelfState struct {
	kit.CoverShelfState
	menus *kit.ActionMenus
}

// tracksState is a track list's state with its item menu.
type tracksState struct {
	kit.TrackListState
	menus *kit.ActionMenus
}

// pageState is the artist page's view state: the scroll place, the About band
// "Read more" jumps to, and the state of the lists on it. It outlives the
// page's elements, which the shell makes again when the look changes.
type pageState struct {
	id   string
	pos  *ui.ScrollState
	pane *kit.Pane
	// about is the About band, as last made: "Read more" scrolls to it and
	// gives it the focus.
	about ui.Element

	top, songs tracksState
	head       *kit.ActionMenus
	shelves    map[string]*shelfState
	lists      map[string]*releaseList
}

func (p *pageState) shelf(key string) *shelfState { return kit.Entry(&p.shelves, key) }

func (p *pageState) list(key string) *releaseList { return kit.Entry(&p.lists, key) }

// readMore scrolls the About band to the top (below its 24 DIP scroll margin)
// and gives it the focus, so the next Tab is inside it.
func (p *pageState) readMore() {
	if !p.about.Valid() || p.pane == nil {
		return
	}
	if b := p.about.Bounds(); b.H > 0 {
		p.pos.ScrollTo(0, max(0, b.Y-p.pane.Bounds().Y+p.pos.Y()-24))
	}
	p.about.Focus()
}

// geometry is how the page lays out at its content width: the lead's layout
// and the discrete sizes the bands pick from the width, so a page follows the
// width only as far as a size changes.
type geometry struct {
	layout
	// laid: the page has been laid out (the width is known).
	laid bool
	// narrow: the year gutter takes its narrow size.
	narrow bool
	// yearCols are the columns a year's releases may flow into, catCols the
	// catalogue lists side by side.
	yearCols, catCols int
}

func geometryFor(width float32) geometry {
	g := geometry{layout: layoutFor(width), laid: width > 0, narrow: width > 0 && width < narrowUnder, yearCols: 1}
	if width >= timelineTwoFrom {
		g.yearCols = 2
	}
	g.catCols = catalogueColumns(width, len(viewsCatalogue))
	return g
}

// windowGutter is the page's side padding, which the header bleeds through,
// followed with the window's width.
func windowGutter() func() float32 {
	c := ui.Current()
	return func() float32 { return kit.PageGutter(c.Size().Get().Width) }
}

// bleed is the header's padding and the negative margins that take it to the
// content edges, past the page's gutters.
func bleed(g func() float32, top, bottom float32) s.Attr {
	scrollbar := theme.Current().Metric["scrollbar"]
	return s.Dynamic(func() s.Attr {
		gg := g()
		return s.Of(s.Padding(top, gg+scrollbar, bottom, gg), s.Margin(-28, -(gg+scrollbar), 32, -gg))
	})
}

// scaffold is the page every artist route builds into: one scroll container
// with the page's padding, whose content width the page follows (v0.2.0's
// useElementWidth on the page root; 0 before the first layout). body gets a
// reader of that width, and the discrete layout it implies.
func (a *artist) scaffold(pos *ui.ScrollState, body func(pane *kit.Pane, geo *ui.Memo[geometry])) {
	kit.PageScroll(pos, windowGutter(), func(pane *kit.Pane) {
		page := ui.Column().Key("page").Style(s.Width(s.Fill))
		var track kit.WidthTracker
		width := track.Track(page)
		geo := ui.NewMemo(func() geometry { return geometryFor(width()) })
		page.Children(func() { body(pane, geo) })
	})
}

// phase is what a page shows while its query loads.
type phase int

const (
	phaseLoading phase = iota
	phaseFailed
	phaseReady
)

func phaseOf[T any](q *ui.Memo[store.Result[T]]) *ui.Memo[phase] {
	return ui.NewMemo(func() phase {
		r := q.Get()
		switch {
		case r.Err != nil && !r.HasData:
			return phaseFailed
		case !r.HasData:
			return phaseLoading
		}
		return phaseReady
	})
}

// dataOf is a query's data, nil until it has some; it changes only when the
// data does, not as a fetch starts or ends.
func dataOf[T any](q *ui.Memo[store.Result[T]]) *ui.Memo[*T] {
	return ui.NewMemoFunc(func() *T {
		r := q.Get()
		if !r.HasData {
			return nil
		}
		d := r.Data
		return &d
	}, func(x, y *T) bool {
		if x == nil || y == nil {
			return x == y
		}
		return reflect.DeepEqual(*x, *y)
	})
}

// artistPage is ArtistPage: a library artist (id "r.…") loads
// LibraryService.Artist, a catalogue one CatalogService.Artist.
func (a *artist) artistPage(r *ui.Route) {
	id := r.Param("id")
	if a.page == nil || a.page.id != id {
		a.page = &pageState{id: id, pos: ui.NewScrollState()}
	}
	pg := a.page
	a.useRestricted()
	lib := isLibraryID(id)
	var (
		ph  *ui.Memo[phase]
		res func() store.Result[struct{}]
		key store.Key
		cat *ui.Memo[*services.CatalogArtist]
		det *ui.Memo[*services.ArtistDetail]
	)
	if lib {
		key = store.LibraryArtist(id)
		q := store.Query(a.env.Queries, key, func(ctx context.Context) (services.ArtistDetail, error) {
			return a.lib.Artist(ctx, id)
		}, store.Options{Stale: store.Forever})
		ph, det = phaseOf(q), dataOf(q)
		res = func() store.Result[struct{}] {
			r := q.Get()
			return store.Result[struct{}]{HasData: r.HasData, Err: r.Err, Fetching: r.Fetching}
		}
	} else {
		key = store.CatalogArtist(id)
		q := a.catalog(id)
		ph, cat = phaseOf(q), dataOf(q)
		res = func() store.Result[struct{}] {
			r := q.Get()
			return store.Result[struct{}]{HasData: r.HasData, Err: r.Err, Fetching: r.Fetching}
		}
	}
	a.scaffold(pg.pos, func(pane *kit.Pane, geo *ui.Memo[geometry]) {
		pg.pane = pane
		ui.Dynamic(func() {
			switch ph.Get() {
			case phaseFailed:
				kit.DetailQueryError(kit.NounArtist, a.env.Queries, res, a.backToArtists(), a.signIn(), key)
			case phaseLoading:
				a.skeleton(geo.Get())
			case phaseReady:
				if lib {
					a.libraryArtist(pg, det.Get(), pane, geo)
				} else {
					a.catalogArtist(pg, cat.Get(), pane, geo.Get())
				}
			}
		})
	})
}

// catalog is a catalogue artist page's query.
func (a *artist) catalog(id string) *ui.Memo[store.Result[services.CatalogArtist]] {
	return store.Query(a.env.Queries, store.CatalogArtist(id), func(ctx context.Context) (services.CatalogArtist, error) {
		return a.cat.Artist(ctx, id)
	}, store.Options{Stale: store.Forever})
}

// backToArtists is the way back from a missing artist: the library's Artists
// page, when the app has one.
func (a *artist) backToArtists() kit.EmptyAction {
	return kit.BackAction(i18n.T("Go to Artists"), artistsPath, a.env.Routed(artistsPath), a.open)
}

// from is the collection an artist's songs play from.
func from(id string) services.PlayFrom { return services.PlayFrom{Kind: "artist", ID: id} }

func anyPlayable(songs []services.Song) bool {
	for i := range songs {
		if songs[i].Playable {
			return true
		}
	}
	return false
}

// catalogArtist is CatalogArtistPage.
func (a *artist) catalogArtist(pg *pageState, page *services.CatalogArtist, pane *kit.Pane, geo geometry) {
	art := page.Artist
	lead := bioLead(page.Bio)
	releases, known := releaseCount(page)
	if !known {
		releases = 0
	}
	genre := art.Genre
	if len(page.Genres) > 0 {
		genre = page.Genres[0]
	}
	h := headProps{
		artist: art, header: page.Header,
		line: artistLine(genre, page.Origin, releases, ""),
		lead: lead,
		// An artist with one release has it in the discography; the header
		// doesn't repeat it.
		latest: page.LatestRelease,
		lay:    geo.layout,
	}
	if releases == 1 {
		h.latest = nil
	}
	h.actions = func(text ui.Element) func(ui.Element) {
		if len(page.TopSongs) > 0 {
			kit.PlayButtons(kit.PlayButtonsOpts{
				PlayLabel: i18n.T("Play {artistName}'s top songs", "artistName", art.Name),
				Shuffle:   true,
				Disabled:  !anyPlayable(page.TopSongs),
				OnPlay:    func() { a.env.Queue.PlaySongs(page.TopSongs, 0, from(art.ID)) },
				OnShuffle: func() { a.env.Queue.ShuffleSongs(page.TopSongs, from(art.ID)) },
			})
		}
		return a.headerActions(text, pg, page.Artist)
	}
	a.head(pg, h)
	a.catalogBody(pg, page, pane, geo, false)
}

// headerActions are the rating buttons and the header's item menu of an
// artist the catalogue knows.
func (a *artist) headerActions(head ui.Element, pg *pageState, art services.Artist) func(ui.Element) {
	a.env.ItemStates.RatingButtons(kit.StateArtists, kit.StateItem{ID: art.ID, Source: art.Source, CatalogID: art.CatalogID, LibraryID: art.LibraryID}, art.Name)
	menus := kit.MenusIn(&pg.head, a.env.Actions, nil)
	target := kit.ActionTarget{Item: kit.ArtistItem(art), Name: art.Name}
	menus.Trigger(head, target, kit.TriggerOpts{Header: true})
	menus.Popup()
	return func(portrait ui.Element) { menus.Row(portrait, target) }
}

// libraryArtist is LibraryArtistPage: the albums and songs in the library
// first, then (for artists Apple Music knows) the same lead and bands as the
// catalogue page, once the catalogue's page arrives.
func (a *artist) libraryArtist(pg *pageState, d *services.ArtistDetail, pane *kit.Pane, geo *ui.Memo[geometry]) {
	var cat *ui.Memo[*services.CatalogArtist]
	if d.Artist.CatalogID != "" {
		cat = dataOf(a.catalog(d.Artist.CatalogID))
	}
	ui.Dynamic(func() {
		var page *services.CatalogArtist
		if cat != nil {
			page = cat.Get()
		}
		a.libraryBody(pg, d, page, pane, geo.Get())
	})
}

func (a *artist) libraryBody(pg *pageState, d *services.ArtistDetail, page *services.CatalogArtist, pane *kit.Pane, geo geometry) {
	art := d.Artist
	var full, singles []services.Album
	for _, al := range d.Albums {
		if al.Single {
			singles = append(singles, al)
		} else {
			full = append(full, al)
		}
	}
	// translators: {0} is the number of the artist's albums and {1} the number of their songs.
	libraryLine := i18n.T("{0, plural, one {# album} other {# albums}}, {1, plural, one {# song} other {# songs}} in your library",
		"0", len(d.Albums), "1", len(d.Songs))
	genre, lead := "", ""
	h := headProps{artist: art, header: d.Header, lay: geo.layout}
	if page != nil {
		if len(page.Genres) > 0 {
			genre = page.Genres[0]
		}
		lead = bioLead(page.Bio)
		h.latest = page.LatestRelease
	}
	h.line, h.lead = artistLine(genre, "", 0, libraryLine), lead
	h.actions = func(text ui.Element) func(ui.Element) {
		if len(d.Songs) > 0 {
			kit.PlayButtons(kit.PlayButtonsOpts{
				Label: art.Name, Shuffle: true, Disabled: !anyPlayable(d.Songs),
				OnPlay:    func() { a.env.Queue.PlaySongs(d.Songs, 0, from(art.ID)) },
				OnShuffle: func() { a.env.Queue.ShuffleSongs(d.Songs, from(art.ID)) },
			})
		}
		if page != nil {
			return a.headerActions(text, pg, page.Artist)
		}
		return nil
	}
	a.head(pg, h)

	a.itemShelf(pg, "library:albums", i18n.T("Albums in Your Library"), a.albumTiles(full, "year"), false, nil, false)
	a.itemShelf(pg, "library:singles", i18n.T("Singles and EPs in Your Library"), a.albumTiles(singles, "year"), false, nil, false)
	if len(d.Songs) > 0 {
		kit.Shelf(kit.ShelfOpts{Title: i18n.T("Songs in Your Library")}, func() {
			a.tracks(&pg.songs, d.Songs, len(d.Songs), i18n.T("Songs by {artistName} in your library", "artistName", art.Name), from(art.ID), pane)
		})
	}
	if page != nil {
		ui.Column().Key("catalogue").Style(s.Margin(56, 0, 0, 0)).Children(func() {
			a.catalogBody(pg, page, pane, geo, true)
		})
	}
}

// tracks is a TrackList of the artist's first shown songs: row numbers,
// artwork and album columns; Enter or a double-click plays from that row
// with all the songs as the queue, as an artist collection.
func (a *artist) tracks(st *tracksState, songs []services.Song, shown int, label string, src services.PlayFrom, pane *kit.Pane) {
	o := a.trackOpts(kit.MenusIn(&st.menus, a.env.Actions, &st.Sel))
	o.Label = label
	o.Columns = kit.TrackColumns{RowNumbers: true, Artwork: true, Album: true}
	o.OnPlay = func(i int) { a.env.Queue.PlaySongs(songs, i, src) }
	o.Pane = pane
	n := min(shown, len(songs))
	kit.TrackList(&st.TrackListState, func() int { return n }, func(i int) *services.Song { return &songs[i] }, o)
}

// trackOpts is the options of the page's song lists: the shared base, with
// the album links only (an artist's page does not link the artist or the
// "added by" profile of a row).
func (a *artist) trackOpts(menus *kit.ActionMenus) kit.TrackListOpts {
	o := a.env.TrackOpts(menus, a.restricted())
	o.OpenArtist, o.OpenProfile = nil, nil
	return o
}

// band is a band of the page: its heading at the page-title size with a
// hairline running on to the column's edge, then its shelves
// (docs/design.md, "Artist page"). It takes the focus for a jump (Read more)
// without being a Tab stop.
func (a *artist) band(id, title string, content func()) ui.Element {
	sec := ui.Column().Key(id).Style(s.Margin(56, 0, 0, 0)).Role(ui.RoleGroup).Label(title).TabStop(false)
	sec.Children(func() {
		ui.Row().Key("head").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(20), s.Margin(0, 0, 20, 0)).Children(func() {
			theme.StyleText(ui.Text(title), "page").
				Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Shrink(0)).Role(ui.RoleHeading).Level(2)
			ui.Box().Key("rule").Style(s.Grow(1), s.Height(1), s.Background(theme.C("line")))
		})
		ui.Column().Key("content").Children(content)
	})
	return sec
}

// catalogBody is everything Apple Music has on the artist below the header:
// the lead (top songs, with the essential albums beside them), then the
// bands: Discography (albums as covers, singles, live albums and
// compilations as the back catalogue's lists, music videos), Related
// (appears on, playlists, similar artists) and About.
func (a *artist) catalogBody(pg *pageState, page *services.CatalogArtist, pane *kit.Pane, geo geometry, embedded bool) {
	art := page.Artist
	wide := geo.wide
	top := len(page.TopSongs) > 0
	ess, hasEss := essentials(page)
	essAlbums := ess.Albums[:min(len(ess.Albums), essentialRows)]
	essential := hasEss && len(essAlbums) > 0

	topShelf := func() {
		title := i18n.T("Top Songs")
		so := kit.ShelfOpts{Title: title, First: true}
		if page.TopSongsMore || len(page.TopSongs) > topRows {
			so.More = a.seeAll(art.ID, services.ViewTopSongs)
		}
		kit.Shelf(so, func() {
			a.tracks(&pg.top, page.TopSongs, topRows,
				i18n.T("Top songs by {artistName}", "artistName", art.Name), from(art.ID), pane)
		})
	}
	essentialShelf := func(first bool) {
		title, _ := viewTitle(services.ViewFeaturedAlbums, art.Name)
		so := kit.ShelfOpts{Title: title, First: true}
		if ess.More || len(ess.Albums) > essentialRows {
			so.More = a.seeAll(art.ID, services.ViewFeaturedAlbums)
		}
		cols := 1
		if !wide && top {
			cols = 2
		}
		// The essentials are a panel set into the lead, the sheet's sidebar.
		panel := ui.Column().Key("panel").Style(s.Padding(16, 16, 12, 16), s.Radius(theme.Current().Radius["lg"]), s.Background(theme.C("surface")))
		if !first {
			panel.Style(s.Margin(40, 0, 0, 0))
		}
		panel.Children(func() {
			kit.Shelf(so, func() {
				a.releaseList(pg.list("essential"), albumPtrs(essAlbums), releaseOpts{label: title, columns: cols})
			})
		})
	}
	switch {
	case top && essential && wide:
		ui.Row().Key("lead").Style(s.Width(s.Fill), s.Gap(40), s.Align(s.Start)).Children(func() {
			ui.Column().Key("top").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(16, 0, 0, 0)).Children(topShelf)
			ui.Column().Key("essential").Style(s.Width(leadSide), s.NoShrink(true)).Children(func() { essentialShelf(true) })
		})
	case top || essential:
		ui.Column().Key("lead").Style(s.Width(s.Fill)).Children(func() {
			if top {
				topShelf()
			}
			if essential {
				essentialShelf(!top)
			}
		})
	}

	// The artist's concerts (features/concerts' ArtistConcerts) follow the
	// lead. They are never first on a catalogue artist's page (its header
	// precedes them); on a library artist's page the body is a block of its
	// own, so they are first when the lead is empty.
	if a.env.ArtistConcerts != nil {
		a.env.ArtistConcerts(art.ID, embedded && !top && !essential)
	}

	albums := shelvesFor(page, viewsAlbums)
	catalogue := shelvesFor(page, viewsCatalogue)
	videos, hasVideos := videoShelf(page)
	appears := shelvesFor(page, viewsAppears)
	related := shelvesFor(page, viewsRelated)

	if len(albums) > 0 || len(catalogue) > 0 || hasVideos {
		a.band("artist-discography", i18n.T("Discography"), func() {
			shown := a.timeline(pg, slices.Concat(albums, catalogue), art, geo)
			if hasVideos {
				a.viewShelf(pg, videos, art, !shown)
			}
		})
	}
	if len(appears) > 0 || len(related) > 0 {
		a.band("artist-related", i18n.T("Related"), func() {
			// One column width for every catalogue grid on the page, so they
			// line up.
			first := !a.catalogueLists(pg, appears, art, geo.catCols, true, true)
			for _, sh := range related {
				a.viewShelf(pg, sh, art, first)
				first = false
			}
		})
	}
	a.about(pg, page, geo)
}

// seeAll is a shelf's "See all": its page, when the app has one.
func (a *artist) seeAll(id, view string) func() {
	path := viewPath(id, view)
	if !a.env.Routed(path) {
		return nil
	}
	return func() { a.env.Nav.Push(path) }
}

func albumPtrs(albums []services.Album) []*services.Album {
	out := make([]*services.Album, len(albums))
	for i := range albums {
		out[i] = &albums[i]
	}
	return out
}

// catalogueLists sets album shelves as the back catalogue's lists, side by
// side in cols columns, each with its title and "See all": the lists fill
// rows of cols slots, so a page's grids share one column width. It builds
// nothing, and says so, when every shelf is empty.
func (a *artist) catalogueLists(pg *pageState, shelves []services.ArtistShelf, art services.Artist, cols int, byArtist, first bool) bool {
	var lists []services.ArtistShelf
	for _, sh := range shelves {
		if len(sh.Albums) > 0 && isArtistView(sh.View) {
			lists = append(lists, sh)
		}
	}
	if len(lists) == 0 {
		return false
	}
	ui.Column().Key("lists:" + lists[0].View).Style(s.Width(s.Fill)).Children(func() {
		for row := 0; row*cols < len(lists); row++ {
			r := ui.Row().Key(row).Style(s.Width(s.Fill), s.Gap(columnGap), s.Align(s.Start))
			if row > 0 || !first {
				r.Style(s.Margin(40, 0, 0, 0))
			}
			r.Children(func() {
				for slot := range cols {
					i := row*cols + slot
					if i >= len(lists) {
						ui.Box().Key("empty-"+string(rune('a'+slot))).Style(s.Grow(1), s.Basis(0))
						continue
					}
					sh := lists[i]
					title, _ := viewTitle(sh.View, art.Name)
					so := kit.ShelfOpts{Title: title, First: true}
					if sh.More || len(sh.Albums) > catalogueRows {
						so.More = a.seeAll(art.ID, sh.View)
					}
					ui.Column().Key(sh.View).Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
						kit.Shelf(so, func() {
							a.releaseList(pg.list(sh.View), albumPtrs(sh.Albums[:min(len(sh.Albums), catalogueRows)]), releaseOpts{label: title, byArtist: byArtist})
						})
					})
				}
			})
		}
	})
	return true
}

// viewShelf is a cover shelf for one of the artist's views; a shelf with a
// view Sona does not show is skipped.
func (a *artist) viewShelf(pg *pageState, sh services.ArtistShelf, art services.Artist, first bool) {
	title, ok := viewTitle(sh.View, art.Name)
	if !ok {
		return
	}
	var more func()
	if sh.More {
		more = a.seeAll(art.ID, sh.View)
	}
	a.itemShelf(pg, "shelf:"+sh.View, title, a.shelfTiles(sh), first, more, sh.Kind == services.ShelfVideos)
}

// itemShelf is a titled shelf of cover tiles with its own state and menu.
func (a *artist) itemShelf(pg *pageState, key, title string, tiles []kit.CoverItem, first bool, more func(), video bool) {
	if len(tiles) == 0 {
		return
	}
	st := pg.shelf(key)
	menus := kit.MenusIn(&st.menus, a.env.Actions, &st.Row.Sel)
	kit.CoverShelf(&st.CoverShelfState, title, tiles, kit.CoverShelfOpts{
		CoverOpts: kit.CoverOpts{
			Art: a.env.Art, Motion: a.env.Motion, Menus: menus, Restricted: a.restricted(), Video: video,
		},
		First: first, More: more,
	})
}

// about is the About band, shown only with a biography or facts: the
// biography split on blank lines in a 32rem column, the facts (From, Born or
// formed, Genre) beside it from 900 DIPs.
func (a *artist) about(pg *pageState, page *services.CatalogArtist, geo geometry) {
	type fact struct{ term, value string }
	var facts []fact
	if page.Origin != "" {
		facts = append(facts, fact{i18n.T("From"), page.Origin})
	}
	if page.BornOrFormed != "" {
		facts = append(facts, fact{i18n.T("Born or formed"), page.BornOrFormed})
	}
	if n := len(page.Genres); n > 0 {
		facts = append(facts, fact{i18n.T("{genreCount, plural, one {Genre} other {Genres}}", "genreCount", n), strings.Join(page.Genres, ", ")})
	}
	if page.Bio == "" && len(facts) == 0 {
		return
	}
	tk := theme.Current()
	a.band("artist-about", i18n.T("About {artistName}", "artistName", page.Artist.Name), func() {
		wide := geo.wide
		// The grid keeps its bio cell when there is no biography: 32 rem
		// wide beside the facts from 900 DIPs, an empty row above them
		// under that.
		bio := func() {
			cell := ui.Column().Key("bio")
			if wide {
				cell.Style(s.Width(512), s.Shrink(1), s.MinWidth(0))
			} else {
				cell.Style(s.MaxWidth(512))
			}
			cell.Children(func() {
				if page.Bio == "" {
					return
				}
				for i, p := range paragraphs(page.Bio) {
					t := ui.Text(p).Key(i).Style(s.FontSize(tk.Type["ui"].Size), s.FixedLineHeight(tk.Type["ui"].LineHeight), s.TextColor(theme.C("ink")))
					if i > 0 {
						t.Style(s.Margin(12, 0, 0, 0))
					}
				}
			})
		}
		// The facts are the sheet's spec column, ahead of the text.
		dl := func() {
			if len(facts) == 0 {
				return
			}
			var col ui.Element
			if wide {
				col = ui.Column().Key("facts").Style(s.Gap(14), s.Width(200), s.NoShrink(true))
			} else {
				col = ui.Row().Key("facts").Style(s.Wrap(true), s.Gap(32))
			}
			col.Children(func() {
				for _, f := range facts {
					ui.Column().Key(f.term).Style(s.MaxWidth(240)).Children(func() {
						ui.Text(f.term).Style(s.FontSize(tk.Type["meta"].Size), s.FixedLineHeight(tk.Type["meta"].LineHeight), s.TextColor(theme.C("ink-muted")))
						ui.Text(f.value).Style(s.FontSize(tk.Type["ui"].Size), s.FixedLineHeight(tk.Type["ui"].LineHeight), s.FontWeight(500), s.TextColor(theme.C("ink")))
					})
				}
			})
		}
		var layout ui.Element
		if wide {
			layout = ui.Row().Key("about").Style(s.Width(s.Fill), s.Gap(48), s.Align(s.Start))
		} else {
			layout = ui.Column().Key("about").Style(s.Width(s.Fill), s.Gap(24))
		}
		layout.Children(func() {
			dl()
			bio()
		})
	}).Ref(&pg.about)
}

// signIn opens the account dialog from the "not signed in" error; nil (no
// button) without the shell's surfaces.
func (a *artist) signIn() func() {
	if a.env.Surfaces == nil {
		return nil
	}
	return a.env.Surfaces.OpenAccount
}
