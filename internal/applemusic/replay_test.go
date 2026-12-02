package applemusic

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseReplayID(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want ReplayID
		ok   bool
	}{
		{"all-time", ReplayID{Kind: ReplayAllTime}, true},
		{"year-2025", ReplayYearID(2025), true},
		{"month-2025-11", ReplayMonthID(2025, 11), true},
		{"month-2025-1", ReplayMonthID(2025, 1), true},
		{"month-2025-01", ReplayID{}, false}, // Apple's ID has no leading zero
		{"month-2025-13", ReplayID{}, false},
		{"month-2025-0", ReplayID{}, false},
		{"year-25", ReplayID{}, false},
		{"year-2025-1", ReplayID{}, false},
		{"year-", ReplayID{}, false},
		{"week-2025-1", ReplayID{}, false},
		{"", ReplayID{}, false},
	} {
		got, ok := ParseReplayID(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseReplayID(%q) = %+v, %v; want %+v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
		if ok && got.String() != tc.in {
			t.Errorf("%q round-trips to %q", tc.in, got.String())
		}
	}
}

func TestReplayRequests(t *testing.T) {
	var path string
	var q url.Values
	c, _, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, q = r.URL.Path, r.URL.Query()
		_, _ = w.Write([]byte(`{"data":[],"resources":{}}`))
	}))
	c.AMPBase = c.Base
	c.Language = func() string { return "en-GB" }
	ctx := t.Context()

	if _, err := ReplayPeriods(ctx, c, "+01:00"); err != nil {
		t.Fatal(err)
	}
	if path != "/v1/me/music-summaries/search" || q.Get("period") != "year,all-time" || q.Get("timezone") != "+01:00" ||
		q.Get("l") != "en-GB" || q.Get("platform") != "web" || q.Get("format[resources]") != "map" {
		t.Errorf("periods: %s?%v", path, q)
	}
	if _, err := ReplayMonths(ctx, c, 2025, "-05:00"); err != nil {
		t.Fatal(err)
	}
	if q.Get("period") != "month" || q.Get("year") != "2025" || q.Get("with") != "emptyMonths" || q.Get("timezone") != "-05:00" || q.Get("l") != "en-GB" {
		t.Errorf("months: %s?%v", path, q)
	}

	// Every view at its ceiling: Apple answers 400 above it.
	for _, tc := range []struct {
		id    ReplayID
		live  bool
		views string
		with  string
	}{
		{ReplayID{Kind: ReplayAllTime}, false, "top-artists,top-songs,top-albums", ""},
		{ReplayYearID(2025), false, "top-artists,top-songs,top-albums,top-playlists,top-stations,top-genres,top-artist-by-month,top-song-by-month,top-album-by-month,year-summary-comparison,achieved-milestones", ""},
		{ReplayYearID(2026), true, "top-artists,top-songs,top-albums,top-playlists,top-stations,top-genres,top-artist-by-month,top-song-by-month,top-album-by-month,year-summary-comparison,achieved-and-in-progress-milestones", ""},
		{ReplayMonthID(2025, 11), false, "top-artists,top-songs-for-months,top-albums,achieved-milestones", "emptyMonths"},
	} {
		if _, err := ReplaySummary(ctx, c, tc.id, tc.live); err != nil {
			t.Fatal(err)
		}
		if path != "/v1/me/music-summaries/"+tc.id.String() || q.Get("views") != tc.views || q.Get("with") != tc.with {
			t.Errorf("%s: %s?%v", tc.id, path, q)
		}
		for _, v := range strings.Split(tc.views, ",") {
			// The comparison has no limit: it is always one pair of each.
			want := ""
			if n := ReplayLimit(v); n > 0 {
				want = strconv.Itoa(n)
			} else if v != ReplayComparison {
				t.Errorf("%s: no limit for %s", tc.id, v)
			}
			if q.Get("limit["+v+"]") != want {
				t.Errorf("%s: limit[%s] = %q, want %q", tc.id, v, q.Get("limit["+v+"]"), want)
			}
		}
		if q.Get("art[artists:url]") != "c" || q.Get("extend[playlists]") != "artistNames" || q.Get("l") != "en-GB" {
			t.Errorf("%s: %v", tc.id, q)
		}
		if (tc.id.Kind == ReplayMonth) != (q.Get("include[monthly-song-period-summaries]") == "song") ||
			(tc.id.Kind == ReplayMonth) == (q.Get("include[song-period-summaries]") == "song") {
			t.Errorf("%s: song include = %v", tc.id, q)
		}
		if tc.id.Kind != ReplayMonth && q.Get("include[music-summaries]") != "playlist" {
			t.Errorf("%s: no playlist include: %v", tc.id, q)
		}
	}

	// A page of a view: the ceiling, from an offset.
	if _, err := ReplayView(ctx, c, ReplayID{Kind: ReplayAllTime}, ReplayTopArtists, 60); err != nil {
		t.Fatal(err)
	}
	if path != "/v1/me/music-summaries/all-time/view/top-artists" || q.Get("limit") != "30" || q.Get("offset") != "60" || q.Get("include[artist-period-summaries]") != "artist" {
		t.Errorf("view: %s?%v", path, q)
	}
}

