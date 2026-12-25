package settings

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
	"github.com/coredev-uk/sona-go/internal/update"
)

// fakeUpdates is the update check without GitHub.
type fakeUpdates struct {
	mu         sync.Mutex
	status     services.UpdateStatus
	checkErr   error
	openErr    error
	checks     int
	opens      int
	installs   int
	installErr error
	onOpen     func()
	notes      services.WhatsNew
	notesErr   error
}

func (f *fakeUpdates) CurrentNotes(context.Context) (services.WhatsNew, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.notes, f.notesErr
}

func (f *fakeUpdates) Status() services.UpdateStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeUpdates) Check(context.Context) (services.UpdateStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks++
	return f.status, f.checkErr
}

func (f *fakeUpdates) OpenRelease() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens++
	if f.onOpen != nil {
		f.onOpen()
	}
	return f.openErr
}

func (f *fakeUpdates) Install(context.Context) (services.UpdateStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installs++
	return f.status, f.installErr
}

// Previous and RestorePrevious are Diagnostics' (diagnostics_test.go): here
// no version is kept.
func (f *fakeUpdates) Previous() services.PreviousVersion { return services.PreviousVersion{} }
func (f *fakeUpdates) RestorePrevious() error             { return nil }

func (f *fakeUpdates) count() (checks, opens int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checks, f.opens
}

// fakeDesktop is the window and the system's choice of the app for Apple
// Music links: link is who opens them (linkErr instead when it is set), and
// a change makes Sona the one unless keeps says the system refuses.
type fakeDesktop struct {
	mu      sync.Mutex
	resets  int
	link    services.LinkHandlerStatus
	linkErr error
	keeps   bool
	sets    int
}

func (f *fakeDesktop) ResetWindowSize() { f.mu.Lock(); f.resets++; f.mu.Unlock() }
func (f *fakeDesktop) count() int       { f.mu.Lock(); defer f.mu.Unlock(); return f.resets }

func (f *fakeDesktop) LinkHandler() (services.LinkHandlerStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.link, f.linkErr
}

func (f *fakeDesktop) SetLinkHandler(context.Context) (services.LinkHandlerStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets++
	if !f.keeps {
		f.link = services.LinkHandlerStatus{Sona: true}
	}
	return f.link, nil
}

func (f *fakeDesktop) linkSets() int { f.mu.Lock(); defer f.mu.Unlock(); return f.sets }

type fakeLanguages struct{ l services.AppleLanguages }

func (f fakeLanguages) Languages(float64) services.AppleLanguages { return f.l }

// generalRig is the page on General over fakes for everything that would
// touch the machine (updates, the window, Apple's locales), with the
// toasts drawn, capabilities of a full Linux desktop and settings the test
// may change first.
type generalRig struct {
	*rig
	up *fakeUpdates
	dt *fakeDesktop
}

func newGeneralRig(t *testing.T, caps services.Capabilities, prepare func(*config.Settings)) *generalRig {
	t.Helper()
	hn := uitest.New(t)
	hn.Env.HasRoute = func(p string) bool { return p == "/library/albums" }
	if prepare != nil {
		cur := hn.Settings.Get()
		prepare(&cur)
		if _, err := hn.Settings.Update(func(s *config.Settings) { *s = cur }); err != nil {
			t.Fatal(err)
		}
	}
	r := &rig{t: t, h: hn, router: ui.NewRouter(settingsPath)}
	hn.Env.Nav = r.router
	r.s = newSettings(hn.Env, services.Service[services.SystemService](hn.Core), services.Service[services.PlatformService](hn.Core),
		fakeScrobbler{}, services.Service[services.IntegrationsService](hn.Core),
		services.Service[services.CDMService](hn.Core), nil)
	up := &fakeUpdates{status: services.UpdateStatus{Current: "1.0.0", Checkable: true}}
	dt := &fakeDesktop{}
	r.s.updates = up
	stateOf[desktopSeam](r.s, "seam:desktop").api = dt
	stateOf[languagesSeam](r.s, "seam:translations").api = fakeLanguages{}
	r.s.init()
	followShell(hn)
	store.Set(hn.Env.Queries, store.KeyUpdates, up.status) // the updates module's mirror
	store.Set(hn.Env.Queries, store.KeyCapabilities, caps)
	r.tt = hn.Tester(t, func() {
		c := ui.Current()
		c.DisableAnimations() // a frozen test clock would redraw 20 frames per input
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			r.router.View(func(rt *ui.Route) {
				if rt.Match(settingsPath) {
					r.s.page(rt)
				}
			})
			kit.Toaster()
		})
	}, 1132, 800)
	g := &generalRig{rig: r, up: up, dt: dt}
	// Every first fetch has landed (a later Set would be overwritten).
	r.tt.Until("General", r.tt.Shows("Starting Sona", "Updates", "Check now"))
	return g
}

func (g *generalRig) click(label string) {
	g.t.Helper()
	if err := g.tt.Click(label); err != nil {
		g.t.Fatal(err)
	}
	g.tt.Drain()
}

// focus lands the keyboard on a row's control, as Find a setting does (the
// row's title is the first text of that name, so clicking it hits the
// title).
func (g *generalRig) focus(id string) {
	g.t.Helper()
	g.s.focusSetting(id)
	g.tt.Drain()
	g.tt.Drain()
}

