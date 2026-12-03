package replay

import (
	"slices"
	"strings"
	"testing"

	"github.com/coredev-uk/sona-go/internal/services"
)

// The welcome, the year and the top artist (reel_copy.go), and the deck
// they are assembled into: made-up reels from the fixture library.

// copyReel is the fixture year with its summary.
func copyReel() reelInput {
	s := yearSummary()
	return reelInput{Reel: yearReel(), Summary: &s}
}

// pageOf is the deck's page of kind k, failing when it is not there.
func pageOf(t *testing.T, pages []reelPage, k pageKind) reelPage {
	t.Helper()
	for _, p := range pages {
		if p.Kind == k {
			return p
		}
	}
	t.Fatalf("no page %d in %v", k, kindsOf(pages))
	return reelPage{}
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
	cases := []struct {
		name         string
		minutes, was int
		want         string
	}{
		{"more", 52340, 44130, "In 2025 you listened to 52,340 minutes of music, 8,210 more than in 2024."},
		{"fewer", 40000, 44130, "In 2025 you listened to 40,000 minutes of music, 4,130 fewer than in 2024."},
		{"one more", 44131, 44130, "In 2025 you listened to 44,131 minutes of music, about as much as in 2024."},
		{"just under 1%", 10099, 10000, "In 2025 you listened to 10,099 minutes of music, about as much as in 2024."},
		{"1% more", 10100, 10000, "In 2025 you listened to 10,100 minutes of music, 100 more than in 2024."},
		{"same", 500, 500, "In 2025 you listened to 500 minutes of music, about as much as in 2024."},
		{"no last year", 52340, 0, "In 2025 you listened to 52,340 minutes of music."},
		{"one minute", 1, 0, "In 2025 you listened to 1 minute of music."},
	}
	for _, c := range cases {
		in := copyReel()
		in.Reel.Minutes, in.Reel.PriorMinutes = c.minutes, c.was
		p, ok := copyYear(in, newThread(in))
		if !ok {
			t.Fatalf("%s: no page", c.name)
		}
		if got := sayOf(t, p.Lead); got != c.want {
			t.Errorf("%s: lead %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReelCopyCoreYearCount(t *testing.T) {
	in := copyReel()
	p, _ := copyYear(in, newThread(in))
	if p.Lead.Count == nil || p.Lead.Count.To != 52340 {
		t.Fatalf("count = %+v", p.Lead.Count)
	}
	if got := (paragraph{Sentences: p.Lead.Count.At(52340)}).Plain(); got != p.Lead.Plain() {
		t.Errorf("At(To) = %q, want the lead %q", got, p.Lead.Plain())
	}
	// The count's steps keep the final difference and plural by the step.
	if got, want := (paragraph{Sentences: p.Lead.Count.At(1)}).Plain(), "In 2025 you listened to 1 minute of music, 8,210 more than in 2024."; got != want {
		t.Errorf("At(1) = %q, want %q", got, want)
	}
	if tok := p.Lead.Sentences[0].Tokens[0]; tok.Glyph != "clock" || !tok.Figure {
		t.Errorf("the minutes token is %+v", tok)
	}
}

func TestReelCopyCoreYearDays(t *testing.T) {
	cases := []struct {
		name           string
		minutes, daily int
		want           string
	}{
		{"days and a day", 52340, 143, "That's more than 36 days of music, 143 minutes on an average day."},
		{"exact days", 2880, 8, "That's 2 days of music, 8 minutes on an average day."},
		{"days alone", 4000, 0, "That's more than 2 days of music."},
		{"exact days alone", 4320, 0, "That's 3 days of music."},
		{"under two days", 2879, 8, "You listened to 8 minutes on an average day."},
		{"one minute a day", 300, 1, "You listened to 1 minute on an average day."},
		{"nothing", 300, 0, ""},
	}
	for _, c := range cases {
		in := copyReel()
		in.Reel.Minutes, in.Reel.DailyMinutes = c.minutes, c.daily
		if got := said(yearDays(in, newThread(in))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReelCopyCoreYearBody(t *testing.T) {
	in := copyReel()
	top := artistItem(1).Name
	p, _ := copyYear(in, newThread(in))
	// Three at most: the playlist has no room.
	want := "That's more than 36 days of music, 143 minutes on an average day." +
		" " + top + " led the way, and is your most played artist of all time as well." +
		" You played Pop most, then Indie Rock and Jazz, and Apple Music tagged your listening “party” and “chill” most often."
	if got := sayOf(t, p.Body); got != want {
		t.Errorf("body %q\nwant %q", got, want)
	}
	// The artist's picture is inline, and silent.
	led := p.Body.Sentences[1]
	if len(led.Tokens) != 1 || len(led.Tokens[0].Pics) != 1 || !led.Tokens[0].Pics[0].Round {
		t.Errorf("led the way: tokens %+v", led.Tokens)
	}

	in = copyReel()
	in.Reel.Artist.AllTime = false
	in.Reel.Genres = in.Reel.Genres[:1]
	in.Reel.Moods = []string{"", "focus"}
	in.Reel.Playlist, in.Summary.Playlist = nil, nil
	p, _ = copyYear(in, newThread(in))
	want = "That's more than 36 days of music, 143 minutes on an average day. " + top + " led the way." +
		" You played Pop more than any other genre, and Apple Music tagged your listening “focus” most often."
	if got := sayOf(t, p.Body); got != want {
		t.Errorf("fewer facts: %q\nwant %q", got, want)
	}

	// Without the days, the playlist has room, with its cover.
	in = copyReel()
	in.Reel.Minutes, in.Reel.DailyMinutes = 2000, 0
	in.Reel.Moods = nil
	p, _ = copyYear(in, newThread(in))
	want = top + " led the way, and is your most played artist of all time as well." +
		" You played Pop most, then Indie Rock and Jazz. Replay 2025 holds the songs you played most in 2025."
	if got := sayOf(t, p.Body); got != want {
		t.Errorf("with the playlist: %q\nwant %q", got, want)
	}
	if pl := p.Body.Sentences[2].Tokens[0]; len(pl.Pics) != 1 || pl.Pics[0].Round {
		t.Errorf("the playlist's cover: %+v", pl)
	}

	// Without genres in the reel, the summary's chart; moods alone.
	in = copyReel()
	in.Reel.Genres, in.Reel.Artist = nil, nil
	p, _ = copyYear(in, newThread(in))
	if got := sayOf(t, p.Body); strings.Contains(got, "led the way") || !strings.Contains(got, "You played Pop most, then Indie Rock and Jazz, and Apple Music") {
		t.Errorf("no artist, the summary's genres: %q", got)
	}
	in = copyReel()
	in.Reel.Genres, in.Summary.Charts = nil, nil
	s, ok := yearSound(in, newThread(in))
	if got, want := said(s, ok), "Apple Music tagged your listening “party” and “chill” most often."; got != want {
		t.Errorf("moods alone: %q, want %q", got, want)
	}
	in.Reel.Moods = []string{"chill"}
	s, ok = yearSound(in, newThread(in))
	if got, want := said(s, ok), "Apple Music tagged your listening “chill” most often."; got != want {
		t.Errorf("one mood: %q, want %q", got, want)
	}
	in.Reel.Moods = nil
	if _, ok := yearSound(in, newThread(in)); ok {
		t.Error("a sound sentence with nothing to say")
	}
}

func TestReelCopyCoreYearWithoutMinutes(t *testing.T) {
	in := copyReel()
	in.Reel.Minutes, in.Reel.DailyMinutes = 0, 0
	p, ok := copyYear(in, newThread(in))
	if !ok || p.Lead.Count != nil {
		t.Fatalf("page %v, count %+v", ok, p.Lead.Count)
	}
	if got, want := sayOf(t, p.Lead), artistItem(1).Name+" led the way, and is your most played artist of all time as well."; got != want {
		t.Errorf("lead %q, want %q", got, want)
	}
	if n := len(p.Body.Sentences); n != 2 {
		t.Errorf("body of %d sentences: %q", n, p.Body.Plain())
	}
	in = reelInput{Reel: services.ReplayReel{Period: services.ReplayPeriod{Year: 2025}}}
	if _, ok := copyYear(in, newThread(in)); ok {
		t.Error("a year page with nothing to say")
	}
}

func TestReelCopyCoreArtistLead(t *testing.T) {
	name, last := artistItem(1).Name, artistItem(2).Name
	// The fixture's comparison: 2024's number one was another artist.
	in := copyReel()
	p, ok := copyArtist(in, newThread(in))
	if !ok {
		t.Fatal("no artist page")
	}
	if got, want := sayOf(t, p.Lead), name+" took the top spot from "+last+", out of the 402 artists you played."; got != want {
		t.Errorf("lead %q, want %q", got, want)
	}
	toks := p.Lead.Sentences[0].Tokens
	if len(toks) != 3 || toks[2].Text != "402" || len(toks[2].Pics) != 3 || len(toks[1].Pics) != 1 {
		t.Fatalf("tokens %+v", toks)
	}
	for i, pic := range toks[2].Pics {
		if pic.Src != artOf(artistItem(i+2), false) || !pic.Round {
			t.Errorf("next artist %d: %+v", i, pic)
		}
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
		artists    int
		summary    bool
		want       string
	}{
		{"no comparison", nil, 402, true, name + " came out on top of the 402 artists you played."},
		{"again", again, 402, true, name + " came out on top again, this time of the 402 artists you played."},
		{"a comparison with another year", other, 402, true, name + " came out on top of the 402 artists you played."},
		{"one artist", nil, 1, true, name + " was your top artist of 2025."},
		{"one artist, again", again, 1, true, name + " stayed at the top for a second year."},
		{"one artist, took over", in.Reel.Comparison, 1, true, name + " took the top spot from " + last + "."},
		{"two artists, no summary", nil, 2, false, name + " came out on top of the 2 artists you played."},
	} {
		in := copyReel()
		in.Reel.Comparison, in.Reel.Artists, in.Summary.Artists = c.comparison, c.artists, c.artists
		if !c.summary {
			in.Summary = nil
		}
		p, _ := copyArtist(in, newThread(in))
		if got := sayOf(t, p.Lead); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if !c.summary {
			if pics := p.Lead.Sentences[0].Tokens[1].Pics; len(pics) != 0 {
				t.Errorf("pictures without a chart: %+v", pics)
			}
		}
	}

	in.Reel.Artist = nil
	if _, ok := copyArtist(in, newThread(in)); ok {
		t.Error("an artist page without an artist")
	}
}

func TestReelCopyCoreArtistTime(t *testing.T) {
	for _, c := range []struct {
		minutes int
		want    string
	}{
		{4120, "You kept their music on for more than 68 hours, 4,120 minutes in all."},
		{4080, "You kept their music on for exactly 68 hours, 4,080 minutes."},
		{180, "You kept their music on for exactly 3 hours, 180 minutes."},
		{179, "You kept their music on for 179 minutes."},
		{1, "You kept their music on for 1 minute."},
		{0, ""},
	} {
		in := copyReel()
		in.Reel.Artist.Entry.Minutes = c.minutes
		th := newThread(in)
		s, ok := artistTime(in, th)
		if got := said(s, ok); got != c.want {
			t.Errorf("%d minutes: %q, want %q", c.minutes, got, c.want)
		}
		if ok && (s.Tokens[0].Emph != emAccent || s.Tokens[0].Glyph != "clock") {
			t.Errorf("%d minutes: the figure is %+v", c.minutes, s.Tokens[0])
		}
	}
}

func TestReelCopyCoreArtistNote(t *testing.T) {
	cases := []struct {
		name string
		set  func(a *services.ReplayReelArtist)
		want string
	}{
		{"tier", func(a *services.ReplayReelArtist) { a.ListenerTop = 500; a.ListenerYears = []int{2025} }, "Apple Music counts you among their top 500 listeners."},
		{
			"tier years", func(a *services.ReplayReelArtist) { a.ListenerTop = 1000; a.ListenerYears = []int{2023, 2025} },
			"Apple Music counts you among their top 1,000 listeners in 2023 and 2025.",
		},
		{"loyalty", func(*services.ReplayReelArtist) {}, "They've been one of your top artists since 2021."},
		{"loyalty without a year", func(a *services.ReplayReelArtist) { a.HighlightYear = 0 }, "You've been playing them since 2019."},
		{
			"throwback", func(a *services.ReplayReelArtist) {
				a.Highlight = services.ReplayHighlightThrowback
				a.HighlightYear = 2018
			},
			"They're back among your top artists for the first time since 2018.",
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
		{"since", func(a *services.ReplayReelArtist) { a.Highlight = "" }, "You've been playing them since 2019."},
		{"nothing", func(a *services.ReplayReelArtist) { a.Highlight, a.FirstYear = "", 0 }, ""},
	}
	for _, c := range cases {
		in := copyReel()
		c.set(in.Reel.Artist)
		if got := said(artistNote(in, newThread(in))); got != c.want {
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
		set  func(a *services.ReplayReelArtist)
		want string
	}{
		{"loyalty since last year", func(a *services.ReplayReelArtist) { a.HighlightYear = 2024 }, "You've been playing them since 2019."},
		{"loyalty from before", func(*services.ReplayReelArtist) {}, "They've been one of your top artists since 2021."},
		{"loyalty since last year, first played last year", func(a *services.ReplayReelArtist) { a.HighlightYear, a.FirstYear = 2024, 2024 }, ""},
		{"a return", func(a *services.ReplayReelArtist) {
			a.Highlight = services.ReplayHighlightThrowback
			a.HighlightYear = 2018
		}, "You've been playing them since 2019."},
		{"a tier still", func(a *services.ReplayReelArtist) { a.ListenerTop = 100 }, "Apple Music counts you among their top 100 listeners."},
	} {
		in := copyReel()
		in.Reel.Comparison = again
		c.set(in.Reel.Artist)
		if got := said(artistNote(in, newThread(in))); got != c.want {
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
	if got, want := said(artistSong(in, newThread(in))), "Of their songs, you played "+songs.Entries[4].Item.Name+" most."; got != want {
		t.Errorf("their song: %q, want %q", got, want)
	}
	// Credited by name alone.
	songs.Entries[3].Item.Subtitle = top.Name
	songs.Entries[3].Item.Song.ArtistID = ""
	if got, want := said(artistSong(in, newThread(in))), "Of their songs, you played "+songs.Entries[3].Item.Name+" most."; got != want {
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
	if th.LastArtist == nil || th.LastArtist.ID != "ar2" || th.LastSong == nil || th.LastAlbum == nil {
		t.Errorf("last year: %+v %+v %+v", th.LastArtist, th.LastSong, th.LastAlbum)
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
}

func TestReelCopyCoreGuessState(t *testing.T) {
	in := copyReel()
	choices := guessChoices(in)
	if len(choices) != 3 {
		t.Fatalf("choices %d", len(choices))
	}
	top3 := []string{"so1", "so2", "so3"}
	ids := []string{choices[0].ID, choices[1].ID, choices[2].ID}
	slices.Sort(ids)
	if !slices.Equal(ids, top3) {
		t.Errorf("choices %v, want the chart's top three", ids)
	}
	if !slices.Equal(kindIDs(guessChoices(in)), kindIDs(choices)) {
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

func kindIDs(items []services.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func TestReelPagesSongs(t *testing.T) {
	in := copyReel()
	pages := reelPages(in)
	heard := map[string]pageKind{}
	choices := map[string]bool{}
	for _, it := range guessChoices(in) {
		choices[catalogID(it)] = true
	}
	guessed := false
	for _, p := range pages {
		switch p.Kind {
		case pageGuess:
			guessed = true
			if p.Song != "" {
				t.Errorf("the guess plays %q", p.Song)
			}
			continue
		case pageSong:
			if p.Song != catalogID(in.Reel.Song.Entry.Item) {
				t.Errorf("the song page plays %q", p.Song)
			}
		case pageAlbum:
			if p.Song != catalogID(*in.Reel.Album.TopSong) {
				t.Errorf("the album page plays %q", p.Song)
			}
		}
		if p.Song == "" {
			continue
		}
		if !guessed && choices[p.Song] && slices.Contains(kindsOf(pages), pageGuess) {
			t.Errorf("page %d plays guess choice %q before the guess", p.Kind, p.Song)
		}
		if k, ok := heard[p.Song]; ok && (k != pageWelcome || p.Kind != pageYear) {
			t.Errorf("%q heard on pages %d and %d", p.Song, k, p.Kind)
		}
		heard[p.Song] = p.Kind
	}
	if w, y := pages[0], pages[1]; w.Song == "" || w.Song != y.Song {
		t.Errorf("welcome %q and year %q share one preview", w.Song, y.Song)
	}
}
