package home

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// recentSongsShown is how many songs the Recently played shelf shows.
	recentSongsShown = 10
	// historyDays is how many days of this computer's history the fallback
	// reads (v0.2.0: History(30)).
	historyDays = 30
	// localShelfItems is how many albums and playlists the local shelves show.
	localShelfItems = 12
)

// localState is the state of the local shelves: the track list, and the cover
// rows of the albums and playlists.
type localState struct {
	played    kit.TrackListState
	menus     *kit.ActionMenus
	added     kit.CoverState
	playlists kit.CoverState
	// addedMenus and playlistMenus are the item menus of the two cover rows.
	addedMenus, playlistMenus *kit.ActionMenus
}

// localShelves is what Sona knows without Apple's recommendations: recent
// plays (Apple's, or this computer's history offline), recent additions and
// playlists. Shown signed out, offline without a cached Home, or when Home is
// empty.
func (h *home) localShelves(signedIn bool, ctx kit.ItemsCtx) {
	if signedIn {
		h.recentlyPlayed(ctx)
	}
	h.recentlyAdded(ctx)
	h.recentPlaylists(ctx)
}

// recentShelf is which of the Recently Played shelf's faces shows.
type recentShelf int

const (
	recentLoading recentShelf = iota
	recentFailed
	recentEmpty
	recentList
)

// recentView is the Recently Played shelf's face; fromHistory says it is this
// computer's history, not Apple's list.
type recentView struct {
	shelf       recentShelf
	fromHistory bool
}

// recentlyPlayed is Apple's recently played songs, or this computer's play
// history when Apple can't be reached.
func (h *home) recentlyPlayed(ctx kit.ItemsCtx) {
	q := h.env.Queries
	recent := store.Query(q, store.KeyLibraryRecent, func(cx context.Context) ([]services.Song, error) {
		return h.lib.RecentlyPlayed(cx, recentSongsShown, 0)
	}, store.Options{Stale: store.Forever})
	// Apple's list failed: what this computer played is a different list,
	// and says so. A refresh that failed behind data still shows the data.
	appleFailed := ui.NewMemo(func() bool {
		r := recent.Get()
		return !r.HasData && r.Err != nil
	})
	history := ui.NewMemoFunc(func() store.Result[services.ListeningHistory] {
		if !appleFailed.Get() {
			return store.Result[services.ListeningHistory]{}
		}
		return store.Use(q, keyRecentLocal, func(cx context.Context) (services.ListeningHistory, error) {
			return h.lib.History(cx, historyDays)
		}, store.Options{Stale: store.Forever})
	}, nil)
	songs := ui.NewMemoFunc(func() []services.Song {
		switch r := recent.Get(); {
		case r.HasData:
			return r.Data
		case appleFailed.Get() && history.Get().HasData:
			var out []services.Song
			for _, d := range history.Get().Data.Days {
				for _, e := range d.Entries {
					out = append(out, e.Song)
				}
			}
			return out[:min(len(out), recentSongsShown)]
		}
		return nil
	}, nil)
	view := ui.NewMemo(func() recentView {
		r, failed, hist := recent.Get(), appleFailed.Get(), history.Get()
		have := r.HasData || failed && hist.HasData
		switch {
		case !have && (!failed || hist.Loading || !hist.HasData && hist.Err == nil):
			return recentView{shelf: recentLoading}
		case !have:
			return recentView{shelf: recentFailed}
		case len(songs.Get()) == 0:
			return recentView{shelf: recentEmpty, fromHistory: failed}
		}
		return recentView{shelf: recentList, fromHistory: failed}
	})
	ui.DynamicOn(view.Get, func(v recentView) {
		title := i18n.T("Recently Played")
		if v.fromHistory {
			title = i18n.T("Played on This Computer")
		}
		switch v.shelf {
		case recentLoading:
			kit.RuledShelf(kit.RuledOpts{Title: i18n.T("Recently Played")}, func() { h.songsSkeleton() })
		case recentFailed:
			kit.RuledShelf(kit.RuledOpts{Title: i18n.T("Recently Played")}, func() {
				kit.ErrorBlock(i18n.T("Couldn't load what you played recently"), func() error { return recent.Get().Err }, kit.ErrorBlockOpts{
					OnRetry:  func() { q.Invalidate(store.KeyLibraryRecent) },
					Retrying: func() bool { return recent.Get().Fetching || history.Get().Fetching },
				})
			})
		case recentEmpty:
			kit.RuledShelf(kit.RuledOpts{Title: title}, func() {
				body := i18n.T("Songs you play in Sona or Apple Music on any device appear here.")
				if v.fromHistory {
					body = i18n.T("Songs you play in Sona appear here.")
				}
				kit.EmptyState(i18n.T("Nothing played yet"), body, kit.EmptyOpts{})
			})
		default:
			kit.RuledShelf(kit.RuledOpts{Title: title}, func() { h.songsList(songs, ctx) })
		}
	})
}

// songsList is the songs as a track list: row numbers, artwork, artist and
// album; a click plays the list from that row, as the queue labelled
// "recently-played". songs is followed.
func (h *home) songsList(songs *ui.Memo[[]services.Song], ctx kit.ItemsCtx) {
	st := &h.local
	o := h.env.TrackOpts(kit.MenusIn(&st.menus, h.env.Actions, &st.played.Sel), ctx.Restricted)
	o.Label = i18n.T("Recently played songs")
	o.Columns = kit.TrackColumns{RowNumbers: true, Artwork: true, Artist: true, Album: true}
	o.OnPlay = func(i int) { ctx.Players.PlaySongList(songs.Peek(), i, recentlyPlayed) }
	kit.TrackList(&st.played, func() int { return len(songs.Get()) }, func(i int) *services.Song { return &songs.Get()[i] }, o)
}

