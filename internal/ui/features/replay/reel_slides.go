package replay

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	mygostyle "github.com/egoist/mygo/style"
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

// reelObject is the character an inline object (a glyph or a picture)
// stands in. MyGo documents the object replacement character (U+FFFC), but
// no font Sona ships has it: each system sets it in a fallback font of its
// own, and MyGo takes that font's ascent and descent into the line the
// object stands in, so a line with a picture grew by what the system had
// installed and the page's text moved with it. An em dash is in the
// interface font, breaks as U+FFFC does (before and after) and reads as it
// does, a neutral without a script. It is not a space: MyGo gives a space
// its font has no glyph for the width of a space, not the object's.
const reelObject = "\u2014"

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
func (g reelGeom) text(key, s string, size, lh float32, weight int, tone string, lines int) ui.Element {
	return ui.Text(s).Key(key).Style(mygostyle.FontSize(size), mygostyle.FixedLineHeight(round32(size*lh)), mygostyle.FontWeight(weight),
		mygostyle.TextColor(theme.C(tone)), mygostyle.MaxLines(lines), mygostyle.TextAlign(mygostyle.Start))
}

// entrance poses a page's parts as it arrives: they stand where they come
// from (lower and gone) and rise and fade in to their places, one after
// another, as poses that only paint (keyframes from the page's arrival). After
// a transition they stand hidden while it runs (hold: the words, lists and
// cards never show under the moving artwork), and enter from where they waited
// once it has ended. With reduced motion they stand at once, and so do the
// parts of a page made anew once its entrance is over (the window's size
// changed).
type entrance struct {
	still  bool
	hold   time.Duration
	rise   float32
	n      int
	clock  layerClock
	stage  layerStage
	shift  bool
	offset time.Duration
	ease   ui.Easing
}

// entranceLen is how long a page's entrance takes at the longest: its
// transition, the months one after another, and the last one's rise.
const entranceLen = shiftFor + 14*monthStep + enterFor

func (r *replay) entrance(g reelGeom, reduced bool) *entrance {
	c := ui.Current()
	d := &r.reel
	e := &entrance{still: reduced, rise: round32(enterRise * g.ss), ease: theme.Current().Motion["climb"].Ease}
	e.stage = layerStage{W: g.fullW, H: g.stageH(), S: g.s, RTL: g.rtl}
	since := max(c.Now().Sub(d.arrived), 0)
	e.clock = layerClock{Since: since}
	first := d.entered != d.gen
	d.entered = d.gen
	if !reduced && d.shift {
		e.shift, e.offset = true, shiftFor
		if since < shiftFor {
			// The words wait until the transition has ended.
			e.hold = shiftFor - since
			gen := d.gen
			ui.OnCleanup(c.After(e.hold, func() {
				if d.gen == gen {
					d.released = gen
				}
			}))
		} else {
			d.released = d.gen
		}
	}
	if !first && since >= entranceLen {
		e.still = true
	}
	return e
}

// line poses the page's next block of words.
func (e *entrance) line(el ui.Element) ui.Element {
	e.n++
	return e.pose(el, time.Duration(e.n-1)*enterStep, 0, e.rise, 1)
}

// picture poses the page's large picture: after a transition it is the
// picture the transition ends on (heroPose); else it settles once, from a
// little to the side, fading in. It moves and fades and never scales (a
// cover clips its corners).
func (e *entrance) picture(el ui.Element) ui.Element {
	if e.shift && !e.still {
		return heroPose(el, e.stage, e.clock)
	}
	return e.pose(el, 0, 3*e.rise, 0, 1)
}

// pose has el rise from (x, y) away from its place and fade in to opacity
// base, delay after the words' hold, over enterFor.
func (e *entrance) pose(el ui.Element, delay time.Duration, x, y, base float32) ui.Element {
	if e.still {
		if base < 1 {
			el.Style(mygostyle.Opacity(base))
		}
		return el
	}
	start := e.hold + delay
	frames := []ui.Keyframe{{Value: 1}}
	if start > 0 {
		frames = append(frames, ui.Keyframe{At: start, Value: 1})
	}
	frames = append(frames, ui.Keyframe{At: start + enterFor, Value: 0, Ease: e.ease})
	k := ui.Keyframes(frames, ui.KeyframeOptions{NonMotion: true})
	return el.Style(ui.LivePose(func() mygostyle.Transform { v := k.Get(); return mygostyle.Transform{X: x * v, Y: y * v} }),
		ui.LiveOpacity(func() float32 { return base * (1 - k.Get()) }))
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
	accent   mygostyle.Color
}

