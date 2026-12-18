package account

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// KeyringRetry is KeyringRetry.tsx: it reads the stored sign-in from the
// keyring again (AuthService.RetryKeyring) after the keyring didn't answer,
// refused, or wasn't there. While that read waits it stays in place as
// "Trying…" (still focusable, and clicks are ignored); during the start-up
// read nobody asked for, it shows nothing.
type KeyringRetry struct {
	d     Deps
	asked *ui.Signal[bool]
}

// NewKeyringRetry is a KeyringRetry over d.
func NewKeyringRetry(d Deps) *KeyringRetry { return &KeyringRetry{d: d, asked: ui.NewSignal(false)} }

// Build builds the button for the status status gives (followed); it is made
// once, where the notice is, and goes on as the status changes.
func (r *KeyringRetry) Build(status func() services.AuthStatus) {
	trying := func() bool { return status().State == "restoring" }
	ui.Show(func() bool { return !trying() || r.asked.Get() }, func() {
		label := func() string {
			if trying() {
				return i18n.T("Trying…")
			}
			return i18n.T("Try again")
		}
		// The button is unavailable but keeps the focus, ignores the press
		// and says why (a Reason).
		waiting := kit.KeyringWords(r.d.OS).Waiting
		reason := func() string {
			if trying() {
				return waiting
			}
			return ""
		}
		kit.Button(label, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Reason: reason}).Key("keyring-retry").OnClick(func() {
			if trying() {
				return
			}
			r.asked.Set(true)
			api := r.d.API
			go api.RetryKeyring()
		})
	})
}

// keyringShown reports whether the section shows the keyring notice for st:
// signed out, with the stored sign-in still being read, a keyring that
// didn't answer or failed, or no keyring at all.
func keyringShown(st services.AuthStatus) bool {
	switch {
	case HasAccount(st.State):
		return false
	case st.State == "restoring":
		return st.Keyring == "waiting"
	}
	return st.Keyring == "unavailable" || st.Unencrypted
}

// keyringNotice is where the keyring holds sign-in up: the stored sign-in
// still being read, a keyring that didn't answer or failed, or no keyring at
// all (a sign-in would go to the unencrypted file). The retry keeps its
// place across these, so focus stays on it while it reads again: it is one
// notice whose look and words follow the status.
func (s *Section) keyringNotice(st func() services.AuthStatus) {
	restoring := func() bool { return st().State == "restoring" }
	words := kit.KeyringWords(s.d.OS)
	ui.Show(func() bool { return keyringShown(st()) }, func() {
		// A problem found on arrival, not caused by the user's last action: a status, not an alert.
		notice(noticeOpts{Icon: "shield-alert", IconColor: "danger", Problem: func() bool { return !restoring() }, Spin: restoring}, func() {
			noticeTitle(func() string {
				switch {
				case restoring():
					return i18n.T("Signing in…")
				case st().Keyring == "unavailable":
					return i18n.T("Sona couldn't read your sign-in from your keyring")
				}
				return i18n.T("Signing in now stores your token unencrypted")
			})
			noticeDetail(func() string {
				switch {
				case restoring():
					return words.Waiting
				case st().Keyring == "unavailable":
					return words.Refused
				}
				return words.NotOpened
			})
		}, func() { s.retry.Build(st) })
	})
}
