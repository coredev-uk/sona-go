package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/features/player"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// hold presses key, sends n auto-repeats of it as a player holding it down
// does, and lets go.
func hold(tt *uitest.Session, mods ui.Modifiers, key ui.Key, n int) {
	tt.KeyPress(mods, key)
	for range n {
		tt.KeyRepeat(mods, key)
	}
	tt.KeyRelease(mods, key)
}

// A key held down repeats the shortcuts that step (seek, volume) and only
// presses the ones that toggle: holding Space pauses once, not pause and
// resume in turn. It runs the shell with the real player module.
func TestHeldKeysRepeatWhereAShortcutRepeatsAndPressOnceWhereItToggles(t *testing.T) {
	h := uitest.New(t)
	ctx := context.Background()
	lib := services.Service[services.LibraryService](h.Core)
	pb := services.Service[services.PlaybackService](h.Core)
	page, err := lib.Albums(ctx, "dateAdded", true, "", 0, 1)
	if err != nil || len(page.Items) == 0 {
		t.Fatalf("no fixture album: %v", err)
	}
	detail, err := lib.Album(ctx, page.Items[0].ID)
	if err != nil || len(detail.Tracks) == 0 {
		t.Fatalf("no tracks: %v", err)
	}
	var refs []services.TrackRef
	for _, s := range detail.Tracks {
		refs = append(refs, services.TrackRef{ID: s.ID, Source: s.Source})
	}
	if err := pb.PlayItems(ctx, refs, 0, services.PlayFrom{}); err != nil {
		t.Fatal(err)
	}

	a := newApp(Options{Core: h.Core, Bus: h.Bus, Art: h.Art, Now: h.Clock.Now, Poster: h.Main.Post}, []module.Factory{player.New})
	t.Cleanup(func() { a.env.Art.Close(); a.env.Art.Wait() })
	a.connect()
	tt := h.Tester(t, a.view, 1132, 800)
	tt.Until("the engine's start-up events", startedPlaying(a))
	count := func(prefix ...string) (n int) {
		for _, c := range h.Engine.Calls() {
			for _, p := range prefix {
				if strings.HasPrefix(c, p) {
					n++
				}
			}
		}
		return n
	}

	// Shift+Right seeks 10 s with the press and with every repeat. Each
	// reaches the engine before the next comes, as a held key's repeats are
	// tens of milliseconds apart: seeks and volume changes sent while one is
	// on its way collapse into the newest (kit.Transport).
	tt.KeyPress(ui.Shift, ui.KeyRight)
	tt.Until("a seek for the press", func() bool { return count("seek") >= 1 })
	for i := range 3 {
		tt.KeyRepeat(ui.Shift, ui.KeyRight)
		tt.Until("a seek for the repeat", func() bool { return count("seek") >= i+2 })
	}
	tt.KeyRelease(ui.Shift, ui.KeyRight)
	time.Sleep(50 * time.Millisecond)
	h.Main.Drain()
	if n := count("seek"); n != 4 {
		t.Errorf("Shift+Right held for three repeats sought %d times, want 4: %v", n, h.Engine.Calls())
	}

	// Ctrl+Down (Cmd+Down on macOS, platformKeys) lowers the volume with the
	// press and with every repeat, each before the next as above.
	before := count("volume")
	tt.KeyPress(ui.Cmd, ui.KeyDown)
	tt.Until("a volume for the press", func() bool { return count("volume")-before >= 1 })
	for i := range 2 {
		tt.KeyRepeat(ui.Cmd, ui.KeyDown)
		tt.Until("a volume for the repeat", func() bool { return count("volume")-before >= i+2 })
	}
	tt.KeyRelease(ui.Cmd, ui.KeyDown)

	// Space pauses once, and again resumes once, however long it is held.
	hold(tt, 0, ui.KeySpace, 3)
	tt.Until("Space to pause", func() bool { return count("pause") >= 1 })
	time.Sleep(50 * time.Millisecond)
	h.Main.Drain()
	if p, r := count("pause"), count("resume"); p != 1 || r != 0 {
		t.Fatalf("Space held for three repeats paused %d times and resumed %d: %v", p, r, h.Engine.Calls())
	}
	hold(tt, 0, ui.KeySpace, 3)
	tt.Until("Space to resume", func() bool { return count("resume") >= 1 })
	time.Sleep(50 * time.Millisecond)
	h.Main.Drain()
	if p, r := count("pause"), count("resume"); p != 1 || r != 1 {
		t.Errorf("Space held again: %d pauses and %d resumes, want 1 and 1: %v", p, r, h.Engine.Calls())
	}
}
