package replay

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/theme/palette"
)

// The reel's geometry, at a reelRefW×reelRefH window: the type scales with
// the smaller of the window's height and width against those (a tall,
// narrow window sets its lead at its width, so a lead still runs to about
// three lines), the page starts at reelLeft of the width, and its words are
// reelCol of it wide at most.
const (
	reelRefH = 1080
	reelRefW = 1920
	reelLeft = 0.08
	reelCol  = 0.70
	// The type: the welcome's title, a page's lead and its body, and the
	// small lines (months, labels), at reelRefH.
	reelTitle  = 104
	reelLeadSz = 56
	reelBodySz = 34
	reelSmall  = 22
	// The line heights, in ems.
	reelTitleLH = 1.05
	reelLeadLH  = 1.15
	reelBodyLH  = 1.4
	// The notes under a lead: reelNote of the body's size, reelNoteLH tall.
	reelNote   = 1.2
	reelNoteLH = 1.35
	// reelLift is the stage's inset from the progress bars and the strip,
	// as a share of its height: where the loading bars start, and the
	// background's edges fade (pages centre their block instead).
	reelLift = 0.08
	// reelCap is the grotesque's cap height in ems: inline glyphs are
	// reelGlyph of it, inline pictures reelPicCap of it.
	reelCap    = 0.72
	reelGlyph  = 1.15
	reelPicCap = 1.6
)

// The motion: a page's paragraphs rise and fade in once, one after another
// (after its transition); the months arrive in calendar order; the minutes
// count up once.
const (
	enterFor   = 520 * time.Millisecond
	enterStep  = 90 * time.Millisecond
	enterRise  = 12
	monthStep  = 70 * time.Millisecond
	countFor   = time.Second
	countSteps = 32
)

// reelGeom is the window's size and what follows from it.
type reelGeom struct {
	w, h, s, ss float32
	rtl         bool
	// vh is the stage's height: the window's, or in a window taller than
	// 16:9 the width's 16:9 height, the page then laid out in a box that
	// high, centred between the bars and the strip (pageTop is its top), so
	// a tall window letterboxes the page rather than leaving it at the top.
	vh, pageTop float32
	// left is where the page starts; fullW its width; colW how wide its
	// words are at most; wordsW how wide beside the large picture.
	left, fullW, colW, wordsW float32
	// top and foot are the room the bars and the strip take; lift the
	// stage's inset under the bars (reelLift).
	top, foot, lift float32
	// The progress bars' start and end (clear of the window's buttons),
	// their gap and height; dragBar: the top drags the window.
	barStart, barEnd, barGap, barH float32
	dragBar                        bool
	// The type sizes.
	title, lead, body, small float32
	// gap is between the words and the picture; pic the picture's size.
	gap, pic float32
}

func newReelGeom(w, h float32, bar ui.TitleBar, rtl bool) reelGeom {
	s := min(h/reelRefH, w/reelRefW)
	g := reelGeom{w: w, h: h, s: s, ss: min(max(s, 1), 2), rtl: rtl}
	g.vh = min(h, round32(w*reelRefH/reelRefW))
	g.left = round32(reelLeft * w)
	g.fullW = w - 2*g.left
	g.colW = round32(reelCol * w)
	g.title = max(round32(reelTitle*s), 40)
	g.lead = max(round32(reelLeadSz*s), 24)
	g.body = max(round32(reelBodySz*s), 16)
	g.small = max(round32(reelSmall*s), 13)
	lead, trail := bar.Left, bar.Right
	if rtl {
		lead, trail = trail, lead
	}
	g.top = max(round32(72*s), bar.Height, 48)
	g.barStart, g.barEnd = max(g.left, lead+16), max(g.left, trail+16)
	g.barGap, g.barH = max(round32(6*s), 4), max(round32(4*s), 3)
	g.dragBar = bar.Height > 0
	g.foot = round32(96 * g.ss)
	g.pageTop = g.top + round32((h-g.vh)/2)
	g.lift = round32(reelLift * g.vh)
	g.gap = round32(64 * s)
	g.pic = min(round32(0.46*g.vh), round32(0.32*w))
	g.wordsW = min(g.colW, g.fullW-g.gap-g.pic)
	return g
}

// stageH is the page's height, between the bars and the strip, in the
// stage's box.
func (g reelGeom) stageH() float32 { return g.vh - g.top - g.foot }

// pictureRect is the page's large picture's box in the window: at the end
// of the line, centred in the stage's height (wordsPage), so the
// transition's last picture (specFor) and the background agree with it.
func (g reelGeom) pictureRect() ui.Rect {
	x := g.left + g.fullW - g.pic
	if g.rtl {
		x = g.left
	}
	y := g.pageTop + round32(max(g.stageH()-g.pic, 0)/2)
	return ui.Rect{X: x, Y: y, W: g.pic, H: g.pic}
}

func round32(v float32) float32 { return float32(math.Round(float64(v))) }

// text is a plain line in the reel's face: size, its line height in ems,
// weight and tone.
func (g reelGeom) text(c *ui.Context, key, s string, size, lh float32, weight int, tone string, lines int) ui.Element {
	return ui.Text(c.Key(key), s).FontSize(size).FixedLineHeight(round32(size * lh)).FontWeight(weight).
		TextColor(theme.C(tone)).MaxLines(lines).TextAlign(ui.Start)
}

// entrance poses a page's parts as it arrives: in the first build of a
// page they stand where they come from (lower and gone), and from the next
// they rise and fade in to their places, one after another, as poses that
// only paint. After a transition they stand hidden while it runs (hold: the
// words, lists and cards never show under the moving artwork), and enter
// from where they waited once it has ended. With reduced motion they stand
// at once.
type entrance struct {
	from, still, hold bool
	rise              float32
	offset            time.Duration
	n                 int
	clock             layerClock
	stage             layerStage
	shift             bool
}

