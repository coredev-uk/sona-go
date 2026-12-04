package applemusic

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Replay, as Apple's web player asks for it (music.apple.com/replay,
// replay.music.apple.com): the user's listening in a period, summed up
// by the "music-summaries" routes. They exist on the web player's API
// host only (amp-api; api.music.apple.com answers 404) and need the Music
// User Token. docs/apple-music-reference.md has the routes in full.
//
// A period is All Time ("all-time"), a year ("year-2025") or a month
// ("month-2025-11", no leading zero). Its summary names the views it has
// (meta.views.order), each a ranked list of summaries whose relationships
// point at the catalog resource ranked: top-songs → song-period-summaries
// → songs. The responses are normalised (format[resources]=map), so the
// summary is resources["music-summaries"][id], a view is one of its Views
// and an entry is a Ref into Resources.

// Replay period kinds (ReplayID.Kind, the summary's "period" attribute).
const (
	ReplayAllTime = "all-time"
	ReplayYear    = "year"
	ReplayMonth   = "month"
)

// Replay views.
const (
	ReplayTopArtists        = "top-artists"
	ReplayTopSongs          = "top-songs"
	ReplayTopSongsForMonths = "top-songs-for-months" // a month's own songs (top-songs on a month is the year's)
	ReplayTopAlbums         = "top-albums"
	ReplayTopPlaylists      = "top-playlists"
	ReplayTopStations       = "top-stations"
	ReplayTopGenres         = "top-genres"
	ReplayArtistByMonth     = "top-artist-by-month" // catalog artists, each with the months it topped
	ReplaySongByMonth       = "top-song-by-month"
	ReplayAlbumByMonth      = "top-album-by-month"
	ReplayComparison        = "year-summary-comparison"
	ReplayMilestones        = "achieved-milestones"
	// ReplayMilestonesLive is the milestones view of the current calendar
	// year: the reached ones and the ones under way.
	ReplayMilestonesLive = "achieved-and-in-progress-milestones"
	// ReplayAllTimeTopArtists is All Time's artist chart asked of a year
	// (the highlight reel's "all-time top artist").
	ReplayAllTimeTopArtists = "all-time-top-artists"
)

// Resource types of Replay.
const (
	TypeMusicSummaries    = "music-summaries"
	TypeReplayMilestones  = "music-summaries-milestones"
	TypeArtistPeriod      = "artist-period-summaries"
	TypeSongPeriod        = "song-period-summaries"
	TypeMonthlySongPeriod = "monthly-song-period-summaries"
	TypeAlbumPeriod       = "album-period-summaries"
	TypePlaylistPeriod    = "playlist-period-summaries"
	TypeStationPeriod     = "station-period-summaries"
	TypeGenrePeriod       = "genre-period-summaries"
)

// ReplayID names a period.
type ReplayID struct {
	Kind  string // ReplayAllTime, ReplayYear or ReplayMonth
	Year  int    // 0 for All Time
	Month int    // 1–12 for a month, else 0
}

// ReplayYearID is the period of year y.
func ReplayYearID(y int) ReplayID { return ReplayID{Kind: ReplayYear, Year: y} }

// ReplayMonthID is month m (1–12) of year y.
func ReplayMonthID(y, m int) ReplayID { return ReplayID{Kind: ReplayMonth, Year: y, Month: m} }

// String is Apple's summary ID: "all-time", "year-2025", "month-2025-11".
func (id ReplayID) String() string {
	switch id.Kind {
	case ReplayYear:
		return fmt.Sprintf("year-%d", id.Year)
	case ReplayMonth:
		return fmt.Sprintf("month-%d-%d", id.Year, id.Month)
	}
	return "all-time"
}

