package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/artwork"
	"github.com/coredev-uk/sona-go/internal/auth"
	"github.com/coredev-uk/sona-go/internal/db"
)

// fakeReplay serves the made-up Replay fixtures in testdata/replay as
// amp-api would, and keeps the requests it saw. A period with no fixture
// is Apple's 404.
type fakeReplay struct {
	t    *testing.T
	mu   sync.Mutex
	seen []*url.URL
	// status, when non-zero, fails every request with it.
	status int
	// drop lists resource ids left out of every response's resources: an
	// entry whose resource did not come.
	drop []string
}

func (f *fakeReplay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.seen = append(f.seen, r.URL)
	status := f.status
	f.mu.Unlock()
	if status != 0 {
		http.Error(w, `{"errors":[{"code":"`+fmt.Sprint(status)+`"}]}`, status)
		return
	}
	q := r.URL.Query()
	if q.Get("platform") != "web" || q.Get("format[resources]") != "map" {
		f.t.Errorf("%s: missing platform/map: %s", r.URL.Path, r.URL.RawQuery)
	}
	const base = "/v1/me/music-summaries"
	rest, ok := strings.CutPrefix(r.URL.Path, base+"/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	file := ""
	switch parts := strings.Split(rest, "/"); {
	case rest == "search" && q.Get("period") == "year,all-time":
		file = "index.json"
	case rest == "search" && q.Get("period") == "month":
		file = "months-" + q.Get("year") + ".json"
	case len(parts) == 1 && strings.Contains(q.Get("include[music-summaries]"), "highest-milestones"):
		file = "reel-" + parts[0] + ".json"
	case len(parts) == 1:
		file = "summary-" + parts[0] + ".json"
	case len(parts) == 3 && parts[1] == "view":
		file = "view-" + parts[0] + "-" + parts[2] + "-" + q.Get("offset") + ".json"
	}
	b, err := os.ReadFile(filepath.Join("testdata", "replay", file))
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":[{"title":"Resource Not Found","status":"404","code":"40400"}]}`))
		return
	}
	if len(f.drop) > 0 {
		b = dropResources(f.t, b, f.drop)
	}
	_, _ = w.Write(b)
}

// dropResources removes the resources with the ids from a response.
func dropResources(t *testing.T, b []byte, ids []string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	res, _ := doc["resources"].(map[string]any)
	for _, group := range res {
		for _, id := range ids {
			delete(group.(map[string]any), id)
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// paths are the request paths seen so far (with the view's offset).
func (f *fakeReplay) paths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.seen))
	for i, u := range f.seen {
		out[i] = strings.TrimPrefix(u.Path, "/v1/me/music-summaries/")
		if o := u.Query().Get("offset"); o != "" {
			out[i] += "@" + o
		}
	}
	return out
}

// last is the query of the latest request.
func (f *fakeReplay) last() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seen[len(f.seen)-1].Query()
}

type replayEnv struct {
	s    *ReplayService
	amp  *fakeReplay
	now  *time.Time
	gate *Gate
}

func newReplayEnv(t *testing.T, signedIn bool) replayEnv {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "sona.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	amp := &fakeReplay{t: t}
	srv := httptest.NewServer(amp)
	t.Cleanup(srv.Close)
	api := applemusic.New(srv.Client(), staticToken{}, func() string {
		if signedIn {
			return "mut"
		}
		return ""
	})
	api.Base, api.AMPBase = srv.URL, srv.URL
	api.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	art, err := artwork.New(artwork.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.FixedZone("", 3600))
	gate := NewGate(time.Hour, nil)
	gate.Open()
	e := &Env{
		Deps: Deps{
			DB: d, API: api, Auth: &auth.Manager{}, Art: art, Gate: gate,
			Storefront: func() string { return "gb" },
			Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			Now:        func() time.Time { return now },
		},
		m: mapper{art: art},
	}
	return replayEnv{s: newReplayService(e), amp: amp, now: &now, gate: gate}
}

func chartOf(t *testing.T, s ReplaySummary, view string) ReplayChart {
	t.Helper()
	for _, c := range s.Charts {
		if c.View == view {
			return c
		}
	}
	t.Fatalf("no %s chart in %v", view, chartViews(s))
	return ReplayChart{}
}