func (r *replay) entrance(c *ui.Context, g reelGeom, reduced bool) *entrance {
	d := &r.reel
	e := &entrance{still: reduced, rise: round32(enterRise * g.ss)}
	e.stage = layerStage{W: g.fullW, H: g.stageH(), S: g.s, RTL: g.rtl}
	if !reduced && d.entered != d.gen {
		d.entered, e.from = d.gen, true
		c.Invalidate()
	}
	since := max(c.Now().Sub(d.arrived), 0)
	e.clock = layerClock{Since: since, First: e.from}
	if !reduced && d.shift {
		e.shift, e.offset = true, shiftFor
		switch {
		case since < shiftFor:
			e.hold = true
			c.After(shiftFor - since)
		case d.released != d.gen:
			// The transition has just ended: the words start where they
			// waited, and enter from the next build.
			d.released, e.from = d.gen, true
			c.Invalidate()
		}
	}
	return e
}

// line poses the page's next block of words.
func (e *entrance) line(el ui.Element) ui.Element {
	e.n++
	return e.pose(el, time.Duration(e.n-1)*enterStep, ui.Pose{Y: e.rise, Fade: 1})
}

// picture poses the page's large picture: after a transition it is the
// picture the transition ends on (heroPose); else it settles once, from a
// little to the side, fading in. It moves and fades and never scales (a
// cover clips its corners).
func (e *entrance) picture(el ui.Element) ui.Element {
	if e.shift && !e.still {
		return heroPose(el, e.stage, e.clock)
	}
	return e.pose(el, 0, ui.Pose{X: 3 * e.rise, Fade: 1})
}

func (e *entrance) pose(el ui.Element, delay time.Duration, from ui.Pose) ui.Element {
	if e.still {
		return el
	}
	if e.from || e.hold {
		return el.AnimatePose(from, ui.Animation{Duration: time.Millisecond})
	}
	return el.AnimatePose(ui.Pose{}, ui.Animation{Duration: enterFor, Ease: theme.Current().Motion["climb"].Ease, Delay: delay})
}

// artOf is an item's art URL, the larger first.
func artOf(it services.Item, large bool) string {
	if large && it.Art.Large != "" {
		return it.Art.Large
	}
	if it.Art.Medium != "" {
		return it.Art.Medium
	}
	if it.Art.Large != "" {
		return it.Art.Large
	}
	return it.Art.Small
}

// playLabel is the last page's first action: "Play Replay 2025".
func playLabel(year int) string { return i18n.T("Play Replay {year}", "year", strconv.Itoa(year)) }

// paraStyle is a paragraph's type: its size and line height in ems, the
// weight of its names and figures (0: the stage weight, 700), and the
// accent its emAccent tokens take (zero: ink).
type paraStyle struct {
	size, lh float32
	mark     int
	accent   ui.Color
}

// paraObj is an inline object of a shaped paragraph: a glyph (painted with
// the text) or a picture (an Artwork element over its box), in the
// paragraph's DIPs.
type paraObj struct {
	rect  ui.Rect
	glyph *ui.SVG
	color ui.Color
	pic   reelPic
}

// paraShape is a paragraph shaped once at its width: the layout, its size
// and its objects. Shaped as the page arrives (and again only when the
// width, the type or the language change), never per frame.
type paraShape struct {
	l    *ui.TextLayout
	w, h float32
	objs []paraObj
}

// paraKey is what a paragraph's shape depends on.
type paraKey struct {
	text     string
	style    paraStyle
	width    float32
	rtl      bool
	rev, thm uint64
}

// paraKeyText is the paragraph's text with what its tokens draw inline.
func paraKeyText(sents []sentence) string {
	var b strings.Builder
	for _, s := range sents {
		b.WriteString(s.Text)
		b.WriteByte(0)
		for _, t := range s.Tokens {
			b.WriteString(t.Glyph)
			for _, p := range t.Pics {
				b.WriteString(p.Src)
				if p.Round {
					b.WriteByte('o')
				}
			}
			b.WriteByte(byte('0' + t.Emph))
			b.WriteByte(0)
		}
	}
	return b.String()
}

// shaped is the paragraph's shape from the reel's cache.
func (r *replay) shaped(sents []sentence, st paraStyle, width float32, rtl bool) *paraShape {
	d := &r.reel
	k := paraKey{text: paraKeyText(sents), style: st, width: width, rtl: rtl, rev: i18n.Revision(), thm: theme.Revision()}
	if ps, ok := d.paras[k]; ok {
		return ps
	}
	if d.paras == nil || len(d.paras) > 64 {
		d.paras = map[paraKey]*paraShape{}
	}
	ps := shapeParagraph(sents, st, width, rtl)
	d.paras[k] = ps
	return ps
}

