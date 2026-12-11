package settings

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// crossfadeRows are Crossfade and, while it is on, its length (1-12 s).
func (s *settings) crossfadeRows(st func() config.Settings, caps services.Capabilities) {
	title := i18n.T("Crossfade")
	if !caps.Playback.Crossfade {
		s.unavailableRow("crossfade", title, "")
		return
	}
	on := func() bool { return st().Crossfade.Enabled }
	s.switchRow(rowOpts{
		ID:    "crossfade",
		Title: title,
		Desc:  i18n.T("Fades each song into the next instead of playing them back to back. Songs that follow each other on the same album always play without a gap, as they were mastered."),
	}, on, false, func(v bool) {
		s.save(func(x *config.Settings) { x.Crossfade.Enabled = v })
	})
	ui.Show(on, func() {
		s.row(rowOpts{
			ID:    "crossfade-seconds",
			Title: i18n.T("Crossfade length"),
			Desc:  i18n.T("How long the end of one song overlaps the start of the next. Applies from the next song."),
		}, func() ui.Element {
			// The length follows the thumb while it moves and is saved on release.
			v := bound(func() float64 { return float64(st().Crossfade.Seconds) })
			var sl ui.Element
			ui.Row().Key("fade").Style(style.Width(selectWidth), style.Align(style.Center), style.Gap(12)).Children(func() {
				sl = kit.Slider(v, config.MinCrossfadeSeconds, config.MaxCrossfadeSeconds, kit.SliderOpts{
					A11yLabel: i18n.T("Crossfade length"),
					ValueText: func() string {
						return i18n.T("{seconds, plural, one {# second} other {# seconds}}", "seconds", int(v.Get()))
					},
					Step:  1,
					Range: theme.C("ink-muted"),
				})
				theme.Text(func() string { return i18n.T("{seconds} s", "seconds", int(v.Get())) }, "meta").
					Style(style.TextColor(theme.C("ink-muted")), style.Width(36), style.TextAlign(style.End))
			})
			return kit.SliderCommitted(sl, func() {
				if n := int(v.Peek()); n != s.cfgNow().Crossfade.Seconds {
					s.save(func(x *config.Settings) { x.Crossfade.Seconds = n })
				}
			})
		})
	})
}
