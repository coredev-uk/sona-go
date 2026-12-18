package store

// Window is the main window as the features see it (module.Env.Window):
// whether it has the keyboard focus, whether it is full screen, and the call
// that puts it in full screen or takes it out. The shell binds it to the
// window once that exists and calls SetFocused and FullScreenChanged as they
// change; Focused and FullScreen are followed (Version), so a binding that
// reads them runs again.
//
// Without a window (tests that build an Env by hand, before New opened it)
// it is focused and never full screen, and SetFullScreen does nothing.
//
// Main thread only.
type Window struct {
	unfocused bool
	isFull    func() bool
	setFull   func(bool)
	hold      func(reason string) (release func())
	// holds are the holds KeepScreenOn took, by the view that asked.
	holds map[string]func()
	ver   Version
}

// BindScreen connects what keeps the screen on: hold takes a hold with the
// reason the system lists and returns the call that gives it back. The shell
// calls it once.
func (w *Window) BindScreen(hold func(reason string) (release func())) { w.hold = hold }

// KeepScreenOn keeps the display from turning off or a screen saver from
// starting while on, for the view named owner (lyrics shown on a TV, the
// highlight reel left running), with reason as the system lists it; false
// gives that view's hold back. Each view holds on its own, so one that turns
// its hold off every frame while it is closed never lets go of another's.
// Asking for the state it is in does nothing. Without a window bound it does
// nothing at all.
func (w *Window) KeepScreenOn(owner, reason string, on bool) {
	release, held := w.holds[owner]
	if on == held || w.hold == nil {
		return
	}
	if !on {
		delete(w.holds, owner)
		release()
		return
	}
	if release = w.hold(reason); release == nil {
		release = func() {}
	}
	if w.holds == nil {
		w.holds = map[string]func(){}
	}
	w.holds[owner] = release
}

// ReleaseScreen gives back every hold KeepScreenOn took (the app quitting).
func (w *Window) ReleaseScreen() {
	for owner, release := range w.holds {
		delete(w.holds, owner)
		release()
	}
}

// NewWindow is a Window with no window bound: focused, not full screen.
func NewWindow() *Window { return &Window{} }

// Bind connects the main window: full reports whether it is full screen,
// set puts it in or takes it out. The shell calls it once.
func (w *Window) Bind(full func() bool, set func(on bool)) {
	w.isFull, w.setFull = full, set
}

// SetFocused records whether the main window has the keyboard focus; the
// shell calls it as the window's focus changes.
func (w *Window) SetFocused(on bool) {
	if w.unfocused == !on {
		return
	}
	w.unfocused = !on
	w.ver.Bump()
}

// FullScreenChanged tells what reads FullScreen that the window entered or
// left full screen; the shell calls it as it does.
func (w *Window) FullScreenChanged() { w.ver.Bump() }

// Focused reports whether the main window has the keyboard focus: false
// while another app (or Sona's mini player) has it, or the window is hidden.
func (w *Window) Focused() bool {
	w.ver.Track()
	return !w.unfocused
}

// FullScreen reports whether the main window is full screen now, whoever put
// it there (the window manager's F11, a double click on the title bar, a
// feature).
func (w *Window) FullScreen() bool {
	w.ver.Track()
	return w.isFull != nil && w.isFull()
}

// SetFullScreen puts the main window in full screen, or takes it out. A
// feature that enters it for a view of its own (the music video, full-screen
// lyrics) remembers that it did and leaves only then.
func (w *Window) SetFullScreen(on bool) {
	if w.setFull != nil {
		w.setFull(on)
	}
}
