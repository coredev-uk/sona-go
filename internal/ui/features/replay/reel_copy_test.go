package replay

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/coredev-uk/sona-go/internal/services"
)

// The welcome, the year and the top artist (reel_copy.go), the deck they
// are assembled into and the music on each page: made-up reels from the
// fixture library.

// copyReel is the fixture year with its summary.
func copyReel() reelInput {
	s := yearSummary()
	return reelInput{Reel: yearReel(), Summary: &s}
}

func kindsOf(pages []reelPage) []pageKind {
	out := make([]pageKind, len(pages))
	for i, p := range pages {
		out[i] = p.Kind
	}
	return out
}

// sayOf is a paragraph's read-out, failing when a marker survived.
func sayOf(t *testing.T, p paragraph) string {
	t.Helper()
	s := p.Plain()
	if strings.ContainsFunc(s, func(r rune) bool { return r == markClose || r >= markOpen && r < markOpen+maxTokens }) {
		t.Fatalf("markers left in %q", s)
	}
	return s
}

// said is the single sentence a page function writes, read out ("" when
// it writes none).
func said(s sentence, ok bool) string {
	if !ok {
		return ""
	}
	return s.Plain()
}

func TestReelPagesDeck(t *testing.T) {
	pages := reelPages(copyReel())
	if len(pages) < 3 {
		t.Fatalf("pages = %v", kindsOf(pages))
	}
	if pages[0].Kind != pageWelcome || pages[1].Kind != pageYear || pages[2].Kind != pageArtist {
		t.Fatalf("deck starts %v, want welcome, year, artist", kindsOf(pages))
	}
	for i := 1; i < len(pages); i++ {
		if pages[i].Kind <= pages[i-1].Kind {
			t.Fatalf("deck out of order: %v", kindsOf(pages))
		}
	}
	for _, p := range pages {
		max := bodyMax
		if p.Kind == pageYear {
			max = yearBodyMax
		}
		if len(p.Lead.Sentences) != 1 || len(p.Body.Sentences) > max {
			t.Errorf("page %d: %d lead and %d body sentences", p.Kind, len(p.Lead.Sentences), len(p.Body.Sentences))
		}
		for _, s := range p.Say() {
			if strings.ContainsAny(s, "!—") {
				t.Errorf("page %d says %q: no exclamation marks or em dashes", p.Kind, s)
			}
		}
	}
}

func TestReelPagesNothingToTell(t *testing.T) {
	for name, rl := range map[string]services.ReplayReel{
		"empty":   {Period: services.ReplayPeriod{Kind: services.ReplayYear, Year: 2025}},
		"no year": func() services.ReplayReel { r := yearReel(); r.Period = services.ReplayPeriod{}; return r }(),
	} {
		if pages := reelPages(reelInput{Reel: rl}); pages != nil {
			t.Errorf("%s: pages = %v, want none", name, kindsOf(pages))
		}
	}
	// One fact is enough for a deck, and the welcome comes with it.
	pages := reelPages(reelInput{Reel: services.ReplayReel{Period: services.ReplayPeriod{Year: 2025}, Minutes: 120}})
	if got := kindsOf(pages); !slices.Equal(got, []pageKind{pageWelcome, pageYear}) {
		t.Fatalf("minutes alone: %v", got)
	}
}

func TestReelCopyCoreWelcome(t *testing.T) {
	in := copyReel()
	w, ok := copyWelcome(in, newThread(in))
	if !ok {
		t.Fatal("no welcome")
	}
	if got := w.Say(); !slices.Equal(got, []string{"Your Replay 2025"}) {
		t.Errorf("welcome says %q", got)
	}
	if tok := w.Lead.Sentences[0].Tokens; len(tok) != 1 || tok[0].Text != "2025" || tok[0].Emph != emInk {
		t.Errorf("the year is not emphasised: %+v", tok)
	}
	if n := len(w.Collage); n == 0 || n > collageMax {
		t.Fatalf("collage of %d", n)
	}
	if w.Collage[0].Src != artOf(albumItem(1), true) {
		t.Errorf("collage starts with %q, want the top album's cover", w.Collage[0].Src)
	}
	// Without the summary, the albums the reel names.
	in.Summary = nil
	w, _ = copyWelcome(in, newThread(in))
	if len(w.Collage) != 1 || w.Collage[0].Src != artOf(albumItem(3), true) {
		t.Errorf("collage without a summary: %+v", w.Collage)
	}
}

