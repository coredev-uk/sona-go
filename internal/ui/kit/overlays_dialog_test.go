package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

type dialogApp struct {
	open    *ui.Signal[bool]
	opts    DialogOpts
	clicked int
	behind  int
	footer  bool // the footer carries its own Close button
}

func (a *dialogApp) view() {
	theme.Apply()
	ui.Column().Style(style.Padding(20), style.Gap(12), style.Align(style.Start)).Children(func() {
		Button("Rename…", ButtonOpts{}).OnClick(func() {
			a.open.Set(true)
		})
		Button("Behind", ButtonOpts{}).OnClick(func() {
			a.behind++
		})
	})
	Dialog(a.open, a.opts, func() {
		Button("Save", ButtonOpts{}).OnClick(func() {
			a.clicked++
		})
		DialogFooter(a.open, a.footer, func() {})
	})
}

func newDialogApp(t *testing.T, o DialogOpts) (*dialogApp, *ui.Tester) {
	t.Helper()
	theme.SetMode(overlaysMode)
	t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	a := &dialogApp{opts: o, open: ui.NewSignal(false)}
	return a, ui.NewTester(a.view, 640, 480)
}

func TestDialogOpensAndEscapeClosesReturningFocus(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename playlist", Description: "Pick a new name."})
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Rename…") {
		t.Fatal("opener not focused")
	}
	tt.Key(0, ui.KeyEnter)
	if !a.open.Peek() || !tt.HasText("Rename playlist") || !tt.HasText("Pick a new name.") {
		t.Fatal("dialog did not open with its header")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if a.open.Peek() {
		t.Fatal("Escape did not close the dialog")
	}
	if !tt.Focused("Rename…") {
		t.Error("focus did not return to the opener")
	}
}

func TestDialogShownFollowsOpenDialogs(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename"})
	// Windows of other tests may hold dialogs open: count from what is.
	base := DialogsOpen()
	var seen []int
	tt2 := ui.NewTester(func() {
		ui.Effect(func() { seen = append(seen, DialogsOpen()) })
	}, 100, 100)
	tt2.Frame()
	a.open.Set(true)
	tt.Frame()
	if n := DialogsOpen(); n != base+1 || !DialogShown() {
		t.Errorf("an open dialog counted %d, want %d", n, base+1)
	}
	tt2.Frame()
	if len(seen) < 2 || seen[len(seen)-1] != base+1 {
		t.Errorf("DialogsOpen was not followed: %v", seen)
	}
	a.open.Set(false)
	tt.Advance(300 * time.Millisecond)
	if n := DialogsOpen(); n != base {
		t.Errorf("a closed dialog counted %d, want %d", n, base)
	}
}

func TestDialogCloseButtonCloses(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename"})
	a.open.Set(true)
	tt.Frame()
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if a.open.Peek() {
		t.Error("the X did not close the dialog")
	}
}

func TestDialogFooterCloseCloses(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename", HideClose: true})
	a.footer = true
	a.open.Set(true)
	tt.Frame()
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if a.open.Peek() {
		t.Error("the footer's Close did not close the dialog")
	}
}

func TestDialogHideCloseDropsTheX(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename", HideClose: true})
	a.open.Set(true)
	tt.Frame()
	if _, ok := tt.Find("Close"); ok {
		t.Error("HideClose left a Close button")
	}
}

func TestDialogScrimClickCloses(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename"})
	a.open.Set(true)
	tt.Frame()
	tt.ClickAt(ui.Point{X: 5, Y: 5})
	if a.open.Peek() {
		t.Error("a click on the scrim did not close the dialog")
	}
}

func TestDialogPageBehindIsInert(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename"})
	a.open.Set(true)
	tt.Frame()
	for range 4 {
		tt.Key(0, ui.KeyTab)
		if tt.Focused("Behind") || tt.Focused("Rename…") {
			t.Fatal("Tab left the dialog")
		}
	}
	_ = tt.Click("Behind")
	if a.behind != 0 {
		t.Error("the page behind a dialog took a click")
	}
}

func TestDialogContentWorks(t *testing.T) {
	a, tt := newDialogApp(t, DialogOpts{Title: "Rename"})
	a.open.Set(true)
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if a.clicked != 1 || !a.open.Peek() {
		t.Errorf("clicked %d, open %v", a.clicked, a.open.Peek())
	}
}

// confirmApp mounts the confirm host and asks on a button.
type confirmApp struct {
	answers []bool
	o       ConfirmOptions
}

func (a *confirmApp) view() {
	theme.Apply()
	ui.Column().Style(style.Padding(20)).Children(func() {
		Button("Delete…", ButtonOpts{}).OnClick(func() {
			Confirm(a.o, func(ok bool) { a.answers = append(a.answers, ok) })
		})
	})
	ConfirmHost()
}

