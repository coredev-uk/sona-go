package player

import (
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/lyrics"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Full-Screen Lyrics sets the song's phrasing as its layout: lines climb a
// left column, the sung line and the ones around it all in one size. The
// numbers below are the contract's (docs/design.md, "Full-Screen Lyrics").
const (
	// stageLineDIP is the size of a line of timed lyrics, at stageRefH of
	// window height; it scales with the window's height. stageLadder is how
	// far it steps down when a line does not fit.
	stageLineDIP = 72
	stageRefH    = 1080
	// stagePlainDIP is the one size of lyrics that have no timing.
	stagePlainDIP = 64
	// stageFloorDIP is the smallest a line gets in a small window.
	stageFloorDIP = 22
	// stageMaxWrap is how many lines a line may wrap to before its size steps
	// down.
	stageMaxWrap = 2
	// stageLeft and stageWidth place the column: it starts at 8% of the
	// window's width and is 70% of it wide at most.
	stageLeft  = 0.08
	stageWidth = 0.70
	// stageFocus is where the sung line sits: its middle at 45% of the height.
	stageFocus = 0.45
	// stageReach is how many lines before and after the sung one count: the
	// two shown each way and one more, which is at rest and gone, so that
	// a line fades in and out as the column climbs.
	stageReach = 3
	// stageCut is how far the sung line may move and still be a climb; a seek
	// further than that is a cut.
	stageCut = 3
	// stageBuild is how many lines each way are built: the lines beyond
	// stageReach are gone but there, so that every line that a climb of up to
	// stageCut brings to the screen was posed in the frame before and glides in
	// from where it was, and none appears in place and over the others.
	stageBuild = stageReach + stageCut
	// stageSub is the size of a line's background vocals, romanisation and
	// translation, as a share of the line's.
	stageSub = 0.42
	// stageIndent is a duet's second voice's indent, in ems.
	stageIndent = 1.5
	// stageLineH is the line height, in ems.
	stageLineH = 1.05
	// stageWeight is the weight of every line (Schibsted Grotesk).
	stageWeight = 700
	// An instrumental gap's dots are sized from the line's font (dotsFor);
	// stageDotGap is the room under them, in ems.
	stageDotGap = 0.45
)

// stageLadder is the sizes, at stageRefH of window height, a line steps down
// through while it would wrap to more than stageMaxWrap lines: the first is the
// size of the sung line and of the lines around it.
var stageLadder = [...]float32{stageLineDIP, 58, 46, 40}

// stageGeom is the stage's size: what the lines are shaped for.
type stageGeom struct {
	w, h, scale float32
	left, colW  float32
	focus       float32
}

func newStageGeom(w, h float32) stageGeom {
	return stageGeom{
		w: w, h: h, scale: h / stageRefH,
		left: round32(stageLeft * w), colW: round32(stageWidth * w), focus: stageFocus * h,
	}
}

// stageSize is the type size of a step of stageLadder at a window's scale (its
// height over stageRefH).
func stageSize(step int, scale float32) float32 {
	return max(round32(stageLadder[step]*scale), stageFloorDIP)
}

// stageKey names one shaped text of a line.
type stageKey struct {
	line          int
	part          uint8 // 0 lead, 1 background, 2 pronunciation, 3 translation
	italic, whole bool
	size, width   float32
}

// stageBlock is one line shaped for the stage: its texts, its size and its
// height.
type stageBlock struct {
	step           int // the size's place in stageLadder; -1 for plain lyrics
	size, lineH    float32
	indent         float32
	lead           *kit.SweepText
	bg, pron, tr   *kit.SweepText
	shown          lyricsync.ShownLine
	leadTimed      bool
	other, headed  bool    // the duet's second voice; "Together" stands above it
	subGap         float32 // between the lead and each text under it
	h              float32 // the texts, without the heading
	headH, headGap float32 // the "Together" heading's height and its gap to the line
	dots           gapDots // an instrumental gap's dots before the line (dotsH 0: none)
	dotsH, dotsGap float32 // their height, and the room between them and what follows
}

// lines is how many lines the lead wrapped to.
func (b *stageBlock) lines() int { return int(math.Round(float64(b.lead.Height() / b.lineH))) }

// stage is Full-Screen Lyrics of one song: the lyrics' derived data, the
// lines shaped for the stage's size, where each of them stands in the column
// and the chrome's idle clock. A new song gets a new one. Main thread only.
type stage struct {
	songID string
	lyricsModel
	duet bool

	// fitted says what the shaped lines are for: they are shaped again
	// when it changes.
	fitted  bool
	g       stageGeom
	prefs   lyricsPrefsView
	reduced bool
	cache   map[stageKey]*kit.SweepText
	blocks  map[int]*stageBlock

	// The column: line origin+k's body starts tops[k] down from the origin.
	// It is laid out as far as the sung line needs, so a long song is not
	// shaped when it opens in the middle.
	origin int
	tops   []float32

	// The last frame's picture, for the keys and the tests.
	anchor, active int
	cursor         int // plain lyrics: the line the reader is at
	cursorSig      *ui.Signal[int]
	cut            bool
	colY           float32 // where the column was posed last (it was not before the first frame: anchor < 0)

	// The chrome (the wash's drift, the strip's idle clock) belongs to the
	// view, not to the song: it is made once as Full-Screen Lyrics opens.
	*stageChrome

	// in is what the cascade shows now (the lines' ranks and the climb), set
	// as the sung line changes; rev counts the times the column was laid out
	// from the start again.
	in  *ui.Signal[stageIn]
	rev *ui.Signal[int]
	// prevShift is the climb the column had before the last change.
	prevShift float32
}

// stageChrome is what Full-Screen Lyrics keeps across songs: the root, the
// wash and the strip are made once as it opens, and only the lyrics are made
// again for the next song. Main thread only.
type stageChrome struct {
	// The wash's drift: started, and when it began.
	driftAt time.Time
	drifted bool

	// The chrome: the last time the pointer moved or a key was pressed (zero:
	// not yet, so it starts hidden), where the pointer was (ptrSeen: it has
	// been over the view), and idle: the strip has been left alone for
	// idleAfter (it starts so).
	wake       time.Time
	ptrX, ptrY float32
	ptrSeen    bool
	idle       *ui.Signal[bool]
	cancelIdle func()
	// toolsW is the width of the strip's right controls (and the gap before
	// them) as last laid out: the strip is made again each time it comes
	// back, and keeps room for them from the first frame.
	toolsW *ui.Signal[float32]
}

func newStageChrome() *stageChrome {
	return &stageChrome{idle: ui.NewSignal(true), toolsW: ui.NewSignal(float32(0))}
}

func newStage(songID string, chrome *stageChrome) *stage {
	return &stage{songID: songID, stageChrome: chrome, anchor: -1, active: -1, rev: ui.NewSignal(0)}
}

// load derives what the stage needs from the lyrics, once per lyrics.
func (s *stage) load(l *services.Lyrics) {
	if !s.bind(l) {
		return
	}
	s.duet = false
	for _, v := range s.voices {
		s.duet = s.duet || v == lyricsync.VoiceTwo
	}
	s.fitted = false
}

// fit shapes for g, the choices and the motion setting: anything shaped for
// others is dropped.
func (s *stage) fit(g stageGeom, prefs lyricsPrefsView, reduced bool) {
	if s.fitted && s.g == g && s.prefs == prefs && s.reduced == reduced {
		return
	}
	s.fitted, s.g, s.prefs, s.reduced = true, g, prefs, reduced
	s.cache = map[stageKey]*kit.SweepText{}
	s.blocks = map[int]*stageBlock{}
	s.tops = s.tops[:0]
}

// sweep is the shaped text of a part of line i, shaped once for its size and
// width.
func (s *stage) sweep(k stageKey, ws []lyrics.Word, weight int, lineH float32) *kit.SweepText {
	if sw := s.cache[k]; sw != nil {
		return sw
	}
	lang := s.partLang(k.part)
	var sw *kit.SweepText
	if k.italic {
		sw = kit.NewSweepTextItalic(ws, lang, k.size, weight, lineH, k.width)
	} else {
		sw = kit.NewSweepText(ws, lang, k.size, weight, lineH, k.width)
	}
	s.cache[k] = sw
	return sw
}

// words are a text's words as a sweep takes them: the timed words, or the
// text as one word that is never lit.
func (s *stage) words(t lyricsync.Text) ([]lyrics.Word, bool) {
	if s.wordTimed && len(t.Words) > 0 {
		return sweepWords(t.Words, s.reduced), true
	}
	return []lyrics.Word{{Text: t.Text}}, false
}

// block is line i shaped: at the full size, or the next one down while it
// would wrap to more than stageMaxWrap lines.
func (s *stage) block(i int) *stageBlock {
	if b := s.blocks[i]; b != nil {
		return b
	}
	step := 0
	if !s.synced {
		step = -1
	}
	b := s.shape(i, step)
	for step >= 0 && step < len(stageLadder)-1 && b.lines() > stageMaxWrap {
		step++
		b = s.shape(i, step)
	}
	s.blocks[i] = b
	return b
}

// above is the room a line's body leaves above it for what leads it: the
// dots of an instrumental gap, and the "Together" heading.
func (b *stageBlock) above() float32 { return b.dotsH + b.dotsGap + b.headH + b.headGap }

func (s *stage) shape(i, step int) *stageBlock {
	ln := &s.lyr.Lines[i]
	g := s.g
	size := max(round32(stagePlainDIP*g.scale), stageFloorDIP)
	if step >= 0 {
		size = stageSize(step, g.scale)
	}
	b := &stageBlock{step: step, size: size, lineH: round32(size * stageLineH)}
	b.shown = lyricsync.Shown(ln, s.prefs)
	b.other = s.voices[i] == lyricsync.VoiceTwo
	b.headed = s.duet && s.voices[i] == lyricsync.VoiceAll && (i == 0 || s.voices[i-1] != lyricsync.VoiceAll)
	if b.other {
		b.indent = round32(size * stageIndent)
	}
	width := float32(math.Floor(float64((g.colW-b.indent)/sweepStep))) * sweepStep
	width = max(width, sweepStep)

	var ws []lyrics.Word
	ws, b.leadTimed = s.words(b.shown.Lead)
	b.lead = s.sweep(stageKey{i, 0, b.other, s.reduced, size, width}, ws, stageWeight, b.lineH)
	b.h = b.lead.Height()

	sub := max(round32(size*stageSub), 15)
	subH := round32(sub * 1.25)
	b.subGap = round32(size * 0.12)
	part := func(k uint8, t lyricsync.Text, weight int) *kit.SweepText {
		ws, _ := s.words(t)
		sw := s.sweep(stageKey{i, k, b.other, s.reduced, sub, width}, ws, weight, subH)
		b.h += b.subGap + sw.Height()
		return sw
	}
	if t := b.shown.Background; t.Text != "" || len(t.Words) > 0 {
		b.bg = part(1, t, 600)
	}
	if t := b.shown.Pronunciation; t != nil {
		b.pron = part(2, *t, 400)
	}
	if t := b.shown.Translation; t != "" {
		b.tr = part(3, lyricsync.Text{Text: t}, 400)
	}
	if b.headed {
		hs := max(round32(18*g.scale), 14)
		b.headH, b.headGap = round32(hs*1.3), 6
	}
	if s.synced && lyricsync.HasGap(s.gaps[i]) {
		b.dots = dotsFor(size)
		b.dotsH, b.dotsGap = b.dots.d, round32(size*stageDotGap)
	}
	return b
}

// gap is the space between line i-1's body and line i's: a verse break, by
// the sheet's rule (a pause of three seconds, or a change of song part: 0.9
// em), or a line's.
func (s *stage) gap(i int) float32 {
	a, b := s.block(i-1), s.block(i)
	em := (a.size + b.size) / 2
	if s.verseOf[i] != s.verseOf[i-1] {
		return 0.9 * min(em, 72*s.g.scale)
	}
	return round32(0.14 * em)
}

// reach lays the column out as far as lines lo to hi. It reports whether it
// started again (the lines' places are not those of the frame before). A few
// lines before the first one laid out are added in front of it, so that a seek
// back from a song opened in the middle is still a glide.
func (s *stage) reach(lo, hi int) (restarted bool) {
	if len(s.tops) > 0 && lo < s.origin && s.origin-lo <= stageCut {
		front := make([]float32, s.origin-lo)
		next := s.tops[0]
		for j := s.origin - 1; j >= lo; j-- {
			next -= s.block(j).h + s.gap(j+1) + s.block(j+1).above()
			front[j-lo] = next
		}
		s.tops, s.origin = append(front, s.tops...), lo
	}
	if len(s.tops) == 0 || lo < s.origin || lo > s.origin+len(s.tops) {
		s.origin, s.tops, restarted = lo, s.tops[:0], true
	}
	for s.origin+len(s.tops) <= hi {
		i := s.origin + len(s.tops)
		top := float32(0)
		if len(s.tops) > 0 {
			prev := s.block(i - 1)
			top = s.tops[len(s.tops)-1] + prev.h + s.gap(i) + s.block(i).above()
		} else {
			top = s.block(i).above()
		}
		s.tops = append(s.tops, top)
	}
	return restarted
}

// top is where line i's body stands in the column (reach has laid it out).
func (s *stage) top(i int) float32 { return s.tops[i-s.origin] }

// stageFade is how much a line of rank is faded: the sung line whole, the
// others fainter by the distance, the lines beyond the two shown each way
// gone. The ink says which are past and which are coming; this only thins the
// far ones. A pose never carries a Scale, on purpose. The sung line paints
// its fill through clips (kit.SweepText), and MyGo cuts a clip inside a scaled
// element with a coverage mask that the CPU rasterises and uploads anew in
// every frame the scale moves: 15 to 45 masks and 60 ms a frame at each line
// change on a real GPU (#690), where a translation and a fade cost nothing.
// The rank is told by the ink, the fade and the place; every line is one size.
func stageFade(rank int) float32 {
	r := min(abs(rank), stageReach)
	switch {
	case r >= stageReach:
		return 1
	case rank == -2:
		return 0.45
	case rank == 2:
		return 0.3
	}
	return 0
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// stageIn is what one build of the cascade needs.
type stageIn struct {
	g       stageGeom
	anchor  int // the line in the middle
	active  int // the line sung (-1: none, as in a break)
	reduced bool

	// shift is how far each line is moved from where the column has it
	// (the climb that puts the sung line in the middle), and up the way
	// that goes. instant: lines jump to their place.
	shift   float32
	up      bool
	instant bool

	// lo and hi are the first and the last line built; lineRank and dotsRank
	// are the rank (the places from the sung one) of each line built and of
	// the dots before it.
	lo, hi             int
	lineRank, dotsRank []int
}

// anim is how a line of rank goes to a new pose: after the wait its rank has
// in the cascade (none when lines jump).
func (in stageIn) anim(rank int) ui.Animation { return cascadeAnim(rank, in.up, in.instant) }

// ranks are how many places from the sung one each line from lo to hi
// stands, and each instrumental gap's dots. While a gap runs its dots are the
// sung place and the line after them is next; the dots of a gap still to come
// take a place of their own, so the two lines shown below the sung one are
// two places, and the dots of a gap that has passed take none.
func (st *stage) ranks(anchor int, dotsSung bool, lo, hi int) (lines, dots []int) {
	lines, dots = make([]int, hi-lo+1), make([]int, hi-lo+1)
	r := 0
	if dotsSung {
		r = 1
	}
	lines[anchor-lo] = r
	for j := anchor + 1; j <= hi; j++ {
		if st.block(j).dotsH > 0 {
			r++
			dots[j-lo] = r
		}
		r++
		lines[j-lo] = r
	}
	for j := anchor - 1; j >= lo; j-- {
		lines[j-lo] = j - anchor
	}
	return lines, dots
}

// settle works out what the cascade shows for the sung line (anchor, active)
// now: the lines laid out as far as it needs, the climb that puts the sung
// line (or, in an instrumental gap, its dots) in the middle, and the ranks of
// the lines. It reports whether the column was laid out from the start again
// (so the lines' places are not those of before).
func (st *stage) settle(g stageGeom, anchor, active int, reduced bool) (in stageIn, restarted bool) {
	n := len(st.lyr.Lines)
	lo, hi := max(anchor-stageBuild, 0), min(anchor+stageBuild, n-1)
	restarted = st.reach(lo, hi)
	cut := restarted || st.anchor < 0 || abs(anchor-st.anchor) > stageCut
	first := st.anchor < 0
	st.anchor, st.active, st.cut = anchor, active, cut
	in = stageIn{g: g, anchor: anchor, active: active, reduced: reduced, instant: reduced || cut, lo: lo, hi: hi}
	// The middle of the sung line itself: what stands under it (background
	// vocals, the translation) does not move it. In a gap it is the dots'.
	b := st.block(anchor)
	mid := st.top(anchor) + b.lead.Height()/2
	dotsSung := b.dotsH > 0 && gapStateOf(anchor, active, anchor) == gapSung
	if dotsSung {
		mid = st.top(anchor) - b.above() + b.dotsH/2
	}
	in.lineRank, in.dotsRank = st.ranks(anchor, dotsSung, lo, hi)
	in.shift = g.focus - mid
	// The column goes up when its shift falls: the sung line is lower in it.
	in.up = first || in.shift <= st.colY
	st.prevShift = st.colY
	if first {
		st.prevShift = in.shift
	}
	st.colY = in.shift
	return in, restarted
}

// lineState is where line i stands against the voice.
func (st *stage) lineState(i int, in stageIn) lineState {
	switch {
	case !st.synced:
		return stPlain
	case i == in.active:
		return stActive
	case i < max(in.active, in.anchor):
		return stPast
	}
	return stFuture
}

// cascade builds the column: the sung line in the middle and the lines
// around it, all in one size. The lines stand where they stand in the
// column; each is posed to shift by what puts the sung line (or, in an
// instrumental gap, its dots) in the middle, with its own rank's fade, and a
// new pose glides there line by line (cascadeAnim): the sung line
// first, the lines trailing it after a delay that grows with the
// distance. The glide is a pose, frames that only paint; the line is made
// once, not once per frame. sung follows the voice.
func (p *player) cascade(st *stage, g stageGeom, sung *ui.Memo[sungNow], reduced bool) {
	st.reduced = reduced
	update := func(n sungNow) stageIn {
		anchor := min(max(n.sheet.Anchor, 0), len(st.lyr.Lines)-1)
		if !st.synced {
			st.cursor = min(max(st.cursor, 0), len(st.lyr.Lines)-1)
			anchor = st.cursor
		}
		in, restarted := st.settle(g, anchor, n.sheet.Active, reduced)
		if restarted {
			st.rev.Set(st.rev.Peek() + 1)
		}
		return in
	}
	first := update(sung.Peek())
	st.in = ui.NewSignalFunc(first, nil)
	// The cursor of plain lyrics moves with the keys (stageStep).
	cursor := ui.NewSignal(0)
	st.cursorSig = cursor
	started := false
	ui.WatchFunc(func() struct {
		n      sungNow
		cursor int
	} {
		return struct {
			n      sungNow
			cursor int
		}{sung.Get(), cursor.Get()}
	}, func(v struct {
		n      sungNow
		cursor int
	}, _ struct {
		n      sungNow
		cursor int
	},
	) {
		if !started {
			started = true
			return
		}
		st.in.Set(update(v.n))
	}, nil)
	box := ui.Box().Key("cascade:"+st.songID).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).IgnoreInput(true).
		Role(ui.RoleGroup).Label(i18n.T("Lyrics"))
	if !reduced {
		m := theme.Current().Motion["backdrop"]
		box.Style(style.Enter(style.Y(48*g.scale), style.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}, Pose: true, Opacity: true}))
	}
	box.Children(func() {
		span := ui.NewMemoFunc(func() [2]int { in := st.in.Get(); return [2]int{in.lo, in.hi} }, func(a, b [2]int) bool { return a == b })
		lines := ui.NewMemoFunc(func() []int {
			r := span.Get()
			out := make([]int, 0, r[1]-r[0]+1)
			for i := r[0]; i <= r[1]; i++ {
				out = append(out, i)
			}
			return out
		}, slices.Equal)
		ui.For(lines, func(i int) int { return i }, keepArg(func(i int) { p.stageLine(st, i) }))
	})
}