func TestReelCopyCoreYearLead(t *testing.T) {
	in := copyReel()
	p, ok := copyYear(in, newThread(in))
	if !ok {
		t.Fatal("no year page")
	}
	if got, want := sayOf(t, p.Lead), "You listened to 52,340 minutes of music in 2025."; got != want {
		t.Errorf("lead %q, want %q", got, want)
	}
	if p.Lead.Count == nil || p.Lead.Count.To != 52340 {
		t.Fatalf("count = %+v", p.Lead.Count)
	}
	if got := (paragraph{Sentences: p.Lead.Count.At(52340)}).Plain(); got != p.Lead.Plain() {
		t.Errorf("At(To) = %q, want the lead %q", got, p.Lead.Plain())
	}
	if got, want := (paragraph{Sentences: p.Lead.Count.At(1)}).Plain(), "You listened to 1 minute of music in 2025."; got != want {
		t.Errorf("At(1) = %q, want %q", got, want)
	}
	if tok := p.Lead.Sentences[0].Tokens[0]; tok.Glyph != "clock" || !tok.Figure {
		t.Errorf("the minutes token is %+v", tok)
	}
}

func TestReelCopyCoreYearVersus(t *testing.T) {
	for _, c := range []struct {
		name         string
		minutes, was int
		want         string
	}{
		{"more", 52340, 44130, "That's 8,210 more than in 2024."},
		{"fewer", 40000, 44130, "That's 4,130 fewer than in 2024."},
		{"one more", 44131, 44130, "That's about the same as in 2024."},
		{"just under 1%", 10099, 10000, "That's about the same as in 2024."},
		{"1% more", 10100, 10000, "That's 100 more than in 2024."},
		{"no last year", 52340, 0, ""},
	} {
		in := copyReel()
		in.Reel.Minutes, in.Reel.PriorMinutes = c.minutes, c.was
		if got := said(yearVersus(in, newThread(in))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReelCopyCoreYearDays(t *testing.T) {
	for _, c := range []struct {
		name           string
		minutes, daily int
		want           string
	}{
		{"days", 52340, 143, "It adds up to more than 36 days."},
		{"exact days", 2880, 8, "It adds up to 2 days."},
		{"under two days", 2879, 8, "You averaged 8 minutes a day."},
		{"one minute a day", 300, 1, "You averaged 1 minute a day."},
		{"nothing", 300, 0, ""},
	} {
		in := copyReel()
		in.Reel.Minutes, in.Reel.DailyMinutes = c.minutes, c.daily
		if got := said(yearDays(in)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReelCopyCoreYearBody(t *testing.T) {
	top := artistItem(1).Name
	in := copyReel()
	p, _ := copyYear(in, newThread(in))
	if got, want := sayOf(t, p.Body), "That's 8,210 more than in 2024. It adds up to more than 36 days. Pop came first, then Indie Rock and Jazz."; got != want {
		t.Errorf("body %q\nwant %q", got, want)
	}

	// Without last year or the days, the moods and who led have room.
	in = copyReel()
	in.Reel.Minutes, in.Reel.PriorMinutes, in.Reel.DailyMinutes = 2000, 0, 0
	p, _ = copyYear(in, newThread(in))
	want := "Pop came first, then Indie Rock and Jazz. Apple Music tagged your listening “party” and “chill”. " + top + " led the way, and leads all time too."
	if got := sayOf(t, p.Body); got != want {
		t.Errorf("body %q\nwant %q", got, want)
	}
	if led := p.Body.Sentences[2]; len(led.Tokens) != 1 || len(led.Tokens[0].Pics) != 1 || !led.Tokens[0].Pics[0].Round {
		t.Errorf("led the way: tokens %+v", led.Tokens)
	}

	// One genre, one mood, the artist without all time, then the playlist.
	in.Reel.Genres, in.Reel.Moods = in.Reel.Genres[:1], []string{"", "focus"}
	in.Reel.Artist.AllTime = false
	in.Summary.Charts = nil
	p, _ = copyYear(in, newThread(in))
	want = "Pop was your most played genre. Apple Music tagged your listening “focus”. " + top + " led the way."
	if got := sayOf(t, p.Body); got != want {
		t.Errorf("fewer facts: %q\nwant %q", got, want)
	}
	in.Reel.Genres, in.Reel.Moods = nil, nil
	p, _ = copyYear(in, newThread(in))
	want = top + " led the way. Replay 2025 has your top songs."
	if got := sayOf(t, p.Body); got != want {
		t.Errorf("with the playlist: %q\nwant %q", got, want)
	}
	if pl := p.Body.Sentences[1].Tokens[0]; len(pl.Pics) != 1 || pl.Pics[0].Round {
		t.Errorf("the playlist's cover: %+v", pl)
	}

	// Without genres in the reel, the summary's chart.
	in = copyReel()
	in.Reel.Genres = nil
	if got, want := said(yearGenres(in)), "Pop came first, then Indie Rock and Jazz."; got != want {
		t.Errorf("the summary's genres: %q, want %q", got, want)
	}
}

func TestReelCopyCoreYearWithoutMinutes(t *testing.T) {
	in := copyReel()
	in.Reel.Minutes, in.Reel.DailyMinutes = 0, 0
	p, ok := copyYear(in, newThread(in))
	if !ok || p.Lead.Count != nil {
		t.Fatalf("page %v, count %+v", ok, p.Lead.Count)
	}
	if got, want := sayOf(t, p.Lead), "Pop came first, then Indie Rock and Jazz."; got != want {
		t.Errorf("lead %q, want %q", got, want)
	}
	if n := len(p.Body.Sentences); n != yearBodyMax {
		t.Errorf("body of %d sentences: %q", n, p.Body.Plain())
	}
	in = reelInput{Reel: services.ReplayReel{Period: services.ReplayPeriod{Year: 2025}}}
	if _, ok := copyYear(in, newThread(in)); ok {
		t.Error("a year page with nothing to say")
	}
}

func TestReelCopyCoreArtistLead(t *testing.T) {
	name, last := artistItem(1).Name, artistItem(2).Name
	in := copyReel()
	p, ok := copyArtist(in, newThread(in))
	if !ok {
		t.Fatal("no artist page")
	}
	if p.Picture == nil || !p.Picture.Pic.Round || p.Item == nil || p.Item.ID != "ar1" || p.Wash == nil {
		t.Errorf("picture %+v, item %+v, wash %+v", p.Picture, p.Item, p.Wash)
	}
	again := &services.ReplayComparison{Year: 2025, PriorYear: 2024, Pairs: []services.ReplayPair{
		{Kind: services.ReplayArtists, This: services.ReplayEntry{Item: artistItem(1)}, Prior: services.ReplayEntry{Item: artistItem(1)}},
	}}
	other := &services.ReplayComparison{Year: 2025, PriorYear: 2022, Pairs: again.Pairs}
	for _, c := range []struct {
		name       string
		comparison *services.ReplayComparison
		want       string
	}{
		{"took over", in.Reel.Comparison, name + " took the top spot from " + last + "."},
		{"again", again, name + " came out on top again."},
		{"no comparison", nil, name + " was the artist you played most."},
		{"a comparison with another year", other, name + " was the artist you played most."},
	} {
		in := copyReel()
		in.Reel.Comparison = c.comparison
		p, _ := copyArtist(in, newThread(in))
		if got := sayOf(t, p.Lead); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	in.Reel.Artist = nil
	if _, ok := copyArtist(in, newThread(in)); ok {
		t.Error("an artist page without an artist")
	}
}

func TestReelCopyCoreArtistBody(t *testing.T) {
	in := copyReel()
	p, _ := copyArtist(in, newThread(in))
	if got, want := sayOf(t, p.Body), "You spent more than 68 hours with them. They've been a top artist of yours since 2021."; got != want {
		t.Errorf("body %q, want %q", got, want)
	}
	// Without the time or Apple's note, the count with the next artists.
	in.Reel.Artist.Entry.Minutes = 0
	in.Reel.Artist.Highlight, in.Reel.Artist.FirstYear = "", 0
	p, _ = copyArtist(in, newThread(in))
	if got := sayOf(t, p.Body); !strings.HasPrefix(got, "They came first of the 402 artists you played.") {
		t.Errorf("body %q", got)
	}
	count := p.Body.Sentences[0].Tokens[0]
	if count.Text != "402" || len(count.Pics) != 3 {
		t.Fatalf("count %+v", count)
	}
	for i, pic := range count.Pics {
		if pic.Src != artOf(artistItem(i+2), false) || !pic.Round {
			t.Errorf("next artist %d: %+v", i, pic)
		}
	}
	in.Reel.Artists, in.Summary.Artists = 1, 1
	if got := said(artistCount(in, newThread(in))); got != "" {
		t.Errorf("one artist: %q", got)
	}
}

func TestReelCopyCoreArtistTime(t *testing.T) {
	for _, c := range []struct {
		minutes int
		want    string
	}{
		{4120, "You spent more than 68 hours with them."},
		{4080, "You spent 68 hours with them."},
		{180, "You spent 3 hours with them."},
		{179, "You spent 179 minutes with them."},
		{1, "You spent 1 minute with them."},
		{0, ""},
	} {
		in := copyReel()
		in.Reel.Artist.Entry.Minutes = c.minutes
		s, ok := artistTime(newThread(in))
		if got := said(s, ok); got != c.want {
			t.Errorf("%d minutes: %q, want %q", c.minutes, got, c.want)
		}
		if ok && (s.Tokens[0].Emph != emAccent || s.Tokens[0].Glyph != "clock") {
			t.Errorf("%d minutes: the figure is %+v", c.minutes, s.Tokens[0])
		}
	}
}

func TestReelCopyCoreArtistNote(t *testing.T) {
	type set = func(a *services.ReplayReelArtist)
	for _, c := range []struct {
		name string
		set  set
		want string
	}{
		{"tier", func(a *services.ReplayReelArtist) { a.ListenerTop = 500; a.ListenerYears = []int{2025} }, "You were among their top 500 listeners."},
		{
			"tier years", func(a *services.ReplayReelArtist) { a.ListenerTop = 1000; a.ListenerYears = []int{2023, 2025} },
			"You were among their top 1,000 listeners in 2023 and 2025.",
		},
		{"loyalty", func(*services.ReplayReelArtist) {}, "They've been a top artist of yours since 2021."},
		{"loyalty without a year", func(a *services.ReplayReelArtist) { a.HighlightYear = 0 }, "You've played them since 2019."},
		{
			"throwback", func(a *services.ReplayReelArtist) {
				a.Highlight = services.ReplayHighlightThrowback
				a.HighlightYear = 2018
			},
			"They were last among your top artists in 2018.",
		},
		{
			"throwback without a year", func(a *services.ReplayReelArtist) {
				a.Highlight = services.ReplayHighlightThrowback
				a.HighlightYear = 0
			},
			"They're back among your top artists.",
		},
		{
			"discovery", func(a *services.ReplayReelArtist) {
				a.Highlight = services.ReplayHighlightDiscovery
				a.HighlightYear = 0
			},
			"You only started playing them this year.",
		},
		{
			"first played this year", func(a *services.ReplayReelArtist) { a.Highlight = ""; a.FirstYear = 2025 },
			"You only started playing them this year.",
		},
		{"since", func(a *services.ReplayReelArtist) { a.Highlight = "" }, "You've played them since 2019."},
		{"nothing", func(a *services.ReplayReelArtist) { a.Highlight, a.FirstYear = "", 0 }, ""},
	} {
		in := copyReel()
		c.set(in.Reel.Artist)
		if got := said(artistNote(newThread(in))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	// Last year's number one again: the lead says so, so a loyalty dated
	// last year, or a return, is not said again.
	again := &services.ReplayComparison{Year: 2025, PriorYear: 2024, Pairs: []services.ReplayPair{
		{Kind: services.ReplayArtists, This: services.ReplayEntry{Item: artistItem(1)}, Prior: services.ReplayEntry{Item: artistItem(1)}},
	}}
	for _, c := range []struct {
		name string
		set  set
		want string
	}{
		{"loyalty since last year", func(a *services.ReplayReelArtist) { a.HighlightYear = 2024 }, "You've played them since 2019."},
		{"loyalty from before", func(*services.ReplayReelArtist) {}, "They've been a top artist of yours since 2021."},
		{"loyalty since last year, first played last year", func(a *services.ReplayReelArtist) { a.HighlightYear, a.FirstYear = 2024, 2024 }, ""},
		{"a return", func(a *services.ReplayReelArtist) {
			a.Highlight = services.ReplayHighlightThrowback
			a.HighlightYear = 2018
		}, "You've played them since 2019."},
		{"a tier still", func(a *services.ReplayReelArtist) { a.ListenerTop = 100 }, "You were among their top 100 listeners."},
	} {
		in := copyReel()
		in.Reel.Comparison = again
		c.set(in.Reel.Artist)
		if got := said(artistNote(newThread(in))); got != c.want {
			t.Errorf("again, %s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReelCopyCoreArtistSong(t *testing.T) {
	in := copyReel()
	top := artistItem(1)
	// A chart of songs by others; the first three are the guess's choices.
	songs := chartOf(*in.Summary, services.ReplaySongs)
	songs.Entries = songs.Entries[:6]
	for i := range songs.Entries {
		songs.Entries[i].Item.Subtitle = "Someone Else"
		songs.Entries[i].Item.Song.ArtistID = "ar-other"
	}
	in.Reel.Song.Entry.Item = songs.Entries[0].Item
	if got := said(artistSong(in, newThread(in))); got != "" {
		t.Errorf("no song by them: %q", got)
	}
	// Credited by ID: the highest ranked of theirs.
	songs.Entries[4].Item.Song.ArtistID = top.ID
	songs.Entries[5].Item.Song.ArtistID = top.ID
	if got, want := said(artistSong(in, newThread(in))), "Of theirs, you played "+songs.Entries[4].Item.Name+" most."; got != want {
		t.Errorf("their song: %q, want %q", got, want)
	}
	// Credited by name alone.
	songs.Entries[3].Item.Subtitle = top.Name
	songs.Entries[3].Item.Song.ArtistID = ""
	if got, want := said(artistSong(in, newThread(in))), "Of theirs, you played "+songs.Entries[3].Item.Name+" most."; got != want {
		t.Errorf("by name: %q, want %q", got, want)
	}
	// Unsaid when it is one of the guess's choices, or the year's top song.
	songs.Entries[1].Item.Song.ArtistID = top.ID
	if got := said(artistSong(in, newThread(in))); got != "" {
		t.Errorf("a guess choice: %q", got)
	}
	songs.Entries[0].Item.Song.ArtistID = top.ID
	in.Reel.Song.Entry.Item = songs.Entries[0].Item
	if got := said(artistSong(in, newThread(in))); got != "" {
		t.Errorf("the top song: %q", got)
	}
	in.Summary = nil
	if got := said(artistSong(in, newThread(in))); got != "" {
		t.Errorf("no summary: %q", got)
	}
}

func TestReelCopyCoreThread(t *testing.T) {
	in := copyReel()
	th := newThread(in)
	if th.Year != 2025 || th.Prior != 2024 || th.Artist == nil || th.Song == nil || th.Album == nil {
		t.Fatalf("thread %+v", th)
	}
	if th.LastArtist == nil || th.LastArtist.ID != "ar2" || th.LastSong == nil || th.LastAlbum == nil || th.Again {
		t.Errorf("last year: %+v %+v %+v, again %v", th.LastArtist, th.LastSong, th.LastAlbum, th.Again)
	}
	// The album's top song is songItem(3); the year's is songItem(1).
	if th.AlbumSongIsTop {
		t.Error("the album's song is not the top song")
	}
	in.Reel.Album.TopSong = new(songItem(1))
	if !newThread(in).AlbumSongIsTop {
		t.Error("the album's song is the top song")
	}
	in.Reel.Song.Entry.Item.Subtitle = "Someone Else"
	in.Reel.Song.Entry.Item.Song.ArtistID = ""
	if newThread(in).SongByTop {
		t.Error("the top song is by someone else")
	}
	in.Reel.Song.Entry.Item.Song.ArtistID = "ar1"
	if !newThread(in).SongByTop {
		t.Error("the top song is by the top artist, credited by ID")
	}
	// A compilation is by no one, whatever its artist line says.
	in.Reel.Album.Entry.Item.Subtitle = artistItem(1).Name
	if !newThread(in).AlbumByTop {
		t.Error("the album is the top artist's by name")
	}
	in.Reel.Album.Entry.Item.Album.Compilation = true
	if newThread(in).AlbumByTop {
		t.Error("a compilation counted as the top artist's")
	}
}

func TestReelCopyCoreGuessState(t *testing.T) {
	in := copyReel()
	choices := guessChoices(in)
	if len(choices) != 3 {
		t.Fatalf("choices %d", len(choices))
	}
	ids := []string{choices[0].ID, choices[1].ID, choices[2].ID}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"so1", "so2", "so3"}) {
		t.Errorf("choices %v, want the chart's top three", ids)
	}
	if !slices.Equal(itemIDs(guessChoices(in)), itemIDs(choices)) {
		t.Error("the shuffle is not stable")
	}
	// The reel's top song is songItem(1): "so1".
	for guess, want := range map[string]guessState{"": guessSkip, "so1": guessRight, "so2": guessWrong} {
		in.Guess = guess
		th := newThread(in)
		if th.Guess != want {
			t.Errorf("guess %q: %d, want %d", guess, th.Guess, want)
		}
		if want == guessWrong && (th.Picked == nil || th.Picked.ID != guess) {
			t.Errorf("guess %q: picked %+v", guess, th.Picked)
		}
	}
	in.Summary = nil
	if th := newThread(in); th.Guess != guessNone {
		t.Errorf("no chart: guess %d", th.Guess)
	}
}

func itemIDs(items []services.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

// songsReel is the fixture year with a song chart of len(by) songs, so<n>
// by by[n-1] (its ID, and "Band <ID>" as its line): so1 is the top song,
// so1 to so3 are the guess's choices, and so3 is the top album's most
// played song, the album by its artist.
func songsReel(by ...string) reelInput {
	in := copyReel()
	songs := chartOf(*in.Summary, services.ReplaySongs)
	songs.Entries = songs.Entries[:len(by)]
	for i := range songs.Entries {
		it := &songs.Entries[i].Item
		it.Subtitle, it.Song.ArtistID = "Band "+by[i], by[i]
	}
	in.Reel.Song.Entry.Item = songs.Entries[0].Item
	top := songs.Entries[2].Item
	in.Reel.Album.TopSong = &top
	in.Reel.Album.Entry.Item.Subtitle, in.Reel.Album.Entry.Item.Album.ArtistID = top.Subtitle, top.Song.ArtistID
	return in
}

// songsOf are the deck's previews by page kind.
func songsOf(pages []reelPage) map[pageKind]string {
	out := map[pageKind]string{}
	for _, p := range pages {
		out[p.Kind] = p.Song
	}
	return out
}

func TestReelPagesSongs(t *testing.T) {
	all := []pageKind{pageWelcome, pageYear, pageArtist, pageMonths, pageGuess, pageSong, pageAlbum, pageMilestones, pageThree}
	noSummary := copyReel()
	noSummary.Summary = nil
	tests := []struct {
		name string
		in   reelInput
		edit func(in *reelInput)
		want []string // by page, in all's order ("-": not in the deck)
	}{
		{
			// The welcome takes the first artist with no page of their own
			// (ar7); the months' named leader (ar1) is heard, so the latest
			// month's (ar12); the milestones and the three new artists.
			name: "every open page a new artist",
			in:   songsReel("ar1", "ar2", "ar5", "ar1", "ar7", "ar8", "ar12", "ar9", "ar1", "ar4"),
			want: []string{"so5", "so5", "so4", "so7", "", "so1", "so3", "so2", "so6"},
		},
		{
			// The welcome skips the top artist (so4, so6) and the album's
			// (so5); the months find no unheard leader and take any new
			// artist; the three, with none left, the highest not played.
			name: "the pages with an artist of their own, and the fallback",
			in:   songsReel("ar1", "ar2", "ar5", "ar1", "ar5", "ar1", "ar9", "ar4"),
			want: []string{"so7", "so7", "so4", "so8", "", "so1", "so3", "so2", "so5"},
		},
		{
			// The top song is ar2's: the welcome skips ar2 too. The months,
			// with no unheard artist left, take the highest song not played.
			name: "the welcome skips the top song's artist",
			in:   songsReel("ar2", "ar4", "ar3", "ar1", "ar2", "ar6"),
			want: []string{"so6", "so6", "so4", "so5", "", "so1", "so3", "so2", ""},
		},
		{
			// The run's artist (ar6) opened the deck: the months take the
			// latest month's leader (ar12).
			name: "the months skip a heard leader",
			in:   songsReel("ar1", "ar2", "ar3", "ar1", "ar6", "ar12"),
			edit: func(in *reelInput) { in.Reel.Months, in.Reel.Run = monthTops(1, 1, 6, 6, 6, 1, 12), runOf(6, 2, 4) },
			want: []string{"so5", "so5", "so4", "so6", "", "so1", "so3", "so2", ""},
		},
		{
			name: "the months' named leader unheard",
			in:   songsReel("ar1", "ar2", "ar3", "ar1", "ar9", "ar6", "ar12"),
			edit: func(in *reelInput) { in.Reel.Months, in.Reel.Run = monthTops(1, 1, 6, 6, 6, 1, 12), runOf(6, 2, 4) },
			want: []string{"so5", "so5", "so4", "so6", "", "so1", "so3", "so2", "so7"},
		},
		{
			// Every song is the top artist's: the open pages before the
			// guess are silent, and after it take what is left.
			name: "nothing left: silent",
			in:   songsReel("ar1", "ar1", "ar1", "ar1"),
			want: []string{"", "", "so4", "", "", "so1", "so3", "so2", ""},
		},
		{
			// The album's song is the top song: it carries on from the
			// song page, the only song on two pages.
			name: "the album's song is the top song",
			in:   songsReel("ar1", "ar2", "ar3", "ar1", "ar5", "ar6"),
			edit: func(in *reelInput) { in.Reel.Album.TopSong = new(in.Reel.Song.Entry.Item) },
			want: []string{"so5", "so5", "so4", "so6", "", "so1", "so1", "so2", "so3"},
		},
		{
			name: "a chart song from the album",
			in:   songsReel("ar1", "ar2", "ar3", "ar1", "ar5", "ar8", "ar7"),
			edit: func(in *reelInput) {
				in.Reel.Album.TopSong = nil
				chartOf(*in.Summary, services.ReplaySongs).Entries[5].Item.Song.AlbumID = in.Reel.Album.Entry.Item.ID
			},
			want: []string{"so5", "so5", "so4", "so7", "", "so1", "so6", "so2", "so3"},
		},
		{
			name: "no summary",
			in:   noSummary,
			want: []string{"", "", "", "", "-", "so1", "so3", "", ""},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.in
			if tc.edit != nil {
				tc.edit(&in)
			}
			pages := reelPages(in)
			got := songsOf(pages)
			for i, k := range all {
				want := tc.want[i]
				s, ok := got[k]
				switch {
				case want == "-":
					if ok {
						t.Errorf("page %d is in the deck", k)
					}
				case !ok:
					t.Errorf("page %d left out: %v", k, kindsOf(pages))
				case s != want:
					t.Errorf("page %d plays %q, want %q", k, s, want)
				}
			}
		})
	}
}

// TestReelPagesSongsNeverGiveTheGuessAway holds for every arrangement of the
// chart's artists: no page before the guess plays the top song or one of
// the choices, and no song plays on two pages but the welcome's into the
// year and the top song's into the album.
func TestReelPagesSongsNeverGiveTheGuessAway(t *testing.T) {
	for seed := range 6 {
		var by []string
		for i := range 10 {
			by = append(by, fmt.Sprintf("ar%d", 1+(i*seed)%3))
		}
		in := songsReel(by...)
		pages := reelPages(in)
		choices := map[string]bool{}
		for _, it := range guessChoices(in) {
			choices[catalogID(it)] = true
		}
		guessed := false
		seen := map[string]pageKind{}
		for _, p := range pages {
			if p.Kind == pageGuess {
				guessed = true
				if p.Song != "" {
					t.Errorf("%v: the guess plays %q", by, p.Song)
				}
			}
			if !guessed && choices[p.Song] {
				t.Errorf("%v: page %d plays choice %q before the guess", by, p.Kind, p.Song)
			}
			carried := (seen[p.Song] == pageWelcome && p.Kind == pageYear) || (seen[p.Song] == pageSong && p.Kind == pageAlbum)
			if k, ok := seen[p.Song]; ok && p.Song != "" && !carried {
				t.Errorf("%v: %q plays on pages %d and %d", by, p.Song, k, p.Kind)
			}
			seen[p.Song] = p.Kind
		}
	}
}
