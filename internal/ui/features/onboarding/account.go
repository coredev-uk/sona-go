package onboarding

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// accountStep is the Apple Music step: the account dialog's own sign-in (the
// native form, then the browser and token fallbacks, with its keyring
// notices; its Sign in sits in the setup's foot as the step's primary
// action), or, once signed in, a line saying so. Nothing about the account
// itself is shown here (AccountStep.tsx).
func (o *onboarding) accountStep() {
	auth := o.authQ()
	state := func() string { return auth.Get().Data.State }
	ui.Show(func() bool { return account.HasAccount(state()) }, func() {
		well().Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Start)).Children(func() {
			statusIcon("circle-check", "positive").Style(s.Margin(2, 0, 0, 0))
			ui.Column().Key("words").Children(func() {
				theme.Text(func() string {
					if state() == "validating" {
						return i18n.T("Checking your sign-in…")
					}
					return i18n.T("Signed in to Apple Music")
				}, "ui").Style(s.FontWeight(500), s.TextColor(theme.C("ink")))
				theme.Text(i18n.T("Your library syncs in the background while you carry on."), "sub").Style(s.TextColor(theme.C("ink-muted")))
			})
		})
	}, func() {
		o.section().Build(true)
	})
}

// section is the step's sign-in section, made when the step is reached
// (AccountSection mounts with the step, so its form starts afresh each time).
func (o *onboarding) section() *account.Section {
	if o.sec == nil {
		o.sec = account.New(o.deps)
	}
	return o.sec
}