// ParseReplayID parses a summary ID in its canonical form ("year-2025",
// "month-2025-1", no leading zeros); ok is false for anything else.
func ParseReplayID(s string) (ReplayID, bool) {
	if s == "all-time" {
		return ReplayID{Kind: ReplayAllTime}, true
	}
	parts := strings.Split(s, "-")
	num := func(p string) (int, bool) {
		n, err := strconv.Atoi(p)
		return n, err == nil && n > 0 && strconv.Itoa(n) == p
	}
	switch {
	case len(parts) == 2 && parts[0] == "year":
		if y, ok := num(parts[1]); ok && len(parts[1]) == 4 {
			return ReplayYearID(y), true
		}
	case len(parts) == 3 && parts[0] == "month":
		y, ok1 := num(parts[1])
		m, ok2 := num(parts[2])
		if ok1 && ok2 && len(parts[1]) == 4 && m <= 12 {
			return ReplayMonthID(y, m), true
		}
	}
	return ReplayID{}, false
}

// ReplayLimit is the most entries a request asks one view for: the
// ceiling Apple enforces (400 40005 "Value must be an integer less than
// or equal to N" above it), so a chart comes whole in one request. Where
// the view has fewer entries than that, they all come; All Time's artists
// (300) page past it with ReplayView.
func ReplayLimit(view string) int {
	switch view {
	case ReplayTopSongs:
		return 100
	case ReplayTopArtists, ReplayTopAlbums, ReplayTopGenres:
		return 30
	case ReplayTopPlaylists, ReplayTopStations:
		return 15
	case ReplayTopSongsForMonths:
		return 100 // a month has 30 at most
	case ReplayArtistByMonth, ReplaySongByMonth, ReplayAlbumByMonth:
		return 12 // a month each (30 at most)
	case ReplayMilestones, ReplayMilestonesLive:
		return 30 // no ceiling; Apple answers 20 at most
	}
	return 0
}

// replayPath is the route of Replay's summaries.
const replayPath = "/v1/me/music-summaries"

// ReplayPeriods lists the years Apple keeps a Replay for, and All Time:
// All Time first, then the years newest first. timezone is the local UTC
// offset ("+01:00"), as the web player sends it. The summaries are in
// resources["music-summaries"]; the response's meta says the latest year
// and whether it has ended (ReplayListMeta).
func ReplayPeriods(ctx context.Context, c *Client, timezone string) (MapResponse, error) {
	return AMPMap(ctx, c, replayPath+"/search", AMPQuery{Extra: url.Values{
		"period":                  {"year,all-time"},
		"fields[music-summaries]": {"period,year,month,name,listenTimeInMinutes"},
		"timezone":                {timezone},
		"omit[resource]":          {"autos"},
	}})
}

// ReplayMonths lists the 12 months of year, empty ones included (with
// Apple's sentence in their description and every count 0).
func ReplayMonths(ctx context.Context, c *Client, year int, timezone string) (MapResponse, error) {
	return AMPMap(ctx, c, replayPath+"/search", AMPQuery{Extra: url.Values{
		"period":         {"month"},
		"year":           {strconv.Itoa(year)},
		"with":           {"emptyMonths"},
		"timezone":       {timezone},
		"omit[resource]": {"autos"},
	}})
}

// ReplayViews are the views a summary of kind is asked for, in no
// particular order (the response's meta.views.order has Apple's). live
// says the period is the newest year Apple has not closed (or one of its
// months), which swaps the milestones view for the one that includes
// milestones under way.
func ReplayViews(kind string, live bool) []string {
	milestones := ReplayMilestones
	if live {
		milestones = ReplayMilestonesLive
	}
	switch kind {
	case ReplayMonth:
		return []string{ReplayTopArtists, ReplayTopSongsForMonths, ReplayTopAlbums, milestones}
	case ReplayYear:
		return []string{
			ReplayTopArtists, ReplayTopSongs, ReplayTopAlbums, ReplayTopPlaylists, ReplayTopStations, ReplayTopGenres,
			ReplayArtistByMonth, ReplaySongByMonth, ReplayAlbumByMonth, ReplayComparison, milestones,
		}
	}
	return []string{ReplayTopArtists, ReplayTopSongs, ReplayTopAlbums}
}