// shapeParagraph sets sentences as one paragraph at width: the connecting
// words in the muted ink, each token's words in ink (or the accent) at the
// stage weight, after its glyph and pictures, which stand inline. A glyph
// sits on the baseline at reelGlyph of the cap height; a picture is
// reelPicCap of it, as far above the baseline as the line's ascent allows
// and the rest below it, so a line holding one keeps the paragraph's
// leading.
func shapeParagraph(sents []sentence, st paraStyle, width float32, rtl bool) *paraShape {
	ink, muted := theme.C("ink"), theme.C("ink-muted")
	mark := ink
	if st.accent != (ui.Color{}) {
		mark = st.accent
	}
	markWeight := 700
	if st.mark != 0 {
		markWeight = st.mark
	}
	font := ui.Font{Family: theme.FontFamily, Size: st.size, Weight: 500, LineHeight: st.lh}
	m := font.Metrics()
	half := (st.size*st.lh - (m.Ascent + m.Descent)) / 2
	above, below := float32(math.Floor(float64(m.Ascent+half))), float32(math.Floor(float64(m.Descent+half)))
	cap := reelCap * st.size
	glyph := round32(reelGlyph * cap)
	pic := round32(reelPicCap * cap)
	picUp := min(pic, above)
	picDown := min(pic-picUp, max(below, 0))
	pic = picUp + picDown

	var spans []ui.Span
	type objSpec struct {
		glyph *ui.SVG
		color ui.Color
		pic   reelPic
	}
	objs := map[int]objSpec{}
	at := 0 // UTF-16 offset of the next span
	add := func(sp ui.Span) {
		spans = append(spans, sp)
		at += len(utf16.Encode([]rune(sp.Text)))
	}
	// After a glyph or a picture: a space that no line breaks at, between
	// word joiners, so the pictures stay with the words they belong to.
	const nbsp = "\u2060\u00a0\u2060"
	for i, s := range sents {
		if i > 0 {
			add(ui.Span{Text: " ", Color: muted})
		}
		for _, run := range s.runs() {
			if run.tok < 0 || run.tok >= len(s.Tokens) {
				add(ui.Span{Text: run.text, Color: muted})
				continue
			}
			t := s.Tokens[run.tok]
			col := ink
			if t.Emph == emAccent {
				col = mark
			}
			if t.Glyph != "" {
				objs[at] = objSpec{glyph: theme.Icon(t.Glyph), color: col}
				add(ui.Span{Text: "\uFFFC", ObjectWidth: glyph, ObjectHeight: glyph})
				add(ui.Span{Text: nbsp})
			}
			for _, p := range t.Pics {
				objs[at] = objSpec{pic: p}
				add(ui.Span{Text: "\uFFFC", ObjectWidth: pic, ObjectHeight: picUp, ObjectDescent: picDown})
				add(ui.Span{Text: nbsp})
			}
			if t.Figure {
				for _, sp := range theme.FigureSpans(run.text) {
					sp.Color, sp.Weight = col, markWeight
					add(sp)
				}
			} else {
				add(ui.Span{Text: run.text, Color: col, Weight: markWeight})
			}
		}
	}
	dir := ui.LeftToRight
	if rtl {
		dir = ui.RightToLeft
	}
	l := ui.ShapeRichTextWith(spans, font, ui.TextShape{Width: width, Direction: dir})
	_, h := l.Size()
	ps := &paraShape{l: l, w: width, h: float32(math.Ceil(float64(h)))}
	for _, o := range l.Objects() {
		spec, ok := objs[o.Index]
		if !ok {
			continue
		}
		ps.objs = append(ps.objs, paraObj{rect: o.Rect, glyph: spec.glyph, color: spec.color, pic: spec.pic})
	}
	return ps
}

// paragraphEl is a shaped paragraph: one element read as its words, the
// text and glyphs painted from the shape, the pictures Artwork over their
// boxes (decoration: their names are in the words).
func (r *replay) paragraphEl(c *ui.Context, key string, ps *paraShape, plain string) ui.Element {
	muted := theme.C("ink-muted")
	box := ui.Box(c.Key(key)).Size(ps.w, ps.h).Shrink(0).Role(ui.RoleText).Label(plain)
	box.Draw(func(p *ui.Painter, rc ui.Rect) {
		p.TextLayout(ps.l, rc.X, rc.Y, muted)
		for _, o := range ps.objs {
			if o.glyph != nil {
				p.Icon(o.glyph, ui.Rect{X: rc.X + o.rect.X, Y: rc.Y + o.rect.Y, W: o.rect.W, H: o.rect.H}, o.color)
			}
		}
	})
	box.Children(func() {
		for i, o := range ps.objs {
			if o.glyph != nil {
				continue
			}
			kit.Artwork(c.Key("pic:"+strconv.Itoa(i)), r.env.Art, o.pic.Src, o.rect.H, kit.ArtOpts{Round: o.pic.Round, Edge: !o.pic.Round}).
				Absolute().Left(o.rect.X).Top(o.rect.Y)
		}
	})
	return box
}

// para builds a paragraph of the page at width in st; the year's first,
// whose minutes count up, counts.
func (r *replay) para(c *ui.Context, key string, p paragraph, st paraStyle, width float32, g reelGeom, e *entrance) ui.Element {
	if p.Count != nil && p.Count.To > 0 && p.Count.At != nil {
		return r.countPara(c, key, p, st, width, g, e)
	}
	return r.paragraphEl(c, key, r.shaped(p.Sentences, st, width, g.rtl), p.Plain())
}

// accentOf is the colour a page's emAccent tokens take: the accent of the
// cover whose colour hex is ("#rrggbb"), fitted to 4.5:1 against the stage
// (the dark ground, and the cover's wash under the dark scrim) as the album
// page fits a cover's accent; zero (ink) for a cover that reads as grey or
// none. Amber never: it is the cover's own hue.
func (r *replay) accentOf(hex string) ui.Color {
	if hex == "" {
		return ui.Color{}
	}
	d := &r.reel
	if c, ok := d.accents[hex]; ok {
		return c
	}
	if d.accents == nil {
		d.accents = map[string]ui.Color{}
	}
	var out ui.Color
	if hue := palette.AccentOf([]string{hex}); hue != "" {
		dark := palette.Of(palette.Dark)
		scrim := float64(theme.TokensFor(true).Scalar["backdrop-scrim"])
		bgs := []string{dark.Ground, palette.Over(hex, dark.Ground, scrim)}
		out = ui.Hex(palette.EnsureContrast(hue, bgs, palette.TextContrast))
	}
	d.accents[hex] = out
	return out
}

// leadStyle and bodyStyle are a page's two kinds of words at their base
// sizes: the lead (leadFit sizes it by how much it says) and the notes
// under it, each sentence a short line of its own, a clear step under the
// lead and larger than running text, with looser leading, their names and
// figures a weight lighter so they never compete with the lead.
func (g reelGeom) leadStyle(accent ui.Color) paraStyle {
	return paraStyle{size: g.lead, lh: reelLeadLH, accent: accent}
}

func (g reelGeom) bodyStyle(accent ui.Color) paraStyle {
	return paraStyle{size: max(round32(reelNote*g.body), 17), lh: reelNoteLH, mark: 600, accent: accent}
}

