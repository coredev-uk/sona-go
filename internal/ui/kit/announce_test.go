package kit

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// AnnounceMounted says a status as it first appears, which MyGo does not
// read, and leaves what changes it after that to MyGo: with a screen reader
// on, each text is read once.
func TestAnnounceMountedSaysTheFirstTextAndTheStatusSaysTheRest(t *testing.T) {
	msg, shown := ui.NewSignal("No match"), ui.NewSignal(false)
	tt := controlsTester(t, 300, 100, func() {
		ui.Text("Before").Key("before")
		ui.Show(shown, func() {
			ui.Text(msg).Key("note").Role(ui.RoleStatus)
			AnnounceMounted(msg.Peek())
		})
	})
	tt.UseScreenReader()
	tt.Announcements()

	shown.Set(true)
	tt.Frame()
	if got := tt.Announcements(); !slices.Equal(got, []string{"No match"}) {
		t.Errorf("a status appearing read %q, want it once", got)
	}
	tt.Frame()
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("read again: %q", got)
	}

	msg.Set("No match for “z”")
	tt.Frame()
	if got := tt.Announcements(); !slices.Equal(got, []string{"No match for “z”"}) {
		t.Errorf("a status changing read %q, want it once", got)
	}

	// Gone and back, it is news again; an empty text says nothing.
	shown.Set(false)
	tt.Frame()
	tt.Announcements()
	msg.Set("")
	shown.Set(true)
	tt.Frame()
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("an empty status read %q", got)
	}
}
