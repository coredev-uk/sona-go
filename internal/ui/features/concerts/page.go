package concerts

import (
	"reflect"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// anyChoice stands for no filter in a select: a select holds no empty value.
const anyChoice = "any"

// dayFormat is how the date fields are written and read: "2026-11-14", the
// URL's own form.
const dayFormat = "2006-01-02"

// day is text as a calendar day; false when it is none.
func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(dayFormat, s)
	return t, err == nil
}

// validDay is whether s is a day within lo and hi (either may be ""):
// the field's own check that a native date input's min and max made.
func validDay(s, lo, hi string) bool {
	if _, ok := parseDay(s); !ok {
		return false
	}
	return (lo == "" || s >= lo) && (hi == "" || s <= hi)
}

// pageView is what the page shows of the listing: the page (the last one
// kept while a changed filter loads), whether it is that kept one, whether
// there is only a failure, and where concerts are looked for.
type pageView struct {
	page        *services.ConcertsPage
	placeholder bool
	failed      bool
	loc         *services.ConcertLocation
}

// concertsPage is ConcertsPage: the header with the location button, the
// filters, and the agenda, in one scroll container. The filters are the
// route's query, which the page follows.
func (s *concerts) concertsPage(r *ui.Route) {
	pg := &s.page
	p := ui.NewMemo(func() params { return paramsOf(r) })
	now := s.today()
	type ranged struct {
		rng dayRange
		has bool
	}
	rg := ui.NewMemo(func() ranged { rng, has := rangeFor(p.Get(), now); return ranged{rng, has} })
	filterKey := ui.NewMemo(func() string { g := rg.Get(); return g.rng.from + "|" + g.rng.to + "|" + p.Get().genre })
	limit := ui.NewMemo(func() int {
		if m := pg.more.Get(); m.key == filterKey.Get() {
			return m.limit
		}
		return pageSize
	})
	q := ui.NewMemoFunc(func() store.Result[services.ConcertsPage] {
		g := rg.Get()
		return s.concerts(requestOf(g.rng, g.has, p.Get().genre, limit.Get()))
	}, nil)
	fallback := ui.NewMemoFunc(func() store.Result[services.ConcertLocation] { return s.location() }, nil)
	// A change of filter keeps the list on screen until the new one
	// arrives, so the page never flashes empty between choices.
	view := ui.NewMemoFunc(func() pageView {
		res, fb := q.Get(), fallback.Get()
		var v pageView
		switch {
		case res.HasData:
			d := res.Data
			v.page, pg.prev = &d, &d
		case res.Err == nil && pg.prev != nil:
			v.page, v.placeholder = pg.prev, true
		}
		v.failed = res.Err != nil && !res.HasData
		switch {
		case v.page != nil:
			v.loc = &v.page.Location
		case fb.HasData:
			l := fb.Data
			v.loc = &l
		}
		return v
	}, func(a, b pageView) bool { return reflect.DeepEqual(a, b) })
	busyNow := func() bool { return q.Get().Fetching || view.Get().placeholder }

	yoursAvailable := ui.NewMemo(func() bool {
		v := view.Get()
		return account.HasAccount(s.authState()) && v.page != nil && v.page.YourArtists > 0
	})
	onlyYours := ui.NewMemo(func() bool { return p.Get().yours && yoursAvailable.Get() })
	shown := ui.NewMemoFunc(func() []services.Concert {
		v := view.Get()
		if v.page == nil {
			return nil
		}
		if !onlyYours.Get() {
			return v.page.Concerts
		}
		var out []services.Concert
		for _, con := range v.page.Concerts {
			if con.YourArtist {
				out = append(out, con)
			}
		}
		return out
	}, func(a, b []services.Concert) bool { return reflect.DeepEqual(a, b) })
	filtered := func() bool { return rg.Get().has || p.Get().genre != "" || onlyYours.Get() }

	// What a changed filter lists is read out when its listing arrives.
	type heard struct {
		has      bool
		key      string
		yours    bool
		n        int
		city     string
		filtered bool
	}
	ui.Watch(func() heard {
		h := heard{has: q.Get().HasData}
		if h.has {
			v := view.Get()
			h = heard{true, filterKey.Get(), onlyYours.Get(), len(shown.Get()), v.page.Location.Name, filtered()}
		}
		return h
	}, func(h, _ heard) {
		if h.has {
			s.announce(h.key, h.yours, h.n, h.city, h.filtered)
		}
	})

	loc := func() *services.ConcertLocation { return view.Get().loc }
	pg.frame.Scroll(func() string { return "" }, func(pane *kit.Pane, _ func() float32) {
		s.header(view)
		s.filters(p, view, yoursAvailable, now)
		ui.Dynamic(func() {
			v := view.Get()
			switch {
			case v.failed:
				kit.ErrorBlock(i18n.T("Couldn't load the concerts"), func() error { return q.Get().Err }, kit.ErrorBlockOpts{
					OnRetry:  func() { s.env.Queries.Invalidate(store.Key{"concerts", "page"}) },
					Retrying: func() bool { return q.Get().Fetching },
				})
			case v.page == nil:
				skeleton()
			case len(shown.Get()) == 0:
				s.nothing(v.page.Location.Name, filtered())
			default:
				if v.placeholder {
					busy() // the last filters' list stays meanwhile
				}
				g, yours := rg.Get(), onlyYours.Get()
				av := s.viewOf(shown.Get(), filterKey.Get(), yours, v.page.FetchedAt, stripFrom(now, g.rng, g.has), stripTo(g.rng, g.has))
				top := float32(8)
				if len(av.strip) > 0 {
					s.strip(av.strip)
					top = 32
				}
				more := v.page.More && !yours
				s.agenda(av, v.placeholder, more, top)
				if more {
					ui.Row().Key("more").Style(style.Width(style.Fill), style.Justify(style.Center), style.Margin(32, 0, 0, 0)).Children(func() {
						kit.Button(func() string {
							if busyNow() {
								return i18n.T("Loading…")
							}
							return i18n.T("Show more concerts")
						}, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: busyNow}).OnClick(func() {
							pg.more.Set(moreState{key: filterKey.Peek(), limit: limit.Peek() + pageSize})
						})
					})
				}
			}
		})
	})
	s.where.show(s.data, loc)
}

