package replay

import (
	"slices"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// Month by month, the milestones and the year in three (reel_copy.go has
// the voice guide and the shared helpers).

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
	// fullMonths: a year with a top artist in fewer months than this, or
	// with a month before December missing, says how many months it has.
	// Replay's year closes before December, so January to November is a
	// whole year.
	fullMonths = 11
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

// copyMonths is month by month: the twelve months' top artists (from the
// first month with one to the last), and one sentence on their pattern,
// chosen in this order:
//
//   - most: one artist led at least ofTwelve(mostOf, k) months, which is
//     always more than half, not all in one run ("Ember Sound led 8 of the
//     12 months, more than half of them.");
//   - many: at least ofTwelve(manyOf, k) different artists led a month
//     ("Your number one kept changing, with 10 different artists leading
//     your 12 months.");
//   - run: Apple's longest run of months one artist led, from runMin
//     months ("Ember Sound led every month from January to May, 5 in a
//     row."); a run that is all of an artist's months beats most, being
//     the more exact;
//   - else the one artist who led the most months, from two ("led 3
//     months, more than any other artist"), or, with a tie, how many
//     artists led the months.
//
// The run and most sentences add, when the artist they name is not the
// year's top artist but the top artist led a month too, "even though the
// year went to The Lantern Choir". When the top artist led no month at all
// the body says so; after the many sentence it says how many of the
// months the top artist led. With fewer than fullMonths months that have a
// top artist, or a month before December without one, the body ends on
// how many there are. The cells the sentence names
// (the run's months, or the artist's) are Led. Left out with fewer than
// monthsMin months that have a top artist.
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
	// relation is how the named artist stands to the year's top artist:
	// 1 the same, 2 another who led a month, 0 nothing to say.
	relation := func(a services.Item) int {
		switch {
		case top == nil || topMonths == 0:
			return 0
		case sameItem(a, *top):
			return 1
		}
		return 2
	}
	spread := many
	switch {
	case !most && !many && run != nil:
		named = &run.Artist
		for m := run.From; m <= run.To; m++ {
			led = append(led, m)
		}
		name, count := b.nameOf(run.Artist), b.figure(num(runLen), "")
		from, to := b.name(monthText(run.From)), b.name(monthText(run.To))
		if relation(run.Artist) == 2 {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led every month from {from} to {to}, {count} in a row, even though the year went to {top}.} other {{artist} led every month from {from} to {to}, {count} in a row, even though the year went to {top}.}}",
				"n", runLen, "artist", name, "count", count, "from", from, "to", to, "top", b.nameOf(*top))))
		} else {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led every month from {from} to {to}, {count} in a row.} other {{artist} led every month from {from} to {to}, {count} in a row.}}",
				"n", runLen, "artist", name, "count", count, "from", from, "to", to)))
		}
	case most:
		named = &lb.artist
		led = lb.months
		n := len(lb.months)
		name, count, total := b.nameOf(lb.artist), b.figure(num(n), ""), b.figure(num(k), "")
		if relation(lb.artist) == 2 {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led {count} of the {total} months, even though the year went to {top}.} other {{artist} led {count} of the {total} months, even though the year went to {top}.}}",
				"n", n, "artist", name, "count", count, "k", k, "total", total, "top", b.nameOf(*top))))
		} else {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led {count} of the {total} months, more than half of them.} other {{artist} led {count} of the {total} months, more than half of them.}}",
				"n", n, "artist", name, "count", count, "k", k, "total", total)))
		}
	case !many && !tie && len(lb.months) >= 2:
		named = &lb.artist
		led = lb.months
		n := len(lb.months)
		name, count := b.nameOf(lb.artist), b.figure(num(n), "")
		if relation(lb.artist) == 2 {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led {count} month, more than any other artist, even though the year went to {top}.} other {{artist} led {count} months, more than any other artist, even though the year went to {top}.}}",
				"n", n, "artist", name, "count", count, "top", b.nameOf(*top))))
		} else {
			p.Lead = para(b.sentence(i18n.T("{n, plural, one {{artist} led {count} month, more than any other artist.} other {{artist} led {count} months, more than any other artist.}}",
				"n", n, "artist", name, "count", count)))
		}
	case spread:
		p.Lead = para(b.sentence(i18n.T("{n, plural, one {Your number one kept changing, with {count} different artist leading your {k, plural, one {{total} month} other {{total} months}}.} other {Your number one kept changing, with {count} different artists leading your {k, plural, one {{total} month} other {{total} months}}.}}",
			"n", len(leaders), "count", b.figure(num(len(leaders)), ""), "k", k, "total", b.figure(num(k), ""))))
	default:
		many = true
		p.Lead = para(b.sentence(i18n.T("{n, plural, one {{count} different artist led your {k, plural, one {{total} month} other {{total} months}}.} other {{count} different artists led your {k, plural, one {{total} month} other {{total} months}}.}}",
			"n", len(leaders), "count", b.figure(num(len(leaders)), ""), "k", k, "total", b.figure(num(k), ""))))
	}

	var body []sentence
	switch {
	case top != nil && topMonths == 0:
		sb := &says{}
		body = append(body, sb.sentence(i18n.T("{artist} didn't lead a single month, and still came out on top for the year.",
			"artist", sb.nameOf(*top))))
	case top != nil && many:
		sb := &says{}
		body = append(body, sb.sentence(i18n.T("{n, plural, one {Of those, {artist} led {count}.} other {Of those, {artist} led {count}.}}",
			"n", topMonths, "artist", sb.nameOf(*top), "count", sb.figure(num(topMonths), ""))))
	}
	gap := slices.ContainsFunc(cells, func(c monthCell) bool { return c.Month < 12 && c.Artist == nil }) ||
		cells[0].Month > 1 || cells[len(cells)-1].Month < fullMonths
	if !many && (k < fullMonths || gap) {
		sb := &says{}
		count := sb.figure(num(k), "")
		if k == len(cells) {
			body = append(body, sb.sentence(i18n.T("{n, plural, one {Apple Music named a top artist for {count} month, from {from} to {to}.} other {Apple Music named a top artist for {count} months, from {from} to {to}.}}",
				"n", k, "count", count, "from", sb.name(monthText(cells[0].Month)), "to", sb.name(monthText(cells[len(cells)-1].Month)))))
		} else {
			body = append(body, sb.sentence(i18n.T("{n, plural, one {Apple Music named a top artist for {count} month.} other {Apple Music named a top artist for {count} months.}}",
				"n", k, "count", count)))
		}
	}
	p.Body = para(body...)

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
// were reached, with the highest of each kind in the ladders (so the words
// and the ladders agree), then the run. Either stands alone; the page is
// left out with neither.
func copyMilestones(in reelInput, th thread) (reelPage, bool) {
	ladders := milestoneLadders(in)
	reached := 0
	for _, l := range ladders {
		reached += len(l.Values)
	}
	var sents []sentence
	if s, ok := milestoneCount(max(in.Reel.MilestoneCount, reached), ladders, th); ok {
		sents = append(sents, s)
	}
	if s, ok := streakSentence(in.Reel.Streak, th); ok {
		sents = append(sents, s)
	}
	if len(sents) == 0 {
		return reelPage{}, false
	}
	return reelPage{Kind: pageMilestones, Lead: para(sents[0]), Body: para(sents[1:]...), Ladders: ladders}, true
}