// replayExtra is the vocabulary every summary and view request shares, as
// the web player sends it: which resource each period summary resolves to
// (include[...]), square-cropped artist artwork and playlists' artist
// names.
func replayExtra(kind string) url.Values {
	v := url.Values{
		"include[artist-period-summaries]":   {"artist"},
		"include[album-period-summaries]":    {"album"},
		"include[station-period-summaries]":  {"station"},
		"include[playlist-period-summaries]": {"playlist"},
		"extend[playlists]":                  {"artistNames"},
		"art[url]":                           {"f"},
		"art[artists:url]":                   {"c"},
		"omit[resource]":                     {"autos"},
	}
	if kind == ReplayMonth {
		v.Set("include[monthly-song-period-summaries]", "song")
	} else {
		v.Set("include[song-period-summaries]", "song")
	}
	return v
}

// ReplaySummary fetches period id with its charts, each whole up to
// ReplayLimit (the first 30 of All Time's artists). data[0] is the
// summary. A period Apple has no Replay for is ErrNotFound. live: see
// ReplayViews.
func ReplaySummary(ctx context.Context, c *Client, id ReplayID, live bool) (MapResponse, error) {
	views := ReplayViews(id.Kind, live)
	extra := replayExtra(id.Kind)
	for _, v := range views {
		if n := ReplayLimit(v); n > 0 {
			extra.Set("limit["+v+"]", strconv.Itoa(n))
		}
	}
	q := AMPQuery{Views: views, Extra: extra}
	if id.Kind != ReplayMonth {
		extra.Set("include[music-summaries]", "playlist")
	} else {
		q.With = []string{"emptyMonths"} // an empty month answers with its note, not a 404
	}
	return AMPMap(ctx, c, replayPath+"/"+url.PathEscape(id.String()), q)
}

// ReplayReel fetches what year's highlight reel tells beyond its page
// (ReplaySummary): the number one artist, song and album, the top genres
// and All Time's number one artist, with Apple's highlight extras: the
// daily average, mood tags, listening streaks and the milestone count on
// the summary, its highest milestones (relationship "highest-milestones"),
// the artist's first year and listener insights, the song's peak month
// and the album's most played song (relationship "top-song"). The album
// and artist carry their motion artwork (editorialVideo) when Apple has
// some; the song's album is not included. Apple sends the extras for
// every year it has, though an older year can lack some per entry. A
// year Apple has no Replay for is ErrNotFound.
func ReplayReel(ctx context.Context, c *Client, year int) (MapResponse, error) {
	views := []string{ReplayTopArtists, ReplayTopSongs, ReplayTopAlbums, ReplayTopGenres, ReplayAllTimeTopArtists}
	extra := replayExtra(ReplayYear)
	extra.Set("include[music-summaries]", "playlist,highest-milestones")
	extra.Set("include[album-period-summaries]", "album,top-song")
	extra.Set("extend[artist-period-summaries]", "firstListenYear,insightKinds,insightHistory")
	extra.Set("extend[song-period-summaries]", "peakMonth")
	extra.Set("extend[albums]", "editorialVideo")
	extra.Set("extend[artists]", "editorialVideo")
	for _, v := range []string{ReplayTopArtists, ReplayTopSongs, ReplayTopAlbums, ReplayAllTimeTopArtists} {
		extra.Set("limit["+v+"]", "1")
	}
	extra.Set("limit["+ReplayTopGenres+"]", "5")
	q := AMPQuery{
		Views:  views,
		Extend: []string{"dailyAverageListenTimeInMinutes", "editorialTags", "achievedMilestoneCount", "listeningStreaks"},
		Extra:  extra,
	}
	return AMPMap(ctx, c, replayPath+"/"+url.PathEscape(ReplayYearID(year).String()), q)
}

// ReplayView fetches a page of one view of period id: ReplayLimit entries
// from offset. data holds the entries' references and Next is set when
// more follow. An offset past the end is ErrNotFound.
func ReplayView(ctx context.Context, c *Client, id ReplayID, view string, offset int) (MapResponse, error) {
	q := AMPQuery{Limit: ReplayLimit(view), Offset: offset, Extra: replayExtra(id.Kind)}
	return AMPMap(ctx, c, replayPath+"/"+url.PathEscape(id.String())+"/view/"+url.PathEscape(view), q)
}

