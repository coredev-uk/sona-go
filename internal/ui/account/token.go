package account

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// minToken is the shortest text the form takes for a Music User Token.
const minToken = 20

// tokenErrorText is the wording of a failed token check: Apple's refusal and
// the network have their own; anything else is the failure's code wording.
func tokenErrorText(err error) string {
	switch code := services.CodeOf(err); code {
	case services.CodeMUTRejected, services.CodeUnauthorized:
		return i18n.T("Apple didn't accept that token. Copy a fresh one from a signed-in Apple Music web session.")
	case services.CodeNetwork:
		return i18n.T("Couldn't reach Apple to check the token. Check your connection and try again.")
	default:
		return i18n.ErrorText(code)
	}
}

// tokenPaste is TokenPaste: the manual token paste, the last-resort
// fallback for developers and odd accounts.
func (s *Section) tokenPaste(f *flow) {
	ui.Show(f.tokenOpen.Get, func() { s.tokenForm(f) }, func() {
		// A bare text button: muted ink, flush left, ink and underlined under
		// the pointer (text-ink-muted hover:text-ink hover:underline).
		label := i18n.T("Paste a Music User Token")
		b := ui.ButtonBase().Key("open").Label(label).Group().Style(style.Gap(8), style.Align(style.Center), style.Cursor(style.CursorPointer))
		b.Children(func() {
			ui.Icon(theme.Icon("key-round")).Style(style.FontSize(16), style.TextColor(theme.C("ink-muted")), style.GroupHover(style.TextColor(theme.C("ink"))))
			text(label, "body", "ink-muted").Style(style.SingleLine(true), style.GroupHover(style.TextColor(theme.C("ink")), style.Underline(true)))
		})
		b.OnClick(func() { f.tokenOpen.Set(true) })
	})
}

// tokenForm is the open token paste: the field, what went wrong, and the
// buttons.
func (s *Section) tokenForm(f *flow) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Busy(f.tokenBusy).Children(func() {
		// The field is made anew each time it is cleared (see flow.tokenGen).
		ui.DynamicOn(f.tokenGen.Get, func(int) {
			field(i18n.T("Music User Token"), i18n.T("The token from a signed-in Apple Music web session. Sona checks it with Apple and keeps it in your keyring."), func() {
				t := theme.Current().Type["secondary"]
				in := ui.TextAreaBase(f.token)
				in.Lines(3, 3)
				in.Key("mut")
				in.Style(style.Padding(8, 12), style.FontSize(t.Size), style.FixedLineHeight(t.LineHeight), style.TextColor(theme.C("ink")), style.Width(style.Fill))
				fieldFace(in.Element)
			})
		})
		ui.Show(func() bool { return f.tokenError.Get() != "" }, func() {
			ui.Row().Key("error").Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(8)).Role(ui.RoleAlert).Children(func() {
				ui.Icon(theme.Icon("circle-alert")).Style(style.FontSize(16), style.TextColor(theme.C("danger")), style.Margin(2, 0, 0, 0), style.NoShrink(true))
				text(f.tokenError.Get, "secondary", "ink").Style(style.Grow(1), style.MinWidth(0))
			})
		})
		ui.Row().Key("buttons").Style(style.Gap(8)).Children(func() {
			label := func() string {
				if f.tokenBusy.Get() {
					return i18n.T("Checking…")
				}
				return i18n.T("Use this token")
			}
			kit.Button(label, kit.ButtonOpts{
				Variant: kit.Outline, Size: kit.SizeSM, Disabled: func() bool { return f.tokenBusy.Get() || len(trimmed(f.token.Get())) < minToken },
			}).Key("use").OnClick(func() { s.submitToken(f) })
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("cancel").OnClick(func() {
				f.tokenOpen.Set(false)
				f.clearToken()
			})
		})
	})
}

// submitToken checks the trimmed token with Apple; it is cleared on success.
func (s *Section) submitToken(f *flow) {
	token := trimmed(f.token.Peek())
	if f.tokenBusy.Peek() || len(token) < minToken {
		return
	}
	f.tokenBusy.Set(true)
	f.tokenError.Set("")
	api := s.d.API
	gen := f.gen
	s.call(func() error { return api.SignInWithToken(context.Background(), token) }, func(err error) {
		if f.gen != gen {
			return
		}
		if err != nil {
			// The answer first: while it is up the form keeps the screen.
			f.tokenError.Set(tokenErrorText(err))
			f.tokenBusy.Set(false)
			return
		}
		f.tokenBusy.Set(false)
		f.token.Set("")
		renew(f.tokenGen)
	})
}
