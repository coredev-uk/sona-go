package library

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// playlistsPage is the Playlists page's state that lasts between visits.
type playlistsPage struct {
	kit.PageFrame
	cover coverList
}

// playlistsPage is LibraryPlaylistsPage: the header (title, count, the sort
// control), then the cover grid inside one scroll container that scrolls the
// header too.
func (l *library) playlistsPage(r *ui.Route) {
	q := ui.NewMemo(func() listQuery { return playlistsSpec.parse(r) })
	pg := &l.playlists
	list := l.playlistList(q)

	subline := func() string {
		if list.Total() > 0 && !list.Pending() {
			// translators: {0} is the number of playlists listed.
			return i18n.T("{0, plural, one {# playlist} other {# playlists}}", "0", list.Total())
		}
		return ""
	}
	pg.Scroll(func() string { return q.Get().key() }, func(pane *kit.Pane, _ func() float32) {
		l.pageHead(headOpts{title: i18n.T("Playlists"), count: subline, actions: func() {
			l.sortSelect(playlistsSpec, q)
		}})
		l.gate(gateOpts{
			total: list.Total, pending: list.Pending, err: list.Err, retry: list.Retry, retrying: list.Retrying,
			kind: kindPlaylists, frame: kit.FrameCovers,
			empty: i18n.T("Playlists you make or add in Apple Music appear here after the next sync."),
		}, func() {
			coverGrid(l, &pg.cover, pane, list, i18n.T("Playlists in your library"), l.playlistTile())
		})
	})
}

// playlistList is the playlists of the query q gives in pages of 200 (key
// `["library", "playlists", sort, desc, page]`).
func (l *library) playlistList(q *ui.Memo[listQuery]) *listView[services.Playlist] {
	return usePaged(l, q.Get, l.playlists.cover.pages, func(q listQuery, n int) store.Key {
		return store.LibraryPlaylists(q.sort, q.desc, n)
	}, func(ctx context.Context, q listQuery, off, lim int) (listPage[services.Playlist], error) {
		p, err := l.lib.Playlists(ctx, q.sort, q.desc, off, lim)
		return listPage[services.Playlist]{p.Items, p.Total}, err
	})
}

// playlistSubtitle is the curator, else how many songs it holds.
func playlistSubtitle(p *services.Playlist) string {
	if p.Curator != "" {
		return p.Curator
	}
	if p.TrackCount > 0 {
		return i18n.SongCount(p.TrackCount)
	}
	return ""
}

// playlistTile is CoverTile of a library playlist: its page when one exists
// and the playlist as the tile's menu target, with a play disc.
func (l *library) playlistTile() func(p *services.Playlist) kit.CoverItem {
	return func(p *services.Playlist) kit.CoverItem {
		item := kit.PlaylistItem(*p)
		tile := kit.CoverItem{
			Key:      p.ID,
			Title:    p.Name,
			Subtitle: playlistSubtitle(p),
			Art:      p.Art.Medium,
			Item:     &item,
		}
		l.openTo(&tile, "/playlist/"+p.ID)
		tile.Play = l.env.Players.CoverPlayOf(services.Item{Kind: services.ItemPlaylist, ID: p.ID, Name: p.Name, Playlist: p})
		return tile
	}
}
