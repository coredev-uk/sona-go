package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Bar is a flat --hover placeholder bar w by h DIPs: the pieces of a page's
// loading skeleton (v0.2.0's pages draw them still; Skeleton pulses).
func Bar(w, h float32) ui.Element {
	return ui.Box().Style(s.Width(w), s.Height(h), s.Radius(theme.Current().Radius["sm"]), s.Background(theme.C("hover")), s.NoShrink(true)).Role(ui.RoleNone)
}
