package library

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// favouritePage is the Favourite songs page's view state.
type favouritePage struct {
	kit.PageFrame
	list songList
}

// favouriteList is the favourite songs in pages of 200 (key `["library",
// "favorite-songs", page]`).
func (l *library) favouriteList() *listView[services.Song] {
	return usePaged(l, noQuery, l.favourite.list.pages, func(_ none, n int) store.Key {
		return append(append(store.Key(nil), store.KeyLibraryFavourites...), n)
	}, func(ctx context.Context, _ none, off, lim int) (listPage[services.Song], error) {
		p, err := l.lib.FavoriteSongs(ctx, off, lim)
		return listPage[services.Song]{p.Items, p.Total}, err
	})
}

// favouritePage is FavoriteSongsPage.
func (l *library) favouritePage(r *ui.Route) {
	pg := &l.favourite
	list := l.favouriteList()

	subline := func() string {
		if n := list.Total(); n > 0 {
			return i18n.SongCount(n)
		}
		return ""
	}
	from := services.PlayFrom{Kind: "", ID: i18n.T("Favourite songs")}
	pg.Scroll(func() string { return "favourites" }, func(pane *kit.Pane, _ func() float32) {
		l.pageHead(headOpts{title: i18n.T("Favourite Songs"), count: subline, actions: func() {
			kit.PlayButtons(kit.PlayButtonsOpts{
				PlayLabel: i18n.T("Play your favourite songs"), Shuffle: true, Disabled: func() bool { return list.Total() == 0 },
				OnPlay:    func() { l.env.Queue.PlaySongs(loadedSongs(list.Loaded()), 0, from) },
				OnShuffle: func() { l.env.Queue.ShuffleSongs(loadedSongs(list.Loaded()), from) },
			})
		}})
		empty := func() bool { return !list.Pending() && list.Total() == 0 }
		choose(
			branch{func() bool { return list.Err() != nil }, func() {
				kit.ErrorBlock(i18n.T("Couldn't read your favourite songs from this computer"), list.Err,
					kit.ErrorBlockOpts{OnRetry: list.Retry, Retrying: list.Retrying})
			}},
			branch{func() bool { return empty() && l.signedOut() }, func() {
				kit.EmptyState(i18n.T("You need to sign in to see your favourite songs"),
					i18n.T("Songs you favourite in Sona or any Apple Music app are collected here."),
					kit.EmptyOpts{Frame: kit.FrameBox, Action: l.signIn()})
			}},
			branch{empty, func() {
				kit.EmptyState(i18n.T("No favourite songs yet"),
					i18n.T("Choose Favourite on any song, here or in Apple Music, and it is kept here and in your library."),
					kit.EmptyOpts{Frame: kit.FrameBox})
			}},
			branch{nil, func() {
				l.songTable(&pg.list, pane, list, songTableOpts{
					label: i18n.T("Favourite Songs"),
					onPlay: func(i int) {
						l.env.Queue.PlaySongs(loadedSongs(list.Loaded()), i, from)
					},
				})
			}},
		)
	})
}
