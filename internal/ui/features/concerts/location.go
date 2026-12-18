package concerts

import (
	"reflect"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// locationDialog is where to look for concerts (LocationDialog.tsx): a
// search over Sona's own list of cities, run on this computer. The choice
// is saved here; Apple is told only the area's four-character code with
// each listing.
type locationDialog struct {
	open   *ui.Signal[bool]
	query  *ui.Signal[string]
	saving *ui.Signal[bool]
	// last is the cities of the last answer, shown while a new search loads
	// (keepPreviousData).
	last []services.ConcertPlace
	// announced is the term whose "no cities match" was announced.
	announced string
	// els are the city buttons made, by city, and cur the one that had the
	// focus last.
	els map[string]ui.Element
	cur int
}

func newLocationDialog() locationDialog {
	return locationDialog{open: ui.NewSignal(false), query: ui.NewSignal(""), saving: ui.NewSignal(false)}
}

// Show opens the dialog.
func (l *locationDialog) Show() { l.open.Set(true) }

// show makes the dialog once: it builds its content while it is open. loc is
// where concerts are looked for now (nil until known).
func (l *locationDialog) show(d *data, loc func() *services.ConcertLocation) {
	ui.Watch(l.open.Get, func(on, _ bool) {
		if !on {
			l.query.Set("")
			l.announced = ""
		}
	})
	kit.Dialog(l.open, kit.DialogOpts{
		Title:       i18n.T("Location"),
		Description: i18n.T("Concerts are listed near the city you choose. Sona keeps your choice on this computer and tells Apple Music only the area it covers."),
		MaxWidth:    448,
		Gap:         16,
	}, func() {
		c := ui.Current()
		term := ui.NewMemo(func() string { return strings.TrimSpace(l.query.Get()) })
		res := ui.NewMemoFunc(func() store.Result[[]services.ConcertPlace] { return d.places(term.Get()) }, nil)
		items := ui.NewMemoFunc(func() []services.ConcertPlace {
			if r := res.Get(); r.HasData {
				l.last = r.Data
			}
			return l.last
		}, func(a, b []services.ConcertPlace) bool { return reflect.DeepEqual(a, b) })
		l.els = map[string]ui.Element{}
		l.cur = 0
		focusAt := func(i int) {
			if list := items.Peek(); i >= 0 && i < len(list) {
				if el, ok := l.els[list[i].ID]; ok {
					el.Focus() // MyGo scrolls it into view as the focus moves to it
				}
			}
		}
		none := ui.NewMemo(func() bool { return term.Get() != "" && len(items.Get()) == 0 })
		ui.Watch(func() [3]any { return [3]any{none.Get(), res.Get().Fetching, term.Get()} }, func(v [3]any, _ [3]any) {
			isNone, fetching, tm := v[0].(bool), v[1].(bool), v[2].(string)
			if isNone && !fetching && l.announced != tm {
				l.announced = tm
				c.Announce(i18n.T("No cities found"))
			} else if !isNone {
				l.announced = ""
			}
		})
		ui.Column().Key("find").Children(func() {
			in := kit.Input(l.query, kit.InputOpts{
				Placeholder: i18n.T("Search cities"), A11yLabel: i18n.T("Search cities"),
			})
			in.AutoFocus()
			in.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods == 0 && ev.Key == ui.KeyDown && len(items.Peek()) > 0 {
					l.cur = 0
					focusAt(0)
					return true
				}
				return false
			})
			in.OnSubmit(func() {
				// Only the answer to the whole term: while it loads, the
				// list still shows an earlier term's cities (fast typing),
				// and Enter waits for the right ones.
				r := res.Peek()
				if term.Peek() != "" && r.HasData && len(r.Data) > 0 {
					l.pick(d, r.Data[0].ID)
				}
			})
			ui.Show(func() bool { return len(items.Get()) > 0 }, func() {
				l.list(d, in, items, term, focusAt)
			}, func() {
				ui.Show(none, func() {
					text(i18n.T("No cities found")+". "+i18n.T("Try the name of a bigger city nearby."), "secondary", "ink-muted").
						Style(s.Margin(12, 0, 0, 0), s.Wrap(true))
				})
			})
		})
		ui.Show(func() bool { l := loc(); return l != nil && !l.IsDefault }, func() {
			ui.Row().Key("footer").Children(func() {
				kit.Button(i18n.T("Use my storefront’s main city"), kit.ButtonOpts{
					Variant: kit.Ghost, Size: kit.SizeSM, Disabled: l.saving,
				}).Key("reset").OnClick(func() { l.pick(d, "") })
			})
		})
	})
}

