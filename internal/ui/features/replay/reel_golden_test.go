package replay

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// The reel's goldens are drawn in the light theme: the reel is dark in both,
// so they show that too. Reduced motion holds each page (the deck waits for
// the visitor, pages cut and everything stands at once); the strip has gone
// by the time the picture settles, unless the deck is paused or has not
// started. `go test ./internal/ui/features/replay -run 'TestGoldenReel' -update`
// accepts a change on purpose.

// reelGolden draws the reel's page of kind k in a w×h window.
func reelGolden(t *testing.T, w, h int, k pageKind) *rig {
	t.Helper()
	reducedMotion(t)
	r := goldenPage(t, reelRoute2025, w, h, false)
	r.tt.SetFocused(true)
	r.until("the reel", "Get started")
	if k != pageWelcome {
		r.key(ui.KeyEnter)
		r.stepTo(k)
	}
	r.covers()
	return r
}

func TestGoldenReelWelcome(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageWelcome).tt.Image(), "reel-welcome")
}

func TestGoldenReelYear(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageYear).tt.Image(), "reel-year")
}

func TestGoldenReelArtist(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageArtist).tt.Image(), "reel-artist")
}

func TestGoldenReelMonths(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageMonths).tt.Image(), "reel-months")
}

func TestGoldenReelGuess(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageGuess).tt.Image(), "reel-guess")
}

func TestGoldenReelSong(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageSong).tt.Image(), "reel-song")
}

func TestGoldenReelAlbum(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageAlbum).tt.Image(), "reel-album")
}

func TestGoldenReelMilestones(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageMilestones).tt.Image(), "reel-milestones")
}

func TestGoldenReelThree(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1280, 720, pageThree).tt.Image(), "reel-three")
}

// A TV's window: the type and the pictures scale with the height.
func TestGoldenReelAt1080(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 1920, 1080, pageWelcome).tt.Image(), "reel-welcome-1080")
	uitest.Golden(t, reelGolden(t, 1920, 1080, pageYear).tt.Image(), "reel-year-1080")
}

// A narrow window: the paragraphs wrap shorter, the pictures stay on their
// lines.
func TestGoldenReelNarrow(t *testing.T) {
	uitest.Golden(t, reelGolden(t, 900, 600, pageWelcome).tt.Image(), "reel-welcome-900")
	uitest.Golden(t, reelGolden(t, 900, 600, pageYear).tt.Image(), "reel-year-900")
}

// Paused, the strip stays: the item, Previous, Resume, Next, the count and
// Close; the deck's control is labelled, never a second play disc.
func TestGoldenReelStrip(t *testing.T) {
	r := reelGolden(t, 1280, 720, pageAlbum)
	r.key(ui.KeySpace)
	r.covers()
	uitest.Golden(t, r.tt.Image(), "reel-strip")
}

func TestGoldenReelLoading(t *testing.T) {
	r := goldenPage(t, reelRoute2025, 1280, 720, false, withAPI(func(f *fakeAPI) { f.reelHold = make(chan struct{}) }))
	r.until("the loading reel", "Top Artists")
	r.tt.Until("the reel's layer", r.r.reelOpen)
	r.tt.Settle()
	uitest.Golden(t, r.tt.Image(), "reel-loading")
}
