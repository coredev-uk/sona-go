package account

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// codeLength is the code's length (default 6).
func codeLength(f *services.SecondFactor) int {
	if f.CodeLength > 0 {
		return f.CodeLength
	}
	return 6
}

// digits keeps the digits of v, at most n of them.
func digits(v string, n int) string {
	var b strings.Builder
	for _, r := range v {
		if r >= '0' && r <= '9' && b.Len() < n {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func phoneLabel(f *services.SecondFactor, phoneID int) string {
	for _, p := range f.Phones {
		if p.ID == phoneID {
			return p.Number
		}
	}
	return i18n.T("your phone")
}

// sendCode asks Apple to text or call phoneID and moves the form to its code.
func (s *Section) sendCode(f *flow, phoneID int, mode DeliveryMode) {
	f.apply(SignInAction{Type: ActSendToPhone, PhoneID: phoneID, Mode: mode})
	api := s.d.API
	gen := f.gen
	s.call(func() error { return api.SendCodeToPhone(context.Background(), phoneID, string(mode)) }, func(err error) {
		if f.gen != gen {
			return
		}
		if err != nil {
			f.apply(SignInAction{Type: ActFailed, Error: classifySignInError(err, "", "")})
			return
		}
		f.apply(SignInAction{Type: ActSent, Target: CodeTarget{PhoneID: phoneID, Mode: mode}})
	})
}

// submitCode verifies a full-length code; a wrong one clears the field and
// shows the error, a right one moves to done.
func (s *Section) submitCode(f *flow, value string) {
	step := f.step.Peek()
	if step.Kind != StepCode || step.Busy || len(value) != codeLength(step.Factor) {
		return
	}
	target := step.Target
	f.apply(SignInAction{Type: ActSubmit})
	api := s.d.API
	gen := f.gen
	s.call(func() error {
		return api.SubmitSecurityCode(context.Background(), value, target.PhoneID, string(target.Mode))
	}, func(err error) {
		if f.gen != gen {
			return
		}
		if err != nil {
			f.code.Set("")
			renew(f.codeGen)
			f.apply(SignInAction{Type: ActFailed, Error: classifySignInError(err, "", "")})
			return
		}
		f.apply(SignInAction{Type: ActSignedIn})
	})
}

// resend sends a new code the way the current one was sent.
func (s *Section) resend(f *flow) {
	target := f.step.Peek().Target
	f.apply(SignInAction{Type: ActResend})
	api := s.d.API
	gen := f.gen
	s.call(func() error {
		if target.PhoneID == 0 {
			return api.ResendSecurityCode(context.Background())
		}
		return api.SendCodeToPhone(context.Background(), target.PhoneID, string(target.Mode))
	}, func(err error) {
		if f.gen != gen {
			return
		}
		if err != nil {
			f.apply(SignInAction{Type: ActFailed, Error: classifySignInError(err, "", "")})
			return
		}
		f.apply(SignInAction{Type: ActResent})
	})
}

// cancelSignIn abandons the attempt Go holds and returns to an empty form.
func (s *Section) cancelSignIn(f *flow) {
	api := s.d.API
	go api.CancelSignIn()
	f.apply(SignInAction{Type: ActCancel})
}

// pickMethod is the method switcher's choice in the code step: the device
// code, a text or call to the only number now, or the choice of number.
func (s *Section) pickMethod(f *flow, m CodeMethod) {
	phones := f.step.Peek().Factor.Phones
	switch {
	case m == MethodDevice:
		f.apply(SignInAction{Type: ActUseDevice})
	case len(phones) == 1:
		s.sendCode(f, phones[0].ID, DeliveryMode(m))
	default:
		f.apply(SignInAction{Type: ActChoosePhone, Mode: DeliveryMode(m)})
	}
}

// stepError is the failure the step shows; stepBusy whether it is busy.
func stepError(f *flow) func() *SignInError { return func() *SignInError { return f.step.Get().Error } }
func stepBusy(f *flow) func() bool          { return func() bool { return f.step.Get().Busy } }

// codeForm is CodeForm: where the code went, the method switcher, the code
// field (submitting at its last digit) and the resend / cancel buttons. The
// challenge is fixed for as long as the view lasts; where the code went, the
// notice and the error follow the step.
func (s *Section) codeForm(f *flow) {
	factor := f.step.Peek().Factor
	n := codeLength(factor)
	phones := factor.Phones
	busy := stepBusy(f)
	target := func() CodeTarget { return f.step.Get().Target }

	where := func() string {
		phoneID, mode := target().PhoneID, target().Mode
		phone := phoneLabel(factor, phoneID)
		switch {
		case phoneID == 0:
			return i18n.T("Apple sent a {len}-digit code to the devices signed in to this Apple Account. Enter it here to finish signing in.", "len", n)
		case mode == ModeVoice:
			return i18n.T("Apple is calling {phone} with a {len}-digit code.", "phone", phone, "len", n)
		}
		return i18n.T("Apple sent a {len}-digit code to {phone} by text message.", "phone", phone, "len", n)
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.Column().Key("head").Style(style.Width(style.Fill)).Children(func() {
			flowTitle(i18n.T("Enter the Verification Code"))
			text(where, "body", "ink-muted").Style(style.Margin(4, 0, 0, 0))
		})
		s.methodSwitcher(factor, func() CodeMethod { return currentMethod(f.step.Get()) }, busy, func(m CodeMethod) { s.pickMethod(f, m) })
		ui.DynamicOn(stepError(f), func(e *SignInError) {
			if e != nil {
				s.errorNotice(*e, nil)
			}
		})
		ui.DynamicOn(func() string {
			if st := f.step.Get(); st.Error == nil {
				return st.Notice
			}
			return ""
		}, func(msg string) {
			if msg == "" {
				return
			}
			text(msg, "secondary", "ink").Role(ui.RoleStatus)
			// A status is read when its text changes, not when it first
			// appears: the notice turning up is announced here.
			kit.AnnounceMounted(msg)
		})
		// The code field is made anew each time it is cleared (see flow.codeGen).
		ui.DynamicOn(f.codeGen.Get, func(int) {
			field(i18n.T("Code"), i18n.T("{len, plural, one {# digit} other {# digits}}", "len", n), func() {
				t := theme.Current().Type["heading"]
				wrong := func() bool {
					e := f.step.Get().Error
					return e != nil && e.Code == services.CodeIncorrectCode
				}
				in := kit.Input(f.code, kit.InputOpts{Disabled: busy})
				in.Invalid(wrong)
				in.Key("code").AutoFocus()
				in.Style(style.TextAlign(style.Center), style.FontSize(t.Size), style.FixedLineHeight(t.LineHeight),
					style.LetterSpacing(0.4*t.Size), style.FontFeatures("tnum"), style.Width((float32(n)*1.6+2)*t.Size), style.NoShrink(true))
				in.OnChange(func() {
					v := digits(f.code.Peek(), n)
					if v != f.code.Peek() {
						f.code.Set(v)
					}
					if len(v) == n {
						s.submitCode(f, v)
					}
				})
				in.OnSubmit(func() { s.submitCode(f, f.code.Peek()) })
			})
		})
		ui.Row().Key("buttons").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			label := func() string {
				if busy() {
					return i18n.T("Checking…")
				}
				return i18n.T("Verify")
			}
			icon := func() string {
				if busy() {
					return "loader-circle"
				}
				return ""
			}
			kit.Button(label, kit.ButtonOpts{Icon: icon, Spin: busy, Disabled: func() bool { return busy() || len(f.code.Get()) != n }}).Key("verify").OnClick(func() {
				s.submitCode(f, f.code.Peek())
			})
			again := func() string {
				switch tg := target(); {
				case tg.PhoneID == 0:
					return i18n.T("Send a new code")
				case tg.Mode == ModeVoice:
					return i18n.T("Call again")
				}
				return i18n.T("Text again")
			}
			kit.Button(again, kit.ButtonOpts{Variant: kit.Ghost, Disabled: busy}).Key("resend").OnClick(func() { s.resend(f) })
			if len(phones) > 1 {
				ui.Show(func() bool { return target().PhoneID != 0 }, func() {
					kit.Button(i18n.T("Use another number"), kit.ButtonOpts{Variant: kit.Ghost, Disabled: busy}).Key("another").OnClick(func() {
						f.apply(SignInAction{Type: ActChoosePhone})
					})
				})
			}
			ui.Box().Key("spacer").Style(style.Grow(1))
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost}).Key("cancel").OnClick(func() { s.cancelSignIn(f) })
		})
	})
}

