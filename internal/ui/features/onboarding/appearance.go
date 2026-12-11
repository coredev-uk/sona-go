package onboarding

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// appearanceStep is Appearance: the theme as pictures, then reduce effects
// and motion artwork. Each applies at once, to the app behind the setup too
// (AppearanceStep.tsx).
func (o *onboarding) appearanceStep() {
	settings, caps := o.settingsQ(), o.capsQ()
	loaded := func() bool { return settings.Get().HasData }
	reduce := func() bool { r := settings.Get(); return r.HasData && r.Data.ReduceEffects }
	// Without the power state, motion artwork can't pause on battery.
	followsBattery := func() bool {
		if r := caps.Get(); r.HasData {
			return r.Data.PowerState
		}
		return true
	}
	motionHint := func() string {
		switch {
		case reduce():
			return i18n.T("Off while Reduce effects is on.")
		case followsBattery() && !settings.Get().Data.MotionArtwork.KeepOnBattery:
			return i18n.T("Plays the looping covers some albums have. Paused on battery power.")
		}
		return i18n.T("Plays the looping covers some albums have.")
	}
	ui.Column().Key("appearance").Style(style.Width(style.Fill), style.Gap(20)).Children(func() {
		o.themePicker(loaded, func() string { return settings.Get().Data.Theme })
		list("appearance", []listRow{
			{build: func() {
				switchRow("reduce-effects", i18n.T("Reduce effects"),
					i18n.T("Solid surfaces and no animation. Smoother on software rendering."),
					reduce, func() bool { return !loaded() }, func(on bool) {
						o.save(func(s *config.Settings) { s.ReduceEffects = on })
					}, nil)
			}},
			{build: func() {
				switchRow("motion-artwork", i18n.T("Motion artwork"), motionHint,
					func() bool { return loaded() && settings.Get().Data.MotionArtwork.Enabled && !reduce() },
					func() bool { return !loaded() || reduce() }, func(on bool) {
						o.save(func(s *config.Settings) { s.MotionArtwork.Enabled = on })
					}, nil)
			}},
		})
	})
}

// themePicker is the theme as three pictures to choose from (Settings →
// Appearance has the same setting as a list). The app behind the setup
// changes at once (ThemePicker). An unknown saved theme reads as System.
func (o *onboarding) themePicker(loaded func() bool, saved func() string) {
	value := func() string {
		if t := saved(); t == config.ThemeLight || t == config.ThemeDark {
			return t
		}
		return config.ThemeSystem
	}
	preview := func(mode string) func() {
		return func() { themePreview(mode) }
	}
	stepGroup("theme", i18n.T("Theme"), func() {
		choiceCards("theme", i18n.T("Theme"), value, []choice{
			{value: config.ThemeSystem, label: i18n.T("System"), hint: i18n.T("Follows your desktop"), picture: preview(config.ThemeSystem)},
			{value: config.ThemeLight, label: i18n.T("Light"), hint: i18n.T("Always light"), picture: preview(config.ThemeLight)},
			{value: config.ThemeDark, label: i18n.T("Dark"), hint: i18n.T("Always dark"), picture: preview(config.ThemeDark)},
		}, func() bool { return !loaded() }, func(next string) {
			o.save(func(s *config.Settings) { s.Theme = next })
		})
		theme.Text(i18n.T("More themes, including OLED and community palettes, are in Settings → Appearance."), "meta").
			Style(style.TextColor(theme.C("ink-muted")))
	})
}

// themePreview is the theme's picture: Sona's window in miniature in the
// light palette, the dark one, or, for System, the two halved. Decorative.
func themePreview(mode string) {
	radius := theme.Current().Radius["md"]
	edge := theme.C("ink").Alpha(0.2)
	light, dark := theme.TokensFor(false), theme.TokensFor(true)
	ui.Box().Key("preview:"+mode).Style(style.Width(style.Fill), style.AspectRatio(1.6), style.Radius(radius), style.Overflow(style.Clip)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			switch mode {
			case config.ThemeLight:
				kit.MiniWindow(p, r, light)
			case config.ThemeDark:
				kit.MiniWindow(p, r, dark)
			default:
				kit.MiniWindow(p, r, light)
				p.Clip(ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W - r.W/2, H: r.H}, 0, func() {
					kit.MiniWindow(p, r, dark)
				})
			}
			// The edge, over the picture so a dark window still shows on a dark card.
			p.Border(r, edge, 1, radius)
		})
}
