package library

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// albumsPage is the Albums page's state that lasts between visits.
type albumsPage struct {
	railFrame
	cover coverList
}

// albumsPage is LibraryAlbumsPage: the header (title, count, the type and
// sort controls), then the cover grid inside one scroll container that
// scrolls the header too.
func (l *library) albumsPage(r *ui.Route) {
	c := ui.Current()
	q := ui.NewMemo(func() listQuery { return albumsSpec.parse(r) })
	pg := &l.albums
	list := l.albumList(q)
	counts := store.Query(l.env.Queries, store.KeyLibraryCounts, l.lib.Counts)

	// A type with no albums must not read as an empty library.
	total := func() int {
		if q.Get().kind != "" {
			return max(list.Total(), counts.Get().Data.Albums)
		}
		return list.Total()
	}
	filteredNone := func() bool { return q.Get().kind != "" && !list.Pending() && list.Total() == 0 }
	noneTitle := func() string {
		if q.Get().kind == "singles" {
			return i18n.T("No singles or EPs in your library")
		}
		return i18n.T("No albums besides singles and EPs")
	}
	subline := func() string {
		switch kind := q.Get().kind; {
		case list.Pending() || (list.Total() == 0 && kind == ""):
			return ""
		case kind == "singles":
			// translators: {0} is the number of singles and EPs listed.
			return i18n.T("{0, plural, one {# single or EP} other {# singles & EPs}}", "0", list.Total())
		}
		// translators: {0} is the number of albums listed.
		return i18n.T("{0, plural, one {# album} other {# albums}}", "0", list.Total())
	}
	// What a chosen type shows, read out when it changes (a filter's result
	// is not otherwise announced).
	ui.Watch(func() string {
		if q.Get().kind == "" || list.Pending() {
			return ""
		}
		if filteredNone() {
			return noneTitle()
		}
		return subline()
	}, func(announcement, _ string) {
		if announcement != "" {
			c.Announce(announcement)
		}
	})

	railOn := func() bool { return railShown(q.Get().sort, q.Get().desc, list.Total()) && !filteredNone() }
	letters := l.albumLetters(q, list)
	rail := func() {
		ui.Show(railOn, func() {
			l.letterRail(letters.Get, func(slot int) { pg.jumpTo(letters.Peek().jumps[slot]) })
		})
	}
	l.scrollRail(&pg.railFrame, func() string { return q.Get().key() }, rail, func(pane *kit.Pane) {
		l.pageHead(headOpts{title: i18n.T("Albums"), count: subline, actions: func() {
			// The type and the sort are the page's filter bar.
			ui.Row().Key("filters").Style(s.Gap(8), s.Align(s.Center)).Role(ui.RoleSearch).Label(i18n.T("Filter albums")).Children(func() {
				kind := ui.NewSignal(q.Peek().kind)
				ui.Watch(func() string { return q.Get().kind }, func(k, _ string) { kind.Set(k) })
				opts := []kit.SegmentOption[string]{
					{Value: "", Label: i18n.T("All")},
					{Value: "albums", Label: i18n.T("Albums")},
					{Value: "singles", Label: i18n.T("Singles & EPs")},
				}
				kit.Segmented(kind, opts, i18n.T("Album type"), func(chosen string) {
					if next := q.Peek(); chosen != next.kind {
						next.kind = chosen
						l.env.Nav.Replace(albumsSpec.location(next))
					}
				})
				l.sortSelect(albumsSpec, q)
			})
		}})
		l.gate(gateOpts{
			total: total, pending: list.Pending, err: list.Err, retry: list.Retry, retrying: list.Retrying,
			kind: kindAlbums, frame: kit.FrameCovers,
			empty: i18n.T("Albums you add in Apple Music appear here after the next sync, newest first."),
		}, func() {
			ui.Show(filteredNone, func() {
				kit.EmptyState(noneTitle, func() string {
					if q.Get().kind == "singles" {
						return i18n.T("Singles and EPs you add in Apple Music appear here after the next sync.")
					}
					return i18n.T("Everything in your library is a single or an EP.")
				}, kit.EmptyOpts{Frame: kit.FrameCovers, Action: &kit.EmptyAction{
					Label: i18n.T("Show all albums"),
					Run: func() {
						next := q.Peek()
						next.kind = ""
						l.env.Nav.Replace(albumsSpec.location(next))
					},
				}})
			}, func() {
				ui.DynamicOn(func() string {
					if q.Get().kind == "singles" {
						return i18n.T("Singles and EPs in your library")
					}
					return i18n.T("Albums in your library")
				}, func(label string) {
					ui.Show(railOn, func() { pg.gridAnchor(pane) })
					coverGrid(l, &pg.cover, pane, list, label, l.albumTile())
				})
			})
		})
	})
}

