package miniplayer

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// menusFor is the playing song's action menu, made on first use; nil without
// an action registry. The window is the handle that drags the frameless
// window, so the menu never takes a primary press (see playingRow). What a
// chosen action does happens in the main window (its router, dialogs and
// toasts), so the window comes back first, except for the queue actions,
// which work in place.
func (m *mini) menusFor() *kit.ActionMenus {
	if m.menus == nil && m.env.Actions != nil {
		m.menus = kit.NewActionMenus(m.env.Actions, nil)
		m.menus.Before = func(d *kit.ActionDef) {
			if d.Group != kit.GroupQueue {
				m.expand()
			}
		}
	}
	return m.menus
}

// playingRow records el, a part of the window that shows the playing item
// (the cover and every line of the text block), as one the item's action menu
// opens on a right-click: the one the player bar and a song row open. Only
// the secondary press is taken, and by the window's observer (playingMenu),
// not by el: an element that took a press (OnPointer, ContextMenu) would no
// longer drag the window.
func (m *mini) playingRow(name string, el ui.Element) ui.Element {
	m.parts[name] = el
	return el
}

// playingMenu is the window's observer of a right-click on one of the
// parts (as the button is let go: a menu made by the press would take that
// press as one outside it and close): it opens the playing item's menu at the pointer. Nothing playing, no
// part under the pointer or no action registry: nothing.
func (m *mini) playingMenu(root ui.Element) {
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputPointerUp || ev.Button != 1 {
			return
		}
		menus := m.menusFor()
		t, ok := kit.PlayingTarget(m.env.Play.State().Current)
		if menus == nil || !ok {
			return
		}
		b := root.Bounds() // ev's X and Y are in the root's box
		at := ui.Point{X: b.X + ev.X, Y: b.Y + ev.Y}
		for _, el := range m.parts {
			if el.Valid() && el.Bounds().Contains(at) {
				menus.OpenAt(t, at.X, at.Y, false)
				return
			}
		}
	})
}

// playingKeys opens the menu from the keyboard (Shift+F10 or the Menu key
// while the focus is in the window), below the cover.
func (m *mini) playingKeys(root ui.Element) {
	open := func() {
		menus := m.menusFor()
		t, ok := kit.PlayingTarget(m.env.Play.State().Current)
		if menus == nil || !ok {
			return
		}
		b := root.Bounds()
		menus.OpenAt(t, b.X+pad, b.Y+coverSize, true)
	}
	root.OnShortcut(ui.Shift, ui.KeyF10, open)
	root.OnShortcut(0, ui.KeyContextMenu, open)
}