func chartViews(s ReplaySummary) []string {
	out := make([]string, len(s.Charts))
	for i, c := range s.Charts {
		out[i] = c.View
	}
	return out
}

// entryRows describes entries as "rank name move" (move: up2, down1, same,
// new, or - when unknown), for comparing a chart in one line.
func entryRows(es []ReplayEntry) string {
	rows := make([]string, len(es))
	for i, e := range es {
		move := "-"
		switch e.Move.Kind {
		case ReplayMoveUp, ReplayMoveDown:
			move = fmt.Sprintf("%s%d/was%d", e.Move.Kind, e.Move.By, e.Move.Was)
		case ReplayMoveSame:
			move = fmt.Sprintf("same/was%d", e.Move.Was)
		case ReplayMoveNew:
			move = "new"
		}
		rows[i] = fmt.Sprintf("%d %s %s", e.Rank, cmpName(e), move)
	}
	return strings.Join(rows, " | ")
}

func cmpName(e ReplayEntry) string {
	if e.Genre != "" {
		return e.Genre
	}
	return e.Item.Name
}

func TestReplayIndex(t *testing.T) {
	env := newReplayEnv(t, true)
	idx, err := env.s.Index(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range idx.Periods {
		ids = append(ids, p.ID+":"+p.Kind)
	}
	if got := strings.Join(ids, " "); got != "all-time:all-time year-2026:year year-2025:year year-2023:year" {
		t.Errorf("periods = %s", got)
	}
	if p := idx.Periods[1]; p.Name != "2026" || p.Year != 2026 || p.Minutes != 31000 || p.Month != 0 {
		t.Errorf("2026 = %+v", p)
	}
	if p := idx.Periods[0]; p.Name != "All Time" || p.Year != 0 {
		t.Errorf("all time = %+v", p)
	}
	if idx.LatestYear != 2026 || idx.YearEnded || idx.FetchedAt == 0 || idx.Stale {
		t.Errorf("index = %+v", idx)
	}
	// As the site asks: the local offset, no month, the fields it shows.
	q := env.amp.last()
	if q.Get("timezone") != "+01:00" || q.Get("period") != "year,all-time" || q.Get("fields[music-summaries]") == "" {
		t.Errorf("query = %v", q)
	}
}

func TestReplayMonths(t *testing.T) {
	env := newReplayEnv(t, true)
	ms, err := env.s.Months(t.Context(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 12 {
		t.Fatalf("%d months", len(ms))
	}
	for i, m := range ms {
		if m.Month != i+1 || m.Kind != ReplayMonth || m.Year != 2026 || m.ID != fmt.Sprintf("month-2026-%d", i+1) {
			t.Errorf("month %d = %+v", i+1, m)
		}
	}
	if m := ms[0]; m.Name != "January" || m.Minutes != 1001 || m.Note != "" {
		t.Errorf("January = %+v", m)
	}
	// Empty months carry Apple's sentence and no minutes.
	for _, c := range []struct {
		month int
		note  string
	}{{6, "You didn't listen enough this month."}, {12, "December Replay is still in progress. Check back in early January."}} {
		if m := ms[c.month-1]; m.Minutes != 0 || m.Note != c.note {
			t.Errorf("month %d = %+v", c.month, m)
		}
	}
	q := env.amp.last()
	if q.Get("year") != "2026" || q.Get("with") != "emptyMonths" || q.Get("period") != "month" || q.Get("timezone") != "+01:00" {
		t.Errorf("query = %v", q)
	}

	// A year with no Replay is not asked for.
	n := len(env.amp.paths())
	if _, err := env.s.Months(t.Context(), 2024); !errors.Is(err, applemusic.ErrNotFound) {
		t.Errorf("2024: %v, want not found", err)
	}
	if got := env.amp.paths(); len(got) != n {
		t.Errorf("a year not in the index went to Apple: %v", got[n:])
	}
}

func TestReplayYear(t *testing.T) {
	env := newReplayEnv(t, true)
	sum, err := env.s.Summary(t.Context(), "year-2026")
	if err != nil {
		t.Fatal(err)
	}
	if p := sum.Period; p.ID != "year-2026" || p.Kind != ReplayYear || p.Year != 2026 || p.Name != "2026" || p.Note != "" {
		t.Errorf("period = %+v", p)
	}
	if sum.Minutes != 31000 || sum.Songs != 1500 || sum.Artists != 400 || sum.Albums != 120 || sum.Genres != 30 || sum.Playlists != 12 || sum.Stations != 5 {
		t.Errorf("totals = %+v", sum)
	}
	if sum.FirstYear != 0 || sum.FetchedAt == 0 || sum.Stale {
		t.Errorf("FirstYear/FetchedAt/Stale = %d %d %v", sum.FirstYear, sum.FetchedAt, sum.Stale)
	}

	// Charts in Apple's order; by-month, comparison and milestones are not
	// charts.
	if got := strings.Join(chartViews(sum), " "); got != "top-artists top-songs top-albums top-playlists top-stations top-genres" {
		t.Fatalf("charts = %s", got)
	}
	for view, kind := range map[string]string{
		"top-artists": ReplayArtists, "top-songs": ReplaySongs, "top-albums": ReplayAlbums,
		"top-playlists": ReplayPlaylists, "top-stations": ReplayStations, "top-genres": ReplayGenres,
	} {
		if c := chartOf(t, sum, view); c.Kind != kind || c.Next {
			t.Errorf("%s: kind %q next %v", view, c.Kind, c.Next)
		}
	}

	// Rank from 1 in Apple's order; movement against 2025 (artists then:
	// Kai, Mira, Ivy; songs: Slow Tide, Glass Hours, Paper Lanterns, North
	// Window; albums: Tidework, Lantern Season; genres: Rock, Pop).
	for view, want := range map[string]string{
		"top-artists": "1 Mira Vale up1/was2 | 2 Kai Moreno down1/was1 | 3 Ivy Lane same/was3 | 4 Noor Hale new",
		"top-songs": "1 Paper Lanterns up2/was3 | 2 Slow Tide down1/was1 | 3 Glass Hours down1/was2 | " +
			"4 North Window same/was4 | 5 Harbour Lights new",
		"top-albums": "1 Lantern Season up1/was2 | 2 Window Light new",
		"top-genres": "1 Pop up1/was2 | 2 Rock down1/was1 | 3 Bossa Nova new",
		// Nothing of these in 2025: its chart is empty, so nothing to move from.
		"top-playlists": "1 Evening Drive -",
		"top-stations":  "1 Mira Vale Station -",
	} {
		if got := entryRows(chartOf(t, sum, view).Entries); got != want {
			t.Errorf("%s:\n got %s\nwant %s", view, got, want)
		}
	}
	if sum.Compared == nil || sum.Compared.ID != "year-2025" || sum.Compared.Kind != ReplayYear || sum.Compared.Name != "2025" {
		t.Errorf("compared = %+v", sum.Compared)
	}

	// Items are ordinary Items; minutes for the others, plays for songs; a
	// genre has a name and no Item.
	artists := chartOf(t, sum, "top-artists")
	if a := artists.Entries[0]; a.Item.Kind != ItemArtist || a.Item.Artist == nil || a.Item.ID != "2000000001" || a.Minutes != 1000 || a.Plays != 500 {
		t.Errorf("top artist = %+v", a)
	}
	if a := artists.Entries[0]; a.FirstPlayed != time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC).UnixMilli() ||
		a.LastPlayed != time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC).UnixMilli() {
		t.Errorf("played = %d %d", a.FirstPlayed, a.LastPlayed)
	}
	if artists.Total != 4 {
		t.Errorf("total = %d", artists.Total)
	}
	if s := chartOf(t, sum, "top-songs").Entries[0]; s.Item.Kind != ItemSong || s.Item.Song == nil || s.Item.Song.CatalogID != "1000000001" || s.Item.Subtitle != "Mira Vale" || s.Minutes != 0 || s.Plays != 140 {
		t.Errorf("top song = %+v", s)
	}
	if al := chartOf(t, sum, "top-albums").Entries[0]; al.Item.Kind != ItemAlbum || al.Item.Album == nil || al.Minutes != 600 {
		t.Errorf("top album = %+v", al)
	}
	if p := chartOf(t, sum, "top-playlists").Entries[0]; p.Item.Kind != ItemPlaylist || p.Item.Playlist == nil || p.Item.ID != "pl.fixture0001" {
		t.Errorf("top playlist = %+v", p)
	}
	if st := chartOf(t, sum, "top-stations").Entries[0]; st.Item.Kind != ItemStation || st.Item.Station == nil {
		t.Errorf("top station = %+v", st)
	}
	genres := chartOf(t, sum, "top-genres")
	if g := genres.Entries[0]; g.Genre != "Pop" || g.Item.Kind != "" || g.Minutes != 1200 || g.Plays != 900 {
		t.Errorf("top genre = %+v", g)
	}
	// A genre the catalog does not know is named all the same.
	if g := genres.Entries[2]; g.Genre != "Bossa Nova" || g.Item.Kind != "" {
		t.Errorf("sub-genre = %+v", g)
	}

	// The Replay playlist is a catalog playlist Item.
	if p := sum.Playlist; p == nil || p.Kind != ItemPlaylist || p.ID != "pl.rp-Fixture2026" || p.Playlist == nil || p.Name != "Replay Your Top Songs of 2026" {
		t.Errorf("playlist = %+v", p)
	}

	// By month: calendar order, a month with none absent, a month out of
	// range ignored; a pick that topped two months is in both.
	var by []string
	for _, m := range sum.ByMonth {
		row := fmt.Sprintf("%d", m.Month)
		for _, it := range []*Item{m.Artist, m.Song, m.Album} {
			if it != nil {
				row += " " + it.Name
			} else {
				row += " -"
			}
		}
		by = append(by, row)
	}
	if got, want := strings.Join(by, " | "), "1 Mira Vale Paper Lanterns - | 2 Mira Vale Slow Tide Lantern Season | 3 Kai Moreno Slow Tide Window Light"; got != want {
		t.Errorf("by month:\n got %s\nwant %s", got, want)
	}

	// "Remember last year?": the number one of 2026 beside 2025's.
	cmp := sum.Comparison
	if cmp == nil || cmp.Year != 2026 || cmp.PriorYear != 2025 || len(cmp.Pairs) != 3 {
		t.Fatalf("comparison = %+v", cmp)
	}
	for i, want := range []struct{ kind, this, prior string }{
		{ReplayArtists, "Mira Vale", "Kai Moreno"}, {ReplaySongs, "Paper Lanterns", "Slow Tide"}, {ReplayAlbums, "Lantern Season", "Tidework"},
	} {
		p := cmp.Pairs[i]
		if p.Kind != want.kind || p.This.Item.Name != want.this || p.Prior.Item.Name != want.prior || p.This.Rank != 1 || p.Prior.Rank != 1 {
			t.Errorf("pair %d = %s %s/%s", i, p.Kind, p.This.Item.Name, p.Prior.Item.Name)
		}
	}
	if p := cmp.Pairs[0]; p.This.Minutes != 1000 || p.Prior.Minutes != 900 || p.This.Plays != 500 {
		t.Errorf("artist pair = %+v", p)
	}

	// Milestones in Apple's order: one reached, one under way; one with a
	// value that is no number is left out.
	want := []ReplayMilestone{
		{ID: "year-2026-listen-time-1000", Kind: ReplayMilestoneMinutes, Value: 1000, Reached: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), Minutes: 1000},
		{ID: "year-2026-artist-unique-count-250", Kind: ReplayMilestoneArtists, Value: 250, InProgress: true},
	}
	if !slices.Equal(sum.Milestones, want) {
		t.Errorf("milestones = %+v", sum.Milestones)
	}

	// The requests: every chart whole at its ceiling; the year Apple has
	// not closed asks for the milestones under way, and the finished year
	// before it (fetched for the movements) only for the ones reached;
	// Apple is told the language-free vocabulary the site sends.
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "year-2026", "year-2025"}) {
		t.Errorf("requests = %v", got)
	}
	q := env.amp.seen[1].Query()
	if q.Get("views") != "top-artists,top-songs,top-albums,top-playlists,top-stations,top-genres,top-artist-by-month,top-song-by-month,top-album-by-month,year-summary-comparison,achieved-and-in-progress-milestones" {
		t.Errorf("views = %s", q.Get("views"))
	}
	if v := env.amp.seen[2].Query().Get("views"); !strings.HasSuffix(v, ",achieved-milestones") {
		t.Errorf("the finished year's views = %s", v)
	}
	for k, v := range map[string]string{
		"limit[top-songs]": "100", "limit[top-artists]": "30", "limit[top-albums]": "30", "limit[top-genres]": "30",
		"limit[top-playlists]": "15", "limit[top-stations]": "15", "include[music-summaries]": "playlist",
		"include[song-period-summaries]": "song", "include[artist-period-summaries]": "artist",
	} {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
}

