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
//	song:  the plays; the same song as last year; the top artist's; when
//	       it started and its peak month; its artist (when the lead could
//	       not say it); the one it took over from; how many songs.
//	album: the time; its most played song when that is the year's top
//	       song; the same album as last year; the top artist's; its most
//	       played song; the one it took over from; how many albums.

// copyGuess is "Which of these did you play most?" over guessChoices: the
// year's top three songs, shuffled; the lead alone. Silent, with no picture
// and nothing to play, so it gives nothing away.
func copyGuess(in reelInput, th thread) (reelPage, bool) {
	choices := guessChoices(in)
	if len(choices) == 0 || th.Song == nil {
		return reelPage{}, false
	}
	lead := (&says{}).sentence(i18n.T("Which of these did you play most in {year}?", "year", yearText(th.Year)))
	return reelPage{Kind: pageGuess, Lead: para(lead), Choices: choices}, true
}

// copySong is the top song: the answer to the guess, then the first
// bodyMax of what is notable about it.
func copySong(in reelInput, th thread) (reelPage, bool) {
	if th.Song == nil {
		return reelPage{}, false
	}
	song := th.Song.Entry.Item
	return reelPage{
		Kind: pageSong,
		Lead: para(songLead(th)),
		Body: para(upTo(bodyMax,
			func() (sentence, bool) { return songPlays(th) },
			func() (sentence, bool) { return songAgain(th) },
			func() (sentence, bool) { return songByTop(th) },
			func() (sentence, bool) { return songTimes(th) },
			func() (sentence, bool) { return songBy(th) },
			func() (sentence, bool) { return songTookOver(th) },
			func() (sentence, bool) { return songCount(in, th) },
		)...),
		Picture: pictureOf(song),
		Accent:  song.Color,
		Item:    &song,
		Wash:    washItem(&song),
	}, true
}

// leadBy is the song's artist line when its lead names it: not when the
// song is the top artist's (the body ties it to them) or after a wrong
// guess (the lead names the pick).
func leadBy(th thread) string {
	if th.SongByTop || th.Guess == guessWrong && th.Picked != nil {
		return ""
	}
	return th.Song.Entry.Item.Subtitle
}

// songLead answers the guess (right; or the song, against their pick) or,
// without one, names the most played song, with its artist.
func songLead(th thread) sentence {
	b := &says{}
	name := b.nameOf(th.Song.Entry.Item)
	by := leadBy(th)
	switch {
	case th.Guess == guessWrong && th.Picked != nil:
		return b.sentence(i18n.T("It was {song}, not {picked}.", "song", name, "picked", b.nameOf(*th.Picked)))
	case th.Guess == guessRight && by != "":
		return b.sentence(i18n.T("You guessed right: {song} by {artist}.", "song", name, "artist", b.name(by)))
	case th.Guess == guessRight:
		return b.sentence(i18n.T("You guessed right: {song}.", "song", name))
	case by != "":
		return b.sentence(i18n.T("Your most played song was {song} by {artist}.", "song", name, "artist", b.name(by)))
	}
	return b.sentence(i18n.T("Your most played song was {song}.", "song", name))
}

// songPlays is how many times the top song was played.
func songPlays(th thread) (sentence, bool) {
	plays := th.Song.Entry.Plays
	if plays <= 0 {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("{n, plural, one {You played it {count} time.} other {You played it {count} times.}}",
		"n", plays, "count", b.accentFig(num(plays), "play"))), true
}

// songAgain is the top song being last year's too.
func songAgain(th thread) (sentence, bool) {
	if th.LastSong == nil || !sameItem(*th.LastSong, th.Song.Entry.Item) {
		return sentence{}, false
	}
	return (&says{}).sentence(i18n.T("It was number one in {prior} too.", "prior", yearText(th.Prior))), true
}

// songByTop ties the top song to the top artist.
func songByTop(th thread) (sentence, bool) {
	if !th.SongByTop {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("It's by {artist} too.", "artist", b.nameOf(th.Artist.Entry.Item))), true
}

// songTimes is when the top song started in the year and the month it was
// played most: "You first played it this year on March 4, most in July."
// First played is within the year, so it holds whether or not the song is
// older; a date outside the year (another zone's midnight) is dropped.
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
		return b.sentence(i18n.T("You first played it this year on {date}, most in {month}.",
			"date", b.figure(date, "calendar"), "month", b.name(monthText(peak)))), true
	case date != "":
		return b.sentence(i18n.T("You first played it this year on {date}.", "date", b.figure(date, "calendar"))), true
	case peak > 0:
		return b.sentence(i18n.T("You played it most in {month}.", "month", b.name(monthText(peak)))), true
	}
	return sentence{}, false
}

// songBy is the top song's artist line, when the lead did not say it and
// it is not the top artist's.
func songBy(th thread) (sentence, bool) {
	by := th.Song.Entry.Item.Subtitle
	if by == "" || th.SongByTop || leadBy(th) != "" {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("It's by {artist}.", "artist", b.name(by))), true
}

// songTookOver is last year's top song, when it was another.
func songTookOver(th thread) (sentence, bool) {
	last := th.LastSong
	if last == nil || sameItem(*last, th.Song.Entry.Item) {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("{song} held that spot in {prior}.", "song", b.nameOf(*last), "prior", yearText(th.Prior))), true
}

// songCount is how many songs it came first of, the next three's covers
// before the count; from two.
func songCount(in reelInput, th thread) (sentence, bool) {
	n := countOf(in, services.ReplaySongs)
	if n < 2 {
		return sentence{}, false
	}
	b := &says{}
	count := b.token(token{Text: num(n), Emph: emInk, Figure: true, Pics: runnersUp(in, services.ReplaySongs, th.Song.Entry.Item)})
	return b.sentence(i18n.T("{n, plural, one {It came first of {count} song.} other {It came first of {count} songs.}}", "n", n, "count", count)), true
}

