package settings

import (
	"context"
	"strconv"

	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// desktopAPI is what General asks of DesktopService.
type desktopAPI interface {
	ResetWindowSize()
	LinkHandler() (services.LinkHandlerStatus, error)
	SetLinkHandler(ctx context.Context) (services.LinkHandlerStatus, error)
}

// desktopSeam is a test's replacement of DesktopService.
type desktopSeam struct{ api desktopAPI }

func (s *settings) desktop() desktopAPI {
	if v := stateOf[desktopSeam](s, "seam:desktop").api; v != nil {
		return v
	}
	return services.Service[services.DesktopService](s.env.Core)
}

// startupRows are Start at login and, once it is on, Start in the tray.
func (s *settings) startupRows(st func() config.Settings, caps services.Capabilities) {
	title := i18n.T("Start Sona when you log in")
	if !caps.Autostart {
		reason := ""
		if caps.NeedsAppBundle {
			reason = needsAppBundle()
		}
		s.unavailableRow("autostart", title, reason)
		return
	}
	desc := i18n.T("Adds Sona to your desktop's startup applications.")
	switch caps.OS {
	case "darwin":
		desc = i18n.T("Adds Sona to the login items in System Settings → General.")
	case "windows":
		desc = i18n.T("Adds Sona to the startup apps in Task Manager.")
	}
	s.switchRow(rowOpts{ID: "autostart", Title: title, Desc: desc},
		func() bool { return st().Desktop.Autostart }, false, func(on bool) { s.saveDesktop(func(d *config.Desktop) { d.Autostart = on }) })
	// Starting without a window needs the tray to open it from, and only
	// applies at login.
	if caps.Tray {
		ui.Show(func() bool { return st().Desktop.Autostart }, func() {
			s.switchRow(rowOpts{
				ID: "start-hidden", Title: i18n.T("Start in the tray"),
				Desc: i18n.T("At login, Sona starts without a window, ready to play from the tray or your media keys."),
			}, func() bool { return st().Desktop.StartHidden }, false, func(on bool) { s.saveDesktop(func(d *config.Desktop) { d.StartHidden = on }) })
		})
	}
}

// closeActionRow is what closing the window does; it needs the tray.
func (s *settings) closeActionRow(st func() config.Settings, caps services.Capabilities) {
	title := i18n.T("When the window is closed")
	if !caps.Tray {
		s.unavailableRow("close-action", title,
			i18n.T("Sona quits: it can't stay in the system tray on {platform} yet.", "platform", s.platformName()))
		return
	}
	items := []kit.SelectItem{
		kit.SelectOption(config.CloseToBackground, i18n.T("Keep playing in the background")),
		kit.SelectOption(config.CloseQuits, i18n.T("Quit Sona")),
	}
	s.selectRow(rowOpts{
		ID: "close-action", Title: title,
		Desc: i18n.T("In the background, music keeps playing and Sona stays in the system tray. Open it again from the tray, your media keys' player or the app launcher."),
	}, func() string { return st().Desktop.CloseAction }, items, false, func(v string) {
		s.saveDesktop(func(d *config.Desktop) { d.CloseAction = v })
	})
}

// titleBarRow is Title bar (Windows and Linux; macOS always keeps its own
// buttons in Sona's top bar): who draws it. The hint says what Automatic
// picks here, and a choice differing from the style the window was created
// with says it applies from the next start.
func (s *settings) titleBarRow(st func() config.Settings, caps services.Capabilities) {
	wc := caps.WindowControls
	var hint string
	switch {
	case wc.Automatic == "sona" && wc.Desktop != "":
		hint = i18n.T("Automatic uses Sona's title bar on {desktop}, with the window buttons where your desktop puts them.", "desktop", wc.Desktop)
	case wc.Automatic == "sona":
		hint = i18n.T("Automatic uses Sona's title bar, with the window buttons where your system puts them.")
	case wc.Desktop != "":
		hint = i18n.T("Automatic leaves the title bar to {desktop}.", "desktop", wc.Desktop)
	default:
		hint = i18n.T("Automatic leaves the title bar to your desktop, which Sona doesn't recognise.")
	}
	style := func() string { return st().TitleBar.Style }
	o := rowOpts{ID: "title-bar", Title: i18n.T("Title bar"), Desc: hint}
	// The window keeps the title bar it was created with until Sona restarts.
	o.Notes = func() {
		ui.Show(func() bool { return style() != wc.Style }, func() {
			theme.Text(i18n.T("Applies the next time Sona starts."), "secondary").Style(sty.TextColor(theme.C("ink")), sty.Margin(2, 0, 0, 0))
		})
	}
	items := []kit.SelectItem{
		kit.SelectOption(config.TitleBarAuto, i18n.T("Automatic")),
		kit.SelectOption(config.TitleBarSona, i18n.T("Sona's, with window buttons")),
		kit.SelectOption(config.TitleBarSonaNoButtons, i18n.T("Sona's, without window buttons")),
		kit.SelectOption(config.TitleBarDesktop, i18n.T("The desktop's")),
	}
	s.selectRow(o, style, items, false, func(v string) {
		s.save(func(st *config.Settings) { st.TitleBar.Style = v })
	})
}

// windowSizeRow shows the saved size and resets it.
func (s *settings) windowSizeRow(st func() config.Settings) {
	figure := func() string {
		w := st().Window
		return strconv.Itoa(w.Width) + " × " + strconv.Itoa(w.Height)
	}
	desc := func() string {
		w := st().Window
		if w.Maximised {
			return stripTags(i18n.T("Sona opens at the size you left it, maximised: <0>{width} × {height}</0>.", "width", strconv.Itoa(w.Width), "height", strconv.Itoa(w.Height)))
		}
		return stripTags(i18n.T("Sona opens at the size you left it: <0>{width} × {height}</0>.", "width", strconv.Itoa(w.Width), "height", strconv.Itoa(w.Height)))
	}
	s.row(rowOpts{ID: "window-size", Title: i18n.T("Window size"), Desc: desc, Ink: figure}, func() ui.Element {
		return kit.Button(i18n.T("Reset size"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).OnClick(func() {
			d := s.desktop()
			go func() {
				defer func() {
					if r := recover(); r != nil {
						s.env.Post(func() { kit.ToastErrorf(i18n.T("Couldn't reset the window"), "") })
					}
				}()
				d.ResetWindowSize()
			}()
		})
	})
}

// stripTags drops the <0> markers of a message's rich text.
func stripTags(t string) string { return i18n.StripTags(t) }
