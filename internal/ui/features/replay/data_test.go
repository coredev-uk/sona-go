package replay

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/fixture"
)

// The data of the tests: invented artists, songs and albums from the fixture
// library, never Apple's.

var (
	// now is the clock of the page: noon on Sunday 15 November 2026.
	now = time.Date(2026, time.November, 15, 12, 0, 0, 0, time.Local)

	albums  = fixture.Albums()
	artists = fixture.Artists(albums)
)

func coverArt(i int) services.Art {
	t := fixture.Template(i)
	return services.Art{Small: t, Medium: t, Large: t}
}

// colored is it with cover i's colour, as Apple gives a cover's background.
func colored(it services.Item, i int) services.Item {
	c, _, _ := fixture.CoverColors(i)
	it.Color = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	return it
}

func artistItem(i int) services.Item {
	name := artists[i%len(artists)]
	id := fmt.Sprintf("ar%d", i)
	return services.Item{
		Kind: services.ItemArtist, ID: id, Name: name, Art: coverArt(i),
		Artist: &services.Artist{ID: id, Name: name},
	}
}

func albumItem(i int) services.Item {
	a := albums[i%len(albums)]
	id := fmt.Sprintf("al%d", i)
	return services.Item{
		Kind: services.ItemAlbum, ID: id, Name: a.Name, Subtitle: a.Artist, Art: coverArt(i),
		Album: &services.Album{ID: id, CatalogID: id, Name: a.Name, Artist: a.Artist},
	}
}

func songItem(i int) services.Item {
	a := albums[i%len(albums)]
	name := a.Song(0)
	id := fmt.Sprintf("so%d", i)
	return services.Item{
		Kind: services.ItemSong, ID: id, Name: name, Subtitle: a.Artist, Art: coverArt(i),
		Song: &services.Song{ID: id, CatalogID: id, Name: name, Artist: a.Artist, Playable: true},
	}
}

func playlistItem(i int, name string) services.Item {
	id := fmt.Sprintf("pl.rp-%d", i)
	return services.Item{
		Kind: services.ItemPlaylist, ID: id, Name: name, Art: services.Art{
			Small: fixture.PlaylistTemplate(i), Medium: fixture.PlaylistTemplate(i), Large: fixture.PlaylistTemplate(i),
		},
		Color:    "#7a5c3e",
		Playlist: &services.Playlist{ID: id, CatalogID: id, Name: name, TrackCount: 100},
	}
}

func stationItem(i int, name string) services.Item {
	id := fmt.Sprintf("ra.%d", i)
	return services.Item{
		Kind: services.ItemStation, ID: id, Name: name, Art: coverArt(i),
		Station: &services.Station{ID: id, Name: name, Playable: true, HasPage: true, Kind: services.StationTracks},
	}
}

// move is where entry i stood: five kinds in turn, so a chart shows every
// one.
func move(i int) services.ReplayMove {
	switch i % 5 {
	case 0:
		return services.ReplayMove{Kind: services.ReplayMoveUp, By: 3, Was: i + 4}
	case 1:
		return services.ReplayMove{Kind: services.ReplayMoveDown, By: 2, Was: i}
	case 2:
		return services.ReplayMove{Kind: services.ReplayMoveSame, Was: i + 1}
	case 3:
		return services.ReplayMove{Kind: services.ReplayMoveNew}
	}
	return services.ReplayMove{} // unknown
}

// entries is n places from first rank: item makes the entry's item, minutes
// the value of the first (each next a little less); songs count plays.
func entries(first, n int, item func(i int) services.Item, minutes, plays int) []services.ReplayEntry {
	var out []services.ReplayEntry
	for i := range n {
		e := services.ReplayEntry{Rank: first + i, Item: item(first + i), Move: move(first + i)}
		if minutes > 0 {
			e.Minutes = minutes - 97*i
		}
		if plays > 0 {
			e.Plays = plays - 7*i
		}
		out = append(out, e)
	}
	return out
}

func genres() []services.ReplayEntry {
	var out []services.ReplayEntry
	for i, g := range []string{"Pop", "Indie Rock", "Jazz", "Ambient", "Folk"} {
		out = append(out, services.ReplayEntry{Rank: i + 1, Genre: g, Minutes: 8400 - 1200*i, Move: move(i)})
	}
	return out
}