func TestReplayViewsOfKinds(t *testing.T) {
	// Charts, by-month, comparison and milestones for a year; a month has
	// its own songs; All Time only the three charts.
	if got := ReplayViews(ReplayMonth, false); !slices.Contains(got, ReplayTopSongsForMonths) || slices.Contains(got, ReplayTopSongs) {
		t.Errorf("month views = %v", got)
	}
	if got := ReplayViews(ReplayAllTime, true); len(got) != 3 {
		t.Errorf("all-time views = %v", got)
	}
}

func TestReplayResponseHelpers(t *testing.T) {
	const body = `{"data":[{"id":"year-2025","type":"music-summaries"}],
	 "meta":{"latestYear":2026,"isEndOfYear":false},
	 "resources":{"music-summaries":{"year-2025":{"id":"year-2025","type":"music-summaries",
	  "attributes":{"name":"2025","period":"year","year":2025,"listenTimeInMinutes":7,"description":"Soon."},
	  "meta":{"views":{"order":["top-artists","year-summary-comparison"]}},
	  "views":{
	   "top-artists":{"meta":{"count":300,"types":null},"next":"/v1/x?offset=30","data":[{"id":"a","type":"artist-period-summaries"}]},
	   "top-artist-by-month":{"data":[{"id":"9","type":"artists","meta":{"months":[1,4]}}]},
	   "year-summary-comparison":{"attributes":{"year":"2025","priorYear":"2024"},
	     "meta":{"comparisonOrder":[{"type":"song-period-summaries","title":"x"},{"type":"artist-period-summaries","title":"y"}]},"data":[]}}}}}}`
	var r MapResponse
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	if m := r.ReplayListMeta(); m.LatestYear != 2026 || m.IsEndOfYear {
		t.Errorf("list meta = %+v", m)
	}
	n := r.Primary()[0]
	var a ReplayAttributes
	if err := n.Attrs(&a); err != nil || a.Name != "2025" || a.Period != ReplayYear || a.Year != 2025 || a.ListenTimeInMinutes != 7 || a.Description != "Soon." {
		t.Errorf("attributes = %+v, %v", a, err)
	}
	if got := n.ReplayViewOrder(); !slices.Equal(got, []string{"top-artists", "year-summary-comparison"}) {
		t.Errorf("order = %v", got)
	}
	if v := n.Views["top-artists"]; v.ReplayViewCount() != 300 || v.Next == "" || len(v.Data) != 1 {
		t.Errorf("view = %+v (count %d)", v, v.ReplayViewCount())
	}
	if m := n.Views["top-artist-by-month"].Data[0].ReplayTopMonths(); !slices.Equal(m, []int{1, 4}) {
		t.Errorf("months = %v", m)
	}
	cmp := n.Views["year-summary-comparison"]
	if got := cmp.ReplayComparisonOrder(); !slices.Equal(got, []string{"song-period-summaries", "artist-period-summaries"}) {
		t.Errorf("comparison order = %v", got)
	}
	if y, p := cmp.ReplayViewYears(); y != 2025 || p != 2024 {
		t.Errorf("years = %d %d (Apple sends strings)", y, p)
	}
	// Apple's dates are text, and an entry's year a string.
	var e ReplayEntryAttributes
	if err := json.Unmarshal([]byte(`{"playCount":3,"firstPlayed":"2025-01-02T10:00:00Z","lastPlayed":"nonsense","year":"2025"}`), &e); err != nil {
		t.Fatal(err)
	}
	if e.FirstPlayedMillis() != 1735812000000 || e.LastPlayedMillis() != 0 || e.Year.String() != "2025" {
		t.Errorf("entry = %+v (%d)", e, e.FirstPlayedMillis())
	}
	// A milestone's date is a day with no time: midnight UTC.
	m := ReplayMilestoneAttributes{DateReached: "2025-06-01"}
	if got, want := m.DateReachedMillis(), time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC).UnixMilli(); got != want {
		t.Errorf("a day's date = %d, want %d", got, want)
	}
	// A view survives a round trip through the cache.
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back MapResponse
	if err := json.Unmarshal(b, &back); err != nil || back.Primary()[0].Views["top-artists"].ReplayViewCount() != 300 {
		t.Errorf("round trip: %v", err)
	}
}

