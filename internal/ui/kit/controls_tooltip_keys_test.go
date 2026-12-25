package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

func TestButtonTipShowsItsKeysAsKeycaps(t *testing.T) {
	tt := controlsTester(t, 300, 120, func() {
		Button("", ButtonOpts{Icon: "play", Variant: Ghost, A11yLabel: "Play", Keys: []string{"Ctrl+ArrowRight", "N"}})
		Button("", ButtonOpts{Icon: "pause", Variant: Ghost, A11yLabel: "Pause"})
	})
	r := controlsFind(t, tt, "Play")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	// Only the first chord is drawn, one cap per key.
	for _, w := range []string{"Play", "Ctrl", "→"} {
		if !tt.HasText(w) {
			t.Errorf("the tip lacks %q: %q", w, tt.Texts())
		}
	}
	if tt.HasText("N") {
		t.Errorf("the second chord is drawn: %q", tt.Texts())
	}
	// Assistive technology reads the chord as part of the button's
	// description. MyGo 1.0 describes a tipped element by its tip, so the
	// description starts with the tip's text ("Play, Ctrl+Right Arrow").
	tr := access.Read(t, tt)
	if n, ok := tr.Find(ui.RoleButton, "Play"); !ok || n.Description != "Play, Ctrl+Right Arrow" {
		t.Errorf("description %q (found %v)", n.Description, ok)
	}
	// With no chord to tell, a tip that is the name is not read after it.
	if n, ok := tr.Find(ui.RoleButton, "Pause"); !ok || n.Description != "" {
		t.Errorf("a button with no keys has the description %q (found %v), want none", n.Description, ok)
	}
}

func TestTooltipKeysWithNoChordsIsAPlainTooltip(t *testing.T) {
	tt := controlsTester(t, 300, 120, func() {
		Tooltip(ui.Box().Style(style.Width(30), style.Height(30)).Focusable().Label("Thing"), "Does a thing")
	})
	r := controlsFind(t, tt, "Thing")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	if !tt.HasText("Does a thing") {
		t.Errorf("no tip: %q", tt.Texts())
	}
}

func TestOnAirProgrammeFindsTheSlotAtNow(t *testing.T) {
	sched := []services.StationEvent{{ID: "a", StartMs: 100, EndMs: 200}, {ID: "b", StartMs: 200, EndMs: 300}}
	for _, c := range []struct {
		now  int64
		want string
	}{{100, "a"}, {199, "a"}, {200, "b"}, {300, ""}, {99, ""}} {
		got, ok := OnAirProgramme(sched, c.now)
		if ok != (c.want != "") || got.ID != c.want {
			t.Errorf("at %d: %q %v, want %q", c.now, got.ID, ok, c.want)
		}
	}
	if _, ok := OnAirProgramme(nil, 1); ok {
		t.Error("no schedule has nothing on air")
	}
}

func TestStationKeyIsTheRadioPagesKey(t *testing.T) {
	if got := StationKey("ra.1"); len(got) != 3 || got[0] != "radio" || got[1] != "station" || got[2] != "ra.1" {
		t.Errorf("key %v", got)
	}
}

func TestTooltipShowsAfterTheThemesDelay(t *testing.T) {
	tt := controlsTester(t, 300, 120, func() {
		Tooltip(ui.Box().Style(style.Width(30), style.Height(30)).Focusable().Label("Thing"), "Does a thing")
	})
	r := controlsFind(t, tt, "Thing")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(350 * time.Millisecond)
	if tt.HasText("Does a thing") {
		t.Errorf("the tip shows at 350 ms: %q", tt.Texts())
	}
	tt.Advance(50 * time.Millisecond)
	if !tt.HasText("Does a thing") {
		t.Errorf("no tip at 400 ms: %q", tt.Texts())
	}
}

// VoiceOver reads a description after the name, as the hint: a tip the name
// already says would be heard twice ("Play OK Computer, button … Play").
func TestATipTheNameAlreadySaysIsNoDescription(t *testing.T) {
	tt := controlsTester(t, 400, 120, func() {
		Button("", ButtonOpts{Icon: "play", Variant: Ghost, A11yLabel: "Play OK Computer", Tip: "Play"})
		Button("", ButtonOpts{Icon: "star", Variant: Ghost, A11yLabel: "Undo favourite for OK Computer", Tip: "Undo favourite"})
		Button("", ButtonOpts{Icon: "plus", Variant: Ghost, A11yLabel: "Add", Tip: "Adds it to your library"})
	})
	tr := access.Read(t, tt)
	for _, name := range []string{"Play OK Computer", "Undo favourite for OK Computer"} {
		if n := tr.MustFind(t, ui.RoleButton, name); n.Description != "" {
			t.Errorf("%q is described %q", name, n.Description)
		}
	}
	if n := tr.MustFind(t, ui.RoleButton, "Add"); n.Description != "Adds it to your library" {
		t.Errorf("a tip that says more is described %q", n.Description)
	}
	// The tip itself still shows.
	r := controlsFind(t, tt, "Play OK Computer")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	if !tt.HasText("Play") {
		t.Errorf("no tip under the pointer: %q", tt.Texts())
	}
}
