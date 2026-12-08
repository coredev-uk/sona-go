package player

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The reading position, as a fraction of the scroller's height: the sung
// line stays there, a third of the way down, and the lines glide past it one
// by one as the voice goes on (follow).
const (
	readAt = 1.0 / 3
	// cutFar is how far, in sheet heights, a change of line may move the
	// sheet and still glide; a seek further than that cuts.
	cutFar = 1.0
	// cutLines is how many lines a change of line may move the sung one and
	// still glide; a seek or a click further than that cuts, so that a long
	// glide never sweeps the whole sheet.
	cutLines = 6
	// rebaseWait is how long a rebase waits for the user's own scroll to come
	// to rest.
	rebaseWait = 120 * time.Millisecond
	// userScroll is how long the sheet is left alone after the user scrolled it.
	userScroll = 4 * time.Second
	// sweepStep: a line's shaped text is kept per width rounded down to this,
	// so a window drag reshapes rarely.
	sweepStep = 8
	// settleFrames is how many frames a sheet waits for its layout to settle
	// before it is placed anyway.
	settleFrames = 8
)

// lineState is where a line stands against the voice; stPlain is for lyrics
// without timing.
type lineState int

const (
	stPast lineState = iota
	stActive
	stFuture
	stPlain
)

// lineTone is a line's text colour (useLyricsView.ts lineTone): the sung line
// in ink (its words fill with amber) or, timed by line only, amber itself;
// earlier lines faint, later ones muted, plain lyrics in ink. No transition
// between states.
func lineTone(state lineState, wordTimed bool) style.Color {
	switch {
	case state == stActive && wordTimed:
		return theme.C("ink")
	case state == stActive:
		return theme.C("play-ink")
	case state == stPast:
		return theme.C("ink-faint")
	case state == stFuture:
		return theme.C("ink-muted")
	}
	return theme.C("ink")
}

// lyricLook is the type and spacing of a sheet (Now Playing's).
type lyricLook struct {
	size, lineH       float32 // the main vocal
	weight            int
	subSize, subLineH float32 // background vocals, pronunciation, translation
	padX, padY        float32
	subGap, verseGap  float32
	indent            float32 // extra start padding of a duet's other voice
	togetherSize      float32
	topPad, botPad    float32 // the sheet's padding, as fractions of its height
	fadeDIP           float32 // the height of the fade at the top and bottom
}

// sheetLook is the Now Playing sheet: 24/30 type, lines padded 6×12.
func sheetLook() lyricLook {
	return lyricLook{
		size: 24, lineH: 30, weight: 650, subSize: 16, subLineH: 22, padX: 12, padY: 6,
		subGap: 2, verseGap: 32, indent: 36, togetherSize: 12, topPad: readAt, botPad: 0.70, fadeDIP: 48,
	}
}

// sweepKey names one shaped text of a line.
type sweepKey struct {
	line   int
	part   uint8 // 0 lead, 1 background, 2 pronunciation
	italic bool
	whole  bool
}

// lyricsSheet is one lyric sheet's state: the scroller, the cascade's
// bookkeeping, the keyboard focus and the shaped sweeps. A new song gets a
// new one (v0.2.0 remounted the pane per song). Main thread only.
type lyricsSheet struct {
	songID string

	scroll  *ui.ScrollState
	box     ui.Element
	content ui.Element // the column inside the scroller, whose top is where the lines' places are counted from
	lines   []ui.Element
	gapAt   []ui.Element // the dots of an instrumental gap before a line
	// ys and gys are how far each line and each gap's dots are posed from
	// where the layout has them (the cascade's glide).
	ys, gys []*ui.Animated

	// expectY is where the sheet put the scroll itself: a scroll anywhere
	// else is the user's.
	expectY  float32
	userAt   time.Time
	anchored int
	jumped   bool
	// settling is set while the sheet waits for its layout to settle before
	// it is placed (settleSheet).
	settling bool

	// The cascade (follow). The scroll is put where the sung line stands at
	// the reading position as the line changes, and every line is posed back
	// to where it was and glides on from there: off is how far the lines are
	// posed from where the layout has them (the scroll is that far short of
	// where the sung line wants it), up the way they go, settleAt when they
	// are all at rest, and poseLo..poseHi the lines posed (those on screen,
	// before or after, and the ones about to be).
	off            float32
	up             bool
	settleAt       time.Time
	poseLo, poseHi int
	seen           int // the anchor of the last placing
	cancelRebase   func()

	// focused is the line that had the focus last, -1 before any; focusAt
	// follows it and tab says which line is the Tab stop: that one, else the
	// sung line.
	focused int
	focusAt *ui.Signal[int]
	tab     *ui.Selector[int]
	// hold keeps the sheet where the user put it for a while (userScroll).
	hold func()

	lyricsModel
	sweeps map[sweepKey]*kit.SweepText

	// The last picture, for tests and for the cascade.
	active, anchor int
	width          float32
}

