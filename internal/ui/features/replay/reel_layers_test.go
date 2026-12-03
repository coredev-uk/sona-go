package replay

import (
	"fmt"
	"image"
	"image/color"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/fixture"
)

// The stage of these tests: a 1280×720 window's page box.
var layerTestStage = layerStage{W: 1280, H: 720, S: 720.0 / reelRefH}

// layerCovers is n made-up covers from the fixture's CDN, round when
// round.
func layerCovers(n int, round bool) []layerItem {
	items := make([]layerItem, n)
	for i := range items {
		items[i] = layerItem{Pic: &reelPic{Src: fixture.Template(i + 1), Round: round}}
	}
	return items
}

// layerFigures is n made-up figures.
func layerFigures(n int) []layerItem {
	items := make([]layerItem, n)
	for i := range items {
		items[i] = layerItem{Figure: fmt.Sprintf("%d,000", (i+1)*5)}
	}
	return items
}

// layerTestEnd is a page picture at the stage's end side.
func layerTestEnd(st layerStage) *layerEnd {
	r := ui.Rect{X: 820, Y: 180, W: 360, H: 360}
	if st.RTL {
		r.X = st.W - r.X - r.W
	}
	return &layerEnd{Pic: reelPic{Src: fixture.Template(40)}, Rect: r}
}

func TestReelLayerPlanIsDeterministic(t *testing.T) {
	spec := layerSpec{Items: layerCovers(9, false), End: layerTestEnd(layerTestStage)}
	a, b := layerPlan(layerTestStage, spec), layerPlan(layerTestStage, spec)
	if len(a) != 9 || !reflect.DeepEqual(a, b) {
		t.Fatalf("two plans of one spec differ:\n%+v\n%+v", a, b)
	}
	other := spec
	other.Items = append(layerCovers(8, false), layerItem{Pic: &reelPic{Src: fixture.Template(77)}})
	if reflect.DeepEqual(a, layerPlan(layerTestStage, other)) {
		t.Fatal("different material was laid out the same way")
	}
}

func TestReelLayerPlanIsCapped(t *testing.T) {
	for _, ordered := range []bool{false, true} {
		got := layerPlan(layerTestStage, layerSpec{Items: layerCovers(30, false), Ordered: ordered})
		if len(got) != layerCap {
			t.Fatalf("ordered %v: %d pieces, want %d", ordered, len(got), layerCap)
		}
	}
	// layersOf caps what it gathers too.
	sum := yearSummary()
	for i := range sum.Charts {
		if sum.Charts[i].Kind == services.ReplayArtists {
			sum.Charts[i].Entries = entries(1, 30, artistItem, 4120, 0)
		}
	}
	spec := layersOf(reelInput{Reel: yearReel(), Summary: &sum}, reelPage{Kind: pageArtist})
	if len(spec.Items) > layerCap {
		t.Fatalf("the artist's page gathered %d pieces", len(spec.Items))
	}
}

func TestReelLayerPlanStaysOnStageClearOfTheEndPicture(t *testing.T) {
	st := layerTestStage
	spec := layerSpec{Items: layerCovers(12, false), End: layerTestEnd(st)}
	plan := layerPlan(st, spec)
	end := spec.End.Rect
	for _, p := range plan {
		if p.x < 0 || p.y < 0 || p.x+p.w > st.W || p.y+p.h > st.H {
			t.Errorf("piece %d at %v,%v %vx%v leaves the stage", p.item, p.x, p.y, p.w, p.h)
		}
		if p.depth == 2 && overlap(ui.Rect{X: p.x, Y: p.y, W: p.w, H: p.h}, end) > 0.5*p.w*p.h {
			t.Errorf("near piece %d covers the end picture", p.item)
		}
	}
	for i := 1; i < len(plan); i++ {
		if plan[i].depth < plan[i-1].depth {
			t.Fatal("pieces are not built far to near")
		}
	}
}

func TestReelLayerDepthsAreLargerAndFasterNearer(t *testing.T) {
	for d := 1; d < len(layerDepths); d++ {
		n, f := layerDepths[d], layerDepths[d-1]
		if n.art <= f.art || n.figure <= f.figure || n.in <= f.in || n.out <= f.out || n.fade >= f.fade {
			t.Fatalf("layer %d is not larger, faster and brighter than layer %d: %+v %+v", d, d-1, n, f)
		}
	}
}

