// Package library is the library feature: the Library pages (Recently
// added, Artists, Albums, Songs, Music videos, Favourite songs, History,
// Playlists), the sync mirror and its sidebar indicator, the item-state
// layer and the item actions every list and header uses (add to and remove
// from the library, Favourite, Suggest less, Copy link, Share).
package library

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// The library's routes.
const (
	recentPath    = "/library/recently-added"
	artistsPath   = "/library/artists"
	albumsPath    = "/library/albums"
	songsPath     = "/library/songs"
	videosPath    = "/library/music-videos"
	favouritePath = "/library/favourites"
	historyPath   = "/library/history"
	playlistsPath = "/library/playlists"
	madeForYou    = "/library/made-for-you"
)

// libraryAPI is what the pages and actions ask of LibraryService.
type libraryAPI interface {
	Songs(ctx context.Context, sort string, desc bool, query string, offset, limit int) (services.SongPage, error)
	Albums(ctx context.Context, sort string, desc bool, albumType string, offset, limit int) (services.AlbumPage, error)
	Playlists(ctx context.Context, sort string, desc bool, offset, limit int) (services.PlaylistPage, error)
	ArtistIndex(ctx context.Context) ([]services.ArtistEntry, error)
	ArtistAlbums(ctx context.Context, id string) (services.ArtistAlbums, error)
	Artist(ctx context.Context, id string) (services.ArtistDetail, error)
	Album(ctx context.Context, id string) (services.AlbumDetail, error)
	Counts(ctx context.Context) (services.Counts, error)
	RecentlyAdded(ctx context.Context, offset, limit int) (services.LibraryEntryPage, error)
	FavoriteSongs(ctx context.Context, offset, limit int) (services.SongPage, error)
	MusicVideos(ctx context.Context, offset, limit int) (services.MusicVideoPage, error)
	History(ctx context.Context, days int) (services.ListeningHistory, error)
	Add(ctx context.Context, typ string, ids []string) error
	Sync() error
	SyncStatus(ctx context.Context) (services.SyncStatus, error)
	States(ctx context.Context, refs []services.ItemRef) ([]services.ItemState, error)
	Favorite(ctx context.Context, r services.ItemRef, on bool) (services.ItemState, error)
	SuggestLess(ctx context.Context, r services.ItemRef, on bool) (services.ItemState, error)
	Remove(ctx context.Context, r services.ItemRef) (services.ItemState, error)
	CopyLink(r services.ItemRef) (string, error)
	ShareLink(r services.ItemRef, title string) error
}

// playbackAPI is what the pages ask of PlaybackService.
type playbackAPI interface {
	PlayItems(ctx context.Context, refs []services.TrackRef, start int, from services.PlayFrom) error
	PlayLibrary(ctx context.Context, sort string, desc bool, query string, start int) error
	UndoReplace(ctx context.Context) (bool, error)
	SetShuffle(on bool)
}

// library is the feature's state.
type library struct {
	env  *module.Env
	lib  libraryAPI
	play playbackAPI

	// openAccount opens the account dialog (the Sign in action of an empty
	// library); nil without Env.Surfaces, which hides the action.
	openAccount func()

	// auth re-checks the connection (the Music videos page's Try again); nil
	// without the core.
	auth connectionChecker

	// canShare reports whether the system has a share sheet; nil (without
	// the core) is no.
	canShare func() bool

	sync syncStore

	albums    albumsPage
	songs     songsPage
	playlists playlistsPage
	recent    recentPage
	favourite favouritePage
	history   historyPage
	videos    videosPage
	artists   artistsPage
}

// New is the library's module.
func New(env *module.Env) module.Module {
	l := newLibrary(env,
		services.Service[services.LibraryService](env.Core),
		services.Service[services.PlaybackService](env.Core))
	l.auth = services.Service[services.AuthService](env.Core)
	plat := services.Service[services.PlatformService](env.Core)
	l.canShare = func() bool { return plat.Capabilities().Share }
	return l.module()
}

func newLibrary(env *module.Env, lib libraryAPI, play playbackAPI) *library {
	l := &library{env: env, lib: lib, play: play}
	l.albums.cover.pager = newPager()
	l.songs.list.pager = newPager()
	l.playlists.cover.pager = newPager()
	l.recent.cover.pager = newPager()
	l.favourite.list.pager = newPager()
	l.history.days = ui.NewSignal(historyPageDays)
	l.artists.query, l.artists.cursor = ui.NewSignal(""), ui.NewSignal("")
	if env.Surfaces != nil {
		l.openAccount = env.Surfaces.OpenAccount
	}
	return l
}

