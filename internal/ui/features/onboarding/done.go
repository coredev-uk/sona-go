package onboarding

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// goToStep moves the open setup to a step.
func (o *onboarding) goToStep(step string) { o.env.Surfaces.SetSetupStep(step) }

// doneStep is the last step: what is still to do (signing in, a Widevine
// download that hasn't finished), each with the way back to its step, or that
// everything is ready. Reaching it marks the setup finished (the layer does,
// once per arrival); Done closes it (DoneStep.tsx).
func (o *onboarding) doneStep() {
	signedIn := signedInOf(o.authQ())
	view, status := o.widevineOf()
	pending := func() bool { v := view(); return v == viewWaiting || v == viewDownloading }
	failed := func() bool { return view() == viewFailed }
	noPlayback := func() bool { v := view(); return v == viewUnavailable || v == viewUnsupported }
	left := func() bool { return !signedIn() || pending() || failed() }
	widevine := func() string { return widevineShort(view(), status()) }

	ui.Show(left, func() {
		stepGroup("left", i18n.T("Still to Do"), func() {
			list("left", []listRow{
				{when: func() bool { return !signedIn() }, build: func() {
					leftRow(o, "account", i18n.T("Apple Music"), store.SetupAccount, i18n.T("Sign in"),
						i18n.T("Not signed in. Signing in brings your library and plays whole songs."))
				}},
				{when: func() bool { return pending() || failed() }, build: func() {
					leftRow(o, "widevine", i18n.T("Widevine"), store.SetupPlayback, i18n.T("Go to Playback"), func() string {
						if failed() {
							return i18n.T("{widevine}. Sona tries again by itself later.", "widevine", widevine())
						}
						return i18n.T("{widevine}. Songs play once it's ready; it carries on in the background.", "widevine", widevine())
					})
				}},
			})
		})
	}, func() {
		well().Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Start)).Children(func() {
			statusIcon("circle-check", "positive").Style(s.Margin(2, 0, 0, 0))
			ui.Column().Key("words").Children(func() {
				theme.Text(func() string {
					if noPlayback() {
						return i18n.T("Playback isn't available here yet")
					}
					return i18n.T("Ready to play")
				}, "ui").Style(s.FontWeight(500), s.TextColor(theme.C("ink")))
				theme.Text(i18n.T("Your library syncs in the background."), "sub").Style(s.TextColor(theme.C("ink-muted")))
			})
		})
	})
}

// leftRow is something the setup left undone: what, its state (a string, or a
// function giving one), and the way back to its step.
func leftRow[V ui.StringValue](o *onboarding, id, title, step, action string, what V) {
	ui.Row().Key("left:"+id).Style(s.Width(s.Fill), s.Gap(24), s.Padding(12, 0), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		words(title, what)
		kit.Button(action, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Key("go").OnClick(func() { o.goToStep(step) })
	})
}