func TestReplayYearWithoutPriorYear(t *testing.T) {
	env := newReplayEnv(t, true)
	sum, err := env.s.Summary(t.Context(), "year-2025")
	if err != nil {
		t.Fatal(err)
	}
	// 2024 is not in the index: nothing to compare with, and nothing asked.
	if sum.Compared != nil || sum.Comparison != nil {
		t.Errorf("compared = %+v, comparison = %+v", sum.Compared, sum.Comparison)
	}
	for _, c := range sum.Charts {
		for _, e := range c.Entries {
			if e.Move != (ReplayMove{}) {
				t.Errorf("%s %s has a move %+v", c.View, cmpName(e), e.Move)
			}
		}
	}
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "year-2025"}) {
		t.Errorf("requests = %v", got)
	}
	// The empty chart is left out; the order is Apple's.
	if got := strings.Join(chartViews(sum), " "); got != "top-artists top-songs top-albums top-genres" {
		t.Errorf("charts = %s", got)
	}
	if sum.Playlist == nil || sum.Playlist.ID != "pl.rp-Fixture2025" {
		t.Errorf("playlist = %+v", sum.Playlist)
	}
	if sum.ByMonth == nil || len(sum.ByMonth) != 0 || sum.Milestones == nil || len(sum.Milestones) != 0 {
		t.Errorf("by month %v, milestones %v: want empty lists, not null", sum.ByMonth, sum.Milestones)
	}
	// A past year asks for the milestones it reached, not the ones under way.
	if v := env.amp.seen[1].Query().Get("views"); !strings.HasSuffix(v, ",achieved-milestones") {
		t.Errorf("views = %s", v)
	}
}