// leadStep is one of the lead's sizes, as a multiple of the base lead, and
// the most lines a lead may run to at it.
type leadStep struct {
	k     float32
	lines int
}

// The lead's sizes, largest first: a lead takes the largest it fits. A
// short lead fills the stage, a medium one takes the base size, a long one
// steps down. On a page whose list or cards follow the lead (listSteps) it
// starts a step down, so they fit under it; on a page with nothing but its
// lead the largest takes three lines.
var (
	leadSteps = [...]leadStep{{1.6, 2}, {1.3, 3}, {1, 3}, {0.85, 4}}
	listSteps = [...]leadStep{{1.3, 1}, {1, 2}, {0.85, 3}}
)

// leadFit is the lead's type in a column width wide: the largest step it
// fits. alone: the page has nothing but its lead; listed: a list or cards
// follow it.
func (r *replay) leadFit(g reelGeom, p paragraph, width float32, accent ui.Color, alone, listed bool) paraStyle {
	steps := leadSteps[:]
	if listed {
		steps = listSteps[:]
	}
	var st paraStyle
	for i, s := range steps {
		st = g.leadStyle(accent)
		st.size = max(round32(g.lead*s.k), 20)
		lines := s.lines
		if alone && i == 0 {
			lines = 3
		}
		if len(r.shaped(p.Sentences, st, width, g.rtl).l.Lines()) <= lines {
			break
		}
	}
	return st
}

// noteLines is how many lines one of the notes under the lead runs to
// before it steps down to the running-text size.
const noteLines = 2

// words builds the page's lead and the notes under it down a column width
// wide: the lead sized by leadFit, then each sentence of the body as a short
// line of its own, one lead line below the lead and a little apart from
// each other. It returns the room a list or cards leave above them: one
// lead line, the same air.
func (r *replay) words(c *ui.Context, g reelGeom, e *entrance, pg reelPage, width float32, listed bool) float32 {
	accent := r.accentOf(pg.Accent)
	alone := !listed && len(pg.Body.Sentences) == 0
	lead := r.leadFit(g, pg.Lead, width, accent, alone, listed)
	gap := round32(lead.size * lead.lh)
	if len(pg.Lead.Sentences) > 0 {
		e.line(r.para(c, "lead", pg.Lead, lead, width, g, e))
	}
	note := g.bodyStyle(accent)
	for i, s := range pg.Body.Sentences {
		st := note
		ps := r.shaped([]sentence{s}, st, width, g.rtl)
		if len(ps.l.Lines()) > noteLines {
			st.size = g.body
			ps = r.shaped([]sentence{s}, st, width, g.rtl)
		}
		top := round32(0.45 * note.size * note.lh)
		if i == 0 {
			top = gap
		}
		e.line(r.paragraphEl(c, "note:"+strconv.Itoa(i), ps, s.Plain()).Margin(top, 0, 0, 0))
	}
	return gap
}

// deckPage builds the page shown, between the bars and the strip, keyed by
// its generation so each arrival enters afresh: its transition first
// (under everything), then the page.
func (r *replay) deckPage(c *ui.Context, in reelInput, g reelGeom, ctx kit.ItemsCtx, reduced bool) {
	d := &r.reel
	d.choiceN, d.choiceAt = 0, -1
	if len(d.pages) == 0 {
		return
	}
	pg := d.pages[d.at]
	e := r.entrance(c, g, reduced)
	// The page's words and pictures take no pointer, so a click on them
	// reaches the stage under them; the welcome's, the guess's and the last
	// page's controls alone take it.
	box := ui.Box(c.Key("page:" + strconv.Itoa(d.gen))).Absolute().Top(g.pageTop).Height(g.stageH()).Left(g.left).Right(g.left)
	switch pg.Kind {
	case pageWelcome, pageGuess, pageThree:
		box.PassThrough()
	default:
		box.IgnoreInput(true)
	}
	box.Children(func() {
		if e.shift && e.clock.Since < shiftFor {
			// The material goes once the transition has run.
			c.After(shiftFor - e.clock.Since)
			ui.Box(c.Key("layers")).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true).Children(func() {
				r.layers(c, e.stage, specFor(in, pg, g), e.clock)
			})
		}
		switch pg.Kind {
		case pageWelcome:
			r.welcomePage(c, g, e, pg)
		case pageMonths:
			r.monthsPage(c, g, e, pg)
		case pageGuess:
			r.guessPage(c, g, e, pg)
		case pageMilestones:
			r.milestonesPage(c, g, e, pg)
		case pageThree:
			r.threePage(c, g, e, pg, in.Reel, ctx)
		default:
			r.wordsPage(c, g, e, pg)
		}
	})
	// The next page's covers, decoded before its transition moves them.
	if !reduced && d.at+1 < len(d.pages) {
		r.layerPrefetch(c, e.stage, specFor(in, d.pages[d.at+1], g))
	}
}

// specFor is the transition into pg, ending on its large picture where it
// stands in the page's box (wordsPage centres it at the end of the line).
func specFor(in reelInput, pg reelPage, g reelGeom) layerSpec {
	spec := layersOf(in, pg)
	if spec.End != nil && pg.Picture != nil {
		r := g.pictureRect()
		spec.End.Rect = ui.Rect{X: r.X - g.left, Y: r.Y - g.pageTop, W: r.W, H: r.H}
	}
	return spec
}

// pictureEl is the page's large picture: round for an artist, as artists
// are everywhere in Sona; the item's looping motion artwork where it has
// one and the motion policy allows it (it honours reduced motion and the
// setting), else the still.
func (r *replay) pictureEl(c *ui.Context, pic *pagePicture, size float32) ui.Element {
	if pic.Motion != "" {
		return kit.MotionCover(c.Key("picture"), r.env.Motion, r.env.Art, pic.Pic.Src, pic.Motion, size, kit.MotionOpts{Round: pic.Pic.Round, Overlay: true})
	}
	return kit.Artwork(c.Key("picture"), r.env.Art, pic.Pic.Src, size, kit.ArtOpts{Round: pic.Pic.Round, Edge: !pic.Pic.Round})
}