// pick saves the city and closes the dialog; a failure toasts and leaves it open.
func (l *locationDialog) pick(d *data, id string) {
	if l.saving.Peek() {
		return
	}
	l.saving.Set(true)
	d.setLocation(id, func(ok bool) {
		l.saving.Set(false)
		if ok {
			l.open.Set(false)
		}
	})
}

// list is the cities: Up and Down, Home and End move among them, Up from
// the first returns to the field.
func (l *locationDialog) list(d *data, in *ui.TextInputElement, items *ui.Memo[[]services.ConcertPlace], term *ui.Memo[string], focusAt func(int)) {
	label := func() string {
		if term.Get() != "" {
			return i18n.T("Cities that match")
		}
		return i18n.T("Suggestions")
	}
	bars := ui.NewScrollState()
	list := ui.ScrollView().Key("cities").TrackScroll(bars).Style(s.MaxHeight(288), s.Margin(12, 0, 0, 0), kit.BarRoom(0, bars)).Role(ui.RoleList).Label(label)
	list.Children(func() {
		ui.For(items, func(p services.ConcertPlace) string { return p.ID }, func(p services.ConcertPlace) {
			l.place(d, p)
		})
	})
	list.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 {
			return false
		}
		last := len(items.Peek()) - 1
		switch {
		case ev.Key == ui.KeyDown && l.cur < last:
			focusAt(l.cur + 1)
		case ev.Key == ui.KeyUp:
			if l.cur > 0 {
				focusAt(l.cur - 1)
			} else {
				in.Focus()
			}
		case ev.Key == ui.KeyHome:
			focusAt(0)
		case ev.Key == ui.KeyEnd:
			focusAt(last)
		default:
			return false
		}
		return true
	})
}

// place is a city's row: "Name, Country", a check on the chosen one.
func (l *locationDialog) place(d *data, p services.ConcertPlace) {
	country := countryName(p.CountryCode)
	row := ui.ButtonBase().Key(p.ID).Style(s.Height(40), s.Width(s.Fill), s.Padding(0, 8, 0, 8), s.Gap(12), s.Radius(theme.Current().Radius["md"]), s.Align(s.Center)).
		Label(p.Name + ", " + country).Disabled(l.saving)
	switch {
	case p.Selected:
		row.Style(s.Background(theme.C("active"))).Current(ui.CurrentItem)
	default:
		row.Style(s.Hover(s.Background(theme.C("hover"))), s.Focused(s.Background(theme.C("hover"))))
	}
	l.els[p.ID] = row
	ui.OnCleanup(func() { delete(l.els, p.ID) })
	row.OnFocus(func(on bool) {
		if !on {
			return
		}
		for i, it := range l.lastItems() {
			if it.ID == p.ID {
				l.cur = i
			}
		}
	})
	row.Children(func() {
		text(p.Name, "label", "ink").Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		text(country, "secondary", "ink-muted").Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		// The mark's place is kept on every row, so the countries share one edge.
		slot := ui.Box().Key("mark").Style(s.Width(16), s.Height(16), s.NoShrink(true)).Role(ui.RoleNone)
		if p.Selected {
			slot.Children(func() { ui.Icon(theme.Icon("check")).Style(s.FontSize(16)) })
		}
	})
	row.OnClick(func() {
		l.pick(d, p.ID)
	})
}

// lastItems are the cities the list shows.
func (l *locationDialog) lastItems() []services.ConcertPlace { return l.last }
