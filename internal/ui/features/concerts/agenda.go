package concerts

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The agenda's geometry (DIPs): a day's date column, and a day of the strip.
const (
	stubWidth = 64
	cellMax   = 72
	cellDots  = 3
)

// viewKey is what a listing's grouped form depends on: the listing (what it
// was asked, when it was fetched, how long it is and where it starts and
// ends), the day the strip starts from, and the language the days are
// written in.
type viewKey struct {
	filter      string
	yours       bool
	fetched     int64
	n           int
	first, last string
	from, to    string
	locale      string
}

// agendaView is the listing as the page draws it: the shows by month and day,
// and the strip of the coming days over them. It is made when the listing
// changes, not in every frame.
type agendaView struct {
	key    viewKey
	months []monthGroup
	strip  []stripDay
}

// viewOf is the view of the shown shows, the one before when nothing it
// depends on changed. first is the strip's first day, to the range's last
// day ("" for no end).
func (s *concerts) viewOf(shown []services.Concert, filterKey string, onlyYours bool, fetched int64, first time.Time, to string) *agendaView {
	k := viewKey{
		filter: filterKey, yours: onlyYours, fetched: fetched, n: len(shown),
		from: isoDay(first), to: to, locale: i18n.Locales()[0],
	}
	if n := len(shown); n > 0 {
		k.first, k.last = shown[0].ID, shown[n-1].ID
	}
	v := &s.page.view
	if v.months != nil && v.key == k {
		return v
	}
	v.key, v.months = k, groupShows(shown)
	v.strip = comingDays(first, to, v.months)
	return v
}

// stripFrom is the strip's first day: today, or the first day of a range
// that starts later.
func stripFrom(now time.Time, rng dayRange, hasRange bool) time.Time {
	first := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if hasRange && rng.from > isoDay(first) {
		if d, ok := parseDay(rng.from); ok {
			first = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, now.Location())
		}
	}
	return first
}

// stripTo is the strip's last day: the range's, "" for none.
func stripTo(rng dayRange, hasRange bool) string {
	if hasRange {
		return rng.to
	}
	return ""
}

// jump is a day of the strip chosen: the agenda scrolls to the day and the
// focus lands on its first control.
func (s *concerts) jump(d stripDay) {
	pg := &s.page
	if blk, ok := pg.days[d.day]; ok {
		blk.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Start})
	}
	if at, ok := pg.rov.firstStop(d.row, d.count); ok {
		pg.rov.focus(at)
	}
}

// strip is the coming days as a row of cells, the weekday over the day
// number: a day with shows is a button that jumps to it in the agenda, and
// says how many with dots (three at most), a day without is dim and inert.
// The cells are one Tab stop; the arrows move along them.
func (s *concerts) strip(days []stripDay) {
	ui.Row().Key("days").Style(style.Width(style.Fill), style.Gap(4)).FocusGroup(ui.Horizontal).
		Role(ui.RoleGroup).Label(i18n.T("Coming days")).Children(func() {
		for _, d := range days {
			s.cell(d)
		}
	})
}

// cell is a day of the strip.
func (s *concerts) cell(d stripDay) {
	on := d.count > 0
	var e ui.Element
	if on {
		e = ui.ButtonBase().Key(d.day).Label(d.label).Style(style.Hover(style.Background(theme.C("hover"))), theme.FadeStyle("feedback"))
	} else {
		e = ui.Box().Key(d.day).Role(ui.RoleNone)
	}
	e.Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MaxWidth(cellMax), style.Radius(theme.Current().Radius["md"]))
	e.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(6, 0)).Children(func() {
			if on {
				figures(d.weekday, "meta", "ink-muted").Style(style.SingleLine(true))
				figures(d.num, "heading", "ink").Style(style.SingleLine(true))
			} else {
				figures(d.weekday, "meta", "ink-faint").Style(style.SingleLine(true))
				figures(d.num, "heading", "ink-faint").Style(style.FontWeight(400), style.SingleLine(true))
			}
			ui.Row().Style(style.Gap(3), style.Height(4), style.Margin(4, 0, 0, 0)).Children(func() {
				for range min(d.count, cellDots) {
					ui.Box().Style(style.Width(4), style.Height(4), style.Radius(2), style.Background(theme.C("ink"))).Role(ui.RoleNone)
				}
			})
		})
	})
	if on {
		kit.TooltipDescribed(e, d.label, "")
		e.OnClick(func() { s.jump(d) })
	}
}

// agenda is the shows by month, then by the venue's day: each day a ticket
// stub, its weekday over its number, a rule, and that day's rows. The whole
// list is one Tab stop (roving.go). loading is whether the shows are the last
// filters' while the next ones load: the list is Busy. more is whether Apple
// has more shows than the list holds, which leaves its last month's count
// out, as it may be short. top is the space above the list.
func (s *concerts) agenda(v *agendaView, loading, more bool, top float32) {
	pg := &s.page
	rov := &pg.rov
	rov.reset()
	pg.days = map[string]ui.Element{}
	list := ui.Column().Key("agenda").FocusGroup(ui.Horizontal | ui.Vertical).Busy(loading).Style(style.Margin(top, 0, 0, 0))
	list.Children(func() {
		for i, m := range v.months {
			sec := ui.Column().Key(m.key).Role(ui.RoleGroup).Label(m.title)
			if i > 0 {
				sec.Style(style.Margin(48, 0, 0, 0))
			}
			sec.Children(func() {
				ui.Row().Style(style.Align(style.Baseline), style.Gap(8), style.Margin(0, 0, 8, 0)).Children(func() {
					text(m.title, "title", "ink").Style(style.SingleLine(true)).Role(ui.RoleHeading).Level(2)
					if !more || i < len(v.months)-1 {
						text("·", "secondary", "ink-faint").Role(ui.RoleNone)
						text(m.counted, "secondary", "ink-muted").Style(style.SingleLine(true))
					}
				})
				for _, day := range m.days {
					s.dayBlock(day, rov)
				}
			})
		}
	})
	rov.keys(list)
}

// dayBlock is a day: the stub (weekday over the day number), a 1px rule, and
// the day's shows as rows.
func (s *concerts) dayBlock(day dayGroup, rov *roving) {
	blk := ui.Row().Key(day.day).Style(style.Width(style.Fill), style.Align(style.Stretch), style.Padding(4, 0))
	s.page.days[day.day] = blk
	blk.Children(func() {
		ui.Column().Key("date").Style(style.Width(stubWidth), style.NoShrink(true), style.Padding(10, 0, 0, 0)).Children(func() {
			figures(day.weekday, "meta", "ink-muted").Style(style.SingleLine(true))
			figures(day.number, "display", "ink").Style(style.SingleLine(true))
		})
		rule(0)
		ui.Column().Key("rows").Style(style.Grow(1), style.MinWidth(0), style.Margin(0, 0, 0, 8)).Role(ui.RoleList).Label(day.long).Children(func() {
			for i, con := range day.shows {
				concertRow(s.env, con, rowOpts{facts: &day.facts[i], rov: rov, row: rov.row()})
			}
		})
	})
}
