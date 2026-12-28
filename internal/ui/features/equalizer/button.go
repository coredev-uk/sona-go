package equalizer

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// controlOrder is the button's place among the player bar's controls: after
// the queue button and the Mini player button (v0.2.0's EqualizerButton).
const controlOrder = module.ControlsAfterQueue + 20

// button is the player bar's way to the equaliser, a dot under the glyph
// while it is on (v0.2.0's EqualizerButton). Absent where the platform's
// playback has no equaliser.
func (e *equalizer) button() {
	if !e.supported() {
		return
	}
	settings := e.settingsQuery()
	on := ui.NewMemo(func() bool {
		r := settings.Get()
		return r.HasData && r.Data.Audio.Equalizer.Enabled
	})
	ui.Box().Key("equalizer").Children(func() {
		// Muted is made once: the button is made anew as the equaliser turns on or off.
		ui.DynamicOn(on.Get, func(on bool) {
			name := i18n.T("Equaliser")
			if on {
				name = i18n.T("Equaliser (on)")
			}
			kit.Button("", kit.ButtonOpts{
				Variant: kit.Ghost, Size: kit.SizeSM, Icon: "sliders-vertical", Muted: !on, A11yLabel: name,
				Keys: e.env.KeysOf("equalizer.open"),
			}).OnClick(func() { e.env.Nav.Push(path) })
		})
		ui.Show(on, func() {
			ui.Row().Key("on").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(2), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Children(func() {
				ui.Box().Style(style.Width(4), style.Height(4), style.Radius(2), style.Background(theme.C("ink")))
			})
		})
	})
}
