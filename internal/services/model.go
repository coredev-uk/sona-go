package services

// DTOs are shaped for the UI: durations and timestamps in integer
// milliseconds (timestamps as Unix ms, 0 when unknown), artwork as
// Go-served /art/ URLs (never Apple templates), IDs as strings.

// Source says where an item's ID lives.
type Source string

const (
	SourceLibrary Source = "library" // ID is a library ID ("i.…", "l.…", "p.…", "r.…")
	SourceCatalog Source = "catalog" // ID is a catalog ID ("1440…", "pl.…")
)

// Artwork sizes handed to the UI, in device pixels (the CSS size ×2): the
// long edge of each Art URL.
const (
	artSmall  = 96   // list rows, queue, now-playing bar (48 CSS px)
	artMedium = 400  // grid tiles (up to 200 CSS px)
	artLarge  = 1000 // detail headers, full-screen now playing
)

// Art is an item's artwork at the sizes the UI renders. Every URL is ""
// when the item has no artwork. Each ends in "<w>x<h>.jpg" at the shape
// Apple serves the artwork at (square for covers, 16:9 for music videos,
// 2.4:1 or 4:1 for editorial banners); the UI serves other sizes by
// replacing that path element (long edge 16–2048).
type Art struct {
	Small  string `json:"small"`
	Medium string `json:"medium"`
	Large  string `json:"large"`
}

// ArtworkColors are Apple's colours for a cover ("#rrggbb"; each "" when
// Apple gives none): Background is the colour the cover sits on, Text1
// and Text2 the primary and secondary text colours Apple picks to set
// over it, Text3 and Text4 softer ones. They are Apple's choices, not
// checked for contrast: the UI checks them before use.
type ArtworkColors struct {
	Background string `json:"background"`
	Text1      string `json:"text1"`
	Text2      string `json:"text2"`
	Text3      string `json:"text3"`
	Text4      string `json:"text4"`
}

// Traits are an item's audio badges from Apple's attributes (audioTraits,
// isAppleDigitalMaster). They are labels only: Sona streams AAC.
type Traits struct {
	Lossless           bool `json:"lossless"`
	HiResLossless      bool `json:"hiResLossless"`
	Atmos              bool `json:"atmos"`
	Spatial            bool `json:"spatial"`
	AppleDigitalMaster bool `json:"appleDigitalMaster"`
}

// Song is a track from the library or the catalog.
type Song struct {
	// ID is the item's ID in Source. PlaybackService takes {id, source}.
	ID        string `json:"id"`
	Source    Source `json:"source"`
	CatalogID string `json:"catalogId"` // "" for uploads
	LibraryID string `json:"libraryId"` // "" for catalog songs
	Name      string `json:"name"`
	Artist    string `json:"artistName"`
	Album     string `json:"albumName"`
	// AlbumID and ArtistID are in the same Source as the song ("" when
	// unknown), except that a library song with no library album or artist
	// of its own names the catalogue's. ArtistID is the first of Artists,
	// for code that needs one.
	AlbumID  string `json:"albumId"`
	ArtistID string `json:"artistId"`
	// Artists are every artist Apple credits the song to, in its order (the
	// ones Artist joins: "A & B"), catalogue artists with ID and name. Empty
	// where it is not known: a library song or a queue slot whose catalogue
	// copy has not been looked up (CatalogService.SongArtists), an upload.
	// A "feat." artist is not here unless Apple credits it: Apple's
	// relationship lists only who artistName names (the title carries the
	// rest).
	Artists     []Artist `json:"artists"`
	DurationMs  int64    `json:"durationMs"`
	TrackNumber int      `json:"trackNumber"`
	DiscNumber  int      `json:"discNumber"`
	ReleaseDate string   `json:"releaseDate"` // YYYY-MM-DD or ""
	Genre       string   `json:"genre"`
	Explicit    bool     `json:"explicit"`
	HasLyrics   bool     `json:"hasLyrics"`
	// Composer is Apple's composer credit ("Lindsey Buckingham", "Taylor
	// Swift & Jack Antonoff"); Work and Movement name the classical work
	// a track belongs to and its movement ("Goldberg Variations, BWV 988",
	// "Aria"). Catalog songs only; "" when Apple gives none.
	Composer string `json:"composerName"`
	Work     string `json:"workName"`
	Movement string `json:"movementName"`
	// Playable is false for catalog songs without play parameters (not
	// streamable in the storefront).
	Playable bool   `json:"playable"`
	Traits   Traits `json:"traits"`
	Art      Art    `json:"art"`
}

