package account

import (
	"context"
	"reflect"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// viewKind is which of the flow's views is on screen; the fields of a view
// live as long as it does (React state of the component that unmounts).
type viewKind int

const (
	viewNone viewKind = iota
	viewCredentials
	viewBrowser
	viewCode
	viewPhone
	viewDone
)

// statusSig is the part of the auth status the form follows (the deps of
// SignInFlow's effect), and whether the form is shown at all.
type statusSig struct {
	Show             bool
	State            string
	Factor           *services.SecondFactor
	LastErrorCode    services.ErrorCode
	LastAppleMessage string
}

// flow is SignInFlow's state: the reducer's step, the text of the fields of
// the view shown, and the token paste form. A password, a code or a token
// lives here only while its view does. It outlives the views, so a change of
// theme or language that makes them again keeps what was typed; the status
// leaving the form (a sign-in, an error) drops it.
type flow struct {
	step *ui.Signal[SignInStep]
	// view is the view shown, and shown the one the fields were last
	// settled for (what enter has seen).
	view  *ui.Signal[viewKind]
	shown viewKind
	// gen counts the times the form was dropped: an answer to a call made
	// before is not the form's any more.
	gen int

	account, password *ui.Signal[string] // credentials
	code              *ui.Signal[string] // code
	phoneID           *ui.Signal[int]    // phone choice

	tokenOpen, tokenBusy *ui.Signal[bool] // the token paste form
	token, tokenError    *ui.Signal[string]

	// A secret field (the password, the code, the token) is made anew each
	// time it is cleared: MyGo joins a value the app sets to the last edit in
	// a field's undo history, so Undo would bring the secret back. The
	// generation says which field is on screen.
	passwordGen, codeGen, tokenGen *ui.Signal[int]
	// refocusPassword: the password field had the focus as it was submitted,
	// so the one that replaces it takes it; passwordEl is the field shown.
	refocusPassword bool
	passwordEl      ui.Element
}

// renew makes the secret field of gen anew.
func renew(gen *ui.Signal[int]) { gen.Set(gen.Peek() + 1) }

func newFlow() *flow {
	return &flow{
		step: ui.NewSignal(initialSignIn), view: ui.NewSignal(viewNone),
		account: ui.NewSignal(""), password: ui.NewSignal(""), code: ui.NewSignal(""), phoneID: ui.NewSignal(0),
		tokenOpen: ui.NewSignal(false), tokenBusy: ui.NewSignal(false), token: ui.NewSignal(""), tokenError: ui.NewSignal(""),
		passwordGen: ui.NewSignal(0), codeGen: ui.NewSignal(0), tokenGen: ui.NewSignal(0),
	}
}

func (f *flow) apply(a SignInAction) { f.step.Set(signInReducer(f.step.Peek(), a)) }

// clear drops everything the form holds: what was typed, the step, and any
// answer still on its way.
func (f *flow) clear() {
	f.gen++
	f.step.Set(initialSignIn)
	f.account.Set("")
	f.password.Set("")
	f.code.Set("")
	f.phoneID.Set(0)
	renew(f.passwordGen)
	renew(f.codeGen)
	f.clearToken()
}

func (f *flow) clearToken() {
	f.token.Set("")
	renew(f.tokenGen)
	f.tokenOpen.Set(false)
	f.tokenBusy.Set(false)
	f.tokenError.Set("")
}

// enter makes v the view shown: the fields of the view that went away are
// dropped, those of the new one start fresh. No view at all is the form
// dropped.
func (f *flow) enter(v viewKind) {
	if v == f.shown && v == f.view.Peek() {
		return
	}
	if v != f.shown {
		switch f.shown {
		case viewCredentials:
			f.account.Set("")
			f.password.Set("")
		case viewCode:
			f.code.Set("")
		}
		if v == viewPhone {
			f.phoneID.Set(0)
			if fac := f.step.Peek().Factor; fac != nil && len(fac.Phones) > 0 {
				f.phoneID.Set(fac.Phones[0].ID)
			}
		}
		if v != viewCredentials {
			f.clearToken()
		}
		if v == viewNone {
			f.clear()
		}
	}
	f.shown = v
	f.view.Set(v)
}

// Section is one mounted AccountSection (the account dialog's body, the
// setup's Apple Music step). Main thread only. Its state is a flow, which
// lives with the Section, not with the views Build makes.
type Section struct {
	d     Deps
	retry *KeyringRetry
	flow  *flow

	// focusAccount asks the Apple Account field, when it is next made, for
	// the focus; accountEl is that field while one is shown.
	focusAccount bool
	accountEl    ui.Element

	// statusLine is the status notice the last status showed, "" for none,
	// and statusKnown whether the section has shown a status since Reset: a
	// notice that appears after that is read out (React's role=status live
	// region). statusKeyring is whether that notice was the keyring's, which
	// is one status whose words change and MyGo reads as they do.
	statusLine    string
	statusKnown   bool
	statusKeyring bool

	checking   *ui.Signal[bool] // Revalidate runs
	signingOut *ui.Signal[bool] // SignOut runs
}

// New is a Section over d.
func New(d Deps) *Section {
	return &Section{d: d, retry: NewKeyringRetry(d), flow: newFlow(), checking: ui.NewSignal(false), signingOut: ui.NewSignal(false)}
}

// Reset forgets the sign-in form: what was typed (a password, a code, a
// pasted token) and the step. The host calls it when it stops showing the
// section (the dialog closing), as React unmounted it; a pending challenge
// comes back from Go's status when the section is built again.
func (s *Section) Reset() {
	s.flow.clear()
	s.focusAccount = false
	s.statusLine, s.statusKnown, s.statusKeyring = "", false, false
}

// FocusAccount asks for the focus in the Apple Account field once: now if
// the form is shown, else when it is first made. A signed-in account has no
// form to ask.
func (s *Section) FocusAccount() {
	if s.accountEl.Valid() {
		s.accountEl.Focus()
		return
	}
	s.focusAccount = !s.signedIn()
}

// signedIn reports whether the status held now is an account (not followed:
// for handlers).
func (s *Section) signedIn() bool {
	st, ok := store.Peek[services.AuthStatus](s.d.Queries, store.KeyAuth)
	return ok && HasAccount(st.State)
}

// call runs a service call off the main thread and hands its outcome back.
func (s *Section) call(fn func() error, done func(err error)) {
	go func() {
		err := fn()
		s.d.Post(func() { done(err) })
	}()
}

func (s *Section) open(url string) {
	if s.d.OpenURL == nil {
		return
	}
	if err := s.d.OpenURL(url); err != nil && s.d.Log != nil {
		s.d.Log.Warn("account: couldn't open a page in the browser")
	}
}

// sectionPhase is what the section shows by the status query.
type sectionPhase int

const (
	phaseFailed    sectionPhase = iota // the status could not be read
	phaseLoading                       // not read yet
	phaseAccount                       // signed in
	phaseSignedOut                     // anything else: the sign-in
)

// Build is AccountSection{actions}: the error block, the loading
// placeholder, the signed-in view, or the keyring notice, the state notices
// and the sign-in flow. hosted is React's `actions`: the host builds the
// Sign in submit itself (FootAction) and titles the form. It is made once
// where the section is; the status it follows changes what shows.
func (s *Section) Build(hosted bool) {
	f := s.flow
	res := QueryStatus(s.d)
	status := ui.NewMemo(func() services.AuthStatus { return res.Get().Data })
	phase := ui.NewMemo(func() sectionPhase {
		r := res.Get()
		switch {
		case r.Err != nil:
			return phaseFailed
		case !r.HasData:
			return phaseLoading
		case HasAccount(r.Data.State):
			// A token being checked has Go say "validating" meanwhile, and a
			// moment after it was refused: until the status says otherwise,
			// the paste form keeps the screen (and what was typed).
			if r.Data.State == "validating" && (f.tokenBusy.Get() || f.tokenError.Get() != "") {
				return phaseSignedOut
			}
			return phaseAccount
		}
		return phaseSignedOut
	})
	// The form is shown while there is a status that is no account and no
	// keyring read still under way.
	formShown := ui.NewMemo(func() bool {
		return phase.Get() == phaseSignedOut && status.Get().State != "restoring"
	})
	s.follow(status, phase, formShown)

	ui.DynamicOn(phase.Get, func(p sectionPhase) {
		switch p {
		case phaseFailed:
			kit.ErrorBlock(i18n.T("Couldn't read the sign-in state"), func() error { return res.Get().Err }, kit.ErrorBlockOpts{
				OnRetry:  func() { s.d.Queries.Invalidate(store.KeyAuth) },
				Retrying: func() bool { return res.Get().Fetching },
			})
		case phaseLoading:
			placeholder(i18n.T("Loading"))
		case phaseAccount:
			s.signedInView(status.Get)
		default:
			s.signedOutView(status.Get, hosted)
		}
	})
}

// follow keeps the flow in step with the status and says what the screen
// reader should hear of it.
func (s *Section) follow(status *ui.Memo[services.AuthStatus], phase *ui.Memo[sectionPhase], formShown *ui.Memo[bool]) {
	f := s.flow
	c := ui.Current()

	// The notices that appear while the section is shown are read out.
	type heard struct {
		ok      bool
		line    string
		keyring bool
	}
	ui.Watch(func() heard {
		p := phase.Get()
		if p != phaseAccount && p != phaseSignedOut {
			return heard{}
		}
		st := status.Get()
		return heard{ok: true, line: statusNotice(st), keyring: keyringShown(st)}
	}, func(h, _ heard) {
		if !h.ok {
			return
		}
		if s.statusKnown && h.line != "" && h.line != s.statusLine && (!h.keyring || !s.statusKeyring) {
			c.Announce(h.line)
		}
		s.statusLine, s.statusKnown, s.statusKeyring = h.line, true, h.keyring
	})

	// Keep the form in step with Go: restored challenges, timeouts, sign-in elsewhere.
	ui.WatchFunc(func() statusSig {
		if !formShown.Get() {
			return statusSig{}
		}
		st := status.Get()
		return statusSig{Show: true, State: st.State, Factor: st.SecondFactor, LastErrorCode: st.LastErrorCode, LastAppleMessage: st.LastAppleMessage}
	}, func(sig, _ statusSig) {
		if !sig.Show {
			return
		}
		f.apply(SignInAction{
			Type: ActStatus, State: sig.State, Factor: sig.Factor,
			LastErrorCode: sig.LastErrorCode, LastAppleMessage: sig.LastAppleMessage,
		})
	}, func(a, b statusSig) bool { return reflect.DeepEqual(a, b) })

	// Which view the step and the status ask for; what the view that went
	// away held is dropped as the next one arrives.
	type views struct{ want, have viewKind }
	ui.Watch(func() views {
		have := f.view.Get()
		if !formShown.Get() {
			return views{viewNone, have}
		}
		step, st := f.step.Get(), status.Get()
		// A password exchange or a token check in flight is signing_in too,
		// and for a moment after one failed Go's status still says so: none
		// of them is waiting for a browser. A form with an answer to show
		// (an error, the token paste) is kept as it is.
		browserPending := st.State == "signing_in" && st.SecondFactor == nil && step.Kind == StepCredentials && !step.Busy &&
			step.Error == nil && !f.tokenOpen.Get() && !f.tokenBusy.Get()
		switch {
		case browserPending:
			return views{viewBrowser, have}
		case step.Kind == StepCode:
			return views{viewCode, have}
		case step.Kind == StepChoosePhone:
			return views{viewPhone, have}
		case step.Kind == StepDone:
			return views{viewDone, have}
		}
		return views{viewCredentials, have}
	}, func(v, _ views) { f.enter(v.want) })

	// A busy step marks its form Busy, whose changes screen readers wait to
	// read, the button's new label among them: say what it is doing once, as
	// it starts.
	ui.Watch(func() bool { return formShown.Get() && f.step.Get().Busy }, func(busy, _ bool) {
		if busy {
			c.Announce(busyText(f.step.Peek()))
		}
	})
	ui.Watch(f.tokenBusy.Get, func(busy, _ bool) {
		if busy {
			c.Announce(i18n.T("Checking…"))
		}
	})
}

// FootAction builds the hosted form's submit (Sign in / "Signing in…"): it
// is there while the credentials form is the step shown, and nothing else.
func (s *Section) FootAction() {
	f := s.flow
	ui.Show(func() bool { return f.view.Get() == viewCredentials }, func() {
		s.signInButton(f, true)
	})
}

// signedOutView is what a section with no account shows: the keyring
// notice, the state notices and the sign-in flow.
func (s *Section) signedOutView(status func() services.AuthStatus, hosted bool) {
	restoring := func() bool { return status().State == "restoring" }
	ui.Column().Key("account").Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		s.keyringNotice(status)
		ui.Show(restoring, func() {
			ui.Show(func() bool { return status().Keyring != "waiting" }, func() {
				placeholder(i18n.T("Loading"))
			})
		}, func() {
			ui.Show(func() bool { return status().State == "needs_reauth" }, func() {
				notice(noticeOpts{Icon: "circle-alert", IconColor: "danger"}, func() {
					noticeTitle(i18n.T("Apple stopped accepting Sona's sign-in"))
					noticeDetail(i18n.T("This happens after a password change or when the token expires. Your library on this computer is still here; sign in again to keep syncing and playing."))
				}, nil)
			})
			ui.Show(func() bool { return status().State == "error" }, func() {
				notice(noticeOpts{Icon: "circle-alert", IconColor: "danger"}, func() {
					noticeTitle(i18n.T("Apple Music isn't accepting Sona's requests"))
					noticeDetail(i18n.T("Sona refetches its developer token by itself; if this persists, Apple changed its web player."))
				}, nil)
			})
			ui.Show(func() bool { return status().Offline }, func() {
				notice(noticeOpts{Icon: "wifi-off", IconColor: "ink-muted"}, func() {
					text(i18n.T("You're offline. Signing in needs a connection to Apple."), "secondary", "ink")
				}, nil)
			})
			s.signInFlow(status, hosted)
		})
	})
}