// toggle flips a row's switch with Space.
func (g *generalRig) toggle(id string) {
	g.t.Helper()
	g.focus(id)
	g.tt.Key(0, ui.KeySpace)
	g.tt.Drain()
}

// choose opens a row's select with Enter and clicks an option.
func (g *generalRig) choose(id, option string) {
	g.t.Helper()
	g.focus(id)
	g.tt.Key(0, ui.KeyEnter)
	g.tt.Drain()
	g.click(option)
}

func (g *generalRig) saved() config.Settings { return g.h.Settings.Get() }

func (g *generalRig) until(what string, ok func() bool) {
	g.t.Helper()
	g.tt.Until(what, ok)
}

func TestGeneralShowsEveryGroupAndRowInOrder(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) { s.Desktop.Autostart = false })
	g.tt.Until("rows", g.tt.Shows("Starting Sona", "Window", "While Music Plays", "Updates", "Start Sona when you log in",
		"Open on", "First-run setup", "When the window is closed", "Title bar", "Window size", "Track notifications",
		"Stay awake while playing", "New Releases", "Track new releases from favourite artists", "Also show releases as desktop notifications",
		"Check for updates when Sona starts"))
	if g.tt.HasText("Start in the tray") {
		t.Error("Start in the tray shows with autostart off")
	}
	// The language is English and chosen ("en" in the harness): offered.
	if !g.tt.HasText("Language") || !g.s.languageRow() {
		t.Error("the Language row is not offered while a language is chosen")
	}
}

func TestLanguageRowIsHiddenWithEnglishAloneAndAutomatic(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) { s.Language = "" })
	g.tt.Until("rows", g.tt.Shows("Starting Sona"))
	if g.tt.HasText("Automatic follows your Apple Music") || g.s.languageRow() {
		t.Error("Language is offered with English alone and Automatic")
	}
}

func TestChangingLanguageSavesAndRefetchesEveryQuery(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) { s.Language = "fr" })
	g.tt.Until("language", g.tt.Shows("Français"))
	fetches := 0
	var mu sync.Mutex
	probe := func() int {
		mu.Lock()
		defer mu.Unlock()
		return fetches
	}
	use := func() {
		store.Use(g.h.Env.Queries, store.Key{"probe"}, func(context.Context) (int, error) {
			mu.Lock()
			defer mu.Unlock()
			fetches++
			return fetches, nil
		}, store.Options{Stale: store.Forever})
	}
	use()
	g.until("probe fetched", func() bool { use(); return probe() == 1 })
	g.choose("language", "English")
	g.until("saved", func() bool { return g.saved().Language == "en" })
	g.until("refetched in the new language", func() bool { use(); return probe() >= 2 })
	// The same language is a no-op.
	g.choose("language", "English")
	g.tt.Drain()
	if g.saved().Language != "en" {
		t.Errorf("language %q", g.saved().Language)
	}
	// Automatic stores the empty string.
	g.choose("language", "Automatic")
	g.until("automatic", func() bool { return g.saved().Language == "" })
}

func TestOpenOnOffersTheRegisteredPagesAndTheChoiceIsWhereSonaOpens(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) { s.Desktop.LastRoute = "/charts"; s.Desktop.ResumeLastRoute = true })
	*stateOf[func(string) bool](g.s, "seam:hasRoute") = func(p string) bool { return p == "/library/albums" || p == "/library/songs" }
	g.remake()
	g.choose("start-page", "Songs")
	g.until("start page", func() bool {
		d := g.saved().Desktop
		return d.StartPage == "/library/songs" && !d.ResumeLastRoute && d.LastRoute == ""
	})
	// What Sona opens on at the next start (the shell reads StartPage; the
	// shell's own test covers that it opens there).
	if got := g.saved().Desktop.StartRoute(); got != "/library/songs" {
		t.Errorf("the next start opens %q", got)
	}
	// A page no module registered is not offered; the last page always is.
	g.tt.Key(0, ui.KeyEnter)
	g.tt.Drain()
	if g.tt.HasText("Charts") {
		t.Error("an unregistered page is offered")
	}
	if !g.tt.HasText("The page you were last on") {
		t.Error("the last page is not offered")
	}
	g.tt.Key(0, ui.KeyEscape)
	g.tt.Drain()
}

func TestOpenOnOffersThePageYouWereLastOnAndSavesItAsResume(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) {
		s.Desktop.StartPage = "/library/songs"
		s.Desktop.LastRoute = "/library/songs"
	})
	*stateOf[func(string) bool](g.s, "seam:hasRoute") = func(p string) bool { return p == "/library/albums" || p == "/library/songs" }
	g.remake()
	g.until("page and summary", g.tt.Shows("Songs", "Opens on Songs"))
	g.choose("start-page", "The page you were last on")
	g.until("resume saved", func() bool {
		d := g.saved().Desktop
		return d.ResumeLastRoute && d.StartPage == "/library/songs"
	})
	g.until("trigger and summary", g.tt.Shows("The page you were last on", "Opens where you left off"))
	if g.tt.HasText("Opens on Songs") {
		t.Error("the summary still names a page")
	}
	// Choosing a page again turns the memory off.
	g.choose("start-page", "Albums")
	g.until("page saved", func() bool {
		d := g.saved().Desktop
		return !d.ResumeLastRoute && d.StartPage == "/library/albums" && d.LastRoute == ""
	})
	g.until("summary", g.tt.Shows("Opens on Albums"))
}