func newLyricsSheet(songID string) *lyricsSheet {
	return &lyricsSheet{songID: songID, anchored: -1, seen: -1, focused: -1, focusAt: ui.NewSignal(-1), scroll: ui.NewScrollState()}
}

// lyricsModel is what a view of lyrics derives from them, once per lyrics:
// the sheet in Now Playing and full-screen lyrics share it.
type lyricsModel struct {
	lyr       *services.Lyrics
	spans     []lyricsync.Span
	voices    []lyricsync.Voice
	verseOf   []int
	verseList [][]int
	gaps      []lyricsync.Span // the instrumental gap before each line (the zero Span: none); synced lyrics only
	synced    bool
	wordTimed bool
}

// bind derives what a view needs from the lyrics, once per lyrics. The query
// hands out a copy of the DTO each frame, so the lines' backing array says
// whether they are the same lyrics. It reports whether these are new lyrics.
func (m *lyricsModel) bind(l *services.Lyrics) bool {
	if m.lyr != nil && lyricsync.SameLines(m.lyr.Lines, l.Lines) {
		m.lyr = l
		return false
	}
	m.lyr = l
	m.spans = lyricsync.LineSpans(l.Lines)
	m.voices = lyricsync.LineVoices(l.Lines)
	m.synced = lyricsync.IsSynced(l)
	m.wordTimed = lyricsync.HasWordTiming(l)
	m.verseList = lyricsync.Verses(l.Lines, m.spans, m.synced)
	m.gaps = nil
	if m.synced {
		m.gaps = lyricsync.Gaps(m.spans)
	}
	m.verseOf = make([]int, len(l.Lines))
	for v, ids := range m.verseList {
		for _, i := range ids {
			m.verseOf[i] = v
		}
	}
	return true
}

// bind derives the sheet's own state from the lyrics, once per lyrics.
func (sh *lyricsSheet) bind(l *services.Lyrics) {
	if !sh.lyricsModel.bind(l) {
		return
	}
	sh.lines = make([]ui.Element, len(l.Lines))
	sh.gapAt = make([]ui.Element, len(l.Lines))
	sh.ys = make([]*ui.Animated, len(l.Lines))
	sh.gys = make([]*ui.Animated, len(l.Lines))
	sh.sweeps = map[sweepKey]*kit.SweepText{}
}

// partLang is the language of one part of a line: the lyrics' own for the
// lead and background vocals, the romanisation's for the pronunciation and
// the translation's for the translation (part 3, which only full-screen
// lyrics shape as a part). "" leaves it to the app's.
func (m *lyricsModel) partLang(part uint8) string {
	switch part {
	case 2:
		return m.lyr.TransliterationLanguage
	case 3:
		return m.lyr.TranslationLanguage
	}
	return m.lyr.Language
}

// sweep is the shaped text of one part of line i for width, shaped again
// only for a new width.
func (sh *lyricsSheet) sweep(k sweepKey, words []services.LyricWord, look lyricLook, bg bool, w float32) *kit.SweepText {
	if s := sh.sweeps[k]; s != nil && s.Width() == w {
		return s
	}
	size, lineH, weight := look.size, look.lineH, look.weight
	if k.part != 0 {
		size, lineH, weight = look.subSize, look.subLineH, 400
		if bg {
			weight = 600
		}
	}
	ws := sweepWords(words, k.whole)
	lang := sh.partLang(k.part)
	var s *kit.SweepText
	if k.italic {
		s = kit.NewSweepTextItalic(ws, lang, size, weight, lineH, w)
	} else {
		s = kit.NewSweepText(ws, lang, size, weight, lineH, w)
	}
	sh.sweeps[k] = s
	return s
}

// lineText is text in an explicit size: the sheets' lines are not in the
// theme's type scale. v is the text, or a function, signal or memo giving it;
// col a colour, or a function giving one.
func lineText[V ui.StringValue, C style.ColorValue](v V, size, lineH float32, weight int, col C) ui.Element {
	return ui.Text(v).Style(style.FontSize(size), style.FixedLineHeight(lineH), style.FontWeight(style.Weight(weight)), style.TextColor(col))
}

// sheetIn is what one build of a sheet needs from its caller.
type sheetIn struct {
	look lyricLook
	// clickable makes synced lines buttons that seek (Now Playing's).
	clickable bool
	// wash gives the colour of what the sheet sits on at a point of the
	// window (the cover's wash, with its beat's glow at the given opacity),
	// which its fades go to; nil, or a nil result: the ground. It is read in
	// an effect, so it follows the song and the backdrop arriving.
	wash func() func(x, y, glow float32) style.Color
}

// washOf is the cover's wash behind Now Playing and Full-Screen Lyrics.
func washOf(cur *services.QueueItem) kit.BackdropOpts {
	return kit.BackdropOpts{Src: cur.Backdrop, Tone: kit.ToneGround}
}

