package settings

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The pieces of Connections' scrobbling that are reusable (scrobble.ts and
// the Last.fm waiting panel and ListenBrainz form of Connections.tsx): plain
// methods with narrow inputs. The first-run setup keeps its own copy.

// provider is a scrobbler's service ID (ScrobblerLastFM,
// ScrobblerListenBrainz).
type provider = string

// providerName is a provider's name: brand names, never translated.
func providerName(p provider) string {
	if p == services.ScrobblerListenBrainz {
		return "ListenBrainz"
	}
	return "Last.fm"
}

// scrobbleUI is the state of the scrobbling rows that outlives the section.
type scrobbleUI struct {
	lastfmBusy *ui.Signal[bool]     // ConnectLastFM is in flight
	removing   *ui.Signal[provider] // the provider being disconnected
	lb         *ui.Signal[bool]     // the ListenBrainz form is open
	lbForm     tokenForm
}

// tokenForm is the ListenBrainz form's state: the text, a check in flight
// and what the last attempt said.
type tokenForm struct {
	token *ui.Signal[string]
	busy  *ui.Signal[bool]
	err   *ui.Signal[string]
}

// reset empties the form.
func (f tokenForm) reset() {
	f.token.Set("")
	f.busy.Set(false)
	f.err.Set("")
}

// scrobbleUIOf is the scrobbling rows' state, its signals made on first use.
func (s *settings) scrobbleUIOf() *scrobbleUI {
	st := stateOf[scrobbleUI](s, "scrobbling")
	if st.lastfmBusy == nil {
		st.lastfmBusy, st.removing, st.lb = ui.NewSignal(false), ui.NewSignal(provider("")), ui.NewSignal(false)
		st.lbForm = tokenForm{token: ui.NewSignal(""), busy: ui.NewSignal(false), err: ui.NewSignal("")}
	}
	return st
}

// errorLine is what went wrong connecting a scrobbler, in a sentence (scrobble.ts
// errorLine); "" when the user cancelled.
func errorLine(p provider, err error) string {
	switch services.CodeOf(err) {
	case services.CodeCancelled:
		return ""
	case services.CodeInvalidCredentials:
		if p == services.ScrobblerListenBrainz {
			return i18n.T("ListenBrainz didn't accept that token. Copy it again from your ListenBrainz settings.")
		}
		return i18n.T("Last.fm refused Sona's request. Try connecting again.")
	case services.CodeTimeout:
		return i18n.T("The Last.fm approval expired before it was confirmed. Connect again to get a new one.")
	case services.CodeNetwork:
		return i18n.T("Couldn't reach {name}. Check your connection and try again.", "name", providerName(p))
	case services.CodeNotConfigured:
		return i18n.T("This build of Sona has no Last.fm API key, so it can't connect to Last.fm.")
	}
	return i18n.ErrorMessage(err)
}

// pendingLine is how many songs a disconnect would discard.
func pendingLine(n int) string {
	return i18n.T("{n, plural, one {# song you played hasn't been sent yet.} other {# songs you played haven't been sent yet.}}", "n", n)
}

// connectLastFM starts Last.fm's desktop authorisation (the browser opens, Go
// waits for the approval) and stores the status it ends with. A failure other
// than a cancel is a toast (useConnectLastFM). busy covers the call; Go's
// connecting the wait.
func (s *settings) connectLastFM(busy *ui.Signal[bool]) {
	calls := s.scrobbler
	if busy.Peek() {
		return
	}
	busy.Set(true)
	go func() {
		next, err := calls.ConnectLastFM(context.Background())
		s.env.Post(func() {
			busy.Set(false)
			if err != nil {
				if line := errorLine(services.ScrobblerLastFM, err); line != "" {
					kit.ToastErrorf(i18n.T("Couldn't connect Last.fm"), line)
				}
				return
			}
			store.Set(s.env.Queries, keyScrobble, next)
		})
	}()
}