// milestoneCount is "You passed 7 milestones along the way, up to 50,000
// minutes, 1,000 different songs and 250 different artists.": the count
// (at least the reached ones known), then the highest of each kind there
// is.
func milestoneCount(n int, ladders []ladder, _ thread) (sentence, bool) {
	if n <= 0 {
		return sentence{}, false
	}
	b := &says{}
	count := b.figure(num(n), "trophy")
	hi := map[string]int{}
	for _, l := range ladders {
		hi[l.Kind] = l.Values[len(l.Values)-1]
	}
	mins, songs, arts := hi[services.ReplayMilestoneMinutes], hi[services.ReplayMilestoneSongs], hi[services.ReplayMilestoneArtists]
	fig := func(v int) string { return b.figure(num(v), "") }
	switch {
	case mins > 0 && songs > 0 && arts > 0:
		return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way, up to {mn, plural, one {{minutes} minute} other {{minutes} minutes}}, {sn, plural, one {{songs} different song} other {{songs} different songs}}, and {an, plural, one {{artists} different artist} other {{artists} different artists}}.} other {You passed {count} milestones along the way, up to {mn, plural, one {{minutes} minute} other {{minutes} minutes}}, {sn, plural, one {{songs} different song} other {{songs} different songs}}, and {an, plural, one {{artists} different artist} other {{artists} different artists}}.}}",
			"n", n, "count", count, "mn", mins, "minutes", fig(mins), "sn", songs, "songs", fig(songs), "an", arts, "artists", fig(arts))), true
	case mins > 0 && songs > 0:
		return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way, up to {mn, plural, one {{minutes} minute} other {{minutes} minutes}} and {sn, plural, one {{songs} different song} other {{songs} different songs}}.} other {You passed {count} milestones along the way, up to {mn, plural, one {{minutes} minute} other {{minutes} minutes}} and {sn, plural, one {{songs} different song} other {{songs} different songs}}.}}",
			"n", n, "count", count, "mn", mins, "minutes", fig(mins), "sn", songs, "songs", fig(songs))), true
	case mins > 0 && arts > 0:
		return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way, up to {mn, plural, one {{minutes} minute} other {{minutes} minutes}} and {an, plural, one {{artists} different artist} other {{artists} different artists}}.} other {You passed {count} milestones along the way, up to {mn, plural, one {{minutes} minute} other {{minutes} minutes}} and {an, plural, one {{artists} different artist} other {{artists} different artists}}.}}",
			"n", n, "count", count, "mn", mins, "minutes", fig(mins), "an", arts, "artists", fig(arts))), true
	case songs > 0 && arts > 0:
		return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way, up to {sn, plural, one {{songs} different song} other {{songs} different songs}} and {an, plural, one {{artists} different artist} other {{artists} different artists}}.} other {You passed {count} milestones along the way, up to {sn, plural, one {{songs} different song} other {{songs} different songs}} and {an, plural, one {{artists} different artist} other {{artists} different artists}}.}}",
			"n", n, "count", count, "sn", songs, "songs", fig(songs), "an", arts, "artists", fig(arts))), true
	case mins > 0:
		return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way, at {mn, plural, one {{minutes} minute} other {{minutes} minutes}}.} other {You passed {count} milestones along the way, up to {mn, plural, one {{minutes} minute} other {{minutes} minutes}}.}}",
			"n", n, "count", count, "mn", mins, "minutes", fig(mins))), true
	case songs > 0:
		return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way, at {sn, plural, one {{songs} different song} other {{songs} different songs}}.} other {You passed {count} milestones along the way, up to {sn, plural, one {{songs} different song} other {{songs} different songs}}.}}",
			"n", n, "count", count, "sn", songs, "songs", fig(songs))), true
	case arts > 0:
		return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way, at {an, plural, one {{artists} different artist} other {{artists} different artists}}.} other {You passed {count} milestones along the way, up to {an, plural, one {{artists} different artist} other {{artists} different artists}}.}}",
			"n", n, "count", count, "an", arts, "artists", fig(arts))), true
	}
	return b.sentence(i18n.T("{n, plural, one {You passed {count} milestone along the way.} other {You passed {count} milestones along the way.}}",
		"n", n, "count", count)), true
}