// paraObj is an inline object of a shaped paragraph: a glyph (painted with
// the text) or a picture (an Artwork element over its box), in the
// paragraph's DIPs.
type paraObj struct {
	rect  ui.Rect
	glyph *ui.SVG
	color mygostyle.Color
	pic   reelPic
}

// paraShape is a paragraph shaped once at its width: how many lines it
// runs to, its size, how to paint it and its objects. Shaped as the page
// arrives (and again only when the width, the type or the language change),
// never per frame.
type paraShape struct {
	lines int
	w, h  float32
	paint func(p *ui.Painter, x, y float32, c mygostyle.Color)
	objs  []paraObj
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
// leading. The whole paragraph is in tabular figures (a span's style carries
// no font features): its figures are FigureSpans'.
func shapeParagraph(sents []sentence, st paraStyle, width float32, rtl bool) *paraShape {
	ink, muted := theme.C("ink"), theme.C("ink-muted")
	mark := ink
	if st.accent != (mygostyle.Color{}) {
		mark = st.accent
	}
	markWeight := 700
	if st.mark != 0 {
		markWeight = st.mark
	}
	base := mygostyle.Of(mygostyle.Font(theme.FontFamily), mygostyle.FontSize(st.size), mygostyle.FontWeight(500), mygostyle.LineHeight(st.lh), mygostyle.FontFeatures("tnum"))
	// The font's extent above and below the baseline, which a line of the
	// paragraph's leading splits the rest of its height around.
	probe := ui.ShapeText("Hg", mygostyle.Of(mygostyle.Font(theme.FontFamily), mygostyle.FontSize(st.size), mygostyle.FontWeight(500)), 0)
	var ascent, descent float32
	if len(probe.Lines) > 0 {
		ascent, descent = probe.Lines[0].Ascent, probe.Lines[0].Descent
	}
	half := (st.size*st.lh - (ascent + descent)) / 2
	above, below := float32(math.Floor(float64(ascent+half))), float32(math.Floor(float64(descent+half)))
	cap := reelCap * st.size
	glyph := round32(reelGlyph * cap)
	pic := round32(reelPicCap * cap)
	picUp := min(pic, above)
	picDown := min(pic-picUp, max(below, 0))
	pic = picUp + picDown

	var spans []ui.Span
	type objSpec struct {
		glyph    *ui.SVG
		color    mygostyle.Color
		pic      reelPic
		w, above float32
	}
	objs := map[int]objSpec{}
	at := 0 // rune offset of the next span
	add := func(sp ui.Span) {
		spans = append(spans, sp)
		at += utf8.RuneCountInString(sp.Text)
	}
	// After a glyph or a picture: a space that no line breaks at, between
	// word joiners, so the pictures stay with the words they belong to.
	const nbsp = "\u2060\u00a0\u2060"
	// Every run is set as FigureSpans sets a figure: the whole paragraph is
	// tabular, and each separator in it is pulled back by the room tnum
	// opens after it.
	text := func(str string, look mygostyle.Attr) {
		for _, sp := range theme.FigureSpans(str, st.size) {
			sp.Style = mygostyle.Of(sp.Style, look)
			add(sp)
		}
	}
	for i, s := range sents {
		if i > 0 {
			text(" ", mygostyle.TextColor(muted))
		}
		for _, run := range s.runs() {
			if run.tok < 0 || run.tok >= len(s.Tokens) {
				text(run.text, mygostyle.TextColor(muted))
				continue
			}
			t := s.Tokens[run.tok]
			col := ink
			if t.Emph == emAccent {
				col = mark
			}
			if t.Glyph != "" {
				objs[at] = objSpec{glyph: theme.Icon(t.Glyph), color: col, w: glyph, above: glyph}
				add(ui.Span{Text: reelObject, ObjectWidth: glyph, ObjectHeight: glyph})
				add(ui.Span{Text: nbsp})
			}
			for _, p := range t.Pics {
				objs[at] = objSpec{pic: p, w: pic, above: picUp}
				add(ui.Span{Text: reelObject, ObjectWidth: pic, ObjectHeight: picUp, ObjectDescent: picDown})
				add(ui.Span{Text: nbsp})
			}
			text(run.text, mygostyle.Of(mygostyle.TextColor(col), mygostyle.FontWeight(markWeight)))
		}
	}
	l := ui.ShapeRichTextWith(spans, base, ui.TextShape{Width: width, RTL: rtl})
	ps := &paraShape{lines: len(l.Lines), w: width, h: float32(math.Ceil(float64(l.Height)))}
	ps.paint = func(p *ui.Painter, x, y float32, c mygostyle.Color) { p.TextSpans(l, spans, x, y, c) }
	for _, line := range l.Lines {
		for _, g := range line.Glyphs {
			if !g.Object {
				continue
			}
			spec, ok := objs[g.Cluster]
			if !ok {
				continue
			}
			ps.objs = append(ps.objs, paraObj{rect: ui.Rect{X: g.X, Y: g.Y - spec.above, W: spec.w, H: spec.w}, glyph: spec.glyph, color: spec.color, pic: spec.pic})
		}
	}
	return ps
}

// paragraphEl is a shaped paragraph: one element read as its words, the
// text and glyphs painted from the shape, the pictures Artwork over their
// boxes (decoration: their names are in the words).
func (r *replay) paragraphEl(key string, ps *paraShape, plain string) ui.Element {
	muted := theme.C("ink-muted")
	box := ui.Box().Key(key).Style(mygostyle.Width(ps.w), mygostyle.Height(ps.h), mygostyle.NoShrink(true)).Role(ui.RoleText).Label(plain)
	box.Draw(func(p *ui.Painter, rc ui.Rect) {
		ps.paint(p, rc.X, rc.Y, muted)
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
			kit.Artwork(r.env.Art, o.pic.Src, o.rect.H, kit.ArtOpts{Round: o.pic.Round, Edge: !o.pic.Round}).Key("pic:"+strconv.Itoa(i)).
				Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(o.rect.X), mygostyle.Top(o.rect.Y))
		}
	})
	return box
}

