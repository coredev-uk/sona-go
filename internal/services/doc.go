// Package services is Sona's service surface: UI-shaped
// wrappers over the core packages (auth, catalog, library, playback
// coordinator, artwork, settings), and the start-up policy that keeps cold
// start local until the first paint.
//
// # Module contract (for feature work)
//
// One feature = one service, in its own files:
//
//   - <feature>.go: the service type (exported methods are what the UI
//     calls; everything else unexported), and its constructor
//     func new<Feature>Service(e *Env) *<Feature>Service.
//   - <feature>_dto.go: the feature's own DTOs, its event name constants
//     (plain declarations, no registration here).
//   - One line in registry.go: {"<feature>", svc(new<Feature>Service)}
//     (the registry returns the typed instances; Service[T] finds one).
//   - The UI calls the typed service directly (services.Service[T](core))
//     from its feature package under internal/ui/features, and follows an
//     event with store.On over Deps.Emit, so there is nothing else to
//     register. Features never call each other's services.
//
// Shared pieces every feature uses:
//
//   - model.go: DTOs shared by more than one feature — Source
//     ("library"|"catalog"), Art (Go-served /art/<key>/<w>x<h>.jpg URLs,
//     long edge Small 96 / Medium 400 / Large 1000 px, at the shape Apple
//     serves the artwork: square covers, 16:9 frames, wide banners),
//     Header (backdrop + colours + motion: a
//     Go-served /motion/ URL of Apple's motion cover), Song, Album,
//     Artist, Playlist (the card-level types), AlbumDetail, ArtistDetail,
//     PlaylistDetail, TrackRef. A type moves here when a second feature
//     needs it.
//   - mappers.go: mapper (Env.m) turns applemusic resources (am*) and
//     library rows (lib*) into those DTOs; artOf/header build artwork
//     URLs, motionOf motion artwork URLs (internal/motion). New resource
//     kinds get their mapper here.
//   - env.go: Env embeds Deps (DB, Auth, API, Catalog, Library, Syncer,
//     Art, Engine, Coord, History, Private, Settings, Storefront, Gate, Emit,
//     Logger, Now, OpenURL, Focus, Focused (main window has focus),
//     Windows (the desktop shell: main/mini player windows), Platform
//     (the OS integrations, below), Paths, Version, …) and provides
//     Report/Fail (route Apple 401/403s to auth triage — call it on every
//     failed Apple request), OnNetwork (work after first paint; never touch
//     the network earlier), OnSignOut (wipe steps, before the user-data
//     wipe), OnClose (shutdown steps), OnHoldHost (a playback host the
//     feature runs itself, let go of while an update swaps the install's
//     files), Go (start a background goroutine:
//     a panic is recovered and logged with its stack; never a bare `go`),
//     and members (catalog item → in the library).
//   - A save the UI must hear about goes through Env.updateSettings, never
//     Settings.Update followed by Emit(EventSettingsChanged, …): the UI
//     keeps the latest event, so the event is sent inside the store's update
//     (Store.UpdateThen) and follows the save order. A later save from an
//     observer's goroutine (the autostart undo) can't be announced first.
//   - errors.go: every returned error is worded by the UI from its
//     code (CodeOf, an ErrorCode; i18n.ErrorText); the error's own
//     message, Go's English, is for logs.
//     Go's text never reaches the UI: a DTO field that explains a failure
//     carries an ErrorCode, or its own string enum for a non-error reason
//     (StationUnavailable, playback.SandboxGap), never free text
//     (errors_test.go walks the bound types). New classes of failure the
//     user needs to tell apart get a sentinel error, a Code constant and
//     a CodeOf case, plus wording in internal/ui/i18n/errors.go.
//   - Text Go shows itself, outside the UI (notification buttons,
//     file chooser titles and filters, the sleep inhibitor's reason), is
//     an l10n.Message shown through Deps.Language.Printer() when it is
//     shown, so it follows the Language setting (site/src/content/docs/contributing/translations.md,
//     "Go's own text").
//   - applemusic: one file per Apple domain; new amp-api endpoints are
//     one-liners with applemusic.AMP / AMPResource / AMPResources and
//     AMPQuery{Views, Include, Extend, With, Fields, Limit, Offset, Extra}
//     (platform=web is always sent).
//
// Starting a queue (playback.go): PlayItems, PlayNext, Append and Insert
// resolve their refs to queue items from SQLite first, and fetch the catalog
// songs not stored yet together (catalog.Songs: one request per hundred, the
// whole of a chart, a room or search results in one round trip). The first
// song waits for all of it, so a request per song would delay playback by the
// length of the queue (50 chart songs: 9 s one by one, 0.3 s together). A
// PlayItems or PlayLibrary still resolving when a later one starts is
// cancelled and ends without a failure: the last one chosen is the one that
// plays.
//
// Artists of a song: Song.Artists, Album.Artists and QueueItem.Artists hold
// every artist Apple credits, in its order, filled from the artists
// relationship when the catalogue sent it named (include=artists). A library
// song or a stored queue slot has only its first artist's ID; its catalogue
// copy's artists come from CatalogService.SongArtists, which asks for the
// songs in the same batches (catalog.Songs) and is called lazily, as the UI
// shows the song, never by the sync. Nothing of it is stored in the library:
// the catalogue cache keeps the copy.
//
// Credited people: a song page's credits (CatalogSong.Credits) carry a name,
// roles and a picture and no link to an artist, because Apple's credit-artists
// resource has none (docs/apple-music-reference.md, "Linking a credited person
// to an artist"). CatalogService.CreditedArtist finds the artist by name when
// a credit is opened, not when the page is built: the song's own artists
// (OwnArtist) need no request; any other name is one search of the catalogue's
// artists (cached like every search), and is that artist only when exactly one
// result has the name. None or several are "" and the UI opens its search.
//
// Audio (audio.go) applies config.Settings.Audio and Settings.Crossfade to
// the engine: the equaliser, the output device, Sound Check and the
// crossfade length are sent at start and from a Settings.OnChange
// observer; it offers the band/preset table, a live
// equaliser preview while a control is dragged (not saved) and the list
// of PipeWire outputs (from the engine). Volume stays the slider value everywhere (settings,
// coordinator, MPRIS); only the engine maps it through
// playback.VolumeGain. The player owns it: the player bar, MPRIS and
// `sona volume` set it on the coordinator, PlaybackService saves it into
// the settings a second after it settles (and on quit), and
// SystemService.UpdateSettings keeps the saved volume whatever it is sent.
//
// Themes (themes.go) lists the user's theme files, `<config dir>/themes/*.json`
// (at most 100, each read up to MaxThemeFileBytes = 256 KiB), and opens
// the folder, creating it on demand. After the first paint it polls the
// folder every two seconds (names, sizes and times; no watcher
// dependency) and emits "themes:changed" with the files when one changes.
// It does not parse them: the UI's theme registry (internal/ui/theme)
// checks and applies a file, keeping the last good theme when an edit is
// refused (site/src/content/docs/reference/theme-format.md).
//
// Add-ons (addons.go, addonhost.go; site/src/content/docs/reference/addons.md) are programs Sona runs
// beside itself, or WebAssembly modules it runs inside itself. AddonsService
// lists the folders of the user's add-ons
// directory (internal/addons validates each manifest and its executable),
// grants the permissions the user approves when they enable one, and after
// the first paint runs the enabled ones: one supervising goroutine each,
// locked to its OS thread so a native add-on dies with Sona, restarting with a
// growing wait and switching an add-on off after repeated crashes
// ("addons:notice"). "addons:changed" carries the list. An add-on talks
// protocol v2 (cli.Session) over its standard streams; addonHost is what it
// is served from: the v1 commands and topics with private listens and
// previews hidden. The grant is read from the settings at every call.
// A manifest's runtime picks how it starts: "native" is a process
// (addons.Start), "wasm" a module on the shared addons.WasmHost, made on first
// use and closed at quit, on a goroutine of its own with a memory and CPU
// cap and no file but its data folder or network. Both are an
// addons.Running to the supervisor, and the time to say hello runs from
// Running.Ready, so a first compile is not a module's delay.
// Nothing here waits on an add-on but Invoke, which waits at most its
// deadline: the UI calls it off its thread. Each native add-on runs in the OS
// sandbox (internal/addons/sandbox) with its folder, a private data folder
// and, with the `network` permission, the network; where the sandbox can't be
// set up the add-on is refused (AddonNoSandbox); only Sona's own add-ons, below,
// then run as plain child processes (AddonInfo.Unsandboxed). A
// WebAssembly one has no ambient authority.
// Sona's own Last.fm, ListenBrainz and Discord integrations are add-ons too
// (#302): internal/addons registers them in code with embedded manifests, scan
// lists them before the user's folders (a folder claiming their IDs is left
// out), they are always on (whether one runs follows its integration, which
// Settings → Connections switches; the crash rule never switches one off and a
// stuck saved `enabled: false` is healed at start) and hold their manifest's
// permissions with nothing to approve, and their program is this executable
// run as `sona --addon <id>` (internal/addons/own). AddonInfo.Reason says why
// an add-on that should be up isn't.
//
// Platform (platform.go) is what the OS offers beyond the windows, one
// small seam per concern, built by cmd/sona's platform_<os>.go: media controls
// (MPRIS), notifications, the sleep inhibitor, the on-battery monitor, the
// autostart entry, the file chooser, plus whether there is a tray and a
// command transport (`sona <command>`, single instance), and how title bars
// work (TitleBar: macOS's inset buttons, a hidden title bar under Sona's top
// bar with MyGo's window buttons, or the desktop's own, and the desktop's
// button layout, which the mini player follows). A nil seam is
// unsupported on this platform (or, for the D-Bus ones, in a Linux
// session without a bus): its feature does nothing or fails with an error
// wrapping errors.ErrUnsupported (CodeUnsupported). Features never reach
// D-Bus, files or OS APIs for these directly. Deps.Engine is the platform's
// playback engine: the CDM host engine on Linux and in cgo builds for macOS
// and Windows (cmd/sona's engine_cdm.go), playback.Unsupported elsewhere
// (every play fails with playback.ErrUnsupported; the
// coordinator pauses on it rather than skipping the queue); features ask
// it for optional abilities by interface (audioEngine, engineDiagnoser,
// qualitySetter).
//
// Two more seams let tests keep a Core off the machine: Deps.Keyring is the
// secret store behind the scrobblers' and Musixmatch's credentials (nil:
// the system keyring; Env.openSecret opens a secret over it), and
// Deps.Transport carries the HTTP of Go's own services (lyrics, scrobbling,
// the update check; nil: http.DefaultTransport; Env.gated adds the
// first-paint gate, which the update check, started only from OnNetwork or
// on request, does without). A service that reaches outside the process goes
// through them (internal/ui/uitest gives both fakes), never through
// http.DefaultClient or store.OpenSecretWith.
//
// PlatformService.Capabilities (platform_dto.go) is the capability list
// the UI reads once at start: the engine's kind and what it supports
// (volume, equaliser, Sound Check, crossfade, output device, private
// listening), which Platform seams exist, and the main window's title
// bar (WindowControls, from Platform.TitleBar: internal/windowchrome). It is fixed for the process;
// whether a supported service is reachable right now stays in
// "integrations:status". A new seam is a Platform field, its use in the
// feature, and a Capabilities field the UI gates its control on
// (docs/ui-architecture.md).
//
// CDM (cdm.go) is the Widevine CDM the CDM engine loads, which Sona
// downloads and updates by itself (Deps.CDM, internal/playback/cdm): the
// download or update check starts from OnNetwork, after the first paint.
// Status returns its CDMStatus (state, version,
// path, error code, progress, checkedAt), Retry checks again now, and
// "cdm:status" carries every change. Without a CDM engine Status is empty
// and Retry fails with CodeUnsupported.
//
// Private (private.go) is private listening (internal/privatemode) for the
// UI: State, Set and "private:changed". Deps.Private is the one Mode
// every play reporter asks with the start of the listen (Mode.Since): the
// play-activity reporter and History; a toggle applies from the next event
// and a listen private at any point stays private. What leaves Sona's own
// window (the scrobbler, the Discord presence and add-ons) asks one
// function instead, Mode.Hidden(start, preview): a preview, or a listen
// private at any point since it started, is hidden from all three alike.
// A development build's toggle never writes the setting. A song playing as
// its 30-second preview (SONA_PREVIEW=1, PlaybackState preview) never
// reaches a reporter: the coordinator reports no activity and no OnPlayed
// for it. The Replay reel's previews (replay_sound.go) need no rule at all:
// they play on an engine the coordinator never sees.
//
// First-run setup (onboarding.go): StartRoute picks the main window's
// first route before it is created, from the settings and SQLite only
// (config.Onboarding.Completed, the cached account): the setup
// (OnboardingRoute) on a first start, else Settings → General's page. The
// UI saves the completed flag through SystemService.UpdateSettings.
//
// Pre-release albums (release.go): Album.Prerelease and Album.ReleaseAt
// (local midnight on the release date) mark an album not out yet; its
// songs not out yet are not playable and PlaybackService refuses them with
// code "not_released". A pre-added library album has no release date of
// its own: libAlbum takes its catalogue album's date and isPrerelease as
// the library walk stored them (library.Album.CatalogReleaseDate,
// Prerelease). A song follows itself, not its album: a dated one by its
// date, playParams or not, one with playParams and no date is out, and
// only one with neither goes by its album: that rule is the library's
// (library/release.go, in SQL, as of the clock the library is given), so
// Songs, its count, an artist's songs, favourites and the library search
// leave such songs out and only their album lists them (Song.Playable false,
// no artist while Apple's stand-in is "unknown"). A song that is out can
// still be Song.Playable false: a library-only one with no playParams and a
// date of its own, which Apple refuses ("no longer available", mappers.go
// withheld). Reminders (reminders.go, table release_reminders) post one
// entry to the notification centre when such an album comes out, or after
// the first paint of the next start when Sona wasn't running then, and a
// desktop notification too when config.ArtistTracker.Desktop asks for one
// (its words come from the UI). Pre-add is LibraryService.Add: Apple's web
// player pre-adds with the same call.
//
// The artist tracker (artisttracker.go, tables tracked_artists,
// artist_releases and artist_tracker_state) is opt-in
// (config.ArtistTracker, off by default): after the first paint and about
// once a day it asks Apple which of the library's artists and the artists
// favourited in Sona are rated 1, reads their latest releases in batches
// (applemusic.AMPResources) and lists what is new as NewReleases
// ("artisttracker:changed"). An artist's first check records what is out as
// seen and announces nothing. What a check finds is posted to the
// notification centre, and shown as a desktop notification by the notifier
// the reminders use (notices.go) when the setting asks; a release still to
// come carries the album's Remind me. Nothing is asked while it is off or
// signed out; its state is user data, cleared on sign-out.
//
// The notification centre (notifications.go, table notifications) keeps
// what happened without the person asking: services post with
// Env.postNotice (a kind, a key and names, never a sentence; the UI words
// it), a notice with a key already there replaces it and is unread again,
// entries go after 30 days or past the newest 100, and the ones about the
// account go at sign-out. NotificationsService lists, marks read, dismisses
// and clears them ("notifications:changed").
//
// Profile (profile.go): ProfileService keeps the name on the person's
// Apple Music profile for the For You greeting (#732). The name is two columns
// of the account row (profile_name, profile_checked_at), so a cold start reads
// it from SQLite with no request and sign-out clears it with the row.
// GreetingName returns the part the greeting uses (givenName: the first
// word for a Latin, Cyrillic, Greek, Armenian or Georgian name, the whole
// name for any other script) and "" for no profile or one not set up
// (isOnboarded false); the handle is never stored. Apple is asked by
// OwnSocialProfile once the network opens and when someone signs in, only
// when the stored answer is missing or a day old, and the result goes out as
// "profile:changed". The name is never logged, only that it was fetched.
//
// Lyrics (lyrics.go): LyricsService.Lyrics(songID) asks the lyrics
// sources switched on in config.Settings.Lyrics (internal/lyrics: Apple
// Music, Musixmatch, LRCLIB, NetEase) in parallel, matching them by the
// catalog song's title, artist, album, length and ISRC (read through the
// catalog cache), and returns the one with the finest timing (word, line,
// plain; the order breaks ties) with a translation into
// Settings.Lyrics.TranslationLanguage (the account's language when "").
// Lyrics.Provider names the source. Every source's answer is cached in
// SQLite (lyrics_cache, emptied with the catalogue cache by
// StorageService.Clear); Musixmatch's anonymous user token is a keyring
// secret ("musixmatch"). Songs no source has lyrics for fail with code
// not_found. The command line's `lyrics` (commands.go) asks it for the
// playing song's catalogue ID, as the lyrics view does, so the same sources
// and cache apply; it answers no_lyrics for a song with none, live radio, a
// music video or a library song without a catalogue ID.
//
// Concerts (concerts.go): ConcertsService.Concerts lists Apple's concerts near
// the chosen city, filtered by days, genre and (signed in) the user's own
// artists, ForArtist an artist's upcoming concerts, Places searches
// internal/places's own list of cities for the picker and SetLocation
// saves the choice (config.Concerts, announced as settings:changed; ""
// returns to the storefront's main city). Apple wants an area as a
// geohash and is told that and nothing else of the place; lists are cached
// with discover_cache's rules, keyed by area, filters and day. Ticket links
// are https only. Home's concerts shelf is a Section of kind "concerts"
// with no items, filled by the UI from Concerts.
//
// Replay (replay.go): ReplayService.Index lists the periods Apple keeps a
// Replay for (All Time, then each year, newest first), Months a year's 12
// months (an empty one carries Apple's note), Summary one period's totals
// and charts (id "" is the newest year) and More the entries of a chart
// beyond the first page (All Time's artists: 300, 30 a request). Chart
// entries are ordinary Items, ranked from 1 in Apple's order; each carries
// its movement against the year before (a year) or the month before (a
// month), when that period is in the index and has a Replay, matched by
// catalog ID (a genre by name). It is the user's own listening, so signed
// out it fails with auth.ErrNotSignedIn, and a period Apple has no Replay
// for wraps applemusic.ErrNotFound. Pages are cached in discover_cache as
// personal entries: 6 hours for All Time and the newest year, a week for
// past years. Reel (replay_reel.go) is a year's highlight reel: the year's
// page plus one more cached request for Apple's highlight extras (daily
// average, moods, streaks, milestones, the top artist's history), with the
// run of months one artist led worked out here; a year whose Replay is
// only a note is not found. An ItemReplay Item (an editorial card or a
// replay link, see parseAppleLink) is the page; its ID is a period ID, ""
// for the default, and its URL keeps Apple's link, whose highlights=true
// makes kit.ItemLink open the reel.
//
// The reel's sound (replay_sound.go, ReelSoundService) plays a song's
// 30-second preview under each page: Start when the reel opens (it pauses
// the user's music, once, unless muted), Play(song, next) as each page shows
// (the next page's preview is prepared ahead, and measured so it starts
// where it lifts, reelLift; one not ready ReelSoundLate after its page
// asked leaves the page silent), Stop when it closes (each
// successful Start is matched by one Stop; the user's music stays paused
// unless the reel closed before ever sounding, while the pause was waiting), SetMuted (config.Replay.ReelMuted, kept for
// the next reel) and State/"reelsound:state". It plays on an engine of its
// own (Deps.ReelEngine: a preview-mode native.Engine with its own clear
// host, made on first use, closed at Stop, for an update (Env.OnHoldHost)
// and at quit), never the coordinator's, so nothing reports a reel preview,
// in private mode or not. While the reel is open the user's own playback
// wins: once it plays, the reel falls silent and sounds again only on a
// later page asked while it is paused, pausing nothing. Where
// Deps.ReelEngine is nil, State says unavailable and the calls fail with
// CodeUnsupported.
//
// DTO rules: durations and timestamps in integer milliseconds (timestamps
// as Unix ms, 0 when unknown), except that the Replay DTOs carry Minutes,
// Apple's own unit for a listening total; artwork and motion artwork only as
// Go-served URLs (never Apple templates, Apple media URLs or tokens); IDs
// as strings with an explicit Source where an item can be either; empty
// lists as [] not null.
//
// main builds Deps and calls New; the UI reaches each service through
// Service[T]. Core also exposes Activate (launch links → "app:open"),
// StartMediaControls and Close.
package services