// albumList is the albums of the query q gives in pages of 200 (key
// `["library", "albums", sort, desc, page, type?]`).
func (l *library) albumList(q *ui.Memo[listQuery]) *listView[services.Album] {
	return usePaged(l, q.Get, l.albums.cover.pages, func(q listQuery, n int) store.Key {
		key := store.Key{"library", "albums", q.sort, q.desc, n}
		if q.kind != "" {
			key = append(key, q.kind)
		}
		return key
	}, func(ctx context.Context, q listQuery, off, lim int) (listPage[services.Album], error) {
		p, err := l.lib.Albums(ctx, q.sort, q.desc, q.kind, off, lim)
		return listPage[services.Album]{p.Items, p.Total}, err
	})
}

// albumTile is CoverTile of a library album: its page when one exists and the
// album as the tile's menu target, and a play disc for an album that plays; a
// pre-added album not out yet says when it is ("Out 19 Nov"), as a catalogue
// tile does, and the tile is made again when the album comes out. Make it
// where the tiles' list is made: its release timer goes with that.
func (l *library) albumTile() func(a *services.Album) kit.CoverItem {
	clock := l.newReleaseClock()
	return func(a *services.Album) kit.CoverItem {
		it := *a
		tile := kit.CoverItem{
			Key:      a.ID,
			Title:    a.Name,
			Subtitle: a.Artist,
			Art:      a.Art.Medium,
			Explicit: a.Explicit,
			Badge:    kit.ReleaseBadge(it, clock.now(a)),
			Item:     &kit.Item{Kind: kit.KindAlbum, Target: it},
		}
		l.openTo(&tile, "/album/"+a.ID)
		tile.Play = l.env.Players.CoverPlayOf(services.Item{Kind: services.ItemAlbum, ID: a.ID, Name: a.Name, Album: &it})
		return tile
	}
}

// openTo makes a tile open the page at path, when a module registered it:
// nothing links to a page that is not ported yet.
func (l *library) openTo(t *kit.CoverItem, path string) {
	if l.env.Routed(path) {
		t.Open = func() { l.env.Nav.Push(path) }
	}
}

// jumpTo scrolls the grid so the row of item i is the first in view. Not
// followed: the rail's handler.
func (pg *albumsPage) jumpTo(i int) {
	top, width := pg.gridAt()
	cols, tile := kit.CoverColumns(width, 0)
	pg.Pos.ScrollTo(0, max(0, top+float32(i/cols)*kit.CoverRowHeight(tile, false)-16))
}

// albumLetters is the rail of albums ordered by title or artist.
func (l *library) albumLetters(q *ui.Memo[listQuery], list *listView[services.Album]) *ui.Memo[railLetters] {
	name := func(sort string, a *services.Album) string {
		if sort == "artist" {
			return a.Artist
		}
		return a.Name
	}
	held := func(i int) string {
		if a := list.At(i); a != nil {
			return name(q.Get().sort, a)
		}
		return ""
	}
	return jumpsOf(l, list.Total, list.HasFirst, held, func() (store.Key, func(ctx context.Context, i int) (string, error)) {
		q := q.Get()
		return store.Key{"library", "albums", "letters", q.sort, q.kind, list.Total()}, func(ctx context.Context, i int) (string, error) {
			p, err := l.lib.Albums(ctx, q.sort, false, q.kind, i, 1)
			if err != nil || len(p.Items) == 0 {
				return "", err
			}
			return name(q.sort, &p.Items[0]), nil
		}
	})
}
