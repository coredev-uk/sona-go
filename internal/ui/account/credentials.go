package account

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// credentialsForm is CredentialsForm: the error notice, the Apple Account
// and Password fields, and the submit (left to the host when hosted).
func (s *Section) credentialsForm(f *flow, hosted bool) {
	failure := func() *SignInError { return f.step.Get().Error }
	invalid := func() bool {
		e := failure()
		return e != nil && e.Code == services.CodeInvalidCredentials
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.DynamicOn(failure, func(e *SignInError) {
			if e != nil {
				s.errorNotice(*e, func() { s.browser(f) })
			}
		})
		field(i18n.T("Apple Account"), i18n.T("The email address or phone number you use with Apple."), func() {
			in := kit.Input(f.account, kit.InputOpts{})
			in.Invalid(invalid)
			in.Key("account").Ref(&s.accountEl)
			if s.focusAccount {
				s.focusAccount = false
				in.AutoFocus()
			}
			in.OnSubmit(func() { s.submitCredentials(f) })
		})
		// The password field is made anew by every attempt (see flow.passwordGen).
		ui.DynamicOn(f.passwordGen.Get, func(int) {
			field(i18n.T("Password"), "", func() {
				in := kit.Input(f.password, kit.InputOpts{Password: true})
				in.Invalid(invalid)
				in.OnSubmit(func() { s.submitCredentials(f) })
				in.Key("password").Ref(&f.passwordEl)
				if f.refocusPassword {
					f.refocusPassword = false
					in.AutoFocus()
				}
			})
		})
		ui.Row().Key("submit").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			// With a host, Sign in sits in the host's foot (FootAction).
			if !hosted {
				s.signInButton(f, false)
			}
			text(i18n.T("Sona talks to Apple directly. Your password is used once and never saved."), "meta", "ink-muted").Style(style.Grow(1), style.MinWidth(0))
		})
	})
}

// signInButton is the form's submit: disabled while busy or either field is
// empty (the account trimmed); "Signing in…" with a spinner glyph while busy.
func (s *Section) signInButton(f *flow, small bool) {
	busy := func() bool { return f.step.Get().Busy }
	size := kit.SizeMD
	if small {
		size = kit.SizeSM
	}
	label := func() string {
		if busy() {
			return i18n.T("Signing in…")
		}
		return i18n.T("Sign in")
	}
	icon := func() string {
		if busy() {
			return "loader-circle"
		}
		return ""
	}
	disabled := func() bool { return busy() || trimmed(f.account.Get()) == "" || f.password.Get() == "" }
	kit.Button(label, kit.ButtonOpts{Size: size, Icon: icon, Spin: busy, Disabled: disabled}).Key("sign-in").OnClick(func() {
		s.submitCredentials(f)
	})
}

// submitCredentials signs in with the trimmed account and the password. The
// password is used for this one exchange and never kept: the field is
// cleared at once, whatever the answer.
func (s *Section) submitCredentials(f *flow) {
	account, password := trimmed(f.account.Peek()), f.password.Peek()
	if step := f.step.Peek(); step.Kind != StepCredentials || step.Busy || account == "" || password == "" {
		return
	}
	f.refocusPassword = f.passwordEl.Valid() && f.passwordEl.Focused()
	f.password.Set("")
	renew(f.passwordGen)
	f.apply(SignInAction{Type: ActSubmit})
	api := s.d.API
	gen := f.gen
	go func() {
		sf, err := api.SignInWithPassword(context.Background(), account, password)
		s.d.Post(func() {
			if f.gen != gen {
				return
			}
			switch {
			case err != nil:
				f.apply(SignInAction{Type: ActFailed, Error: classifySignInError(err, "", "")})
			case sf != nil:
				f.apply(SignInAction{Type: ActSecondFactor, Factor: sf})
			default:
				f.apply(SignInAction{Type: ActSignedIn})
			}
		})
	}()
}