func TestReplayAllTimeAndMore(t *testing.T) {
	env := newReplayEnv(t, true)
	sum, err := env.s.Summary(t.Context(), "all-time")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Period.Kind != ReplayAllTime || sum.Period.Year != 0 || sum.Minutes != 90000 || sum.Genres != 0 || sum.Playlists != 0 {
		t.Errorf("all time = %+v", sum)
	}
	// The oldest year in the index (not the oldest with a summary file).
	if sum.FirstYear != 2023 {
		t.Errorf("first year = %d", sum.FirstYear)
	}
	if sum.Compared != nil || sum.Comparison != nil {
		t.Errorf("all time compared with %+v", sum.Compared)
	}
	if got := strings.Join(chartViews(sum), " "); got != "top-artists top-songs top-albums" {
		t.Errorf("charts = %s", got)
	}
	artists := chartOf(t, sum, "top-artists")
	if artists.Total != 6 || len(artists.Entries) != 3 || !artists.Next {
		t.Errorf("artists: total %d, %d entries, next %v", artists.Total, len(artists.Entries), artists.Next)
	}
	if songs := chartOf(t, sum, "top-songs"); songs.Next || songs.Total != 2 {
		t.Errorf("songs = %+v", songs)
	}
	if got := entryRows(artists.Entries); got != "1 Mira Vale - | 2 Kai Moreno - | 3 Ivy Lane -" {
		t.Errorf("artists = %s", got)
	}
	if sum.Playlist == nil || sum.Playlist.ID != "pl.rp-FixtureAll" {
		t.Errorf("playlist = %+v", sum.Playlist)
	}
	// All Time asks for its three charts only.
	if v := env.amp.seen[1].Query().Get("views"); v != "top-artists,top-songs,top-albums" {
		t.Errorf("views = %s", v)
	}

	// More: the entries after the three shown, ranked on from 4.
	page, err := env.s.More(t.Context(), "all-time", "top-artists", 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := entryRows(page.Entries); got != "4 Noor Hale - | 5 Sam Okoro - | 6 Lena Park -" || page.Next {
		t.Errorf("page = %s (next %v)", got, page.Next)
	}
	if q := env.amp.last(); q.Get("offset") != "3" || q.Get("limit") != "30" {
		t.Errorf("more query = %v", q)
	}
	if got := env.amp.paths(); got[len(got)-1] != "all-time/view/top-artists@3" {
		t.Errorf("requests = %v", got)
	}
	if page.Entries[0].Item.Artist == nil || page.Entries[0].Minutes != 2000 {
		t.Errorf("entry = %+v", page.Entries[0])
	}

	// Past the end, and views the period does not have.
	if _, err := env.s.More(t.Context(), "all-time", "top-artists", 6); !errors.Is(err, applemusic.ErrNotFound) {
		t.Errorf("past the end: %v", err)
	}
	for _, c := range []struct {
		id, view string
		offset   int
		not      error
	}{
		{"all-time", "top-genres", 0, applemusic.ErrNotFound},
		{"all-time", "top-artist-by-month", 0, ErrInvalidArgument},
		{"all-time", "nonsense", 0, ErrInvalidArgument},
		{"all-time", "top-artists", -1, ErrInvalidArgument},
		{"year-2010", "top-artists", 0, applemusic.ErrNotFound},
	} {
		if _, err := env.s.More(t.Context(), c.id, c.view, c.offset); !errors.Is(err, c.not) {
			t.Errorf("More(%s, %s, %d) = %v, want %v", c.id, c.view, c.offset, err, c.not)
		}
	}
}

func TestReplayMonth(t *testing.T) {
	env := newReplayEnv(t, true)
	sum, err := env.s.Summary(t.Context(), "month-2026-1")
	if err != nil {
		t.Fatal(err)
	}
	if p := sum.Period; p.ID != "month-2026-1" || p.Kind != ReplayMonth || p.Year != 2026 || p.Month != 1 || p.Name != "January" {
		t.Errorf("period = %+v", p)
	}
	if sum.Minutes != 1200 || sum.FirstYear != 0 || sum.Playlist != nil {
		t.Errorf("month = %+v", sum)
	}
	// A month's songs are its own view, and a songs chart.
	if got := strings.Join(chartViews(sum), " "); got != "top-artists top-songs-for-months top-albums" {
		t.Fatalf("charts = %s", got)
	}
	if c := chartOf(t, sum, "top-songs-for-months"); c.Kind != ReplaySongs || c.Entries[0].Item.Song == nil || c.Entries[0].Plays != 25 {
		t.Errorf("songs = %+v", c)
	}
	// January is compared with the December before.
	if sum.Compared == nil || sum.Compared.ID != "month-2025-12" || sum.Compared.Month != 12 || sum.Compared.Year != 2025 {
		t.Fatalf("compared = %+v", sum.Compared)
	}
	for view, want := range map[string]string{
		"top-artists":          "1 Mira Vale up1/was2 | 2 Ivy Lane down1/was1 | 3 Noor Hale new",
		"top-songs-for-months": "1 Paper Lanterns up1/was2 | 2 Glass Hours down1/was1 | 3 North Window new",
		"top-albums":           "1 Lantern Season new | 2 Tidework down1/was1",
	} {
		if got := entryRows(chartOf(t, sum, view).Entries); got != want {
			t.Errorf("%s:\n got %s\nwant %s", view, got, want)
		}
	}
	// A month has no comparison, by-month or Replay playlist of its own.
	if sum.Comparison != nil || len(sum.ByMonth) != 0 {
		t.Errorf("comparison %+v, by month %v", sum.Comparison, sum.ByMonth)
	}
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "month-2026-1", "month-2025-12"}) {
		t.Errorf("requests = %v", got)
	}
	q := env.amp.seen[1].Query()
	if q.Get("views") != "top-artists,top-songs-for-months,top-albums,achieved-and-in-progress-milestones" || q.Get("limit[top-songs-for-months]") != "100" ||
		q.Get("with") != "emptyMonths" || q.Get("include[monthly-song-period-summaries]") != "song" {
		t.Errorf("query = %v", q)
	}
}

