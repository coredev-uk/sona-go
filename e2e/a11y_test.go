//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/e2e/atspi"
	"github.com/coredev-uk/sona-go/e2e/automation"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/fixture"
)

// appName is the application name on the accessibility bus: the app ID
// (GLib's program name, cmd/sona/appid_linux.go).
const appName = "dev.coredev.Sona"

// TestApplicationID: the window is the application's by its id wherever a
// desktop reads it from: the Wayland app_id the compositor matches the
// desktop file by (dev.coredev.Sona.desktop), and the name AT-SPI gives the
// application, which Orca's per-app scripts and settings key on. MyGo names
// a program after its executable (sona, here sona-e2e) unless the app named
// it first: the app sets its id before mygo.App.Run (cmd/sona/appid_linux.go).
func TestApplicationID(t *testing.T) {
	if os.Getenv("SWAYSOCK") == "" {
		t.Skip("no sway session: run through `headless -- go test -tags e2e ./e2e/...`")
	}
	a := startApp(t)
	if _, err := a.client.Wait(startTimeout, "the Albums page", func(tr *automation.Tree) bool { return tr.HasText("24 albums") }); err != nil {
		t.Fatal(err)
	}
	// sway's tree has each window with its app_id and the pid of its client.
	out, err := exec.Command("swaymsg", "-t", "get_tree").Output()
	if err != nil {
		t.Fatalf("swaymsg: %v", err)
	}
	type node struct {
		PID           int    `json:"pid"`
		AppID         string `json:"app_id"`
		Nodes         []node `json:"nodes"`
		FloatingNodes []node `json:"floating_nodes"`
	}
	var root node
	if err := json.Unmarshal(out, &root); err != nil {
		t.Fatal(err)
	}
	var ids []string
	var walk func(n node)
	walk = func(n node) {
		if n.PID == a.cmd.Process.Pid {
			ids = append(ids, n.AppID)
		}
		for _, c := range append(n.Nodes, n.FloatingNodes...) {
			walk(c)
		}
	}
	walk(root)
	if len(ids) != 1 || ids[0] != appName {
		t.Errorf("the app's windows have app_id %q, want one of %q", ids, appName)
	}
	bus, err := atspi.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bus.Close() }()
	if _, err := bus.App(appName, 1, 15*time.Second); err != nil {
		t.Error(err)
	}
}

// TestAccessibility reads the shell's landmarks the way a screen reader
// does, from the AT-SPI bus: the application and its window, the sidebar's
// link, the history buttons, the page's region and controls, an album's play
// button, and the player bar's transport controls and sliders, each by AT-SPI
// role and name.
func TestAccessibility(t *testing.T) {
	a := startApp(t)
	first := fixture.Albums()[len(fixture.Albums())-1]
	if _, err := a.client.Wait(startTimeout, "the Albums page", func(tr *automation.Tree) bool { return tr.HasText("24 albums") }); err != nil {
		t.Fatal(err)
	}
	bus, err := atspi.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bus.Close() }()
	app := readApp(t, bus, func(app *atspi.Node) bool {
		return app.Find("group", "Main") != nil && app.Find("region", "Player") != nil
	})
	for _, want := range []struct{ role, name string }{
		{"window", "Sona"},
		{"group", "Main"},                    // the sidebar
		{"link", "Albums"},                   // its page link
		{"button", "Back"},                   // history
		{"button", "Forward"},                //
		{"group", "Albums"},                  // the page
		{"label", "24 albums"},               //
		{"group", "Album type"},              // the filter
		{"toggle button", "All"},             //
		{"combo box", "Sort"},                //
		{"table", "Albums in your library"},  // the grid
		{"link", first.Name},                 // its opener (the tiles have no play control)
		{"button", "More for " + first.Name}, // and its more button
		{"button", "Account"},                // the top bar's avatar
		{"region", "Player"},                 // the player bar
		{"button", "Previous"},               //
		{"button", "Play"},                   //
		{"button", "Next"},                   //
		{"toggle button", "Shuffle off"},
		{"slider", "Seek"},
		{"slider", "Volume"},
	} {
		if app.Find(want.role, want.name) == nil {
			t.Errorf("no %s named %q on the accessibility bus", want.role, want.name)
		}
	}
	// A menu button is a button with a popup: GTK 4 has no role of its own for
	// it ("push button menu" was ATK's).
	for _, name := range []string{"More for " + first.Name, "Account"} {
		if n := app.Find("button", name); n != nil && !n.Has("has-popup") {
			t.Errorf("the menu button %q does not have the has-popup state: %v", name, n.States)
		}
	}
	if t.Failed() {
		t.Logf("accessibility tree:\n%s", app.Dump())
	}
}

