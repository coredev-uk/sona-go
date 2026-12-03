package replay

import (
	"strings"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
)

// The guess, the top song and the top album (reel_copy_song.go): made-up
// reels from the fixture year, with the names the sentences are checked
// against set here.

// songCopyIn is the fixture year with known names: Juniper Vale on top,
// "Glass Harbour" by Northern Rooms the top song (also first on the
// summary's song chart, so the guess agrees with the reel), and "Low
// Tide" by Willow Street the top album, its most played song "Paper
// Lanterns". Last year's number ones are the comparison's.
func songCopyIn() reelInput {
	s := yearSummary()
	in := reelInput{Reel: yearReel(), Summary: &s}
	in.Reel.Artist.Entry.Item.Name = "Juniper Vale"
	song := songItem(1)
	song.Name, song.Subtitle, song.Color = "Glass Harbour", "Northern Rooms", "#336699"
	in.Reel.Song.Entry.Item = song
	for i := range in.Summary.Charts {
		if in.Summary.Charts[i].Kind == services.ReplaySongs {
			in.Summary.Charts[i].Entries[0].Item = song
		}
	}
	album := albumItem(3)
	album.Name, album.Subtitle, album.Color = "Low Tide", "Willow Street", "#994433"
	in.Reel.Album.Entry.Item = album
	top := songItem(3)
	top.Name, top.Subtitle = "Paper Lanterns", "Willow Street"
	in.Reel.Album.TopSong = &top
	return in
}

// songEntry is the summary's song chart entry at index i.
func songEntry(in reelInput, i int) *services.ReplayEntry {
	return &chartOf(*in.Summary, services.ReplaySongs).Entries[i]
}

// priorOf is the comparison's prior number one of kind.
func priorOf(in reelInput, kind string) *services.Item {
	for i := range in.Reel.Comparison.Pairs {
		if p := &in.Reel.Comparison.Pairs[i]; p.Kind == kind {
			return &p.Prior.Item
		}
	}
	return nil
}

// saying is a page's read-out as one string.
func saying(t *testing.T, p reelPage) string {
	t.Helper()
	return marked(t, strings.Join(p.Say(), " "))
}

// readOut is a paragraph's read-out.
func readOut(t *testing.T, p paragraph) string {
	t.Helper()
	return marked(t, p.Plain())
}

// marked is s, failing when a token's marker survived into the read-out.
func marked(t *testing.T, s string) string {
	t.Helper()
	if strings.ContainsFunc(s, func(r rune) bool { return r == markClose || r >= markOpen && r < markOpen+maxTokens }) {
		t.Fatalf("markers left in %q", s)
	}
	return s
}

func TestReelCopySongGuess(t *testing.T) {
	in := songCopyIn()
	p, ok := copyGuess(in, newThread(in))
	if !ok {
		t.Fatal("guess left out")
	}
	if got, want := saying(t, p), "Which of these did you play most in 2025? Each of them is in your top three."; got != want {
		t.Errorf("guess = %q, want %q", got, want)
	}
	if p.Kind != pageGuess || len(p.Choices) != 3 || p.Song != "" || p.Picture != nil || p.Item != nil {
		t.Errorf("guess page = %+v", p)
	}

	for _, c := range []struct {
		name string
		edit func(in *reelInput)
	}{
		{"two songs on the chart", func(in *reelInput) {
			for i := range in.Summary.Charts {
				if in.Summary.Charts[i].Kind == services.ReplaySongs {
					in.Summary.Charts[i].Entries = in.Summary.Charts[i].Entries[:2]
				}
			}
		}},
		{"no summary", func(in *reelInput) { in.Summary = nil }},
		{"no top song", func(in *reelInput) { in.Reel.Song = nil }},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := songCopyIn()
			c.edit(&in)
			if p, ok := copyGuess(in, newThread(in)); ok {
				t.Errorf("guess kept: %q", saying(t, p))
			}
		})
	}
}

func TestReelCopySongAnswer(t *testing.T) {
	const top = "You played Glass Harbour 212 times, more than any of the other 1,511 songs in your year."
	second := songEntry(songCopyIn(), 1).Item
	for _, c := range []struct {
		name string
		edit func(in *reelInput)
		want string
	}{
		{"no pick", func(in *reelInput) {}, top},
		{"no guess page", func(in *reelInput) { in.Summary = nil; in.Guess = "so2" }, top},
		{"right", func(in *reelInput) { in.Guess = in.Reel.Song.Entry.Item.ID }, "You guessed right. " + top},
		{
			"wrong", func(in *reelInput) { in.Guess = second.ID },
			"You picked " + second.Name + ", which came in at number 2 with 205 plays. " + top,
		},
		{
			"wrong, one play", func(in *reelInput) { in.Guess = second.ID; songEntry(*in, 1).Plays = 1 },
			"You picked " + second.Name + ", which came in at number 2 with 1 play. " + top,
		},
		{
			"wrong, no plays", func(in *reelInput) { in.Guess = second.ID; songEntry(*in, 1).Plays = 0 },
			"You picked " + second.Name + ", which came in at number 2. " + top,
		},
		{"pick not among the choices", func(in *reelInput) { in.Guess = "so9" }, top},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := songCopyIn()
			c.edit(&in)
			p, ok := copySong(in, newThread(in))
			if !ok {
				t.Fatal("song left out")
			}
			if got := readOut(t, p.Lead); got != c.want {
				t.Errorf("lead = %q, want %q", got, c.want)
			}
		})
	}
}

