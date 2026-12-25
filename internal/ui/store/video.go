package store

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/media"
)

// VideoView is the state the music video view shares with the features that
// open it: v0.2.0's overlay "video" of player/ui.ts, with the window's full
// screen the view toggles and the source of its pictures. The player bar's
// "Show video", Now Playing's button and a music video's Play open it
// (Open), the view closes itself (Close), and the shell keeps the window
// behind it inert while it is open.
//
// IsOpen is followed (Version). Main thread only: it is read by bindings
// and written by what the user did (a click, a key), never from a goroutine.
type VideoView struct {
	frames media.FrameSource
	win    *Window
	open   bool
	ver    Version

	// ours: the view put the window in full screen, so closing it leaves
	// again; a full screen the user entered elsewhere is left alone.
	ours bool

	// opener is the control that opened the view, which the focus goes back
	// to when it closes; the zero Element: none known.
	opener ui.Element
}

// NewVideoView is a VideoView, closed, whose pictures come from frames (nil:
// none, which a build without video playback has) and which goes full screen
// in win (the Env's Window; nil: a window of its own that is never bound).
func NewVideoView(frames media.FrameSource, win *Window) *VideoView {
	if win == nil {
		win = NewWindow()
	}
	return &VideoView{frames: frames, win: win}
}

// Frames is the source of the playing music video's pictures; nil when none.
func (v *VideoView) Frames() media.FrameSource { return v.frames }

// Open shows the video view. Nothing is known of what opened it, so closing
// it leaves the focus with the page.
func (v *VideoView) Open() { v.OpenFrom(ui.Element{}) }

// OpenFrom shows the video view, opened by the control opener (kept with
// Element.Ref): closing the view, however it closes, puts the focus back on
// that control if it is still there (v0.2.0's useReturnFocus). A view that
// is already open keeps the opener it has.
func (v *VideoView) OpenFrom(opener ui.Element) {
	if v.open {
		return
	}
	v.opener = opener
	v.open = true
	v.ver.Bump()
}

// Close hides the video view, leaves full screen if the view entered it, and
// gives the focus back to the control that opened it. With no opener, or one
// that is gone, nothing is focused and Tab starts at the page.
func (v *VideoView) Close() {
	if !v.open && !v.ours {
		return
	}
	wasOpen := v.open
	v.open = false
	if v.ours {
		v.SetFullscreen(false)
	}
	v.ver.Bump()
	if !wasOpen {
		return
	}
	opener := v.opener
	v.opener = ui.Element{}
	if opener.Valid() {
		// The layer goes, and the window behind it takes input again, as
		// the write applies: then the control can take the focus.
		ui.Flush()
		opener.Focus()
	}
}

// Toggle opens the view, or closes it when it is open.
func (v *VideoView) Toggle() { v.ToggleFrom(ui.Element{}) }

// ToggleFrom opens the view from the control opener, or closes it when it is
// open (see OpenFrom).
func (v *VideoView) ToggleFrom(opener ui.Element) {
	if v.open {
		v.Close()
		return
	}
	v.OpenFrom(opener)
}

// IsOpen reports whether the video view is open, followed.
func (v *VideoView) IsOpen() bool {
	v.ver.Track()
	return v.open
}

// Fullscreen reports whether the window is full screen now, whoever put it
// there (the window manager's F11, a double click on the title bar), followed.
func (v *VideoView) Fullscreen() bool { return v.win.FullScreen() }

// SetFullscreen puts the window in full screen, or takes it out. Entering is
// the view's own: closing the view leaves it again.
func (v *VideoView) SetFullscreen(on bool) {
	v.ours = on
	v.win.SetFullScreen(on)
}
