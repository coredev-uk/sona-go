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
// back to the top artist), not with the label of the stat. Verbs say what
// they did (played, kept on, came back to, started, took over); "was your
// top X of 2026" is a fallback, not a pattern. Past tense for the year,
// present only for what still holds. A page's Lead is one statement; the
// Body at most bodyMax sentences that tie it to the rest of the story
// (last year, the top artist, an earlier page). Vary the rhythm: not every
// sentence starts with "You" or "It", and a short one is welcome. Every
// clause is a fact Apple sent or exact arithmetic on one, Apple's names as
// sent; a missing fact drops its clause by choosing another whole message,
// and a page with nothing true to say is left out. Banned: exclamation
// marks, em dashes, emoji, superlatives the data does not prove, guesses
// at feelings or reasons ("couldn't stop", "favourite", "obsessed"),
// slogans ("journey", "vibe", "on fire", "soundtrack of your life"),
// "X. Y." fragment pairs, negation runs, quips at a paragraph's end. At
// most one glyph a sentence, on the figure the eye should find. For
// example:
//
//	The Lantern Choir came out on top again, this time of the 402 artists you played.
//	You first played it this year on March 4, and played it most in July.

// bodyMax is how many sentences a page's Body holds at most: the rest of
// what is true is left for the pages it fits better.
const bodyMax = 3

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
	// (Reel.Comparison; nil when it has none, or no name).
	LastArtist, LastSong, LastAlbum *services.Item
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
	if choices := guessChoices(in); len(choices) > 0 && th.Song != nil {
		th.Guess = guessSkip
		switch {
		case in.Guess == "":
		case in.Guess == th.Song.Entry.Item.ID:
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

// assignSongs sets each page's preview (reelPage.Song) so no song is heard
// on two pages, except that the welcome and the year share one preview
// across both. The top song is kept for its own page and the top album's
// song for the album's (the chart's next song when that is the top song);
// the artist gets the listener's most played song by them; the guess is
// silent, and no page before it plays one of its three choices, which
// would give the answer away; the other pages take the chart's next songs.
func assignSongs(pages []reelPage, in reelInput, th thread) {
	var pool []services.Item
	if in.Summary != nil {
		if ch := chartOf(*in.Summary, services.ReplaySongs); ch != nil {
			for _, e := range ch.Entries {
				pool = append(pool, e.Item)
			}
		}
	}
	if th.Song != nil {
		pool = append(pool, th.Song.Entry.Item)
	}
	if th.Album != nil && th.Album.TopSong != nil {
		pool = append(pool, *th.Album.TopSong)
	}
	for _, m := range in.Reel.Months {
		if m.Song != nil {
			pool = append(pool, *m.Song)
		}
	}
	used := map[string]bool{}
	hidden := map[string]bool{}
	guessAt := slices.IndexFunc(pages, func(p reelPage) bool { return p.Kind == pageGuess })
	if guessAt >= 0 {
		for _, it := range guessChoices(in) {
			hidden[catalogID(it)] = true
		}
	}
	take := func(id string) string {
		if id == "" || used[id] {
			return ""
		}
		used[id] = true
		return id
	}
	next := func(at int) string {
		for _, it := range pool {
			if id := catalogID(it); id != "" && !used[id] && (at > guessAt || !hidden[id]) {
				return take(id)
			}
		}
		return ""
	}
	at := func(k pageKind) int { return slices.IndexFunc(pages, func(p reelPage) bool { return p.Kind == k }) }
	if i := at(pageSong); i >= 0 {
		pages[i].Song = take(catalogID(th.Song.Entry.Item))
	}
	if i := at(pageAlbum); i >= 0 {
		if th.Album.TopSong != nil {
			pages[i].Song = take(catalogID(*th.Album.TopSong))
		}
		if pages[i].Song == "" {
			pages[i].Song = next(i)
		}
	}
	if i := at(pageArtist); i >= 0 {
		if s := theirSong(in, th.Artist.Entry.Item); s != nil && (i > guessAt || !hidden[catalogID(*s)]) {
			pages[i].Song = take(catalogID(*s))
		}
	}
	shared := ""
	for i := range pages {
		switch pages[i].Kind {
		case pageWelcome, pageYear:
			if shared == "" {
				shared = next(i)
			}
			pages[i].Song = shared
		case pageMonths, pageMilestones, pageThree:
			pages[i].Song = next(i)
		}
	}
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

// copyYear is the year: the minutes, counting up, against last year; then
// the first bodyMax of: what that is in days and a day, who led, the
// genres with Apple's moods, and the Replay playlist.
func copyYear(in reelInput, th thread) (reelPage, bool) {
	rl := in.Reel
	var sents []sentence
	for _, s := range []func(reelInput, thread) (sentence, bool){yearDays, yearLed, yearSound, yearPlaylist} {
		if t, ok := s(in, th); ok {
			sents = append(sents, t)
		}
	}
	p := reelPage{Kind: pageYear}
	switch {
	case rl.Minutes > 0:
		at := func(v int) []sentence { return []sentence{yearMinutes(v, in, th)} }
		p.Lead = paragraph{Sentences: at(rl.Minutes), Count: &recount{To: rl.Minutes, At: at}}
	case len(sents) > 0:
		p.Lead, sents = para(sents[0]), sents[1:]
	default:
		return reelPage{}, false
	}
	p.Body = para(sents[:min(len(sents), bodyMax)]...)
	return p, true
}

// yearMinutes is the year's lead with v minutes (the count's step; the
// difference from last year is the final one's): against last year when
// it had a Replay, "about as much" within 1% of its minutes.
func yearMinutes(v int, in reelInput, th thread) sentence {
	rl := in.Reel
	b := &says{}
	year := yearText(th.Year)
	mins := b.figure(num(v), "clock")
	diff := rl.Minutes - rl.PriorMinutes
	switch {
	case rl.PriorMinutes <= 0 || th.Prior <= 0:
		return b.sentence(i18n.T("{n, plural, one {In {year} you listened to {minutes} minute of music.} other {In {year} you listened to {minutes} minutes of music.}}",
			"n", v, "year", year, "minutes", mins))
	case abs(diff)*100 < rl.PriorMinutes:
		return b.sentence(i18n.T("{n, plural, one {In {year} you listened to {minutes} minute of music, about as much as in {prior}.} other {In {year} you listened to {minutes} minutes of music, about as much as in {prior}.}}",
			"n", v, "year", year, "minutes", mins, "prior", yearText(th.Prior)))
	case diff > 0:
		return b.sentence(i18n.T("{n, plural, one {In {year} you listened to {minutes} minute of music, {diff} more than in {prior}.} other {In {year} you listened to {minutes} minutes of music, {diff} more than in {prior}.}}",
			"n", v, "year", year, "minutes", mins, "d", diff, "diff", b.figure(num(diff), ""), "prior", yearText(th.Prior)))
	}
	return b.sentence(i18n.T("{n, plural, one {In {year} you listened to {minutes} minute of music, {diff} fewer than in {prior}.} other {In {year} you listened to {minutes} minutes of music, {diff} fewer than in {prior}.}}",
		"n", v, "year", year, "minutes", mins, "d", -diff, "diff", b.figure(num(-diff), ""), "prior", yearText(th.Prior)))
}

// yearDays is the minutes as whole days of music (from two days, rounded
// down: "more than" unless exact) and Apple's minutes on an average day.
func yearDays(in reelInput, _ thread) (sentence, bool) {
	rl := in.Reel
	b := &says{}
	days, daily := daysIn(rl.Minutes), rl.DailyMinutes
	exact := rl.Minutes%(24*60) == 0
	switch {
	case days >= 2 && daily > 0 && exact:
		return b.sentence(i18n.T("That's {d, plural, one {{days} day} other {{days} days}} of music, {m, plural, one {{daily} minute} other {{daily} minutes}} on an average day.",
			"d", days, "days", b.figure(num(days), ""), "m", daily, "daily", b.figure(num(daily), ""))), true
	case days >= 2 && daily > 0:
		return b.sentence(i18n.T("That's more than {d, plural, one {{days} day} other {{days} days}} of music, {m, plural, one {{daily} minute} other {{daily} minutes}} on an average day.",
			"d", days, "days", b.figure(num(days), ""), "m", daily, "daily", b.figure(num(daily), ""))), true
	case days >= 2 && exact:
		return b.sentence(i18n.T("{d, plural, one {That's {days} day of music.} other {That's {days} days of music.}}",
			"d", days, "days", b.figure(num(days), ""))), true
	case days >= 2:
		return b.sentence(i18n.T("{d, plural, one {That's more than {days} day of music.} other {That's more than {days} days of music.}}",
			"d", days, "days", b.figure(num(days), ""))), true
	case daily > 0:
		return b.sentence(i18n.T("{m, plural, one {You listened to {daily} minute on an average day.} other {You listened to {daily} minutes on an average day.}}",
			"m", daily, "daily", b.figure(num(daily), ""))), true
	}
	return sentence{}, false
}

// yearLed is who led the year: the top artist, and that they lead all time
// too when Apple says so.
func yearLed(_ reelInput, th thread) (sentence, bool) {
	if th.Artist == nil {
		return sentence{}, false
	}
	b := &says{}
	name := b.nameOf(th.Artist.Entry.Item)
	if th.Artist.AllTime {
		return b.sentence(i18n.T("{artist} led the way, and is your most played artist of all time as well.", "artist", name)), true
	}
	return b.sentence(i18n.T("{artist} led the way.", "artist", name)), true
}

// yearSound is what the year sounded like: the top three genres in rank
// order (the reel's, else the summary's chart), and Apple's two most
// frequent mood words, quoted as Apple's and as it sends them; either
// alone.
func yearSound(in reelInput, _ thread) (sentence, bool) {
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
	var moods []string
	for _, m := range in.Reel.Moods {
		if m != "" && len(moods) < 2 {
			moods = append(moods, b.name(m))
		}
	}
	rest := ""
	if len(genres) > 1 {
		rest = i18n.List(genres[1:])
	}
	switch {
	case len(genres) == 1 && len(moods) == 0:
		return b.sentence(i18n.T("You played {genre} more than any other genre.", "genre", genres[0])), true
	case len(genres) == 1 && len(moods) == 1:
		return b.sentence(i18n.T("You played {genre} more than any other genre, and Apple Music tagged your listening “{mood}” most often.",
			"genre", genres[0], "mood", moods[0])), true
	case len(genres) == 1:
		return b.sentence(i18n.T("You played {genre} more than any other genre, and Apple Music tagged your listening “{first}” and “{second}” most often.",
			"genre", genres[0], "first", moods[0], "second", moods[1])), true
	case len(genres) > 1 && len(moods) == 0:
		return b.sentence(i18n.T("You played {genre} most, then {rest}.", "genre", genres[0], "rest", rest)), true
	case len(genres) > 1 && len(moods) == 1:
		return b.sentence(i18n.T("You played {genre} most, then {rest}, and Apple Music tagged your listening “{mood}” most often.",
			"genre", genres[0], "rest", rest, "mood", moods[0])), true
	case len(genres) > 1:
		return b.sentence(i18n.T("You played {genre} most, then {rest}, and Apple Music tagged your listening “{first}” and “{second}” most often.",
			"genre", genres[0], "rest", rest, "first", moods[0], "second", moods[1])), true
	case len(moods) == 1:
		return b.sentence(i18n.T("Apple Music tagged your listening “{mood}” most often.", "mood", moods[0])), true
	case len(moods) == 2:
		return b.sentence(i18n.T("Apple Music tagged your listening “{first}” and “{second}” most often.",
			"first", moods[0], "second", moods[1])), true
	}
	return sentence{}, false
}

// yearPlaylist is where the year's top songs are: the Replay playlist,
// with its cover.
func yearPlaylist(in reelInput, th thread) (sentence, bool) {
	pl := in.Reel.Playlist
	if pl == nil && in.Summary != nil {
		pl = in.Summary.Playlist
	}
	if pl == nil || pl.Name == "" {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("{playlist} holds the songs you played most in {year}.", "playlist", b.nameOf(*pl), "year", yearText(th.Year))), true
}

// copyArtist is the top artist: how they came out on top of the artists
// played, against last year's number one; then the time with them, what
// Apple says of the listener and them, and their song the listener played
// most.
func copyArtist(in reelInput, th thread) (reelPage, bool) {
	if th.Artist == nil {
		return reelPage{}, false
	}
	it := &th.Artist.Entry.Item
	p := reelPage{
		Kind: pageArtist, Lead: para(artistLead(in, th)),
		Picture: pictureOf(*it), Accent: it.Color, Item: it, Wash: washItem(it),
	}
	var body []sentence
	for _, s := range []func(reelInput, thread) (sentence, bool){artistTime, artistNote, artistSong} {
		if t, ok := s(in, th); ok {
			body = append(body, t)
		}
	}
	p.Body = para(body...)
	return p, true
}

// artistLead is how the top artist came out on top of the artists played,
// the next three artists' pictures before the count, told against last
// year's number one when Apple has it: the same artist again, or who they
// took the top spot from. Without a count of two or more, the plain
// number one.
func artistLead(in reelInput, th thread) sentence {
	top := th.Artist.Entry.Item
	n := in.Reel.Artists
	if n == 0 && in.Summary != nil {
		n = in.Summary.Artists
	}
	b := &says{}
	name := b.nameOf(top)
	last := th.LastArtist
	again := last != nil && sameItem(*last, top)
	if n < 2 {
		switch {
		case again:
			return b.sentence(i18n.T("{artist} stayed at the top for a second year.", "artist", name))
		case last != nil:
			return b.sentence(i18n.T("{artist} took the top spot from {last}.", "artist", name, "last", b.nameOf(*last)))
		}
		return b.sentence(i18n.T("{artist} was your top artist of {year}.", "artist", name, "year", yearText(th.Year)))
	}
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
	count := b.token(token{Text: num(n), Emph: emInk, Figure: true, Pics: next})
	switch {
	case again:
		return b.sentence(i18n.T("{n, plural, one {{artist} came out on top again, this time of the {count} artist you played.} other {{artist} came out on top again, this time of the {count} artists you played.}}",
			"n", n, "artist", name, "count", count))
	case last != nil:
		return b.sentence(i18n.T("{n, plural, one {{artist} took the top spot from {last}, out of the {count} artist you played.} other {{artist} took the top spot from {last}, out of the {count} artists you played.}}",
			"n", n, "artist", name, "last", b.nameOf(*last), "count", count))
	}
	return b.sentence(i18n.T("{n, plural, one {{artist} came out on top of the {count} artist you played.} other {{artist} came out on top of the {count} artists you played.}}",
		"n", n, "artist", name, "count", count))
}

// artistTime is the time the listener kept the top artist's music on: the
// minutes, and from three hours the whole hours they make (rounded down).
func artistTime(_ reelInput, th thread) (sentence, bool) {
	m := th.Artist.Entry.Minutes
	if m <= 0 {
		return sentence{}, false
	}
	b := &says{}
	h, exact := hoursIn(m)
	switch {
	case h >= 3 && exact:
		hours := b.accentFig(num(h), "clock")
		return b.sentence(i18n.T("You kept their music on for exactly {h, plural, one {{hours} hour} other {{hours} hours}}, {minutes} minutes.",
			"h", h, "hours", hours, "minutes", b.figure(num(m), ""))), true
	case h >= 3:
		hours := b.accentFig(num(h), "clock")
		return b.sentence(i18n.T("You kept their music on for more than {h, plural, one {{hours} hour} other {{hours} hours}}, {minutes} minutes in all.",
			"h", h, "hours", hours, "minutes", b.figure(num(m), ""))), true
	}
	mins := b.accentFig(num(m), "clock")
	return b.sentence(i18n.T("{n, plural, one {You kept their music on for {minutes} minute.} other {You kept their music on for {minutes} minutes.}}",
		"n", m, "minutes", mins)), true
}

// artistNote is the one thing Apple says of the listener and the top
// artist, the first it has of: the listener tier (with the years when
// more than one), loyalty, a return, discovery, else since when.
func artistNote(_ reelInput, th thread) (sentence, bool) {
	a := th.Artist
	b := &says{}
	if a.ListenerTop > 0 {
		top := b.figure(num(a.ListenerTop), "")
		if len(a.ListenerYears) > 1 {
			years := make([]string, len(a.ListenerYears))
			for i, y := range a.ListenerYears {
				years[i] = yearText(y)
			}
			return b.sentence(i18n.T("{n, plural, one {Apple Music counts you among their top {top} listener in {years}.} other {Apple Music counts you among their top {top} listeners in {years}.}}",
				"n", a.ListenerTop, "top", top, "years", i18n.List(years))), true
		}
		return b.sentence(i18n.T("{n, plural, one {Apple Music counts you among their top {top} listener.} other {Apple Music counts you among their top {top} listeners.}}",
			"n", a.ListenerTop, "top", top)), true
	}
	// again: the lead already says they were last year's number one too,
	// so a loyalty dated last year would say it twice, and a return
	// contradicts it; since when is then told only from before last year.
	again := th.LastArtist != nil && sameItem(*th.LastArtist, a.Entry.Item)
	since := yearText(a.HighlightYear)
	switch {
	case a.Highlight == services.ReplayHighlightLoyalty && a.HighlightYear > 0 && !(again && a.HighlightYear >= th.Prior):
		return b.sentence(i18n.T("They've been one of your top artists since {year}.", "year", since)), true
	case a.Highlight == services.ReplayHighlightThrowback && a.HighlightYear > 0 && !again:
		return b.sentence(i18n.T("They're back among your top artists for the first time since {year}.", "year", since)), true
	case a.Highlight == services.ReplayHighlightThrowback && a.HighlightYear == 0 && !again:
		return b.sentence(i18n.T("They're back among your top artists.")), true
	case !again && (a.Highlight == services.ReplayHighlightDiscovery || a.FirstYear == th.Year):
		return b.sentence(i18n.T("You only started playing them this year.")), true
	case a.FirstYear > 0 && a.FirstYear < th.Year && (!again || a.FirstYear < th.Prior):
		return b.sentence(i18n.T("You've been playing them since {year}.", "year", yearText(a.FirstYear))), true
	}
	return sentence{}, false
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
	return b.sentence(i18n.T("Of their songs, you played {song} most.", "song", b.nameOf(*s))), true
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