// para builds a paragraph of the page at width in st; the year's first,
// whose minutes count up, counts.
func (r *replay) para(key string, p paragraph, st paraStyle, width float32, g reelGeom, e *entrance) ui.Element {
	if p.Count != nil && p.Count.To > 0 && p.Count.At != nil {
		return r.countPara(key, p, st, width, g, e)
	}
	return r.paragraphEl(key, r.shaped(p.Sentences, st, width, g.rtl), p.Plain())
}

// accentOf is the colour a page's emAccent tokens take: the accent of the
// cover whose colour hex is ("#rrggbb"), fitted to 4.5:1 against the stage
// (the dark ground, and the cover's wash under the dark scrim) as the album
// page fits a cover's accent; zero (ink) for a cover that reads as grey or
// none. Amber never: it is the cover's own hue.
func (r *replay) accentOf(hex string) mygostyle.Color {
	if hex == "" {
		return mygostyle.Color{}
	}
	d := &r.reel
	if c, ok := d.accents[hex]; ok {
		return c
	}
	if d.accents == nil {
		d.accents = map[string]mygostyle.Color{}
	}
	var out mygostyle.Color
	if hue := palette.AccentOf([]string{hex}); hue != "" {
		dark := palette.Of(palette.Dark)
		scrim := float64(theme.TokensFor(true).Scalar["backdrop-scrim"])
		bgs := []string{dark.Ground, palette.Over(hex, dark.Ground, scrim)}
		out = mygostyle.Hex(palette.EnsureContrast(hue, bgs, palette.TextContrast))
	}
	d.accents[hex] = out
	return out
}

// leadStyle and bodyStyle are a page's two kinds of words at their base
// sizes: the lead (leadFit sizes it by how much it says) and the notes
// under it, each sentence a short line of its own, a clear step under the
// lead and larger than running text, with looser leading, their names and
// figures a weight lighter so they never compete with the lead.
func (g reelGeom) leadStyle(accent mygostyle.Color) paraStyle {
	return paraStyle{size: g.lead, lh: reelLeadLH, accent: accent}
}