// monthDays is the most days a month has: a run longer than it is longer
// than any month.
const monthDays = 31

// streakSentence is the longest run of days with listening, from two days:
// "From March 1 – 20 you played music every day, 20 days in a row."; past
// monthDays, that it is longer than any month; without the dates, the
// days alone.
func streakSentence(st *services.ReplayStreak, _ thread) (sentence, bool) {
	if st == nil || st.Days < 2 {
		return sentence{}, false
	}
	b := &says{}
	long := st.Days > monthDays
	if st.From > 0 && st.To >= st.From {
		rng := b.name(i18n.DayRange(time.UnixMilli(st.From), time.UnixMilli(st.To)))
		days := b.figure(num(st.Days), "calendar")
		if long {
			return b.sentence(i18n.T("{n, plural, one {From {range} you played music every day, {days} day in a row, longer than any month.} other {From {range} you played music every day, {days} days in a row, longer than any month.}}",
				"n", st.Days, "days", days, "range", rng)), true
		}
		return b.sentence(i18n.T("{n, plural, one {From {range} you played music every day, {days} day in a row.} other {From {range} you played music every day, {days} days in a row.}}",
			"n", st.Days, "days", days, "range", rng)), true
	}
	days := b.figure(num(st.Days), "calendar")
	if long {
		return b.sentence(i18n.T("{n, plural, one {Your longest run with music every day was {days} day, longer than any month.} other {Your longest run with music every day was {days} days, longer than any month.}}",
			"n", st.Days, "days", days)), true
	}
	return b.sentence(i18n.T("{n, plural, one {Your longest run with music every day was {days} day.} other {Your longest run with music every day was {days} days.}}",
		"n", st.Days, "days", days)), true
}

