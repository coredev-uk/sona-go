package library

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The ages Recently added is filed under, newest first.
const (
	bucketToday = iota
	bucketWeek
	bucketMonth
	bucketEarlier
	recentBuckets
)

// recentGroup is a run of the list added in one age: items start to
// start+count.
type recentGroup struct{ bucket, start, count int }

// recentGrid is the state of one group's cover grid.
type recentGrid struct {
	st    kit.CoverState
	menus *kit.ActionMenus
}

// recentPage is the Recently added page's state that lasts between visits.
type recentPage struct {
	kit.PageFrame
	// cover holds the pager.
	cover coverList
	grids [recentBuckets]recentGrid
	// built is the tiles each group's grid built last (as start+1, end+1; 0
	// is none), which the pages fetched follow.
	built [recentBuckets][2]int
}

// recentBucket is the age an item added at ms (Unix milliseconds) is filed
// under: calendar days, as History counts them. An unknown date is Earlier.
func recentBucket(ms int64, now time.Time) int {
	if ms <= 0 {
		return bucketEarlier
	}
	switch ago := i18n.CalendarDays(time.UnixMilli(ms), now, time.Local); {
	case ago <= 0:
		return bucketToday
	case ago < 7:
		return bucketWeek
	case ago < 30:
		return bucketMonth
	}
	return bucketEarlier
}

func recentBucketLabel(b int) string {
	switch b {
	case bucketToday:
		return i18n.T("Today")
	case bucketWeek:
		return i18n.T("Past week")
	case bucketMonth:
		return i18n.T("Past month")
	}
	return i18n.T("Earlier")
}

func entryAdded(e *services.LibraryEntry) int64 {
	switch {
	case e.Album != nil:
		return e.Album.DateAdded
	case e.Playlist != nil:
		return e.Playlist.DateAdded
	}
	return 0
}

// groupsOf files the first page's entries (newest first) under their ages.
// What lies past the first page is older than all of it, so it joins the
// last group when that is Earlier, and is Earlier otherwise.
func groupsOf(items []services.LibraryEntry, total int, now time.Time) []recentGroup {
	var out []recentGroup
	for i := range items {
		b := recentBucket(entryAdded(&items[i]), now)
		if n := len(out); n > 0 {
			b = max(b, out[n-1].bucket) // newest first: an age never goes back
			if out[n-1].bucket == b {
				out[n-1].count++
				continue
			}
		}
		out = append(out, recentGroup{bucket: b, start: i, count: 1})
	}
	if rest := total - len(items); rest > 0 {
		if n := len(out); n > 0 && out[n-1].bucket == bucketEarlier {
			out[n-1].count += rest
		} else {
			out = append(out, recentGroup{bucket: bucketEarlier, start: len(items), count: rest})
		}
	}
	return out
}

// report records the tiles a group's grid built, and moves the pages
// fetched to cover every group's.
func (pg *recentPage) report(bucket, start, end int) {
	pg.built[bucket] = [2]int{start + 1, end + 1}
	lo, hi := math.MaxInt, 0
	for _, r := range pg.built {
		if r[0] > 0 {
			lo, hi = min(lo, r[0]-1), max(hi, r[1]-1)
		}
	}
	if lo == math.MaxInt {
		return
	}
	if next := [2]int{lo / pageSize, hi / pageSize}; next != pg.cover.rng.Peek() {
		pg.cover.rng.Set(next)
	}
}

// recentPage is RecentlyAddedPage: albums and playlists in the order they
// joined the library, newest first (no sort control), filed under the age
// they were added: Today, Past week, Past month, Earlier.
func (l *library) recentPage(r *ui.Route) {
	pg := &l.recent
	list := l.recentList()
	// The list's groups: worked out again only when the first page or the
	// size of the list changes.
	groups := ui.NewMemoFunc(func() []recentGroup {
		return groupsOf(list.First(), list.Total(), time.Now())
	}, slices.Equal)

	subline := func() string {
		if list.Total() > 0 && !list.Pending() {
			// translators: {0} is the number of albums and playlists listed.
			return i18n.T("{0, plural, one {# album or playlist} other {# albums and playlists}}", "0", list.Total())
		}
		return ""
	}
	pg.Scroll(func() string { return "recent" }, func(pane *kit.Pane, _ func() float32) {
		l.pageHead(headOpts{title: i18n.T("Recently Added"), count: subline})
		l.gate(gateOpts{
			total: list.Total, pending: list.Pending, err: list.Err, retry: list.Retry, retrying: list.Retrying,
			kind: kindRecent, frame: kit.FrameCovers,
			empty: i18n.T("Albums and playlists you add in Apple Music appear here, newest first."),
		}, func() {
			ui.Show(list.Pending, func() {
				ui.Row().Key("loading-head").Style(style.Height(22), style.Align(style.Center), style.Margin(0, 0, 16, 0)).Children(func() {
					kit.Skeleton(96, 16)
				})
				coverGrid(l, &pg.cover, pane, list, i18n.T("Recently Added"), l.entryTile())
			}, func() {
				l.recentGroups(pane, list, groups)
			})
		})
	})
}

