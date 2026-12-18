package library

import (
	"context"
	"reflect"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// historyPageDays is the days loaded at first, and added by "Show earlier
// days".
const historyPageDays = 30

// historyAppleStale is how long a history that lacks (part of) Apple's list
// counts as fresh when the page is opened again.
const historyAppleStale = time.Minute

// historyDay is the view state of one day's list.
type historyDay struct {
	list  kit.TrackListState
	menus *kit.ActionMenus
}

// historyShown is the last result of any days value: it keeps showing while
// the next key loads.
type historyShown struct {
	data services.ListeningHistory
	// id tells a new result from the one shown (a fetch makes a new slice).
	id uintptr
	// arrived is when data arrived: day labels are relative to it.
	arrived time.Time
	groups  []historyGroup
	// rows point into groups: the page's days, which a list of days follows
	// by identity.
	rows []*historyGroup
}

// historyPage is the History page's state that lasts between visits.
type historyPage struct {
	kit.PageFrame
	// days is how many days are asked for.
	days *ui.Signal[int]
	// shown is the last result: nil until the first one.
	shown *historyShown
	lists map[int64]*historyDay
	// skeleton is the loading rows' list state.
	skeleton kit.TrackListState
}

// historyKey is `["library", "recent", "history", days]`: under the recent
// prefix, so a new song refreshes it.
func historyKey(days int) store.Key {
	return append(append(store.Key(nil), store.KeyLibraryRecent...), "history", days)
}

// historyPage is HistoryPage: what the account played, newest first and
// grouped by day: plays on this computer with Apple's recently played from
// the account's other devices merged in by Go (LibraryService.History).
func (l *library) historyPage(r *ui.Route) {
	pg := &l.history
	out := ui.NewMemo(l.signedOut)
	// res is the history of the days asked for. Apple unreachable (for some
	// or all of its list) is not kept forever: the page asks again when it is
	// next opened, or at once with Try again.
	res := ui.NewMemoFunc(func() store.Result[services.ListeningHistory] {
		days := pg.days.Get()
		stale := store.Forever // refreshed by ["library","recent"] when a new song plays
		if sh := pg.shown; sh != nil && !sh.data.Apple && !out.Get() {
			stale = historyAppleStale
		}
		return store.Use(l.env.Queries, historyKey(days), func(ctx context.Context) (services.ListeningHistory, error) {
			return l.lib.History(ctx, days)
		}, store.Options{Stale: stale})
	}, nil)
	shown := ui.NewMemo(func() *historyShown {
		if r := res.Get(); r.HasData {
			d := r.Data
			if id, sh := reflect.ValueOf(d.Days).Pointer(), pg.shown; sh == nil || id != sh.id || len(d.Days) != len(sh.data.Days) || d.Apple != sh.data.Apple {
				groups := historyGroups(d)
				sh := &historyShown{data: d, id: id, arrived: time.Now(), groups: groups, rows: make([]*historyGroup, len(groups))}
				for i := range groups {
					sh.rows[i] = &groups[i]
				}
				pg.shown = sh
			}
		}
		return pg.shown
	})
	appleMissing := func() bool {
		sh := shown.Get()
		return sh != nil && !sh.data.Apple && !out.Get()
	}

	subline := func() string {
		switch sh := shown.Get(); {
		case sh == nil:
			return ""
		case sh.data.Apple:
			return i18n.T("On this computer and your other devices")
		case out.Get():
			return i18n.T("On this computer")
		}
		return i18n.T("Apple Music couldn't be reached for all of your other devices, so some plays may be missing")
	}

	pg.Scroll(func() string { return "history" }, func(*kit.Pane, func() float32) {
		l.pageHead(headOpts{title: i18n.T("History"), note: subline, noteAction: func() {
			ui.Show(appleMissing, func() { l.historyRetry(res) })
		}})
		choose(
			branch{func() bool { return res.Get().Err != nil && shown.Get() == nil }, func() {
				kit.QueryError(l.env.Queries, i18n.T("Couldn't read your listening history"), res.Get, historyKey(pg.days.Peek()))
			}},
			branch{func() bool { return shown.Get() == nil }, l.historySkeleton},
			branch{func() bool { return len(shown.Get().groups) == 0 }, func() {
				ui.Show(out.Get, func() {
					kit.EmptyState(i18n.T("Nothing played on this computer yet"),
						i18n.T("Songs you play in Sona are listed here by day. Sign in to add what you play on your other devices."),
						kit.EmptyOpts{Action: l.signIn()})
				}, func() {
					kit.EmptyState(i18n.T("Nothing played yet"),
						i18n.T("Songs you play here or in any Apple Music app are listed here by day."), kit.EmptyOpts{})
				})
			}},
			branch{nil, func() {
				ui.For(func() []*historyGroup { return shown.Get().rows }, func(g *historyGroup) int64 { return g.day }, func(g *historyGroup) {
					l.historySection(pg, g, shown.Peek().arrived)
				})
				l.historyFooter(pg, shown, res)
			}},
		)
	})
}

// historyRetry is the Try again beside the note that Apple Music could not
// be reached: it asks for the history again.
func (l *library) historyRetry(res *ui.Memo[store.Result[services.ListeningHistory]]) {
	retrying := func() bool { return res.Get().Fetching }
	kit.Button(func() string {
		if retrying() {
			return i18n.T("Retrying…")
		}
		return i18n.T("Try again")
	}, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Disabled: retrying}).Key("history-retry").OnClick(func() {
		l.env.Queries.Invalidate(historyKey(l.history.days.Peek()))
	})
}