// stageRow gives a line or a gap's dots, the element e at line i, the pose
// of its rank: it moves to the climb (and fades by its rank's fade) as the
// cascade changes, gliding line by line, or jumping. rank reads the rank
// the cascade gives line i (ok false: not in the build).
func (st *stage) stageRow(e ui.Element, i int, rank func(in stageIn) (int, bool), pose func(in stageIn, rank int) (shift, fade float32)) {
	in0 := st.in.Peek()
	y := ui.NewAnimated(st.prevShift, ui.Animation{})
	op := ui.NewAnimated(1, ui.Animation{})
	if r, ok := rank(in0); ok {
		_, fade := pose(in0, r)
		op.Jump(1 - fade)
	}
	e.Style(ui.LivePose(ui.AnimatedPose{Y: y}), ui.LiveOpacity(op))
	ui.WatchFunc(st.in.Get, func(in, _ stageIn) {
		r, ok := rank(in)
		if !ok {
			return
		}
		shift, fade := pose(in, r)
		if in.instant {
			y.Jump(shift)
			op.Jump(1 - fade)
			return
		}
		a := in.anim(r)
		y.Animate(shift, a)
		op.Animate(1-fade, a)
	}, nil)
}

// stageLine is one line of the column: the main vocal, then the background
// vocals, the romanisation and the translation under it, in the colours of
// the sheet (the sung line in ink and its words in amber as the voice
// reaches them; earlier lines faint, later ones muted). A duet's second voice
// is indented 1.5em and italic, and the first line sung together has its
// "Together" heading above it. A line with an instrumental gap before it
// builds the dots (stageGap) first.
func (p *player) stageLine(st *stage, i int) {
	b := st.block(i)
	in0 := st.in.Peek()
	g := in0.g
	fill := theme.C("amber-ink")
	ink, mutedInk, faint := theme.C("ink"), theme.C("ink-muted"), theme.C("ink-faint")
	state := func() lineState { return st.lineState(i, st.in.Get()) }
	wordTimed := len(st.lyr.Lines[i].Words) > 0
	toneOf := func() style.Color {
		switch state() {
		case stActive:
			if wordTimed {
				return ink
			}
			return theme.C("play-ink")
		case stPast:
			return faint
		case stFuture:
			return mutedInk
		}
		return ink
	}
	subOf := func() style.Color {
		if state() == stPast {
			return faint
		}
		return mutedInk
	}
	if b.dotsH > 0 {
		p.stageGap(st, i, b)
	}
	col := ui.Column().Key("line:"+strconv.Itoa(i)).Style(style.Position(style.Absolute), style.Left(g.left+b.indent), style.Width(g.colW-b.indent), style.Height(b.headH+b.headGap+b.h),
		style.Top(func() float32 { st.rev.Get(); return st.top(i) - b.headH - b.headGap })).IgnoreInput(true)
	st.stageRow(col, i, func(in stageIn) (int, bool) {
		if i < in.lo || i > in.hi {
			return 0, false
		}
		return in.lineRank[i-in.lo], true
	}, func(in stageIn, rank int) (float32, float32) { return in.shift, stageFade(rank) })
	col.Children(func() {
		if b.headed {
			lineText(i18n.T("Together"), b.headH/1.3, b.headH, 500, mutedInk).Style(style.Margin(0, 0, b.headGap, 0))
		}
		part := func(key string, sw *kit.SweepText, t lyricsync.Text, k uint8, base func() style.Color, margin float32) {
			e := ui.Box().Key(key).Style(style.Width(style.Fill), style.Height(sw.Height()), style.Margin(margin, 0, 0, 0)).Role(ui.RoleText).Label(t.Text).Lang(st.partLang(k))
			ui.Effect(func() { base(); e.Repaint() })
			if st.wordTimed && len(t.Words) > 0 {
				e.Draw(p.stageSweepDraw(st, sw, i, t, base, fill))
				return
			}
			right := rtl(t.Text)
			e.Draw(func(pt *ui.Painter, r ui.Rect) {
				x := r.X
				if right {
					x = r.X + r.W - sw.Width()
				}
				c := ui.Untrack(base)
				sw.Paint(pt, x, r.Y, c, c, kit.SweepClock{Still: true}, right)
			})
		}
		part("lead", b.lead, b.shown.Lead, 0, toneOf, 0)
		if b.bg != nil {
			part("bg", b.bg, b.shown.Background, 1, subOf, b.subGap)
		}
		if b.pron != nil {
			part("pron", b.pron, *b.shown.Pronunciation, 2, subOf, b.subGap)
		}
		if b.tr != nil {
			part("tr", b.tr, lyricsync.Text{Text: b.shown.Translation}, 3, subOf, b.subGap)
		}
	})
}

