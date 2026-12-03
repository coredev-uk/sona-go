package replay

import (
	"time"

	mygoi18n "github.com/egoist/mygo/i18n"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// The guess page, the top song and the top album (reel_copy.go has the
// voice guide and the shared helpers).
//
// The song and album pages have more true things to say than fit, so each
// says its one fact in the Lead and then at most bodyMax sentences in the
// Body, the first that the data gives in a fixed order of preference:
//
//	song:  its artist (tied to the top artist when it is theirs); when it
//	       started and its peak month; last year's top song (the same song
//	       again, or the one it took over from).
//	album: the time it ran; its most played song (tied to the year's top
//	       song when it is that); last year's top album; the top artist
//	       (when the album is theirs).

// copyGuess is "Which of these did you play most?" over guessChoices: the
// year's top three songs, shuffled. Silent, with no picture and nothing to
// play, so it gives nothing away.
func copyGuess(in reelInput, th thread) (reelPage, bool) {
	choices := guessChoices(in)
	if len(choices) == 0 || th.Song == nil {
		return reelPage{}, false
	}
	lead := (&says{}).sentence(i18n.T("Which of these did you play most in {year}?", "year", yearText(th.Year)))
	body := (&says{}).sentence(i18n.T("Each of them is in your top three."))
	return reelPage{Kind: pageGuess, Lead: para(lead), Body: para(body), Choices: choices}, true
}

// copySong is the top song: the answer to the guess, how often it was
// played against every other song, then who it is by, when it started and
// peaked, and last year's top song.
func copySong(in reelInput, th thread) (reelPage, bool) {
	if th.Song == nil {
		return reelPage{}, false
	}
	song := th.Song.Entry.Item
	var lead []sentence
	if s, ok := guessAnswer(in, th); ok {
		lead = append(lead, s)
	}
	lead = append(lead, songLead(in, th))

	var body []sentence
	for _, s := range []func(thread) (sentence, bool){songBy, songTimes, songLastYear} {
		if t, ok := s(th); ok && len(body) < bodyMax {
			body = append(body, t)
		}
	}
	return reelPage{
		Kind:    pageSong,
		Lead:    para(lead...),
		Body:    para(body...),
		Picture: pictureOf(song),
		Accent:  song.Color,
		Item:    &song,
		Wash:    washItem(&song),
	}, true
}

// songLead is the plays against the other songs of the year (the next
// three's covers before their count); without the plays, its place among
// them; without either, the plain number one.
func songLead(in reelInput, th thread) sentence {
	song := th.Song.Entry.Item
	plays, total := th.Song.Entry.Plays, countOf(in, services.ReplaySongs)
	b := &says{}
	name := b.nameOf(song)
	switch {
	case plays > 0 && total >= 2:
		count := b.accentFig(num(plays), "play")
		others := b.token(token{Text: num(total - 1), Emph: emInk, Figure: true, Pics: runnersUp(in, services.ReplaySongs, song)})
		return b.sentence(i18n.T("{n, plural, one {You played {song} {count} time, more than any of the other {t, plural, one {{others} song} other {{others} songs}} in your year.} other {You played {song} {count} times, more than any of the other {t, plural, one {{others} song} other {{others} songs}} in your year.}}",
			"n", plays, "song", name, "count", count, "t", total-1, "others", others))
	case plays > 0:
		count := b.accentFig(num(plays), "play")
		return b.sentence(i18n.T("{n, plural, one {You played {song} {count} time in {year}, more than any other song.} other {You played {song} {count} times in {year}, more than any other song.}}",
			"n", plays, "song", name, "count", count, "year", yearText(th.Year)))
	case total >= 2:
		count := b.token(token{Text: num(total), Emph: emInk, Figure: true, Pics: runnersUp(in, services.ReplaySongs, song)})
		return b.sentence(i18n.T("{n, plural, one {Of the {count} song you played, {song} came first.} other {Of the {count} songs you played, {song} came first.}}",
			"n", total, "count", count, "song", name))
	}
	return b.sentence(i18n.T("{song} was your top song of {year}.", "song", name, "year", yearText(th.Year)))
}

// guessAnswer is the song page's first sentence: that the guess was right,
// or where the song they picked came and with how many plays; false when
// there was no guess to answer.
func guessAnswer(in reelInput, th thread) (sentence, bool) {
	switch th.Guess {
	case guessRight:
		return (&says{}).sentence(i18n.T("You guessed right.")), true
	case guessWrong:
		if th.Picked == nil || in.Summary == nil {
			return sentence{}, false
		}
		ch := chartOf(*in.Summary, services.ReplaySongs)
		if ch == nil {
			return sentence{}, false
		}
		for _, e := range ch.Entries {
			if e.Item.ID != th.Picked.ID || e.Rank < 1 {
				continue
			}
			b := &says{}
			picked := b.nameOf(e.Item)
			rank := b.figure(num(e.Rank), "")
			if e.Plays > 0 {
				count := b.figure(num(e.Plays), "")
				return b.sentence(i18n.T("{n, plural, one {You picked {song}, which came in at number {rank} with {count} play.} other {You picked {song}, which came in at number {rank} with {count} plays.}}",
					"n", e.Plays, "song", picked, "rank", rank, "count", count)), true
			}
			return b.sentence(i18n.T("You picked {song}, which came in at number {rank}.", "song", picked, "rank", rank)), true
		}
	}
	return sentence{}, false
}

// songBy is who the top song is by: the top artist, said as the artist the
// listener played most, else its artist line.
func songBy(th thread) (sentence, bool) {
	b := &says{}
	switch by := th.Song.Entry.Item.Subtitle; {
	case th.SongByTop:
		return b.sentence(i18n.T("It's by {artist}, the artist you played most this year.", "artist", b.nameOf(th.Artist.Entry.Item))), true
	case by != "":
		return b.sentence(i18n.T("It's by {artist}.", "artist", b.name(by))), true
	}
	return sentence{}, false
}

// songTimes is when the top song started in the year and the month it was
// played most: "You first played it this year on March 4, and played it
// most in July." First played is within the year, so it holds whether or
// not the song is older; a date outside the year (another zone's
// midnight) is dropped.
func songTimes(th thread) (sentence, bool) {
	var date string
	if ms := th.Song.Entry.FirstPlayed; ms > 0 {
		if t := time.UnixMilli(ms); t.Year() == th.Year {
			date = dayText(t)
		}
	}
	peak := th.Song.PeakMonth
	if peak < 1 || peak > 12 {
		peak = 0
	}
	b := &says{}
	switch {
	case date != "" && peak > 0:
		return b.sentence(i18n.T("You first played it this year on {date}, and played it most in {month}.",
			"date", b.figure(date, "calendar"), "month", b.name(monthText(peak)))), true
	case date != "":
		return b.sentence(i18n.T("You first played it this year on {date}.", "date", b.figure(date, "calendar"))), true
	case peak > 0:
		return b.sentence(i18n.T("You played it most in {month}.", "month", b.name(monthText(peak)))), true
	}
	return sentence{}, false
}

// songLastYear ties the top song to the year before's: the same song
// again, or the one that held the spot.
func songLastYear(th thread) (sentence, bool) {
	last := th.LastSong
	if last == nil || th.Prior <= 0 {
		return sentence{}, false
	}
	b := &says{}
	prior := yearText(th.Prior)
	if sameItem(*last, th.Song.Entry.Item) {
		return b.sentence(i18n.T("It was your most played song in {prior} too, two years running.", "prior", prior)), true
	}
	return b.sentence(i18n.T("In {prior} that spot belonged to {song}.", "prior", prior, "song", b.nameOf(*last))), true
}

// copyAlbum is the top album: the album the listener spent the most time
// with, by whom; then how long it ran, its most played song, last year's
// top album and the top artist.
func copyAlbum(in reelInput, th thread) (reelPage, bool) {
	if th.Album == nil {
		return reelPage{}, false
	}
	album := th.Album.Entry.Item
	var body []sentence
	for _, s := range []func(thread) (sentence, bool){albumTime, albumSong, albumLastYear, albumByTop} {
		if t, ok := s(th); ok && len(body) < bodyMax {
			body = append(body, t)
		}
	}
	return reelPage{
		Kind:    pageAlbum,
		Lead:    para(albumLead(in, th)),
		Body:    para(body...),
		Picture: pictureOf(album),
		Accent:  album.Color,
		Item:    &album,
		Wash:    washItem(&album),
	}, true
}

// albumLead is the album the listener spent the most time with, out of how
// many (the next three's covers before the count), and its artist: the top
// artist with their picture when it is theirs; a compilation says so and
// names no artist.
func albumLead(in reelInput, th thread) sentence {
	album := th.Album.Entry.Item
	n := countOf(in, services.ReplayAlbums)
	b := &says{}
	name := b.nameOf(album)
	by := ""
	switch {
	case th.AlbumByTop:
		by = b.nameOf(th.Artist.Entry.Item)
	case album.Subtitle != "" && !compilation(album):
		by = b.name(album.Subtitle)
	}
	if n < 2 {
		switch {
		case compilation(album):
			return b.sentence(i18n.T("You spent more time with the compilation {album} than with any other album.", "album", name))
		case by != "":
			return b.sentence(i18n.T("You spent more time with {album} by {artist} than with any other album.", "album", name, "artist", by))
		}
		return b.sentence(i18n.T("You spent more time with {album} than with any other album.", "album", name))
	}
	count := b.token(token{Text: num(n), Emph: emInk, Figure: true, Pics: runnersUp(in, services.ReplayAlbums, album)})
	switch {
	case compilation(album):
		return b.sentence(i18n.T("{n, plural, one {Of the {count} album you played, you spent the most time with the compilation {album}.} other {Of the {count} albums you played, you spent the most time with the compilation {album}.}}",
			"n", n, "count", count, "album", name))
	case by != "":
		return b.sentence(i18n.T("{n, plural, one {Of the {count} album you played, you spent the most time with {album} by {artist}.} other {Of the {count} albums you played, you spent the most time with {album} by {artist}.}}",
			"n", n, "count", count, "album", name, "artist", by))
	}
	return b.sentence(i18n.T("{n, plural, one {Of the {count} album you played, you spent the most time with {album}.} other {Of the {count} albums you played, you spent the most time with {album}.}}",
		"n", n, "count", count, "album", name))
}

// albumTime is how long the top album ran in the year: the minutes, and
// from three hours the whole hours they make (rounded down).
func albumTime(th thread) (sentence, bool) {
	m := th.Album.Entry.Minutes
	if m <= 0 {
		return sentence{}, false
	}
	b := &says{}
	h, exact := hoursIn(m)
	switch {
	case h >= 3 && exact:
		hours := b.accentFig(num(h), "clock")
		return b.sentence(i18n.T("It ran for exactly {h, plural, one {{hours} hour} other {{hours} hours}} of your year, {minutes} minutes.",
			"h", h, "hours", hours, "minutes", b.figure(num(m), ""))), true
	case h >= 3:
		hours := b.accentFig(num(h), "clock")
		return b.sentence(i18n.T("It ran for more than {h, plural, one {{hours} hour} other {{hours} hours}} of your year, {minutes} minutes in all.",
			"h", h, "hours", hours, "minutes", b.figure(num(m), ""))), true
	}
	mins := b.accentFig(num(m), "clock")
	return b.sentence(i18n.T("{n, plural, one {It ran for {minutes} minute of your year.} other {It ran for {minutes} minutes of your year.}}",
		"n", m, "minutes", mins)), true
}

// albumSong is the top album's most played song: tied to the year's top
// song when it is that one.
func albumSong(th thread) (sentence, bool) {
	top := th.Album.TopSong
	if top == nil || top.Name == "" {
		return sentence{}, false
	}
	b := &says{}
	if th.AlbumSongIsTop {
		return b.sentence(i18n.T("It holds {song}, the song you played most all year.", "song", b.nameOf(*top))), true
	}
	return b.sentence(i18n.T("On it, you played {song} most.", "song", b.nameOf(*top))), true
}

// albumLastYear ties the top album to the year before's: the same album
// again, or the one that held the spot.
func albumLastYear(th thread) (sentence, bool) {
	last := th.LastAlbum
	if last == nil || th.Prior <= 0 {
		return sentence{}, false
	}
	b := &says{}
	prior := yearText(th.Prior)
	if sameItem(*last, th.Album.Entry.Item) {
		return b.sentence(i18n.T("You spent the most time with it in {prior} as well.", "prior", prior)), true
	}
	return b.sentence(i18n.T("{album} held that spot in {prior}.", "album", b.nameOf(*last), "prior", prior)), true
}

// albumByTop ties the top album's artist (named in the lead) to the top
// artist: the song page's artist again, or the year's.
func albumByTop(th thread) (sentence, bool) {
	b := &says{}
	switch {
	case th.AlbumByTop && th.SongByTop && !th.AlbumSongIsTop:
		return b.sentence(i18n.T("Your most played song came from them too.")), true
	case th.AlbumByTop && !th.SongByTop:
		return b.sentence(i18n.T("They're also the artist you played most this year.")), true
	}
	return sentence{}, false
}

// runnersUp are the small pictures of the next three on the summary's
// chart of kind after the number one (none without the summary).
func runnersUp(in reelInput, kind string, top services.Item) []reelPic {
	if in.Summary == nil {
		return nil
	}
	ch := chartOf(*in.Summary, kind)
	if ch == nil {
		return nil
	}
	var out []reelPic
	for _, e := range ch.Entries {
		if len(out) == 3 {
			break
		}
		if sameItem(e.Item, top) {
			continue
		}
		if p := picOf(e.Item); p.Src != "" {
			out = append(out, p)
		}
	}
	return out
}

// countOf is how many different songs or albums the year had: the reel's
// count, else the summary's.
func countOf(in reelInput, kind string) int {
	n, alt := in.Reel.Songs, 0
	if kind == services.ReplayAlbums {
		n = in.Reel.Albums
	}
	if in.Summary != nil {
		alt = in.Summary.Songs
		if kind == services.ReplayAlbums {
			alt = in.Summary.Albums
		}
	}
	if n > 0 {
		return n
	}
	return alt
}

// dayText is a day of the year without the year, as the shown language
// writes it: "March 4" (en), "4 March" (en-GB).
func dayText(t time.Time) string {
	return mygoi18n.FormatDate(i18n.Locales()[0], t, mygoi18n.DateOptions{Skeleton: "MMMMd"})
}
