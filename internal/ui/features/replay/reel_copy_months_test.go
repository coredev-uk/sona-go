package replay

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// artistName is the fixture artist i's name (artistItem; 1 is the reel's
// top artist).
func artistName(i int) string { return artistItem(i).Name }

// monthTops is months from first on, month first+i led by artistItem(ix[i]),
// none where ix[i] is -1.
func monthTops(first int, ix ...int) []services.ReplayMonthTop {
	var out []services.ReplayMonthTop
	for i, a := range ix {
		if a < 0 {
			continue
		}
		it := artistItem(a)
		out = append(out, services.ReplayMonthTop{Month: first + i, Artist: &it})
	}
	return out
}

// runOf is artistItem(a) leading from to to.
func runOf(a, from, to int) *services.ReplayRun {
	return &services.ReplayRun{Artist: artistItem(a), From: from, To: to}
}

// toldPage tells one page from the reel and the summary.
func toldPage(page func(reelInput, thread) (reelPage, bool), rl services.ReplayReel, s *services.ReplaySummary) (reelPage, bool) {
	in := reelInput{Reel: rl, Summary: s}
	return page(in, newThread(in))
}

// checkReadOut fails on a read-out that would not read as plain
// sentences: a marker left in, a sentence without its full stop or
// question mark, an exclamation, an em dash, or an empty slot.
func checkReadOut(t *testing.T, p reelPage) {
	t.Helper()
	for _, s := range p.Say() {
		bad := strings.ContainsFunc(s, func(r rune) bool { return r == markClose || r >= markOpen && r < markOpen+maxTokens })
		if bad || !strings.HasSuffix(s, ".") || strings.ContainsAny(s, "!—{}") || strings.Contains(s, "  ") || strings.Contains(s, " ,") {
			t.Errorf("read-out %q does not read as a sentence", s)
		}
	}
}

