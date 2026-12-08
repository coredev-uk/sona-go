package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// text is a Text in one of the theme's type styles ("body", "meta"…).
func text(str, style string) ui.Element {
	return theme.Text(str, style)
}

// heading starts a block of a section.
func heading(str string) {
	text(str, "heading").Style(s.TextColor(theme.C("ink")), s.Margin(24, 0, 4))
}

// note is a line of explanation.
func note(str string) {
	text(str, "secondary").Style(s.TextColor(theme.C("ink-muted")))
}

// labelled is a small caption over a component.
func labelled(label string, fn func()) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		text(label, "meta").Style(s.TextColor(theme.C("ink-faint")))
		fn()
	})
}

// knob is a labelled control of a section's playground.
func knob(label string, fn func()) {
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		text(label, "label").Style(s.TextColor(theme.C("ink-muted")), s.Width(96))
		fn()
	})
}

// panel is the surface a playground sits on.
func panel(fn func()) {
	ui.Column().Style(s.Gap(12), s.Padding(16), s.Radius(theme.Current().Radius["lg"]), s.Background(theme.C("surface")), s.BorderWidth(1), s.BorderColor(theme.C("line"))).Children(fn)
}
