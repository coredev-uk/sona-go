package artist

import (
	"context"
	"reflect"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// loadingFirst placeholder rows or tiles show while the first page loads,
	// loadingNext while a further one does.
	loadingFirst = 12
	loadingNext  = 6
	// prefetch: the next page is fetched when the last 10 loaded rows come
	// into view.
	prefetch = 10
)

// viewState is the see-all page's view state. It outlives the page's
// elements, which the shell makes again when the look changes.
type viewState struct {
	id, view string
	pos      *ui.ScrollState
	// depth is how many pages are asked for: it grows as the list scrolls
	// (v0.2.0's infinite query).
	depth *ui.Signal[int]
	// rangeEnd is the last row the list built, as it reported it.
	rangeEnd *ui.Signal[int]

	tracks tracksState
	grid   kit.ItemGridState
	menus  *kit.ActionMenus
}

// locate finds row i of the pages' lists, whose lengths are lens: the page
// and the place in it; ok is false past the end.
func locate(lens []int, i int) (page, at int, ok bool) {
	for k, n := range lens {
		if i < n {
			return k, i, true
		}
		i -= n
	}
	return 0, 0, false
}

// viewRouteTitle names the page for assistive technology and history. It
// follows the artist's name as the page's own query brings it.
func (a *artist) viewRouteTitle(r *ui.Route) string {
	view := r.Param("view")
	if !isArtistView(view) {
		return i18n.T("Not found")
	}
	name := i18n.T("this artist")
	if page, ok := store.Get[services.CatalogArtist](a.env.Queries, store.CatalogArtist(r.Param("id"))); ok {
		name = page.Artist.Name
	}
	title, _ := viewTitle(view, name)
	return title
}

// viewPages is every loaded page of an artist view, in order, asked for as
// deep as depth. err is the first page's or a further one's failure;
// fetching: a request is in flight; more: Apple has a page after the last
// loaded.
func (a *artist) viewPages(id, view string, depth int) (pages []services.ArtistViewPage, fetching, more bool, err error) {
	offset := 0
	for range max(1, depth) {
		key := append(slices.Clone(keyArtistView(id, view)), offset)
		off := offset
		res := store.Use(a.env.Queries, key, func(ctx context.Context) (services.ArtistViewPage, error) {
			return a.cat.ArtistView(ctx, id, view, off, viewPage)
		}, store.Options{Stale: store.Forever})
		if !res.HasData {
			return pages, res.Fetching || res.Loading, false, res.Err
		}
		pages = append(pages, res.Data)
		if res.Data.Next < 0 {
			return pages, false, false, nil
		}
		offset, more = res.Data.Next, true
	}
	return pages, false, more, nil
}

// pageItems are a fetched page's tiles as items.
func pageItems(p services.ArtistViewPage) []services.Item {
	var items []services.Item
	switch p.Kind {
	case services.ShelfAlbums:
		by := "year"
		if p.View == services.ViewAppearsOn {
			by = "artist"
		}
		for _, al := range p.Albums {
			items = append(items, albumItem(al, by))
		}
	case services.ShelfPlaylists:
		for _, pl := range p.Playlists {
			items = append(items, playlistItem(pl))
		}
	case services.ShelfVideos:
		for _, v := range p.Videos {
			items = append(items, videoItem(v, "year"))
		}
	case services.ShelfArtists:
		for _, ar := range p.Artists {
			items = append(items, artistItem(ar))
		}
	}
	return items
}

// viewPagesOf is every page of a view loaded so far, with what the list
// shows of them: how many items each holds and in all.
type viewPagesOf struct {
	pages    []services.ArtistViewPage
	fetching bool
	more     bool
	err      error
	lens     []int
	total    int
}

// loading is how many placeholder rows or tiles follow the loaded ones.
func (v viewPagesOf) loading() int {
	switch {
	case len(v.pages) == 0:
		return loadingFirst
	case v.fetching:
		return loadingNext
	}
	return 0
}

// viewPage is ArtistViewPage: an artist shelf in full ("See all"): songs as a
// track list, the rest as a cover grid, fetched page by page as it scrolls.
func (a *artist) viewPage(r *ui.Route) {
	id, view := r.Param("id"), r.Param("view")
	if a.view == nil || a.view.id != id || a.view.view != view {
		a.view = &viewState{id: id, view: view, pos: ui.NewScrollState(), depth: ui.NewSignal(1), rangeEnd: ui.NewSignal(0)}
	}
	vs := a.view
	a.useRestricted()
	known := isArtistView(view)
	name := func() string { return "" }
	if known {
		cat := a.catalog(id)
		name = func() string {
			if res := cat.Get(); res.HasData {
				return res.Data.Artist.Name
			}
			return ""
		}
	}
	title := func() string {
		if !known {
			return i18n.T("Not Found")
		}
		n := name()
		if n == "" {
			n = i18n.T("this artist")
		}
		t, _ := viewTitle(view, n)
		return t
	}
	a.scaffold(vs.pos, func(pane *kit.Pane, _ *ui.Memo[geometry]) {
		a.viewHeader(id, name, title)
		if !known {
			kit.EmptyState(i18n.T("There's no such list"),
				i18n.T("This artist page doesn't have a list called “{view}”.", "view", view),
				kit.EmptyOpts{Action: new(a.backToArtists())})
			return
		}
		a.viewBody(vs, id, view, name, title, pane)
	})
}