// announce reads out what a changed filter lists, when its listing arrives
// (v0.2.0 only marked the old one busy): how many concerts, or that there
// are none. key names the filters; the listing the page opens with is only
// noted, as opening the page announces itself.
func (s *concerts) announce(key string, onlyYours bool, n int, city string, filtered bool) {
	c := ui.Current()
	pg := &s.page
	if pg.heardSet && pg.heard == key && pg.heardYours == onlyYours {
		return
	}
	first := !pg.heardSet
	pg.heard, pg.heardYours, pg.heardSet = key, onlyYours, true
	if first {
		return
	}
	switch {
	case n > 0:
		c.Announce(i18n.T("{count, plural, one {# concert} other {# concerts}}", "count", n))
	case filtered:
		c.Announce(i18n.T("No concerts match"))
	default:
		c.Announce(i18n.T("No concerts near {city}", "city", city))
	}
}

// busy says the agenda is loading while the next listing loads and the last
// one stays on screen: a status of no size, read as "Loading" (the agenda
// itself is Busy).
func busy() {
	ui.Box().Key("busy").Style(style.Width(0), style.Height(0)).Role(ui.RoleStatus).Label(i18n.T("Loading"))
}

// header is the title with the location button beside it, and under them
// what the list is about: where it is near, and how old it is.
func (s *concerts) header(view *ui.Memo[pageView]) {
	subline := func() string {
		v := view.Get()
		if v.loc == nil {
			return ""
		}
		sub := i18n.T("Near {city}", "city", v.loc.Name)
		if v.loc.IsDefault {
			sub = i18n.T("Near {city}, the main city of your Apple Music storefront", "city", v.loc.Name)
		}
		if v.page != nil && v.page.FetchedAt > 0 {
			when := i18n.RelativeTime(time.UnixMilli(v.page.FetchedAt), time.Now())
			if v.page.Stale {
				sub += " · " + i18n.T("Couldn't reach Apple Music · showing the copy from {when}", "when", when)
			} else {
				sub += " · " + i18n.T("Updated {when}", "when", when)
			}
		}
		return sub
	}
	ui.Column().Key("header").Style(style.Margin(0, 0, 24, 0), style.NoShrink(true)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(16)).Children(func() {
			text(i18n.T("Concerts"), "display", "ink").Style(style.SingleLine(true), style.MinWidth(0), style.Shrink(1)).Role(ui.RoleHeading).Level(1)
			kit.Button(func() string {
				v := view.Get()
				switch {
				case v.loc == nil:
					return i18n.T("Location")
				case v.loc.IsDefault:
					return i18n.T("Set location")
				}
				return v.loc.Name
			}, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "map-pin"}).Key("location").HasPopup(ui.PopupDialog).OnClick(s.where.Show)
		})
		ui.Show(func() bool { return subline() != "" }, func() {
			text(subline, "secondary", "ink-muted").Style(style.Margin(4, 0, 0, 0))
		})
	})
}

