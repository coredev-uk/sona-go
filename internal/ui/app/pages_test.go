package app

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// A page's content exists only while it is the page shown: the router keeps
// no page it left (Router.MaxKeepAlive), so their queries do not stay read.
// Leaving A for B releases A's query; Back to A, after it stayed unread long
// enough to count as a mount, fetches the stale data again.
func TestAPageLeftBehindReleasesItsQueriesAndRefetchesOnBack(t *testing.T) {
	var fetches atomic.Int32
	f := func(env *module.Env) module.Module {
		return module.Module{
			ID: "queries",
			Routes: []module.Route{
				{Pattern: "/a", Build: func(_ *ui.Route) {
					q := store.Query(env.Queries, store.Key{"test", "a"}, func(_ context.Context) (int, error) {
						return int(fetches.Add(1)), nil
					})
					ui.Text(func() string { return "A reads " + strconv.Itoa(q.Get().Data) })
				}},
				{Pattern: "/b", Build: func(_ *ui.Route) { ui.Text("page B") }},
			},
			Nav: []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "A" }, To: "/a", Order: 1}},
		}
	}
	a, tt := newShell(t, Options{}, f)
	tt.Frame()
	tt.Until("A's first fetch", func() bool { return fetches.Load() >= 1 })
	if got := fetches.Load(); got != 1 {
		t.Fatalf("A fetched %d times on its first visit, want 1", got)
	}
	a.router.Push("/b")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("page B") || tt.HasText("A reads") {
		t.Fatalf("after leaving A: %q", tt.Texts())
	}
	// Unread for longer than the store's mount gap: Back is a mount.
	time.Sleep(1200 * time.Millisecond)
	a.router.Back()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("A reads") {
		t.Fatalf("Back did not show A again: %q", tt.Texts())
	}
	tt.Until("the stale data fetched again on Back", func() bool { return fetches.Load() == 2 })
}

// scrollPage is a page with a button that keeps the focus across the shell's
// remake and a tall column in a scroll container whose place its state keeps,
// as a feature's page does.
type scrollPage struct{ pos *ui.ScrollState }

func (p *scrollPage) module(*module.Env) module.Module {
	return module.Module{
		ID: "scroll",
		Routes: []module.Route{{Pattern: "/p", Build: func(_ *ui.Route) {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				keepfocus.Mark(kit.Button("Pick", kit.ButtonOpts{}), "test.pick")
				ui.ScrollView().TrackScroll(p.pos).Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Height(3000)).Children(func() { ui.Text("tall page") })
				})
			})
		}}},
		Nav: []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "P" }, To: "/p", Order: 1}},
	}
}

// A change of theme makes the window's content again: the control that had the
// keyboard focus (named with keepfocus.Mark) has it again and the page keeps
// its scroll place.
func TestChangingTheThemeKeepsTheFocusAndThePageScroll(t *testing.T) {
	t.Cleanup(func() { theme.SetReduceEffects(false) })
	p := &scrollPage{pos: ui.NewScrollState()}
	_, tt := newShell(t, Options{}, p.module)
	tt.Frame()
	if err := tt.Focus("Pick"); err != nil {
		t.Fatal(err)
	}
	p.pos.ScrollTo(0, 600)
	tt.Frame()
	want := p.pos.Y()
	if want <= 0 {
		t.Fatalf("the page did not scroll: Y = %v", want)
	}
	theme.SetReduceEffects(true) // the look changes: everything is made again
	for range 4 {
		tt.Frame()
	}
	if !tt.Focused("Pick") {
		t.Errorf("the focus did not come back to the control after the remake")
	}
	if got := p.pos.Y(); got != want {
		t.Errorf("the page scroll was %v, now %v", want, got)
	}
}

// twoButtonPages is /a with two marked buttons and /b with one, as pages
// whose controls keep the focus (keepfocus.Mark).
func twoButtonPages(*module.Env) module.Module {
	return module.Module{
		ID: "pages",
		Routes: []module.Route{
			{Pattern: "/a", Build: func(_ *ui.Route) {
				ui.Column().Children(func() {
					keepfocus.Mark(kit.Button("First on A", kit.ButtonOpts{}), "test.a.first")
					keepfocus.Mark(kit.Button("Second on A", kit.ButtonOpts{}), "test.a.second")
				})
			}},
			{Pattern: "/b", Build: func(_ *ui.Route) {
				keepfocus.Mark(kit.Button("On B", kit.ButtonOpts{}), "test.b")
			}},
		},
		Nav: []module.NavItem{{Section: module.NavPrimary, Label: func() string { return "A" }, To: "/a", Order: 1}},
	}
}

// The router keeps no page it left, so Back makes the page anew: the control
// that had the focus there has it again. Forward does the same for the page
// after it. A page that comes by a link, even one shown before, comes afresh:
// the focus is where MyGo puts it, not on what had it last time.
func TestBackAndForwardGiveAPagesFocusBackAndAPushDoesNot(t *testing.T) {
	a, tt := newShell(t, Options{StartPath: "/a"}, twoButtonPages)
	tt.Frame()
	if err := tt.Focus("Second on A"); err != nil {
		t.Fatal(err)
	}
	a.router.Push("/b")
	tt.Settle()
	if tt.HasText("Second on A") {
		t.Fatalf("A is still made after leaving it: %q", tt.Texts())
	}
	if err := tt.Focus("On B"); err != nil {
		t.Fatal(err)
	}

	a.router.Back()
	tt.Settle()
	if !tt.Focused("Second on A") {
		t.Errorf("Back to A did not give the focus back to the control that had it")
	}
	a.router.Forward()
	tt.Settle()
	if !tt.Focused("On B") {
		t.Errorf("Forward to B did not give the focus back to its control")
	}

	a.router.Push("/a")
	tt.Settle()
	if tt.Focused("Second on A") {
		t.Error("a Push to A gave the focus to what had it on an earlier visit")
	}
}
