package services

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/artwork"
	"github.com/coredev-uk/sona-go/internal/library"
	"github.com/coredev-uk/sona-go/internal/motion"
)

// Shared DTO mappers. Every feature turns Apple resources (applemusic.*)
// and local library rows (library.*) into model.go DTOs through mapper, so
// artwork URLs, sources and IDs are filled the same way everywhere. New
// resource kinds get their mapper here (not in a feature file) as soon as a
// second feature needs them.

// colorsTimeout bounds dominant-colour extraction in detail calls; the
// colours usually come from a source already cached by the list view.
const colorsTimeout = 1500 * time.Millisecond

// mapper turns applemusic resources and library rows into DTOs. Methods:
// artwork (Apple artwork descriptor → Art at its own aspect ratio), artOf
// (bare template → square Art), centreSquare (Apple artwork → Art of its
// centre square), header (template → backdrop + colours),
// motionOf (editorialVideo → motion cover URL),
// libSong/libAlbum/libArtist/libPlaylist (library rows),
// amSong/amAlbum/amArtist/amPlaylist/amMusicVideo/amStation
// (Apple resources, catalog or library-typed). now (Deps.Now; time.Now
// when nil) decides what is still unreleased (release.go).
type mapper struct {
	art    *artwork.Cache
	motion *motion.Cache
	now    func() time.Time
}

func (m mapper) clock() time.Time {
	if m.now == nil {
		return time.Now()
	}
	return m.now()
}

// release fills an album's release state from its date and Apple's flag.
func (m mapper) release(a *Album, flagged bool) {
	a.ReleaseAt = releaseAt(a.ReleaseDate)
	a.Prerelease = upcoming(a.ReleaseDate, flagged, m.clock())
}

// artwork maps an Apple artwork descriptor: its URLs carry the shape Apple
// serves it at (artwork.Proportions), so the UI can size wide editorial
// art by its aspect ratio.
func (m mapper) artwork(a *applemusic.Artwork) Art {
	if a == nil {
		return Art{}
	}
	w, h := artwork.Proportions(a.URL, a.Width, a.Height)
	return m.sized(a.URL, w, h)
}

// artOf maps a bare template (library rows and the queue keep no size),
// which is shown square.
func (m mapper) artOf(template string) Art { return m.sized(template, 1, 1) }

// centreSquare maps artwork shown as its centre square, cut by Apple's CDN
// from the full image (the "cc" crop): a live programme's 4:1 key art is
// drawn so that square is its tile, which is how Apple's apps show it.
func (m mapper) centreSquare(a *applemusic.Artwork) Art {
	if a == nil {
		return Art{}
	}
	return m.artOf(artwork.WithCrop(a.URL, "cc"))
}

// sized returns template's Art for a w:h shape, each URL's long edge at
// the size the UI renders it.
func (m mapper) sized(template string, w, h int) Art {
	if template == "" || m.art == nil {
		return Art{}
	}
	u := m.art.URLs(template, w, h, [3]int{artSmall, artMedium, artLarge})
	return Art{Small: u[0], Medium: u[1], Large: u[2]}
}

// smallOf is artOf(template).Small without building the other two URLs.
func (m mapper) smallOf(template string) string {
	if template == "" || m.art == nil {
		return ""
	}
	return m.art.URL(template, artSmall, artSmall)
}

// header computes a detail page's backdrop and colours.
func (m mapper) header(ctx context.Context, template string) Header {
	if template == "" || m.art == nil {
		return Header{Colors: []string{}}
	}
	h := Header{Backdrop: m.art.BackdropURL(template), Colors: []string{}}
	ctx, cancel := context.WithTimeout(ctx, colorsTimeout)
	defer cancel()
	if cols, err := m.art.DominantColors(ctx, template); err == nil {
		for _, c := range cols {
			h.Colors = append(h.Colors, c.Hex())
		}
	}
	return h
}

// motionOf returns the Go-served URL of an item's square motion cover, ""
// when it has none.
func (m mapper) motionOf(v applemusic.EditorialVideo) string {
	return m.motion.URL(v.Square())
}

func unixMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// parseMs parses an RFC 3339 timestamp from Apple to Unix ms (0 if absent).
func parseMs(s string) int64 {
	if s == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UnixMilli()
	}
	return 0
}

// mapSlice maps in through f. The result is never nil, so it encodes as an
// empty list.
func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

// Library models.