func TestReplayNote(t *testing.T) {
	env := newReplayEnv(t, true)
	sum, err := env.s.Summary(t.Context(), "month-2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Period.Note != "December Replay is still in progress. Check back in early January." || sum.Period.Month != 12 || sum.Minutes != 0 {
		t.Errorf("period = %+v", sum.Period)
	}
	// A period with a note has no charts, and nothing to compare.
	if sum.Charts == nil || len(sum.Charts) != 0 || sum.Compared != nil || len(sum.Milestones) != 0 || sum.Playlist != nil {
		t.Errorf("note period = %+v", sum)
	}
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "month-2026-12"}) {
		t.Errorf("requests = %v", got)
	}
}

func TestReplayDefaultPeriod(t *testing.T) {
	env := newReplayEnv(t, true)
	sum, err := env.s.Summary(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Period.ID != "year-2026" {
		t.Errorf("default = %s, want the newest year", sum.Period.ID)
	}
}

func TestReplayNotFound(t *testing.T) {
	env := newReplayEnv(t, true)
	for _, id := range []string{
		"year-2024",     // not in the index
		"year-2010",     // nor this
		"month-2024-3",  // a month of a year with no Replay
		"month-2026-13", // no such month
		"year-2026-01",  // not Apple's ID form
		"bogus", "year-", "week-2026-1",
		"year-2023", // in the index, but Apple answers 404
	} {
		_, err := env.s.Summary(t.Context(), id)
		if !errors.Is(err, applemusic.ErrNotFound) {
			t.Errorf("Summary(%q) = %v, want not found", id, err)
		}
	}
	// Only the index and the one period Apple was asked for.
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "year-2023"}) {
		t.Errorf("requests = %v", got)
	}
}

