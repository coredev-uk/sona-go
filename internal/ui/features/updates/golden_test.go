package updates

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// goldenRow draws the notification centre's update row on the panel's
// raised surface in its main state: a self-updating install with a release
// to install.
func goldenRow(t *testing.T, dark bool) *uitest.Session {
	t.Helper()
	if err := theme.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	h := uitest.New(t)
	m := newUpdates(h.Env, nil, nil).module()
	m.Init()
	if dark {
		theme.SetMode(theme.ModeDark)
		t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	}
	tt := h.Tester(t, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Background(theme.C("raised"))).Children(func() {
			a := m.Slots.Activity
			ui.Show(func() bool { return a.Status().Shown }, a.Build)
		})
	}, 360, 120)
	h.Bus.Emit(services.EventUpdateAvailable, services.UpdateStatus{Current: "0.2.0", Checkable: true, Latest: "0.3.0", Available: true, SelfUpdate: true})
	tt.Until("the row", tt.Shows("Install and restart"))
	tt.Settle()
	return tt
}

func TestGoldenRowLight(t *testing.T) {
	uitest.Golden(t, goldenRow(t, false).Image(), "row-light")
}

func TestGoldenRowDark(t *testing.T) {
	uitest.Golden(t, goldenRow(t, true).Image(), "row-dark")
}
