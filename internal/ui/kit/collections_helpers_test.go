package kit

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
)

// pt is a point in the window.
func pt(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

// clickWith clicks at (x, y) with the modifiers held.
func clickWith(tt *ui.Tester, mods ui.Modifiers, x, y float32) {
	p := ui.Point{X: x, Y: y}
	tt.Press(p, mods)
	tt.Release(p)
}

// queueCurrent is what a test's ItemsCtx or TrackListOpts says plays.
func queueCurrent(q *services.QueueItem) func() *services.QueueItem {
	return func() *services.QueueItem { return q }
}

// is is a constant for what takes a function of a bool.
func is(b bool) func() bool { return func() bool { return b } }