func TestReelCopySongLead(t *testing.T) {
	noCount := func(in *reelInput) { in.Reel.Songs = 0; in.Summary.Songs = 0 }
	for _, c := range []struct {
		name string
		edit func(in *reelInput)
		want string
	}{
		{"plays and count", func(*reelInput) {}, "You played Glass Harbour 212 times, more than any of the other 1,511 songs in your year."},
		{"one play", func(in *reelInput) { in.Reel.Song.Entry.Plays = 1 }, "You played Glass Harbour 1 time, more than any of the other 1,511 songs in your year."},
		{"two songs", func(in *reelInput) { in.Reel.Songs = 2 }, "You played Glass Harbour 212 times, more than any of the other 1 song in your year."},
		{"no count", noCount, "You played Glass Harbour 212 times in 2025, more than any other song."},
		{"no plays", func(in *reelInput) { in.Reel.Song.Entry.Plays = 0 }, "Of the 1,512 songs you played, Glass Harbour came first."},
		{"neither", func(in *reelInput) { noCount(in); in.Reel.Song.Entry.Plays = 0 }, "Glass Harbour was your top song of 2025."},
	} {
		in := songCopyIn()
		c.edit(&in)
		p, _ := copySong(in, newThread(in))
		if got := readOut(t, p.Lead); got != c.want {
			t.Errorf("%s: lead = %q, want %q", c.name, got, c.want)
		}
	}

	in := songCopyIn()
	p, _ := copySong(in, newThread(in))
	toks := p.Lead.Sentences[0].Tokens
	if len(toks) != 3 || toks[1].Emph != emAccent || toks[1].Glyph != "play" || !toks[1].Figure || toks[1].Text != "212" {
		t.Fatalf("lead tokens = %+v", toks)
	}
	// The other songs carry the next three's pictures, never the top one's.
	if others := toks[2]; others.Text != "1,511" || len(others.Pics) != 3 || others.Pics[0].Src != artOf(songEntry(in, 1).Item, false) || others.Glyph != "" {
		t.Errorf("the other songs = %+v", others)
	}
}

func TestReelCopySongBody(t *testing.T) {
	const (
		peak   = "You played it most in July."
		byLine = "It's by Northern Rooms."
		byTop  = "It's by Juniper Vale, the artist you played most this year."
		again  = "It was your most played song in 2024 too, two years running."
	)
	first := time.Date(2025, time.March, 4, 9, 0, 0, 0, time.Local)
	last := priorOf(songCopyIn(), services.ReplaySongs).Name
	tookOver := "In 2024 that spot belonged to " + last + "."
	noComparison := func(in *reelInput) { in.Reel.Comparison = nil }
	for _, c := range []struct {
		name string
		edit func(in *reelInput)
		want []string
	}{
		{"fixture", func(in *reelInput) {}, []string{byLine, peak, tookOver}},
		{
			"the same song again", func(in *reelInput) { *priorOf(*in, services.ReplaySongs) = in.Reel.Song.Entry.Item },
			[]string{byLine, peak, again},
		},
		{"by the top artist", func(in *reelInput) {
			noComparison(in)
			in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale"
		}, []string{byTop, peak}},
		{"first played and peak", func(in *reelInput) {
			noComparison(in)
			in.Reel.Song.Entry.FirstPlayed = first.UnixMilli()
		}, []string{byLine, "You first played it this year on " + dayText(first) + ", and played it most in July."}},
		{"first played only", func(in *reelInput) {
			noComparison(in)
			in.Reel.Song.Entry.FirstPlayed = first.UnixMilli()
			in.Reel.Song.PeakMonth = 0
		}, []string{byLine, "You first played it this year on " + dayText(first) + "."}},
		{"first played outside the year", func(in *reelInput) {
			noComparison(in)
			in.Reel.Song.Entry.FirstPlayed = first.AddDate(-1, 0, 0).UnixMilli()
			in.Reel.Song.PeakMonth = 0
		}, []string{byLine}},
		{"nothing more", func(in *reelInput) {
			noComparison(in)
			in.Reel.Song.PeakMonth = 0
			in.Reel.Song.Entry.Item.Subtitle = ""
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := songCopyIn()
			c.edit(&in)
			p, ok := copySong(in, newThread(in))
			if !ok {
				t.Fatal("song left out")
			}
			if got, want := readOut(t, p.Body), strings.Join(c.want, " "); got != want {
				t.Errorf("body = %q\n want %q", got, want)
			}
		})
	}
}