// ReplayAttributes are a music-summaries resource's attributes: a period
// of the list or the summary of a period. The counts are 0 when Apple
// leaves them out (All Time has no genre, playlist or station counts).
type ReplayAttributes struct {
	Name                string `json:"name"`
	Period              string `json:"period"` // ReplayAllTime, ReplayYear or ReplayMonth
	Year                int    `json:"year"`
	Month               int    `json:"month"`
	ListenTimeInMinutes int    `json:"listenTimeInMinutes"`
	UniqueSongCount     int    `json:"uniqueSongCount"`
	UniqueArtistCount   int    `json:"uniqueArtistCount"`
	UniqueAlbumCount    int    `json:"uniqueAlbumCount"`
	UniqueGenreCount    int    `json:"uniqueGenreCount"`
	UniquePlaylistCount int    `json:"uniquePlaylistCount"`
	UniqueStationCount  int    `json:"uniqueStationCount"`
	// Description is Apple's sentence for a period with no Replay to show
	// (a month in progress, a month with too little listening); such a
	// period has no entries.
	Description string `json:"description"`
}

// ReplayReelAttributes are the highlight extras of a year's summary
// (ReplayReel).
type ReplayReelAttributes struct {
	DailyAverageListenTimeInMinutes int `json:"dailyAverageListenTimeInMinutes"`
	AchievedMilestoneCount          int `json:"achievedMilestoneCount"`
	// EditorialTags are mood words ("party"), most frequent first.
	EditorialTags []struct {
		Tag       string `json:"tag"`
		Frequency int    `json:"frequency"`
	} `json:"editorialTags"`
	ListeningStreaks []ReplayStreak `json:"listeningStreaks"`
}

// ReplayStreak is a run of days with listening. The dates are calendar
// days ("2025-03-01") with no zone: the listener's own days.
type ReplayStreak struct {
	StartDate    string `json:"startDate"`
	EndDate      string `json:"endDate"`
	LengthInDays int    `json:"lengthInDays"`
}

// ReplayListMeta is the meta of the period list: the newest year Apple has
// and whether that year's Replay is final.
type ReplayListMeta struct {
	LatestYear  int  `json:"latestYear"`
	IsEndOfYear bool `json:"isEndOfYear"`
}

// ReplayListMeta decodes the period lists' meta.
func (m MapResponse) ReplayListMeta() ReplayListMeta {
	var out ReplayListMeta
	_ = json.Unmarshal(m.Meta, &out)
	return out
}

// ReplayViewOrder is the summary's views in Apple's order
// (meta.views.order); nil when it names none.
func (n Node) ReplayViewOrder() []string {
	var m struct {
		Views struct {
			Order []string `json:"order"`
		} `json:"views"`
	}
	_ = json.Unmarshal(n.Meta, &m)
	return m.Views.Order
}

// ReplayViewCount is how many entries the view has in all (meta.count,
// not the page's size); 0 when Apple says none.
func (r NodeRel) ReplayViewCount() int {
	var m struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(r.Meta, &m)
	return m.Count
}

// ReplayComparisonOrder is the comparison view's summary types in Apple's
// order (meta.comparisonOrder); nil when it names none.
func (r NodeRel) ReplayComparisonOrder() []string {
	var m struct {
		Order []struct {
			Type string `json:"type"`
		} `json:"comparisonOrder"`
	}
	_ = json.Unmarshal(r.Meta, &m)
	out := make([]string, len(m.Order))
	for i, o := range m.Order {
		out[i] = o.Type
	}
	return out
}

// ReplayViewYears is the comparison view's year and the year before it
// (attributes.year, attributes.priorYear; strings in Apple's reply).
func (r NodeRel) ReplayViewYears() (year, prior int) {
	var a struct {
		Year  json.Number `json:"year"`
		Prior json.Number `json:"priorYear"`
	}
	_ = json.Unmarshal(r.Attributes, &a)
	year, _ = strconv.Atoi(a.Year.String())
	prior, _ = strconv.Atoi(a.Prior.String())
	return year, prior
}

