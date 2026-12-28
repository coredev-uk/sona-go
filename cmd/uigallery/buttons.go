package main

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

var (
	variantNames = []string{"Default", "Ghost", "Outline", "Play", "Destructive"}
	sizeNames    = []string{"MD", "SM", "XS"}
	iconNames    = []string{"", "play", "pause", "plus", "ellipsis", "shuffle", "search", "check", "x", "disc-3"}
)

// buttonKnobs is the Button playground's state.
var buttonKnobs = struct {
	label                     *ui.Signal[string]
	variant, size, clicks     *ui.Signal[int]
	icon                      *ui.Signal[string] // "none" for no icon
	toggle, pressed, disabled *ui.Signal[bool]
}{
	label: ui.NewSignal("Play"), variant: ui.NewSignal(0), size: ui.NewSignal(0), clicks: ui.NewSignal(0),
	icon: ui.NewSignal("play"), toggle: ui.NewSignal(false), pressed: ui.NewSignal(false), disabled: ui.NewSignal(false),
}

func init() {
	register(section{name: "Button", build: buttons})
}

func buttons(_ *gallery) {
	k := &buttonKnobs
	note("kit.Button: four variants and the destructive outline, three sizes; with no label it is a square showing its icon.")

	heading("Playground")
	panel(func() {
		knob("Label", func() {
			ui.TextInput(k.label).Label("Button label").Style(style.Width(200))
		})
		knob("Variant", func() {
			ui.Segmented(k.variant, variantNames...).Label("Variant")
		})
		knob("Size", func() {
			ui.Segmented(k.size, sizeNames...).Label("Size")
		})
		knob("Icon", func() {
			options := slices.Clone(iconNames)
			options[0] = "none"
			ui.Select(k.icon, options).Label("Icon").Style(style.Width(160))
		})
		knob("State", func() {
			ui.Checkbox(k.toggle, "Toggle")
			ui.Checkbox(k.pressed, "Pressed").Disabled(func() bool { return !k.toggle.Get() })
			ui.Checkbox(k.disabled, "Disabled")
		})
		ui.Row().Style(style.Gap(16), style.Align(style.Center), style.Padding(8, 0, 0)).Children(func() {
			// A button is a toggle or it is not for as long as it lives:
			// the knob makes it anew, the rest it follows.
			ui.Dynamic(func() {
				o := kit.ButtonOpts{
					Variant:   func() kit.ButtonVariant { return kit.ButtonVariant(k.variant.Get()) },
					Icon:      func() string { return iconOf(k.icon.Get()) },
					Disabled:  k.disabled,
					A11yLabel: "Playground button",
				}
				toggle := k.toggle.Get()
				if toggle {
					o.Pressed = k.pressed
				}
				// The size is static: a new size makes the button anew.
				o.Size = kit.ButtonSize(k.size.Get())
				kit.Button(k.label, o).Key("playground").OnClick(func() {
					k.clicks.Update(func(n int) int { return n + 1 })
					if toggle {
						k.pressed.Update(func(p bool) bool { return !p })
					}
				})
			})
			theme.Text(func() string { return fmt.Sprintf("%d clicks", k.clicks.Get()) }, "meta").Style(style.TextColor(theme.C("ink-faint")))
		})
	})

	heading("Variants, sizes and states")
	note("Hover and press a button to see its other faces; Tab to see the focus ring.")
	on := ui.NewSignal(true)
	for vi, vn := range variantNames {
		v := kit.ButtonVariant(vi)
		labelled(vn, func() {
			for si, sn := range sizeNames {
				s := kit.ButtonSize(si)
				ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(func() {
					text(sn, "meta").Style(style.TextColor(theme.C("ink-faint")), style.Width(24))
					kit.Button("Label", kit.ButtonOpts{Variant: v, Size: s})
					kit.Button("Label", kit.ButtonOpts{Variant: v, Size: s, Icon: "plus"})
					kit.Button("", kit.ButtonOpts{Variant: v, Size: s, Icon: "play", A11yLabel: "Play"})
					kit.Button("Pressed", kit.ButtonOpts{Variant: v, Size: s, Pressed: on})
					kit.Button("Disabled", kit.ButtonOpts{Variant: v, Size: s, Disabled: true})
					kit.Button("", kit.ButtonOpts{Variant: v, Size: s, Icon: "play", Disabled: true, A11yLabel: "Play"})
				})
			}
		})
	}
}

// iconOf is the icon a choice of the Icon knob names.
func iconOf(choice string) string {
	if choice == "none" {
		return ""
	}
	return choice
}