// copyAlbum is the top album: the album the listener spent the most time
// with, by whom; then the first bodyMax of what is notable about it.
func copyAlbum(in reelInput, th thread) (reelPage, bool) {
	if th.Album == nil {
		return reelPage{}, false
	}
	album := th.Album.Entry.Item
	return reelPage{
		Kind: pageAlbum,
		Lead: para(albumLead(th)),
		Body: para(upTo(bodyMax,
			func() (sentence, bool) { return albumTime(th) },
			func() (sentence, bool) { return albumHoldsTop(th) },
			func() (sentence, bool) { return albumAgain(th) },
			func() (sentence, bool) { return albumByTop(th) },
			func() (sentence, bool) { return albumSong(th) },
			func() (sentence, bool) { return albumTookOver(th) },
			func() (sentence, bool) { return albumCount(in, th) },
		)...),
		Picture: pictureOf(album),
		Accent:  album.Color,
		Item:    &album,
		Wash:    washItem(&album),
	}, true
}

// albumLead is the album the listener spent the most time with and its
// artist: the top artist with their picture when it is theirs; a
// compilation says so and names no artist.
func albumLead(th thread) sentence {
	album := th.Album.Entry.Item
	b := &says{}
	name := b.nameOf(album)
	switch {
	case compilation(album):
		return b.sentence(i18n.T("You spent the most time with the compilation {album}.", "album", name))
	case th.AlbumByTop:
		return b.sentence(i18n.T("You spent the most time with {album} by {artist}.", "album", name, "artist", b.nameOf(th.Artist.Entry.Item)))
	case album.Subtitle != "":
		return b.sentence(i18n.T("You spent the most time with {album} by {artist}.", "album", name, "artist", b.name(album.Subtitle)))
	}
	return b.sentence(i18n.T("You spent the most time with {album}.", "album", name))
}

// albumHoldsTop is the top album holding the year's top song.
func albumHoldsTop(th thread) (sentence, bool) {
	top := th.Album.TopSong
	if top == nil || top.Name == "" || !th.AlbumSongIsTop {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("It holds {song}, your most played song.", "song", b.nameOf(*top))), true
}

// albumTime is how long the top album played: whole hours from three
// (rounded down: "more than" unless exact), else the minutes.
func albumTime(th thread) (sentence, bool) {
	m := th.Album.Entry.Minutes
	if m <= 0 {
		return sentence{}, false
	}
	b := &says{}
	h, exact := hoursIn(m)
	switch {
	case h >= 3 && exact:
		return b.sentence(i18n.T("{h, plural, one {You played it for {hours} hour.} other {You played it for {hours} hours.}}",
			"h", h, "hours", b.accentFig(num(h), "clock"))), true
	case h >= 3:
		return b.sentence(i18n.T("{h, plural, one {You played it for more than {hours} hour.} other {You played it for more than {hours} hours.}}",
			"h", h, "hours", b.accentFig(num(h), "clock"))), true
	}
	return b.sentence(i18n.T("{n, plural, one {You played it for {minutes} minute.} other {You played it for {minutes} minutes.}}",
		"n", m, "minutes", b.accentFig(num(m), "clock"))), true
}

// albumAgain is the top album being last year's too.
func albumAgain(th thread) (sentence, bool) {
	if th.LastAlbum == nil || !sameItem(*th.LastAlbum, th.Album.Entry.Item) {
		return sentence{}, false
	}
	return (&says{}).sentence(i18n.T("It topped {prior} too.", "prior", yearText(th.Prior))), true
}

// albumByTop ties the top album's artist (named in the lead) to the top
// artist: the song page's artist again, or the year's.
func albumByTop(th thread) (sentence, bool) {
	b := &says{}
	switch {
	case th.AlbumByTop && th.SongByTop && !th.AlbumSongIsTop:
		return b.sentence(i18n.T("Your most played song is theirs too.")), true
	case th.AlbumByTop && !th.SongByTop:
		return b.sentence(i18n.T("They're your most played artist too.")), true
	}
	return sentence{}, false
}

// albumSong is the top album's most played song, when it is not the
// year's top song.
func albumSong(th thread) (sentence, bool) {
	top := th.Album.TopSong
	if top == nil || top.Name == "" || th.AlbumSongIsTop {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("Its most played song was {song}.", "song", b.nameOf(*top))), true
}

// albumTookOver is last year's top album, when it was another.
func albumTookOver(th thread) (sentence, bool) {
	last := th.LastAlbum
	if last == nil || sameItem(*last, th.Album.Entry.Item) {
		return sentence{}, false
	}
	b := &says{}
	return b.sentence(i18n.T("{album} held that spot in {prior}.", "album", b.nameOf(*last), "prior", yearText(th.Prior))), true
}

// albumCount is how many albums it came first of, the next three's covers
// before the count; from two.
func albumCount(in reelInput, th thread) (sentence, bool) {
	n := countOf(in, services.ReplayAlbums)
	if n < 2 {
		return sentence{}, false
	}
	b := &says{}
	count := b.token(token{Text: num(n), Emph: emInk, Figure: true, Pics: runnersUp(in, services.ReplayAlbums, th.Album.Entry.Item)})
	return b.sentence(i18n.T("{n, plural, one {It came first of {count} album.} other {It came first of {count} albums.}}", "n", n, "count", count)), true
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