func TestReelCopySongPage(t *testing.T) {
	in := songCopyIn()
	p, ok := copySong(in, newThread(in))
	if !ok {
		t.Fatal("song left out")
	}
	song := in.Reel.Song.Entry.Item
	if p.Kind != pageSong || p.Accent != "#336699" || p.Item == nil || p.Item.ID != song.ID ||
		p.Wash == nil || p.Picture == nil || p.Picture.Pic.Src != song.Art.Large || p.Picture.Pic.Round {
		t.Errorf("song page = %+v", p)
	}
	for name, edit := range map[string]func(in *reelInput){
		"no top song":  func(in *reelInput) { in.Reel.Song = nil },
		"without name": func(in *reelInput) { in.Reel.Song.Entry.Item.Name = "" },
	} {
		in := songCopyIn()
		edit(&in)
		if p, ok := copySong(in, newThread(in)); ok {
			t.Errorf("%s: song kept: %q", name, saying(t, p))
		}
	}
}

func TestReelCopySongAlbumLead(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(in *reelInput)
		want string
	}{
		{"out of many", func(in *reelInput) {}, "Of the 118 albums you played, you spent the most time with Low Tide by Willow Street."},
		{
			"count from the summary", func(in *reelInput) { in.Reel.Albums = 0; in.Summary.Albums = 2 },
			"Of the 2 albums you played, you spent the most time with Low Tide by Willow Street.",
		},
		{"one album", func(in *reelInput) { in.Reel.Albums = 1; in.Summary = nil }, "You spent more time with Low Tide by Willow Street than with any other album."},
		{"no count", func(in *reelInput) { in.Reel.Albums = 0; in.Summary.Albums = 0 }, "You spent more time with Low Tide by Willow Street than with any other album."},
		{"no artist line", func(in *reelInput) { in.Reel.Album.Entry.Item.Subtitle = "" }, "Of the 118 albums you played, you spent the most time with Low Tide."},
		{
			"no artist line, no count", func(in *reelInput) { in.Reel.Album.Entry.Item.Subtitle = ""; in.Reel.Albums = 0; in.Summary.Albums = 0 },
			"You spent more time with Low Tide than with any other album.",
		},
		{
			"by the top artist", func(in *reelInput) { in.Reel.Album.Entry.Item.Subtitle = "Juniper Vale" },
			"Of the 118 albums you played, you spent the most time with Low Tide by Juniper Vale.",
		},
		{
			"a compilation", func(in *reelInput) {
				in.Reel.Album.Entry.Item.Subtitle = "Various Artists"
				in.Reel.Album.Entry.Item.Album.Compilation = true
			},
			"Of the 118 albums you played, you spent the most time with the compilation Low Tide.",
		},
		{
			"a compilation under the top artist's name", func(in *reelInput) {
				in.Reel.Album.Entry.Item.Subtitle = "Juniper Vale"
				in.Reel.Album.Entry.Item.Album.Compilation = true
			},
			"Of the 118 albums you played, you spent the most time with the compilation Low Tide.",
		},
		{
			"a compilation, one album", func(in *reelInput) {
				in.Reel.Albums, in.Summary = 1, nil
				in.Reel.Album.Entry.Item.Album.Compilation = true
			},
			"You spent more time with the compilation Low Tide than with any other album.",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := songCopyIn()
			c.edit(&in)
			p, ok := copyAlbum(in, newThread(in))
			if !ok {
				t.Fatal("album left out")
			}
			if got := readOut(t, p.Lead); got != c.want {
				t.Errorf("lead = %q, want %q", got, c.want)
			}
		})
	}
}

func TestReelCopySongAlbumTime(t *testing.T) {
	for _, c := range []struct {
		minutes int
		want    string
	}{
		{1, "It ran for 1 minute of your year."},
		{150, "It ran for 150 minutes of your year."},
		{179, "It ran for 179 minutes of your year."},
		{180, "It ran for exactly 3 hours of your year, 180 minutes."},
		{2400, "It ran for exactly 40 hours of your year, 2,400 minutes."},
		{2410, "It ran for more than 40 hours of your year, 2,410 minutes in all."},
		{0, ""},
	} {
		in := songCopyIn()
		in.Reel.Album.Entry.Minutes = c.minutes
		s, ok := albumTime(newThread(in))
		got := ""
		if ok {
			got = readOut(t, para(s))
		}
		if got != c.want {
			t.Errorf("%d minutes = %q, want %q", c.minutes, got, c.want)
		}
		if ok {
			if tok := s.Tokens[0]; tok.Emph != emAccent || tok.Glyph != "clock" {
				t.Errorf("%d minutes: the figure = %+v", c.minutes, tok)
			}
		}
	}
}