// set is the URL with the parameters changed, in place of the page's entry.
func (s *concerts) set(p params) { s.env.Nav.Replace(p.location()) }

// whenOf is the Dates select's value for the parameters.
func whenOf(p params) string {
	if p.when == "" {
		return anyChoice
	}
	return p.when
}

// filters is the group labelled "Filter concerts": the Dates select with
// From and To fields, the Genres select, and the Your artists switch. Each
// control keeps a signal in step with the URL (the route's query) both ways.
func (s *concerts) filters(p *ui.Memo[params], view *ui.Memo[pageView], yoursAvailable *ui.Memo[bool], now time.Time) {
	ui.Row().Key("filters").Style(style.Wrap(true), style.GapX(12), style.GapY(8), style.Align(style.Center), style.Margin(0, 0, 16, 0), style.Width(style.Fill)).
		Role(ui.RoleGroup).Label(i18n.T("Filter concerts")).Children(func() {
		when := ui.NewSignal(whenOf(p.Peek()))
		ui.Watch(func() string { return whenOf(p.Get()) }, func(w, _ string) { when.Set(w) })
		kit.Select(when, []kit.SelectItem{
			kit.SelectOption(anyChoice, i18n.T("Any date")),
			kit.SelectOption(whenWeek, i18n.T("This week")),
			kit.SelectOption(whenWeekend, i18n.T("This weekend")),
			kit.SelectOption(whenMonth, i18n.T("Next 30 days")),
			kit.SelectOption(whenDates, i18n.T("Choose dates…")),
		}, kit.SelectOpts{Small: true, Width: 176, A11yLabel: i18n.T("Dates")}).Key("dates")
		ui.Watch(when.Get, func(w, _ string) {
			cur := p.Peek()
			if w == whenOf(cur) {
				return
			}
			next := cur
			switch w {
			case anyChoice:
				next.when, next.from, next.to = "", "", ""
			case whenDates:
				next.when = w
			default:
				next.when, next.from, next.to = w, "", ""
			}
			s.set(next)
		})

		ui.Show(func() bool { return p.Get().when == whenDates }, func() {
			s.dateInput(i18n.T("From"), func() string { return p.Get().from }, func() string { return isoDay(now) }, func() string { return p.Get().to },
				func(v string) { next := p.Peek(); next.from = v; s.set(next) })
			s.dateInput(i18n.T("To"), func() string { return p.Get().to }, func() string { return p.Get().from }, func() string { return "" },
				func(v string) { next := p.Peek(); next.to = v; s.set(next) })
			ui.Show(func() bool { _, ok := rangeFor(p.Get(), now); return !ok }, func() {
				text(i18n.T("Choose both dates"), "secondary", "ink-muted")
			})
		})

		ui.Show(func() bool { v := view.Get(); return v.page != nil && len(v.page.Genres) > 1 }, func() {
			genre := ui.NewSignal(p.Peek().genre)
			ui.Watch(func() string {
				if g := p.Get().genre; g != "" {
					return g
				}
				return anyChoice
			}, func(g, _ string) { genre.Set(g) })
			items := ui.NewMemoFunc(func() []kit.SelectItem {
				v := view.Get()
				if v.page == nil {
					return nil
				}
				out := make([]kit.SelectItem, len(v.page.Genres))
				for i, g := range v.page.Genres {
					if g.ID == "" {
						out[i] = kit.SelectOption(anyChoice, i18n.T("All genres"))
					} else {
						out[i] = kit.SelectOption(g.ID, g.Name)
					}
				}
				return out
			}, func(a, b []kit.SelectItem) bool { return reflect.DeepEqual(a, b) })
			kit.Select(genre, items, kit.SelectOpts{Small: true, Width: 192, A11yLabel: i18n.T("Genres")}).Key("genres")
			ui.Watch(genre.Get, func(g, _ string) {
				cur := p.Peek()
				want := g
				if g == anyChoice {
					want = ""
				}
				if want == cur.genre {
					return
				}
				next := cur
				next.genre = want
				s.set(next)
			})
		})

		ui.Show(yoursAvailable, func() {
			yours := ui.NewSignal(p.Peek().yours)
			ui.Watch(func() bool { return p.Get().yours }, func(y, _ bool) { yours.Set(y) })
			label := func() string {
				n := 0
				if v := view.Get(); v.page != nil {
					n = v.page.YourArtists
				}
				return i18n.T("Your artists ({yours})", "yours", i18n.FormatNumber(float64(n)))
			}
			ui.Row().Key("yours").Style(style.Gap(8), style.Align(style.Center), style.Margin(0, 0, 0, 4)).Children(func() {
				kit.Switch(yours, kit.SwitchOpts{Small: true, A11yLabel: label})
				// v0.2.0 wraps the switch and its text in a <label>: the text toggles it.
				text(label, "body", "ink").Style(style.SingleLine(true)).OnClick(func() { yours.Set(!yours.Peek()) })
			})
			ui.Watch(yours.Get, func(y, _ bool) {
				cur := p.Peek()
				if y == cur.yours {
					return
				}
				next := cur
				next.yours = y
				s.set(next)
			})
		})
	})
}

