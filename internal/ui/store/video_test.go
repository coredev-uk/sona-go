package store

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestVideoViewOpensAndCloses(t *testing.T) {
	v := NewVideoView(nil, nil)
	if v.IsOpen() {
		t.Fatal("a new view is open")
	}
	if v.Frames() != nil {
		t.Error("a view of no source has one")
	}
	v.Open()
	if !v.IsOpen() {
		t.Fatal("Open did not open")
	}
	v.Toggle()
	if v.IsOpen() {
		t.Fatal("Toggle did not close an open view")
	}
	v.Toggle()
	if !v.IsOpen() {
		t.Fatal("Toggle did not open a closed view")
	}
	v.Close()
	v.Close() // closing a closed view is nothing
	if v.IsOpen() {
		t.Fatal("Close did not close")
	}
}

// fakeWindow is a window with a full-screen state.
type fakeWindow struct {
	full  bool
	calls []bool
}

// view is a VideoView going full screen in w.
func (w *fakeWindow) view() *VideoView {
	win := NewWindow()
	win.Bind(func() bool { return w.full }, func(on bool) { w.full = on; w.calls = append(w.calls, on) })
	return NewVideoView(nil, win)
}

func TestVideoViewLeavesFullScreenItEntered(t *testing.T) {
	w := &fakeWindow{}
	v := w.view()
	v.Open()
	v.SetFullscreen(true)
	if !v.Fullscreen() {
		t.Fatal("the window is not full screen")
	}
	v.Close()
	if w.full {
		t.Error("closing the view left the window full screen")
	}
}

func TestVideoViewLeavesAFullScreenOfTheUsersAlone(t *testing.T) {
	w := &fakeWindow{full: true} // the user pressed F11 before
	v := w.view()
	v.Open()
	if !v.Fullscreen() {
		t.Fatal("the view does not see the window's full screen")
	}
	v.Close()
	if !w.full || len(w.calls) != 0 {
		t.Errorf("closing the view touched the user's full screen: full %v calls %v", w.full, w.calls)
	}
}

func TestVideoViewDoesNotLeaveAFullScreenItLeftItself(t *testing.T) {
	w := &fakeWindow{}
	v := w.view()
	v.Open()
	v.SetFullscreen(true)
	v.SetFullscreen(false) // the button again
	w.full = true          // the user goes full screen afterwards
	v.Close()
	if !w.full {
		t.Error("closing the view took the user's later full screen away")
	}
}

func TestVideoViewWithoutAWindowHasNoFullScreen(t *testing.T) {
	v := NewVideoView(nil, nil)
	v.SetFullscreen(true)
	if v.Fullscreen() {
		t.Error("a view with no window is full screen")
	}
	v.Close()
}

// openers makes a window of two buttons, a and b, and keeps their elements.
func openers(t *testing.T) (tt *ui.Tester, a, b ui.Element) {
	t.Helper()
	tt = ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Button("Opener A").Ref(&a)
			ui.Button("Opener B").Ref(&b)
		})
	}, 320, 240)
	return tt, a, b
}

func TestVideoViewRemembersTheOpenerOfAClosedViewOnly(t *testing.T) {
	_, a, b := openers(t)
	v := NewVideoView(nil, nil)
	v.OpenFrom(a)
	if v.opener != a {
		t.Fatal("OpenFrom did not remember the opener")
	}
	v.OpenFrom(b) // already open: the view keeps the control that opened it
	v.Open()
	if v.opener != a {
		t.Error("a view that was open changed its opener")
	}
	v.Close()
	v.Open() // opened by something that is not a control: no opener
	if v.opener != (ui.Element{}) {
		t.Error("Open kept the opener of the view before")
	}
	v.Toggle()
	v.ToggleFrom(b)
	if !v.IsOpen() || v.opener != b {
		t.Errorf("ToggleFrom: open %v opener is b %v", v.IsOpen(), v.opener == b)
	}
	v.ToggleFrom(a)
	if v.IsOpen() {
		t.Error("ToggleFrom did not close an open view")
	}
}

func TestVideoViewCloseFocusesTheOpener(t *testing.T) {
	tt, a, b := openers(t)
	v := NewVideoView(nil, nil)
	if err := tt.Focus("Opener B"); err != nil {
		t.Fatal(err)
	}
	v.OpenFrom(a)
	tt.Frame()
	v.Close()
	tt.Frame()
	if !tt.Focused("Opener A") {
		t.Error("closing the view did not focus the control that opened it")
	}

	// Opened by something that is not a control: the focus stays where it is.
	if err := tt.Focus("Opener B"); err != nil {
		t.Fatal(err)
	}
	v.Open()
	v.Close()
	tt.Frame()
	if !tt.Focused("Opener B") {
		t.Error("a view with no opener moved the focus")
	}

	// The opener is forgotten once the view closed: a second Close is nothing.
	v.OpenFrom(b)
	v.Close()
	tt.Frame()
	if err := tt.Focus("Opener A"); err != nil {
		t.Fatal(err)
	}
	v.Close()
	tt.Frame()
	if !tt.Focused("Opener A") {
		t.Error("Close of a closed view moved the focus")
	}
}

func TestVideoViewCloseOfAGoneOpenerFocusesNothing(t *testing.T) {
	show := ui.NewSignal(true)
	var gone, other ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Button("Other").Ref(&other)
			ui.Show(show, func() { ui.Button("Gone").Ref(&gone) })
		})
	}, 320, 240)
	v := NewVideoView(nil, nil)
	if err := tt.Focus("Other"); err != nil {
		t.Fatal(err)
	}
	v.OpenFrom(gone)
	show.Set(false)
	tt.Frame()
	if gone.Valid() {
		t.Fatal("the opener is still there")
	}
	v.Close()
	tt.Frame()
	if v.IsOpen() || !tt.Focused("Other") {
		t.Errorf("open %v, focus on Other %v", v.IsOpen(), tt.Focused("Other"))
	}
}
