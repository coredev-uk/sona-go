package home

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// shelfLoading is how many placeholder tiles the shelf page shows while it
// loads.
const shelfLoading = 12

// shelfPage is the state of HomeShelfPage: the grid of the shelf showing and
// its item menu.
type shelfPage struct {
	id    string
	view  kit.PageFrame
	grid  kit.ItemGridState
	menus *kit.ActionMenus
}

// shelfTitle is the window title of a shelf's page: its title once it has
// been read. It is followed.
func (h *home) shelfTitle(r *ui.Route) string {
	h.titlesVer.Track()
	if t := h.titles[r.Param("id")]; t != "" {
		return t
	}
	return i18n.T("For You")
}

// shelfPage is HomeShelfPage: a Home shelf in full (up to 100 items) as a
// grid, headed by its title.
func (h *home) shelfPage(r *ui.Route) {
	id := r.Param("id")
	g := &h.grid
	if g.id != id || g.menus == nil {
		*g = shelfPage{id: id}
		g.menus = kit.NewActionMenus(h.env.Actions, &g.grid.Sel)
	}
	q := h.env.Queries
	res := store.Query(q, keyHomeShelf(id), func(cx context.Context) (services.Section, error) {
		return h.disc.HomeShelf(cx, id)
	}, store.Options{Stale: store.Forever})
	// The window title follows the shelf once it has been read.
	ui.Watch(func() string {
		if r := res.Get(); r.HasData {
			return r.Data.Title
		}
		return ""
	}, func(title, _ string) {
		if title != "" && h.titles[id] != title {
			h.titles[id] = title
			h.titlesVer.Bump()
		}
	})
	// What the shelf shows: its error, its tiles, or placeholders while it
	// loads.
	face := ui.NewMemo(func() shelfFace {
		r := res.Get()
		switch {
		case r.Err != nil:
			return shelfFailed
		case r.HasData:
			return shelfLoaded
		}
		return shelfWaiting
	})
	items := ui.NewMemoFunc(func() []services.Item { return res.Get().Data.Items }, nil)
	g.view.Scroll(kit.Const(id), func(pane *kit.Pane, _ func() float32) {
		ui.DynamicOn(face.Get, func(f shelfFace) {
			switch f {
			case shelfFailed:
				kit.QueryError(q, i18n.T("Couldn't load this shelf"), res.Get, keyHomeShelf(id))
			case shelfLoaded:
				kit.PageHeader(func() string { return res.Get().Data.Title }, "", nil)
				at := func(i int) *services.Item { return &items.Get()[i] }
				kit.ItemGrid(&g.grid, func() int { return len(items.Get()) }, at, h.env.ItemsCtx(g.menus), kit.ItemGridOpts{Label: res.Peek().Data.Title, Pane: pane})
			default:
				kit.PageHeader(func() string { return res.Get().Data.Title }, "", nil)
				// The placeholder tiles say nothing of their own: the status says the
				// shelf is loading.
				ui.Column().Key("loading").Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
					kit.ItemGrid(&g.grid, func() int { return shelfLoading }, func(int) *services.Item { return nil }, h.env.ItemsCtx(g.menus), kit.ItemGridOpts{Pane: pane})
				})
			}
		})
	})
}

// shelfFace is which face a shelf's page shows.
type shelfFace int

const (
	shelfWaiting shelfFace = iota
	shelfLoaded
	shelfFailed
)
