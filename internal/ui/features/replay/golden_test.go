package replay

import (
	"testing"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// goldenPage draws the page at start over the invented data at the reference
// window size. `go test ./internal/ui/features/replay -update` accepts a
// change on purpose.
func goldenPage(t *testing.T, start string, w, h int, dark bool, opts ...rigOpt) *rig {
	t.Helper()
	if err := theme.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	r := newRig(t, start, w, h, opts...)
	if dark {
		theme.SetMode(theme.ModeDark)
		t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	}
	return r
}

func loaded(t *testing.T, dark bool) *rig {
	return loadedAt(t, 1132, 3120, dark)
}

// loadedAt is the loaded page in a window w wide: the A-side, the song
// columns, the tiles and the pair follow the width.
func loadedAt(t *testing.T, w, h int, dark bool) *rig {
	r := goldenPage(t, "/replay?period=year-2025", w, h, dark)
	r.until("the page", "Top Artists", "Milestones")
	r.covers()
	return r
}

func TestGoldenLoadedLight(t *testing.T) {
	uitest.Golden(t, loaded(t, false).tt.Image(), "loaded-light")
}

func TestGoldenLoadedDark(t *testing.T) {
	uitest.Golden(t, loaded(t, true).tt.Image(), "loaded-dark")
}

// A tiled window: the lead over the running order, one column of songs,
// three tiles a row (nine shown, so no tile stands alone on the last row),
// the playlists over the stations.
func TestGoldenLoadedNarrowLight(t *testing.T) {
	uitest.Golden(t, loadedAt(t, 720, 4440, false).tt.Image(), "loaded-narrow-light")
}

func TestGoldenLoadedNarrowDark(t *testing.T) {
	uitest.Golden(t, loadedAt(t, 720, 4440, true).tt.Image(), "loaded-narrow-dark")
}

func loading(t *testing.T, dark bool) *rig {
	r := goldenPage(t, "/replay?period=year-2025", 1132, 900, dark, withAPI(func(f *fakeAPI) { f.hold = make(chan struct{}) }))
	r.until("the title line", "Replay", "2024")
	r.tt.Settle()
	return r
}

func TestGoldenLoadingLight(t *testing.T) {
	uitest.Golden(t, loading(t, false).tt.Image(), "loading-light")
}

func TestGoldenLoadingDark(t *testing.T) {
	uitest.Golden(t, loading(t, true).tt.Image(), "loading-dark")
}

func note(t *testing.T, dark bool) *rig {
	r := goldenPage(t, "/replay?period=month-2025-11", 1132, 520, dark)
	r.until("the note", "No Replay for November 2025", "Check back in early December.")
	r.tt.Settle()
	return r
}

func TestGoldenNoteLight(t *testing.T) {
	uitest.Golden(t, note(t, false).tt.Image(), "note-light")
}

func TestGoldenNoteDark(t *testing.T) {
	uitest.Golden(t, note(t, true).tt.Image(), "note-dark")
}