func utc(y int, m time.Month, d int) int64 {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).UnixMilli()
}

// index is an account with Replay for 2025, 2024 and 2023 and All Time.
func index() services.ReplayIndex {
	return services.ReplayIndex{
		Periods: []services.ReplayPeriod{
			{ID: "all-time", Kind: services.ReplayAllTime, Name: "All Time"},
			{ID: "year-2025", Kind: services.ReplayYear, Name: "2025", Year: 2025},
			{ID: "year-2024", Kind: services.ReplayYear, Name: "2024", Year: 2024},
			{ID: "year-2023", Kind: services.ReplayYear, Name: "2023", Year: 2023},
		},
		LatestYear: 2025, YearEnded: true, FetchedAt: now.UnixMilli(),
	}
}

var monthNames = [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// months are 2025's twelve months: November and December have a note.
func months() []services.ReplayPeriod {
	var out []services.ReplayPeriod
	for m := 1; m <= 12; m++ {
		p := services.ReplayPeriod{
			ID: fmt.Sprintf("month-2025-%d", m), Kind: services.ReplayMonth, Name: monthNames[m-1], Year: 2025, Month: m, Minutes: 4000 + 100*m,
		}
		switch m {
		case 11:
			p.Minutes, p.Note = 0, "November Replay is still in progress. Check back in early December."
		case 12:
			p.Minutes, p.Note = 0, "You didn't listen enough this month."
		}
		out = append(out, p)
	}
	return out
}

// yearSummary is 2025's Replay: every chart, the months' ledger, the
// comparison with 2024 and milestones. The artist chart carries twelve of its
// twenty places, and the song chart ten of a hundred, with more to load.
func yearSummary() services.ReplaySummary {
	pl := playlistItem(1, "Replay Your Top Songs of 2025")
	return services.ReplaySummary{
		Period:  services.ReplayPeriod{ID: "year-2025", Kind: services.ReplayYear, Name: "2025", Year: 2025, Minutes: 52340},
		Minutes: 52340, Songs: 1512, Artists: 402, Albums: 118, Genres: 30, Playlists: 12, Stations: 5,
		Playlist: &pl,
		Charts: []services.ReplayChart{
			{View: "top-artists", Kind: services.ReplayArtists, Total: 20, Entries: entries(1, 12, artistItem, 4120, 0), Next: true, NextOffset: 12},
			{View: "top-songs", Kind: services.ReplaySongs, Total: 100, Entries: entries(1, 10, songItem, 0, 212), Next: true, NextOffset: 10},
			{View: "top-albums", Kind: services.ReplayAlbums, Total: 15, Entries: entries(1, 10, albumItem, 2400, 0), Next: true, NextOffset: 10},
			{View: "top-playlists", Kind: services.ReplayPlaylists, Total: 3, Entries: entries(1, 3, func(i int) services.Item { return playlistItem(10+i, fmt.Sprintf("Evening Mix %d", i)) }, 900, 0)},
			{View: "top-stations", Kind: services.ReplayStations, Total: 2, Entries: entries(1, 2, func(i int) services.Item { return stationItem(i, fmt.Sprintf("Quiet Hours Radio %d", i)) }, 300, 0)},
			{View: "top-genres", Kind: services.ReplayGenres, Total: 5, Entries: genres()},
		},
		ByMonth: []services.ReplayMonthTop{
			{Month: 1, Artist: new(artistItem(1)), Song: new(songItem(2)), Album: new(albumItem(3))},
			{Month: 2, Artist: new(artistItem(4)), Song: new(songItem(5))},
			{Month: 4, Artist: new(artistItem(1)), Album: new(albumItem(6))},
			{Month: 9, Artist: new(artistItem(7)), Song: new(songItem(8)), Album: new(albumItem(9))},
		},
		Comparison: &services.ReplayComparison{Year: 2025, PriorYear: 2024, Pairs: []services.ReplayPair{
			{Kind: services.ReplayArtists, This: services.ReplayEntry{Rank: 1, Item: artistItem(1)}, Prior: services.ReplayEntry{Rank: 1, Item: artistItem(2)}},
			{Kind: services.ReplaySongs, This: services.ReplayEntry{Rank: 1, Item: songItem(3)}, Prior: services.ReplayEntry{Rank: 1, Item: songItem(4)}},
			{Kind: services.ReplayAlbums, This: services.ReplayEntry{Rank: 1, Item: albumItem(5)}, Prior: services.ReplayEntry{Rank: 1, Item: albumItem(6)}},
		}},
		Milestones: []services.ReplayMilestone{
			{ID: "m1", Kind: services.ReplayMilestoneMinutes, Value: 10000, Reached: utc(2025, time.August, 18)},
			{ID: "m2", Kind: services.ReplayMilestoneArtists, Value: 250, Reached: utc(2025, time.June, 1)},
			{ID: "m3", Kind: services.ReplayMilestoneSongs, Value: 1000, Reached: utc(2025, time.October, 3)},
			{ID: "m4", Kind: services.ReplayMilestoneMinutes, Value: 50000, InProgress: true},
		},
		Compared:  &services.ReplayPeriod{ID: "year-2024", Kind: services.ReplayYear, Name: "2024", Year: 2024},
		FetchedAt: now.Add(-time.Hour).UnixMilli(),
	}
}

// allTimeSummary is All Time: three charts, no genres, no months, and since
// when.
func allTimeSummary() services.ReplaySummary {
	pl := playlistItem(2, "Replay Your Top Songs of All Time")
	return services.ReplaySummary{
		Period:  services.ReplayPeriod{ID: "all-time", Kind: services.ReplayAllTime, Name: "All Time"},
		Minutes: 120431, Songs: 6420, Artists: 1210, Albums: 640, FirstYear: 2017, Playlist: &pl,
		Charts: []services.ReplayChart{
			{View: "top-artists", Kind: services.ReplayArtists, Total: 300, Entries: entries(1, 10, artistItem, 12200, 0)},
			{View: "top-songs", Kind: services.ReplaySongs, Total: 100, Entries: entries(1, 10, songItem, 0, 640)},
		},
		FetchedAt: now.Add(-time.Hour).UnixMilli(),
	}
}

// monthSummary is November 2025: no playlist, three charts.
func monthSummary() services.ReplaySummary {
	return services.ReplaySummary{
		Period:  services.ReplayPeriod{ID: "month-2025-10", Kind: services.ReplayMonth, Name: "October", Year: 2025, Month: 10},
		Minutes: 4100, Songs: 210, Artists: 64, Albums: 31,
		Charts: []services.ReplayChart{
			{View: "top-artists", Kind: services.ReplayArtists, Total: 20, Entries: entries(1, 10, artistItem, 600, 0)},
			{View: "top-songs-for-months", Kind: services.ReplaySongs, Total: 30, Entries: entries(1, 10, songItem, 0, 40)},
		},
		FetchedAt: now.Add(-time.Hour).UnixMilli(),
	}
}

// noteSummary is a month Apple has no Replay for yet: its sentence and
// nothing else.
func noteSummary() services.ReplaySummary {
	return services.ReplaySummary{
		Period: services.ReplayPeriod{
			ID: "month-2025-11", Kind: services.ReplayMonth, Name: "November", Year: 2025, Month: 11,
			Note: "November Replay is still in progress. Check back in early December.",
		},
		FetchedAt: now.Add(-time.Hour).UnixMilli(),
	}
}

// fakeAPI is ReplayService without Apple: it answers from the maps and
// records what the page asked.
type fakeAPI struct {
	mu     sync.Mutex
	idx    services.ReplayIndex
	idxErr error
	months map[int][]services.ReplayPeriod
	sums   map[string]services.ReplaySummary
	errs   map[string]error
	// pages are the pages More answers for "<id>|<view>", in order.
	pages   map[string][]services.ReplayChartPage
	moreErr error
	// hold, when set, is waited for by Summary: a period that loads.
	hold chan struct{}
	// moreHold, when set, is waited for by More past its first page: a long
	// chart caught between two of its pages.
	moreHold chan struct{}
	// reels are the highlight reels by year (a year without one is not
	// found); reelErr fails Reel; reelHold, when set, is waited for by
	// Reel: a reel that loads.
	reels    map[int]services.ReplayReel
	reelErr  error
	reelHold chan struct{}
	calls    []string
}

func newFake() *fakeAPI {
	f := &fakeAPI{
		idx:    index(),
		months: map[int][]services.ReplayPeriod{2025: months()},
		sums: map[string]services.ReplaySummary{
			"year-2025": yearSummary(),
			"year-2024": func() services.ReplaySummary {
				s := yearSummary()
				s.Period.ID, s.Period.Name, s.Period.Year = "year-2024", "2024", 2024
				return s
			}(),
			"all-time":      allTimeSummary(),
			"month-2025-10": monthSummary(),
			"month-2025-11": noteSummary(),
		},
		errs: map[string]error{},
		pages: map[string][]services.ReplayChartPage{
			"year-2025|top-artists": {{Entries: entries(13, 8, artistItem, 3000, 0), NextOffset: 20}},
			"year-2025|top-songs": {
				{Entries: entries(11, 45, songItem, 0, 150), Next: true, NextOffset: 55},
				{Entries: entries(56, 45, songItem, 0, 90), NextOffset: 100},
			},
		},
		reels: map[int]services.ReplayReel{2025: yearReel()},
	}
	return f
}

func (f *fakeAPI) record(s string) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.mu.Unlock()
}