// Under RTL the layout is the mirror image: the same boxes measured from
// the other edge, and every move the other way along X.
func TestReelLayerPlanMirrorsUnderRTL(t *testing.T) {
	ltr, rtl := layerTestStage, layerTestStage
	rtl.RTL = true
	for _, ordered := range []bool{false, true} {
		a := layerPlan(ltr, layerSpec{Items: layerCovers(10, true), Ordered: ordered, End: layerTestEnd(ltr)})
		b := layerPlan(rtl, layerSpec{Items: layerCovers(10, true), Ordered: ordered, End: layerTestEnd(rtl)})
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("ordered %v: the RTL plan is not the LTR one read from the other edge", ordered)
		}
		ease := theme.Current().Motion["climb"].Ease
		for _, p := range a {
			for _, clk := range []layerClock{{First: true}, {Since: 100 * time.Millisecond}, {Since: layerClearAt}} {
				pl, _ := p.pose(ltr, clk, ease)
				pr, _ := p.pose(rtl, clk, ease)
				if pr.X != -pl.X || pr.Y != pl.Y || pr.Fade != pl.Fade {
					t.Fatalf("piece %d at %v: RTL pose %+v, LTR %+v", p.item, clk.Since, pr, pl)
				}
			}
		}
	}
	// The hero comes from the end side in either direction.
	if heroFromX(ltr) <= 0 || heroFromX(rtl) != -heroFromX(ltr) {
		t.Fatal("the hero does not come from the end side")
	}
}

// heroFromX is how far toward the end edge the hero starts.
func heroFromX(st layerStage) float32 {
	x := round32(32 * st.S)
	if st.RTL {
		x = -x
	}
	return x
}

func TestReelLayerOrderedSweepsInReadingOrder(t *testing.T) {
	spec := layerSpec{Items: layerCovers(12, true), Ordered: true}
	plan := layerPlan(layerTestStage, spec)
	byItem := make([]layerPiece, len(plan))
	for _, p := range plan {
		byItem[p.item] = p
	}
	for i, p := range byItem {
		if p.from.X >= 0 || p.out.X <= 0 {
			t.Fatalf("month %d does not travel in the reading direction: from %+v out %+v", i, p.from, p.out)
		}
		if i == 0 {
			continue
		}
		q := byItem[i-1]
		if p.x+p.w/2 <= q.x+q.w/2 || p.deal <= q.deal || p.clear < q.clear {
			t.Fatalf("month %d does not follow month %d", i, i-1)
		}
	}
}

func TestReelLayerEndsBeforeTheWords(t *testing.T) {
	ease := theme.Current().Motion["climb"].Ease
	for _, spec := range []layerSpec{
		{Items: layerCovers(12, false)},
		{Items: layerCovers(12, true), Ordered: true},
		{Items: layerFigures(5)},
		{Items: layerCovers(2, false)},
	} {
		for _, p := range layerPlan(layerTestStage, spec) {
			if p.deal >= layerClearAt {
				t.Fatalf("piece %d is dealt at %v, after the clearing", p.item, p.deal)
			}
			for since := layerClearAt; since < shiftFor; since += 50 * time.Millisecond {
				pose, a := p.pose(layerTestStage, layerClock{Since: since}, ease)
				if pose.Fade != 1 || since+a.Delay+a.Duration > shiftFor {
					t.Fatalf("piece %d cleared at %v ends at %v, past %v", p.item, since, since+a.Delay+a.Duration, shiftFor)
				}
			}
		}
	}
	if heroAt+heroFor > shiftFor {
		t.Fatal("the hero settles after the transition")
	}
}