func TestReelCopyMonthsVariants(t *testing.T) {
	top := artistName(1)
	never := top + " never led a month, yet topped the year."
	took := ", but " + top + " took the year."
	tests := []struct {
		name   string
		months []services.ReplayMonthTop
		run    *services.ReplayRun
		say    []string
		led    []int // the months marked
		item   string
	}{
		{
			name:   "a run by the top artist",
			months: monthTops(1, 1, 1, 1, 1, 1, 2, 3, 4, 5, 6, 7, 8),
			run:    runOf(1, 1, 5),
			say:    []string{top + " led every month from January to May."},
			led:    []int{1, 2, 3, 4, 5},
			item:   top,
		},
		{
			name:   "a run by another while the top artist led a month",
			months: monthTops(1, 1, 1, 4, 4, 4, 1, 2, 3, 5, 6, 7, 8),
			run:    runOf(4, 3, 5),
			say:    []string{artistName(4) + " led March to May" + took},
			led:    []int{3, 4, 5},
			item:   artistName(4),
		},
		{
			name:   "a run while the top artist led no month",
			months: monthTops(1, 2, 2, 2, 2, 3, 4, 5, 6, 7, 3, 4, 5),
			run:    runOf(2, 1, 4),
			say:    []string{artistName(2) + " led every month from January to April.", never},
			led:    []int{1, 2, 3, 4},
			item:   artistName(2),
		},
		{
			name:   "most of the year at the threshold, seven of twelve",
			months: monthTops(1, 1, 2, 1, 3, 1, 4, 1, 5, 1, 6, 1, 1),
			run:    runOf(1, 11, 12),
			say:    []string{top + " led 7 of your 12 months."},
			led:    []int{1, 3, 5, 7, 9, 11, 12},
			item:   top,
		},
		{
			name:   "six of twelve and a two-month run fall to the artist who led most",
			months: monthTops(1, 1, 2, 1, 3, 1, 4, 1, 5, 7, 6, 1, 1),
			run:    runOf(1, 11, 12),
			say:    []string{top + " led 6 months, more than anyone."},
			led:    []int{1, 3, 5, 7, 11, 12},
			item:   top,
		},
		{
			name:   "most of the year by another",
			months: monthTops(1, 5, 5, 1, 5, 5, 2, 5, 3, 5, 4, 5, 0),
			run:    runOf(5, 1, 2),
			say:    []string{artistName(5) + " led 7 of 12 months" + took},
			led:    []int{1, 2, 4, 5, 7, 9, 11},
			item:   artistName(5),
		},
		{
			name:   "a run that is all the artist's months beats most",
			months: monthTops(1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 3, 4, 5),
			run:    runOf(1, 1, 8),
			say:    []string{top + " led every month from January to August."},
			led:    []int{1, 2, 3, 4, 5, 6, 7, 8},
			item:   top,
		},
		{
			name:   "many at the threshold, nine of twelve, beats a run",
			months: monthTops(1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 1, 1),
			run:    runOf(1, 10, 12),
			say:    []string{"9 different artists took turns at number one."},
		},
		{
			name:   "eight of twelve falls to the artist who led most",
			months: monthTops(1, 1, 2, 3, 4, 5, 6, 7, 8, 1, 1, 1, 1),
			say:    []string{top + " led 5 months, more than anyone."},
			led:    []int{1, 9, 10, 11, 12},
			item:   top,
		},
		{
			name:   "a tie and no run",
			months: monthTops(1, 1, 2, 3, 4, 5, 6, 7, 8, 1, 2, 3, 4),
			say:    []string{"8 different artists led your 12 months."},
		},
		{
			name:   "many and the top artist led none",
			months: monthTops(1, 0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 0),
			say:    []string{"11 different artists took turns at number one.", never},
		},
		{
			name:   "a different artist every month, the top artist one of them",
			months: monthTops(1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 0),
			say:    []string{"12 different artists took turns at number one."},
		},
		{
			name:   "seven months of data",
			months: monthTops(6, 3, 3, 3, 3, 1, 2, 4),
			run:    runOf(3, 6, 9),
			say:    []string{artistName(3) + " led June to September" + took},
			led:    []int{6, 7, 8, 9},
			item:   artistName(3),
		},
		{
			name:   "nine months with a gap",
			months: monthTops(1, 1, 1, 1, 1, 1, -1, 2, 3, 4, 5),
			run:    runOf(1, 1, 5),
			say:    []string{top + " led every month from January to May."},
			led:    []int{1, 2, 3, 4, 5},
			item:   top,
		},
		{
			name:   "three months, each a different artist",
			months: monthTops(10, 2, 3, 4),
			say:    []string{"3 different artists took turns at number one.", never},
		},
		{
			name:   "a two-month run is no story",
			months: monthTops(1, 1, 1, 2, 1, 3, 1, 4, 5, 1, 6, 7),
			run:    runOf(1, 1, 2),
			say:    []string{top + " led 5 months, more than anyone."},
			led:    []int{1, 2, 4, 6, 9},
			item:   top,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rl := yearReel()
			rl.Months, rl.Run = tc.months, tc.run
			p, ok := toldPage(copyMonths, rl, nil)
			if !ok {
				t.Fatal("page left out")
			}
			if got := p.Say(); !slices.Equal(got, tc.say) {
				t.Errorf("says\n%q\nwant\n%q", got, tc.say)
			}
			checkReadOut(t, p)
			var led []int
			for _, c := range p.Months {
				if c.Led {
					led = append(led, c.Month)
				}
			}
			if !slices.Equal(led, tc.led) {
				t.Errorf("marked months %v, want %v", led, tc.led)
			}
			switch {
			case tc.item == "" && p.Item != nil:
				t.Errorf("item %q, want none", p.Item.Name)
			case tc.item != "" && (p.Item == nil || p.Item.Name != tc.item):
				t.Errorf("item %v, want %q", p.Item, tc.item)
			}
		})
	}
}

func TestReelCopyMonthsCellsSpanTheMonthsWithATopArtist(t *testing.T) {
	rl := yearReel()
	// March, April and June by one artist (most of the four months), July
	// by another; the two-month run is no story.
	rl.Months = monthTops(3, 1, 1, -1, 1, 2)
	rl.Months = append(rl.Months, services.ReplayMonthTop{Month: 12, Song: new(songItem(1))}, services.ReplayMonthTop{Month: 1, Artist: &services.Item{}})
	rl.Run = runOf(1, 3, 4)
	p, ok := toldPage(copyMonths, rl, nil)
	if !ok {
		t.Fatal("page left out")
	}
	var months []int
	for _, c := range p.Months {
		months = append(months, c.Month)
	}
	if want := []int{3, 4, 5, 6, 7}; !slices.Equal(months, want) {
		t.Fatalf("cells %v, want %v (from the first month with a top artist to the last)", months, want)
	}
	if p.Months[2].Artist != nil || p.Months[2].Led {
		t.Errorf("May without a top artist: %+v", p.Months[2])
	}
	if p.Months[0].Artist == nil || p.Months[0].Artist.Name != artistName(1) {
		t.Errorf("March's artist %v", p.Months[0].Artist)
	}
	if got, want := p.Say(), []string{artistName(1) + " led 3 of your 4 months."}; !slices.Equal(got, want) {
		t.Errorf("says %q, want %q", got, want)
	}
}

