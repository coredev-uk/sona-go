package library

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// videosPageSize is how many music videos a request asks for (v0.2.0 read
// the whole list, which rarely holds more than a page, 100 at a time).
const videosPageSize = 100

// videosSkeleton is how many loading tiles the page shows while it reads.
const videosSkeleton = 6

// keyMusicVideos is the query of the library's music videos.
var keyMusicVideos = store.Key{"library", "music-videos"}

// videosPage is the Music videos page's view state.
type videosPage struct {
	kit.PageFrame
	cover kit.CoverState
	menus *kit.ActionMenus
	// wasOffline is the app's network state at the last build: coming back
	// online reloads the videos, which are read live and kept nowhere.
	wasOffline bool
}

// connectionChecker re-runs the sign-in check with Apple
// (services.AuthService.Revalidate): the one thing that clears the app's
// offline flag, which otherwise waits for the check's own retries (2 s
// doubling to 5 minutes).
type connectionChecker interface {
	Revalidate(ctx context.Context) error
}

// videosPage is MusicVideosPage: Apple's music videos of the library (they
// need the network), each opening its page and, where videos play, playing.
func (l *library) videosPage(r *ui.Route) {
	pg := &l.videos
	q := store.Query(l.env.Queries, keyMusicVideos, l.musicVideos, store.Options{Stale: 10 * time.Minute})
	out := ui.NewMemo(l.signedOut)
	offline := ui.NewMemo(func() bool {
		auth := l.authStatus()
		return auth.HasData && auth.Data.Offline
	})
	invalidate := func() { l.env.Queries.Invalidate(keyMusicVideos) }
	ui.Watch(offline.Get, func(off, _ bool) {
		if pg.wasOffline && !off {
			invalidate()
		}
		pg.wasOffline = off
	})
	// Try again: while the app is offline it checks the connection first, as
	// Account's Check now does, then reads the videos.
	reload := func() {
		if offline.Peek() && l.auth != nil {
			l.run(i18n.T("Couldn't reach Apple"), l.auth.Revalidate, func(bool) { invalidate() })
			return
		}
		invalidate()
	}
	// A failed read for lack of a connection, loaded videos or not, is the
	// offline state; a stale flag is not, once the videos have loaded.
	noConnection := func() bool {
		err := q.Get().Err
		return err != nil && services.CodeOf(err) == services.CodeNetwork
	}

	subline := func() string {
		if res := q.Get(); !noConnection() && res.HasData && len(res.Data) > 0 {
			// translators: {0} is the number of music videos.
			return i18n.T("{0, plural, one {# music video} other {# music videos}}", "0", len(res.Data))
		}
		return ""
	}
	pg.Scroll(func() string { return "videos" }, func(pane *kit.Pane, _ func() float32) {
		l.pageHead(headOpts{title: i18n.T("Music Videos"), count: subline})
		choose(
			branch{out.Get, func() {
				kit.EmptyState(i18n.T("Sign in to see your music videos"),
					i18n.T("Music videos you add in Apple Music are listed here after you sign in."),
					kit.EmptyOpts{Frame: kit.FrameBox, Action: l.signIn()})
			}},
			branch{func() bool { return noConnection() || (offline.Get() && !q.Get().HasData) }, func() {
				// The videos are read live from Apple: with no connection there is
				// nothing to show in their place.
				kit.EmptyState(i18n.T("Music videos need a connection"),
					i18n.T("Sona reads your music videos from Apple Music, so they appear once you're back online."),
					kit.EmptyOpts{Frame: kit.FrameBox, Action: &kit.EmptyAction{Label: i18n.T("Try again"), Run: reload}})
			}},
			branch{func() bool { return q.Get().Err != nil }, func() {
				kit.QueryError(l.env.Queries, i18n.T("Couldn't load your music videos from Apple Music"), q.Get, keyMusicVideos)
			}},
			branch{func() bool { res := q.Get(); return res.HasData && len(res.Data) == 0 }, func() {
				kit.EmptyState(i18n.T("No music videos in your library"),
					i18n.T("Music videos you add in Apple Music on any device are listed here."),
					kit.EmptyOpts{Frame: kit.FrameBox})
			}},
			branch{nil, func() {
				count := func() int {
					if res := q.Get(); res.HasData {
						return len(res.Data)
					}
					return videosSkeleton
				}
				at := func(i int) *kit.CoverItem {
					res := q.Get()
					if !res.HasData {
						return nil
					}
					t := l.videoTile(res.Data, i, l.canPlayVideo())
					return &t
				}
				l.restrictedList(func(restricted bool) {
					kit.CoverGrid(&pg.cover, count, at, kit.CoverGridOpts{
						CoverOpts: kit.CoverOpts{
							Label: i18n.T("Music videos in your library"), Min: 240, Video: true,
							Art: l.env.Art, Motion: l.env.Motion, Restricted: restricted,
							Menus: l.itemMenus(&pg.menus, &pg.cover.Sel),
						},
						Pane: pane,
					})
				})
			}},
		)
	})
}

// musicVideos reads the whole list, a page at a time; off the main thread.
func (l *library) musicVideos(ctx context.Context) ([]services.MusicVideo, error) {
	first, err := l.lib.MusicVideos(ctx, 0, videosPageSize)
	if err != nil {
		return nil, err
	}
	items := first.Items
	for len(items) < first.Total {
		next, err := l.lib.MusicVideos(ctx, len(items), videosPageSize)
		if err != nil {
			return nil, err
		}
		if len(next.Items) == 0 {
			break
		}
		items = append(items, next.Items...)
	}
	return items, nil
}

// canPlayVideo: this platform and build play music videos
// (Env.Players.CanPlayVideo).
func (l *library) canPlayVideo() bool { return l.env.Players.CanPlayVideo() }

// videoTile is the tile of videos[i] (v0.2.0's videoTile): its page when one
// exists, the artist and length under the title and, where videos play, a
// play control and the video as the tile's menu target. Playing starts this
// video alone as the queue (shared/items/play.ts playVideo).
func (l *library) videoTile(videos []services.MusicVideo, i int, canPlay bool) kit.CoverItem {
	v := videos[i]
	dur := ""
	if v.DurationMs > 0 {
		dur = i18n.FormatDuration(time.Duration(v.DurationMs) * time.Millisecond)
	}
	tile := kit.CoverItem{
		Key:      v.ID,
		Title:    v.Name,
		Subtitle: i18n.Meta(v.Artist, dur),
		Art:      v.Art.Medium,
		Video:    true,
		Explicit: v.Explicit,
	}
	id := v.CatalogID
	if id == "" {
		id = v.ID
	}
	l.openTo(&tile, "/music-video/"+id)
	if canPlay {
		item := kit.MusicVideoItem(v)
		tile.Item = &item
		tile.Play = &kit.CoverPlay{Label: v.Name, RunFrom: func(opener ui.Element) {
			l.env.Queue.PlayVideos([]services.MusicVideo{v}, 0, func() { l.env.Video.OpenFrom(opener) })
		}}
	}
	return tile
}