// libSong maps a stored song. It is a library song unless it is a catalogue
// song the library does not hold (no library ID, or NotInLibrary: a song of
// an added or collaborative playlist): that one is a catalogue item by its
// catalogue ID, with no library ID, so no library action applies to it. An
// upload (no catalogue ID) is always a library song.
func (m mapper) libSong(s library.Song) Song {
	out := Song{
		ID:          s.LibraryID,
		Source:      SourceLibrary,
		CatalogID:   s.CatalogID,
		LibraryID:   s.LibraryID,
		Name:        s.Name,
		Artist:      shownArtist(s.ArtistName, s.Unreleased),
		Album:       s.AlbumName,
		AlbumID:     cmp.Or(s.AlbumLibraryID, s.AlbumCatalogID),
		ArtistID:    cmp.Or(s.ArtistLibraryID, s.ArtistCatalogID),
		DurationMs:  s.DurationMS,
		TrackNumber: s.TrackNumber,
		DiscNumber:  s.DiscNumber,
		ReleaseDate: s.ReleaseDate,
		Genre:       s.Genre,
		Explicit:    s.Explicit,
		HasLyrics:   s.HasLyrics,
		// Uploads play from their library ID; songs not out yet don't, and
		// neither does a library-only song Apple withheld (docs/apple-music-reference.md, "A pre-added (unreleased) album in the library").
		Playable: (s.CatalogID != "" || s.LibraryID != "") && !s.Unreleased && !withheld(s),
		Art:      m.artOf(s.ArtworkTemplate),
	}
	if s.CatalogID != "" && (s.LibraryID == "" || s.NotInLibrary) {
		out.ID, out.Source, out.LibraryID = s.CatalogID, SourceCatalog, ""
		out.AlbumID = cmp.Or(s.AlbumCatalogID, s.AlbumLibraryID)
		out.ArtistID = cmp.Or(s.ArtistCatalogID, s.ArtistLibraryID)
	}
	return out
}

// withheld reports a library song Apple answers "no longer available" for:
// no catalogue copy, no playParams, and a release date of its own. Its
// webPlayback by library ID fails with 3077, where an upload (which has
// playParams) plays. A song with no date of its own and no playParams goes by
// its album (library.SongUnreleased) and is left alone: a pre-added album's
// song that has just come out waits for the next sync to give it playParams.
func withheld(s library.Song) bool {
	return s.CatalogID == "" && s.NoPlayParams && s.ReleaseDate != ""
}

// playSong maps a play recorded on this computer: a catalog song, or the
// library song it was when it is in the library.
func (m mapper) playSong(p *library.Play) Song {
	song := Song{
		ID: p.CatalogID, Source: SourceCatalog, CatalogID: p.CatalogID, LibraryID: p.LibraryID,
		Name: p.Name, Artist: p.Artist, Album: p.Album, DurationMs: p.Duration.Milliseconds(),
		Playable: p.CatalogID != "" || p.LibraryID != "", Art: m.artOf(p.ArtworkTemplate),
	}
	if p.LibraryID != "" {
		song.ID, song.Source = p.LibraryID, SourceLibrary
	}
	return song
}

func (m mapper) libAlbum(a library.Album) Album {
	out := Album{
		ID:          a.LibraryID,
		Source:      SourceLibrary,
		CatalogID:   a.CatalogID,
		LibraryID:   a.LibraryID,
		Name:        a.Name,
		Artist:      a.ArtistName,
		ArtistID:    a.ArtistLibraryID,
		ReleaseDate: a.ReleaseDate,
		Genre:       a.Genre,
		TrackCount:  a.TrackCount,
		Explicit:    a.Explicit,
		Single:      a.Single,
		DateAdded:   unixMs(a.DateAdded),
		Art:         m.artOf(a.ArtworkTemplate),
	}
	var up bool
	out.ReleaseDate, up = libraryRelease(a.ReleaseDate, a.CatalogReleaseDate, a.Prerelease, m.clock())
	out.ReleaseAt, out.Prerelease = releaseAt(out.ReleaseDate), up
	return out
}

// libArtist is a library artist, or one the library holds only through the
// credits of its songs: that one has no library ID, is keyed by its catalogue
// ID and is a catalogue item (no library action applies to it).
func (m mapper) libArtist(a library.Artist) Artist {
	src := SourceLibrary
	if a.LibraryID == "" {
		src = SourceCatalog
	}
	return Artist{
		ID:        cmp.Or(a.LibraryID, a.CatalogID),
		Source:    src,
		CatalogID: a.CatalogID,
		LibraryID: a.LibraryID,
		Name:      a.Name,
		Art:       m.artOf(a.ArtworkTemplate),
	}
}

func (m mapper) libPlaylist(p library.Playlist) Playlist {
	return Playlist{
		ID:           p.LibraryID,
		Source:       SourceLibrary,
		CatalogID:    p.CatalogID,
		LibraryID:    p.LibraryID,
		Name:         p.Name,
		Description:  p.Description,
		Curator:      p.CuratorName,
		CanEdit:      p.CanEdit,
		TrackCount:   p.TrackCount,
		LastModified: parseMs(p.LastModified),
		DateAdded:    unixMs(p.DateAdded),
		Art:          m.artOf(p.ArtworkTemplate),
	}
}

