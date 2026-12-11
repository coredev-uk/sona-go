package concerts

import (
	"reflect"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// artistRows are the rows an artist's shelf shows before "Show all".
	artistRows = 3
	// homeShows are the shows on Home's shelf, in two columns of three from
	// 900 DIPs wide.
	homeShows  = 6
	twoColumns = 900
)

// rows is the shows as rows with their date column: one column, or two
// filled top to bottom (v0.2.0's grid-flow-col with three rows). The list
// is named label. The rows' 8 of padding (their hover) hangs out of the
// shelf's edges, so the dates stand at its left edge. The two columns are
// for columns of 2 or more, once the window is twoColumns wide.
func rows(env *module.Env, shows []services.Concert, columns int, artist bool, label string) {
	c := ui.Current()
	one := func(list []services.Concert) {
		for _, con := range list {
			concertRow(env, con, rowOpts{date: true, artist: artist})
		}
	}
	single := func() {
		ui.Column().Key("rows").Style(s.Margin(0, -8)).Role(ui.RoleList).Label(label).Children(func() { one(shows) })
	}
	if columns < 2 {
		single()
		return
	}
	ui.Show(func() bool { return c.Size().Get().Width >= twoColumns }, func() {
		half := min(homeShows/2, len(shows))
		ui.Row().Key("rows").Style(s.Margin(0, -8), s.Gap(32), s.Align(s.Start)).Role(ui.RoleList).Label(label).Children(func() {
			ui.Column().Key("left").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() { one(shows[:half]) })
			ui.Column().Key("right").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() { one(shows[half:]) })
		})
	}, single)
}

// stable is a query's data, nil until it has some; it changes only when the
// data does, not as a fetch starts or ends.
func stable[T any](q *ui.Memo[store.Result[T]]) *ui.Memo[*T] {
	return ui.NewMemoFunc(func() *T {
		r := q.Get()
		if !r.HasData {
			return nil
		}
		d := r.Data
		return &d
	}, func(x, y *T) bool {
		if x == nil || y == nil {
			return x == y
		}
		return reflect.DeepEqual(*x, *y)
	})
}

// ArtistConcerts is an artist's upcoming concerts, those near the chosen
// city first, as the shelf "Upcoming concerts" of the artist's page
// (Upcoming.tsx). Nothing is drawn while it loads, when there are none and
// when they can't be had: the page is about the artist, and it is complete
// without. first leaves out the space above, as for a page's first shelf.
func ArtistConcerts(env *module.Env, artistID string, first bool) {
	d := dataOf(env)
	page := stable(ui.NewMemoFunc(func() store.Result[services.ArtistConcerts] { return d.artist(artistID) }, nil))
	// shows are the artist's concerts, the nearby ones first.
	shows := ui.NewMemoFunc(func() []services.Concert {
		p := page.Get()
		if p == nil {
			return nil
		}
		return append(append([]services.Concert(nil), p.Nearby...), p.Elsewhere...)
	}, func(a, b []services.Concert) bool { return reflect.DeepEqual(a, b) })
	city := func() string {
		if p := page.Get(); p != nil {
			return p.Location.Name
		}
		return ""
	}
	ui.Show(func() bool { return len(shows.Get()) > 0 }, func() {
		all := ui.NewSignal(false)
		kit.Shelf(kit.ShelfOpts{Title: i18n.T("Upcoming Concerts"), First: first, Actions: func() {
			ui.Show(func() bool { return len(shows.Get()) > artistRows }, func() {
				kit.ShelfToggle(func() string {
					if all.Get() {
						return i18n.T("Show fewer")
					}
					return i18n.T("Show all {count}", "count", len(shows.Get()))
				}, all).OnClick(func() { all.Set(!all.Peek()) })
			})
		}}, func() {
			ui.Column().Key("concerts.artist." + artistID).Children(func() {
				ui.Dynamic(func() {
					list := shows.Get()
					if !all.Get() && len(list) > artistRows {
						list = list[:artistRows]
					}
					rows(env, list, 1, true, i18n.T("Upcoming Concerts"))
				})
				if env.Routed(concertsPath) {
					theme.StyleText(ui.Link(func() string { return i18n.T("More concerts near {city}", "city", city()) }, concertsPath), "meta").Key("more").
						Style(s.TextColor(theme.C("ink-faint")), s.SingleLine(true), s.Margin(8, 0, 0, 0)).
						OnClick(func() { env.Nav.Push(concertsPath) })
				}
			})
		})
	})
}

// ConcertsShelf is Home's concerts shelf: the next shows near the chosen
// city, with the agenda one link away. A failure leaves the shelf out (Home
// has plenty without); no shows says so, with the way to another city.
func ConcertsShelf(env *module.Env, first bool) {
	d := dataOf(env)
	q := ui.NewMemoFunc(func() store.Result[services.ConcertsPage] {
		return d.concerts(requestOf(dayRange{}, false, "", pageSize))
	}, nil)
	failed := ui.NewMemo(func() bool { r := q.Get(); return r.Err != nil && !r.HasData })
	page := stable(q)
	ui.Show(func() bool { return !failed.Get() }, func() {
		ui.Dynamic(func() {
			p := page.Get()
			title, city := i18n.T("Concerts"), ""
			if p != nil {
				city = p.Location.Name
				title = i18n.T("Concerts in {city}", "city", city)
			}
			opts := kit.ShelfOpts{Title: title, First: first}
			if env.Routed(concertsPath) {
				opts.More = func() { env.Nav.Push(concertsPath) }
			}
			kit.Shelf(opts, func() {
				switch {
				case p == nil:
					shelfSkeleton(3)
				case len(p.Concerts) == 0:
					empty := kit.EmptyOpts{}
					if env.Routed(concertsPath) {
						empty.Action = &kit.EmptyAction{Label: i18n.T("Set location"), Run: func() { env.Nav.Push(concertsPath) }}
					}
					kit.EmptyState(i18n.T("No concerts"),
						i18n.T("No upcoming concerts. Please check back later."), empty)
				default:
					rows(env, p.Concerts[:min(len(p.Concerts), homeShows)], 2, false, title)
				}
			})
		})
	})
}
