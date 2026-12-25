package replay

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The title line's geometry (DIPs). The year tabs are laid out by their text,
// so what they need is an estimate: All Time and each year's text at 14/500
// with the tab's padding and the list's gap. Above it they are a Select.
const (
	titleLineH   = 36
	titleLineGap = 24
	// titleW is room for the h1 beside the switcher.
	titleW = 96
	// tabAllW and tabYearW are the width of the All Time tab and of a year's.
	tabAllW  = 84
	tabYearW = 58
	// selectW is the period Select's trigger.
	selectW = 148
)

// headState is the title line's: its width.
type headState struct {
	line kit.WidthTracker
}

// tab is one period of the switcher.
type tab struct {
	id    string
	label string
}

// tabsOf are the switcher's periods: All Time, then the years newest first,
// as the index lists them. A year the route names that the index does not
// have is added in its place, so the switcher says where the page is.
func tabsOf(idx services.ReplayIndex, cur period) []tab {
	var out []tab
	has := false
	for _, p := range idx.Periods {
		switch p.Kind {
		case services.ReplayAllTime:
			label := p.Name
			if label == "" {
				label = i18n.T("All Time")
			}
			out = append(out, tab{allTimeID, label})
		case services.ReplayYear:
			label := p.Name
			if label == "" {
				label = strconv.Itoa(p.Year)
			}
			out = append(out, tab{yearID(p.Year), label})
			has = has || p.Year == cur.year
		}
	}
	if cur.kind == services.ReplayYear || cur.kind == services.ReplayMonth {
		if !has {
			at := len(out)
			for i, t := range out {
				if y := parsePeriod(t.id); y.kind == services.ReplayYear && y.year < cur.year {
					at = i
					break
				}
			}
			out = append(out[:at], append([]tab{{yearID(cur.year), strconv.Itoa(cur.year)}}, out[at:]...)...)
		}
	}
	return out
}

// fit reports whether the tabs fit a title line of width: the estimate leaves
// slack, so a wrong guess shows a Select and not a clipped strip.
func fit(tabs []tab, width float32) bool {
	if width <= 0 {
		return true // the first frame measures; the next chooses
	}
	need := float32(0)
	for _, t := range tabs {
		if t.id == allTimeID {
			need += tabAllW
		} else {
			need += tabYearW
		}
	}
	return need <= width-titleW-titleLineGap
}

// choose opens a period: the route changes, so Back returns to the last one.
func (r *replay) choose(id string) {
	r.env.Nav.Push(kit.ItemLink(services.Item{Kind: services.ItemReplay, ID: id}))
}

// titleLine is the h1 and the period switcher on one line: All Time and the
// years, as tabs where they fit and as a Select where they do not (a tiled
// window, a long history). With no tabs (nil) the line is the h1 alone, or
// while the index loads (loading) with a flat bar where the switcher will be.
func (r *replay) titleLine(tabs func() []tab, cur func() period, loading bool) {
	h := &r.head
	row := ui.Row().Key("line").Style(s.Width(s.Fill), s.MinHeight(titleLineH), s.Align(s.Center), s.Gap(titleLineGap), s.NoShrink(true))
	width := h.line.Track(row)
	row.Children(func() {
		theme.Text(i18n.T("Replay"), "page").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.NoShrink(true)).Role(ui.RoleHeading).Level(1)
		ui.Row().Key("switcher").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center)).Children(func() {
			if tabs == nil {
				if loading {
					kit.Bar(260, 24)
				}
				return
			}
			ui.Show(func() bool { return fit(tabs(), width()) }, func() {
				r.yearTabs(tabs, cur)
			}, func() {
				r.periodSelect(tabs, cur)
			})
		})
	})
}

// yearTabs is the switcher as one tab list. The tabs are made anew when the
// periods change; a click chooses the period (the route changes), and the
// route moving (Back) moves the chosen tab.
func (r *replay) yearTabs(tabs func() []tab, cur func() period) {
	ui.DynamicOn(func() string {
		var b strings.Builder
		for _, t := range tabs() {
			b.WriteString(t.label)
			b.WriteByte(0)
		}
		return b.String()
	}, func(string) {
		at := func() int {
			want := cur().yearly().id()
			for i, t := range tabs() {
				if t.id == want {
					return i
				}
			}
			return 0
		}
		var labels []string
		for _, t := range ui.Untrack(tabs) {
			labels = append(labels, t.label)
		}
		chosen := ui.NewSignal(ui.Untrack(at))
		ui.Watch(at, func(i, _ int) { chosen.Set(i) })
		kit.Tabs(chosen, labels, kit.TabsOpts{Line: true, A11yLabel: i18n.T("Period")}).Key("years")
		ui.Watch(chosen.Get, func(i, _ int) {
			if ts := tabs(); i >= 0 && i < len(ts) && ts[i].id != cur().yearly().id() {
				r.choose(ts[i].id)
			}
		})
	})
}

// periodSelect is the switcher as a drop-down, for a line too narrow for the
// tabs.
func (r *replay) periodSelect(tabs func() []tab, cur func() period) {
	items := ui.NewMemoFunc(func() []kit.SelectItem {
		ts := tabs()
		out := make([]kit.SelectItem, len(ts))
		for i, t := range ts {
			out[i] = kit.SelectOption(t.id, t.label)
		}
		return out
	}, slices.Equal[[]kit.SelectItem])
	at := func() string { return cur().yearly().id() }
	pick := ui.NewSignal(ui.Untrack(at))
	ui.Watch(at, func(id, _ string) { pick.Set(id) })
	kit.Select(pick, items, kit.SelectOpts{Small: true, A11yLabel: i18n.T("Period"), Width: selectW}).Key("period")
	ui.Watch(pick.Get, func(id, _ string) {
		if id != at() {
			r.choose(id)
		}
	})
}

