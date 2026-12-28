package app

import (
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/features/newreleases"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

// hangGuard is how long a test waits for what it knows will happen (a
// goroutine's post, an event) before it gives up. It only stops a hang from
// running to the test binary's own timeout: nothing waits for it to pass, and
// a shared runner under -race can be slow.
const hangGuard = 30 * time.Second

// startedPlaying is true once the engine's start-up events for a song that
// was queued (the item loading, then playing) have reached the mirror: the
// state and, behind it, the queue. A test that seeds the mirror itself waits
// for it first, so a late event does not overwrite what it seeded.
func startedPlaying(a *App) func() bool {
	return func() bool {
		return a.env.Play.State().State == store.StatePlaying && a.env.Play.Queue().Index >= 0
	}
}

// pageModule is a module with one page per path, a nav item each, and a
// page body naming the page.
func pageModule(id string, pages ...pageDef) module.Factory {
	return func(*module.Env) module.Module {
		m := module.Module{ID: id}
		for _, p := range pages {
			m.Routes = append(m.Routes, module.Route{
				Pattern: p.path,
				Title:   func(*ui.Route) string { return p.title },
				Build: func(_ *ui.Route) {
					ui.Text("page of " + p.title)
				},
			})
			m.Nav = append(m.Nav, module.NavItem{
				Section: p.section, Label: func() string { return p.title }, Icon: "music", To: p.path, Order: p.order,
			})
		}
		return m
	}
}

type pageDef struct {
	path, title string
	section     module.NavSection
	order       int
}

func newShell(t *testing.T, o Options, f ...module.Factory) (*App, *uitest.Session) {
	t.Helper()
	return newShellPaints(t, o, new(int), f...)
}

// newShellPaints is newShell counting first-paint reports in paints.
func newShellPaints(t *testing.T, o Options, paints *int, f ...module.Factory) (*App, *uitest.Session) {
	t.Helper()
	h := uitest.New(t, uitest.Bare()) // the light theme, restored afterwards
	o.Now = h.Clock.Now
	if o.Poster == nil {
		o.Poster = h.Main.Post // the answers of goroutines are run by the tester's frames, as the window's thread runs them
	}
	a := newApp(o, f)
	a.firstPaint = func() { *paints++ }
	t.Cleanup(func() { a.env.Art.Close(); a.env.Art.Wait() })
	a.connect()
	return a, h.Tester(t, a.view, 1132, 800)
}

func TestShellShowsTheRegisteredNavEntriesAndNothingElse(t *testing.T) {
	_, tt := newShell(t, Options{}, pageModule("a",
		pageDef{"/songs", "Songs", module.NavLibrary, 30},
		pageDef{"/albums", "Albums", module.NavLibrary, 20},
		pageDef{"/settings", "Settings", module.NavFooter, 1},
	))
	tt.Frame()
	want := []string{"Albums", "Songs", "Settings", "Library", "Sona"}
	for _, w := range want {
		if !tt.HasText(w) {
			t.Errorf("shell does not show %q; texts %q", w, tt.Texts())
		}
	}
	// What no module registered is not there: no Home, Search, Playlists…
	chrome := []string{"Main", "Back", "Forward", "page of Albums", "Notifications"} // the sidebar's name, the history buttons, the page, the toasts' region
	for _, text := range tt.Texts() {
		if !slices.Contains(want, text) && !slices.Contains(chrome, text) {
			t.Errorf("shell shows %q, which no module registered", text)
		}
	}
	// Albums, the first library link, is the page it opens on.
	if !tt.HasText("page of Albums") {
		t.Errorf("start page is not Albums: %q", tt.Texts())
	}
}

func TestNavClickAndChordsNavigate(t *testing.T) {
	a, tt := newShell(t, Options{}, pageModule("a",
		pageDef{"/home", "Home", module.NavPrimary, 1},
		pageDef{"/search", "Search", module.NavPrimary, 2},
		pageDef{"/albums", "Albums", module.NavLibrary, 20},
		pageDef{"/songs", "Songs", module.NavLibrary, 30},
	))
	tt.Frame()
	if got := a.router.Path(); got != "/home" {
		t.Fatalf("starts at %q, want the first nav item", got)
	}
	if err := tt.Click("Songs"); err != nil {
		t.Fatal(err)
	}
	if got := a.router.Path(); got != "/songs" {
		t.Errorf("click: at %q, want /songs", got)
	}
	// Ctrl+N is the Nth primary link, Alt+N the Nth library link.
	tt.Key(ui.Cmd, ui.Key2)
	if got := a.router.Path(); got != "/search" {
		t.Errorf("Ctrl+2: at %q, want /search", got)
	}
	tt.Key(ui.Alt, ui.Key1)
	if got := a.router.Path(); got != "/albums" {
		t.Errorf("Alt+1: at %q, want /albums", got)
	}
	tt.Key(ui.Cmd, ui.Key9) // no ninth link: nothing happens
	if got := a.router.Path(); got != "/albums" {
		t.Errorf("Ctrl+9: at %q", got)
	}
	if !tt.HasText("page of Albums") {
		t.Errorf("page not shown: %q", tt.Texts())
	}
}

func TestFirstPaintRunsOnce(t *testing.T) {
	n := 0
	_, tt := newShellPaints(t, Options{}, &n, pageModule("a", pageDef{"/albums", "Albums", module.NavLibrary, 1}))
	if n != 1 {
		t.Fatalf("first paint reported %d times by the first frame, want once", n)
	}
	tt.Frame()
	tt.Frame()
	_ = tt.Click("Albums")
	tt.Frame()
	if n != 1 {
		t.Errorf("first paint reported %d times, want once", n)
	}
}

func TestStartPathFollowsTheSettingsWhenRegistered(t *testing.T) {
	s, err := config.OpenStore(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	pages := pageModule("a", pageDef{"/library/albums", "Albums", module.NavLibrary, 1}, pageDef{"/library/songs", "Songs", module.NavLibrary, 2})
	for _, tc := range []struct{ start, want string }{
		{"/library/songs", "/library/songs"}, // registered
		{"/", "/library/albums"},             // Home is not ported: the first link
		{"/charts", "/library/albums"},
	} {
		if _, err := s.Update(func(st *config.Settings) { st.Desktop.StartPage = tc.start }); err != nil {
			t.Fatal(err)
		}
		a := newApp(Options{Settings: s}, []module.Factory{pages})
		if a.start != tc.want {
			t.Errorf("start page %q opens %q, want %q", tc.start, a.start, tc.want)
		}
		a.env.Art.Close()
	}
}

func TestSidebarToggleAndCustomChord(t *testing.T) {
	s, err := config.OpenStore(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The user's binding replaces the default chord of a shortcut.
	if _, err := s.Update(func(st *config.Settings) { st.Shortcuts = config.Shortcuts{"nav.songs": "Ctrl+K"} }); err != nil {
		t.Fatal(err)
	}
	a, tt := newShell(t, Options{Settings: s}, pageModule("a",
		pageDef{"/albums", "Albums", module.NavPrimary, 1},
		pageDef{"/songs", "Songs", module.NavPrimary, 2},
	))
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key2)
	if a.router.Path() != "/albums" {
		t.Errorf("the replaced default chord still navigates: %q", a.router.Path())
	}
	tt.Key(ui.Ctrl, ui.KeyK) // saved as written
	if a.router.Path() != "/songs" {
		t.Errorf("the user's chord does not navigate: %q", a.router.Path())
	}
	tt.Key(ui.Cmd, ui.KeyB)
	if tt.HasText("Sona") {
		t.Error("Ctrl+B left the sidebar shown")
	}
	tt.Key(ui.Cmd, ui.KeyB)
	if !tt.HasText("Sona") {
		t.Error("Ctrl+B again did not bring the sidebar back")
	}
}

// A rebinding saved while the app runs applies at once, and Env.Shortcuts
// lists every registered shortcut with the keys it answers to now.
func TestRebindingAppliesLiveAndEnvListsEffectiveKeys(t *testing.T) {
	s, err := config.OpenStore(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	a, tt := newShell(t, Options{Settings: s}, pageModule("a",
		pageDef{"/albums", "Albums", module.NavPrimary, 1},
		pageDef{"/songs", "Songs", module.NavPrimary, 2},
	))
	tt.Frame()
	keysOfID := func(id string) ([]string, bool) {
		for _, b := range a.env.Shortcuts() {
			if b.ID == id {
				return b.Keys, true
			}
		}
		return nil, false
	}
	if k, ok := keysOfID("nav.songs"); !ok || !slices.Equal(k, []string{defaultChord("Ctrl+2")}) {
		t.Fatalf("default keys of nav.songs = %v, %v", k, ok)
	}
	if _, ok := keysOfID("shell.sidebar"); !ok {
		t.Error("the shell's own shortcut is not listed")
	}
	next := s.Get()
	next.Shortcuts = config.Shortcuts{"nav.songs": "Ctrl+K", "shell.sidebar": "none"}
	a.env.Bus.Emit(services.EventSettingsChanged, next)
	tt.Drain() // the event reaches the main thread through the Poster
	if k, _ := keysOfID("nav.songs"); !slices.Equal(k, []string{"Ctrl+K"}) {
		t.Errorf("rebound keys = %v", k)
	}
	if k, _ := keysOfID("shell.sidebar"); k != nil {
		t.Errorf(`"none" keys = %v`, k)
	}
	tt.Key(ui.Cmd, ui.Key2)
	if a.router.Path() == "/songs" {
		t.Error("the replaced default chord still navigates")
	}
	tt.Key(ui.Ctrl, ui.KeyK)
	if a.router.Path() != "/songs" {
		t.Errorf("the new chord does not navigate: %q", a.router.Path())
	}
	tt.Key(ui.Cmd, ui.KeyB)
	if !tt.HasText("Sona") {
		t.Error("an unbound Ctrl+B hid the sidebar")
	}
	// Back to defaults.
	next.Shortcuts = config.Shortcuts{}
	a.env.Bus.Emit(services.EventSettingsChanged, next)
	tt.Drain()
	tt.Key(ui.Cmd, ui.KeyB)
	if tt.HasText("Sona") {
		t.Error("the default Ctrl+B did not come back")
	}
}

func TestSlotsBuildWhenModulesHaveThem(t *testing.T) {
	open := ui.NewSignal(false)
	f := func(*module.Env) module.Module {
		return module.Module{
			ID: "slots",
			Slots: module.Slots{
				Bottom: func() { ui.Text("bottom bar") },
				Aside:  func() { ui.Text("aside") },
				TopBarNotices: func(acts []module.Activity) {
					if len(acts) == 1 && acts[0].Status().Shown {
						ui.Text("bell")
					}
				},
				Activity:     &module.Activity{Status: func() module.ActivityStatus { return module.ActivityStatus{Shown: true} }},
				TopBarSearch: func() { ui.Text("search field") },
				Overlay:      &module.Overlay{Open: open.Get, Build: func() { ui.Text("overlay") }},
			},
			Routes: []module.Route{{Pattern: "/p", Build: func(_ *ui.Route) { ui.Text("page") }}},
			Nav:    []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "P" }, To: "/p"}},
		}
	}
	_, tt := newShell(t, Options{}, f)
	tt.Frame()
	for _, w := range []string{"bottom bar", "aside", "bell", "search field", "page"} {
		if !tt.HasText(w) {
			t.Errorf("%q not shown: %q", w, tt.Texts())
		}
	}
	if tt.HasText("overlay") {
		t.Error("a closed overlay shows")
	}
	open.Set(true)
	tt.Frame()
	if !tt.HasText("overlay") {
		t.Error("an open overlay does not show")
	}
}

