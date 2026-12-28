package inspect

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// guide is the width of one level of indentation, and of the arrow of a
// container: a column the rule of each level runs down.
const guide = 16

// labelWidth is the ledger's label column.
const labelWidth = 200

// Token colours of a JSON value, from the palette that every theme validates
// as text on every background it sits on (theme.Validate's textTokens): the
// key is muted, a string ink, a number green, a boolean red, a null faint.
// Colour is never the only sign: strings are in quotes, a null says "null".
func tokenColour(k jkind, key bool) s.Color {
	if key {
		return theme.C("ink-muted")
	}
	switch k {
	case jNumber:
		return theme.C("positive")
	case jBool:
		return theme.C("danger")
	case jNull:
		return theme.C("ink-faint")
	}
	return theme.C("ink")
}

// tokenNames are the palette tokens tokenColour reads, for the test that
// they stay among those every theme validates and stay distinct.
var tokenNames = map[string]string{"key": "ink-muted", "string": "ink", "number": "positive", "boolean": "danger", "null": "ink-faint"}

// ledgerItem is a ledger row with whether a wider gap goes before it.
type ledgerItem struct {
	ledgerRow
	gap bool
}

// hotOf is a reader of whether a row shows its actions: the pointer is on
// it, or it is the one chosen (the keyboard's). It takes the row's OnHover.
func hotOf(row ui.Element, chosen func() bool) func() bool {
	on := ui.NewSignal(false)
	row.OnHover(func(in bool) { on.Set(in) })
	return func() bool { return on.Get() || chosen() }
}

// actions are what the pointer finds on a row it is over: Copy value, Copy
// path and, for a link, Open. They are for the pointer alone and stay off the
// accessibility tree, where a button inside a row could not be reached: the
// keyboard and assistive technology have the same three in the foot, acting on
// the row chosen, and Enter and Ctrl+Shift+C.
func (in *inspector) actions(value, path, link string) {
	ui.Row().Key("acts").Style(s.NoShrink(true), s.Gap(2), s.Align(s.Center)).Role(ui.RoleNone).Children(func() {
		btn := func(key, icon, label string, run func()) {
			b := ui.Box().Key(key).Style(s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(theme.Current().Radius["md"]), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(theme.C("hover")))).Role(ui.RoleNone).Label(label)
			b.Children(func() { theme.Glyph(icon, 12, theme.GlyphOpts{Color: theme.C("ink-muted")}) })
			kit.Tooltip(b, label)
			b.OnClick(run)
		}
		if link != "" {
			btn("open", "external-link", i18n.T("Open"), func() { in.openLink(link) })
		}
		btn("cv", "copy", i18n.T("Copy value"), func() { in.copy(value, i18n.T("Copied")) })
		if path != "" {
			btn("cp", "link-2", i18n.T("Copy path"), func() { in.copy(path, i18n.T("Copied path")) })
		}
	})
}

// ledger is a label/value table of rows: the label muted in a column of 200
// DIPs, the value in ink and selectable. Up and Down choose a row, Enter
// copies its value and Ctrl+Shift+C its label; the pointer shows the same on
// a row as buttons.
func (in *inspector) ledger(st *ledgerState, rows []ledgerRow, label string) {
	if len(rows) == 0 {
		in.empty(i18n.T("Nothing to show"), i18n.T("Go has no fields for this item."))
		return
	}
	items := make([]ledgerItem, len(rows))
	for i, r := range rows {
		items[i] = ledgerItem{r, i > 0 && rows[i-1].group != r.group}
	}
	list := ui.List(items, func(it ledgerItem) string { return it.label }, func(it ledgerItem, r ui.ListRow) {
		in.ledgerRow(it, r)
	}).Select(st.chosen).Style(s.Grow(1), s.Width(s.Fill), s.Padding(4, 24)).Label(label)
	st.list = list
	in.keys(list.Key("ledger"))
}

// keys is Enter and Ctrl+Shift+C on a list or tree: Copy value and Copy path of
// the row chosen.
func (in *inspector) keys(list ui.Element) {
	list.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key != ui.KeyEnter || ev.Mods != 0 {
			return false
		}
		sel := in.selection()
		if !sel.ok() {
			return false
		}
		in.copy(sel.value(), i18n.T("Copied"))
		return true
	})
	list.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyC, func() {
		if sel := in.selection(); sel.ok() {
			in.copy(sel.path(), i18n.T("Copied path"))
		}
	})
}

// selection is the row chosen in the tab shown: what Copy value and Copy path
// put on the clipboard, and the link Open opens ("" for none).
type selection struct {
	node *jnode
	row  *ledgerRow
}

func (s selection) ok() bool { return s.node != nil || s.row != nil }

func (s selection) value() string {
	if !s.ok() {
		return ""
	}
	if s.node != nil {
		return s.node.copyValue()
	}
	return s.row.copy
}

func (s selection) path() string {
	if !s.ok() {
		return ""
	}
	if s.node != nil {
		return s.node.path
	}
	return s.row.label
}

