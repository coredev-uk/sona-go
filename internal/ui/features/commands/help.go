package commands

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// helpSheet is the "?" sheet: every shortcut by group with its current keys,
// under a filter that narrows them as you type. Its state is signals made with
// the module; the dialog's content is made each time it opens.
type helpSheet struct {
	open *ui.Signal[bool]
	// query is the filter's text.
	query *ui.Signal[string]
}

func newHelpSheet() helpSheet {
	return helpSheet{open: ui.NewSignal(false), query: ui.NewSignal("")}
}

// narrow is the window width below which the groups list in one column.
const narrow = 720

const (
	// helpRowHeight is a shortcut's row.
	helpRowHeight = 32
	// notSetWidth is about how wide "Not set" is in 12 DIP type.
	notSetWidth = 48
)

// helpGroup is one group of the sheet with the shortcuts that show in it
// and the width of its key column.
type helpGroup struct {
	group module.ShortcutGroup
	list  []module.BoundShortcut
	keysW float32
}

// show makes the sheet once: a dialog (820 wide, at most 80 % of the window
// high, 10 % from the top so the filter stays where it is as the list
// shortens) with the title and the filter, the groups, and a foot with the
// line about Settings and the keys that move around. The filter takes the
// focus on opening; Down moves into the list, which scrolls with the arrows
// and Page Down, and Up at its top comes back.
func (h *helpSheet) show(env *module.Env) {
	c := ui.Current()
	size := c.Size()
	// The filter starts empty each time.
	ui.Watch(h.open.Get, func(on, _ bool) {
		if !on {
			h.query.Set("")
		}
	})
	kit.DialogFunc(h.open, func() kit.DialogOpts {
		return kit.DialogOpts{
			Title: i18n.T("Keyboard Shortcuts"), Description: plainAbout(), HideHeader: true, MaxWidth: 820, Top: size.Peek().Height * 0.1, Padding: 0, Gap: 0, Bare: true, Raised: true,
			Panel: func(panel ui.Element) { panel.ObserveInput(h.observe(env, c)) },
		}
	}, func() { h.content(env, size) })
}

// close closes the sheet.
func (h *helpSheet) close() { h.open.Set(false) }

// content is the dialog's content, made as it opens.
func (h *helpSheet) content(env *module.Env, size ui.Reader[ui.Size]) {
	// The sheet's own chord closes it again, which only the dialog sees (see
	// observe). "?" typed into the filter is text to MyGo: it is the chord
	// while the filter holds nothing but it (a "?" after other text is text).
	bound := func() bool { return slices.ContainsFunc(env.KeysOf("commands.help"), kit.IsShiftSlashChord) }
	ui.Watch(func() bool { return strings.TrimSpace(h.query.Get()) == "?" }, func(chord, _ bool) {
		chord = chord && bound()
		if chord {
			h.close()
		}
	})

	scroll := ui.NewScrollState()
	shown := ui.NewMemoFunc(func() []helpGroup { return filterGroups(env, h.query.Get()) }, nil)
	ui.Watch(h.query.Get, func(q, was string) {
		if q == was {
			return
		}
		scroll.ScrollTo(0, 0)
		if strings.TrimSpace(q) == "" {
			return
		}
		n := 0
		for _, g := range filterGroups(env, q) {
			n += len(g.list)
		}
		if n > 0 {
			ui.Current().Announce(i18n.T("{count, plural, one {# shortcut} other {# shortcuts}}", "count", n))
		}
	})

	var field, list ui.Element
	ui.Row().Key("help:head").Style(style.Width(style.Fill), style.Padding(18, 56, 16, 24), style.Gap(16), style.Align(style.Center)).Children(func() {
		theme.Text(i18n.T("Keyboard Shortcuts"), "heading").Key("title").Style(style.TextColor(theme.C("ink")), style.Grow(1), style.MinWidth(0)).Role(ui.RoleHeading).Level(2)
		ui.Row().Key("help:filter").Style(style.Width(268), style.MinWidth(150), style.Shrink(1)).Children(func() {
			f := kit.SearchField(h.query, kit.SearchFieldOpts{Placeholder: i18n.T("Filter shortcuts")})
			f.Key("filter").AutoFocus()
			field = f.Element
		})
	})
	field.OnShortcut(0, ui.KeyDown, func() { list.Focus() })
	ui.Box().Key("help:sep").Style(style.Height(1), style.Width(style.Fill), style.Background(theme.C("line")))

	wide := ui.NewMemo(func() bool { return size.Get().Width >= narrow })
	list = ui.ScrollView().Key("help:list").TrackScroll(scroll).Role(ui.RoleGroup).Label(i18n.T("Shortcuts")).
		Style(style.Width(style.Fill), style.Padding(8, 24, 4),
			style.MinHeight(func() float32 { return min(size.Get().Height*0.8, 720) / 2 }),
			style.MaxHeight(func() float32 { return min(size.Get().Height*0.8, 720) - 104 }))
	list.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyUp && ev.Mods == 0 && scroll.Y() <= 0 {
			field.Focus()
			return true
		}
		return false
	})
	list.Children(func() {
		ui.Dynamic(func() {
			groups := shown.Get()
			if len(groups) == 0 {
				h.none()
				return
			}
			h.groups(groups, wide.Get())
		})
	})

	ui.Box().Key("help:sep2").Style(style.Height(1), style.Width(style.Fill), style.Background(theme.C("line")))
	ui.Row().Key("help:foot").Style(style.Height(40), style.Width(style.Fill), style.Padding(0, 24), style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Row().Key("about").Style(style.Grow(1), style.MinWidth(0)).Children(func() { h.about(env) })
		hint := func(key, label string, chord string) {
			ui.Row().Key("hint:"+key).Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				kit.Keycaps(chord)
				theme.Text(label, "meta").Style(style.TextColor(theme.C("ink-faint")), style.SingleLine(true))
			})
		}
		hint("list", i18n.T("Browse"), "ArrowDown")
		hint("close", i18n.T("Close"), "Escape")
	})
}