// wordsPage is the words in the column and the picture large at the end of
// the line, the words (lead and notes, one block) and the picture each
// centred in the stage's height, on the same axis.
func (r *replay) wordsPage(c *ui.Context, g reelGeom, e *entrance, pg reelPage) {
	ui.Row(c.Key("row")).FillWidth().FillHeight().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		width := g.colW
		if pg.Picture != nil {
			width = g.wordsW
		}
		ui.Column(c.Key("words")).Width(width).Shrink(0).Children(func() {
			r.words(c, g, e, pg, width, false)
		})
		if pg.Picture != nil {
			e.picture(r.pictureEl(c, pg.Picture, g.pic).Shrink(0))
		}
	})
}

// collageSlot is a cover of the welcome's collage, in the collage's box
// (x, y of its free room, 0–1, from the start side) at depth 0 (back) to 2
// (front).
type collageSlot struct {
	x, y  float32
	depth int
}

// collageSlots are the collage's places, back to front: three layers that
// overlap, the front ones largest.
var collageSlots = [...]collageSlot{
	{0.05, 0.02, 0},
	{0.92, 0.10, 0},
	{0.55, 0.96, 0},
	{0.30, 0.20, 1},
	{0.98, 0.62, 1},
	{0.02, 0.78, 1},
	{0.62, 0.30, 2},
	{0.18, 0.52, 2},
	{0.80, 0.86, 2},
}

// collageDepth is each layer's size (of the stage's height) and opacity.
var collageDepth = [3]struct{ size, alpha float32 }{{0.2, 0.42}, {0.27, 0.7}, {0.36, 1}}

// welcomePage is the title and Get started at the start side, and the
// year's top covers in layers at the end side. The deck waits here until
// the visitor starts it.
func (r *replay) welcomePage(c *ui.Context, g reelGeom, e *entrance, pg reelPage) {
	d := &r.reel
	collageW := round32(0.5 * g.fullW)
	wordsW := g.fullW - collageW - g.gap
	if len(pg.Collage) == 0 {
		wordsW = g.colW
	}
	words := ui.Column(c.Key("welcome")).Absolute().Top(0).Bottom(0).Width(wordsW).Justify(ui.Center).PassThrough()
	if g.rtl {
		words.Right(0)
	} else {
		words.Left(0)
	}
	words.Children(func() {
		e.line(r.para(c, "title", pg.Lead, paraStyle{size: g.title, lh: reelTitleLH, accent: r.accentOf(pg.Accent)}, wordsW, g, e))
		if len(pg.Body.Sentences) > 0 {
			e.line(r.para(c, "body", pg.Body, g.bodyStyle(ui.Color{}), wordsW, g, e).Margin(round32(0.7*g.body), 0, 0, 0))
		}
		start := ui.Row(c.Key("start")).Margin(round32(40*g.s), 0, 0, 0).PassThrough()
		start.Children(func() {
			if kit.Button(c.Key("go"), i18n.T("Get started"), kit.ButtonOpts{Variant: kit.Default, Size: kit.SizeLG, Keys: []string{"Enter"}}).Clicked() {
				d.next(c.Now())
			}
		})
		e.line(start)
	})
	if len(pg.Collage) == 0 {
		return
	}
	stageH := g.stageH()
	collage := ui.Box(c.Key("collage")).Absolute().Top(0).Bottom(0).Width(collageW).IgnoreInput(true)
	if g.rtl {
		collage.Left(0)
	} else {
		collage.Right(0)
	}
	collage.Children(func() {
		n := min(len(pg.Collage), len(collageSlots))
		for depth := range 3 {
			for i := range n {
				sl := collageSlots[i]
				if sl.depth != depth {
					continue
				}
				dp := collageDepth[depth]
				size := round32(dp.size * stageH)
				x := round32(sl.x * max(collageW-size, 0))
				if g.rtl {
					x = collageW - size - x
				}
				y := round32(sl.y * max(stageH-size, 0))
				p := pg.Collage[i]
				art := kit.Artwork(c.Key("c:"+strconv.Itoa(i)), r.env.Art, p.Src, size, kit.ArtOpts{Round: p.Round, Edge: !p.Round}).
					Absolute().Left(x).Top(y).Opacity(dp.alpha)
				e.pose(art, time.Duration(2-depth)*enterStep, ui.Pose{Y: float32(depth+1) * 2 * e.rise, Fade: 1})
			}
		}
	})
}

