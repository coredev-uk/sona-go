package replay

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// slideKind is one slide of the reel, in the deck's order.
type slideKind int

const (
	slideYear    slideKind = iota // the minutes of the year
	slideArtist                   // the top artist
	slideMonths                   // month by month, and the longest run of months
	slideSong                     // the top song
	slideAlbum                    // the top album
	slideGenres                   // the genres, and Apple's mood words
	slideRun                      // the longest run of days, and the milestones
	slideCompare                  // last year beside this one
	slideThree                    // the year in three, and what to do next
)

// slidesOf is the deck: every slide whose fact Apple gave, in order. A reel
// with none has no deck, and does not open.
func slidesOf(rl services.ReplayReel) []slideKind {
	var out []slideKind
	add := func(k slideKind, ok bool) {
		if ok {
			out = append(out, k)
		}
	}
	add(slideYear, rl.Minutes > 0)
	add(slideArtist, rl.Artist != nil && rl.Artist.Entry.Item.Name != "")
	add(slideMonths, monthsKnown(rl.Months) > 0)
	add(slideSong, rl.Song != nil && rl.Song.Entry.Item.Name != "")
	add(slideAlbum, rl.Album != nil && rl.Album.Entry.Item.Name != "")
	add(slideGenres, len(genreNames(rl.Genres)) > 0)
	add(slideRun, rl.Streak != nil && rl.Streak.Days > 0 || milestonesLine(rl) != "")
	add(slideCompare, len(comparePairs(rl)) > 0)
	if len(out) > 0 {
		add(slideThree, len(threeOf(rl)) > 0 || rl.Playlist != nil)
	}
	return out
}

// monthsKnown is how many months have a number one artist.
func monthsKnown(months []services.ReplayMonthTop) int {
	n := 0
	for _, m := range months {
		if m.Month >= 1 && m.Month <= 12 && m.Artist != nil && m.Artist.Name != "" {
			n++
		}
	}
	return n
}

// tier is a line's place in the slide's hierarchy: the stage size, a plain
// sentence in ink, one in the muted ink, and the small line above.
type tier int

const (
	tierStage tier = iota
	tierLine
	tierMuted
	tierSmall
)

// reelLine is one line of a slide's type: its text and tier. count, on the
// first slide's minutes, is the figure that counts up to the text.
type reelLine struct {
	text  string
	tier  tier
	count int
}

// The reel's geometry, at reelRefH of window height: the type scales with the
// height as Full-Screen Lyrics' does (stageLineDIP), the column starts at
// reelLeft of the width and is reelCol of it wide at most.
const (
	reelRefH   = 1080
	reelLeft   = 0.08
	reelCol    = 0.70
	reelStage  = 72
	reelLineSz = 32
	reelSmall  = 22
	// reelStageLH and reelLineLH are the line heights, in ems.
	reelStageLH = 1.05
	reelLineLH  = 1.3
)

// The motion: a slide's lines rise and fade in once, one after another; the
// months arrive in calendar order; the minutes count up once.
const (
	enterFor   = 520 * time.Millisecond
	enterStep  = 60 * time.Millisecond
	enterRise  = 12
	monthStep  = 90 * time.Millisecond
	countFor   = time.Second
	countSteps = 32
)

// reelGeom is the window's size and what follows from it.
type reelGeom struct {
	w, h, s, ss float32
	rtl         bool
	// left is where the column starts; colW how wide it is at most.
	left, colW float32
	// top and foot are the room the bars and the strip take.
	top, foot float32
	// The progress bars' start and end (clear of the window's buttons),
	// their gap and height; dragBar: the top drags the window.
	barStart, barEnd, barGap, barH float32
	dragBar                        bool
	// The type sizes.
	stage, line, small float32
	// gap is between the words and the picture; pic the picture's size.
	gap, pic float32
}

func newReelGeom(w, h float32, bar ui.TitleBar, rtl bool) reelGeom {
	s := h / reelRefH
	g := reelGeom{w: w, h: h, s: s, ss: min(max(s, 1), 2), rtl: rtl}
	g.left, g.colW = round32(reelLeft*w), round32(reelCol*w)
	g.stage = max(round32(reelStage*s), 22)
	g.line = max(round32(reelLineSz*s), 15)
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
	g.gap = round32(64 * s)
	g.pic = min(round32(0.5*h), round32(0.34*w))
	return g
}

func round32(v float32) float32 { return float32(math.Round(float64(v))) }