// washAt is the colour of the wash at a point of the window, for the view
// whose root is Now Playing's: what the sheet's fades go to. It is followed
// (the song, the backdrop arriving), and nil when there is no song.
func (p *player) washAt() func(x, y, glow float32) style.Color {
	cur := p.curM.Get()
	if cur == nil {
		return nil
	}
	w, root := p.env.Art.WashOf(washOf(cur)), p.np.root
	return func(x, y, glow float32) style.Color { return w.AtGlow(root.Bounds(), x, y, glow) }
}

// fadeStep is the width of a piece of a fade, in DIPs: the wash's picture is
// 64 px across, so it changes little within this.
const fadeStep = 16

// paintFade paints a sheet's fade into r: opaque at the sheet's edge (the
// top of r when top, else the bottom), clear at the other, in the colour of
// the wash there (the ground without one), as the wash is while the music
// lights it (glow).
func paintFade(p *ui.Painter, r ui.Rect, wash func(x, y, glow float32) style.Color, top bool, glow float32) {
	edge := r.Y + r.H
	if top {
		edge = r.Y
	}
	n := 1
	if wash != nil {
		n = min(max(int(math.Ceil(float64(r.W/fadeStep))), 1), 128)
	}
	for i := range n {
		x0, x1 := r.X+round32(r.W*float32(i)/float32(n)), r.X+round32(r.W*float32(i+1)/float32(n))
		solid := theme.C("ground")
		if wash != nil {
			solid = wash((x0+x1)/2, edge, glow)
		}
		from, to := solid, solid.Alpha(0)
		if !top {
			from, to = to, from
		}
		p.FillGradient(ui.Rect{X: x0, Y: r.Y, W: x1 - x0, H: r.H}, ui.LinearGradient{From: from, To: to, Angle: 180}, 0)
	}
}

// fadeGlow is the opacity of the wash's glow under a fade now: 0 for a fade
// with no wash to match.
func fadeGlow(pt *ui.Painter, motion *kit.MotionPolicy, washed bool) float32 {
	if !washed {
		return 0
	}
	return motion.BeatGlow(pt)
}

func round32(v float32) float32 { return float32(math.Round(float64(v))) }

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

// positionNow is the playback position as a Draw reads it (not followed).
func (p *player) positionNow() time.Duration { return ui.Untrack(p.env.Play.Position) }

// playingNow reports the song playing, as a Draw reads it (not followed).
func (p *player) playingNow() bool { return ui.Untrack(p.playing) }

// sungNow is where the voice is: the lines sung, and when that next changes.
// tick counts the timers that woke it, so that each is a change.
type sungNow struct {
	sheet   lyricsync.Sheet
	clock   int64
	tick    int
	playing bool
}