func (s selection) link() string {
	if !s.ok() {
		return ""
	}
	if s.node != nil {
		if s.node.kind == jString && isWebLink(s.node.text) {
			return s.node.text
		}
		return ""
	}
	return s.row.url
}

// selection reads the row chosen (followed).
func (in *inspector) selection() selection {
	in.ver.Track()
	d := in.data
	if d == nil || in.err != nil || in.loading {
		return selection{}
	}
	if t := in.treeShown(); t != nil {
		if n := t.chosenNode(); n != nil {
			return selection{node: n}
		}
		return selection{}
	}
	var rows []ledgerRow
	var st *ledgerState
	switch {
	case in.tab.Get() == tabOverview && in.view.Get() == 0:
		rows, st = d.overview, &in.lists[0]
	case in.tab.Get() == tabLibrary:
		rows, st = d.library, &in.lists[1]
	default:
		return selection{}
	}
	label := st.chosen.Get()
	for i := range rows {
		if rows[i].label == label {
			return selection{row: &rows[i]}
		}
	}
	return selection{}
}

// treeShown is the tree of the tab shown, nil for a ledger (followed).
func (in *inspector) treeShown() *jtree {
	in.ver.Track()
	d := in.data
	switch {
	case d == nil:
		return nil
	case in.tab.Get() == tabApple:
		return d.apple
	case in.tab.Get() == tabAddon:
		return d.addon
	case in.tab.Get() == tabOverview && in.view.Get() == 1:
		return d.mapped
	}
	return nil
}

func (in *inspector) ledgerRow(it ledgerItem, lr ui.ListRow) {
	gap := float32(0)
	if it.gap {
		gap = 12
	}
	row := ui.Row().Style(s.Width(s.Fill), s.Gap(24), s.Padding(7+gap, 0, 7, 0), s.Align(s.Start), s.Radius(theme.Current().Radius["md"]))
	hot := hotOf(row, lr.Selected)
	row.Children(func() {
		theme.Text(it.label, "secondary").Key("l").Style(s.TextColor(theme.C("ink-muted")), s.Width(labelWidth), s.Shrink(0)).Unselectable()
		ui.Row().Key("v").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8), s.Align(s.Start)).Children(func() {
			in.ledgerValue(it.ledgerRow)
		})
		if it.copy != "" || it.url != "" {
			ui.Show(hot, func() { in.actions(it.copy, "", it.url) })
		}
	})
}

// ledgerValue is the value of a row: a swatch and its hex, a link, tabular
// figures, a null in faint ink, a muted note after it.
func (in *inspector) ledgerValue(r ledgerRow) {
	if r.kind == rowColour {
		ui.Box().Key("sw").Style(s.Width(14), s.Height(14), s.NoShrink(true), s.Margin(2, 0, 0, 0), s.Radius(3), s.Background(r.colour), s.BorderWidth(1), s.BorderColor(theme.C("edge"))).Role(ui.RoleImage).Label(r.value)
	}
	switch r.kind {
	case rowLink, rowArt:
		l := ui.Link(r.value, "").Key("link").Style(s.FontSize(13), s.FixedLineHeight(18), s.TextColor(theme.C("ink")), s.Underline(true), s.Shrink(1), s.MinWidth(0))
		l.OnClick(func() {
			in.openLink(r.url)
		})
	default:
		attrs := []s.Attr{s.TextColor(ledgerColour(r.kind)), s.Shrink(1), s.MinWidth(0)}
		if r.kind == rowNumber {
			theme.Figures(r.value, "secondary").Key("t").Style(attrs...).Selectable()
		} else {
			theme.Text(r.value, "secondary").Key("t").Style(attrs...).Selectable()
		}
	}
	if r.note != "" {
		theme.Figures(r.note, "secondary").Key("n").Style(s.TextColor(theme.C("ink-muted")), s.Shrink(1), s.MinWidth(0)).Unselectable()
	}
}

// ledgerColour is the colour of a ledger value: ink, a null faint. The ledger
// is for reading, so numbers and booleans keep the ink; the JSON views colour
// them.
func ledgerColour(k rowKind) s.Color {
	if k == rowNull {
		return tokenColour(jNull, false)
	}
	return tokenColour(jString, false)
}

// empty is a tab with nothing in it: what is missing, and why.
func (in *inspector) empty(title, why string) {
	ui.Column().Key("empty").Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Padding(24)).Children(func() {
		theme.Text(title, "heading").Key("t").Style(s.TextColor(theme.C("ink")))
		theme.Text(why, "secondary").Key("d").Style(s.TextColor(theme.C("ink-muted")))
	})
}