func TestReplayReelRequest(t *testing.T) {
	var path string
	var q url.Values
	c, _, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, q = r.URL.Path, r.URL.Query()
		_, _ = w.Write([]byte(`{"data":[],"resources":{}}`))
	}))
	c.AMPBase = c.Base
	if _, err := ReplayReel(t.Context(), c, 2025); err != nil {
		t.Fatal(err)
	}
	if path != "/v1/me/music-summaries/year-2025" || q.Get("format[resources]") != "map" {
		t.Errorf("reel: %s?%v", path, q)
	}
	for k, want := range map[string]string{
		"views":                           "top-artists,top-songs,top-albums,top-genres,all-time-top-artists",
		"extend":                          "dailyAverageListenTimeInMinutes,editorialTags,achievedMilestoneCount,listeningStreaks",
		"extend[artist-period-summaries]": "firstListenYear,insightKinds,insightHistory",
		"extend[song-period-summaries]":   "peakMonth",
		"extend[albums]":                  "editorialVideo",
		"extend[artists]":                 "editorialVideo",
		"include[music-summaries]":        "playlist,highest-milestones",
		"include[album-period-summaries]": "album,top-song",
		"include[song-period-summaries]":  "song",
		"limit[top-artists]":              "1",
		"limit[all-time-top-artists]":     "1",
		"limit[top-genres]":               "5",
	} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
}

func TestReplayReelHelpers(t *testing.T) {
	var rel NodeRel
	if err := json.Unmarshal([]byte(`{"attributes":{"highlights":[{"kind":"loyalty","currentYear":2025,"pastYear":2023}]},"data":[]}`), &rel); err != nil {
		t.Fatal(err)
	}
	if h := rel.ReplayHighlights(); len(h) != 1 || h[0] != (ReplayHighlight{Kind: "loyalty", CurrentYear: 2025, PastYear: 2023}) {
		t.Errorf("highlights = %+v", h)
	}
	if h := (NodeRel{}).ReplayHighlights(); h != nil {
		t.Errorf("no attributes: %+v", h)
	}
	var e ReplayEntryAttributes
	if err := json.Unmarshal([]byte(`{"firstListenYear":2019,"peakMonth":7,"insightKinds":["top-500-listener"],
	 "insightHistory":[{"kind":"top-500-listener","achievedYears":[2024,2025],"occurrenceCount":2}]}`), &e); err != nil {
		t.Fatal(err)
	}
	if e.FirstListenYear != 2019 || e.PeakMonth != 7 || !slices.Equal(e.InsightKinds, []string{ReplayTop500Listener}) ||
		len(e.InsightHistory) != 1 || !slices.Equal(e.InsightHistory[0].AchievedYears, []int{2024, 2025}) {
		t.Errorf("entry = %+v", e)
	}
	var a ReplayReelAttributes
	if err := json.Unmarshal([]byte(`{"dailyAverageListenTimeInMinutes":80,"achievedMilestoneCount":4,
	 "editorialTags":[{"tag":"party","frequency":9}],"listeningStreaks":[{"startDate":"2025-03-01","endDate":"2025-03-20","lengthInDays":20}]}`), &a); err != nil {
		t.Fatal(err)
	}
	if a.DailyAverageListenTimeInMinutes != 80 || a.AchievedMilestoneCount != 4 || len(a.EditorialTags) != 1 || a.EditorialTags[0].Tag != "party" ||
		len(a.ListeningStreaks) != 1 || a.ListeningStreaks[0] != (ReplayStreak{StartDate: "2025-03-01", EndDate: "2025-03-20", LengthInDays: 20}) {
		t.Errorf("reel attributes = %+v", a)
	}
}