// signInFlow is SignInFlow: the view the flow is on.
func (s *Section) signInFlow(status func() services.AuthStatus, hosted bool) {
	f := s.flow
	ui.Column().Style(style.Width(style.Fill)).Busy(func() bool { return f.step.Get().Busy }).Children(func() {
		ui.DynamicOn(f.view.Get, func(v viewKind) {
			switch v {
			case viewBrowser:
				s.browserWaiting(status)
			case viewCode:
				s.codeForm(f)
			case viewPhone:
				s.phoneChoice(f)
			case viewDone:
				ui.Row().Key("done").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Spinner().Style(style.Width(16), style.Height(16)).Role(ui.RoleNone)
					text(i18n.T("Checking your account with Apple…"), "body", "ink-muted")
				}).Role(ui.RoleStatus)
			case viewCredentials:
				// A host with its own foot (the setup) titles the form itself.
				if !hosted {
					ui.Column().Key("heading").Style(style.Width(style.Fill), style.Margin(0, 0, 20, 0)).Children(func() {
						flowTitle(i18n.T("Sign in to Apple Music"))
						text(i18n.T("Use the Apple Account with your Apple Music subscription."), "body", "ink-muted").Style(style.Margin(4, 0, 0, 0))
					})
				}
				s.credentialsForm(f, hosted)
				s.alternatives(f)
			}
		})
	})
}