// treeView is a payload as a tree: a filter field, then the rows. note is the
// line under the field (where the payload came from).
func (in *inspector) treeView(t *jtree, note, label string) {
	if t == nil {
		in.empty(i18n.T("Nothing to show"), "")
		return
	}
	ui.Watch(t.query.Get, func(string, string) { t.setFilter() })
	ui.Row().Key("filter-row").Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(16), s.Align(s.Center), s.Padding(12, 24, 8)).Children(func() {
		field := kit.SearchField(t.query, kit.SearchFieldOpts{
			Placeholder: i18n.T("Filter keys and values"), A11yLabel: i18n.T("Filter {what}", "what", label), Width: 320,
		})
		field.Key("filter")
		in.filter = func() { field.Focus() }
		ui.OnCleanup(func() { in.filter = nil })
		ui.Show(func() bool { t.ver.Track(); return t.keep != nil && t.matches > 0 }, func() {
			theme.FiguresOf(func() string {
				t.ver.Track()
				return i18n.T("{count, plural, one {# match} other {# matches}}", "count", t.matches)
			}, "meta").Key("count").Style(s.TextColor(theme.C("ink-muted"))).Role(ui.RoleStatus)
		})
		if note != "" {
			theme.Text(note, "meta").Key("note").Style(s.TextColor(theme.C("ink-muted")), s.Grow(1), s.MinWidth(0))
		}
	})
	ui.Show(t.noMatches, func() {
		in.empty(i18n.T("No matches"), i18n.T("No key or value holds “{query}”.", "query", t.query.Peek()))
	}, func() {
		tree := ui.Tree(t.roots, func(n *jnode) *jnode { return n }, t.children, func(n *jnode, r ui.TreeRow) { in.treeRow(t, n) }).
			Select(t.chosen).Expanded(t.open).Indent(guide).Prefix(in.prefix).
			Style(s.Grow(1), s.Width(s.Fill), s.Padding(0, 24, 4)).Label(label)
		in.keys(tree.Key("tree"))
		ui.Show(t.hasMore, func() {
			ui.Row().Key("more").Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 24), s.Gap(12), s.Align(s.Center)).Children(func() {
				theme.FiguresOf(func() string {
					t.ver.Track()
					return i18n.T("Showing the first {shown} of {matches} matches", "shown", t.shown, "matches", t.matches)
				}, "meta").Key("t").Style(s.TextColor(theme.C("ink-muted")))
				kit.Button(i18n.T("Show more"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeXS}).Key("more-btn").OnClick(t.more)
			})
		})
	})
}

// prefix is the start of a row: one column of rule per level of depth, then
// the arrow of a container.
func (in *inspector) prefix(r ui.TreeRow) {
	for d := range r.Depth() {
		ui.Box().Key("g"+strconv.Itoa(d)).Style(s.Width(guide), s.NoShrink(true), s.AlignSelf(s.Stretch)).Role(ui.RoleNone).
			Draw(func(p *ui.Painter, rc ui.Rect) {
				p.Fill(ui.Rect{X: rc.X + guide/2, Y: rc.Y, W: 1, H: rc.H}, theme.C("line"), 0)
			})
	}
	arrow := r.Arrow().Style(s.Width(guide), s.Height(guide), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center))
	if r.HasChildren() {
		arrow.Children(func() {
			ui.Show(r.Expanded, func() {
				theme.Glyph("chevron-down", 12, theme.GlyphOpts{Color: theme.C("ink-muted")}).Key("chev")
			}, func() {
				theme.Glyph("chevron-right", 12, theme.GlyphOpts{Color: theme.C("ink-muted")}).Key("chev")
			})
		})
	}
}

// treeRow is the content of one row: the key, then the value or, for a
// container, how much is in it while it is folded.
func (in *inspector) treeRow(t *jtree, n *jnode) {
	row := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(3, 8, 3, 4), s.Align(s.Start))
	hot := hotOf(row, func() bool { return t.chosen.Get() == n })
	row.Children(func() {
		if n.key != "" {
			theme.Text(n.key, "secondary").Key("k").Style(s.TextColor(tokenColour(n.kind, true)), s.FontWeight(500), s.Shrink(0)).Unselectable()
		}
		in.treeValue(t, n)
		ui.Box().Key("sp").Style(s.Grow(1))
		ui.Show(hot, func() {
			link := ""
			if n.kind == jString && isWebLink(n.text) {
				link = n.text
			}
			in.actions(n.copyValue(), n.path, link)
		})
	})
}

func (in *inspector) treeValue(t *jtree, n *jnode) {
	switch {
	case n.container():
		ui.Show(func() bool { return len(n.kids) == 0 || !t.open.Has(n) }, func() {
			theme.Figures(n.summary(), "secondary").Key("s").Style(s.TextColor(theme.C("ink-faint")), s.Shrink(0)).Unselectable()
		})
	case n.kind == jString && isWebLink(n.text):
		// Text that opens the link, not a link control: the row is a tree
		// item, which a control may not sit in.
		l := ui.Text(strconv.Quote(n.text)).Key("link").Style(s.FontSize(13), s.FixedLineHeight(18), s.TextColor(tokenColour(jString, false)), s.Underline(true), s.Shrink(1), s.MinWidth(0), s.Cursor(s.CursorPointer))
		l.OnClick(func() {
			in.openLink(n.text)
		})
	default:
		attrs := []s.Attr{s.TextColor(tokenColour(n.kind, false)), s.Shrink(1), s.MinWidth(0)}
		if n.kind == jNumber {
			theme.Figures(n.value(), "secondary").Key("v").Style(attrs...).Unselectable()
		} else {
			theme.Text(n.value(), "secondary").Key("v").Style(attrs...).Unselectable()
		}
	}
}
