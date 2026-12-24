# UI architecture

A map of `internal/ui`: the packages, the module contract, the store, strings, theme, kit, tests, the shell and every feature. How to add a page is in `site/src/content/docs/contributing/add-a-feature.md`; the UI rules are in `site/src/content/docs/contributing/ui-conventions.md`. `docs/architecture.md` has the process model, `docs/design.md` the visual direction and `internal/services/doc.go` the service contracts.

Sona's interface is Go all the way down: [MyGo](https://github.com/egoist/mygo)'s native UI (`github.com/egoist/mygo/ui`, v1.0.0-beta.15; GTK 4 and Vulkan on Linux, AppKit on macOS, Win32 on Windows) draws on the GPU from the process that holds the services, the library and the playback coordinator. There is no web view, no IPC and no generated bindings: a view calls a typed service and reads the DTO it returns.

## Layout

```text
cmd/sona ─► internal/ui/app ─► internal/ui/features/<name> ─► internal/ui/{module,kit,store,theme,i18n,media,account}
                                                   │                └─► internal/services (typed services, DTOs)
internal/ui/app ─► internal/ui/module (types only)
```

| Package | Holds |
| --- | --- |
| `internal/ui/app` | The windows (main, mini player, tray), the macOS menu bar, sidebar, top bar, status banner, router and shortcut dispatcher. Builds the `Env` and the module list (`modules.go`) |
| `internal/ui/module` | The contract between the shell and a feature: `Env`, `Module`, `Route`, `NavItem`, `Shortcut`, `Slots`. Types only |
| `internal/ui/features/<name>` | One package per feature. Features never import each other |
| `internal/ui/account` | The sign-in and account views shared by `features/auth` and `features/onboarding` (a shared UI package like `kit`) |
| `internal/ui/kit` | Components shared by features, built on MyGo widgets and the theme |
| `internal/ui/media` | Motion artwork players and the music video's pictures |
| `internal/ui/lyricsync` | The timing logic of synced lyrics, shared by Now Playing, full-screen lyrics and the mini player |
| `internal/ui/store` | The event bus, cached queries and the playback mirror |
| `internal/ui/theme` | Design tokens, their application to MyGo's theme, Lucide icons, the interface font |
| `internal/ui/i18n` | `T`, `TC`, `ErrorText`, the locale and its formatters, over `locales/en.po` |
| `internal/ui/devstate` | Dev builds only: the restore file of the development loop |
| `internal/ui/uitest` | Test harness: a real `module.Env` over a seeded library, with `access`, `overlay`, `fixture` and `artifacts` |
| `internal/ui/probe` | The `-tags probe` build's automation seam (see [Tests](#tests)) |

- `modules.go` has one line per feature. Its order sets the order of routes, event handlers, shortcuts and slots; nav items sort by their own `Order`; a duplicate module ID panics at start-up.
- Motion artwork plays through MyGo's `ui/video` on macOS and Windows (`motion_native.go`), through GStreamer by cgo on Linux (`motion_gst.go`) and not at all without cgo (`motion_none.go`). `media.OpenMotion` returns a looping, muted `media.Motion`: a `*media.Clip` on Linux (`Ready` at once, painted by `Clip.Paint`), a `*ui.VideoPlayer` elsewhere (`Ready` at its first picture).
- `media.Feed` hands the CDM child's I420 frames to a bitmap (`Picture.YUV`, `Bitmap.UpdateYUV`). A consumer that paints takes them with `Poll`; otherwise they go through the poster.
- A feature reaches another's state only through `store` (the playback mirror, the queries) or a hook on `module.Env`.

## The UI model

MyGo 1.0 is retained: a component is a `func()` that runs **once**, makes its elements and binds what changes to signals. Nothing is rebuilt per frame.

- **Reads.** A value read in a component's body is read once. What must change is a function, signal or memo: `ui.Text(func() string {…})`, `.Disabled(func() bool {…})`, `s.Background(func() s.Color {…})`. A kit option typed `any` takes a plain value, a `func() T`, a `*ui.Signal[T]` or a `*ui.Memo[T]`.
- **State** that a handler changes and a view shows is a `ui.Signal` (`ui.NewSignalFunc` for values `==` can't compare) made in the component, or in the feature's struct when it outlives a visit. State in plain fields uses a `store.Version`: getters call `Track`, writers `Bump`. Writes happen on the main thread, in handlers, a `ui.Watch`'s apply and posted functions (`env.Post`), never in a body, binding or memo.
- **Structure** that changes is `ui.Show`, `ui.For` (keyed rows) or `ui.Dynamic`/`ui.DynamicOn`. A `Dynamic` stays small and never wraps controls whose focus or caret matters.
- **Events** are handlers: `OnClick`, `OnHover`, `OnChange`, `OnSubmit`, `OnPointer`, `ContextMenu`, `OnShortcut`. Hover, pressed, focus and checked looks are `s.Hover`, `s.Pressed`, `s.Focused`, `s.Checked` with constant attributes (`s.Dynamic` for one that follows a signal). An element a feature reaches later (an opener, a focus target) is kept with `.Ref(&el)`.
- **Window services** come from `c := ui.Current()`, taken in the component: `After`, `Post`, `Size()`, `Announce`, `Toast`. Motion is `ui.OnFrame`, `ui.NewAnimated`, `ui.AnimateTo` or `ui.Spring`; nothing asks for a redraw.
- **Draw** does not track: it reads signals with `Peek`, and repaints through `ui.Effect(func() { sig.Get(); el.Repaint() })` or `p.RepaintNext()` / `p.RepaintAfter(d)` while animating.
- **Look.** Colours, type and strings are plain values read when an element is made. The shell makes the window's content again when `theme.CurrentLook()` or the locale changes ("The app shell"), so state lives outside that content, in signals and stores. `theme.Scope` is open only while its children run: a function that runs later inside it (a `Show` branch, a `For` row, a `Dynamic`, a `Draw`) is wrapped in `theme.Keep`.
- **Tests** run a view once with `ui.NewTester` ("Testing with `ui.Tester`").

## The module contract

A feature is a `module.Factory`, `func(env *module.Env) module.Module`, keeping its state in its own struct. The public contract (`Module` fields, `Slots`, events and queries, with the add-a-page steps) is in `site/src/content/docs/contributing/add-a-feature.md`. This section holds what only the code's maintainers need.

`Env` is built once by `app.New` (and `uitest.New` in tests); its fields never change. In an `Env` built by hand, `Queue`, `ItemStates` and `SongArtists` are nil; without a shell, `Motion`, `Nav`, `HasRoute` and `Shortcuts` are nil.

| Field | What it is |
| --- | --- |
| `Core`, `Bus`, `Queries`, `Play`, `Post` | Typed service lookup, the event bus, cached queries, the playback mirror, and the Poster |
| `Log`, `Version`, `Dev` | The logger, the app version, a `-tags dev` build |
| `Art`, `Motion` | The artwork loader and the `kit.MotionPolicy` the motion covers and tiles take |
| `Actions` | The item action registry (`kit.ActionRegistry`) |
| `Players` | `kit.ItemPlayers`: how songs, albums, playlists, videos and stations play. Discover and Radio register; shared item components play through it |
| `ItemsCtx(menus)`, `TrackOpts(menus, restricted)` | The context and the base `TrackListOpts` the shared item components take |
| `ItemStates` | `kit.ItemStates`: the one library-state and rating layer every item menu, header and rating button reads and changes. It follows `library:item-state` itself |
| `Queue` | `kit.QueueCommands`: every feature that plays a collection or adds to the queue goes through it, so replacing a long queue asks first or offers Undo |
| `SongArtists` | `kit.SongArtists`: the catalogue copy's artists for a song that knows only its first (see [Artists of a song](#artists-of-a-song)) |
| `Nav`, `Window` | The main window's router; its focus and full-screen state (`Focused()`, `FullScreen()`, followed) |
| `HasRoute(path)`, `Routed(path)` | Whether a registered module's route matches. `Routed` is false in a hand-built Env. Call while building a view, not in a factory: later modules' routes are not known yet |
| `Shortcuts()` | Every shortcut with the keys it answers to now |
| `Surfaces` | `store.Surfaces`: the open state of the account dialog, first-run setup, release notes and What's New dialogs (`OpenAccount`, `OpenSetup(step)`, `OpenReleaseNotes`, `OpenWhatsNew(notes)`), its getters followed. While setup is open, `OpenAccount` moves it to its Apple Music step |
| `Video` | `store.VideoView`: whether the video view is open (`Open`, `OpenFrom(opener)`, `Close`, `Toggle`, `ToggleFrom(opener)`; `IsOpen` is followed), the window's full screen, the source of its pictures. `Close` gives the focus back to the opener. The video feature draws it |
| `OpenURL`, `Copy` | The system browser and the clipboard |
| `PlayerControls`, `PlayerNotice` | `module.Point`s |
| `ConcertsShelf`, `NewReleasesShelf`, `ArtistConcerts`, `AddonCommands` | Hooks the owning feature sets in its factory (concerts, newreleases, addons); nil until then, so a page that wants one builds nothing without it |

**Points** are places inside another feature's view, as Slots are places in the shell:

- A `module.Point` (zero value ready) is filled while the factories run with `Add(order, build)`; its owner builds it with `Build()` in order, or `BuildRange(from, to)`. Each added func is a component, made once where the owner builds the point.
- `PlayerControls` is the player bar's right group, before mute and the volume: private listening is order 10, the bar's own sleep timer, lyrics and queue buttons sit between, and pieces from `module.ControlsAfterQueue` (50) follow them. `PlayerNotice` is the line under the title while a song waits for the Widevine CDM.
- An `Env` is shared by pointer, so what a module adds is seen by the feature that builds the point.

**Rules beyond the public contract**

- Every nav entry is always shown: a page that comes and goes with a setting, or carries a count, has no sidebar link and is a shelf of For You instead (New releases).
- `Layer`: while `LayerOpen`, the shell builds it as a modal overlay: the window behind takes no input and assistive technology reads the layer alone. The page is still built and drawn, so first paint is reported as always.
- A page-scoped shortcut skips text fields; the first match whose scope and `When` allow it runs.
- `Init` subscribes to each event, then calls `env.Queries.Invalidate(store.Key{"library"})` or the like.
- The shell registers every module's `Actions` into one registry; `kit.ActionMenus` lists them.

## Store, queries and events

Everything in `store` is safe from any goroutine unless noted. Callbacks a UI author passes run on the main thread. Results and events come back through a `store.Poster`, which `app` supplies (`Window.Update` on every window) and tests supply synchronously.

| Piece | Rules |
| --- | --- |
| `store.Bus` | Implements `services.Emitter`. Events emitted before `SetPoster` queue and are delivered in order. `store.On(bus, event, func(T))` is typed; a payload of another type is logged once and dropped |
| `store.Use(client, key, fetch, opts…)` | Returns the cached `Result[T]` (`Data`, `Err`, `HasData`, `Loading`, `Fetching`), **followed**: read in a binding, memo, effect or `Show`/`For`/`Dynamic`, whatever read it runs again when the result changes, and the reader holds the query while its owner lives. It fetches on a goroutine when there is no data, or when stale data's owner is made again. Read in a body it is read once; a handler uses `Peek` |
| `store.Query`, `QueryFunc`, `Get` | `Query(client, key, fetch, opts…)` is `Use` held in a `*ui.Memo[Result[T]]` made by the component (`q.Get().Data`). `QueryFunc` takes the key as a function of signals (a sort, a page). `Get[T](client, key)` is a followed read of a mirrored key that fetches nothing |
| Keys | A path (`["library","albums",…]`) holding every input of the fetch. `Invalidate(prefixes…)` marks queries below each prefix stale (all with none), refetches those used in the last minute at once and cancels fetches in flight. Shared keys (`KeyLibrary…`, `LibraryArtist`, `LibraryAlbum`, `CatalogArtist`, `CatalogAlbum`, `LibrarySearch`) are spelled in `store`: prefix invalidation depends on it |
| Options | `Stale` (0 is stale at once, `store.Forever` never), `Keep` (an unused query is dropped after this; 0 is five minutes; dropping cancels the fetch's context), `NoRetry` (the error stays until `Invalidate` or a new mount) |
| Fetch rules | One fetch per key at a time. A failed query with no data is asked again only after 5 s. A panicking fetch becomes the query's error |
| Writing | `Set` writes data and cancels a fetch in flight. `SetIfEmpty` writes only while nothing is there. `Peek` reads without fetching or following (handlers, goroutines). `Reset` drops everything (sign-out). All wake their readers through the Poster. `store.Mirror` and `Seed` keep a query in step with an event and a snapshot. `store.Latest[T]` sends values one at a time, the newest last. `store.Version` (zero value ready, main thread) is the signal for state kept in plain fields |
| `store.Playback` | Follows `EventPlaybackState` and `EventPlaybackQueue`: `State()`, `Queue()`, `Position()` (extrapolated from the last snapshot while playing, clamped to the duration), all followed. `Position()` follows the snapshot, not the clock: a bar that moves while playing asks for frames itself (`ui.OnFrame`) while `State().State` is playing. `Seed` sets it from the services' snapshots; `Patch` changes it locally while a command is in flight |

## Strings and locales

Every string the user reads (text, labels, tooltips, toasts, menu and command labels) goes through `internal/ui/i18n` and lands in the English catalogue `internal/ui/i18n/locales/en.po`.

```go
i18n.T("Add music by {name} to collect it here.", "name", artist)
i18n.TC("verb", "Play")                                        // with a msgctxt
i18n.T("{0, plural, one {# album} other {# albums}}", 0, n)    // positional names: "0" or 0
```

**The msgid rule.** The message and the context MUST be string literals at the call site: the English text is the catalogue's identity of the message and the source of Apple's mapping.

- `go run ./cmd/i18ntool extract` reads `internal/ui` with `go/ast` and writes `en.po` and `en-XA.po` whole (sorted, with Go file references). A non-literal argument is an error; a message no call asks for is dropped.
- `extract -check` (part of `check`) fails when either file is stale or a mapped message has gone.
- Go's own catalogue (`internal/i18n/l10n`: notifications and file dialogs) is separate; `extract` keeps both.

**Lookup.** Messages are ICU MessageFormat, parsed by MyGo (`i18n.ParseMessage`). A message that does not parse panics under test and in dev builds; an Apple or community translation that does not parse is left out and logged once. The shown locale looks a message up in this order:

1. Apple's translation (`services.AppleTranslations`, set with `i18n.SetApple`, keyed by `applestrings.MessageID(msg, ctx)`).
2. The community catalogue (`i18n.LoadCommunity`, a `.po` keyed by the English msgids).
3. English, the call site's own text.

`en-XA` is MyGo's pseudo-locale (accented, stretched).

**Choosing the locale** (`app/locale.go`)

- `TranslationCandidates` lists the account's storefront language, then the system's, up to the first English one.
- `SelectableShare` (0.9) is the share of Apple's strings a language must cover to be offered. A language picked in Settings shows whatever its share.
- `LanguageOptions` builds the Language setting's list. `SetLocale`, `SetApple` and `SetRegional` redraw through `i18n.SetPoster`; `SetRegional` takes the system's and the account's tags, so an English UI on an en-GB system keeps 24-hour clocks.

**Formatting.** All formatters work in the shown locale; the date, clock and duration ones follow the regional format locale (`Locales()[0]`), never the catalogue's language. No feature keeps its own copy.

| Function | What it writes |
| --- | --- |
| `FormatNumber`, `FormatDate(t, DateMedium)`, `FormatClock`, `FormatDateTime` | Numbers, dates, clock times, the full date and time |
| `FormatDuration` | `m:ss` |
| `FormatRunningTime`, `FormatTimeLeft` | "1 hr, 12 min", "18 days, 6 hours" |
| `ShortReleaseDate(t, now)` | "19 Nov"; the year only when it is not this year's |
| `RelativeTime(t, now)` | Freshness: just now, N min. ago, yesterday… (for "Synced …", "Updated 12 min. ago") |
| `RelativeDay(t, now, loc)` | Calendar words for dates of the user's things: today's minutes and hours, yesterday, "on Tuesday", "last week", "in March", "last year", "in 2023". `CalendarDays` and `NextMidnight` are the arithmetic under it |
| `FormatBytes` | "12 kB" |
| `List`, `ListOr` | CLDR list words |
| `Fold`, `Collator()` | Lower case without accents (what a filter folds both sides to); `golang.org/x/text/collate` |
| `Meta`, `SongCount`, `CatalogueLine` | The middle-dot meta line, the song count, the catalogue line |
| `SplitLink`, `StripTags` | Split a message with `<0>link</0>` markers; drop the markers |

`durations.go` keeps a table of CLDR's unit words (the version MyGo's tables come from) for 14 languages, with English for any other.

**Errors.** Go sends codes, never text. `i18n.ErrorText(code)` words a `services.ErrorCode` (an unknown or empty code gets "Something went wrong."). `i18n.ErrorMessage(err)` prefers Apple's own wording of a sign-in failure Sona has no code for. A test checks every `Code*` constant of `internal/services/errors.go` has its own text in `en.po`.

**Apple's translations**

- `apple-keys.json` maps Sona's msgids to Apple Music's string keys; `apple-keys-rejected.json` records the rejected pairs. Both sit in `internal/ui/i18n/locales/` with `en.po`, which Go embeds (package `locales`; `internal/i18n/applestrings` imports it).
- `i18ntool match` proposes mappings, `match -apply` moves reviewed ones in, `import` converts Apple's bundles for review (gitignored). The workflow is in `site/src/content/docs/contributing/translations.md`.
- Sona fetches Apple's text at run time; nothing of it is committed.

## Theme tokens

`internal/ui/theme/tokens.json` is the one source of colours, type, radii, space, metrics and motion. It is embedded; dev builds read the file, which `theme.Reload` applies at once (the shell makes the content again).

**Tokens**

- **Colours**, light and dark: `ground`, `surface`, `raised`, `hover`, `active`, `line`, `control-line`, `ink`, `ink-muted`, `ink-faint`, `amber`, `amber-ink`, `on-amber`, `danger`, `positive`, `avatar-N-bg/fg`.
- **Roles and derived**: the shadcn roles (`primary`, `ring`…), `play`, `play-ink`, `on-play`, `edge`, `selection`, `scrollbar`, `scrollbar-hover`.
- **Values** are `#rrggbb[aa]`, another token's name, or `name/N` (that token at N% opacity).
- **Light/dark differences are tokens** (`scrim`, `dialog-border`, `input-bg`, `invalid-ring`, `select-hover`, `badge-destructive`, `switch-*`, `tab-active-*`, `link-tile-border`), not `theme.Dark()` branches. Polarity itself (the album sleeve's `palette.Light` or `Dark`, MyGo's base theme) still reads `theme.Dark()`.

**Themes.** `tokens.json` is Sona's own theme and the base of every other (`theme.SetDocument` replaces the base in development builds and tests). A theme is data (`themefile.go`; format in `site/src/content/docs/reference/theme-format.md`): `{"format": 1, "id", "name", "author", "light": {}, "dark": {}}`, each variant holding `color`, `scalar` and `shadow` overrides. A variant a theme leaves out is Sona's own; a theme with one variant pins `theme.Dark()` to it.

| Part | Rules |
| --- | --- |
| Registry (`registry.go`) | The 12 built-ins are embedded `themes/*.json`, validated at start-up: `sona`, `graphite`, `paper`, `contrast`, `oled`, and the community palettes `catppuccin`, `dracula`, `gruvbox`, `nord`, `rose-pine`, `solarized`, `tokyo-night`. `Themes()` lists built-ins and the user's; `Lookup(id)`; `SetTheme(id)`; `Active()`; `Requested()`. An unknown ID shows Sona's own and is kept, so the choice returns with its file. `Revision()` counts token changes (the album palette is keyed on it) |
| Accents (`accents.go`) | Sona's five own themes carry an `accents` map: for each of `amber`, `gold`, `lime`, `sky`, `teal`, `rose` the three spot tokens (`amber`, `amber-ink`, `on-amber`) per variant, designed not computed. `Accents()` lists those offered (the theme's own colour is not; one that fails `Validate` is left out; a test holds the shipped set). `WithAccent(id)`, `AccentColors(id, dark)`, `SetAccent(id)`, `ActiveAccent()`. `kit.ApplyAppearance` sets it from `Settings.Accents[ThemeID]`. A user's theme file with accents is refused |
| Validate (`validate.go`) | `ParseTheme(data)` returns the theme or structured `Problem`s (kind, mode, token, measured and needed): the format, unknown token names, unresolvable values, and `Validate(tokens)` per variant. The floors are in `docs/design.md`, "Themes". A refused theme is never loaded; tests hold every built-in to the same function |
| User files | `services.ThemesService` lists `<config dir>/themes/*.json` (at most 100 files, 256 KiB each), polls their names, sizes and times every two seconds after first paint and emits `themes:changed`. `app.followThemes` calls `theme.LoadUser(files)` on the main thread. `LoadUser` keeps the last good version of a file whose edit is refused (`UserEntry.Kept`), refuses a duplicate ID (built-ins first, then files by name) and re-applies the chosen theme |
| Settings → Appearance | Mode row (off for a one-look theme), a gallery that is one `ui.RadioGroup` named Theme, the user's themes (a refused file is a disabled card saying why), "Open themes folder", and an Accent row (`features/settings/accents.go`) only when the theme offers accents |

