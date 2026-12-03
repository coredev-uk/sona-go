package services

// Replay artist highlights (ReplayReelArtist.Highlight), Apple's vocabulary
// for what the year's top artist is to the listener.
const (
	ReplayHighlightDiscovery = "discovery" // new to the listener this year
	ReplayHighlightLoyalty   = "loyalty"   // a top artist in an earlier year too (HighlightYear)
	ReplayHighlightThrowback = "throwback" // a top artist again, last one in HighlightYear
)

// ReplayReel is a year's highlight reel: the facts its slides tell, each
// zero or nil when Apple did not say (the slide is then left out). Only a
// year has one.
type ReplayReel struct {
	Period ReplayPeriod `json:"period"` // the year
	// Minutes listened in the year and on an average day of it, and how
	// many different songs, artists and albums.
	Minutes      int `json:"minutes"`
	DailyMinutes int `json:"dailyMinutes"`
	Songs        int `json:"songs"`
	Artists      int `json:"artists"`
	Albums       int `json:"albums"`
	// PriorMinutes is the year before's minutes (0 when that year has no
	// Replay): what "more than last year" is said against.
	PriorMinutes int `json:"priorMinutes"`
	// Playlist is the year's Replay playlist.
	Playlist *Item `json:"playlist,omitempty"`

	// Artist, Song and Album are the year's number ones.
	Artist *ReplayReelArtist `json:"artist,omitempty"`
	Song   *ReplayReelSong   `json:"song,omitempty"`
	Album  *ReplayReelAlbum  `json:"album,omitempty"`

	// Months is each month's number one artist, song and album, in
	// calendar order (ReplaySummary.ByMonth). Run is the longest run of
	// consecutive months one artist led, when it is two months or more.
	Months []ReplayMonthTop `json:"months"`
	Run    *ReplayRun       `json:"run,omitempty"`

	// Genres are the year's top genres, best first (five at most); Moods
	// Apple's mood words for the year's listening ("party", "chill"), most
	// frequent first, as Apple sends them.
	Genres []ReplayEntry `json:"genres"`
	Moods  []string      `json:"moods"`

	// Streak is the longest run of days with listening.
	Streak *ReplayStreak `json:"streak,omitempty"`
	// MilestoneCount is how many milestones were reached in the year;
	// Milestones the highest reached of each kind (minutes, songs, artists).
	MilestoneCount int               `json:"milestoneCount"`
	Milestones     []ReplayMilestone `json:"milestones"`

	// Comparison is the year's top artist, song and album beside the year
	// before's (ReplaySummary.Comparison).
	Comparison *ReplayComparison `json:"comparison,omitempty"`

	// FetchedAt and Stale: as ReplayIndex's.
	FetchedAt int64 `json:"fetchedAt"`
	Stale     bool  `json:"stale"`
}

// ReplayReelArtist is the year's top artist.
type ReplayReelArtist struct {
	Entry ReplayEntry `json:"entry"`
	// FirstYear is the first year the listener played the artist (0 when
	// unknown).
	FirstYear int `json:"firstYear"`
	// Highlight is ReplayHighlightDiscovery, ReplayHighlightLoyalty or
	// ReplayHighlightThrowback ("" when Apple names none); HighlightYear the
	// earlier year of a loyalty or throwback (0 when unknown).
	Highlight     string `json:"highlight"`
	HighlightYear int    `json:"highlightYear"`
	// ListenerTop is 100, 500 or 1000 when the listener is among the
	// artist's top that many listeners (0 otherwise); ListenerYears the
	// years they were, oldest first.
	ListenerTop   int   `json:"listenerTop"`
	ListenerYears []int `json:"listenerYears"`
	// AllTime says the artist is also the listener's top artist of all
	// time.
	AllTime bool `json:"allTime"`
}

// ReplayReelSong is the year's top song. PeakMonth is the month (1–12) it
// was played most (0 when unknown).
type ReplayReelSong struct {
	Entry     ReplayEntry `json:"entry"`
	PeakMonth int         `json:"peakMonth"`
}

// ReplayReelAlbum is the year's top album, with its most played song (nil
// when unknown).
type ReplayReelAlbum struct {
	Entry   ReplayEntry `json:"entry"`
	TopSong *Item       `json:"topSong,omitempty"`
}

// ReplayRun is an artist leading consecutive months: From to To (1–12,
// From < To).
type ReplayRun struct {
	Artist Item `json:"artist"`
	From   int  `json:"from"`
	To     int  `json:"to"`
}

// ReplayStreak is a run of consecutive days with listening: Days long,
// from From to To (unix ms, the days' starts in the listener's zone).
type ReplayStreak struct {
	Days int   `json:"days"`
	From int64 `json:"from"`
	To   int64 `json:"to"`
}