func newConfirmApp(t *testing.T) (*confirmApp, *ui.Tester) {
	t.Helper()
	theme.SetMode(overlaysMode)
	t.Cleanup(func() { theme.SetMode(theme.ModeSystem); pendingConfirm = nil })
	a := &confirmApp{o: ConfirmOptions{
		Title: "Delete “OK Computer” From Your Library?", Body: "It also leaves any playlists it's in.",
		ConfirmLabel: "Delete", Destructive: true,
	}}
	return a, ui.NewTester(a.view, 640, 480)
}

func TestConfirmShowsQuestionFocusesConfirmAndSettlesTrue(t *testing.T) {
	a, tt := newConfirmApp(t)
	_ = tt.Click("Delete…")
	for _, s := range []string{a.o.Title, a.o.Body, "Cancel", "Delete"} {
		if !tt.HasText(s) {
			t.Fatalf("%q missing", s)
		}
	}
	if _, ok := tt.Find("Close"); ok {
		t.Error("a confirm dialog has no X button")
	}
	if !tt.Focused("Delete") {
		t.Error("the confirm button is not focused")
	}
	tt.Key(0, ui.KeyEnter)
	if len(a.answers) != 1 || !a.answers[0] {
		t.Errorf("answers %v, want [true]", a.answers)
	}
	if ConfirmPending() {
		t.Error("the question is still pending")
	}
}

func TestConfirmCancelAndEscapeSettleFalse(t *testing.T) {
	a, tt := newConfirmApp(t)
	_ = tt.Click("Delete…")
	_ = tt.Click("Cancel")
	_ = tt.Click("Delete…")
	tt.Key(0, ui.KeyEscape)
	if len(a.answers) != 2 || a.answers[0] || a.answers[1] {
		t.Errorf("answers %v, want [false false]", a.answers)
	}
}

func TestConfirmAskingAgainSettlesThePendingOneFalse(t *testing.T) {
	var got []bool
	t.Cleanup(func() { pendingConfirm = nil })
	Confirm(ConfirmOptions{Title: "one"}, func(ok bool) { got = append(got, ok) })
	Confirm(ConfirmOptions{Title: "two"}, func(ok bool) { got = append(got, ok) })
	if len(got) != 1 || got[0] {
		t.Fatalf("got %v, want the first settled false", got)
	}
	settleConfirm(true)
	if len(got) != 2 || !got[1] {
		t.Errorf("got %v", got)
	}
}

func TestConfirmHoldStaysUpBusyUntilTheCallerEndsIt(t *testing.T) {
	a, tt := newConfirmApp(t)
	a.o.Hold, a.o.BusyLabel = true, "Deleting…"
	_ = tt.Click("Delete…")
	tt.Key(0, ui.KeyEnter)
	if len(a.answers) != 1 || !a.answers[0] {
		t.Fatalf("answers %v, want [true]", a.answers)
	}
	tt.Frame()
	if !ConfirmPending() || !tt.HasText("Deleting…") || tt.HasText("Cancel") && tt.Focused("Cancel") {
		t.Fatal("the question did not stay up as Deleting…")
	}
	// Busy: Escape, Cancel and the busy button do nothing.
	tt.Key(0, ui.KeyEscape)
	_ = tt.Click("Cancel")
	_ = tt.Click("Deleting…")
	tt.Frame()
	if len(a.answers) != 1 || !ConfirmPending() {
		t.Fatalf("a busy question answered again: %v (pending %v)", a.answers, ConfirmPending())
	}
	// It failed: the same question again, enabled, and it answers again.
	ConfirmRelease()
	tt.Frame()
	if !tt.HasText("Delete") || tt.HasText("Deleting…") {
		t.Fatal("the released question is not asked as Delete again")
	}
	_ = tt.Click("Delete")
	if len(a.answers) != 2 || !a.answers[1] {
		t.Fatalf("answers %v, want a second true", a.answers)
	}
	// It worked: the dialog closes with no further answer.
	ConfirmClose()
	tt.Frame()
	if ConfirmPending() || tt.HasText("Deleting…") || len(a.answers) != 2 {
		t.Errorf("pending %v, answers %v after ConfirmClose", ConfirmPending(), a.answers)
	}
}

// toastApp mounts the toaster.
type toastApp struct{ show func() }

func (a *toastApp) view() {
	theme.Apply()
	ui.Column().Style(style.Padding(20)).Children(func() {
		Button("Notify", ButtonOpts{}).OnClick(func() {
			if a.show != nil {
				a.show()
			}
		})
	})
	Toaster()
}