func TestParseChord(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want chord
		ok   bool
	}{
		{"Space", chord{0, ui.KeySpace}, true},
		{"Ctrl+K", chord{ui.Ctrl, ui.KeyK}, true},
		{"Shift+ArrowRight", chord{ui.Shift, ui.KeyRight}, true},
		{"Alt+1", chord{ui.Alt, ui.Key1}, true},
		{"[", chord{0, ui.KeyBracketLeft}, true},
		{"Ctrl+Shift+L", chord{ui.Ctrl | ui.Shift, ui.KeyL}, true},
		{"?", chord{ui.Shift, ui.KeySlash}, true},
		{"Ctrl+Ctrl+K", chord{}, false},
		{"Hyper+K", chord{}, false},
		{"", chord{}, false},
	} {
		got, ok := parseChord(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseChord(%q) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := parseBinding("none"); !ok {
		t.Error(`"none" is a binding (no keys)`)
	}
	if c, ok := parseBinding("Ctrl+K Alt+K"); !ok || len(c) != 2 {
		t.Errorf("two chords: %v %v", c, ok)
	}
	if _, ok := parseBinding("Ctrl+K nonsense"); ok {
		t.Error("a binding with a bad chord parsed")
	}
}

func TestNavActive(t *testing.T) {
	item := module.NavItem{To: "/library"}
	for _, tc := range []struct {
		path  string
		exact bool
		want  bool
	}{
		{"/library", false, true},
		{"/library/albums", false, true},
		{"/library/albums", true, false},
		{"/libraryx", false, false},
		{"/other", false, false},
	} {
		item.Exact = tc.exact
		if got := navActive(tc.path, item); got != tc.want {
			t.Errorf("navActive(%q, exact=%v) = %v", tc.path, tc.exact, got)
		}
	}
}

func discardLog() *slog.Logger { return slog.New(slog.DiscardHandler) }

// A text field keeps the keys it types: a plain-letter shortcut does not
// fire from it, and does elsewhere; a Ctrl chord still reaches a global
// shortcut.
func TestShortcutsLeaveTextFieldsTheirKeys(t *testing.T) {
	var plain, chorded int
	text := ui.NewSignal("")
	f := func(*module.Env) module.Module {
		return module.Module{
			ID: "keys",
			Shortcuts: []module.Shortcut{
				{ID: "keys.plain", Keys: []string{"S"}, Run: func() { plain++ }},
				{ID: "keys.chord", Keys: []string{"Ctrl+J"}, Scope: "global", Run: func() { chorded++ }},
			},
			Routes: []module.Route{{Pattern: "/p", Build: func(_ *ui.Route) {
				ui.TextInput(text).Key("field").Label("Field")
				ui.Button("Elsewhere")
			}}},
			Nav: []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "P" }, To: "/p"}},
		}
	}
	_, tt := newShell(t, Options{}, f)
	tt.Frame()
	tt.Key(0, ui.KeyS)
	if plain != 1 {
		t.Fatalf("S outside a text field ran the shortcut %d times", plain)
	}
	if err := tt.Click("Field"); err != nil {
		t.Fatal(err)
	}
	tt.KeyPress(0, ui.KeyS)
	tt.Type("s")
	tt.KeyRelease(0, ui.KeyS)
	if plain != 1 || text.Peek() != "s" {
		t.Errorf("typing S in a text field: shortcut ran %d times, text %q", plain, text.Peek())
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	if chorded != 1 {
		t.Errorf("Ctrl+J from a text field ran the global shortcut %d times", chorded)
	}
}