// observe is the dialog's ObserveInput: a press of Shift and the slash key
// (by position or with its Key) closes the sheet when "?" is its chord, unless
// it is text: typed into a filter that holds something.
func (h *helpSheet) observe(env *module.Env, c *ui.Context) func(ui.InputEvent) {
	return func(ev ui.InputEvent) {
		if ev.Kind != ui.InputKeyDown || ev.Mods != ui.Shift || ev.Repeat ||
			(ev.Key != ui.KeySlash && (ev.Key != ui.KeyUnknown || ev.Code != ui.CodeSlash)) {
			return
		}
		if c.FocusTakesText() && strings.TrimSpace(h.query.Peek()) != "" {
			return
		}
		if slices.ContainsFunc(env.KeysOf("commands.help"), kit.IsShiftSlashChord) {
			// After the press went on: the window's own "?" would toggle the
			// sheet open again if it were closed before it saw the key.
			c.Post(h.close)
		}
	}
}

// about is the line in the foot: "Change any of them in Settings.", the
// word a link to the shortcut settings where that page exists.
func (h *helpSheet) about(env *module.Env) {
	msg := i18n.T("Change any of them in <0>Settings</0>.")
	before, name, after, _ := i18n.SplitLink(msg)
	// Spaces at the seams become the row's gap: the text measures without them.
	gap := float32(0)
	if strings.HasSuffix(before, " ") || strings.HasPrefix(name, " ") {
		gap = 4
	}
	before = strings.TrimSpace(before)
	ui.Row().Key("about:line").Style(style.Align(style.Center), style.Gap(gap)).Children(func() {
		theme.Text(before, "secondary").Key("a").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.Shrink(0))
		if name != "" { // a translation that lost its tags has no link
			ui.Row().Key("link").Style(style.Align(style.Center)).Children(func() { h.link(env, name, after) })
		}
	})
}

// link is the word that links to Settings (plain text where that page does
// not exist), and what follows it.
func (h *helpSheet) link(env *module.Env, name, after string) {
	if env.Routed("/settings") {
		link := ui.ButtonBase().Key("settings").Role(ui.RoleLink).Label(name).Style(style.Cursor(style.CursorPointer))
		link.Children(func() {
			theme.Text(name, "secondary").Style(style.TextColor(theme.C("ink")), style.Underline(true), style.SingleLine(true), style.Shrink(0))
		})
		link.OnClick(func() {
			h.close()
			env.Nav.Push("/settings?section=shortcuts")
		})
	} else {
		theme.Text(name, "secondary").Key("s").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.Shrink(0))
	}
	theme.Text(after, "secondary").Key("b").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.Shrink(0))
}

// filterGroups is the groups with the shortcuts the query leaves, in the
// order of groups; groups with none are left out. A shortcut matches when
// every word of the query is in its label, its keywords, its group's title
// or the chords it answers to now (spelt as the caps show them and as they
// are spoken), ignoring case and accents.
func filterGroups(env *module.Env, query string) []helpGroup {
	var all []module.BoundShortcut
	if env.Shortcuts != nil {
		all = env.Shortcuts()
	}
	words := strings.Fields(i18n.Fold(query))
	var out []helpGroup
	for _, g := range module.ShortcutGroups {
		var list []module.BoundShortcut
		for _, s := range all {
			if s.Group == g && matchesWords(s, words) {
				list = append(list, s)
			}
		}
		if len(list) == 0 {
			continue
		}
		var keysW float32
		for _, s := range list {
			if len(s.Keys) == 0 {
				keysW = max(keysW, notSetWidth)
			}
			keysW = max(keysW, keycapsWidth(s.Keys))
		}
		out = append(out, helpGroup{group: g, list: list, keysW: keysW})
	}
	return out
}