func TestReelLayerEmptyAndTinySpecs(t *testing.T) {
	st := layerTestStage
	if got := layerPlan(st, layerSpec{}); got != nil {
		t.Fatalf("an empty spec planned %d pieces", len(got))
	}
	if got := layerPlan(st, layerSpec{Items: layerCovers(2, false), End: layerTestEnd(st)}); got != nil {
		t.Fatal("two pieces and an end picture did more than settle the picture")
	}
	if got := layerPlan(layerStage{}, layerSpec{Items: layerCovers(5, false)}); got != nil {
		t.Fatal("a stage of no size planned pieces")
	}
	for n := 1; n <= 2; n++ {
		plan := layerPlan(st, layerSpec{Items: layerFigures(n)})
		if len(plan) != n {
			t.Fatalf("%d figures planned %d pieces", n, len(plan))
		}
		var lo, hi float32 = st.W, 0
		for _, p := range plan {
			if p.from.X != 0 || p.out.X != 0 || p.fade != 0 {
				t.Fatalf("a small settle moves sideways or stands faded: %+v", p)
			}
			lo, hi = min(lo, p.x), max(hi, p.x+p.w)
		}
		if d := (lo + hi) - st.W; d < -2 || d > 2 {
			t.Fatalf("%d pieces are not centred: %v to %v", n, lo, hi)
		}
	}
}

func TestReelLayersOfPages(t *testing.T) {
	rl, sum := yearReel(), yearSummary()
	in := reelInput{Reel: rl, Summary: &sum}
	pic := &pagePicture{Pic: reelPic{Src: artOf(rl.Album.Entry.Item, true)}}

	months := layersOf(in, reelPage{Kind: pageMonths})
	if !months.Ordered || len(months.Items) != 12 {
		t.Fatalf("months: ordered %v, %d items", months.Ordered, len(months.Items))
	}
	if aug := months.Items[7]; aug.Pic == nil || aug.Pic.Src != "" || !aug.Pic.Round {
		t.Fatalf("August, with no artist, is %+v, want an empty disc", aug)
	}
	if jan := months.Items[0]; jan.Pic == nil || jan.Pic.Src != artOf(artistItem(1), true) {
		t.Fatal("January is not its artist")
	}

	album := layersOf(in, reelPage{Kind: pageAlbum, Picture: pic})
	if n := len(album.Items); n < 3 || album.Items[n-1].Pic.Src != pic.Pic.Src {
		t.Fatal("the album's covers do not end on its own")
	}
	if album.End == nil || album.End.Pic != pic.Pic || album.End.Rect != (ui.Rect{}) {
		t.Fatalf("the album's end is %+v", album.End)
	}

	artist := layersOf(in, reelPage{Kind: pageArtist})
	if len(artist.Items) == 0 || !artist.Items[0].Pic.Round || artist.Items[0].Pic.Src != artOf(rl.Artist.Entry.Item, true) {
		t.Fatal("the artist's page does not lead with the artist's round picture")
	}

	miles := layersOf(in, reelPage{Kind: pageMilestones, Ladders: []ladder{
		{Kind: services.ReplayMilestoneMinutes, Values: []int{10000, 50000}},
		{Kind: services.ReplayMilestoneSongs, Values: []int{1000}},
	}})
	var figs []string
	for _, it := range miles.Items {
		if it.Pic != nil {
			t.Fatal("a milestone came as a picture")
		}
		figs = append(figs, it.Figure)
	}
	if !reflect.DeepEqual(figs, []string{"50,000", "1,000", "10,000"}) {
		t.Fatalf("milestone figures %q", figs)
	}

	for _, k := range []pageKind{pageWelcome, pageYear, pageSong, pageThree} {
		spec := layersOf(in, reelPage{Kind: k})
		seen := map[string]bool{}
		for _, it := range spec.Items {
			if it.Pic == nil || it.Pic.Src == "" || seen[it.Pic.Src] {
				t.Fatalf("page %d: a missing or repeated picture in %+v", k, spec.Items)
			}
			seen[it.Pic.Src] = true
		}
		if len(spec.Items) < 3 {
			t.Fatalf("page %d: only %d pieces", k, len(spec.Items))
		}
	}
	// The year in three leads with its pictures; two of them sharing a cover
	// (a song from its album) is one piece, and the charts' next places fill
	// the scene.
	three := []threeCard{{Item: artistItem(1)}, {Item: songItem(3)}, {Item: albumItem(3)}}
	spec := layersOf(in, reelPage{Kind: pageThree, Three: three})
	if len(spec.Items) < 3 || len(spec.Items) > threeCap {
		t.Fatalf("the year in three moves %d pieces", len(spec.Items))
	}
	if spec.Items[0].Pic.Src != artOf(three[0].Item, true) || !spec.Items[0].Pic.Round || spec.Items[1].Pic.Src != artOf(three[1].Item, true) {
		t.Fatal("the year in three does not lead with its pictures")
	}
	// Without the summary the reel's own months stand in.
	if spec := layersOf(reelInput{Reel: rl}, reelPage{Kind: pageSong}); len(spec.Items) == 0 {
		t.Fatal("no material for the song without the summary")
	}
	if spec := layersOf(reelInput{}, reelPage{Kind: pageAlbum}); len(spec.Items) != 0 || spec.End != nil {
		t.Fatal("nothing to tell still gathered material")
	}
}

