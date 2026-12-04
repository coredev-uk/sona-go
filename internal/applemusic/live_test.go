package applemusic_test

// Live contract tests: one real request per Apple endpoint family Sona
// uses, asserting the decoded shapes the app relies on, so an Apple-side
// response change shows up here (weekly in CI, .github/workflows/live.yml)
// before users see it. Opt in with SONA_LIVE=1, SONA_PRIVATE=1 and a Music
// User Token in MUSIC_USER_TOKEN (or the repository's .env). Nothing is
// played: the playback family stops at the playlist, certificate and a
// licence exchange with a junk challenge. No play activity is sent either;
// if a test ever does, privateOnly refuses any event outside private mode.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/auth/devtoken"
	"github.com/coredev-uk/sona-go/internal/dotenv"
	"github.com/coredev-uk/sona-go/internal/playback/hls"
	"github.com/coredev-uk/sona-go/internal/privatemode"
)

// liveTerm is searched to find the songs the other families use, so the
// tests work in any storefront.
const liveTerm = "Daft Punk"

type live struct {
	api *applemusic.Client
	sf  string
	// From the search: a catalog song with lyrics and its album.
	song, album string
}

var (
	liveOnce sync.Once
	liveEnv  *live
	liveErr  error
)

func dotenvToken() string {
	v, _ := dotenv.Read("../../.env", "MUSIC_USER_TOKEN")
	return v
}

