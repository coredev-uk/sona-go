package replay

import (
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Between pages the reel moves layered artwork for about a second and a
// half: the page's material (the year's top covers, the next artists'
// pictures, the months' artists in calendar order, the top songs' covers,
// the milestone figures, the year's three) in two or three depth layers
// that drift and settle, ending on the picture the page opens with
// (docs/design.md, "Highlight Reel"). Whole images only translate and fade
// (a cover clips its corners, so nothing that holds one scales). The
// covers are kit.Artwork elements, decoded once at their shown size off the
// main thread by the art loader (layerPrefetch asks ahead), posed with
// AnimatePose: a pose moves in frames that only paint, so the transition
// builds a handful of times (its first build, then once per phase,
// requested with Context.After) and never lays out or shapes per frame.
// The transition counts toward the page's time; the page's words enter
// after it (shiftFor). With reduced motion or Reduce effects there is
// none: the deck does not call layers, and pages cut.

// shiftFor is how long a transition runs from the page's arrival; the
// page's words begin to enter at its end.
const shiftFor = 1400 * time.Millisecond

// layerStage is the box the transition is built in, the page's box between
// the progress bars and the strip, in DIPs: W×H, s the window's height over
// reelRefH (sizes scale with it), and the reading direction.
type layerStage struct {
	W, H, S float32
	RTL     bool
}

// layerItem is one piece of a transition's material: a picture, or a
// figure set as type ("50,000") when Pic is nil.
type layerItem struct {
	Pic    *reelPic
	Figure string
}

// layerEnd is the picture a transition ends on: the page's own large
// picture, at Rect in the stage box (the deck builds it; heroPose poses it
// so it settles as the material leaves).
type layerEnd struct {
	Pic  reelPic
	Rect ui.Rect
}

// layerSpec is a transition: its material in the order it passes (Ordered:
// it sweeps in the reading direction in that order, the months in calendar
// order; else it is spread over the depth layers), and the picture it ends
// on (nil: the page's list or words take over at its end).
type layerSpec struct {
	Items   []layerItem
	Ordered bool
	End     *layerEnd
}

// layerClock is the transition's time from the deck's clock: Since the
// page arrived, and First on the page's first build (where every piece
// stands where it comes from, before the next build sets it moving).
type layerClock struct {
	Since time.Duration
	First bool
}

// layersOf is the transition into page p: its material from the reel and
// the summary.
//
// The picture it ends on is the page's own (p.Picture); its Rect is the
// deck's to set, since only the deck lays the page out. The material, at
// most layerCap pieces: the welcome's and the year's are the Replay
// playlist's cover and the year's top album covers; the artist's is that
// artist's picture among the next artists'; the months' are the twelve
// months' artists in calendar order (an empty disc for a month with none);
// the song's the top songs' covers; the album's the top albums' covers
// ending on its own; the milestones' the values reached, as figures; the
// last page's the three pictures, then the three charts' next places in
// turn (so a song sharing its album's cover leaves no gap, and three
// pictures alone do not make a thin scene), threeCap at most. Without the
// summary the reel's own months stand in for the charts.
func layersOf(in reelInput, p reelPage) layerSpec {
	var spec layerSpec
	if p.Picture != nil {
		spec.End = &layerEnd{Pic: p.Picture.Pic}
	}
	rl, sum := in.Reel, in.Summary
	var b layerBag
	switch p.Kind {
	case pageWelcome, pageYear:
		b.item(rl.Playlist)
		if b.chart(sum, services.ReplayAlbums, nil) == 0 {
			if rl.Album != nil {
				b.item(&rl.Album.Entry.Item)
			}
			b.months(rl.Months, func(m services.ReplayMonthTop) *services.Item { return m.Album })
		}
	case pageArtist:
		if rl.Artist != nil {
			b.item(&rl.Artist.Entry.Item)
		}
		if b.chart(sum, services.ReplayArtists, nil) == 0 {
			b.months(rl.Months, func(m services.ReplayMonthTop) *services.Item { return m.Artist })
		}
	case pageMonths:
		spec.Ordered = true
		b.calendar(p.Months, rl.Months)
	case pageSong:
		if rl.Song != nil {
			b.item(&rl.Song.Entry.Item)
		}
		if b.chart(sum, services.ReplaySongs, nil) == 0 {
			b.months(rl.Months, func(m services.ReplayMonthTop) *services.Item { return m.Song })
		}
	case pageAlbum:
		var own *services.Item
		if rl.Album != nil {
			own = &rl.Album.Entry.Item
		}
		// Room for its own at the end.
		b.limit = layerCap - 1
		if b.chart(sum, services.ReplayAlbums, own) == 0 {
			b.months(rl.Months, func(m services.ReplayMonthTop) *services.Item {
				if m.Album != nil && own != nil && m.Album.ID == own.ID {
					return nil
				}
				return m.Album
			})
		}
		b.limit = layerCap
		b.item(own)
	case pageMilestones:
		b.figures(p.Ladders, in)
	case pageThree:
		for i := range p.Three {
			b.item(&p.Three[i].Item)
		}
		if len(p.Three) == 0 {
			if rl.Artist != nil {
				b.item(&rl.Artist.Entry.Item)
			}
			if rl.Song != nil {
				b.item(&rl.Song.Entry.Item)
			}
			if rl.Album != nil {
				b.item(&rl.Album.Entry.Item)
			}
		}
		b.limit = threeCap
		b.runnersUp(sum, services.ReplayArtists, services.ReplaySongs, services.ReplayAlbums)
		b.limit = layerCap
	}
	spec.Items = b.items
	return spec
}

// layerCap is the most pieces a transition moves, so the scene stays light.
const layerCap = 12

// layerBag gathers a transition's material: at most limit pieces (layerCap
// when 0), each picture once.
type layerBag struct {
	items []layerItem
	seen  map[string]bool
	limit int
}

func (b *layerBag) full() bool {
	limit := b.limit
	if limit == 0 {
		limit = layerCap
	}
	return len(b.items) >= limit
}

// item adds it's picture, round for an artist; nothing when it has none or
// it is in already.
func (b *layerBag) item(it *services.Item) {
	if it == nil || b.full() {
		return
	}
	src := artOf(*it, true)
	if src == "" || b.seen[src] {
		return
	}
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	b.seen[src] = true
	b.items = append(b.items, layerItem{Pic: &reelPic{Src: src, Round: it.Kind == services.ItemArtist}})
}

// chart adds the summary's chart of kind, best first, leaving out skip; it
// returns how many places the chart has (0 without one).
func (b *layerBag) chart(sum *services.ReplaySummary, kind string, skip *services.Item) int {
	if sum == nil {
		return 0
	}
	ch := chartOf(*sum, kind)
	if ch == nil {
		return 0
	}
	for i := range ch.Entries {
		if it := &ch.Entries[i].Item; skip == nil || it.ID != skip.ID {
			b.item(it)
		}
	}
	return len(ch.Entries)
}

// threeCap is how many pieces the last page's transition moves: the
// year's three and their runners-up, fewer than the other pages' so the
// three stand out.
const threeCap = 9

// runnersUp adds the summary's charts of kinds a place at a time, in turn,
// until the bag is full or the charts run out.
func (b *layerBag) runnersUp(sum *services.ReplaySummary, kinds ...string) {
	if sum == nil {
		return
	}
	var charts []*services.ReplayChart
	for _, k := range kinds {
		if ch := chartOf(*sum, k); ch != nil {
			charts = append(charts, ch)
		}
	}
	for i := 0; !b.full(); i++ {
		more := false
		for _, ch := range charts {
			if i < len(ch.Entries) {
				b.item(&ch.Entries[i].Item)
				more = true
			}
		}
		if !more {
			return
		}
	}
}

// months adds each month's item of a kind, in calendar order.
func (b *layerBag) months(tops []services.ReplayMonthTop, of func(services.ReplayMonthTop) *services.Item) {
	for _, m := range tops {
		b.item(of(m))
	}
}

// calendar adds the twelve months' artists in calendar order, an empty
// round picture for a month with none: the page's months, else the reel's.
// An artist who led several months comes once for each.
func (b *layerBag) calendar(cells []monthCell, tops []services.ReplayMonthTop) {
	var by [12]*services.Item
	have := false
	for _, m := range cells {
		if m.Month >= 1 && m.Month <= 12 {
			by[m.Month-1], have = m.Artist, true
		}
	}
	if len(cells) == 0 {
		for _, m := range tops {
			if m.Month >= 1 && m.Month <= 12 {
				by[m.Month-1], have = m.Artist, true
			}
		}
	}
	if !have {
		return
	}
	for _, a := range by {
		pic := reelPic{Round: true}
		if a != nil {
			pic.Src = artOf(*a, true)
		}
		b.items = append(b.items, layerItem{Pic: &pic})
	}
}

// figures adds the milestones reached as figures, the highest of each kind
// first and the kinds in turn: the page's ladders, else the summary's or the
// reel's milestones.
func (b *layerBag) figures(ladders []ladder, in reelInput) {
	var lists [][]int
	for _, l := range ladders {
		vals := slices.Clone(l.Values)
		slices.Reverse(vals)
		lists = append(lists, vals)
	}
	if len(lists) == 0 {
		ms := in.Reel.Milestones
		if in.Summary != nil && len(in.Summary.Milestones) > 0 {
			ms = in.Summary.Milestones
		}
		byKind := map[string]int{}
		for _, m := range ms {
			if m.InProgress || m.Value <= 0 {
				continue
			}
			k, ok := byKind[m.Kind]
			if !ok {
				k = len(lists)
				byKind[m.Kind] = k
				lists = append(lists, nil)
			}
			lists[k] = append(lists[k], m.Value)
		}
		for _, l := range lists {
			slices.Sort(l)
			slices.Reverse(l)
		}
	}
	for i := 0; !b.full(); i++ {
		added := false
		for _, l := range lists {
			if i < len(l) && !b.full() {
				b.items = append(b.items, layerItem{Figure: i18n.FormatNumber(float64(l[i]))})
				added = true
			}
		}
		if !added {
			return
		}
	}
}

// The transition's timing, from the page's arrival. The pieces are dealt
// (far ones first, nearest last, or the months in calendar order), each
// arriving over layerDealFor with the exponential out curve, so it is still
// drifting when the clearing takes it on at layerClearAt: it travels on the
// way it came and fades over layerClearFor (the nearest leave first, or the
// months in order), done before shiftFor. The page's own picture settles
// from heroAt over heroFor, ending with the transition.
const (
	layerDealFor   = 900 * time.Millisecond
	layerDealStep  = 40 * time.Millisecond
	layerDealSpan  = 440 * time.Millisecond
	layerMonthStep = 50 * time.Millisecond
	layerClearAt   = 780 * time.Millisecond
	layerClearFor  = 500 * time.Millisecond
	layerClearStep = 15 * time.Millisecond
	layerClearSpan = 100 * time.Millisecond
	heroAt         = 520 * time.Millisecond
	heroFor        = 860 * time.Millisecond
)

// layerDepth is one depth layer, in DIPs at reelRefH: a picture's side and
// a figure's size, how far a piece travels as it is dealt and as it clears,
// and how far it is faded at rest. The nearer, the larger, the further it
// travels in the same time (faster) and the less it is faded.
type layerDepth struct {
	art, figure, in, out, fade float32
}

// layerDepths are the layers, far to near.
var layerDepths = [3]layerDepth{
	{art: 140, figure: 40, in: 70, out: 60, fade: 0.5},
	{art: 205, figure: 56, in: 130, out: 110, fade: 0.22},
	{art: 290, figure: 72, in: 210, out: 180},
}

// figureLH is a figure's line height, in ems (the stage's).
const figureLH = 1.05

// layerPiece is one piece of a transition as planned: spec.Items[item],
// in its depth layer (0 far, 2 near), its picture's side or its figure's
// size, its box in the stage as read from the start edge (x from the start
// in the reading direction), where it is dealt from and where it clears to
// as poses relative to that box (X toward the end edge), its fade at rest,
// and when it is dealt and clears (after layerClearAt).
type layerPiece struct {
	item        int
	it          layerItem
	depth       int
	size        float32
	x, y, w, h  float32
	from, out   ui.Pose
	fade        float32
	deal, clear time.Duration
}

// layerPlan lays spec out on the stage: the same spec and stage always give
// the same plan, seeded from the material, and the pieces in the order they
// are built (far first, so the near ones are on top). One or two pieces
// make a plain settle: side by side in the middle, rising into place and
// fading on; with a picture to end on they are left to it.
func layerPlan(st layerStage, spec layerSpec) []layerPiece {
	items := spec.Items[:min(len(spec.Items), layerCap)]
	if len(items) == 0 || st.W <= 0 || st.H <= 0 {
		return nil
	}
	var ps []layerPiece
	switch {
	case len(items) <= 2:
		if spec.End != nil {
			return nil
		}
		ps = settlePlan(st, items)
	case spec.Ordered:
		ps = sweepPlan(st, items, layerSeed(spec))
	default:
		ps = scatterPlan(st, items, spec.End, layerSeed(spec))
	}
	slices.SortStableFunc(ps, func(a, b layerPiece) int { return a.depth - b.depth })
	if !spec.Ordered && len(ps) > 2 {
		n := len(ps)
		deal := min(layerDealStep, layerDealSpan/time.Duration(n-1))
		clear := min(layerClearStep, layerClearSpan/time.Duration(n-1))
		for i := range ps {
			ps[i].deal, ps[i].clear = time.Duration(i)*deal, time.Duration(n-1-i)*clear
		}
	}
	return ps
}

// box is a piece's box for an item at depth d: a square picture, or a
// figure's line (its width estimated from its length, for placing it).
func (st layerStage) box(it layerItem, d int) (size, w, h float32) {
	if it.Pic != nil {
		size = round32(layerDepths[d].art * st.S)
		return size, size, size
	}
	size = round32(layerDepths[d].figure * st.S)
	return size, round32(float32(len([]rune(it.Figure))) * 0.6 * size), round32(size * figureLH)
}

// settlePlan is one or two pieces side by side in the middle of the stage,
// near and whole, rising a little into place.
func settlePlan(st layerStage, items []layerItem) []layerPiece {
	gap := round32(24 * st.S)
	ps := make([]layerPiece, len(items))
	var total float32
	for i, it := range items {
		ps[i] = layerPiece{item: i, it: it, depth: 2}
		ps[i].size, ps[i].w, ps[i].h = st.box(it, 2)
		total += ps[i].w
	}
	total += gap * float32(len(items)-1)
	x := round32((st.W - total) / 2)
	rise := round32(24 * st.S)
	for i := range ps {
		p := &ps[i]
		p.x, p.y = x, round32((st.H-p.h)/2)
		x += p.w + gap
		p.from = ui.Pose{Y: rise, Fade: 1}
		p.out = ui.Pose{Y: -rise / 2, Fade: 1}
		p.deal, p.clear = time.Duration(i)*layerMonthStep, time.Duration(i)*layerClearStep
	}
	return ps
}

// sweepPlan is ordered material across the stage in a row, in the reading
// direction: the depths alternate (near, far, mid) and stand on three lines,
// a little jittered, so the row is layered; each piece comes in from the
// start edge's side and goes on toward the end edge, one after another.
func sweepPlan(st layerStage, items []layerItem, seed uint64) []layerPiece {
	rnd := layerRand{s: seed}
	n := len(items)
	m := round32(24 * st.S)
	step := (st.W - 2*m) / float32(n)
	order := [3]int{2, 0, 1}
	fit := [3]float32{0.85, 1.15, 1.5}
	line := [3]float32{-0.17, 0.15, 0}
	clear := min(layerClearStep, layerClearSpan/time.Duration(max(n-1, 1)))
	ps := make([]layerPiece, n)
	for i, it := range items {
		d := order[i%3]
		p := layerPiece{item: i, it: it, depth: d}
		p.size, p.w, p.h = st.box(it, d)
		if it.Pic != nil {
			p.size = max(round32(min(p.size, fit[d]*step)), 1)
			p.w, p.h = p.size, p.size
		}
		cx := m + step*(float32(i)+0.5)
		cy := st.H*(0.5+line[d]) + (rnd.next()-0.5)*0.06*st.H
		p.x = round32(cx - p.w/2)
		p.y = round32(min(max(cy-p.h/2, 0), max(st.H-p.h, 0)))
		dp := layerDepths[d]
		p.from = ui.Pose{X: -round32(dp.in * st.S), Fade: 1}
		p.out = ui.Pose{X: round32(dp.out * st.S), Fade: 1}
		p.fade = dp.fade
		p.deal, p.clear = time.Duration(i)*layerMonthStep, time.Duration(i)*clear
		ps[i] = p
	}
	return ps
}

// scatterPlan spreads unordered material over the stage by depth (the
// first piece nearest, then mid, then far, in turn), clear of the picture
// the transition ends on and as little over each other as the room allows.
// Each piece is dealt out from the focus (the end picture's middle, else
// the stage's) and clears on away from it, so the material parts around
// the place the page's picture settles in.
func scatterPlan(st layerStage, items []layerItem, end *layerEnd, seed uint64) []layerPiece {
	rnd := layerRand{s: seed}
	m := round32(24 * st.S)
	fx, fy := st.W/2, st.H/2
	var keep ui.Rect
	if end != nil && end.Rect.W > 0 && end.Rect.H > 0 {
		keep = end.Rect
		if st.RTL {
			keep.X = st.W - keep.X - keep.W
		}
		fx, fy = keep.X+keep.W/2, keep.Y+keep.H/2
		pad := round32(16 * st.S)
		keep = ui.Rect{X: keep.X - pad, Y: keep.Y - pad, W: keep.W + 2*pad, H: keep.H + 2*pad}
	}
	// A low-discrepancy walk over the stage (the R2 sequence) from a seeded
	// start: candidates spread evenly, and differ from one listener's
	// material to another's.
	ax, ay := rnd.next(), rnd.next()
	k := 0
	sample := func() (float32, float32) {
		k++
		return frac(ax + float32(k)*0.7548776662), frac(ay + float32(k)*0.5698402910)
	}
	order := [3]int{2, 1, 0}
	var placed []ui.Rect
	ps := make([]layerPiece, len(items))
	for i, it := range items {
		d := order[i%3]
		p := layerPiece{item: i, it: it, depth: d}
		p.size, p.w, p.h = st.box(it, d)
		best, bestCost := ui.Rect{X: m, Y: m, W: p.w, H: p.h}, float32(math.MaxFloat32)
		for range 40 {
			u, v := sample()
			r := ui.Rect{X: m + u*max(st.W-2*m-p.w, 0), Y: m + v*max(st.H-2*m-p.h, 0), W: p.w, H: p.h}
			cost := 4 * overlap(r, keep)
			for _, q := range placed {
				cost += overlap(r, q)
			}
			cost /= r.W * r.H
			if cost < bestCost {
				best, bestCost = r, cost
			}
			if cost <= 0.08 {
				break
			}
		}
		best.X, best.Y = round32(best.X), round32(best.Y)
		placed = append(placed, best)
		p.x, p.y = best.X, best.Y
		dx, dy := best.X+p.w/2-fx, best.Y+p.h/2-fy
		l := float32(math.Hypot(float64(dx), float64(dy)))
		if l < 1 {
			a := float64(rnd.next()) * 2 * math.Pi
			dx, dy, l = float32(math.Cos(a)), float32(math.Sin(a)), 1
		}
		dx, dy = dx/l, dy/l
		dp := layerDepths[d]
		in, out := dp.in*st.S, dp.out*st.S
		p.from = ui.Pose{X: round32(-dx * in), Y: round32(-dy * in), Fade: 1}
		p.out = ui.Pose{X: round32(dx * out), Y: round32(dy * out), Fade: 1}
		p.fade = dp.fade
		ps[i] = p
	}
	return ps
}

// overlap is the area a and b share.
func overlap(a, b ui.Rect) float32 {
	w := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	h := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

func frac(v float32) float32 { return v - float32(math.Floor(float64(v))) }

// layerSeed is the seed of a spec's layout: its material in order, so the
// same material is always laid out the same way.
func layerSeed(spec layerSpec) uint64 {
	h := fnv.New64a()
	for _, it := range spec.Items {
		if it.Pic != nil {
			_, _ = h.Write([]byte(it.Pic.Src))
		} else {
			_, _ = h.Write([]byte(it.Figure))
		}
		_, _ = h.Write([]byte{0})
	}
	if spec.Ordered {
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64()
}

// layerRand is a small deterministic generator (SplitMix64).
type layerRand struct{ s uint64 }

// next is the next number in [0, 1).
func (r *layerRand) next() float32 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return float32(z>>40) / (1 << 24)
}

// pose is where piece p stands at clk, and how it gets there: where it is
// dealt from on the first build, at rest (dealt) until layerClearAt, then
// gone on its way, each with the delay that staggers it, counted from the
// page's arrival.
func (p layerPiece) pose(st layerStage, clk layerClock, ease ui.Easing) (ui.Pose, ui.Animation) {
	mirror := func(q ui.Pose) ui.Pose {
		if st.RTL {
			q.X = -q.X
		}
		return q
	}
	switch {
	case clk.First:
		return mirror(p.from), ui.Animation{Duration: time.Millisecond}
	case clk.Since < layerClearAt:
		return ui.Pose{Fade: p.fade}, ui.Animation{Duration: layerDealFor, Ease: ease, Delay: max(0, p.deal-clk.Since)}
	}
	delay := max(0, layerClearAt+p.clear-clk.Since)
	d := max(time.Millisecond, min(layerClearFor, shiftFor-clk.Since-delay))
	return mirror(p.out), ui.Animation{Duration: d, Ease: ease, Delay: delay}
}

// layerArtOpts is how a piece's picture is drawn, as the page's: a circle
// for an artist, else a square with its edge.
func layerArtOpts(pic reelPic) kit.ArtOpts {
	return kit.ArtOpts{Round: pic.Round, Edge: !pic.Round}
}

// layers builds the transition's material over the stage box (absolute
// children of the box the deck builds it in, taking no input), posed from
// clk, and asks for the builds its phases need. It builds nothing once
// clk.Since reaches shiftFor.
//
// It builds three times a transition at most: the first build, where every
// piece stands where it is dealt from; the next (asked for at once), which
// sets them moving to rest; and one at layerClearAt, which sends them on
// their way. One more, at shiftFor, takes them away. Between those the
// poses move in frames that only paint.
func (r *replay) layers(c *ui.Context, st layerStage, spec layerSpec, clk layerClock) {
	if clk.Since >= shiftFor {
		return
	}
	plan := layerPlan(st, spec)
	switch {
	case clk.First:
		if len(plan) > 0 || spec.End != nil {
			c.Invalidate()
		}
	case len(plan) == 0:
	case clk.Since < layerClearAt:
		c.After(layerClearAt - clk.Since)
	default:
		c.After(shiftFor - clk.Since)
	}
	if len(plan) == 0 {
		return
	}
	ease := theme.Current().Motion["climb"].Ease
	box := ui.Box(c.Key("layers:" + strconv.FormatUint(layerSeed(spec), 36))).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		IgnoreInput(true).AccessHidden(true)
	box.Children(func() {
		for _, p := range plan {
			pose, anim := p.pose(st, clk, ease)
			r.layerPiece(c, st, p).AnimatePose(pose, anim)
		}
	})
}

// layerPiece builds piece p at its box: its picture at its fixed size, or
// its figure as type at the stage's weight in ink.
func (r *replay) layerPiece(c *ui.Context, st layerStage, p layerPiece) ui.Element {
	key := c.Key("piece:" + strconv.Itoa(p.item))
	var el ui.Element
	if p.it.Pic != nil {
		el = kit.Artwork(key, r.env.Art, p.it.Pic.Src, p.size, layerArtOpts(*p.it.Pic))
	} else {
		el = theme.Tabular(key, p.it.Figure).FontSize(p.size).FixedLineHeight(p.h).FontWeight(700).
			TextColor(theme.C("ink")).MaxLines(1)
	}
	el = el.Absolute().Top(p.y).IgnoreInput(true)
	if st.RTL {
		return el.Right(p.x)
	}
	return el.Left(p.x)
}

// heroPose poses the page's own picture, the one spec.End names, so that it
// settles in place as the transition ends; it returns el.
//
// On the first build it stands a little below and toward the end edge,
// faded out; from the next it settles to its place, from heroAt as the
// material clears, done at shiftFor. It only moves and fades.
func heroPose(el ui.Element, st layerStage, clk layerClock) ui.Element {
	if clk.First {
		x := round32(32 * st.S)
		if st.RTL {
			x = -x
		}
		return el.AnimatePose(ui.Pose{X: x, Y: round32(20 * st.S), Fade: 1}, ui.Animation{Duration: time.Millisecond})
	}
	return el.AnimatePose(ui.Pose{}, ui.Animation{Duration: heroFor, Ease: theme.Current().Motion["climb"].Ease, Delay: max(0, heroAt-clk.Since)})
}

// layerPrefetch asks the art loader for spec's covers at the sizes layers
// shows them, a page ahead, so they are decoded before they move.
//
// It asks for the end picture too, at its Rect's width, when the deck has
// set it. Call it in every build while the next page is worth having: the
// loader keeps a cover asked for and asks Go for it once.
func (r *replay) layerPrefetch(c *ui.Context, st layerStage, spec layerSpec) {
	for _, p := range layerPlan(st, spec) {
		if pic := p.it.Pic; pic != nil && pic.Src != "" {
			kit.PrefetchArtwork(c, r.env.Art, pic.Src, p.size, layerArtOpts(*pic))
		}
	}
	if e := spec.End; e != nil && e.Pic.Src != "" && e.Rect.W > 0 {
		kit.PrefetchArtwork(c, r.env.Art, e.Pic.Src, e.Rect.W, layerArtOpts(e.Pic))
	}
}