func TestNewAppRegistersTheInterfaceFont(t *testing.T) {
	a := newApp(Options{}, nil)
	t.Cleanup(func() { a.env.Art.Close(); a.env.Art.Wait() })
	for _, f := range ui.FontFamilies() {
		if f.Name == theme.FontFamily && f.Registered {
			return
		}
	}
	t.Errorf("%q is not a registered font family", theme.FontFamily)
}

// A closed layer takes no pointer press: a click on the page reaches it
// (an empty full-window wrapper over the page took every one).
func TestAClosedLayerDoesNotCoverThePage(t *testing.T) {
	open := ui.NewSignal(false)
	clicks := 0
	f := func(*module.Env) module.Module {
		return module.Module{
			ID:    "layered",
			Slots: module.Slots{Layer: func() { ui.Text("layer") }, LayerOpen: open.Get},
			Routes: []module.Route{{Pattern: "/p", Build: func(_ *ui.Route) {
				ui.Button("Press me").OnClick(func() {
					clicks++
				})
			}}},
			Nav: []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "P" }, To: "/p"}},
		}
	}
	_, tt := newShell(t, Options{}, f)
	tt.Frame()
	if err := tt.Click("Press me"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("clicks = %d with the layer closed, want 1", clicks)
	}
	open.Set(true)
	tt.Frame()
	if !tt.HasText("layer") {
		t.Error("the open layer is not built")
	}
}