// guessPage is the guess before the top song, the reel's one page to answer:
// the question, a line saying so, then the year's three most played songs
// (in an order that is not their ranks) as buttons across the page, each its
// cover, title and artist, with its key (1, 2, 3) as a keycap apart under
// them, so it never reads as a rank. The pointer over a choice, or the
// keyboard's focus on it, rings its cover and holds the other two back, so
// the three read as things to pick. A pick, a click or the key, opens the
// song page, which answers it; Next or Space moves on without one. Nothing
// here moves by itself, so reduced motion changes nothing but the fades.
func (r *replay) guessPage(c *ui.Context, g reelGeom, e *entrance, pg reelPage) {
	d := &r.reel
	gap := round32(48 * g.s)
	colW := float32(math.Floor(float64((g.fullW - gap*2) / 3)))
	pic := min(colW, round32(0.3*g.vh))
	note := g.bodyStyle(ui.Color{})
	tk := theme.Current()
	ring := max(round32(3*g.s), 2)
	hot := ""
	// The deck moves on by itself only while it runs.
	hint := i18n.T("Pick one, or go on for the answer.")
	if r.reelRuns() {
		hint = i18n.T("Pick one, or wait for the answer.")
	}
	ui.Column(c.Key("guess")).FillWidth().FillHeight().Justify(ui.Center).PassThrough().Children(func() {
		top := r.words(c, g, e, pg, g.colW, true)
		e.line(g.text(c, "hint", hint, note.size, reelNoteLH, 500, "ink-muted", 2).
			Margin(round32(12*g.s), 0, 0, 0))
		row := ui.Row(c.Key("choices")).Gap(gap).Margin(top, 0, 0, 0).AlignItems(ui.Start).PassThrough()
		row.Children(func() {
			for i, it := range pg.Choices {
				if i >= 3 {
					break
				}
				key := strconv.Itoa(i + 1)
				desc := i18n.T("Key {n}", "n", key)
				if it.Subtitle != "" {
					desc = i18n.T("{artist}, key {n}", "artist", it.Subtitle, "n", key)
				}
				b := ui.ButtonBase(c.Key("choice:" + it.ID)).Width(colW).Shrink(0).Radius(tk.Radius["sm"]).Label(it.Name).
					Description(desc).Justify(ui.Start).Cursor(ui.CursorPointer)
				on := b.Hovered() || b.FocusVisible()
				if on {
					hot = it.ID
				}
				if b.FocusWithin() {
					d.choiceAt = i
				}
				b.Children(func() {
					card := ui.Column(c.Key("card")).Width(colW).Gap(round32(4 * g.s))
					fadeTo(card, "back", d.guessHot == "" || d.guessHot == it.ID, 1, 0.5)
					card.Children(func() {
						ui.Box(c.Key("cover")).Size(pic, pic).Margin(0, 0, round32(14*g.s), 0).Children(func() {
							kit.Artwork(c.Key("art"), r.env.Art, artOf(it, true), pic, kit.ArtOpts{Edge: true})
							kit.Fade(ui.Box(c.Key("ring")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
								Radius(tk.Radius["sm"]).Border(ring, theme.C("ink")).IgnoreInput(true), on)
						})
						g.text(c, "name", it.Name, note.size, 1.25, 700, "ink", 2).Role(ui.RoleNone)
						if it.Subtitle != "" {
							g.text(c, "by", it.Subtitle, note.size, 1.25, 500, "ink-muted", 1).Role(ui.RoleNone)
						}
						ui.Row(c.Key("key")).Margin(round32(10*g.s), 0, 0, 0).AccessHidden(true).Children(func() {
							kit.Keycaps(c, key)
						})
					})
				})
				if kit.ClickOnce(b) {
					d.pick(it.ID, c.Now())
				}
				b.Bind(&d.choices[i])
				d.choiceN = i + 1
				e.line(b)
			}
		})
	})
	// The choice under the pointer is known only once its button is built,
	// so the other two are held back from the next build.
	if hot != d.guessHot {
		d.guessHot = hot
		c.Invalidate()
	}
}

// fadeTo eases e's opacity to full where on and to off otherwise, over the
// press time (at once under reduced motion).
func fadeTo(e ui.Element, key string, on bool, full, off float32) {
	to := off
	if on {
		to = full
	}
	if theme.ReducedMotion() {
		e.Opacity(to)
		return
	}
	e.Opacity(e.Animate(key, to, theme.Current().Motion["press"].Duration))
}

// monthsPage is the words, then the months in calendar order across the
// page's whole width, six a row where the names have room and else four
// (the year in halves or thirds), each its artist's picture, the month's
// short name and the artist's name, arriving one after another; the months
// the words are about stand out (their names in ink, the others' pictures
// held back). The cells scale with the stage as the lead does, so the grid
// takes its share of the height.
func (r *replay) monthsPage(c *ui.Context, g reelGeom, e *entrance, pg reelPage) {
	gapX, gapY := round32(40*g.s), round32(34*g.s)
	nameSz := max(round32(34*g.s), 16)
	cell := func(cols int) (w, pic float32) {
		w = float32(math.Floor(float64((g.fullW - gapX*float32(cols-1)) / float32(cols))))
		return w, round32(min(124*g.s, 0.36*w))
	}
	cols := 6
	if w, pic := cell(6); w-pic-round32(18*g.s) < monthNameEms*nameSz {
		cols = 4
	}
	cellW, pic := cell(cols)
	hasRun := false
	for _, m := range pg.Months {
		hasRun = hasRun || m.Led
	}
	ui.Column(c.Key("months")).FillWidth().FillHeight().Justify(ui.Center).Children(func() {
		top := r.words(c, g, e, pg, g.colW, true)
		grid := ui.Column(c.Key("grid")).Width(g.fullW).Gap(gapY).Margin(top, 0, 0, 0).Role(ui.RoleList).Label(i18n.T("Top Artist by Month"))
		grid.Children(func() {
			for row := 0; row*cols < len(pg.Months); row++ {
				ui.Row(c.Key("r:" + strconv.Itoa(row))).Gap(gapX).Children(func() {
					for i := row * cols; i < min((row+1)*cols, len(pg.Months)); i++ {
						m := pg.Months[i]
						r.monthCell(c, g, e, m, i, cellW, pic, nameSz, hasRun)
					}
				})
			}
		})
	})
}

// monthNameEms is the room, in ems of the name's size, a month's name needs
// beside its picture for six months a row.
const monthNameEms = 8

// monthCell is one month: its picture, the month's short name and the
// artist's name. A name wraps at its spaces to two lines and then ends in
// an ellipsis; a word too long for its line never breaks inside: the name
// stays on one line and ends in an ellipsis (the whole name is the cell's
// name and its tooltip).
func (r *replay) monthCell(c *ui.Context, g reelGeom, e *entrance, m monthCell, i int, w, pic, nameSz float32, hasRun bool) {
	month := time.Month(min(max(m.Month, 1), 12))
	name := i18n.T("No top artist")
	if m.Artist != nil {
		name = m.Artist.Name
	}
	textW := w - pic - round32(18*g.s)
	cell := ui.Row(c.Key("m:" + strconv.Itoa(i))).Width(w).Shrink(0).Gap(round32(18 * g.s)).AlignItems(ui.Center).
		Role(ui.RoleListItem).Label(i18n.T("{month}: {name}", "month", i18n.MonthName(month), "name", name)).Tooltip(name)
	cell.Children(func() {
		var art ui.Element
		if m.Artist != nil {
			art = kit.Artwork(c.Key("art"), r.env.Art, artOf(*m.Artist, false), pic, kit.ArtOpts{Round: true})
		} else {
			art = ui.Box(c.Key("none")).Size(pic, pic).Radius(pic / 2).Background(theme.C("ink").Alpha(0.08))
		}
		art.Shrink(0)
		if hasRun && !m.Led {
			art.Opacity(0.5)
		}
		ui.Column(c.Key("words")).Width(textW).Shrink(0).Children(func() {
			mt := g.text(c, "month", i18n.ShortMonth(month), max(round32(26*g.s), 14), 1.3, 600, "ink-muted", 1).Role(ui.RoleNone)
			if m.Led {
				mt.TextColor(theme.C("ink"))
			}
			tone := "ink"
			if m.Artist == nil {
				tone = "ink-muted"
			}
			nm := g.text(c, "name", name, nameSz, 1.25, 700, tone, 2).Ellipsis("…").Role(ui.RoleNone)
			if longestWord(name)*wordEm*nameSz > textW {
				nm.SingleLine()
			}
		})
	})
	e.pose(cell, time.Duration(2+i)*monthStep, ui.Pose{Y: e.rise, Fade: 1})
}

// wordEm is a generous width of one character of a name at its weight, in
// ems: a word longer than its line at this width is set on one line with an
// ellipsis rather than broken inside.
const wordEm = 0.62

// longestWord is the length, in characters, of s's longest word.
func longestWord(s string) float32 {
	n := 0
	for _, w := range strings.Fields(s) {
		n = max(n, utf8.RuneCountInString(w))
	}
	return float32(n)
}

// ladderUnit is a milestone's figure with its unit: "50,000 minutes" (the
// ladder's name).
func ladderUnit(kind string, v int) string {
	switch kind {
	case services.ReplayMilestoneSongs:
		return i18n.T("{n, plural, one {# song} other {# songs}}", "n", v)
	case services.ReplayMilestoneArtists:
		return i18n.T("{n, plural, one {# artist} other {# artists}}", "n", v)
	}
	return i18n.T("{n, plural, one {# minute} other {# minutes}}", "n", v)
}

// ladderKind is the unit alone, for the figure v: "minutes", under it.
func ladderKind(kind string, v int) string {
	switch kind {
	case services.ReplayMilestoneSongs:
		return i18n.T("{n, plural, one {song} other {songs}}", "n", v)
	case services.ReplayMilestoneArtists:
		return i18n.T("{n, plural, one {artist} other {artists}}", "n", v)
	}
	return i18n.T("{n, plural, one {minute} other {minutes}}", "n", v)
}

// milestonesPage is the words, then each kind of milestone as a ladder: the
// highest reached as a figure in ink at the largest lead size with its kind
// on a smaller line under it, then the ones below it stepping down in the
// muted ink at the notes' size. Nothing in a ladder is cut: a figure that
// does not fit its column wraps.
func (r *replay) milestonesPage(c *ui.Context, g reelGeom, e *entrance, pg reelPage) {
	const rungs = 4
	ui.Column(c.Key("milestones")).FillWidth().FillHeight().Justify(ui.Center).Children(func() {
		top := r.words(c, g, e, pg, g.colW, len(pg.Ladders) > 0)
		if len(pg.Ladders) == 0 {
			return
		}
		gap := round32(64 * g.s)
		colW := float32(math.Floor(float64((g.colW - gap*float32(len(pg.Ladders)-1)) / float32(len(pg.Ladders)))))
		figure := round32(leadSteps[0].k * g.lead)
		note := g.bodyStyle(ui.Color{})
		row := ui.Row(c.Key("ladders")).Gap(gap).Margin(top, 0, 0, 0).AlignItems(ui.Start).Role(ui.RoleList).Label(i18n.T("Milestones"))
		row.Children(func() {
			for li, l := range pg.Ladders {
				if len(l.Values) == 0 {
					continue
				}
				top := l.Values[len(l.Values)-1]
				col := ui.Column(c.Key("l:" + strconv.Itoa(li))).Width(colW).Shrink(0).Gap(round32(10 * g.s)).Role(ui.RoleListItem).Label(ladderUnit(l.Kind, top))
				col.Children(func() {
					theme.Tabular(c.Key("top"), i18n.FormatNumber(float64(top))).FontSize(figure).FixedLineHeight(round32(figure * reelLeadLH)).FontWeight(700).
						TextColor(theme.C("ink")).Role(ui.RoleNone)
					g.text(c, "kind", ladderKind(l.Kind, top), note.size, note.lh, 500, "ink-muted", 0).Margin(0, 0, round32(10*g.s), 0).Role(ui.RoleNone)
					shown := 0
					for i := len(l.Values) - 2; i >= 0 && shown < rungs; i-- {
						shown++
						theme.Tabular(c.Key("v:"+strconv.Itoa(i)), i18n.FormatNumber(float64(l.Values[i]))).FontSize(note.size).
							FixedLineHeight(round32(note.size * note.lh)).FontWeight(500).TextColor(theme.C("ink-muted").Alpha(1 - 0.14*float32(shown-1))).
							Role(ui.RoleNone)
					}
				})
				e.line(col)
			}
		})
	})
}

// threePage is the year in three: the words, then the top artist's, song's
// and album's pictures across the page's whole width with their names and
// artists, then what to do next: play the Replay playlist (as the page's
// Play does), see the charts (the page under the reel) or watch again. The
// deck stops here.
func (r *replay) threePage(c *ui.Context, g reelGeom, e *entrance, pg reelPage, rl services.ReplayReel, ctx kit.ItemsCtx) {
	d := &r.reel
	gap := round32(48 * g.s)
	n := max(len(pg.Three), 1)
	colW := float32(math.Floor(float64((g.fullW - gap*float32(n-1)) / float32(n))))
	if n < 3 {
		colW = float32(math.Floor(float64((g.fullW - gap*2) / 3)))
	}
	pic := min(colW, round32(0.28*g.vh))
	note := g.bodyStyle(ui.Color{})
	ui.Column(c.Key("three")).FillWidth().FillHeight().Justify(ui.Center).PassThrough().Children(func() {
		top := r.words(c, g, e, pg, g.fullW, true)
		row := ui.Row(c.Key("cards")).Gap(gap).Margin(top, 0, 0, 0).AlignItems(ui.Start).IgnoreInput(true)
		row.Children(func() {
			for i, t := range pg.Three {
				round := t.Item.Kind == services.ItemArtist
				card := ui.Column(c.Key("t:" + strconv.Itoa(i))).Width(colW).Shrink(0).Gap(round32(4 * g.s)).Role(ui.RoleGroup).Label(t.Label)
				card.Children(func() {
					art := kit.Artwork(c.Key("art"), r.env.Art, artOf(t.Item, true), pic, kit.ArtOpts{Round: round, Edge: !round}).Margin(0, 0, round32(14*g.s), 0)
					if i == 0 {
						e.picture(art)
					}
					g.text(c, "name", t.Item.Name, note.size, 1.25, 700, "ink", 2)
					if t.Item.Subtitle != "" {
						g.text(c, "by", t.Item.Subtitle, note.size, 1.25, 500, "ink-muted", 1)
					}
					g.text(c, "kind", t.Label, g.small, 1.3, 600, "ink-muted", 1).Margin(round32(4*g.s), 0, 0, 0)
				})
				if i > 0 {
					e.line(card)
				}
			}
		})
		actions := ui.Row(c.Key("actions")).Gap(12).AlignItems(ui.Center).Margin(round32(36*g.s), 0, 0, 0).PassThrough()
		actions.Children(func() {
			if pl := rl.Playlist; pl != nil && ctx.Players.CanPlay(*pl) {
				if kit.Button(c.Key("play"), playLabel(rl.Period.Year), kit.ButtonOpts{Variant: kit.Default, Size: kit.SizeLG, Icon: "play", Filled: true}).Clicked() {
					ctx.Players.PlayItem(*pl)
				}
			}
			if kit.Button(c.Key("charts"), i18n.T("See the charts"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeLG}).Clicked() {
				r.closeReel()
			}
			if kit.Button(c.Key("again"), i18n.T("Watch again"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeLG, Icon: "rotate-ccw"}).Clicked() {
				d.restart(c.Now())
			}
		})
		e.line(actions)
	})
}

// countPara is the year's first paragraph, whose minutes count up once, the
// first time the page shows after the reel opens (and after Watch again),
// over about a second, eased out, as the paragraph enters; then it stands.
// The count is painted from the clock over the steps shaped once as the
// page arrives: no build, layout or shaping per frame. With reduced motion
// the final figure stands at once.
func (r *replay) countPara(c *ui.Context, key string, p paragraph, st paraStyle, width float32, g reelGeom, e *entrance) ui.Element {
	d := &r.reel
	now := c.Now()
	reduced := e.still
	if !reduced && !d.counted {
		// The count starts as the paragraph enters: after the transition.
		d.counted, d.countAt = true, d.arrived.Add(e.offset)
	}
	if !d.shift && d.countAt.After(now) {
		// The transition was skipped: the words are here, and the count begins.
		d.countAt = now
	}
	start := d.countAt
	final := r.shaped(p.Sentences, st, width, g.rtl)
	t := now.Sub(start)
	if reduced || t >= countFor {
		return r.paragraphEl(c, key, final, p.Plain())
	}
	c.After(countFor - t)
	k := countKey{to: p.Count.To, text: paraKeyText(p.Sentences), style: st, width: width, rtl: g.rtl, rev: i18n.Revision()}
	if d.count == nil || d.count.key != k {
		d.count = shapeCount(k, p.Count, st, width, g.rtl)
	}
	cs, from := d.count, start
	muted := theme.C("ink-muted")
	return ui.Box(c.Key(key)).Size(cs.w, cs.h).Shrink(0).Role(ui.RoleText).Label(p.Plain()).Draw(func(pt *ui.Painter, rc ui.Rect) {
		i := countSteps - 1
		if t := pt.Now().Sub(from); t < countFor {
			f := 0.0
			if t > 0 {
				f = 1 - math.Pow(2, -10*float64(t)/float64(countFor))
			}
			i = min(int(math.Round(f*float64(countSteps-1))), countSteps-1)
			kit.AnimationFrames(pt)
		}
		s := cs.steps[i]
		pt.TextLayout(s.l, rc.X, rc.Y, muted)
		for _, o := range s.objs {
			if o.glyph != nil {
				pt.Icon(o.glyph, ui.Rect{X: rc.X + o.rect.X, Y: rc.Y + o.rect.Y, W: o.rect.W, H: o.rect.H}, o.color)
			}
		}
	})
}

// countKey is what the count's steps are shaped for.
type countKey struct {
	to    int
	text  string
	style paraStyle
	width float32
	rtl   bool
	rev   uint64
}

// countShape is the count's steps, each the whole paragraph with the figure
// on its way up, shaped once.
type countShape struct {
	key   countKey
	steps []*paraShape
	w, h  float32
}

func shapeCount(k countKey, rc *recount, st paraStyle, width float32, rtl bool) *countShape {
	s := &countShape{key: k, steps: make([]*paraShape, countSteps), w: width}
	for i := range countSteps {
		v := int(math.Round(float64(rc.To) * float64(i) / float64(countSteps-1)))
		ps := shapeParagraph(rc.At(v), st, width, rtl)
		s.h = max(s.h, ps.h)
		s.steps[i] = ps
	}
	return s
}
