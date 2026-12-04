package replay

import (
	"slices"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// Month by month, the milestones and the year in three (reel_copy.go has
// the voice guide and the shared helpers). Each has a list or cards under
// its lead, so the lead stands alone unless one sentence earns its place.

// The months page's thresholds, over the k months that have a top artist
// (12 in a whole year with data every month). Months are named, never
// seasons: which months are spring depends on the hemisphere, which Apple
// does not say.
const (
	// monthsMin: with fewer months that have a top artist the page is left
	// out.
	monthsMin = 3
	// mostOf: one artist led "most of the year" from mostOf of 12 months,
	// scaled to k and rounded up (7 of 12, 5 of 8, 3 of 4).
	mostOf = 7
	// manyOf: "a different artist nearly every month" from manyOf different
	// leaders in 12 months, scaled to k and rounded up (9 of 12, 6 of 8, 3
	// of 3).
	manyOf = 9
	// runMin: Apple's run of months one artist led is told from runMin
	// months; a shorter one is no pattern, and the other sentences take it.
	runMin = 3
)

// ofTwelve is n of 12 months scaled to k months, rounded up.
func ofTwelve(n, k int) int { return (n*k + 11) / 12 }

// monthLeader is an artist who led one or more months, and which.
type monthLeader struct {
	artist services.Item
	months []int
}

// monthCells are the months from the first with a top artist to the last,
// in calendar order, each with its top artist (nil for a month between them
// that has none); nil when no month has one.
func monthCells(months []services.ReplayMonthTop) []monthCell {
	var by [13]*services.Item
	first, last := 0, 0
	for _, m := range months {
		if m.Month < 1 || m.Month > 12 || m.Artist == nil || m.Artist.Name == "" {
			continue
		}
		by[m.Month] = m.Artist
		if first == 0 || m.Month < first {
			first = m.Month
		}
		last = max(last, m.Month)
	}
	if first == 0 {
		return nil
	}
	cells := make([]monthCell, 0, last-first+1)
	for m := first; m <= last; m++ {
		cells = append(cells, monthCell{Month: m, Artist: by[m]})
	}
	return cells
}

// copyMonths is month by month: the months' top artists (from the first
// month with one to the last), and one sentence on their pattern, chosen
// in this order:
//
//   - most: one artist led at least ofTwelve(mostOf, k) months, not all in
//     one run ("Ember Sound led 8 of your 12 months.");
//   - many: at least ofTwelve(manyOf, k) different artists led a month
//     ("10 different artists took turns at number one.");
//   - run: Apple's longest run of months one artist led, from runMin
//     months ("Ember Sound led every month from January to May."); a run
//     that is all of an artist's months beats most, being the more exact;
//   - else the one artist who led the most months, from two ("led 3
//     months, more than anyone"), or, with a tie, how many artists led the
//     months.
//
// When the artist the sentence names is not the year's top artist but the
// top artist led a month too, it ends "but The Lantern Choir took the
// year". When the top artist led no month at all, the body says so; it is
// the only body. The cells the sentence names (the run's months, or the
// artist's) are Led, and the artist it names is the page's Item. Left out
// with fewer than monthsMin months that have a top artist.
func copyMonths(in reelInput, th thread) (reelPage, bool) {
	cells := monthCells(in.Reel.Months)
	var leaders []monthLeader
	k := 0
	for _, c := range cells {
		if c.Artist == nil {
			continue
		}
		k++
		i := slices.IndexFunc(leaders, func(l monthLeader) bool { return sameItem(l.artist, *c.Artist) })
		if i < 0 {
			leaders = append(leaders, monthLeader{artist: *c.Artist})
			i = len(leaders) - 1
		}
		leaders[i].months = append(leaders[i].months, c.Month)
	}
	if k < monthsMin {
		return reelPage{}, false
	}

	var top *services.Item
	topMonths := 0
	if th.Artist != nil {
		top = &th.Artist.Entry.Item
		for _, l := range leaders {
			if sameItem(l.artist, *top) {
				topMonths = len(l.months)
			}
		}
	}
	// best is the artist who led the most months; tie when another led as
	// many.
	best, tie := 0, false
	for i := 1; i < len(leaders); i++ {
		switch n, m := len(leaders[i].months), len(leaders[best].months); {
		case n > m:
			best, tie = i, false
		case n == m:
			tie = true
		}
	}
	lb := leaders[best]
	run := in.Reel.Run
	if run != nil && (run.From < 1 || run.To > 12 || run.To-run.From+1 < runMin || run.Artist.Name == "") {
		run = nil
	}
	runLen := 0
	if run != nil {
		runLen = run.To - run.From + 1
	}
	most := !tie && len(lb.months) >= ofTwelve(mostOf, k) &&
		(run == nil || !sameItem(run.Artist, lb.artist) || runLen < len(lb.months))
	many := len(leaders) >= ofTwelve(manyOf, k)

	p := reelPage{Kind: pageMonths}
	b := &says{}
	var named *services.Item
	var led []int
	// other says the named artist is not the year's top artist, who led a
	// month too.
	other := func(a services.Item) bool { return top != nil && topMonths > 0 && !sameItem(a, *top) }
	switch {
	case !most && !many && run != nil:
		named = &run.Artist
		for m := run.From; m <= run.To; m++ {
			led = append(led, m)
		}
		name, from, to := b.nameOf(run.Artist), b.name(monthText(run.From)), b.name(monthText(run.To))
		if other(run.Artist) {
			p.Lead = para(b.sentence(i18n.T("{artist} led {from} to {to}, but {top} took the year.",
				"artist", name, "from", from, "to", to, "top", b.nameOf(*top))))
		} else {
			p.Lead = para(b.sentence(i18n.T("{artist} led every month from {from} to {to}.", "artist", name, "from", from, "to", to)))
		}
	case most:
		named = &lb.artist
		led = lb.months
		n := len(lb.months)
		name, count, total := b.nameOf(lb.artist), b.figure(num(n), ""), b.figure(num(k), "")
		if other(lb.artist) {
			p.Lead = para(b.sentence(i18n.T("{k, plural, one {{artist} led {count} of {total} month, but {top} took the year.} other {{artist} led {count} of {total} months, but {top} took the year.}}",
				"n", n, "k", k, "artist", name, "count", count, "total", total, "top", b.nameOf(*top))))
		} else if n == k {
			p.Lead = para(b.sentence(i18n.T("{k, plural, one {{artist} led your only month.} other {{artist} led every one of your {total} months.}}",
				"k", k, "artist", name, "total", total)))
		} else {
			p.Lead = para(b.sentence(i18n.T("{k, plural, one {{artist} led {count} of your {total} month.} other {{artist} led {count} of your {total} months.}}",
				"n", n, "k", k, "artist", name, "count", count, "total", total)))
		}
	case !many && !tie && len(lb.months) >= 2:
		named = &lb.artist
		led = lb.months
		n := len(lb.months)
		name, count := b.nameOf(lb.artist), b.figure(num(n), "")
		if other(lb.artist) {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led {count} month, but {top} took the year.} other {{artist} led {count} months, but {top} took the year.}}",
				"n", n, "artist", name, "count", count, "top", b.nameOf(*top))))
		} else {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led {count} month, more than anyone.} other {{artist} led {count} months, more than anyone.}}",
				"n", n, "artist", name, "count", count)))
		}
	case many:
		p.Lead = para(b.sentence(i18n.T("{n, plural, one {{count} different artist took turns at number one.} other {{count} different artists took turns at number one.}}",
			"n", len(leaders), "count", b.figure(num(len(leaders)), ""))))
	default:
		p.Lead = para(b.sentence(i18n.T("{n, plural, one {{count} different artist led your {k, plural, one {{total} month} other {{total} months}}.} other {{count} different artists led your {k, plural, one {{total} month} other {{total} months}}.}}",
			"n", len(leaders), "count", b.figure(num(len(leaders)), ""), "k", k, "total", b.figure(num(k), ""))))
	}
	if top != nil && topMonths == 0 {
		sb := &says{}
		p.Body = para(sb.sentence(i18n.T("{artist} never led a month, yet topped the year.", "artist", sb.nameOf(*top))))
	}

	for i := range cells {
		c := &cells[i]
		c.Led = named != nil && c.Artist != nil && sameItem(*c.Artist, *named) && slices.Contains(led, c.Month)
	}
	p.Months = cells
	if named != nil {
		it := *named
		p.Item, p.Wash = &it, washItem(&it)
	}
	return p, true
}