// A first start opens the window on the first-run setup's route; every other
// unmatched path still lands on the start page.
func TestFirstRunOpensTheSetupRoute(t *testing.T) {
	var opened int
	f := func(*module.Env) module.Module {
		return module.Module{
			ID: "setup",
			Routes: []module.Route{
				{Pattern: services.OnboardingRoute, Build: func(_ *ui.Route) { opened++ }},
				{Pattern: "/p", Build: func(_ *ui.Route) { ui.Text("page") }},
			},
			Nav: []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "P" }, To: "/p"}},
		}
	}
	a, tt := newShell(t, Options{FirstRun: true}, f)
	tt.Frame()
	if opened == 0 || a.start != "/p" {
		t.Fatalf("setup route built %d times, start page %q", opened, a.start)
	}
	if got := a.router.Path(); got != services.OnboardingRoute {
		t.Fatalf("path %q, want the setup route (the module redirects)", got)
	}
}

// Every feature's copy of the settings follows Go: a setting Go changes
// behind the cache (a scrobbler connected, private listening from the tray)
// reaches the cache on settings:changed, so the next save, which writes the
// whole settings, does not put the old value back.
func TestSettingsChangedKeepsTheSharedSettingsCurrent(t *testing.T) {
	h := uitest.New(t)
	// The save applies Reduce effects to the process's theme: put it back.
	t.Cleanup(func() { theme.SetReduceEffects(false) })
	// A page with a button that saves a setting: UpdateSettings runs in a
	// handler of the window, as a feature's does.
	save := func(env *module.Env) module.Module {
		return module.Module{
			ID: "save",
			Routes: []module.Route{{Pattern: "/", Build: func(_ *ui.Route) {
				ui.Button("Save Reduce effects").OnClick(func() {
					kit.UpdateSettings(env.Queries, h.Core, func(s *config.Settings) { s.ReduceEffects = true })
				})
			}}},
			Nav: []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "Home" }, To: "/"}},
		}
	}
	a := newApp(Options{Core: h.Core, Settings: h.Settings, Bus: h.Bus, Poster: h.Main.Post, Now: h.Clock.Now}, []module.Factory{save})
	t.Cleanup(func() { a.env.Art.Close(); a.env.Art.Wait() })
	a.connect()
	tt := h.Tester(t, a.view, 1132, 800)
	tt.Frame()
	// The fetch Use starts lands first: its post, arriving after the Set below,
	// would put Go's settings back over the cache.
	for deadline := time.Now().Add(hangGuard); !store.UseSettings(a.env.Queries, h.Core).HasData; h.Main.Wait(5 * time.Millisecond) {
		h.Main.Drain()
		if time.Now().After(deadline) {
			t.Fatal("the settings never reached the cache")
		}
	}
	store.Set(a.env.Queries, store.KeySettings, h.Settings.Get()) // the cache holds the settings as they were

	if _, err := h.Settings.Update(func(s *config.Settings) {
		s.Scrobbling.LastFM = config.ScrobbleAccount{Enabled: true, Username: "listener"}
	}); err != nil {
		t.Fatal(err)
	}
	h.Bus.Emit(services.EventSettingsChanged, h.Settings.Get())
	h.Main.Drain()
	if got, _ := store.Peek[config.Settings](a.env.Queries, store.KeySettings); got.Scrobbling.LastFM.Username != "listener" {
		t.Fatalf("the cached settings did not follow: %+v", got.Scrobbling)
	}

	tt.Advance(time.Second)
	if err := tt.Click("Save Reduce effects"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	deadline := time.Now().Add(hangGuard)
	for !h.Settings.Get().ReduceEffects && time.Now().Before(deadline) {
		h.Main.Drain()
		h.Main.Wait(5 * time.Millisecond) // the save posts when it is done
	}
	got := h.Settings.Get()
	if !got.ReduceEffects {
		t.Fatal("the save never landed")
	}
	if got.Scrobbling.LastFM.Username != "listener" || !got.Scrobbling.LastFM.Enabled {
		t.Fatalf("the save put the old scrobbler back: %+v", got.Scrobbling)
	}
}