func TestOpenOnShowsThePageTheShellOpens(t *testing.T) {
	// The saved "/" is registered by no module here: the shell opens the
	// first registered page, and the select and the summary say so.
	g := newGeneralRig(t, linuxCaps(), nil)
	g.until("trigger and summary", g.tt.Shows("Albums", "Opens on Albums"))
	if g.tt.HasText("Opens where you left off") {
		t.Error("the summary names route memory with it off")
	}
	*stateOf[func(string) bool](g.s, "seam:hasRoute") = func(p string) bool { return p == "/charts" || p == "/library/songs" }
	if route, label := g.s.openOn(config.Desktop{StartPage: "/library/songs"}); route != "/library/songs" || label != "Songs" {
		t.Errorf("saved page offered: %q %q", route, label)
	}
	if route, label := g.s.openOn(config.Desktop{StartPage: "/"}); route != "/charts" || label != "Charts" {
		t.Errorf("fallback: %q %q", route, label)
	}
	*stateOf[func(string) bool](g.s, "seam:hasRoute") = func(string) bool { return false }
	if route, _ := g.s.openOn(config.Desktop{StartPage: "/"}); route != "" {
		t.Errorf("nothing registered: %q", route)
	}
}

func TestCloseActionSavesAndTheServiceReadsIt(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.choose("close-action", "Quit Sona")
	g.until("quit", func() bool { return g.saved().Desktop.CloseAction == config.CloseQuits })
	g.choose("close-action", "Keep playing in the background")
	g.until("background", func() bool { return g.saved().Desktop.CloseAction == config.CloseToBackground })
}

func TestCloseActionIsUnavailableWithoutATray(t *testing.T) {
	caps := linuxCaps()
	caps.Tray = false
	g := newGeneralRig(t, caps, nil)
	g.tt.Until("reason", g.tt.Shows("Sona quits: it can't stay in the system tray on Linux yet."))
}

func TestStartInTheTraySavesWhenAutostartIsOn(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	// The cached copy says autostart is on, as after turning it on.
	cur := g.saved()
	cur.Desktop.Autostart, cur.Desktop.StartHidden = true, true
	store.Set(g.h.Env.Queries, store.KeySettings, cur)
	g.tt.Until("row", g.tt.Shows("Start in the tray"))
	g.toggle("start-hidden")
	g.until("start hidden off", func() bool { return !g.saved().Desktop.StartHidden })
}

func TestAutostartIsRefusedWhereTheServiceHasNoBackend(t *testing.T) {
	// The harness's DesktopService has no autostart backend: turning it on
	// is refused and the setting returns to off (desktop_test.go).
	g := newGeneralRig(t, linuxCaps(), nil)
	g.toggle("autostart")
	g.until("reverted", func() bool {
		return !g.saved().Desktop.Autostart && !g.tt.HasText("Start in the tray")
	})
}

func TestAutostartIsAnUnavailableRowWithoutTheCapability(t *testing.T) {
	caps := linuxCaps()
	caps.Autostart, caps.Notifications, caps.SleepInhibit = false, false, false
	g := newGeneralRig(t, caps, nil)
	g.tt.Until("unavailable", g.tt.Shows("Start Sona when you log in", "Track notifications", "Stay awake while playing",
		"Also show releases as desktop notifications", "Not available on Linux yet."))
}

func TestTitleBarSelectSavesTheStyleAndSaysItAppliesFromTheNextStart(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.tt.Until("row", g.tt.Shows("Title bar", "Automatic leaves the title bar to your desktop, which Sona doesn't recognise."))
	if g.tt.HasText("Applies the next time Sona starts.") {
		t.Error("the hint shows before a change")
	}
	g.choose("title-bar", "The desktop's")
	g.until("saved", func() bool { return g.saved().TitleBar.Style == config.TitleBarDesktop })
	g.until("next-start hint", g.tt.Shows("The desktop's", "Applies the next time Sona starts."))
	g.choose("title-bar", "Sona's, without window buttons")
	g.until("saved again", func() bool { return g.saved().TitleBar.Style == config.TitleBarSonaNoButtons })
	// Back to the style the window was created with: nothing pending.
	g.choose("title-bar", "Automatic")
	g.until("auto", func() bool {
		return g.saved().TitleBar.Style == config.TitleBarAuto && !g.tt.HasText("Applies the next time Sona starts.")
	})
}

func TestTitleBarHintSaysWhatAutomaticPicksHere(t *testing.T) {
	caps := linuxCaps()
	caps.WindowControls.Automatic, caps.WindowControls.Desktop = "sona", "GNOME"
	g := newGeneralRig(t, caps, nil)
	g.tt.Until("hint", g.tt.Shows("Automatic uses Sona's title bar on GNOME, with the window buttons where your desktop puts them."))
	caps.WindowControls.Desktop = ""
	g2 := newGeneralRig(t, caps, nil)
	g2.tt.Until("hint", g2.tt.Shows("Automatic uses Sona's title bar, with the window buttons where your system puts them."))
	caps.WindowControls.Automatic, caps.WindowControls.Desktop = "desktop", "sway"
	g3 := newGeneralRig(t, caps, nil)
	g3.tt.Until("hint", g3.tt.Shows("Automatic leaves the title bar to sway."))
}