func newToastApp(t *testing.T) (*toastApp, *ui.Tester) {
	t.Helper()
	theme.SetMode(overlaysMode)
	t.Cleanup(func() {
		theme.SetMode(theme.ModeSystem)
		// The Toaster of a window nobody closes must not take the toasts of the
		// tests after this one.
		toasts.mu.Lock()
		toasts.drain, toasts.owner, toasts.queue, toasts.closed = nil, nil, nil, nil
		clear(toasts.shown)
		toasts.mu.Unlock()
	})
	a := &toastApp{}
	return a, ui.NewTester(a.view, 640, 480)
}

func TestToastShowsAnnouncesAndExpires(t *testing.T) {
	a, tt := newToastApp(t)
	a.show = func() { ToastErrorf("Couldn't favourite “Airbag”", "Check your connection.") }
	tt.UseScreenReader()
	_ = tt.Click("Notify")
	if !tt.HasText("Couldn't favourite “Airbag”") || !tt.HasText("Check your connection.") {
		t.Fatal("the toast is not shown")
	}
	if !tt.HasText("Notifications") {
		t.Error("the region is not named Notifications")
	}
	found := false
	for _, s := range tt.Announcements() {
		if s == "Couldn't favourite “Airbag”. Check your connection." { // title, then description
			found = true
		}
	}
	if !found {
		t.Errorf("the toast was not announced: %v", tt.Announcements())
	}
	tt.Advance(10 * time.Second)
	if tt.HasText("Couldn't favourite “Airbag”") {
		t.Error("the toast stayed past its time")
	}
}

func TestUnavailableNeverStacks(t *testing.T) {
	a, tt := newToastApp(t)
	a.show = func() { Unavailable("Not available while listening to a live station") }
	for range 4 {
		_ = tt.Click("Notify")
	}
	n := 0
	for _, s := range tt.Texts() {
		if s == "Not available while listening to a live station" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d copies of the message on screen, want 1", n)
	}
}

func TestToastActionRunsAndCloses(t *testing.T) {
	a, tt := newToastApp(t)
	ran := 0
	a.show = func() { ShowToast(ToastSpec{ID: "undo", Title: "Removed", Action: "Undo", OnAction: func() { ran++ }}) }
	_ = tt.Click("Notify")
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if ran != 1 {
		t.Errorf("action ran %d times", ran)
	}
	if tt.HasText("Removed") {
		t.Error("the toast stayed after its action")
	}
}

func TestShowToastGoesThroughThePoster(t *testing.T) {
	var posts int
	SetToastPoster(func(fn func()) { posts++; fn() })
	t.Cleanup(func() { SetToastPoster(nil) })
	_, tt := newToastApp(t)
	ShowToast(ToastSpec{ID: "p", Title: "x"})
	tt.Frame()
	if !tt.HasText("x") {
		t.Error("the toast raised through the Poster is not shown")
	}
	CloseToast("p")
	tt.Frame()
	if posts != 2 {
		t.Errorf("%d posts, want 2", posts)
	}
	if tt.HasText("x") {
		t.Error("the toast stayed after CloseToast")
	}
}

// The shell makes a window's content again on a look change: the old
// Toaster's cleanup must not take the toasts away from the new one (the
// window's context is the same).
func TestToastsShowAfterTheContentIsMadeAgain(t *testing.T) {
	theme.SetMode(overlaysMode)
	t.Cleanup(func() {
		theme.SetMode(theme.ModeSystem)
		toasts.mu.Lock()
		toasts.drain, toasts.owner, toasts.queue, toasts.closed = nil, nil, nil, nil
		clear(toasts.shown)
		toasts.mu.Unlock()
	})
	look := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		theme.Apply()
		ui.DynamicOn(look.Get, func(int) { Toaster() })
	}, 640, 480)
	look.Set(1)
	tt.Frame()
	ShowToast(ToastSpec{ID: "again", Title: "After the remake"})
	tt.Frame()
	if !tt.HasText("After the remake") {
		t.Error("a toast raised after the content was made again is not shown")
	}
}

// HeadingTitle is v0.2.0's `text-heading` DialogTitle: 16/22, so the
// description starts 24 padding + 1 border + 22 title + 8 gap into the panel.
func TestDialogHeadingTitleIs16Over22(t *testing.T) {
	_, tt := newDialogApp(t, DialogOpts{Title: "Heading title", Description: "Pick a new name.", HeadingTitle: true})
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second) // past the opening scale
	tt.Frame()
	panel, ok := tt.Find("Heading title")
	desc, ok2 := tt.Find("Pick a new name.")
	if !ok || !ok2 {
		t.Fatalf("no dialog among %q", tt.Texts())
	}
	if got := desc.Y - panel.Y; got != 24+1+22+8 {
		t.Errorf("the description is %v into the panel, want 55", got)
	}
}