func TestReplaySignedOut(t *testing.T) {
	env := newReplayEnv(t, false)
	ctx := t.Context()
	_, err1 := env.s.Index(ctx)
	_, err2 := env.s.Months(ctx, 2026)
	_, err3 := env.s.Summary(ctx, "")
	_, err4 := env.s.More(ctx, "all-time", "top-artists", 3)
	for i, err := range []error{err1, err2, err3, err4} {
		if !errors.Is(err, auth.ErrNotSignedIn) {
			t.Errorf("call %d: %v, want not signed in", i, err)
		}
	}
	if got := env.amp.paths(); len(got) != 0 {
		t.Errorf("signed out, Apple was asked: %v", got)
	}
}

func TestReplayCachePolicy(t *testing.T) {
	env := newReplayEnv(t, true)
	ctx := t.Context()
	for _, id := range []string{"year-2026", "year-2025"} {
		if _, err := env.s.Summary(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	// The index, 2026 and the year before it (fetched to compare), once
	// each; 2025 is then served from what 2026 fetched.
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "year-2026", "year-2025"}) {
		t.Fatalf("requests = %v", got)
	}

	// Half a day on, the newest year and the index are due; the past year
	// (a week) is not.
	*env.now = env.now.Add(7 * time.Hour)
	if _, err := env.s.Summary(ctx, "year-2025"); err != nil {
		t.Fatal(err)
	}
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "year-2026", "year-2025", "search"}) {
		t.Errorf("after 7 h = %v: want the index only (2025 lives a week)", got)
	}
	if _, err := env.s.Summary(ctx, "year-2026"); err != nil {
		t.Fatal(err)
	}
	if got := env.amp.paths(); !slices.Equal(got, []string{"search", "year-2026", "year-2025", "search", "year-2026"}) {
		t.Errorf("after 7 h = %v: want 2026 fetched again, its prior year not", got)
	}
	*env.now = env.now.Add(8 * 24 * time.Hour)
	if _, err := env.s.Summary(ctx, "year-2025"); err != nil {
		t.Fatal(err)
	}
	if got := env.amp.paths(); got[len(got)-1] != "year-2025" {
		t.Errorf("after 8 days = %v: 2025 is due", got)
	}
}