func TestTitleBarIsOnlyShownWhereTheWindowHasAFrame(t *testing.T) {
	for _, native := range []string{"inset", "none"} {
		caps := linuxCaps()
		caps.WindowControls.Native = native
		g := newGeneralRig(t, caps, nil)
		g.tt.Until("window group", g.tt.Shows("Window size"))
		if g.tt.HasText("Title bar") {
			t.Errorf("the Title bar row shows with Native %q", native)
		}
	}
}

func TestResetSizeCallsTheServiceAndNeverToastsOnSuccess(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) { s.Window = config.Window{Width: 1280, Height: 800, Maximised: true} })
	g.tt.Until("size", g.tt.Shows("Sona opens at the size you left it, maximised: 1280 × 800."))
	g.reveal("window-size")
	g.click("Reset size")
	g.until("reset", func() bool { return g.dt.count() == 1 })
	if g.tt.HasText("Couldn't reset the window") {
		t.Error("toast after a successful reset")
	}
}

// The figures of the window size are in ink, the rest of the line muted
// (SettingRow's <b>).
func TestWindowSizeFigureIsInInk(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) { s.Window = config.Window{Width: 1280, Height: 800} })
	g.tt.Until("size", g.tt.Shows("Sona opens at the size you left it: 1280 × 800."))
	g.reveal("window-size")
	ink, muted := theme.C("ink"), theme.C("ink-muted")
	closest := func(r ui.Rect, c style.Color) float64 {
		img := g.tt.Image()
		s := float64(img.Bounds().Dx()) / 1132 // the rig's width
		best := 1e9
		for y := int(float64(r.Y) * s); y < int(float64(r.Y+r.H)*s); y++ {
			for x := int(float64(r.X) * s); x < int(float64(r.X+r.W)*s); x++ {
				p := img.RGBAAt(x, y)
				d := math.Abs(float64(p.R)-float64(c.R)) + math.Abs(float64(p.G)-float64(c.G)) + math.Abs(float64(p.B)-float64(c.B))
				best = min(best, d)
			}
		}
		return best
	}
	line, ok := g.tt.Find("Sona opens at the size you left it: 1280 × 800.")
	if !ok {
		t.Fatalf("no description among %q", g.tt.Texts())
	}
	gap := math.Abs(float64(ink.R)-float64(muted.R)) + math.Abs(float64(ink.G)-float64(muted.G)) + math.Abs(float64(ink.B)-float64(muted.B))
	// Both inks are on the line: the muted sentence and the figures in ink.
	if d := closest(line, ink); d > gap/2 {
		t.Errorf("no ink on the line (closest %v of %v apart): the figure is muted", d, gap)
	}
	if d := closest(line, muted); d > gap/2 {
		t.Errorf("no muted text on the line (closest %v of %v apart)", d, gap)
	}
}

func TestSetupRowOpensTheWelcomeStep(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.click("Set up Sona again")
	if !g.h.Env.Surfaces.SetupOpen() || g.h.Env.Surfaces.SetupStep() != store.SetupWelcome {
		t.Error("the setup did not open at Welcome")
	}
}

func TestNotificationsAndStayAwakeSave(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.toggle("track-notifications")
	g.until("notifications", func() bool { return !g.saved().Integrations.Notifications })
	g.toggle("inhibit-sleep")
	g.until("inhibit", func() bool { return !g.saved().Integrations.InhibitSleep })
}

// The artist tracker is off until it is turned on; the second switch,
// desktop notifications for releases, is off too and only exists where the
// platform has notifications.
func TestArtistTrackerSwitchesSave(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	if st := g.saved().ArtistTracker; st.Enabled || st.Desktop {
		t.Fatalf("the tracker is on by default: %+v", st)
	}
	g.tt.Until("both rows", g.tt.Shows("Track new releases from favourite artists", "Also show releases as desktop notifications",
		"A reminder that comes due and new releases from your artists are always in Notifications"))
	g.toggle("artist-tracker")
	g.until("tracking on", func() bool { return g.saved().ArtistTracker.Enabled })
	if g.saved().ArtistTracker.Desktop {
		t.Error("turning the tracker on turned the notification on")
	}
	g.toggle("artist-tracker-notify")
	g.until("notification on", func() bool { return g.saved().ArtistTracker.Desktop })
	g.toggle("artist-tracker")
	g.until("tracking off", func() bool { return !g.saved().ArtistTracker.Enabled })
}

// The desktop switch also covers release reminders, so it works with the
// tracker off.
func TestReleaseDesktopSwitchWorksWithTheTrackerOff(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.tt.Until("row", g.tt.Shows("Also show releases as desktop notifications"))
	g.focus("artist-tracker-notify")
	g.tt.Key(0, ui.KeySpace)
	g.until("desktop on", func() bool { return g.saved().ArtistTracker.Desktop })
	if g.saved().ArtistTracker.Enabled {
		t.Error("the desktop switch turned the tracker on")
	}
}

