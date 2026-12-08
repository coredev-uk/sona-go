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

// A page's content exists only while it is the page shown: MyGo's router
// keeps the pages it left, but their queries must not stay read. Leaving A for
// B releases A's query; Back to A, after it stayed unread long enough to count
// as a mount, fetches the stale data again.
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