func TestReplayFailureAndStale(t *testing.T) {
	env := newReplayEnv(t, true)
	if _, err := env.s.Summary(t.Context(), "year-2026"); err != nil {
		t.Fatal(err)
	}
	// Expired and Apple down: the cached copy, marked stale.
	*env.now = env.now.Add(7 * time.Hour)
	env.amp.mu.Lock()
	env.amp.status = http.StatusBadGateway
	env.amp.mu.Unlock()
	idx, err := env.s.Index(t.Context())
	if err != nil || !idx.Stale || len(idx.Periods) != 4 {
		t.Fatalf("index = %+v, %v", idx, err)
	}
	sum, err := env.s.Summary(t.Context(), "year-2026")
	if err != nil || !sum.Stale || len(sum.Charts) == 0 {
		t.Fatalf("summary = stale %v, %d charts, %v", sum.Stale, len(sum.Charts), err)
	}
	// A period never fetched fails with Apple's error.
	if _, err := env.s.Summary(t.Context(), "month-2026-1"); err == nil {
		t.Error("an unfetched month did not fail while Apple is down")
	}
	env.amp.mu.Lock()
	env.amp.status = http.StatusForbidden
	env.amp.mu.Unlock()
	if _, err := env.s.Summary(t.Context(), "month-2026-1"); !errors.Is(err, applemusic.ErrUnauthorized) {
		t.Errorf("403 = %v, want unauthorized", err)
	}
}

