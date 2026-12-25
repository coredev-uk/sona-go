package settings

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// maxResults is how many results Find shows at once; a longer query
// narrows the rest.
const maxResults = 12

// findState is Find a setting's field and what it found.
type findState struct {
	query *ui.Signal[string]
	// field is the field made now, and results the result buttons made now,
	// by setting ID: the arrows move the focus between them.
	field   *ui.TextInputElement
	results map[string]ui.Element
	// index is the setting index for the language and shortcuts it was made
	// with, folded once.
	index *findIndex
}

func newFindState() findState {
	return findState{query: ui.NewSignal(""), results: map[string]ui.Element{}}
}

// resultAt is the button of the i-th result shown now, if it is made.
func (f *findState) resultAt(shown []settingEntry, i int) (ui.Element, bool) {
	if i < 0 || i >= len(shown) {
		return ui.Element{}, false
	}
	b, ok := f.results[shown[i].ID]
	return b, ok
}

// findIndex is the setting index of the language, translations and shortcuts, made again
// only when either changes.
func (f *findState) findIndex(shortcuts []module.BoundShortcut, locale string) *findIndex {
	if x := f.index; x == nil || x.locale != locale || x.revision != i18n.Revision() || x.shortcuts != len(shortcuts) {
		f.index = newFindIndex(settingIndex(shortcuts), locale, len(shortcuts))
	}
	return f.index
}

// findPanel is FindSetting: the page's title and the field, then the list
// (the section list, shown while the field is empty) or the settings the
// query finds (titles, groups, sections and a few other words for each);
// choosing one opens its section and puts the focus on its control. Down
// goes from the field into the results, Up and Down, Home and End move
// between them, Enter in the field takes the first, Escape clears the
// query. The count is announced.
func (s *settings) findPanel(narrow bool, list func()) {
	c := ui.Current()
	f := &s.find
	found := ui.NewMemoFunc(func() []settingEntry {
		trimmed := strings.TrimSpace(f.query.Get())
		if trimmed == "" {
			return nil
		}
		st, caps := s.cfg(), s.caps()
		ctx := findContext{languageRow: s.languageRow()}
		if st.HasData {
			ctx.settings = &st.Data
		}
		if caps.HasData {
			ctx.caps = &caps.Data
		}
		return f.findIndex(s.shortcuts(), i18n.Locale()).find(trimmed, ctx)
	}, func(a, b []settingEntry) bool {
		return slices.EqualFunc(a, b, func(x, y settingEntry) bool { return x.ID == y.ID })
	})
	shown := ui.NewMemoFunc(func() []settingEntry { return found.Get()[:min(len(found.Get()), maxResults)] }, nil)
	status := ui.NewMemo(func() string {
		q := strings.TrimSpace(f.query.Get())
		switch n := len(found.Get()); {
		case q == "":
			return ""
		case n > 0:
			return i18n.T("{count, plural, one {# setting found} other {# settings found}}", "count", n)
		default:
			return i18n.T("No setting matches “{q}”.", "q", q)
		}
	})
	seen := false
	ui.Watch(status.Get, func(msg, _ string) {
		if msg != "" && (seen || f.query.Peek() != "") {
			c.Announce(msg)
		}
		seen = true
	})
	mode := ui.NewMemo(func() int { // 0 the sections, 1 nothing found, 2 results
		switch {
		case strings.TrimSpace(f.query.Get()) == "":
			return 0
		case len(found.Get()) == 0:
			return 1
		}
		return 2
	})

	pick := func(e settingEntry) {
		f.query.Set("")
		if e.Section != s.last {
			s.env.Nav.Replace(settingsPath + "?section=" + e.Section)
		}
		s.focusSetting(e.ID)
	}

	ui.Column().Key("find").Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		var head ui.Element
		if narrow {
			head = ui.Row().Key("head").Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Center), style.Justify(style.SpaceBetween))
		} else {
			head = ui.Column().Key("head").Style(style.Width(style.Fill), style.Gap(20), style.Margin(0, 0, 8, 0))
		}
		head.Children(func() {
			theme.Text(i18n.T("Settings"), "page").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(1)
			w := float32(0)
			if narrow {
				w = 288
			}
			f.field = kit.SearchField(f.query, kit.SearchFieldOpts{
				Placeholder: i18n.T("Find a setting"), A11yLabel: i18n.T("Find a setting"), Width: w,
			})
			f.field.OnSubmit(func() {
				if r := shown.Get(); len(r) > 0 {
					pick(r[0])
				}
			})
			f.field.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Key == ui.KeyDown && ev.Mods == 0 {
					if b, ok := f.resultAt(shown.Peek(), 0); ok {
						b.Focus()
						return true
					}
				}
				return false
			})
			ui.OnCleanup(func() { f.field = nil })
		})

		ui.Show(func() bool { return mode.Get() == 0 }, list)
		ui.Show(func() bool { return mode.Get() == 1 }, func() {
			theme.Text(status.Get, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Padding(6, 12))
		})
		ui.Show(func() bool { return mode.Get() == 2 }, func() { s.results(shown, pick) })
	})
}

// results is the list of settings found.
func (s *settings) results(shown *ui.Memo[[]settingEntry], pick func(settingEntry)) {
	f := &s.find
	ui.Column().Key("results").Style(style.Width(style.Fill)).Role(ui.RoleList).Label(i18n.T("Settings found")).Children(func() {
		ui.For(shown.Get, func(e settingEntry) string { return e.ID }, func(e settingEntry) {
			section := sectionTitle(e.Section)
			where := section
			if e.Group != section {
				where = i18n.Meta(section, e.Group)
			}
			// at is where this result stands now: the arrows move from it.
			at := func() int {
				for i, x := range shown.Peek() {
					if x.ID == e.ID {
						return i
					}
				}
				return 0
			}
			b := ui.ButtonBase().Key("r:"+e.ID).Label(e.Title).Description(where).Style(
				style.Width(style.Fill), style.Radius(theme.Current().Radius["md"]), style.Padding(6, 12), style.Align(style.Start), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(theme.C("hover"))), style.Focused(style.Background(theme.C("hover"))))
			f.results[e.ID] = b
			ui.OnCleanup(func() {
				if f.results[e.ID] == b {
					delete(f.results, e.ID)
				}
			})
			// focus moves to the i-th result, or to the field above the first.
			focus := func(i int) {
				if i < 0 {
					f.field.Focus()
				} else if r, ok := f.resultAt(shown.Peek(), i); ok {
					r.Focus()
				}
			}
			b.OnClick(func() { pick(e) })
			b.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Mods != 0 {
					return false
				}
				switch ev.Key {
				case ui.KeyDown:
					focus(min(at()+1, len(shown.Peek())-1))
				case ui.KeyUp:
					focus(at() - 1)
				case ui.KeyHome:
					focus(0)
				case ui.KeyEnd:
					focus(len(shown.Peek()) - 1)
				case ui.KeyEscape:
					f.query.Set("")
					f.field.Focus()
				default:
					return false
				}
				return true
			})
			b.Children(func() {
				ui.Column().Key("c:"+e.ID).Style(style.Shrink(1), style.MinWidth(0)).Children(func() {
					theme.Text(e.Title, "body").Style(style.TextColor(theme.C("ink")))
					theme.Text(where, "meta").Style(style.TextColor(theme.C("ink-muted")))
				})
			})
		})
	})
}