// text is a line of the slide in its tier: one face, the stage size at 700
// and the rest at the line size; what tells them apart is the size and the
// ink.
func (g reelGeom) text(c *ui.Context, key, s string, t tier, lines int) ui.Element {
	size, lh, weight, tone := g.line, round32(g.line*reelLineLH), 500, "ink"
	switch t {
	case tierStage:
		size, lh, weight = g.stage, round32(g.stage*reelStageLH), 700
	case tierMuted:
		tone = "ink-muted"
	case tierSmall:
		size, lh, weight, tone = g.small, round32(g.small*reelLineLH), 600, "ink-muted"
	}
	return ui.Text(c.Key(key), s).FontSize(size).FixedLineHeight(lh).FontWeight(weight).TextColor(theme.C(tone)).MaxLines(lines).TextAlign(ui.Start)
}

// space is the room above a line of tier t after one of tier prev.
func (g reelGeom) space(prev, t tier) float32 {
	switch {
	case prev == tierSmall:
		return round32(10 * g.s)
	case prev == tierStage && t != tierStage:
		return round32(26 * g.s)
	}
	return round32(10 * g.s)
}

// entrance poses a slide's parts as it arrives: in the first build of a
// slide they stand where they come from (lower and gone), and from the next
// they rise and fade in to their places, one after another, as poses that
// only paint. With reduced motion they stand at once.
type entrance struct {
	from, still bool
	rise        float32
	n           int
}

func (r *replay) entrance(c *ui.Context, g reelGeom, reduced bool) *entrance {
	d := &r.reel
	e := &entrance{still: reduced, rise: round32(enterRise * g.ss)}
	if !reduced && d.entered != d.gen {
		d.entered, e.from = d.gen, true
		c.Invalidate()
	}
	return e
}

// line poses the slide's next line.
func (e *entrance) line(el ui.Element) ui.Element {
	e.n++
	return e.pose(el, time.Duration(e.n-1)*enterStep, ui.Pose{Y: e.rise, Fade: 1})
}

// picture poses the slide's picture: it settles once, from a little to the
// side, fading in. It moves and fades and never scales (a cover clips its
// corners).
func (e *entrance) picture(el ui.Element) ui.Element {
	return e.pose(el, 0, ui.Pose{X: 3 * e.rise, Fade: 1})
}

