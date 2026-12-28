package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// spinPeriod is the time an icon takes for one turn.
const spinPeriod = time.Second

// SpinIcon is the Lucide icon svg, size DIPs square in colour, which turns
// once a second while on (a bool, or a function, signal or memo giving one),
// unless motion is reduced: then, and when not on, it stands still as a plain
// icon does. Like an icon it is decoration that assistive technology does not
// see: the control that shows it says what it waits for.
//
// It turns by painting: the view is built once and the Draw callback paints
// the icon rotated by the frame's clock, asking for the next paint with
// AmbientFrames, so a spinner costs no build or layout per frame.
func SpinIcon(svg *ui.SVG, size float32, color s.Color, on any) ui.Element {
	spinning, follow := split[bool](on)
	if follow == nil && (!spinning || theme.ReducedMotion()) {
		return ui.Icon(svg).Style(s.FontSize(size), s.TextColor(color), s.NoShrink(true))
	}
	get := getter[bool](on)
	e := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	e.Draw(func(pt *ui.Painter, r ui.Rect) {
		if theme.ReducedMotion() || !get() {
			pt.Icon(svg, r, color)
			return
		}
		turn := float32(pt.Now().UnixNano()%int64(spinPeriod)) / float32(spinPeriod)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		pt.Transform(ui.Rotation(turn*360).Around(cx, cy), func() { pt.Icon(svg, r, color) })
		AmbientFrames(pt)
	})
	if follow != nil {
		ui.Effect(func() { get(); e.Repaint() })
	}
	return e
}