func TestReelCopyMonthsLeftOutUnderThreeMonths(t *testing.T) {
	for _, months := range [][]services.ReplayMonthTop{nil, monthTops(11, 2, 3), monthTops(1, 2, -1, -1, 3)} {
		rl := yearReel()
		rl.Months, rl.Run = months, nil
		if p, ok := toldPage(copyMonths, rl, nil); ok {
			t.Errorf("%d months: page told %q", len(months), p.Say())
		}
	}
}

func TestReelCopyMonthsFromTheFixture(t *testing.T) {
	p, ok := toldPage(copyMonths, yearReel(), nil)
	if !ok {
		t.Fatal("page left out")
	}
	if got, want := p.Say(), []string{artistName(1) + " led every month from January to May."}; !slices.Equal(got, want) {
		t.Errorf("says %q, want %q", got, want)
	}
	if len(p.Months) != 12 || p.Kind != pageMonths || p.Wash == nil || len(p.Body.Sentences) != 0 {
		t.Errorf("cells %d, kind %v, wash %v, body %q", len(p.Months), p.Kind, p.Wash, p.Body.Plain())
	}
}

// streakText is the run's sentence as the fixture's dates give it.
func streakText(days int, from, to time.Time) string {
	return fmt.Sprintf("You listened %d days straight, %s.", days, i18n.DayRange(from, to))
}

func TestReelCopyMonthsMilestonesVariants(t *testing.T) {
	march1 := time.Date(2025, time.March, 1, 0, 0, 0, 0, time.Local)
	march20 := time.Date(2025, time.March, 20, 0, 0, 0, 0, time.Local)
	streak := streakText(20, march1, march20)
	ms := func(kind string, values ...int) []services.ReplayMilestone {
		var out []services.ReplayMilestone
		for i, v := range values {
			out = append(out, services.ReplayMilestone{ID: fmt.Sprintf("%s-%d", kind, i), Kind: kind, Value: v, Reached: utc(2025, time.May, 1)})
		}
		return out
	}
	const (
		mins = services.ReplayMilestoneMinutes
		song = services.ReplayMilestoneSongs
		art  = services.ReplayMilestoneArtists
	)
	inProgress := services.ReplayMilestone{ID: "w", Kind: mins, Value: 50000, InProgress: true}
	tests := []struct {
		name    string
		edit    func(rl *services.ReplayReel, s *services.ReplaySummary) *services.ReplaySummary
		say     []string
		ladders []ladder
	}{
		{
			name:    "three kinds from the summary, the one under way left out",
			edit:    func(_ *services.ReplayReel, s *services.ReplaySummary) *services.ReplaySummary { return s },
			say:     []string{"You passed 7 milestones this year.", streak},
			ladders: []ladder{{mins, []int{10000}}, {song, []int{1000}}, {art, []int{250}}},
		},
		{
			name:    "the reel's without a summary",
			edit:    func(*services.ReplayReel, *services.ReplaySummary) *services.ReplaySummary { return nil },
			say:     []string{"You passed 7 milestones this year.", streak},
			ladders: []ladder{{mins, []int{50000}}, {song, []int{1000}}, {art, []int{250}}},
		},
		{
			name: "minutes and songs, each kind climbing",
			edit: func(_ *services.ReplayReel, s *services.ReplaySummary) *services.ReplaySummary {
				s.Milestones = append(append(ms(mins, 5000, 1000, 10000), inProgress), ms(song, 500)...)
				return s
			},
			say:     []string{"You passed 7 milestones this year.", streak},
			ladders: []ladder{{mins, []int{1000, 5000, 10000}}, {song, []int{500}}},
		},
		{
			name: "one milestone",
			edit: func(rl *services.ReplayReel, s *services.ReplaySummary) *services.ReplaySummary {
				rl.MilestoneCount = 1
				s.Milestones = append(ms(mins, 10000), inProgress)
				return s
			},
			say:     []string{"You passed 1 milestone this year.", streak},
			ladders: []ladder{{mins, []int{10000}}},
		},
		{
			name: "a count below the milestones known",
			edit: func(rl *services.ReplayReel, s *services.ReplaySummary) *services.ReplaySummary {
				rl.MilestoneCount = 1
				return s
			},
			say:     []string{"You passed 3 milestones this year.", streak},
			ladders: []ladder{{mins, []int{10000}}, {song, []int{1000}}, {art, []int{250}}},
		},
		{
			name: "the count alone",
			edit: func(rl *services.ReplayReel, _ *services.ReplaySummary) *services.ReplaySummary {
				rl.MilestoneCount, rl.Milestones, rl.Streak = 4, nil, nil
				return nil
			},
			say: []string{"You passed 4 milestones this year."},
		},
		{
			name: "the run of days alone",
			edit: func(rl *services.ReplayReel, _ *services.ReplaySummary) *services.ReplaySummary {
				rl.MilestoneCount, rl.Milestones = 0, nil
				return nil
			},
			say: []string{streak},
		},
		{
			name: "only a milestone under way and no run",
			edit: func(rl *services.ReplayReel, s *services.ReplaySummary) *services.ReplaySummary {
				rl.MilestoneCount, rl.Streak = 0, nil
				s.Milestones = []services.ReplayMilestone{inProgress}
				return s
			},
		},
		{
			name: "neither",
			edit: func(rl *services.ReplayReel, _ *services.ReplaySummary) *services.ReplaySummary {
				rl.MilestoneCount, rl.Milestones, rl.Streak = 0, nil, nil
				return nil
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rl, s := yearReel(), yearSummary()
			sum := tc.edit(&rl, &s)
			p, ok := toldPage(copyMilestones, rl, sum)
			if ok != (tc.say != nil) {
				t.Fatalf("page told %v (%q), want %v", ok, p.Say(), tc.say != nil)
			}
			if !ok {
				return
			}
			if got := p.Say(); !slices.Equal(got, tc.say) {
				t.Errorf("says\n%q\nwant\n%q", got, tc.say)
			}
			if !slices.EqualFunc(p.Ladders, tc.ladders, func(a, b ladder) bool { return a.Kind == b.Kind && slices.Equal(a.Values, b.Values) }) {
				t.Errorf("ladders %v, want %v", p.Ladders, tc.ladders)
			}
			checkReadOut(t, p)
		})
	}
}