func (g reelGeom) bodyStyle(accent mygostyle.Color) paraStyle {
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
func (r *replay) leadFit(g reelGeom, p paragraph, width float32, accent mygostyle.Color, alone, listed bool) paraStyle {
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
		if r.shaped(p.Sentences, st, width, g.rtl).lines <= lines {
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
func (r *replay) words(g reelGeom, e *entrance, pg reelPage, width float32, listed bool) float32 {
	accent := r.accentOf(pg.Accent)
	alone := !listed && len(pg.Body.Sentences) == 0
	lead := r.leadFit(g, pg.Lead, width, accent, alone, listed)
	gap := round32(lead.size * lead.lh)
	if len(pg.Lead.Sentences) > 0 {
		e.line(r.para("lead", pg.Lead, lead, width, g, e))
	}
	note := g.bodyStyle(accent)
	for i, s := range pg.Body.Sentences {
		st := note
		ps := r.shaped([]sentence{s}, st, width, g.rtl)
		if ps.lines > noteLines {
			st.size = g.body
			ps = r.shaped([]sentence{s}, st, width, g.rtl)
		}
		top := round32(0.45 * note.size * note.lh)
		if i == 0 {
			top = gap
		}
		e.line(r.paragraphEl("note:"+strconv.Itoa(i), ps, s.Plain()).Style(mygostyle.Margin(top, 0, 0, 0)))
	}
	return gap
}

// deckPage makes the page shown, between the bars and the strip: its
// transition first (under everything), then the page. The deck makes it anew
// for each arrival of a page, so it enters afresh.
func (r *replay) deckPage(in reelInput, g reelGeom, ctx kit.ItemsCtx, reduced bool) {
	d := &r.reel
	d.choices = [3]ui.Element{}
	if len(d.pages) == 0 {
		return
	}
	pg := d.pages[d.at]
	e := r.entrance(g, reduced)
	// The page's words and pictures take no pointer, so a click on them
	// reaches the stage under them; the welcome's, the guess's and the last
	// page's controls alone take it.
	box := ui.Box().Key("page:"+strconv.Itoa(d.gen)).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(g.pageTop), mygostyle.Height(g.stageH()),
		mygostyle.Left(g.left), mygostyle.Right(g.left))
	switch pg.Kind {
	case pageWelcome, pageGuess, pageThree:
		box.PassThrough(true)
	default:
		box.IgnoreInput(true)
	}
	box.Children(func() {
		if e.shift && e.clock.Since < shiftFor {
			// The material goes once the transition has run.
			ui.Box().Key("layers").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0)).
				IgnoreInput(true).Children(func() {
				r.layers(e.stage, specFor(in, pg, g), e.clock)
			})
		}
		switch pg.Kind {
		case pageWelcome:
			r.welcomePage(g, e, pg)
		case pageMonths:
			r.monthsPage(g, e, pg)
		case pageGuess:
			r.guessPage(g, e, pg)
		case pageMilestones:
			r.milestonesPage(g, e, pg)
		case pageThree:
			r.threePage(g, e, pg, in.Reel, ctx)
		default:
			r.wordsPage(g, e, pg)
		}
	})
	// The next page's covers, decoded before its transition moves them.
	if !reduced && d.at+1 < len(d.pages) {
		r.layerPrefetch(e.stage, specFor(in, d.pages[d.at+1], g))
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
func (r *replay) pictureEl(pic *pagePicture, size float32) ui.Element {
	if pic.Motion != "" {
		return kit.MotionCover(r.env.Motion, r.env.Art, pic.Pic.Src, pic.Motion, size, kit.MotionOpts{Round: pic.Pic.Round, Overlay: true}).Key("picture")
	}
	return kit.Artwork(r.env.Art, pic.Pic.Src, size, kit.ArtOpts{Round: pic.Pic.Round, Edge: !pic.Pic.Round}).Key("picture")
}

// wordsPage is the words in the column and the picture large at the end of
// the line, the words (lead and notes, one block) and the picture each
// centred in the stage's height, on the same axis.
func (r *replay) wordsPage(g reelGeom, e *entrance, pg reelPage) {
	ui.Row().Key("row").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
		width := g.colW
		if pg.Picture != nil {
			width = g.wordsW
		}
		ui.Column().Key("words").Style(mygostyle.Width(width), mygostyle.NoShrink(true)).Children(func() {
			r.words(g, e, pg, width, false)
		})
		if pg.Picture != nil {
			e.picture(r.pictureEl(pg.Picture, g.pic).Style(mygostyle.NoShrink(true)))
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
func (r *replay) welcomePage(g reelGeom, e *entrance, pg reelPage) {
	c := ui.Current()
	d := &r.reel
	collageW := round32(0.5 * g.fullW)
	wordsW := g.fullW - collageW - g.gap
	if len(pg.Collage) == 0 {
		wordsW = g.colW
	}
	words := ui.Column().Key("welcome").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Width(wordsW), mygostyle.Justify(mygostyle.Center)).PassThrough(true)
	if g.rtl {
		words.Style(mygostyle.Right(0))
	} else {
		words.Style(mygostyle.Left(0))
	}
	words.Children(func() {
		e.line(r.para("title", pg.Lead, paraStyle{size: g.title, lh: reelTitleLH, accent: r.accentOf(pg.Accent)}, wordsW, g, e))
		if len(pg.Body.Sentences) > 0 {
			e.line(r.para("body", pg.Body, g.bodyStyle(mygostyle.Color{}), wordsW, g, e).Style(mygostyle.Margin(round32(0.7*g.body), 0, 0, 0)))
		}
		start := ui.Row().Key("start").Style(mygostyle.Margin(round32(40*g.s), 0, 0, 0)).PassThrough(true)
		start.Children(func() {
			kit.Button(i18n.T("Get started"), kit.ButtonOpts{Variant: kit.Default, Size: kit.SizeLG, Keys: []string{"Enter"}}).Key("go").OnClick(func() {
				r.reelWake(c, c.Now())
				d.next(c.Now())
			})
		})
		e.line(start)
	})
	if len(pg.Collage) == 0 {
		return
	}
	stageH := g.stageH()
	collage := ui.Box().Key("collage").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Width(collageW)).IgnoreInput(true)
	if g.rtl {
		collage.Style(mygostyle.Left(0))
	} else {
		collage.Style(mygostyle.Right(0))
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
				art := kit.Artwork(r.env.Art, p.Src, size, kit.ArtOpts{Round: p.Round, Edge: !p.Round}).Key("c:"+strconv.Itoa(i)).
					Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(x), mygostyle.Top(y))
				e.pose(art, time.Duration(2-depth)*enterStep, 0, float32(depth+1)*2*e.rise, dp.alpha)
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
func (r *replay) guessPage(g reelGeom, e *entrance, pg reelPage) {
	c := ui.Current()
	d := &r.reel
	gap := round32(48 * g.s)
	colW := float32(math.Floor(float64((g.fullW - gap*2) / 3)))
	pic := min(colW, round32(0.3*g.vh))
	note := g.bodyStyle(mygostyle.Color{})
	tk := theme.Current()
	ring := max(round32(3*g.s), 2)
	// The deck moves on by itself only while it runs.
	hint := func() string {
		if r.reelRuns() {
			return i18n.T("Pick one, or wait for the answer.")
		}
		return i18n.T("Pick one, or go on for the answer.")
	}
	hot := ui.NewSignal("")
	type choice struct {
		id string
		on func() bool
	}
	var made []choice
	ui.Column().Key("guess").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Justify(mygostyle.Center)).PassThrough(true).Children(func() {
		top := r.words(g, e, pg, g.colW, true)
		e.line(ui.Text(hint).Key("hint").Style(mygostyle.FontSize(note.size), mygostyle.FixedLineHeight(round32(note.size*reelNoteLH)), mygostyle.FontWeight(500),
			mygostyle.TextColor(theme.C("ink-muted")), mygostyle.MaxLines(2), mygostyle.TextAlign(mygostyle.Start), mygostyle.Margin(round32(12*g.s), 0, 0, 0)))
		row := ui.Row().Key("choices").Style(mygostyle.Gap(gap), mygostyle.Margin(top, 0, 0, 0), mygostyle.Align(mygostyle.Start)).PassThrough(true)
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
				hovered := ui.NewSignal(false)
				b := ui.ButtonBase().Key("choice:"+it.ID).Style(mygostyle.Width(colW), mygostyle.NoShrink(true), mygostyle.Radius(tk.Radius["sm"]), mygostyle.Justify(mygostyle.Start), mygostyle.Cursor(mygostyle.CursorPointer)).
					Label(it.Name).Description(desc).OnHover(hovered.Set).Ref(&d.choices[i])
				id := it.ID
				mine := func() bool { return hovered.Get() || b.FocusVisible() }
				made = append(made, choice{id, mine})
				b.Children(func() {
					card := ui.Column().Key("card").Style(mygostyle.Width(colW), mygostyle.Gap(round32(4*g.s)))
					fadeTo(card, func() bool { h := hot.Get(); return h == "" || h == id }, 1, 0.5)
					card.Children(func() {
						ui.Box().Key("cover").Style(mygostyle.Width(pic), mygostyle.Height(pic), mygostyle.Margin(0, 0, round32(14*g.s), 0)).Children(func() {
							kit.Artwork(r.env.Art, artOf(it, true), pic, kit.ArtOpts{Edge: true}).Key("art")
							kit.Fade(ui.Box().Key("ring").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0),
								mygostyle.Radius(tk.Radius["sm"]), mygostyle.BorderWidth(ring), mygostyle.BorderColor(theme.C("ink"))).IgnoreInput(true), mine)
						})
						g.text("name", it.Name, note.size, 1.25, 700, "ink", 2).Role(ui.RoleNone)
						if it.Subtitle != "" {
							g.text("by", it.Subtitle, note.size, 1.25, 500, "ink-muted", 1).Role(ui.RoleNone)
						}
						ui.Row().Key("key").Style(mygostyle.Margin(round32(10*g.s), 0, 0, 0)).AccessHidden(true).Children(func() {
							kit.Keycaps(key)
						})
					})
				})
				kit.ClickOnce(b, func() {
					r.reelWake(c, c.Now())
					r.reelPick(id, c.Now())
				})
				e.line(b)
			}
		})
	})
	// The choice under the pointer or the focus holds the other two back.
	ui.Watch(func() string {
		for _, ch := range made {
			if ch.on() {
				return ch.id
			}
		}
		return ""
	}, func(id, _ string) { hot.Set(id) })
}

