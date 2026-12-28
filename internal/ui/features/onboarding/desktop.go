package onboarding

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// stepPhase is what a step that reads settings and capabilities shows: the
// failed read, the loading block, or the controls (made for the capabilities
// it holds, which are fixed for the process).
type stepPhase int

const (
	phaseFailed stepPhase = iota
	phaseLoading
	phaseReady
)

// phaseKey is the phase and what the controls are made for: the capabilities
// (which hold slices, so they are told apart by how they print).
type phaseKey struct {
	phase stepPhase
	caps  string
}

// phaseOf is the phase of a step reading settings and capabilities.
func phaseOf(settings *ui.Memo[store.Result[config.Settings]], caps *ui.Memo[store.Result[services.Capabilities]]) *ui.Memo[phaseKey] {
	return ui.NewMemo(func() phaseKey {
		st, cp := settings.Get(), caps.Get()
		switch {
		case st.Err != nil:
			return phaseKey{phase: phaseFailed}
		case !st.HasData || !cp.HasData:
			return phaseKey{phase: phaseLoading}
		}
		return phaseKey{phase: phaseReady, caps: fmt.Sprintf("%+v", cp.Data)}
	})
}

// desktopStep is Desktop: what closing the window does, starting at login,
// and what Sona does while music plays, each where the platform can. What it
// can't do yet is named in one line at the foot, so nothing goes missing
// quietly (DesktopStep.tsx).
func (o *onboarding) desktopStep() {
	settings, caps := o.settingsQ(), o.capsQ()
	phase := phaseOf(settings, caps)
	ui.DynamicOn(phase.Get, func(k phaseKey) {
		switch k.phase {
		case phaseFailed:
			o.settingsError(settings)
		case phaseLoading:
			loading(288)
		default:
			o.desktopControls(caps.Peek().Data, settings)
		}
	})
}

// desktopControls are the step's controls for the capabilities cp.
func (o *onboarding) desktopControls(cp services.Capabilities, settings *ui.Memo[store.Result[config.Settings]]) {
	cfg := func() config.Settings { return settings.Get().Data }
	desktop := func(patch func(*config.Desktop)) {
		o.save(func(s *config.Settings) { patch(&s.Desktop) })
	}
	integrations := func(patch func(*config.Integrations)) {
		o.save(func(s *config.Settings) { patch(&s.Integrations) })
	}
	// What the platform lacks, and what only a missing app bundle (a macOS
	// source build) keeps from working.
	var missing, needsBundle []string
	lacking := func(what string) {
		if cp.NeedsAppBundle {
			needsBundle = append(needsBundle, what)
		} else {
			missing = append(missing, what)
		}
	}
	if !cp.Autostart {
		lacking(i18n.T("starting at login"))
	}
	if !cp.Notifications {
		lacking(i18n.T("track notifications"))
	}

	ui.Column().Key("desktop").Style(style.Width(style.Fill), style.Gap(20)).Children(func() {
		if cp.Tray {
			stepGroup("close", i18n.T("When You Close the Window"), func() {
				choiceCards("close", i18n.T("When You Close the Window"), func() string { return cfg().Desktop.CloseAction }, []choice{
					{value: config.CloseToBackground, label: i18n.T("Keep playing"), hint: i18n.T("Sona stays in the system tray.")},
					{value: config.CloseQuits, label: i18n.T("Quit Sona"), hint: i18n.T("The music stops with it.")},
				}, no, func(v string) {
					desktop(func(d *config.Desktop) { d.CloseAction = v })
				})
			})
		}
		var rows []listRow
		if cp.Autostart {
			desc := i18n.T("Adds Sona to your desktop's startup applications.")
			switch cp.OS {
			case "darwin":
				desc = i18n.T("Adds Sona to the login items in System Settings → General.")
			case "windows":
				desc = i18n.T("Adds Sona to the startup apps in Task Manager.")
			}
			rows = append(rows, listRow{build: func() {
				switchRow("autostart", i18n.T("Start Sona when you log in"), desc,
					func() bool { return cfg().Desktop.Autostart }, no, func(on bool) { desktop(func(d *config.Desktop) { d.Autostart = on }) }, nil)
			}})
		}
		// Starting without a window needs the tray to open it from, and only applies at login.
		if cp.Autostart && cp.Tray {
			rows = append(rows, listRow{when: func() bool { return cfg().Desktop.Autostart }, build: func() {
				switchRow("start-hidden", i18n.T("Start in the tray"), i18n.T("At login, Sona starts without a window, ready for your media keys."),
					func() bool { return cfg().Desktop.StartHidden }, no, func(on bool) { desktop(func(d *config.Desktop) { d.StartHidden = on }) }, nil)
			}})
		}
		if cp.Notifications {
			rows = append(rows, listRow{build: func() {
				switchRow("notifications", i18n.T("Track notifications"), i18n.T("The song and artist when a new track starts, while Sona is in the background."),
					func() bool { return cfg().Integrations.Notifications }, no, func(on bool) { integrations(func(i *config.Integrations) { i.Notifications = on }) }, nil)
			}})
		}
		if cp.SleepInhibit {
			rows = append(rows, listRow{build: func() {
				switchRow("inhibit-sleep", i18n.T("Stay awake while playing"), i18n.T("The computer doesn't suspend on its own while music plays."),
					func() bool { return cfg().Integrations.InhibitSleep }, no, func(on bool) { integrations(func(i *config.Integrations) { i.InhibitSleep = on }) }, nil)
			}})
		}
		list("desktop", rows)

		if len(missing) > 0 || len(needsBundle) > 0 || !cp.Tray {
			var lines []string
			if len(missing) > 0 {
				lines = append(lines, i18n.T("Not on this platform yet: {missingList}.", "missingList", i18n.List(missing)))
			}
			if len(needsBundle) > 0 {
				lines = append(lines, i18n.T("Only when Sona runs from Sona.app: {needsList}.", "needsList", i18n.List(needsBundle)))
			}
			if !cp.Tray {
				lines = append(lines, i18n.T("Closing the window quits Sona: playing on in the background needs a system tray, which Sona can't use here yet."))
			}
			theme.Text(strings.Join(lines, " "), "sub").Key("missing").Style(style.TextColor(theme.C("ink-muted")))
		}
	})
}