func (f *fakeAPI) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeAPI) Index(context.Context) (services.ReplayIndex, error) {
	f.record("index")
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.idx, f.idxErr
}

func (f *fakeAPI) Months(_ context.Context, year int) ([]services.ReplayPeriod, error) {
	f.record(fmt.Sprintf("months %d", year))
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.months[year], nil
}

func (f *fakeAPI) Summary(ctx context.Context, id string) (services.ReplaySummary, error) {
	f.record("summary " + id)
	f.mu.Lock()
	hold := f.hold
	f.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return services.ReplaySummary{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.errs[id]; err != nil {
		return services.ReplaySummary{}, err
	}
	s, ok := f.sums[id]
	if !ok {
		return services.ReplaySummary{}, fmt.Errorf("replay %s: %w", id, applemusic.ErrNotFound)
	}
	return s, nil
}

func (f *fakeAPI) More(ctx context.Context, id, view string, offset int) (services.ReplayChartPage, error) {
	f.record(fmt.Sprintf("more %s %s %d", id, view, offset))
	f.mu.Lock()
	hold := f.moreHold
	f.mu.Unlock()
	if hold != nil && offset > 10 {
		select {
		case <-hold:
		case <-ctx.Done():
			return services.ReplayChartPage{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.moreErr != nil {
		return services.ReplayChartPage{}, f.moreErr
	}
	key := id + "|" + view
	pages := f.pages[key]
	if len(pages) == 0 {
		return services.ReplayChartPage{}, nil
	}
	p := pages[0]
	f.pages[key] = pages[1:]
	return p, nil
}

func (f *fakeAPI) Reel(ctx context.Context, year int) (services.ReplayReel, error) {
	f.record(fmt.Sprintf("reel %d", year))
	f.mu.Lock()
	hold := f.reelHold
	f.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return services.ReplayReel{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reelErr != nil {
		return services.ReplayReel{}, f.reelErr
	}
	rl, ok := f.reels[year]
	if !ok {
		return services.ReplayReel{}, fmt.Errorf("replay reel %d: %w", year, applemusic.ErrNotFound)
	}
	return rl, nil
}

// yearReel is 2025's highlight reel: every page's fact. The top artist led
// January to May; August has no number one. The top song is the song
// chart's first (by the top artist, so the song page can say so); the
// artist, song and album carry their covers' colours (their pages' accents)
// and the album its motion artwork.
func yearReel() services.ReplayReel {
	pl := playlistItem(1, "Replay 2025")
	var tops []services.ReplayMonthTop
	for m := 1; m <= 12; m++ {
		if m == 8 {
			continue
		}
		a := artistItem(1)
		if m > 5 {
			a = artistItem(m)
		}
		tops = append(tops, services.ReplayMonthTop{Month: m, Artist: &a})
	}
	day := func(m time.Month, d int) int64 { return time.Date(2025, m, d, 0, 0, 0, 0, time.Local).UnixMilli() }
	s := yearSummary()
	artist, song, album := colored(artistItem(1), 1), colored(songItem(1), 1), colored(albumItem(3), 3)
	album.Album.Motion = "/motion/fixture-3/1.mp4"
	return services.ReplayReel{
		Period:  s.Period,
		Minutes: 52340, DailyMinutes: 143, Songs: 1512, Artists: 402, Albums: 118, PriorMinutes: 44130,
		Playlist: &pl,
		Artist: &services.ReplayReelArtist{
			Entry:     services.ReplayEntry{Rank: 1, Item: artist, Minutes: 4120},
			FirstYear: 2019, Highlight: services.ReplayHighlightLoyalty, HighlightYear: 2021, AllTime: true,
		},
		Song:   &services.ReplayReelSong{Entry: services.ReplayEntry{Rank: 1, Item: song, Plays: 212}, PeakMonth: 7},
		Album:  &services.ReplayReelAlbum{Entry: services.ReplayEntry{Rank: 1, Item: album, Minutes: 2400}, TopSong: new(songItem(3))},
		Months: tops,
		Run:    &services.ReplayRun{Artist: artistItem(1), From: 1, To: 5},
		Genres: genres(),
		Moods:  []string{"party", "chill", "focus"},
		Streak: &services.ReplayStreak{Days: 20, From: day(time.March, 1), To: day(time.March, 20)},
		Milestones: []services.ReplayMilestone{
			{ID: "h1", Kind: services.ReplayMilestoneMinutes, Value: 50000, Reached: utc(2025, time.December, 1)},
			{ID: "h2", Kind: services.ReplayMilestoneSongs, Value: 1000, Reached: utc(2025, time.October, 3)},
			{ID: "h3", Kind: services.ReplayMilestoneArtists, Value: 250, Reached: utc(2025, time.June, 1)},
		},
		MilestoneCount: 7,
		Comparison:     s.Comparison,
		FetchedAt:      now.UnixMilli(),
	}
}

// fakeSound is ReelSoundService without a player: it notes every call.
// While hold is set Play waits for it to close, whatever its context says,
// so a test can tell a wait the reel cancelled from one it left alone.
// SetMuted saves the mute and tells it as the service does (emit). It is
// unavailable unless a test says so (sounding), so the reel's other tests
// and pictures show no mute.
type fakeSound struct {
	mu       sync.Mutex
	state    services.ReelSoundState
	starts   [][]string
	plays    []soundPlay
	stops    int
	startErr error // what Start fails with
	mutes    []bool
	hold     chan struct{}
	emit     func(services.ReelSoundState)
}

// soundPlay is one Play: the page's song, the songs after it, and the
// call's context.
type soundPlay struct {
	song string
	next []string
	ctx  context.Context
}

func newFakeSound() *fakeSound { return &fakeSound{} }

// sounding is a rig whose reel can sound.
var sounding = withSound(func(f *fakeSound) { f.state.Available = true })

func (f *fakeSound) State() services.ReelSoundState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func (f *fakeSound) Start(_ context.Context, prefetch ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts = append(f.starts, slices.Clone(prefetch))
	if f.startErr != nil {
		return f.startErr
	}
	f.state.Open = true
	return nil
}

func (f *fakeSound) Play(ctx context.Context, songID string, next []string) error {
	f.mu.Lock()
	f.plays = append(f.plays, soundPlay{song: songID, next: slices.Clone(next), ctx: ctx})
	hold := f.hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return ctx.Err()
}

func (f *fakeSound) Stop(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
	f.state.Open = false
	return nil
}

func (f *fakeSound) SetMuted(_ context.Context, muted bool) error {
	f.mu.Lock()
	f.mutes = append(f.mutes, muted)
	f.state.Muted = muted
	st, emit := f.state, f.emit
	f.mu.Unlock()
	if emit != nil {
		emit(st)
	}
	return nil
}

// block makes Play wait until the returned release (which a test may call
// more than once; cleanup calls it too).
func (f *fakeSound) block() (release func()) {
	hold := make(chan struct{})
	f.mu.Lock()
	f.hold = hold
	f.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			f.mu.Lock()
			f.hold = nil
			f.mu.Unlock()
			close(hold)
		})
	}
}

// calls are the calls so far: Start's prefetches, the Plays, the Stops and
// the mutes asked.
func (f *fakeSound) calls() (starts [][]string, plays []soundPlay, stops int, mutes []bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.starts), slices.Clone(f.plays), f.stops, slices.Clone(f.mutes)
}