// cancelLastFM abandons a pending Last.fm approval.
func (s *settings) cancelLastFM() {
	go s.scrobbler.CancelConnect()
}

// submitListenBrainz checks the token of f with ListenBrainz and stores it:
// done gets the new status, a failure leaves its sentence in f.err.
func (s *settings) submitListenBrainz(f tokenForm, done func(services.ScrobbleStatus)) {
	calls := s.scrobbler
	if f.busy.Peek() {
		return
	}
	f.busy.Set(true)
	f.err.Set("")
	token := f.token.Peek()
	go func() {
		next, err := calls.ConnectListenBrainz(context.Background(), token)
		s.env.Post(func() {
			f.busy.Set(false)
			if err != nil {
				f.err.Set(errorLine(services.ScrobblerListenBrainz, err))
				return
			}
			done(next)
		})
	}()
}

// disconnect removes a provider's sign-in and queued songs; busy names the
// provider while it runs.
func (s *settings) disconnect(busy *ui.Signal[provider], p provider) {
	calls := s.scrobbler
	if busy.Peek() != "" {
		return
	}
	busy.Set(p)
	go func() {
		next, err := calls.Disconnect(p)
		s.env.Post(func() {
			busy.Set("")
			if err != nil {
				kit.ToastErrorf(i18n.T("Couldn't disconnect {name}", "name", providerName(p)), i18n.ErrorMessage(err))
				kit.ConfirmRelease() // a held "Disconnecting…" question asks again
				return
			}
			kit.ConfirmClose()
			store.Set(s.env.Queries, keyScrobble, next)
		})
	}()
}

// lastFMWaiting is the status panel of a Last.fm authorisation under way: a
// spinner, what to do in the browser and Cancel.
func (s *settings) lastFMWaiting(cancel func()) {
	msg := i18n.T("Allow Sona on the Last.fm page that opened in your browser. Sona continues by itself.")
	kit.AnnounceMounted(msg)
	ui.Row().Key("lastfm-waiting").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12), style.Padding(12, 16), style.Radius(theme.Current().Radius["md"]), style.Background(theme.C("hover"))).Role(ui.RoleStatus).Label(msg).
		Children(func() {
			kit.SpinIcon(theme.Icon("loader-circle"), 16, theme.C("ink-muted"), true)
			theme.Text(msg, "secondary").Style(style.TextColor(theme.C("ink")), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).OnClick(cancel)
		})
}

// listenBrainzForm is the user token form under the ListenBrainz row: a
// password field, Connect (disabled while the token is blank or being
// checked) and Cancel, Escape cancelling, a hint with a link to the token
// page and an alert when the token was refused. f is the form's state;
// connect runs the check (submitListenBrainz); cancel closes the form.
func (s *settings) listenBrainzForm(f tokenForm, connect func(), cancel func()) {
	ready := func() bool { return !f.busy.Get() && strings.TrimSpace(f.token.Get()) != "" }
	submit := func() {
		if ready() {
			connect()
		}
	}
	ui.Column().Key("lb-form").Style(style.Width(style.Fill), style.Gap(8)).OnShortcut(0, ui.KeyEscape, cancel).Children(func() {
		theme.Text(i18n.T("User token"), "label").Style(style.TextColor(theme.C("ink")))
		ui.Row().Key("fields").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			in := kit.Input(f.token, kit.InputOpts{A11yLabel: i18n.T("User token"), Password: true, Invalid: func() bool { return f.err.Get() != "" }, Error: f.err})
			in.OnSubmit(submit)
			in.AutoFocus()
			in.Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(32))
			label := func() string {
				if f.busy.Get() {
					return i18n.T("Checking…")
				}
				return i18n.T("Connect")
			}
			kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: func() bool { return !ready() }}).OnClick(submit)
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).OnClick(cancel)
		})
		kit.ListenBrainzTokenHint(s.env.OpenURL)
		ui.Show(func() bool { return f.err.Get() != "" }, func() { kit.AlertLine(f.err) })
	})
}
