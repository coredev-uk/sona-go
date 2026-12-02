package replay

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// The reel's goldens are drawn in the light theme: the reel is dark in both,
// so they show that too. Reduced motion holds each slide (the deck waits for
// the visitor and everything stands at once); the strip has gone by the time
// the picture settles, unless the deck is paused.

// reelGolden draws the reel's slide-th slide (from 0) in a w×h window.
func reelGolden(t *testing.T, w, h, slide int) *rig {
	t.Helper()
	reducedMotion(t)
	r := goldenPage(t, reelRoute2025, w, h, false)
	r.tt.SetFocused(true)
	r.until("the reel", "143 minutes a day.")
	for range slide {
		r.tt.Key(0, ui.KeyRight)
		r.tt.Frame()
	}
	r.covers()
	return r
}

func TestGoldenReelYear(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, 0).tt.Image(), "reel-year")
}

func TestGoldenReelArtist(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, 1).tt.Image(), "reel-artist")
}

func TestGoldenReelMonths(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, 2).tt.Image(), "reel-months")
}

func TestGoldenReelGenres(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, 5).tt.Image(), "reel-genres")
}

func TestGoldenReelThree(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, 8).tt.Image(), "reel-three")
}

// A TV's window: the type and the picture scale with the height.
func TestGoldenReelSongAt1080(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1920, 1080, 3).tt.Image(), "reel-song-1080")
}

// Last year beside this one.
func TestGoldenReelCompare(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, 7).tt.Image(), "reel-compare")
}

// Paused, the strip stays: Previous, Play, Next, the count and Close.
func TestGoldenReelStrip(t *testing.T) {
	reducedMotion(t)
	r := goldenPage(t, reelRoute2025, 1280, 720, false)
	r.tt.SetFocused(true)
	r.until("the reel", "143 minutes a day.")
	r.tt.Key(0, ui.KeySpace)
	r.covers()
	uitest.Golden(t, r.tt.Image(), "reel-strip")
}

// On the top artist's, song's and album's slides the strip carries the item:
// the play disc where it plays, its name and its menu.
func TestGoldenReelAlbumStrip(t *testing.T) {
	r := reelGolden(t, 1280, 720, 4)
	r.tt.Key(0, ui.KeySpace)
	r.covers()
	uitest.Golden(t, r.tt.Image(), "reel-album-strip")
}

func TestGoldenReelLoading(t *testing.T) {
	r := goldenPage(t, reelRoute2025, 1280, 720, false, withAPI(func(f *fakeAPI) { f.reelHold = make(chan struct{}) }))
	r.until("the loading reel", "Top Artists")
	r.tt.Until("the reel's layer", r.r.reelOpen)
	r.tt.Settle()
	uitest.Golden(t, r.tt.Image(), "reel-loading")
}