// IsUpload reports whether the song is one the user uploaded: in the library
// with no catalogue copy. It has no song page and plays in place. A
// pre-added album's song not out yet has no catalogue copy either, but it
// doesn't play: it is Apple's, not an upload.
func (s Song) IsUpload() bool {
	return s.Source == SourceLibrary && s.CatalogID == "" && s.Playable
}

// Album is an album from the library or the catalog.
type Album struct {
	ID        string `json:"id"`
	Source    Source `json:"source"`
	CatalogID string `json:"catalogId"`
	LibraryID string `json:"libraryId"`
	Name      string `json:"name"`
	Artist    string `json:"artistName"`
	ArtistID  string `json:"artistId"`
	// Artists are every artist Apple credits the album to, in its order, as
	// Song.Artists (a compilation under "Various Artists" has none: Apple
	// credits no artist to it).
	Artists     []Artist `json:"artists"`
	ReleaseDate string   `json:"releaseDate"` // YYYY-MM-DD, a year alone, or ""
	// ReleaseAt is when the album comes out (local midnight on
	// ReleaseDate, Unix ms; 0 when ReleaseDate isn't a full date).
	// Prerelease: not out yet, so its unreleased songs don't play
	// (release.go). It is decided when the DTO is made: compare ReleaseAt
	// with the clock to see the release happen.
	ReleaseAt  int64  `json:"releaseAt"`
	Prerelease bool   `json:"prerelease"`
	Genre      string `json:"genre"`
	TrackCount int    `json:"trackCount"`
	Explicit   bool   `json:"explicit"`
	Single     bool   `json:"single"`
	// Compilation: Apple marks the album a compilation (isCompilation), so
	// its artist line ("Various Artists") names no artist. Catalog albums
	// only: a library album's is always false.
	Compilation bool   `json:"compilation"`
	DateAdded   int64  `json:"dateAdded"` // library only
	Traits      Traits `json:"traits"`
	Art         Art    `json:"art"`
	// Motion is the album's square motion artwork, for its tile (a
	// Go-served /motion/<key>/<size>.mp4 URL; "" when Apple has none or
	// for library items). Artist, Playlist and Station carry the same.
	Motion string `json:"motion"`
}

// Artist is an artist from the library or the catalog.
type Artist struct {
	ID        string `json:"id"`
	Source    Source `json:"source"`
	CatalogID string `json:"catalogId"`
	LibraryID string `json:"libraryId"`
	Name      string `json:"name"`
	Genre     string `json:"genre"`
	Art       Art    `json:"art"`
	Motion    string `json:"motion"` // as Album.Motion (motionArtistSquare1x1)
}