// copyThree is the year in three: the top artist, album and song as cards,
// and one sentence on how they relate, the first that holds of:
//
//   - the album and the song are both the top artist's (and the song is the
//     album's most played, when it is);
//   - only the song is, or only the album;
//   - the album is a compilation, which is by no one: each named as what
//     it led;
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
	var s sentence
	switch songBy, albumBy := song.Subtitle, album.Subtitle; {
	case th.SongByTop && th.AlbumByTop && th.AlbumSongIsTop:
		s = b.sentence(i18n.T("All three lead back to {artist}, and {song} is the song you played most from {album}.",
			"artist", b.nameOf(artist), "song", b.nameOf(song), "album", b.nameOf(album)))
	case th.SongByTop && th.AlbumByTop:
		s = b.sentence(i18n.T("All three lead back to {artist}.", "artist", b.nameOf(artist)))
	case th.SongByTop:
		s = b.sentence(i18n.T("{song} is by {artist} too, so two of the three are theirs.",
			"song", b.nameOf(song), "artist", b.nameOf(artist)))
	case th.AlbumByTop:
		s = b.sentence(i18n.T("{album} is by {artist} too, so two of the three are theirs.",
			"album", b.nameOf(album), "artist", b.nameOf(artist)))
	case compilation(album) && songBy != "":
		s = b.sentence(i18n.T("{artist} led your artists, {song} by {songBy} your songs, and the compilation {album} your albums.",
			"artist", b.nameOf(artist), "song", b.nameOf(song), "songBy", b.name(songBy), "album", b.nameOf(album)))
	case compilation(album):
		s = b.sentence(i18n.T("{artist} led your artists, {song} your songs, and the compilation {album} your albums.",
			"artist", b.nameOf(artist), "song", b.nameOf(song), "album", b.nameOf(album)))
	case songBy != "" && songBy == albumBy:
		s = b.sentence(i18n.T("Both {album} and {song} are by {by}, while {artist} came out on top of your artists.",
			"album", b.nameOf(album), "song", b.nameOf(song), "by", b.name(songBy), "artist", b.nameOf(artist)))
	case songBy != "" && albumBy != "" && songBy != artist.Name && albumBy != artist.Name:
		s = b.sentence(i18n.T("Three artists share your year: {artist}, {albumBy} with {album}, and {songBy} with {song}.",
			"artist", b.nameOf(artist), "albumBy", b.name(albumBy), "album", b.nameOf(album), "songBy", b.name(songBy), "song", b.nameOf(song)))
	default:
		s = b.sentence(i18n.T("{artist}, {album}, and {song} led your {year}.",
			"artist", b.nameOf(artist), "album", b.nameOf(album), "song", b.nameOf(song), "year", yearText(th.Year)))
	}
	p.Lead = para(s)
	return p, true
}