func TestArtistTrackerNotificationRowFollowsTheCapability(t *testing.T) {
	with := newGeneralRig(t, linuxCaps(), nil)
	with.tt.Until("row", with.tt.Shows("Also show releases as desktop notifications", "This also shows them on your desktop: one for each release, or one summary when several arrive together."))
	if with.tt.HasText("Not available on Linux yet.") {
		t.Error("the unavailable line shows with notifications")
	}

	caps := linuxCaps()
	caps.Notifications = false
	without := newGeneralRig(t, caps, nil)
	without.tt.Until("row", without.tt.Shows("Track new releases from favourite artists", "Also show releases as desktop notifications", "Not available on Linux yet."))
	if without.tt.HasText("This also shows them on your desktop") {
		t.Error("the notification switch shows without notifications")
	}
	// The tracker itself needs none: it still lists.
	without.toggle("artist-tracker")
	without.until("tracking on", func() bool { return without.saved().ArtistTracker.Enabled })

	caps.NeedsAppBundle = true
	bundle := newGeneralRig(t, caps, nil)
	bundle.tt.Until("row", bundle.tt.Shows("Also show releases as desktop notifications", "Only when Sona runs from Sona.app, not from a source build."))
}

func TestIntegrationsNotesSayWhenTheDesktopLacksTheService(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	store.Set(g.h.Env.Queries, keyIntegrations, services.IntegrationsStatus{Notifications: "unavailable", Inhibit: "unavailable"})
	g.until("notes", g.tt.Shows("No notification service is running on this desktop.",
		"Neither logind nor the desktop portal answered, so sleep can't be blocked."))
}

// macCaps is a Mac running from Sona.app: notifications, the login item,
// the sleep inhibitor, the power source and the file chooser are there, and
// the notifications are plain, with a Next button.
func macCaps() services.Capabilities {
	c := linuxCaps()
	c.OS, c.PlainNotifications, c.NotificationButtons = "darwin", true, true
	c.WindowControls = services.WindowControls{Native: "inset", Automatic: "desktop", Style: "auto"}
	return c
}

// On macOS a notification is the song, a click and a Next button, and the
// login item is in System Settings: the rows don't promise artwork or the
// desktop's startup applications.
func TestMacRowsDescribeMacOSNotificationsAndLoginItem(t *testing.T) {
	g := newGeneralRig(t, macCaps(), nil)
	g.until("rows", g.tt.Shows(
		"Shows the song and artist when a new track starts, with a Next button; click it to open Sona. Not shown while Sona's window is in front.",
		"Adds Sona to the login items in System Settings → General."))
	if g.tt.HasText("startup applications") {
		t.Errorf("a Linux promise on macOS: %q", g.tt.Texts())
	}
}

// Windows' notifications have no buttons, so the row promises none.
func TestPlainNotificationsWithNoButtonsPromiseNoNext(t *testing.T) {
	caps := linuxCaps()
	caps.OS, caps.PlainNotifications = "windows", true
	g := newGeneralRig(t, caps, nil)
	g.until("the row", g.tt.Shows("Shows the song and artist when a new track starts; click it to open Sona. Not shown while Sona's window is in front."))
}

// A system that lets Sona show no notifications says where to turn them on,
// and says nothing once it lets them.
func TestDeniedNotificationsSayWhereToAllowThem(t *testing.T) {
	g := newGeneralRig(t, macCaps(), nil)
	const note = "macOS isn't letting Sona show notifications: allow them in System Settings → Notifications."
	store.Set(g.h.Env.Queries, keyIntegrations, services.IntegrationsStatus{Notifications: services.IntegrationDenied})
	g.until("the note", g.tt.Shows(note))
	store.Set(g.h.Env.Queries, keyIntegrations, services.IntegrationsStatus{Notifications: services.IntegrationReady})
	g.until("the note gone", func() bool { return !g.tt.HasText(note) })
}

// A source build on a Mac says what it needs, not that macOS lacks it.
func TestSourceBuildOnMacSaysItNeedsTheAppBundle(t *testing.T) {
	caps := macCaps()
	caps.Notifications, caps.Autostart, caps.PlainNotifications, caps.NeedsAppBundle = false, false, false, true
	g := newGeneralRig(t, caps, nil)
	g.until("the reason", g.tt.Shows("Only when Sona runs from Sona.app, not from a source build."))
	if g.tt.HasText("Not available on macOS yet.") {
		t.Errorf("a source build says macOS lacks them: %q", g.tt.Texts())
	}
	// The rows keep their place and title.
	if !g.tt.Shows("Start Sona when you log in", "Track notifications")() {
		t.Errorf("rows missing: %q", g.tt.Texts())
	}
}

func TestUpdatesCheckSwitchSaves(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.toggle("updates-check")
	g.until("saved", func() bool { return !g.saved().Updates.Check })
}

func TestWhatsNewSwitchSavesAndKeepsTheVersionSeen(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), func(s *config.Settings) { s.Updates.WhatsNewSeen = "0.9.0" })
	if !g.saved().Updates.WhatsNew {
		t.Fatal("What's New is off by default")
	}
	g.toggle("updates-whatsnew")
	g.until("saved", func() bool { return !g.saved().Updates.WhatsNew })
	if got := g.saved().Updates.WhatsNewSeen; got != "0.9.0" {
		t.Errorf("the version seen = %q after a save from the page, want 0.9.0", got)
	}
}

