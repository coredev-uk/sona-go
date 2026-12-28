package auth

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// dialogWidth is the panel at rest: the lead (leadWidth), its 1 px edge
	// and the account's panel (399 wide, 327 inside its 36 padding).
	dialogWidth = 680
	// leadWidth is the leading panel's width beside the account.
	leadWidth = 280
	// stackBelow is the panel width under which the lead sits above the
	// account instead of beside it: the account keeps at least 287 inside
	// its padding. The window is never narrower than 940, so this is for
	// a window the shell lets shrink.
	stackBelow = 640
	// windowMargin is the room kit.Dialog keeps beside and above the panel:
	// the window's 2 rem margins.
	windowMargin = 32
	// minBody keeps the panel in sight in a very short window.
	minBody = 120
)

// leadLines are what signing in adds, one glyph and one short line each.
// The words are the lead's, whatever the account's state.
func leadLines() []struct{ icon, text string } {
	return []struct{ icon, text string }{
		{"list-music", i18n.T("Your library, in sync")},
		{"sparkles", i18n.T("Recommendations for you")},
		{"volume-2", i18n.T("Whole songs, not previews")},
	}
}

// dialog is AccountDialog: the account section in a dialog, open while
// Surfaces says so. Signing in or the account's settings (account.Section),
// opened from the avatar's menu, the palette and every "Sign in" action. It
// stays open after a sign-in, which then shows the account it reached. The
// panel is two parts, the lead (the mark, a heading and what signing in
// adds, on the surface tone) and the account's (the sign-in form or the
// signed-in view); a narrow window stacks them. The whole panel scrolls
// inside the window, so the lead's tone runs as long as the form; when it
// opens, the sign-in form's Apple Account field takes the focus.
func (f *feature) dialog() {
	surf := f.env.Surfaces
	size := ui.Current().Size()
	open := ui.NewSignal(false)
	// Surfaces says when it opens; the user closing it (Escape, the X, the
	// scrim) says when it is shut, and the dialog's own state is dropped.
	ui.Watch(surf.AccountOpen, func(on, _ bool) {
		if on && !open.Peek() {
			f.section.FocusAccount()
		}
		open.Set(on)
	})
	ui.Watch(open.Get, func(on, was bool) {
		if on || !was {
			return
		}
		f.section.Reset()
		if surf.AccountOpen() {
			surf.CloseAccount()
		}
	})
	stackedNow := func() bool { return min(dialogWidth, size.Get().Width-windowMargin) < stackBelow }
	kit.Dialog(open, kit.DialogOpts{Title: i18n.T("Account"), HideHeader: true, Bare: true, MaxWidth: dialogWidth}, func() {
		maxHeight := func() float32 { return max(size.Get().Height-windowMargin, minBody) }
		ui.ScrollView().Key("auth:body").Style(s.Width(s.Fill), s.MaxHeight(maxHeight)).Children(func() {
			ui.DynamicOn(stackedNow, func(stacked bool) {
				var layout ui.Element
				if stacked {
					layout = ui.Column().Key("auth:panels")
				} else {
					layout = ui.Row().Key("auth:panels").Style(s.Align(s.Stretch))
				}
				layout.Style(s.Width(s.Fill)).Children(func() {
					f.lead(stacked)
					edge := ui.Box().Key("auth:edge").Style(s.NoShrink(true), s.Background(theme.C("line"))).Role(ui.RoleNone)
					if stacked {
						edge.Style(s.Height(1), s.Width(s.Fill))
					} else {
						edge.Style(s.Width(1))
					}
					f.account(stacked)
				})
			})
		})
	})
}

// lead is the dialog's leading panel: the Sona mark, and under it the one
// heading and the three lines on what signing in adds. Beside the account it
// is as tall as the account's panel, the mark at the top and the words at the
// bottom; stacked it is a short band above it.
func (f *feature) lead(stacked bool) {
	col := ui.Column().Style(s.Background(theme.C("surface")), s.Gap(24))
	if stacked {
		col.Style(s.Width(s.Fill), s.Padding(36))
	} else {
		col.Style(s.Width(leadWidth), s.NoShrink(true), s.Padding(36))
	}
	col.Children(func() {
		ui.Row().Key("brand").Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			// The Sona mark: a record label seen from above, amber with a
			// spindle hole, as the sidebar draws it.
			ui.Row().Key("mark").Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Radius(11), s.Background(theme.C("amber")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Box().Key("hole").Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(theme.C("surface")))
			})
			leadText(i18n.T("Sona"), "heading", "ink").Style(s.FontWeight(700), s.LetterSpacing(-0.4))
		})
		if !stacked {
			ui.Box().Key("space").Style(s.Grow(1), s.MinHeight(0))
		}
		ui.Column().Key("words").Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
			leadText(i18n.T("Your Apple Music, on your desktop"), "title", "ink").Role(ui.RoleHeading).Level(2)
			ui.Column().Key("lines").Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				for _, l := range leadLines() {
					ui.Row().Key("line:"+l.icon).Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12)).Children(func() {
						theme.Glyph(l.icon, 16, theme.GlyphOpts{Color: theme.C("ink-muted")}).Key("icon").Style(s.Margin(2, 0, 0, 0))
						leadText(l.text, "body", "ink").Style(s.Grow(1), s.MinWidth(0))
					})
				}
			})
		})
	})
}

// account is the trailing panel: the account section. Signed in it has no
// title of its own, so the panel gives it one; the sign-in flow titles
// itself.
func (f *feature) account(stacked bool) {
	res := account.QueryStatus(f.d)
	col := ui.Column().Style(s.MinWidth(0), s.Padding(36))
	if stacked {
		col.Style(s.Width(s.Fill))
	} else {
		col.Style(s.Grow(1), s.Basis(0))
	}
	col.Children(func() {
		ui.Show(func() bool {
			r := res.Get()
			return r.HasData && r.Err == nil && account.HasAccount(r.Data.State)
		}, func() {
			leadText(i18n.T("Account"), "heading", "ink").Role(ui.RoleHeading).Level(3).Style(s.Margin(0, 0, 20, 0))
		})
		ui.Column().Key("section").Style(s.Width(s.Fill)).Children(func() {
			f.section.Build(false)
		})
	})
}

// leadText is a Text in one of the theme's type styles and colour tokens.
func leadText[V ui.StringValue](v V, style, color string) ui.Element {
	return theme.Text(v, style).Style(s.TextColor(theme.C(color)))
}