// stageSweepDraw paints a word-timed text of line i of the stage from the
// clock (see sweepDraw).
func (p *player) stageSweepDraw(st *stage, sw *kit.SweepText, i int, t lyricsync.Text, base func() style.Color, fill style.Color) func(*ui.Painter, ui.Rect) {
	right := rtl(t.Text)
	return func(pt *ui.Painter, r ui.Rect) {
		ms := lyricsync.WordClock(p.positionNow().Milliseconds(), lyricsync.Session().Get(st.songID))
		var f float32
		if lyricsync.IsSinging(st.spans, ms, i) {
			f = 1
		}
		x := r.X
		if right {
			x = r.X + r.W - sw.Width()
		}
		moving := sw.Paint(pt, x, r.Y, ui.Untrack(base), fill, kit.SweepClock{T: lyricsync.Dur(ms), Sung: f, Still: st.reduced}, right)
		if !p.playingNow() {
			return
		}
		if moving {
			kit.AnimationFrames(pt)
		} else if next := nextSweepEdge(st.spans, i, t.Words, ms); next != lyricsync.Never {
			pt.RepaintAfter(lyricsync.Dur(next - ms + 1))
		}
	}
}

// stageGap is the dots of the instrumental gap before line i, above the line
// and its heading. They take the pose of the place they hold: the sung one
// while the gap runs, a place of their own before it, and gone (faded,
// glided away with the lines) once the line has begun. Their fill is
// painted from the clock in steps, by timers (gapDraw).
func (p *player) stageGap(st *stage, i int, b *stageBlock) {
	in0 := st.in.Peek()
	g := in0.g
	e := ui.Box().Key("gap:"+strconv.Itoa(i)).Style(style.Position(style.Absolute), style.Left(g.left), style.Width(g.colW), style.Height(b.dotsH),
		style.Top(func() float32 { st.rev.Get(); return st.top(i) - b.above() })).IgnoreInput(true)
	gstate := func(in stageIn) gapState { return gapStateOf(i, in.active, in.anchor) }
	st.stageRow(e, i, func(in stageIn) (int, bool) {
		if i < in.lo || i > in.hi {
			return 0, false
		}
		switch gstate(in) {
		case gapSung:
			return 0, true
		case gapComing:
			return in.dotsRank[i-in.lo], true
		}
		return in.lineRank[i-in.lo], true // gone with its line: after it
	}, func(in stageIn, rank int) (float32, float32) {
		fade := stageFade(rank)
		if gstate(in) == gapPast {
			fade = 1
		}
		return in.shift, fade
	})
	shown := func() bool { return gstate(st.in.Get()) != gapPast }
	e.Role(ui.RoleImage).Label(gapLabel()).Hidden(func() bool { return !shown() })
	e.Draw(p.gapDraw(st.songID, st.gaps[i], b.dots, 0, rtl(st.lyr.Lines[i].Text), in0.reduced, gapTone(), theme.C("amber-ink"), func() bool { return gstate(st.in.Peek()) != gapPast }))
	ui.Effect(func() { shown(); e.Repaint() })
}
