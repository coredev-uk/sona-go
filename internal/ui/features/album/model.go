package album

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// maxWriters: at most this many songwriters are named; the rest are counted.
const maxWriters = 8

// fact is one line of the fine print: what it is ("Label") and the record's
// entry.
// virtualFrom is how long a list may be to have headings: kit's track list
// shows none from 200 songs in a page's scroll (a long upcoming album's
// rows say when themselves).
const virtualFrom = 200

type fact struct{ label, value string }

// model is everything the page derives from the album's data: the part of
// v0.2.0's AlbumBody that is not drawing.
type model struct {
	album  services.Album
	header services.Header
	list   []services.Song
	// page is Apple's catalogue page for the album: the album's own when it
	// is a catalogue one, a library album's linked one, else nil.
	page      *services.CatalogAlbum
	catalogue bool // the loaded album is itself the catalogue page

	upcoming bool
	// justOut: the release time has passed but Apple's data still says the
	// album is a prerelease, so its songs aren't playable yet. The page
	// reloads it (page.go) and says so meanwhile.
	justOut bool
	// headed: an upcoming album's list has a heading before each group of
	// its songs (a list over virtualFrom is virtual and builds none, so
	// its rows say when themselves).
	headed bool
	// mixed: some of a headed album's songs are out and some are not. The
	// list is then in two groups, the songs out now first, each group in
	// the record's order, and has no disc headings or disc index.
	mixed bool
	// uploads is how many of the list's songs the user uploaded (no
	// catalogue copy), uploadMs their running time.
	uploads     int
	uploadMs    int64
	popular     map[string]bool
	compilation bool
	writers     []string
	classical   bool
	composers   int // how many composers a classical album's headings tell apart
	discs       []disc
	lede        string
	notes       string
	share       *share
	meta        string
	songsOut    int
	facts       []fact
	rights      string
	motion      string
}

// withCatalogueRelease gives a library album the release state of its linked
// catalogue album when that one is not out yet. Apple answers a pre-added
// album's library entry without a releaseDate or isPrerelease, and the
// library keeps what it last synced: the catalogue page, fetched with the
// album, is the one that knows. Each song then follows the catalogue's copy of
// itself (services.CatalogService.Album: out with playParams and no date
// ahead): the library may be stale about a song, but a song out stays out
// whatever its album's date says.
func withCatalogueRelease(d services.AlbumDetail, page *services.CatalogAlbum, now time.Time) services.AlbumDetail {
	if page == nil || !kit.IsUpcoming(page.Album, now) {
		return d
	}
	d.Album.Prerelease, d.Album.ReleaseAt, d.Album.ReleaseDate = true, page.Album.ReleaseAt, page.Album.ReleaseDate
	out := make(map[string]bool, len(page.Tracks))
	for _, t := range page.Tracks {
		out[t.CatalogID] = t.Playable
		out[trackKey(t)] = t.Playable
	}
	d.Tracks = slices.Clone(d.Tracks)
	for i, t := range d.Tracks {
		playable, ok := out[t.CatalogID]
		if !ok || t.CatalogID == "" {
			playable, ok = out[trackKey(t)]
		}
		if ok && !playable {
			d.Tracks[i].Playable = false
		}
	}
	return d
}

// trackKey names a song by its place on the album, for a library song with
// no catalogue ID of its own (one not out has none yet).
func trackKey(s services.Song) string {
	return fmt.Sprintf("%d/%d", s.DiscNumber, s.TrackNumber)
}

// releaseMemo keeps the last withCatalogueRelease, so the track list is
// copied when the album or the catalogue's date changes, not on every frame
// of a page left open on an album not out.
type releaseMemo struct {
	key   releaseKey
	valid bool
	out   services.AlbumDetail
}

// releaseKey is what the answer depends on: the loaded tracks (the slice
// the query hands out is the same until it reloads), and the catalogue
// album's release and tracks.
type releaseKey struct {
	first *services.Song
	n     int
	id    string
	at    int64
	date  string
	songs *services.Song
}

// of is withCatalogueRelease(d, page, now), from the memo when d and the
// catalogue's release are the ones it was made for.
func (m *releaseMemo) of(d services.AlbumDetail, page *services.CatalogAlbum, now time.Time) services.AlbumDetail {
	if page == nil || !kit.IsUpcoming(page.Album, now) {
		return d
	}
	k := releaseKey{n: len(d.Tracks), id: d.Album.ID, at: page.Album.ReleaseAt, date: page.Album.ReleaseDate}
	if len(d.Tracks) > 0 {
		k.first = &d.Tracks[0]
	}
	if len(page.Tracks) > 0 {
		k.songs = &page.Tracks[0]
	}
	if !m.valid || m.key != k {
		m.key, m.valid, m.out = k, true, withCatalogueRelease(d, page, now)
	}
	out := d
	out.Album, out.Tracks = m.out.Album, m.out.Tracks
	return out
}