**Using the theme**

- `theme.C("ink")`, `theme.Current().Type["title"]`, `.Radius["md"]`, `.Metric["sidebar"]`, `.Motion["feedback"]`: pages never hard-code a colour or a size. An unknown colour panics in tests and dev builds and is magenta in production.
- `theme.Apply()` at the top of a window's view (the shell and `uitest` do it) sets the `ui.Theme` MyGo's widgets draw from; it builds a new one only when something changed. It follows the mode (`SetMode`: `ModeSystem`, `ModeLight`, `ModeDark`) and the desktop's text scale and high contrast (`WithPreferences`); the desktop's accent is left out.
- `theme.ReduceEffects()` is the setting (no backdrops, solid surfaces). `theme.ReducedMotion()` is the setting or the desktop's preference; the kit skips its transitions under it.
- `theme.Text(v, style)` is a `ui.Text` in a type token's size, line height, weight and tracking; `v` is a string, a `func() string`, a signal or a memo. `StyleText` applies it to a text built another way; `theme.Type(style)` is the attributes alone. `Figures`, `FiguresOf(fn, style)` (a figure that changes) and `Tabular` ask for tabular figures (a text with a comma or point is a `ui.RichText` whose digit runs carry `tnum`). A feature that needs more modifiers wraps `theme.Text` in a helper, not a copy of the chain.
- `theme.Fade(e, "feedback"|"press")` eases colours over a motion token unless motion is reduced; `theme.FadeStyle(token)` is the attribute for `.Style`. `theme.Hairline()` is the 1 px `line` rule.

**Scoping colours.** `theme.Scope(overrides, children)` makes children with some tokens replaced; `C` reads the innermost scope first. Only colours read while children runs follow it: a function that runs later (a `Show` branch, a `For` row, a `Dynamic`, a `Draw`) is wrapped in `theme.Keep`. Pass a map built once, never one per call.

- `theme/palette` is the album palette (OKLCH steps, the sleeve surface one tone off the ground, 4.5:1 text pairs, the accent with chroma ≥ 0.06), worked from Apple's `services.ArtworkColors` and `Header.Colors`. `palette.ForAlbum` gives a `Sleeve` and an optional `Accent` whose `Overrides()` feed `Scope`.
- `features/album/colours.go` builds them once per cover, theme and layout; `body.go` applies them.

**Icons.** `theme.Icon("play")` returns a Lucide icon (`theme/icons`) by kebab-case name; PascalCase names (`ChevronRight`) resolve through `icons/ALIASES.txt`. `theme.Glyph(name, size, GlyphOpts{Color, Inherit, Filled, SolidOnly})` is the one seam for an icon macOS draws as an SF Symbol (MyGo's `plugins/sfsymbols`); elsewhere it is the Lucide icon. `kit.Button`, `PlayButton`, `MenuItem` and the palette draw through `Glyph`.

- A name in the Lucide → SF Symbol map (`symbols.go`; `docs/design.md`, "Icons") is a symbol at Regular weight. `Filled` uses the `.fill` variant, or a solid Lucide icon (`HasSolid`: play, pause, star, thumbs-down, moon).
- A symbol takes no text colour, so `Color` is always given; `Inherit` says it is only the colour around the glyph.
- The glyph is decoration: the symbol's own image name is cleared, so a button reads its label once. Name a meaningful glyph with `Role(ui.RoleImage).Label(…)`.

**Fonts.** `theme.RegisterFonts()` registers Schibsted Grotesk (variable TTF, SIL OFL 1.1, `theme/fonts`) before the first window opens.

## The kit

Components are functions that run once and make elements: `kit.Button(label, kit.ButtonOpts{…}).OnClick(fn)` returns the element, so handlers read as MyGo's. A parameter that can change while the component lives is typed `any` and takes a plain value, a function, a signal or a memo (`Button`'s label, `Disabled`, `Pressed`). Give repeated elements a key with `.Key(id)` or the key of their `ui.For`. The kit index for contributors is in `site/src/content/docs/contributing/ui-conventions.md`.

**Shared helpers**

| Helper | Rule |
| --- | --- |
| `kit.PageFrame` | Embed in a scroll page's state. `Scroll(identity func() string, body func(pane *Pane, gutter func() float32))` is the container with the shell's gutters: the body runs once, and the scroll returns to the top when the identity changes. `Pos` is a `*ui.ScrollState`; `Width()`, `Height()`, `Gutter()`, `Inner()` are followed. `PageScroll`, `PageGutter`, `PagePadTop`, `PagePadBottom`, `PageNarrow` |
| `Env.Routed`, `Env.TrackOpts` | The one way to ask whether to link, and the base options of a song list |
| `ActionMenus.Trigger`, `HasMenu`, `MenusIn`; `ShelfSeeAll`, `ShelfDisclosure` | Item menu button and shelf heads |
| `QueryError`, `DetailQueryError`, `BackAction` | An error block whose Try again invalidates keys |
| `kit.NewDebounce(typed, settled)` | `Text()` (followed) is the typed text once it rested `TypingRest` (150 ms); `settled`, if set, runs once per move |
| `kit.NewSlowLoad(loading)` | `Showing()` (followed) is true only after `LoadingDelay` (200 ms) of loading. Both wait on a timer (`After`); tests move the clock with `Advance` |
| `kit.Fade`, `HoverRow`, `ToastFailure(what, err)`, `Bar`, `ParseHex`, `WidthTracker`, `Entry`, `ReleaseTitle` | Small shared pieces |
| `kit.Transport` | The playback commands the bar, mini player and video view share (`Toggle`, `Next`, `Prev`, `SeekTo`, `SeekBy`, `SetVolume`, `ToggleMute`). The mirror shows a seek or volume at once, the service runs off the main thread, a failure goes to `Transport.Fail` (nil is `ToastFailure`) |
| `kit.SeekDrag` | `NewSeekDrag(SeekOpts)`; `Slider` builds the seek bar and moves the fill with the clock inside its `Draw` (`AmbientFrames`: none while paused, dragged, covered, under reduced motion or for a live station). `Active()` and `Pos()` are followed (`Pos` moves each second while playing); the commit runs once, on release or a key change |
| `kit.PlayPauseIcon`, `VolumeIcon`, `LiveMarker`, `AlertLine`, `InfoLine` | Shared bar widgets and status lines |
| `module.ShortcutGroups`, `GroupTitle`; `lyricsync.SpanCache`, `Dur` | Shortcut group order and names; the sung line and lyrics sheet |
| `kit.VolumeWheel` | The wheel over mute and the slider. A notch is `WheelNotch` (2%); precise travel is 1% per 25 DIPs; the larger of `DY` and `DX` counts; momentum changes nothing; Ctrl, Alt and Super leave the event to what zooms. The change goes through `Transport.SetVolume`. `VolumeStep` (5%) is only `player.volume-up`/`down` |

**Animation rate.** A paint costs a present, so slow ambient motion (the equaliser, `SpinIcon`, the seek playhead, the skeleton pulse) asks with `kit.AmbientFrames` (60 a second on a GPU, 30 on a CPU rasteriser) and repaints only its own `Draw`. The display's rate (`AnimationFrames`) is for what the eye follows closely: the lyric sweep and anything that follows the pointer or a drag.

**Buttons and controls** (`kit/controls_*.go`)