func TestReelCopySongAlbumBody(t *testing.T) {
	const (
		mins     = "It ran for exactly 40 hours of your year, 2,400 minutes."
		onRepeat = "On it, you played Paper Lanterns most."
		isTop    = "It holds Glass Harbour, the song you played most all year."
		likeSong = "Your most played song came from them too."
		alsoTop  = "They're also the artist you played most this year."
		again    = "You spent the most time with it in 2024 as well."
	)
	last := priorOf(songCopyIn(), services.ReplayAlbums).Name
	tookOver := last + " held that spot in 2024."
	noComparison := func(in *reelInput) { in.Reel.Comparison = nil }
	topSongIsTop := func(in *reelInput) {
		s := in.Reel.Song.Entry.Item
		in.Reel.Album.TopSong = &s
	}
	byJuniper := func(in *reelInput) { in.Reel.Album.Entry.Item.Subtitle = "Juniper Vale" }
	for _, c := range []struct {
		name string
		edit func(in *reelInput)
		want []string
	}{
		{"fixture", func(in *reelInput) {}, []string{mins, onRepeat, tookOver}},
		{"its song is the top song", topSongIsTop, []string{mins, isTop, tookOver}},
		{
			"the same album again", func(in *reelInput) { *priorOf(*in, services.ReplayAlbums) = in.Reel.Album.Entry.Item },
			[]string{mins, onRepeat, again},
		},
		{"by the top artist", func(in *reelInput) { noComparison(in); byJuniper(in) }, []string{mins, onRepeat, alsoTop}},
		{"by the top artist, like the top song", func(in *reelInput) {
			noComparison(in)
			byJuniper(in)
			in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale"
		}, []string{mins, onRepeat, likeSong}},
		{"by the top artist, with the top song", func(in *reelInput) {
			noComparison(in)
			byJuniper(in)
			in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale"
			topSongIsTop(in)
		}, []string{mins, isTop}},
		{"no comparison", noComparison, []string{mins, onRepeat}},
		{"no minutes", func(in *reelInput) { in.Reel.Album.Entry.Minutes = 0 }, []string{onRepeat, tookOver}},
		{"no top song", func(in *reelInput) { noComparison(in); in.Reel.Album.TopSong = nil }, []string{mins}},
		{"top song without a name", func(in *reelInput) { noComparison(in); in.Reel.Album.TopSong.Name = "" }, []string{mins}},
		{"three at most", func(in *reelInput) { byJuniper(in) }, []string{mins, onRepeat, tookOver}},
		{"nothing more", func(in *reelInput) {
			noComparison(in)
			in.Reel.Album.Entry.Minutes = 0
			in.Reel.Album.TopSong = nil
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := songCopyIn()
			c.edit(&in)
			p, ok := copyAlbum(in, newThread(in))
			if !ok {
				t.Fatal("album left out")
			}
			if got, want := readOut(t, p.Body), strings.Join(c.want, " "); got != want {
				t.Errorf("body = %q\n want %q", got, want)
			}
		})
	}
}

func TestReelCopySongAlbumPage(t *testing.T) {
	in := songCopyIn()
	in.Reel.Album.Entry.Item.Album.Motion = "https://example.com/motion.m3u8"
	p, ok := copyAlbum(in, newThread(in))
	if !ok {
		t.Fatal("album left out")
	}
	album := in.Reel.Album.Entry.Item
	if p.Kind != pageAlbum || p.Accent != "#994433" || p.Item == nil || p.Item.ID != album.ID || p.Wash == nil ||
		p.Picture == nil || p.Picture.Pic.Src != album.Art.Large || p.Picture.Motion != "https://example.com/motion.m3u8" {
		t.Errorf("album page = %+v", p)
	}
	if got := saying(t, p); !strings.HasPrefix(got, "Of the 118 albums you played") {
		t.Errorf("read-out = %q", got)
	}

	for name, edit := range map[string]func(in *reelInput){
		"no top album": func(in *reelInput) { in.Reel.Album = nil },
		"without name": func(in *reelInput) { in.Reel.Album.Entry.Item.Name = "" },
	} {
		in := songCopyIn()
		edit(&in)
		if p, ok := copyAlbum(in, newThread(in)); ok {
			t.Errorf("%s: album kept: %q", name, saying(t, p))
		}
	}
}
