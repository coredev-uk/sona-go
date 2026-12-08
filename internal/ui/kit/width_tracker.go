package kit

import "github.com/egoist/mygo/ui"

// WidthTracker follows the width an element laid out at, for the components
// whose columns depend on it (v0.2.0's useElementWidth). It holds nothing
// itself, so it can stay a field of a page's state: Track makes the reader
// where the element is made.
type WidthTracker struct{}

// Track returns a function reading root's width as the last frame laid it
// out, followed in a binding, a memo, a Show or a For (0 before the first
// frame). Call it where root is made, before its children are.
func (*WidthTracker) Track(root ui.Element) func() float32 {
	return controlsWatchWidth(root)
}