// fadeTo eases e's opacity to full where on holds and to off otherwise, over
// the press time (at once under reduced motion).
func fadeTo(e ui.Element, on func() bool, full, off float32) {
	attrs := []mygostyle.Attr{mygostyle.Opacity(func() float32 {
		if on() {
			return full
		}
		return off
	})}
	if !calm() {
		attrs = append(attrs, ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: theme.Current().Motion["press"].Duration}}))
	}
	e.Style(attrs...)
}

// monthsPage is the words, then the months in calendar order across the
// page's whole width, six a row where the names have room and else four
// (the year in halves or thirds), each its artist's picture, the month's
// short name and the artist's name, arriving one after another; the months
// the words are about stand out (their names in ink, the others' pictures
// held back). The cells scale with the stage as the lead does, so the grid
// takes its share of the height.
func (r *replay) monthsPage(g reelGeom, e *entrance, pg reelPage) {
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
	ui.Column().Key("months").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Justify(mygostyle.Center)).Children(func() {
		top := r.words(g, e, pg, g.colW, true)
		grid := ui.Column().Key("grid").Style(mygostyle.Width(g.fullW), mygostyle.Gap(gapY), mygostyle.Margin(top, 0, 0, 0)).Role(ui.RoleList).Label(i18n.T("Top Artist by Month"))
		grid.Children(func() {
			for row := 0; row*cols < len(pg.Months); row++ {
				ui.Row().Key("r:" + strconv.Itoa(row)).Style(mygostyle.Gap(gapX)).Children(func() {
					for i := row * cols; i < min((row+1)*cols, len(pg.Months)); i++ {
						m := pg.Months[i]
						r.monthCell(g, e, m, i, cellW, pic, nameSz, hasRun)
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
func (r *replay) monthCell(g reelGeom, e *entrance, m monthCell, i int, w, pic, nameSz float32, hasRun bool) {
	month := time.Month(min(max(m.Month, 1), 12))
	name := i18n.T("No top artist")
	if m.Artist != nil {
		name = m.Artist.Name
	}
	textW := w - pic - round32(18*g.s)
	cell := ui.Row().Key("m:"+strconv.Itoa(i)).Style(mygostyle.Width(w), mygostyle.NoShrink(true), mygostyle.Gap(round32(18*g.s)), mygostyle.Align(mygostyle.Center)).
		Role(ui.RoleListItem).Label(i18n.T("{month}: {name}", "month", i18n.MonthName(month), "name", name)).Tooltip(name)
	cell.Children(func() {
		var art ui.Element
		if m.Artist != nil {
			art = kit.Artwork(r.env.Art, artOf(*m.Artist, false), pic, kit.ArtOpts{Round: true}).Key("art")
		} else {
			art = ui.Box().Key("none").Style(mygostyle.Width(pic), mygostyle.Height(pic), mygostyle.Radius(pic/2), mygostyle.Background(theme.C("ink").Alpha(0.08)))
		}
		art.Style(mygostyle.NoShrink(true))
		if hasRun && !m.Led {
			art.Style(mygostyle.Opacity(0.5))
		}
		ui.Column().Key("words").Style(mygostyle.Width(textW), mygostyle.NoShrink(true)).Children(func() {
			mt := g.text("month", i18n.ShortMonth(month), max(round32(26*g.s), 14), 1.3, 600, "ink-muted", 1).Role(ui.RoleNone)
			if m.Led {
				mt.Style(mygostyle.TextColor(theme.C("ink")))
			}
			tone := "ink"
			if m.Artist == nil {
				tone = "ink-muted"
			}
			nm := g.text("name", name, nameSz, 1.25, 700, tone, 2).Style(mygostyle.Ellipsis("…")).Role(ui.RoleNone)
			if longestWord(name)*wordEm*nameSz > textW {
				nm.Style(mygostyle.SingleLine(true))
			}
		})
	})
	e.pose(cell, time.Duration(2+i)*monthStep, 0, e.rise, 1)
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
func (r *replay) milestonesPage(g reelGeom, e *entrance, pg reelPage) {
	const rungs = 4
	ui.Column().Key("milestones").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Justify(mygostyle.Center)).Children(func() {
		top := r.words(g, e, pg, g.colW, len(pg.Ladders) > 0)
		if len(pg.Ladders) == 0 {
			return
		}
		gap := round32(64 * g.s)
		colW := float32(math.Floor(float64((g.colW - gap*float32(len(pg.Ladders)-1)) / float32(len(pg.Ladders)))))
		figure := round32(leadSteps[0].k * g.lead)
		note := g.bodyStyle(mygostyle.Color{})
		row := ui.Row().Key("ladders").Style(mygostyle.Gap(gap), mygostyle.Margin(top, 0, 0, 0), mygostyle.Align(mygostyle.Start)).Role(ui.RoleList).Label(i18n.T("Milestones"))
		row.Children(func() {
			for li, l := range pg.Ladders {
				if len(l.Values) == 0 {
					continue
				}
				top := l.Values[len(l.Values)-1]
				col := ui.Column().Key("l:"+strconv.Itoa(li)).Style(mygostyle.Width(colW), mygostyle.NoShrink(true), mygostyle.Gap(round32(10*g.s))).Role(ui.RoleListItem).Label(ladderUnit(l.Kind, top))
				col.Children(func() {
					theme.Tabular(i18n.FormatNumber(float64(top)), figure).Key("top").Style(mygostyle.FontSize(figure), mygostyle.FixedLineHeight(round32(figure*reelLeadLH)),
						mygostyle.FontWeight(700), mygostyle.TextColor(theme.C("ink"))).Role(ui.RoleNone)
					g.text("kind", ladderKind(l.Kind, top), note.size, note.lh, 500, "ink-muted", 0).Style(mygostyle.Margin(0, 0, round32(10*g.s), 0)).Role(ui.RoleNone)
					shown := 0
					for i := len(l.Values) - 2; i >= 0 && shown < rungs; i-- {
						shown++
						theme.Tabular(i18n.FormatNumber(float64(l.Values[i])), note.size).Key("v:"+strconv.Itoa(i)).Style(mygostyle.FontSize(note.size),
							mygostyle.FixedLineHeight(round32(note.size*note.lh)), mygostyle.FontWeight(500), mygostyle.TextColor(theme.C("ink-muted").Alpha(1-0.14*float32(shown-1)))).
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
func (r *replay) threePage(g reelGeom, e *entrance, pg reelPage, rl services.ReplayReel, ctx kit.ItemsCtx) {
	c := ui.Current()
	gap := round32(48 * g.s)
	n := max(len(pg.Three), 1)
	colW := float32(math.Floor(float64((g.fullW - gap*float32(n-1)) / float32(n))))
	if n < 3 {
		colW = float32(math.Floor(float64((g.fullW - gap*2) / 3)))
	}
	pic := min(colW, round32(0.28*g.vh))
	note := g.bodyStyle(mygostyle.Color{})
	ui.Column().Key("three").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Justify(mygostyle.Center)).PassThrough(true).Children(func() {
		top := r.words(g, e, pg, g.fullW, true)
		row := ui.Row().Key("cards").Style(mygostyle.Gap(gap), mygostyle.Margin(top, 0, 0, 0), mygostyle.Align(mygostyle.Start)).IgnoreInput(true)
		row.Children(func() {
			for i, t := range pg.Three {
				round := t.Item.Kind == services.ItemArtist
				card := ui.Column().Key("t:"+strconv.Itoa(i)).Style(mygostyle.Width(colW), mygostyle.NoShrink(true), mygostyle.Gap(round32(4*g.s))).Role(ui.RoleGroup).Label(t.Label)
				card.Children(func() {
					art := kit.Artwork(r.env.Art, artOf(t.Item, true), pic, kit.ArtOpts{Round: round, Edge: !round}).Key("art").Style(mygostyle.Margin(0, 0, round32(14*g.s), 0))
					if i == 0 {
						e.picture(art)
					}
					g.text("name", t.Item.Name, note.size, 1.25, 700, "ink", 2)
					if t.Item.Subtitle != "" {
						g.text("by", t.Item.Subtitle, note.size, 1.25, 500, "ink-muted", 1)
					}
					g.text("kind", t.Label, g.small, 1.3, 600, "ink-muted", 1).Style(mygostyle.Margin(round32(4*g.s), 0, 0, 0))
				})
				if i > 0 {
					e.line(card)
				}
			}
		})
		actions := ui.Row().Key("actions").Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center), mygostyle.Margin(round32(36*g.s), 0, 0, 0)).PassThrough(true)
		actions.Children(func() {
			if pl := rl.Playlist; pl != nil && ctx.Players.CanPlay(*pl) {
				kit.Button(playLabel(rl.Period.Year), kit.ButtonOpts{Variant: kit.Default, Size: kit.SizeLG, Icon: "play", Filled: true}).Key("play").OnClick(func() {
					ctx.Players.PlayItem(*pl)
				})
			}
			kit.Button(i18n.T("See the charts"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeLG}).Key("charts").OnClick(r.closeReel)
			kit.Button(i18n.T("Watch again"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeLG, Icon: "rotate-ccw"}).Key("again").OnClick(func() {
				r.reelWake(c, c.Now())
				r.reelRestart(c.Now())
			})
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
func (r *replay) countPara(key string, p paragraph, st paraStyle, width float32, g reelGeom, e *entrance) ui.Element {
	c := ui.Current()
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
		return r.paragraphEl(key, final, p.Plain())
	}
	// The count is painted from the clock until it ends, then the paragraph
	// itself stands.
	counting := ui.NewSignal(true)
	ui.OnCleanup(c.After(countFor-t, func() { counting.Set(false) }))
	k := countKey{to: p.Count.To, text: paraKeyText(p.Sentences), style: st, width: width, rtl: g.rtl, rev: i18n.Revision()}
	if d.count == nil || d.count.key != k {
		d.count = shapeCount(k, p.Count, st, width, g.rtl)
	}
	cs, from := d.count, start
	muted := theme.C("ink-muted")
	holder := ui.Column().Key(key).Style(mygostyle.NoShrink(true))
	holder.Children(func() {
		keepOn(func() bool { return counting.Get() }, func(on bool) {
			if !on {
				r.paragraphEl(key, final, p.Plain())
				return
			}
			ui.Box().Key(key).Style(mygostyle.Width(cs.w), mygostyle.Height(cs.h), mygostyle.NoShrink(true)).Role(ui.RoleText).Label(p.Plain()).Draw(func(pt *ui.Painter, rc ui.Rect) {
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
				s.paint(pt, rc.X, rc.Y, muted)
				for _, o := range s.objs {
					if o.glyph != nil {
						pt.Icon(o.glyph, ui.Rect{X: rc.X + o.rect.X, Y: rc.Y + o.rect.Y, W: o.rect.W, H: o.rect.H}, o.color)
					}
				}
			})
		})
	})
	return holder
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
