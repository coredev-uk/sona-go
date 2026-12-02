package services

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/auth"
	"github.com/coredev-uk/sona-go/internal/motion"
)

func TestReplayReel(t *testing.T) {
	env := newReplayEnv(t, true)
	reel, err := env.s.Reel(t.Context(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	if reel.Period.ID != "year-2026" || reel.Minutes != 31000 || reel.DailyMinutes != 85 ||
		reel.Songs != 1500 || reel.Artists != 400 || reel.Albums != 120 || reel.PriorMinutes != 28000 {
		t.Errorf("totals = %+v", reel)
	}
	if reel.Playlist == nil || reel.Playlist.ID != "pl.rp-Fixture2026" {
		t.Errorf("playlist = %+v", reel.Playlist)
	}
	a := reel.Artist
	if a == nil {
		t.Fatal("no artist")
	}
	if a.Entry.Rank != 1 || a.Entry.Item.ID != "2000000001" || a.Entry.Item.Name != "Mira Vale" || a.FirstYear != 2019 ||
		a.Highlight != ReplayHighlightLoyalty || a.HighlightYear != 2023 ||
		a.ListenerTop != 500 || !slices.Equal(a.ListenerYears, []int{2025, 2026}) || !a.AllTime {
		t.Errorf("artist = %+v", a)
	}
	if s := reel.Song; s == nil || s.Entry.Item.ID != "1000000001" || s.PeakMonth != 7 {
		t.Errorf("song = %+v", s)
	}
	if al := reel.Album; al == nil || al.Entry.Item.Kind != ItemAlbum || al.TopSong == nil || al.TopSong.ID != "1000000002" {
		t.Errorf("album = %+v", al)
	}
	if len(reel.Months) == 0 || reel.Months[0].Month != 1 {
		t.Errorf("months = %+v", reel.Months)
	}
	if r := reel.Run; r == nil || r.Artist.ID != "2000000001" || r.From != 1 || r.To != 2 {
		t.Errorf("run = %+v", r)
	}
	var genres []string
	for _, g := range reel.Genres {
		genres = append(genres, g.Genre)
	}
	if !slices.Equal(genres, []string{"Pop", "Rock", "Bossa Nova", "Ambient", "Jazz"}) {
		t.Errorf("genres = %v (five at most)", genres)
	}
	if !slices.Equal(reel.Moods, []string{"party", "chill", "focus"}) {
		t.Errorf("moods = %v", reel.Moods)
	}
	// Two streaks of 12 days: the later one.
	from := time.Date(2026, 8, 10, 0, 0, 0, 0, env.now.Location()).UnixMilli()
	to := time.Date(2026, 8, 21, 0, 0, 0, 0, env.now.Location()).UnixMilli()
	if s := reel.Streak; s == nil || *s != (ReplayStreak{Days: 12, From: from, To: to}) {
		t.Errorf("streak = %+v", s)
	}
	if reel.MilestoneCount != 6 || len(reel.Milestones) != 3 || reel.Milestones[0].Kind != ReplayMilestoneMinutes || reel.Milestones[0].Value != 25000 {
		t.Errorf("milestones = %d %+v", reel.MilestoneCount, reel.Milestones)
	}
	if reel.Comparison == nil || reel.FetchedAt == 0 || reel.Stale {
		t.Errorf("comparison %v fetched %d stale %v", reel.Comparison, reel.FetchedAt, reel.Stale)
	}

	// The reel's request is cached like the page's.
	n := len(env.amp.paths())
	if _, err := env.s.Reel(t.Context(), 2026); err != nil {
		t.Fatal(err)
	}
	if got := env.amp.paths(); len(got) != n {
		t.Errorf("second reel fetched again: %v", got[n:])
	}
}

func TestReplayReelWithoutExtras(t *testing.T) {
	env := newReplayEnv(t, true)
	reel, err := env.s.Reel(t.Context(), 2025)
	if err != nil {
		t.Fatal(err)
	}
	// No year before 2025 in the index: nothing to say "more than" against.
	if reel.PriorMinutes != 0 || reel.DailyMinutes != 0 || reel.MilestoneCount != 0 || reel.Streak != nil ||
		len(reel.Moods) != 0 || len(reel.Milestones) != 0 || reel.Comparison != nil {
		t.Errorf("extras = %+v", reel)
	}
	if a := reel.Artist; a == nil || a.Entry.Item.ID == "" || a.FirstYear != 0 || a.Highlight != "" || a.HighlightYear != 0 ||
		a.ListenerTop != 0 || len(a.ListenerYears) != 0 || a.AllTime {
		t.Errorf("artist = %+v", a)
	}
	if s := reel.Song; s == nil || s.PeakMonth != 0 {
		t.Errorf("song = %+v", s)
	}
	if al := reel.Album; al == nil || al.TopSong != nil {
		t.Errorf("album = %+v", al)
	}
	if reel.Run != nil || len(reel.Genres) != 2 {
		t.Errorf("run %+v genres %d", reel.Run, len(reel.Genres))
	}
}

// The top album and artist carry their square motion artwork when the env
// has a motion cache, and none when Apple sends no editorialVideo (2025).
func TestReplayReelMotion(t *testing.T) {
	env := newReplayEnv(t, true)
	mc, err := motion.New(motion.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	env.s.e.m.motion = mc
	reel, err := env.s.Reel(t.Context(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	want := mc.URL("https://mvod.itunes.apple.com/itunes-assets/HLSMusic112/fixture/square_default.m3u8")
	if al := reel.Album; al == nil || al.Entry.Item.Album == nil || al.Entry.Item.Album.Motion == "" || al.Entry.Item.Album.Motion != want {
		t.Errorf("album motion = %+v, want %q", al, want)
	}
	want = mc.URL("https://mvod.itunes.apple.com/itunes-assets/HLSMusic112/fixture/artist1x1_default.m3u8")
	if a := reel.Artist; a == nil || a.Entry.Item.Artist == nil || a.Entry.Item.Artist.Motion == "" || a.Entry.Item.Artist.Motion != want {
		t.Errorf("artist motion = %+v, want %q", a, want)
	}
	old, err := env.s.Reel(t.Context(), 2025)
	if err != nil {
		t.Fatal(err)
	}
	if al := old.Album; al == nil || al.Entry.Item.Album == nil || al.Entry.Item.Album.Motion != "" {
		t.Errorf("2025 album motion = %+v", al)
	}
	if a := old.Artist; a == nil || a.Entry.Item.Artist == nil || a.Entry.Item.Artist.Motion != "" {
		t.Errorf("2025 artist motion = %+v", a)
	}
}

func TestReplayReelNotFoundAndSignedOut(t *testing.T) {
	env := newReplayEnv(t, true)
	for _, y := range []int{2024, 2010, 2023} { // not in the index; 2023 is, but Apple answers 404
		if _, err := env.s.Reel(t.Context(), y); !errors.Is(err, applemusic.ErrNotFound) {
			t.Errorf("Reel(%d) = %v, want not found", y, err)
		}
	}
	out := newReplayEnv(t, false)
	if _, err := out.s.Reel(t.Context(), 2026); !errors.Is(err, auth.ErrNotSignedIn) {
		t.Errorf("signed out: %v", err)
	}
	if got := out.amp.paths(); len(got) != 0 {
		t.Errorf("signed out, Apple was asked: %v", got)
	}
}

func TestReplayRun(t *testing.T) {
	a, b := &Item{ID: "a"}, &Item{ID: "b"}
	m := func(month int, it *Item) ReplayMonthTop { return ReplayMonthTop{Month: month, Artist: it} }
	for _, tc := range []struct {
		name   string
		months []ReplayMonthTop
		want   *ReplayRun
	}{
		{"none", nil, nil},
		{"single months", []ReplayMonthTop{m(1, a), m(2, b), m(3, a)}, nil},
		{"longest", []ReplayMonthTop{m(1, a), m(2, a), m(3, b), m(4, b), m(5, b)}, &ReplayRun{Artist: *b, From: 3, To: 5}},
		{"tie goes to the earliest", []ReplayMonthTop{m(2, b), m(3, b), m(4, a), m(5, a)}, &ReplayRun{Artist: *b, From: 2, To: 3}},
		{"a gap breaks it", []ReplayMonthTop{m(1, a), m(3, a)}, nil},
		{"no artist breaks it", []ReplayMonthTop{m(1, a), m(2, nil), m(3, a), m(4, a)}, &ReplayRun{Artist: *a, From: 3, To: 4}},
	} {
		got := replayRun(tc.months)
		if (got == nil) != (tc.want == nil) || got != nil && (got.Artist.ID != tc.want.Artist.ID || got.From != tc.want.From || got.To != tc.want.To) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestReplayStreak(t *testing.T) {
	loc := time.FixedZone("", -5*3600)
	day := func(s string) int64 {
		d, _ := time.ParseInLocation(time.DateOnly, s, loc)
		return d.UnixMilli()
	}
	st := func(from, to string, n int) applemusic.ReplayStreak {
		return applemusic.ReplayStreak{StartDate: from, EndDate: to, LengthInDays: n}
	}
	for _, tc := range []struct {
		name string
		in   []applemusic.ReplayStreak
		want *ReplayStreak
	}{
		{"none", nil, nil},
		{
			"longest",
			[]applemusic.ReplayStreak{st("2025-01-01", "2025-01-09", 9), st("2025-04-01", "2025-04-03", 3)},
			&ReplayStreak{Days: 9, From: day("2025-01-01"), To: day("2025-01-09")},
		},
		{
			"tie goes to the latest",
			[]applemusic.ReplayStreak{st("2025-06-01", "2025-06-05", 5), st("2025-02-01", "2025-02-05", 5)},
			&ReplayStreak{Days: 5, From: day("2025-06-01"), To: day("2025-06-05")},
		},
		{
			"unreadable skipped",
			[]applemusic.ReplayStreak{st("soon", "2025-06-05", 50), st("2025-02-01", "2025-02-02", 2)},
			&ReplayStreak{Days: 2, From: day("2025-02-01"), To: day("2025-02-02")},
		},
	} {
		got := replayStreak(tc.in, loc)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