// newModel works the page out of the loaded album and, when there is one,
// Apple's page for it.
func newModel(detail services.AlbumDetail, page *services.CatalogAlbum, catalogue bool, now time.Time) model {
	album := detail.Album
	m := model{album: album, header: detail.Header, page: page, catalogue: catalogue}
	m.upcoming = kit.IsUpcoming(album, now)
	m.justOut = album.Prerelease && !m.upcoming
	m.list = withoutPlaceholderCredits(detail.Tracks, m.upcoming || m.justOut)
	m.headed = m.upcoming && len(m.list) <= virtualFrom
	if m.headed {
		m.list, m.mixed = outNowFirst(m.list)
	}
	for _, s := range m.list {
		if s.IsUpload() {
			m.uploads++
			m.uploadMs += s.DurationMs
		}
	}

	// "Popular" marks a song to play: never one that can't be.
	m.popular = map[string]bool{}
	if page != nil {
		ids := map[string]bool{}
		for _, id := range page.PopularIDs {
			ids[id] = true
		}
		for _, s := range m.list {
			if s.Playable && ids[s.CatalogID] {
				m.popular[s.CatalogID] = true
			}
		}
	}
	m.compilation = isCompilation(m.list, album.Artist)
	// The catalogue's songs carry Apple's credits (a library album's linked
	// page's do).
	credited := m.list
	if page != nil {
		credited = page.Tracks
	}
	m.writers = writersOf(credited)
	m.classical = hasWorks(m.list)
	if m.classical {
		m.composers = len(m.writers)
	}
	// A list long enough to be virtualised has no disc headings to jump to.
	if len(m.list) <= virtualFrom && !m.mixed {
		m.discs = discsOf(m.list)
	}

	label, copyright, notes := detail.Label, detail.Copyright, detail.Notes
	if page != nil {
		label = cmp.Or(label, page.Label)
		copyright = cmp.Or(copyright, page.Copyright)
		notes = cmp.Or(notes, page.Notes)
	}
	m.rights = copyright
	m.notes = notes
	// The header carries Apple's one-line note; the full notes follow the songs.
	if page != nil {
		m.lede = page.NotesShort
	}
	if !catalogue {
		tracks := 0
		if page != nil {
			tracks = len(page.Tracks)
		}
		// The share is of the record: the uploads among its songs aren't part of it.
		m.share = libraryShare(len(m.list)-m.uploads, tracks)
	}

	// The catalogue line describes the record: a partial library album counts
	// the whole album; an album not out yet leaves out a running time its
	// unpublished songs can't add to.
	songs := len(m.list)
	running := detail.DurationMs
	switch {
	case m.share != nil:
		// The record's own count, plus the uploads that sit among its songs.
		songs = m.share.total + m.uploads
		running = m.uploadMs
		if page != nil {
			running += page.DurationMs
		}
	case (m.upcoming || m.justOut) && anyWithoutDuration(m.list):
		running = 0
	}
	kind := i18n.T("Album")
	if album.Single {
		kind = i18n.T("Single")
	}
	m.meta = i18n.Meta(i18n.CatalogueLine(kind, i18n.YearOf(album.ReleaseDate), songs, running), album.Genre)

	for _, s := range m.list {
		if s.Playable {
			m.songsOut++
		}
	}

	firstYear := firstReleased(credited, album.ReleaseDate)
	var genres []string
	switch {
	case page != nil && len(page.Genres) > 0:
		genres = page.Genres
	case album.Genre != "":
		genres = []string{album.Genre}
	}
	if !m.upcoming && album.ReleaseDate != "" {
		// An album not out yet says its day in the countdown.
		m.facts = append(m.facts, fact{i18n.T("Released"), i18n.FormatISODate(album.ReleaseDate, i18n.DateLong)})
	}
	if firstYear != "" {
		m.facts = append(m.facts, fact{i18n.T("First released"), firstYear})
	}
	if len(genres) > 0 {
		m.facts = append(m.facts, fact{
			// translators: {0} is the number of genres.
			i18n.T("{0, plural, one {Genre} other {Genres}}", "0", len(genres)),
			strings.Join(genres, ", "),
		})
	}
	if len(m.writers) > 0 {
		people := joinNames(m.writers)
		if m.classical {
			// translators: {0} is the number of composers.
			m.facts = append(m.facts, fact{i18n.T("{0, plural, one {Composer} other {Composers}}", "0", len(m.writers)), people})
		} else {
			m.facts = append(m.facts, fact{i18n.T("Written by"), people})
		}
	}
	// The label, unless the copyright line already names it.
	if label != "" && !strings.Contains(copyright, label) {
		m.facts = append(m.facts, fact{i18n.T("Label"), label})
	}
	// A library album plays the motion cover of its catalogue album.
	m.motion = detail.Header.Motion
	if m.motion == "" && page != nil {
		m.motion = page.Header.Motion
	}
	return m
}