func TestReelCopyMonthsMilestonesNeverTellOneUnderWay(t *testing.T) {
	rl, s := yearReel(), yearSummary()
	p, ok := toldPage(copyMilestones, rl, &s)
	if !ok {
		t.Fatal("page left out")
	}
	for _, l := range p.Ladders {
		if slices.Contains(l.Values, 50000) {
			t.Errorf("ladder %s holds 50,000, which the summary has under way", l.Kind)
		}
	}
}

func TestReelCopyMonthsMilestonesRunOfDays(t *testing.T) {
	from := time.Date(2025, time.March, 1, 0, 0, 0, 0, time.Local)
	at := func(days int) time.Time { return from.AddDate(0, 0, days-1) }
	tests := []struct {
		name  string
		days  int
		dated bool
		want  string // "" for no sentence
	}{
		{"one day is no run", 1, true, ""},
		{"two days", 2, true, streakText(2, from, at(2))},
		{"a month's worth", 31, true, streakText(31, from, at(31))},
		{"longer than any month", 32, true, fmt.Sprintf("You listened 32 days straight, %s, longer than any month.", i18n.DayRange(from, at(32)))},
		{"no dates", 20, false, "You listened 20 days straight."},
		{"no dates, longer than any month", 45, false, "You listened 45 days straight, longer than any month."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rl := yearReel()
			rl.MilestoneCount, rl.Milestones = 0, nil
			rl.Streak = &services.ReplayStreak{Days: tc.days}
			if tc.dated {
				rl.Streak.From, rl.Streak.To = from.UnixMilli(), at(tc.days).UnixMilli()
			}
			p, ok := toldPage(copyMilestones, rl, nil)
			if tc.want == "" {
				if ok {
					t.Errorf("page told %q", p.Say())
				}
				return
			}
			if got := p.Say(); !ok || !slices.Equal(got, []string{tc.want}) {
				t.Errorf("says %q, want %q", got, tc.want)
			}
			checkReadOut(t, p)
		})
	}
}