// alternatives is the part under the credentials form: the browser
// fallback and the token paste.
func (s *Section) alternatives(f *flow) {
	ui.Column().Style(style.Width(style.Fill), style.Margin(24, 0, 0, 0)).Children(func() {
		hairline()
		ui.Column().Key("body").Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(12), style.Padding(20, 0, 0, 0)).Children(func() {
			about := i18n.T("Use a passkey, a security key or a browser you're already signed in to:")
			if s.d.OS == "darwin" {
				about = i18n.T("Use a passkey (Touch ID or your Mac's password), a security key or a browser you're already signed in to:")
			}
			text(about, "secondary", "ink-muted")
			kit.Button(i18n.T("Sign in with your browser"), kit.ButtonOpts{
				Variant: kit.Outline, Size: kit.SizeSM, Icon: "external-link", IconAfter: true,
				Disabled: func() bool { return f.step.Get().Busy },
			}).Key("browser").OnClick(func() { s.browser(f) })
			s.tokenPaste(f)
		})
	})
}

// browser is the browser sign-in: it resets the form, then waits in
// AuthService.SignIn; "cancelled" is ignored, other failures show as errors.
func (s *Section) browser(f *flow) {
	f.clearToken()
	f.apply(SignInAction{Type: ActCancel})
	api := s.d.API
	gen := f.gen
	s.call(func() error { return api.SignIn(context.Background()) }, func(err error) {
		if err == nil || f.gen != gen {
			return
		}
		if e := classifySignInError(err, "", ""); e.Code != services.CodeCancelled {
			f.apply(SignInAction{Type: ActFailed, Error: e})
		}
	})
}

