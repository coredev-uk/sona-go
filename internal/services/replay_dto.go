package services

// Replay period kinds (ReplayPeriod.Kind).
const (
	ReplayAllTime = "all-time"
	ReplayYear    = "year"
	ReplayMonth   = "month"
)

// Replay chart kinds (ReplayChart.Kind): what a chart ranks.
const (
	ReplayArtists   = "artists"
	ReplaySongs     = "songs"
	ReplayAlbums    = "albums"
	ReplayPlaylists = "playlists"
	ReplayStations  = "stations"
	ReplayGenres    = "genres"
)

// Replay chart movements (ReplayMove.Kind): where an entry stood in the
// period the chart is compared with (ReplaySummary.Compared).
const (
	ReplayMoveUp   = "up"   // higher than before, by By places
	ReplayMoveDown = "down" // lower than before, by By places
	ReplayMoveSame = "same" // the same place
	ReplayMoveNew  = "new"  // not on the compared period's chart
)

// Replay milestone kinds (ReplayMilestone.Kind), Apple's vocabulary.
const (
	ReplayMilestoneMinutes = "listen-time" // Value minutes listened
	ReplayMilestoneSongs   = "song"        // Value different songs
	ReplayMilestoneArtists = "artist"      // Value different artists
)

// ReplayIndex is the periods Apple keeps a Replay for on this account: All
// Time first, then every year with data, newest first. Months are not in
// it (ReplayService.Months). Periods is empty when the account has no
// Replay yet.
type ReplayIndex struct {
	Periods []ReplayPeriod `json:"periods"`
	// LatestYear is the newest year Apple has (meta.latestYear); YearEnded
	// says whether that year's Replay is final (meta.isEndOfYear): until it
	// is, the year is "so far" and its months are where it is read.
	LatestYear int  `json:"latestYear"`
	YearEnded  bool `json:"yearEnded"`
	// FetchedAt is when this copy was fetched (unix ms); Stale: Apple could
	// not be reached and this is an expired copy.
	FetchedAt int64 `json:"fetchedAt"`
	Stale     bool  `json:"stale"`
}

// ReplayPeriod is one period of Replay.
type ReplayPeriod struct {
	// ID is Apple's summary ID: "all-time", "year-2025", "month-2025-11".
	ID   string `json:"id"`
	Kind string `json:"kind"` // ReplayAllTime, ReplayYear or ReplayMonth
	// Name is Apple's localised name ("All Time", "2025", "November").
	Name  string `json:"name"`
	Year  int    `json:"year"`  // 0 for All Time
	Month int    `json:"month"` // 1–12 for a month, else 0
	// Minutes is the time listened in the period (0 when unknown or none).
	Minutes int `json:"minutes"`
	// Note is Apple's sentence for a period with no Replay to show (a
	// month in progress: "November Replay is still in progress. Check back
	// in early December."; a month with too little listening), "" otherwise.
	Note string `json:"note"`
}

// ReplaySummary is one period's Replay: its totals and its charts.
type ReplaySummary struct {
	Period ReplayPeriod `json:"period"`
	// Totals: the time listened and how many different songs, artists,
	// albums, genres, playlists and stations (0 when Apple did not say; All
	// Time has no genre, playlist or station count).
	Minutes   int `json:"minutes"`
	Songs     int `json:"songs"`
	Artists   int `json:"artists"`
	Albums    int `json:"albums"`
	Genres    int `json:"genres"`
	Playlists int `json:"playlists"`
	Stations  int `json:"stations"`
	// FirstYear is All Time's first year: the oldest year in the index (0
	// for a year or a month).
	FirstYear int `json:"firstYear"`
	// Playlist is the period's Replay playlist (a catalog playlist,
	// "pl.rp-…": the same songs as its song chart), nil for a month.
	Playlist *Item `json:"playlist,omitempty"`
	// Charts are the period's ranked lists in Apple's order
	// (meta.views.order), the empty ones left out.
	Charts []ReplayChart `json:"charts"`
	// ByMonth is each month's number one artist, song and album (a year
	// only), in calendar order; a month Apple has nothing for is absent.
	ByMonth []ReplayMonthTop `json:"byMonth"`
	// Comparison is "Remember last year?": this year's top artist, song
	// and album beside the year before's (a year with a year before it
	// only), nil otherwise.
	Comparison *ReplayComparison `json:"comparison,omitempty"`
	// Milestones are the thresholds reached in the period (and, for the
	// year in progress, the ones under way), in Apple's order.
	Milestones []ReplayMilestone `json:"milestones"`
	// Compared is the period the charts' movements are against: the year
	// before a year, the month before a month; nil for All Time, or when
	// that period has no Replay (every ReplayMove is then empty).
	Compared *ReplayPeriod `json:"compared,omitempty"`
	// FetchedAt and Stale: as ReplayIndex's.
	FetchedAt int64 `json:"fetchedAt"`
	Stale     bool  `json:"stale"`
}