// dateInput is a labelled day field with a calendar beside it; lo and hi
// bound the days it takes ("" for none). A day outside them, or half typed,
// shows invalid and changes nothing; a valid one, or none, is handed to set.
// The field follows the URL's day (cur) when that changes under it. The
// calendar (MyGo's has no min or max) answers a day outside them the same
// way: the field shows it invalid and the calendar stays open.
func (s *concerts) dateInput(label string, cur, lo, hi func() string, set func(string)) {
	value := ui.NewSignal(cur())
	ui.Watch(cur, func(u, _ string) { value.Set(u) })
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		text(label, "secondary", "ink-muted")
		kit.Input(value, kit.InputOpts{
			Placeholder: dayHint, A11yLabel: label,
			Invalid: func() bool { v := value.Get(); return v != "" && !validDay(v, lo(), hi()) },
			Error:   i18n.T("Enter a day as {form}", "form", dayHint),
		}).Style(style.Width(160), style.Height(32)).Key("in")
		ui.Watch(value.Get, func(v, _ string) {
			if v == cur() {
				return
			}
			switch {
			case v == "":
				set("")
			case validDay(v, lo(), hi()):
				set(v)
			}
		})
		s.dayPicker(label, value, lo, hi, set)
	})
}

// dayPicker is the calendar button of a day field: a popover with a month
// that opens on the field's day (or the first day it takes, or today).
func (s *concerts) dayPicker(label string, value *ui.Signal[string], lo, hi func() string, set func(string)) {
	btn := kit.Button("", kit.ButtonOpts{
		Variant: kit.Ghost, Size: kit.SizeSM, Icon: "calendar",
		A11yLabel: i18n.T("Choose the {field} day", "field", label),
	}).Key("btn")
	open := ui.NewSignal(false)
	btn.OnClick(func() { open.Set(!open.Peek()) })
	kit.Popover(btn, open, kit.PopoverOpts{Width: 296, Padding: 8}, func() {
		// It opens on the field's day again each time.
		start := time.Time{}
		for _, v := range []string{value.Peek(), lo(), hi()} {
			if d, ok := parseDay(v); ok {
				start = d
				break
			}
		}
		if start.IsZero() {
			start = s.today()
		}
		day := ui.NewSignal(start)
		ui.Calendar(day).Browse().OnChoose(func(d time.Time) {
			picked := d.Format(dayFormat)
			value.Set(picked)
			if validDay(picked, lo(), hi()) {
				set(picked)
				open.Set(false)
			}
		})
	})
}

// dayHint is the form a day is typed in.
const dayHint = "YYYY-MM-DD"

// nothing is the empty page: nothing matches the filters, or nothing is
// listed near the city.
func (s *concerts) nothing(city string, filtered bool) {
	if filtered {
		kit.EmptyState(i18n.T("No concerts"),
			i18n.T("Apple Music lists nothing near {city} for these filters. Widen the dates or choose another genre.", "city", city),
			kit.EmptyOpts{Action: &kit.EmptyAction{Label: i18n.T("Clear filters"), Run: func() { s.set(params{}) }}})
		return
	}
	kit.EmptyState(i18n.T("No concerts"),
		i18n.T("No upcoming concerts. Please check back later.")+" "+i18n.T("A larger city nearby may have some."),
		kit.EmptyOpts{Action: &kit.EmptyAction{Label: i18n.T("Set location"), Run: s.where.Show}})
}