// ReplayHighlight is a view's highlight (attributes.highlights): Kind
// "discovery", "loyalty" or "throwback", in CurrentYear, with PastYear the
// earlier year it looks back to (0 for a discovery).
type ReplayHighlight struct {
	Kind        string `json:"kind"`
	CurrentYear int    `json:"currentYear"`
	PastYear    int    `json:"pastYear"`
}

// ReplayHighlights are the view's highlights; nil when it has none.
func (r NodeRel) ReplayHighlights() []ReplayHighlight {
	var a struct {
		Highlights []ReplayHighlight `json:"highlights"`
	}
	_ = json.Unmarshal(r.Attributes, &a)
	return a.Highlights
}

// ReplayEntryAttributes are a ranked entry's attributes (a *-period-summaries
// resource). Song summaries carry plays only; the others minutes too. A
// genre summary names its genre here (the genre relationship is empty for
// sub-genres the catalog does not know). Year is a string in Apple's reply.
type ReplayEntryAttributes struct {
	ListenTimeInMinutes int         `json:"listenTimeInMinutes"`
	PlayCount           int         `json:"playCount"`
	FirstPlayed         string      `json:"firstPlayed"`
	LastPlayed          string      `json:"lastPlayed"`
	GenreName           string      `json:"genreName"`
	Year                json.Number `json:"year"`
	// The highlight extras (ReplayReel): an artist's first year of
	// listening and listener insights, a song's month of most plays (1–12).
	FirstListenYear int                    `json:"firstListenYear"`
	PeakMonth       int                    `json:"peakMonth"`
	InsightKinds    []string               `json:"insightKinds"`
	InsightHistory  []ReplayInsightHistory `json:"insightHistory"`
}

// Replay listener insights (ReplayEntryAttributes.InsightKinds): the
// listener is among the artist's top N listeners.
const (
	ReplayTop100Listener  = "top-100-listener"
	ReplayTop500Listener  = "top-500-listener"
	ReplayTop1000Listener = "top-1000-listener"
)

// ReplayInsightHistory is the years an insight was achieved.
type ReplayInsightHistory struct {
	Kind            string `json:"kind"`
	AchievedYears   []int  `json:"achievedYears"`
	OccurrenceCount int    `json:"occurrenceCount"`
}

// FirstPlayedMillis and LastPlayedMillis are the dates as Unix ms (0 when
// Apple gives none or an unreadable one).
func (a ReplayEntryAttributes) FirstPlayedMillis() int64 { return replayMillis(a.FirstPlayed) }
func (a ReplayEntryAttributes) LastPlayedMillis() int64  { return replayMillis(a.LastPlayed) }

// ReplayMilestoneAttributes are a milestone's attributes. Value is the
// threshold as a string ("250"); Status is "achieved" or "in-progress".
type ReplayMilestoneAttributes struct {
	Kind                string `json:"kind"` // "listen-time", "song" or "artist"
	Status              string `json:"status"`
	Value               string `json:"value"`
	DateReached         string `json:"dateReached"`
	ListenTimeInMinutes int    `json:"listenTimeInMinutes"`
}

// DateReachedMillis is DateReached as Unix ms (0 when none).
func (a ReplayMilestoneAttributes) DateReachedMillis() int64 { return replayMillis(a.DateReached) }

// replayMillis is one of Replay's dates as Unix ms, 0 when it is empty or
// not a date. A milestone's dateReached is a day with no time
// ("2026-02-01", checked 2026-12-02), read as midnight UTC; a time
// (RFC 3339) is read as it is.
func replayMillis(s string) int64 {
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

// ReplayTopMonths are the months a by-month entry topped (meta.months), in
// Apple's order.
func (r Ref) ReplayTopMonths() []int {
	var m struct {
		Months []int `json:"months"`
	}
	_ = json.Unmarshal(r.Meta, &m)
	return m.Months
}