// recentGroups are the page's groups, each a heading over its own cover grid.
func (l *library) recentGroups(pane *kit.Pane, list *listView[services.LibraryEntry], groups *ui.Memo[[]recentGroup]) {
	pg := &l.recent
	tile := l.entryTile()
	ui.For(groups.Get, func(g recentGroup) int { return g.bucket }, func(g recentGroup) {
		grid := &pg.grids[g.bucket]
		label := recentBucketLabel(g.bucket)
		start := g.start
		ui.OnCleanup(func() { pg.built[g.bucket] = [2]int{} })
		ui.Column().Key(g.bucket).Style(style.Width(style.Fill)).Role(ui.RoleGroup).Label(label).Children(func() {
			ui.Row().Key("heading").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12), style.Margin(0, 0, 16, 0)).Children(func() {
				theme.Text(label, "heading").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
				theme.Figures(i18n.FormatNumber(float64(g.count)), "sub").Style(style.TextColor(theme.C("ink-muted"))).Role(ui.RoleNone)
				ui.Box().Key("rule").Style(style.Grow(1), style.Height(1), style.Background(theme.C("line")))
			})
			l.restrictedList(func(restricted bool) {
				kit.CoverGrid(&grid.st, func() int { return g.count }, func(i int) *kit.CoverItem {
					e := list.At(start + i)
					if e == nil {
						return nil
					}
					t := tile(e)
					return &t
				}, kit.CoverGridOpts{
					CoverOpts: kit.CoverOpts{
						Label: i18n.T("Recently added, {when}", "when", label), Art: l.env.Art, Motion: l.env.Motion, Restricted: restricted,
						Menus: l.itemMenus(&grid.menus, &grid.st.Sel),
					},
					Pane:    pane,
					OnRange: func(s, e int) { pg.report(g.bucket, start+s, start+e) },
				})
			})
			ui.Show(func() bool {
				gs := groups.Get()
				return len(gs) > 0 && gs[len(gs)-1].bucket != g.bucket
			}, func() {
				ui.Box().Key("space").Style(style.Height(40))
			})
		})
	})
}

// keyRecentlyAdded is the prefix of the Recently added pages' keys: a sync
// of albums or playlists and a change to the playlist tree invalidate it.
var keyRecentlyAdded = store.Key{"library", "recently-added"}

// recentList is the recently added entries in pages of 200 (key `["library",
// "recently-added", page]`).
func (l *library) recentList() *listView[services.LibraryEntry] {
	return usePaged(l, noQuery, l.recent.cover.pages, func(_ none, n int) store.Key {
		return append(slices.Clip(keyRecentlyAdded), n)
	}, func(ctx context.Context, _ none, off, lim int) (listPage[services.LibraryEntry], error) {
		p, err := l.lib.RecentlyAdded(ctx, off, lim)
		return listPage[services.LibraryEntry]{p.Items, p.Total}, err
	})
}

// entryTile is the tile of an entry: an album as in Albums, a playlist as in
// Playlists with "Playlist" for a subtitle when it has no curator. An entry
// of neither is an empty tile.
func (l *library) entryTile() func(e *services.LibraryEntry) kit.CoverItem {
	album, playlist := l.albumTile(), l.playlistTile()
	return func(e *services.LibraryEntry) kit.CoverItem {
		switch {
		case e.Album != nil:
			return album(e.Album)
		case e.Playlist != nil:
			tile := playlist(e.Playlist)
			if e.Playlist.Curator == "" {
				tile.Subtitle = i18n.T("Playlist")
			}
			return tile
		}
		return kit.CoverItem{}
	}
}