// phoneChoice is PhoneChoice: which trusted number Apple texts or calls.
func (s *Section) phoneChoice(f *flow) {
	factor := f.step.Peek().Factor
	phones := factor.Phones
	busy := stepBusy(f)
	mode := func() DeliveryMode { return f.step.Get().Mode }
	ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.Column().Key("head").Style(style.Width(style.Fill)).Children(func() {
			flowTitle(func() string {
				if mode() == ModeVoice {
					return i18n.T("Which Number Should Apple Call?")
				}
				return i18n.T("Which Number Should Apple Text?")
			})
			text(i18n.T("Choose one of the trusted phone numbers on this Apple Account."), "body", "ink-muted").Style(style.Margin(4, 0, 0, 0))
		})
		s.methodSwitcher(factor, func() CodeMethod { return CodeMethod(mode()) }, busy, func(m CodeMethod) {
			switch m {
			case MethodDevice:
				f.apply(SignInAction{Type: ActUseDevice})
			default:
				f.apply(SignInAction{Type: ActChoosePhone, Mode: DeliveryMode(m)})
			}
		})
		ui.DynamicOn(stepError(f), func(e *SignInError) {
			if e != nil {
				s.errorNotice(*e, nil)
			}
		})
		ui.RadioGroup(func() {
			for _, p := range phones {
				hovered := ui.NewSignal(false)
				r := ui.Radio(f.phoneID, p.ID, p.Number).Key(p.ID)
				r.Style(style.Height(40), style.PaddingX(12), style.Radius(theme.Current().Radius["md"]), style.TextColor(theme.C("ink")),
					style.Dynamic(func() style.Attr {
						switch {
						case f.phoneID.Get() == p.ID:
							return style.Background(theme.C("active"))
						case hovered.Get():
							return style.Background(theme.C("hover"))
						}
						return style.Of()
					}))
				r.OnHover(func(in bool) { hovered.Set(in) })
			}
		}).Key("numbers").Label(i18n.T("Trusted phone number"))
		ui.Row().Key("buttons").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			label := func() string {
				switch {
				case busy():
					return i18n.T("Sending…")
				case mode() == ModeVoice:
					return i18n.T("Call me")
				}
				return i18n.T("Text me")
			}
			icon := func() string {
				if busy() {
					return "loader-circle"
				}
				return ""
			}
			kit.Button(label, kit.ButtonOpts{Icon: icon, Spin: busy, Disabled: func() bool { return busy() || f.phoneID.Get() == 0 }}).Key("send").OnClick(func() {
				s.sendCode(f, f.phoneID.Peek(), f.step.Peek().Mode)
			})
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost}).Key("cancel").OnClick(func() { s.cancelSignIn(f) })
		})
	})
}