// milestoneKinds are the milestone kinds in the order they are told.
var milestoneKinds = []string{services.ReplayMilestoneMinutes, services.ReplayMilestoneSongs, services.ReplayMilestoneArtists}

// milestoneLadders are the milestones reached, per kind in milestoneKinds
// order, lowest first: the summary's, which has every one, else (no
// summary, or none in it) the reel's highest of each kind. Never one under
// way (InProgress).
func milestoneLadders(in reelInput) []ladder {
	src := in.Reel.Milestones
	if in.Summary != nil && len(in.Summary.Milestones) > 0 {
		src = in.Summary.Milestones
	}
	var out []ladder
	for _, kind := range milestoneKinds {
		var vals []int
		for _, m := range src {
			if m.Kind == kind && !m.InProgress && m.Value > 0 && !slices.Contains(vals, m.Value) {
				vals = append(vals, m.Value)
			}
		}
		if len(vals) > 0 {
			slices.Sort(vals)
			out = append(out, ladder{Kind: kind, Values: vals})
		}
	}
	return out
}

// copyMilestones is the milestones and the longest run of days: how many
// were reached (the ladders show which), then the run. Either stands
// alone; the page is left out with neither.
func copyMilestones(in reelInput, th thread) (reelPage, bool) {
	ladders := milestoneLadders(in)
	reached := 0
	for _, l := range ladders {
		reached += len(l.Values)
	}
	var sents []sentence
	if n := max(in.Reel.MilestoneCount, reached); n > 0 {
		b := &says{}
		sents = append(sents, b.sentence(i18n.T("{n, plural, one {You passed {count} milestone this year.} other {You passed {count} milestones this year.}}",
			"n", n, "count", b.figure(num(n), "trophy"))))
	}
	if s, ok := streakSentence(in.Reel.Streak); ok {
		sents = append(sents, s)
	}
	if len(sents) == 0 {
		return reelPage{}, false
	}
	return reelPage{Kind: pageMilestones, Lead: para(sents[0]), Body: para(sents[1:]...), Ladders: ladders}, true
}

