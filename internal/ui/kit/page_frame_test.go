package kit

import (
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// A binding made in the page's first body, before its container is laid out,
// follows the container's width as the window resizes.
func TestPageFrameWidthFollowsFromTheFirstBody(t *testing.T) {
	var f PageFrame
	theme.SetMode(theme.ModeLight)
	t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	tt := ui.NewTester(func() {
		theme.Apply()
		f.Scroll(func() string { return "page" }, func(pane *Pane, gutter func() float32) {
			// Made in the first body: the container is not laid out yet.
			ui.Text(func() string { return "w=" + strconv.Itoa(int(f.Width())) }).Key("width")
			ui.Text(func() string { return "g=" + strconv.Itoa(int(gutter())) }).Key("gutter")
			ui.Text(func() string { return "i=" + strconv.Itoa(int(f.Inner())) }).Key("inner")
		})
	}, 1200, 400)
	tt.Frame()
	if !tt.HasText("g=32") {
		t.Fatalf("wide gutter missing: %q", tt.Texts())
	}
	wide := tt.Texts()
	tt.Resize(600, 400) // under PageNarrow: the gutters shrink
	tt.Frame()
	if !tt.HasText("g=24") {
		t.Errorf("the gutter did not follow the narrower window: %q (was %q)", tt.Texts(), wide)
	}
	for _, s := range tt.Texts() {
		for _, old := range wide {
			if len(s) > 2 && s[:2] == "w=" && s == old {
				t.Errorf("Width did not follow the resize: %q", s)
			}
		}
	}
}
