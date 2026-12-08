package replay

import (
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// The layered artwork's goldens: one frame of a transition at 1280×720,
// on the reel's dark stage, with the fixture's made-up covers decoded
// before it begins (as layerPrefetch has them a page ahead).

// layerGolden runs spec's transition to since and returns its frame.
func layerGolden(t *testing.T, spec layerSpec, since time.Duration) *layerRig {
	t.Helper()
	lr := newLayerRig(t, layerTestStage, spec)
	lr.hero, lr.heroArt = true, true
	lr.ahead = spec
	lr.askAhead()
	want := len(layerPlan(layerTestStage, spec))
	if spec.End != nil {
		want++
	}
	lr.tt.Until("the covers a page ahead", func() bool {
		return lr.h.Covers.Hits() >= want && lr.h.Env.Art.Pending() == 0 && !lr.h.Main.Pending()
	})
	lr.tt.Drain()
	lr.begin()
	lr.at(since)
	return lr
}

// Covers dealt from the album's place, mid-way: three depths, the near
// ones larger and whole, the far ones smaller and dimmer, clear of the
// album's cover, which is on its way in.
func TestGoldenReelLayerScatter(t *testing.T) {
	spec := layerSpec{Items: layerCovers(11, false), End: layerTestEnd(layerTestStage)}
	uitest.Golden(t, layerGolden(t, spec, 560*time.Millisecond).tt.Image(), "reel-layers-scatter")
}

// The twelve months sweeping in calendar order, the later ones still
// arriving from the start edge.
func TestGoldenReelLayerMonths(t *testing.T) {
	spec := layerSpec{Items: layerCovers(12, true), Ordered: true}
	uitest.Golden(t, layerGolden(t, spec, 480*time.Millisecond).tt.Image(), "reel-layers-months")
}
