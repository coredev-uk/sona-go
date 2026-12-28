package newreleases

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// recentDays is how long a release counts as this week's.
const recentDays = 7

// group is a run of the list under one heading: releases still to come, those
// out in the last week, and the rest.
type group struct {
	id    string
	title string
	items []services.NewRelease
}

// groupsOf sorts a list (newest first, as Go sends it) into its groups, the
// ones not out yet soonest first; a group with nothing in it is left out.
func groupsOf(items []services.NewRelease, now time.Time) []group {
	soon := group{id: "soon", title: i18n.T("Coming soon")}
	week := group{id: "week", title: i18n.T("This week")}
	earlier := group{id: "earlier", title: i18n.T("Earlier")}
	for _, r := range items {
		at := r.Album.ReleaseAt
		if at == 0 {
			at = r.FoundAt // a year alone: when Sona found it
		}
		switch {
		case r.Album.Prerelease:
			soon.items = append(soon.items, r)
		case now.Sub(time.UnixMilli(at)) < recentDays*24*time.Hour:
			week.items = append(week.items, r)
		default:
			earlier.items = append(earlier.items, r)
		}
	}
	slices.Reverse(soon.items)
	var out []group
	for _, g := range []group{soon, week, earlier} {
		if len(g.items) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Which state the page shows.
const (
	stateError = iota
	stateLoading
	stateOff
	stateEmpty
	stateList
)

// releasesQuery is the list, followed.
func (n *newReleases) releasesQuery() *ui.Memo[store.Result[services.NewReleases]] {
	return ui.NewMemoFunc(func() store.Result[services.NewReleases] {
		return store.UseNewReleases(n.env.Queries, n.env.Core)
	}, nil)
}

// releasesPage is the page: the header (title, what it lists and when it was
// last checked, Mark all as read and Clear), then the releases under their
// headings, or the state that says why there are none.
func (n *newReleases) releasesPage(_ *ui.Route) {
	list := n.releasesQuery()
	settings := ui.NewMemoFunc(func() store.Result[config.Settings] {
		return store.UseSettings(n.env.Queries, n.env.Core)
	}, nil)
	on := func() bool {
		st := settings.Get()
		return st.HasData && st.Data.ArtistTracker.Enabled
	}
	state := ui.NewMemo(func() int {
		l, st := list.Get(), settings.Get()
		switch {
		case l.Err != nil && !l.HasData:
			return stateError
		case !l.HasData || !st.HasData:
			return stateLoading
		case len(l.Data.Items) == 0 && !on():
			return stateOff
		case len(l.Data.Items) == 0:
			return stateEmpty
		}
		return stateList
	})
	groups := ui.NewMemoFunc(func() []group { return groupsOf(list.Get().Data.Items, n.now()) }, nil)

	n.page.Scroll(func() string { return path }, func(_ *kit.Pane, _ func() float32) {
		n.header(list, on)
		ui.DynamicOn(state.Get, func(k int) {
			switch k {
			case stateError:
				kit.ErrorBlock(i18n.T("Couldn't load the new releases"), func() error { return list.Get().Err }, kit.ErrorBlockOpts{
					OnRetry:  func() { n.env.Queries.Invalidate(store.KeyNewReleases) },
					Retrying: func() bool { return list.Get().Fetching },
				})
			case stateLoading:
				skeleton()
			case stateOff:
				kit.EmptyState(i18n.T("Release tracking is off"),
					i18n.T("Turn on “Track new releases from favourite artists” in Settings, and the new albums, EPs and singles of the artists you favourite will be listed here and on For You."),
					kit.EmptyOpts{Action: &kit.EmptyAction{Label: i18n.T("Open Settings"), Run: func() { n.env.Nav.Push(settingsPath) }}})
			case stateEmpty:
				kit.EmptyState(i18n.T("Nothing new yet"),
					i18n.T("Sona looks about once a day. When an artist you've favourited puts something out, it shows up here and on For You."),
					kit.EmptyOpts{})
			default:
				n.releases(&n.list, groups, true)
			}
		})
	})
}

// header is the title with its two actions beside it, and under them what
// the list holds and how old the last check is.
func (n *newReleases) header(list *ui.Memo[store.Result[services.NewReleases]], on func() bool) {
	subline := func() string {
		l := list.Get()
		r, known, tracking, now := l.Data, l.HasData, on(), n.now()
		line := i18n.T("From the artists you've favourited")
		switch {
		case !known:
			return ""
		case !tracking && len(r.Items) == 0:
			return "" // the empty state says so
		case !tracking:
			return i18n.T("Release tracking is off")
		case r.CheckedAt > 0:
			return line + " · " + i18n.T("Checked {when}", "when", i18n.RelativeTime(time.UnixMilli(r.CheckedAt), now))
		}
		return line + " · " + i18n.T("Not checked yet")
	}
	ui.Column().Key("header").Style(s.Margin(0, 0, 24, 0), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(16)).Children(func() {
			theme.Text(shelfTitle(), "display").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.MinWidth(0), s.Shrink(1)).
				Role(ui.RoleHeading).Level(1)
			ui.Show(func() bool { return len(list.Get().Data.Items) > 0 }, func() {
				kit.Button(i18n.T("Mark all as read"), kit.ButtonOpts{
					Variant: kit.Outline, Size: kit.SizeSM, Icon: "check",
					Disabled: func() bool { return list.Get().Data.Unread == 0 },
				}).Key("read-all").OnClick(func() {
					n.do(func(a api) error { return a.MarkAllRead(context.Background()) })
				})
				kit.Button(i18n.T("Clear list"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "trash"}).Key("clear").OnClick(func() {
					n.do(func(a api) error { return a.Clear(context.Background()) })
				})
			})
		})
		ui.Show(func() bool { return subline() != "" }, func() {
			theme.Text(subline, "secondary").Style(s.TextColor(theme.C("ink-muted")), s.Margin(4, 0, 0, 0))
		})
	})
}

// skeleton is the list's frame while it loads: a heading and three rows at
// their height, flat bars.
func skeleton() ui.Element {
	e := ui.Column().Key("skeleton").Role(ui.RoleStatus).Label(i18n.T("Loading"))
	e.Children(func() {
		kit.Skeleton(120, 20).Key("heading").Style(s.Margin(0, 0, 12, 0))
		for i := range 3 {
			ui.Row().Key(i).Style(s.Height(rowH), s.Padding(0, rowPadX, 0, rowPadX), s.Gap(rowGap), s.Align(s.Center)).Children(func() {
				ui.Box().Key("dot").Style(s.Width(dotSlot), s.Height(1))
				kit.Skeleton(cover, cover).Key("art")
				ui.Column().Key("text").Style(s.Grow(1), s.Gap(8)).Children(func() {
					kit.Skeleton(220, 16).Key("a")
					kit.Skeleton(140, 12).Key("b")
				})
			})
		}
	})
	return e
}
