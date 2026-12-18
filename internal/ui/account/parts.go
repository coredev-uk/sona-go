package account

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// text is a Text in one of the theme's type styles and colour tokens. v is a
// string, or a function, signal or memo giving one.
func text[V ui.StringValue](v V, style, color string) ui.Element {
	return theme.Text(v, style).Style(s.TextColor(theme.C(color)))
}

// flowTitle is the sign-in flow's titles: h3, under the account dialog's (or
// the setup's) title.
func flowTitle[V ui.StringValue](v V) ui.Element {
	return text(v, "heading", "ink").Role(ui.RoleHeading).Level(3)
}

// hairline is a 1px --line rule across its parent (divide-line).
func hairline() ui.Element {
	return theme.Hairline().Style(s.NoShrink(true)).Role(ui.RoleNone)
}

// noticeOpts shapes a notice.
type noticeOpts struct {
	// Icon is a Lucide name, drawn in the IconColor token.
	Icon, IconColor string
	// Problem is the bordered raised look; neutral is the --hover wash. Nil
	// is neutral; a function is followed, so one notice can change look
	// without being made again.
	Problem func() bool
	// Spin shows a spinner in place of the icon; nil shows the icon.
	Spin func() bool
}

// never is a condition that is not met.
func never() bool { return false }

// notice is Account.tsx's Notice: an icon, the text body and an optional
// action under it. It is a plain status: a problem shown on arrival or a
// neutral note. A problem the user's last action caused puts its words in
// an alert (errorNotice).
func notice(o noticeOpts, body func(), action func()) {
	problem, spin := o.Problem, o.Spin
	if problem == nil {
		problem = never
	}
	if spin == nil {
		spin = never
	}
	look := s.Dynamic(func() s.Attr {
		if problem() {
			return s.Of(s.Background(theme.C("raised")), s.BorderWidth(1), s.BorderColor(theme.C("control-line")))
		}
		return s.Of(s.Background(theme.C("hover")), s.BorderWidth(0))
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12), s.Padding(12, 16), s.Radius(theme.Current().Radius["lg"]), look).Role(ui.RoleStatus).Children(func() {
		ui.Show(spin, func() {
			ui.Spinner().Style(s.Width(16), s.Height(16), s.Margin(2, 0, 0, 0), s.NoShrink(true)).Role(ui.RoleNone) // the notice's text says what is busy
		}, func() {
			ui.Icon(theme.Icon(o.Icon)).Style(s.FontSize(16), s.TextColor(theme.C(o.IconColor)), s.Margin(2, 0, 0, 0), s.NoShrink(true))
		})
		// The action sits under the message, so the text keeps the notice's
		// whole measure.
		ui.Column().Key("body").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			body()
			if action != nil {
				ui.Row().Key("action").Style(s.Align(s.Center), s.Margin(8, 0, -4, 0)).Children(action)
			}
		})
	})
}

// noticeTitle is a notice's first line (font-medium).
func noticeTitle[V ui.StringValue](v V) ui.Element {
	return text(v, "secondary", "ink").Style(s.FontWeight(500))
}

// noticeDetail is the explanation under it (mt-0.5, muted).
func noticeDetail[V ui.StringValue](v V) ui.Element {
	return text(v, "secondary", "ink-muted").Style(s.Margin(2, 0, 0, 0))
}

// placeholder is the 12rem busy surface shown while the status is unknown: a
// busy status labelled label.
func placeholder(label string) ui.Element {
	return ui.Box().Style(s.Width(s.Fill), s.Height(192), s.Radius(theme.Current().Radius["lg"]), s.Background(theme.C("surface"))).Role(ui.RoleStatus).Busy(true).Label(label)
}