func TestReplayMove(t *testing.T) {
	prior := &replayPrior{
		ranks: map[string]map[string]int{
			"top-artists": {"a": 1, "b": 2, "c": 3, "d": 5},
			"top-genres":  {"Pop": 1},
			"top-songs":   {"s1": 1},
		},
		more: map[string]bool{"top-songs": true},
	}
	entry := func(rank int, id string) ReplayEntry { return ReplayEntry{Rank: rank, Item: Item{ID: id}} }
	for _, tc := range []struct {
		name, view string
		in         []ReplayEntry
		want       string
	}{
		{
			"up, down, same, new", "top-artists",
			[]ReplayEntry{entry(1, "d"), entry(2, "a"), entry(3, "c"), entry(4, "z")},
			"1  up4/was5 | 2  down1/was1 | 3  same/was3 | 4  new",
		},
		{
			"a genre is matched by name", "top-genres",
			[]ReplayEntry{{Rank: 1, Genre: "Pop"}, {Rank: 2, Genre: "Jazz"}},
			"1 Pop same/was1 | 2 Jazz new",
		},
		{
			"not on a compared chart that was not fetched whole: unknown", "top-songs",
			[]ReplayEntry{entry(1, "s1"), entry(2, "s9")},
			"1  same/was1 | 2  -",
		},
		{"a chart the compared period lacks: unknown", "top-stations", []ReplayEntry{entry(1, "x")}, "1  -"},
	} {
		es := slices.Clone(tc.in)
		prior.apply(tc.view, es)
		if got := entryRows(es); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

// An entry whose resource did not come leaves its rank unused, and the next
// page is asked from where Apple's list stands, not from how many entries
// were shown: asking from the count would repeat an entry.
func TestReplayMoreContinuesFromApplesPositionPastADroppedEntry(t *testing.T) {
	env := newReplayEnv(t, true)
	env.amp.drop = []string{"2000000002", "2000000005"}
	sum, err := env.s.Summary(t.Context(), "all-time")
	if err != nil {
		t.Fatal(err)
	}
	artists := chartOf(t, sum, "top-artists")
	if got := entryRows(artists.Entries); got != "1 Mira Vale - | 3 Ivy Lane -" {
		t.Errorf("artists = %s", got)
	}
	if artists.NextOffset != 3 {
		t.Errorf("chart NextOffset = %d, want Apple's 3 (not the 2 shown)", artists.NextOffset)
	}
	page, err := env.s.More(t.Context(), "all-time", "top-artists", artists.NextOffset)
	if err != nil {
		t.Fatal(err)
	}
	if got := entryRows(page.Entries); got != "4 Noor Hale - | 6 Lena Park -" {
		t.Errorf("page = %s", got)
	}
	if page.NextOffset != 6 {
		t.Errorf("page NextOffset = %d, want 6", page.NextOffset)
	}
}

// The summary is cached by whether it asked for the milestones under way: the
// year ending turns the same period into a different request.
func TestReplaySummaryCacheKeepsLiveAndFinishedApart(t *testing.T) {
	env := newReplayEnv(t, true)
	if _, err := env.s.Summary(t.Context(), "year-2026"); err != nil {
		t.Fatal(err)
	}
	// Apple closes the year: the cached copy has the milestones under way.
	idx, err := env.s.Index(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	idx.YearEnded = !idx.YearEnded
	pid := applemusic.ReplayYearID(2026)
	before := len(env.amp.seen)
	if _, _, err := env.s.summary(t.Context(), pid, idx); err != nil {
		t.Fatal(err)
	}
	if len(env.amp.seen) == before {
		t.Error("a finished year was served the summary cached for the year in progress")
	}
}
