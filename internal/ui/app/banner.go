package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// banner is the status banner's state: the account's queries and its
// keyring retry, made on the first build (main thread).
type banner struct {
	deps  account.Deps
	retry *account.KeyringRetry
	made  bool
}

// statusBanner is v0.2.0's StatusBanner: one line under the top bar when
// the account can't reach Apple (offline, a token Apple stopped accepting, a
// rejected developer token) or waits for the keyring (the sign-in being read
// or saved, or a keyring that didn't answer), with its action. The page
// below keeps showing what SQLite has.
func (a *App) statusBanner() {
	b := &a.banner
	if !b.made {
		b.deps, b.made = account.NewDeps(a.env), true
		b.retry = account.NewKeyringRetry(b.deps)
	}
	if b.deps.API == nil {
		return
	}
	// The line is made again as the status changes.
	ui.Dynamic(func() {
		res := account.UseStatus(b.deps)
		if !res.HasData {
			return
		}
		st := res.Data
		icon, color, spin := "circle-alert", "danger", false
		var msg string
		var action func()
		switch {
		case st.Keyring == "waiting":
			icon, color, spin = "loader-circle", "ink-muted", true
			if st.State == "restoring" {
				// translators: Banner above the pages while the sign-in is read from the system keyring (GNOME Keyring, KWallet or the macOS keychain).
				msg = i18n.T("Signing in… Sona is waiting for your keyring; unlock it if it asks.")
				action = func() { b.retry.Build(func() services.AuthStatus { return st }) }
			} else {
				msg = i18n.T("Saving your sign-in in your keyring; unlock it if it asks.")
			}
		case st.Keyring == "unavailable":
			// translators: Banner: the system keyring could not be read, so the user has to sign in to Apple Music again.
			msg = i18n.T("Sona couldn't read your sign-in from your keyring, so you're signed out.")
			action = func() { b.retry.Build(func() services.AuthStatus { return st }) }
		case st.State == "needs_reauth":
			msg = i18n.T("Apple Music asked Sona to sign in again. Your library is still here.")
			action = func() {
				kit.Button(i18n.T("Sign in"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("sign-in").OnClick(a.env.Surfaces.OpenAccount)
			}
		case st.State == "error":
			// translators: Banner: Apple Music rejected Sona's requests (its developer token is not accepted); not the user's fault.
			msg = i18n.T("Apple Music isn't accepting Sona's requests.")
			action = func() {
				kit.Button(i18n.T("Diagnostics"), kit.ButtonOpts{Variant: kit.Link, Size: kit.SizeSM}).Key("diagnostics").OnClick(func() {
					a.router.Push("/settings?section=diagnostics")
				})
			}
		case st.Offline:
			icon, color = "wifi-off", "ink-muted"
			// translators: Banner while Apple Music cannot be reached: the library shown is the copy kept on this computer.
			msg = i18n.T("Offline. Showing your library from this computer; Sona reconnects by itself.")
		default:
			return
		}
		ui.Row().Key("status-banner").Style(s.Height(36), s.Width(s.Fill), s.NoShrink(true), s.Padding(0, 32), s.Gap(10), s.Align(s.Center), s.Background(theme.C("hover"))).Role(ui.RoleStatus).Children(func() {
			kit.SpinIcon(theme.Icon(icon), 16, theme.C(color), spin).Key("icon")
			theme.Text(msg, "sub").Style(s.TextColor(theme.C("ink")), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MaxLines(1))
			if action != nil {
				action()
			}
		})
		theme.Hairline()
	})
}