// Catalog (Apple) models. They can also be library resources (search over
// the library, recently played), told apart by their type.

func isLibraryType(typ string) bool { return strings.HasPrefix(typ, "library-") }

// traitsOf reads Apple's audioTraits and Apple Digital Master flag
// (isMasteredForItunes is its former name).
func traitsOf(audioTraits []string, adm bool) Traits {
	t := Traits{AppleDigitalMaster: adm}
	for _, a := range audioTraits {
		switch a {
		case "lossless":
			t.Lossless = true
		case "hi-res-lossless":
			t.Lossless, t.HiResLossless = true, true
		case "atmos":
			t.Atmos = true
		case "spatial":
			t.Spatial = true
		}
	}
	return t
}

func (m mapper) amSong(s applemusic.Song) Song {
	a := s.Attributes
	out := Song{
		ID:          s.ID,
		Source:      SourceCatalog,
		CatalogID:   s.CatalogID(),
		Name:        a.Name,
		Artist:      a.ArtistName,
		Album:       a.AlbumName,
		DurationMs:  a.DurationInMillis,
		TrackNumber: a.TrackNumber,
		DiscNumber:  a.DiscNumber,
		ReleaseDate: a.ReleaseDate,
		Genre:       cmp.Or(a.GenreNames...),
		Explicit:    a.ContentRating == "explicit",
		HasLyrics:   a.HasLyrics,
		Composer:    a.ComposerName,
		Work:        a.WorkName,
		Movement:    a.MovementName,
		Playable:    a.PlayParams != nil && !upcoming(a.ReleaseDate, false, m.clock()),
		Traits:      traitsOf(a.AudioTraits, a.IsAppleDigitalMaster || a.IsMasteredForItunes),
		Art:         m.artwork(a.Artwork),
	}
	out.Artist = shownArtist(a.ArtistName, !out.Playable)
	if isLibraryType(s.Type) {
		out.Source, out.LibraryID = SourceLibrary, s.ID
	}
	if d := s.Relationships.Albums.Data; len(d) > 0 {
		out.AlbumID = d[0].ID
	}
	if d := s.Relationships.Artists.Data; len(d) > 0 {
		out.ArtistID = d[0].ID
		out.Artists = m.amArtists(d)
	}
	return out
}

// amArtists maps an artists relationship: every artist in Apple's order. It
// is nil unless each came as a catalogue artist with its name: without
// include=artists Apple sends the IDs alone, and a library song's artists are
// library artists, which a catalogue artist page can't open.
func (m mapper) amArtists(rel []applemusic.Artist) []Artist {
	out := make([]Artist, 0, len(rel))
	for _, a := range rel {
		if isLibraryType(a.Type) || a.Attributes.Name == "" {
			return nil
		}
		out = append(out, m.amArtist(a))
	}
	return out
}

func (m mapper) amAlbum(a applemusic.Album) Album {
	at := a.Attributes
	out := Album{
		ID:          a.ID,
		Source:      SourceCatalog,
		CatalogID:   a.CatalogID(),
		Name:        at.Name,
		Artist:      at.ArtistName,
		ReleaseDate: at.ReleaseDate,
		Genre:       cmp.Or(at.GenreNames...),
		TrackCount:  at.TrackCount,
		Explicit:    at.ContentRating == "explicit",
		Single:      at.IsSingle,
		Compilation: at.IsCompilation,
		Traits:      traitsOf(at.AudioTraits, at.IsAppleDigitalMaster || at.IsMasteredForItunes),
		Art:         m.artwork(at.Artwork),
		Motion:      m.motionOf(at.EditorialVideo),
	}
	if isLibraryType(a.Type) {
		out.Source, out.LibraryID = SourceLibrary, a.ID
		out.DateAdded = parseMs(at.DateAdded)
	}
	if d := a.Relationships.Artists.Data; len(d) > 0 {
		out.ArtistID = d[0].ID
		out.Artists = m.amArtists(d)
	}
	m.release(&out, at.IsPrerelease)
	return out
}

func (m mapper) amArtist(a applemusic.Artist) Artist {
	out := Artist{
		ID:        a.ID,
		Source:    SourceCatalog,
		CatalogID: a.CatalogID(),
		Name:      a.Attributes.Name,
		Genre:     cmp.Or(a.Attributes.GenreNames...),
		Art:       m.artwork(a.Attributes.Artwork),
		Motion:    m.motionOf(a.Attributes.EditorialVideo),
	}
	if isLibraryType(a.Type) {
		out.Source, out.LibraryID = SourceLibrary, a.ID
	}
	return out
}