// matchesWords reports whether every word is in the shortcut's text.
func matchesWords(s module.BoundShortcut, words []string) bool {
	if len(words) == 0 {
		return true
	}
	var b strings.Builder
	b.WriteString(s.Label())
	if s.Keywords != nil {
		b.WriteString(" " + s.Keywords())
	}
	b.WriteString(" " + module.GroupTitle(s.Group))
	for _, chord := range s.Keys {
		b.WriteString(" " + kit.ChordText(chord) + " " + strings.Join(kit.ChordParts(chord), " "))
	}
	text := i18n.Fold(b.String())
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// keycapsWidth is about how wide kit.Keycaps draws chords: a 20 DIP cap or
// its text with 10 DIPs round it (12 DIP type, tabular), 2 between caps and
// 6 between chords. It sizes a group's key column, so the caps of its rows
// start on one edge, without measuring text.
func keycapsWidth(chords []string) float32 {
	var w float32
	for i, chord := range chords {
		if i > 0 {
			w += 6
		}
		for j, part := range kit.ChordParts(chord) {
			if j > 0 {
				w += 2
			}
			w += max(20, 10+7*float32(utf8.RuneCountInString(part)))
		}
	}
	return w
}

// none is the list when the filter leaves nothing. Its first line is a
// status: announced as it appears, and read by MyGo as the query changes it.
func (h *helpSheet) none() {
	ui.Column().Key("help:none").Style(style.Width(style.Fill), style.Padding(56, 0), style.Gap(4), style.Align(style.Center)).Children(func() {
		msg := i18n.T("No shortcuts match “{term}”", "term", strings.TrimSpace(h.query.Peek()))
		theme.Text(msg, "label").Key("t").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleStatus)
		kit.AnnounceMounted(msg)
		theme.Text(i18n.T("Try part of a command's name, or a key."), "secondary").Key("d").Style(style.TextColor(theme.C("ink-muted")))
	})
}

// groups lists the groups in two columns (one when the window is narrow),
// the first filled before the second and a group never split.
func (h *helpSheet) groups(sections []helpGroup, wide bool) {
	rows := 0
	for _, s := range sections {
		rows += len(s.list) + 1
	}
	cols := [][]helpGroup{sections}
	if wide {
		cols = [][]helpGroup{nil, nil}
		n := 0
		for _, s := range sections {
			col := 0
			if n >= rows/2 {
				col = 1
			}
			cols[col] = append(cols[col], s)
			n += len(s.list) + 1
		}
	}
	ui.Row().Key("help:cols").Style(style.Gap(40), style.Align(style.Start), style.Width(style.Fill)).Children(func() {
		for i, col := range cols {
			ui.Column().Key("col:"+string(rune('0'+i))).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				for _, s := range col {
					h.section(s)
				}
			})
		}
	})
}

// section is one group: its title over a hairline, then a row for each
// shortcut, its label and its caps (or "Not set") in the group's key column.
func (h *helpSheet) section(g helpGroup) {
	ui.Column().Key("g:"+string(g.group)).Style(style.Width(style.Fill), style.Padding(0, 0, 24)).Role(ui.RoleGroup).Label(module.GroupTitle(g.group)).Children(func() {
		theme.Text(module.GroupTitle(g.group), "body").Key("h").Style(style.FontWeight(600), style.TextColor(theme.C("ink")), style.Padding(0, 0, 6)).Role(ui.RoleHeading).Level(3)
		ui.Box().Key("rule").Style(style.Height(1), style.Width(style.Fill), style.Background(theme.C("line")))
		for _, s := range g.list {
			ui.Row().Key("s:"+s.ID).Style(style.MinHeight(helpRowHeight), style.Width(style.Fill), style.Padding(2, 0), style.Gap(16), style.Align(style.Center)).Role(ui.RoleListItem).Label(s.Label()).Children(func() {
				theme.Text(s.Label(), "body").Key("l").Style(style.TextColor(theme.C("ink")), style.Grow(1), style.MinWidth(0))
				ui.Row().Key("keys").Style(style.Width(g.keysW), style.MinWidth(g.keysW), style.NoShrink(true), style.Align(style.Center)).Children(func() {
					if len(s.Keys) > 0 {
						kit.Keycaps(s.Keys...)
					} else {
						theme.Text(i18n.T("Not set"), "meta").Key("n").Style(style.TextColor(theme.C("ink-faint")), style.SingleLine(true))
					}
				})
			})
		}
	})
}

// plainAbout is the line in the foot without its link markup, for the
// dialog's description.
func plainAbout() string {
	return i18n.StripTags(i18n.T("Change any of them in <0>Settings</0>."))
}
