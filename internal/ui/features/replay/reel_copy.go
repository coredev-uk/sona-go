package replay

import (
	"hash/fnv"
	"slices"
	"strconv"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// The reel's words (reelPages): one function a page, each told from the
// reel, the summary and the thread the pages share.
//
// Voice. Talk to the listener in the second person, the way a person who
// read their year would tell them about it: lead with what is notable in
// their data (a second year running, a takeover, a run of months, a tie
// back to the top artist), not with the label of the stat. Concise, not
// thin: a page's Lead is one short sentence of one idea (about twelve
// words at most); the Body at most bodyMax short supporting sentences
// (yearBodyMax on the year page), each one idea, chosen in an order of
// preference so the most notable facts for this listener are said and the
// rest are left out. No connective padding ("as well", "in all", "along
// the way"), no clause that restates the lead, and no quantity said twice
// in two units. Pages with a list or cards (months, milestones, the guess,
// the year in three) are the lead alone unless one sentence earns its
// place. Verbs say what they did (played, spent, led, took over); "your
// most played" is said plainly where it is the fact. Past tense for the
// year, present only for what still holds. Every clause is a fact Apple
// sent or exact arithmetic on one, Apple's names as sent; a missing fact
// drops its clause by choosing another whole message, and a page with
// nothing true to say is left out. Banned: exclamation marks, em dashes,
// emoji, superlatives the data does not prove, guesses at feelings or
// reasons ("couldn't stop", "favourite", "obsessed"), slogans ("journey",
// "vibe", "on fire", "soundtrack of your life"), negation runs, quips at a
// paragraph's end. At most one glyph a sentence, on the figure the eye
// should find. For example:
//
//	The Lantern Choir came out on top again.
//	You spent more than 68 hours with them.

// bodyMax and yearBodyMax are how many supporting sentences a page's Body
// holds at most.
const (
	bodyMax     = 2
	yearBodyMax = 3
)

// clause is one candidate sentence for a page's Body: false when its fact
// is missing.
type clause func() (sentence, bool)

// upTo is the first n of the clauses that have their facts, in order.
func upTo(n int, cs ...clause) []sentence {
	var out []sentence
	for _, c := range cs {
		if len(out) == n {
			break
		}
		if s, ok := c(); ok {
			out = append(out, s)
		}
	}
	return out
}

// guessState is what the visitor did on the guess page, as the song page
// answers it.
type guessState uint8

const (
	guessNone  guessState = iota // no guess page (fewer than three songs)
	guessSkip                    // the page was there; no pick
	guessRight                   // they picked the top song
	guessWrong                   // they picked another (thread.Picked)
)

// thread is what the pages share so the reel tells one story: the year, its
// number ones and how they relate, last year's number ones, and the guess.
type thread struct {
	Year  int // the reel's year
	Prior int // the year before it (Year-1)
	// Artist, Song and Album are the year's number ones (nil when Apple
	// named none, or without a name).
	Artist *services.ReplayReelArtist
	Song   *services.ReplayReelSong
	Album  *services.ReplayReelAlbum
	// SongByTop and AlbumByTop: the top song or album is by the top artist.
	// AlbumSongIsTop: the top album's most played song is the year's top
	// song.
	SongByTop, AlbumByTop, AlbumSongIsTop bool
	// LastArtist, LastSong and LastAlbum are the year before's number ones
	// (Reel.Comparison; nil when it has none, or no name). Again: the top
	// artist is LastArtist.
	LastArtist, LastSong, LastAlbum *services.Item
	Again                           bool
	// Guess is the guess page's outcome; Picked the song they chose when it
	// was not the top song.
	Guess  guessState
	Picked *services.Item
}

// newThread reads the shared facts once.
func newThread(in reelInput) thread {
	rl := in.Reel
	th := thread{Year: rl.Period.Year}
	if th.Year > 0 {
		th.Prior = th.Year - 1
	}
	if a := rl.Artist; a != nil && a.Entry.Item.Name != "" {
		th.Artist = a
	}
	if s := rl.Song; s != nil && s.Entry.Item.Name != "" {
		th.Song = s
	}
	if a := rl.Album; a != nil && a.Entry.Item.Name != "" {
		th.Album = a
	}
	if th.Artist != nil {
		top := th.Artist.Entry.Item
		th.SongByTop = th.Song != nil && byArtist(th.Song.Entry.Item, top)
		th.AlbumByTop = th.Album != nil && byArtist(th.Album.Entry.Item, top)
	}
	if th.Album != nil && th.Song != nil && th.Album.TopSong != nil {
		th.AlbumSongIsTop = sameItem(*th.Album.TopSong, th.Song.Entry.Item)
	}
	if c := rl.Comparison; c != nil && th.Prior > 0 && c.PriorYear == th.Prior {
		for i := range c.Pairs {
			p := &c.Pairs[i]
			if p.Prior.Item.Name == "" {
				continue
			}
			switch p.Kind {
			case services.ReplayArtists:
				th.LastArtist = &p.Prior.Item
			case services.ReplaySongs:
				th.LastSong = &p.Prior.Item
			case services.ReplayAlbums:
				th.LastAlbum = &p.Prior.Item
			}
		}
	}
	th.Again = th.Artist != nil && th.LastArtist != nil && sameItem(*th.LastArtist, th.Artist.Entry.Item)
	if choices := guessChoices(in); len(choices) > 0 && th.Song != nil {
		th.Guess = guessSkip
		switch in.Guess {
		case "":
		case th.Song.Entry.Item.ID:
			th.Guess = guessRight
		default:
			th.Guess = guessWrong
			for i := range choices {
				if choices[i].ID == in.Guess {
					th.Picked = &choices[i]
				}
			}
		}
	}
	return th
}

// reelPages is the deck: every page whose facts Apple gave, in pageKind
// order, each with its sentences in the variant its data selects. The
// welcome comes first when any other page does; a reel with nothing to tell
// (or without its year) has no pages and does not open.
func reelPages(in reelInput) []reelPage {
	th := newThread(in)
	if th.Year <= 0 {
		return nil
	}
	var out []reelPage
	for _, page := range []func(reelInput, thread) (reelPage, bool){
		copyYear, copyArtist, copyMonths, copyGuess, copySong, copyAlbum, copyMilestones, copyThree,
	} {
		if p, ok := page(in, th); ok {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	if w, ok := copyWelcome(in, th); ok {
		out = slices.Insert(out, 0, w)
	}
	assignSongs(out, in, th)
	return out
}

// assignSongs sets each page's preview (reelPage.Song) from the summary's
// song chart, so the song is about the page and the deck has variety.
//
// Locked pages keep their song, whoever its artist: the top artist's page
// plays their most played song; the song page the top song; the album page
// its most played song (when that is the top song, the song page's preview
// carries on: the only time one plays under two pages), else a chart song
// from the album. Every other page plays an artist the deck has not heard:
// not one an earlier page played, and not one a locked page still to come
// plays.
//
//   - Welcome and the year: one preview across both, by an artist with no
//     page of their own (not the top artist, nor the top song's or album's).
//   - Month by month: one of the months' leaders, the artist the lead names
//     first, then the latest months' leaders; else any unheard artist.
//   - The guess: silent.
//   - Milestones and the year in three: any unheard artist.
//
// The open pages take the highest such song on the chart; with no unheard
// artist left, the highest song not played yet; with none, they are
// silent. No song plays on two pages but the album's carry-over, and no
// page before the guess plays the top song or one of its three choices,
// which would give the answer away. Artists are told apart by their
// catalogue IDs where the chart gives them, else by name (artistKeys).
func assignSongs(pages []reelPage, in reelInput, th thread) {
	var chart []services.Item
	if in.Summary != nil {
		if ch := chartOf(*in.Summary, services.ReplaySongs); ch != nil {
			for _, e := range ch.Entries {
				chart = append(chart, e.Item)
			}
		}
	}
	guessAt := slices.IndexFunc(pages, func(p reelPage) bool { return p.Kind == pageGuess })
	hidden := map[string]bool{}
	if guessAt >= 0 {
		hidden[catalogID(th.Song.Entry.Item)] = true
		for _, it := range guessChoices(in) {
			hidden[catalogID(it)] = true
		}
	}
	// allowed says page i may play song id as far as the guess goes.
	allowed := func(i int, id string) bool { return id != "" && (i >= guessAt || !hidden[id]) }

	// The locked pages' songs, and the artists each holds: the song and the
	// album first, so the artist's page takes another of theirs when the
	// album's song is theirs too.
	locked := map[int]services.Item{}
	holds := map[int][]string{}
	lockedIDs := map[string]bool{}
	lock := func(i int, it *services.Item) {
		if it != nil {
			locked[i] = *it
			holds[i] = append(holds[i], artistKeys(*it)...)
			lockedIDs[catalogID(*it)] = true
		}
	}
	// first is the highest chart song page i may play that matches ok and
	// no other locked page plays.
	first := func(i int, ok func(services.Item) bool) *services.Item {
		for j := range chart {
			if id := catalogID(chart[j]); allowed(i, id) && !lockedIDs[id] && ok(chart[j]) {
				return &chart[j]
			}
		}
		return nil
	}
	for i, p := range pages {
		switch p.Kind {
		case pageSong:
			lock(i, &th.Song.Entry.Item)
		case pageAlbum:
			holds[i] = artistKeys(th.Album.Entry.Item)
			it := th.Album.TopSong
			if it == nil {
				it = first(i, func(s services.Item) bool { return onAlbum(s, th.Album.Entry.Item) })
			}
			lock(i, it)
		}
	}
	if i := slices.IndexFunc(pages, func(p reelPage) bool { return p.Kind == pageArtist }); i >= 0 {
		top := th.Artist.Entry.Item
		holds[i] = artistKeys(top)
		lock(i, first(i, func(s services.Item) bool { return byArtist(s, top) }))
	}

	heard := map[string]bool{}
	played := map[string]bool{}
	// unheard says the song's artist is neither heard nor held by a locked
	// page after i (nor in also).
	unheard := func(i int, it services.Item, also []string) bool {
		for _, k := range artistKeys(it) {
			if heard[k] || slices.Contains(also, k) {
				return false
			}
			for j, ks := range holds {
				if j > i && slices.Contains(ks, k) {
					return false
				}
			}
		}
		return true
	}
	// open is the highest chart song page i may take that matches ok: not
	// played, not a locked page's, by an unheard artist.
	open := func(i int, also []string, ok func(services.Item) bool) (services.Item, bool) {
		for _, it := range chart {
			if id := catalogID(it); allowed(i, id) && !played[id] && !lockedIDs[id] && unheard(i, it, also) && ok(it) {
				return it, true
			}
		}
		return services.Item{}, false
	}
	// fallback is the highest chart song page i may take not played yet.
	fallback := func(i int) (services.Item, bool) {
		for _, it := range chart {
			if id := catalogID(it); allowed(i, id) && !played[id] && !lockedIDs[id] {
				return it, true
			}
		}
		return services.Item{}, false
	}
	anySong := func(services.Item) bool { return true }
	var opening *services.Item
	for i := range pages {
		p := &pages[i]
		var it services.Item
		ok := false
		switch p.Kind {
		case pageArtist, pageSong, pageAlbum:
			it, ok = locked[i]
		case pageWelcome, pageYear:
			if opening == nil {
				var own []string
				if th.Artist != nil {
					own = append(own, artistKeys(th.Artist.Entry.Item)...)
				}
				if th.Song != nil {
					own = append(own, artistKeys(th.Song.Entry.Item)...)
				}
				if th.Album != nil {
					own = append(own, artistKeys(th.Album.Entry.Item)...)
				}
				it, ok = open(i, own, anySong)
				if !ok {
					it, _ = fallback(i)
				}
				opening = &it
			}
			it, ok = *opening, catalogID(*opening) != ""
		case pageMonths:
			for _, leader := range monthLeaders(*p) {
				if it, ok = open(i, nil, func(s services.Item) bool { return byArtist(s, leader) }); ok {
					break
				}
			}
			if !ok {
				it, ok = open(i, nil, anySong)
			}
			if !ok {
				it, ok = fallback(i)
			}
		case pageMilestones, pageThree:
			if it, ok = open(i, nil, anySong); !ok {
				it, ok = fallback(i)
			}
		}
		if !ok {
			continue
		}
		p.Song = catalogID(it)
		played[p.Song] = true
		for _, k := range artistKeys(it) {
			heard[k] = true
		}
	}
}

// monthLeaders are the months page's leaders in the order their songs are
// tried: the artist the lead names, then the latest months' leaders.
func monthLeaders(p reelPage) []services.Item {
	var out []services.Item
	add := func(a *services.Item) {
		if a != nil && !slices.ContainsFunc(out, func(b services.Item) bool { return sameItem(*a, b) }) {
			out = append(out, *a)
		}
	}
	add(p.Item)
	for j := len(p.Months) - 1; j >= 0; j-- {
		add(p.Months[j].Artist)
	}
	return out
}

// artistKeys are what tell an item's artist apart: the catalogue IDs where
// Apple gives them, else (and also) the name. A compilation has none.
func artistKeys(it services.Item) []string {
	var out []string
	add := func(prefix, v string) {
		if v != "" {
			out = append(out, prefix+v)
		}
	}
	ids := func(as []services.Artist) {
		for _, a := range as {
			add("id:", a.ID)
			add("id:", a.CatalogID)
		}
	}
	switch {
	case it.Kind == services.ItemArtist:
		add("id:", it.ID)
		if it.Artist != nil {
			add("id:", it.Artist.CatalogID)
		}
		add("name:", it.Name)
		return out
	case compilation(it):
		return nil
	case it.Song != nil:
		add("id:", it.Song.ArtistID)
		ids(it.Song.Artists)
	case it.Album != nil:
		add("id:", it.Album.ArtistID)
		ids(it.Album.Artists)
	}
	add("name:", it.Subtitle)
	return out
}

// onAlbum says the chart song it is from album: by the album's ID, else
// by its name.
func onAlbum(it, album services.Item) bool {
	if it.Song == nil {
		return false
	}
	if id := it.Song.AlbumID; id != "" {
		return id == album.ID || album.Album != nil && (id == album.Album.ID || id == album.Album.CatalogID)
	}
	return it.Song.Album != "" && it.Song.Album == album.Name
}

// catalogID is the ID a song's preview plays by: its catalogue ID, else its
// ID.
func catalogID(it services.Item) string {
	if it.Song != nil && it.Song.CatalogID != "" {
		return it.Song.CatalogID
	}
	return it.ID
}

// The welcome's collage holds the year's top covers, collageMax at most.
const collageMax = 12

// copyWelcome is the first page: "Your Replay 2026" over the year's top
// album covers (the summary's album chart; without it the albums the reel
// names).
func copyWelcome(in reelInput, th thread) (reelPage, bool) {
	var covers []services.Item
	if in.Summary != nil {
		if ch := chartOf(*in.Summary, services.ReplayAlbums); ch != nil {
			for _, e := range ch.Entries {
				covers = append(covers, e.Item)
			}
		}
	}
	if th.Album != nil {
		covers = append(covers, th.Album.Entry.Item)
	}
	for _, m := range in.Reel.Months {
		if m.Album != nil {
			covers = append(covers, *m.Album)
		}
	}
	var collage []reelPic
	for _, it := range covers {
		p := reelPic{Src: artOf(it, true)}
		if p.Src != "" && !slices.Contains(collage, p) && len(collage) < collageMax {
			collage = append(collage, p)
		}
	}
	b := &says{}
	lead := b.sentence(i18n.T("Your Replay {year}", "year", b.figure(yearText(th.Year), "")))
	return reelPage{Kind: pageWelcome, Lead: para(lead), Collage: collage}, true
}

// copyYear is the year: the minutes, counting up; then the first
// yearBodyMax of: against last year, the days they make (else Apple's
// minutes a day), the genres, Apple's moods, who led, and the Replay
// playlist.
func copyYear(in reelInput, th thread) (reelPage, bool) {
	rl := in.Reel
	cs := []clause{
		func() (sentence, bool) { return yearVersus(in, th) },
		func() (sentence, bool) { return yearDays(in) },
		func() (sentence, bool) { return yearGenres(in) },
		func() (sentence, bool) { return yearMoods(in) },
		func() (sentence, bool) { return yearLed(th) },
		func() (sentence, bool) { return yearPlaylist(in) },
	}
	p := reelPage{Kind: pageYear}
	if rl.Minutes > 0 {
		at := func(v int) []sentence { return []sentence{yearMinutes(v, th)} }
		p.Lead = paragraph{Sentences: at(rl.Minutes), Count: &recount{To: rl.Minutes, At: at}}
		p.Body = para(upTo(yearBodyMax, cs...)...)
		return p, true
	}
	sents := upTo(yearBodyMax+1, cs...)
	if len(sents) == 0 {
		return reelPage{}, false
	}
	p.Lead, p.Body = para(sents[0]), para(sents[1:]...)
	return p, true
}

// yearMinutes is the year's lead with v minutes (the count's step).
func yearMinutes(v int, th thread) sentence {
	b := &says{}
	return b.sentence(i18n.T("{n, plural, one {You listened to {minutes} minute of music in {year}.} other {You listened to {minutes} minutes of music in {year}.}}",
		"n", v, "minutes", b.figure(num(v), "clock"), "year", yearText(th.Year)))
}

// yearVersus is the year's minutes against last year's, when it had a
// Replay: "about the same" within 1% of them.
func yearVersus(in reelInput, th thread) (sentence, bool) {
	rl := in.Reel
	if rl.Minutes <= 0 || rl.PriorMinutes <= 0 || th.Prior <= 0 {
		return sentence{}, false
	}
	b := &says{}
	prior := yearText(th.Prior)
	diff := rl.Minutes - rl.PriorMinutes
	switch {
	case abs(diff)*100 < rl.PriorMinutes:
		return b.sentence(i18n.T("That's about the same as in {prior}.", "prior", prior)), true
	case diff > 0:
		return b.sentence(i18n.T("That's {diff} more than in {prior}.", "d", diff, "diff", b.figure(num(diff), ""), "prior", prior)), true
	}
	return b.sentence(i18n.T("That's {diff} fewer than in {prior}.", "d", -diff, "diff", b.figure(num(-diff), ""), "prior", prior)), true
}

// yearDays is the minutes as whole days of music, from two days (rounded
// down: "more than" unless exact); under two days, Apple's minutes on an
// average day instead.
func yearDays(in reelInput) (sentence, bool) {
	rl := in.Reel
	b := &says{}
	days := daysIn(rl.Minutes)
	switch {
	case days >= 2 && rl.Minutes%(24*60) == 0:
		return b.sentence(i18n.T("{d, plural, one {It adds up to {days} day.} other {It adds up to {days} days.}}",
			"d", days, "days", b.figure(num(days), ""))), true
	case days >= 2:
		return b.sentence(i18n.T("{d, plural, one {It adds up to more than {days} day.} other {It adds up to more than {days} days.}}",
			"d", days, "days", b.figure(num(days), ""))), true
	case rl.DailyMinutes > 0:
		return b.sentence(i18n.T("{m, plural, one {You averaged {daily} minute a day.} other {You averaged {daily} minutes a day.}}",
			"m", rl.DailyMinutes, "daily", b.figure(num(rl.DailyMinutes), ""))), true
	}
	return sentence{}, false
}

// yearGenres are the year's top three genres in rank order (the reel's,
// else the summary's chart).
func yearGenres(in reelInput) (sentence, bool) {
	entries := in.Reel.Genres
	if len(entries) == 0 && in.Summary != nil {
		if ch := chartOf(*in.Summary, services.ReplayGenres); ch != nil {
			entries = ch.Entries
		}
	}
	b := &says{}
	var genres []string
	for _, g := range entries {
		if g.Genre != "" && len(genres) < 3 {
			genres = append(genres, b.name(g.Genre))
		}
	}
	switch len(genres) {
	case 0:
		return sentence{}, false
	case 1:
		return b.sentence(i18n.T("{genre} was your most played genre.", "genre", genres[0])), true
	}
	return b.sentence(i18n.T("{genre} came first, then {rest}.", "genre", genres[0], "rest", i18n.List(genres[1:]))), true
}

// yearMoods are Apple's two most frequent mood words for the year, quoted
// as Apple's and as it sends them.
func yearMoods(in reelInput) (sentence, bool) {
	b := &says{}
	var moods []string
	for _, m := range in.Reel.Moods {
		if m != "" && len(moods) < 2 {
			moods = append(moods, b.name(m))
		}
	}
	switch len(moods) {
	case 1:
		return b.sentence(i18n.T("Apple Music tagged your listening “{mood}”.", "mood", moods[0])), true
	case 2:
		return b.sentence(i18n.T("Apple Music tagged your listening “{first}” and “{second}”.", "first", moods[0], "second", moods[1])), true
	}
	return sentence{}, false
}

// yearLed is who led the year, and that they lead all time too when Apple
// says so.
func yearLed(th thread) (sentence, bool) {
	if th.Artist == nil {
		return sentence{}, false
	}
	b := &says{}
	name := b.nameOf(th.Artist.Entry.Item)
	if th.Artist.AllTime {
		return b.sentence(i18n.T("{artist} led the way, and leads all time too.", "artist", name)), true
	}
	return b.sentence(i18n.T("{artist} led the way.", "artist", name)), true
}

// yearPlaylist is where the year's top songs are: the Replay playlist,
// with its cover.
func yearPlaylist(in reelInput) (sentence, bool) {
	pl := in.Reel.Playlist
	if pl == nil && in.Summary != nil {
		pl = in.Summary.Playlist
	}
	if pl == nil || pl.Name == "" {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("{playlist} has your top songs.", "playlist", b.nameOf(*pl))), true
}

// copyArtist is the top artist: who came out on top, against last year's
// number one; then the first bodyMax of: the time with them, what Apple
// says of the listener and them, how many artists they played, and their
// song the listener played most.
func copyArtist(in reelInput, th thread) (reelPage, bool) {
	if th.Artist == nil {
		return reelPage{}, false
	}
	it := &th.Artist.Entry.Item
	return reelPage{
		Kind: pageArtist, Lead: para(artistLead(th)),
		Body: para(upTo(bodyMax,
			func() (sentence, bool) { return artistTime(th) },
			func() (sentence, bool) { return artistNote(th) },
			func() (sentence, bool) { return artistCount(in, th) },
			func() (sentence, bool) { return artistSong(in, th) },
		)...),
		Picture: pictureOf(*it), Accent: it.Color, Item: it, Wash: washItem(it),
	}, true
}

// artistLead is who came out on top: again, when they were last year's
// number one; taking the spot from last year's, when another.
func artistLead(th thread) sentence {
	b := &says{}
	name := b.nameOf(th.Artist.Entry.Item)
	switch {
	case th.Again:
		return b.sentence(i18n.T("{artist} came out on top again.", "artist", name))
	case th.LastArtist != nil:
		return b.sentence(i18n.T("{artist} took the top spot from {last}.", "artist", name, "last", b.nameOf(*th.LastArtist)))
	}
	return b.sentence(i18n.T("{artist} was the artist you played most.", "artist", name))
}

// artistTime is the time with the top artist: whole hours from three
// (rounded down: "more than" unless exact), else the minutes.
func artistTime(th thread) (sentence, bool) {
	m := th.Artist.Entry.Minutes
	if m <= 0 {
		return sentence{}, false
	}
	b := &says{}
	h, exact := hoursIn(m)
	switch {
	case h >= 3 && exact:
		return b.sentence(i18n.T("{h, plural, one {You spent {hours} hour with them.} other {You spent {hours} hours with them.}}",
			"h", h, "hours", b.accentFig(num(h), "clock"))), true
	case h >= 3:
		return b.sentence(i18n.T("{h, plural, one {You spent more than {hours} hour with them.} other {You spent more than {hours} hours with them.}}",
			"h", h, "hours", b.accentFig(num(h), "clock"))), true
	}
	return b.sentence(i18n.T("{n, plural, one {You spent {minutes} minute with them.} other {You spent {minutes} minutes with them.}}",
		"n", m, "minutes", b.accentFig(num(m), "clock"))), true
}

// artistNote is the one thing Apple says of the listener and the top
// artist, the first it has of: the listener tier (with the years when
// more than one), loyalty, a return, discovery, else since when. When the
// lead says "again", a loyalty dated last year would say it twice and a
// return contradicts it; since when is then told only from before last
// year.
func artistNote(th thread) (sentence, bool) {
	a := th.Artist
	b := &says{}
	if a.ListenerTop > 0 {
		top := b.figure(num(a.ListenerTop), "")
		if len(a.ListenerYears) > 1 {
			years := make([]string, len(a.ListenerYears))
			for i, y := range a.ListenerYears {
				years[i] = yearText(y)
			}
			return b.sentence(i18n.T("{n, plural, one {You were among their top {top} listener in {years}.} other {You were among their top {top} listeners in {years}.}}",
				"n", a.ListenerTop, "top", top, "years", i18n.List(years))), true
		}
		return b.sentence(i18n.T("{n, plural, one {You were among their top {top} listener.} other {You were among their top {top} listeners.}}",
			"n", a.ListenerTop, "top", top)), true
	}
	since := yearText(a.HighlightYear)
	switch {
	case a.Highlight == services.ReplayHighlightLoyalty && a.HighlightYear > 0 && (!th.Again || a.HighlightYear < th.Prior):
		return b.sentence(i18n.T("They've been a top artist of yours since {year}.", "year", since)), true
	case a.Highlight == services.ReplayHighlightThrowback && a.HighlightYear > 0 && !th.Again:
		return b.sentence(i18n.T("They were last among your top artists in {year}.", "year", since)), true
	case a.Highlight == services.ReplayHighlightThrowback && a.HighlightYear == 0 && !th.Again:
		return b.sentence(i18n.T("They're back among your top artists.")), true
	case !th.Again && (a.Highlight == services.ReplayHighlightDiscovery || a.FirstYear == th.Year):
		return b.sentence(i18n.T("You only started playing them this year.")), true
	case a.FirstYear > 0 && a.FirstYear < th.Year && (!th.Again || a.FirstYear < th.Prior):
		return b.sentence(i18n.T("You've played them since {year}.", "year", yearText(a.FirstYear))), true
	}
	return sentence{}, false
}

// artistCount is how many artists the listener played, the next three
// artists' pictures before the count; from two.
func artistCount(in reelInput, th thread) (sentence, bool) {
	n := in.Reel.Artists
	if n == 0 && in.Summary != nil {
		n = in.Summary.Artists
	}
	if n < 2 {
		return sentence{}, false
	}
	top := th.Artist.Entry.Item
	var next []reelPic
	if in.Summary != nil {
		if ch := chartOf(*in.Summary, services.ReplayArtists); ch != nil {
			for _, e := range ch.Entries {
				if p := picOf(e.Item); p.Src != "" && !sameItem(e.Item, top) && len(next) < 3 {
					next = append(next, p)
				}
			}
		}
	}
	b := &says{}
	count := b.token(token{Text: num(n), Emph: emInk, Figure: true, Pics: next})
	return b.sentence(i18n.T("{n, plural, one {They came first of the {count} artist you played.} other {They came first of the {count} artists you played.}}",
		"n", n, "count", count)), true
}

// artistSong is the top artist's song the listener played most: the
// highest of theirs on the summary's song chart. Left for the song page
// when it is the year's top song, and unsaid when it is one of the guess
// page's choices, which would give the answer away.
func artistSong(in reelInput, th thread) (sentence, bool) {
	s := theirSong(in, th.Artist.Entry.Item)
	if s == nil || th.Song != nil && sameItem(*s, th.Song.Entry.Item) {
		return sentence{}, false
	}
	if th.Guess != guessNone && slices.ContainsFunc(guessChoices(in), func(it services.Item) bool { return sameItem(it, *s) }) {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("Of theirs, you played {song} most.", "song", b.nameOf(*s))), true
}

// theirSong is artist's highest song on the summary's song chart (nil for
// none).
func theirSong(in reelInput, artist services.Item) *services.Item {
	if in.Summary == nil {
		return nil
	}
	ch := chartOf(*in.Summary, services.ReplaySongs)
	if ch == nil {
		return nil
	}
	for i := range ch.Entries {
		if it := &ch.Entries[i].Item; it.Name != "" && byArtist(*it, artist) {
			return it
		}
	}
	return nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// guessChoices are the guess page's three songs: the summary's song chart's
// top three, in an order shuffled from their IDs (an FNV hash of each),
// never their ranks; nil when the chart has fewer than three.
func guessChoices(in reelInput) []services.Item {
	if in.Summary == nil {
		return nil
	}
	ch := chartOf(*in.Summary, services.ReplaySongs)
	if ch == nil || len(ch.Entries) < 3 {
		return nil
	}
	out := make([]services.Item, 3)
	for i := range out {
		out[i] = ch.Entries[i].Item
	}
	hash := func(id string) uint64 {
		h := fnv.New64a()
		_, _ = h.Write([]byte(id))
		return h.Sum64()
	}
	slices.SortStableFunc(out, func(a, b services.Item) int {
		ha, hb := hash(a.ID), hash(b.ID)
		switch {
		case ha < hb:
			return -1
		case ha > hb:
			return 1
		}
		return 0
	})
	return out
}

// para is sentences as one paragraph.
func para(s ...sentence) paragraph { return paragraph{Sentences: s} }

// num is a count in the shown language: "52,340".
func num(n int) string { return i18n.FormatNumber(float64(n)) }

// yearText is a year as a year is written: "2026", never grouped.
func yearText(y int) string { return strconv.Itoa(y) }

// monthText is a month's full name (1–12): "July".
func monthText(m int) string { return i18n.MonthName(time.Month(m)) }

// hoursIn is minutes as whole hours, rounded down, and whether that is
// exact.
func hoursIn(minutes int) (hours int, exact bool) { return minutes / 60, minutes%60 == 0 }

// daysIn is minutes as whole days, rounded down.
func daysIn(minutes int) int { return minutes / (24 * 60) }

// picOf is an item's small picture, round for an artist.
func picOf(it services.Item) reelPic {
	return reelPic{Src: artOf(it, false), Round: it.Kind == services.ItemArtist}
}

// pictureOf is an item's large picture with its motion artwork.
func pictureOf(it services.Item) *pagePicture {
	src := artOf(it, true)
	if src == "" {
		return nil
	}
	return &pagePicture{Pic: reelPic{Src: src, Round: it.Kind == services.ItemArtist}, Motion: motionOf(it)}
}

// motionOf is an item's looping motion artwork ("" for none).
func motionOf(it services.Item) string {
	switch {
	case it.Album != nil:
		return it.Album.Motion
	case it.Artist != nil:
		return it.Artist.Motion
	case it.Playlist != nil:
		return it.Playlist.Motion
	}
	return ""
}

// washItem is the item to wash a page in: it when it has art, else nil
// (the Replay playlist's).
func washItem(it *services.Item) *services.Item {
	if it == nil || artOf(*it, true) == "" {
		return nil
	}
	return it
}

// nameOf is an item's name in ink after its small picture (none when it has
// no art).
func (b *says) nameOf(it services.Item) string {
	if p := picOf(it); p.Src != "" {
		return b.name(it.Name, p)
	}
	return b.name(it.Name)
}

// accentFig is the page's own figure in its cover's accent, after glyph.
func (b *says) accentFig(text, glyph string) string {
	return b.token(token{Text: text, Emph: emAccent, Figure: true, Glyph: glyph})
}

// sameItem says a and b are the same song, album or artist: the same ID,
// or, where the IDs differ (library and catalogue), the same name and
// artist line.
func sameItem(a, b services.Item) bool {
	if a.ID != "" && a.ID == b.ID {
		return true
	}
	return a.Name != "" && a.Name == b.Name && a.Subtitle == b.Subtitle
}

// compilation says it is an album Apple marks a compilation: it is by no
// one artist, whatever its artist line says ("Various Artists").
func compilation(it services.Item) bool { return it.Album != nil && it.Album.Compilation }

// byArtist says song or album it is credited to artist: by the artist's ID
// among its credits, else by the artist line being the artist's name. A
// compilation is by no one.
func byArtist(it, artist services.Item) bool {
	if compilation(it) {
		return false
	}
	ids := []string{artist.ID}
	if artist.Artist != nil {
		ids = append(ids, artist.Artist.ID, artist.Artist.CatalogID)
	}
	has := func(id string) bool { return id != "" && slices.Contains(ids, id) }
	switch {
	case it.Song != nil:
		if has(it.Song.ArtistID) || slices.ContainsFunc(it.Song.Artists, func(a services.Artist) bool { return has(a.ID) || has(a.CatalogID) }) {
			return true
		}
	case it.Album != nil:
		if has(it.Album.ArtistID) || slices.ContainsFunc(it.Album.Artists, func(a services.Artist) bool { return has(a.ID) || has(a.CatalogID) }) {
			return true
		}
	}
	return artist.Name != "" && it.Subtitle == artist.Name
}