// TestAccessibilityPages walks the sidebar and reads each library page and
// Settings the way a screen reader does: the sidebar link that opens it, the
// page's heading (found outside the sidebar, whose own headings repeat the
// names of its sections) and the shell's landmarks, which every page leaves in
// place. The pages that need an account (For you, Discover, Radio, Concerts,
// Search) have their trees checked by the UI tests
// (internal/ui/features/*/a11y_test.go): their network answers are not in the
// fixture profile.
func TestAccessibilityPages(t *testing.T) {
	a := startApp(t)
	c := a.client
	if _, err := c.Wait(startTimeout, "the Albums page", func(tr *automation.Tree) bool { return tr.HasText("24 albums") }); err != nil {
		t.Fatal(err)
	}
	bus, err := atspi.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bus.Close() }()

	for _, page := range []struct {
		link, heading string
		also          []struct{ role, name string }
	}{
		{link: "Recently Added", heading: "Recently Added"},
		{link: "Artists", heading: "Artists"},
		{link: "Albums", heading: "Albums", also: []struct{ role, name string }{{"table", "Albums in your library"}}},
		{link: "Songs", heading: "Songs"},
		{link: "Music Videos", heading: "Music Videos"},
		{link: "Favourite Songs", heading: "Favourite Songs"},
		{link: "History", heading: "History"},
		{link: "Playlists", heading: "Playlists"},
		{link: "Settings", heading: "Settings"},
	} {
		t.Run(page.link, func(t *testing.T) {
			if err := c.PressRole(startTimeout, "link", page.link); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Wait(startTimeout, "the "+page.link+" page", func(tr *automation.Tree) bool {
				return pageHeading(tr, page.heading)
			}); err != nil {
				t.Fatal(err)
			}
			app := readApp(t, bus, func(app *atspi.Node) bool { return atspiPageHas(app, "heading", page.heading) })
			want := append([]struct{ role, name string }{{"link", page.link}}, page.also...) // the sidebar's link
			if !atspiPageHas(app, "heading", page.heading) {
				t.Errorf("no heading %q in the page, outside the sidebar", page.heading)
			}
			for _, w := range want {
				if app.Find(w.role, w.name) == nil {
					t.Errorf("no %s named %q on the accessibility bus", w.role, w.name)
				}
			}
			// Every page leaves the shell's landmarks where they were.
			for _, w := range []struct{ role, name string }{{"group", "Main"}, {"region", "Player"}, {"button", "Back"}} {
				if app.Find(w.role, w.name) == nil {
					t.Errorf("no %s named %q once on %s", w.role, w.name, page.link)
				}
			}
			if t.Failed() {
				t.Logf("accessibility tree:\n%s", app.Dump())
			}
		})
	}
}

// pageHeading reports whether the tree has a heading named name that is not
// inside the sidebar (the group "Main"): the page's own title.
func pageHeading(tr *automation.Tree, name string) bool {
	byID := map[string]automation.Node{}
	for _, n := range tr.Nodes {
		byID[n.ID] = n
	}
	for _, n := range tr.Nodes {
		if n.Role != "heading" || n.Label != name {
			continue
		}
		inSidebar := false
		for p, ok := byID[n.Parent]; ok; p, ok = byID[p.Parent] {
			if p.Label == "Main" {
				inSidebar = true
			}
		}
		if !inSidebar {
			return true
		}
	}
	return false
}

// readApp reads the application's tree from the AT-SPI bus until settled
// holds of it and returns the last tree read, so that the test's own checks
// say what is missing. The bus can lag the automation tree: GTK passes an
// element on to assistive technology once MyGo has described it, so a read as
// soon as the automation tree shows a window or a page can come first.
func readApp(t *testing.T, bus *atspi.Bus, settled func(*atspi.Node) bool) *atspi.Node {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		app, err := bus.App(appName, 14, 15*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if settled(app) || time.Now().After(deadline) {
			return app
		}
	}
}

// atspiPageHas reports whether a node of role and name is on the bus outside
// the sidebar (the group "Main").
func atspiPageHas(n *atspi.Node, role, name string) bool {
	if n.Name == "Main" {
		return false
	}
	if n.Role == role && n.Name == name {
		return true
	}
	for _, ch := range n.Children {
		if atspiPageHas(ch, role, name) {
			return true
		}
	}
	return false
}
