package onboarding

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The parts the steps are made of (parts.tsx). They are made once, where a
// step is: what a setting changes follows its function (a bool or a string
// that reads the memos of the step), never the step made again.

// no is a condition that is never met.
func no() bool { return false }

// follow keeps sig at what get gives: a control that shows a setting is a
// signal the control writes as the user changes it, and the setting writing
// back (or being put back by a failed save) writes it again. It sets sig
// each time what get reads changes, not only when the value does.
func follow[T comparable](sig *ui.Signal[T], get func() T) {
	ui.WatchFunc(get, func(v, _ T) { sig.Set(v) }, nil)
}

// stepGroup is a part of a step: a heading one level under the step's
// title (h3; the dialog's title is the h2), then its controls. The group is
// named by the heading, so assistive technology reads it as a region.
func stepGroup(id, title string, build func()) {
	ui.Column().Key("group:"+id).Style(s.Width(s.Fill), s.Gap(8)).Role(ui.RoleGroup).Label(title).Children(func() {
		theme.Text(title, "ui").Style(s.FontWeight(600), s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(3)
		build()
	})
}

// choice is one choice of two or three for choiceCards.
type choice struct {
	value, label, hint string
	// picture is drawn over the label (the theme's windows); nil for none.
	picture func()
}

// choiceCards is one choice of two or three, as cards side by side: radio
// buttons, so Tab reaches the chosen one and the arrow keys choose (each
// choice saves at once, onChange). The chosen card takes an ink ring and a
// filled dot; the dot keeps the choice readable without the ring's weight.
// The group is named by group (the heading above it). value is the setting,
// followed; disabled is a condition, followed.
func choiceCards(id, group string, value func() string, choices []choice, disabled func() bool, onChange func(value string)) {
	chosen := ui.NewSignal("")
	follow(chosen, value)
	ui.RadioGroup(func() {
		for _, ch := range choices {
			choiceCard(ch, chosen, disabled, onChange)
		}
	}).Key(id).
		Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Align(s.Stretch)).Label(group)
}

func choiceCard(ch choice, chosen *ui.Signal[string], disabled func() bool, onChange func(value string)) {
	hovered := ui.NewSignal(false)
	checked := func() bool { return chosen.Get() == ch.value }
	look := s.Dynamic(func() s.Attr {
		var attrs []s.Attr
		if hovered.Get() && !disabled() {
			attrs = append(attrs, s.Background(theme.C("hover")))
		}
		if checked() {
			attrs = append(attrs, s.Shadow(s.BoxShadow{Spread: 2, Color: theme.C("ink")}))
		}
		return s.Of(attrs...)
	})
	card := ui.RadioBase(chosen, ch.value).Key("card:"+ch.value).
		Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(12), s.Align(s.Start), s.Radius(theme.Current().Radius["md"]), s.Background(theme.C("surface")), s.Cursor(s.CursorPointer), look).
		Label(ch.label).Description(ch.hint).Disabled(disabled)
	card.OnHover(func(in bool) { hovered.Set(in) })
	card.OnChange(func() { onChange(chosen.Peek()) })
	card.Children(func() {
		ui.Column().Key("body").Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
			if ch.picture != nil {
				ch.picture()
			}
			ui.Row().Key("line").Style(s.Gap(10), s.Align(s.Start)).Children(func() {
				dot := ui.Row().Key("dot").Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Margin(2, 0, 0, 0), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(theme.C("control-line")),
					s.Dynamic(func() s.Attr {
						if checked() {
							return s.BorderColor(theme.C("ink"))
						}
						return s.Of()
					}))
				dot.Children(func() {
					ui.Show(checked, func() {
						ui.Box().Key("fill").Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(theme.C("ink")))
					})
				})
				ui.Column().Key("words").Style(s.Shrink(1), s.MinWidth(0)).Children(func() {
					theme.Text(ch.label, "ui").Style(s.FontWeight(500), s.TextColor(theme.C("ink")))
					theme.Text(ch.hint, "sub").Style(s.TextColor(theme.C("ink-muted")))
				})
			})
		})
	})
}

// switchRow is an on/off choice: its name and one line on what it does, the
// switch at the end (named by the label and described by the hint). hint is a
// string or a function giving one; checked and disabled are followed.
// children builds what sits under it while it applies (crossfade's length).
func switchRow[V ui.StringValue](id, label string, hint V, checked, disabled func() bool, onChange func(on bool), children func()) {
	ui.Column().Key("row:"+id).Style(s.Width(s.Fill), s.Padding(12, 0)).Children(func() {
		ui.Row().Key("head").Style(s.Width(s.Fill), s.Gap(24), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			words(label, hint)
			on := ui.NewSignal(false)
			follow(on, checked)
			sw := kit.Switch(on, kit.SwitchOpts{A11yLabel: label, Disabled: disabled}).Key("switch").Description(hint)
			sw.OnChange(func() {
				if now := on.Peek(); now != checked() {
					onChange(now)
				}
			})
		})
		if children != nil {
			children()
		}
	})
}

// words is a row's left side: its title and the line under it (a string, or
// a function giving one).
func words[V ui.StringValue](title string, line V) {
	ui.Column().Key("words").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
		theme.Text(title, "ui").Style(s.FontWeight(500), s.TextColor(theme.C("ink")))
		theme.Text(line, "sub").Style(s.TextColor(theme.C("ink-muted")))
	})
}

// listRow is a row of a list: build makes it, and it is there while when
// holds (always, for nil).
type listRow struct {
	when  func() bool
	build func()
}

// list lays rows out as one list, divided by the structural line between the
// rows that show (SwitchList, and the divide-y lists of the welcome and the
// last step).
func list(id string, rows []listRow) {
	if len(rows) == 0 {
		return
	}
	shown := func(i int) bool { return rows[i].when == nil || rows[i].when() }
	ui.Column().Key("list:" + id).Style(s.Width(s.Fill)).Children(func() {
		for i, row := range rows {
			if i > 0 {
				ui.Show(func() bool {
					if !shown(i) {
						return false
					}
					for j := range i {
						if shown(j) {
							return true
						}
					}
					return false
				}, func() { theme.Hairline() })
			}
			ui.Show(func() bool { return shown(i) }, func() {
				ui.Column().Key(-1 - i).Style(s.Width(s.Fill)).Children(row.build)
			})
		}
	})
}

// well is a flat block on the surface tone, for a step's one status
// (Widevine, the sign-in); build its content in the returned row's Children.
func well() ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16), s.Radius(theme.Current().Radius["md"]), s.Background(theme.C("surface")))
}

// loading is a step's loading state: a surface block at about the height of
// what will land, a busy status read as "Loading".
func loading(height float32) ui.Element {
	return ui.Box().Key("loading").Style(s.Width(s.Fill), s.Height(height), s.Radius(theme.Current().Radius["md"]), s.Background(theme.C("surface"))).Role(ui.RoleStatus).Busy(true).Label(i18n.T("Loading"))
}

// statusIcon is a small coloured icon beside text in a status line.
func statusIcon(name, colour string) ui.Element {
	return ui.Icon(theme.Icon(name)).Key("icon").Style(s.FontSize(16), s.TextColor(theme.C(colour)), s.NoShrink(true))
}
