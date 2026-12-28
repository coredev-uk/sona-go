package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Scroll bars are drawn over a scroll container's content, along its end
// edge (12 DIP of track, Metric["scrollbar"]), and show while the pointer is
// over it. Where the desktop keeps scroll bars shown at rest
// (ui.Preferences.AlwaysShowScrollbars: macOS's "Show scroll bars: Always",
// or a mouse plugged in under "Automatically"; Windows's "Always show
// scrollbars"; overlay scrolling off on Linux) the bar of a container whose
// content overflows never goes, so a container whose rows reach its end edge
// gives them room then, and only then, as AppKit's legacy scrollers do:
// elsewhere, and while everything fits, the rows keep the whole width. Page
// scrollers reserve the bar's room always (their gutter adds
// Metric["scrollbar"]) and need neither.

// BarRoomWidth returns the room a scroll container's rows leave at its end
// edge for its scroll bar shown at rest: the bar's track while the desktop
// keeps scroll bars shown and the content overflows the container, else 0.
// pos is the container's scroll state (Element.TrackScroll). Read in a
// binding, a Dynamic or a style function, the room is followed: it changes as
// the desktop's setting and the content's height do, not as it scrolls. Call
// it in a view.
func BarRoomWidth(pos *ui.ScrollState) func() float32 {
	c := ui.Current()
	bar := theme.Current().Metric["scrollbar"]
	over := ui.NewMemo(func() bool { return pos.MaxY() > 0 })
	return func() float32 {
		if c.Preferences().AlwaysShowScrollbars && over.Get() {
			return bar
		}
		return 0
	}
}

// BarRoom is the end padding of a scroll container whose rows reach its end
// edge: base DIPs, plus the room for its scroll bar shown at rest
// (BarRoomWidth). pos is the container's scroll state (Element.TrackScroll).
// Give it after any Padding of the container, which it overrides at the end
// edge. Call it in a view.
func BarRoom(base float32, pos *ui.ScrollState) s.Attr {
	room := BarRoomWidth(pos)
	return s.PaddingEnd(func() float32 { return base + room() })
}