// liveClient signs in once (developer token from the web player, MUT from
// the environment) and finds the fixture IDs. Without SONA_LIVE=1 the test
// is skipped; with it, a missing token or a missing SONA_PRIVATE=1 fails,
// so a lost CI secret is loud and no live run can report a play.
func liveClient(t *testing.T) *live {
	t.Helper()
	if os.Getenv("SONA_LIVE") != "1" {
		t.Skip("live Apple Music tests: set SONA_LIVE=1, SONA_PRIVATE=1 and MUSIC_USER_TOKEN")
	}
	liveOnce.Do(func() {
		if o, _ := privatemode.Env(os.Getenv(privatemode.EnvVar)); o != privatemode.OverrideOn {
			liveErr = errors.New("SONA_LIVE=1 needs SONA_PRIVATE=1: live tests run in private mode only")
			return
		}
		mut := os.Getenv("MUSIC_USER_TOKEN")
		if mut == "" {
			mut = dotenvToken()
		}
		if mut == "" {
			liveErr = errors.New("SONA_LIVE=1 but MUSIC_USER_TOKEN is not set (environment or .env)")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		hc := &http.Client{Transport: privateOnly{http.DefaultTransport}}
		api := applemusic.New(hc, devtoken.NewWebPlayer(nil), func() string { return mut })
		sf, err := api.Storefront(ctx)
		if err != nil {
			liveErr = err
			return
		}
		liveEnv = &live{api: api, sf: sf.ID}
	})
	if liveErr != nil {
		t.Fatal(liveErr)
	}
	return liveEnv
}

func liveCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// privateOnly refuses, without sending it, any play-activity request with
// an event not marked "private-enabled": a live test must never add a play
// to the account's listening history.
type privateOnly struct{ base http.RoundTripper }

func (p privateOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	if u, _ := url.Parse(applemusic.PlayActivityURL); r.URL.Host != u.Host {
		return p.base.RoundTrip(r)
	}
	var body struct {
		Data []struct {
			Private *bool `json:"private-enabled"`
		} `json:"data"`
	}
	if r.Body == nil {
		return nil, errors.New("live: play activity without a body")
	}
	b, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &body); err != nil || len(body.Data) == 0 {
		return nil, fmt.Errorf("live: refusing an unreadable play-activity request: %v", err)
	}
	for i, e := range body.Data {
		if e.Private == nil || !*e.Private {
			return nil, fmt.Errorf("live: refusing play activity: event %d is not private-enabled", i)
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return p.base.RoundTrip(r)
}

// checkArtwork asserts the artwork template Sona sizes and caches.
func checkArtwork(t *testing.T, what string, a *applemusic.Artwork) {
	t.Helper()
	if a == nil || !strings.Contains(a.URL, "{w}") || !strings.Contains(a.URL, "{h}") || a.Width <= 0 {
		t.Errorf("%s artwork = %+v, want a {w}x{h} template with a size", what, a)
	}
}

func checkSong(t *testing.T, what string, s applemusic.Song) {
	t.Helper()
	a := s.Attributes
	if s.ID == "" || s.Type == "" || a.Name == "" || a.ArtistName == "" || a.DurationInMillis <= 0 {
		t.Errorf("%s: id %q type %q name %q artist %q duration %d", what, s.ID, s.Type, a.Name, a.ArtistName, a.DurationInMillis)
	}
	if a.PlayParams == nil || a.PlayParams.ID == "" || a.PlayParams.Kind == "" {
		t.Errorf("%s: playParams = %+v", what, a.PlayParams)
	}
	checkArtwork(t, what, a.Artwork)
}

// TestLive runs the families in order: the search finds the IDs the
// catalog, lyrics and playback families use.
func TestLive(t *testing.T) {
	l := liveClient(t)

	t.Run("storefront", func(t *testing.T) {
		if len(l.sf) != 2 {
			t.Errorf("storefront id %q, want a two-letter code", l.sf)
		}
	})

	t.Run("search", func(t *testing.T) {
		res, err := applemusic.CatalogSearch(liveCtx(t), l.api, l.sf, liveTerm, applemusic.SearchOptions{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		order := res.Order()
		if len(order) == 0 {
			t.Fatalf("no result groups (groups %v)", len(res.Groups))
		}
		songs := res.Resources.Resolve(res.Groups["song"].Data)
		if len(songs) == 0 {
			t.Fatalf("no songs in group %q; groups %v", "song", order)
		}
		for i, n := range songs {
			s, err := applemusic.As[applemusic.Song](n)
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				checkSong(t, "search song", s)
			}
			if l.song == "" && s.Attributes.HasLyrics && len(s.Relationships.Albums.Data) > 0 {
				l.song, l.album = s.ID, s.Relationships.Albums.Data[0].ID
			}
		}
		if l.song == "" {
			t.Fatal("no search song with lyrics and an album relationship")
		}
	})
	if l.song == "" {
		t.Fatal("search found no fixture song")
	}

	t.Run("catalog", func(t *testing.T) {
		s, err := l.api.Song(liveCtx(t), l.sf, l.song)
		if err != nil {
			t.Fatal(err)
		}
		checkSong(t, "catalog song", s)
		a, err := applemusic.AlbumPage(liveCtx(t), l.api, l.sf, l.album)
		if err != nil {
			t.Fatal(err)
		}
		if a.Attributes.Name == "" || a.Attributes.ArtistName == "" || a.Attributes.TrackCount <= 0 {
			t.Errorf("album attributes = %+v", a.Attributes)
		}
		checkArtwork(t, "album", a.Attributes.Artwork)
		if len(a.Relationships.Tracks.Data) == 0 {
			t.Fatal("album has no tracks relationship")
		}
		checkSong(t, "album track", a.Relationships.Tracks.Data[0])
	})

	t.Run("library", func(t *testing.T) {
		p, err := l.api.LibrarySongsPage(liveCtx(t), 50, 0)
		if err != nil {
			t.Fatal(err)
		}
		if p.Meta.Total < len(p.Data) {
			t.Errorf("meta.total %d < %d songs on the page", p.Meta.Total, len(p.Data))
		}
		if len(p.Data) == 0 {
			t.Skip("the account's library is empty")
		}
		// Songs no longer streamable come without playParams; the sync
		// maps the rest to catalog songs through playParams.catalogId
		// (uploads have none).
		playable, mapped := 0, 0
		for _, s := range p.Data {
			if !strings.HasPrefix(s.ID, "i.") || s.Type != "library-songs" || s.Attributes.Name == "" || len(s.Relationships.Albums.Data) == 0 {
				t.Errorf("library song id %q type %q name %q albums %d", s.ID, s.Type, s.Attributes.Name, len(s.Relationships.Albums.Data))
			}
			if pp := s.Attributes.PlayParams; pp != nil {
				if !pp.IsLibrary || pp.ID != s.ID {
					t.Errorf("library song %s playParams = %+v", s.ID, pp)
				}
				playable++
				if s.CatalogID() != "" {
					mapped++
				}
			}
		}
		if playable == 0 || mapped == 0 {
			t.Errorf("of %d library songs, %d have playParams and %d a catalog ID", len(p.Data), playable, mapped)
		}
	})

	t.Run("social profile", func(t *testing.T) {
		// Collaborative playlists tell the owner and collaborators apart by it.
		id, err := l.api.OwnSocialProfileID(liveCtx(t))
		if errors.Is(err, applemusic.ErrNotFound) {
			t.Skip("the account has no Apple Music profile")
		}
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(id, "sp.") {
			t.Errorf("own profile id %q, want sp.…", id)
		}
	})

	t.Run("recommendations", func(t *testing.T) {
		r, err := applemusic.Recommendations(liveCtx(t), l.api, time.Now().Format("-07:00"))
		if err != nil {
			t.Fatal(err)
		}
		shelves := r.Primary()
		if len(shelves) == 0 {
			t.Fatalf("no shelves (data %d, resource types %d)", len(r.Data), len(r.Resources))
		}
		withItems := 0
		for _, sh := range shelves {
			if sh.Type != applemusic.TypePersonalRecommendations {
				t.Errorf("shelf type %q", sh.Type)
			}
			var a applemusic.RecommendationAttributes
			if err := sh.Attrs(&a); err != nil {
				t.Fatal(err)
			}
			if a.Display.Kind == "" {
				t.Errorf("shelf %s has no display kind", sh.ID)
			}
			if len(r.Resources.Resolve(sh.Rel("contents"))) > 0 {
				withItems++
			}
		}
		if withItems == 0 {
			t.Error("no shelf resolves its contents")
		}
	})

	t.Run("concerts", func(t *testing.T) {
		// London's area (the cell Apple's own page uses) and a year of listings:
		// there are always some. The artist views are checked on the first
		// artist found.
		r, err := applemusic.ConcertsNear(liveCtx(t), l.api, l.sf, applemusic.ConcertsQuery{GeoHash: "gcpv", Limit: 20, Favourites: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Concerts) == 0 {
			t.Fatal("no concerts near London")
		}
		artist := ""
		for _, c := range r.Concerts {
			if c.Name == "" || c.StartTime().IsZero() || c.Timezone == "" || c.Venue == nil || c.Venue.Name == "" || c.Venue.City == "" {
				t.Errorf("concert %s = %+v", c.ID, c)
			}
			if _, err := time.LoadLocation(c.Timezone); err != nil {
				t.Errorf("concert %s: %v", c.ID, err)
			}
			if artist == "" && len(c.Artists) > 0 {
				artist = c.Artists[0].ID
			}
		}
		if artist == "" {
			t.Fatal("no concert names an artist")
		}
		a, err := applemusic.ArtistConcerts(liveCtx(t), l.api, l.sf, artist, "gcpv")
		if err != nil {
			t.Fatal(err)
		}
		if len(a.All) == 0 {
			t.Errorf("artist %s: no upcoming concerts, though one is listed near London", artist)
		}
	})

	// Replay is the account's own listening, so only shapes are asserted
	// and nothing it returns (names, counts, dates) is ever logged.
	t.Run("replay", func(t *testing.T) {
		ctx := liveCtx(t)
		list, err := applemusic.ReplayPeriods(ctx, l.api, time.Now().Format("-07:00"))
		if err != nil {
			t.Fatal(err)
		}
		allTime, newest := false, 0
		for _, n := range list.Primary() {
			var a applemusic.ReplayAttributes
			if err := n.Attrs(&a); err != nil {
				t.Fatal(err)
			}
			switch {
			case n.Type != applemusic.TypeMusicSummaries || n.ID == "":
				t.Errorf("period %q of type %q", n.ID, n.Type)
			case a.Period == applemusic.ReplayAllTime:
				allTime = n.ID == applemusic.ReplayID{Kind: applemusic.ReplayAllTime}.String()
			case a.Period == applemusic.ReplayYear && a.Year > 0 && n.ID == applemusic.ReplayYearID(a.Year).String():
				newest = max(newest, a.Year)
			default:
				t.Errorf("period %q: kind %q, year %d", n.ID, a.Period, a.Year)
			}
		}
		if !allTime {
			t.Error("the period list has no All Time")
		}
		if newest == 0 {
			t.Skip("the account has no Replay year")
		}
		id := applemusic.ReplayYearID(newest)

		sum, err := applemusic.ReplaySummary(ctx, l.api, id, newest == time.Now().Year())
		if err != nil {
			t.Fatal(err)
		}
		nodes := sum.Primary()
		if len(nodes) == 0 || nodes[0].ID != id.String() {
			t.Fatalf("summary: %d resources, want %s first", len(nodes), id)
		}
		var a applemusic.ReplayAttributes
		if err := nodes[0].Attrs(&a); err != nil {
			t.Fatal(err)
		}
		if a.Period != applemusic.ReplayYear || a.Year != newest || a.ListenTimeInMinutes < 0 || a.UniqueSongCount < 0 || a.UniqueArtistCount < 0 || a.UniqueAlbumCount < 0 {
			t.Errorf("summary attributes: period %q year %d (want %d)", a.Period, a.Year, newest)
		}
		if a.Description != "" {
			t.Skip("the newest year's Replay is only a note")
		}
		order := nodes[0].ReplayViewOrder()
		if len(order) == 0 {
			t.Fatal("the summary names no views")
		}
		for _, v := range []string{applemusic.ReplayTopArtists, applemusic.ReplayTopSongs, applemusic.ReplayTopAlbums} {
			if !slices.Contains(order, v) {
				t.Errorf("view %s is not among the summary's views", v)
			}
			rel := nodes[0].Views[v]
			if len(rel.Data) == 0 || rel.ReplayViewCount() < len(rel.Data) {
				t.Errorf("view %s: %d entries of %d", v, len(rel.Data), rel.ReplayViewCount())
			}
			for _, ref := range rel.Data {
				n, ok := sum.Resources.Get(ref)
				if !ok || ref.ID == "" || ref.Type == "" {
					t.Errorf("view %s: an entry's reference is not in the resources", v)
					continue
				}
				var e applemusic.ReplayEntryAttributes
				if err := n.Attrs(&e); err != nil || e.PlayCount < 0 || e.ListenTimeInMinutes < 0 {
					t.Errorf("view %s: entry attributes (%v)", v, err)
				}
			}
		}

		reel, err := applemusic.ReplayReel(ctx, l.api, newest)
		if err != nil {
			t.Fatal(err)
		}
		rn := reel.Primary()
		if len(rn) == 0 || rn[0].ID != id.String() {
			t.Fatalf("reel: %d resources, want %s first", len(rn), id)
		}
		var ra applemusic.ReplayReelAttributes
		if err := rn[0].Attrs(&ra); err != nil {
			t.Fatal(err)
		}
		if ra.DailyAverageListenTimeInMinutes < 0 || ra.AchievedMilestoneCount < 0 {
			t.Error("the reel's counts are negative")
		}
		for _, s := range ra.ListeningStreaks {
			start, err1 := time.Parse(time.DateOnly, s.StartDate)
			end, err2 := time.Parse(time.DateOnly, s.EndDate)
			if err1 != nil || err2 != nil || end.Before(start) || s.LengthInDays <= 0 {
				t.Error("a listening streak is not a run of calendar days")
			}
		}
		for _, ref := range rn[0].Rel("highest-milestones") {
			n, ok := reel.Resources.Get(ref)
			var m applemusic.ReplayMilestoneAttributes
			if !ok || n.Attrs(&m) != nil || m.Kind == "" || m.Status == "" {
				t.Error("a highest milestone is missing its kind or status")
			}
		}

		page, err := applemusic.ReplayView(ctx, l.api, id, applemusic.ReplayTopArtists, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Data) == 0 {
			t.Fatal("the top artists view has no entries")
		}
		for _, ref := range page.Data {
			if _, ok := page.Resources.Get(ref); !ok || ref.Type != applemusic.TypeArtistPeriod {
				t.Errorf("a top artists entry has type %q or is missing from the resources", ref.Type)
			}
		}
	})

	t.Run("lyrics", func(t *testing.T) {
		ly, err := l.api.Lyrics(liveCtx(t), l.sf, l.song, applemusic.LyricsOptions{Syllable: true, Language: "en-GB"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(ly.TTML, "<tt") || len(ly.Lines) == 0 {
			t.Fatalf("lyrics: ttml %d bytes, %d lines", len(ly.TTML), len(ly.Lines))
		}
		switch ly.Timing {
		case "Word", "Line", "None":
		default:
			t.Errorf("timing %q", ly.Timing)
		}
		if ly.Timing != "None" && ly.Lines[0].End <= ly.Lines[0].Begin {
			t.Errorf("first line not timed: %+v", ly.Lines[0])
		}
	})

	t.Run("stations", func(t *testing.T) {
		ss, err := l.api.LiveStations(liveCtx(t), l.sf)
		if err != nil {
			t.Fatal(err)
		}
		if len(ss) == 0 {
			t.Fatal("no live stations")
		}
		st := ss[0]
		if st.Attributes.Name == "" || !st.Attributes.IsLive || st.Attributes.PlayParams == nil || st.Attributes.PlayParams.ID == "" {
			t.Fatalf("live station = %+v", st.Attributes)
		}
		checkArtwork(t, "station", st.Attributes.Artwork)
		asset, err := l.api.RadioAssets(liveCtx(t), *st.Attributes.PlayParams)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(asset.URL, "https://") || (st.Attributes.PlayParams.HasDRM && asset.KeyServerURL == "") {
			t.Errorf("radio asset = %+v", asset)
		}
	})

	t.Run("playback", func(t *testing.T) {
		ctx := liveCtx(t)
		info, err := l.api.WebPlayback(ctx, l.song, applemusic.Quality256)
		if err != nil {
			t.Fatal(err)
		}
		if !info.Protected() || info.SongID != l.song || info.LicenseURL == "" || info.CertURL == "" {
			t.Fatalf("webPlayback = %+v", info)
		}
		cert, err := l.api.WidevineCert(ctx, info.CertURL)
		if err != nil || len(cert) < 64 {
			t.Fatalf("certificate: %d bytes, %v", len(cert), err)
		}

		// The media playlist: fMP4 with an init map and a Widevine key ID.
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, info.PlaylistURL, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("playlist: %s, %v", resp.Status, err)
		}
		pl, err := hls.Parse(body)
		if err != nil {
			t.Fatal(err)
		}
		if len(pl.Segments) == 0 || !pl.Ended {
			t.Fatalf("playlist: %d segments, ended %v", len(pl.Segments), pl.Ended)
		}
		seg := pl.Segments[0]
		if seg.Map == nil || seg.Key == nil || len(seg.Key.KID) != 16 || seg.Key.Method != "ISO-23001-7" {
			t.Fatalf("first segment = %+v (key %+v)", seg, seg.Key)
		}

		// The licence exchange's request and answer shape: a challenge the
		// CDM never made must come back as a decoded licence status, not an
		// HTTP or decode failure.
		_, err = l.api.AcquireLicense(ctx, applemusic.LicenseRequest{
			URL: info.LicenseURL, Challenge: []byte("sona live contract test: not a CDM challenge"),
			KeyURI: seg.Key.URI, AdamID: info.SongID,
		})
		var le *applemusic.LicenseError
		if !errors.As(err, &le) || le.Status == 0 {
			t.Fatalf("licence with a junk challenge: %v, want a *LicenseError with a status", err)
		}
		t.Logf("junk challenge → licence status %d", le.Status)
	})
}

// TestLiveSongsNameTheirArtists checks what the multi-artist chooser rests
// on: a song's artists relationship lists every artist artistName joins, in
// its order, and carries their names when the songs are asked for with
// include=artists (Client.Song and the batched Client.Songs); a "feat." artist
// stays in the title (docs/apple-music-reference.md, "Song").
func TestLiveSongsNameTheirArtists(t *testing.T) {
	l := liveClient(t)
	const (
		stay      = "1574968888" // "The Kid LAROI & Justin Bieber"
		getLucky  = "617154366"  // "Daft Punk, Pharrell Williams & Nile Rodgers"
		fortnight = "1736268194" // "Fortnight (feat. Post Malone)" by Taylor Swift
	)
	songs, err := l.api.Songs(liveCtx(t), l.sf, []string{stay, getLucky, fortnight})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string][]string{}
	for _, s := range songs {
		for _, a := range s.Relationships.Artists.Data {
			names[s.ID] = append(names[s.ID], a.Attributes.Name)
		}
	}
	for id, want := range map[string][]string{
		stay:      {"The Kid LAROI", "Justin Bieber"},
		getLucky:  {"Daft Punk", "Pharrell Williams", "Nile Rodgers"},
		fortnight: {"Taylor Swift"},
	} {
		if got := names[id]; !slices.Equal(got, want) {
			t.Errorf("song %s artists = %q, want %q", id, got, want)
		}
	}
	one, err := l.api.Song(liveCtx(t), l.sf, stay)
	if err != nil {
		t.Fatal(err)
	}
	if d := one.Relationships.Artists.Data; len(d) != 2 || d[1].Attributes.Name != "Justin Bieber" {
		t.Errorf("Song artists = %+v, want both named", d)
	}
}