func (e *entrance) pose(el ui.Element, delay time.Duration, from ui.Pose) ui.Element {
	if e.still {
		return el
	}
	if e.from {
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

// washFor is the cover a slide is washed in: the slide's own picture, else
// the Replay playlist's.
func washFor(k slideKind, rl services.ReplayReel) *services.Item {
	var it *services.Item
	switch k {
	case slideArtist:
		it = &rl.Artist.Entry.Item
	case slideMonths:
		if rl.Run != nil {
			it = &rl.Run.Artist
		} else {
			for i := range rl.Months {
				if rl.Months[i].Artist != nil {
					it = rl.Months[i].Artist
					break
				}
			}
		}
	case slideSong:
		it = &rl.Song.Entry.Item
	case slideAlbum:
		it = &rl.Album.Entry.Item
	case slideCompare:
		if p := comparePairs(rl); len(p) > 0 {
			it = &p[0].This.Item
		}
	}
	if it == nil || artOf(*it, true) == "" {
		return rl.Playlist
	}
	return it
}

// stripItem is what the strip offers to play on a slide: the top artist,
// song or album on theirs; nil elsewhere.
func stripItem(k slideKind, rl services.ReplayReel) *services.Item {
	switch k {
	case slideArtist:
		return &rl.Artist.Entry.Item
	case slideSong:
		return &rl.Song.Entry.Item
	case slideAlbum:
		return &rl.Album.Entry.Item
	}
	return nil
}

// minutesOfMusic is the first slide's figure: "52,340 minutes of music."
func minutesOfMusic(n int) string {
	return i18n.T("{n, plural, one {# minute of music.} other {# minutes of music.}}", "n", n)
}

// yearLines are the first slide's: the year, the minutes, a day's minutes,
// and the difference from the year before.
func yearLines(rl services.ReplayReel) []reelLine {
	year := rl.Period.Year
	out := []reelLine{
		{text: strconv.Itoa(year), tier: tierSmall},
		{text: minutesOfMusic(rl.Minutes), tier: tierStage, count: rl.Minutes},
	}
	if rl.DailyMinutes > 0 {
		out = append(out, reelLine{text: i18n.T("{n, plural, one {# minute a day.} other {# minutes a day.}}", "n", rl.DailyMinutes), tier: tierMuted})
	}
	if rl.PriorMinutes > 0 {
		before := strconv.Itoa(year - 1)
		diff := rl.Minutes - rl.PriorMinutes
		var s string
		switch {
		case diff > 0:
			s = i18n.T("{n, plural, one {# minute more than in {year}.} other {# minutes more than in {year}.}}", "n", diff, "year", before)
		case diff < 0:
			s = i18n.T("{n, plural, one {# minute fewer than in {year}.} other {# minutes fewer than in {year}.}}", "n", -diff, "year", before)
		default:
			s = i18n.T("As many minutes as in {year}.", "year", before)
		}
		out = append(out, reelLine{text: s, tier: tierMuted})
	}
	return out
}

// artistNote is the one line from what Apple says of the top artist, in this
// order: the listener tier, loyalty or a return, discovery, else since when.
func artistNote(a services.ReplayReelArtist) string {
	if a.ListenerTop > 0 {
		top := i18n.FormatNumber(float64(a.ListenerTop))
		if len(a.ListenerYears) > 1 {
			years := make([]string, len(a.ListenerYears))
			for i, y := range a.ListenerYears {
				years[i] = strconv.Itoa(y)
			}
			return i18n.T("Among their top {n} listeners in {years}.", "n", top, "years", i18n.List(years))
		}
		return i18n.T("Among their top {n} listeners.", "n", top)
	}
	since := strconv.Itoa(a.HighlightYear)
	switch {
	case a.Highlight == services.ReplayHighlightLoyalty && a.HighlightYear > 0:
		return i18n.T("A top artist of yours since {year}.", "year", since)
	case a.Highlight == services.ReplayHighlightThrowback && a.HighlightYear > 0:
		return i18n.T("Back among your top artists for the first time since {year}.", "year", since)
	case a.Highlight == services.ReplayHighlightThrowback:
		return i18n.T("Back among your top artists.")
	case a.Highlight == services.ReplayHighlightDiscovery:
		return i18n.T("New to you this year.")
	case a.FirstYear > 0:
		return i18n.T("You've listened since {year}.", "year", strconv.Itoa(a.FirstYear))
	}
	return ""
}

// artistLines are the top artist's slide: the name, the minutes, Apple's
// note and all time.
func artistLines(a services.ReplayReelArtist) []reelLine {
	out := []reelLine{{text: a.Entry.Item.Name, tier: tierStage}}
	if m := a.Entry.Minutes; m > 0 {
		out = append(out, reelLine{text: i18n.T("{n, plural, one {Your top artist: # minute.} other {Your top artist: # minutes.}}", "n", m), tier: tierLine})
	} else {
		out = append(out, reelLine{text: i18n.T("Your top artist."), tier: tierLine})
	}
	if s := artistNote(a); s != "" {
		out = append(out, reelLine{text: s, tier: tierMuted})
	}
	if a.AllTime {
		out = append(out, reelLine{text: i18n.T("Also your top artist of all time."), tier: tierMuted})
	}
	return out
}

// songLines are the top song's slide: the title and its artist, the plays,
// and the month it was played most.
func songLines(s services.ReplayReelSong) []reelLine {
	out := []reelLine{{text: s.Entry.Item.Name, tier: tierStage}}
	if by := s.Entry.Item.Subtitle; by != "" {
		out = append(out, reelLine{text: by, tier: tierMuted})
	}
	plays := s.Entry.Plays
	if plays > 0 {
		out = append(out, reelLine{text: i18n.T("{n, plural, one {Your top song: # play.} other {Your top song: # plays.}}", "n", plays), tier: tierLine})
	} else {
		out = append(out, reelLine{text: i18n.T("Your top song."), tier: tierLine})
	}
	if s.PeakMonth >= 1 && s.PeakMonth <= 12 {
		month := i18n.MonthName(time.Month(s.PeakMonth))
		if plays > 0 {
			out = append(out, reelLine{text: i18n.T("Most of them in {month}.", "month", month), tier: tierMuted})
		} else {
			out = append(out, reelLine{text: i18n.T("Played most in {month}.", "month", month), tier: tierMuted})
		}
	}
	return out
}

// albumLines are the top album's slide: the title and its artist, the
// minutes, and its most played song.
func albumLines(a services.ReplayReelAlbum) []reelLine {
	out := []reelLine{{text: a.Entry.Item.Name, tier: tierStage}}
	if by := a.Entry.Item.Subtitle; by != "" {
		out = append(out, reelLine{text: by, tier: tierMuted})
	}
	if m := a.Entry.Minutes; m > 0 {
		out = append(out, reelLine{text: i18n.T("{n, plural, one {Your top album: # minute.} other {Your top album: # minutes.}}", "n", m), tier: tierLine})
	} else {
		out = append(out, reelLine{text: i18n.T("Your top album."), tier: tierLine})
	}
	if a.TopSong != nil && a.TopSong.Name != "" {
		out = append(out, reelLine{text: i18n.T("Its top song: {name}.", "name", a.TopSong.Name), tier: tierMuted})
	}
	return out
}

// genreNames are the genres in rank order, by Apple's names.
func genreNames(genres []services.ReplayEntry) []string {
	var out []string
	for _, g := range genres {
		if g.Genre != "" {
			out = append(out, g.Genre)
		}
	}
	return out
}

// moodsLine is "Mostly party and chill.": Apple's two most frequent mood
// words, as Apple sends them ("" for none).
func moodsLine(moods []string) string {
	var words []string
	for _, m := range moods {
		if m != "" && len(words) < 2 {
			words = append(words, m)
		}
	}
	if len(words) == 0 {
		return ""
	}
	return i18n.T("Mostly {moods}.", "moods", i18n.List(words))
}

// runLine is the month slide's sentence: the artist that led the most months
// in a row, and which; else what the row shows.
func runLine(rl services.ReplayReel) string {
	if r := rl.Run; r != nil && r.Artist.Name != "" && r.From >= 1 && r.To <= 12 && r.From < r.To {
		return i18n.T("{artist} led {n, plural, one {# month} other {# months}}, {from} to {to}.",
			"artist", r.Artist.Name, "n", r.To-r.From+1,
			"from", i18n.MonthName(time.Month(r.From)), "to", i18n.MonthName(time.Month(r.To)))
	}
	return i18n.T("Your top artist, month by month.")
}

// milestonesLine is "7 milestones reached: 50,000 minutes, 1,000 songs and
// 250 artists." ("" for none).
func milestonesLine(rl services.ReplayReel) string {
	var reached []string
	for _, m := range rl.Milestones {
		if !m.InProgress && m.Value > 0 {
			reached = append(reached, milestoneText(m))
		}
	}
	n := rl.MilestoneCount
	switch {
	case n > 0 && len(reached) > 0:
		return i18n.T("{n, plural, one {# milestone reached: {list}.} other {# milestones reached: {list}.}}", "n", n, "list", i18n.List(reached))
	case n > 0:
		return i18n.T("{n, plural, one {# milestone reached.} other {# milestones reached.}}", "n", n)
	case len(reached) > 0:
		return i18n.T("Milestones reached: {list}.", "list", i18n.List(reached))
	}
	return ""
}

// runLines are the seventh slide's: the longest run of days and when, then
// the milestones; either stands alone.
func runLines(rl services.ReplayReel) []reelLine {
	var out []reelLine
	if st := rl.Streak; st != nil && st.Days > 0 {
		out = append(out, reelLine{text: i18n.T("{n, plural, one {# day} other {# days}}", "n", st.Days), tier: tierStage})
		if st.From > 0 && st.To >= st.From {
			out = append(out, reelLine{text: i18n.T("Your longest run without a day off, {days}.", "days",
				i18n.DayRange(time.UnixMilli(st.From), time.UnixMilli(st.To))), tier: tierLine})
		} else {
			out = append(out, reelLine{text: i18n.T("Your longest run without a day off."), tier: tierLine})
		}
		if s := milestonesLine(rl); s != "" {
			out = append(out, reelLine{text: s, tier: tierMuted})
		}
		return out
	}
	if s := milestonesLine(rl); s != "" {
		out = append(out, reelLine{text: s, tier: tierStage})
	}
	return out
}

// comparePairs are the pairs of last year's slide with a name this year.
func comparePairs(rl services.ReplayReel) []services.ReplayPair {
	if rl.Comparison == nil || rl.Comparison.PriorYear == 0 {
		return nil
	}
	var out []services.ReplayPair
	for _, p := range rl.Comparison.Pairs {
		if p.This.Item.Name != "" || p.Prior.Item.Name != "" {
			out = append(out, p)
		}
	}
	return out
}

// kindLabel is what a number one is: "Top artist", "Top song", "Top album".
func kindLabel(kind string) string {
	switch kind {
	case services.ReplayArtists:
		return i18n.T("Top artist")
	case services.ReplaySongs:
		return i18n.T("Top song")
	}
	return i18n.T("Top album")
}

// threeItem is one of the year's three: what it is and the item.
type threeItem struct {
	kind string
	item services.Item
}

// threeOf are the year's number one artist, song and album, those known.
func threeOf(rl services.ReplayReel) []threeItem {
	var out []threeItem
	if rl.Artist != nil && rl.Artist.Entry.Item.Name != "" {
		out = append(out, threeItem{services.ReplayArtists, rl.Artist.Entry.Item})
	}
	if rl.Song != nil && rl.Song.Entry.Item.Name != "" {
		out = append(out, threeItem{services.ReplaySongs, rl.Song.Entry.Item})
	}
	if rl.Album != nil && rl.Album.Entry.Item.Name != "" {
		out = append(out, threeItem{services.ReplayAlbums, rl.Album.Entry.Item})
	}
	return out
}

// playLabel is the last slide's first action: "Play Replay 2025".
func playLabel(year int) string { return i18n.T("Play Replay {year}", "year", strconv.Itoa(year)) }

// slideSay is a slide's sentences in reading order: what assistive
// technology reads as it arrives. The small year above a slide's words is
// left out: a bare number run into the next sentence's figure reads as one.
func slideSay(k slideKind, rl services.ReplayReel) []string {
	var lines []reelLine
	switch k {
	case slideYear:
		lines = yearLines(rl)
	case slideArtist:
		lines = artistLines(*rl.Artist)
	case slideMonths:
		return []string{runLine(rl)}
	case slideSong:
		lines = songLines(*rl.Song)
	case slideAlbum:
		lines = albumLines(*rl.Album)
	case slideGenres:
		out := []string{i18n.List(genreNames(rl.Genres))}
		if s := moodsLine(rl.Moods); s != "" {
			out = append(out, s)
		}
		return out
	case slideRun:
		lines = runLines(rl)
	case slideCompare:
		var out []string
		for _, col := range compareColumns(rl) {
			out = append(out, i18n.T("{year}: {names}.", "year", strconv.Itoa(col.year), "names", i18n.List(col.names())))
		}
		return out
	case slideThree:
		var out []string
		for _, t := range threeOf(rl) {
			out = append(out, i18n.T("{kind}: {name}.", "kind", kindLabel(t.kind), "name", t.item.Name))
		}
		return out
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if l.tier != tierSmall {
			out = append(out, l.text)
		}
	}
	return out
}

// compareColumn is one year of last year's slide.
type compareColumn struct {
	year  int
	prior bool
	cells []threeItem // an item with no name leaves its place empty
}

func (col compareColumn) names() []string {
	var out []string
	for _, c := range col.cells {
		if c.item.Name != "" {
			out = append(out, c.item.Name)
		}
	}
	return out
}

// compareColumns are this year's number ones, then last year's.
func compareColumns(rl services.ReplayReel) []compareColumn {
	pairs := comparePairs(rl)
	if len(pairs) == 0 {
		return nil
	}
	this := compareColumn{year: rl.Comparison.Year}
	if this.year == 0 {
		this.year = rl.Period.Year
	}
	prior := compareColumn{year: rl.Comparison.PriorYear, prior: true}
	for _, p := range pairs {
		this.cells = append(this.cells, threeItem{p.Kind, p.This.Item})
		prior.cells = append(prior.cells, threeItem{p.Kind, p.Prior.Item})
	}
	return []compareColumn{this, prior}
}

// slide builds the slide shown, between the bars and the strip, keyed by its
// generation so each arrival enters afresh.
func (r *replay) slide(c *ui.Context, rl services.ReplayReel, g reelGeom, ctx kit.ItemsCtx, reduced bool) {
	d := &r.reel
	if len(d.slides) == 0 {
		return
	}
	k := d.slides[d.at]
	e := r.entrance(c, g, reduced)
	// The slide's words and pictures take no pointer, so a click on them
	// reaches the stage under them; the last slide's actions alone take it.
	box := ui.Box(c.Key("slide:"+strconv.Itoa(d.gen))).Absolute().Top(g.top).Bottom(g.foot).Left(g.left).Right(g.left)
	if k == slideThree {
		box.PassThrough()
	} else {
		box.IgnoreInput(true)
	}
	box.Children(func() {
		switch k {
		case slideYear:
			r.wordsSlide(c, g, e, yearLines(rl), g.colW, reduced)
		case slideArtist:
			r.pictureSlide(c, g, e, artistLines(*rl.Artist), rl.Artist.Entry.Item, true)
		case slideMonths:
			r.monthsSlide(c, g, e, rl)
		case slideSong:
			r.pictureSlide(c, g, e, songLines(*rl.Song), rl.Song.Entry.Item, false)
		case slideAlbum:
			r.pictureSlide(c, g, e, albumLines(*rl.Album), rl.Album.Entry.Item, false)
		case slideGenres:
			r.genresSlide(c, g, e, rl)
		case slideRun:
			r.wordsSlide(c, g, e, runLines(rl), g.colW, reduced)
		case slideCompare:
			r.compareSlide(c, g, e, rl)
		case slideThree:
			r.threeSlide(c, g, e, rl, ctx)
		}
	})
}

// words builds lines down a column, each posed as it enters.
func (r *replay) words(c *ui.Context, g reelGeom, e *entrance, lines []reelLine, width float32, reduced bool) {
	prev := tier(-1)
	for i, l := range lines {
		key := "line:" + strconv.Itoa(i)
		var el ui.Element
		switch {
		case l.count > 0:
			el = r.minutesLine(c, g, key, l, width, reduced)
		case l.tier == tierStage:
			el = g.text(c, key, l.text, l.tier, 3)
		default:
			el = g.text(c, key, l.text, l.tier, 2)
		}
		if prev >= 0 {
			el.Margin(g.space(prev, l.tier), 0, 0, 0)
		}
		e.line(el.Shrink(0))
		prev = l.tier
	}
}

// wordsSlide is a slide of words alone in the left column.
func (r *replay) wordsSlide(c *ui.Context, g reelGeom, e *entrance, lines []reelLine, width float32, reduced bool) {
	ui.Column(c.Key("words")).FillHeight().Width(width).Justify(ui.Center).Children(func() {
		r.words(c, g, e, lines, width, reduced)
	})
}

// pictureSlide is the words in the left column and the picture large at the
// right: round for an artist, as artists are everywhere in Sona. The picture
// is decoration, its name being in the words.
func (r *replay) pictureSlide(c *ui.Context, g reelGeom, e *entrance, lines []reelLine, it services.Item, round bool) {
	ui.Row(c.Key("row")).FillWidth().FillHeight().AlignItems(ui.Center).Gap(g.gap).Children(func() {
		width := g.w - 2*g.left - g.gap - g.pic
		ui.Column(c.Key("words")).Grow(1).Basis(0).MinWidth(0).Children(func() {
			r.words(c, g, e, lines, width, true)
		})
		e.picture(kit.Artwork(c.Key("picture"), r.env.Art, artOf(it, true), g.pic, kit.ArtOpts{Round: round, Edge: !round}).Shrink(0))
	})
}

// monthsSlide is the twelve months in calendar order, each its short name
// over its number one artist's picture, arriving one after another; under
// them the longest run of months one artist led, whose months stand out.
func (r *replay) monthsSlide(c *ui.Context, g reelGeom, e *entrance, rl services.ReplayReel) {
	var byMonth [12]*services.Item
	for _, m := range rl.Months {
		if m.Month >= 1 && m.Month <= 12 && m.Artist != nil && m.Artist.Name != "" {
			byMonth[m.Month-1] = m.Artist
		}
	}
	gap := max(round32(16*g.s), 8)
	cell := float32(math.Floor(float64((g.w - 2*g.left - 11*gap) / 12)))
	run := rl.Run
	hasRun := run != nil && run.From >= 1 && run.From < run.To && run.To <= 12
	inRun := func(m int) bool { return hasRun && m >= run.From && m <= run.To }
	ui.Column(c.Key("months")).FillHeight().FillWidth().Justify(ui.Center).Children(func() {
		list := ui.Row(c.Key("cells")).Gap(gap).AlignItems(ui.Start).Role(ui.RoleList).Label(i18n.T("Top Artist by Month"))
		list.Children(func() {
			for i := range 12 {
				month := i18n.ShortMonth(time.Month(i + 1))
				it := byMonth[i]
				label := i18n.MonthName(time.Month(i + 1))
				if it != nil {
					label = i18n.T("{month}: {name}", "month", label, "name", it.Name)
				}
				cl := ui.Column(c.Key("m:"+strconv.Itoa(i))).Width(cell).Shrink(0).Gap(round32(10*g.s)).AlignItems(ui.Center).
					Role(ui.RoleListItem).Label(label)
				// The run's months stand out: their names in ink, the other
				// months' pictures held back (their names keep the muted ink's
				// contrast).
				led, out := inRun(i+1), hasRun && !inRun(i+1)
				cl.Children(func() {
					name := g.text(c, "name", month, tierSmall, 1).Role(ui.RoleNone)
					if led {
						name.TextColor(theme.C("ink"))
					}
					var art ui.Element
					if it != nil {
						art = kit.Artwork(c.Key("art"), r.env.Art, artOf(*it, false), cell, kit.ArtOpts{Round: true})
					} else {
						art = ui.Box(c.Key("none")).Size(cell, cell).Radius(cell / 2).Background(theme.C("ink").Alpha(0.08))
					}
					if out {
						art.Opacity(0.42)
					}
				})
				e.pose(cl, time.Duration(i)*monthStep, ui.Pose{Y: e.rise, Fade: 1})
			}
		})
		line := g.text(c, "run", runLine(rl), tierStage, 3).MaxWidth(g.colW).Margin(round32(44*g.s), 0, 0, 0)
		e.pose(line, 12*monthStep, ui.Pose{Y: e.rise, Fade: 1})
	})
}

// genreInk is each genre's ink by its rank: the first in full, the rest
// stepping down, all at one size (as Full-Screen Lyrics tells its lines
// apart). The faintest stays above 3:1 on the scrim, as large type must.
var genreInk = [...]float32{1, 0.74, 0.6, 0.52, 0.46}

// genresSlide is words alone: the genres in rank order, then Apple's mood
// words.
func (r *replay) genresSlide(c *ui.Context, g reelGeom, e *entrance, rl services.ReplayReel) {
	names := genreNames(rl.Genres)
	ui.Column(c.Key("genres")).FillHeight().Width(g.colW).Justify(ui.Center).Children(func() {
		list := ui.Column(c.Key("list")).Role(ui.RoleList).Label(i18n.T("Top Genres"))
		list.Children(func() {
			for i, name := range names {
				ink := theme.C("ink").Alpha(genreInk[min(i, len(genreInk)-1)])
				el := g.text(c, "g:"+strconv.Itoa(i), name, tierStage, 2).TextColor(ink).Role(ui.RoleListItem).Label(name)
				e.line(el)
			}
		})
		if s := moodsLine(rl.Moods); s != "" {
			e.line(g.text(c, "moods", s, tierMuted, 2).Margin(round32(30*g.s), 0, 0, 0))
		}
	})
}

// compareSlide is last year beside this one: two columns headed by the
// years, each with its number one artist, song and album, small pictures
// with their names.
func (r *replay) compareSlide(c *ui.Context, g reelGeom, e *entrance, rl services.ReplayReel) {
	pic := max(round32(96*g.s), 48)
	ui.Row(c.Key("compare")).FillHeight().Width(min(g.w-2*g.left, round32(1.1*g.colW))).AlignItems(ui.Center).Gap(round32(1.5*g.gap)).Children(func() {
		for ci, col := range compareColumns(rl) {
			ui.Column(c.Key("col:"+strconv.Itoa(ci))).Grow(1).Basis(0).MinWidth(0).Gap(round32(22*g.s)).Role(ui.RoleGroup).Label(strconv.Itoa(col.year)).Children(func() {
				head := g.text(c, "year", strconv.Itoa(col.year), tierStage, 1).Role(ui.RoleHeading).Level(2).Margin(0, 0, round32(10*g.s), 0)
				if col.prior {
					head.TextColor(theme.C("ink-muted"))
				}
				e.line(head)
				for i, cell := range col.cells {
					row := ui.Row(c.Key("cell:"+strconv.Itoa(i))).Gap(round32(20*g.s)).AlignItems(ui.Center).MinHeight(pic)
					row.Children(func() {
						if cell.item.Name == "" {
							return
						}
						round := cell.kind == services.ReplayArtists
						kit.Artwork(c.Key("art"), r.env.Art, artOf(cell.item, false), pic, kit.ArtOpts{Round: round, Edge: !round}).Shrink(0)
						ui.Column(c.Key("words")).Grow(1).Basis(0).MinWidth(0).Children(func() {
							g.text(c, "name", cell.item.Name, tierLine, 2)
							g.text(c, "kind", kindLabel(cell.kind), tierSmall, 1)
						})
					})
					e.line(row)
				}
			})
		}
	})
}

// threeSlide is the year in three: the top artist's, song's and album's
// pictures in a row with their names, then what to do next: play the Replay
// playlist (as the page's Play does), see the charts (the page under the
// reel) or watch again. The deck stops here.
func (r *replay) threeSlide(c *ui.Context, g reelGeom, e *entrance, rl services.ReplayReel, ctx kit.ItemsCtx) {
	d := &r.reel
	three := threeOf(rl)
	gap := round32(40 * g.s)
	pic := min(round32(0.3*g.h), float32(math.Floor(float64((g.w-2*g.left-2*gap)/3))))
	ui.Column(c.Key("three")).FillHeight().Justify(ui.Center).PassThrough().Children(func() {
		e.line(g.text(c, "year", strconv.Itoa(rl.Period.Year), tierSmall, 1).Margin(0, 0, round32(18*g.s), 0).IgnoreInput(true))
		row := ui.Row(c.Key("covers")).Gap(gap).AlignItems(ui.Start).IgnoreInput(true)
		row.Children(func() {
			for i, t := range three {
				round := t.kind == services.ReplayArtists
				ui.Column(c.Key("t:"+strconv.Itoa(i))).Width(pic).Shrink(0).Gap(round32(6*g.s)).Children(func() {
					kit.Artwork(c.Key("art"), r.env.Art, artOf(t.item, true), pic, kit.ArtOpts{Round: round, Edge: !round}).Margin(0, 0, round32(10*g.s), 0)
					g.text(c, "name", t.item.Name, tierLine, 2)
					g.text(c, "kind", kindLabel(t.kind), tierSmall, 1)
				})
			}
		})
		e.picture(row)
		actions := ui.Row(c.Key("actions")).Gap(12).AlignItems(ui.Center).Margin(round32(44*g.s), 0, 0, 0).PassThrough()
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

// minutesLine is the first slide's figure: it counts up once, the first time
// the slide shows after the reel opens (and after Watch again), over about a
// second, eased out; then it stands as text. The count is painted from the
// clock over the steps shaped once as the slide arrives: no build, layout or
// shaping per frame. With reduced motion the final figure stands at once.
func (r *replay) minutesLine(c *ui.Context, g reelGeom, key string, l reelLine, width float32, reduced bool) ui.Element {
	d := &r.reel
	now := c.Now()
	if !reduced && !d.counted {
		d.counted, d.countAt = true, now
	}
	size, lh := g.stage, round32(g.stage*reelStageLH)
	ink := theme.C("ink")
	t := now.Sub(d.countAt)
	if reduced || t >= countFor {
		return theme.Tabular(c.Key(key), l.text).FontSize(size).FixedLineHeight(lh).FontWeight(700).TextColor(ink).MaxLines(3).TextAlign(ui.Start)
	}
	c.After(countFor - t)
	k := countKey{n: l.count, size: size, width: width, rev: i18n.Revision()}
	if d.count == nil || d.count.key != k {
		d.count = shapeCount(k)
	}
	s, from := d.count, d.countAt
	return ui.Box(c.Key(key)).Size(s.w, s.h).Role(ui.RoleText).Label(l.text).Draw(func(p *ui.Painter, rc ui.Rect) {
		i := countSteps - 1
		if t := p.Now().Sub(from); t < countFor {
			f := 1 - math.Pow(2, -10*float64(t)/float64(countFor))
			i = min(int(math.Round(f*float64(countSteps-1))), countSteps-1)
			kit.AnimationFrames(p)
		}
		p.TextLayout(s.steps[i], rc.X, rc.Y, ink)
	})
}

// countKey is what the count's steps are shaped for.
type countKey struct {
	n           int
	size, width float32
	rev         uint64
}

// countShape is the count's steps, each the whole sentence with the figure on
// its way up, shaped once in the face and tabular figures of the text that
// follows it.
type countShape struct {
	key   countKey
	steps []*ui.TextLayout
	w, h  float32
}

func shapeCount(k countKey) *countShape {
	font := ui.Font{Family: theme.FontFamily, Size: k.size, Weight: 700, LineHeight: reelStageLH}
	s := &countShape{key: k, steps: make([]*ui.TextLayout, countSteps)}
	for i := range countSteps {
		v := int(math.Round(float64(k.n) * float64(i) / float64(countSteps-1)))
		l := ui.ShapeRichTextWith(theme.FigureSpans(minutesOfMusic(v)), font, ui.TextShape{Width: k.width})
		w, h := l.Size()
		s.w, s.h = max(s.w, w), max(s.h, h)
		s.steps[i] = l
	}
	return s
}