// The artist tracker's list has no sidebar link and no Go menu entry, with
// the tracker on or off: it is For You's shelf. Its page stays registered, so
// a notification, a saved route or the shelf's "See all" still opens it, and
// the module hands the shelf to For You through the Env.
func TestNewReleasesHasNoSidebarLinkButItsPageStillOpens(t *testing.T) {
	h := uitest.New(t)
	a := newApp(Options{Core: h.Core, Settings: h.Settings, Bus: h.Bus, Poster: h.Main.Post, Now: h.Clock.Now}, []module.Factory{newreleases.New})
	t.Cleanup(func() { a.env.Art.Close(); a.env.Art.Wait() })
	a.connect()
	if a.env.NewReleasesShelf == nil {
		t.Error("the module did not hand For You its shelf")
	}
	tt := h.Tester(t, a.view, 1132, 800)
	inSidebar := func() bool {
		tt.Frame()
		tr := access.Read(t, tt.Tester)
		for _, name := range []string{"New releases", "New from Artists You Love"} {
			if _, ok := tr.Find(ui.RoleLink, name); ok {
				return true
			}
		}
		return false
	}
	inMenu := func() bool {
		in := a.menuInput()
		in.commands = a.keys.bindings()
		_, ok := findEntry(buildMenuBar(in), "nav.new-releases")
		return ok
	}
	for _, on := range []bool{false, true} {
		if _, err := h.Settings.Update(func(s *config.Settings) { s.ArtistTracker.Enabled = on }); err != nil {
			t.Fatal(err)
		}
		h.Bus.Emit(services.EventSettingsChanged, h.Settings.Get())
		h.Main.Drain()
		if inSidebar() {
			t.Errorf("the sidebar has a link with the tracker on = %t", on)
		}
		if inMenu() {
			t.Errorf("the Go menu lists the page with the tracker on = %t", on)
		}
	}
	if !a.hasRoute("/new-releases") {
		t.Fatal("the page's route is not registered")
	}
	a.router.Push("/new-releases")
	tt.Until("the page", tt.Shows("New from Artists You Love"))
}

