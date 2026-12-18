package settings

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/power"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// shellRemakes makes sectionRigSized make the content again as the look
// changes, as the shell does.
var shellRemakes bool

// sectionRig is the page over the full Env opened on one section, with the
// toaster of the shell so a toast shows.
func sectionRig(t *testing.T, section string, opts ...uitest.Option) *rig {
	t.Helper()
	return sectionRigWith(t, section, nil, opts...)
}

// sectionRigWith is sectionRig with setup run before the first frame (a
// seam installed after it would be asked too late: a fetch the real service
// failed is not asked again for 5 s).
func sectionRigWith(t *testing.T, section string, setup func(*settings), opts ...uitest.Option) *rig {
	t.Helper()
	return sectionRigSized(t, section, 900, setup, opts...)
}

// sectionRigSized is sectionRigWith in a window of the given height.
func sectionRigSized(t *testing.T, section string, height int, setup func(*settings), opts ...uitest.Option) *rig {
	t.Helper()
	hn := uitest.New(t, opts...)
	r := &rig{t: t, h: hn, router: ui.NewRouter(settingsPath)}
	hn.Env.Nav = r.router
	hn.Env.Shortcuts = func() []module.BoundShortcut { return nil }
	r.s = newSettings(hn.Env,
		services.Service[services.SystemService](hn.Core), services.Service[services.PlatformService](hn.Core),
		fakeScrobbler{}, services.Service[services.IntegrationsService](hn.Core),
		services.Service[services.CDMService](hn.Core), services.Service[services.UpdatesService](hn.Core))
	r.s.init()
	followShell(hn)
	if setup != nil {
		setup(r.s)
	}
	r.tt = hn.Tester(t, func() {
		c := ui.Current()
		c.DisableAnimations() // a frozen test clock would redraw 20 frames per input
		content := func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				r.router.View(func(rt *ui.Route) {
					if rt.Match(settingsPath) {
						r.s.page(rt)
					}
				})
			})
		}
		if shellRemakes {
			// As the shell does (App.remade): the content goes and comes again
			// as the look changes, the focus asked for under its key.
			live, first := ui.NewSignal(true), true
			ui.Watch(theme.CurrentLook, func(theme.Look, theme.Look) {
				if first {
					first = false
					return
				}
				keepfocus.Capture()
				live.Set(false)
				c.Post(func() {
					live.Set(true)
					c.Post(keepfocus.Release)
				})
			})
			ui.Show(live, content)
		} else {
			content()
		}
		kit.Toaster()
	}, 1132, height)
	r.tt.Drain()
	r.router.Replace(settingsPath + "?section=" + section)
	r.tt.Drain()
	t.Cleanup(func() { theme.SetReduceEffects(false) })
	return r
}

// toggle moves the focus to a setting's switch (Find's landing) and presses Space.
func (r *rig) toggle(id string) {
	r.t.Helper()
	r.s.focusSetting(id)
	r.tt.Drain()
	r.tt.Key(0, ui.KeySpace)
}

// saved waits for the saved settings to satisfy ok.
func (r *rig) saved(what string, ok func(config.Settings) bool) {
	r.t.Helper()
	r.tt.Until(what, func() bool { return ok(r.h.Settings.Get()) })
}

func TestThemeChoiceTakesEffectAndSaves(t *testing.T) {
	r := sectionRig(t, "appearance")
	r.tt.Until("appearance", r.tt.Shows("Mode", "Theme", "System", "Light", "Dark", "Reduce effects", "Motion artwork"))
	if theme.Dark() {
		t.Fatal("starts light")
	}
	if err := r.tt.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	if !theme.Dark() {
		t.Error("Dark did not darken the theme")
	}
	r.saved("dark saved", func(s config.Settings) bool { return s.Theme == config.ThemeDark })

	if err := r.tt.Click("Light"); err != nil {
		t.Fatal(err)
	}
	if theme.Dark() {
		t.Error("Light did not lighten the theme")
	}
	r.saved("light saved", func(s config.Settings) bool { return s.Theme == config.ThemeLight })

	// System follows the desktop. (Under Light the window is Sona's, not the
	// desktop's: the desktop's appearance is only seen once System is chosen.)
	if err := r.tt.Click("System"); err != nil {
		t.Fatal(err)
	}
	r.saved("system saved", func(s config.Settings) bool { return s.Theme == config.ThemeSystem })
	r.tt.SetDark(true)
	r.tt.Drain()
	if !theme.Dark() {
		t.Error("System did not follow a dark desktop")
	}
	r.tt.SetDark(false)
	r.tt.Drain()
	if theme.Dark() {
		t.Error("System did not follow a light desktop")
	}
}

func TestReduceEffectsTakesEffectAndTurnsMotionArtworkOff(t *testing.T) {
	r := sectionRig(t, "appearance")
	r.tt.Until("appearance", r.tt.Shows("Motion artwork", "Plays the looping covers"))
	r.toggle("reduce-effects")
	if !theme.ReduceEffects() {
		t.Error("Reduce effects did not reach the theme")
	}
	r.saved("reduce effects saved", func(s config.Settings) bool { return s.ReduceEffects })
	r.tt.Until("the motion row's note", r.tt.Shows("Off while Reduce effects is on."))
	before := r.h.Settings.Get().MotionArtwork.Enabled
	// Disabled: nothing happens (mygo 1.0 does not focus a disabled control,
	// so the click stands for the keyboard's Space).
	_ = r.tt.Click("Motion artwork")
	r.tt.Drain()
	if got := r.h.Settings.Get().MotionArtwork.Enabled; got != before {
		t.Error("the disabled Motion artwork switch changed")
	}
	// Turned off again, the note is back.
	r.toggle("reduce-effects")
	r.saved("reduce effects off", func(s config.Settings) bool { return !s.ReduceEffects })
	if theme.ReduceEffects() {
		t.Error("Reduce effects stayed on")
	}
}

