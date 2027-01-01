# Sona Architecture

How Sona is built and why: scope, process model, playback and DRM, authentication, module layout, data, performance, platforms and testing. Related references: `AGENTS.md` and `CONTRIBUTING.md` (working rules), `internal/services/doc.go` and `docs/ui-architecture.md` (module contracts), `docs/auth.md`, `docs/apple-music-reference.md` (Apple's endpoints), `docs/design.md` (visual direction), `docs/security-review.md` (threat model).

## 1. Product scope

Sona is a desktop Apple Music client written in Go, with its interface drawn natively by MyGo. It starts instantly from a local cache and ships for Linux, macOS and Windows ("Platforms").

### Goals

- **Fast**: a cold start renders cached library data before any network call; no UI jank on large libraries.
- **Functional**: reliable sign-in, catalogue and library browsing, full-track playback, media keys and desktop integration.
- **Native on each desktop**: on Linux, MyGo on GTK 4, Wayland-native, PipeWire audio, D-Bus MPRIS, XDG paths and Secret Service credentials. macOS and Windows use the same code behind platform seams ("Platforms").
- **Go owns the account**: Go does all Apple Music networking, credentials, sync, caching and platform integration. The UI renders state; it never holds tokens or talks to Apple directly.

The Apple Music web app is a reference for functionality only (`docs/apple-music-reference.md`). Sona matches Apple in capability, and every page is designed fresh under `docs/design.md`.

### Non-goals

- **Decrypting protected media by any means other than the Widevine CDM's own APIs.** Those are `Decrypt` for audio and, for music video pictures, the CDM's own video decoder (`DecryptAndDecodeFrame`, "Parent and child"). Sona hosts Google's CDM, downloaded from Google ("CDM download"). It never extracts keys, never uses reimplemented CDMs, and never lets decrypted audio or the video bitstream leave the CDM host process. Decoded pictures leave it for display only, in memory, and so do three loudness numbers per 20 ms (bass, mids, highs) for the now-playing bars, which are not audio ("Band levels").
- **Shipping secrets or the CDM.** No Apple private keys, user tokens or Widevine CDM binary go in the repository, the binary or the packages; Sona never redistributes or patches the CDM.
- **Features Apple does not allow a client**:
  - HD and 4K music videos (Apple licenses a software CDM for SD only: `docs/apple-music-reference.md`, "Music video").
  - Uploaded videos and music movies.
  - Social graph changes (follow and unfollow need a request signature the web token cannot produce).
  - Taste onboarding, report a concern, and account and billing pages (web-only).

## 2. Stack

| Part | Choice |
| --- | --- |
| Language and UI | Go 1.27.5 and MyGo v1.0.0-beta.20 (`github.com/egoist/mygo/ui`: retained and signal-based; GTK 4 and Vulkan on Linux) |
| Database | SQLite through `github.com/mattn/go-sqlite3` (FTS5 via the `sqlite_fts5` build tag), a libSQL-compatible schema, goose migrations and sqlc queries |
| Platform libraries | `github.com/zalando/go-keyring` (Secret Service, Credential Manager; the macOS Keychain is Security.framework through purego, `internal/auth/store`), `github.com/godbus/dbus/v5`, `golang.org/x/sync` |
| Artwork decoding | The standard library's `image/jpeg` and `image/png` only, with resizing in `internal/artwork`, so no TIFF, BMP or WebP decoder is linked |
| cgo | GStreamer 1.x (`gstreamer-1.0`, `gstreamer-app-1.0`; on Linux also `gstreamer-video`, for the motion artwork decoder) and `dlopen` for the CDM through a C++ shim |
| Development environment | devenv (Nix), `site/src/content/docs/contributing/setup.md` |

One Go process draws the whole interface on the GPU, over GTK 4 on Linux, AppKit on macOS and Win32 on Windows. MyGo loads GTK 4 (4.14 or later), Pango, the Vulkan loader and the GL libraries by soname (purego) and needs no cgo.

The UI (`internal/ui`) is a component kit themed with the `docs/design.md` tokens, a query store that fetches on goroutines and publishes with `Window.Update`, and the services' events on one bus (layout: `docs/ui-architecture.md`).

**Why Go and MyGo.** A simple concurrent backend (sync workers, HTTP/2 client, D-Bus, cgo for the CDM and GStreamer) with fast builds, and the same process draws the interface on the GPU with no web engine: no IPC, no generated bindings, the services called directly. DRM playback is solved independently of the UI toolkit ("Playback and DRM").

## 3. Process model

```mermaid
flowchart LR
  subgraph UI["internal/ui (MyGo, main thread)"]
    R[views + query store + event bus]
  end
  subgraph Go["Go core (same process)"]
    S[services]
    A[auth: web player developer token,<br/>native + loopback MUT, keyring]
    C[applemusic: HTTP/2 client,<br/>Origin policy, pagination]
    D[(SQLite media cache<br/>+ app state)]
    W[library sync worker]
    P[playback coordinator<br/>queue + state machine]
    N[native engine<br/>webPlayback, licence, segments]
    M[MPRIS over D-Bus]
    I[artwork cache +<br/>pre-blurred backdrops]
    L[loopback HTTP server<br/>auth only, per attempt]
  end
  subgraph E["CDM host child (stdin/stdout)"]
    K[Widevine CDM: fMP4 decrypt,<br/>video decoder<br/>GStreamer → PipeWire]
  end
  R <-- direct calls + events --> S
  S --> A & C & W & P & I
  W --> C --> Apple[(Apple Music API)]
  W --> D
  S --> D
  P --> N
  N --> C
  N <-- certificate, licence, encrypted segments / events, video pictures --> K
  N -- latest picture --> V[video surface]
  R -- reads --> V
  P --> M
  A --- L
```

Sona runs as three parts:

| Part | Role |
| --- | --- |
| UI (`internal/ui`) | Main process, main thread. Calls the services directly and subscribes to their events. Holds no credentials and makes no requests to `*.apple.com`. Artwork, motion and a music video's picture come from `artwork.Cache`, `motion.Cache` and the video surface, in memory. |
| Go core | Start-up, per-OS configuration, `log/slog` with token redaction; the developer-token and Music User Token lifecycle and the only Apple Music HTTP client; the SQLite cache, sync worker and playback coordinator; MPRIS, single instance and `music://`/`itms://` handling; the desktop shell and integrations; the artwork cache. |
| CDM host child | The same executable re-executed with `SONA_CDMHOST=1` (`cdmhost.ChildMain()` runs first in `main`). Loads the downloaded Widevine CDM, decrypts, decodes and plays, and makes no network requests. Decrypted audio never leaves it; what does leave is a music video's pictures and the band loudness ("Parent and child"). While the Replay reel sounds, a second CDM host plays only its songs ("The Replay reel's sound"). |

### Features of the Go core

| Feature | Package | Key rule |
| --- | --- | --- |
| Start-up gate | `services/system.go` | The shared HTTP client holds every request until the UI calls `SystemService.FirstPaint` (with a fallback timer); the CDM download, playback host and every service below start after it, so a cold start reads SQLite and settings only. |
| Apple client | `internal/applemusic` | The only code that talks to `*.apple.com` (besides the hosts named for lyrics, artwork, updates and translations). `Origin: https://music.apple.com`; content GETs carry `l=` (the Language setting, else the system's) when the storefront offers it, and caches key on it; pagination, backoff on 429 and 5xx, `singleflight`. |
| Integrations | `services/integrations.go` | After first paint: one track-change notification (replaced per track), a sleep inhibitor held only while playing, opt-in Discord presence, Last.fm and ListenBrainz scrobbling (`internal/scrobble`); the per-OS mechanisms are in "Platforms". |
| Discord presence | `internal/discord`, `internal/addons/own/discord.go` | Over the local IPC socket (a named pipe on Windows), only when the current user owns it, with Apple's public artwork URL, never `/art/` or tokens. On Linux and macOS it is the bundled `discord` add-on, given Discord's IPC sockets as the one sandbox exception; on Windows it stays in Sona's process (`Platform.DiscordInProcess`), whose AppContainer can't be given Discord's pipe alone. |
| Private mode | `internal/privatemode` | On for `SONA_PRIVATE=1`, in development builds, or from the saved setting: plays reported to Apple carry `private-enabled`; nothing is scrobbled, shown on Discord, sent to add-ons or written to local history. Everything that leaves the window goes through `Mode.Hidden(start, preview)`: a listen that is a preview, or was private at any point since it started, is hidden from all of them. The Replay reel's previews play on an engine the coordinator never sees ("Parent and child"). |
| Concerts | `internal/places`, `ConcertsService` | Shazam's events through amp-api (the user's own artists need the MUT). Apple asks for a 4-character geohash; Sona has no location service and doesn't use MapKit, so the user picks a city from Sona's own list (about 600, searched locally) or keeps the storefront's main city. `concerts.city` stays out of settings exports; only its geohash goes to Apple, in the concerts requests alone. Cached in `discover_cache` (3 h; the personal list is wiped on sign-out; served stale when Apple is unreachable). Ticket links are Apple's, https only. |
| Notification centre | `NotificationsService`, table `notifications` | What happened without the person asking, for the top bar's bell (`docs/design.md`, "Notification centre"): a due release reminder, new releases from favourite artists, an add-on switched off after crashing. A service calls `Env.postNotice` with a kind, key, names (`Subject`, `Artist`, `Variant`, `Count`), artwork template and `OpenTarget`, never a sentence; a notice whose key exists replaces that entry and is unread again. Kept 30 days, at most 100; `account = 1` entries go at sign-out. What is under way or wrong now (a sync, an update, the CDM download) is read from those services' state (`module.Activity`), not stored. |
| Themes | `internal/ui/theme`, `services/themes.go` | Embedded built-ins plus `<config dir>/themes/*.json` (at most 100 files of 256 KiB), polled every 2 s after first paint (`themes:changed`). The UI validates a file (`theme.Validate`: contrast floors, the spot colour only for what plays) and keeps the last good theme on a refused edit. `themeId` is exported; the files stay on the computer. Format: `site/src/content/docs/reference/theme-format.md`; design: `docs/design.md`, "Themes". |
| Station profile | `internal/tunein` | Runs while a TuneIn-served station plays ("Local broadcasters"): `opml.radiotime.com/Describe.ashx?id=s…&render=json` for description, genre, location, website and, when the stream names none, the song. The one host beyond Apple's, the stations' streams and the services here; the ID comes from Apple's play URL; no search, cookie or credential; the UI and CDM child never talk to it (`docs/security-review.md`, "TuneIn metadata"). |
| Apple's translations | `internal/i18n/applestrings`, `TranslationsService` | UI text in other languages comes first from Apple Music's own web strings, never committed or bundled. After first paint, for the locales the UI asks for, Go fetches music.apple.com's `/us/home`, the index script it names and the locale's bundle (plain `GET`s, browser User-Agent, no credentials, redirects only within music.apple.com), converts the strings mapped in `apple-keys.json` and caches them in `<cache>/strings`; at most one check a day; offline the cache serves. |
| Go's own text | `internal/i18n/l10n` | What Go shows outside the UI (tray menu, mini player title, notification buttons, file chooser titles, the CLI's help, manual page, output and errors) is a typed `l10n.Message` in Go's gettext catalogue, shown through a `*l10n.Printer` for the Language setting, else the system's (the CLI reads `settings.json`). `cmd/i18ntool extract` writes `locales/en.po` and a test fails when it is stale; translations are embedded `locales/<tag>.po`. Services send UI codes, never text; English stays in MPRIS errors, JSON output, logs and the bundle. |
| Settings export | `config.Export`, `ParseExport` | Go asks for the file through the platform's chooser. It leaves out what belongs to one computer or session (volume, diagnostics, scrobbling accounts, window, autostart, last route, output device, the sidebar's open folders) and never holds secrets. Import rejects anything that isn't an export, a newer version or a wrongly typed value, and applies the rest through `Store.Update`, so values are normalised and observers run. |
| Storage | `StorageService` | Prunes the catalogue cache every 6 h; when idle, `PRAGMA optimize` and a VACUUM when enough of the file is free, once a day. The artwork cache lives under the platform cache directory with a size limit in Settings. |

### Desktop shell

`internal/ui/app` and `services/desktop.go`.

- **Main window**: opens at its remembered size and state, on the start page or the last page (Settings → General → Open on; the route is read from settings). Closing it keeps Sona playing with its tray icon; without a tray it quits.
- **Tray**: a StatusNotifierItem that MyGo serves over D-Bus on Linux, a menu bar item on macOS: current song, transport, private listening, Show Sona, mini player, Quit. The **mini player** is a second fixed-size, always-on-top window shown in the main window's place.
- **Start hidden**: `--hidden` starts with no window when there is a tray. Autostart is opt-in: an XDG entry on Linux, MyGo's login item on macOS and Windows (`cmd/sona/login_desktop.go`, "Platforms").
- **Bringing the window forward**: MPRIS `Raise`, the tray and a second launch; Apple Music links (`music://`, `itms://`, music.apple.com) open their page.
- **Title bar**: inset system buttons on macOS; on stacking Linux desktops and Windows a hidden title bar with MyGo's buttons in the desktop's layout (`internal/windowchrome`; `site/src/content/docs/contributing/platforms.md`, "Title bar and window controls").
- **Session end**: on macOS and Windows the OS ends the process as soon as the quit listeners return, and `Run` never does, so an `OnWillQuit` listener (`cmd/sona/sessionend.go`) saves the queue and position, ends the play and delivers its play activity within 3 s. Linux has no such signal: SIGTERM quits as usual.

### Add-ons

Add-ons extend Sona from outside its code (protocol and manifest: `site/src/content/docs/reference/addons.md`). `AddonsService` lists the add-ons directory, keeps the user's grant of each add-on's permissions and, after first paint, supervises the enabled ones: start, restart with a growing wait, switch off after five stops in a row, stop at quit. Every call into one is off the UI thread; a hung add-on costs the caller its deadline and nothing else. Both runtimes sit behind `addons.Running`, and `cli.Session` serves both over the add-on's standard input and output.

