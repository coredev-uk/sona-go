package replay

import (
	"fmt"
	"image"
	"image/color"
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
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
			for _, since := range []time.Duration{0, 100 * time.Millisecond, layerClearAt} {
				pl := p.poseAt(ltr, since, ease)
				pr := p.poseAt(rtl, since, ease)
				if pr.X != -pl.X || pr.Y != pl.Y || pr.Fade != pl.Fade {
					t.Fatalf("piece %d at %v: RTL pose %+v, LTR %+v", p.item, since, pr, pl)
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
			x, y, fade := p.keyframes(layerTestStage, ease)
			for _, frames := range [][]ui.Keyframe{x, y, fade} {
				if end := frames[len(frames)-1]; end.At > shiftFor {
					t.Fatalf("piece %d clears until %v, past %v", p.item, end.At, shiftFor)
				}
			}
			if end := fade[len(fade)-1]; end.Value != 1 || p.poseAt(layerTestStage, shiftFor, ease).Fade != 1 {
				t.Fatalf("piece %d is not gone at %v", p.item, shiftFor)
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
	ctx     *ui.Context
	st      layerStage
	spec    layerSpec
	ahead   layerSpec
	hero    bool
	heroArt bool
	on      *ui.Signal[bool]
	asked   *ui.Signal[bool]
	start   time.Time
}

// heroInk is the flat colour of the test's page picture.
var heroInk = s.RGB(230, 40, 120)

func newLayerRig(t *testing.T, st layerStage, spec layerSpec) *layerRig {
	t.Helper()
	h := uitest.New(t, uitest.Empty())
	lr := &layerRig{t: t, h: h, r: newReplay(h.Env, newFake()), st: st, spec: spec, on: ui.NewSignal(false), asked: ui.NewSignal(false)}
	lr.tt = h.Tester(t, func() {
		c := ui.Current()
		lr.ctx = c
		theme.Scope(theme.TokensFor(true).Color, func() {
			ui.Box().Key("stage").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.C("ground"))).Children(func() {
				ui.Show(lr.asked, theme.Keep(func() { lr.r.layerPrefetch(lr.st, lr.ahead) }))
				ui.Show(lr.on, theme.Keep(func() {
					clk := layerClock{Since: c.Now().Sub(lr.start)}
					if e := lr.spec.End; lr.hero && e != nil {
						var el ui.Element
						if lr.heroArt {
							el = kit.Artwork(lr.r.env.Art, e.Pic.Src, e.Rect.W, layerArtOpts(e.Pic)).Key("hero")
						} else {
							el = ui.Box().Key("hero").Style(s.Width(e.Rect.W), s.Height(e.Rect.H), s.Background(heroInk))
						}
						heroPose(el.Style(s.Position(s.Absolute), s.Left(e.Rect.X), s.Top(e.Rect.Y)), lr.st, clk)
					}
					lr.r.layers(lr.st, lr.spec, clk)
				}))
			})
		})
	}, int(st.W), int(st.H))
	lr.tt.Frame()
	return lr
}

// askAhead has the next page's covers asked for, as the deck does a page ahead.
func (lr *layerRig) askAhead() {
	lr.asked.Set(true)
	lr.tt.Frame()
}

// begin starts the transition: it is made now.
func (lr *layerRig) begin() {
	lr.start = lr.ctx.Now()
	lr.on.Set(true)
	lr.tt.Frame()
}

// at advances the clock to d after the transition began.
func (lr *layerRig) at(d time.Duration) {
	lr.tt.Advance(lr.start.Add(d).Sub(lr.ctx.Now()))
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

func nearRGB(c color.RGBA, w s.Color) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c.R, w.R) <= 3 && d(c.G, w.G) <= 3 && d(c.B, w.B) <= 3
}

// A transition is made once, whatever moves: its pieces move in frames that
// only paint (nothing is made, laid out or shaped while they move), and it
// leaves nothing once shiftFor has passed.
func TestReelLayerIsMadeOnceAndLeavesNothing(t *testing.T) {
	lr := newLayerRig(t, layerTestStage, layerSpec{Items: layerFigures(9)})
	blank := lr.tt.Image()
	blankPix := image.NewRGBA(blank.Rect)
	copy(blankPix.Pix, blank.Pix)

	lr.begin()
	lr.at(200 * time.Millisecond)
	made := lr.tt.Stats().Made
	lr.at(500 * time.Millisecond)
	if sameImage(lr.tt.Image(), blankPix) {
		t.Fatal("nothing shows mid-transition")
	}
	lr.at(layerClearAt - 50*time.Millisecond)
	if got := lr.tt.Stats().Made; got != made {
		t.Fatalf("pieces were made while they moved: %d nodes", got-made)
	}
	lr.at(shiftFor + 100*time.Millisecond)
	if !sameImage(lr.tt.Image(), blankPix) {
		t.Fatal("something of the transition remains after shiftFor")
	}
	lr.at(3 * time.Second)
	if lr.tt.Animating() || lr.tt.FrameRequested() {
		t.Fatal("the stage keeps asking for frames after the transition")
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
	lr.askAhead()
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
