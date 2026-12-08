package module

import (
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// TrackOpts is the shared base of a song list's options: artwork, motion, the
// item menu, what plays (the queue's current item, and whether it plays), the
// account's restriction, and the links to a row's artist, album and "added
// by" profile for the pages a module serves. The page adds its label,
// columns and OnPlay. Build it where the page is made, on the main thread: what
// plays is followed.
func (e *Env) TrackOpts(menus *kit.ActionMenus, restricted bool) kit.TrackListOpts {
	o := kit.TrackListOpts{Art: e.Art, Motion: e.Motion, Menus: menus, Restricted: restricted, Artists: e.SongArtists}
	if e.Play != nil {
		play := e.Play
		o.Current = func() *services.QueueItem { return play.State().Current }
		o.Playing = func() bool {
			st := play.State().State
			return st == store.StatePlaying || st == store.StateLoading
		}
	}
	o.OpenArtist = e.ArtistOpener()
	if e.Routed("/album/x") {
		o.OpenAlbum = func(id string) { e.Nav.Push("/album/" + id) }
	}
	if e.Routed("/profile/x") {
		o.OpenProfile = func(id string) { e.Nav.Push("/profile/" + id) }
	}
	return o
}