| | Native (default) | WebAssembly (`runtime: "wasm"`) |
| --- | --- | --- |
| Where | A process of its own, in a process group or job object that ends with Sona's | Inside the Go core, on [wazero](https://wazero.io) (pure Go, no cgo), over in-memory pipes; one `WasmHost`, a runtime per run |
| Confinement | An OS sandbox it can't start without: its own folder, a private data folder and, with the `network` permission, the network. Linux: user, mount and PID namespaces, Landlock, seccomp (Sona's own executable is the add-on's init, as for the CDM host, "Sandbox"); macOS: Seatbelt; Windows: AppContainer (`internal/addons/sandbox`) | No ambient authority: no file but its data folder (`confinedFS`, which refuses links), no network, no process; 64 MiB of memory, a quarter of a core (with a burst). Compiled code is cached by module hash in `<cache>/addons-wasm`, dropped if unsafe to load. It runs on a goroutine of its own, never the UI thread |
| No sandbox | Refused with the reason (`AddonNoSandbox`); only Sona's own bundled add-ons then run, as plain child processes (`AddonInfo.Unsandboxed`) | n/a: it shares Sona's address space, so a flaw in the runtime is a flaw in Sona |
| Security notes | `docs/security-review.md`, "Native add-ons" | `docs/security-review.md`, "WebAssembly add-ons" |

`sona addons dev` runs a module on every OS: it reads the file once and runs those bytes. A native add-on needs `/proc/self/fd` (Linux) to run the file that was checked.

### Artwork

`internal/artwork` is the only code that fetches or resizes artwork.

- A template (Apple's `{w}x{h}` URL) is addressed by the hash of its text. Only two hosts are fetched: Apple's artwork CDN (`*.mzstatic.com`) and, for a playlist photo chosen in Apple's apps, its blob storage (`store-<n>.blobstore.apple.com`, a fixed image). Redirects elsewhere are refused.
- A blob-storage photo is a presigned URL that expires a day after its response and is re-signed in every response: its key is the hash of host and path, so a new signature finds the cached copy and the newest URL is fetched. The signature never reaches an error or the log; sign-out removes it (`db.UserArtwork`).
- Sources are fetched at 64, 256, 512, 1200 or 2048 px (`artwork.Sizes`), the smallest that covers the box; a size between two is scaled down from the larger. The CDN holds those sizes for most artwork; any other size is drawn by an origin on first request (250 ms to 2 s against 10 to 25 ms), so 128 and 1024 are not in the list ([Measure artwork fetch times](https://sona.coredev.uk/contributing/performance/#measure-artwork-fetch-times)). A key at a size derives from the nearest cached source; `backdrop.jpg` from the 64 px source.
- Downloads send `Accept: image/jpeg,image/png;q=0.9,*/*;q=0.8`: Apple's generated covers (`gen/`) are drawn on a CDN miss by an origin that answers 406 to an `Accept` without `*/*`.

`library.FillCovers` resolves each library playlist's cover in one pass (one statement per 500 playlists), in this order:

| Source | Rule |
| --- | --- |
| Chosen cover | Local and per computer (`playlist_covers`), because the web API cannot set a cover. `none` gives ""; `preset` stores a design (`artwork.Patterns`, `PDCXS11` to `PDCXS19`) that `artwork.WithPattern` puts into the playlist's current generated URL at read time; `cover:<32 hex>` is a user's file, centre-cropped, at most 1024 px, a JPEG in `<data>/covers/` (user data, never evicted with the cache). |
| Apple's cover | As sent. A generated URL (`…/gen/1200x1200AM.PDCXS1n.jpg?c1…c4&t=<name>&signature…`) becomes a `{w}x{h}` template in `applemusic.Artwork.Template`; the design is outside the signature. |
| Mosaic | For a playlist Apple rendered no cover for: the first four distinct artwork templates in track order (`artwork.Mosaic`). One to three give the first; four give `mosaic:<t1> <t2> <t3> <t4>`, composed by the cache as a 2×2 grid of centred squares, JPEG, cached as `src-<n>x<n>.jpg`. |

- A mosaic is a template with its own key, so sizes, backdrop and dominant colours follow with no special case; a changed four is a new key. A tile that can't be fetched fails the whole cover (502, never cached) and is retried.
- Playlists outside the library's lists (For You's Recently Played, a recent search) get the same cover when the page is built (`Env.playlistCover`: the choice, which pins use too, else `library.AutoCover`).
- Sign-out removes every mosaic and generated cover (`Cache.RemoveMosaics`, `Cache.RemovePatterns`: they carry playlist names) and the cover files; a playlist's removal deletes its files.

### Artist tracker

`ArtistTrackerService` (`internal/services/artisttracker.go`): opt-in tracker of new releases from favourited artists (`artistTracker.enabled`; `artistTracker.desktop` adds desktop notifications). Nothing is asked of Apple while it is off, signed out or before first paint: the loop starts from `Env.OnNetwork` and waits 30 s. A check reads the catalogue and never reports a play, so private listening changes nothing.

- **Schedule**: about every 24 h (the last complete check is in `artist_tracker_state`) and once when turned on; a failed check retries after 15 minutes, doubling to 6 hours. Sign-out and shutdown stop it.
- **Favourite artists**: Apple has no call that lists them (`GET /v1/me/ratings/artists` answers only for IDs it is given). Candidates are the synced library's artists with a catalogue ID plus those favourited in Sona (`favorites`, kind `artists`); `applemusic.Client.Ratings` keeps those rated 1.
- **Releases**: one amp-api call per 25 artists (`/v1/catalog/{sf}/artists?ids=…&views=latest-release,full-albums,singles`), 2 s apart (`docs/apple-music-reference.md`, "Artist tracker").
- **Seeding**: an artist not yet in `tracked_artists` is seeded: what is out is recorded as seen and never shown; a release still to come is listed, already read, so its Remind me is there. Turning the setting on empties `tracked_artists`; a release first found that came out over 90 days ago is recorded silently; an unfavourited artist leaves, with its records.
- **State** (`artist_releases`, `tracked_artists`, `artist_tracker_state`; user data, wiped on sign-out and by `db.WipeUserData`): releases seen, with found, read and dismissed times; a dismissed or seeded release stays, so it isn't found again. Records older than 180 days go.
- **Surfaces**: `artisttracker:changed` carries `NewReleases` to For You's "New from Artists You Love" shelf and its "See all" page (`docs/ui-architecture.md`); a release still to come carries the album's Remind me (`RemindersService`); a check's finds are a notification-centre entry (`NoticeNewReleases`) and, with `artistTracker.desktop`, a desktop notification whose click emits `app:open`.

### Updates

`internal/update` and `internal/services/updates.go`. Unless turned off (`updates.check`), one anonymous `GET` runs after first paint (fixed User-Agent, no cookies, no identifiers). Development builds never check. macOS (Apple silicon) and Windows (x64) install in place; on Linux the check compares the latest release's signed `release.json` with `VERSION` and says a version is out, and `.deb`, `.rpm`, Arch, Flatpak and Nix update through their package managers, the AppImage through AppImageUpdate.

#### Feed and install

- The request is `releases/latest/download/update-<target>.json` (`darwin-arm64`, `windows-amd64`): MyGo's manifest (version, notes, date, archive URL and size, an Ed25519 signature of the archive's SHA-256), written by `cmd/releasesign` in the publish job. MyGo's signature covers only the digest, so the manifest also carries `sha256` and `statement_signature`, an Ed25519 signature by the same key of `sona-update-v1 NUL target NUL version NUL channel NUL hex(sha256)` (`update.Statement`; the channel is `stable`, or `prerelease` for a pre-release version). MyGo ignores both fields.
- `update.Feed.Manifest` verifies the statement before anything is offered; a version, platform or digest not signed together, a manifest without a statement, a pre-release on the stable feed, or (test-version feed) a manifest naming another release than the newest tag is refused (`update.ErrSignature`, `update_signature`).
- "Install and restart": `update.Source` checks the statement again, refuses a version not newer than the running one (`update.ErrNotNewer`; a build without a release version never updates), downloads the gzip-tar archive and checks its size, digest and signature against the key embedded at build (`internal/update/update.pub`). Only then does MyGo's `mygo.Updater` swap the app in and relaunch (key and feed given by `-X` at link time). A replayed older genuine manifest is never newer, so it isn't offered, though it can hide a newer release until the real manifest is back.
- A build without a key, or an install Sona can't write to, reports updates off (`UpdateStatus.Disabled`: `unsigned`, `not_writable`) and only links the release. A Windows zip in a folder whose parent the user can't write finds updates but offers "View" (`UpdatesNotWritable`; MyGo unpacks beside the install folder, so `UpdaterModule.Enabled` probes the folder that holds it). On a drive root (`D:\`, a `subst` drive) `appcontainer.Grant` never changes the whole drive's access list (`ErrDriveRoot`), so the CDM host starts unconfined and loads no CDM; Diagnostics names it (`SandboxGapDriveRoot`).
- Settings → General → Test versions reads the newest tag including prereleases, then that tag's manifest.

#### Without GitHub's API

GitHub allows 60 anonymous API calls an hour per IP address, shared with the whole network, so Sona makes none unless it must:

- **Newest tag with Test versions**: `https://github.com/{repo}/releases.atom` (`update.newestTag`): the ten newest releases; Sona takes the highest version among that repository's release tags and reads its manifest from `releases/download/{tag}/…`. The feed is unsigned and only names where to read; the signed manifest (or `release.json`) must name that tag's version. Capped at 4 MiB (`get` refuses a longer answer) and parsed with `encoding/xml`, which expands no entities.
- **`release.json`**: a release asset, the same on every platform (`update.ReleaseInfo`): `version`, `published` (RFC 3339), `notes` and an Ed25519 `signature`, by the manifests' key, of `sona-release-v1 NUL version NUL channel NUL published NUL hex(sha256(notes))` (`update.ReleaseStatement`). `cmd/releasesign -release-info` writes it from the body the manifests' notes come from and `-verify` checks it against the embedded key before upload. `update.Checker` reads the latest release's, the newest tag's or `releases/download/v{version}/release.json`, verifies it (`update.ParseReleaseInfo`; failure is `update.ErrSignature`, with no API fallback) and refuses a latest release naming a prerelease or a release naming another version than its tag.
- A release without `release.json` answers 404, and only then does the checker ask the API (`/repos/{repo}/releases/latest` or `/tags/{tag}`); a build with no update key always does.
- **GitHub's limit**: `update.get` reads a `403` or `429` with `x-ratelimit-remaining: 0` or `Retry-After` as the limit (`*update.RateLimitError`, with the reset: the later of `x-ratelimit-reset` and now plus `Retry-After`, an hour when neither). `UpdatesService` then holds every GitHub call (Check now, the start-up check, What's New, release notes) until the reset, clamped to a minute to an hour, and runs the held-back start-up check and What's New fetch afterwards. The status carries `Error` `rate_limited` and `RetryAt` (Unix ms); the bundle says `rateLimitedUntil`; the UI words it with `i18n.RateLimitText`.

#### Release notes and What's New

- Notes come from the same place as the version: the manifest's `notes` (the release's `CHANGELOG.md` section; `cmd/rcnotes` for a prerelease) and, on Linux, `release.json`'s `notes`: the release body cut at `update.InstallNotesMarker` (`<!-- sona-install-notes -->`, which `release.yml` puts before the install instructions; a release without `release.json` has its API `body` cut the same way). `update.WithoutVersionHeading` drops a leading heading that names the version. `UpdateStatus.Notes` carries them; the UI never fetches them.
- After an update the first start opens a What's New dialog (`kit.ReleaseNotes`). `UpdatesService.initWhatsNew` decides from settings alone: `settings.updates.whatsNewSeen` is the newest version whose notes were shown or had none, and the start is an update when the running version is newer (or nothing is recorded on a computer whose first-run setup is done). A fresh install (it records the running version), a downgrade and a development build show nothing; with `updates.whatsNew` off the version is recorded and nothing is fetched.
- After first paint Go reads that version's release by tag (`update.Checker.Version`) and sends `updates:whatsnew`; a release with none is recorded as seen at once, a failed fetch is retried at the next start. The window calls `MarkWhatsNewSeen` when it shows the dialog, never before; `UpdateSettings` keeps the recorded version. `CurrentNotes` serves Settings → General → Updates → Release notes → Show.

#### Update archive

The gzip tar holds `Sona.app/` alone (macOS) or the install folder's files at the top level (Windows: `sona.exe`, `lib\`, …), entries named from that top level.