// sungMemo follows the sung line of lyrics model m, for the song's timing
// offset: a memo that is worked out again as the position or the offset
// changes, and by a timer at the next line or rest while the song plays (and
// in a word under reduced motion). A seek or a new snapshot wake it too.
func (p *player) sungMemo(m *lyricsModel, offset func() int64, reduced bool) *ui.Memo[sungNow] {
	c := ui.Current()
	tick := ui.NewSignal(0)
	memo := ui.NewMemo(func() sungNow {
		n := tick.Get()
		playing := p.playing()
		off := offset()
		posMs := p.env.Play.Position().Milliseconds()
		clock := lyricsync.LyricsClock(posMs, off)
		sung := lyricsync.Sheet{Active: -1, Anchor: -1, Next: lyricsync.Never}
		if m.synced {
			sung = lyricsync.SungLine(m.spans, clock)
		}
		return sungNow{sheet: sung, clock: clock, tick: n, playing: playing}
	})
	var cancel func()
	ui.Watch(memo.Get, func(n, _ sungNow) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if !n.playing {
			return
		}
		// A timer waits for the next line or rest instead of polling the position.
		wake := n.sheet.Next
		if reduced && m.wordTimed {
			posMs := n.clock - lyricsync.LeadMs + offset()
			t := lyricsync.WordClock(posMs, offset())
			if next := p.nextWordChange(m, t); next != lyricsync.Never {
				wake = min(wake, n.clock+(next-t))
			}
		}
		if wake != lyricsync.Never {
			cancel = c.After(lyricsync.Dur(max(wake-n.clock, 0)+1), func() { tick.Set(tick.Peek() + 1) })
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return memo
}

// nextWordChange is when the next word begins or ends, for the lines singing
// at t: under reduced motion words light whole, and nothing animates between.
func (p *player) nextWordChange(m *lyricsModel, t int64) int64 {
	singing := lyricsync.SingingLines(m.spans, t)
	var words []lyricsync.Span
	for _, i := range singing {
		for _, w := range m.lyr.Lines[i].Words {
			words = append(words, lyricsync.Span{BeginMs: w.BeginMs, EndMs: w.EndMs})
		}
	}
	return lyricsync.NextChange(m.spans, singing, words, t)
}

// lyricsScroller builds the sheet: the lines in verses inside a scroller whose
// lines glide, one by one, to keep the sung line at the reading position,
// and which fades out at its top and bottom. It returns the scroller.
func (p *player) lyricsScroller(sh *lyricsSheet, l *services.Lyrics, in sheetIn) ui.Element {
	c := ui.Current()
	sh.bind(l)
	look := in.look
	reduced := theme.ReducedMotion()
	offset := p.lyricsOffset(sh.songID)
	sung := p.sungMemo(&sh.lyricsModel, offset, reduced)
	active := ui.NewMemo(func() int { return sung.Get().sheet.Active })
	anchor := ui.NewMemo(func() int { return sung.Get().sheet.Anchor })

	sheet := ui.ScrollView().Key("lyrics:"+sh.songID).TrackScroll(sh.scroll).Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Scrollbars(false).
		Role(ui.RoleGroup).Label(i18n.T("Lyrics"))
	sh.box = sheet
	if !sh.synced {
		// Plain lyrics hold no buttons: the sheet itself takes focus to scroll.
		sheet.Focusable()
	}
	size := sheet.Size()
	textW := func() float32 { return size.Get().Width - 2*look.padX }

	// The sheet goes to the sung line when it changes, and again when the
	// user's hold on it ends (the hold sits out the changes in between).
	follow := func() {
		if sh.synced && !sh.settling {
			p.placeSheet(sh, look, reduced, false, active.Peek)
		}
	}
	// The user moved the sheet (wheel, touchpad, scroll bar, a key): leave it
	// alone a while.
	var endHold func()
	sh.hold = func() {
		sh.userAt = c.Now()
		if endHold != nil {
			endHold()
		}
		endHold = c.After(userScroll, follow)
	}
	ui.Watch(sh.scroll.Y, func(y, _ float32) {
		if abs32(y-min(sh.expectY, max(sh.scroll.MaxY(), 0))) > 0.5 {
			sh.hold()
		}
	})
	// One line is the Tab stop: the one that had the focus last, else the
	// sung one. The arrows move between them.
	sh.tab = ui.NewSelector[int](ui.NewMemo(func() int {
		if f := sh.focusAt.Get(); f >= 0 {
			return f
		}
		return max(anchor.Get(), 0)
	}))
	ui.OnCleanup(func() {
		if endHold != nil {
			endHold()
		}
	})
	sheet.Children(func() {
		sh.content = ui.Column().Key("sheet").Style(style.Width(style.Fill), style.Dynamic(func() style.Attr {
			h := size.Get().Height
			return style.Padding(h*look.topPad, 0, h*look.botPad)
		}))
		sh.content.Children(func() {
			ui.Column().Key("column").Style(style.Width(style.Fill)).Children(func() {
				ui.DynamicOn(p.prefsFor().get, func(prefs lyricsPrefsView) {
					p.lyricVerses(sh, in, prefs, active.Get, anchor.Get, textW, reduced)
				})
				p.lyricsFooter(sh)
			})
		})
	})

	// Follow the sung line: the picture is kept for the tests, and the sheet
	// goes to where the line stands as the line changes. A sheet made or
	// resized is placed once its layout has settled (settleSheet): the
	// column's padding follows the sheet's height, so the lines stand where
	// they will a frame or two after the size is known.
	type place struct {
		active, anchor int
		size           ui.Size
	}
	var settle func()
	if sh.synced {
		settle = p.settleSheet(sh, look, reduced, active.Peek)
	}
	ui.Watch(func() place { return place{active.Get(), anchor.Get(), size.Get()} }, func(now, was place) {
		sh.active, sh.anchor = now.active, now.anchor
		sh.width = now.size.Width
		if !sh.synced {
			return
		}
		if now.size != was.size {
			settle()
			return
		}
		follow()
	})
	ui.OnCleanup(func() {
		if sh.cancelRebase != nil {
			sh.cancelRebase()
		}
	})

	// Fade the sheet out at its top and bottom (.lyrics-fade): no blur. The
	// fades go to the colour of what is behind the sheet, the cover's wash
	// when it has one: cut into narrow pieces across, as the wash changes
	// along the edge.
	fade := func() float32 { return min(look.fadeDIP, size.Get().Height/3) }
	// They follow the wash's beat (the glow under its scrim), asking for the
	// frames it does, or their edge would show as it breathes.
	motion := p.env.Motion
	var wash func(x, y, glow float32) style.Color
	top := ui.Box().Key("fade:top").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(fade)).IgnoreInput(true)
	top.Draw(func(pt *ui.Painter, r ui.Rect) {
		paintFade(pt, r, wash, true, fadeGlow(pt, motion, wash != nil))
	})
	bottom := ui.Box().Key("fade:bottom").Style(style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Right(0), style.Height(fade)).IgnoreInput(true)
	bottom.Draw(func(pt *ui.Painter, r ui.Rect) {
		paintFade(pt, r, wash, false, fadeGlow(pt, motion, wash != nil))
	})
	// The fades look again when the wash does: as the song's backdrop comes,
	// and as the music is heard (or not).
	ui.Effect(func() {
		if in.wash != nil {
			wash = in.wash()
		}
		motion.Ambient()
		top.Repaint()
		bottom.Repaint()
	})
	return sheet
}

// placeSheet keeps the sung line (the anchor) at the reading position, line
// by line: when the line changes the scroll goes to where the line stands a
// third of the way down, and every line on screen glides to its new place on
// its own (cascadeAnim), the sung one first and the lines trailing it after
// it, down on a seek back. The glide is the lines' pose, which only paints;
// the scroll itself does not glide.
//
// A pose is not the scroll, so the scroll goes to the new place only once the
// lines have settled (rebase), in a handler of its own that jumps: until then
// the scroll stays where it was and the lines are posed off from the layout.
// The jump of rebase moves the scroll by what the pose held, and the pose to
// rest, so nothing shows. The first line, a seek of more than cutFar sheet
// heights and reduced motion jump to place at once. The user's scroll holds it
// all still (userScroll); a change that finds the lines on their way moves on
// from where they are. It reports whether the sheet was laid out to be placed.
func (p *player) placeSheet(sh *lyricsSheet, look lyricLook, reduced, resized bool, active func() int) bool {
	c := ui.Current()
	now := c.Now()
	view, content := sh.box.Bounds(), sh.content.Bounds()
	if !sh.synced || view.H <= 0 || content.H <= 0 {
		return false
	}
	anchor := sh.anchor
	seen := sh.seen // the line the last placing had, which a seek is measured from
	if anchor >= 0 && anchor < len(sh.lines) && (sh.anchored != anchor || resized) && now.Sub(sh.userAt) >= userScroll {
		if lb := sh.lines[anchor].LayoutBounds(); lb.H > 0 {
			sh.seen = anchor
			top := lb.Y - sh.content.LayoutBounds().Y
			dots := lyricsync.HasGap(sh.gaps[anchor]) && gapStateOf(anchor, active(), anchor) != gapPast
			if db := sh.gapAt[anchor].LayoutBounds(); dots && db.H > 0 {
				top = db.Y - sh.content.LayoutBounds().Y // the dots lead the line, and are what is sung first
			}
			want := max(0, top-view.H*readAt)
			if m := sh.scroll.MaxY(); m > 0 {
				want = min(want, m)
			}
			sh.anchored = anchor
			from := sh.scroll.Y()
			switch {
			case !sh.jumped || resized || reduced || abs(anchor-seen) > cutLines || max(want-from, from-want) > view.H*cutFar:
				sh.scrollTo(want)
				sh.setOff(0)
				sh.settleAt = time.Time{}
			case from-want != sh.off:
				sh.up = from-want < sh.off
				sh.off = from - want
				sh.settleAt = now.Add(cascadeSettle())
				sh.glide(anchor, reduced)
				sh.scheduleRebase(c, sh.settleAt.Sub(now)+time.Millisecond)
			}
			sh.jumped = true
		}
	}
	return true
}

// sheetGeo is what a placing reads of the layout: the sheet's and its
// column's heights, and where the anchor's line stands in the column.
type sheetGeo struct{ view, content, top float32 }

// geometry reports the sheet's layout as it stands, and whether there is one
// to place by.
func (sh *lyricsSheet) geometry() (sheetGeo, bool) {
	view, content := sh.box.Bounds(), sh.content.Bounds()
	if view.H <= 0 || content.H <= 0 {
		return sheetGeo{}, false
	}
	g := sheetGeo{view: view.H, content: content.H}
	if a := sh.anchor; a >= 0 && a < len(sh.lines) {
		if lb := sh.lines[a].LayoutBounds(); lb.H > 0 {
			g.top = lb.Y - sh.content.LayoutBounds().Y
		}
	}
	return g, true
}

// settleSheet makes the sheet's first placing, and the one after a change of
// its size: the column's padding follows the sheet's height, which is known
// only once it has been laid out, so the lines stand in their places a frame
// or two later. The returned function waits for two frames to lay the sheet
// out alike, then places the sung line in one jump (a glide would start from
// where the lines stood before the layout moved them).
func (p *player) settleSheet(sh *lyricsSheet, look lyricLook, reduced bool, active func() int) (start func()) {
	var (
		geo   sheetGeo
		tries int
	)
	loop := ui.OnFrame(func(ui.Frame) bool {
		tries++
		g, laid := sh.geometry()
		switch {
		case laid && (g == geo || tries >= settleFrames):
			p.placeSheet(sh, look, reduced, true, active)
			sh.settling = false
			return false
		case !laid && tries >= settleFrames:
			sh.settling = false
			return false
		}
		geo = g
		return true
	})
	sh.settling = true
	return func() {
		geo, tries, sh.settling = sheetGeo{}, 0, true
		loop.Start()
	}
}

// scrollTo puts the scroll at y, as the sheet's own move.
func (sh *lyricsSheet) scrollTo(y float32) {
	sh.expectY = y
	sh.scroll.ScrollTo(0, y)
}

// setOff poses every line at off at once.
func (sh *lyricsSheet) setOff(off float32) {
	sh.off = off
	for _, y := range sh.ys {
		if y != nil {
			y.Jump(off)
		}
	}
	for _, y := range sh.gys {
		if y != nil {
			y.Jump(off)
		}
	}
}

// glide poses the lines at the shift of the cascade, as the line goes after
// the sung one: those that are, or were, or will be on screen glide, with
// half a sheet to spare, so that a line coming in glides in from where it
// was and does not appear; the others jump.
func (sh *lyricsSheet) glide(anchor int, reduced bool) {
	view, content := sh.box.Bounds(), sh.content.LayoutBounds()
	scrolled := sh.scroll.Y()
	lo := min(scrolled, scrolled-sh.off) - view.H/2
	hi := max(scrolled, scrolled-sh.off) + view.H*1.5
	sh.poseLo, sh.poseHi = 0, -1
	first := true
	move := func(y *ui.Animated, i int, lb ui.Rect) {
		if y == nil {
			return
		}
		if lb.H <= 0 || lb.Y-content.Y+lb.H < lo || lb.Y-content.Y > hi {
			y.Jump(sh.off)
			return
		}
		y.Animate(sh.off, cascadeAnim(i-anchor, sh.up, reduced))
	}
	for i, el := range sh.lines {
		if el.Valid() {
			lb := el.LayoutBounds()
			if lb.H > 0 && lb.Y-content.Y+lb.H >= lo && lb.Y-content.Y <= hi {
				if first {
					sh.poseLo, first = i, false
				}
				sh.poseHi = i
			}
			move(sh.ys[i], i, lb)
		}
		if g := sh.gapAt[i]; g.Valid() {
			move(sh.gys[i], i, g.LayoutBounds())
		}
	}
}

// scheduleRebase puts the scroll where the lines have glided to, after d.
func (sh *lyricsSheet) scheduleRebase(c *ui.Context, d time.Duration) {
	if sh.cancelRebase != nil {
		sh.cancelRebase()
	}
	sh.cancelRebase = c.After(d, func() {
		sh.cancelRebase = nil
		if sh.off == 0 {
			return
		}
		if sh.scroll.Scrolling() {
			sh.scheduleRebase(c, rebaseWait) // the user's glide goes on first
			return
		}
		// The lines are at rest where the pose has them: the scroll goes there
		// and the pose to nothing, in one frame that shows no change.
		sh.scrollTo(sh.scroll.Y() - sh.off)
		sh.setOff(0)
	})
}

// lineY makes the pose of line i (a gap's dots when gap), kept where the
// cascade can move it, and gives it to e.
func (sh *lyricsSheet) lineY(e ui.Element, i int, gap bool) {
	y := ui.NewAnimated(sh.off, ui.Animation{})
	if gap {
		sh.gys[i] = y
	} else {
		sh.ys[i] = y
	}
	e.Style(ui.LivePose(ui.AnimatedPose{Y: y}))
}

// lyricVerses builds the lines, a verse at a time.
func (p *player) lyricVerses(sh *lyricsSheet, in sheetIn, prefs lyricsPrefsView, active, anchor func() int, textW func() float32, reduced bool) {
	l := sh.lyr
	duet := false
	for _, v := range sh.voices {
		duet = duet || v == lyricsync.VoiceTwo
	}
	for v, ids := range sh.verseList {
		verse := ui.Column().Key("verse:" + strconv.Itoa(v)).Style(style.Width(style.Fill))
		if v > 0 {
			verse.Style(style.Margin(in.look.verseGap, 0, 0, 0))
		}
		verse.Children(func() {
			for _, i := range ids {
				if sh.synced && lyricsync.HasGap(sh.gaps[i]) {
					p.lyricGap(sh, i, in, active, anchor, reduced)
				}
				together := duet && sh.voices[i] == lyricsync.VoiceAll && (i == 0 || sh.voices[i-1] != lyricsync.VoiceAll)
				p.lyricLine(sh, &l.Lines[i], i, lineIn{
					sheetIn: in, prefs: prefs, together: together, textW: textW, reduced: reduced, active: active, anchor: anchor,
				})
			}
		})
	}
}

// lyricGap is the instrumental gap before line i: its dots in the height of a
// line, at the lines' reading edge. Once passed they stay in the column, so
// that nothing moves, but are not drawn and name nothing.
func (p *player) lyricGap(sh *lyricsSheet, i int, in sheetIn, active, anchor func() int, reduced bool) {
	look := in.look
	row := ui.Box().Key("gap:"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Height(look.lineH+2*look.padY))
	sh.gapAt[i] = row
	sh.lineY(row, i, true)
	past := func() bool { return gapStateOf(i, active(), anchor()) == gapPast }
	row.Role(ui.RoleImage).Label(gapLabel()).AccessHidden(past).
		Draw(p.gapDraw(sh.songID, sh.gaps[i], dotsFor(look.size), look.padX, rtl(sh.lyr.Lines[i].Text), reduced, gapTone(), theme.C("amber-ink"), func() bool { return !past() }))
	ui.Effect(func() { past(); row.Repaint() })
}

// lyricsPrefsView is the Translation and Pronunciation choices.
type lyricsPrefsView = lyricsync.Prefs

// lineIn is what a line's build needs.
type lineIn struct {
	sheetIn
	prefs          lyricsPrefsView
	together       bool
	textW          func() float32
	reduced        bool
	active, anchor func() int
}

// lyricLine is one line: the main vocal, then the background vocals,
// the romanisation and the translation, each on its own line. A synced line
// in Now Playing is a button that seeks to it.
func (p *player) lyricLine(sh *lyricsSheet, ln *services.LyricLine, i int, in lineIn) {
	look := in.look
	voice := sh.voices[i]
	other := voice == lyricsync.VoiceTwo
	shown := lyricsync.Shown(ln, in.prefs)
	sub := theme.C("ink-muted")
	clickable := in.clickable && sh.synced
	wordTimed := len(ln.Words) > 0
	state := func() lineState {
		if !sh.synced {
			return stPlain
		}
		a, an := in.active(), in.anchor()
		switch {
		case i == a:
			return stActive
		case i < max(a, an):
			return stPast
		}
		return stFuture
	}
	tone := func() style.Color { return lineTone(state(), wordTimed) }

	row := ui.Column().Key("line:"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Padding(look.padY, look.padX))
	sh.lines[i] = row
	sh.lineY(row, i, false)
	if other {
		row.Style(style.PaddingStart(look.padX + look.indent))
	}
	if clickable {
		row.Role(ui.RoleButton).Label(ln.Text).Lang(sh.lyr.Language).
			Style(style.Cursor(style.CursorPointer), style.Radius(theme.Current().Radius["md"]), style.Hover(style.Background(theme.C("ink").Alpha(0.05))))
		ui.Watch(func() bool { return sh.tab.Is(i) }, func(stop, _ bool) { row.TabStop(stop) })
		ui.Watch(func() bool { return state() == stActive }, func(on, _ bool) {
			if on {
				row.Current(ui.CurrentItem)
			} else {
				row.Current(ui.CurrentNone)
			}
		})
		row.OnFocus(func(on bool) {
			if on {
				sh.focused = i
				sh.focusAt.Set(i)
			}
		})
		row.OnKey(func(k ui.KeyEvent) bool {
			last := len(sh.lines) - 1
			var to int
			switch {
			case k.Mods != 0:
				return false
			case k.Key == ui.KeyDown:
				to = min(i+1, last)
			case k.Key == ui.KeyUp:
				to = max(i-1, 0)
			case k.Key == ui.KeyHome:
				to = 0
			case k.Key == ui.KeyEnd:
				to = last
			default:
				return false
			}
			sh.hold()
			sh.lines[to].Focus()
			return true
		})
		row.OnShortcut(0, ui.KeyEnter, func() { p.seekLine(ln) })
		row.OnShortcut(0, ui.KeySpace, func() { p.seekLine(ln) })
		row.OnClick(func() {
			sh.userAt = time.Time{}
			p.seekLine(ln)
		})
	}

	indent := float32(0)
	if other {
		indent = look.indent
	}
	width := func() float32 { return in.textW() - indent }
	row.Children(func() {
		if in.together {
			lineText(i18n.T("Together"), look.togetherSize, look.togetherSize*1.3, 500, theme.C("ink-muted")).Style(style.Margin(0, 0, 2, 0))
		}
		p.lyricPart(sh, i, 0, shown.Lead, tone, look, width, other, in.reduced, false, state)
		if shown.Background.Text != "" || len(shown.Background.Words) > 0 {
			p.lyricPart(sh, i, 1, shown.Background, func() style.Color { return sub }, look, width, other, in.reduced, true, state)
		}
		if shown.Pronunciation != nil {
			p.lyricPart(sh, i, 2, *shown.Pronunciation, func() style.Color { return sub }, look, width, other, in.reduced, false, state)
		}
		if shown.Translation != "" {
			t := lineText(shown.Translation, look.subSize, look.subLineH, 400, sub).Style(style.Margin(look.subGap, 0, 0, 0)).Lang(sh.lyr.TranslationLanguage)
			if other {
				t.Style(style.Italic(true))
			}
		}
	})
}

// lyricPart is one text of a line: word-timed texts are a sweep painted from
// the clock; others plain text.
func (p *player) lyricPart(sh *lyricsSheet, i int, part uint8, t lyricsync.Text, base func() style.Color, look lyricLook, width func() float32, italic, reduced, bg bool, state func() lineState) {
	size, lineH, weight := look.size, look.lineH, look.weight
	margin := float32(0)
	if part != 0 {
		size, lineH, weight, margin = look.subSize, look.subLineH, 400, look.subGap
		if bg {
			weight = 600
		}
	}
	if len(t.Words) == 0 || !sh.wordTimed {
		e := lineText(t.Text, size, lineH, weight, base).Style(style.Margin(margin, 0, 0, 0)).Lang(sh.partLang(part))
		if italic {
			e.Style(style.Italic(true))
		}
		return
	}
	key := sweepKey{line: i, part: part, italic: italic, whole: reduced}
	step := func(w float32) float32 { return float32(math.Floor(float64(w/sweepStep))) * sweepStep }
	box := ui.Box().Style(style.Width(style.Fill), style.Margin(margin, 0, 0, 0), style.Height(func() float32 {
		if w := step(width()); w > 0 {
			return sh.sweep(key, t.Words, look, bg, w).Height()
		}
		return lineH
	})).Role(ui.RoleText).Label(t.Text).Lang(sh.partLang(part))
	draw := p.sweepDraw(sh, key, i, t, look, bg, base, theme.C("amber-ink"), reduced, step)
	box.Draw(draw)
	ui.Effect(func() { state(); box.Repaint() })
}

// sweepDraw paints a word-timed text of line i from the clock: each word
// that is sung in fill over base, each letter rising as it is sung and coming
// straight back down (kit.SweepText). The sweep paints without
// building the view, and asks for frames only while a word is filling,
// rising, falling or swelling. Between words, after the last one and before
// the first it sleeps until the next change: a word beginning or ending, the
// line ending or the voice resting. Under reduced motion, or while nothing
// plays, it asks for nothing, and nothing lifts.
func (p *player) sweepDraw(sh *lyricsSheet, key sweepKey, i int, t lyricsync.Text, look lyricLook, bg bool, base func() style.Color, fill style.Color, reduced bool, step func(float32) float32) func(*ui.Painter, ui.Rect) {
	right := rtl(t.Text)
	return func(pt *ui.Painter, r ui.Rect) {
		w := step(r.W)
		if w <= 0 {
			return
		}
		sw := sh.sweep(key, t.Words, look, bg, w)
		ms := lyricsync.WordClock(p.positionNow().Milliseconds(), lyricsync.Session().Get(sh.songID))
		var f float32
		if lyricsync.IsSinging(sh.spans, ms, i) {
			f = 1
		}
		x := r.X
		if right {
			x = r.X + r.W - sw.Width()
		}
		moving := sw.Paint(pt, x, r.Y, ui.Untrack(base), fill, kit.SweepClock{T: lyricsync.Dur(ms), Sung: f, Still: reduced}, right)
		if !p.playingNow() {
			return
		}
		if moving {
			kit.AnimationFrames(pt)
		} else if next := nextSweepEdge(sh.spans, i, t.Words, ms); next != lyricsync.Never {
			pt.RepaintAfter(lyricsync.Dur(next - ms + 1))
		}
	}
}

// lyricsFooter is the credits under the lines: "Written by" and
// "Lyrics from", in the sheet.
func (p *player) lyricsFooter(sh *lyricsSheet) {
	l := sh.lyr
	writers := ""
	for i, w := range l.Songwriters {
		if i > 0 {
			writers += ", "
		}
		writers += w
	}
	source := lyricsSourceName(l.Provider)
	muted := theme.C("ink-muted")
	if writers != "" {
		ui.Text(i18n.T("Written by {writers}", "writers", writers)).Key("writers").Style(theme.Type("sub"), style.TextColor(muted), style.Padding(0, 12), style.Margin(40, 0, 0, 0))
	}
	if source != "" {
		top := float32(40)
		if writers != "" {
			top = 4
		}
		ui.Text(i18n.T("Lyrics from {source}", "source", source)).Key("source").Style(theme.Type("sub"), style.TextColor(muted), style.Padding(0, 12), style.Margin(top, 0, 0, 0))
	}
}

// lyricsSourceName names a provider, "" for one this version does not know.
func lyricsSourceName(provider string) string {
	switch provider {
	case "apple":
		return i18n.T("Apple Music")
	case "musixmatch":
		return i18n.T("Musixmatch")
	case "lrclib":
		return i18n.T("LRCLIB")
	case "netease":
		return i18n.T("NetEase Cloud Music")
	}
	return ""
}

// seekLine seeks to where the line is the one sung under the song's offset;
// a failure toasts "Couldn't seek".
func (p *player) seekLine(ln *services.LyricLine) {
	songID := lyricsync.SongID(p.env.Play.State().Current)
	off := lyricsync.Session().Get(songID)
	p.tr.SeekTo(lyricsync.Dur(lyricsync.SeekTarget(ln.BeginMs, off)), p.now())
}

// nextSweepEdge is the next time after t at which part of line i could change:
// one of its words beginning or ending, the line ending, or the voice resting
// after it (lyricsync.Never: none left).
func nextSweepEdge(spans []lyricsync.Span, i int, words []services.LyricWord, t int64) int64 {
	next := lyricsync.Never
	consider := func(ms int64) {
		if ms > t && ms < next {
			next = ms
		}
	}
	for _, w := range words {
		consider(w.BeginMs)
		consider(w.EndMs)
	}
	consider(spans[i].EndMs)
	consider(lyricsync.RestFrom(spans, i))
	return next
}
