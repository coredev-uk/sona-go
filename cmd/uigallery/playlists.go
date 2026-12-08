package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

var textAreaState = struct{ text, empty, invalid, disabled *ui.Signal[string] }{ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")}

func init() {
	register(section{name: "Controls / TextArea", build: func(g *gallery) {
		s := &textAreaState
		controlsNote("kit.TextArea is a multi-line field on Input's face: three rows by default, Enter inserts a line break (the playlist dialog's description).")
		ui.Column().Style(style.Gap(10), style.Width(360)).Children(func() {
			kit.TextArea(s.text, kit.TextAreaOpts{A11yLabel: "Description"}).Key("a")
			kit.TextArea(s.empty, kit.TextAreaOpts{A11yLabel: "Placeholder", Placeholder: "Optional", Rows: 2}).Key("b")
			kit.TextArea(s.invalid, kit.TextAreaOpts{A11yLabel: "Invalid", Invalid: true, Rows: 2}).Key("c")
			kit.TextArea(s.disabled, kit.TextAreaOpts{A11yLabel: "Disabled", Disabled: true, Placeholder: "Disabled", Rows: 2}).Key("d")
		})
	}})
}