| Control | Rules |
| --- | --- |
| `Button` | Variants `Default`, `Secondary`, `Ghost`, `Outline`, `Link`, `Play`, `Destructive`; sizes `SizeXS` 24, `SizeSM` 32, `SizeMD` 36, `SizeLG` 40. Icon-only when the label is empty (named by `A11yLabel`, also its tooltip unless `Tip`). `Pressed` makes a toggle; `Filled` draws solid glyphs; `DimDisabled(false)` keeps a disabled Play disc legible over a cover wash. `IconButton`, `PlayButton` are shorthands |
| `CopyButton(copy, value, CopyOpts)` | A ghost icon button for an identifier next to its value; calls `Env.Copy` and toasts. Text people copy is `Selectable()` (`docs/design.md`, "Selectable text") |
| `Tooltip` | Over MyGo's `TooltipBase` (hover or keyboard focus; Escape hides first); delay from the `tooltip` motion token |
| `Badge`, `Tag`, `ExplicitMark`, `UploadedBadge`, `Badges`, `Separator`, `Skeleton` | Marks (`Skeleton` pulses unless motion is reduced; `UploadedLabel` adds ", uploaded" to a row's accessible name) |
| `Input`, `SearchField`, `TextArea`, `Combobox`, `Switch`, `Select`, `Segmented[V]`, `Slider`, `ProgressBar`, `Tabs`+`TabPanel` | Every one takes ring, ink and `--control-line` from tokens, strings through `i18n.T`, and a `Label` for assistive technology. `Segmented` is 2–4 exclusive choices, each its own Tab stop |
| `RatingButtons`, `LibraryButton`, `PlayButtons` | Header controls: they report what was asked (`RatingAction`, `LibraryAction`, `(play, shuffle)`) and leave state and service calls to the caller |
| `EmptyState`, `ErrorBlock`, `DetailSkeleton`, `DetailError` | Page furniture. `ErrorBlock` words Go's error code by `i18n.ErrorText`; its title and reason are a `RoleAlert` |
| `PageHeader`, `CollectionHeader`, `Notes`, `ArtistLinks` | `PageHeaderCounted` keeps the subline's line while a count loads. `CollectionHeader` is built inside the media kit's backdrop: an absolutely placed child would swallow the title's clicks |
| `PersonAvatar`, `Avatar`, `AvatarGroup`, `SonaMark` | `PersonAvatar` is a picture or initials on one of eight tints (`avatar-N-bg/fg`, picked by a hash of the name); decorative |

### Artwork and motion

`Artwork` shows a DTO's art URL (`/art/<key>/…`) or an Apple template at an exact size (`docs/design.md`, "Artwork" for the edge, round and non-square boxes).

| Part | Rules |
| --- | --- |
| Loading | `ArtLoader` (built by the app over `artwork.Cache`): an `Artwork` asks for the cover at `size × scale` device pixels as it is made, decodes with `ui.DecodeBitmap` on workers and follows its arrival itself (`ArtLoader.Failed` is followed too). The element holds its cover until its cleanup; the last holder to go calls the request off. Each window asks at its own content scale (`ui.Context.Scale` times its zoom) from its first build, and asks again when the window moves to a screen of another density. `Bitmap.ReleasePixels` drops CPU pixels after two draws. Until it arrives, and on failure, a `--hover` square with a 40%-ink glyph shows; a failure is asked again after 5 s and 30 s |
| Cache | Up to 800 covers and `maxArtBytes` (96 MiB of decoded pixels plus kept JPEG); least recently asked are dropped. A cover an element holds is never dropped. The weight limit exists because a count alone kept every cover of a scrolled Albums grid |
| Priority | 16 covers in flight (`artwork.Options.Fetches`), one decode per CPU. `artRank` orders: in view (`Element.InView`), then the rest of the page, then prefetch only, each in the order asked. `kit.PrefetchArtwork` prefetches (a long `CoverGrid` two rows ahead, a shelf its next row, Discover's hero its next card); the cover is held until the caller is cleaned up, so call it in a body or a `Watch`'s apply. A cover whose last holder is gone leaves the queue or is cancelled in flight |
| Options | `Fallback` (PersonAvatar's initials), `Contain` (whole picture at the shape its URL names), `Aspect` (width over height; the box height is rounded by `kit.ArtBox`, which callers framing a cover in their own box also use), `FluidArtwork` (fills the container's width). `ArtLoader` also loads backdrops (`/art/<key>/backdrop.jpg`, pre-blurred by `artwork.Cache.Backdrop`) through the same queue |
| `Backdrop` | The cover's dominant colour at once, then the pre-blurred image fading in over 300 ms, under a scrim at `backdrop-scrim`; nothing under Reduce effects. `Beat` (`media_backdrop_beat.go`) scales and offsets the wash from the band levels in `MotionPolicy.Levels`, from one shared envelope |
| `Plates` (`media_plates.go`) | A layer of whole pictures under a page (the highlight reel's backgrounds): each a cover at its own size or its blurred backdrop, painted by one `Draw`, masked by the caller. A picture not yet decoded draws nothing, never a placeholder |
| `MotionPolicy` | `NewMotionPolicy(bus, post, MotionOptions{…})` is `Env.Motion`. It checks the setting, Reduce effects, reduced motion, battery (`EventPower`, unless `KeepOnBattery`) and a decoder (`media.Codec`, probed on a goroutine on first `Allowed` so GStreamer's start-up never runs on the main thread; "avc" at once on macOS and Windows). `Allowed`, `Ambient`, `Visible` and `Covered` are followed. `SetVisible`, `Cover` (Now Playing, full-screen lyrics, a modal) and a cover's `InView` pause videos. It owns the decoders: opens off the main thread (`media.OpenMotion`, the file from `motion.Cache.Local`); an element closes its own with `ui.OnCleanup`. `Report` feeds Diagnostics |
| `MotionCover` | The still `Artwork` with the looping muted video over it, in the same box (`Fit(Cover)`, radius, edge), fading in over 300 ms once `Ready`. Its frames paint, they never build the view; on Linux `Clip.Paint` draws the due frame into one `ui.Bitmap` and asks for the next with `Painter.After` at the clip's own rate. The still stays if the video fails (`Err`, shown in Diagnostics' "Last video"). Never letterbox, tint or frame it (`docs/apple-music-reference.md`, "Motion artwork") |
| `TileMotion(policy, motion, size, opts)` | A hot (hovered or focused) tile opens its video after a 400 ms dwell and closes when it cools; one tile plays at a time (hover beats focus), waiting tiles wake on the owner's release. `TileMotionOpts.Hot` and `Focus` follow (bool, function, signal or memo). It opens at the tile's size for its window's scale |

### Artists of a song

`kit.ArtistLinks` and `kit.SongArtists` serve `Song.Artists`, `Album.Artists`, `QueueItem.Artists` and `StationSeed.Artists`.

- **Data.** Apple's artists relationship, in Apple's order, as `Artist{ID, Name}` (`docs/apple-music-reference.md`, "Several artists"); `ArtistID` stays the first. Catalogue mappers fill `Artists` only when the artists came named (`include=artists`); the catalogue cache keys such a song as `song-artists`. A "feat." artist is in the title, not offered; a "Various Artists" compilation has no artist, so its credit is text.
- **Queue slots** from the catalogue carry `Artists` from the response. A slot resolved from a stored row with a catalogue ID asks `catalog.Songs` in one batched lookup beside the fetch of unstored songs (cached a week; a lookup that fails or takes over three seconds leaves the row's artist); its first artist becomes the slot's `ArtistID`.
- **Library songs.** Apple's library song knows its library artist alone. The sync stores credits of songs in `track_artists` and of albums in `album_artists` (`docs/architecture.md`, "Artists of a song and an album, stored"), for the Artists list. They are not carried on `services.Song`: `kit.SongArtists` (`Env.SongArtists`) is what a row, the player or a menu asks, lazily and batched through `CatalogService.SongArtists(ids)`, kept for the session, a failure tried again after a minute. It asks only about a song with a catalogue ID whose artist string may name several (`applemusic.MayNameSeveral`: contains `" & "` or `", "`) and that knows at most one artist. An answer of one artist changes nothing.
- **Artists page.** `LibraryService.ArtistIndex` lists a collaboration under each credited artist with counts that include it. A credit goes to the library artist **of that name** (same catalogue ID and folded name), never to one that merely shares the catalogue ID: Apple's library artist for "A & B" carries A's ID.

`ArtistLinks(artists, text, colour, ArtistLinksOpts)` (`artists` is a slice or a function, signal or memo of one: a lookup that arrives turns a link into a chooser in place):

| Case | Result |
| --- | --- |
| No artists, or `Open` nil (`Env.ArtistOpener()`, nil when the artist page is not registered) | Text (`text` is Apple's artist string) |
| One artist | A link (`Static`: plain text with a link role where the list is one Tab stop) |
| Several | A menu button (`RoleMenuButton`, `HasPopup`, `Expanded`, described "Choose an artist") opening a `kit.Menu` of the artists. Enter, Space or click opens on the first; arrows move, Escape closes and returns focus |

- A track row's chooser is not a Tab stop (the list is one); Ctrl/Shift+click selects the row. `Style`, `Hover` and `Wire` give a surface its own type, hover colour and pointer handling. `Wire` passes the row menu's right-click to whatever takes the pointer: passing it to the chooser's text would steal the press from the button.
- Surfaces: the player bar's `player.artist`, Now Playing's, the video caption, `TrackList` and `TrackShelf` rows, album header byline, song and music-video pages, a station's songs and seed line (a wrapping row of parts). Tile subtitles are text under a tile that is itself the link.
- **"Go to artist"** is an `ActionDef` with `Choices`: one choice is a plain row, several a sub-menu (`MenuSub`). `ActionChoice` has `Icon`, `Rule` and `Sub` (a choice that is a sub-menu, with no `Run`); `ActionMenus.choiceItems` turns them into `MenuItem`s. "Add to playlist" (`features/playlist/addmenu.go`) uses them: its `MenuData` (`playlists.add-targets`) reads the tree from SQLite and Apple's recent targets off the main thread (waiting at most `addRecentGrace`, 300 ms), folders nest to `addMenuDepth` (2), a level lists at most `addMenuLevel` (15) rows, and the rest is "More playlists…".

### Overlays and menus

| Piece | Rules |
| --- | --- |
| `Dialog`, `DialogFooter` | `Dialog(open *ui.Signal[bool], opts, build func())` over `ui.DialogBase`: a modal over a `scrim` (never blurred), centred, top-right X "Close". Escape or a scrim click closes; the page behind is inert, Tab stays inside, closing returns focus to the opener. `DialogShown()` (followed) says whether one is open |
| `Confirm(opts, func(ok bool))`, `ConfirmHost` | An alertdialog whose confirm button has the focus. Cancel, Escape and asking again settle false. Main thread only |
| `Markdown` (`kit.NewMarkdown(open)`) | Finished Markdown in the house look over MyGo's `ui/markdown`: it sets only what Sona changes of MyGo's `Theme`. Links are ink at weight 600 (amber means "playing"), `RoleLink`, Tab stops. Only `http`, `https` and `mailto` open, through `open` (`Env.OpenURL`); `file:`, `javascript:`, a `#heading` or a relative path do nothing (`ui.SafeToOpen`); nil makes every link inert. Selectable; keep one per place in state and call `View(src)` where the text shows |
| `ReleaseNotes` (`NewReleaseNotes(open)`, `Show`) | A `Dialog` "What's New in Sona {version}" with the notes as `Markdown` in a scroll area (a `RoleGroup` "Release notes" and a Tab stop, so the arrow keys scroll with no link to Tab to), and Close and optional actions. `features/updates/whatsnew.go` reuses it after an update: `updates:whatsnew` fills `store.KeyWhatsNew` and the notes wait until the window is idle (no setup, account or release notes dialog, no `kit.DialogShown`) |
| `Popover` | A panel below its anchor (above where there is no room). A press outside or Escape closes it and the press goes on |
| `Menu`, `MenuItem` | The drawn dropdown and context menu (action, checkbox, radio, label, separator, sub-menu, shortcut hint, icon, destructive, disabled with a reason). Up/Down/Home/End and type-ahead skip disabled rows; Right/Left open and close sub-menus; Escape (sub-menu first), Tab and an outside press close. Opened from the keyboard it starts on the first row. The chosen row runs once the menu is gone and the focus is back, so a dialog it opens returns focus to the page. `Show` makes the panels (a `ui.Overlay`) once; open state and highlight are signals and the items are a function read as the menu opens. Menu-aim: while a sub-menu is open, a row the pointer crosses toward it takes no highlight and the sub-menu stays for `menuAimGrace` (300 ms) after the last move toward it |
| `Toaster` (`ShowToast`, `ToastSuccessf`, `ToastErrorf`, `CloseToast`, `Unavailable`) | Mounted with `ConfirmHost` by `OverlayLayer`. `ShowToast` is safe from any goroutine. An ID replaces a toast, so a held key never stacks. A "Notifications" region with polite announcements |
| `Palette` (`PaletteSource`, `PaletteSection`, `PaletteEntry`), `Keycaps`, `RankCommands`, `MatchScore` | The command palette's frame, UI only: one combobox over a grouped list (Up/Down wrap; Enter runs after the dialog closed). The commands feature supplies the sections |

**ActionRegistry and `ActionDef`** share action IDs across menus, shortcuts and the palette (`player.play-next`, `library.favorite.song`…).

- One `ActionDef` is a single action (`Target` a kind: song, album, playlist, artist, station, music-video) or a bulk one (`Target: KindSelection`, `Kinds`). Fields: `Label`, `Icon`, `Filled`, `Group` (queue, item, rating), `Order`, `Available`, `Enabled`, `DisabledReason`, `Data` (`MenuData`, loaded once per ID when the menu opens, off the main thread), `Run`. `ActionContext` carries the items, the data, `Container` and `Navigate`.
- Modules list them in `Module.Actions`; the shell registers them into `Env.Actions` (a duplicate ID panics). Kinds with no registered action get no trigger.

**`ActionMenus`** (`NewActionMenus(env.Actions, selection)`)

- **A ⋯ button implies right-click.** `Trigger(row, target, opts)` takes the element the button belongs to and wires it too: a right-click opens the same menu at the pointer; Shift+F10 or the Menu key while focus is within it opens it below, on the first entry. `row` is a list row or tile; for a page header, the box around its artwork and title. `TriggerOpts.Select` and `Index` select an item outside the selection alone first. The trailing arguments list children that take the pointer themselves (MyGo hands a right-click to the innermost interactive element). `Popup` draws the point menus, once per list or page after the rows.
- `ActionMenus.Row` wires an item that has a menu but no button; `Menu.OpenOn(row)` does the same for a `kit.Menu` ⋯ button of its own (the sidebar's pins and folders). A ⋯ button drawn any other way needs one of them.
- `access.CheckMenuWays` tests the rule: the button, a right-click at the title and at the artwork, Shift+F10 and the Menu key must each open the same menu at the pointer. Each surface that draws a ⋯ button has such a check in its package.
- A row inside a multi-selection (`SelectionScope.GroupWith`) lists the bulk actions under "<what> selected" and runs once with every item and `Container.Indices`. A list shown sorted or filtered gives `ActionContainer.Order` (row i is item `Order[i]`), so `Index` and `Indices` name places in the collection; a positional action (Remove from playlist) needs that.

### Developer actions

The `inspect` module is in every build (`app/modules.go`). It offers **Inspect** in a development build always, and in a release build only while Settings → Diagnostics → Developer tools is on (`config.Settings.DeveloperTools`, off by default). MyGo's own element inspector (F12, `mygo_noinspector`) is a different tool and stays out of release builds.

- **One action per kind** (`inspect.song`, `inspect.album`…) in the `kit.GroupDeveloper` group, the last section of every menu, so every surface with an item menu lists it with no code of its own.
- **The setting applies at once.** `Init` reads `Env.Dev || DeveloperTools`, follows `settings:changed`, and `ActionRegistry.ReplacePrefix("inspect.", …)` puts the actions in or out in one step. It is not an always-registered action that hides itself, because `ActionRegistry.Has` decides which kinds get a ⋯ button. Turning the setting off closes an open panel.
- **The panel** is a bare `kit.Dialog` in the module's `Layer` slot (`panel.go`, `views.go`, `jtree.go`, `ledger.go`, `model.go`):

  | Part | Rules |
  | --- | --- |
  | Header | Artwork, name, "Kind · subtitle", ID chips (a click copies and toasts), "Open in Apple Music" (the item's `url`, only `https://music.apple.com/`, only on a click) |
  | Tabs | Overview, Apple, Library, Add-on (`kit.Tabs`, `TabsOpts.Reasons`): a tab with nothing to show is disabled with a tooltip saying why. Overview is a ledger of the mapped item (raw milliseconds beside a duration, the stamp beside a date) or, by a switch, its JSON; Library is the SQLite row |
  | JSON views | One virtualised `ui.Outline` (`RoleTree`, arrows and Left/Right folds, first two levels open). The filter keeps rows whose key or value holds every word, with ancestors (400 matches, then "Show more"); Ctrl+F focuses it. Token colours are `tokenColour` in `views.go`, all among `theme.TextTokens` (held to 4.5:1 by `theme.Validate`), and quotes and "null" carry the type too, so colour is never the only sign |
  | Row actions | Enter copies the chosen row's value, Ctrl+Shift+C its path. Pointer-only Copy value, Copy path and Open beside a hovered row (a button inside a row is unreachable by assistive technology); the foot has the same as buttons |
  | States | Loading is the layout with flat bars; an error sits inside the tab with Retry; an empty tab says what is missing |

- **What an add-on gets** is built in Go (`InspectReport.Addon`) with the protocol's own code: the `invoke` `target` is `services.AddonTargetOf` then `invokeTarget`; a song's `now-playing` `track` is the command line's `track` mapper (`itemOf`) encoded by `cli.AddonEventData`, which `Session.pump` also uses. A station and a music video have no target and no track.
- **The data** comes from `InspectService.Inspect` (`services/inspect.go`): the mapped item the UI passes, `catalog.Catalog.Raw` (the cache's body, never a request to Apple), the library row and the add-on section. Every text passes `logging.Redact`; no request header is held.
- **The release check** is behavioural: `inspect`'s tests run a release-style Env (`Env.Dev` false) and assert Inspect is offered on a song row, album tile, station and playlist only while the setting is on.

### Lists, tiles, selection and drag

| Piece | Rules |
| --- | --- |
| `CoverGrid`, `CoverRow`, `CoverShelf`, `Shelf`, `CoverTile` | Tiles at least 160 DIPs wide, 24 across and 28 down, at an exact width (`CoverColumns`) so artwork decodes at its shown size. `CoverGrid(st, count, at, opts)` takes `count func() int` and `at(i) *CoverItem` (nil: a loading tile), both followed. A grid is a `ui.List` of rows of tiles: only the rows showing and a few beyond are made. A tile is one focusable source (click or Enter opens; Ctrl/Shift+click select; arrows move; Ctrl+A; Escape); its play button, motion cover and more button are elements beside the opener, not inside it (`DragOpts.After`), because a button or link is a leaf on the accessibility tree |
| `TrackList` (`TrackListState`, `TrackListOpts`, `TrackColumns`, `TrackSortState`) | `TrackList(st, count, at, opts)` with `count` and `at` read in bindings. Rows 44 DIP, a `ui.List`: only the rows showing and 12 beyond are made; a page scroll (`Pane`) makes at most 4,096 rows, a longer list uses `TrackListOpts.Scroll`. Sortable Title/Artist/Album (and Duration when `TrackSortState.Duration` is set; `Toggle` cycles ascending, descending, none; `Active()` and `Descending()` are followed, `Set` writes). `TrackListOpts.Rank` turns the "#" column into chart numerals (`TrackRank.Of(i)` gives a song's own chart position when the host sorts the rows). `HideUploadMark` for a list made only of uploads. One Tab stop (only the focused row is focusable); arrows, Page Up/Down, Home/End move; Enter and double-click play. `BlockTop` and `ScrollToBlock` give the album's disc index its jump |
| `Selection` (`SelectionState` is the pure model; `Rows`, `RowKeys`, `KeysOf`) | Keys survive re-sorting. A press outside clears it (an open menu, a pending `Confirm` and the list's `Hold` option keep it). `GroupWith` makes it a `SelectionScope` for `ActionMenus`. `GridNav` is the keyboard navigation of a list or grid, including focus requests that wait for a virtual row to be built |
| Drag (`DragItem`, `DragFrom`, `DragPayload`, `DropTarget`, `DropOn`, `DragActive`, `DropIndex`) | Over MyGo's value drag: a press becomes a drag after 6 DIPs (`dragDistance`) and the source stays made; a ghost card in an `Overlay` follows the pointer over a target; targets accept or decline and describe the drop (`DropOn` and `DragActive` are followed); a declining inner target lets the nearest accepting one take it; Escape cancels; the container under the pointer scrolls near its edge. One engine per process, main thread only |

### Media widgets

- **`VideoFeed`, `VideoSurface`** show the playing music video. A goroutine takes the latest picture from `video.Surface` and checks that its planes are whole (a short plane is dropped: `UpdateYUV` panics on one; memory only, never a backlog). `VideoSurface` takes it as it paints (`Feed.Poll`) and updates one bitmap in place with `Bitmap.UpdateYUV`, asking to be painted again while pictures keep coming (`AnimationFrameRate(60)`) and stopping 250 ms after the last. The poster delivers only what painting cannot: the first picture, one after a pause, and a picture of another size (the view lays the video out by `PictureSize`). The planes are BT.709 limited range, converted by the GPU. `Restart` forgets the picture so a new queue entry never shows the last one's. `HasPicture`, `PictureSize`, `Pictures` are what the view reads.
- **`GradientText`, `SweepText`** are text with a fill that sweeps along it. Each word's boxes are cut into stretches of one colour (`mediaSegments`: the fill, a soft edge of `gradientSteps` slices, then the base), each drawn once, clipped, so every pixel is painted in one colour; the fill is never drawn over text already drawn in the base. `SweepText` is the word-timed lyric line, shaped in the lyrics' language (`Lang`: Han glyphs, Korean keep-all).

  | Part | Rules |
  | --- | --- |
  | Files | `media_wordmotion.go` (the arithmetic), `media_sweep.go` (shaping and painting) |
  | Letters | Each word is split into graphemes (`firstGrapheme`), each with its box (`SelectionRects`) and glyphs (`ui.Shape`, once). Joined (right-to-left) words have one unit per box |
  | Rise and fall | A letter rises over `riseDur` (180 ms, `riseEase`) when the fill's front reaches it (`sweepWord.reach`) and falls over `fallDur` (220 ms, `fallEase`) once lit whole (`sweepWord.lit`). `sweepWord.lift` is a pure function of the clock; rest is exactly 0; the line is still from the last word's end plus `fallDur` (`SweepText.end`) |
  | Swell | A word held 1 s or more that is 2 to 7 characters long, or CJK of any length, swells instead of lifting: per-letter delay, scale, shift, float and glow; the last word of a line gets more. A swelling letter is its glyphs scaled by a `Painter.Transform` |
  | Painting | A line with no letter away from its place is painted whole, by bands (`mediaBands`, `mediaRow`); otherwise word by word, a still word as the retained layout clipped to its box |
  | Clips | A clip's edges snap to whole device pixels, so the soft edge's slices lie on a fixed grid along the word (`TestTheFillFrontMovesByPartsOfAPixel`). Never a fractional translation round a clip (it leaves seams: `paintLetter` puts `dx` in the clips' own coordinates and the glyph transform, `TestTheFillsSlicesLeaveNoSeamsInTheLetters`). Never a clip inside a scale: MyGo's GPU builder cuts a transformed clip with a CPU coverage mask uploaded each frame, so poses with a `Scale` on a line holding clips were expensive |
  | Glow | The letter's glyphs again at low alpha at 28 points (`glowTaps`) under the letter: no blur pass |
  | Reduced motion | `SweepClock.Still` paints whole with nothing lifted, swollen or glowing |
  | Frames | `Paint` returns whether anything is moving, which is when the caller asks for the next frame. `BenchmarkSweepPaint` and `TestSweepTextPaintsEveryPixelInOneColour` hold cost and correctness |

- **`EqualiserBars`** is the now-playing mark: three amber bars (bass, mids, highs; the order is the meter's in right-to-left languages too), each between a quarter and all of its height. They move only while playing, uncovered and with motion not reduced; paused they drop to stubs, covered or reduced they stand at rest height.
  - **Levels** come from `MotionPolicy.Levels(now)` (`MotionOptions.Levels`), built by `app` over the engine's `*levels.Holder` (`app.Options.Levels`) and the playback mirror (`QueueItem.PlaybackID` at `store.LivePosition`). The bars read it inside their own `Draw`: the holder's `At` takes no lock and does not allocate; levels never go through the store, services or bus (`TestEqualiserBarsFollowTheLevels` counts builds and paints).
  - **States** (`kit.Heard`): `HeardNothing` while the track loads and for `levelsGrace` (1.5 s) of playing (bars wait, low and still, and keep asking for frames); `HeardUnknown` where nothing measures what plays (bars move on their own periods); a change eases over `eqSettle`.
  - Each bar is drawn once at full height and squeezed from its foot with `Painter.Transform(ui.Scaling(1, level), …)`, since `Painter.Fill` snaps edges to whole device pixels and would step.

## Testing with `ui.Tester`

`ui.NewTester(view func(), width, height float32)` makes a view once, without a window or a display, in `go test`: `tt.Click("Save")`, `tt.Key(0, ui.KeyTab)`, `tt.Focused(…)`, `tt.Find(text-or-label)` (so every interactive element has a translated label), `tt.Hover(text)`, `tt.MoveTo(ui.Point{…})`, `tt.Advance(d)` (its clock: it runs the frames and timers due on the way, and every step that sends input adds a 16 ms frame), `tt.FrameRequested()`, `tt.SetScale`, `tt.SetDark`, `tt.SetPreferences`, `tt.Image()`.

**Patterns**

- Views take what they need from a struct, so a test builds the struct and drives `tt` against its view. `theme.Apply()` runs first (`uitest` wraps the view in it), and `theme.SetMode` picks light or dark. A test that calls `t.Parallel()` and uses a Tester or signals calls `ui.TakeTurn(t)` first.
- Off the main thread, tests give `store.Client`, `store.Bus` and `kit.ArtLoader` a Poster that queues funcs and run them on the test goroutine (`-race` is part of `tests`). Store tests move a fake clock (`Client.now`).
- A test never sleeps for the UI. It advances the tester's clock (which stands still until `Advance`; it starts at `time.Unix(1_000_000, 0)`). Goroutines are waited for: a post (`MainThread.Wait`, `Until`), a channel the fake closes, `ArtLoader.Pending()`, or a `testing/synctest` bubble with `Session.Quiesce`. Deadlines only guard against a hang (`site/src/content/docs/contributing/test-reference.md`, "Timing in tests").

**`uitest`** (`internal/ui/uitest`) wraps the tester for features. `uitest.Env(t)` (or `uitest.New(t, opts...)`, whose `Harness` also hands out the database, engine and clock) returns a `module.Env` over:

- a real `services.Core` on a temporary SQLite library seeded with the synthetic fixture (`uitest/fixture`: 24 invented albums by 12 invented artists, their songs and three playlists; never Apple's data);
- `playback/fakeengine` under the real coordinator, and an artwork cache whose HTTP serves generated covers (`fixture.CDN`);
- a Poster that queues what goroutines post until the test drains it (`Harness.Main`), and a fake clock (`Harness.Clock`).

| Helper | What it does |
| --- | --- |
| Options | `Albums(...)`, `Empty()`, `ServiceClock(now)`, `Bare()` (no services), `Dark()`. `Env` sets `MYGO_GPU=0` (the CPU renderer), English and the light theme, and restores the theme afterwards |
| `h.Tester(t, view, w, h)` | A `ui.Tester` plus `Until(what, cond)` (drains and draws frames until goroutines delivered; `HangGuard` 30 s), `Shows`, `ShowsExactly` (what `MustClick` needs), `Drain`, `Settle` |
| `uitest.Transport`, `Recorder`, `Nav`, `Harness.Play`, `PreAdded`, `NewPreAddedApple` | A recording fake of the playback commands, a playing song seeded into the mirror, and a pre-added library album with a fake Apple library that lists it as not out until `Publish` |
| `Session` | `MustClick`, `Want`, `Lacks`, `Emit`, `Hover`, `Pump` |
| `uitest.Apple(handler)` | Signs the Core in to a fake Apple Music account and serves the handler at `uitest.AppleHost`; `Harness.Opened()` lists URLs sent to `Env.OpenURL` |

**`uitest/access`** (beside `uitest` so the kit's own tests can use it) reads what assistive technology sees of a `ui.Tester` window (`access.Read`): `NoNestedControls` fails for a control inside a button or link; `TabWalk` fails for a stop not on the tree or a trap; `InOrder`, `StopLabels`, `Tree.MustFind` and `CheckMenuWays` serve repeated checks. Each feature keeps its pages' tree, Tab-order, Escape and announcement checks in `a11y_test.go` (`site/src/content/docs/contributing/accessibility.md`).

**`uitest/overlay`** asserts where one mark lies against what it sits on: `Same`, `OnArtwork`, `Inside`, `InsetBottomLeft`, `Centred`, `WholePixels`. Each overlay on artwork has a test running them at scale 1 and 2 (`site/src/content/docs/contributing/test-reference.md`, "Overlay checks").

**Golden images.** `uitest.Golden(t, tt.Image(), name)` compares with `testdata/golden/<name>.png` beside the test.

- It compares the mean colour of 8×8-pixel blocks: a block differs when a mean channel is more than 12 off; the test fails when more than 0.3% differ.
- `go test ./internal/ui/app -update` rewrites them.
- A failure saves the picture and a diff in `$SONA_TEST_ARTIFACTS/<test name>` (CI uploads it), else `t.ArtifactDir()`, via `internal/ui/uitest/artifacts`, only on failure so passing runs stay cacheable.
- Goldens are compared on Linux only (Pango shapes the text there). Elsewhere `Golden` skips after the behaviour assertions have run.
- The app's goldens are the shell with Albums, light and dark, and the marks contact sheet (`internal/ui/app/testdata/golden`).

## The development loop

`devenv shell -- dev` runs `cmd/devloop` on `./cmd/sona`; `devenv shell -- gallery` runs it on `./cmd/uigallery`.

```bash
devenv shell -- dev                # the app
devenv shell -- gallery            # the component gallery
devenv shell -- dev -- <app args>  # arguments after -- go to the app
```

The loop builds with `-tags dev,sqlite_fts5` into `bin/<name>-dev`, starts it and polls `internal/`, `cmd/`, `build/`, `go.mod` and `go.sum` every 100 ms.

- A change to a file of a package the target is made of (`go list -deps`) builds again while the old app keeps running. A build that succeeds quits the app with SIGTERM (so it saves where it was) and starts the new one with the same arguments and environment; a build that fails prints the compiler's output and leaves the app alone.
- `r` builds and restarts at once; `q` quits. The app quitting by itself ends the loop; a crash waits for the next change.
- **Speed.** The link is cgo's: `devloop` builds with `-ldflags "-w -extld=<itself>"` and answers Go's linker flag probes from a file (`os.UserCacheDir()/sona-devloop/extld`). `-ldflags ""` keeps DWARF for a debugger.
- **Restore** (`internal/ui/devstate`, `app/restore_dev.go`, dev builds only). On quit the app writes `$XDG_STATE_HOME/sona/dev-restore.json`: the route, each page's scroll offset, the flags pages registered (`devstate.Flag("queue.open", &q.open)`) and the window's size and place. A page calls `devstate.Scroll(pos)` with the `*ui.ScrollState` its container tracks. `SONA_DEV_FRESH=1` ignores the file; another program calls `devstate.SetName("<name>")` first and gets its own file.
- **Two worktrees.** `SONA_DEV_INSTANCE=<name>` (`internal/devinstance`; a production build ignores it) moves the restore file to `sona-<name>/` and appends `.instance_<name>` to the single-instance D-Bus name and the MPRIS name. Data, settings and cache are not separated: give each worktree its own XDG directories (`site/src/content/docs/contributing/build-and-run.md`, "Keep your session and library safe").
- **Live tokens and catalogues.** A dev build reads `internal/ui/theme/tokens.json` from the source tree (`SONA_SOURCE`) and watches it and `internal/ui/i18n/locales/*.po`, calling `theme.Reload` or `i18n.LoadCommunity`. The window's content is made again with them; an invalid file is logged and the old tokens stay.
- **The gallery** (`cmd/uigallery`) shows every kit component, light and dark, at 50–200 % scale, with knobs, and restarts on its section under `devloop`. A kit PR adds `cmd/uigallery/<area>.go`:

```go
func init() { register(section{name: "Tabs", build: func(g *gallery) { … }}) }
```

`g.dark` is the mode and `g.art` a `kit.ArtLoader` serving a generated cover for any `src`; `helpers.go` has `text`, `heading`, `note`, `labelled`, `knob` and `panel`.

## Conventions

- Components are methods on the feature's state struct and run once; state they share is signals (or a `store.Version`) there. Only an element a handler needs later is kept, with `.Ref`. `go tool mygo vet internal/ui` in `check` finds what the retained model makes possible to get wrong.
- Off the main thread: service calls, decoding, file I/O. Back through `store` or the Poster only.
- Logs never carry tokens or personal data; performance rules are in `AGENTS.md`, "Hard rules".

## The app shell

`internal/ui/app`. `main` builds the core, then `mygo.App.WhenReady` calls `app.New(Options{Core, Settings, Bus, Windows, Art, Log, Version, Dev, Icon})` on the main thread. `mygo.App.Run` returns when the window closes; `App.Close` releases the art loader and writes a pending window size.

### Start-up and windows

Two things exist before the core because the services keep them: the event bus (`store.NewBus`; events emitted before the window exists queue and flush in order) and the window control (`app.NewWindows`, a `services.Windows` that does nothing until `New` attaches it). `Deps.Clipboard` is `mygo.Clipboard.Write`; `Deps.OpenURL` is `mygo.Shell.OpenExternal`.

`New` builds, in order: the `Env` (bus with `Window.Update` as Poster, `store.Client`, the `Playback` mirror, `kit.ArtLoader`, `Env.Post`, and with services `Env.Queue` and the one `Env.ItemStates`); the modules of `modules.go`; the router and shortcut dispatcher; and the main window (size and maximised state from `config.Settings.Window`, 940×600 minimum, title "Sona"; the inspector opens only in a dev build with `SONA_INSPECTOR=1`). Then, on the main thread, it follows the settings (theme mode, reduce effects, language), seeds the mirror from `PlaybackService.State` and `Queue`, and runs every module's `Init`.

| Part | Rules |
| --- | --- |
| Layout | Sidebar (232 DIP, `surface`: the mark, primary links, a scrolling middle with the library links and modules' `SidebarSection`s, footer links), a 1 DIP `line`, then the main column: the top bar (48 DIP: back and forward, `TopBarSearch`, the `TopBarNotices` bell, the `TopBarAccount` avatar) over the page row (the routed page on `ground`, the `Aside`s, each open `Overlay`). The page stays built, hidden, under an overlay, so it keeps its scroll. `Bottom` slots run across the window; a `Layer` is drawn over everything. A page owns its scroll container |
| Page changes | Fade (`ui.TransitionFade`, 150 ms). MyGo's default slides a page nested in the one before by path, and For you is `/`, which every path nests in |
| Links | `ButtonBase` with the link role, active on their page and below unless `Exact` |
| Motion | `Env.Motion` is built over the motion cache, the live Motion artwork setting, `MotionService.Power` and the art loader. Window show, restore, hide and minimise call `SetVisible`. The shell holds one `Cover()` while a `Layer` or `Overlay` is open or a `kit.Dialog` is (`kit.DialogShown()`, followed), so videos under a modal pause. `MotionService.Report` gets `Env.Motion.Report()` from three seconds after first frame (building it starts the decoder probe, which must not compete with first paint) |
| First paint | The first frame calls `SystemService.FirstPaint()` once, off the main thread: logs `startup: first paint` and opens the network gate |
| Language | The Language setting (else the system's languages, the first Apple covers to `SelectableShare`) is looked up with `TranslationsService.Apple` off the main thread and shown through the Poster. A new `EventAppleTranslations` or a changed setting chooses again |
| Look | The window's content is made again (`App.remade`) when `theme.CurrentLook()` or the language changes: colours, type and strings are plain values read as elements are made. What follows signals (the route, open layers, the motion policy, the menu bar) is watched once for the window, so a remake loses no state. The old content goes before the new is made, so state bound to one element never meets two |
| Window size | `observeWindow` takes the size only while neither maximised nor full screen; a change is written to `Settings.Window` half a second after it stops, and on close. Wayland gives no position |
| System now playing | MPRIS is Go's only player on Linux, so MyGo's now playing stays unlinked. On macOS and Windows `internal/nowplaying` drives `mygo.NowPlaying` (wired in `cmd/sona/nowplaying_desktop.go`) |
| Status banner (`banner.go`) | One `RoleStatus` line under the top bar: keyring waiting or unavailable (`account.KeyringRetry`), a token Apple stopped accepting, Apple refusing Sona, offline |

**Windows and the tray** (`windows.go`, `tray.go`, `shell.go`)

- `Windows` runs every call on the main thread (`mygo.RunOnMain`).
- Closing the main window or the mini player (`OnClose`) hides it and keeps playing when there is a tray and Settings → General says "background"; otherwise, and always without a tray, it quits. `Windows.Quit` (tray, MPRIS Quit) and any app quit (Cmd+Q, SIGTERM, the session ending: `CloseEvent.Quitting`) let every window close.
- `ShowMain` (tray, MPRIS Raise, a second launch, the Dock icon) hides the mini player and shows, restores and focuses the main window.
- The mini player (`Slots.Mini`, the first module's) is a 420×132 DIP frameless, fixed-size, always-on-top window, made on first use and then hidden, never destroyed. `ToggleMini` shows it in the main window's place.
- `Options.Hidden` (`--hidden`) creates the window hidden when there is a tray. The network opens at once; motion and `Env.Window.Focused` start off.
- The tray (`mygo.NewTray`, made before the window; libayatana-appindicator3 on Linux) lists the song, Play or Pause, Next, Previous, private listening, Show Sona, Mini Player, Quit Sona, and is rewritten on `playback:state`, `private:changed`, the mini player's state and the language. Items are title case on macOS and sentence case elsewhere: `trayState.titleCase` picks between two catalogue messages, so neither is derived from the other. A primary click shows Sona. `Windows.HasTray` is `Capabilities.Tray`; MyGo reports a tray whenever libayatana-appindicator3 loads, so on GNOME without the AppIndicator extension a `--hidden` start stays invisible until a relaunch or MPRIS Raise.

**Title bar.** `windowchrome.Platform.Resolve` of the Title bar setting picks, as the window is created:

| Setting | Result |
| --- | --- |
| macOS | Buttons inset (`TitleBarHidden` with `TrafficLightPosition`, centred on the 48 DIP top bar) |
| `sona` | A hidden title bar with MyGo's window buttons in the desktop's layout (`TitleBarHeight` 48) |
| `sona-no-buttons` | The same with `HideWindowButtons` |
| `desktop` | The desktop's own |

"Automatic" is the desktop's own on tiling compositors, unknown desktops and KDE Plasma under Wayland (KWin decorates a window whose title bar is hidden). With a hidden title bar the top bar and sidebar header drag the window (`DragWindow`) and keep the room the window's `TitleBar()` reports for the buttons, swapped by direction; the video view's header does the same. The mini player's Close goes on the side `gtk-decoration-layout` puts it (`cmd/sona/gtklayout_linux.go`).

### Window materials

macOS and Windows 11 have one, behind the sidebar alone (`docs/design.md`, "Window material (macOS, Windows 11)"). `material_darwin.go`, `material_windows.go` and `material_other.go` (Linux) are the seam; `material.go` is the rest.

| Part | Rules |
| --- | --- |
| The window | `windowMaterial` is the main window's `WindowOptions.Vibrancy`: `VibrancyGlass` (Liquid Glass) from macOS 26 (`kern.osproductversion`), `VibrancySidebar` before; `VibrancyMica` from Windows 11 22H2 (`RtlGetVersion`, build 22621), `VibrancyNone` before it and on Linux. The OS composites it; Sona draws no blur. On Windows MyGo makes a window with a material without a redirection bitmap |
| The view | Where the window shows it (`Vibrancy()`) the root is transparent, the main column draws `ground`, the sidebar draws `surface` at the tint's opacity. Elsewhere the root draws `ground` and the sidebar is solid |
| The tint | `sidebarTint` is the least opacity, in 5% steps, at which `ink`, `ink-muted` and `ink-faint` keep `theme.TextFloor` over every sample of the material (`materialSamples`: `glassSamples`, `micaSamples`, measured over black, white, grey and saturated desktops, light and dark, active and inactive). `App.tintFor` recomputes it only when the tokens change; a tint of 1 is a solid sidebar |
| Off | `followMaterial` sets the material to none (`Window.SetVibrancy`) while Reduce effects is on, the desktop asks for Reduce Transparency (Windows: Transparency effects off), or the theme needs a tint of 1: a hidden material is still composited |
| Appearance | `followAppearance` sets `mygo.Theme.SetSource` to the polarity `theme.Fixed` reports, else the system's, so the material and window buttons are drawn light or dark as Sona is. Runs only in the app (`Options.windowed`) where the window has a material |
| Tests | `material_test.go` drives the Tester's `SetVibrancy` and `SetPreferences` over the Mac's sidebar material and over Mica: the sidebar lets the material through while the page stays opaque, and is opaque with Reduce Transparency and Reduce effects. Goldens are Linux's, with no material |

### Routes, links and history

- **Routes.** Every module's `Routes` are matched in registration order by one `ui.Router.View`. A path nothing matches replaces itself with the start page.
- **Pages left are not kept.** `Router.MaxKeepAlive` is -1, so a page's queries are not read while it is hidden: Back and Forward make it anew. Its scroll and view state come back from `kit.PageMemory` (32 locations), and the control marked with `keepfocus.Mark` that had the focus last takes it again (`keepfocus.Restore`, only for Back and Forward, which `beforeNavigate` notes; a page reached by a link starts afresh). `keepfocus` remembers the last 32 pages by path, so two entries of the same page in the history share it.
- **Start page**, in order: `Options.StartPath`; `Desktop.StartPage` when a module registered that route; the first of `config.StartPages` (Home `/` first) a module registered; else the first sidebar link. The window opens on `Desktop.LastRoute` instead when `Desktop.ResumeLastRoute` is on and a module still shows it. At a first start (`Options.FirstRun`) it opens on `/welcome`, which opens first-run setup and replaces itself with the start page.
- **Route memory.** A route that stays a second (`routeSaveDelay`, on the frame clock) goes to `DesktopService.SetLastRoute`, kept only while resuming is on. `/welcome` is never kept.
- **Deep links.** `services.EventAppOpen` comes from the command line, a second launch, and on macOS `mygo.App.OnOpenURL` (registered only in `cmd/sona/openurl_darwin.go`: MyGo's launch-argument scan would deliver each launch link twice on Linux and Windows). The event pushes the `routeForOpen` route (album, a song within its album `?song=`, song, artist, playlist, music video, station, curator) when a module shows it, and is ignored otherwise.
- **History gestures** are MyGo's router's: the top bar's buttons, Alt+Left and Alt+Right (Cmd+[ and Cmd+] on macOS), `KeyBack` and `KeyForward` (side mouse buttons, and on macOS the swipe MyGo reports). The router takes the keys with focus anywhere, in a text field too, and they do nothing behind a modal dialog or layer. While a module `Overlay` (Now Playing) is open, a change of location (the query too) closes it first (`Overlay.Close`, from `Router.BeforeNavigate`); going to the page shown leaves it open.
- **`kit.Swipe`** (attached to the root with `Swipe.Attach`, macOS only, only while the system setting lets a two-finger scroll swipe; read from the `AppleEnableSwipeNavigateWithScrolls` default off the main thread at start and on each focus: `refreshSwipe`). A precise scroll that travels 12 DIPs and then at least twice as far sideways as vertically is a swipe: back or forward after 120 DIPs, one page per gesture. A gesture runs from the fingers touching to their lifting (`ui.ScrollEvent.Phase`: `ScrollBegan` to `ScrollEnded` or `ScrollCanceled`); momentum never counts but stays the swipe's, and a precise scroll with no phase is left to what scrolls. MyGo turns a swipe into `KeyBack` or `KeyForward` itself only at the lift and only where nothing took it sideways, so the swipe taking it first is what goes a page as the fingers travel and mirrors it right to left. A gesture that begins over a container that scrolls sideways and can scroll that way is the container's (`kit.ScrollSideways`, which a shelf wider than its box must use instead of `ui.ScrollHorizontal`).
- **MyGo limits this works around:** no `isDirectionInvertedFromDevice` (right for "Natural scrolling", swapped with it off); there is no API for the system's swipe-gesture choice (read from the defaults).

### Shortcuts and the macOS menu bar

**Dispatch**

- One dispatcher makes a `ui.Shortcut` for every chord bound (`dispatcher.attach`, made again when the bindings change), with the user's `config.Settings.Shortcuts` over the defaults, and runs the first shortcut bound to a pressed chord whose `When` holds. An `Unavailable` one takes the key, toasts and announces why. MyGo gives a focused text input the keys it types, and a focused button or slider Enter, Space and the arrows, first.
- Each nav link gets `nav.<path>` (`nav.library.albums`): Ctrl+1…9 by position in the primary section, Alt+1…9 in the library's, unless the item names `Keys`. A link whose `Visible` is false is not in the menu and its shortcut is not allowed. The shell's own is `shell.sidebar` (Ctrl+B).
- Back and forward are MyGo's, not shortcuts of ours. A key held down sends auto-repeat presses (`c.ShortcutRepeated()`, `Tester.KeyRepeat`): the dispatcher runs a shortcut for them only when it has `Shortcut.Repeat` (seek, volume, lyrics timing), so holding Space, M or S does not toggle again and again. The video view's own keys do the same (Left and Right seek on repeat; Space, K, F, M and Escape take the press alone).
- The dispatcher rebinds on every `settings:changed` (`dispatcher.rebind`): a saved binding applies at once. `Env.Shortcuts()` lists every registered shortcut as a `module.BoundShortcut` in registration order (Settings → Shortcuts and Find a setting read it). Settings → Shortcuts refuses the router's own back and forward keys (`routerChord`) with a reason, as it refuses Tab.

**macOS keys**

- A focused text field takes Ctrl+B/F/P/N/H/D/A/E/K itself (AppKit's emacs bindings), so default chords written `Ctrl+X` are bound as `Meta+X` (Command) by `platformKeys`, applied to the registered defaults only; a binding the user saved is kept as written.
- A few commands whose keys are lone letters gain a Command chord on macOS only (`macKeys` in `shortcuts.go`): shuffle, repeat, Now Playing, Lyrics, Queue.

**The macOS menu bar** (`menubar.go`; Linux and Windows draw none). `buildMenuBar` is a pure function from `menuInput` (`Env.Shortcuts()`, the sidebar's pages, what plays, private listening, history, and the sidebar, mini player and full screen state) to a tree of `menuEntry`.

| Menu | Items |
| --- | --- |
| Sona | About, Check for Updates…, Settings…, Account Settings…, Services, Hide, Hide Others, Show All, Quit |
| File | New Playlist, Open Link from Clipboard…, Close Window |
| Edit | The edit roles, and Find…, which focuses the search field |
| View | The sidebar, Now Playing, Lyrics, Queue, Video, full screen |
| Go | Back and Forward, the sidebar's pages in order (each with its key now), the Library pages in a submenu |
| Controls | Play or pause, next, previous, skip, favourite, shuffle, repeat, volume, mute, Private Listening, Sleep Timer |
| Window | Minimize, Zoom, Mini Player, Equaliser, Sona, Bring All to Front, the window list |
| Help | Keyboard Shortcuts, Command Palette, Report a Bug… (opens Settings → Diagnostics) |

- `TestEveryShortcutIsInTheMenuBarOrLeftOutOnPurpose` fails when a module registers a shortcut that is in no menu and not on its short list of a page's own keys.
- An item runs the shortcut's own `Run` and is disabled while its `When` does not hold or it is `Unavailable`; it takes its key equivalent from the keys bound now. A menu takes its key before the window sees it, so a shown key runs once, by the menu.
- Text fields are MyGo's, not AppKit's, so only a Command chord that no text field edits with is a key equivalent (`macAccelerator`). A lone key, Shift or Option with one, and Command with an arrow, Home, End, Page Up or Down, Backspace or Delete stay the dispatcher's and show no key. Back and Forward show the router's keys and are not listed in Settings → Shortcuts.
- Labels go through `i18n.T`. `menuBar` writes the model into MyGo's menus (`App.SetMenu`) and, on a change of the mirror, private listening, bindings, language, mini player, sidebar, full screen or history, writes only what differs.

## Features

Each feature is a package under `internal/ui/features` with one `modules.go` line.

### The player bar (`features/player`)

The `Bottom` slot: the transport deck of `docs/design.md` (Shell). It draws `store.Playback`.

| Piece | File/type | Rule |
| --- | --- | --- |
| Seek strip | `seekStrip`, `ui.SliderBase` | Along the bar's top edge, out of the flow; a live station has a plain `line` instead |
| Title line | `kit.Artwork` cover | artist · album, independent links when ported; album links to `/album/{id}` without the song marked. Also live marker, sign-in/Widevine/error notices, "Preview" mark |
| Spatial tag (Dolby's double-D) | `kit.SpatialMark` | While `PlaybackState.Spatial`; clipped wrapper that shrinks first. `SpatialMiss` shows `kit.SpatialMissNote` in Now Playing only |
| Transport | `prevButton`, `playButton`, `nextButton` (`bar.go`) | Then volume in `volumeControls` (out of the flow at the right edge); `kit.VolumeWheel` over the mute+slider row. The mini player has no volume |
| Sleep timer | `sleep_timer.go` | 15/30/45/60/120 min, end of song or queue (`PlaybackService.SetSleep`); the timer is Go's (`PlaybackState.Sleep`) |
| Rating | `rating_buttons.go`, `kit.RatingButtons` | Favourite (and Suggest Less outside the compact bar) via `Env.ItemStates`, optimistic then Go's answer. Nothing for live radio, music videos, non-Apple-Music songs |
| Announcer | `kit.TrackAnnouncer` | Once per new track, and once per track and code when it cannot play; never play/pause. Bar and mini player each hold one |

**Rules**

- Tab order is build order (out-of-flow after flow): Repeat, Seek, right group. The seek bar has `ZIndex(1)` so it takes the pointer along its whole width (`TestTheSeekBarTakesThePointerAlongTheWholeTopEdge`).
- Position follows the snapshot, not the clock: `kit.SeekDrag` moves fill and thumb with the clock inside the slider's `Draw` (no build) and binds the times to `Pos()`, which moves each second while playing. The commit runs once, on release or a key change, so a drag seeks once.
- Commands are goroutines over `services.PlaybackService` (via the `transport` interface tests fake); failures toast through `Env.Post`, worded by `i18n.ErrorText`. Controls the snapshot's `Controls` marks inapplicable are disabled with the reason in the tooltip.
- `store.Playback.Unmuted()` is the volume an unmute returns to (`SetUnmuted`; `DefaultUnmuted` 0.8), shared by the mute button, M and the video view.

Shortcuts: `player.toggle` Space; `player.next`/`player.previous` Ctrl+Right/Left; `player.seek-forward`/`player.seek-back` Shift+Right/Left (10 s); `player.volume-up`/`player.volume-down` Ctrl+Up/Down; `player.mute` M; `player.shuffle` S; `player.repeat` R.

**Queue panel** (`queue_*.go`, `Slots.Aside`; beside the page while `view.queueOpen` and Now Playing is closed; Escape returns focus to the bar's Queue button)

- Lines are `queueLines` (`queue_logic.go`) with their own height and offset (binary search, `queueGeom.lineAt`): "Now playing", "Next" (user's songs), then the station's or AutoPlay's rows. Groups are separate lists (`queueGeom.groupOf`); a row changing group is rebuilt so focus is handed on.
- One Tab stop: arrows/Home/End, Enter plays, Delete removes, Alt+Up/Down move, Menu key and Shift+F10 open the menu. Rows drag by grip; the panel is a drop target (`kit.DropOn`).
- Every change goes through `Env.Queue` (`kit.QueueCommands`), the one place that asks before replacing a long queue.

**Playing item's menu** (`playing_menu.go`, `kit.PlayingTarget`/`PlayingItem`)

- Right-click, Shift+F10 and the Menu key on the bar's cover/title/artist, Now Playing's cover, copy and links, and the mini player's cover/title open the same menu a row of that song opens (`kit.ActionMenus` over `Env.Actions`), by kind, without container actions. Now Playing adds a "More for <title>" button (`RoleMenuButton`); the bar has none.
- One `ActionMenus` per surface, one `Popup` per page. MyGo gives a right-click to the innermost interactive element, so clickable children (`ui.Link`s, `outLink`s, the cover button) call `Row` themselves. `ActionMenus.Navigate` closes Now Playing before a page opens; `ActionMenus.Before` lets the mini player bring the main window back before any non-queue action.
- The mini player's window is its drag handle: cover and title take only the secondary press (an `OnPointer` that ignores the primary one, which would stop the drag); keyboard via Shift+F10 / Menu key on the root.

### Now Playing and lyrics (`features/player`, `lyricsync`)

Now Playing is the player's `Overlay` slot, open while `view.overlay` is `overlayNowPlaying` (`view.go`: overlay, pane, queue beside the page, `fromRoom`). Full-Screen Lyrics are its `Layer`, open (`LayerOpen`) as `overlayRoom` with a song that has lyrics; the window behind is inert. Both are built only while open and close when the queue is cleared.

Keys: `L` Lyrics (hidden while a music video plays), `N` Now Playing, `V` the video view (`Env.Video`), `Shift+L` Full-Screen Lyrics, `[` `]` `\` timing; Escape (scope `now-playing`) steps room to Now Playing to the page.

| Piece | File/type | Rule |
| --- | --- | --- |
| Layout | `measureLayout`, `nowPlayingLayoutFor` | Follows the view's own last-drawn box, not the window (`TestNowPlayingLayoutFollowsItsBoxNotTheWindow`). Under 880 DIP stacked; else sleeve column beside the pane, cover sized by the smaller of a width and a height class. Body centred beyond `maxBodyWidth` |
| Cover | `kit.MotionCover`, `kit.Backdrop` | One rendition at `maxCover`, `Overlay` set; motion only when `Env.Motion` allows and the album has some (`MotionService.Album`, cached an hour, never asked while motion is off). Music video: 16:9 `FluidArtwork`; local broadcaster: art of the song on air |
| Content | `nowplaying*.go` | Song copy, live station lines (`["radio","station",id]`), broadcaster block, Favourite/Suggest Less (the `rating` hook), "View credits", artist/album links (only where `Env.HasRoute`) |
| Tabs | `ui.TabsBase` | A station, music video or non-catalogue song has only Up next, whose body is the queue list (the `queueView` hook the queue code sets) |
| Lyrics data | `store.UseLyrics`, `store.LyricsSource`, `store.KeyLyrics` | Cache shared with the song page, never stale (a provider change invalidates the prefix). `not_found` is cached as empty lyrics |
| View choices | `config.Settings.LyricsView` | Read via `store.UseSettings`, saved by `SystemService.SetLyricsView` off the main thread. The timing offset is in memory per song, shared by all windows (`lyricsync.Session`) |
| Timing logic | `internal/ui/lyricsync` | Pure, with tests, no UI (the mini player uses it): sung line, rests, verses, gaps (`Gaps`, `GapFill`), duet voices, word progress, `NextChange`, `Shown` |

**The sheet** (`lyrics_sheet.go`, a `ui.Scroll` of verses)

- A synced line is a button that seeks to its begin plus the offset (one Tab stop; Up/Down/Home/End); a plain line is a paragraph. Rebuilt only when the sung line changes (`c.After`).
- Words are `kit.SweepText` shaped once per line and width, painted from the clock by `sweepDraw` (shared with Full-Screen Lyrics); frames are requested only while a word moves, else `Painter.After` sleeps until `nextSweepEdge`. Reduced motion: each word lights whole, nothing lifts (`SweepClock.Still`).
- An instrumental gap (`lyricsync.Gaps`, 5 s or more) is three dots (`lyricGap`) first in the next verse, painted by `gapDraw` (`GapFill`, `gapPose`) with no build; frames (`kit.AmbientFrames`, at most 60/s) only while the gap runs and a song plays. A passed gap keeps its row so the sheet doesn't move. Fill paints at the display rate where `Painter.Accelerated()`, else 30/s (`AnimationFrameRate(30)`).
- `lyricsSheet.follow` keeps the sung line at `readAt` (a third) down: it poses nearby lines by the scroll's shortfall (`off`, `cascadeAnim`) so they glide in paint-only frames, then the scroll takes the place once at rest (`cascadeSettle`, via `c.DisableAnimations`). The first line, jumps over `cutLines` (6) or `cutFar`, resize and reduced motion jump at once; a user scroll or arrow key holds still for 4 s.

**Full-Screen Lyrics** (`nowplaying_room.go`, `lyrics_stage.go`; identifiers keep the room name: `overlayRoom`, `roomLayer`, shortcut `player.lyrics-room`, which a saved binding may use; look in `docs/design.md`, "Full-Screen Lyrics")

| Piece | Rule |
| --- | --- |
| Stage (`stage`) | One song's state: `lyricsModel` (shared with the sheet), shaped lines (`stageBlock`, `stageLineDIP`, `stageLadder`), idle clock. A new song gets a new stage |
| Column | Lazy: line tops accumulate from the first shaped (`reach`); seeks back up to `stageCut` add lines in front, larger seeks restart (a cut). A line after a gap keeps room for the dots (`stageBlock.above`) |
| Cascade | The sung line and `stageBuild` (6) lines each side are absolute children of one container keyed by the song; each is posed (`AnimatePose`: `stagePose` fade by rank, never a `Scale`, see "No clip inside a scale"; shift to 45% of the height) and animated with the `climb` token after its rank's delay (`cascadeDelay`, `cascadeAnim`, `lyrics_cascade.go`; trailing lines wait `cascadeStep` 60 ms a place up to `cascadeSteps` 4; shared with the sheet). Built when the sung line changes, never per frame. Reduced motion or a cut: `c.DisableAnimations`. The container's `Transition` is the song change |
| Wash | `kit.Backdrop` with the dark scrim, drifting (`drift`) while `MotionPolicy.Ambient`; built in `theme.Scope` over the dark tokens |
| Strip | Only while shown (idle clock: pointer or key within 3 s, or not playing); room for the right controls kept from `nowPlayingState.stripToolsW`. Transport is the bar's own; the scrubber is `seekPad.slider` (`bar.go`) with the stage's own `seekPad` (`player.stageSeek`) so two drags can't meet. Keys are `lyrics-room` shortcuts (`stageShortcuts`): ↑↓ line, ←→ 5 s, Home; Space, Escape, Shift+L are the player's |
| Window | `Env.Window.SetFullScreen` (leaves only if it entered); `Env.Window.KeepScreenOn` (`Power.KeepAwake`, `display` true, bound in the shell's `followWindow`) while open and playing, as the suspend inhibitor doesn't cover the display. Each view holds under its own name (`lyrics-room`, `replay-reel`); the shell releases all on quit (`ReleaseScreen`) |

**Focus on close**

- The bar's cover, Lyrics and Show video buttons are openers (`view.opening`, `ui.Element`s kept with `Ref` in `bar.go`); closing Now Playing returns focus to the opener if focus was inside. `returnFocus` withdraws its request a frame later so a gone control never takes focus. A key-opened view leaves focus with the page.
- Full-Screen Lyrics close into Now Playing's Full screen button; the queue returns to the bar's Queue button. The video view's opener is `store.VideoView`'s: Play controls keep their element (`kit.CoverPlay.RunFrom(opener)`, `kit.PlayButtonsOpts.Ref`, `kit.ItemPlayers.PlayItemFrom`/`PlayVideoFrom`, `RegisterVideo`) and the view calls `OpenFrom` with it.

### The mini player (`features/miniplayer`)

`Slots.Mini` is the whole content of the shell's second window (frameless, always on top, created hidden on first use); the root is its handle (`DragWindow`) over the cover's `kit.Backdrop`.

| Piece | Rule |
| --- | --- |
| Layout | Cover full height at the leading edge; title, artist, third line, foot row (time left or Live; Previous, Play/Pause, Next with `kit.ControlUnavailable` reasons). A hairline seek slider along the foot (local `ui.SliderBase`, the kit slider's label, keys and commit-once); none for a live station |
| State | Mirrors `store.Playback`, commands through `PlaybackService` off the main thread, own `kit.TrackAnnouncer` (the bar isn't built while hidden) |
| Third line | In order: the notice (a failed command replaces it for four seconds, announced once; no toasts here; a sign-in failure says to sign in to Apple Music in Sona); the sung line (`lyricsync` `SungLine`, words lit whole in amber, two lines at most, timer-woken; offset shared with Now Playing); else what needs the user or what plays |
| Module | Adds the bar's Mini player button (`Env.PlayerControls`, order 30; `DesktopService.ToggleMiniPlayer`) and `miniplayer.toggle` (Ctrl+Shift+M, "Show the mini player", View). Window calls have no error to return, so a panic is the failure |

### The notification centre (`features/notifications`)

The bell in the top bar and its panel (`docs/design.md`, "Notification centre"); it owns `TopBarNotices`.

| Source | Rule |
| --- | --- |
| Entries Go keeps (`NotificationsService`, table `notifications`) | Due release reminders, new releases from the artist tracker, an add-on switched off after crashing. `notifications:changed` feeds query `["notifications"]` (never stale); the module words each kind (`words`). Opening calls `MarkRead` off the main thread and keeps formerly unread IDs (`fresh`) marked until close. Choosing one emits `app:open` with its `OpenTarget` (shell `routeForOpen`, incl. `OpenSettings`) and closes the panel. Remove `Dismiss`, Clear all `Clear`; failures toast |
| Activities (`Slots.Activity`, in module order: library sync, add-ons, updates, Widevine) | The bell follows each `Status()` (store reads only, in a memo) for its dot (`News` ink, `Alert` danger) and bar (first `Busy` one's `Progress`, its `Label` in the bell's name); the panel makes each `Build` while `Shown`, then each `Foot`, with `kit.ActivityRow` |

The panel is `kit.Popover` with `End`; it closes on Escape, a press outside, the bell, or when the page changes under it. Tests: `notifications_test.go`, goldens `panel-light`, `panel-dark`.

### Account side: private listening, Widevine, updates, reminders and motion

Five modules whose state others read through shared parts, so the account menu, Settings, setup, the bar and the album page never import the five packages:

- `store`: `UsePrivate`, `UseCDM`, `UseUpdates`, `UseReminders` (queries `private`, `cdm`, `updates`, `reminders`; never stale, kept current by the owning module's events), `PrivateForced`, `CDMProgress`, `CDMCanRetry`, `ReminderFor`. `Peek` reads without fetching; `SetIfEmpty` writes a snapshot only while nothing newer is there.
- `i18n`: `CDMProblem`, `CDMFailedState` (codes of `internal/playback/cdm`), `FormatPercent`. `kit`: `SetPrivate`, `RetryCDM`, `SetReminder`, `RemindButton` (service call off the main thread; a failure toasts, worded by the error code).

| Module | Rules |
| --- | --- |
| Private (`features/private`) | `private:changed` fills the mirror; a snapshot only while empty. The bar pill (in `Env.PlayerControls`) is a ghost toggle: off a muted glyph, on a dashed `control-line` chip with "Private" in ink, never amber (word from 1100 DIP, "Private (development build)" from 1280). Forced by `SONA_PRIVATE=1` or state unknown: focusable, inert, tooltip says why. `private.toggle` (playback group, no keys, bindable) is unavailable until Go reports and while forced |
| CDM (`features/cdm`) | `cdm:status` fills the mirror and refreshes the `diagnostics` queries only when state, version or code changed, not on progress. `Env.PlayerNotice` shows downloading (`kit.ProgressBar`, percent), failed (`danger` dot, "Retry in Settings", or "Songs can't play on this computer"), ready; the Settings → Playback link only once that route exists (`Env.HasRoute`). `Activity`: first download (not a background update) busy row; failure alert row with Try again where `store.CDMCanRetry`; no dot where Google has no CDM |
| Updates (`features/updates`) | `Activity` only while `UpdateStatus.Notify()`: "Sona {latest} is available" (ink dot). Where `UpdateStatus.SelfUpdate` (macOS Apple silicon, Windows x64): "Install and restart" (`UpdatesService.Install`) and "View release"; elsewhere "View" (`UpdatesService.OpenRelease`). With `UpdateStatus.Notes`, "What's new" opens the dialog. `updates:available`/`updates:install` write the query. After `UpdateStatus.InstallError` the row is an alert with "Try again" beside "View release" (cause in the Diagnostics bundle's Updates section). Settings → General → Updates words `UpdateStatus.Disabled` and has the Test versions switch (`updates.prereleases`). Linux packages and AppImages update through their own tools (`docs/architecture.md`, "Updates") |
| Release notes (`notes.go`) | The module's `Layer` (no `LayerOpen`) builds `kit.ReleaseNotes` while `Surfaces.ReleaseNotesOpen` and `UpdateStatus.Available` (Settings can open it for a version the notice holds back). Self-updating: "View release" and "Install and restart" ("Try again" after a failure), closing as the install starts; elsewhere "View release" alone. It follows the status; links open via `Env.OpenURL`, a failure toasts |
| Rate limit | A check stopped by GitHub's limit (`UpdateStatus.Error` `rate_limited`, `RetryAt`) is worded by `i18n.RateLimitText` / `i18n.ErrorMessage` (time in the shown language's clock, the computer's time zone) in the verdict, Check now's line and the menu toast; the notice row appears only for a found update |
| Reminders (`features/reminders`) | `reminders:changed` writes the list. Album action `reminders.toggle` (item group, order 25): "Remind me on {date}" / "Turn off reminder for {date}" (`i18n.ShortReleaseDate` of `Album.ReleaseAt`); listed for upcoming albums with a full date and catalogue ID, greyed until the list has loaded. A due reminder is a notification-centre entry ("Out now · {artist}" is also the desktop notification body when Settings → General asks). The album page's `kit.RemindButton` uses the same `kit.SetReminder` |

**Add-ons** (`features/addons`; site/src/content/docs/reference/addons.md). Settings → Add-ons belongs to the settings feature; the two never import each other. It reads `AddonsService.Contributions` off the main thread at start, on `addons:changed` and on language change (one read at a time).

| Piece | Rule |
| --- | --- |
| Item actions | `ActionRegistry.ReplacePrefix("addon.", …)` swaps all at once; `kit.GroupAddon` (after Sona's, before the developer's); "{label} · {add-on name}"; one registration per kind, `<action id>/<kind>` |
| Text and links | Labels cleaned again (control and bidi characters out, at most 60 bytes). `cli.SafeLink` checked on arrival and on click; "Open {host}"; nothing opens before the click |
| Invocation | Never on the main thread; the same action while running does nothing; the answer is a toast titled with the add-on's name, at most one a second per add-on, fixed ID |
| Notification centre | `Activity` lists add-ons awaiting approval (ink dot) or unable to run (`no_sandbox`, `invalid`: danger dot) with Review → Settings → Add-ons (`AddonsService.List` at start and each `addons:changed`). A crash-disabled add-on is an entry Go posts (`NoticeAddonOff`), not a row |
| `sona addons dev` | `addons:dev-ask` opens a `kit.Confirm` (name, folder, permissions); `AnswerDev` carries the answer; a question of the person's own is never replaced (the answer is no); `addons:dev-ask-end` closes the dialog if still shown |
| Settings → Add-ons (`features/settings/addons.go`, section `addons`) | "Sona's Own" (bundled, no switch) and "Installed". A row (`addonEntry`) is a `ui.RoleDisclosure` named by the add-on, state words from `addonState`, one open at a time (`addonsUI.open`). Turning on opens an approval panel: "Turn on" enables with exactly the listed permissions, Cancel/Escape do nothing; turning off calls `Disable` at once. A secret is never sent to the window ("Saved", Remove). Every button carries the add-on's name. Queries `["addons","list"]`, `["addons","rows"]`, fresh 2 s. Goldens `settings-addons-light`, `-dark`, `settings-addons-approval-light` |

**Motion** has no feature package: `kit.MotionPolicy` (`Env.Motion`: the setting, Keep motion on battery, Reduce effects, reduced motion, `power:changed`, the decoder probe) and the app's motion code, whose `Report()` feeds the bug-report bundle (`MotionService.Report`). Settings → Diagnostics builds its motion group from `Report()` only once `MotionPolicy.Probed()` is true (an empty codec before the probe would read as "cannot decode"). Power, download and cache rows come from `MotionService.Status()`; the real source is always shown; the "Keep motion on battery" row and the Power/verdict wording come from `Report().KeepOnBattery`.

### Music videos (`features/video`)

`/music-video/{id}` and the video view.

| Piece | Rule |
| --- | --- |
| Page (`VideoPage`) | Skeleton, then a 16:9 lead stage at column width (clamped 360–640 high; past that the whole picture is centred on `surface`, never cropped; `kit.Artwork` at its exact whole-DIP box). Caption row: title, artist links, "Music video · year · duration · genre" with Explicit/4K/HDR tags; actions: Play where `Capabilities.Playback.Video`, Watch in Apple Music, Play the song, item menu. Below: SD note, Notes, "More by {artist}" (See all only with an artist ID and a registered `/artist/{id}/view/music-videos`), "More like this", release date |
| Data | `store.Use` over `CatalogService.MusicVideo`, key `["catalog","music-video",id]` (shared with the view's "Watch in Apple Music"). Links go only to registered pages (`Env.HasRoute`) |
| View | A `Layer`, open while `Env.Video.IsOpen()` and a music video is the playing item. Pictures come from `video.Surface` (fed by the CDM host child) via `store.VideoView.Frames()` (a `media.FrameSource`) into a `kit.VideoFeed` started on open and stopped (forgetting the picture) on close; a new queue entry restarts it. Only the latest picture is held, in memory, never on disk |
| Layout | Stage letterboxes the picture on black at its own shape (16:9 with the cover as poster before the first); a top strip holds only Full screen and Close. Foot: seek bar, then caption (title with SD mark, a link that closes the view; artist link; "Loading the video…", "Buffering…"), Previous/play-pause/Next in the exact middle, volume at the right; Tab follows that order |
| Failure | Where the platform can't play videos or playback failed, the picture's place says why with Watch in Apple Music, and Try again unless Apple's own refusal (HD only, licence) makes it pointless |

**Keys** belong to the view while focus is in it (it takes focus on open; the window behind is inert). They are element shortcuts, delivered before the window's, so the player's Space and M don't also run; a focused button, link or slider keeps Space; Shift+arrows fall through to the player's 10 s seek.

Keys: Space or K play/pause; Left/Right seek 5 s; F full screen; M mute (only where Sona sets the volume); Escape leaves full screen first, then closes.

**Full screen and focus**

- `Env.Video` owns the window's full screen; closing leaves it only if the view entered it.
- However the view closes, focus returns to the opener: an opener keeps its element (`.Ref(&el)`) and opens through `Env.Video.OpenFrom(el)` / `ToggleFrom(el)`; `Close` gives the focus back itself, and a gone opener never takes it. With no opener (`Open`, `Toggle`, a play from a page) nothing is focused and Tab starts at the page.
- The view closes when the queue moves on from the video, and when the play that opened it never names a video in the mirror within 2 s. A play that opens it goes through `Env.Queue.PlayVideos` with `Env.Video.Open` as its callback.

### Library (`features/library`)

Eight pages under the sidebar's Library section, the sync mirror with its sidebar indicator, and the item actions every list uses over `Env.ItemStates`. `/library/made-for-you` has no page: its route replaces itself with `/`. Pages (order, icon): Recently Added (5, `clock-3`), Artists (10, `mic-vocal`), Albums (20, `disc-3`), Songs (30, `music`), Music Videos (40, `clapperboard`), Favourite Songs (60, `star`), History (65, `history`), Playlists (70, `list-music`).

| Piece | Rule |
| --- | --- |
| Order | Albums (`?sort=dateAdded\|title\|artist\|releaseDate&desc=&type=albums\|singles`), Songs (`?sort=title\|artist\|album\|dateAdded&desc=&q=`), Playlists (`?sort=dateAdded\|lastModified\|title&desc=`) take it from the URL: `listSpec.parse` drops unknown values, `Router.Replace` writes it. Recently added and Favourite songs have no order |
| Paging | `usePaged`, pages of 200, key `["library",kind,sort,desc,page,type?\|find?]`, never stale until invalidated. The first page is always read; others only for rows `OnRange` reports built and their neighbours |
| Widgets | `kit.CoverGrid` (Albums, Playlists, Recently added) or `kit.TrackList` (Songs, Favourite songs) in the page's one scroll container (`scrollPage`). Tiles and rows link only when `env.HasRoute` says the page exists. Songs play through `PlaybackService.PlayLibrary(sort, desc, query, start)`, the others through the queue commands |
| Gate (`gate.go`) | Shown instead of the list: read error (`kit.ErrorBlock`, Try again); "Sign in to see your …" (Sign in only when the shell offers `library.openAccount`); "Your library is syncing"; "No … in your library yet"; nothing while loading, the account is unknown or restoring, or there are rows |
| Header and rail | `pageHead` (`header.go`). Albums and Songs use `scrollPageRail` with the letter rail (`rail.go`); letters come from the held page when the list fits in one page, else `searchLetters` (key `["library","albums"\|"songs","letters",sort,…,total]`). A jump sets the scroll offset from `pageView.gridTop` and the row height or `TrackRowHeight` |
| Songs find | `kit.SearchField` holds `?q=` (`listQuery.find`); text settles through `kit.Debounce` (`kit.TypingRest`) then `Router.Replace`; `syncFind` copies the URL into the field only when something else changed it (`songsPage.sent`). `songsPage` reads `cur` (the URL's) and `q` (the rows shown): `songsRows` switches once `cur`'s first page is in, keeping the last `q` with rows meanwhile (`songsView.shown`), so count, Play, rail and row plays match what is on screen; `kit.SlowLoad` shows the skeleton only after `kit.LoadingDelay` |
| Find in Go | `ListOptions.Query` keeps songs whose id `search_fts` finds for `matchExpr(query)` (prefix of every word in name, artist, album), in the page's order and paging; Total counts matches. `PlayLibrary` takes the same query, so Play, Shuffle and rows play the songs found. A query with no letter or digit lists every song (`listQuery.filtering`). While filtering the count reads "N of M songs", Play/Shuffle read "Play the N songs found" / "Shuffle the N songs found", no letter rail; no match shows "No songs match “…”" with Clear search (`filteredNone`). No Ctrl+F on the page: the global `search.focus` keeps it (see "Sort and find") |
| Artists | List of every library artist (`LibraryService.ArtistIndex` once, filed under letters by `artists_index.go`) with a combobox filter; the open artist (`?artist=`) shows Play, Shuffle, the Full artist page link and their library albums (`ArtistAlbums`) under "Albums" and "Singles and EPs". Below 880 DIPs list and artist take turns |
| Recently added | Groups Today, Past week, Past month, Earlier by `DateAdded` (calendar days), one `kit.CoverGrid` per group. Groups come from the first page; what lies past it joins Earlier |
| History | `LibraryService.History(days)` by day (30 days; "Show earlier days" adds 30), one `kit.TrackList` per day. Query under `["library","recent"]` so a played song refreshes it. Apple's list is read at most 7 pages of 30; a failing page keeps the earlier ones and sets `Apple` false: the page says Apple Music couldn't be reached for other devices, with Try again (stale after a minute) |
| Music videos | `MusicVideos` in 100s (stale after 10 minutes); the service reads the synced copy (`music-videos` sync domain), so the list shows offline and the `Offline` flag does not hide it; playing needs a connection. Reloads when the domain syncs, an item is removed or the flag clears. Before the first sync the list comes from Apple: on no connection, or `Offline` with nothing loaded, the page shows "Music videos need a connection" with Try again (`AuthService.Revalidate`, then a read; it leaves the state as soon as Apple answers). A successful load shows the grid whatever the flag says |

**Sync**

- `EventSyncProgress` and `EventSyncDone` feed `syncStore`; a `SyncStatus` older than an event is dropped. A finished domain refreshes its lists and counts; `sync:done` refreshes everything under `["library"]`. `playlists:changed` with `Tree` refreshes `keyRecentlyAdded` (`["library","recently-added"]`); features don't import each other.
- `syncActivity` in the notification centre: a running sync is the bell's bar and a row; a failure is the danger dot and a row with Try again; the foot is "Synced <when>" / "Library not synced yet" with Sync now. `announceSync` reads out start, end and failure. The sync footer (`sync.go`) is a status line with Sync now.
- `EventItemState` (a rating or library change from `sona like`, `dislike`, `library`) is `ItemStates.Remember`: it writes the item's state and refreshes Favourite songs.

**Item actions** (`actions.go`, `Module.Actions`)

- IDs: `library.favorite.*`, `library.suggest-less.*`, `library.copy-link.*`, `library.add.*`, `library.remove.*` for songs, albums, artists, playlists; `library.copy-link.station`; bulk `library.favorite.many`, `library.add.many`, `library.remove.many`. A menu loads all its items' state as one `LibraryService.States` call into `Env.ItemStates`.
- An album, artist or playlist that names its library copy (`Source` library, or a `LibraryID`) is in the library whatever Apple's `inLibrary` says, until the user's own removal says otherwise. A song is never in the library by naming a library ID (playlists keep rows of songs that left it): `Library.Playlist` marks such a track (`library.Song.NotInLibrary`) and `libSong` maps it as a catalogue song; a song's state is what Apple says or the synced library lists (`localState`), and its Delete waits for it.
- A change shows at once and is undone when Go refuses it; Delete asks first (`kit.Confirm`); every outcome toasts. `LibraryService.Remove` acts before Apple answers: `Library.Hide` hides the item locally (membership, ratings, search entries, playlist places; the album with its last song; the artist with its last album or song), `library:changed` is emitted (`ItemStates.Follow` invalidates membership lists), then Apple's DELETE is sent; on refusal `Library.Restore` puts everything back and the failure toasts. An album page for a removed album says "This album is no longer in your library". Playing and queueing go through `Env.Queue` (`kit.QueueCommands`).

### Settings (`features/settings`)

`/settings?section=…`, footer link `Settings` (gear, order 10, Ctrl+,). An index column (title, Find a setting, sections with a one-line state from `summaries.go`) and the section. A bare `/settings` opens the section shown last in the run; choosing one `Replace`s the location, so Back leaves Settings. `?section=account` opens the account dialog (`Env.Surfaces.OpenAccount`) and replaces itself with `/settings`. Breakpoints read the page's own width (`settings.width`), never the window's: below 960 DIP the index wraps above the section; a group keeps its heading in a left margin only from `marginRoom` (728 DIP).

| Piece | File / type | Rule |
| --- | --- | --- |
| Rows | `rows.go` | `row` is `SettingRow` (control named by the title, described by the description); `unavailableRow` for a setting the platform can't back; `group`; `loading`. Every row has an ID, the find entry's |
| Saving | `s.save` | Every control saves at once through `kit.UpdateSettings` (optimistic, rolled back with the toast "Couldn't save the setting") |
| Queries | `settings` | Shared `{"settings"}`, `{"capabilities"}`, `{"scrobble","status"}`, `{"integrations","status"}`, `{"cdm"}`, `{"updates"}`, kept current by events in `Init`, which also refetches `{"catalog","lyrics"}` on lyrics changes. Services are interface fields tests replace (the real scrobbler reads the keyring) |
| Find | `find.go`, `findui.go` | `settingIndex` lists every row in page order, then every shortcut (`shortcut-<id>`). `findSettings` folds case and accents, requires every word in title, group, section or keywords, ranks title prefix, title word prefix, title contains, rest; entries whose section doesn't show them (`When`) are left out. A pick `Replace`s the section; `focusSetting` waits up to 3 s for the row. A test checks every entry has its row |
| Key recorder | `shortcuts.go`, `shortcuts_logic.go` | A window shortcut claims a key before MyGo's `HandleInput`, so a recording row asks for every key with every modifier as an element-level `Shortcut` on its own button; a `?` with no `Key` is taken in `HandleInput` (`kit.IsShiftSlash`, `kit.TakeShiftSlash`). Chords use the dispatcher's spellings (`Ctrl+K`, `Shift+ArrowRight`, `Space`, `?`). Logic: resolve, conflicts, rebind with steal; saved as `config.Settings.Shortcuts` by ID, applied at once (`dispatcher.rebind`) |
| General | | Language (when a second is selectable), Starting Sona, Window, While music plays, Updates |
| Playback | | Widevine; Sound (quality, output, Sound Check, Spatial Audio, Equaliser, Crossfade); Listening; Lyrics (sources, word timing, translation); Advanced |
| Appearance, Connections | | Theme, Reduce effects, Motion artwork; Scrobbling (Last.fm in the browser, ListenBrainz token, Disconnect), Discord |
| Shortcuts, Storage | | The filter, Reset all, the recorder; usage, artwork cache limit, Clear caches, Compact now, settings file export and import |
| Diagnostics | | The checks (`SystemService.Diagnostics`, on every open), Motion artwork diagnostics, Copy diagnostics (redacted), Open log folder, Developer tools |
| Developer tools | `config.Settings.DeveloperTools` | `developerTools` in `settings.json`, off by default, carried by a settings export; adds Inspect to every item's menu (the `inspect` feature follows at once). **Open the inspector** calls `DesktopService.OpenDeveloperTools` when `Capabilities.DeveloperTools` holds (development build with `SONA_INSPECTOR=1`), else is an unavailable row |
| Previous version | `settings/previous.go` | Diagnostics → Updates; built only while `UpdatesService.Previous` (query `diagnostics/previous`, asked on every open) says a previous version is kept; none on Linux, development builds or unwritable installs. "Restore…" asks through `kit.Confirm`; `UpdatesService.RestorePrevious` runs off the main thread and on success Sona restarts; a failure shows a `RoleAlert` (from `restore_failed`) and the next press retries |
| Update notice | `features/updates` | The sidebar notice shows only while `UpdateStatus.Notify()`: a newer release that is not `UpdateStatus.Declined`. "What's new" (while `UpdateStatus.Notes` is not empty and nothing downloads) opens `Surfaces.OpenReleaseNotes` |

**Tests.** The rig (`settings_test.go`) is the page over `uitest`'s full Env at a router; section tests drive clicks and keys and read the saved settings or the fake service. A behaviour test covers every setting that changes what the app does. Also the find index, summaries, logic tests (settings file, motion diagnostics, shortcut chords and rules) and two goldens (light, dark).

### Account and sign-in

**`internal/ui/account`** holds one `Section` per mount (the dialog's body, the setup's Apple Music step) over a small `API` interface that `*services.AuthService` satisfies (tests fake it). `Section.Build(hosted)` is `AccountSection`: the error block or placeholder while the status query (`store.KeyAuth`, `["auth"]`, kept current by `features/auth`, read with `store.UseAuth`) has nothing; the signed-in view (storefront, language, where the token is kept, notices, Sign out); or the keyring notice, state notices and the sign-in flow. `hosted` leaves the heading and Sign in button to the host (the setup builds it in its foot with `FootAction`).

**The sign-in flow** is a pure reducer (`signin.go`): credentials, the code step (trusted device, text or call), the phone choice, done.

- Errors are classified by Go's stable error code (`classifySignInError`), never by message text.
- The password is cleared the moment Sign in is pressed and lives only in the goroutine making the call; the code and a pasted token are the same: none is stored, logged, put in a query key or an error.
- A password exchange reports `signing_in` too, so the browser-waiting view shows only when no native attempt is in flight.

**`features/auth`** is the module around it:

- The `auth.account` command ("Account settings", no default keys) and the `auth:changed` handler, the one writer of `store.KeyAuth`. `authInvalidations`: signing in or out invalidates `library`, `catalog`, `diagnostics`; a new storefront `catalog`; a keyring backend change `diagnostics`; intermediate states nothing.
- The account menu in `Slots.TopBarAccount` (a `kit.Menu`; the Private listening checkbox uses `MenuItem.KeepOpen`) and the account dialog (`kit.Dialog` over `Surfaces.AccountOpen`, bare): a lead panel and `account.Section`, the Apple Account field focused on open. Menu and dialog share one `Section`, so only one sign-out confirm can exist.

**Tests**

- The reducer, error copy and status helpers have unit tests; `account`'s behaviour tests drive the forms over a fake `API`.
- End-to-end tests run the real `services.AuthService` and `auth.Manager` over fake Apple endpoints (`uitest.AuthConfig` points the manager at `appleidtest` for idmsa and activation and an `httptest` server for the Music API). They cover password; wrong then right code; an account without devices (a call to a phone); the loopback browser fallback (driven from `Harness.Opened()`: page opened, Open again, Copy link, Cancel); a rejected then a valid pasted token; a keyring that was unavailable. Each checks the account view afterwards and that no password, code or token reached the logs, `Opened()` or `Copied()`.
- The e2e smoke (`e2e/account_test.go`) opens the dialog from the avatar on the built app. Signing in there needs `SONA_E2E_APPLE` to set `auth.Config.AppleID`, `APIBase` and a static developer token from the smoke's local server.

### First-run setup (`features/onboarding`)

`Slots.Layer`, open while `Surfaces.SetupOpen`: a scrim over the whole window (inert behind it) and a centred card: head ("Set up Sona", "n of 7", Skip setup), the step, and a foot (Back, "Get started", "Continue", "Not now", "Done"; the Apple Music step's Sign in sits in it). The step rail (`stepRail`, one Tab stop) gives way to `stepStrip` in a narrow or short card (`cardWidth` decides).

| Step | Contents |
| --- | --- |
| Welcome, Done | Intro and closing |
| Apple Music | `account.Section`, hosted |
| Playback | Widevine block with progress and Try again (`kit.RetryCDMWith`), audio quality, Sound Check, Spatial Audio (where `Capabilities.Playback.Spatial`), crossfade, private listening |
| Connections, Appearance | Last.fm, ListenBrainz, Discord; theme cards from `theme.TokensFor`, reduce effects, motion artwork |
| Desktop | Close action, autostart, notifications, keep awake: each only where capabilities say so |

- The step is `Surfaces.SetupStep`, so a language change that rebuilds the view keeps it. Every control saves at once through `kit.UpdateSettings` (a failed save restores and toasts). Reaching Done marks `onboarding.completed` once. Escape on a step asks "Skip the rest of the setup?" (`kit.Confirm`); on Done it leaves.
- `/welcome?step=` opens the setup at that step and replaces itself with the start page. On a first start (`services.StartRoute`: no account, setup neither finished nor skipped) `cmd/sona` passes `Options.FirstRun`.
- **Tests.** Unit tests for the steps and Widevine view logic; controls save through the real `SystemService` on the uitest Env with fakes for scrobbler, integrations, CDM and translations; goldens for welcome and Appearance (light, dark, wide card); `e2e/account_test.go`'s `TestFirstRun` starts the built app on a never-finished profile (`e2e/profile -first-run`), walks to the Apple Music step and skips.

### Equaliser (`features/equalizer`)

`/equalizer` has no sidebar link; the player bar's button, Settings → Playback and `equalizer.open` (Ctrl+Shift+E) reach it. The shortcut exists only where `PlatformService.Capabilities().Playback.Equalizer` holds.

| Piece | Rule |
| --- | --- |
| Header | Title, the chosen curve, On/Off switch (`audio.equalizer.enabled`) |
| Presets | One radio group of chips: "Your curve", then `AudioService.Equalizer().Presets`; choosing one saves it and turns the equaliser on. The selected chip is the only Tab stop |
| Bands | Preamp fader and ten band faders, each a `kit.OriginSlider` (fill from the 0 dB line, from the top for the cut-only preamp) |
| Response curve | `response.go` models GStreamer's `equalizer-10bands` (biquads at 48 kHz: low shelf, peaking, high shelf), so the drawing is what the host applies. It sits in the flow behind the faders (an absolutely placed row lies over it, so a drag is never taken by the drawing); recomputed only when gains change |
| Data | Dragging previews through `AudioService.PreviewEqualizer` (one call in flight, latest last: `store.Latest[T]`, errors ignored) and is held as the draft until release, when `SystemService.UpdateSettings` saves it. Moving a band switches the preset to "custom" from the preset's gains; a preset is never changed. Info is `{"audio","equalizer"}` (app lifetime); settings `{"settings"}` |
| States | No equaliser: "Not available on this platform yet" in a panel of the bands panel's size; load failure: error block with retry; loading: bars of final size, so nothing moves |

### Commands: the palette and the shortcut help (`features/commands`)

The `Layer` slot builds `kit.Palette` (Ctrl+K, `commands.palette`, kept out of the palette itself) and a `kit.Dialog` (`?`, `commands.help`, keywords "help keys bindings"); opening one closes the other. Both read `Env.Shortcuts()` (every module's shortcuts, the shell's, each sidebar link's go-to) with keys under the user's bindings now (`module.BoundShortcut`).

| Piece | Rule |
| --- | --- |
| The `?` chord | `?` is Shift+/ (`kit.ParseChord`, wrapped by `parseChord`). On GTK and AppKit MyGo gives Shift with punctuation no `Key`, only its position (`InputEvent.Code`), and matches shortcuts by `Key` alone, so `kit.ShiftSlash` notes it (`kit.IsShiftSlash`) on the shell's root and an open layer (`ObserveInput`); the dispatcher reads it as Shift+/ next frame, unless focus takes text or the focused element took it (`kit.TakeShiftSlash`). Windows' press has its `Key`, so nothing runs twice. Where `kit.SlashByPosition` holds the label says the key is by position (`site/src/content/docs/contributing/accessibility.md`, "Focus") |
| Entries | A launcher row: icon in a tile (`iconTile`, the entry's `Leading`; the `command` glyph when none), label, up to two chords |
| Nothing typed | Every shortcut not `NoPalette`, whose `When` holds and not `Unavailable`, grouped Pages, Playback, View, Navigation, General; places to go first, so Enter on opening goes somewhere rather than pausing music |
| Typed | "Commands" ranked by `kit.RankCommands` (label, then keywords); "In your library" after a 150 ms `kit.Debounce` and from two characters (`SearchService.Library`, 4 per kind, first 8; the last answer stays until the next arrives); "Apple Music" with "Search Apple Music for “term”" (to `/search?q=`) |
| Picking | A library item opens its page; a song plays alone (`PlaybackService.PlayItems`). Entries whose page no module registered (`Env.HasRoute`) are left out. Picking runs after the palette has closed and focus is back |
| Dialog chords | The window's shortcut handler doesn't see keys while a dialog is open (MyGo), so the palette's and sheet's own chord close them from inside (`kit.OnChords`). On macOS a text field keeps Control letters, so `kit.Palette.Chords` (the keys the palette answers to, set by the commands feature) hands them to the field's `OnTextKey` |
| Help | Sheet with a `kit.SearchField` ("Filter shortcuts"), groups in columns, each row the label and its keycaps or "Not set" (`keycapsWidth` estimates the key column without measuring text); the foot links to `/settings?section=shortcuts` when that page exists. A shortcut stays when every typed word is in its label, keywords, group title or chords, ignoring case and accents; the count is announced. Escape clears a filled filter, then closes |
| "?" in the filter | `?` in a focused field is text, so `helpSheet.observe` notes the Shift+slash press itself and closes the sheet while the filter holds nothing or only the typed "?"; after other text it stays text |

The mini player's shortcut is `miniplayer.toggle` (`features/miniplayer`). Item actions (`Env.Actions`) are not commands: they act on an item.

### Playlists (`features/playlist`)

Registered after video and before radio and the player. It owns the `/playlist/{id}` page, the sidebar's playlist sections (`Slots.SidebarSection`), the dialogs (`Slots.Aside`: `dialogHost` builds the open `kit.Dialog` and takes no room) and the playlist item actions (`Module.Actions`): add to playlist, remove from playlist inside an editable container, pin and unpin, edit details, move to folder, delete from library.

| Piece | File / type | Rule |
| --- | --- | --- |
| State | `playlists` | Holds `Env`, the `playlistsAPI` and `playbackAPI` seams (tests fake them), `prefs`, `edits`, and the `dialogs`, `sidebar`, `page` states |
| Query keys | | Under `library` so a sync invalidates them: `["library","playlist-tree"]`, `["library","pins"]`, `["library","playlist-recent-targets"]`, `["library","playlist-suggestions",id]`; a detail is `["library","playlist",id]` for `p.` IDs, else `["catalog","playlist",id]`. `playlists:changed` invalidates the changed playlists except one being edited here, the tree, counts and the pins |
| Tree | `tree.go` (against `tree.test.ts`) | Folders before playlists at every level, by Apple's position then name. Pinned and non-editable playlists are left out of the folder tree, except collaborative ones (`TreePlaylist.Collaborative`), which are the user's own. Sections: Apple Music (personal mixes first, then playlists the user cannot edit) and own. `isPersonalMix` (`pl.pm-` catalogue ID) is the one mix test: no Delete for one. A joined collaborative playlist has `CanEdit` false: edit, move and drop-in stay off; Delete and Change cover stay |
| Sidebar | | Sections Pinned, Apple Music, Playlists, built once pins and tree are known. Open folders and folded sections persist in `config.Settings.Sidebar` (`OpenFolders`, `FoldedSections`) through `SystemService.SetSidebar` (one save at a time); settings exports leave it out; the old `made-for-you` section ID normalises to Apple Music at load (`config.Sidebar`) |
| Favourite Songs | `TreePlaylist.Favorited` | Apple's playlist is listed nowhere: `sidebarPlaylists`, `Library.Playlists`, `Counts`, `RecentlyAdded` and `Search` skip it; a pin opens `/library/favourites` (`pinPath`); `/playlist/{id}` of it runs `Nav.Replace("/library/favourites")` in the route's Build (`playlists.favourited`). The `playlists.favorited` column stays in the schema only to filter |
| Drops | `kit.DropOn` | Playlist rows and pinned editable playlists accept any payload whose items hold songs, albums or playlists (a queue row's `Origin` is ignored) and add through `PlaylistsService.Add`; a drag resting on a closed folder opens it after 600 ms |
| Moving | `reorder.go` | Rows are `kit.DragItem` sources with `DragOrigin{List: "sidebar:playlists"}`, which tells a move from a tile's drag of the same playlist (only adds songs). `dropOnTreeRow` (`zoneAt`: top and bottom 28 % before/after, middle the add), `dropOnFolder` (`MoveToFolder`), `dropOnLevel` (end of a level); another folder's place is `MoveToFolder` then `ReorderPlaylist` in one `run`; `place` skips a no-op and announces. The tree list is keyed (`"level"`): MyGo keeps a press by element identity, so a shifting positional key would end the drag as it starts |
| Order | `ReorderPlaylist(id, beforeID)` | Apple has no call that sets a playlist's place among siblings (`docs/apple-music-reference.md`, "Playlist editing"), so Sona writes `playlists.local_folder` and `local_position` (migration 00020) and sends nothing. The tree carries `TreePlaylist.Order` (from 1, 0 for none; only while `local_folder` is the current folder); `buildTree` lists ordered playlists first, then Apple's `Position`; the sync never writes these columns; a move into a folder clears the place |
| No pointer | | `playlists.move-up` / `playlists.move-down` and Alt+↑ / Alt+↓ call `nudge`; `playlists.move` ("Move to folder…") is offered for every own-section playlist (`playlistSection`), a joined collaborative one included |
| Shuffle | `shuffleButton` | A sibling of the row's link (so it is on the accessibility tree), no Tab stop; the keyboard uses Shift+Enter or the menu item `playlists.shuffle` (sidebar rows, `ActionContainer` kind `sidebar`). All go through `playPin` (`PinTracks`, then `Queue.ShuffleSongs`, so replacing a long queue asks or offers Undo). `shuffleReason` disables it: "No songs to play" or `PlaybackState.AuthRequired`; a CDM still downloading is not one |
| Dialogs | `dialogs.show` | One at a time: add picker, new playlist and edit details (one form), folder new and rename, move to folder; deletes ask through `kit.Confirm`. A dialog takes focus on its second built frame, after MyGo noted what to return it to |
| Cover picker | `covers.go` | *Change cover…* (`playlists.cover`) and *Cover* in edit mode: tiles from `PlaylistsService.CoverOptions` (Automatic, None, Your image, Apple Music's generated designs when Apple generates one), applied at once through `SetCover`; `UploadCover` runs the file chooser in the service (`Platform.Files`). The covers are Sona's own (`docs/apple-music-reference.md`, "Playlist artwork") |
| Page | `header.go` | Own header (`kit.CollectionHeader` is not used) with a ledger strip: kind, songs, running time, a dated cell (the library's `dateAdded`; omitted for catalogue playlists and personal mixes; "Created …" for a playlist the user made or hosts, "Added …" for one added or joined: `stampKindOf`), "Updated …" (left out when on or before that day). Links render only when `Env.HasRoute` says they exist |
| Edit mode | `trackedits.go` | Moves and removals are optimistic and sent in order per playlist: `edits.serial` hands each answer to the main thread in order, the next edit starting once the previous answer was posted. Go's answer replaces the optimistic one unless later edits were made since, whether or not they have answered (an edit counts until its answer has been shown); a failure rolls back by refetching |
| Collaboration | | Read only, for `pl.u-` playlists (cached five minutes): the byline becomes the collaborators stack, the list shows who added each song (`addedByRows`: the next unclaimed attribution of the song's catalogue ID), the Collaborators dialog lists current and former collaborators |

**Sort and find** (`view.go`, catalogue and library playlists alike)

The page holds every track, so it sorts and filters in the UI with `viewOrder(tracks, by, key, desc, query) []int`, a pure function that answers original indices.

- It returns songs matching every query word (folded, in Name, Artist or Album; on a collaborative playlist also the adder's name and handle) in the order of the key (Title, Artist, Album, Duration, Added By on a collaborative playlist, or none: playlist order). Adder rows (`playlists.adders`) are passed in. The sort is stable; by Added By, songs with no adder come last either way. A header click cycles ascending, descending, playlist order (`TrackSortState.Toggle`). `page.view` memoises the answer.
- The `kit.SearchField` ("Find in playlist") shows "N of M songs" while filled and Escape clears. Play, Shuffle and row activation queue the songs as listed; `headerActions` then names them "Play the N songs found" / "Shuffle the N songs found" (`kit.PlayButtonsOpts.PlayLabel`, `ShuffleLabel`). Remove from playlist (`ActionContainer.Order`) and "Added by" use positions in the playlist, because `RemoveTracks` and `MoveTrack` are positional. Edit mode shows the playlist whole in its own order: entering or leaving clears sort and query (`page.enter`).
- **No "Date added" sort**: neither `Song` nor `playlist_tracks` records when a track joined the playlist.
- **No Ctrl+F on the page**: the global `search.focus` (`/`, `Ctrl+F`) keeps it. The dispatcher runs the first shortcut bound to a chord whose `When` allows it (search registers before playlist); a page-scoped Ctrl+F would need a page-wins dispatcher rule or a `When` on `search.focus` that knows the playlist page (features don't import each other), and Settings would list the pair as a conflict.

### Search (`features/search`)
Nav item `Search` (icon `search`, primary, order 20), the top bar's field (`TopBarSearch` slot, `field.go`), routes `/search?q&scope`, `/search/{group}?q`, `/profile/{id}`.

| Piece | File / type | Rule |
|---|---|---|
| Field | `field.go`, `combobox.go` (`splitMatch`, `moveActive`) | Combobox over `kit.Input` "Search". Opens on focus, click, typing. Hints after 150 ms (`kit.Debounce`; `SearchService.Hints`, or `Library(term, 3)` for the library scope; 5-minute cache, previous data kept while typing). Empty field lists up to six recent searches. `search.focus` (`/`, `Ctrl+F`) focuses and selects. Text follows the route's `q`; scope is the URL's |
| Pick, Shift+Enter | `itemPath`; `OnTextKey` notes the modifier on the Enter `Submitted` reports | Opens the result's page, a song's included (`/song/{id}`), only if `Env.HasRoute` knows it. A library song opens its catalogue copy (`Song.CatalogID`); an upload has no page and plays in place Plays the active song as a queue of one (`Env.Queue.PlaySongs`); other kinds open as Enter does. The suggestion row is an option and holds no button: pointer users play from the results page or the row menu |
| Page, rail | `page.go`, `results.go`; `railList` | Term is the title, scope switch on its baseline. No query: Browse categories and recent searches Groups found with counts as jump buttons (scroll the group to the top and focus it; the group in view is marked). Outside the scroll container; under 960 DIPs a wrapping row above the results |
| Top results / Groups | best-match panel + up to four compact rows | Panel and rows are `RoleLink`s to the page. Playing is separate: the amber `kit.PlayButton` ("Play {name}"), a song row's ghost Play button (after the link in Tab order), the action menu. Only a result with no page here (upload, station) plays as a whole (`RoleButton` "{name}, Play") Artists: round portraits; other groups: cover shelves; Songs: `TrackList` (Album column from 720 DIPs). "See all" when a group has more |
| Loading / Group / profile | `catalogState`, `libraryState`; `group.go`, `profile.go` | Skeleton only on a first search; a new term keeps the last results until its own arrive. The term reaches the route on Enter or a pick, never per keystroke. Nothing found offers the other scope Group page loads more as its end nears; profile shows a listener and their shared playlists |

**Recent searches** live in Go (`SearchService.Recent`, `RememberTerm`, `RememberItem`, `ForgetRecent`, `ClearRecent`). A remembered song reopens its song page (a library song is never remembered). Remembering is best-effort and never delays opening. `Recent` resolves a library playlist's cover at read time (`Env.playlistCover`), not from the stored artwork, so a changed cover shows at once.

### Concerts (`features/concerts`)
`/concerts?when&from&to&genre&yours`, nav item `Concerts` (icon `ticket`, primary, order 25).

| Piece | File | Rule |
|---|---|---|
| Header, filters / Coming-days strip | `agenda.go` | Title with location button, city and "Updated" line; Dates select with typed From/To `YYYY-MM-DD`, Genres, "Your artists" Next 14 days, a button per day with shows; scrolls the agenda (`ScrollIntoView`) and focuses its first control via the roving state; one Tab stop |
| Agenda / Row | `dates.go`, `roving.go` | Ticket stubs grouped by the venue's month/day; days, weekdays, times read in the venue's IANA zone. Groups, strip and row words built once per listing in `viewOf` until listing, filters, day or language change. One Tab stop, roving arrows. "Show more concerts" in steps of 100; skeleton, error, empty states Start, headliner portrait, line-up link (when `/artist/{id}` is registered), venue and distance, "Your artist" mark, ticket button or menu opening the seller via `Env.OpenURL` |
| Location / Shelves | `location.go`; `upcoming.go` | Searches Sona's city list (`ConcertsService.Places`), saves with `SetLocation`, can return to the storefront's main city `ArtistConcerts` (artist page's "Upcoming concerts") and `ConcertsShelf` (Home), set on `Env` by this module `auth:changed` invalidates the listings only when the signed-in state changes. |

### New releases (`features/newreleases`)
`/new-releases`: the page of the artist tracker (`ArtistTrackerService`; `docs/architecture.md`, "Artist tracker"; look: `docs/design.md`, "New from Artists You Love"). No sidebar link, unread count or go-to shortcut: it is the "See all" of For You's "New from Artists You Love" shelf and carries its title. The route is always registered (shelf, notification centre, desktop notification all open it); with the tracker off the page says so and links to Settings.

| Piece | File / key | Rule |
|---|---|---|
| State | `store.KeyNewReleases`, `store.UseNewReleases` | `artisttracker:changed` writes items, unread count, last check. `Init` reads the list (`ArtistTrackerService.Releases`, SQLite only, `store.Mirror`) and the settings (`store.Seed` of `SystemService.Settings`) off the main thread at start-up so For You finds them. `store.UseSettings` says whether the tracker is on |
| Shelf | `shelf.go`, `Env.NewReleasesShelf`, `home.newReleases` | Built by Home under the lead (also when Home is empty or fails, since the list is local; not signed out). Builds nothing while the tracker is off, the list unknown, or nothing is unread or upcoming. Body: the page's rows without group headings (`releases(…, headed=false)`) over the first four (`shelfRows`): upcoming soonest first, then unread that are out. Own `releaseList`, so page and shelf never share a selection |
| Page | `page.go`, `row.go` | `groupsOf`: Coming soon, This week, Earlier; rows in one `kit.Selection`, `kit.GridNav`, `kit.ActionMenus` (select, drag, item menu, arrows); one Tab stop; Delete removes |
| Read / dismiss | `MarkRead`, `Dismiss`, `Clear` | Read by opening a release, *Mark all as read* or the menu; *Clear list* and *Remove* dismiss. Every call runs off the main thread (`newReleases.do`); the outcome returns as `artisttracker:changed` |
| Actions / Notification / Settings | `kit.ActionContainer{Kind: "new-releases"}`; `routeForOpen`; `releases.go` | `newreleases.mark-read`, `newreleases.dismiss` (album target, item group, orders 80, 81) only for rows of this list; upcoming rows also get `reminders.toggle` `app:open` kind `new-releases` with no ID opens the page Settings → General rows `artist-tracker`, `artist-tracker-notify` (unavailable where `Capabilities.Notifications` is false) |

### Replay (`features/replay`)
`/replay?period=` (`year-2025`, `all-time`, `month-2025-11`; none = newest year): the page of `ReplayService` (`internal/services/replay.go`; look: `docs/design.md`, "Replay"). No nav entry: Home's Replay card, Discover's hero and replay.music.apple.com links shown in the app open it via `kit.ItemLink` (`ItemReplay`, `?period=<id>`); the palette has `replay.open` and `replay.reel` (`/replay?reel=1`). A link Sona is launched with is ignored (`app.ParseURL` and `routeForOpen` have no Replay case).

| Piece | File | Rule |
|---|---|---|
| State | `store.Use` keys `["replay"]`: `index`, `months/<year>`, `summary/<id>`, `reel/<year>` | `auth:changed` drops them. Calls behind `api` (`Index`, `Months`, `Summary`, `More`, `Reel`) so tests fake them. `body` decides: signed out (ledger band, no call), restoring (skeleton), index failing (offline: nothing to retry; else error), empty, or `period`. The period is the scroll's identity; tab, month or Select pushes `/replay?period=…` (`choose`) |
| Title, charts, ledgers, band | `head.go`; `chart.go`, `layouts.go`, `rows.go`; `chartState.pending`, `closedPlaces`, `rowsState.cols`; `ledger.go`; `band.go` | `kit.Tabs` of periods, or `kit.Select` where `fit` says they don't fit; month tabs (`Reasons` disable a month with Apple's note). A year the index lacks is added (`tabsOf`) because tabs clamp to a tab One `chartState` per period and view. `places` by kind: `aSide` (Top Artists), `trackColumns` (Top Songs: two columns placed column-major with `ColumnStart`/`RowStart` so children stay in rank order), `coverTiles` (Top Albums, `kit.CoverColumns`), compact rows, `genreRun` (text). All but genres go through `list`/`place`: Home's `itemRows` in rank order (selection, `kit.GridNav`, `kit.ActionMenus`, `kit.DragItem`) in a shape (`shapeRow`, `shapeCompact`, `shapeLead`, `shapeTile`) with rank, movement (`moveCell`, `Painter.FillPath`) and value. `sections` pairs Top Playlists and Top Stations from 900 DIPs. A `More` page appends to a clipped copy of the summary's slice; an answer for a chart reset meanwhile is dropped Top Songs keeps its ten places while `More` pages land; nine cover tiles show where a tenth would stand alone on a row By Month (`monthHeads` name columns, not read), Remember Last Year?, Milestones; the first two are `link` lists read with `kit.GridNav` (`listState`, one Tab stop via `TabStop`), the last is text `kit.Backdrop` over the playlist cover's (or a month's top album's, `washOf`) pre-blurred backdrop around title line, months and opening statement (`statement`, `statementLines`). Shuffle reads songs (`kit.TracksOf`) → `Queue.ShuffleSongs`; a year's "Highlight reel" (`reelButton`) replaces the route with `reel=1` |

**Highlight reel** (`reel.go`, `reel_slides.go`, `reel_model.go`, `reel_copy*.go`, `reel_layers.go`, `reel_wash.go`; look: `docs/design.md`, "Highlight Reel") is the module's `Layer`, open (`reelOpen`) while the route is the page with `reel=1` and the page found a reel for the year (`reelFor` sets `reelState.year`; none, or nothing to tell, removes `reel` from the route and toasts; the page invalidates on change because the shell asks `LayerOpen` before the page builds). `closeReel` and `leaveReelTo` replace the route without `reel` first, so Back does not reopen it.

| Piece | Rule |
|---|---|
| Pages (`reel_model.go`) | `reelPages(reelInput)` turns the reel, the year's summary and the guess into ordered `reelPage`s (a lead, a body `paragraph` of `sentence`s, lists). A sentence is one `i18n.T` message per variant; names and figures are placeholders whose values are `token`s (`says.name`, `says.figure`) wrapped in private-use markers that survive translation so translators can reorder them (`sentence.runs`; `sentence.Plain` is the read-out). `pagesKey` (reel and summary fetch times, guess, language) re-tells the pages |
| Paragraphs (`shapeParagraph`) | Sentences as spans (`accentOf`, the style's `mark` weight), token glyphs and pictures as inline objects (`Span.ObjectWidth`), shaped once per width (`ui.ShapeRichTextWith`) and cached on the reel (`paras`: text, style, width, direction, language, theme). `paragraphEl` paints shape and glyphs in one Draw and places `kit.Artwork` over each picture box (`TextLayout.Objects`): no shaping or layout per frame. `words` sizes the lead by `leadFit` (`leadSteps`, or `listSteps` above a list). Each page centres its block in the stage; the large picture is on the same axis (`reelGeom.pictureRect`, read by `specFor` and the background) |
| Deck (`reelState`) | Pages, the shown one and its generation (each arrival is a new key), whether the visitor started it (the welcome holds it), `shift` (transition; never under reduced motion), the page clock (`ran`, `from`, `run`, `length` = `pageFor` or `guessFor`). A build runs the clock when started, not paused, motion allowed and not `reelHeld` (window unfocused or hidden, item menu open; on the guess, visitor moving); asks a frame at the page's end (`c.After`), stands on the last page. Holds the screen on (`KeepScreenOn("replay-reel", …)`). `pageShown` is the one place the deck notes a page arriving, the reel closing, and asks for sound |
| Sound | `ReelSoundService` behind the `sound` interface (`docs/architecture.md`, "The Replay reel's sound"). Every call but `State` can block, so none runs on the main thread: `reelVoice` is one worker goroutine per opening, made by the first `pageShown`: `Start` with the first song, then `Play(song, next)` for the latest page (`reelPage.Song`, "" for silent pages like the guess; `next` omits silent ones), and `Stop` once when `pageShown(nil)` closes it, however the reel closed. A newer page cancels a waiting `Play`'s context, so skipped pages are never asked. Pausing asks nothing; a hidden window (`Env.Motion.Visible`) asks `Play("")`, shown again the page's song. `reelsound:state` (`store.On`, plus one `State` off the main thread) feeds `replay.heard`; mute (`muteShown`: `Available`; `replay.reel-mute`, M) calls `SetMuted` off the main thread and announces "Muted"/"Unmuted" once saved. Errors leave the page silent, unannounced |
| Motion that only paints | Paragraphs and lists are posed (`entrance`; 90 ms apart, months 70 ms) and held while a transition runs (`entrance.hold`, `reelState.released`), so text never shows under moving artwork. Transition (`reel_layers.go`: `layersOf`, `heroPose`, `layerPrefetch`) poses `kit.Artwork` pieces and ends on the large picture (`specFor`). Background `reelWash` (`reel_wash.go`, root's first child): page `kit.Backdrop` wash, then the scene (`washSceneOf`: `kit.Plate`s under a two-ramp mask, or feathered columns under a `Scrim`), faded in after the transition (`washState.step`); next pictures prefetched (`washPrefetch`, `kit.PrefetchPlates`). Progress bars are one Draw from the clock (`kit.AmbientFrames`); minutes count up via `countShape` (shaped once at 32 steps, `recount.At`, painted from `kit.AnimationFrames`) |
| Input (`reelKeys`) | The root takes keys as the focused element before the window's shortcuts, so Space pauses the deck not the music and M mutes the reel not the player: bindings of `replay.reel-previous`, `-next`, `-pause`, `-restart`, `-close`, `-mute` in scope `replay-reel` (else defaults); Enter on the welcome; 1–3 and ↑/↓ on the guess (songs are `ButtonBase`s in `reelState.choices`). The stage (`pad`) takes clicks on the left and right thirds; words and pictures ignore the pointer; only the welcome's, guess's and last page's controls take it |

**Tests**: `replay_test.go` (fake `api`), `a11y_test.go`, `golden_test.go`; the reel has `reel_test.go` (fake `sound` `fakeSound`, tester clock), `reel_copy_test.go`, `reel_layers_test.go`, `reel_wash_test.go` and goldens `reel_*golden_test.go` (`testdata/golden/reel-*.png`).

### Browse: Home, Discover, Radio (`features/home`, `features/discover`, `features/radio`)
Each is a package with one `modules.go` line. All build on the kit's item components (`ItemShelf`, `ItemGrid`, `EditorialSections`, `WideRow`, `StationList`, `TrackShelf`, `TrackList`, `CollectionHeader`) and take `kit.ItemsCtx` from `Env.ItemsCtx` once (its `Current`, `Playing` and `OnAir` are functions reading the mirror). Data is `store.Query` with keys such as `["discover","home"]`, `["discover","page","grouping",…]`, `["radio","live"]`; service calls sit behind small per-package interfaces so tests fake them. Queue-replacing plays go through `Env.Queue`.

**Home**: `/` ("For You", Sparkles, order 10, exact); `/for-you/{id}` shows one shelf in full.

| Piece | File | Rule |
|---|---|---|
| Plan / Lead band | `plan.go` | Lead = first `feature` shelf with items; three plain shelves stay open; the rest go to the "More for you" index. Recently Played, station-only shelves, features and heroes never do `kit.Backdrop` over the lead cover's pre-blurred backdrop (`kit.BackdropURL`); lead pick with large cover beside Apple's other picks as an unnumbered running order of eight rows `discover:home` writes the page into the cache; `auth:changed` drops the discover queries. |
| Greeting / Name | `greeting.go`, `pageHead`; `ProfileService.GreetingName` (`internal/services/profile.go`) | While `Settings.Home.Greeting` (default on) the greeting is the opening statement at `display` size and "For You" (still the one `RoleHeading` level 1) moves to the title line with the picked line and Refresh. `greetingAt(t, name)` gives text and next boundary (05:00, 12:00, 18:00): six whole strings so a language can place the name; the view asks `c.After` for that moment. The text is one node, not a heading, before the heading in the tree, so it is read whole and first `store.Use`, key `keyGreetingName`, set by `profile:changed`, re-read on `auth:changed`, only while `Settings.Home.UseName`; held empty at its height until answered. The service keeps the name on the account row, asks Apple after first paint, at sign-in and at most daily, applies the first-name rule (`givenName`, `docs/design.md`, "The greeting"), and clears it at sign-out |
| Shelf heads / Shelf kinds | `kit/rule.go` | `kit.RuledHead`, `kit.RuledShelf` (heading, hairline, "See all"/"Show all") replace `kit.Shelf` on Home and Replay; `kit.LedgerNotice` is their ledger band (signed out, offline) `HeroCard` (hero shelf of one item); `itemRows` (roving focus, Space plays, Enter opens, selection, menus) draws the running order (`Inline`), station shelves (two deep) and Recently Played (`Tile` strip); cover shelves are `kit.CoverRow`; `ShelfIndex` is the ledger of the rest. A library playlist arrives with its Library → Playlists cover, resolved by `DiscoverService.libraryCover`; the UI draws `Item.Art` |
| Tracker shelf / Header, states | `home.newReleases`, `releasesShelf` | `Env.NewReleasesShelf` in Home's own `kit.RuledShelf` right after the lead band, "See all" to `/new-releases`; nothing drawn when nothing unread or upcoming. Home decides the first time it sets its shelves in a visit (reset when the page mounts) and only keeps or drops it after; never inserted above painted shelves Fetch time ("Picked for you…", "Couldn't refresh · from…") and Refresh (`RefreshHome`, spinner unless motion reduced). Signed out, offline, restoring, error, empty each have a state; local shelves (Recently played, Recently added, Your playlists) follow |

**Discover**: routes `/new` (Compass, order 15), `/charts` (order 17), `/room/{id}?sort`, `/curator/{id}`, `/multiroom/{id}`, `/grouping/{id}`, `/charts/{chart}?genre&chartId`.

- `bands.go` sorts sections into Songs and albums, Playlists, Radio, Videos, Browse. Every page opens with `masthead` (title, issue line, page controls). **Front page** (`front.go`, `layout.go`): lead card at the column's full width (`layoutFor`, `artHeight`, `artAspect`; banner at most 4:1) with the pager in its caption; a strip of four featured cards a page under it.
- **Rotation**: the lead moves every 7 s on the view's clock (`c.Now()`; tests advance it), cross-fading over 400 ms. It holds while the pointer is in the hero or keyboard focus is in it (`front.keyboard`, from the controls' `FocusVisible`; a click-focused control does not hold), a menu or modal is open, the window is hidden or unfocused (`Env.Window.Focused()`; resumes from a whole interval), or the hero is off screen. It stops under reduced motion. **Contents**: a wrapping row of columns, one per band: its jump button with shelf count over a jump button per titled shelf. From a 1100 DIP page a band's heading stands in a 200 DIP margin column.
- Rooms page by 100 items, charts by 50, as the list scrolls. Registers `Env.Players` for items: a song alone, an album or playlist from its first track, a music video alone, a track shelf as the queue.
- **Charts genre** (`/charts?genre=`) filters Top songs only. The overview's query and body are the overall charts' (`keyCharts("")`), so shelves stay mounted and scrolled. The Genre select sits in Top songs' heading row and the URL keeps the genre. Another genre has its own query (`keyChartSongs`); while it loads the list keeps previous rows (placeholders when none), failure is an in-place error with Try again; "All genres" uses the overview's songs with no fetch. Shelves' "See all" links are the overall charts; Top songs' carries the genre. `/charts/{chart}` keeps its own Genre select in its masthead.

**Radio**: `/radio` (order 18) and `/station/{id}`. The page is Live now (programme guide), then Stations (with "Your stations" when signed in), Shows and episodes, Browse.

- **Guide** (`onair.go` over `timeline.go`, `guide.go`), re-read every 30 s by `refresh`, never per frame: `programmes` joins back-to-back slots of one title; `windowAt` takes the time span the track's width allows; `window.blocks` places and clips programmes, `block.labelOf` keeps words off the now line; `cellsFor` turns a station's schedule into lane cells. **Layout** (`rail.go`): a block is a ruled head, its heading in a rail as wide as the guide's station column (`railW`; sticky, over the content below `railMin`), content beside it, so the guide track, local broadcasters (`kit.StationList`; `liveNow` wraps it) and every band's shelves share one edge. **Station page** (`station.go`): sticky identity column (stacked under `stationSplit`) beside the note of a station Sona can't play, "On air" for a broadcaster, the live schedule as a vertical timeline (`slot`, `rail`, one `Draw` per row), "Plays first" for a track station. Registers the station player and the actions `radio.play-station` and "Create station" (songs, albums, artists with a catalogue ID); invalidates recent stations when a new one starts.

### Catalogue pages (`features/album`, `features/artist`, `features/song`)
`/album/{id}` (`?song=<id>` marks and scrolls to a song), `/artist/{id}`, `/artist/{id}/view/{view}`, `/song/{id}`. A library id reads `LibraryService`, a catalogue id `CatalogService`; a library album or artist with a catalogue id also loads the catalogue page for Apple's sections.

- Every page query is `store.Forever`; each page has a skeleton and `DetailError` with Retry. The album layout follows content width (cover 384, 320, 256 or 168 DIP); its countdown re-reads every minute. `album.go-to`, `artist.go-to`, `song.view-credits` are the song rows' actions. Cross-page links render only where `Env.HasRoute` says the page exists (`kit.ArtistLinks` takes `ArtistLinksOpts{HasRoute}`).

**Item state** (`kit.ItemStates`, `kit/song_itemstate.go`): the one layer for rating, add and remove with toasts and one batched `States` call a frame, for every page, list and the player's rating buttons. `app.New` and `uitest.New` build one `Env.ItemStates`; it follows `library:item-state` (`Remember`) and refreshes library lists when an item joins or leaves. API: `Load`, `Change` (optimistic `store.Set`, cancelling a fetch in flight), `Rate`, `Add`, `Remove`, bulk `RateMany`, `AddMany`, `RemoveMany`; the header's `LibraryButton`, `RatingButtons`.

**Song page** (`frame`, shared by loaded and loading):
- From 860 DIPs of content, cover, title, artists, album and actions sit in a `kit.Backdrop` spine beside the body (details ledger, credits grid, lyrics); the cover is 240, 280 from 1300, 320 from 1600 (`coverSize`, so the picture is asked at three exact boxes). Narrower, a band (cover 136) sits over the body. Width is the scroll container's as last laid out (`kit.PageFrame`; window less sidebar before first layout). People per credit row (1 to 4) come from the room beside the cover (`shapeOf`, `bodyFor`): body 760 wide up to three, 960 with four.
- **A credited name is a link** (`credits.go`: `creditName`, `openCredit`), `RoleLink` "{name}, artist page", only where `Env.Routed` knows both `/artist/` and `/search/artist`; otherwise plain text, part of the credits' selection. Opening, in order: 1. an artist of the song (`services.OwnArtist` over `CatalogSong.Artists`, case and accents ignored): at once; 2. a name already resolved (`pageState.opens`, per song, reset when another song opens); 3. else `CatalogService.CreditedArtist(ctx, name, own)` on a goroutine, answered through `Env.Post`: the artist's ID (`/artist/{id}`) or none (`/search/artist?q={name}`); an error also opens the search and is not kept (`pageState.asking` holds names in flight).
- `pageState.want` is the name clicked last: an answer opens a page only for it and only while `Nav.Path()` is still `/song/{id}`. A lookup shows only after `song.busyAfter` (`creditBusyAfter`, 300 ms, via `After`): a spinner after the name and one `Announce` "Finding {name}…". Why the service searches by name: `docs/apple-music-reference.md`, "Linking a credited person to an artist".
- **Lyrics** are `store.UseLyrics` under `store.KeyLyrics(id)` (`["catalog","lyrics",id]`, always a `services.Lyrics`), the one cache the song page and Now Playing read.

- **Tracklist and layout**: `TrackListState.BlockTop` and `ScrollToBlock` give the album's disc index its jump (work headings are measured from the last frame, so wrapped ones count). The album's margin (disc index, fine print) uses `Element.Sticky` in the listing grid when the previous frame's height fits the pane, first in the tree so Tab meets the index before the songs. The band's dissolve and far-end deepening are `LinearGradient` stops built once per theme and cover. The page scroll has no padding: the band is flush to the pane and each part sets its gutters.

- **Formatting and playing**: Running times, countdown and release dates are `i18n.FormatRunningTime`, `FormatTimeLeft`, `ShortReleaseDate` on the regional format locale (`i18n.Locales()[0]`); relative time is `i18n.RelativeTime` (freshness) or `i18n.RelativeDay` (calendar words), playback time `i18n.FormatDuration`, sizes `i18n.FormatBytes`. No feature keeps its own copy. Collection play goes through `Env.Queue` (`kit.QueueCommands`): `PlaySongs`, `ShuffleSongs`, `PlayVideos`, `QueueItems`, `Replace`, which ask first or offer Undo before replacing a long queue. Features call it on the main thread. Pure logic (compilation rule, writers, classical grouping, release counts, credit titles) and the cover-colour palette (`theme/palette`) have Go unit tests.

## Tests

| Layer | What it does |
| --- | --- |
| Shell | Builds fake modules and drives the view over `uitest`: nav entries, clicks, Ctrl and Alt chords, first paint once, the settings' start page and bindings, slots, text fields keeping their keys. A test pins the real module list in `modules.go`'s order and that a duplicate module ID panics; its golden test runs the real modules over the fixture library |
| Player | Runs the bar over a fake `transport` on a bare `uitest` Env |
| Library | Runs over the full Env (`newPageRig`: the real module's routes, actions and subscriptions over a real `services.Core` on the seeded SQLite library, the fake engine and the fake CDN): every page's data, sort and type in the URL, paging, selection, keyboard navigation, actions and their toasts, sync events, the gate's states. Goldens: Albums, Songs and Artists, light and dark |
| Fetches | Waited for with `Session.Until` (a deadline); everything else advances the tester's clock |

**Hermetic tests.** A `uitest` Core is hermetic: whatever the machine holds (a signed-in keyring, a network, a session bus, Sona's settings), the services see none of it.

| Seam | What the test gets |
| --- | --- |
| Keyring | `Harness.Keyring`, an empty in-memory secret store handed over `Deps.Keyring` |
| Network | `Harness.Network`, the one `http.RoundTripper` behind every HTTP client the Core is built with (`Deps.Transport`, the artwork cache's client, the auth manager's). It serves the fixture CDN's host and what a test adds with `Serve` or `ServeHandler`, and fails any other request at once with an `ErrOffline` naming the method, host and path (a `net.Error`, classed `network` by the services); `Network.Blocked` lists what it refused |
| Environment | `uitest.New` points `HOME` and the XDG directories at the test's temporary directory, and `DBUS_SESSION_BUS_ADDRESS` and `DBUS_SYSTEM_BUS_ADDRESS` at a socket nobody listens on. The `Platform` the Core gets is empty, so no MPRIS, notification, power or autostart code runs. No Discord application and a made-up Last.fm key. The cache directory is one per user (`<user cache>/sona-tests/uitest`), kept between runs, because MyGo registers the interface font once per process from a file written there |
| `http.DefaultTransport` | The same `Network` for the length of the test (loopback excepted, for `httptest`; restored afterwards) |

A new service that reaches outside the process takes the seam from `Deps` (`Env.gated`/`Env.transport` for HTTP, `Env.openSecret` for a keyring secret), never `http.DefaultClient`, `store.OpenSecret` or a platform package directly, and adds its case to `uitest/hermetic_test.go`.

### End-to-end smoke

`e2e/` (build tag `e2e`) is the built app seen from outside.

```bash
headless -- go test -tags e2e ./e2e/...   # the devenv `e2e` script; CI job "E2E (headless sway)"
```

- It starts a headless sway with a private session bus and AT-SPI bus (`e2e/headless.sh`), builds `bin/sona-e2e` with `-tags probe,sqlite_fts5` (MyGo's automation plugin, a fake playback engine, and an HTTP seam sending all traffic to a local server of the fixture's covers: `cmd/sona/e2e_probe.go`, `SONA_E2E=1`, `SONA_E2E_CDN`), starts it on the fixture profile with no network and drives it through the automation socket (`e2e/automation`).
- The flow: first paint, Albums listing the fixture albums, a click on an album's play button, the player bar playing, Space pausing and resuming, a captured PNG, a clean quit on SIGTERM.
- A second test reads the shell's landmarks (application and window, sidebar link, history buttons, page region, album play buttons, the player's transport and sliders) from the AT-SPI bus by role and name (`e2e/atspi`).
- `E2E_OUT=<dir>` keeps the capture and the app's stderr; `E2E_BIN` skips the build. The probe build never ships (`probe` and `mygo_noinspector` exclude each other).
