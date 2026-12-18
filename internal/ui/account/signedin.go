package account

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// languageName is "en-GB" as the interface's language names it ("British
// English"); the tag when it can't.
func languageName(tag, locale string) string {
	t, err := language.Parse(tag)
	if err != nil {
		return tag
	}
	l, err := language.Parse(locale)
	if err != nil {
		l = language.English
	}
	if n := display.Languages(l).Name(t); n != "" {
		return n
	}
	return tag
}

// revalidate checks the stored token with Apple now.
func (s *Section) revalidate() {
	if s.checking.Peek() {
		return
	}
	s.checking.Set(true)
	api := s.d.API
	s.call(func() error { return api.Revalidate(context.Background()) }, func(err error) {
		s.checking.Set(false)
		if err != nil {
			kit.ToastErrorf(i18n.T("Couldn't reach Apple"), i18n.ErrorMessage(err))
		}
	})
}

// signedInView is SignedIn: the account, where its token is kept, and Sign
// out. status is followed.
func (s *Section) signedInView(status func() services.AuthStatus) {
	storefront := func() string {
		st := status()
		if st.StorefrontName == "" {
			return strings.ToUpper(st.StorefrontID)
		}
		return st.StorefrontName
	}
	ui.Column().Key("signed-in").Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.Show(func() bool { return status().Offline }, func() {
			notice(noticeOpts{Icon: "wifi-off", IconColor: "ink-muted"}, func() {
				text(i18n.T("Sona couldn't reach Apple to confirm your sign-in. It keeps using your saved token, and retries by itself."), "secondary", "ink")
			}, func() {
				label := func() string {
					if s.checking.Get() {
						return i18n.T("Checking…")
					}
					return i18n.T("Check now")
				}
				kit.Button(label, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Disabled: s.checking}).Key("check").OnClick(s.revalidate)
			})
		})
		ui.Column().Key("rows").Style(style.Width(style.Fill)).Children(func() {
			hairline()
			ui.Row().Key("who").Style(style.Width(style.Fill), style.Gap(24), style.Align(style.Center), style.Padding(16, 0)).Children(func() {
				ui.Column().Key("text").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					// Which line, and whether it is a status (it says something is under way).
					ui.DynamicOn(func() int {
						switch st := status(); {
						case st.Keyring == "waiting":
							return 1
						case st.State == "validating":
							return 2
						}
						return 0
					}, func(line int) {
						switch line {
						case 1:
							text(i18n.T("Saving your sign-in in your keyring; unlock it if it asks."), "label", "ink").Role(ui.RoleStatus)
						case 2:
							text(i18n.T("Checking your sign-in…"), "label", "ink").Role(ui.RoleStatus)
						default:
							text(i18n.T("Signed in to Apple Music"), "label", "ink")
						}
					})
					text(func() string {
						st := status()
						sub := i18n.T("Storefront unknown until Apple confirms the token")
						if name := storefront(); name != "" {
							sub = i18n.T("Storefront: {store}", "store", name)
						}
						if st.Language != "" {
							sub += " · " + languageName(st.Language, i18n.Locale())
						}
						return sub
					}, "secondary", "ink-muted").Style(style.Margin(2, 0, 0, 0))
				})
				kit.Button(i18n.T("Sign out"), kit.ButtonOpts{Variant: kit.Destructive, Size: kit.SizeSM}).Key("sign-out").OnClick(s.ConfirmSignOut)
			})
			ui.Show(func() bool { return status().Restricted }, func() {
				hairline()
				text(i18n.T("Explicit content is restricted on this account; Sona hides it."), "secondary", "ink-muted").Style(style.Margin(16, 0, 16, 0))
			})
			// An unencrypted file gets its own notice below, which says where the token is.
			ui.Show(func() bool { return !status().Unencrypted }, func() {
				hairline()
				ui.Column().Key("kept").Style(style.Width(style.Fill), style.Padding(16, 0)).Children(func() {
					text(i18n.T("Where your token is kept"), "label", "ink")
					text(func() string { return backendName(status().Backend) }, "secondary", "ink-muted").Style(style.Margin(2, 0, 0, 0))
				})
			})
			hairline()
		})
		ui.Show(func() bool { return status().Unencrypted }, func() {
			notice(noticeOpts{Icon: "shield-alert", IconColor: "danger", Problem: always}, func() {
				noticeTitle(i18n.T("Your token is stored unencrypted"))
				noticeDetail(kit.KeyringWords(s.d.OS).TokenInFile)
			}, nil)
		})
	})
}

// ConfirmSignOut asks before signing out of Apple Music (the account
// dialog's Sign out button and the account menu's item), then signs out. A
// failure asks again, with a toast saying why. The question is kit.Confirm's
// (the shell mounts its host).
func (s *Section) ConfirmSignOut() {
	if s.signingOut.Peek() {
		return
	}
	kit.Confirm(kit.ConfirmOptions{
		Title:        i18n.T("Sign Out of Apple Music?"),
		Body:         i18n.T("Sona removes your token from the keyring, stops playback and deletes the copy of your library on this computer. Your Apple Music library itself isn't changed."),
		ConfirmLabel: i18n.T("Sign out"),
		BusyLabel:    i18n.T("Signing out…"),
		Destructive:  true,
		Hold:         true,
	}, func(ok bool) {
		if ok && !s.signingOut.Peek() {
			s.signOut()
		}
	})
}

// signOut signs out; while it runs the held question shows "Signing out…".
func (s *Section) signOut() {
	s.signingOut.Set(true)
	api := s.d.API
	s.call(func() error { return api.SignOut(context.Background()) }, func(err error) {
		s.signingOut.Set(false)
		if err == nil {
			kit.ConfirmClose()
			return
		}
		kit.ToastErrorf(i18n.T("Couldn't sign out"), i18n.ErrorMessage(err))
		kit.ConfirmRelease() // the question asks again
	})
}

// backendName is where the token is kept, in words: the keyring Go's backend
// id stands for (the id itself stays in Diagnostics and the bug report).
func backendName(id string) string {
	switch id {
	case "":
		return i18n.T("Unknown")
	case "secret-service":
		return i18n.T("Secret Service keyring")
	case "keychain":
		return i18n.T("macOS Keychain")
	case "credential-manager":
		return i18n.T("Windows Credential Manager")
	}
	return id
}
