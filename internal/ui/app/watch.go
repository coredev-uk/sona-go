package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// watchWindow makes what follows the window and the app for as long as the
// window lasts, outside the elements the look and the language make again:
// the open layers and overlay, the sidebar's tint over the window's
// material, the title bar's room, and the watches that act on the route, the
// motion policy, the menu bar and the system's appearance.
func (a *App) watchWindow(c *ui.Context) *shellState {
	st := &shellState{
		layerOpen:   ui.NewMemo(a.layerOpen),
		overlayOpen: ui.NewMemo(a.overlayOpen),
		room:        a.titleBarRoom(c),
	}
	vibrant := c.Vibrancy()
	st.tint = func() float32 {
		// Read first: what follows the material must not stop at a plain
		// value that says there is none.
		showing, reduced := vibrant.Get(), c.Preferences().ReduceTransparency
		if !showing || reduced || a.material == mygo.VibrancyNone || theme.ReduceEffects() {
			return 1
		}
		return a.tintFor(theme.Current())
	}
	a.followMaterial(c)
	if a.opts.windowed {
		ui.Watch(theme.CurrentLook, func(theme.Look, theme.Look) { a.followAppearance() })
	}
	a.closeOverlayWithPage(st)
	a.coverMotion(st)
	a.heardChanged()
	a.reportMotion(c)
	if a.menubar != nil {
		a.menubar.follow()
	}
	return st
}