// monthDays is the most days a month has: a run longer than it is longer
// than any month.
const monthDays = 31

// streakSentence is the longest run of days with listening, from two days:
// "You listened 20 days straight, March 1 – 20."; past monthDays, that it
// is longer than any month; without the dates, the days alone.
func streakSentence(st *services.ReplayStreak) (sentence, bool) {
	if st == nil || st.Days < 2 {
		return sentence{}, false
	}
	b := &says{}
	days := b.figure(num(st.Days), "calendar")
	long := st.Days > monthDays
	if st.From > 0 && st.To >= st.From {
		rng := b.name(i18n.DayRange(time.UnixMilli(st.From), time.UnixMilli(st.To)))
		if long {
			return b.sentence(i18n.T("{n, plural, one {You listened {days} day straight, {range}, longer than any month.} other {You listened {days} days straight, {range}, longer than any month.}}",
				"n", st.Days, "days", days, "range", rng)), true
		}
		return b.sentence(i18n.T("{n, plural, one {You listened {days} day straight, {range}.} other {You listened {days} days straight, {range}.}}",
			"n", st.Days, "days", days, "range", rng)), true
	}
	if long {
		return b.sentence(i18n.T("{n, plural, one {You listened {days} day straight, longer than any month.} other {You listened {days} days straight, longer than any month.}}",
			"n", st.Days, "days", days)), true
	}
	return b.sentence(i18n.T("{n, plural, one {You listened {days} day straight.} other {You listened {days} days straight.}}",
		"n", st.Days, "days", days)), true
}

// copyThree is the year in three: the top artist, album and song as cards,
// and one sentence on how they relate, the first that holds of:
//
//   - the album and the song are both the top artist's;
//   - only the song is, or only the album;
//   - the album is a compilation, which is by no one: the three named, the
//     song with its artist;
//   - the song and the album share an artist who is not the top artist;
//   - three different artists, named;
//   - else the three named.
//
// Left out unless Apple named all three.
func copyThree(_ reelInput, th thread) (reelPage, bool) {
	if th.Artist == nil || th.Song == nil || th.Album == nil {
		return reelPage{}, false
	}
	artist, song, album := th.Artist.Entry.Item, th.Song.Entry.Item, th.Album.Entry.Item
	p := reelPage{Kind: pageThree, Three: []threeCard{
		{Label: i18n.T("Top artist"), Item: artist},
		{Label: i18n.T("Top album"), Item: album},
		{Label: i18n.T("Top song"), Item: song},
	}}
	b := &says{}
	year := yearText(th.Year)
	var s sentence
	switch songBy, albumBy := song.Subtitle, album.Subtitle; {
	case th.SongByTop && th.AlbumByTop:
		s = b.sentence(i18n.T("All three lead back to {artist}.", "artist", b.nameOf(artist)))
	case th.SongByTop || th.AlbumByTop:
		s = b.sentence(i18n.T("Two of the three are by {artist}.", "artist", b.nameOf(artist)))
	case compilation(album) && songBy != "":
		s = b.sentence(i18n.T("{artist}, {song} by {songBy}, and the compilation {album} led your {year}.",
			"artist", b.nameOf(artist), "song", b.nameOf(song), "songBy", b.name(songBy), "album", b.nameOf(album), "year", year))
	case compilation(album):
		s = b.sentence(i18n.T("{artist}, {song}, and the compilation {album} led your {year}.",
			"artist", b.nameOf(artist), "song", b.nameOf(song), "album", b.nameOf(album), "year", year))
	case songBy != "" && songBy == albumBy:
		s = b.sentence(i18n.T("{album} and {song} are both by {by}.", "album", b.nameOf(album), "song", b.nameOf(song), "by", b.name(songBy)))
	case songBy != "" && albumBy != "" && songBy != artist.Name && albumBy != artist.Name:
		s = b.sentence(i18n.T("Three artists led your year: {artist}, {albumBy}, and {songBy}.",
			"artist", b.nameOf(artist), "albumBy", b.name(albumBy), "songBy", b.name(songBy)))
	default:
		s = b.sentence(i18n.T("{artist}, {album}, and {song} led your {year}.",
			"artist", b.nameOf(artist), "album", b.nameOf(album), "song", b.nameOf(song), "year", year))
	}
	p.Lead = para(s)
	return p, true
}