// methodSwitcher is every way to get the code, always shown: the Apple
// device option is disabled for accounts without a trusted device, text and
// call for accounts without a trusted number, all of them while busy. pick
// is told the method the user chose; the selection follows current.
func (s *Section) methodSwitcher(f *services.SecondFactor, current func() CodeMethod, busy func() bool, pick func(CodeMethod)) {
	options := []struct {
		method      CodeMethod
		label, icon string
	}{
		{MethodDevice, i18n.T("Apple device"), "monitor-smartphone"},
		{MethodSMS, i18n.T("Text message"), "message-square-text"},
		{MethodVoice, i18n.T("Phone call"), "phone"},
	}
	sel := ui.NewSignal(CodeMethod(""))
	ui.Watch(current, func(m, _ CodeMethod) { sel.Set(m) })
	ui.Column().Style(style.Align(style.Start), style.Gap(6)).Children(func() {
		ui.RadioGroup(func() {
			for _, o := range options {
				disabled := func() bool {
					return busy() || (o.method == MethodDevice && !f.TrustedDevices) || (o.method != MethodDevice && len(f.Phones) == 0)
				}
				r := ui.RadioBase(sel, o.method).Key(string(o.method))
				r.Style(style.Height(28), style.PaddingX(12), style.Gap(6), style.Align(style.Center), style.Radius(5),
					style.Dynamic(func() style.Attr {
						if current() == o.method {
							return style.Of(style.Background(theme.C("raised")), style.TextColor(theme.C("ink")))
						}
						return style.TextColor(theme.C("ink-muted"))
					}),
					style.Hover(style.TextColor(theme.C("ink"))))
				r.Label(o.label)
				r.Disabled(disabled)
				r.OnChange(func() { pick(sel.Peek()) })
				r.Children(func() {
					theme.Glyph(o.icon, 14, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true})
					theme.Text(o.label, "secondary").Style(style.SingleLine(true))
				})
			}
		}).Key("group").
			Style(style.Direction(style.Horizontal), style.Gap(4), style.Padding(4), style.Radius(theme.Current().Radius["md"]), style.Background(theme.C("hover"))).Label(i18n.T("How to get the code"))
		if !f.TrustedDevices {
			text(i18n.T("No Apple device is signed in to this account, so Apple sends codes by text or call."), "meta", "ink-muted")
		}
	})
}
