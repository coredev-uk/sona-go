package cdm

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// goldenNotice draws the notice while Widevine downloads, 42% in, on the
// player bar's ground.
func goldenNotice(t *testing.T, dark bool) *uitest.Session {
	t.Helper()
	if err := theme.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	h := uitest.New(t, uitest.Bare())
	h.Env.HasRoute = func(p string) bool { return p == "/settings" }
	New(h.Env).Init()
	if dark {
		theme.SetMode(theme.ModeDark)
		t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	}
	tt := h.Tester(t, func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Align(s.Center), s.Background(theme.C("ground"))).Children(func() { h.Env.PlayerNotice.Build() })
	}, 360, 48)
	h.Bus.Emit(services.EventCDMStatus, services.CDMStatus{State: "downloading", Received: 42, Total: 100})
	tt.Until("the percent", tt.Shows("42%"))
	tt.Settle()
	return tt
}

func TestGoldenNoticeLight(t *testing.T) {
	uitest.Golden(t, goldenNotice(t, false).Image(), "notice-downloading-light")
}

func TestGoldenNoticeDark(t *testing.T) {
	uitest.Golden(t, goldenNotice(t, true).Image(), "notice-downloading-dark")
}