// "Release notes" fetches the running version's notes and asks the updates
// module's dialog for them; a release without notes says so.
func TestReleaseNotesButtonOpensTheRunningVersionsNotes(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.toEnd()
	g.click("Show")
	g.until("no notes", g.tt.Shows("This version has no release notes"))
	if _, ok := g.h.Env.Surfaces.WhatsNew(); ok {
		t.Fatal("the dialog opened for a release with no notes")
	}
	g.up.mu.Lock()
	g.up.notes = services.WhatsNew{Version: "1.0.0", Notes: "### Fixes\n\n* a fix\n"}
	g.up.mu.Unlock()
	g.click("Show")
	g.until("dialog", func() bool { _, ok := g.h.Env.Surfaces.WhatsNew(); return ok })
}

func TestUpdateVerdicts(t *testing.T) {
	now := g0(time.Now())
	cases := []struct {
		name string
		st   services.UpdateStatus
		want []string
		not  []string
	}{
		{"dev", services.UpdateStatus{Current: "dev"}, []string{"Development build (dev): not checked for updates"}, []string{"Check now"}},
		{"dev no version", services.UpdateStatus{}, []string{"Development build (no version): not checked for updates"}, nil},
		{
			"available",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true},
			[]string{"Sona 1.1.0 is available", "Download the new package from the release page", "View release", "Check now"},
			nil,
		},
		{
			"appimage",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, AppImage: true},
			[]string{"Update this AppImage in place"},
			nil,
		},
		{
			"self-update",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, SelfUpdate: true},
			[]string{"Sona 1.1.0 is available", "Install it now and Sona restarts into it", "Install and restart"},
			nil,
		},
		{
			"installing",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, SelfUpdate: true, Installing: true, Downloaded: 1, Total: 4},
			[]string{"Downloading Sona 1.1.0…", "Downloading…"},
			[]string{"Install it now"},
		},
		{
			"install failed",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, SelfUpdate: true, InstallError: services.CodeUpdateSignature},
			[]string{"The update isn't signed with Sona's key"},
			nil,
		},
		{
			"no signing key",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, Disabled: services.UpdatesUnsigned},
			[]string{"This build has no update signing key", "View release"},
			[]string{"Install and restart"},
		},
		{
			"not writable",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.0.0", Checked: now.UnixMilli(), Disabled: services.UpdatesNotWritable},
			[]string{"Sona can't write", whyNotSelf(services.UpdateStatus{Disabled: services.UpdatesNotWritable})[:40]}, // worded per OS
			[]string{"Install and restart"},
		},
		{
			"error",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Error: services.CodeNetwork},
			[]string{"Couldn't check GitHub for updates"},
			[]string{"View release"},
		},
		{
			"rate limited",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Error: services.CodeRateLimited, RetryAt: now.Add(20 * time.Minute).UnixMilli()},
			[]string{"Couldn't check GitHub for updates", "GitHub's limit for this network was reached; Sona will check again after " + i18n.FormatClock(now.Add(20*time.Minute))},
			[]string{"View release", "Something went wrong"},
		},
		{"never", services.UpdateStatus{Current: "1.0.0", Checkable: true}, []string{"Sona 1.0.0 · not checked yet"}, nil},
		{
			"up to date",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.0.0", Checked: now.Add(-5 * time.Minute).UnixMilli()},
			[]string{"Sona 1.0.0 is up to date", "Checked 5 min. ago."},
			[]string{"View release"},
		},
		{
			"no release",
			services.UpdateStatus{Current: "1.0.0", Checkable: true, Checked: now.UnixMilli()},
			[]string{"Sona 1.0.0 · no release published yet", "Checked just now."},
			nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGeneralRig(t, linuxCaps(), nil)
			g.s.clock = func() time.Time { return now }
			store.Set(g.h.Env.Queries, store.KeyUpdates, tc.st)
			g.until("verdict", g.tt.Shows(tc.want...))
			for _, n := range tc.not {
				if g.tt.HasText(n) {
					t.Errorf("shows %q", n)
				}
			}
		})
	}
}

// g0 is t unchanged (a named start for the verdict table).
func g0(t time.Time) time.Time { return t }

func TestCheckNowRunsTheCheckAndReplacesTheStatus(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.up.status = services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.2.0", Available: true}
	g.until("button", g.tt.Shows("Check now"))
	g.toEnd()
	g.click("Check now")
	g.until("new verdict", g.tt.Shows("Sona 1.2.0 is available"))
	if c, _ := g.up.count(); c != 1 {
		t.Errorf("checks %d", c)
	}
	if got, _ := store.Peek[services.UpdateStatus](g.h.Env.Queries, store.KeyUpdates); got.Latest != "1.2.0" {
		t.Errorf("cache %+v", got)
	}
}

func TestInstallAndRestartInstallsAndAFailureToasts(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	store.Set(g.h.Env.Queries, store.KeyUpdates, services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, SelfUpdate: true})
	g.until("button", g.tt.Shows("Install and restart"))
	g.toEnd()
	g.click("Install and restart")
	g.until("installed", func() bool { g.up.mu.Lock(); defer g.up.mu.Unlock(); return g.up.installs == 1 })

	g.up.mu.Lock()
	g.up.installErr = errors.New("disk full")
	g.up.mu.Unlock()
	g.toEnd()
	g.click("Install and restart")
	g.until("toast", g.tt.Shows("Couldn't install the update"))
}