func (m mapper) amPlaylist(p applemusic.Playlist) Playlist {
	at := p.Attributes
	out := Playlist{
		ID:           p.ID,
		Source:       SourceCatalog,
		CatalogID:    p.CatalogID(),
		Name:         at.Name,
		Description:  at.Description.Text(),
		Curator:      at.CuratorName,
		CanEdit:      at.CanEdit,
		TrackCount:   len(p.Relationships.Tracks.Data),
		LastModified: parseMs(at.LastModifiedDate),
		Art:          m.artwork(at.Artwork),
		Traits:       traitsOf(at.AudioTraits, false),
		Motion:       m.motionOf(at.EditorialVideo),
	}
	if isLibraryType(p.Type) {
		out.Source, out.LibraryID = SourceLibrary, p.ID
		out.DateAdded = parseMs(at.DateAdded)
	}
	return out
}

func (m mapper) amProfile(p applemusic.Profile) SocialProfile {
	a := p.Attributes
	return SocialProfile{
		ID: p.ID, Name: a.Name, Handle: a.Handle, Verified: a.IsVerified, Private: a.IsPrivate, URL: a.URL,
		Art: m.artwork(a.Artwork),
	}
}

func totalMs(songs []Song) int64 {
	var t int64
	for _, s := range songs {
		t += s.DurationMs
	}
	return t
}

func (m mapper) amMusicVideo(v applemusic.MusicVideo) MusicVideo {
	a := v.Attributes
	out := MusicVideo{
		ID:          v.ID,
		Source:      SourceCatalog,
		CatalogID:   v.CatalogID(),
		Name:        a.Name,
		Artist:      a.ArtistName,
		Album:       a.AlbumName,
		DurationMs:  a.DurationInMillis,
		ReleaseDate: a.ReleaseDate,
		Genre:       cmp.Or(a.GenreNames...),
		Explicit:    a.ContentRating == "explicit",
		Has4K:       a.Has4K,
		HasHDR:      a.HasHDR,
		URL:         a.URL,
		Art:         m.artwork(a.Artwork),
	}
	if isLibraryType(v.Type) {
		out.Source, out.LibraryID = SourceLibrary, v.ID
	}
	if d := v.Relationships.Artists.Data; len(d) > 0 && !isLibraryType(d[0].Type) {
		out.ArtistID = d[0].ID
	}
	return out
}

// libMusicVideo maps a stored library music video.
func (m mapper) libMusicVideo(v library.MusicVideo) MusicVideo {
	return MusicVideo{
		ID:          v.LibraryID,
		Source:      SourceLibrary,
		CatalogID:   v.CatalogID,
		LibraryID:   v.LibraryID,
		Name:        v.Name,
		Artist:      v.ArtistName,
		Album:       v.AlbumName,
		DurationMs:  v.DurationMS,
		ReleaseDate: v.ReleaseDate,
		Genre:       v.Genre,
		Explicit:    v.Explicit,
		Has4K:       v.Has4K,
		HasHDR:      v.HasHDR,
		URL:         v.URL,
		Art:         m.artwork(&applemusic.Artwork{URL: v.ArtworkTemplate, Width: v.ArtworkWidth, Height: v.ArtworkHeight}),
	}
}

// stationArt maps a station's artwork, which is shown as a square cover. A
// live station's is often 4:1 key art (Apple Music 1: 4320×1080, pale grey
// with the logo centred) drawn so that the centre square is its tile; asked
// at its own shape and drawn in a square box it left light bars (#309), so
// wide art is cut to that square by Apple's CDN, as a programme's is.
func (m mapper) stationArt(a *applemusic.Artwork) Art {
	if a != nil && a.Width >= 2*a.Height && a.Height > 0 {
		return m.centreSquare(a)
	}
	return m.artwork(a)
}

// amStation maps a catalog station; playability comes from
// stationPlayability (radio.go).
func (m mapper) amStation(s applemusic.Station) Station {
	a := s.Attributes
	out := Station{
		ID:         s.ID,
		Name:       a.Name,
		Kind:       stationKind(s),
		Provider:   a.StationProviderName,
		DurationMs: a.DurationInMillis,
		URL:        a.URL,
		Art:        m.stationArt(a.Artwork),
		Motion:     m.motionOf(a.EditorialVideo),
	}
	if n := a.Notes(); n != nil {
		// Short is a label ("Live Station") when a tagline exists, else
		// the one-line description (mood stations).
		out.Tagline = cmp.Or(n.Tagline, n.Short)
		if n.Standard != out.Tagline {
			out.Notes = n.Standard
		}
	}
	if a.AirTime != nil {
		out.AirTimeMs = parseMs(a.AirTime.Start)
	}
	if d := s.Relationships.RadioShow.Data; len(d) > 0 {
		out.ShowID, out.ShowName, out.HostName = d[0].ID, d[0].Attributes.Name, d[0].Attributes.ShowHostName
	}
	out.Playable, out.Unavailable = stationPlayability(s)
	out.HasPage = stationHasPage(out.Kind, -1)
	return out
}