// layerRig runs a transition in a Tester over the stage: the ground, the
// page's picture at End.Rect when hero (a flat box posed by heroPose, or
// its cover when heroArt), the layers, and the prefetch of ahead.
type layerRig struct {
	t       *testing.T
	h       *uitest.Harness
	tt      *uitest.Session
	r       *replay
	st      layerStage
	spec    layerSpec
	ahead   layerSpec
	hero    bool
	heroArt bool
	on      bool
	first   bool
	start   time.Time
	// builds is when each build of the stage came, from the transition's
	// start (all at 0 before it begins).
	builds []time.Duration
}

// heroInk is the flat colour of the test's page picture.
var heroInk = ui.RGB(230, 40, 120)

func newLayerRig(t *testing.T, st layerStage, spec layerSpec) *layerRig {
	t.Helper()
	h := uitest.New(t, uitest.Empty())
	lr := &layerRig{t: t, h: h, r: newReplay(h.Env, newFake()), st: st, spec: spec}
	lr.tt = h.Tester(t, func(c *ui.Context) {
		theme.Scope(theme.TokensFor(true).Color, func() {
			ui.Box(c.Key("stage")).Fill().Background(theme.C("ground")).Children(func() {
				if lr.on {
					lr.builds = append(lr.builds, c.Now().Sub(lr.start))
				}
				if len(lr.ahead.Items) > 0 {
					lr.r.layerPrefetch(c, lr.st, lr.ahead)
				}
				if !lr.on {
					return
				}
				clk := layerClock{Since: c.Now().Sub(lr.start), First: lr.first}
				lr.first = false
				if e := lr.spec.End; lr.hero && e != nil {
					var el ui.Element
					if lr.heroArt {
						el = kit.Artwork(c.Key("hero"), lr.r.env.Art, e.Pic.Src, e.Rect.W, layerArtOpts(e.Pic))
					} else {
						el = ui.Box(c.Key("hero")).Width(e.Rect.W).Height(e.Rect.H).Background(heroInk)
					}
					heroPose(el.Absolute().Left(e.Rect.X).Top(e.Rect.Y), lr.st, clk)
				}
				lr.r.layers(c, lr.st, lr.spec, clk)
			})
		})
	}, int(st.W), int(st.H))
	lr.tt.Frame()
	return lr
}

// begin starts the transition: the next build is its first.
func (lr *layerRig) begin() {
	lr.on, lr.first, lr.start, lr.builds = true, true, lr.tt.Now(), nil
	lr.tt.Frame()
}

// at advances the clock to d after the transition began.
func (lr *layerRig) at(d time.Duration) {
	lr.tt.Advance(lr.start.Add(d).Sub(lr.tt.Now()))
}

func sameImage(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}

func nearRGB(c color.RGBA, w ui.Color) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c.R, w.R) <= 3 && d(c.G, w.G) <= 3 && d(c.B, w.B) <= 3
}