func anyWithoutDuration(songs []services.Song) bool {
	for _, s := range songs {
		if s.DurationMs == 0 {
			return true
		}
	}
	return false
}

// joinNames is names as one phrase in the shown language: "A, B and C", or
// "A, B and 4 others" past maxWriters.
func joinNames(names []string) string {
	rest := len(names) - maxWriters
	shown := names
	if rest > 1 {
		shown = append(append([]string(nil), names[:maxWriters]...),
			i18n.T("{rest, plural, one {# other} other {# others}}", "rest", rest))
	}
	return i18n.List(shown)
}

// outNowFirst puts an upcoming album's playable songs before the ones still
// to come, each group in its own order, and says whether there were both
// (the list is returned as it came when there were not).
func outNowFirst(songs []services.Song) ([]services.Song, bool) {
	out := 0
	for _, s := range songs {
		if s.Playable {
			out++
		}
	}
	if out == 0 || out == len(songs) {
		return songs, false
	}
	sorted := make([]services.Song, 0, len(songs))
	for _, playable := range []bool{true, false} {
		for _, s := range songs {
			if s.Playable == playable {
				sorted = append(sorted, s)
			}
		}
	}
	return sorted, true
}

// comingLabel is when an upcoming album is out, short: "Out 19 Nov", or
// "Out 2027" when Apple gives no day.
func (m *model) comingLabel(now time.Time) string {
	if badge := kit.ReleaseBadge(m.album, now); badge != "" {
		return badge
	}
	return i18n.T("Out {releaseDate}", "releaseDate", i18n.FormatISODate(m.album.ReleaseDate, i18n.DateLong))
}

// groupHeading is the heading an upcoming album's list puts before each
// group of songs: "Out now" before the songs that play (when others are
// still to come), and the day the rest are out ("Out 19 Nov", "Out 2027")
// before those, so the rows needn't each say it. Nil on an album that is out
// and on a list too long to build headings.
func (m *model) groupHeading(now time.Time) func(s, prev *services.Song) string {
	if !m.headed {
		return nil
	}
	coming := m.comingLabel(now)
	out := i18n.T("Out now")
	return func(s, prev *services.Song) string {
		if prev != nil && prev.Playable == s.Playable {
			return ""
		}
		if s.Playable {
			if m.mixed {
				return out
			}
			return ""
		}
		return coming
	}
}

// playOutLabel is the Play button of an album not out yet: "Play the 3 songs
// out now".
func (m *model) playOutLabel() string {
	return i18n.T("{songsOut, plural, one {Play the # song out now} other {Play the # songs out now}}", "songsOut", m.songsOut)
}

// libraryShareText is "3 of 13 songs in your library".
func libraryShareText(s share) string {
	return i18n.T("{total, plural, one {{have} of # song in your library} other {{have} of # songs in your library}}",
		"total", s.total, "have", s.have)
}

// subline is the line under a song's title on the album: a credit other than
// the album artist's (when the list has no Artist column), the composer of a
// piece outside any work on a classical album of several composers, then why
// the song doesn't play, so a greyed row is never left unexplained (on an
// album not out yet the heading of its group of songs does that).
func (m *model) subline(now time.Time, restricted bool) func(services.Song) string {
	out := m.comingLabel(now)
	unavailable := i18n.T("Unavailable")
	withheld := i18n.T("Explicit content is restricted on this account")
	composers := m.composers > 1
	return func(s services.Song) string {
		var parts []string
		if !m.compilation && s.Artist != "" && s.Artist != m.album.Artist {
			parts = append(parts, s.Artist)
		}
		if composers && s.Work == "" && s.Composer != "" {
			parts = append(parts, s.Composer)
		}
		switch {
		case !s.Playable && m.upcoming:
			if !m.headed {
				parts = append(parts, out)
			}
		case m.justOut:
			// Its songs are on their way: the status says so, once.
		case !s.Playable:
			parts = append(parts, unavailable)
		case restricted && s.Explicit:
			parts = append(parts, withheld)
		}
		return i18n.Meta(parts...)
	}
}
