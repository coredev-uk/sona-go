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
	if got, want := saying(t, p), "Which of these did you play most in 2025?"; got != want {
		t.Errorf("guess = %q, want %q", got, want)
	}
	if p.Kind != pageGuess || len(p.Choices) != 3 || len(p.Body.Sentences) != 0 || p.Picture != nil || p.Item != nil {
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

func TestReelCopySongLead(t *testing.T) {
	const plain = "Your most played song was Glass Harbour by Northern Rooms."
	second := songEntry(songCopyIn(), 1).Item
	for _, c := range []struct {
		name string
		edit func(in *reelInput)
		want string
	}{
		{"no pick", func(in *reelInput) {}, plain},
		{"no guess page", func(in *reelInput) { in.Summary = nil; in.Guess = "so2" }, plain},
		{"right", func(in *reelInput) { in.Guess = in.Reel.Song.Entry.Item.ID }, "You guessed right: Glass Harbour by Northern Rooms."},
		{"wrong", func(in *reelInput) { in.Guess = second.ID }, "It was Glass Harbour, not " + second.Name + "."},
		{"pick not among the choices", func(in *reelInput) { in.Guess = "so9" }, plain},
		{"by the top artist", func(in *reelInput) { in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale" }, "Your most played song was Glass Harbour."},
		{"right, by the top artist", func(in *reelInput) {
			in.Guess = in.Reel.Song.Entry.Item.ID
			in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale"
		}, "You guessed right: Glass Harbour."},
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

func TestReelCopySongBody(t *testing.T) {
	const (
		plays  = "You played it 212 times."
		peak   = "You played it most in July."
		byLine = "It's by Northern Rooms."
		byTop  = "It's by Juniper Vale too."
		again  = "It was number one in 2024 too."
	)
	first := time.Date(2025, time.March, 4, 9, 0, 0, 0, time.Local)
	tookOver := priorOf(songCopyIn(), services.ReplaySongs).Name + " held that spot in 2024."
	second := songEntry(songCopyIn(), 1).Item
	for _, c := range []struct {
		name string
		edit func(in *reelInput)
		want []string
	}{
		{"fixture", func(in *reelInput) {}, []string{plays, peak}},
		{"one play", func(in *reelInput) { in.Reel.Song.Entry.Plays = 1 }, []string{"You played it 1 time.", peak}},
		{"the same song again", func(in *reelInput) { *priorOf(*in, services.ReplaySongs) = in.Reel.Song.Entry.Item }, []string{plays, again}},
		{"by the top artist", func(in *reelInput) { in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale" }, []string{plays, byTop}},
		{
			"first played and peak", func(in *reelInput) { in.Reel.Song.Entry.FirstPlayed = first.UnixMilli() },
			[]string{plays, "You first played it this year on " + dayText(first) + ", most in July."},
		},
		{"first played only", func(in *reelInput) {
			in.Reel.Song.Entry.FirstPlayed = first.UnixMilli()
			in.Reel.Song.PeakMonth = 0
		}, []string{plays, "You first played it this year on " + dayText(first) + "."}},
		{"first played outside the year", func(in *reelInput) {
			in.Reel.Song.Entry.FirstPlayed = first.AddDate(-1, 0, 0).UnixMilli()
			in.Reel.Song.PeakMonth = 0
		}, []string{plays, tookOver}},
		{"after a wrong guess, its artist", func(in *reelInput) { in.Guess = second.ID; in.Reel.Song.PeakMonth = 0 }, []string{plays, byLine}},
		{"no plays: the count", func(in *reelInput) {
			in.Reel.Song.Entry.Plays, in.Reel.Song.PeakMonth = 0, 0
			in.Reel.Comparison = nil
		}, []string{"It came first of 1,512 songs."}},
		{"nothing more", func(in *reelInput) {
			in.Reel.Song.Entry.Plays, in.Reel.Song.PeakMonth = 0, 0
			in.Reel.Comparison = nil
			in.Reel.Songs, in.Summary.Songs = 0, 0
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

	in := songCopyIn()
	p, _ := copySong(in, newThread(in))
	if tok := p.Body.Sentences[0].Tokens[0]; tok.Emph != emAccent || tok.Glyph != "play" || tok.Text != "212" {
		t.Errorf("the plays = %+v", tok)
	}
	s, _ := songCount(in, newThread(in))
	if tok := s.Tokens[0]; len(tok.Pics) != 3 || tok.Pics[0].Src != artOf(songEntry(in, 1).Item, false) {
		t.Errorf("the count's pictures = %+v", tok.Pics)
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
		{"by its artist", func(in *reelInput) {}, "You spent the most time with Low Tide by Willow Street."},
		{"no artist line", func(in *reelInput) { in.Reel.Album.Entry.Item.Subtitle = "" }, "You spent the most time with Low Tide."},
		{"by the top artist", func(in *reelInput) { in.Reel.Album.Entry.Item.Subtitle = "Juniper Vale" }, "You spent the most time with Low Tide by Juniper Vale."},
		{"a compilation", func(in *reelInput) {
			in.Reel.Album.Entry.Item.Subtitle = "Various Artists"
			in.Reel.Album.Entry.Item.Album.Compilation = true
		}, "You spent the most time with the compilation Low Tide."},
		{"a compilation under the top artist's name", func(in *reelInput) {
			in.Reel.Album.Entry.Item.Subtitle = "Juniper Vale"
			in.Reel.Album.Entry.Item.Album.Compilation = true
		}, "You spent the most time with the compilation Low Tide."},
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
		{1, "You played it for 1 minute."},
		{150, "You played it for 150 minutes."},
		{179, "You played it for 179 minutes."},
		{180, "You played it for 3 hours."},
		{2400, "You played it for 40 hours."},
		{2410, "You played it for more than 40 hours."},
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
		hours    = "You played it for 40 hours."
		itsSong  = "Its most played song was Paper Lanterns."
		holds    = "It holds Glass Harbour, your most played song."
		likeSong = "Your most played song is theirs too."
		alsoTop  = "They're your most played artist too."
		again    = "It topped 2024 too."
	)
	tookOver := priorOf(songCopyIn(), services.ReplayAlbums).Name + " held that spot in 2024."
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
		{"fixture", func(in *reelInput) {}, []string{hours, itsSong}},
		{"its song is the top song", topSongIsTop, []string{hours, holds}},
		{"the same album again", func(in *reelInput) { *priorOf(*in, services.ReplayAlbums) = in.Reel.Album.Entry.Item }, []string{hours, again}},
		{"by the top artist", func(in *reelInput) { noComparison(in); byJuniper(in) }, []string{hours, alsoTop}},
		{"by the top artist, like the top song", func(in *reelInput) {
			byJuniper(in)
			in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale"
		}, []string{hours, likeSong}},
		{"by the top artist, with the top song", func(in *reelInput) {
			byJuniper(in)
			in.Reel.Song.Entry.Item.Subtitle = "Juniper Vale"
			topSongIsTop(in)
		}, []string{hours, holds}},
		{"a compilation is no one's", func(in *reelInput) {
			byJuniper(in)
			in.Reel.Album.Entry.Item.Album.Compilation = true
		}, []string{hours, itsSong}},
		{"no minutes", func(in *reelInput) { in.Reel.Album.Entry.Minutes = 0 }, []string{itsSong, tookOver}},
		{"no top song: the count", func(in *reelInput) { noComparison(in); in.Reel.Album.TopSong = nil }, []string{hours, "It came first of 118 albums."}},
		{"nothing more", func(in *reelInput) {
			noComparison(in)
			in.Reel.Album.Entry.Minutes = 0
			in.Reel.Album.TopSong = nil
			in.Reel.Albums, in.Summary.Albums = 0, 0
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