// viewHeader is the page's header: the view's title with a subline linking
// to the artist (the name, or "Artist" until it loads).
func (a *artist) viewHeader(id string, name, title func() string) {
	tk := theme.Current()
	subline := func() string {
		if n := name(); n != "" {
			return n
		}
		return i18n.T("Artist")
	}
	ui.Row().Key("header").Style(style.Width(style.Fill), style.Align(style.End), style.Margin(0, 0, 24, 0), style.NoShrink(true)).Children(func() {
		ui.Column().Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
			theme.StyleText(ui.Text(title), "title").
				Style(style.TextColor(theme.C("ink")), style.SingleLine(true)).Role(ui.RoleHeading).Level(1)
			s := tk.Type["secondary"]
			if a.env.Routed(artistPath(id)) {
				ui.Link(subline, artistPath(id)).Style(style.FontSize(s.Size), style.TextColor(theme.C("ink-muted")), style.Margin(4, 0, 0, 0))
			} else {
				ui.Text(subline).Style(style.FontSize(s.Size), style.FixedLineHeight(s.LineHeight), style.TextColor(theme.C("ink-muted")), style.Margin(4, 0, 0, 0))
			}
		})
	})
}

// viewBody is the list under the header: loading, failed, the songs or the
// tiles, and the empty state.
func (a *artist) viewBody(vs *viewState, id, view string, name, title func() string, pane *kit.Pane) {
	res := ui.NewMemoFunc(func() viewPagesOf {
		pages, fetching, more, err := a.viewPages(id, view, max(1, vs.depth.Get()))
		v := viewPagesOf{pages: pages, fetching: fetching, more: more, err: err, lens: make([]int, len(pages))}
		for k, p := range pages {
			v.lens[k] = len(p.Songs) + len(p.Albums) + len(p.Playlists) + len(p.Videos) + len(p.Artists)
			v.total += v.lens[k]
		}
		return v
	}, func(x, y viewPagesOf) bool { return reflect.DeepEqual(x, y) })
	// Fetch the next page when the last loaded rows come into view (the
	// last range the list reported, which a page arriving does not change).
	ui.Watch(func() bool {
		v := res.Get()
		return vs.rangeEnd.Get() >= v.total-prefetch && v.more && !v.fetching && vs.depth.Get() <= len(v.pages)
	}, func(need, _ bool) {
		if need {
			vs.depth.Set(len(res.Peek().pages) + 1)
		}
	})
	onRange := func(_, end int) { vs.rangeEnd.Set(end) }
	count := func() int {
		v := res.Get()
		return v.total + v.loading()
	}

	ui.Show(func() bool { return res.Get().err != nil }, func() {
		kit.QueryError(a.env.Queries, i18n.T("Couldn't load this list"), func() store.Result[struct{}] {
			v := res.Get()
			return store.Result[struct{}]{Err: v.err, Fetching: v.fetching}
		}, keyArtistView(id, view))
	}, func() {
		if view == services.ViewTopSongs {
			o := a.trackOpts(kit.MenusIn(&vs.tracks.menus, a.env.Actions, &vs.tracks.Sel))
			o.Label = title()
			o.Columns = kit.TrackColumns{RowNumbers: true, Artwork: true, Album: true}
			o.OnPlay = func(i int) {
				var songs []services.Song
				for _, p := range res.Peek().pages {
					songs = append(songs, p.Songs...)
				}
				a.env.Queue.PlaySongs(songs, i, from(id))
			}
			o.Pane, o.OnRange = pane, onRange
			// Rows index the pages as the list has them: a refetch that
			// changed their sizes cannot leave a row out of range.
			kit.TrackList(&vs.tracks.TrackListState, count, func(i int) *services.Song {
				v := res.Get()
				if k, j, ok := locate(v.lens, i); ok {
					return &v.pages[k].Songs[j]
				}
				return nil
			}, o)
		} else {
			items := ui.NewMemoFunc(func() [][]services.Item {
				pages := res.Get().pages
				out := make([][]services.Item, len(pages))
				for k, p := range pages {
					out[k] = pageItems(p)
				}
				return out
			}, nil)
			tileMin := float32(160)
			if view == services.ViewMusicVideos || view == services.ViewTopMusicVideos {
				tileMin = 240
			}
			ctx := a.itemsCtx(kit.MenusIn(&vs.menus, a.env.Actions, &vs.grid.Sel))
			kit.ItemGrid(&vs.grid, count, func(i int) *services.Item {
				v := res.Get()
				if k, j, ok := locate(v.lens, i); ok {
					return &items.Get()[k][j]
				}
				return nil
			}, ctx, kit.ItemGridOpts{Label: title(), Min: tileMin, Pane: pane, OnRange: onRange})
		}
		ui.Show(func() bool { v := res.Get(); return len(v.pages) > 0 && v.total == 0 }, func() {
			kit.EmptyState(i18n.T("Nothing here yet"), func() string {
				if n := name(); n != "" {
					return i18n.T("Apple Music has nothing in this list for {name} in your storefront.", "name", n)
				}
				return i18n.T("Apple Music has nothing in this list for this artist in your storefront.")
			}, kit.EmptyOpts{}).Style(style.Margin(8, 0, 0, 0))
		})
	})
}