// ReplayChart is one ranked list of a period.
type ReplayChart struct {
	// View is Apple's view name ("top-artists", "top-songs",
	// "top-songs-for-months", …): what ReplayService.More pages.
	View string `json:"view"`
	Kind string `json:"kind"` // ReplayArtists, ReplaySongs, …
	// Total is how many entries the chart has in all (Apple's meta.count);
	// Entries is the first of them, best first, and Next says more remain
	// (ReplayService.More). NextOffset is where Apple's list goes on, which
	// is past Entries where an entry could not be shown: what More is asked
	// for next.
	Total      int           `json:"total"`
	Entries    []ReplayEntry `json:"entries"`
	Next       bool          `json:"next"`
	NextOffset int           `json:"nextOffset"`
}

// ReplayEntry is one place on a chart.
type ReplayEntry struct {
	Rank int `json:"rank"` // 1-based
	// Item is the artist, song, album, playlist or station, as every other
	// list's (zero for a genre).
	Item Item `json:"item"`
	// Genre is a genre chart entry's name ("" on other charts).
	Genre string `json:"genre"`
	// Minutes listened (0 on song charts: Apple counts plays there) and
	// Plays (0 when Apple did not say).
	Minutes int `json:"minutes"`
	Plays   int `json:"plays"`
	// FirstPlayed and LastPlayed in the period (unix ms; 0 when unknown).
	FirstPlayed int64 `json:"firstPlayed"`
	LastPlayed  int64 `json:"lastPlayed"`
	// Move is the entry's place against ReplaySummary.Compared.
	Move ReplayMove `json:"move"`
}

// ReplayMove is where a chart entry stood before. Kind "" means unknown
// (nothing to compare with).
type ReplayMove struct {
	Kind string `json:"kind"` // ReplayMoveUp, ReplayMoveDown, ReplayMoveSame, ReplayMoveNew
	By   int    `json:"by"`   // places moved (up or down), else 0
	Was  int    `json:"was"`  // the rank before (0 for new)
}

// ReplayChartPage is a further page of a chart (ReplayService.More).
type ReplayChartPage struct {
	Entries []ReplayEntry `json:"entries"`
	Next    bool          `json:"next"`
	// NextOffset is where Apple's list goes on (ReplayChart.NextOffset).
	NextOffset int `json:"nextOffset"`
}

// ReplayMonthTop is one month's number one artist, song and album; each is
// nil when that month had none.
type ReplayMonthTop struct {
	Month  int   `json:"month"` // 1–12
	Artist *Item `json:"artist,omitempty"`
	Song   *Item `json:"song,omitempty"`
	Album  *Item `json:"album,omitempty"`
}

// ReplayComparison is a year's top artist, song and album beside the year
// before's.
type ReplayComparison struct {
	Year      int          `json:"year"`
	PriorYear int          `json:"priorYear"`
	Pairs     []ReplayPair `json:"pairs"` // in Apple's order: artist, song, album
}

// ReplayPair is one kind's number one in each year.
type ReplayPair struct {
	Kind  string      `json:"kind"` // ReplayArtists, ReplaySongs or ReplayAlbums
	This  ReplayEntry `json:"this"`
	Prior ReplayEntry `json:"prior"`
}

// ReplayMilestone is a threshold of listening: Value minutes, songs or
// artists, reached on Reached (unix ms), or under way (InProgress, the year
// in progress only).
type ReplayMilestone struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"` // ReplayMilestoneMinutes, ReplayMilestoneSongs, ReplayMilestoneArtists
	Value      int    `json:"value"`
	Reached    int64  `json:"reached"`
	InProgress bool   `json:"inProgress"`
	// Minutes listened in the period when it was reached (0 when unknown).
	Minutes int `json:"minutes"`
}
