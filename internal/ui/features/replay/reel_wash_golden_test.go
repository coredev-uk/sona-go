package replay

import (
	"testing"

	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// The backgrounds' goldens: each treatment alone, at 1280×720, without the
// page's words, on the reel's dark stage, with the fixture's made-up covers
// and pictures decoded. Reduced motion holds them still (no fade, no
// drift). `go test ./internal/ui/features/replay -run 'TestGoldenReelWash'
// -update` accepts a change on purpose.

// washGolden draws the background of 2025's page of kind k.
func washGolden(t *testing.T, k pageKind, name string) {
	t.Helper()
	reducedMotion(t)
	wr := newWashRig(t, 1280, 720, reelPages)
	wr.show(t, k)
	wr.settle()
	uitest.Golden(t, wr.tt.Image(), name)
}

// The top artist's portrait vast behind where its round picture stands,
// off the end edge, gone toward the words.
func TestGoldenReelWashBleed(t *testing.T) { washGolden(t, pageArtist, "reel-wash-bleed") }

// The year's top album covers as a staggered wall at the end side.
func TestGoldenReelWashWall(t *testing.T) { washGolden(t, pageYear, "reel-wash-wall") }

// The months' colours, a column for each month's number one in calendar
// order, under the scrim.
func TestGoldenReelWashFields(t *testing.T) { washGolden(t, pageMonths, "reel-wash-fields") }

// The year's top songs, one column running off the end edge.
func TestGoldenReelWashStrip(t *testing.T) { washGolden(t, pageSong, "reel-wash-strip") }

// The album's cover repeated behind where it stands, in fainter steps.
func TestGoldenReelWashEcho(t *testing.T) { washGolden(t, pageAlbum, "reel-wash-echo") }

// The songs played as a contact sheet beside the milestones.
func TestGoldenReelWashSheet(t *testing.T) { washGolden(t, pageMilestones, "reel-wash-sheet") }