// module is the Module of this library state.
func (l *library) module() module.Module {
	title := func(msg func() string) func(*ui.Route) string {
		return func(*ui.Route) string { return msg() }
	}
	route := func(pattern string, msg func() string, build func(*ui.Route)) module.Route {
		return module.Route{Pattern: pattern, Title: title(msg), Build: build}
	}
	nav := func(msg func() string, icon, to string, order int) module.NavItem {
		return module.NavItem{Section: module.NavLibrary, Label: msg, Icon: icon, To: to, Order: order}
	}
	recently := func() string { return i18n.T("Recently Added") }
	artists := func() string { return i18n.T("Artists") }
	albums := func() string { return i18n.T("Albums") }
	songs := func() string { return i18n.T("Songs") }
	videos := func() string { return i18n.T("Music Videos") }
	favourite := func() string { return i18n.T("Favourite Songs") }
	history := func() string { return i18n.T("History") }
	playlists := func() string { return i18n.T("Playlists") }
	return module.Module{
		ID: "library",
		Routes: []module.Route{
			route(recentPath, recently, l.recentPage),
			route(artistsPath, artists, l.artistsPage),
			route(albumsPath, albums, l.albumsPage),
			route(songsPath, songs, l.songsPage),
			route(videosPath, videos, l.videosPage),
			// Made for You is a sidebar section now; an old link (or a saved
			// last page) opens Home.
			{Pattern: madeForYou, Title: title(func() string { return "" }), Build: func(*ui.Route) {
				l.env.Nav.Replace("/")
			}},
			route(favouritePath, favourite, l.favouritePage),
			route(historyPath, history, l.historyPage),
			route(playlistsPath, playlists, l.playlistsPage),
		},
		Nav: []module.NavItem{
			nav(recently, "clock-3", recentPath, 5),
			nav(artists, "mic-vocal", artistsPath, 10),
			nav(albums, "disc-3", albumsPath, 20),
			nav(songs, "music", songsPath, 30),
			nav(videos, "clapperboard", videosPath, 40),
			nav(favourite, "star", favouritePath, 60),
			nav(history, "history", historyPath, 65),
			nav(playlists, "list-music", playlistsPath, 70),
		},
		Actions: l.actions(),
		Slots:   module.Slots{Activity: l.syncActivity(), SidebarSection: l.announceSync},
		Init:    l.init,
	}
}

// keySync is the sync status's query.
var keySync = store.Key{"library", "sync-status"}

// init follows what changes the library: a sync finishing a domain, a
// whole sync, a playlist created or deleted here (the playlist feature
// refreshes its own lists; a rating changed outside the UI is
// Env.ItemStates').
func (l *library) init() {
	q := l.env.Queries
	store.On(l.env.Bus, services.EventSyncProgress, func(p services.SyncProgress) {
		l.sync.progress(p)
		if keys := syncInvalidations(p); len(keys) > 0 {
			q.Invalidate(keys...)
		}
	})
	store.On(l.env.Bus, services.EventSyncDone, func(d services.SyncDone) {
		l.sync.done(d)
		q.Invalidate(store.KeyLibrary)
	})
	store.On(l.env.Bus, services.EventPlaylistsChanged, func(ev services.PlaylistsChanged) {
		if ev.Tree {
			q.Invalidate(keyRecentlyAdded)
		}
	})
}

// domainLists are the lists a sync domain's rows feed (v0.2.0's
// features/library/invalidations.ts).
var domainLists = map[string][]store.Key{
	"artists":         {{"library", "artists"}, {"library", "artist"}},
	"albums":          {{"library", "albums"}, {"library", "album"}, keyRecentlyAdded},
	"songs":           {{"library", "songs"}, {"library", "album"}, {"library", "artist"}, store.KeyLibraryFavourites},
	"playlists":       {store.KeyLibraryPlaylistsAll, keyRecentlyAdded},
	"playlist-tracks": {{"library", "playlist"}},
	"ratings":         {store.KeyLibraryFavourites, {"library", "state"}},
	"music-videos":    {keyMusicVideos},
}

// syncInvalidations are the queries a sync's progress makes stale: when a
// domain finishes, its lists and the counts, so the library fills in
// domain by domain instead of waiting for the whole sync. Ticks inside a
// domain only move the indicator.
func syncInvalidations(p services.SyncProgress) []store.Key {
	if !p.Finished {
		return nil
	}
	lists, ok := domainLists[p.Domain]
	if !ok {
		lists = []store.Key{store.KeyLibrary}
	}
	return append(append([]store.Key(nil), lists...), store.KeyLibraryCounts, keySync)
}