// monthsOf is a year's months for the tabs: every month of the calendar, with
// Apple's note where it has no Replay to show.
func monthsOf(year int, list []services.ReplayPeriod) (reasons []string) {
	reasons = make([]string, 12)
	found := make([]bool, 12)
	for _, p := range list {
		if p.Month >= 1 && p.Month <= 12 {
			reasons[p.Month-1] = p.Note
			found[p.Month-1] = true
		}
	}
	for i := range reasons {
		if !found[i] {
			reasons[i] = i18n.T("No Replay for this month")
		}
	}
	return reasons
}

// monthRow is the months of the chosen year under the title line: the whole
// year, then each month by its short name. A month Apple has nothing to show
// for is disabled, with Apple's sentence as its tooltip. It is made anew when
// the year or what Apple has for its months changes.
func (r *replay) monthRow(d *pageData) {
	months := store.QueryFunc(r.env.Queries, func() store.Key { return keyMonths(d.cur.Get().year) },
		func(ctx context.Context, k store.Key) ([]services.ReplayPeriod, error) {
			return r.api.Months(ctx, k[len(k)-1].(int))
		}, store.Options{Stale: stale})
	type monthsKey struct {
		year       int
		loading    bool
		inProgress bool
		reasons    string
	}
	key := func() monthsKey {
		year := d.cur.Get().year
		res := months.Get()
		k := monthsKey{year: year, loading: !res.HasData && res.Err == nil, inProgress: inProgress(d.idx.Get().Data, year)}
		if res.HasData {
			k.reasons = strings.Join(monthsOf(year, res.Data), "\x00")
		}
		return k
	}
	row := ui.Row().Key("months").Style(s.MinHeight(titleLineH), s.Align(s.Center), s.NoShrink(true), s.Margin(2, 0, 0, 0))
	row.Children(func() {
		ui.DynamicOn(key, func(k monthsKey) {
			if k.loading {
				kit.Bar(420, 24)
				return
			}
			whole := i18n.T("Whole Year")
			if k.inProgress {
				whole = i18n.T("Year So Far")
			}
			labels := []string{whole}
			for m := time.January; m <= time.December; m++ {
				labels = append(labels, i18n.ShortMonth(m))
			}
			var reasons []string
			if k.reasons != "" {
				reasons = append([]string{""}, strings.Split(k.reasons, "\x00")...)
			}
			at := func() int {
				if c := d.cur.Get(); c.kind == services.ReplayMonth {
					return c.month
				}
				return 0
			}
			chosen := ui.NewSignal(ui.Untrack(at))
			ui.Watch(at, func(m, _ int) { chosen.Set(m) })
			kit.Tabs(chosen, labels, kit.TabsOpts{Line: true, A11yLabel: i18n.T("Month"), Reasons: reasons}).Key("month-tabs")
			ui.Watch(chosen.Get, func(m, _ int) {
				if m == at() {
					return
				}
				if m == 0 {
					r.choose(yearID(k.year))
				} else {
					r.choose(monthID(k.year, m))
				}
			})
		})
	})
}

// periodName is a period's name as a line says it: Apple's own for All Time
// and a year, a month with its year ("November 2025"). Where Apple sent no
// name the period's own numbers stand in.
func periodName(p services.ReplayPeriod) string {
	switch p.Kind {
	case services.ReplayAllTime:
		if p.Name != "" {
			return p.Name
		}
		return i18n.T("All Time")
	case services.ReplayMonth:
		month := p.Name
		if month == "" {
			month = i18n.MonthName(time.Month(p.Month))
		}
		return i18n.T("{month} {year}", "month", month, "year", strconv.Itoa(p.Year))
	}
	if p.Name != "" {
		return p.Name
	}
	return strconv.Itoa(p.Year)
}

// nameOf is the name of the period the page is at, from the index where it
// lists it.
func (r *replay) nameOf(cur period, idx services.ReplayIndex) string {
	p := services.ReplayPeriod{ID: cur.id(), Kind: cur.kind, Year: cur.year, Month: cur.month}
	if cur.kind != services.ReplayMonth {
		for _, q := range idx.Periods {
			if q.ID == p.ID {
				p.Name = q.Name
			}
		}
	}
	return periodName(p)
}

// minutesText is "52,340 minutes" ("" for none).
func minutesText(n int) string {
	if n <= 0 {
		return ""
	}
	return i18n.T("{n, plural, one {# minute} other {# minutes}}", "n", n)
}

// countText is how many songs, artists, albums or genres there are ("" for
// none).
func countText(n int, kind string) string {
	if n <= 0 {
		return ""
	}
	switch kind {
	case services.ReplaySongs:
		return i18n.SongCount(n)
	case services.ReplayArtists:
		return i18n.T("{n, plural, one {# artist} other {# artists}}", "n", n)
	case services.ReplayGenres:
		return i18n.T("{n, plural, one {# genre} other {# genres}}", "n", n)
	}
	return i18n.T("{n, plural, one {# album} other {# albums}}", "n", n)
}
