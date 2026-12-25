package onboarding

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// welcomeStep is the first step: what the setup covers, the language (once there is one besides
// English to choose), then the two things whole songs need and where each
// stands (the download is already running), so nothing about playback is a
// surprise later (WelcomeStep.tsx).
func (o *onboarding) welcomeStep() {
	view, status := o.widevineOf()
	signedIn := signedInOf(o.authQ())
	ui.Column().Key("welcome").Style(style.Width(style.Fill), style.Gap(24)).Children(func() {
		theme.Text(i18n.T("A few short steps sign you in and set how it plays, looks and starts. Each can be skipped and changed later in Settings."), "ui").
			Style(style.TextColor(theme.C("ink")), style.MaxWidth(480))
		o.languageRow()
		stepGroup("needs", i18n.T("What Whole Songs Need"), func() {
			list("needs", []listRow{
				{build: func() {
					need(i18n.T("Apple Music"), func() string {
						if signedIn() {
							return i18n.T("Signed in")
						}
						return i18n.T("Next step")
					}, signedIn, i18n.T("A subscription, signed in to Sona. Browsing works without one."))
				}},
				{when: func() bool { return view() != viewNotNeeded }, build: func() {
					need(i18n.T("Widevine"), func() string { return widevineShort(view(), status()) },
						func() bool { return view() == viewReady },
						i18n.T("Google's component that plays protected songs. Sona downloads it by itself."))
				}},
			})
		})
	})
}

// need is one thing whole songs need: its name and what it is, then where it
// stands now, with a check once it is done.
func need(name string, state func() string, done func() bool, what string) {
	ui.Row().Key("need:"+name).Style(style.Width(style.Fill), style.Gap(24), style.Padding(10, 0), style.Align(style.Start), style.Justify(style.SpaceBetween)).Children(func() {
		words(name, what)
		ui.Show(func() bool { return state() != "" }, func() {
			ui.Row().Key("state").Style(style.NoShrink(true), style.Gap(6), style.Align(style.Center), style.Margin(1, 0, 0, 0)).Children(func() {
				ui.Show(done, func() { statusIcon("circle-check", "positive").Style(style.FontSize(14)) })
				theme.Text(state, "sub").Style(style.TextColor(theme.C("ink")))
			})
		})
	})
}

// automatic is the Language select's value for Automatic (the setting's "").
const automatic = "automatic"

// languageRow is the language, once there is one besides English to choose
// (as in Settings → General): changing it sets the language.
func (o *onboarding) languageRow() {
	settings := o.settingsQ()
	type offered struct {
		items []kit.SelectItem
		ok    bool
	}
	choices := ui.NewMemoFunc(func() offered {
		r := settings.Get()
		current := ""
		if r.HasData {
			current = r.Data.Language
		}
		options, ok := o.languageOptions(current)
		if !ok || !i18n.OffersLanguages(options, current) {
			return offered{}
		}
		items := []kit.SelectItem{kit.SelectOption(automatic, i18n.T("Automatic"))}
		for _, opt := range options {
			items = append(items, kit.SelectOption(opt.Tag, opt.Name))
		}
		return offered{items, true}
	}, nil)
	value := func() string {
		if l := settings.Get().Data.Language; l != config.LanguageAutomatic {
			return l
		}
		return automatic
	}
	ui.Show(func() bool { return choices.Get().ok }, func() {
		chosen := ui.NewSignal("")
		follow(chosen, value)
		ui.Row().Key("language").Style(style.Width(style.Fill), style.Gap(24), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Column().Key("words").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				theme.Text(i18n.T("Language"), "ui").Style(style.FontWeight(500), style.TextColor(theme.C("ink")))
				theme.Text(i18n.T("Automatic follows your Apple Music account and your system."), "sub").Style(style.TextColor(theme.C("ink-muted")))
			})
			kit.Select(chosen, func() []kit.SelectItem { return choices.Get().items },
				kit.SelectOpts{A11yLabel: i18n.T("Language"), Disabled: func() bool { return !settings.Get().HasData }}).
				Key("select").OnChange(func() {
				next := chosen.Peek()
				if next == automatic {
					next = config.LanguageAutomatic
				}
				o.setLanguage(next)
			})
		})
	})
}

// setLanguage saves the Language setting; Apple's content follows it too
// (l=), so every query refetches in the new language (useSetLanguage): once
// Go has saved it (settings:changed, followed in Init), not before, or the
// refetches would still read the old one.
func (o *onboarding) setLanguage(language string) {
	if s, ok := o.settingsNow(); ok && s.Language == language {
		return
	}
	o.language, o.languageAsked = language, true
	kit.UpdateSettings(o.env.Queries, o.env.Core, func(s *config.Settings) { s.Language = language })
}
