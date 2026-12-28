package account

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// withLink gets a new sign-in link and hands it to act on the main thread.
// Every sign-in link works once, so each button asks Sona for a new one; a
// link is never kept, logged or shown.
func (s *Section) withLink(act func(url string)) {
	api := s.d.API
	go func() {
		url, err := api.SignInLink()
		s.d.Post(func() {
			if err != nil {
				kit.ToastErrorf(i18n.T("Couldn't get a sign-in link"), i18n.ErrorMessage(err))
				return
			}
			act(url)
		})
	}()
}

// browserWaiting is BrowserWaiting: the browser fallback while Apple's page
// is open in the system browser. The links are there while Go can make one
// (st's BrowserSignIn).
func (s *Section) browserWaiting(st func() services.AuthStatus) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.Row().Key("head").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Spinner().Style(style.Width(20), style.Height(20), style.TextColor(theme.C("ink-muted"))).Role(ui.RoleNone) // the title beside it names the wait
			ui.Column().Key("text").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				flowTitle(i18n.T("Finish Signing in in Your Browser"))
				text(i18n.T("Apple's sign-in page is open in your browser. Sona continues by itself when you're done."), "body", "ink-muted").Style(style.Margin(2, 0, 0, 0))
			})
		})
		ui.Row().Key("actions").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Show(func() bool { return st().BrowserSignIn }, func() {
				kit.Button(i18n.T("Open the page again"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "external-link"}).Key("again").OnClick(func() {
					s.withLink(s.open)
				})
				kit.Button(i18n.T("Copy link"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("copy").OnClick(func() {
					s.withLink(func(url string) {
						if s.d.Copy != nil && s.d.Copy(url) {
							kit.ShowToast(kit.ToastSpec{Title: i18n.T("Sign-in link copied")})
							return
						}
						kit.ToastErrorf(i18n.ErrorText(services.CodeClipboard), "")
					})
				})
			})
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("cancel").OnClick(func() {
				api := s.d.API
				go api.CancelSignIn()
			})
		})
	})
}