// A transition builds at its phases only, never while its pieces move, and
// leaves nothing.
//
// Tester.Frame runs frames at a clock that stands still until the view asks
// for no more, up to 20, and builds the view in every one of them: while
// anything's pose moves, that is 20 builds at one instant, which a window
// does not do (it paints a moving pose without building, as Advance does
// here). A lone box with a moving pose and nothing of the reel builds 20
// times in one Frame and none in an Advance across its motion. So the
// builds that count are when they come: the first, at 0 (begin's Frame,
// where the next build that sets the pieces moving comes at the same
// instant), then one at layerClearAt and one at shiftFor, and nothing while
// the clock runs between them.
func TestReelLayerBuildsAtPhasesAndLeavesNothing(t *testing.T) {
	lr := newLayerRig(t, layerTestStage, layerSpec{Items: layerFigures(9)})
	blank := lr.tt.Image()
	blankPix := image.NewRGBA(blank.Rect)
	copy(blankPix.Pix, blank.Pix)

	lr.begin()
	for _, at := range lr.builds {
		if at != 0 {
			t.Fatalf("the first build and the one it asked for came at %v", lr.builds)
		}
	}
	if len(lr.builds) < 2 {
		t.Fatal("the first build did not ask for the one that sets the pieces moving")
	}
	began := len(lr.builds)
	lr.at(500 * time.Millisecond)
	if sameImage(lr.tt.Image(), blankPix) {
		t.Fatal("nothing shows mid-transition")
	}
	lr.at(shiftFor + 100*time.Millisecond)
	if got, want := lr.builds[began:], []time.Duration{layerClearAt, shiftFor}; !reflect.DeepEqual(got, want) {
		t.Fatalf("while the clock ran the transition built at %v, want %v", got, want)
	}
	if !sameImage(lr.tt.Image(), blankPix) {
		t.Fatal("something of the transition remains after shiftFor")
	}
	n := len(lr.builds)
	lr.at(3 * time.Second)
	if len(lr.builds) != n {
		t.Fatalf("the stage built %d times after the transition", len(lr.builds)-n)
	}
}

// The page's picture comes in from the side and stands exactly at its
// Rect once the transition is over, in either direction.
func TestReelLayerHeroSettlesAtItsRect(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		st := layerTestStage
		st.RTL = rtl
		spec := layerSpec{Items: layerFigures(6), End: layerTestEnd(st)}
		lr := newLayerRig(t, st, spec)
		lr.hero = true
		lr.begin()
		e := spec.End.Rect
		in := func(x, y float32) color.RGBA { return lr.tt.Image().RGBAAt(int(x), int(y)) }
		if nearRGB(in(e.X+e.W/2, e.Y+e.H/2), heroInk) {
			t.Fatalf("rtl %v: the picture shows on the first build", rtl)
		}
		lr.at(shiftFor)
		lr.tt.Frame()
		for _, pt := range [][2]float32{{e.X + 1, e.Y + 1}, {e.X + e.W - 2, e.Y + 1}, {e.X + 1, e.Y + e.H - 2}, {e.X + e.W - 2, e.Y + e.H - 2}} {
			if c := in(pt[0], pt[1]); !nearRGB(c, heroInk) {
				t.Fatalf("rtl %v: %v inside the Rect is %v", rtl, pt, c)
			}
		}
		for _, pt := range [][2]float32{{e.X - 2, e.Y + e.H/2}, {e.X + e.W + 1, e.Y + e.H/2}, {e.X + e.W/2, e.Y - 2}, {e.X + e.W/2, e.Y + e.H + 1}} {
			if c := in(pt[0], pt[1]); nearRGB(c, heroInk) {
				t.Fatalf("rtl %v: %v outside the Rect shows the picture", rtl, pt)
			}
		}
	}
}

// The next page's covers are asked for once each, at the size the
// transition shows them: showing them asks for nothing more.
func TestReelLayerPrefetchAsksOnce(t *testing.T) {
	spec := layerSpec{Items: layerCovers(9, false)}
	lr := newLayerRig(t, layerTestStage, spec)
	lr.ahead = spec
	want := len(layerPlan(layerTestStage, spec))
	lr.tt.Until("the prefetched covers", func() bool { return lr.h.Covers.Hits() >= want })
	for range 5 {
		lr.tt.Drain()
	}
	if got := lr.h.Covers.Hits(); got != want {
		t.Fatalf("the prefetch asked for %d covers, want %d", got, want)
	}
	lr.begin()
	lr.at(400 * time.Millisecond)
	lr.h.Main.Drain()
	lr.at(shiftFor + 100*time.Millisecond)
	lr.h.Main.Drain()
	if got := lr.h.Covers.Hits(); got != want {
		t.Fatalf("showing the transition asked for %d more covers", got-want)
	}
}