// Playlist is a playlist from the library or the catalog.
type Playlist struct {
	ID           string `json:"id"`
	Source       Source `json:"source"`
	CatalogID    string `json:"catalogId"` // "" for private library playlists
	LibraryID    string `json:"libraryId"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Curator      string `json:"curatorName"`
	CanEdit      bool   `json:"canEdit"`
	TrackCount   int    `json:"trackCount"`
	LastModified int64  `json:"lastModified"`
	DateAdded    int64  `json:"dateAdded"` // library only
	Art          Art    `json:"art"`
	Traits       Traits `json:"traits"`
	Motion       string `json:"motion"` // as Album.Motion
}

// SocialProfile is an Apple Music user profile.
type SocialProfile struct {
	ID       string `json:"id"` // "sp.…"
	Name     string `json:"name"`
	Handle   string `json:"handle"`
	Verified bool   `json:"verified"`
	Private  bool   `json:"private"`
	URL      string `json:"url"`
	Art      Art    `json:"art"`
}

// MusicVideo is a music video from the catalog or the library. Its Art is
// a 16:9 frame (the Go variants keep the aspect: Medium is 400 px wide).
// Video playback is not supported; URL opens it on music.apple.com.
type MusicVideo struct {
	ID          string `json:"id"`
	Source      Source `json:"source"`
	CatalogID   string `json:"catalogId"`
	LibraryID   string `json:"libraryId"`
	Name        string `json:"name"`
	Artist      string `json:"artistName"`
	ArtistID    string `json:"artistId"` // catalog artist ID, "" when unknown
	Album       string `json:"albumName"`
	DurationMs  int64  `json:"durationMs"`
	ReleaseDate string `json:"releaseDate"`
	Genre       string `json:"genre"`
	Explicit    bool   `json:"explicit"`
	Has4K       bool   `json:"has4K"`
	HasHDR      bool   `json:"hasHDR"`
	URL         string `json:"url"` // music.apple.com page, "" for library-only items
	Art         Art    `json:"art"`
}

// Header is the hero artwork of a detail page: a pre-blurred backdrop and
// 2–3 dominant colours ("#rrggbb", most prominent first; empty when they
// could not be computed in time), and Apple's looping motion cover as a
// Go-served /motion/<key>/<size>.mp4 URL ("" when the item has none;
// catalog album, playlist, artist and station pages only).
type Header struct {
	Backdrop string   `json:"backdrop"`
	Colors   []string `json:"colors"`
	Motion   string   `json:"motion"`
}

// AlbumDetail is an album with its tracks in disc/track order.
type AlbumDetail struct {
	Album      Album  `json:"album"`
	Tracks     []Song `json:"tracks"`
	DurationMs int64  `json:"durationMs"` // sum of the tracks
	Label      string `json:"recordLabel"`
	Copyright  string `json:"copyright"`
	Notes      string `json:"notes"` // editorial notes (catalog), may contain HTML-free text
	// InLibrary: the album (or part of it) is in the user's library. For a
	// catalog album found there, Album.LibraryID is the library copy's ID
	// ("" right after LibraryService.Add, until the sync stores it).
	InLibrary bool   `json:"inLibrary"`
	Header    Header `json:"header"`
}

// ArtistDetail is an artist page. Catalog artists carry TopSongs and their
// full discography in Albums; library artists carry their library Albums
// and Songs.
type ArtistDetail struct {
	Artist   Artist  `json:"artist"`
	TopSongs []Song  `json:"topSongs"`
	Albums   []Album `json:"albums"`
	Songs    []Song  `json:"songs"`
	Header   Header  `json:"header"`
}

// TrackRef names an item to queue: a song, or with Kind TrackKindVideo a
// music video, by its ID in Source (as in Song.ID and Song.Source, or
// MusicVideo.ID and MusicVideo.Source).
type TrackRef struct {
	ID     string `json:"id"`
	Source Source `json:"source"`
	Kind   string `json:"kind,omitempty"` // "" (a song) or TrackKindVideo
}

// TrackKindVideo is TrackRef.Kind for a music video.
const TrackKindVideo = "music-video"

// Station kinds (Station.Kind).
const (
	StationTracks    = "tracks"    // algorithmic: artist, song, mood, personal, genre, AutoPlay
	StationLive      = "live"      // Apple Music live radio (Apple Music 1, Hits, …)
	StationBroadcast = "broadcast" // local broadcaster's own clear stream (Capital, KISS; TuneIn)
	StationEpisode   = "episode"   // on-demand radio show episode
)

// Station is a radio station or radio episode ("ra.…" catalog ID).
type Station struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is StationTracks, StationLive, StationBroadcast or StationEpisode.
	Kind string `json:"kind"`
	// Playable: Sona can play it. Unavailable says why not ("" when
	// playable).
	Playable    bool               `json:"playable"`
	Unavailable StationUnavailable `json:"unavailable"`
	// HasPage: the station has a page worth opening (a schedule, an
	// episode's show, the songs a track station plays first). A station
	// without one (a local broadcaster, a live station with no schedule)
	// plays when it is opened and offers its menu; the player and Now
	// Playing show what it has on air.
	HasPage    bool   `json:"hasPage"`
	Provider   string `json:"provider"` // stationProviderName, e.g. "Apple Music", "TuneIn"
	Tagline    string `json:"tagline"`
	Notes      string `json:"notes"`
	ShowID     string `json:"showId"` // radio show (apple-curator) of an episode, "" if none
	ShowName   string `json:"showName"`
	HostName   string `json:"hostName"`
	AirTimeMs  int64  `json:"airTimeMs"`  // episode's original broadcast start (Unix ms), 0 if none
	DurationMs int64  `json:"durationMs"` // episodes only
	URL        string `json:"url"`        // music.apple.com link, "" if none
	Art        Art    `json:"art"`
	Motion     string `json:"motion"` // as Album.Motion (live, personal and mood stations)
}

// Item kinds: what an Item is and which page it opens.
const (
	ItemAlbum      = "album"       // Album set; /album/$id
	ItemPlaylist   = "playlist"    // Playlist set; /playlist/$id
	ItemSong       = "song"        // Song set; plays in place
	ItemArtist     = "artist"      // Artist set; /artist/$id
	ItemStation    = "station"     // Station set; /station/$id
	ItemMusicVideo = "music-video" // MusicVideo set; /music-video/$id
	ItemCurator    = "curator"     // apple-curator or curator; /curator/$id
	ItemRoom       = "room"        // editorial "See all" grid; /room/$id
	ItemMultiroom  = "multiroom"   // campaign page; /multiroom/$id
	ItemGrouping   = "grouping"    // editorial hub; /grouping/$id
	ItemCharts     = "charts"      // Charts; ID is a genre ID ("" for all music)
	ItemConcerts   = "concerts"    // the Concerts page; ID "" (a concert's or an artist's link goes to the artist)
	ItemReplay     = "replay"      // the Replay page; ID a period ("all-time", "year-2025", "month-2025-11"; "" the default one)
	ItemLink       = "link"        // only on the web (uploaded videos, music movies, posts): URL
)

// Item is one card of any kind on a recommendation or editorial shelf, a
// chart, a room or a search result. Exactly one of the typed fields is set
// for the kinds that have one (see the Item* constants), so a card can play
// or offer the item's actions; the flat fields are what the card shows.
type Item struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
	// Subtitle is the artist, curator, host or provider line.
	Subtitle string `json:"subtitle"`
	// Caption is Apple's reason or editorial badge in sentence case ("Made
	// for you", "New album"), "" when none.
	Caption string `json:"caption"`
	// Description is the one line Apple writes for the item on an editorial
	// hero card: the content's notes ("Don Toliver just wants to …"), or the
	// card's own tagline. "" when none, and on other cards.
	Description string `json:"description"`
	// Art is the item's own artwork: square, round for artists, 16:9 for
	// videos.
	Art Art `json:"art"`
	// Wide is wide editorial artwork for hero cards (Go variants keep the
	// aspect; empty when the item has none); Color its background
	// ("#rrggbb", "" when unknown) for letterboxing.
	Wide     Art    `json:"wide"`
	Color    string `json:"color"`
	Explicit bool   `json:"explicit"`
	URL      string `json:"url"` // music.apple.com page, "" when unknown

	Song       *Song       `json:"song,omitempty"`
	Album      *Album      `json:"album,omitempty"`
	Playlist   *Playlist   `json:"playlist,omitempty"`
	Artist     *Artist     `json:"artist,omitempty"`
	Station    *Station    `json:"station,omitempty"`
	MusicVideo *MusicVideo `json:"musicVideo,omitempty"`
}

// IsUpload reports whether the item is a song the user uploaded (Song.IsUpload).
func (it Item) IsUpload() bool { return it.Kind == ItemSong && it.Song != nil && it.Song.IsUpload() }

// Section kinds: how an editorial or recommendation section is presented.
const (
	SectionHero     = "hero"     // wide editorial cards (Item.Wide)
	SectionFeature  = "feature"  // large cards with captions (Home's "notes" shelves)
	SectionShelf    = "shelf"    // a row of cover cards
	SectionTracks   = "tracks"   // songs, as a compact track list
	SectionBricks   = "bricks"   // category tiles linking to curators, rooms, multirooms
	SectionLinks    = "links"    // text links (Items without art)
	SectionLive     = "live"     // live radio stations
	SectionStations = "stations" // local broadcasters, as a dense station list
	SectionText     = "text"     // a paragraph (Text)
	// SectionConcerts is Home's concerts shelf: no Items, the UI
	// shows the concerts near the user (ConcertsService) in its place.
	SectionConcerts = "concerts"
	// SectionPlaylists is a curator's playlists as a row of cover cards,
	// untitled: the UI words its heading.
	SectionPlaylists = "playlists"
)

// Section is one block of an editorial page or Home.
type Section struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"` // "" for untitled heroes
	Text  string `json:"text"`  // SectionText only
	Items []Item `json:"items"`
	// Room is the room ID of the section's "See all" grid ("" for none).
	Room string `json:"room"`
	// SeeAll: a Home shelf with a "See all" view (by Section.ID).
	SeeAll bool `json:"seeAll"`
	// Source is a Home shelf's source in Apple's recommendations
	// ("recently-played", "your-favorites", "music-recommendations", …);
	// "" on editorial pages.
	Source string `json:"source"`
}

// EditorialPage is an editorial page: a grouping (New, Radio, hubs), a
// curator (genre, radio show, brand) or a multiroom (campaign).
type EditorialPage struct {
	Kind     string    `json:"kind"` // ItemGrouping, ItemCurator or ItemMultiroom
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Subtitle string    `json:"subtitle"` // curator kind or show host, "" otherwise
	Notes    string    `json:"notes"`    // editorial description, plain text
	Art      Art       `json:"art"`      // square logo or cover, may be empty
	Wide     Art       `json:"wide"`     // banner, may be empty
	Color    string    `json:"color"`
	URL      string    `json:"url"`
	Sections []Section `json:"sections"`
	// FetchedAt is when the page was fetched from Apple (Unix ms); Stale
	// is set when a cached copy past its lifetime is served because Apple
	// could not be reached.
	FetchedAt int64 `json:"fetchedAt"`
	Stale     bool  `json:"stale"`
}