// songsSkeleton is five placeholder rows where the songs will be.
func (h *home) songsSkeleton() {
	hover, r := theme.C("hover"), theme.Current().Radius["sm"]
	ui.Column().Key("songs-loading").Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		for i := range 5 {
			ui.Row().Key(i).Style(s.Height(44), s.Padding(0, 8, 0, 8), s.Gap(12), s.Align(s.Center)).Children(func() {
				kit.Bar(32, 32).Style(s.Margin(0, 0, 0, 56))
				ui.Box().Style(s.Width(s.Percent(float32(24+i*5))), s.Height(14), s.Radius(r), s.Background(hover))
			})
		}
	})
}

// localFace is which of a local cover shelf's faces shows.
type localFace int

const (
	localShelf localFace = iota
	localFailed
	localHidden
)

// faceOf says which face a query's result gives a local shelf: the error
// block (failedShows), nothing when the list is empty or the read failed
// (and the shelf is left out then), else the shelf.
func faceOf[T any](res func() store.Result[T], empty func(T) bool, failedShows bool) func() localFace {
	return func() localFace {
		r := res()
		switch {
		case r.Err != nil && failedShows:
			return localFailed
		case r.Err != nil, r.HasData && empty(r.Data):
			return localHidden
		}
		return localShelf
	}
}

// recentlyAdded is the first 12 albums by date added, newest first, as a row of
// covers; nothing when the library has none.
func (h *home) recentlyAdded(ctx kit.ItemsCtx) {
	q := h.env.Queries
	res := store.Query(q, keyAdded, func(cx context.Context) (services.AlbumPage, error) {
		return h.lib.Albums(cx, "dateAdded", true, "", 0, localShelfItems)
	}, store.Options{Stale: store.Forever})
	title := i18n.T("Recently Added")
	face := ui.NewMemo(faceOf(res.Get, func(p services.AlbumPage) bool { return len(p.Items) == 0 }, true))
	open := h.env.Routed("/album/x")
	tiles := ui.NewMemoFunc(func() []kit.CoverItem {
		var out []kit.CoverItem
		for i, a := range res.Get().Data.Items {
			it := services.Item{Kind: services.ItemAlbum, ID: a.ID, Name: a.Name, Subtitle: a.Artist, Art: a.Art, Explicit: a.Explicit, Album: &a}
			t := kit.CoverItemOf(it, ctx, i)
			t.Key = a.ID
			t.Art = a.Art.Medium
			if !open {
				t.Open = nil
			}
			out = append(out, t)
		}
		return out
	}, nil)
	ui.DynamicOn(face.Get, func(f localFace) {
		switch f {
		case localFailed:
			kit.RuledShelf(kit.RuledOpts{Title: title}, func() {
				kit.QueryFailed(q, i18n.T("Couldn't read your albums"), func() error { return res.Get().Err }, keyAdded)
			})
		case localShelf:
			h.coverShelf(&h.local.added, kit.MenusIn(&h.local.addedMenus, h.env.Actions, &h.local.added.Sel), title, i18n.T("Albums recently added to your library"), "/library/albums", tiles, ctx)
		}
	})
}

// recentPlaylists is the 12 playlists last modified, as a row of covers: the
// song count, or the curator; nothing on a failure or when there are none.
func (h *home) recentPlaylists(ctx kit.ItemsCtx) {
	res := store.Query(h.env.Queries, keyPlaylists, func(cx context.Context) (services.PlaylistPage, error) {
		return h.lib.Playlists(cx, "lastModified", true, 0, localShelfItems)
	}, store.Options{Stale: store.Forever})
	face := ui.NewMemo(faceOf(res.Get, func(p services.PlaylistPage) bool { return len(p.Items) == 0 }, false))
	open := h.env.Routed("/playlist/x")
	tiles := ui.NewMemoFunc(func() []kit.CoverItem {
		var out []kit.CoverItem
		for i, p := range res.Get().Data.Items {
			sub := p.Curator
			if p.TrackCount > 0 {
				sub = i18n.SongCount(p.TrackCount)
			}
			it := services.Item{Kind: services.ItemPlaylist, ID: p.ID, Name: p.Name, Subtitle: sub, Art: p.Art, Playlist: &p}
			t := kit.CoverItemOf(it, ctx, i)
			t.Key = p.ID
			t.Art = p.Art.Medium
			if !open {
				t.Open = nil
			}
			out = append(out, t)
		}
		return out
	}, nil)
	ui.DynamicOn(face.Get, func(f localFace) {
		if f == localShelf {
			h.coverShelf(&h.local.playlists, kit.MenusIn(&h.local.playlistMenus, h.env.Actions, &h.local.playlists.Sel), i18n.T("Your Playlists"), i18n.T("Recently updated playlists"), "/library/playlists", tiles, ctx)
		}
	})
}

// coverShelf is a titled row of tiles with "See all" to a library page, where
// a module serves it. tiles is followed.
func (h *home) coverShelf(st *kit.CoverState, menus *kit.ActionMenus, title, label, all string, tiles *ui.Memo[[]kit.CoverItem], ctx kit.ItemsCtx) {
	so := kit.RuledOpts{Title: title}
	if h.env.Routed(all) {
		so.More = func() { ctx.Nav(all) }
	}
	kit.RuledShelf(so, func() {
		kit.CoverRow(st, tiles, kit.CoverRowOpts{
			CoverOpts: kit.CoverOpts{Label: label, Art: h.env.Art, Motion: h.env.Motion, Menus: menus, Restricted: ctx.Restricted},
		})
	})
}
