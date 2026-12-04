package services

// Playback events.
const (
	EventPlaybackState = "playback:state" // PlaybackState (latest wins)
	EventPlaybackQueue = "playback:queue" // QueueState, only when the queue changed
)

// QueueItem is one queue slot. UID is stable while the slot exists, so it
// suits list keys. ID/Source identify the song (or, with Video, the music
// video) for navigation.
type QueueItem struct {
	UID       uint64 `json:"uid"`
	ID        string `json:"id"`
	Source    Source `json:"source"`
	CatalogID string `json:"catalogId"`
	LibraryID string `json:"libraryId"`
	// PlaybackID is the ID the playback engine knows the slot's item by
	// (coordinator.Item.ID): what the engine's per-item data, such as the
	// loudness of the bands the now-playing bars show, is keyed by. It may
	// differ from ID: a music video's carries a prefix, and a song queued by
	// its catalogue ID has its library ID as ID once it is in the library.
	PlaybackID string `json:"playbackId"`
	Name       string `json:"name"`
	Artist     string `json:"artistName"`
	Album      string `json:"albumName"`
	AlbumID    string `json:"albumId"` // in Source; "" when unknown
	ArtistID   string `json:"artistId"`
	// Artists are every credited artist where the slot's songs were fetched
	// from the catalogue (Song.Artists); empty for one played from the
	// library or a stored row, which the UI resolves through
	// CatalogService.SongArtists when the song names several.
	Artists    []Artist `json:"artists"`
	DurationMs int64    `json:"durationMs"`
	Art        Art      `json:"art"`
	Backdrop   string   `json:"backdrop"`
	// Auto: the slot was added by the station or AutoPlay, not the user.
	Auto bool `json:"auto"`
	// Live: a live radio stream (no duration, cannot seek).
	Live bool `json:"live"`
	// Broadcast: a local broadcaster, which has no page of its own (its
	// name is not a link).
	Broadcast bool `json:"broadcast"`
	// Added: the user queued the song by hand (Play Next, Add to Queue)
	// rather than it coming with the album or playlist that was played.
	Added bool `json:"added"`
	// Explicit: Apple rates the song explicit (skipped while the account
	// restricts explicit content).
	Explicit bool `json:"explicit"`
	// Video: a music video (ID and CatalogID are its catalog ID): it
	// plays in the video view, in SD; it has no album or lyrics.
	Video bool `json:"video"`
}

// IsUpload reports whether the slot is a song the user uploaded: in the
// library with no catalogue copy (Song.IsUpload).
func (q QueueItem) IsUpload() bool {
	return !q.Video && !q.Live && q.Source == SourceLibrary && q.CatalogID == ""
}

// PlayFrom names where PlayItems' songs come from. Kind is "album",
// "playlist" or "artist" for an Apple collection (ID its catalog or
// library ID; plays are reported with it), "" for anything else (ID is
// then a label such as "search").
type PlayFrom struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// QueueContainer is the collection the current song was queued from:
// Kind album, playlist, artist or station, and its ID.
type QueueContainer struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// SleepTimer is the sleep timer. Mode is "after" (playback pauses at
// EndsAt, Unix ms), "track" (when the current song ends) or "queue"
// (when the last song the user queued ends).
type SleepTimer struct {
	Mode   string `json:"mode"`
	EndsAt int64  `json:"endsAt"` // 0 unless Mode is "after"
}

// QueueStation is the station feeding the queue: one the user started, or
// AutoPlay continuing after the user's queue.
type QueueStation struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	AutoPlay bool   `json:"autoPlay"`
}

// OnAir is what a local broadcaster's stream names as on air: Title may
// be the whole "Artist - Title" line (Shoutcast streams); Artist is ""
// unless the stream names it separately.
type OnAir struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	// Art is the song's cover from the Apple Music catalog; empty (no
	// pictures) when the catalog has no such song.
	Art Art `json:"art"`
}

// BroadcasterInfo is what TuneIn says about the local broadcaster playing,
// for Now Playing: any field may be empty.
type BroadcasterInfo struct {
	Description string `json:"description"`
	Genre       string `json:"genre"`
	Location    string `json:"location"`
	Website     string `json:"website"` // an http(s) page, opened in the browser
}

