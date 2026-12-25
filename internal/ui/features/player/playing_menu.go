package player

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// playingRow gives el, a surface that shows the playing item (the bar's
// song, Now Playing's cover and title), the item's action menu, the one a
// row of the same song opens: right-click, Shift+F10 and the Menu key open
// it. The item is the one playing as the menu opens, so the surface lasts
// across songs. Make its popup with playingMenu or PopupFor, once. Nothing
// plays, or no action registry: nothing.
func (p *player) playingRow(el ui.Element, slot **kit.ActionMenus) {
	m := p.menusIn(slot)
	if m == nil {
		return
	}
	open := func(x, y float32, keyboard bool) {
		if t, ok := kit.PlayingTarget(p.curM.Peek()); ok {
			m.OpenAt(t, x, y, keyboard)
		}
	}
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 1 {
			open(ev.Window.X, ev.Window.Y, false)
		}
	})
	below := func() {
		b := el.Bounds()
		open(b.X+16, b.Y+b.H, true)
	}
	el.OnShortcut(ui.Shift, ui.KeyF10, below)
	el.OnShortcut(0, ui.KeyContextMenu, below)
}

// playingMenu is playingRow and its popup for a surface of its own.
func (p *player) playingMenu(el ui.Element, slot **kit.ActionMenus) {
	p.playingRow(el, slot)
	(*slot).PopupFor(func() bool { return p.cur() != nil })
}

// menusIn is the menus held in slot, made on first use; nil without a
// registry.
func (p *player) menusIn(slot **kit.ActionMenus) *kit.ActionMenus {
	if *slot == nil && p.env.Actions != nil {
		m := kit.NewActionMenus(p.env.Actions, nil)
		// Now Playing covers the page: it gives way to the page a chosen
		// action opens (the bar's menu while it is open as well).
		m.Navigate = func(path string) {
			p.ui.closeOverlay()
			p.env.Actions.Navigate(path)
		}
		*slot = m
	}
	return *slot
}