func TestTestVersionsSwitchSaves(t *testing.T) {
	caps := linuxCaps()
	caps.OS = "darwin"
	g := newGeneralRig(t, caps, nil)
	store.Set(g.h.Env.Queries, store.KeyUpdates, services.UpdateStatus{Current: "1.0.0", Checkable: true, SelfUpdate: true})
	g.until("row", g.tt.Shows("Test versions"))
	g.toggle("updates-prereleases")
	g.until("saved", func() bool { return g.saved().Updates.Prereleases })
}

func TestFailedCheckSaysWhy(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.up.checkErr = errors.New("boom")
	g.until("button", g.tt.Shows("Check now"))
	g.toEnd()
	g.click("Check now")
	g.until("failure", g.tt.Shows("Couldn't check: "))
}

// GitHub's limit for this network says when Sona checks again, in the local
// time format, in place of "Couldn't check" and a generic cause.
func TestRateLimitedCheckSaysWhenItChecksAgain(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	reset := time.Now().Add(20 * time.Minute)
	g.up.checkErr = fmt.Errorf("checking: %w", &update.RateLimitError{Reset: reset})
	g.until("button", g.tt.Shows("Check now"))
	g.toEnd()
	g.click("Check now")
	g.until("failure", g.tt.Shows("Couldn't check: GitHub's limit for this network was reached; Sona will check again after "+i18n.FormatClock(reset)))
}

func TestViewReleaseOpensThePageAndAFailureToasts(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.up.onOpen = func() { _ = g.h.Env.OpenURL("https://github.com/coredev-uk/sona/releases/latest") }
	store.Set(g.h.Env.Queries, store.KeyUpdates, services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true})
	g.until("button", g.tt.Shows("View release"))
	g.toEnd()
	g.click("View release")
	g.until("opened", func() bool { return len(g.h.Opened()) == 1 })

	g.up.mu.Lock()
	g.up.openErr = errors.New("no browser")
	g.up.mu.Unlock()
	g.toEnd()
	g.click("View release")
	g.until("toast", g.tt.Shows("Couldn't open the release"))
}

// "What's new" is there only while an update with notes is on offer and not
// downloading; it asks for the release notes dialog (the updates module draws it).
func TestWhatsNewOpensTheReleaseNotes(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	st := services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true}
	store.Set(g.h.Env.Queries, store.KeyUpdates, st)
	g.until("button", g.tt.Shows("View release"))
	if g.tt.HasText("What's new") {
		t.Fatalf("What's new for a release with no notes: %q", g.tt.Texts())
	}
	st.Notes = "### Fixes\n\n* a fix\n"
	store.Set(g.h.Env.Queries, store.KeyUpdates, st)
	g.until("What's new", g.tt.Shows("What's new"))
	g.toEnd()
	g.click("What's new")
	if !g.h.Env.Surfaces.ReleaseNotesOpen() {
		t.Fatal("What's new did not ask for the release notes")
	}
	st.SelfUpdate, st.Installing, st.Downloaded, st.Total = true, true, 1, 4
	store.Set(g.h.Env.Queries, store.KeyUpdates, st)
	g.until("downloading", g.tt.Shows("Downloading…"))
	if g.tt.HasText("What's new") {
		t.Errorf("What's new while downloading: %q", g.tt.Texts())
	}
}

// A row's title is its control's label, as HTML's <label for>: it names the
// control, and a click on it takes the focus to the control and, for a
// switch, flips it.
func TestClickingARowsTitleGoesToItsControl(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.tt.Until("rows", g.tt.Shows("Track notifications", "Open on"))

	// "Open on" is a select: the click focuses it.
	if err := g.tt.Click("Open on"); err != nil {
		t.Fatal(err)
	}
	g.tt.Drain()
	if f := access.Read(t, g.tt.Tester).Focus; f == nil || f.Label != "Open on" {
		t.Errorf("after clicking the title of Open on the focus is %v, want its control", f)
	}

	// "Track notifications" is a switch, on in the defaults: the click
	// focuses it and turns it off.
	g.reveal("track-notifications") // the Updates rows below it push it off a short window's end
	if err := g.tt.Click("Track notifications"); err != nil {
		t.Fatal(err)
	}
	g.tt.Drain()
	if f := access.Read(t, g.tt.Tester).Focus; f == nil || f.Label != "Track notifications" {
		t.Errorf("after clicking the title of Track notifications the focus is %v, want its switch", f)
	}
	g.until("notifications off", func() bool { return !g.saved().Integrations.Notifications })
}