func TestMotionArtworkSaves(t *testing.T) {
	r := sectionRig(t, "appearance")
	r.tt.Until("appearance", r.tt.Shows("Motion artwork"))
	want := !r.h.Settings.Get().MotionArtwork.Enabled
	r.toggle("motion-artwork")
	r.saved("motion artwork saved", func(s config.Settings) bool { return s.MotionArtwork.Enabled == want })
}

// mainsMonitor is a power monitor of a computer on mains power.
type mainsMonitor struct{}

func (mainsMonitor) State() power.State    { return power.State{Source: power.SourceAC} }
func (mainsMonitor) Run(func(power.State)) {}
func (mainsMonitor) Close() error          { return nil }

// powerRig is the Appearance section on a platform that reports the power
// state (Capabilities().PowerState).
func powerRig(t *testing.T) *rig {
	t.Helper()
	return sectionRig(t, "appearance", uitest.Platform(func(p *services.Platform) {
		p.Power = func() (services.PowerMonitor, error) { return mainsMonitor{}, nil }
	}))
}

const pausedOnBattery = "Paused on battery power."

// Where the platform does not report the power state nothing pauses on
// battery, so there is nothing to keep: the row is not there, and Motion
// artwork does not promise a pause.
func TestKeepMotionOnBatteryIsHiddenWithoutThePowerState(t *testing.T) {
	r := sectionRig(t, "appearance")
	r.tt.Until("appearance", r.tt.Shows("Motion artwork", "Plays the looping covers"))
	r.tt.Drain()
	if r.tt.HasText("Keep motion on battery") || r.s.seen["motion-on-battery"] {
		t.Errorf("the Keep motion on battery row shows without the power state: %q", r.tt.Texts())
	}
	if r.tt.HasText(pausedOnBattery) {
		t.Error("Motion artwork says it pauses on battery without the power state")
	}
}

func TestKeepMotionOnBatterySavesAndMotionArtworkStopsSayingItPauses(t *testing.T) {
	r := powerRig(t)
	r.tt.Until("the row", r.tt.Shows("Motion artwork", "Keep motion on battery", pausedOnBattery))
	if r.h.Settings.Get().MotionArtwork.KeepOnBattery {
		t.Fatal("Keep motion on battery starts on")
	}
	if !r.s.seen["motion-on-battery"] {
		t.Error("no row motion-on-battery")
	}
	r.toggle("motion-on-battery")
	r.saved("kept on battery", func(s config.Settings) bool { return s.MotionArtwork.KeepOnBattery })
	r.tt.Until("the motion row no longer pauses", func() bool { return !r.tt.HasText(pausedOnBattery) })
	if !r.h.Settings.Get().MotionArtwork.Enabled {
		t.Error("Keep motion on battery turned motion artwork off")
	}
	r.toggle("motion-on-battery")
	r.saved("paused on battery again", func(s config.Settings) bool { return !s.MotionArtwork.KeepOnBattery })
	r.tt.Until("the pause is named again", r.tt.Shows(pausedOnBattery))
}

// Reduce effects turns motion off whatever the battery says: the row says so
// and is disabled, as Motion artwork is.
func TestKeepMotionOnBatteryIsDisabledWhileReduceEffectsIsOn(t *testing.T) {
	r := powerRig(t)
	r.tt.Until("the row", r.tt.Shows("Keep motion on battery"))
	r.toggle("reduce-effects")
	r.saved("reduce effects saved", func(s config.Settings) bool { return s.ReduceEffects })
	r.tt.Until("the note", r.tt.Shows("Off while Reduce effects is on."))
	r.toggle("motion-on-battery") // disabled: nothing happens
	r.tt.Drain()
	if r.h.Settings.Get().MotionArtwork.KeepOnBattery {
		t.Error("the disabled Keep motion on battery switch changed")
	}
}

func TestKeepMotionOnBatteryIsFoundWhereThePowerStateIs(t *testing.T) {
	ctx := testContext()
	if got := findIDs("battery", ctx); !slices.Equal(got, []string{"motion-on-battery"}) {
		t.Errorf("battery: %v", got)
	}
	ctx.caps.PowerState = false
	if got := findIDs("battery", ctx); len(got) != 0 {
		t.Errorf("battery without the power state: %v", got)
	}
	ctx.caps = nil
	if got := findIDs("battery", ctx); len(got) != 0 {
		t.Errorf("battery before the capabilities: %v", got)
	}
}

func TestAppearanceRowsAreInTheFindIndex(t *testing.T) {
	r := sectionRig(t, "appearance")
	r.tt.Until("appearance", r.tt.Shows("Theme"))
	for _, id := range []string{"theme", "theme-gallery", "themes-folder", "reduce-effects", "motion-artwork"} {
		if !r.s.seen[id] {
			t.Errorf("no row %q", id)
		}
	}
	if !slices.Contains(sections, "appearance") {
		t.Fatal("section")
	}
}