func TestReelCopyMonthsTheYearInThree(t *testing.T) {
	top := artistName(1)
	tests := []struct {
		name      string
		songBy    string
		albumBy   string
		albumSong bool // the album's most played song is the top song
	}{
		{"all by the top artist, the album's song the top song", top, top, true},
		{"all by the top artist", top, top, false},
		{"the song by the top artist", top, artistName(9), false},
		{"the album by the top artist", artistName(9), top, false},
		{"the song and album by another", artistName(10), artistName(10), false},
		{"three different artists", artistName(10), artistName(9), false},
		{"a song without its artist", "", artistName(9), false},
		{"a compilation", artistName(10), "Various Artists", false},
		{"a compilation under the top artist's name", artistName(10), top, false},
		{"a compilation and a song without its artist", "", "Various Artists", false},
		{"a compilation and the top artist's song", top, "Various Artists", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rl := yearReel()
			song, album := songItem(2), albumItem(3)
			song.Subtitle, album.Subtitle = tc.songBy, tc.albumBy
			album.Album.Compilation = strings.HasPrefix(tc.name, "a compilation")
			rl.Song.Entry.Item, rl.Album.Entry.Item = song, album
			rl.Album.TopSong = nil
			if tc.albumSong {
				rl.Album.TopSong = &song
			}
			var want string
			switch tc.name {
			case "all by the top artist, the album's song the top song", "all by the top artist":
				want = "All three lead back to " + top + "."
			case "the song by the top artist", "the album by the top artist", "a compilation and the top artist's song":
				want = "Two of the three are by " + top + "."
			case "the song and album by another":
				want = album.Name + " and " + song.Name + " are both by " + artistName(10) + "."
			case "three different artists":
				want = "Three artists led your year: " + top + ", " + artistName(9) + ", and " + artistName(10) + "."
			case "a song without its artist":
				want = top + ", " + album.Name + ", and " + song.Name + " led your 2025."
			case "a compilation", "a compilation under the top artist's name":
				want = top + ", " + song.Name + " by " + artistName(10) + ", and the compilation " + album.Name + " led your 2025."
			case "a compilation and a song without its artist":
				want = top + ", " + song.Name + ", and the compilation " + album.Name + " led your 2025."
			}
			p, ok := toldPage(copyThree, rl, nil)
			if !ok {
				t.Fatal("page left out")
			}
			if got := p.Say(); !slices.Equal(got, []string{want}) {
				t.Errorf("says %q, want %q", got, want)
			}
			checkReadOut(t, p)
			labels := make([]string, len(p.Three))
			for i, c := range p.Three {
				labels[i] = c.Label + ": " + c.Item.Name
			}
			if w := []string{"Top artist: " + top, "Top album: " + album.Name, "Top song: " + song.Name}; !slices.Equal(labels, w) {
				t.Errorf("cards %q, want %q", labels, w)
			}
		})
	}
}

func TestReelCopyMonthsTheYearInThreeNeedsAllThree(t *testing.T) {
	for name, edit := range map[string]func(*services.ReplayReel){
		"no artist":         func(rl *services.ReplayReel) { rl.Artist = nil },
		"no song":           func(rl *services.ReplayReel) { rl.Song = nil },
		"no album":          func(rl *services.ReplayReel) { rl.Album = nil },
		"an album unnamed":  func(rl *services.ReplayReel) { rl.Album.Entry.Item.Name = "" },
		"an artist unnamed": func(rl *services.ReplayReel) { rl.Artist.Entry.Item.Name = "" },
	} {
		rl := yearReel()
		edit(&rl)
		if p, ok := toldPage(copyThree, rl, nil); ok {
			t.Errorf("%s: page told %q", name, p.Say())
		}
	}
}

// One artist leading every month that has a number one, with months in
// between that have none, is told as all of them and not as "5 of your 5".
func TestReelCopyMonthsOneArtistLedEveryMonthWithAnArtist(t *testing.T) {
	rl := yearReel()
	rl.Months, rl.Run = monthTops(1, 1, 1, -1, 1, 1, 1), nil
	p, ok := toldPage(copyMonths, rl, nil)
	if !ok {
		t.Fatal("page left out")
	}
	if got, want := p.Lead.Plain(), artistName(1)+" led every one of your 5 months."; got != want {
		t.Errorf("lead %q, want %q", got, want)
	}
}
