package replay

import (
	"hash/fnv"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The stage's background is made of the year's own pictures, a different
// treatment on each page, one family (docs/design.md, "Highlight Reel"):
//
//   - Under everything, the page's cover as a pre-blurred wash under the dark
//     scrim (kit.Backdrop), as before.
//   - Pictures (kit.Plates) only where no words stand: the page's end side,
//     past the end of its words, bleeding off the window's end edge. They
//     dissolve to nothing toward the words, under the progress bars and
//     over the strip (a mask, washMask), so every word and the strip keep
//     the contrast they have over the wash alone, whatever the cover.
//   - Where a page's words and lists run across the whole width (the
//     months, the guess, the year in three), its pictures' pre-blurred
//     colours stand behind them in columns (washField) under the same 86%
//     scrim as the wash: colour, never a recognisable picture, behind words.
//
// The pictures are covers decoded once at the size they show, off the main
// thread, by the art loader, and the colours the pre-blurred backdrops Go
// makes; nothing is blurred, scaled or composed while painting. They drift
// together, slowly and linearly, up and back (kit.PlateDrift), painted from
// the clock; the colours stand. A page's background fades in once its
// transition has settled, and the last one fades out as the page changes.
// Reduce effects leaves the plain ground; reduced motion, the same pictures,
// still and cut.

// washKind is a page's background treatment.
type washKind uint8

const (
	washPlain  washKind = iota // the wash alone: no art to draw from
	washBleed                  // one picture vast, off the end edge (welcome, artist)
	washWall                   // the year's covers, a staggered wall (year)
	washFields                 // the pictures' colours in columns behind the page (months, guess, three)
	washStrip                  // the top songs, a column running off the end edge (song)
	washEcho                   // the cover repeated in steps behind itself (album)
	washSheet                  // the songs played, a contact sheet (milestones)
)

const (
	// washCap is the most pictures a page's background draws.
	washCap = 20
	// The pictures' opacity over the wash: the nearest at washArt, the
	// rest less. Where they stand there are no words.
	washArt = 0.42
	// washDriftShare is how far the pictures drift, of the stage's height.
	washDriftShare = 0.04
)

// washScene is a page's background, in window DIPs.
type washScene struct {
	Kind washKind
	// Key names the pictures: a new key fades the last scene out.
	Key string
	// Text is the box the page's words and lists may take: the pictures
	// never show in it.
	Text ui.Rect
	// Zone is the box the pictures live in, Plates in its coordinates, Mask
	// how they dissolve; Drift how far they drift up, in DIPs.
	Zone   ui.Rect
	Plates []kit.Plate
	Mask   washMask
	Drift  float32
	// Fields are the pre-blurred colours in columns, under Scrim.
	Fields []washField
	Scrim  float32
}

// washMask is how a scene's pictures dissolve: along x they are gone at
// Clear (the words' end) and whole at Whole; along y they are gone above
// Top0 (the bars) and below Bot0 (the strip), whole from Top1 to Bot1.
type washMask struct {
	Clear, Whole           float32
	Top0, Top1, Bot1, Bot0 float32
}

// washField is a column of colour: Plate (a Blur plate filling Rect, in its
// coordinates), feathered on its start side from Clear (gone) to Whole
// (whole), window x; Clear == Whole for none.
type washField struct {
	Rect         ui.Rect
	Plate        kit.Plate
	Clear, Whole float32
}

// along is a mask's ramp from gone at clear to whole at whole, at v.
func along(clear, whole, v float32) float32 {
	if clear == whole {
		return 1
	}
	return min(max((v-clear)/(whole-clear), 0), 1)
}

// x and y are the mask along each axis.
func (m washMask) x(v float32) float32 { return along(m.Clear, m.Whole, v) }

func (m washMask) y(v float32) float32 {
	if v < m.Top1 {
		return along(m.Top0, m.Top1, v)
	}
	return along(m.Bot0, m.Bot1, v)
}

// most is the most the mask lets through anywhere in r.
func (m washMask) most(r ui.Rect) float32 {
	x := max(m.x(r.X), m.x(r.X+r.W))
	y := max(m.y(r.Y), m.y(r.Y+r.H))
	if r.Y <= m.Bot1 && r.Y+r.H >= m.Top1 {
		y = 1
	}
	return x * y
}

// layers is the mask as the zone element's: the two ramps across zone,
// intersected.
func (m washMask) layers(zone ui.Rect) []ui.Mask {
	black := style.RGB(0, 0, 0)
	u := func(v float32) float32 { return min(max((v-zone.X)/max(zone.W, 1), 0), 1) }
	w := func(v float32) float32 { return min(max((v-zone.Y)/max(zone.H, 1), 0), 1) }
	across := []ui.GradientStop{{Color: style.Transparent, At: u(m.Clear)}, {Color: black, At: u(m.Whole)}}
	if m.Whole < m.Clear {
		across[0], across[1] = across[1], across[0]
	}
	down := []ui.GradientStop{
		{Color: style.Transparent, At: w(m.Top0)},
		{Color: black, At: w(m.Top1)},
		{Color: black, At: w(m.Bot1)},
		{Color: style.Transparent, At: w(m.Bot0)},
	}
	return []ui.Mask{
		{Image: ui.LinearGradient{Angle: 90, Stops: across}, Composite: ui.MaskIntersect},
		{Image: ui.LinearGradient{Angle: 180, Stops: down}},
	}
}

// gradient is a field's feather across its box.
func (f washField) gradient() ui.LinearGradient {
	black := style.RGB(0, 0, 0)
	u := func(v float32) float32 { return min(max((v-f.Rect.X)/max(f.Rect.W, 1), 0), 1) }
	stops := []ui.GradientStop{{Color: style.Transparent, At: u(f.Clear)}, {Color: black, At: u(f.Whole)}}
	if f.Whole < f.Clear {
		stops[0], stops[1] = stops[1], stops[0]
	}
	return ui.LinearGradient{Angle: 90, Stops: stops}
}

// mostIn is the most any picture of the scene shows in r (window DIPs),
// drifted anywhere it drifts: its opacity where the mask lets it through.
// Fields are colours under the scrim and count as none.
func (s washScene) mostIn(r ui.Rect) float32 {
	out := float32(0)
	for _, p := range s.Plates {
		pr := p.Rect
		pr.H = pr.W
		pr.X += s.Zone.X
		pr.Y += s.Zone.Y - s.Drift
		pr.H += s.Drift
		hit, ok := intersectRect(pr, r)
		if !ok {
			continue
		}
		if zone, ok := intersectRect(hit, s.Zone); ok {
			out = max(out, p.Alpha*s.Mask.most(zone))
		}
	}
	return out
}

// intersectRect is the part a and b share, and whether they share any.
func intersectRect(a, b ui.Rect) (ui.Rect, bool) {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return ui.Rect{}, false
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}

// count is how many pictures the scene draws.
func (s washScene) count() int { return len(s.Plates) + len(s.Fields) }

// washWordsEnd is where the page's words end, from the stage's start: the
// welcome's beside its collage, a page's beside its large picture, else the
// column's measure. Nothing of the page's words or lists stands past it
// but the large picture and the collage, on the pages whose background
// keeps to the end side (the months, the guess and the year in three run
// across the whole width, and take fields).
func washWordsEnd(g reelGeom, pg *reelPage) float32 {
	switch {
	case pg.Kind == pageWelcome && len(pg.Collage) > 0:
		return g.fullW - round32(0.5*g.fullW) - g.gap
	case pg.Picture != nil:
		return g.wordsW
	}
	return g.colW
}

// washItemOf is the cover the page is washed in: the page's own, else the
// Replay playlist's; nil while there is no page.
func washItemOf(in *reelInput, pg *reelPage) *services.Item {
	if in == nil || pg == nil {
		return nil
	}
	if it := pg.Wash; it != nil && artOf(*it, true) != "" {
		return it
	}
	return in.Reel.Playlist
}

// washBag gathers a treatment's covers, each once, limit at most.
type washBag struct {
	srcs  []string
	seen  map[string]bool
	limit int
}

func (b *washBag) add(it *services.Item) {
	if it == nil || len(b.srcs) >= b.limit {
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
	b.srcs = append(b.srcs, src)
}

// chart adds the summary's chart of kind, best first, leaving out the item
// skip names; it reports whether the chart was there.
func (b *washBag) chart(sum *services.ReplaySummary, kind, skip string) bool {
	if sum == nil {
		return false
	}
	ch := chartOf(*sum, kind)
	if ch == nil {
		return false
	}
	for i := range ch.Entries {
		if it := &ch.Entries[i].Item; it.ID != skip {
			b.add(it)
		}
	}
	return true
}

// months adds each month's item of a kind, in calendar order, leaving out
// the item skip names.
func (b *washBag) months(tops []services.ReplayMonthTop, skip string, of func(services.ReplayMonthTop) *services.Item) {
	for _, m := range tops {
		if it := of(m); it != nil && it.ID != skip {
			b.add(it)
		}
	}
}

func monthAlbum(m services.ReplayMonthTop) *services.Item { return m.Album }
func monthSong(m services.ReplayMonthTop) *services.Item  { return m.Song }

// washSceneOf is page pg's background in a window of g: what it is made
// of, where its pictures stand and how they dissolve. in is nil while the
// reel loads or failed, pg nil with no page: then there is none.
func washSceneOf(in *reelInput, pg *reelPage, g reelGeom) washScene {
	if in == nil || pg == nil {
		return washScene{}
	}
	s := washScene{Scrim: theme.TokensFor(true).Scalar["backdrop-scrim"]}
	rl, sum := in.Reel, in.Summary
	itemID := ""
	if pg.Item != nil {
		itemID = pg.Item.ID
	}
	var b washBag
	switch pg.Kind {
	case pageWelcome:
		if pl := rl.Playlist; pl != nil {
			s.Kind = washBleed
			washBleedOf(&s, g, pg, artOf(*pl, true), 0.3)
		}
	case pageYear:
		b.limit = 12
		if !b.chart(sum, services.ReplayAlbums, "") {
			if rl.Album != nil {
				b.add(&rl.Album.Entry.Item)
			}
			b.months(rl.Months, "", monthAlbum)
		}
		s.Kind = washWall
		washWallOf(&s, g, pg, b.srcs)
	case pageArtist:
		if pg.Picture != nil {
			s.Kind = washBleed
			washBleedOf(&s, g, pg, pg.Picture.Pic.Src, washArt)
		}
	case pageSong:
		b.limit = 8
		if !b.chart(sum, services.ReplaySongs, itemID) {
			b.months(rl.Months, itemID, monthSong)
		}
		s.Kind = washStrip
		washStripOf(&s, g, pg, b.srcs)
	case pageAlbum:
		if pg.Picture != nil {
			s.Kind = washEcho
			washEchoOf(&s, g, pg)
		}
	case pageMilestones:
		b.limit = washCap
		if !b.chart(sum, services.ReplaySongs, "") {
			if rl.Song != nil {
				b.add(&rl.Song.Entry.Item)
			}
			b.months(rl.Months, "", monthSong)
		}
		s.Kind = washSheet
		washSheetOf(&s, g, pg, b.srcs)
	case pageMonths:
		s.Kind = washFields
		washMonthFields(&s, g, pg)
	case pageGuess:
		s.Kind = washFields
		washColumnFields(&s, g, pg.Choices)
	case pageThree:
		items := make([]services.Item, len(pg.Three))
		for i, t := range pg.Three {
			items[i] = t.Item
		}
		s.Kind = washFields
		washColumnFields(&s, g, items)
	}
	if s.count() == 0 {
		return washScene{Kind: washPlain}
	}
	s.Key = s.key(b.srcs)
	return s
}

// key names the scene's kind and what it is made of, whatever the window's
// size: srcs, the covers a treatment draws in turn, else its plates'
// pictures, and its fields' colours.
func (s washScene) key(srcs []string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte{byte(s.Kind)})
	if len(srcs) == 0 {
		for _, p := range s.Plates {
			srcs = append(srcs, p.Src)
		}
	}
	for _, src := range srcs {
		_, _ = h.Write([]byte(src))
		_, _ = h.Write([]byte{0})
	}
	for _, f := range s.Fields {
		_, _ = h.Write([]byte(f.Plate.Src))
		_, _ = h.Write([]byte{1})
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

// washEnd sets the scene's zone and mask on the page's end side, past its
// words: the zone is the window from the words' end to the end edge, top to
// bottom; the pictures are gone at the words' end and whole half way to the
// edge, gone under the bars and over the strip, whole from the anchor line
// to the anchor's height above the strip. The words' box is s.Text. It
// returns where the zone starts in a left-to-right window (place mirrors).
func washEnd(s *washScene, g reelGeom, pg *reelPage) float32 {
	end := washWordsEnd(g, pg)
	start := g.left + end
	zw := g.w - start
	ramp := round32(0.5 * zw)
	s.Text = ui.Rect{X: g.left, Y: g.pageTop, W: end, H: g.stageH()}
	s.Zone = ui.Rect{X: start, W: zw, H: g.h}
	s.Mask = washMask{Clear: start, Whole: start + ramp, Top0: g.top, Top1: g.pageTop + g.lift, Bot1: g.h - g.foot - g.lift, Bot0: g.h - g.foot}
	if s.Mask.Top1 > s.Mask.Bot1 {
		mid := round32((s.Mask.Top1 + s.Mask.Bot1) / 2)
		s.Mask.Top1, s.Mask.Bot1 = mid, mid
	}
	if g.rtl {
		s.Text.X = g.w - g.left - end
		s.Zone.X = 0
		s.Mask.Clear, s.Mask.Whole = g.w-s.Mask.Clear, g.w-s.Mask.Whole
	}
	s.Drift = round32(washDriftShare * g.vh)
	return start
}

// place adds a square plate of src at (x, y), size wide, in a
// left-to-right window's DIPs, mirrored under RTL, in the zone's
// coordinates.
func place(s *washScene, g reelGeom, src string, x, y, size, alpha float32) {
	if g.rtl {
		x = g.w - x - size
	}
	s.Plates = append(s.Plates, kit.Plate{Src: src, Rect: ui.Rect{X: x - s.Zone.X, Y: y - s.Zone.Y, W: size, H: size}, Alpha: alpha})
}

// band is the height the pictures show in: from the bars to the strip.
func band(g reelGeom) (y0, y1 float32) { return g.top, g.h - g.foot }

// washBleedOf is one picture vast: at least as tall as the band and its
// drift, from the words' end (where the mask has it gone, so its edge never
// shows) and a tenth of the zone or more off the window's end edge, centred
// on the band.
func washBleedOf(s *washScene, g reelGeom, pg *reelPage, src string, alpha float32) {
	if src == "" {
		return
	}
	start := washEnd(s, g, pg)
	y0, y1 := band(g)
	tall := y1 - y0 + s.Drift
	size := round32(max(tall, 1.1*(g.w-start)))
	place(s, g, src, start, y0-round32((size-tall)/2), size, alpha)
}

// tiles lays square tiles of size with a gap, in columns from the window's
// end edge (the first overhanging it by over) back toward the zone's start,
// until a column would show less than a third of itself past it (where the
// mask has the pictures nearly gone), each column from above the band to
// below it and its drift, odd columns a half step lower when stagger. It
// returns their places in a left-to-right window.
func tiles(g reelGeom, start, size, gap, over float32, stagger bool, drift float32) [][2]float32 {
	y0, y1 := band(g)
	step := size + gap
	var out [][2]float32
	for col := 0; ; col++ {
		right := g.w + over - float32(col)*step
		if right <= start+size/3 {
			break
		}
		off := float32(0)
		if stagger && col%2 == 1 {
			off = round32(step / 2)
		}
		for y := y0 - round32(step/2) + off; y < y1+drift; y += step {
			out = append(out, [2]float32{right - size, y})
		}
	}
	return out
}

// grid places srcs, in turn, on tiles of the share of the stage's height
// (gap a share of the tile), growing the tiles until no more than washCap
// stand; alpha is their opacity.
func grid(s *washScene, g reelGeom, start float32, srcs []string, share, gapShare, overShare float32, stagger bool, alpha float32) {
	if len(srcs) == 0 {
		return
	}
	size := round32(share * g.vh)
	var at [][2]float32
	for range 8 {
		gap := max(round32(gapShare*size), 2)
		at = tiles(g, start, size, gap, round32(overShare*size), stagger, s.Drift)
		if len(at) <= washCap {
			break
		}
		size = round32(size * 1.2)
	}
	for i, p := range at[:min(len(at), washCap)] {
		place(s, g, srcs[i%len(srcs)], p[0], p[1], size, alpha)
	}
}

// washWallOf is the year's covers as a wall: large tiles a hairline apart,
// every other column half a tile lower, from the end edge back toward the
// words.
func washWallOf(s *washScene, g reelGeom, pg *reelPage, srcs []string) {
	if len(srcs) == 0 {
		return
	}
	start := washEnd(s, g, pg)
	grid(s, g, start, srcs, 0.22, 0.025, 0.3, true, 0.36)
}

// washSheetOf is the songs played as a contact sheet: small covers in
// even rows and columns with wide gutters.
func washSheetOf(s *washScene, g reelGeom, pg *reelPage, srcs []string) {
	if len(srcs) == 0 {
		return
	}
	start := washEnd(s, g, pg)
	grid(s, g, start, srcs, 0.13, 0.3, 0.4, false, 0.3)
}

// washStripOf is the year's top songs in one column, two fifths of it off
// the window's end edge, running up as it drifts.
func washStripOf(s *washScene, g reelGeom, pg *reelPage, srcs []string) {
	if len(srcs) == 0 {
		return
	}
	washEnd(s, g, pg)
	size := round32(0.34 * g.vh)
	gap := max(round32(8*g.s), 3)
	y0, y1 := band(g)
	x := g.w - round32(0.6*size)
	i := 0
	for y := y0 - round32(0.4*size); y < y1+s.Drift && i < washCap; y += size + gap {
		place(s, g, srcs[i%len(srcs)], x, y, size, washArt)
		i++
	}
}

// washEchoOf is the page's cover repeated behind itself, each step further
// toward the end edge and down and fainter, at the large picture's own size
// (so it is the bitmap the picture shows, decoded once).
func washEchoOf(s *washScene, g reelGeom, pg *reelPage) {
	src := pg.Picture.Pic.Src
	if src == "" {
		return
	}
	washEnd(s, g, pg)
	x, y := g.left+g.fullW-g.pic, g.pictureRect().Y // left-to-right; place mirrors
	step := round32(0.16 * g.pic)
	alphas := [...]float32{0.34, 0.25, 0.18, 0.12}
	for k := len(alphas); k >= 1; k-- { // the farthest first, under the nearer
		place(s, g, src, x+float32(k)*step, y+float32(k)*step, g.pic, alphas[k-1])
	}
}

// fields sets the scene's whole stage as its words' box and adds a column
// of colour from x0 to x1 (left-to-right window DIPs; mirrored under RTL),
// feathered over feather on its start side.
func addField(s *washScene, g reelGeom, src string, x0, x1, feather float32) {
	if src == "" || x1 <= x0 {
		return
	}
	f := washField{Rect: ui.Rect{X: x0, W: x1 - x0, H: g.h}, Clear: x0, Whole: x0 + feather}
	if g.rtl {
		f.Rect.X = g.w - x1
		f.Clear, f.Whole = g.w-f.Clear, g.w-f.Whole
	}
	f.Plate = kit.Plate{Src: src, Rect: ui.Rect{W: f.Rect.W, H: f.Rect.H}, Alpha: 1, Blur: true}
	s.Fields = append(s.Fields, f)
}

// fieldsStage is a fields scene's words' box: the whole stage.
func fieldsStage(s *washScene, g reelGeom) {
	s.Text = ui.Rect{X: g.left, Y: g.pageTop, W: g.fullW, H: g.stageH()}
}

// washMonthFields is the months' colours: a column for each month the page
// shows, in calendar order across the window, each its number one's
// colours, each fading in over half a column from the last.
func washMonthFields(s *washScene, g reelGeom, pg *reelPage) {
	fieldsStage(s, g)
	n := len(pg.Months)
	if n == 0 {
		return
	}
	cw := g.w / float32(n)
	for i, m := range pg.Months {
		if m.Artist == nil {
			continue
		}
		x0, x1 := round32(float32(i)*cw), round32(float32(i+1)*cw)
		if i == n-1 {
			x1 = g.w
		}
		feather := float32(0)
		if i > 0 {
			feather = round32(cw / 2)
		}
		addField(s, g, artOf(*m.Artist, true), x0-feather, x1, feather)
	}
}

// washColumnFields is a column of colour behind each of the page's items
// across the page (the guess's three songs, the year's three), as the page
// sets them out: three columns 48 DIPs apart at 1080, each colour fading
// into the next across the gap between them, the first from the window's
// start edge and the last to its end.
func washColumnFields(s *washScene, g reelGeom, items []services.Item) {
	fieldsStage(s, g)
	n := len(items)
	if n == 0 {
		return
	}
	gap := round32(48 * g.s)
	colW := float32(int((g.fullW - gap*2) / 3))
	if n == 3 {
		colW = float32(int((g.fullW - gap*float32(n-1)) / float32(n)))
	}
	feather := 2 * gap
	for i := range items {
		x0, x1 := float32(0), g.w
		if i > 0 {
			x0 = g.left + float32(i)*(colW+gap) - round32(gap/2) - gap
		}
		if i < n-1 {
			x1 = g.left + float32(i+1)*(colW+gap) - round32(gap/2) + gap
		}
		f := feather
		if i == 0 {
			f = 0
		}
		addField(s, g, artOf(items[i], true), x0, x1, f)
	}
}

// washLive is a scene as the stage shows it: held while the page's
// transition runs, then faded in from in (zero: whole at once) and drifting
// from shown, faded out from out as the next arrives.
type washLive struct {
	scene          washScene
	hold           bool
	in, out, shown time.Time
}

// washState is the background's: the scene shown and the one leaving, and
// the version what shows them follows.
type washState struct {
	cur, prev washLive
	ver       store.Version
}

// step moves the background to scene at now: a new one holds while the
// page's transition runs (shifting) and then fades in, and the one it
// replaces fades out from now; the same one takes the window's new
// geometry. With reduced motion a new one replaces the last at once.
func (st *washState) step(scene washScene, now time.Time, shifting, reduced bool) {
	if scene.Key != st.cur.scene.Key {
		st.prev = washLive{}
		if st.cur.scene.Key != "" && !st.cur.hold && !reduced {
			st.prev = st.cur
			st.prev.out = now
		}
		st.cur = washLive{scene: scene, hold: true}
	} else {
		st.cur.scene = scene
	}
	if st.cur.hold && !shifting {
		st.cur.hold, st.cur.shown = false, now
		if !reduced {
			st.cur.in = now
		}
	}
	st.ver.Bump()
}

// live is the scene with key, whichever of the two it is (the zero washLive
// for none). Followed.
func (st *washState) live(key string) washLive {
	st.ver.Track()
	switch key {
	case st.cur.scene.Key:
		return st.cur
	case st.prev.scene.Key:
		return st.prev
	}
	return washLive{}
}

// washFade is how long a scene takes to fade in or out (kit.Plates').
const washFade = 300 * time.Millisecond

// washLayerKey names a scene's layer for the stage's For: the scene and the
// window's geometry it was laid out for, so a layer is made anew when the
// window changes size (its zone and mask are laid out once).
type washLayerKey struct {
	key string
	g   reelGeom
}

// reelWash is the stage's background, under everything else: the page's
// wash, and over it the page's own pictures where no words stand, or its
// pictures' colours behind its words (washSceneOf); nothing but the ground
// under Reduce effects. It follows the deck's page: the page's pictures wait
// for its transition to settle. It prefetches the next page's pictures a
// page ahead. Decoration: no input, hidden from assistive technology.
func (r *replay) reelWash(g *ui.Memo[reelGeom]) {
	c := ui.Current()
	d := &r.reel
	box := ui.Box().Key("wash").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).IgnoreInput(true).AccessHidden(true)
	if plain() {
		return
	}
	scrim := theme.TokensFor(true).Scalar["backdrop-scrim"]
	reduced := calm()
	st := &washState{}
	// The page shown and where the transition to it stands.
	type look struct {
		key      string
		g        reelGeom
		shifting bool
	}
	pageAt := func() *reelPage {
		if d.in == nil || len(d.pages) == 0 {
			return nil
		}
		return &d.pages[d.at]
	}
	var stop func()
	ui.WatchFunc(func() look {
		d.ver.Track()
		gm := g.Get()
		return look{key: washSceneOf(d.in, pageAt(), gm).Key, g: gm, shifting: d.shifting(c.Now())}
	}, func(l, _ look) {
		now := c.Now()
		pg := pageAt()
		st.step(washSceneOf(d.in, pg, l.g), now, l.shifting, reduced)
		r.washPrefetch(d.in, pg, l.g)
		if stop != nil {
			stop()
			stop = nil
		}
		// The pictures show once the transition has settled; the scene that
		// left is let go once it has faded out.
		wait := time.Duration(0)
		if a := d.arrived; st.cur.hold && !a.IsZero() {
			wait = max(shiftFor-now.Sub(a), time.Second/60)
		}
		if out := st.prev.out; !out.IsZero() {
			if left := washFade - now.Sub(out); left > 0 && (wait == 0 || left < wait) {
				wait = left
			}
		}
		if wait > 0 {
			stop = c.After(wait, func() {
				stop = nil
				now := c.Now()
				if !st.prev.out.IsZero() && now.Sub(st.prev.out) >= washFade {
					st.prev = washLive{}
				}
				st.step(st.cur.scene, now, d.shifting(now), reduced)
			})
		}
	}, func(a, b look) bool { return a == b })
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	src := ui.NewMemo(func() string {
		d.ver.Track()
		if it := washItemOf(d.in, pageAt()); it != nil {
			return kit.BackdropURL(artOf(*it, true))
		}
		return ""
	})
	color := ui.NewMemo(func() string {
		d.ver.Track()
		if it := washItemOf(d.in, pageAt()); it != nil {
			return it.Color
		}
		return ""
	})
	layers := ui.NewMemoFunc(func() []washLayerKey {
		gm := g.Get()
		st.ver.Track()
		var out []washLayerKey
		for _, lv := range []washLive{st.prev, st.cur} {
			if lv.scene.Key != "" {
				out = append(out, washLayerKey{lv.scene.Key, gm})
			}
		}
		return out
	}, slices.Equal[[]washLayerKey])
	box.Children(func() {
		kit.Backdrop(r.env.Art, kit.BackdropOpts{Src: src.Get, Color: color.Get, Tone: kit.ToneGround, Scrim: scrim}, nil).
			Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
		var cur washLayerKey
		kept := theme.Keep(func() { r.washLayer(st, cur.key, scrim) }) // in the reel's colours
		ui.For(layers, func(k washLayerKey) string { return k.key }, func(k washLayerKey) {
			cur = k
			kept()
		})
	})
}

// washLayer makes the scene with key: its pictures in their zone under its
// mask, or its columns of colour, each under its feather, and the scrim over
// them. What the layer is (its fades, its drift) follows the state.
func (r *replay) washLayer(st *washState, key string, scrim float32) {
	drift := !calm() && ui.Untrack(func() bool { return r.env.Motion.Ambient() })
	s := st.live(key).scene
	opts := func(plates []kit.Plate, scrimOf float32, driftOn bool) func() kit.PlatesOpts {
		return func() kit.PlatesOpts {
			lv := st.live(key)
			o := kit.PlatesOpts{Plates: plates, In: lv.in, Out: lv.out, Hold: lv.hold, Scrim: scrimOf}
			if driftOn && drift && lv.scene.Drift > 0 && !lv.shown.IsZero() {
				o.Drift = &kit.PlateDrift{Start: lv.shown, Period: theme.Current().Motion["drift"].Duration, Y: -lv.scene.Drift}
			}
			return o
		}
	}
	if len(s.Plates) > 0 {
		kit.Plates(r.env.Art, opts(s.Plates, 0, true)).Key("plates:"+key).
			Style(style.Position(style.Absolute), style.Left(s.Zone.X), style.Top(s.Zone.Y), style.Width(s.Zone.W), style.Height(s.Zone.H)).
			Mask(s.Mask.layers(s.Zone)...)
	}
	for i, f := range s.Fields {
		el := kit.Plates(r.env.Art, opts([]kit.Plate{f.Plate}, 0, false)).Key("field:"+key+":"+strconv.Itoa(i)).
			Style(style.Position(style.Absolute), style.Left(f.Rect.X), style.Top(f.Rect.Y), style.Width(f.Rect.W), style.Height(f.Rect.H))
		if f.Clear != f.Whole {
			el.Mask(ui.Mask{Image: f.gradient()})
		}
	}
	if len(s.Fields) > 0 {
		kit.Plates(r.env.Art, opts(nil, max(scrim, s.Scrim), false)).Key("scrim:"+key).
			Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	}
}

// washAhead is what the background of page pg asks for before it shows:
// its pictures and colours, and its wash.
func washAhead(in *reelInput, pg *reelPage, g reelGeom) []kit.Plate {
	s := washSceneOf(in, pg, g)
	out := make([]kit.Plate, 0, s.count()+1)
	out = append(out, s.Plates...)
	for _, f := range s.Fields {
		out = append(out, f.Plate)
	}
	if it := washItemOf(in, pg); it != nil {
		out = append(out, kit.Plate{Src: artOf(*it, true), Blur: true})
	}
	return out
}

// washPrefetch asks for the next page's background while this one shows,
// so it never arrives without its pictures (see layerPrefetch). Call it in a
// watch's apply: the pictures are held until it runs again.
func (r *replay) washPrefetch(in *reelInput, pg *reelPage, g reelGeom) {
	d := &r.reel
	if in == nil || pg == nil || d.at+1 >= len(d.pages) || pg != &d.pages[d.at] {
		return
	}
	kit.PrefetchPlates(r.env.Art, washAhead(in, &d.pages[d.at+1], g))
}