// PlaybackControls is which playback controls apply to the current item.
// While a live radio station plays, only pause and the volume do: it has
// no timeline, nothing before or after it, and no queue to shuffle,
// repeat, continue with AutoPlay or add to. A station that plays songs
// keeps its skips. With nothing playing, Previous, Next and Seek are off
// and the modes (Shuffle, Repeat, AutoPlay) and Queue stay on.
type PlaybackControls struct {
	Previous bool `json:"previous"`
	Next     bool `json:"next"`
	Seek     bool `json:"seek"`
	Shuffle  bool `json:"shuffle"`
	Repeat   bool `json:"repeat"`
	AutoPlay bool `json:"autoPlay"`
	// Queue: Play Next and Add to Queue take effect.
	Queue bool `json:"queue"`
}

// PlaybackState is the now-playing state ("playback:state", latest wins).
// PositionMs is exact at At (Unix ms); while State is "playing" the UI
// extrapolates PositionMs + (now - At). Events are sent on changes only.
type PlaybackState struct {
	// State is idle, loading, playing, paused, ended or error.
	State      string     `json:"state"`
	Current    *QueueItem `json:"current"`
	Index      int        `json:"index"` // of Current in the queue, -1 when none
	PositionMs int64      `json:"positionMs"`
	DurationMs int64      `json:"durationMs"`
	At         int64      `json:"at"`
	Volume     float64    `json:"volume"` // 0..1
	Shuffle    bool       `json:"shuffle"`
	Repeat     string     `json:"repeat"` // off, all, one
	// Context is the PlayItems label (album or playlist ID) the queue came
	// from.
	Context      string `json:"context"`
	QueueLength  int    `json:"queueLength"`
	QueueVersion uint64 `json:"queueVersion"`
	// Controls says which controls apply to what plays: every surface
	// reads it, none works it out again.
	Controls PlaybackControls `json:"controls"`
	// Error is the latest playback failure (clears once an item plays).
	Error ErrorCode `json:"error"`
	// AuthRequired: Apple rejected the credentials; playback is paused
	// until the user signs in again and resumes.
	AuthRequired bool `json:"authRequired"`
	// NoCDM: the Widevine CDM isn't ready yet (downloading, or the
	// download failed: "cdm:status" says which); the item waits, paused,
	// until a play succeeds.
	NoCDM bool `json:"noCdm"`
	// Preview: the current song plays as Apple's 30-second preview, not
	// the full track (a test or development engine: SONA_PREVIEW=1); the
	// player labels it, and nothing reports it as a play.
	Preview bool `json:"preview"`
	// Spatial: the current song plays as its Spatial Audio rendition
	// (Apple's binaural headphone mix); the player says so.
	Spatial bool `json:"spatial"`
	// SpatialMiss: why the current song plays in stereo although Spatial
	// Audio is on and Apple lists the song with a Spatial Audio or Atmos
	// mix: "no_mix" (Apple publishes none Sona can play), "apple_only"
	// (Apple keeps the mix for its own apps: FairPlay-only, or a licence
	// it refused) or "unavailable" (any other failure); "" otherwise,
	// including while the setting is off and for a song with no such mix.
	SpatialMiss string `json:"spatialMiss"`
	// OnAir is what the current local broadcaster's stream says is on
	// air (the song or advert it names), as heard; nil when it says
	// nothing.
	OnAir *OnAir `json:"onAir"`
	// Broadcaster is what is known of the current local broadcaster
	// beyond its on-air line (TuneIn's profile); nil when nothing is.
	Broadcaster *BroadcasterInfo `json:"broadcaster"`
	// AutoPlay: similar music continues when the queue ends.
	AutoPlay bool `json:"autoPlay"`
	// Station feeding the queue, nil when none.
	Station *QueueStation `json:"station"`
	// Container is the collection the current song came from, nil when
	// none.
	Container *QueueContainer `json:"container"`
	// Sleep is the sleep timer, nil when off.
	Sleep *SleepTimer `json:"sleep"`
	// CanUndoReplace: UndoReplace can bring back the queue the last play
	// of a collection or station replaced.
	CanUndoReplace bool `json:"canUndoReplace"`
}

// QueueState is the queue ("playback:queue", sent when Version changes).
type QueueState struct {
	Version uint64      `json:"version"`
	Index   int         `json:"index"`
	Items   []QueueItem `json:"items"`
	// History is what played this session, newest first.
	History []QueueItem `json:"history"`
	// Station feeding the queue (its slots are Auto), nil when none.
	Station *QueueStation `json:"station"`
}