- MyGo's extractor refuses the whole archive at the first entry whose cleaned name is `.`: `tar -czf OUT .` writes `./` first and fails with `invalid path in update archive: "./"`, so `build/windows/update-archive.sh` lists entries by name.
- `update.CheckArchive` applies MyGo's rules (pinned by a test against the extractor) and Sona's layout. `package.sh` checks its archive (`releasesign -check`) and `cmd/releasesign` refuses to sign one that fails, so a bad archive stops the release before a manifest names it (the signature covers the bytes; a client can't mend one).
- MyGo removes entries of the replaced version only where the old install has a `.mygo-files` list; an install without one keeps stale top-level files after its first update (harmless). `lib\` and `libexec\` are replaced whole.

#### Rollback guard

Before swapping, Sona stages a copy of the running version and writes `update-pending` in the state folder.

Release builds that update themselves carry the build tag `mygo_updates` (`build/darwin/bundle.sh`, `build/windows/package.sh`): without it MyGo's updater is off (`Updater.Enabled` is false) and Settings says the install can't be written. The tag also has MyGo judge an update's first start and put its own copy of the replaced version back at the second. Sona's guard decides that, so `leaveRollbackToGuard` confirms the start to MyGo as soon as the app is ready, which drops MyGo's copy; a version that dies before then is put back by MyGo at its second start, with no record in `update-rollback.json`.

| | macOS | Windows |
| --- | --- | --- |
| Staged copy | `Sona.app.previous.staging` beside the bundle | `previous.staging\` in the install folder |
| How made | Hard-linked where the volume allows | Copied (a link to the running executable can't be deleted when a failed install drops the copy) |
| Kept version | `Sona.app.previous` | `previous\` |

- After MyGo's swap the copy becomes the previous version (`Guard.Commit`). A failed install drops the staged copy and leaves the kept version untouched (`Guard.Abandon`), leaves Sona as it was and sets `installError` (`update_failed`, `update_signature`): the notification centre offers "Try again" and "View release", and the bundle holds the code and text and logs `update install failed`. Installs start only from a click. A start that finds a copy left by a dead process settles it by which version runs.
- The new version clears the marker at its first paint. A start that finds it counted 3 times (`update.MaxStarts`) restores the previous version, starts it, and reports the restore in the bundle.
- **The Windows installer** (`build/windows/installer.nsi`) is part of the guard: a setup over an install with `previous\` deletes it, `update-previous`, `update-pending` and any `previous.staging\` or `previous.old\` (restoring the kept version would put older files over newer). The installer and uninstaller refuse to run while Sona runs (they take its single-instance lock, `sona.lock` in the state folder, `LockFileEx` without waiting): interactively they offer Retry; a silent run (`/S`) exits with code 2 and changes nothing.
- **Relaunch**: an update and a restore end with MyGo's `App.Relaunch`, repeating the instance's arguments except `--hidden` and the Apple Music link that opened it (the relaunch follows a click, so a hidden one would look like a quit); `--shown` stands in when nothing is left (`cmd/sona/selfupdate.go`, `relaunchArgs`).

#### Playback while the files are swapped (Windows)

MyGo renames the install's entries while Sona runs, and the CDM host maps GStreamer plugins from `lib\gstreamer-1.0` until its idle timeout. A rename survives loaded DLLs and a running executable but fails ("Access is denied") for a file opened without `FILE_SHARE_DELETE` (an indexer, an antivirus scan) or a process whose current folder is inside it. A host that outlived the swap would load the other version's plugins, so once the archive is verified (`update.Source.Ready`), and before a manual restore renames anything, `UpdatesService` has the coordinator hold the host (`Coordinator.HoldHost`, `playback.HostHolder`, `native.Engine.HoldHost`):

- The item is paused where it is; the host and probe children are ended and waited for (`cdmhost.WaitIdle`, 10 s at most). No host starts until the release; a play meanwhile fails with `native.ErrHostHeld`. The Replay reel's host is let go of first (`Env.OnHoldHost`).
- A failed install or restore releases the hold; a good one keeps it, because Sona restarts. A host that can't be ended is logged and the swap goes on. macOS replaces the bundle after the quit and holds nothing (`Guard.SwapsInPlace`).
- **The sandbox after an update**: the AppContainer reads the install because Sona grants its SID read and execute on the program's folder before every child starts (`appcontainer.Grant`; the installer grants nothing). Files MyGo renames in keep the access list they were made with, so the start also checks the program itself and, where it lacks the entry, has the tree inherit the folder's list again (`cdmhost.grantNeeded`; `resetInherited` uses `TREE_SEC_INFO_RESET_KEEP_EXPLICIT`, so `--remove-sandbox` still removes it by revoking the folder's). Tests: `acl_test.go`, `TestGrantAccessCoversFilesAnUpdateRenamedIn`.

#### Restoring by choice

Settings → Diagnostics → Updates → Previous version shows the version the last update kept and "Restore…" (`UpdatesService.Previous`, `RestorePrevious`).

- **Where**: only where Sona updates itself, a previous version is kept, and no install or restore runs; elsewhere the row is absent. The number is `CFBundleShortVersionString` in the kept bundle's `Info.plist` (macOS) or `update-previous` in the state folder (Windows); a snapshot with none is offered without a number.
- **Restore**: asks first, lets go of the playback host (Windows), runs the guard's `restore`, records it in `update-rollback.json` with `manual: true` (so the bundle tells "you restored" from "the update was rolled back"), drops `update-pending` and has `Relaunch` quit through the normal quit. On Windows entries are renamed one by one and a failure renames back what was swapped, so the running version stays whole; the row says why (`restore_failed`).
- **After the restart**: the version left isn't offered again in the notification centre (`UpdateStatus.Declined`); Settings still says it is available, and "Check now" ends the hold. The version left isn't kept.

### Lyrics

`internal/lyrics` and `LyricsService`, after first paint and only when lyrics are shown. Go asks every source switched on in Settings → Playback → Lyrics in parallel (10 s timeout each) and keeps the result with the finest timing (word, then line, then plain text; the order breaks ties). Each request sends the song's title, artist, album, length and ISRC, nothing about the account, and a `Sona/<version>` User-Agent; no Sona server is in between.

| Source | Host and calls | Pacing |
| --- | --- | --- |
| Apple Music | `amp-api.music.apple.com`: `syllable-lyrics`, then `lyrics`, through `applemusic.Client` | Client's |
| Musixmatch | `apic-appmobile.musixmatch.com`: an anonymous user token from `token.get` (keyring or the 0600 `credentials-musixmatch` file, never logged), then `macro.subtitles.get`, `crowd.track.translations.get` | 1 request/s |
| LRCLIB | `lrclib.net`: `/api/get`, then `/api/search` | 250 ms apart |
| NetEase (off by default) | `music.163.com`: `/api/search/get`, `/api/song/lyric` | 500 ms apart |

- A source backs off after a rate limit (what it asked, or 1 minute doubling to an hour) or from its second failure in a row (15 s doubling).
- Every answer, lyrics or "none", is cached in `lyrics_cache` (30 days, "none" 3 days), so reordering sources costs no request; a failed source falls back to its expired entry. Catalogue data: kept on sign-out, emptied by Settings → Storage.

### Diagnostics and crashes

`internal/diag`: fatal crashes go to a crash file in the state directory and are logged at the next start. Service goroutines start through `Env.Go`, which recovers and logs panics. The bug-report bundle (OS, desktop, account state, settings, crash files, recent log lines) is pasted into public issues, so it is anonymised by what a value is, not by the messages that carry it today (`internal/diag/anonymise.go`):

- **Secrets and people**: tokens (`logging.Redact`, any key `logging.SensitiveKey` names), e-mail addresses and the home directory (`~`, other users' homes too) are removed from every string. The Settings section is `config.ForDiagnostics`: it also leaves out where the person is or what hardware they have (the Concerts city, the sidebar's open folders, the output device, add-ons' text settings) and lists what it withheld under `_withheld`.
- **Log attributes**: each JSON log line is parsed. A value under a key `classify` names becomes a pseudonym `id~3fa2ab`: the first bytes of an HMAC under a random key made for that bundle and thrown away with it. The keys are content IDs (`id`, `ids`, `song`, `album`, `artist`, `playlist`, `station`, `shelf`, `key`, `item`, `folder`, `catalog*`, `library*`, anything ending in `id`), what the person typed or sees (`title`, `name`, `term`, `query`, `events`, `body`), who they are (`user`, `account`, `email`, `dsid`) and hardware (`device`, `sink`). Route keys keep the page type and mask IDs (`/playlist/{id}`); URL and path keys follow the rules below. Numbers, booleans and nulls are never changed.
- **Every string** (`msg`, `err`, a crash dump) also loses Apple IDs (`i.`, `l.`, `p.`, `pl.`, `pl.u-`, `mv.`, `ra.`, `sp.`, `r.`, and bare numbers of six or more digits after a word like `id`, `song` or `/albums/`), which become pseudonyms; the query, fragment and user info of any URL, with IDs and slugs in Apple's URLs shown as `{id}`; song and lyrics file paths and everything below `~/Music`, `~/Documents` and the other personal folders.
- **Kept**: library counts and the storefront, add-on IDs, versions, sizes, durations, counts, flags and error codes.

**Adding a log attribute**: choose the key by what its value is. If it can be a title, name, search term, route, URL, Apple ID, device name or any content ID, use a key `classify` already pseudonymises (`id`, `title`, `query`, `route`, `url`, `path`, …) or add the key to `classify`. If it is a count, size, duration, flag, code or version, any other key works, and `keptLogKeys` in `internal/diag/audit_test.go` records the decision. `TestEveryLogAttributeIsAudited` parses every log call under `internal/` and `cmd/` and fails for a literal key in neither place.

## 4. Playback and DRM

### 4.1 Why Sona hosts the CDM

Stock browser engines have no usable Widevine CDM Sona could embed, and open reimplementations of the CDM need an extracted device key, which is circumvention and a non-goal ("Product scope"). Sona's UI has no web engine, so the CDM lives only in the host child. Sona plays Apple Music the way MusicKit does in Chrome, with Go in Chrome's place:

```mermaid
flowchart LR
  UI[MyGo UI<br/>internal/ui] <-- calls + events --> Go[Go core<br/>auth, API, coordinator, MPRIS]
  Go <-- framed protocol on stdin/stdout --> H[CDM host child<br/>same binary, SONA_CDMHOST=1]
  H -- dlopen --> W[libwidevinecdm<br/>downloaded from Google]
  H --> G[GStreamer decode lanes → mixer → PipeWire / Core Audio]
  H -- decoded video pictures, when due --> Go
  Go -- HTTPS: webPlayback, cert, licence, playlist, segments --> Apple[(Apple)]
```

The approach depends on the CDM host ABI staying stable and on Apple's licence server accepting Sona's host. If it regresses, 30-second previews (unencrypted) still play.

**Decisions**: Sona hosts Google's own CDM in a sandboxed child and nothing else (no key extraction, no reimplemented or patched CDM, no bundling). The CDM's video decoder is allowed in the child for music videos, with decoded pictures leaving it for display in memory only ("Music videos"). Band loudness derived from the audio (three numbers per 20 ms) may leave it for the now-playing bars ("Band levels").

### 4.2 Parent and child

#### Parent

`internal/playback/native` implements `playback.Engine` and makes all the HTTP requests:

- `POST …/MZPlay.woa/wa/webPlayback {salableAdamId}` returns the asset `28:ctrp256` or `32:ctrp64` per Settings → Audio quality (applies from the next item; the other bitrate is the fallback).
- The Widevine service certificate (`…/wa/widevineCert`, cached per process) and the licence (`…/wa/acquireWebPlaybackLicense`, with Apple's `stkn` slot token for renewals).
- The HLS media playlist, the `EXT-X-MAP` init and byte-range segments, with bounded read-ahead and retry on 5xx and 429.

It sends the certificate, licences and raw encrypted segment bytes to the child.

#### Spatial Audio

Settings → Playback → Sound → Spatial Audio (`config.Audio.SpatialAudio`, off by default, plus `audio.spatialOutput`). With it on, `native.prepare` still asks webPlayback (it gives a library song's catalogue ID and is the fallback) and also the catalogue for the song's audio traits and `extendedAssetUrls.enhancedHls` (`applemusic.Client.SongAssets`; cached 15 minutes). A song with the `spatial` or `atmos` trait then plays as follows (`internal/playback/native/spatial.go`):

| Topic | Rule |
| --- | --- |
| Setting | Off, Automatic (default once on), Headphones, Speakers and, on macOS, Dolby Atmos. Stored as the bool `audio.spatialAudio` plus `audio.spatialOutput` (`automatic`, `headphones`, `speakers`, `atmos`; absent or unknown is `automatic`), so an older Sona reading a newer file still finds a bool. |
| Mix | `playback.SpatialMode.Mix(output)` is the one table: Headphones is the binaural render, Speakers Apple's stereo fold-down ("downmix"), Atmos the E-AC-3 stream; **Automatic is binaural on headphones and the fold-down on speakers and on an output the system doesn't classify** (binaural is thin and phasey on speakers). |
| Output kind | `gst.OutputKind(device)` reads device metadata only (macOS transport type and data source, Windows `PKEY_AudioEndpoint_FormFactor`, Linux PipeWire's `device.form-factor` and `device.icon-name`), mapped in plain Go (`playback.OutputKindFrom*`; what each system can say: `site/src/content/docs/contributing/platforms.md`, "Output detection (Spatial Audio)"). In Automatic the engine re-reads it when a song is prepared (if the reading is over 2 s old), when the device or setting changes, and every 3 s while a song is loaded (`pollOutput`); a changed mix re-prepares the armed next item and reloads the playing song at its position. |
| Rendition | Binaural `audio-stereo-256-binaural` (`audio-HE-stereo-64-binaural` at 64 kbit/s); downmix `audio-stereo-256-downmix` (`audio-HE-stereo-64-downmix`). A master without it plays the stereo stream (`no_mix`). Every segment needs a Widevine key and shares one init segment. |
| Licences | One CDM session per distinct key, licensed together while the item is prepared, each with its own slot token and renewals (`media.keySessions`): Apple's first key (`s1/e1`) lasts 24 h and the song's (`c24`) 15 minutes, so only the second renews, at 13 minutes. The init segment is loaded once; every segment goes with `FeedStream` and its playlist key's KID (the init's default KID is zero), so a seek works across the key change. |
| Loudness match | Binaural and downmix measure 6.5 to 10 dB quieter than stereo, so with Sound Check off `prepareSpatial` reads the stereo rendition's `tlou` from the same master and sends the mixer a **match** = stereo `tlou` − rendition `tlou` (`soundcheck.Match`, within ±12 dB; `Media.Match`, `gst.Track.Match`); the limiter catches the peaks. Atmos gets none. With Sound Check on, the rendition's own `tlou` sets the gain. |
| Fallback | Anything missing before the first sample (no trait, master or rendition, FairPlay-only keys, playlist or init error, refused licence) closes the sessions made and plays the stereo stream, with a log line (`spatial audio unavailable; playing the stereo stream why=…`). A cancelled play and a rejected account (401/403) are not fallbacks. |
| Switching | `Engine.SetSpatial` re-prepares the playing song in the other mix in the background (`switchMix`) and reloads it at its position; the new media is licensed first, so a failed preparation leaves the audio as it was. Only when the song would change (never a station, video, upload or preview). |
| Status | `playback.Status.Spatial` says the item heard plays its binaural rendition. `Status.SpatialMiss` says why a song with a spatial trait plays stereo while the setting is on: `no_mix`, `apple_only` (no Widevine key, or a refused licence: `*applemusic.LicenseError`) or `unavailable` (`sona status --json` carries it). The item ID is the one asked for, so play activity, history and scrobbles report the song as for stereo. |

The host resamples every lane to 44.1 kHz, so a 48 kHz rendition joins 44.1 kHz songs gaplessly or crossfaded.

**Dolby Atmos (system spatializer), macOS only.** `audio-atmos-2768` (`audio-atmos-2448` at 64 kbit/s) is E-AC-3 (5.1 bed with Joint Object Coding) under the same keys (`fmp4.ParseInit` reads its `dec3` box). The child decrypts it like every fragment and does **not** decode it: `cdmhost/child_surround.go` hands the still-compressed access units to `gst.Surround`, which gives them to an `AVSampleBufferAudioRenderer` (`gst/surround_darwin.m`); macOS decodes and spatializes them (head tracking on AirPods, speaker virtualisation, the LFE kept). A plain Core Audio output isn't spatialized, so this path doesn't use the mixer.

- **Gives up**: gapless join and crossfade (a queued next track gets `ErrEnded` and plays when this one ends), the equaliser, and any gain above unity (the renderer's volume stops at 1, so the slider stops mattering above 80%, `playback.UnitySlider`). With Sound Check on the child still applies the song's gain, cut only.
- **Band loudness** comes from a second, silent GStreamer decode of the same access units (`gst/surround_meter_darwin.c`, `avdec_eac3` from gst-libav in the bundle's required `libav`); without it the bars find their own motion.
- Without such a renderer (`gst.AtmosSupported`, `Capabilities.SpatialAtmos`: Windows and Linux) the setting is Automatic and Settings says so. The child refuses the path under `-sink fakesink`. `go run ./cmd/playspike -spatial-ab SONG_ID -spatial-mode atmos` plays a song through it.

**Decision:** the maintainer approved handing the decrypted, still-compressed Atmos stream to macOS's `AVSampleBufferAudioRenderer` inside the CDM host child, in place of decoded PCM to GStreamer. It is the only way to the system spatializer, which renders only audio played through AVFoundation. The hard lines stay: the audio stays in the child's process and leaves it only through the system's audio output; nothing goes to disk, the pipe or the network.

#### Child

`internal/playback/cdmhost` loads the CDM through a C++ shim (`internal/playback/widevine`, the Chromium CDM API header vendored from chromium/cdm, BSD-3).

- It parses fMP4 (`internal/playback/fmp4`: `tenc`, `senc`/`saiz`/`saio`, subsamples), decrypts each sample with the CDM's `Decrypt` (CENC AES-CTR) and pushes clear AAC into GStreamer (`internal/playback/gst`): two decode lanes (`appsrc ! avdec_aac ! audioconvert ! audioresample ! appsink`) feed a mixer, which writes one continuous 44.1 kHz float stream to `appsrc ! tail (equaliser, volume, limiter) ! pipewiresink` (`osxaudiosink` on macOS, `wasapi2sink` on Windows).
- **Gain stages**, in signal order, the same for every lane (the upload and broadcaster lane has no mixer, so its Sound Check gain is multiplied into its volume): decode (float ±1.0) → mixer (Sound Check gain −24…+12 dB, a raise capped at −1 dBTP; the equal-power crossfade) → tail: equaliser pregain (−max band gain + preamp), equaliser, `vol`, **limiter**, sink. The band-level meter sits before all of them.
- `vol` is `playback.VolumeGain` of the slider position: dB-linear, **0 dB at 80%** (default; samples untouched), **+6 dB at 100%**, −18 dB at 50% (60 dB per unit below 80%, 30 above), silent at 0 and fading linearly below 5%. The sleep timer's fade, the reel's fades and MPRIS `Volume` all move the slider through the same curve.
- The limiter (`gst/limiter.c`, an element of Sona's own; the processing is Go's, `internal/playback/limiter`) is last, so it sees the signal as the sink will: look-ahead true-peak, −1 dBTP ceiling, 5 ms look-ahead (reported as latency, drained at stream end), detection on the 4× oversampled waveform of all channels, one gain for all channels, 40 ms release, and exactly 1.0 (bit-transparent) under the ceiling. At 100% a master peaking at 0 dBFS is reduced by about 7 dB at its peaks.

#### Gapless and crossfade

Each track's lane segment trims the AAC encoder's priming (2112 samples) and its padding. Apple's init segments carry no `elst` or iTunSMPB, the playlist duration counts the priming but not the end padding, webPlayback's `assets[].metadata.gapless` is only a flag, and no Apple API carries fade, intro or outro timing. A track queued with `Host.Next` therefore joins the current one sample-exact, or with a crossfade (Settings → Playback, 1–12 s, never between consecutive tracks of the same album).

- **Curve** (`gst.fadeGains`, `mixer.go`): with x the position in the fade (0 to 1), the outgoing track plays at (1−x)² and the incoming at √(1−out²), so the sum of powers is constant for uncorrelated material (no dip or bump; unit tests hold it to 0.001 dB). Each leg is multiplied by its track's Sound Check gain.
- **Placement** (`scan.go`): the song's own audio, not its nominal length, says where the music is. While a crossfade is queued the mixer reads ahead in the child, in 20 ms windows of mean power: the outgoing track's end (within the fade plus the longest trim, 10 s, and a 2 s margin) and the incoming track's first 2 s. The fade ends at the last window above −50 dBFS (cutting at most 10 s of trailing silence) and starts one fade before; the incoming track starts at its first window above −60 dBFS, up to 2 s in, and skipped frames count as read. When the end isn't known in time the fade falls back to the nominal timing, or starts at once and lasts what is left (debug log `gst: crossfade shortened`). Gapless joins read nothing ahead. The read-ahead is at most 24 s of decoded audio (8.4 MB), counted in `Pipeline.Queued` so the underrun watch doesn't take a drained lane for a stall.
- **Queuing early enough**: the lane queue (`MaxQueue`) holds 30 s of access units and the coordinator preloads 45 s before the end. The engine (`native/next.go`) prepares the armed next item as soon as Preload has fetched it or the current item is fed, and hands `Host.Next` over only when the current item is fed, with at least 6 s to spare for the longest case (a 12 s fade that also skips 10 s of silence).

#### Output resilience

The output is rebuilt in place (no reload, position kept) when the device changes or the sink fails.

| Platform | Rule |
| --- | --- |
| PipeWire | pipewiresink's "all buffers have been removed" error (PipeWire relinking) is not fatal: the output reconnects in place. |
| macOS | osxaudiosink stays on the device it opened, so the child watches Core Audio (`gst/devices_darwin.c`) and rebuilds when the device it should play to changes: the followed default, or the chosen device (a Core Audio UID) going away, which plays to the default until it is back. |
| Windows | wasapi2sink stays on the endpoint it opened, so the child names it: the default console render endpoint's ID when following the default; a chosen endpoint only while active (`IMMDevice::GetState`), else the default, also at launch. An `IMMNotificationClient` (`gst/route_windows.c`; works inside the AppContainer) triggers a rebuild when the default changes or an endpoint is added, removed or changes state and the device to play to differs. |

- **Watchdog**: rebuilds the output if it stands still for 3 s with audio queued or runs ahead of real time (measured between two known positions of the same output, since a rebuilt output carries on from the end of the audio the old one had queued); at most 3 rebuilds in 30 s.
- **Preroll**: an output that has never played is held in READY rather than PAUSED, because pipewiresink 1.6 deadlocks its PipeWire loop when it prerolls without rendering; for the same reason `FilePipeline` holds decoded audio back until the first Play, a Pause or Close waits for the first render, and a stream that ends with nothing rendered gets 10 ms of silence first.

#### Library uploads (`i.` IDs)

webPlayback returns a plain unencrypted file (MP3, AAC or ALAC). The parent downloads it into memory and streams the bytes to the child (`LoadFile`/`FeedFile`/`EndOfFile`); the child still makes no requests. It plays through `gst.FilePipeline`: a random-access byte source over the bytes received (`filehead.c`) `! decodebin !` the shared tail. A read past the received bytes waits, so an MP4 whose `moov` is at the end plays once it has arrived.

#### Local broadcasters (`ra.` stations with `hasDrm: false`)

Capital, KISS and TuneIn's stations. The engine looks the station up for its play parameters and asks `/v1/play/assets` without DRM: one clear URL on the broadcaster's servers, no key server, no licence.

- **The stream**: the parent plays it (`internal/playback/broadcast`: HLS of MPEG-TS or packed AAC, a PLS or M3U playlist, or a Shoutcast/Icecast stream, with reconnects and stall detection) and feeds elementary audio (ADTS AAC or MP3 frames) to the child as a live file: `LoadFile` with size `gst.Live`, no length, no seeking, bytes dropped once decoded, at most 8 MiB held. Pause lets the stream go; Resume joins it live.
- **Where it may connect**: the stream, every playlist it names and every redirect go through one client (`broadcast.NewClient`) whose dialer refuses loopback, private, link-local, carrier-grade NAT, unspecified, multicast and reserved addresses, checked on the address dialled. At most 5 redirects, none from https to http; a playlist's first 16 entries are tried; no environment proxy (`docs/security-review.md`, "Local broadcaster streams").
- **What is on air**: what the stream names (ICY `StreamTitle`, ID3 tags, `EXTINF` titles) is stamped with the stream time it applies from and becomes `Status.OnAir` once playback reaches it (player bar, MPRIS title); an ICY "Artist - Title" is split at its first " - ". Once both are known the engine searches the catalogue (`SearchSongs`; a search reports nothing as a play) and uses the artwork of the first hit whose title (ignoring case, punctuation and a bracketed suffix) and artist match, as `OnAir.Art`, remembered per song and never retried for a miss.
- **TuneIn**: the play URL is TuneIn's PLS and its `ti_ad_params` name the station (`aw_0_1st.stationId=s…`, `tunein.StationID`). The parent reads `Describe.ashx` once for the profile (`Status.Info`) and, while the stream names nothing on air, every 30 s for the song TuneIn lists (the stream's own song wins and ends the polling). An unknown station isn't asked again; failures back off 30 s doubling to 10 min; no other station is looked up there. It runs only while such a station plays, through the engine's own HTTP client; private mode doesn't suppress it (a metadata read, like the stream request).
- **Not a listen**: the queue item is the station and the song on air is metadata only. Nothing reaches Apple's play activity, history or scrobblers (`internal/scrobble/track.go` never scrobbles live radio); Discord and notifications keep naming the station.

#### Music videos (`mv.<id>` queue items)

A video is a track whose audio is the video's audio rendition, fetched, licensed, decrypted with `Decrypt` and played like a song, plus its video rendition.

- **Parent**: fetches the master playlist (its URL names the account and is never logged), picks the best SD H.264 variant a software CDM may play (`hls.SelectVideo`; HD needs HDCP and this CDM's decoder has no HEVC, `docs/apple-music-reference.md`, "Music video"), licenses the video key in its own session (Apple's video keys are `SW_SECURE_DECODE`, which `Decrypt` refuses) and sends the encrypted fragments with `LoadVideo`/`FeedVideo`.
- **Child**: rewrites each sample to Annex B (`internal/playback/avc`, encrypted bytes left in place), decrypts and decodes it with the CDM's own video decoder (`DecryptAndDecodeFrame`, I420 out) a few pictures ahead, and sends each picture to the parent when the audio heard reaches it (20 ms early), so the picture follows the audio clock through pauses, seeks and output changes.
- **Display**: the parent drops pictures that are not valid I420 of at most 1920×1920 and keeps only the latest on a `video.Surface`, in memory; the UI draws it at its next frame (`docs/ui-architecture.md`, "Music videos (`features/video`)").
- **Rules**: never joined gaplessly to neighbours, never reported to Apple as plays, never written to local history, never start AutoPlay.

**Decision:** the maintainer allowed the CDM's video decoder in the sandboxed child and decoded pictures leaving it for display, in memory only, because a child-owned window can't follow the page on Wayland. The hard lines stay: no key extraction, no reimplemented or patched CDM, no bundling, no network requests from the child, never the bitstream or audio out of the child (besides pictures, only the band loudness below, which is not audio), nothing on disk.

#### Band levels (the now-playing bars)

The equaliser mark that replaces a row's index (`kit.EqualiserBars`) is a three-bar level meter: how loud the **bass** (below 250 Hz), **mids** (250 Hz to 4 kHz) and **highs** (above 4 kHz) of what is heard are. The audio exists only in the child, so the child measures it (`internal/playback/levels`, plain Go, no cgo; every lane, every platform).

- **Where**: CDM lanes in the mixer goroutine (`gst/gst.go` `run`), on the mixed output just before the output (after Sound Check and crossfade, before volume and equaliser, so the bars show the track, not the listener's settings); the upload and broadcaster lane (no PCM in Go) by a pad probe after the tail's first `audioconvert` (`gst/tail.c` `sona_tail_meter` → `sonaMeter`), ahead of that lane's volume, so those bars ignore Sound Check.
- **What**: per 20 ms window, the mono mix split by two fourth-order Linkwitz–Riley crossovers (250 Hz, 4 kHz) and each band's RMS in dBFS, read against its own recent range (a floor that drops at once and rises 15 dB/s, a peak that rises at once and falls as fast, at least 8 dB apart; a fixed dBFS scale left the bars almost still on mastered music) and weighed by its presence (the loudest band's recent peak, falling 6 dB/s, is the ceiling; a band within 12 dB counts fully, one 36 dB below not at all). A present band rests at 0.15; below −70 dBFS it is 0. Smoothed with a 10 ms attack and a 90 ms release; one byte per band.
- **On the pipe**: `frame.Levels`, a `levels.Batch`: track generation, the track position of its first window, the 20 ms step and three bytes per window, two windows at a time (about 25 small frames a second), only when the parent asked (`cdmhost.Options.OnLevels`, `request.Levels` in `opInit`; the reel's host and tests don't). The parent drops batches that are not whole windows, longer than 64 windows or at an odd step; the child drops a batch rather than wait for a slow pipe, and the mixer never waits for either.
- **Why it is not audio**: three smoothed numbers at 50 Hz carry no phase and no detail finer than 20 ms or a few octaves; they can't be turned back into samples, a waveform or speech.
- **Timing**: each window is stamped with the track position on the timeline `Position` uses. The parent keeps a ring per item (`levels.Holder`: up to 3 s of each of 3 items), keyed by the item the engine says each track generation is (`Holder.Name`). The UI picks the window holding the position the playback mirror has extrapolated to at the frame painted, blended with the next; past the newest window it holds the last for 60 ms, then has none. A pause, seek, track change or crossfade never shows another moment's or item's levels.
- **Reading it**: `Holder.At` takes no lock and allocates nothing (an atomic pointer to an immutable snapshot replaced by each `Put`). `ui/app` hands it to the UI as `media.LevelSource` (`app.Options.Levels`), `app.levelsAt` turns it into `kit.MotionOptions.Levels`, and `EqualiserBars` reads it inside its `Draw`; the levels never go through the coordinator, services, event bus or store, and cause no build, layout, text or image work. The immersive washes (`kit.BackdropOpts.Beat`) read the same `MotionPolicy.Levels` in their own `Draw` through slower envelopes, never where motion is not allowed or a CPU draws the window.
- **None**: an engine that cannot measure (`playback.Unsupported`, no `Options.Levels`), the reel's engine, a position or item not measured, a paused, loading or idle state. While loading and for the first 1.5 s of playing the bars wait, low and still; a track that plays on with none has the bars move on their own periods. Levels are never made up. Output-device latency beyond the sink's position (a Bluetooth buffer) isn't known, so the bars may lead a delayed output; the engine corrects child-to-mirror drift past 250 ms.

**Decision:** the maintainer approved sending derived band loudness from the CDM host child to the parent: per window, three band levels only (bass, mids, highs), never samples and never a waveform or envelope fine enough to reconstruct audio. The UI may show them however it likes (the now-playing bars, the immersive washes' breathing); what crosses the pipe is the same three bytes. The hard lines stay: decrypted audio, in any form from which sound can be made, never leaves the child, nothing touches disk and the child makes no network requests.

#### Realtime priority

The thread exchanging buffers with PipeWire's graph needs realtime scheduling. PipeWire's module-rt would ask RTKit over D-Bus, which the sandboxed child lacks, so once an output plays the child reports the threads libpipewire created over the pipe (marking each `SCHED_RESET_ON_FORK`) and the parent (`cdmhost/realtime_linux.go`) skips any outside `/proc/<child>/task`, lowers the child's `RLIMIT_RTTIME` to RTKit's `RTTimeUSecMax` and calls RTKit's `MakeThreadRealtimeWithPID` on the system bus at PipeWire's client priority (83) capped by `MaxRealtimePriority` (in Flatpak, or without RTKit, the Realtime portal). Refused, it asks for a raised nice level (`MakeThreadHighPriorityWithPID`). At most 8 threads per child, each asked once; failure is not fatal. Diagnostics → Audio priority shows the outcome (granted, raised, denied, unavailable and why). macOS asks nothing (Core Audio runs its own realtime I/O thread); Windows measures the outcome ("Windows").

#### Licence renewal and lifecycle

- Apple's licences expire after 15 minutes. The CDM asks for a renewal 13 minutes after install; the engine posts it to `acquireWebPlaybackLicense` with `X-Apple-Renewal: true` and the `stkn` slot token. Messages are answered one at a time per host (`native/renewals.go`): one for an unknown session is dropped, a newer one for a session replaces its waiting one. The parent kills a child whose message is over 64 KiB (`docs/security-review.md`, "CDM host pipe limits").
- The child starts lazily on the first Play or Preload, shuts down after the idle timeout (Settings, default 5 minutes) while idle or paused, and is respawned transparently after a crash, resuming at the last position.

#### The Replay reel's sound

The highlight reel plays a song under each page, from its chorus, as Apple's story does (`services.ReelSoundService`, `replay_sound.go`), on an engine of its own so it never takes over the user's queue.

- **A second engine**: `Deps.ReelEngine` (`cmd/sona` `newReelEngine`) builds a CDM `native.Engine` like the player's (the same downloaded CDM, `webPlayback`, licence and HLS path, the same sandboxed host child), with no video surface and no band levels. It is made when a reel first needs it, its host ends after 30 s idle while the reel stays open (`services.ReelHostIdle`), and the engine closes when the reel closes, when an update swaps the install's files (`Env.OnHoldHost`) and at quit. A muted reel makes none. Its host costs about 110 MiB PSS ("Performance") only while a reel sounds. Before the CDM is installed a page's song fails to prepare and the page is silent, with the error in `ReelSoundState`.
- **From the chorus**: while a song is prepared, the service reads its Apple Music lyrics (`applemusic.Client.Lyrics`, the same TTML the lyrics view parses), whose sections are marked (`itunes:songPart`), and starts the song one fade-in (1 s) before the first line of its `Chorus`, so the fade ends as the chorus is sung (`reelChorus`). Lyrics that mark no chorus start it before the first sung line; a song with no lyrics, or none within 1 s (`reelLyricsWait`), starts at 0:00. A page that asks before its song is prepared waits for both, within `ReelSoundLate`.
- **Never the user's player**: it is never handed to the coordinator, so the queue, player bar, MPRIS, media keys, play activity, history, scrobbles, add-ons, Discord and notifications never hear of it, in or out of private mode. It follows the coordinator's volume and Settings → Audio's output device, nothing else.
- **One song at a time**: opening the reel pauses the user's music if it plays (a muted reel waits for the first unmute) and closing never resumes it. If the user's own playback plays while the reel is open, the reel falls silent and that page stays silent; later pages sound only while the user's music isn't playing, and pause nothing.
- **Pages**: the UI names each page's song and the next pages' (`Play(song, next)`); the engine keeps three prepared items (`Engine.Preload`: playback info, the first segment and the licence), so a page sounds the moment it asks. A song not ready `ReelSoundLate` (2 s) after its page asked leaves that page silent; a song Apple won't play is silent with no error; the same song on the next page doesn't restart, and a paused deck lets the song play on to its end. The host has no fade, so the service ramps the engine's volume from Go: up over 1 s, down over 0.4 s before it stops, a step every 25 ms (`SetVolume`).
- **Mute** (`config.Replay.ReelMuted`, exported) fades the song out and keeps later pages silent. `ReelSoundState` (`reelsound:state`) carries `available` (false where `newReelEngine` is nil, so the UI hides the mute), `muted`, `playing`, `yielded` and an `error` code.

### 4.3 CDM download

`internal/playback/cdm` downloads the CDM after first paint from Google's servers.

- **Trust**: version and SHA-512 come from Mozilla's pinned Firefox GMP manifest; CRX3 signatures by the Widevine component key and Google's publisher key are verified.
- **Install**: into `<data>/widevine/<version>/<platform>/`, behind an atomic `current.json` recording each library's SHA-256.
- **Upkeep**: a daily update check; a new version is load-checked in a sandboxed probe child that loads only the CDM; a library that no longer matches its hash is re-downloaded; 3 failed host starts roll back.
- **Never used**: browser, system and user-supplied copies. The CDM is never bundled, redistributed or patched.
- **Unsupported**: Linux on arm64 has no CDM in the manifest; playback there reports `unsupported_platform`.
- **Diagnostics** (`cdmhost.Probe`) reports the CDM path and version, CDM and host interfaces, GStreamer version, decoder, sink, the child's sandbox and the AAC bitrate playing.

### 4.4 Sandbox

Details and residual risks for every platform: `docs/security-review.md`, "Linux sandbox", "macOS sandbox" and "Windows sandbox".

| | Sandbox |
| --- | --- |
| Linux | Own user, network and mount namespaces, then Landlock and seccomp (below) |
| macOS | `sandbox-exec` with Sona's profile: no network, no writes outside the temporary folders, Sona's folder and the keychain out of reach. Without `sandbox-exec`, Diagnostics says "Not sandboxed" and why. |
| Windows | An AppContainer (profile `sona.cdmhost`, no capabilities, so no network of any kind) inside a job object (kills the child with the parent, one process, no UI access) |

**Linux** (`cdmhost/sandbox_linux.go`, `sandbox_fs_linux.go`):

- **First stage**: replaces `/run`, `/tmp`, `/var/tmp` and `$XDG_RUNTIME_DIR` with empty tmpfs (binding back only the audio socket and the program's own files), makes the home directory read-only, hides Sona's config and state, `~/.ssh`, `~/.gnupg` and the keyrings. The child has a session of its own (no controlling terminal) and an empty `/dev/pts`.
- **Landlock**: no writes outside `/dev/null`, `/dev/shm`, `/dev/snd` and the private `/tmp`, no device ioctls elsewhere (ABI 5), no TCP or UDP, `connect()` only to the audio socket, abstract sockets and signals scoped. The child then re-executes itself, so the second stage has no capabilities.
- **Second stage**: a seccomp filter. Sockets only for `AF_UNIX`; ptrace, `process_vm_*`, `pidfd_getfd`, io_uring, bpf, perf events, keyrings, namespace changes and mounts are refused.
- **Self-checks**: inet and netlink sockets must be refused, and the child refuses to load the CDM without the seccomp filter.
- **Without user namespaces** (Flatpak, namespaces disabled) or **under Ubuntu's AppArmor restriction** (`kernel.apparmor_restrict_unprivileged_userns=1`): Landlock and seccomp only, and Diagnostics shows why. The `.deb` and `.rpm` ship an AppArmor profile (`build/linux/apparmor/sona`) that lets the installed binary create namespaces with capabilities. Where it is missing (an AppImage on Ubuntu) and the kernel's Landlock is below ABI 9, nothing refuses `connect()` to path Unix sockets, the session bus included: Diagnostics reports the gap `sockets` and playback keeps working (`docs/security-review.md`, "Linux sandbox").

**Windows** (`cdmhost/appcontainer_windows.go`): started with `CreateProcess`, no child processes, image-load mitigations, only its three pipes inherited.

- **Access**: reads what the parent grants its SID (the program's, GStreamer's, the CDM's and the shim's folders); writes only its package folder (temp files, GStreamer's plugin registry). Sona's config, data and state and the user's profile are out of reach.
- **Plugins**: its scan loads the package's audio plugins only. The package holds no video plugin, since motion artwork plays through Media Foundation ("Motion artwork").
- **Self-checks**: like Linux and unlike macOS, it doesn't load the CDM unless the sandbox and its checks (token, refused outbound connect, unlistable app data folders) hold; Diagnostics then says "Blocked" and why.
- **Removal**: the profile and grants stay while Sona is installed. The uninstaller runs `sona.exe --remove-sandbox` (`cdmhost.RemoveSandbox`) to delete the profile and take the SID's entries off the folders (the downloaded CDM stays); the portable `.zip`'s user runs the same command.

### 4.5 Stream facts

- **Widevine stream (`28:ctrp256`)**: HLS v7 with `#EXT-X-KEY:METHOD=ISO-23001-7,URI="data:;base64,…"` (the KID; Sona wraps it in a Widevine PSSH), CENC AES-CTR, the init segment by `EXT-X-MAP` byte range, fragmented MP4 AAC.
- **FairPlay streams (`cbcp` flavours)**: `METHOD=SAMPLE-AES` with `skd://` key URIs. Not usable by Sona.
- **Lossless and Hi-Res**: shown as badges. Apple's licence server refuses the ALAC key to the desktop CDM (`go run ./cmd/playspike -probe-lossless <song>` re-checks it), so they do not play.
- **Spatial Audio (`enhancedHls`)**: for most Atmos songs Apple issues Widevine keys of the binaural AAC rendition (`cbcs`, 48 kHz stereo), played through the same host and lanes (`playspike -spatial <song>`, `-spatial-flow <songs>`); the E-AC-3 renditions share the key ("Spatial Audio"). Details: `docs/apple-music-reference.md`, "Badges and explicit content".
- **Music videos**: Widevine HLS (`cbcs`, separate video and audio renditions). A software CDM gets keys for SD video only (≤864×486) at level `SW_SECURE_DECODE`, which only the CDM's own decoder may use; HD needs HDCP and 4K is refused ("Parent and child", `docs/apple-music-reference.md`, "Music video").
- **Local broadcasters' streams**: clear (`docs/apple-music-reference.md`, "Playing items"):

  | Broadcaster | Stream |
  | --- | --- |
  | Global | HLS of MPEG-TS (ADTS AAC), no in-stream metadata |
  | Bauer | HLS of packed HE-AAC with an ID3 tag per segment and the same in `EXTINF` (`title="…",artist="…"`) |
  | TuneIn | A PLS of the station ident, a pre-roll advert and an Icecast MP3 stream with ICY metadata |

  Bauer puts the artist in the title and the song in the artist; Sona swaps them back when the metadata links Planet Radio's listen API.

### 4.6 Engine contract

#### The interface

- `playback.Engine` (`internal/playback/playback.go`): `Play(ctx, id, start)`, `Preload(ctx, id)`, `Pause`, `Resume`, `Seek`, `SetVolume`, `Stop`, `Status()`, `Events()`, `Close`.
- Event kinds: `state`, `item`, `error`, `auth`. There are no 1 Hz time events: `Status.Position` is exact at `UpdatedAt` and callers extrapolate.
- The coordinator (`internal/playback/coordinator`) owns the queue, stations and AutoPlay; the engine plays one item.
- `Preload` may run concurrently with other calls and never interrupts playback. `Status()` never blocks. A 401 or 403 matches `applemusic.ErrUnauthorized` and also emits `auth`.
- Implemented by `internal/playback/native` over `internal/playback/cdmhost` on Linux, macOS and Windows (cgo builds), and by `playback.Unsupported` elsewhere.
- Plays are reported to Apple's play-activity service the way MusicKit JS does (`internal/playback/activity`), so they appear in Apple's Recently Played.

#### When loading ends

`Status.State` is `loading` from a `Play`, a restart on a new host, a seek, a Spatial Audio reload or an underrun until the host reports audio playing. Events of a track other than the current one are dropped (each seek, restart and reload takes a new track number). For the current track, three events end it: `started` (the host measured the output position advance across two ticks), `buffering` off (an underrun is over), and a `position` past where loading began (the host reports a position only while audio is heard). A position that did not move leaves it loading, so a real underrun still shows. A `buffering` on after a pause was asked for is ignored.

#### Commands supersede earlier work

Engine calls are serialised. A command that changes what plays (play, skip, jump, previous, stop, undo) supersedes the playback work before it rather than queueing behind it:

- The context of a `Play` still loading (or a refill being waited for) ends; the engine parks that item paused, also in the host, so its audio cannot start later.
- Commands sent meanwhile pass straight through in order, and the last one's item plays. A skip never waits for the load it skips.
- The engine logs a start that took 5 s or more (`slow start`) with its stage (`prepare`, `load`, `first audio`).

#### Controls that apply

`coordinator.Snapshot.Controls` (`services.PlaybackState.controls`) is the one place that says which controls fit what plays; every surface reads it (player bar, mini player, queue, shortcuts, palette, tray, notification buttons, `sona next`/`prev`, MPRIS). The table is in `docs/design.md`.

| What plays | Controls |
| --- | --- |
| A live radio stream (`Item.Live`: a station with no length) | No previous or next item, no timeline, nothing to shuffle or repeat, no AutoPlay, no queue to add to. Only pause and volume stay. |
| A station of songs (`PlayStation`, not AutoPlay's) | Endless: `next` and `seek` stay. `previous` only restarts the song (a no-op in its first `RestartThreshold`). `shuffle`, `repeat`, `autoPlay` and `queue` are off. |

- The coordinator refuses `Next`, `Previous` and `Seek` on a live item with `ErrLiveStation` (`live_station`). The service refuses `PlayNext`, `Append` and `Insert` on either kind (`ErrLiveStation` or `ErrStation`, code `station`; `Snapshot.Refusal` picks).
- **MPRIS**: on any station `Shuffle` reads false and `LoopStatus` None (a client that writes either gets a D-Bus error). On a live station `CanGoNext`, `CanGoPrevious` and `CanSeek` are false and `Stop` only pauses. On a station of songs `CanGoPrevious` is true as a restart.
- The tray's Previous and Next are greyed on a live station, and the track notification has no Next button there.

#### AutoPlay

AutoPlay is fetched ahead.

- **When**: once the network opens after first paint, while signed in (the station needs the MUT) and reaching Apple (`Coordinator.SetOnline`), the coordinator creates the AutoPlay station 2 s after the user's queue settles and appends its first batch after the user's songs. Offline, AutoPlay starts when the user's queue is about to end.
- **One station per container**: created again only when the user's last song comes from another album or playlist, and never once an AutoPlay song plays. A failed fetch waits `RefillRetry`.
- **Position**: AutoPlay slots always follow the user's and don't move. `Move` refuses them; `MoveNext` and `MoveToEnd` are `Move` to just after the current song and to the end of the user's songs, read under the coordinator's lock.
- **Off**: turning AutoPlay off or repeat on removes the slots (AutoPlay runs only with repeat off).

## 5. Authentication

Summary; the full design is `docs/auth.md`.

- **Developer token**: the web player token. Go extracts it from `music.apple.com`'s JavaScript bundle and refetches it on expiry or 401. Every API request carries `Origin: https://music.apple.com`; without it Apple returns 401.
- **Music User Token, primary**: native in-app sign-in (`internal/auth/appleid`). Sona's own form collects the Apple Account, password and two-factor code; Go speaks the protocol Apple's sign-in widget uses (SRP-6a, hashcash, 2FA) and exchanges the session for a MUT as `authorize.music.apple.com` does. No browser. Passwords and codes are never stored or logged.
- **Fallbacks**: Apple's redirect flow through a single-use loopback server in the system browser (passkeys, security keys, an existing browser session), and manual token paste.
- **Rejected**: MusicKit popups and webview header rewriting, because Sona has no web view to host them.
- **Storage**: tokens live in the system keyring with an explicit, user-visible 0600 file fallback (`internal/auth/store`); never in the database, logs or settings.

## 6. Module layout

| Path | Holds |
| --- | --- |
| `cmd/sona/` | The app: `main.go`, the dev/production build tags, `platform_*.go`, `engine_*.go` |
| `cmd/` (tools) | `devloop`, `uigallery`, `uiprobe`, `memprobe` (dev loop, gallery, performance and memory runs); `releasesign`, `rcnotes` (update signing and archive checks; prerelease changelog); `playspike` (DRM path regression); `authspike`, `cdmfetch`; `issuelabels`; `typecheck`, `pathcase`; `i18ntool` |
| `internal/config`, `logging`, `auth` | Per-OS paths and settings JSON; slog with token redaction; the sign-in state machine (`devtoken/`, `appleid/`, `mut/`, `store/`) |
| `internal/applemusic`, `db`, `library`, `catalog` | The only Apple client; `migrations/`, `queries/`, `dbq/` (go-sqlite3 + goose + sqlc; `dbq` is generated); sync worker and SQLite reads; read-through catalogue cache |
| `internal/lyrics`, `artwork`, `motion`, `places`, `tunein` | Lyrics providers and cache; artwork cache and backdrops; motion cache; the concerts city list; TuneIn station profile |
| `internal/playback` | The Engine contract and the playback packages (below) |
| `internal/mpris`, `nowplaying`, `app`, `cli`, `windowchrome` | MPRIS server; macOS and Windows media keys; single instance, Apple Music URLs, autostart, file chooser; the command line; title bar policy |
| `internal/desktop`, `power`, `discord`, `scrobble`, `privatemode`, `update`, `diag`, `i18n` | Notifications and suspend inhibitor; on-battery monitor; presence and scrobbling; private listening; updates; crash capture and the bundle; `applestrings/`, `po/`, `l10n/` |
| `internal/services`, `internal/ui` | Services, DTOs, events, the start-up gate (contract: `doc.go`); the MyGo UI (`docs/ui-architecture.md`: `app/` shell and `modules.go`, `module/`, `store/`, `theme/`, `kit/`, `i18n/`, `features/<name>/`) |
| `build/`, `e2e/` | Packaging per OS (Linux: `nfpm` packages, AppImage, Flatpak, the release container, `dev.coredev.Sona.desktop`; macOS: `bundle.sh` for `Sona.app` and the `.dmg`; Windows: `package.sh` for the `.zip` and installer); end-to-end smoke, AT-SPI and Orca checks |

| Playback package | Role |
| --- | --- |
| `native/`, `cdmhost/` | Engine (parent); CDM host child |
| `levels/` | Band loudness for the now-playing bars: the child's meter and the parent's holder |
| `widevine/`, `cdm/` | C++ CDM shim; CDM download |
| `video/`, `avc/` | Music video pictures for the UI's surface; H.264 to Annex B |
| `fmp4/`, `hls/`, `id3/` | fMP4 and CENC parsing; HLS playlists; ID3 tags |
| `gst/`, `gstbundle/` | GStreamer lanes, mixer and output; the Windows package's GStreamer paths |
| `broadcast/` | Local broadcasters' streams |
| `coordinator/`, `activity/` | Queue and state machine; Apple play-activity reports |
| `equalizer/`, `soundcheck/`, `limiter/` | EQ bands and presets; Sound Check gain; the true-peak limiter |
| `fakeengine/` | The coordinator's test engine |

**Adding a feature**: a Go service (`internal/services/<feature>.go` + `<feature>_dto.go` + one `registry.go` line) and a UI package (`internal/ui/features/<name>` + one `internal/ui/app/modules.go` line). Services return UI-shaped DTOs: durations in milliseconds, artwork as `/art/…` cache paths (resolved through `artwork.Cache` without HTTP, plus backdrop and dominant colours), IDs as strings, errors as `services.Error` with a code the UI words.

## 7. Data and sync

SQLite, libSQL-compatible, with migrations in `internal/db/migrations` numbered densely and applied strictly in order. Sign-out runs `db.WipeUserData`, which keeps only catalogue rows and the catalogue response cache and removes the artwork only user data references.

### Tables

| Tables | Holds |
| --- | --- |
| `artists`, `albums`, `tracks`, `playlists`, `playlist_tracks` | Apple catalogue and library IDs stored separately, `artwork_template` (the raw `{w}x{h}` URL), `updated_at` |
| `track_artists`, `album_artists` | The artists the catalogue credits a library song or album to (catalogue artist ID, name, `name_key`, `position` in Apple's order), deleted with their row. `credits_checked` on `tracks` and `albums` says the catalogue was asked, so no answer isn't re-asked. The views `track_credit_keys` and `album_credit_keys` group the Artists list: each credit under the library artist that is the credited artist (same catalogue ID **and** same name), else under the catalogue ID; an item with no credits under its library artist. |
| `name_key` (on `artists`, `track_artists`, `album_artists`) | The name folded as `namefold.Fold` does (case, accents, width, apostrophes, spaces), written with the row (a new writer must set it) because SQLite can't fold Unicode. Needed because Apple's library artist for "A & B" carries A's catalogue ID. |
| `library_items`, `playback_history`, `favorites`, `pins` | Library membership, local history, ratings (mirrors `/v1/me/ratings`), pins |
| `library_music_videos` | User data: IDs, title, artist, album, length, release date, genre, flags, Apple's 16:9 artwork URL and size, `position` (Apple's order) and `generation` (the run that last saw it; no `library_items` rows) |
| `sync_state`, `search_fts` | Per domain: offset or cursor, total, last success, last full run, last error; FTS5 over titles, artists and albums |
| `recent_searches`, `release_reminders`, `notifications`, `tracked_artists`, `artist_releases`, `artist_tracker_state` | User data, wiped on sign-out: searched terms and opened results; pre-release albums to announce on release day; the notification centre and the artist tracker ("Process model") |
| `accounts` | Storefront, its default and supported content languages, restricted flag, when the MUT was obtained and last validated, and the profile name (`profile_name`, `profile_checked_at`) that For You's greeting reads at cold start with no request. Never tokens or the profile handle; deleted at sign-out. |
| Catalogue response cache | Key, fetched at, expiry |

### Sync

The code is in `internal/library`.

- **Full sync**: reads `meta.total` with `limit=1`, then fetches offset pages of 100 in parallel.
- **Incremental sync** (`library.Incremental`) runs at start-up and after edits, domains in parallel: songs and albums newest-added first (`sort=-dateAdded`) up to the first stored item; the artist count; the playlist list (tracks and folders only for playlists whose `lastModifiedDate` moved); ratings only for items stored since the last ratings run. A domain whose local count then differs from Apple's runs fully at once.
- **Personal mixes** (`pl.pm-…`): the list is read with `include=catalog` and a mix takes its stamp from its catalogue copy (`applemusic.Playlist.Modified`), because Apple regenerates a mix there and never moves the library copy's stamp (`docs/apple-music-reference.md`, "Personal mixes"). Opening a mix's page checks that stamp (at most every 5 minutes) and refetches its tracks if it moved.
- **Music videos** (`library.DomainMusicVideos`) are always read whole (`/v1/me/library/music-videos`, pages of 100, a checkpoint per page), because Apple can't list them by date; the domain has no say in whether the others run fully (`fullDue` skips it). `LibraryService.MusicVideos` reads the stored copy once the domain has completed a sync (so the page works offline), else Apple. Removing one deletes the copy once Apple has accepted the delete.
- **Full run** (removals, metadata edits, ratings changed elsewhere): on "Sync now" and every 72 hours (`library.FullSyncEvery`).
- **When a sync runs**: after first paint when the last complete sync is over 6 hours old (`services.SyncStaleAfter`); on sign-in; after an add made in Sona (only the domains it touches); on "Sync now"; the shallow checks below; and at a pre-added album's release, the one timer-driven sync.

### Checks for changes made on other devices

Apple has no change feed and no cheap change signal (`docs/apple-music-reference.md`, "Change signals"). The one stamp users edit elsewhere is a playlist's `lastModifiedDate`, which comes with the playlist list, so a check is the playlists part of an incremental sync and nothing more.

| Trigger | Rule |
| --- | --- |
| Periodic | Every 5 minutes (`remoteCheckEvery`) while the main window is shown and focused; hidden or minimised, nothing runs. |
| Focus gained | The window gains focus and keeps it for 2 s. |
| Opening a library playlist | The page shows the stored copy, then `PlaylistsService.CheckRemote` asks for that playlist's attributes (one request); if its stamp moved it refetches the tracks and the page swaps with no spinner. Not within 30 s of the last, nor while edits made here are on their way. |

- **Cost and limits**: the playlist list (one request per 100 playlists) plus the tracks of each playlist whose stamp moved, and the folder tree if anything changed. Any two checks are at least 2 minutes apart (`remoteCheckGap`). Never before first paint or the library's first complete sync, signed out, offline or during a sync (it skips and tries at the next trigger); it runs off the main thread through `Syncer.Sync` with the playlists domains (`startSync`'s quiet mode).
- **Shows and misses**: no progress or result; it compares stored playlists before and after and emits `playlists:changed` for those that changed (the tree only when a name, place or count changed). It misses albums, songs, artists and ratings (they wait for the next sync) and folder renames and moves that leave every stamp alone.

### Pre-added (unreleased) albums

- The albums walk asks the web host (`amp-api`, `platform=web`) for the included catalogue album's `isSingle,releaseDate,isPrerelease` and stores `albums.is_prerelease` and `albums.catalog_release_date`; a song stores `tracks.no_play_params`, because Apple gives a song not out no `playParams`. The incremental run asks again, by ID, for albums still ahead (`UpcomingLibraryAlbums`) and every song without `playParams` (`UnplayableLibrarySongs`), because the newest-first walk stops at the first row it has.
- **Out or not** is one rule in SQL (`internal/library/release.go`): the song's own date, else its `playParams`, else its album's catalogue date, by the library's clock (`Library.SetClock`; `Deps.Now`). The query applies it, not a stored flag: Songs, its count, an artist's songs, favourites and library search leave a song not out out; `Library.Album` lists all songs with `Song.Unreleased` set; `library.SongUnreleased` answers playback. Apple credits placeholders to an artist named "unknown", which `shownArtist` hides. Shapes: `docs/apple-music-reference.md`, "A pre-added (unreleased) album in the library".
- **The release sync** (`internal/services/library_release_sync.go`) brings the names, covers, catalogue IDs and `playParams` Apple publishes at release into the library without a restart. `LibraryService` keeps one timer (`releaseSync`) for the earliest release among albums not out (`Library.PendingReleases`; a date-only release is the machine's local midnight). Two minutes after it (`releaseSyncDelay`) it runs the incremental sync through `syncSoon` (waiting for a running sync, never overlapping); if Apple still shows the album as not out it repeats 15 minutes, 1 hour and 6 hours later (`releaseSyncBackoff`), then waits for the next start-up's staleness rule. The timer is set again after every sync (not a shallow check), when the network opens, when an item leaves the library and on sign-in, and cancelled at sign-out and shutdown; private listening makes no difference.
- Go's timers stand still during sleep and ignore clock changes, so a wait is cut at one minute (`releaseSyncCheck`, as `RemindersService` does) and the wall clock compared with the cached due time: a release that passed asleep syncs at the first wake after it.

### Artists of a song and an album, stored

- Apple's library song and album name their first artist only, so "A & B" is a library artist of its own. The catalogue copy lists each credited artist (`docs/apple-music-reference.md`, "Song"); the library albums walk can't give it (`include=artists` names the library artist).
- After the songs and after the albums domain, `Syncer.syncCredits` (`internal/library/credits.go`) asks the catalogue (`applemusic.Client.Songs` and `.Albums`, `include=artists`, 100 IDs per request, four requests at a time) about library items not yet asked that have a catalogue ID and an artist string that may name several (`applemusic.MayNameSeveral`). Never one request per item.
  - Only items added since are asked afterwards (`credits_checked`); an item whose artist string or catalogue ID changed is asked again. It needs a storefront (`Syncer.Storefront`: the account's, else the locale's); without one nothing is asked. An upload keeps its artist string.
  - An item whose artist string names one artist has its credits deleted and is marked checked in the same transaction, with no request. A failure is logged and the items stay under their library artist until the next sync (a song's failure doesn't stop the albums). The cold start reads SQLite only.
- A compilation credited to "Various Artists", an album Apple answers with no artist or doesn't serve, and an upload have no credit rows: they stay under their library artist. A compilation's songs still list under each artist of their own credits.
- The same answer carries each credited artist's `artwork` and `url` (`docs/apple-music-reference.md`, "Credited artists carry their picture"), so the pass stores each credited artist with artwork as a catalogue artist row (`library_id` NULL, `catalog.StoreArtist`) in the same transaction, with no extra request.
- **Reads**: `Library.ArtistIndex` groups songs and albums by credited artist (a collaboration counts for each), falling back to the library artist for an item with no credits. A credit goes to the library artist of that name (catalogue ID and `name_key` both equal; the oldest if two match), otherwise to a credit-only artist keyed by its catalogue ID: a combined "A & B" row never takes A's credits, even when A has no library row. An artist with no library row is listed from its credits with the catalogue artist row's `artwork_template`, else the newest credited album. `Library.Artist`, `ArtistAlbums` and the search index follow the same grouping through the credit-key views alone, so a page and pin list exactly what the list counts under an artist. A credit-only artist is a catalogue item (`SourceCatalog`): library actions don't apply and its page is the catalogue's `/artist/{id}`. A library artist whose items were all credited elsewhere leaves the list.
- Forgetting a song or album (a delete, or a sync that no longer sees it) deletes its credit rows; an artist with nothing credited leaves the list.

### How stale a delete made elsewhere can be

| Removed | Leaves at |
| --- | --- |
| A playlist | The next sync or shallow check (the incremental run reads the whole list and removes what it no longer lists) |
| An album or song, when the counts show it | The same sync: the incremental run takes new items first, so a removal leaves the local count above Apple's and the domain runs fully |
| Anything the counts don't show (an artist, which is only counted; an album or song offset by an add the newest-first walk stops before) | The next full run (the first sync over 72 hours after the last full one, or "Sync now") |

So Recently added, Albums, Songs and Artists are as old as the last sync: at most 6 hours after launch, unbounded while the app stays open (except a pre-added album's release). Playlists are at most a few minutes old while the window is focused, and current when one opens. A delete made in Sona leaves at once, before Apple answers (`Library.DropPlaylist`; `Library.Remove` hides the item locally and `Library.Restore` puts it back if Apple refuses), and `library:changed` invalidates the UI.

### Albums and songs

- **Albums with no songs**: a library album with no library song isn't stored (pre-added albums excepted). `Library.Forget` and `Library.Hide` also forget albums left with no songs and artists left with no albums or songs, in the same transaction, and a sync that ran both domains drops any album with no song (`pruneEmpty`). Artists stay as Apple lists them.
- **Album type**: library albums carry no `isSingle` or `isCompilation` and their `trackCount` is the number in the library, so the albums walk includes each catalogue album with `isSingle` only (`include=catalog&fields[albums]=isSingle`). `library.IsSingleRelease` stores `albums.is_single`: the catalogue's flag, else Apple's name suffix " - Single" or " - EP" (English only, hence the flag first; the catalogue doesn't flag EPs); an album with neither is standard. It feeds Library → Albums' type filter (`library.AlbumType`) and the artist page's Singles and EPs shelf; compilations aren't offered.
- **Songs**: library songs carry no `dateAdded`, so "date added" order is Apple's `sort=-dateAdded` rank. Apple has no "list my ratings" call, so sync checks ratings per library ID in batches of 100.

## 8. Performance

### Budget

- **Cold start**: the window shows the shell immediately and the first queries hit SQLite only. The network and the CDM host start after first paint. The stored token is read from the keyring in the background (`auth.Manager.Start`, `docs/auth.md`, "Lifecycle and state machine"), so a slow keyring holds sign-in, never the window.
- **Target**: an interactive shell in under 500 ms on a warm cache; the `startup: first paint` log line is the measure (`site/src/content/docs/contributing/performance.md`, "Measure UI performance").
- **Drawing**: MyGo paints on the GPU and is retained: a component runs once and signals update only what changed. No layout, text shaping or image work per frame: bind what changes to signals, keep `ui.Dynamic` small, keep long lists in virtualised `ui.List`s and `Scroll`s. `MYGO_FRAME_STATS` and the inspector show where a slow frame went.
- **Effects**: backdrops are pre-blurred in Go (tiny blurred JPEGs plus a scrim), never blurred live behind scrolling content; "Reduce effects" gives solid surfaces.
- **Network**: one shared `http.Client` (HTTP/2 keep-alive), `singleflight`, bounded parallel paging.
- **Music videos and bars**: the child decodes and paces videos; the UI draws the latest picture (I420 to RGBA in Go) only while the view is open and the window drawn. The now-playing bars are measured in the child (three bytes per 20 ms) and read lock-free inside their own paint, with no event, store update or rebuild per frame.

### Artwork

- Covers are decoded off the main thread at the exact size shown (from the Go cache's variants) and kept as bitmaps; never resampled per frame.
- They load in parallel (16 downloads over HTTP/2, a decode per CPU): those on screen first, the next rows of a list and shelf prefetched, those that left the screen called off, downloads included.
- Decoded covers are bounded by weight as well as count (96 MiB of pixels and kept JPEG, least recently asked for dropped first), because a cover decoded but not yet drawn twice keeps its CPU pixels.

### Playback

The CDM host starts lazily, the next item is preloaded about 45 s before the end, and the host shuts down after the idle timeout (one child start and licence, under a second, on the next play). Progress is computed from state and timestamps, not streamed time events.

| Indicative measure | Value |
| --- | --- |
| Parent memory | 20–25 MiB |
| CDM host while playing | Around 110 MiB PSS (most of it the CDM library) |
| Play to audio, cold | About 0.85 s |
| Seek | About 80 ms |
| Preloaded track change | About 70 ms |

### Motion artwork

Headers and the now-playing cover play while on screen. Cover tiles play only while hovered or focused (one at a time), so a page of tiles at rest decodes nothing. `Capabilities().MotionArtwork` is true on all three platforms; a build with no cgo on Linux, or a system `ui/video` has no engine for, has no decoder and covers show their stills.

| Platform | Player |
| --- | --- |
| Linux | GStreamer decodes in the UI process (`internal/ui/media`, `motion_gst.go`): hardware decoders where its plugins exist, except NVIDIA's NVDEC (its CUDA context maps about 70 MB for a 486 px loop); libav with two threads. MyGo's Linux player has no hooks for either. |
| macOS | MyGo's `ui/video` plays the motion cache's file (`Open(path)`, never a URL) with AVFoundation (`motion_native.go`): VideoToolbox into IOSurface-backed pictures that Metal wraps without a copy. |
| Windows | The same `ui/video` with Media Foundation: an `IMFMediaEngine` in frame-server mode, DXVA on a Direct3D 11 device of its own per player, one GPU copy into the window's device. |

On macOS and Windows the player is muted and looping, with no cgo and no GStreamer.

#### System players

- **Opening**: a system player opens at once and loads in the background; the slot isn't ready, and the video doesn't fade in, until the player is `Ready` (it gets its first picture only while a `ui.Video` shows it, so the cover makes it transparent meanwhile). The still stays if `Err` says it failed (Diagnostics' "Last video" row).
- **Frames**: MyGo's engine players repaint only the elements showing a `ui.Video` as each picture comes due, so a motion cover costs a paint per video frame, never a build. Linux decodes in Sona's own `media.Clip`, whose frames only paint. A motion slot is closed by the cleanup of its element (`ui.OnCleanup`), never for want of a build or paint: a playing clip isn't built and a paused or covered one isn't painted, so neither can vouch for itself.
- **Codec**: `ui/video` can't be asked what the system decodes, so macOS and Windows ask the motion cache for H.264 (`media.Codec` is "avc"; HEVC is never requested there). A system with no video framework (a Windows N edition without the Media Feature Pack) fails at open with `media.ErrNoDecoder`, which ends motion for the session and says so in Diagnostics. The packages hold no video plugin: the Windows zip omits `d3d11`, `videoparsersbad`, `videoconvertscale` and the DLLs only they import; the macOS bundle omits `videoconvertscale`, `videoparsersbad` and `applemedia`.
- **Pauses** when covered, when the window is hidden, and under reduce-effects, reduced motion or battery power (unless `config.MotionArtwork.KeepOnBattery`, which makes `MotionPolicy` count the computer as on mains for motion artwork and ambient motion alike; Go pauses nothing, it only reports the source, read from UPower's devices on Linux: an online AC adapter means mains, peripherals' batteries never count). The still stays, as Apple's guidelines warn about flashing.
- **Flavour and rendition**: Apple's Album Motion Guidelines (help.apple.com/itc/albummotionguide) define a 3:4 flavour (2048×2732, with a safe area under a phone's text) and a 1:1 one (3840×3840, all art). Sona plays only the square flavours (`applemusic.EditorialVideo.Square`: `motionDetailSquare`, `motionSquareVideo1x1`, an artist's `motionArtistSquare1x1`), the smallest rung of Apple's H.264 ladder (360, 486, 768, 960, 1080 px wide) at least as wide as the picture is drawn, under a 4 Mbit/s cap. Cache buckets: 360 (tiles up to 180 DIPs at 2x), 480 (headers), 720 (album covers), 960 (the now-playing cover).
- **Continuity with the still**: the still shows until the first frame is decoded (`OpenMotion` decodes it before the cover sees the player); the video then fades in over it from frame 0 in the same box, size, crop and radius, and loops from the file's own frames.

### Memory

Memory is measured per process (`site/src/content/docs/contributing/performance.md`, "Measure memory"); Settings → Diagnostics → Copy diagnostics has a Memory section for the app and the playback host (two rows in Activity Monitor).

- **Playback host**: mostly the Widevine CDM. A 60 MiB anonymous mapping behind the CDM library's data segment is written through almost in full: about 118 MiB PSS with the CDM against 40 for a preview, which loads none. Sona doesn't patch or trim Google's CDM. The host exits after the idle timeout.
- **App**: Go's heap is a fraction; the rest is the renderer, GTK, GStreamer and the cover and motion caches. On Linux the renderer holds 50 MB of Mesa plus a GL texture per image drawn until MyGo's sweep (every 120 frames), so an idle window keeps them; on Linux and Windows a window hidden for 30 s (Sona in the tray) gives its renderer back; on macOS Metal frees image textures after 2 s idle and keeps three window-sized frames while animating. What carries across platforms is the Go heap, the bitmap caches, the GStreamer pipelines and the host.

## 9. Platforms

Linux, macOS and Windows all ship releases and play through the CDM host. Every OS-specific part sits behind a seam (`cmd/sona/platform_*.go`, `services.Platform`, `engine_cdm.go`/`engine_other.go`) that reports itself unsupported where a platform lacks it (`errors.ErrUnsupported`, `PlatformService.Capabilities`); the UI hides or explains the control. Build tags and cross-building: `site/src/content/docs/contributing/platforms.md`, "Platform support".

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Release | `.deb`, `.rpm`, Arch package, AppImage; Flatpak; AUR `sona-bin` | Unsigned (ad-hoc signed, not notarised) `Sona.app` for Apple silicon in a `.dmg` | Portable `.zip`, per-user installer and the updater's `.tar.gz` for x64 |
| Builds | `release`, `build/linux/release` | `build/darwin/bundle.sh` | `build/windows/package.sh` |
| CDM (Google's) | `libwidevinecdm.so` | `libwidevinecdm.dylib` (`mac_arm64`, `mac_x64`) | `widevinecdm.dll` (`win_x64`) |
| Audio sink | `pipewiresink` | `osxaudiosink` (Core Audio) | `wasapi2sink` |
| Keyring | Secret Service | Keychain | Credential Manager |
| Config paths | XDG | `~/Library/...` | `%APPDATA%`, `%LOCALAPPDATA%` |
| Updates | Package manager or AppImageUpdate | In place ("Updates") | In place ("Updates") |
| CDM host sandbox | Namespaces, Landlock, seccomp | `sandbox-exec` | AppContainer ("Sandbox") |
| Media keys, Now Playing | MPRIS | `internal/nowplaying` over MyGo's `NowPlaying` (MPNowPlayingInfoCenter) | The same, over SystemMediaTransportControls |
| Notifications | `org.freedesktop.Notifications` | UNUserNotificationCenter (needs the app bundle): title, text, a click and a Next button, no artwork | Notification-area balloons shown as toasts (`notify_desktop.go`): title, text and a click, no artwork or Next button |
| Start at login | XDG autostart entry | SMAppService (needs the bundle) | A `Sona` value in the user's `Run` key (`login_desktop.go`); Task Manager's `StartupApproved` can turn it off; a moved portable copy reads as off |
| Stay awake while playing | logind `sleep` lock (portal fallback) | `Power.KeepAwake` (IOPMAssertion); `Power.KeepRunning` ends App Nap while music plays or loads | `Power.KeepAwake` (`SystemRequired` request); `Power.KeepRunning` does nothing (`Platform.KeepRunning` is nil) |
| Screen kept on | n/a | While Full-Screen Lyrics are open and music plays, or the Replay reel runs: `IdleDisplaySleepDisabled` (`Env.Window.KeepScreenOn`) | The same with a `DisplayRequired` request |
| On battery (motion artwork) | UPower (`internal/power`) | `Power.IsOnBattery`, read on a timer and after wake (`internal/power.Poller`) | `Power.IsOnBattery` (`GetSystemPowerStatus`), read on resume and unlock |
| Settings file chooser | xdg-desktop-portal | `Dialog` | `Dialog` (IFileOpenDialog and IFileSaveDialog, owned by the main window) |
| Share a link | None: the menu has Copy link only | `mygo.Share` (NSSharingServicePicker) | `mygo.Share` (the share window of `DataTransferManager`) |

A bare macOS `bin/sona` reports the bundle-only integrations unavailable and says why (`Capabilities.NeedsAppBundle`). The macOS and Windows integrations are in `cmd/sona/integrations_darwin.go` and `integrations_windows.go`; files shared by both carry a `darwin || windows` build tag.

### Linux

- **Packages**: `task package` packages the local build. The release binary is a PIE with full RELRO (`-buildmode=pie`, `-Wl,-z,relro,-z,now`; `build/linux/Taskfile.yml`). The AUR `sona-bin` PKGBUILD is `build/linux/arch/update.sh`, shipped with a 0BSD `LICENSE`; its `depends` come from the Arch package, which takes them from the `archlinux` override in `nfpm.yaml`. Flatpak: `docs/maintainers/repository.md`, "Packaging: Flatpak".
- **Apple Music links**: the desktop file claims `music`, `musics`, `itms` and `itmss`. Settings → General → **Open Apple Music links in Sona** makes Sona their default with `xdg-mime default dev.coredev.Sona.desktop x-scheme-handler/<scheme>` (read with `xdg-mime query default`; `app.XDGLinkHandler`); it says it can't where the desktop file isn't installed (a non-integrated AppImage, a source build) or inside a Flatpak.

### macOS

Source builds are a plain `bin/sona`. The bundle's GStreamer is the audio engine's alone (`build/darwin/bundle.sh` trims it to the playback plugins); motion artwork plays through AVFoundation ("Performance").

**Apple Music links**: `Sona.app` declares `music`, `musics`, `itms` and `itmss` (`Info.plist.in`), but macOS keeps Music.app as handler until the user picks another app. Settings → General → **Open Apple Music links in Sona** asks for it (`services.Platform.LinkHandler`: NSWorkspace's `URLForApplicationToOpenURL:` to read, `setDefaultApplicationAtURL:toOpenURLsWithScheme:completionHandler:` to set; `cmd/sona/linkhandler_darwin.go`; macOS may ask for confirmation). A source build and the development bundle (`devbundle.sh` removes the URL types) can't be chosen, and the row says so. `https://music.apple.com` links belong to Apple's apps and the browser: use File → Open Link from Clipboard…, or `sona open`.

### Windows

- **A package** (the `.zip`, the installer and the update archive) holds `sona.exe` (linked against the official GStreamer 1.28 MinGW package) and `sona_cdm_shim.dll`; the GStreamer DLLs that `sona.exe`, the plugins and the scanner import (found by walking import tables); `lib\gstreamer-1.0\` with only the audio plugins playback uses; `libexec\gstreamer-1.0\gst-plugin-scanner.exe`; `licenses\`. Never the CDM: `package.sh` and `smoke.sh` fail if a `widevinecdm*` file is anywhere in a package.
- **GStreamer paths**: `internal/playback/gstbundle` runs at start when `lib\gstreamer-1.0` is beside the executable: it points `GST_PLUGIN_SYSTEM_PATH_1_0` at that folder, empties `GST_PLUGIN_PATH_1_0` (only the bundle's plugins load) and points `GST_PLUGIN_SCANNER` and `GST_REGISTRY_1_0` (`%LOCALAPPDATA%\Sona\gstreamer-1.0`) at the rest. The CDM host child inherits it all.
- **Playback**: the same CDM host with GStreamer's WASAPI output ("Output resilience"). The output list comes from Core Audio in the UI process (`IMMDeviceEnumerator`: active render endpoints, whose IDs are wasapi2's `device.id`, and the default console endpoint), so the UI process loads no GStreamer plugin. Motion artwork plays through Media Foundation in the UI process ("Performance"). Apple's licence server licenses this host (checked weekly and on dispatch by `windows-playback.yml`).
- **Audio priority (MMCSS)**: the sink's render thread (`GstWasapi2Rbuf`) registers with the "Pro Audio" task before it opens the device and ignores a failure; the capability-less AppContainer token may register. Sona measures rather than assumes (`cdmhost/realtime_windows.go`): the child reports its `GstWasapi2Rbuf` threads and the outcome of one registration of its own, and the parent reads those threads' base priority from a Toolhelp snapshot. At 16 or above it is MMCSS's (a normal-priority-class thread tops out at 15; "Pro Audio" gives 23–26) and Diagnostics → Audio priority reads "Realtime · priority 24 (MMCSS)"; below, "Normal". It is the priority when the output starts, not over time.
- **The shim**: Google's CDM is built with the MSVC C++ ABI, which cgo's MinGW can't speak, so `internal/playback/widevine/shim.cc` is built with MSVC into `sona_cdm_shim.dll` (`build/windows/build-shim.sh`, static CRT) beside `sona.exe`; `shim_windows.c` gives cgo the same C API as thunks over its exports.
- **Discord**: Sona's own client (`internal/discord/ipc_windows.go`) on the named pipes `\\.\pipe\discord-ipc-0` to `-9`, each used only when its server process runs as the current user (`docs/security-review.md`, "Discord IPC sockets").
- **Apple Music links**: the user's classes `HKCU\Software\Classes\<scheme>` for `music`, `musics`, `itms` and `itmss`, whose open command runs `sona.exe` with the link: the installer writes them for its folder and **Make Sona the default** rewrites them for the running copy (MyGo's `RegisterURLScheme`; a moved portable folder needs it again). A second launch hands the link to the running instance over the single-instance socket. Sona isn't the default while the user's choice in Windows' settings (`UserChoice`, which no app may write) names another app or a packaged app such as Apple Music; the row names it (`app.WindowsLinkHandler`, `linkhandler_windows.go`). The uninstaller deletes the classes that run its folder.
- **Uninstalling** keeps the user's data (settings, library, sign-in, the downloaded CDM) but not the sandboxes: the uninstaller runs `sona.exe --remove-sandbox` before it deletes the files, which deletes the CDM host's AppContainer profile, takes its SID's entries off the program, GStreamer and Widevine folders, and does the same for each add-on's profile (`sona.addon.<id>`, found on disk: `sandbox.ProfileIDs`). The portable `.zip` has no uninstaller, so its user runs the command before deleting the folder (`site/src/content/docs/reference/cli.md`).

## 10. Testing approach

The commands are in `site/src/content/docs/contributing/test.md`. This section records what each kind of test is for.

| Kind | What it covers |
| --- | --- |
| Go tests | `httptest` fixtures for every Apple endpoint family (pagination, 401 retry, 429 and `Retry-After`, `singleflight`, map-format resolution); real-CDM tests (init, challenge, junk licence, timers) against a CDM downloaded into a test cache (`internal/playback/cdm/cdmtest`; skipped only when offline, and `SONA_CDM_REQUIRE=1` fails instead); fMP4 and HLS parsers with hand-built boxes; the coordinator against a fake `Engine` under `-race` and `testing/synctest`; the database and library on temporary files; MPRIS and single instance against a private `dbus-daemon`. All run under `go test -race` in `dbus-run-session`. |
| DRM path regression | `go run ./cmd/playspike` (licence, full track, seek, preloaded change, crash restart, PSS, `-activity`), in private mode, after CDM, playback or Apple changes. |
| Live contract tests | `internal/applemusic/live_test.go` is opt-in (`SONA_LIVE=1` with `MUSIC_USER_TOKEN`): one real call per endpoint family, asserting the decoded shapes Sona relies on; nothing is played. `.github/workflows/live.yml` runs it on a schedule and opens an issue on failure. |
| UI | `ui.Tester` renders views headless: behaviour (focus, keys, selection, drag slots) is asserted and image snapshots land in `testdata/`. Query and event logic is plain Go tests. Accessibility: `site/src/content/docs/contributing/accessibility.md`. |
| Cross-platform | Every package, tests included, type-checks for `windows/amd64` and `darwin/arm64` (`go vet`, `go run ./cmd/typecheck`). |
| Packaging | See below. |

### Timing

CI runners are shared and run everything under `-race`, and so does a workstation running tests beside other work. Tests therefore wait for what they check (an event, a channel, a post to the main thread, a fake clock, `testing/synctest`), not for a sleep, and a deadline only guards against a hang (30 s), never limits speed (`site/src/content/docs/contributing/test-reference.md`, "Timing in tests"). A performance test checks what makes the code slow rather than its wall time: the large-library test (`internal/library`) checks each UI query's statement count, the rows it reads and its plan (`EXPLAIN QUERY PLAN`: no table scanned once per row of another); `BenchmarkSongsPage` and `BenchmarkSearch` measure the time.

### Packaging

- `task package` builds the `.deb`, `.rpm`, Arch package (nfpm; GTK 4.14 or later, the Vulkan loader and GStreamer as dependencies) and the AppImage of the local build. `build/linux/release/release.sh` builds them on Ubuntu 24.04 and smoke-tests them (`.deb` on Ubuntu, `.rpm` and the AppImage on Fedora, the Arch package on Arch with `namcap`): `sona --version`, first paint under Xvfb, the GStreamer plugins, no GTK, WebKitGTK or Vulkan loader linked.
- `build/darwin/smoke.sh` and `build/windows/smoke.sh` do the same for the macOS app and the Windows zip and installer, which also checks that a silent setup refuses to run while the zip's Sona runs (exit code 2), that an install over `previous\` drops it, `update-previous` and `update-pending`, and that uninstalling removes the sandbox's AppContainer profile.

### CI

CI is `.github/workflows/ci.yml` (maintainer detail: `docs/maintainers/ci-workflows.md`; desktop matrix: `docs/maintainers/release.md`).

| Job | What it does |
| --- | --- |
| Go vet and test (-race) | `go vet` and `go test -race` with real-CDM tests, the cross-platform type-checks and the path-case check |
| UI tests (goldens) | `go test ./internal/ui/...` on the CPU renderer, goldens included, diffs uploaded on failure |
| E2E (headless sway) | The probe build driven through MyGo's automation plugin on a synthetic fixture profile, plus the AT-SPI landmark check (`e2e/`) |
| Orca walk, UI probe (headless sway) | The Orca screen-reader walk and the UI performance probe |
| macOS build and test | Build, vet and `go test -race` on macOS |
| Windows build | After a merge to main and on dispatch: build, `go vet` with cgo on, the Discord pipe tests, CDM tests, the Media Foundation motion tests and two previews played with `playspike -preview` (retried up to four attempts with a growing wait on exit status 75, `networkError`; any other status fails) |

**Releases** come from knope (`.forgejo/workflows/release.yml` on git.coredev.uk). Merging its release PR (opened as bot-cecil, so CI runs on it) bumps `VERSION` and `CHANGELOG.md` and tags `vX.Y.Z` there; the push mirror carries the tag to GitHub, where `release.yml` runs on it, builds and smoke-tests the Linux packages, the macOS `.dmg` and the Windows installer and zip, signs the update manifests and attests provenance, and publishes everything with one `SHA256SUMS`. See `docs/maintainers/release.md`, "Releasing".
