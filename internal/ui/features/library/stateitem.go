package library

import (
	"context"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// stateOfItem is the state kind and item of a menu's item for
// Env.ItemStates; ok is false for kinds with no library state (stations).
func stateOfItem(it kit.Item) (kind string, si kit.StateItem, ok bool) {
	switch it.Kind {
	case kit.KindSong:
		return kit.StateSongs, kit.StateOfSong(it.Song()), true
	case kit.KindAlbum:
		return kit.StateAlbums, kit.StateOfAlbum(it.Album()), true
	case kit.KindArtist:
		return kit.StateArtists, kit.StateOfArtist(it.Artist()), true
	case kit.KindPlaylist:
		return kit.StatePlaylists, kit.StateOfPlaylist(it.Playlist()), true
	case kit.KindMusicVideo:
		return kit.StateMusicVideos, kit.StateOfVideo(it.MusicVideo()), true
	}
	return "", kit.StateItem{}, false
}

// copyLink copies an item's music.apple.com link (Go writes the clipboard):
// kind is a state kind or "stations".
func (l *library) copyLink(kind string, it kit.StateItem) {
	l.run(i18n.T("Couldn't copy the link"), func(context.Context) error {
		_, err := l.lib.CopyLink(kit.ItemRefOf(kind, it))
		return err
	}, func(ok bool) {
		if ok {
			kit.ShowToast(kit.ToastSpec{Title: i18n.T("Link copied")})
		}
	})
}

// shareLink shows the system's share sheet for an item's music.apple.com
// link, named name; kind is a state kind or "stations". The sheet says what
// comes of it, so only a failure to show it is told.
func (l *library) shareLink(kind string, it kit.StateItem, name string) {
	l.run(i18n.T("Couldn't share the link"), func(context.Context) error {
		return l.lib.ShareLink(kit.ItemRefOf(kind, it), name)
	}, nil)
}

// shares reports whether Share is offered (Capabilities.Share).
func (l *library) shares() bool { return l.canShare != nil && l.canShare() }