// errorNotice is an error from the sign-in flow: what happened, and the
// button for the next step. onBrowser is nil where the browser is no step.
func (s *Section) errorNotice(e SignInError, onBrowser func()) {
	cp := errorCopy(e, s.d.OS)
	notice(noticeOpts{Icon: "circle-alert", IconColor: "danger", Problem: always}, func() {
		// The words are the alert, read as it appears; the buttons are not.
		ui.Column().Key("alert").Role(ui.RoleAlert).Label(cp.Title).Children(func() {
			noticeTitle(cp.Title)
			noticeDetail(cp.Detail)
		})
		if e.Code == services.CodeLocked {
			kit.Button(i18n.T("Unlock at iforgot.apple.com"), kit.ButtonOpts{Variant: kit.Link, Size: kit.SizeXS}).Key("iforgot").OnClick(func() {
				s.open("https://iforgot.apple.com")
			})
		}
	}, func() {
		switch {
		case cp.Next == NextBrowser && onBrowser != nil:
			kit.Button(i18n.T("Sign in with your browser"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Key("next-browser").OnClick(onBrowser)
		case cp.Next == NextAccountSite:
			kit.Button("account.apple.com", kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "external-link"}).Key("next-site").OnClick(func() {
				s.open("https://account.apple.com")
			})
		}
	})
}

// field is a labelled control with its hint under it (Account.tsx's Field):
// a click on the label focuses the control, which the label names.
func field(label, hint string, control func()) {
	e := ui.Field(label, control)
	if hint != "" {
		e.Description(hint)
	}
}

// fieldFace colours a text area as kit.Input's field.
func fieldFace(e ui.Element) {
	e.Style(style.Radius(theme.Current().Radius["md"]), style.Background(theme.C("raised")), style.BorderWidth(1), style.BorderColor(theme.C("input")),
		style.Focused(style.BorderColor(theme.C("ring"))))
}

// always is a condition that is always met.
func always() bool { return true }

// trimmed is the account as the service gets it.
func trimmed(s string) string { return strings.TrimSpace(s) }

// busyText is what a busy step is doing, as its button words it.
func busyText(step SignInStep) string {
	switch step.Kind {
	case StepCode:
		return i18n.T("Checking…")
	case StepChoosePhone:
		return i18n.T("Sending…")
	}
	return i18n.T("Signing in…")
}

// statusNotice is the title of the status notice the account shows for st,
// "" for none: the line that is read out when it appears.
func statusNotice(st services.AuthStatus) string {
	if HasAccount(st.State) {
		switch {
		case st.Offline:
			return i18n.T("Sona couldn't reach Apple to confirm your sign-in. It keeps using your saved token, and retries by itself.")
		case st.Unencrypted:
			return i18n.T("Your token is stored unencrypted")
		}
		return ""
	}
	switch {
	case st.State == "restoring" && st.Keyring == "waiting":
		return i18n.T("Signing in…")
	case st.State == "restoring":
		return ""
	case st.Keyring == "unavailable":
		return i18n.T("Sona couldn't read your sign-in from your keyring")
	case st.Unencrypted:
		return i18n.T("Signing in now stores your token unencrypted")
	case st.State == "needs_reauth":
		return i18n.T("Apple stopped accepting Sona's sign-in")
	case st.State == "error":
		return i18n.T("Apple Music isn't accepting Sona's requests")
	case st.Offline:
		return i18n.T("You're offline. Signing in needs a connection to Apple.")
	}
	return ""
}