// A button shows its own words, which stay its name (2.5.3 Label in Name):
// the row's title does not rename it, and a click on the title only focuses
// it.
func TestARowsButtonKeepsItsOwnName(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	// The row scrolls into view by itself, wherever the fonts put it: at the
	// page's end it was above the fold on macOS, where the rows below it take
	// more room, and its text had no area to click. Landing focuses the
	// button; Tab takes the focus on to the next row, so the click on the
	// title has somewhere to bring it back from.
	g.reveal("window-size")
	g.tt.Key(0, ui.KeyTab)
	g.tt.Drain()
	if f := access.Read(t, g.tt.Tester).Focus; f == nil || f.Label == "Reset size" {
		t.Fatalf("after Tab the focus is %v, want a control other than Reset size", f)
	}
	g.tt.Until("the row", g.tt.Shows("Window size", "Reset size"))
	tr := access.Read(t, g.tt.Tester)
	if _, ok := tr.Find(ui.RoleButton, "Reset size"); !ok {
		t.Fatalf("no button named Reset size:\n%s", tr.Dump())
	}
	if _, ok := tr.Find(ui.RoleButton, "Window size"); ok {
		t.Error("the row's title renamed its button")
	}
	if err := g.tt.Click("Window size"); err != nil {
		t.Fatal(err)
	}
	g.tt.Drain()
	if f := access.Read(t, g.tt.Tester).Focus; f == nil || f.Label != "Reset size" {
		t.Errorf("after clicking the title of Window size the focus is %v, want its button", f)
	}
}

// While an update downloads, its progress bar stays inside the text column
// (never wider than 280 and never under a button), and View release waits
// for the download to end.
func TestUpdateDownloadBarFitsBesideItsActions(t *testing.T) {
	installing := services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, SelfUpdate: true, Installing: true, Downloaded: 1, Total: 4}
	for _, width := range []int{1132, 640, 520} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			g := newGeneralRig(t, linuxCaps(), nil)
			g.tt.Resize(float32(width), float32(800))
			store.Set(g.h.Env.Queries, store.KeyUpdates, installing)
			g.until("downloading", g.tt.Shows("Downloading…"))
			g.toEnd()
			g.tt.Drain()
			bar, ok := g.tt.AccessByRole(ui.RoleProgress, "Update download")
			if !ok {
				t.Fatalf("no download bar among %q", g.tt.Texts())
			}
			if bar.Bounds.W > 280 {
				t.Errorf("the bar is %v wide, want at most 280", bar.Bounds.W)
			}
			buttons := 0
			for _, name := range []string{"Downloading…", "Check now"} {
				b, ok := g.tt.AccessByRole(ui.RoleButton, name)
				if !ok {
					t.Errorf("no %q button", name)
					continue
				}
				buttons++
				if bar.Bounds.X < b.Bounds.X+b.Bounds.W && b.Bounds.X < bar.Bounds.X+bar.Bounds.W &&
					bar.Bounds.Y < b.Bounds.Y+b.Bounds.H && b.Bounds.Y < bar.Bounds.Y+bar.Bounds.H {
					t.Errorf("the bar %+v runs under %q %+v", bar.Bounds, name, b.Bounds)
				}
			}
			if g.tt.HasText("View release") {
				t.Error("View release shows while downloading")
			}
		})
	}
}

func TestViewReleaseComesBackWhenTheDownloadEnds(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	st := services.UpdateStatus{Current: "1.0.0", Checkable: true, Latest: "1.1.0", Available: true, SelfUpdate: true}
	store.Set(g.h.Env.Queries, store.KeyUpdates, st)
	g.until("release", g.tt.Shows("View release"))
	st.Installing, st.Downloaded, st.Total = true, 1, 4
	store.Set(g.h.Env.Queries, store.KeyUpdates, st)
	g.until("no release while installing", func() bool { return !g.tt.HasText("View release") && g.tt.HasText("Downloading…") })
	st.Installing, st.InstallError = false, services.CodeUpdateSignature
	store.Set(g.h.Env.Queries, store.KeyUpdates, st)
	g.until("release again", g.tt.Shows("View release"))
}

func TestGreetingRowIsOnByDefaultAndSaves(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.tt.Until("rows", g.tt.Shows("Greeting on For You"))
	if !g.saved().Home.Greeting {
		t.Fatal("the greeting is off by default")
	}
	g.toggle("home-greeting")
	g.until("greeting off", func() bool { return !g.saved().Home.Greeting })
	g.toggle("home-greeting")
	g.until("greeting on", func() bool { return g.saved().Home.Greeting })
}

func TestUseMyNameRowIsOnByDefaultSavesAndNeedsTheGreeting(t *testing.T) {
	g := newGeneralRig(t, linuxCaps(), nil)
	g.tt.Until("rows", g.tt.Shows("Use my name"))
	if !g.saved().Home.UseName {
		t.Fatal("Use my name is off by default")
	}
	g.toggle("home-use-name")
	g.until("name off", func() bool { return !g.saved().Home.UseName })
	if !g.saved().Home.Greeting {
		t.Error("turning the name off turned the greeting off")
	}
	g.toggle("home-use-name")
	g.until("name on", func() bool { return g.saved().Home.UseName })

	// With the greeting off the row has nothing to do: it is dimmed, and
	// keeps its value for when the greeting comes back.
	g.toggle("home-greeting")
	g.until("greeting off", func() bool { return !g.saved().Home.Greeting })
	g.until("the row disabled", func() bool {
		n, ok := access.Read(t, g.tt.Tester).Find(ui.RoleSwitch, "Use my name")
		return ok && n.Has(access.Disabled)
	})
	if !g.saved().Home.UseName {
		t.Error("the greeting off changed Use my name")
	}
	g.toggle("home-greeting")
	g.until("greeting on", func() bool { return g.saved().Home.Greeting })
	g.until("the row enabled", func() bool {
		n, ok := access.Read(t, g.tt.Tester).Find(ui.RoleSwitch, "Use my name")
		return ok && !n.Has(access.Disabled)
	})
}