// The timeline: the day's heading and counts in a rail on the left, a 1px
// line down its right edge with a dot at the heading, the day's songs to
// the right of the line.
const (
	timelineRail = 168
	timelineGap  = 24
)

// timelineDay builds one day of the timeline, a group named label: rail builds into the left
// column, songs into the right one.
func (l *library) timelineDay(key any, label string, rail, songs func()) {
	ui.Row().Key(key).Style(s.Width(s.Fill), s.Align(s.Stretch)).Role(ui.RoleGroup).Label(label).Children(func() {
		ui.Column().Key("rail").Style(s.Width(timelineRail), s.NoShrink(true), s.Padding(4, 20, 0, 0), s.BorderColor(theme.C("line")), s.BorderWidth(0, 1, 0, 0)).Children(func() {
			ui.Box().Key("dot").Style(s.Position(s.Absolute), s.Top(11), s.Right(-4), s.Radius(3.5), s.Background(theme.C("ink-faint")), s.Width(7), s.Height(7))
			rail()
		})
		ui.Column().Key("songs").Style(s.Grow(1), s.MinWidth(0), s.Padding(0, 0, 40, timelineGap)).Children(songs)
	})
}

// historySkeleton is the loading placeholder: a day's rail and 16 rows.
func (l *library) historySkeleton() {
	ui.Column().Key("history-loading").Role(ui.RoleStatus).Label(i18n.T("Loading your listening history")).Children(func() {
		l.timelineDay("day", i18n.T("History"), func() {
			kit.Skeleton(96, 16)
			kit.Skeleton(64, 12).Style(s.Margin(8, 0, 0, 0))
		}, func() {
			kit.TrackList(&l.history.skeleton, func() int { return skeletonRows }, func(int) *services.Song { return nil }, kit.TrackListOpts{
				Label: i18n.T("History"), Columns: historyColumns,
			})
		})
	})
}

var historyColumns = kit.TrackColumns{RowNumbers: true, Artwork: true, Artist: true, Album: true}

// historyCounts are the lines under a day's heading in the rail: "12
// songs, 15 plays" (the play count only when songs repeated), and how many
// came from other devices.
func historyCounts(g *historyGroup) (songs, elsewhere string) {
	n := len(g.songs)
	songs = i18n.SongCount(n)
	if g.plays > n {
		songs = i18n.T("{songs, plural, one {# song} other {# songs}}, {plays, plural, one {# play} other {# plays}}", "songs", n, "plays", g.plays)
	}
	if g.day != 0 && g.elsewhere > 0 {
		elsewhere = i18n.T("{elsewhere} from other devices", "elsewhere", i18n.FormatNumber(float64(g.elsewhere)))
	}
	return songs, elsewhere
}

// historySection is one day on the timeline: its heading and counts in the
// rail, and its songs. arrived is when the history was read, which the
// heading counts the days from.
func (l *library) historySection(pg *historyPage, g *historyGroup, arrived time.Time) {
	label := dayLabel(g.day, arrived, time.Local)
	st := pg.lists[g.day]
	if st == nil {
		if pg.lists == nil {
			pg.lists = map[int64]*historyDay{}
		}
		st = &historyDay{}
		pg.lists[g.day] = st
	}
	songs := g.songs
	counts, elsewhere := historyCounts(g)
	l.timelineDay(g.day, label, func() {
		theme.Text(label, "heading").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
		theme.Figures(counts, "meta").Style(s.TextColor(theme.C("ink-muted")), s.Margin(2, 0, 0, 0))
		if elsewhere != "" {
			theme.Figures(elsewhere, "meta").Style(s.TextColor(theme.C("ink-faint")))
		}
	}, func() {
		l.restrictedList(func(restricted bool) {
			opts := l.env.TrackOpts(l.itemMenus(&st.menus, &st.list.Sel), restricted)
			opts.Label = i18n.T("Played {label}", "label", label)
			opts.Columns = historyColumns
			opts.OnPlay = func(i int) { l.env.Queue.PlaySongs(songs, i, services.PlayFrom{ID: i18n.T("History")}) }
			kit.TrackList(&st.list, func() int { return len(songs) }, func(i int) *services.Song { return &songs[i] }, opts)
		})
	})
}

// historyFooter is "Show earlier days", or the retention note once Go has
// nothing older.
func (l *library) historyFooter(pg *historyPage, shown *ui.Memo[*historyShown], res *ui.Memo[store.Result[services.ListeningHistory]]) {
	ui.Row().Key("history-footer").Style(s.Align(s.Center), s.Gap(16), s.Padding(0, 0, 0, timelineRail+timelineGap), s.Margin(8, 0, 0, 0)).Children(func() {
		ui.Show(func() bool { return !shown.Get().data.More }, func() {
			theme.Text(i18n.T("Plays on this computer are kept for a year."), "meta").Style(s.TextColor(theme.C("ink-faint")))
		}, func() {
			// A new key has no data until it arrives: the page keeps the last
			// result and this button says so.
			loading := func() bool { return res.Get().Fetching }
			kit.Button(func() string {
				if loading() {
					return i18n.T("Loading…")
				}
				return i18n.T("Show earlier days")
			}, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: loading}).Key("history-more").OnClick(func() {
				if r := res.Peek(); r.Err != nil && !r.HasData {
					l.env.Queries.Invalidate(historyKey(pg.days.Peek())) // the longer list failed: ask again
				} else {
					pg.days.Set(pg.days.Peek() + historyPageDays)
				}
			})
		})
	})
}
