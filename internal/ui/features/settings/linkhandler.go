package settings

import (
	"context"
	"errors"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// keyLinkHandler is the query of the app that opens Apple Music links.
var keyLinkHandler = store.Key{"link-handler"}

// linkState is the answer of DesktopService.LinkHandler: who opens the links
// now, or that this build can't be chosen to (not installed as an app).
type linkState struct {
	services.LinkHandlerStatus
	Unsupported bool
}

// linkHandlerState outlives a frame: the change in flight.
type linkHandlerState struct{ setting *ui.Signal[bool] }

func (s *settings) linkHandler() store.Result[linkState] {
	api := s.desktop()
	return store.Use(s.env.Queries, keyLinkHandler, func(context.Context) (linkState, error) {
		st, err := api.LinkHandler()
		if errors.Is(err, errors.ErrUnsupported) {
			return linkState{Unsupported: true}, nil
		}
		return linkState{LinkHandlerStatus: st}, err
	})
}

// notInstalled is why an installed build is needed, per platform.
func notInstalled(os string) string {
	if os == "darwin" {
		return i18n.T("Only the installed Sona.app can be chosen for them, not a source build or a development bundle.")
	}
	return i18n.T("Sona's desktop entry isn't installed (a source build, a Flatpak or an AppImage that isn't integrated), so your desktop can't choose Sona for them.")
}

// linkHandlerRow is Apple Music links: whether music:// and itms:// links
// (the Open in Music buttons of web pages) open in Sona, and a button that
// makes Sona the app that opens them. macOS gives Music.app those schemes
// until the user chooses another app, and https://music.apple.com links stay
// with the browser.
func (s *settings) linkHandlerRow(caps services.Capabilities) {
	title := i18n.T("Open Apple Music links in Sona")
	if !caps.LinkHandler {
		// No link handler on this platform: no row, unless macOS ties it to
		// the app bundle.
		if caps.NeedsAppBundle {
			s.unavailableRow("link-handler", title, needsAppBundle())
		}
		return
	}
	res := ui.NewMemoFunc(s.linkHandler, nil)
	unsupported := func() bool { r := res.Get(); return r.HasData && r.Data.Unsupported }
	ui.Show(unsupported, func() { s.unavailableRow("link-handler", title, notInstalled(caps.OS)) })
	ui.Show(func() bool { return !unsupported() }, func() { s.linkHandlerChoice(title, res) })
}

// linkHandlerChoice is the row itself, where the links can be chosen.
func (s *settings) linkHandlerChoice(title string, res *ui.Memo[store.Result[linkState]]) {
	ls := stateOf[linkHandlerState](s, "link-handler")
	if ls.setting == nil {
		ls.setting = ui.NewSignal(false)
	}
	setting := ls.setting
	sona := func() bool { r := res.Get(); return r.HasData && r.Data.Sona }
	note := func() string {
		r := res.Get()
		switch {
		case r.HasData && !r.Data.Sona && r.Data.Other != "":
			return i18n.T("They open in {app} now.", "app", r.Data.Other)
		case r.HasData && !r.Data.Sona:
			return i18n.T("Another app opens them now.")
		case !r.HasData && r.Err != nil:
			return i18n.T("Couldn't tell which app opens them: {reason}", "reason", i18n.ErrorMessage(r.Err))
		}
		return ""
	}
	var btn ui.Element
	o := rowOpts{
		ID: "link-handler", Title: title, Focus: &btn,
		Desc: i18n.T("Links that start with music:// or itms://, such as the Open in Music button on a web page, open in the app you choose. Links that start with https:// stay with your browser."),
	}
	o.Notes = func() {
		ui.Show(func() bool { return note() != "" }, func() {
			theme.Text(note, "secondary").Style(style.TextColor(theme.C("ink")), style.Margin(2, 0, 0, 0))
		})
	}
	s.row(o, func() ui.Element {
		ui.Show(sona, func() {
			ui.Row().Key("sona").Style(style.Gap(6), style.Align(style.Center)).Role(ui.RoleStatus).Label(title).Children(func() {
				ui.Icon(theme.Icon("circle-check")).Style(style.FontSize(16), style.TextColor(theme.C("positive")))
				theme.Text(i18n.T("Sona opens them"), "secondary").Style(style.TextColor(theme.C("ink")))
			})
		}, func() {
			label := func() string {
				if setting.Get() {
					return i18n.T("Setting…")
				}
				return i18n.T("Make Sona the default")
			}
			kit.Button(label, kit.ButtonOpts{
				Variant: kit.Outline, Size: kit.SizeSM, Spin: setting,
				Disabled: func() bool { r := res.Get(); return setting.Get() || (!r.HasData && r.Err == nil) },
			}).Ref(&btn).OnClick(func() {
				other := ""
				if r, ok := store.Peek[linkState](s.env.Queries, keyLinkHandler); ok {
					other = r.Other
				}
				s.makeLinkHandler(setting, other)
			})
		})
		return ui.Element{}
	})
}

// makeLinkHandler asks the system to open Apple Music links with Sona. The
// system may ask the user first or keep its choice, so the answer decides
// what the row shows, and a choice that didn't take says so.
func (s *settings) makeLinkHandler(setting *ui.Signal[bool], other string) {
	setting.Set(true)
	api := s.desktop()
	go func() {
		st, err := api.SetLinkHandler(context.Background())
		s.env.Post(func() {
			setting.Set(false)
			switch {
			case err != nil:
				kit.ToastErrorf(i18n.T("Couldn't change the app for Apple Music links"), i18n.ErrorMessage(err))
				s.env.Queries.Invalidate(keyLinkHandler)
				return
			case !st.Sona:
				name := st.Other
				if name == "" {
					name = other
				}
				kit.ToastErrorf(i18n.T("Sona isn't the default yet"), keptMessage(name))
			}
			store.Set(s.env.Queries, keyLinkHandler, linkState{LinkHandlerStatus: st})
		})
	}()
}

// keptMessage says which app the system kept for the links.
func keptMessage(name string) string {
	if name == "" {
		return i18n.T("Your system kept its choice.")
	}
	return i18n.T("Your system kept {app}.", "app", name)
}
