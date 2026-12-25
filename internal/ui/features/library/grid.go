package library

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// coverList is the state of a paged list shown as a cover grid.
type coverList struct {
	st    kit.CoverState
	menus *kit.ActionMenus
	pager
}

// itemMenus is the item menu of a list over its selection, made once; nil
// when the shell has no action registry.
func (l *library) itemMenus(m **kit.ActionMenus, sel kit.SelectionScope) *kit.ActionMenus {
	if l.env.Actions == nil {
		return *m
	}
	return kit.MenusIn(m, l.env.Actions, sel)
}

// restricted: the account may not play explicit items. Followed: a list
// takes it as a plain value, so it is made again when it changes
// (restrictedList).
func (l *library) restricted() bool {
	auth := l.authStatus()
	return auth.HasData && auth.Data.Restricted
}

// restrictedList makes a list with whether the account may not play explicit
// items, and makes it again when that changes.
func (l *library) restrictedList(build func(restricted bool)) {
	restricted := ui.NewMemo(l.restricted)
	ui.DynamicOn(restricted.Get, build)
}

// coverGrid builds a paged list as a kit.CoverGrid in pane: tile makes the
// tile of a loaded row, and a list still reading its first page shows
// loading tiles at their real sizes. The rows built decide the pages fetched.
func coverGrid[T any](l *library, g *coverList, pane *kit.Pane, list *listView[T], label string, tile func(*T) kit.CoverItem) {
	count := func() int {
		if list.Pending() {
			return skeletonTiles
		}
		return list.Total()
	}
	at := func(i int) *kit.CoverItem {
		if list.Pending() {
			return nil
		}
		row := list.At(i)
		if row == nil {
			return nil
		}
		t := tile(row)
		return &t
	}
	l.restrictedList(func(restricted bool) {
		kit.CoverGrid(&g.st, count, at, kit.CoverGridOpts{
			CoverOpts: kit.CoverOpts{
				Label: label, Art: l.env.Art, Motion: l.env.Motion, Restricted: restricted,
				Menus: l.itemMenus(&g.menus, &g.st.Sel),
			},
			Pane:    pane,
			OnRange: g.onRange(),
		})
	})
}
