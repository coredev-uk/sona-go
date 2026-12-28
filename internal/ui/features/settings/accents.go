package settings

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// accentDefault is the radio value of "Theme default": no accent chosen, the
// theme's own colour. No accent ID is spelt so.
const accentDefault = "default"

// accentSwatch is the diameter of an accent's colour disc.
const accentSwatch = 20

// The accents sit in a grid of equal cells, three to a row (six choices make
// two even rows; high contrast's seven end a row short), each at most
// accentCellMax wide.
const (
	accentColumns = 3
	accentGap     = 8
	accentCellMax = 168
)

// accentName is an accent's name in the user's language. Each is a literal
// msgid, so it is looked up here, not in a table of strings.
func accentName(id string) string {
	switch id {
	case "":
		return i18n.T("Theme default")
	case "amber":
		return i18n.T("Amber")
	case "gold":
		return i18n.T("Gold")
	case "lime":
		return i18n.T("Lime")
	case "sky":
		return i18n.T("Sky")
	case "teal":
		return i18n.T("Teal")
	case "rose":
		return i18n.T("Rose")
	}
	return id
}

// accentRow is the Accent row under the theme gallery: the colour that marks
// what plays, for the themes that offer a choice of it (Sona's own). It shows
// nothing for the others, whose spot colour is their palette's.
func (s *settings) accentRow(off func() bool) {
	offers := func() bool {
		theme.CurrentLook()
		return len(theme.Active().Accents()) > 0
	}
	ui.Show(offers, func() {
		s.row(rowOpts{
			ID: "accent", Title: i18n.T("Accent"), Stacked: true,
			Desc: i18n.T("The colour that marks what plays: the play button, the progress and the song that is playing. Each theme keeps its own."),
		}, func() ui.Element { return s.accentChoice(off) })
	})
}

// accentChoice is the accents as swatches with their names, all in view at
// once: radio buttons, so Tab reaches the chosen one and the arrow keys
// choose (each choice saves at once), as in the gallery above. The chosen one
// carries a check in its disc and a ring, so colour alone never says which.
// The swatches are those of the theme in use, made again when it changes; the
// choice is a signal that follows the accent, so the focus stays on the one
// chosen. It returns the group, which Find focuses.
func (s *settings) accentChoice(off func() bool) ui.Element {
	sel := bound(func() string {
		theme.CurrentLook()
		return accentValue(theme.ActiveAccent())
	})
	chosen := func() {
		next := sel.Peek()
		if next == accentValue(theme.ActiveAccent()) {
			return
		}
		id := theme.Active().ID
		if next == accentDefault {
			next = ""
		}
		s.save(func(n *config.Settings) {
			if next == "" {
				delete(n.Accents, id)
				return
			}
			if n.Accents == nil {
				n.Accents = map[string]string{}
			}
			n.Accents[id] = next
		})
	}
	return ui.RadioGroup(func() {
		ui.DynamicOn(activeTheme, func(string) {
			th := theme.Active()
			dark := theme.Dark()
			ids := append([]string{""}, th.Accents()...)
			for start := 0; start < len(ids); start += accentColumns {
				ui.Row().Key("row:"+strconv.Itoa(start)).Style(style.Width(style.Fill), style.Gap(accentGap)).Children(func() {
					for _, id := range ids[start:min(start+accentColumns, len(ids))] {
						accentChip(th, id, sel, chosen, dark, off)
					}
					// A short last row keeps the cells' width, so the set reads as
					// one grid with no orphan stretched across the row.
					for i := len(ids) - start; i < accentColumns; i++ {
						ui.Box().Key("pad:"+strconv.Itoa(start+i)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
					}
				})
			}
		})
	}).Key("accents").
		Style(style.Direction(style.Vertical), style.Gap(accentGap), style.Width(style.Fill), style.MaxWidth(accentColumns*accentCellMax+(accentColumns-1)*accentGap)).Label(i18n.T("Accent"))
}

// accentValue is an accent's radio value: its ID, or accentDefault for none.
func accentValue(id string) string {
	if id == "" {
		return accentDefault
	}
	return id
}

// accentChip is one accent: a disc of its colour (with a check when chosen)
// and its name, in a cell of the grid.
func accentChip(th *theme.Theme, id string, sel *ui.Signal[string], chosen func(), dark bool, disabled func() bool) {
	tk := theme.Current()
	v, name := accentValue(id), accentName(id)
	checked := func() bool { return sel.Get() == v }
	fill, glyph := th.AccentColors(id, dark)
	ring := style.BoxShadow{Spread: 2, Color: theme.C("ink")}
	hover := theme.C("hover")
	r := ui.RadioBase(sel, v).Key("accent:"+v).Style(style.Direction(style.Horizontal), style.Gap(8), style.Align(style.Center), style.Padding(6, 10, 6, 8), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Radius(tk.Radius["lg"]), style.Background(theme.C("surface")), style.Cursor(style.CursorPointer),
		style.Dynamic(func() style.Attr {
			var a []style.Attr
			if disabled() {
				a = append(a, style.Opacity(0.5))
			} else {
				a = append(a, style.Hover(style.Background(hover)))
			}
			if checked() {
				a = append(a, style.Shadow(ring))
			}
			return style.Of(a...)
		})).Label(name).Disabled(disabled).OnChange(chosen)
	keepfocus.Mark(r, "settings.accent."+v)
	r.Children(func() {
		ui.Row().Key("disc").Style(style.Width(accentSwatch), style.Height(accentSwatch), style.Radius(accentSwatch/2), style.Background(fill), style.Justify(style.Center), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			ui.Show(checked, func() {
				ui.Icon(theme.Icon("check")).Key("check").Style(style.FontSize(14), style.TextColor(glyph))
			})
		})
		theme.Text(name, "ui").Style(style.Dynamic(func() style.Attr {
			if checked() {
				return style.FontWeight(600)
			}
			return style.FontWeight(500)
		}), style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
	})
}