// defaultChord is how a default written Ctrl+X is bound here: Meta+X where the
// command key is Super (macOS), as written elsewhere.
func defaultChord(chord string) string {
	if ui.Cmd == ui.Super {
		return macChord(chord)
	}
	return chord
}

// Before the main window exists, a post from another goroutine (an artwork
// worker's) waits for the window instead of running there: run there, it
// raced the main thread over the loader's maps, which crashed Sona on
// Windows when the window took long to appear (a concurrent map write in
// ArtLoader.finish). openWindow hands the held posts to the window, in order.
func TestPostBeforeTheWindowWaitsForItInsteadOfRunningOnTheCaller(t *testing.T) {
	h := uitest.New(t)
	// As New makes it, short of opening the window.
	a := newApp(Options{Core: h.Core, Settings: h.Settings, Bus: h.Bus, Now: h.Clock.Now, windowed: true}, nil)
	t.Cleanup(func() { a.env.Art.Close(); a.env.Art.Wait() })
	var ran []int
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.post(func() { ran = append(ran, 1) })
		a.post(func() { ran = append(ran, 2) })
	}()
	<-done
	if len(ran) != 0 {
		t.Fatalf("a post before the window ran on the worker: %v", ran)
	}
	a.mu.Lock()
	held := len(a.early)
	a.mu.Unlock()
	if held != 2 {
		t.Fatalf("%d posts held for the window, want 2", held)
	}
}
