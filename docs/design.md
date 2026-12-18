# Sona design direction

The visual rules for Sona's interface: type, colour, shape, motion and how each page is laid out. Read it before you change how anything looks. The tokens live in `internal/ui/theme/tokens.json`; change them there and here together.

## Thesis: the label's house style

A record label sets every release through one template: one typeface, one catalogue line, a quiet board, the cover as the only picture. Sona works the same way.

- The chrome is a neutral grey board in one grotesque.
- The colour on screen comes from the music: cover art, and backdrops pre-blurred from it in Go.
- The interface owns one spot colour (amber) and spends it on one job: showing where the music is.
- Refused: near-black with a brand accent on every control, and frosted glass over blurred artwork.

## Principles

1. **Fast before pretty.** Nothing visual may cost first paint or scroll smoothness (`docs/architecture.md`, "Performance"): layout, text shaping and image work stay out of every frame.
2. **The cover is the colour.** Chrome stays neutral so artwork reads true.
3. **The spot colour means "playing"** (amber in Sona's own theme): the now-playing row, the play control, the progress fill, the active queue item. Navigation selection, focus and primary buttons never use it. Another theme may pick another spot colour; it means the same (Themes). On an album page the cover's accent does the spot colour's job (Album page).
4. **Native to the desktop.** Light and dark follow the system; everything works from the keyboard; dense enough to tile at half width beside an editor.
5. **Honest states.** Signed out, syncing, offline, no CDM: each is said plainly where the missing data would be.

## Type

One family: **Schibsted Grotesk** (variable TTF, SIL OFL 1.1), embedded in `internal/ui/theme/fonts` and registered by `theme.RegisterFonts` before the first window opens. No network fetch.

| Role             | Size / line       | Weight  | Use                                        |
| ---------------- | ----------------- | ------- | ------------------------------------------ |
| Collection title | 32 / 36, -0.02em  | 700     | Album, artist, playlist name in its header |
| Page title (h1)  | 24 / 30, -0.015em | 650     | For You, Songs, Settings                   |
| Section          | 16 / 22           | 600     | Shelf titles, settings section titles      |
| Body             | 14 / 20           | 400–500 | Nav, row titles, form labels               |
| Secondary        | 13 / 18           | 400     | Artist and album columns, descriptions     |
| Meta             | 12 / 16           | 450     | The catalogue line, durations, timestamps  |

- Six sizes, three weights in practice (400, 600, 700). No uppercase labels, no letter-spaced small caps, no monospace.
- Numbers that update or align (durations, track numbers, counts, progress) use tabular figures: `theme.Figures`, or `theme.Tabular` for hand-styled text; an input keeps `FontFeatures("tnum")`. The helpers keep the comma and point at their own width (the font's `tnum` would open a gap after the comma of `1,512`) and centre the colon in `3:20`.
- **The catalogue line**: every collection header and the now-playing bar carry one meta line in one form, `Album · 2008 · 10 songs, 42 min`. Middle dots, sentence case, tabular figures.

### Wording and case

| Case | Where |
| --- | --- |
| **Title Case** | Page titles (h1), section and shelf headings, sidebar groups and sections, nav items, dialog and sheet titles, tab names, settings pages and groups, column headers, window and tray titles ("Made for You", "Songs in Your Library", "Keyboard Shortcuts") |
| Sentence case | Buttons and menu items ("Add to library"), body text, descriptions, hints, toasts, errors, empty-state titles, the catalogue line and other meta lines |

- Title Case style: a, an, the, and, but, or, for, of, on, in, to, by and at stay lower case unless first or last; every other word is capitalised ("From", "With", "Your"). A name or word that already has capitals (EPs, DJ, ListenBrainz) keeps them.
- Apple's names (shows, stations, artists, albums, playlists, curators) are shown exactly as Apple sends them, never re-cased.
- `go test ./cmd/i18ntool` (`TestUITitlesAreTitleCase`) fails on a title not in Title Case. It finds titles by where they are put (`titleSinks`, `titleFields` in `cmd/i18ntool/titles.go`): register a new heading helper there.

## Colour

Restrained chrome, colour from artwork, one spot colour with one job. Token names carry a `--` prefix here; in code they are `theme.C("ink")` and the like.

| Token            | Light     | Dark      | Role                                                 |
| ---------------- | --------- | --------- | ---------------------------------------------------- |
| `--ground`       | `#f5f5f5` | `#141414` | Content canvas                                       |
| `--surface`      | `#ededed` | `#191919` | Sidebar, top bar, now-playing bar                    |
| `--raised`       | `#ffffff` | `#212121` | Menus, dialogs, popovers, inputs                     |
| `--hover`        | `#e6e6e6` | `#262626` | Row and nav hover                                    |
| `--active`       | `#dedede` | `#2e2e2e` | Selected nav item, pressed                           |
| `--line`         | `#dbdbdb` | `#2a2a2a` | Structural 1px lines                                 |
| `--control-line` | `#878787` | `#707070` | Input and outline-button borders (≥ 3:1)             |
| `--ink`          | `#181818` | `#f0f0f0` | Primary text                                         |
| `--ink-muted`    | `#585858` | `#aeaeae` | Secondary text                                       |
| `--ink-faint`    | `#5e5e5e` | `#a5a5a5` | Meta, placeholders                                   |
| `--amber`        | `#ad7700` | `#f0b43c` | Spot fill: play button, progress, now-playing marker |
| `--amber-ink`    | `#845500` | `#f0b43c` | Amber as text or icon on the ground                  |
| `--on-amber`     | `#1a1405` | `#1a1405` | Glyphs on an amber fill                              |
| `--danger`       | `#b42318` | `#f0705f` | Errors and destructive actions only                  |
| `--positive`     | `#1c6943` | `#5cc48c` | Success states only                                  |

- Sona's own board is neutral grey (OKLCH chroma 0): no cream, navy or violet. That rule is Sona's own themes', not the community palettes' (Themes).
- The primary button is ink-filled, not amber.
- Focus ring: 2px `--ink` at 60% (the `ring` token) outside the control, everywhere (≥ 3:1 on every background tone). Selection is amber at 15% (`selection`); the caret is `--amber-ink`.
- Contrast floors (WCAG AA, `site/src/content/docs/contributing/accessibility.md`): text tokens ≥ 4.5:1 on every background up to `--active`; `--control-line` and the ring ≥ 3:1. Slider thumbs are always shown: the thumb, not the fill colour, marks the value.
- The kit's role names (`background`, `primary`, `muted`, `ring`, …) are tokens in `tokens.json` too, mapped onto these, so components read one palette without per-component overrides.

### Themes

The table above is Sona's own theme (`sona`): `tokens.json` is its whole document, and every other theme is a set of overrides of it (`internal/ui/theme/themes/*.json`, and user files, `site/src/content/docs/reference/theme-format.md`). A token a theme leaves out comes from `sona`. Every light/dark difference is a token (`scrim`, `input-bg`, `switch-off`, `dialog-border`…); the kit has no `theme.Dark()` branch for a colour.

| Theme | Looks | Spot colour |
| --- | --- | --- |
| `sona` | The default, light and dark | amber |
| `graphite` | A cooler neutral board | sky blue |
| `paper` | A warm neutral board, grey not cream | teal |
| `contrast` | White or black board, strong lines and ring, every text colour at 7:1 | blue (light), yellow (dark) |
| `oled` | Dark only; `#000000` ground | blue |
| `catppuccin`, `nord`, `gruvbox`, `solarized`, `rose-pine`, `tokyo-night` | Community palettes, light and dark | peach, frost, yellow, yellow, gold, orange |
| `dracula` | Community palette, dark only | pink |

- **Sona's own themes** (the first five) keep a neutral board: no tone strays more than a few levels from grey (a test holds them to it). Community presets map their project's palette onto Sona's tokens, keep their own hues and credit the project in `author`. Where an exact value fails the floors, that token moves in lightness only, and the file's `$comment` lists each change.
- **An accent** picks the spot colour for Sona's own themes (Settings → Appearance, under the gallery): "Theme default" or up to six named hues (Amber, Gold, Lime, Sky, Teal, Rose), each a designed light and dark set stored in the theme file and offered only when theme and accent pass `theme.Validate`.
  - It changes `amber`, `amber-ink` and `on-amber` only. It is a radio group of swatches with names and a check (never colour alone), kept per theme (`accents`).
- **A theme may change the spot colour** (`amber`, `amber-ink`, `on-amber`; `play`, `play-ink`, `on-play` follow). It still means "playing" only: a theme whose `primary`, `ring`, `active`, `hover` or any other kit role resolves to the spot colour is refused. `palette` reads its six colours (ground, hover, active, ink, spot, on-spot) from the current theme.
- **A theme that fails is refused, not adjusted.** `theme.Validate` is the one rule set, for the built-ins' tests and for user files at run time. The floors:
  - Text tiers, the spot colour as text and the status colours: 4.5:1 on every tone up to `--active` and on a selected row (ink at 12%).
  - `--control-line` and the ring: 3:1. Avatar tones: 4.5:1. The backdrop scrim: 0.8 or more.
  - The spot fill: 3:1 against ground, surface and hover (WCAG 1.4.11; the play disc is a graphical object); `--on-amber` 4.5:1 on it.
  - `--ink` and `--ink-muted`: 4.5:1 on the selection (spot at 15%) over ground, surface and raised. 15% is the most that holds in every built-in theme and accent. Selection stays distinct from the neutral hover and active.
- **A one-variant theme pins the appearance** (`oled`, `dracula`): Settings → Appearance disables the mode row and says so. The gallery is cards (a miniature window drawn from the theme's tokens, name, a line, "Dark only" where it applies) in two groups, "Sona's own" and "Community palettes", then the user's files.

## Space and density

| Token | Value | Use |
| --- | --- | --- |
| `space` | 4px base (`1` = 4, `2` = 8, `3` = 12 … `16` = 64) | Every gap and padding |
| `control` | 32px | Top-bar search, buttons |
| `control-sm` | 28px | Compact icon buttons |
| `sidebar` | 232px | Sidebar width |
| `top-bar` | 48px | Top bar height |
| `player-bar` | 72px | Now-playing bar, full width |
| `gutter` | 32px (`gutter-narrow` 24px under 960px wide) | Content gutter |
| `nav-row` / `nav-pitch` | 32px on a 34px pitch | Nav rows |
| `nav-icon` | 16px | Outline icons at 1.5 stroke (SF Symbols on macOS for those "Icons" names), 10px to the label |
| `track-row` / `track-art` | 44px / 32px | Track rows and their artwork |
| `tile-min` | 160px | Album and playlist cover tiles |
| `tile-gap-x` / `tile-gap-y` | 24px / 28px | Gaps between tiles |
| `window-min-width` / `window-min-height` | 940 × 600 | Minimum window; the layout holds at half of a 1920 screen |

- Track rows: no zebra striping, no dividers; hover is a `--hover` fill at radius 6.
- Tiles carry the title at 14/500 and the artist at 13 muted under the cover.

## Shape and depth

| Radius token | Value | Use |
| --- | --- | --- |
| `sm` | 4px | Artwork |
| `md` | 6px | Controls, hover fills |
| `lg` | 8px | Menus, dialogs, panels |
| `full` | circle | Avatars and the round play button; nothing else is pill-shaped |

- Surfaces separate by a tone step or one 1px `--line`, never both.
- Shadows only on what floats (menus, dialogs, toasts): the `float` shadow, 8px down, 24px blur, black at 12% in light and 40% in dark.
- No gradients, no glows, no glass. Two exceptions: the album band's dissolve and far-end gradient (Album page), and the OS's window material behind the sidebar (Window material), never drawn by Sona.

## Icons

- Lucide outline icons (`theme.Icon`) at 16px in controls, 14px in dense rows, 12px beside meta text, in the colour of the text they sit with.
- Solid forms only for what is on or plays: every play triangle (`kit.PlayGlyph`: amber disc, cover wash, track number cell, station row; never a bare outline triangle), a favourite star, a set thumb, a running sleep timer.
- **macOS** draws the transport and common controls as SF Symbols (map in `theme/symbols.go`: play/pause, previous/next, shuffle, repeat, speaker, queue, search, close, more, add, delete, favourite, chevrons). Every other icon and Sona's own glyphs (`hat-glasses`, `disc-3`, the brand mark) stay Lucide.
  - A symbol takes the Lucide icon's box (16, 14 or 12), drawn at its natural scale over 1.2 times the box, at the Regular weight (matches the 1.5 stroke). Transport and speaker are solid; the rest are outlines.
  - One colour per symbol, the token the icon had: no multicolour or hierarchical symbols. A symbol does not ease its colour with its button's face.
- Linux and Windows keep Lucide everywhere, and the golden images are Linux's. The Play triangle is the exception to "the system's shape": `theme.symbolTune` shifts `play.fill` right (4.4% of the glyph) and draws it 5.5% smaller so its mass sits where Lucide's does; `TestPlayButtonsTriangleIsOpticallyCentred` pins it on every system. The sidebar shuffle's pixel reading stays Linux's (`site/src/content/docs/contributing/test.md`, "Update golden images").

## Artwork

- Square, 4px radius, a 1px line at 6% ink drawn just inside the edge (`ArtOpts.Edge`) so pale covers do not dissolve into the ground. Other shapes: video frames 16:9, hero cards 1060:608, bricks 2:1, page banners their own 2.4:1 or 4:1.
- Always requested from Go at the exact rendered box (size × window scale; grid tiles at their exact width, never rounded up) as `/art/<key>/<w>x<h>.jpg`, resolved in one place (`kit.ArtLoader`, `internal/ui/kit/artloader.go`) and decoded off the main thread, covers on screen first. The box is fixed before the picture arrives, so rows never shift.
- **A play glyph over a cover** (track row cover, Home rows, the sidebar's shuffle) sits on a ground-coloured wash, `kit.ArtworkWash`: 70% for a row's 40px cover, 85% for a small one (the sidebar's 20px). Nothing else dims a cover.
- **A tile's overlays follow the cover's whole box.** A fluid tile's cover height is rounded to whole DIPs (`coverArtHeight`, as `ArtBox` does) and the play disc, play mark, release badge (8px from the bottom-left) and a wide card's disc (12px) are placed from that height.
- Missing art: a `--hover` square with a 40%-ink outline music glyph centred. People never get this glyph (People).
- **Mosaic**: a playlist Apple rendered no cover for gets one Go composes (`internal/artwork/mosaic.go`): the first four distinct album covers in track order as a 2×2 grid, edge to edge, each the centred square of its cover. Fewer than four distinct covers show the first whole. No track artwork keeps the missing-art square. The UI sees an ordinary `/art/` path.
- **A playlist's cover is the user's to change** (*Change cover…* in a library playlist's menu, *Cover* in the editor). Apple's web API cannot store one (`docs/apple-music-reference.md`, "Playlist artwork"), so the choice is kept on this computer.
  - The picker (`internal/ui/features/playlist/covers.go`) is a dialog: a notice first (`kit.InfoLine`, info icon, "Only in Sona: Apple Music can't keep covers set here.", on a `hover` wash, also the dialog's accessible description), then tiles in four columns (92 DIP covers with names), a radio group: ring, check and heavier name mark the choice. A choice applies at once everywhere; there is no Save, only Done. Below: *Choose an image…* (system file chooser; hidden with a sentence where there is none), *Remove my image* once one is kept, and the limits shown beside the button.
  - **Automatic** is Apple's generated cover (a playlist with songs and no photo); **None** is the missing-art square; **Your image** is cropped to its centre square, scaled to at most 1024 px, stored as JPEG (JPEG or PNG in, up to 20 MB and 40 megapixels, at least 300 px each way; photo orientation honoured, transparency onto white).
  - **Apple's nine designs** of the generated cover, in Apple's order: Gradient, Disc, Split, Bars, Fold, Eclipse, Arcs, Dots, Haze (Sona's names), drawn by Apple's CDN with the playlist's colours and current name. Offered only while Apple generates the cover; the picker says so when they are absent.
- The cover is never cropped, tinted or overlaid with text, with one exception: an album not out yet carries its release date ("Out 19 Nov") in a small `--raised` chip at the bottom-left, where a playable tile's play control sits.
- **Hero cards** (the untitled "Featured" row) fill Apple's card shape, 1060:608, with the 4:1 `subscriptionHero` art centre-cropped by the CDN. A card without a banner shows its cover whole on its background colour. **Bricks** (a category row such as Discover's "New for November") are cropped to 2:1 the same way; a square banner is cut to the frame too. No blur, flat colour or per-frame image work.

## Backdrops (pre-blurred in Go)

The artwork service renders, per cover, a tiny pre-blurred JPEG (~32×32, heavy Gaussian blur, saturation kept). The UI never blurs anything itself.

- **Where**: behind the now-playing bar, mini player, now-playing view, full-screen lyrics, collection headers (playlist, artist), the album band when the cover's colour is unknown, and the top of Home (from its lead pick).
- **How**: `kit.Backdrop` (`internal/ui/kit/media_backdrop.go`) fills its box with the cover's dominant colour, then draws the tiny image over it at 110%. A solid scrim sits over it: `--surface` (bar, mini player) or `--ground` (views, headers) at `--backdrop-scrim`, 92% light and 86% dark. The result is a wash, never a recognisable picture.
  - Text sits on the scrim, so contrast is the scrim's. It is the floor at which `--ink-muted` and `--ink-faint` stay ≥ 4.5:1 over any backdrop (black in light: 91% on surface; white in dark: 85%). One value per theme, never lowered per surface.
- **Change**: a new track's backdrop fades in over 300ms (the one authored motion moment); images are decoded before the swap.
- **Beat** (Now Playing, Full-Screen Lyrics): while a song plays and its band levels are known (`docs/architecture.md`, "Band levels") the wash moves with the music, all under the scrim, none over it. **Bass** swells the picture from its centre by up to 5.5% and draws it a second time over itself at up to 70% (lighter under a dark scrim, deeper under a light one; `cover.pulse`); **mids** slide it towards the end edge by up to 3% of the box's width; **highs** lift it by up to 2.5% of its height. Envelopes (rise / fall): bass 70 / 300ms, mids 160 / 500ms, highs 240 / 800ms.
  - The scrim is never lowered and nothing is drawn over it. The glow stops at white under a dark scrim and black under a light one (the covers the 4.5:1 is computed against), and no pixel changes by a tenth of the range (WCAG 2.3.1). The pose stays 2% inside the picture's margin so its darker edges never show; anything painted to match the wash (the lyric sheet's fades) follows its glow.
- **Banned**: any live blur on anything larger than an icon, and any blur on scrolling content. The window material is the OS's, not a Sona blur.
- **Reduce effects**: no backdrops; surfaces are solid tokens.

## Window material (macOS, Windows 11)

The sidebar lets the OS's window material through: Liquid Glass on macOS 26, the sidebar material on macOS 14 and 15, Mica on Windows 11 22H2+ (build 22621). The system draws it; Sona draws nothing of it. Linux and older Windows have none.

- **The sidebar only.** Top bar, page, player bar, menus, dialogs and Now Playing stay solid. The 1px `--line` still separates sidebar and page.
- **A tint keeps text readable.** The sidebar lays `--surface` over the material at the least opacity, in 5% steps, at which `--ink`, `--ink-muted` and `--ink-faint` keep 4.5:1 over every measured sample (`internal/ui/app/material.go`: `glassSamples`, `micaSamples`; black, white, grey and saturated desktops, active and inactive).
  - Sona's own theme gets 80% in light and 70% in dark over the Mac's materials, none over Mica (stays within a few steps of its grey whatever the wallpaper). A theme whose text needs more than 95% gets a solid sidebar.
- **Light and dark as Sona is**: the app's appearance follows Sona's mode (or a one-variant theme), so the material, window buttons and system menus match Sona's tokens, whatever the desktop's mode.
- **Solid where asked**: Reduce effects and the desktop's Reduce Transparency (Windows: Transparency effects) make the sidebar solid `--surface`.
- Windows draws Mica only in the active window; an inactive one shows its plain grey, which the samples include.
- The mini player has no material; on macOS its frameless window has 20px rounded corners.

## Motion

| Motion token | Duration | Use |
| --- | --- | --- |
| `press` | 100ms | Small fades and turns (chevrons, hover glyphs) |
| `feedback` | 120ms | Hover and press: background, colour |
| `route` | 150ms | Route content |
| `float` | 160ms | Menus and floating surfaces |
| `tooltip` | 400ms | A tooltip shows once the pointer has rested this long (`Theme.TooltipDelay`); after one goes, the next shows at once |

- Durations live in `tokens.json`. The backdrop crossfade is 300ms.
- Lyrics share two more: `climb` (600ms, `out` curve: each line glides to its place after a 60ms wait per line it trails the sung one, 4 lines at most) and `drift` (40s, `in-out`, full screen only: the wash moves a few percent and back). Both are poses (`AnimatePose`): transforms and fades that only paint.
- Easing is `cubic-bezier(0.16, 1, 0.3, 1)` (exponential out, the `out` curve). No bounce, no layout animation, no scroll-linked effects.
- **Motion paints only.** A fade, pose or loop that animates a style, and a Draw callback, never remake the view; a `ui.Dynamic` woken by a timer would, so none is. A Draw callback works its pose out from the clock and asks for the next paint (`kit.AnimationFrames`; `kit.AmbientFrames` for slow motion).
  - Long work shows a still icon and progress that moves when the work does (library sync: the bell's bar, the notification row's bar and count).
  - A spinner (`kit.ButtonOpts.Spin`, `kit.SpinIcon`) is paint-only: the icon is drawn rotated by the frame's clock, once a second; still under reduced motion. Use it only for waits of a second or two (it keeps the window painting at 60 fps).
- **Slow motion is capped at 60 paints a second** (30 on a CPU rasteriser) via `kit.AmbientFrames`: the gap's dots, the equaliser, the spinner, the skeleton pulse, the seek playhead. What the eye follows closely keeps the display's rate (`kit.AnimationFrames`): the lyric sweep's letters, anything that follows the pointer or a drag.
- **Video** paints alone. A motion cover (Linux) paints each decoded frame from `Draw` at the clip's own frame time; the music video surface paints each picture it takes (≤ 60/s, none while paused). On macOS and Windows a motion cover is MyGo's `ui.Video`, whose frames repaint only the elements showing it (`docs/architecture.md`, "System players").
- The desktop's reduced-motion preference, the Reduced motion setting and reduce-effects all make the kit skip transitions and animations (`theme.ReducedMotion()`). `theme.Apply` hands the two settings to MyGo (`ui.Context.SetMotion`), so its own router transitions, list moves and smooth scrolls stop with them.

## Reduce effects

A setting (Settings → Appearance, persisted as `reduceEffects`; the UI reads `theme.ReduceEffects()`). It is the recommended setting on software rendering. With it on:

- no backdrops, solid surfaces only (the album band is one flat colour ending square; on macOS the sidebar is solid and the window has no material);
- transitions and animations off;
- the same layout and colours otherwise, so the mode is never a degraded look.

## Motion on battery

Motion artwork and ambient motion (Full-Screen Lyrics' wash, the immersive washes' beat reaction, the Replay reel's drift) pause on battery. The setting "Keep motion on battery" (Settings → Appearance, `motionArtwork.keepOnBattery`, off by default) turns the pause off:

- Title: "Keep motion on battery". Description: "Keeps motion artwork and the moving backgrounds, like the one behind Full-Screen Lyrics, going on battery power. Uses more battery."
- The row exists only where the platform reports power state (`Capabilities().PowerState`). Under Reduce effects it is disabled and says "Off while Reduce effects is on.", as Motion artwork's row does.
- With it on, the computer counts as on mains power for every gate (`kit.MotionPolicy`: `Allowed`, `Ambient`), at once, with no rebuild. The Motion artwork row stops saying "Paused on battery power." (so does the setup's Appearance step).
- Diagnostics still shows the real power source: a "Keep motion on battery" row (On or Off), the Power row reads "On battery: motion artwork keeps playing" (a success) while it is on, and the Motion artwork verdict never blames battery then.

## Lists

- A list that can exceed ~200 rows (library songs, albums, artists, long playlists) builds only the rows in view and a few beyond (`kit.Pane` or the list's own `ui.Scroll`). The content pane is the scroll element; the shell never scrolls. Row heights are fixed (44px, or the grid's computed height) so virtualisation never measures.
- **A cover's play control fades in** on hover or keyboard focus over `press` (`kit.Fade`; at once under reduced motion): a track row's cover wash, a wide card's disc, a tile's disc. It stays in the accessibility tree while hidden.
- **The playing track's row is marked in place** wherever it appears: its index is replaced by an amber equaliser (`kit.EqualiserBars`) and its title takes `--amber-ink`, kept while the list scrolls or re-sorts.
  - While a song plays the glyph is a level meter: left to right the **bass**, **mids** and **highs** of what is heard (same order in right-to-left languages). Each bar rises at once, falls slowly, between a quarter and all of the height, and follows the position heard (`docs/architecture.md`, "Band levels"). Where levels are unknown (engine can't measure, loading) the bars loop on periods of their own (0.8 to 1.1 s, none a multiple of another, no randomness).
  - A bar's top edge moves by fractions of a pixel: the bar is squeezed from its foot, not resized (a resized rectangle snaps to whole device pixels at 1x).
  - The glyph repaints alone at the display's rate: a playing song costs no build or layout of the page.
  - Paused, the bars drop to 2px stubs over 300 ms (ease-out) and lift again over the same time on play. Settled, the glyph asks for no frames.
  - Under the Now Playing view or full-screen lyrics, and under reduced motion, the bars hold still at 60, 100 and 40%; a pause drops them at once.
- **An uploaded song is marked where it sits.** A library song with no catalogue copy (`services.Song.IsUpload`) gets an **Uploaded** badge after its title, beside the explicit mark: `kit.UploadedBadge`, the outline `Badge` with the upload glyph, 20px high.
  - It shows in every list of songs (track lists, track shelves, search results, best match and suggestions, the queue incl. the playing row). The row's accessible name says it after the title ("Demo, uploaded"; in the queue after the artist: "Demo, Mia Vale, uploaded").
  - The one place it is left off (`TrackListOpts.HideUploadMark`) is a record whose songs are all uploads.
  - An upload has no catalogue page: its menu has no Copy link, View credits or Create station, and its row opens no song page; it plays in place.
- **Queue rows** have one menu (right-click, Shift+F10, Menu key, or the ellipsis button sharing the hover/focus slot with Remove): Play, Play next, Move to end, then Remove. An item that would change nothing is left out (no Play next on the song right after the current, no Move to end on the last of the user's); the playing song has no menu; AutoPlay and station rows keep their place (Play and Remove only). A move is announced ("Airbag: moved to position 2 of 6") and focus stays on the row.
- **A queue row's title and artist are links, as the bar's are** (title: the song in its album or a video's page; artist: their page; the playing row also links its album), as pointer shortcuts matched against the row's own click so the row can still be dragged by them: the list stays one Tab stop. A song with several artists keeps its artist plain. "Playing from <station>" is a Tab stop.
- **The queue panel is a running order in three groups**, each under a 14/600 heading and each its own list for assistive technology:
  - **Now playing**: one 72px row on `--hover` at radius 8 (cover 56px, title 14/600 `--amber-ink`, artist and album under it, equaliser at the end).
  - **Next**: songs after it, 52px rows numbered from 1 in `--ink-faint` tabular figures; a draggable row's grip replaces the number under pointer or focus. The detail line says how many follow ("3 songs after this one") or the station it plays from, as a link.
  - **The station's or AutoPlay's part**: its own heading, numbered on from Next.

### Several artists

A song or album with several artists keeps Apple's artist string ("The Kid LAROI & Justin Bieber") as the text and decides nothing silently: the first artist is never taken for the rest, and a compilation under "Various Artists" is plain text.

- **One artist is a link** (underlined on hover). **Several are one control** that looks the same at rest and underlines on hover, and opens a menu of the artists: `--raised`, radius 8, `float` shadow, rows like the item menu's, no icons, starting under the text's start (above if no room). The row under pointer or keys takes `--accent` (the keyboard's also the ring). No chevron on the text.
- Used for the artist in the player bar, Now Playing, the video caption, track list artist columns and shelf rows, album/song/video headers and a station's songs. In a list it is not a Tab stop; Shift or Ctrl click selects the row.
- The song menu's "Go to artist" is a sub-menu of the artists when there are several.
- **"Add to playlist" is a sub-menu in every item menu** (song, album, playlist, selection). Hover or Right opens it; Left or Escape closes; the pointer can cross rows diagonally toward an open sub-menu (it rests 300 ms or leaves the triangle to switch).
  - Order: *New playlist…* first (with a plus; opens the new-playlist form and the playlist is made with the items), a rule, then editable playlists: those Apple lists as recently used (≤ 5), then the sidebar's order, folders before playlists.
  - A folder is a row with a folder glyph and chevron opening its own sub-menu (a folder with nothing editable is left out). Two levels deep; a deeper level, or one of more than fifteen rows, ends with *More playlists…* (opens the picker).
  - Choosing a playlist adds at once with a toast and its *Open*. Rows are plain labels (no cover or count). Until playlists are read, or when none exist, the row is plain and opens the picker.

## Choosing and playing: the interaction table

One rule governs every list, shelf, row and tile that shows an item (song, album, playlist, artist, station, music video, curator, editorial card, link):

- **Choosing an item opens it.** A click, or Enter on the focused item, goes to its page, a song's too. An item with no page does what it is: a station with no page plays, a web-only link opens the browser, and the cue says so.
- **Play plays.** A Play control (cover disc, row triangle, the amber disc beside a best match) starts the item and does nothing else. Nothing else starts playback except a track row.
- **A track row plays.** A row of songs (album, playlist, library, a shelf's rows, search's Songs) is the one place a double-click or Enter plays. Click selects; Shift or Ctrl+click and Ctrl+Space select more.
- **Space has one rule.** It selects where the list selects (Ctrl+Space toggles), plays where the item is itself a Play control (a page-less station) or the list's hint says "Space plays" (Home's strip and lead rows), and does nothing on a link. It never opens.
- **Choosing or playing from a result is remembered.** A tile's Play, a link tile, a station row and a track shelf's artist link call `OnOpen`, so search's "Recently searched" fills however the item was chosen.
- **A modifier never does something the cue doesn't hint at.** Shift, Ctrl or Cmd+click selects where the list selects and does what the plain click does where it cannot, never both and never nothing; Shift+Enter plays only where the control shows it.

  | List | Selects on Shift/Ctrl/Cmd+click | A modified click on |
  |---|---|---|
  | Cover tiles with an Item (`CoverShelf`, `ItemGrid`, library and search tiles) | yes | the tile selects it |
  | Cover tiles with no Item (curator, room, web link) | no | opens as a plain click |
  | Track lists, track shelves, Home's rows | yes | a row, and its artist and album links, select the row |
  | Wide cards, link-list tiles, station rows | no | opens or plays as a plain click |
- **Artists and curators open only.** No player is registered for them, so no tile, card, row, best match or lead pick draws a Play control for them (nor a disabled one): "play an artist" has no single meaning, and the artist page offers Play top songs, Shuffle and Play library songs. A Play control exists exactly where `ItemPlayers.CanPlay` is true; a withheld explicit item shows it disabled.
- **A page that is not routed is plain.** A tile keeps no underline; a wide card, link tile and the artist's latest-release slip are not built as buttons at all (no tab stop, pointer, hover or navigation).
- **The cue says what the choice does.** A link (underline on hover, a chevron on the active row) opens; a play triangle or disc plays; an arrow out leaves Sona.
- **A More button and the menu agree.** Every surface with a "More for …" button opens the same menu on right-click (on the row or a link in it) and on Shift+F10 or the Menu key while its opener has focus (the button is not a Tab stop); `TestInteraction…` pins it for every kit surface that has the button. Curators, rooms, groupings and link-list tiles have no registered action, so no button and no menu.

The tables are what the code does. They come from the `TestInteraction…` tests (one or more per surface, in each package's `interaction_test.go`, `ui.Tester` tests that click, double-click and press keys). A test that pins a departure from the rule has a `// DEPARTS:` comment at the assertion. Right-click menus are recorded by presence only.

Unless a cell says otherwise: Shift+Enter does what Enter does or nothing, Space follows its rule, a double-click is two clicks, and "menu" is opened by right-click, Shift+F10 or the Menu key.

### Tiles, cards, rows and lists that show items

| Surface (component) | Item | Click | Double-click | Enter | Shift+Enter | Space | Play | Menu | Cue |
|---|---|---|---|---|---|---|---|---|---|
| Cover tile: shelf, grid, library, search tiles (`kit` `CoverShelf`, `ItemGrid`) | song, album, playlist, video, station with a page | opens | opens (twice) | opens | none | none | disc, on hover and focus | yes | link, title underlines on hover |
|  | artist, curator, room, grouping | opens | opens | opens | none | none | none | artist yes, curator no | link |
|  | upcoming album | opens | opens | opens | none | none | none, release badge in its place | yes | link, "Out 19 Nov" |
|  | station with no page | plays | plays | plays | plays | plays | none: the tile is the control | yes | button "X Play" ("X Pause" while it plays; a press pauses), play (pause) mark on hover |
|  | web link | opens the browser | twice | same | none | none | none | no | link, arrow out, named "X Opens in your browser" |
|  | unrouted page | none, no underline | none | none | none | none | disc | yes | group |
|  | any with an Item, Shift/Ctrl+click | selects | | | | | | | |
| Wide editorial card (`WideRow`: Home heroes, Discover and editorial bricks) | any page kind | opens, modifier ignored | opens | opens | opens | none | disc, except artist and curator | More button and right-click, Shift+F10, Menu key | link |
|  | station with no page | plays, pauses while it plays | twice | same | same | same | none: the card is the control | as above | button "X Play" / "X Pause", play (pause) mark after the title on hover and focus |
|  | web link | opens the browser | twice | same | none | none | none | none | link, arrow out, named "X Opens in your browser" |
| Link list tile (`LinkList`: "More to Explore") | page link | opens, remembered (`OnOpen`) | opens | opens | opens | none | none: a plain link, even for a station with a page | none | link |
|  | station with no page | plays, pauses while it plays | twice | same | same | same | none | none | button "X Play" / "X Pause", mark after the title |
|  | web link | opens the browser | twice | same | same | none | none | none | link with arrow out, "X Opens in your browser" |
| Station list (`StationList`, Radio's "Live now") | station with a page | opens | opens | opens | opens | none | ghost play button; the equaliser replaces it while playing and is the pause and resume button, "Pause X" | More button, right-click, Shift+F10, Menu key (a station that cannot be played too: right-click on the row) | link |
|  | station with no page | plays, or toggles while playing | twice | same | same | same | none | as above | button "X Play" / "X Pause" |
| Track shelf rows (`TrackShelf`: Top songs on artist pages, Home's songs) | song | selects | plays from the row, the shelf is the queue | plays | none | selects | cover button | More button, right-click, Shift+F10, Menu key | list item, hover fill |
|  | artist link in the row | opens the artist | twice | n/a | n/a | n/a | n/a | n/a | underline on hover |
| Track list rows (`TrackList`: album, playlist, library, search Songs, charts) | song | selects | plays from the row | plays | none | selects | number-column button | yes, also on the artist and album links | row; link cells underline |
|  | artist or album cell | opens | twice | n/a | n/a | n/a | n/a | n/a | link |
|  | Shift/Ctrl+click | range / toggle | | | | | | | |

### Home, Discover and Radio

| Surface | Item | Click | Enter | Space | Play | Cue |
|---|---|---|---|---|---|---|
| Home shelves (tiles) | as the cover tile above | | | | | |
| Home strip rows (Recently played) and lead order | song, album, playlist, video, station with a page | opens | opens | plays | disc | link |
|  | artist | opens | opens | none | none | link |
|  | station with no page | plays, pauses while it plays | same | same | the name | button "X Play" / "X Pause", mark over the cover on hover |
|  | web link | opens the browser | same | none | none | link, arrow out, "X Opens in your browser" |
| Home lead pick, hero card | album, song, playlist, video, station | opens | opens | none | disc | link |
|  | artist, curator | opens | opens | none | none | link |
|  | station with no page | plays, pauses while it plays | same | same | the name, no disc | button "X Play" / "X Pause", mark after the name on hover and focus |
| Home local shelves (Recently added, Your playlists) | album, playlist | opens | opens | none | disc, on hover and focus; More menu | link |
| Home "See all" | | opens the shelf's page | | | | link |
| Discover lead card, queue tiles | album, playlist, station, video | opens | opens | none | disc | link |
|  | artist, curator | opens | opens | none | none | link |
|  | station with no page | plays, pauses while it plays | same | same | the name, no disc | button "X Play" / "X Pause", mark after the title on hover and focus |
| Discover "Show in lead" (queue tile) | any | makes it the lead, keyboard focus going with it | same | same | | button |
| Discover bands and room tiles | as the cover tile | | | | | |
| Discover Top songs, Charts | song | selects | plays from the row | none | number-column button | row; "Play Top songs" queues from the first, "See all" opens `/charts/songs` |
| Radio board lane | station with a page | opens | opens | none | disc | link |
|  | station with no page | plays | plays | plays | the name, play mark on hover | button "X Play" |
|  | tuned station with no page | toggles | toggles | toggles | equaliser | button "X Pause" |
|  | unplayable | none | not focusable | | none | disabled, reason in text |
| Radio programme box | | opens the station page | not a Tab stop | | | link |

### Library pages

| Surface | Item | Click | Double-click | Enter | Play | Menu |
|---|---|---|---|---|---|---|
| Songs, Favourites, History | song | selects | plays from the row | plays | number-column button | yes |
| Albums, Playlists, Recently added grids | album, playlist | opens | opens | opens | disc, on hover and focus | yes |
| Videos grid | music video | opens | opens | opens | disc where the platform plays videos | yes there (none otherwise) |
| Artists master list | artist | chooses it: the detail changes and `?artist=` follows | same | same; Enter or Shift+Enter moves focus to the detail | none on the row; the detail has Play and Shuffle | n/a |
| Songs page head | | "Play your songs" plays from the first song, "Shuffle" shuffles; while the find filters they play the songs found | | | | |

### Search

| Surface | Item | Click | Enter | Shift+Enter | Play | Cue |
|---|---|---|---|---|---|---|
| Suggestion list: typed completion | term | searches | searches | searches | n/a | search icon, chevron when active |
| Suggestion list: result | song with a page, library song with a catalogue copy | opens `/song/…` | opens | opens | none | chevron |
|  | song with no page (a library upload) | plays | plays | plays | none | play triangle when active |
|  | album, artist, playlist, curator, video, station with a page | opens | opens | opens | none | chevron |
|  | station with no page | plays | plays | plays | none | play triangle when active |
|  | web link | opens the browser | same | same | none | arrow-up-right when active |
| Suggestion list: recently searched | term | searches | searches | searches | none | clock icon, chevron when active |
|  | album, artist, song with a page | opens | opens | opens | none | chevron |
|  | station with no page | plays | plays | plays | none | play triangle when active |
| Best match panel | song, album, playlist, station with a page, video | opens | opens | none | amber disc beside it | link |
|  | artist, curator | opens | opens | none | none | link |
|  | song or station with no page | plays | plays | none | disc drawn into the panel | button "X, Play" |
|  | web link | opens the browser | same | none | none | link, arrow-up-right at its end |
| Compact rows beside it | song, album, playlist, station with a page, video | opens | opens | none | quiet Play button on hover and focus | link |
|  | song or station with no page | plays | plays | none | play glyph on hover | button |
|  | web link | opens the browser | same | none | none | link, arrow-up-right |
| Group shelves ("Albums", See all grid, library scope) | as the cover tile | | | | | |
| Songs group, See all, library songs | song | selects | plays | none | number-column button | row |
| Recent searches shelf | term, album, artist, song with a page | opens | opens | none | none | link; the X forgets it |
|  | station with no page | plays | plays | none | none | button "X, Play"; play glyph on hover |
|  | library song, the other scope's entries | not listed (in the field's list either) | | | | |
| Command palette | artist, album, playlist | opens | opens | opens | none | cover and "Kind · subtitle"; active row ends in a chevron |
|  | song | opens its page | opens | opens; Shift+Enter plays (the foot names "Shift+Enter Play" while active) | none | chevron |
|  | song with no page here (an upload) | plays | plays | plays | none | play triangle on the active row |
|  | "Search Apple Music for …" | searches | searches (first entry active until the user moves, so Enter after typing runs what the list shows first) | searches | none | search icon, chevron on the active row |

### The shell: sidebar, queue, player bar, mini player

| Surface | Item | Click | Double-click | Enter | Shift+Enter | Space | Play | Menu | Cue |
|---|---|---|---|---|---|---|---|---|---|
| Sidebar nav links | page | opens | opens once | opens | none | none | none | none | link, active fill |
| Sidebar playlist rows | playlist | opens | opens | opens | shuffles | none | shuffle glyph over the art shuffles | More button, right-click, Shift+F10, Menu key | link; shuffle glyph on hover |
| Sidebar pins | playlist, album, song, set to Open | opens (a song opens its album) | once | opens | playlist, album: shuffles; song: none | none | playlist, album: shuffle glyph over the art | as above | link; shuffle glyph on hover (playlist, album) |
|  | playlist, album, song, set to Play or Shuffle | plays or shuffles | twice | same | same | same | same | as above | button; play or shuffle glyph at the row's end |
|  | artist, any action | opens | | opens | none | none | none | as above; no Play or Shuffle choice | link |
|  | any, set to Open with no page | nothing | | nothing | | | | as its kind; Open checked and off | plain row, disabled to assistive technology |
| Sidebar folders | folder | folds or unfolds | net nothing | same | none | same | none | as above | disclosure |
| Queue rows | song, AutoPlay, music video | focuses the row | plays from the row | plays | none | none | none | yes | hover fill and grip |
|  | the playing song | none | restarts it | restarts it | none | none | none | the song's menu, as the bar's | amber title |
|  | song or video title | opens its album with the song marked, or its page | | | none | none | none | the row's menu | link (pointer shortcut, not a Tab stop) |
|  | artist | opens the artist (several credited: plain text) | | | none | none | none | the row's menu | link (pointer shortcut) |
|  | "Playing from <station>" | opens the station | | opens | | | | | link, a Tab stop |
| Player bar | cover | opens Now Playing (a video: the video view) | | opens | none | opens | n/a | yes | button |
|  | title | song: its album with the song marked; station: its page; video: its page | | opens | none | none | n/a | yes | link |
|  | artist, album | opens | | opens | none | none | n/a | yes | link |
|  | play / pause | toggles | twice | toggles | none | toggles | n/a | none | button |
| Mini player | cover, title, artist, album line | none | none | no Tab stop | | | n/a | yes, on every line of text | plain text |

### Page headers and pages

| Surface | Control | What it does |
|---|---|---|
| Album and playlist head | Play | plays from the first song |
|  | Shuffle | plays from a random song with shuffle on (not on an album not out yet, whose Play says "Play the N songs out now") |
| Artist head | Play top songs, Shuffle | plays the eight top songs, or shuffles them |
| Artist latest-release slip | the slip | opens the album; plain (no button, tab stop or underline) when the page is not routed |
|  | disc | plays the album |
| Artist release rows, discography tiles | row or tile | opens (Cmd or Shift selects); disc over the cover, on hover and focus, plays the album |
| Artist library page | Play | plays the artist's library songs |
| Song page | Play | plays the one song (queue of one); no Shuffle |
|  | credited name (Credits) | click or Enter opens the artist's page, else the search of artists for the name (Space does nothing); a link, a Tab stop |
| Music video page | Play, "Play the song", "Watch in Apple Music" | plays the video, plays the song, hands the link to the browser |
| Album, playlist, song, video pages | artist, album, curator links | open (a song's album link carries `?song=`) |

### Departures that stay

- **A pin set to Play or Shuffle plays on click.** The user chose it in the pin's menu ("When chosen"); its name says so to assistive technology and its glyph at the row's end (Frame and sidebar) says so to everyone else.
- **The Now playing queue row restarts the song** on Enter or double-click: it is a row of songs, and `Jump` plays its own index from 0.
- **The Artists master list chooses instead of opening**: it is master-detail, and the detail is the page.
- **A tile's Shift/Ctrl+click selects** where the tile has an Item (tiles can be dragged into a playlist as a group).
- **Playing one tile plays that tile alone** even with three selected: Play is a control of the tile.
- **The mini player is a remote**: cover, title, artist and album line are plain text (a press drags the frameless window; no Tab stop). Every line and the cover open the playing item's menu on right-click, Shift+F10 or the Menu key.

## Dates

- **The user's own things are dated in calendar words** (`i18n.RelativeDay`): "Updated 3 hr. ago", "Updated yesterday", "Updated on Tuesday", "Updated last week", "Updated earlier this month", "Updated in March", "Updated last year", "Updated in 2023". Days are calendar days in the computer's zone, never 24-hour spans; a page left open relabels at midnight.
- **The words never stand alone**: the exact date and time ("Tuesday, November 10, 2026 at 2:30 PM") is the label's tooltip and description, and the label is a tab stop on the catalogue line.
- **Freshness stays terse**: "Synced 4 min. ago", "Updated 12 min. ago", Home's "Picked for you …" use minutes and hours (`i18n.RelativeTime`).

## Empty, loading and error states

- An empty route keeps its frame: the h1, any column header row, then one dashed-border block (1px `--line`, radius 8) with a 16/600 sentence-case title, one sentence in the product's words, at most one action.
- Loading: the final layout with flat `--hover` bars at the real text sizes; no shimmer, no layout shift when data lands.
- **A slow answer says so; a quick one is never seen loading.** A list whose query changes under it keeps what it shows and draws its loading layout only if the answer is still out after 200 ms (`kit.LoadingDelay`). The wait is counted from the query, which text asks for only after 150 ms of rest (`kit.TypingRest`). Once drawn, the layout stays until an answer lands, with no minimum time on screen. A page's first read draws it at once. Search results never draw it over the last ones. Both waits are one timer set for their end (`After`), never a per-frame timer.
- Errors live inside the block that failed: what failed, when data was last good, a Retry text button. `--danger` only on a small icon.

## Selectable text

Nothing is selectable by default (rows, tiles and links would fight their own clicks and double-click to play). Text is selectable (`Element.Selectable()`) only where people copy it, by one rule:

- **Values, not names.** Value text (`--ink`) and the muted text that belongs to it (the ℗ and © line, credit roles, the note under a Diagnostics warning, an error's reason) are selectable. The muted name beside a value, headings and initials are `Unselectable()`. The selection is `--selection` (spot at 15%); `theme.Validate` keeps `--ink` and `--ink-muted` at 4.5:1 on it.
- **A container for a block of values**, so a drag runs across rows and Ctrl/Cmd+A copies the block joined by newlines. A control inside keeps its own behaviour (no selection inside a button or link), so a selectable block holds no link or row that opens something. Credits are the one mixed block: a name is a link (not in the selection); the roles are, and so are names where there is no page to open.
- **An identifier also gets a Copy button** (`kit.CopyButton`: 24px ghost icon button, "Copy ISRC", toast "ISRC copied"), one Tab stop beside the value.
- `Selectable()` adds no role; a selectable block is never in a clickable parent.

| Candidate | Decision |
| --- | --- |
| Song page Details: ISRC | Selectable, with a Copy button |
| Song page Details: released, duration, genre, track, disc, written by | Selectable values; names are not |
| Song page Credits: names | A link to the person's page (not selectable); plain and selectable where there is no page |
| Song page Credits: roles | Selectable, one selection across all groups |
| Song page Credits: group titles, initials | No |
| Album page fine print: label, release dates, genres, writers; the ℗ and © line | Selectable values; names are not. UPC is not shown (Sona does not fetch it) |
| Lyrics (song page, Now Playing, full-screen sheet) | No: Apple's licence limits MusicKit text to its own rendering, two of three sources are licensed by others, and the Now Playing sheet's lines seek on click |
| Settings, Diagnostics: values (versions, paths, ids, sizes, pid) and the notes under a warning | Selectable, one selection per group; "Copy diagnostics" still copies the redacted whole. Labels: no |
| Error block: the reason (second line) | Selectable; the title is not. Go's codes never reach the screen |
| About: version and build | Selectable (Settings → Diagnostics → "Sona" group); Sona has no About page |
| Track rows, tiles, sidebar, the player bar's title, buttons, links | No |

## Playlist page

Set like a tape's J-card: the cover is the front panel and the facts are its spine.

- **Head**: on the cover's wash (`kit.Backdrop`), a 224px cover (144 under 960 wide, 288 from 1600) beside a text column as tall as the cover: title at 32/36, byline and description at its top, and the actions (Play, Shuffle, library and rating buttons, Edit, item menu) in one row on the cover's bottom edge. Edit mode shows Done, "Name and description" and Cover.
- **The ledger strip** under it, one row of 13/18 `--ink-muted` cells with a 1px `--control-line` rule between: the kind of playlist (`--ink`, 600), song count, running time, date, "Updated 3 hr. ago".
  - **"Created …" only for the user's own**: editable library playlists and collaborative playlists they host. **"Added …"** for everything else in the library (joined collaborative, added from Apple Music or a curator): `dateAdded` is when it came to this library, and Apple exposes no creation date for those (`docs/apple-music-reference.md`, "Playlist dates"). A catalogue playlist outside the library has no date. Dates are calendar dates ("today"/"yesterday" when recent); each keeps a tab stop and a tooltip with the exact time.
  - **Apple's personal mixes** (`pl.pm-…`) show only "Updated …".
  - Date and update on the same day: one cell ("Created today"). "Updated" never reads earlier than the date beside it (such an update leaves its cell out); an unknown date leaves its cell out.
  - "Find in playlist" sits at the strip's right end ("N of M songs" to its left while it holds a query); on a collaborative playlist it also matches the adder's name and handle ("Find in playlist or by who added").
  - **Play and Shuffle play what the table lists.** While Find is active they queue the songs found; accessible names read "Play the N songs found" / "Shuffle the N songs found". Otherwise "Play {playlist}" and "Shuffle".
- **Edit mode** keeps the table's columns: a header row (reorder, #, Title, Album, Starts, duration).
- **Suggested songs** are rows of the table's own height and columns (art, title, artist, Add under the album column, length). The shelf starts **collapsed** (a Show/Hide suggestions disclosure; nothing is fetched until opened). Open, the head has **Refresh** (another set; skeleton rows meanwhile, focus kept, result announced; songs of the replaced set and already in the playlist are left out). **Adding a song removes its row** at once with an announcement and focus moving to the next row's play button (previous, or Refresh when empty); a failed add restores the row with a toast. An empty or failed list shows a short note under the head. **Featured artists** are small round portraits (≥ 100px); more-from-curator keeps covers (≥ 144px).
- **States**: an empty playlist or empty edit mode puts its title and sentence flush left under the strip, suggestions below.

## The song page: a liner card

A record's liner note for one track: who it is on the left, what is known about it on the right.

- **Two columns from 860px of content.** The left is a spine in the cover's wash (`kit.Backdrop`) bleeding off the top and left of the column, as tall as its content.
  - Cover at 240px (280 from 1300px, 320 from 1600px of page width). Under it: title 32/36 (three lines at most), artist 16/500 (link, or menu: "Several artists"), album as a 13 muted link (opens the album with this song marked), Apple's badges; then the actions: amber Play disc, Add, Favourite, Suggest Less, menu.
  - Videos and More by the artist are shelves under both columns, full width.
- **The right column reads as a ledger**: what the song is, who made it, what it says.
  - **Details**: name/value rows, muted names in a 112px column, values in ink, 13/18, a 1px `--line` under the heading. A fact Apple does not send has no row (Released in full, Duration, Genre, Track, Disc from the second disc, Written by, ISRC). No label or ℗ line (not in the DTO); the album is not repeated.
  - **Credits**: one block per group under its own 1px rule, the group name at 13/600 muted (an h3). People sit in a grid of two to four a row by the room (≥ 210px a person, 24px apart); a person is the 40px avatar, name at 14 and roles at 13 muted (wrapping). The body column keeps 760px, up to 960 when four fit; Details rows and lyrics keep their own measure (760, 540) and rules run the column's width.
  - **Lyrics** last: Apple's excerpt at 16/28, verse breaks kept, View full lyrics at the shelf's end.
- **A credited person's name** opens an artist page. Apple's credit carries no artist link (`docs/apple-music-reference.md`, "Linking a credited person to an artist"), so the page finds the artist by name.
  - Looks and acts like the byline's artist: `--ink`, underlined under the pointer, pointer cursor, a Tab stop that Enter opens. The link is the name alone (one Tab stop per person), named "{name}, artist page". Where the artist page or search is not a page here, the name is plain text.
  - **Where it opens**: a name equal to one of the song's own artists (case and accents ignored) opens that artist with no request. Any other name is looked up on click: the catalogue's artists are searched and the artist opens only if exactly one result has that name. No match, several, or a failed lookup opens `/search/artist?q=…`. A name is never linked to an artist of a different name.
  - **Waiting**: nothing for 300 ms; then the name stays and a 12px spinner follows, with "Finding {name}…" announced once. The page does not move; a second activation of the same name asks nothing more, of two names clicked only the second opens, and an answer after leaving the page opens nothing.
  - **Kept** for the song's page until another song opens (a failed lookup is not kept).
- **Under 860px** (down to 940px window, 707px of content) the spine is a band across the top: a 136px cover beside the title and actions on the same wash, body in one column. A song with no credits and no lyrics says so under Details.
- Errors and signed-out take the column's top in the usual way (a way back, Try again, Sign in).

## People: pictures and initials

A credited person is a 40px circle beside their name: their picture where Apple has one, else initials.

- **Picture**: the `artwork` Apple sends with the credit (`credit-artists`), cut to the centre square by Apple's CDN, requested at exact size (`kit.PersonAvatar` over `kit.Artwork`, round), only when its row is built. Apple's own generated initials image (under `/image/thumb/gen/`) is dropped by Go (`applemusic.Artwork.Generated`) so initials are not drawn twice in two styles.
- **Initials** (`kit.Initials`): first letter of the first and last word, upper-cased ("Thom Yorke" TY, "Madonna" M, "Ludwig van Beethoven" LB). Leading punctuation, a bare "&" and a leading "The" are skipped. A letter is a whole user-perceived character in any script; a script without spaces gives its first character. 38% of the avatar's size, weight 600, centred.
- **Tint**: one of eight quiet tones (`avatar-<n>-bg` / `-fg` in `tokens.json`; `kit.AvatarTone`) picked by a hash of the lower-cased name, so a person has one tint everywhere. Light: L 0.90, C 0.035 under L 0.32 text; dark: L 0.36, C 0.04 under L 0.92 text. ≥ 4.5:1 in both themes (a test reads the tokens).
- A picture that fails to load falls back to initials while Go retries; never a broken-image glyph or the grey artist glyph.
- Decorative: the name is always beside it, so the avatar is hidden from assistive technology.

## Home

"For You" answers what to play now. The lead pick is large, Apple's other picks are the running order beside it (unnumbered), and the shelves under it are ruled sections. It sets Apple's personal shelves (`internal/ui/features/home/plan.go`) instead of stacking them as sent.

- **The masthead** is the greeting, then one line of the lead band. With the greeting on (default) it is the opening statement and "For You" the title line under it; with it off, "For You" is the page title (24/650).
- **Ruled heads** (`rule.go`): every section's heading at 16/600, a 1px hairline (ink at 14%) running to the right edge, and the section's controls at its end ("See all", or "Show all N" / "Show fewer" in place). Sections sit 48px apart.
- **The lead**: the first "feature" shelf (Top Picks), on the lead cover's backdrop, ground scrim, full bleed (plain ground under Reduce effects).
  - **First pick is large**: cover 280px as the left column (360px from 1400px of lead width; 144px beside the name under 900px of page), name at 24/650, artist or curator at 16/500, the catalogue line (`Station · Made for You`: what it is, then Apple's reason), the amber play disc and the item's menu.
  - **The other picks are the running order** beside it (under it when narrow): 56px rows in Apple's order, none numbered. Each row: 40px art, name at 14/500 and Apple's reason, side by side in two equal columns from 480px of row, stacked below. A hairline closes every row. Eight rows show; "Show all 12" opens the rest.
  - **What a pick says** is what Apple's pick says: for a station or episode, Apple's short editorial name and one-line description (`plainEditorialNotes`), never the tagline label or a promo sentence. A line that only repeats the name is left out (`kit.Repeats`); a clipped name or line has its full text as tooltip.
- **New from Artists You Love** (`newreleases`, via the Env) is the shelf right under the lead: a ruled head with "See all" over up to four rows of upcoming then unread releases (the rows of the page behind it). Drawn only while something is unread or upcoming and the tracker is on (also when Home is empty or fails: the list is local); left out signed out. It is present on the first frame that has Apple's shelves or not at all for that visit, and when its last release is read it goes until the page is next opened.
- **Rows** (`internal/ui/features/home/rows.go`): 56px rows, 40px art, title 14/500, Apple's reason with the artist or curator at 13 muted. Every shelf of stations only (Stations for You, moods, favourite artists) is rows two deep in as many columns as fit from 264px. Art sits on the page's left edge; the hover plate reaches 8px past it; on a backdrop hover is ink at 6%.
- **Recently Played** is a strip: one row of covers as wide as columns fit (112px up to ~130), name 14/500, line 13 muted. One Tab stop (arrows, Home, End move; Enter opens; Space plays; Shift+F10 or Menu key opens the menu); hover or focus shows a play disc on the cover and the more button at its corner. "Show all N" opens further rows in place.
- **Cover shelves**: the first three plain shelves Apple ranks highest keep cover tiles (160px; feature shelves 176px) under a ruled head. Features, heroes and track shelves always stay in full.
- **The index** ("More for you"): every later plain shelf is one 52px ledger line: chevron, title 16/600, what it holds at 13 muted ("3 playlists · 9 albums"), a strip of 32px covers at the far end, a hairline between. A disclosure button; open, the shelf's tiles appear and the strip goes.
- **A lone hero** (Apple's untitled featured card) is a square band washed in its colour (the art's backdrop under the ground scrim; plain under Reduce effects): 200px square art (128 under 560px of row, `float` shadow) 32px in, the name 24/650, catalogue line and play disc beside it. The art is the cover (for Apple's stations their own tile); the wide banner is not shown.
- **States**: signed out, the lead's place holds one ledger band ("Recommendations need Apple Music" at 24/650, one sentence, an ink Sign in), then the library's shelves. Offline with no copy: the same band says there are no recommendations while offline and Sona fetches them on reconnect (no Retry, no Refresh in the header). Apple's Recently Played failing falls back to "Played on this computer". Loading draws the final layout.

### The greeting

- One line at the display size (32/36, 700, ink): "Good morning" from 05:00, "Good afternoon" from 12:00, "Good evening" from 18:00 to 05:00, by this computer's clock, plus ", Alex" when the person has an Apple Music profile. Plain ink: no accent, gradient, emoji or motion; the name is not styled apart. It wraps before it is cut. It is the page's only 32px type (the lead's title is 24).
- **The title line** under it: "For You" at 16/600, when Home was picked (13 muted, on its baseline) and the ghost Refresh at the far end. "For You" stays the page's h1 and window title; the greeting is decoration and no heading.
- **Assistive technology** reads the greeting first as one text ("Good evening, Alex"), then the heading; the name is never a node of its own.
- **The name** is the first given name on the account's Apple Music profile (`GET /v1/me/social/profile`, `personal-social-profiles.name`). Go keeps it on this computer (two columns of the account row), so a cold start reads it with no request; it is fetched after first paint, at sign-in and at most once a day, and sign-out clears it. With no profile or one not set up (`isOnboarded` false) the greeting has no name; it never uses the handle and never logs the name.
- **Which part of the name**: the first word of `name` when every letter is in a script that puts the given name first (Latin, Cyrillic, Greek, Armenian, Georgian): "Alex Morgan" → "Alex". Any other script, or mixed scripts, is used whole ("山田 太郎"). A one-word name is that word. The rule is `givenName` in `internal/services/profile.go`, with its table test.
- **Settings**: General → "Greeting on For You" turns it off. "Use my name" under it (on by default, dimmed while the greeting is off) drops the name only; it travels with settings export/import. Until the name is read (first frame of a cold start) the greeting line is held empty at its height.

## Shell

Sidebar and top bar share `--surface`; the canvas is `--ground`; a 1px `--line` divides them. The player bar is 72px along the foot.

### Frame and sidebar

- The mark is a small amber disc with a spindle hole beside "Sona" at 16/700.
- Active nav item: `--active` fill at radius 6, label and icon in ink; inactive items `--ink-muted`. Group label "Library": 12px muted Title Case, 20px above its first item. Settings sits at the sidebar's foot.
- **Playlists in the sidebar** are three sections under 12px Title Case 600 `--ink-muted` headings (count beside in `--ink-faint` tabular; 22px above, 4 below): **Pinned**, **Apple Music**, **Playlists**.
  - **Apple Music** is the playlists Apple provides, one list: personal mixes first (library copies whose catalog ID starts `pl.pm-`, Apple's order), then playlists the user added but cannot edit (Apple, curators, Replay…), by name. Flat: no "New playlist", folders, drops or rename, no divider. Its heading is a button that folds the list (state kept across restarts, `config.Sidebar`) with a turning chevron. Apple's Favourite Songs playlist (tagged `favorited`) is not in it, nor in Library → Playlists, Recently added, Home or search: those songs are the one page Library → Favourite songs; an existing pin of it stays under Pinned and opens that page.
  - **Playlists** is the user's editable playlists and folders and every collaborative playlist (hosted or joined; a joined one offers no edit or drag-in but can be moved and placed). It keeps the "+" menu and the drop row.
  - A pinned playlist shows under Pinned only. An empty section is not drawn.
  - **Moving playlists.** A Playlists row is a drag source (`kit.DragItem`, 6 DIP threshold, ghost card). The pointer's place on a playlist row says what a drop does, and the ghost's caption says it:
    - top and bottom 28%: place before or after (a 2 DIP `--ink` line in the gap);
    - middle band: add the dragged playlist's songs to it (inverts the row); a row that takes no songs (joined collaborative) is only a place: upper half before, lower half after;
    - a folder row moves the playlist in ("Move to “Running”"; a closed folder springs open after 600 ms); the list's empty space moves it to the level that lists it ("Move to the top level"); a drop between rows of another folder moves and places it; a playlist already there does nothing. Folders cannot be dragged or moved.
    - The order among a folder's playlists is Sona's own, kept on this computer (`docs/apple-music-reference.md`, "Playlist editing"): the user's order first, then Apple's for a never-placed playlist.
  - **Without a pointer**: Alt+↑ / Alt+↓ on a focused playlist row, and Move up, Move down (not offered at the ends of a level) and Move to folder… in its menu. A move is announced ("Moved “Road Trip” to position 2 of 5") and the list's description says how.
  - **Shuffle glyph**: over the cover of a playlist row and of a playlist or album pin, a small `shuffle` glyph (`--ink`, never amber) fades in with hover (`kit.Fade`) on a 85% `--ground` wash. Clicking it shuffles without opening; Shift+Enter on the row does the same (rows without a glyph do nothing). With no songs, or while the account needs signing in again, it shows in `--ink-faint` with the reason as tooltip. Folders have no cover or button.
  - **Pins.** A pin set to Open with no page does nothing and never plays. The menu offers Play, Shuffle and Open for a playlist, album or song (Open is off and checked when that is the setting and there is no page); an artist pin has no "When chosen" group (it only opens). A pin set to Open is a link; set to Play or Shuffle it is a button drawing its action at the row's end (12px glyph, `--ink-faint`) which gives way to the More button on hover or focus.

### Top bar and account

- Top bar: back and forward, the search field (max 520px, never under 240px; `/` or Ctrl+F focuses it), an empty stretch of ≥ 64px, the notification bell and, 8px after it, the account avatar.
- **The avatar** is the account menu's button: a `--hover` circle signed out; `--active` with the glyph in ink signed in and while its menu is open. A small `--danger` dot shows when the account needs the user (Apple stopped taking the sign-in, the keyring didn't hand it over, Apple refuses Sona's requests).
- **The menu** (`--raised`, 288px, end-aligned): "Apple Music", then each fact about the account on its own meta line behind a 14px glyph (where it stands, offline, restricted content, an unencrypted token in `--danger`), the one action that fits (Sign in or Account settings, Check now, Try again), private listening as a checkbox item with its note, and Sign out in danger red last. Anything needing room opens the account dialog, never a page.
- **The account dialog**: two panels, 680px, bare (corners clipped to the 8px radius).
  - Leading panel (280px, `--surface`): the Sona mark and name at the top; at the bottom the heading (24/30, "Your Apple Music, on your desktop") and three single lines on what signing in adds (library in sync, recommendations, whole songs), each behind a 16px glyph.
  - A 1px `--line`, then the account panel (sign-in flow or signed-in view, 36px inset; signed in it is titled "Account"). The first lines of both panels share a centre line.
  - Under 640px of panel width the panels stack (lead above, hairline between). In a short window the whole dialog scrolls as one. Close, Escape and a scrim click close it; focus returns to the opener.

### Notification centre

What happened without being asked, and what needs action, lives behind one bell in the top bar. It replaces desktop notifications for releases (still opt-in), the add-on-switched-off toast, and the sidebar's sync line and update slip. Toasts stay quick feedback on something the person just did ("Link copied"). Track notifications are Playback's.

- **The bell**: a 32px ghost button (radius 6), Lucide `bell` at 16 in `--ink-muted`; hover `--hover` with the glyph in ink; `--active` while the panel is open. Never amber.
  - **A dot** at its top end (8px, 2px `--surface` ring): `--ink` for news (unread entries, an update waiting, an add-on awaiting approval), `--danger` when something failed (a sync, the Widevine download, an add-on that can't run, an update that didn't install). Never the only sign: the bell's name says how many are new; the panel says what failed.
  - **Work under way** (sync, first Widevine download, update download) draws a 2px, 14px-wide bar at the bell's foot: an `--ink-faint` track with a fill in the glyph's colour. It moves only when the work reports progress (no loop); an unknown size is the empty track. The bell's name adds what runs ("Notifications; Syncing songs, 812 of 2,040").
- **The panel** hangs from the bell, end-aligned: 360px, `--raised`, `float` shadow, radius 8, 8px padding; Escape or an outside press closes it and focus returns to the bell.
  - **Head**: "Notifications" 16/600 and, with entries, a ghost "Clear all".
  - **Live rows** first: what is going on now, read from each module's state, never stored (`module.Activity`), as `--hover` blocks at radius 6 (`kit.ActivityRow`): 16px glyph (`--danger` on failure), title 14/500, tabular count, 13 muted detail, a 3px bar while work runs, and its action as a small ink button. In module order: library sync (running, or failed with Try again), add-ons awaiting approval or unable to run (Review opens Settings → Add-ons), a new version (Install and restart where Sona updates itself, View elsewhere; What's new when there are notes), the first Widevine download (or why there is none).
  - **The release notes dialog** (`kit.ReleaseNotes`, from What's new here and Settings → General → Updates): ≤ 600 wide; "What's New in Sona 0.8.0" at 16/600 (h2), "Released {date}" muted, the notes as Markdown in a scroll area (14/20 `--ink`; headings 16/600 or 14/600; bullets with `--ink-muted` markers; links `--ink` 600, underlined under the pointer), and a foot of Close, outline "View release" and, where Sona updates itself, ink "Install and restart". No notes: one muted line and the foot.
  - **Entries** follow, newest first, scrolling past 392px: a reminded release came out, new releases from your artists, an add-on switched off after crashing. Each row: 32px picture (cover with its edge, or the kind's glyph on a 32px `--hover` tile), title 14 and detail 13 muted (≤ 2 lines each), time at 12 `--ink-faint` at the end. Choosing a row opens its subject and closes the panel. Under pointer or focus the row takes `--hover` and the time gives way to a ghost `x` Remove.
  - **New** entries: title at 600 (500 once read) and a 6px `--ink` dot after the time. Opening the panel marks them read; the ones that were new keep their mark until it closes.
  - **Nothing**: "Nothing new" 14/500 over one muted line, centred.
  - **The foot** (while no sync runs or failed): a hairline, a 6px `--positive` dot, "Synced 2 minutes ago" in `--ink-muted` meta, ghost "Sync now".
- **Entries are kept** in SQLite for 30 days (newest 100). They hold names, never sentences, so they read in the day's interface language. Those about the account go at sign-out.

### Library pages

- **One header** (`features/library/header.go`): title 24/650 with the list's size on its baseline (13 muted tabular, `24 albums`), the page's controls at the right edge on the same line, then one 1px `--line`. The count takes no height of its own. History puts its meta line under the title instead.
- **A–Z letter rail**: Albums (by Title or Artist), Songs (Title, Artist, Album) and Artists (unfiltered) carry a static 24px column of letters at the page's right edge, outside the scroll container: A–Z and `#`, letters that start something are buttons (`--ink-muted`, 12/600), the rest `--control-line`. A letter jumps to the first item of that letter at the list's top.
  - One toolbar ("Jump to letter"), one Tab stop, Up/Down among jumpable letters; each button "Jump to A".
  - Shown only for an ascending order and not while the Songs find filters. The list keeps the rail's place (8px narrower) whether or not it shows.
  - A list of more than one page of 200 finds its letters by bisection over single-row reads on a worker (once per sort until a sync) and shows every letter faint until known.
- **List controls** sit on the header's right. Songs has a find field (`kit.SearchField`, 220 wide, "Find in your songs") before the Sort select: words live in the URL (`?q=`), written after 150 ms of rest (`kit.TypingRest`), narrow the list through the search index with sort and paging kept, and rename Play and Shuffle for the songs found. While filtering the rail is hidden, the count reads "N of M songs", no result says "No songs match …" with Clear search, and Escape clears. While a new find or sort loads, the last rows stay with their count, Play and sort arrow; loading rows come only after 200 ms.
  - Albums has a segmented control (All, Albums, Singles & EPs; `Segmented`, 32px, `--hover` track, chosen one raised) before Sort; the choice lives in the URL (`?type=`). A type with no albums keeps the page and says so, with Show all albums as its action.

### Player bar

- **A transport deck.** The seek bar runs along the top edge: a 3px track (5px under pointer or keyboard), amber fill up to an always-shown 10px ink thumb, in a 12px hit area across the window. A live station has a plain 1px `--line`.
  - **The song** at the left: cover 48px, title and the line under it, Favourite. Artist and album are `--ink-muted` links underlining on hover when their page exists (the album opens `/album/{id}` plain: the title already opens it with the song marked). A live station's marker and on-air text take that line.
  - **The transport** at the centre of the bar: elapsed time (`--ink-muted`), shuffle, previous, the 44px amber play disc (solid glyph), next, repeat, length (`--ink-faint`); times 12 tabular.
  - **At the right**: sleep timer, lyrics, queue, mute and the 96px volume slider.
- **Scrolling over the volume** (mute button, slider and the gap between, in the bar and the video view) changes the volume as dragging does.
  - A mouse-wheel notch is 2% (50 notches silent to full; Ctrl+↑/↓ keep 5%); fractional scrolling is proportional at the same rate (1% per 25 DIPs). One rate because the system does not say which device scrolls.
  - Direction is the system's: scrolling up, or fingers moving down or right, raise it (reversed right to left, where the slider fills from the right). It stops at 0 and 100%; from 0 it raises and the icon follows. Swipe momentum after the fingers lift changes nothing. The page never scrolls under it; Ctrl+wheel is left to zoom. The mini player has no volume.
  - **Position → gain** (`playback.VolumeGain`): dB-linear, 0 dB (default) at 80%, +6 dB at 100% (behind the true-peak limiter), −18 dB at 50%, silent at 0. No mark at 80%.

### Title bar

The sidebar header and top bar are the window's title bar. Who draws it comes from Go (`Capabilities.WindowControls`, resolved by `internal/windowchrome`; `internal/ui/app/shell.go` creates the window from it), never a toolkit default:

- **macOS**: the system's traffic lights, inset into the 48px band (hidden title bar, full-size content, centred on the band). The toolkit reports their room (`Context.TitleBar`) and the band keeps it clear at the leading edge (sidebar header, or top bar while the sidebar is hidden).
- **Windows and stacking Linux desktops** (GNOME, KDE Plasma, Cinnamon, Xfce, MATE, Budgie, Pantheon, …): the title bar is hidden under Sona's band and the buttons are MyGo's, laid out as the desktop lays out its own (Linux: GTK's `gtk-decoration-layout`, GNOME's default is Close alone; Windows: caption buttons at the trailing edge). Leading buttons stay clear in the sidebar header (or top bar); trailing ones in the top bar after the account.
- **Tiling compositors** (sway, Hyprland, i3, niri, river, bspwm, …) and unrecognised desktops: the desktop's title bar or none; Sona draws no buttons and the band is not a drag region.
- Settings → General → **Title bar** (Windows, Linux): Automatic (hint names the desktop and its pick), Sona's with window buttons, Sona's without, The desktop's. Applies from the next start.
- Where Sona's top bar is the title bar, its empty parts drag the window (`DragWindow`) and a double click maximises or restores (on macOS, as the system's setting says); every control stays a control. Close does what closing the window does (Settings → General: keep playing in the background, or quit).
- **The mini player** keeps its own Open Sona and Close buttons at the trailing end of the title line (before the title where the platform puts Close first), Close outermost, 4px apart. It is a cassette: the cover fills the window's height at the leading edge, text and transport beside it, progress a 2px hairline along the foot (4px with a thumb under pointer or focus), amber on a 12% ink track.

### First-run setup

A modal over the live app: sidebar, top bar and player bar stay drawn behind the dialog scrim (no input), and each Appearance choice shows at once on the window behind.

- **The card** is 800px wide (less 24px a side on a narrow window): a head across the top, the step rail at the leading side (192px, `--surface`, no line) and the step beside it (28px padding, scrolling on its own). It is `--raised` with the `float` shadow and, in dark, a 1px white/10 border; the scrim is black/50 light, black/70 dark, no blur. Its top edge is fixed at 10% of the window's height (≥ 24px); it grows down to 24px above the foot, then the step scrolls while head, rail and foot stay. Never shorter than the rail.
- Below 744px of window (card under 720px), or when the rail would not fit, the card is the narrow one (640px): a strip under the head, one segment per step filled up to the current one with each name under it; no rail. Same list, same keys.
- The head names the setup and the place ("3 of 7") with Skip setup at its end. The rail lists seven steps, 36px rows: number (tabular) or a check once behind (muted ink: a passed step may have been skipped), and name. The current step is `--ink` semibold with a 3px ink bar at the row's leading edge; the rest are muted, `--hover` under the pointer. One Tab stop ("Setup steps"): ↑/↓ and ←/→ move, Home and End go to the ends, Enter goes there; one button per step, the current one marked current.
- **Welcome**: the Sona mark at 56px beside "Welcome to Sona" (32/36) and one sentence, then what the setup covers and what whole songs need (Apple Music and Widevine, each with where it stands).
- **Each step** is a title, one line and its own parts, not Settings' rows: choice cards for a choice among a few, short switch rows, a compact Widevine status, a row per connection. They save through Settings' queries. Theme shows three miniature windows drawn from each palette's tokens (System is both, halved) for Sona's own theme, with a line pointing to Settings → Appearance for the rest. Where the platform can't do something, Desktop says so in one line at its foot.
- One primary button at the foot's trailing end ("Get started", Continue, Done). On Apple Music before sign-in, the form's Sign in is that primary in the foot beside a ghost "Not now" (the form's own heading is left out; the step's title names it); Back is a ghost button at the leading end. No amber but the mark and the previews' play controls.
- Every step can be skipped. "Skip setup" ends it at once; Escape asks first ("Skip the rest of the setup?"), except on the last step, where it is Done; a click outside does nothing. The last step lists only what is still to do, each with the way back to its step.

## Discover

`/new` sets Apple's editorial front page as one issue: masthead, front page (a featured lead with a queue beside it), contents, then shelves grouped into bands. It is the one long page (twenty-odd shelves), so it gets a lead and a way to reach any band. Charts and the room, curator, multiroom and grouping pages share its masthead.

- **Masthead**: title 32/36 and, on its baseline 16px after, the issue line at 13 muted (data age, or the stale-copy sentence); page controls (Charts' Genre, a room's Order and Play) at the row's end. Narrow: the line wraps under the title. Loading: a bar holds the line's place.
- **Spread**: from 900px of content the queue takes 40% as two rows of two tiles (16px across, 20px down, 24px from the lead); the lead takes the rest, tall enough that lead (picture, progress, caption) ends with the queue's second row, between 4:1 and the hero card's shape. Narrower, the lead takes the column (hero shape until 540px or 45% of visible height, never past 4:1) with the queue in one row of four under it, 12px apart (two from 560px down).
- **The lead**: Apple's picture centre-cropped to its box, play button on hover and focus, the item's menu.
  - **Progress** 12px under the picture: one 3px segment per card across the lead's width, 4px apart; before the lead `--ink`, after `--line`, the lead's own filling with `--ink` as its interval runs. While held or paused, and under reduced motion, it is a whole `--ink-muted` mark. Painted only, a frame when its fill gains a device pixel.
  - **Caption** 12px under it: title 24/30, Apple's one line at 14/20 ink, byline 13 muted, and at the row's end the pager: pause control, previous chevron, "2 of 6", next chevron (28px each, wrapping). It says what Apple's hero card says (badge folded into the byline: "Updated playlist · Apple Music Pop"; a card's own tagline when it has its own art (320), else the content's short editorial note). The line's row is kept for a card without one so nothing moves; clipped text is a tooltip.
- **The queue** is a still set of four featured cards in Apple's order (the lead among them). A tile is the card's picture in the hero shape (radius 4; no banner → cover whole on its colour), title 14/500 8px below (underlined on hover), byline 13 muted.
  - **Tiles don't move as the lead rotates.** The lead's tile is marked by an `--active` fill reaching 6px past it at radius 6 (never amber) and a 2px progress line along its bottom; the mark moves tile to tile (400ms fade). Only when the lead leaves the four does the set move on, starting at the lead, as one 400ms cross-fade.
  - A tile opens its card. On hover and focus it shows a 32px play disc bottom-left and (except on the lead's tile) a "Show in lead" button top-right ("Show in lead: {name}"); pressed by keyboard, focus goes on to the lead's title.
  - What the front page shows is left out of the cover shelves below (a shelf it would empty stays whole).
- **Rotation**: every 7 s the lead gives way to the next card, wrapping. The new card fades in sliding 1rem from the right over 400ms while the old fades out the other way (ease in-out); no blur, no per-frame work; the next picture is decoded while the lead is read; the interval restarts whenever the lead changes.
  - **It holds** (restarting a whole interval after) while the pointer is over the hero or the keyboard has focus in it, while the window is hidden or unfocused, and while the hero is scrolled off or covered. A tick finding a menu open or a video playing in the lead waits a whole interval more. Under Reduce effects or reduced motion it doesn't run: no pause control; "Show in lead" and the chevrons change the lead.
  - **Pause and play** (WCAG 2.2.2): a 28px ghost button at the pager's start (pause glyph while rotating, play while paused; "Pause featured rotation" / "Play featured rotation"), in Tab order after the lead's controls and before the queue, reflecting only the user's choice. It and the chevrons announce once, politely ("Rotation paused", "2 of 6"); the lead's own changes are never announced; the outgoing card is an inert copy outside the accessibility tree.
- **Contents** ("On this page"): under its name (16/600) a wrapping row of 216px columns, one per band: a 32px button on `--hover` at radius 6 with the band's name 14/500 and its titled-shelf count at 13 muted ("3 shelves"), over a button per titled shelf (13 muted, ink and underlined on hover). Each jumps (no smooth scroll) and moves focus there. A one-band page has none.
- **Bands**, in order: Songs and albums, Playlists, Radio, Videos, Browse (category bricks and links). Apple's order holds inside; a mixed shelf goes by most of its items; a paragraph stays with the shelf after it. Each band opens with a 1px `--line` across the column, 56px below the previous band. From 1100px of page width the band's name stands in a 200px margin column at 24/30 (wrapping), 24px under the line, shelves beside it 32px away (first title 6px lower so baselines meet); narrower it stands above. No numbering; shelves keep a 40px pitch.

## Charts

`/charts`, `/charts/{chart}` take Discover's masthead.

- A chart in full has Genre at the masthead's end; the overview puts it in Top songs' heading row between Play and "See all", because it filters Top songs only (shelves below keep their scroll place). A new genre keeps the old rows until its own arrive (same-height placeholders), so nothing jumps.
- Top songs is the kit's track list with the chart rank as big numerals in the first column (title size, tabular, right-aligned in a 56 DIP column; Play replaces the numeral on a hovered row). Other charts are shelves with "See all".

## Search

The term is the page title (32/36, in curly quotes) with the scope switch (Apple Music, Library) on its baseline at the end. With no query the page shows recent searches and browse categories.

Results are a **card catalogue**: a 200px rail on the left lists the groups found as buttons (name and tabular count); a click scrolls that group to the top and moves focus to it; the group in view sits on `--hover`. The rail is outside the scroll container. Under 960px it is a wrapping row of the same buttons (6px radius, `--line` border) above the results. The column follows Apple's order, each group under a 1px `--line` and 16/600 heading:

- **Top results**: the best match in a `--surface` panel (radius 8, `--line` border) beside up to four compact rows (40px cover), below it under 640px.
  - The panel has a 120px cover, the name at 24/650, its catalogue line (kind first: `Artist · Rock`, `Album · Blue Band · 2019`; no label above the name) and the amber Play disc where it plays.
  - Choosing a result opens its page, a song's too: panel and rows are links; the disc is the separate control that plays.
  - Every playable compact row has a quiet Play button at its end, shown on hover and focus with the menu button (menu keeps Play and Play next). Only a result with no page (an upload, a station that plays when opened) plays as a whole: the disc is drawn into the panel and its row carries the play glyph.
- **Artists**: one row of round portraits (≥ 104px, growing to fill). Other item groups are cover shelves with 136px tiles.
- **Songs**: the track list (number, cover, title, artist, album from 720px of results width), eight rows, "See all" beside the heading; activating a row plays, artist and album cells open their pages.

Loading is the same layout in `--accent` blocks (rail, panel, rows, one shelf of portraits), for a first search only: a new term keeps the last results (and the suggestion list its last answer) until its own arrive. Nothing found: a 24/650 title, one sentence and one ink button that searches the other scope. A failed search is the dashed error block with Try again; signed out, the sign-in sentence and button.

The **suggestion list** under the top-bar field:

- Runs are named by an icon and a 12/16 600 heading: Suggestions, Top results, Recently searched, In your library. An item row ends in its kind's icon.
- The active row (keyboard or pointer) takes the `--active` fill, a ring and a glyph where the kind's icon was; the glyph says what Enter does:
  - **chevron** opens a page (a song's suggestion opens its song page; Shift+Enter is Enter here);
  - **play triangle** plays: a song with no page (library upload) and a station with no page (`PlaysWhenOpened`);
  - **arrow-up-right** leaves Sona for the browser (a web-only link).

## Album page

A full-bleed band in the cover's colour with the cover as hero and the head beside it, dissolving into the ground. Under it the listing sits on the plain ground: songs, with the disc index and fine print in a margin beside them.

- **The band** is flat and square (no radius or outer margin) in Apple's cover background colour (`ArtworkColors.background`; Go's first dominant colour if none). Only the two gradients below are blended (`internal/ui/theme/palette`, built once per cover and theme). The page gutter is the band's inner margin, so band text, songs and shelves share a left edge. A cover with no colour known keeps the backdrop wash (backdrop under the ground scrim, plus a 4% ink layer).
  - The colour is held to the board: one tone step off the ground (a ground-coloured cover moves 0.05 OKLCH lightness); in dark no lighter than 0.36 lightness, hue kept; never so near mid grey that black or white loses 5.8:1 on it and its pressed tone.
  - **Dissolve**: the band ends in a stretch where the ground comes over it as an opacity gradient: 112px from 860px of content, 128px from 1600px, 64px on a short pane, 72px in the narrow band. A smootherstep in 24 stops, no step over 8/255 in any channel (a test reads the page's edge). The pre-blurred backdrop is not used on the band.
  - **Far end deepens** (wide only): from a third across, up to 30% of the colour the text is not (white under dark ink, black under light) as a left-to-right gradient, so contrast can only improve (tested on extreme covers, both themes).
  - **Reduce effects**: solid and square, no dissolve or deepening; the cover's shadow stays.
- **Mark tags** (album and song headers): logos in the quiet `Tag` box, in `--ink-muted`, each an image named for what it is (`kit.markTag`, `icons/marks/`):
  - **Dolby Atmos**: the wordmark, 10px high (`kit.AtmosTag`), only on releases mastered in Atmos; a Spatial-only release keeps the words "Spatial Audio".
  - **Apple Digital Master**: Apple's badge, 16px high (`kit.AppleDigitalMasterTag`).
- **Text on the band** takes Apple's text colours (`text1` ink, `text2`/`text3` muted) when they read ≥ 4.5:1 on the band and its hover and pressed tones; otherwise ink is black or white with a trace of the band and muted is ink mixed 35% towards the band, moved in lightness only as far as 4.5:1 needs. The band redeclares `ink`, `ink-muted`, `hover`, `active`, `line`, `control-line` and dependents (`theme.Scope`), so badges and outline buttons inside follow; focus rings there are the band's ink.
- **The cover's accent takes amber's job** on the page: the most colourful of Apple's and Go's dominant colours (OKLCH chroma ≥ 0.06) fills the Play disc, marks the playing row and equaliser, and sets the artist's name. A greyscale cover, or one whose hue no lightness serves, keeps amber.
  - Two fills fitted in OKLCH lightness (hue and chroma kept) to ≥ 3:1 in both themes: the Play disc against the surface it sits on, and the equaliser, playing-row mark and selection against their ground. The disc's glyph keeps 4.5:1, accent text 4.5:1 on every row tone (selected included).
  - Redeclared for the whole page body incl. Apple's shelves (`amber`/`on-amber`, `play`/`on-play`, `amber-ink`/`play-ink`). Only the album page does this; song, playlist and artist headers keep the backdrop wash. Unit tests cover extreme covers (white, black, mid grey, sRGB primaries, a 6-level grid, both themes).
- **The cover** has a fixed size so Go serves an exact box: 232px from 860px of content, 288px from 1240, 352px from 1600, 168px on a short pane (< 560px high) and in the narrow band. It casts the `float` shadow. Title 32/36 (40/44 from 288, 48/52 from 352), wrapping.
  - Wide, the whole head (title, artist, catalogue line, badges, note, actions) sits on the cover's bottom edge; a head taller than the cover (long note, multi-line title, not-out-yet) starts at the cover's top, as does the narrow band. Motion artwork plays at the cover's size while on screen.
- **A short pane** (< 560px high, e.g. 1280×600) compacts: 168px cover, 20px above it, 56px dissolve, actions 14px under the badges, Apple's one-line note left to the notes below, so Play and the first three songs are on the first screen.
- **The margin** (from 860px of content): the disc index and fine print form a 264px column 48px right of the songs, sticky 16px under the pane's top (`Element.Sticky`) while the songs scroll, whenever the pane shows all of it (a taller margin scrolls). It is first in the tree so Tab meets the disc index before the songs. No discs and no facts: no margin.
  - **Fine print** (meta type, muted name over entry): released (day in full), first released (year of the oldest recording, when earlier), genres (without root "Music"), written by (most credited first, eight named and the rest counted; composer on a classical album), the label unless the ℗ line names it, the ℗ line last. In the narrow layout it follows the songs.
  - **Disc index**: each disc in catalogue-line form ("Disc 2 · 14 songs, 1 hr, 3 mins"); choosing one brings its heading to the top and focuses its first song. Lists over 200 songs (virtualised) have no disc headings or index.
- **A song with no disc number is on no disc** (an upload's file often has none, `DiscNumber` 0; "Disc 0" is never shown). A record whose songs all lack a disc is one disc, no index; on a record with discs they follow the last disc under no heading and out of the index, told apart by their **Uploaded** badge. A catalogue song and an upload of the same name are two rows; a record of uploads alone carries no badges (Lists).
- **Classical albums read by work**: where Apple names the work, each work gets a heading (14/500 ink, under the disc's) and rows show the movement alone ("Aria"); play control, menu, queue and now playing keep the full name. A multi-composer album leads each work with its composer.
- **Rows explain themselves**: the line under a title names a credit other than the album artist's (an Artist column only for a real compilation) and why a song doesn't play ("Unavailable", or the account's explicit restriction). An unpublished song's stand-in artist ("unknown") is dropped by the services; "Popular" only marks a song that plays.
- **The catalogue line** counts what plays: a library album holding some songs counts the whole album and says "2 of 13 songs in your library · Show complete album" in the status slot (that status counts only the record's own songs); uploads are in the song count and time; an unreleased album omits a running time its unpublished songs can't add to.
- **Songs not out yet** (a pre-added album's unpublished songs, "Track 3", credited to nothing) are listed under the group heading with the day, in the muted ink of a song that doesn't play, with no Play and none of the menu's actions needing a released song (favourite, suggest less, add to playlist, pin, go to artist). Songs, its count and letters, an artist's songs, favourites and library search leave them out until the day they are out.
- **Not out yet** (a prerelease from the catalogue or pre-added): the released layout with the head reordered and songs in two groups. Head order: title, artist, catalogue line, **the release**, actions, then Apple's badges and note.
  - **The release leads**: the countdown is the biggest line after the title (`title` type, ink, never amber: "Out in 18 days, 6 hours"), the day in full under it (13/18 muted, plus "· Pre-added" / "· Reminder set"). It is one `Release` group for assistive technology, not a live region (re-read every minute, never announced).
  - **One primary action**, ink-filled only without a Play disc: the Play disc when any song is out ("Play the 2 songs out now"); else **Pre-add** (signed in); else **Remind me** (platform has notifications and the album has a full day). The rest are outline buttons, so never two primaries.
  - **Done states are said twice**, never by colour alone: **Pre-added** with a check (the outline "In library" button, which asks before deleting); a set reminder is Remind me pressed with the ringing bell.
  - **Each song says for itself whether it is out; the album's date never decides.** A song with `playParams` is out (plays, under "Out now") even with no `releaseDate`; one with a `releaseDate` ahead, or neither, is coming. This holds in the library's copy, library lists, search, top songs and playlists; Play queues only songs that are out (`kit.PlayableRefs`; the service refuses the rest with `not_released`). A library-only song (no catalogue copy) with no `playParams` and its own `releaseDate` on an album that is out is marked not playable (`mapper.libSong`; Apple answers its library ID with "no longer available") and its row says "Unavailable"; one with no date and no `playParams` follows its album's date and waits for the next sync.
  - **Two groups**: songs that play first under **Out now**, then the rest under the day ("Out 22 Nov"), each in the record's order with its own track numbers; no row repeats the day and no duration column fills with dashes (`TrackListOpts.BlankDuration`). All coming: one heading; all out: none. Two groups have no disc headings or index. Coming rows are the list's disabled rows (`--ink-faint`, 4.5:1). Over 200 songs: the order is kept and each song not out says "Out 22 Nov"; on a classical album a group heading carries the first row's work.
  - **A year and no day** ("Out 2027"): no countdown or Remind me; the line says "The day hasn't been announced yet"; one "Out 2027" heading. **No song out**: no Play disc; Pre-add (or Remind me) is the one ink-filled button.
  - **When it comes out while open**: the countdown becomes **Out now** with "Updating the songs" under it, "{album} is out now" is announced once (`c.Announce`) and the album refetched every minute. The service says an album is out from its date alone, so the state holds while waiting songs are still unplayable, up to 30 tries (~half an hour), then they show as they are ("Unavailable"). Meanwhile the head keeps its shape and songs aren't marked "Unavailable".
- **Below 860px of content** (940px window): the same band with a 168px cover beside the title and a 72px dissolve; actions run under the cover and title when the text beside the cover is under 400px. Songs follow at full width, then fine print and notes; disc headings stand in for the index. No margin.
- Then Notes at a reading measure (58ch) and Apple's shelves in Apple's order, with radio episodes about the record ("More to hear") after its music videos.

## Artist page

The act's press kit: who they are and what is newest, what to play first, the career year by year, then the company they keep. It answers "who is this" on the first screen and never repeats a release to fill space.

- **The header** is one row on the backdrop wash: the text column at the leading edge, the latest release in a second column, the round portrait at the trailing edge (200px; 256px from 1500px of content; 176px under 1040px; 112px under 720px).
  - **Text column**: name 32/36; the catalogue line with the kind first (`Artist · Alternative · Abingdon, Oxfordshire, England`; `Artist · 1 release` when the page holds every release of a small act); the biography's first paragraph at 13 muted, two lines at a 32rem measure; "Read more" (scrolls to About and moves focus there); the actions on one row.
  - **Latest release**: a 152px column from 1040px of content (192px from 1500px): the cover with the amber Play disc over its corner, title 16/600, `Latest release · 13 Aug 2025` and `Album · 12 songs` in meta type (Apple's " - Single"/" - EP" suffix moves into that line). Narrower, it is a row under the text after a hairline: 88px cover (64px under 720px), lines and Play disc at the end. The disc plays the album through the item players and is left out where it cannot play (not out yet); title and cover open it. An act with one release has no slip.
- **The lead**: top songs (six rows numbered in Apple's popularity order; the rest behind See all) with the essential albums beside them from 800px of content in a 340px `surface` panel at radius 8 as a release list; under 800px the panel follows the songs, albums in two columns.
- **Release lists** (essential albums, Appears on): 52px rows with a 40px cover, title 14/500, a 13 muted line (the year; for Appears on the artist and year), a `--hover` fill at radius 6 reaching 8px past the covers to line up with the heading. Rows open, select, drag and open their menu like cover tiles; ↑/↓ move between them.
- **Bands**: heading at 24/30 with a hairline to the column's edge. Empty shelves and bands are left out.
  - **Discography** is a career line: the releases the page holds (albums, singles and EPs, live, compilations) once each, newest first, newest 18, grouped by year. The year (16/600 tabular, faint) sits in a 64px left gutter (52px under 720px) with a dot and a 1px rail linking years. A year's releases are release rows (two columns from 840px of content when a year has four or more), each saying its kind (`Album`, `Single`, `EP`, `Live`, `Compilation`, or `Out 19 Nov`). Under it a ghost link names each shelf view the timeline doesn't show whole (`Singles and EPs featuring Radiohead ›`). Music videos follow as a row of 16:9 tiles.
  - **Related**: Appears on (a release list), playlists featuring the artist, similar artists.
  - **About**: a spec column (From, Born or formed, Genre at 200px) ahead of the whole biography at a 32rem measure; narrower, the facts run in a row above.
- A library artist keeps its library shelves (albums, singles and EPs, songs in your library) between header and lead; its line counts the library (`Artist · Alternative · 3 albums, 20 songs in your library`).

## Library Artists

An overview, not a launcher: every library artist on one side, the open one on the other with their library albums. Moving between artists never leaves the page.

- **Two columns, two scrolls**: the list is a 320px column as tall as the window with its own scroll box and a 1px `--line` to the detail, which scrolls with the page, so the album grid virtualises against the detail's pane. The page bleeds to the content edges.
- **The list**: title and count on one baseline (24/650 and 13 muted; `1 of 12 artists` while filtering), then the filter (32px, the Shortcuts filter's field). Artists run A to Z under a letter heading each (13/600 ink with a 1px `--line` running right), `#` last; the letter rail sits at the right edge while the filter is empty. Rows are 44px: 36px round portrait (the artist's own, else their newest album's cover, else the placeholder), name 14/500, library counts at 12 muted (`12 albums, 130 songs`, tabular). The open artist is `--active` at radius 6; hover `--hover`. Fixed heights, so it never measures.
- **The filter** matches as you type, ignoring case and accents (`bjork` → Björk), best first: names starting with it, names with a word starting with it, any substring, then the name without spaces and punctuation (`acdc` → AC/DC). Filtering drops the letter headings. Artists come from one query (`LibraryService.ArtistIndex`: name, portrait, album and song counts; SQLite only; a collaboration counts and lists under each credited artist, `docs/architecture.md`, "Artists of a song and an album, stored"), so filtering never calls Go.
- **The detail** is the open artist's library, not the catalogue.
  - **Head**: portrait (144px, 192px from 1500px of page width, bottom-aligned with the actions), name 32/36, line (`Artist · 12 albums, 130 songs`), amber play disc, Shuffle, **Full artist page** (biography, top songs, full discography) and the artist's menu; a 1px `--line` follows.
  - **Albums** is a cover grid, newest first; **Singles and EPs** under their own heading (each heading has its count and a 1px rule right). Apple's " - Single"/" - EP" suffix, or the single flag, decides the group; the suffix moves to the tile's line (`2020 · Single`). Play and Shuffle read the artist's songs from SQLite when pressed. An artist with songs but no albums shows their songs (the track table) where albums would be.
- **In the URL**: the open artist is `?artist=<library id>`. With none (or one not in the library) the first match is open without writing the URL. A click adds a history entry; arrow-key moves replace it.
- **Keyboard**: the filter (a combobox) and the list (a listbox, the second Tab stop) share keys: ↑/↓ move the open artist (PageUp/PageDown by ten, Home/End), Enter or → go into the detail, Escape clears the filter and from the detail returns to it, typing on the list types into the filter. The open artist is the active descendant of both; the match count is announced.
- **Narrow windows** (page under 880px, i.e. a 940px window with the sidebar open): list and detail take turns. The list fills the page; choosing an artist (click, or Enter which opens the filter's top match when nothing is marked) shows the detail with a ghost **‹ Artists** button above and the artist's name as h1. Arrow keys move a cursor without opening. The list stays mounted while hidden so scroll and filter survive; Back returns to it with focus in the filter and the artist marked; Escape in the detail focuses the button.
- **States**: signed out, syncing, empty and error are the library gate's block in place of both columns (with the `Artists` title). Loading draws fourteen list rows; an artist's albums loading draw six cover tiles, failing an inline error with Retry. No match: "No artist matches “xyz”" under the filter and no detail.

## Now Playing

The record held open: the sleeve on one side (cover and label copy), the insert on the other, one at a time: the lyric sheet (Lyrics) or the running order (Up next). It covers the page column, so sidebar, top bar and player bar stay, over a wash of the cover (Backdrops). A fold, one 1px `--line` from the top of the view to its foot, divides the two.

- **The sleeve**: the cover at a fixed size (the smaller of what the column's width and height allow): 560px from 1800px of column and 1050px of height, 480px from 1500 and 900, 400px from 1000 and 720, 320px from 880 and 640, 240px in a shorter window. The view uses the page column up to 1760px, centred beyond.
  - The cover and label copy are one block held at the top of the sleeve column, 24px down, level with the insert's tabs. The column is the cover's width plus 48px each side; a taller block is cut at the foot; the copy starts at the cover's left edge.
  - **Label copy**: title 32/36 (24/30 under a 320px cover), up to three lines; artist 16/500 and album 13 muted, both links out that close the view; the marks the bar shows (Explicit, Preview, and, while the song plays as Spatial Audio, Dolby's double-D alone in the quiet `Tag`, 10px high, an image named "Dolby Atmos": no colour); where the Spatial tag would be, the line saying why a song with a Spatial mix plays stereo while Spatial Audio is on ("Stereo · Apple keeps this song's Spatial Audio mix for its own apps": 12/16 muted, ≤ 2 lines); then Favourite, Suggest Less and View credits (the song page).
  - **A station** shows its name, a Live line with the dot (amber while it plays) and what is on air. **A local broadcaster** is headed by the song its stream names (its cover, its artist under it), then the station, genre, place, description and an Open website button. **A music video** shows its 16:9 frame at the cover's width and a Show video button.
- **The insert**: its header is one row, tabs in words (Lyrics, Up next) and Close, 47px tall over a 1px `--line`; the shown tab is ink with a 2px ink rule on that line (not amber). A station or a song outside the catalogue has no lyrics: only the heading Up next. The view reopens on the pane it showed last; the bar's Lyrics opens it on the lyrics and Queue (or Q) on Up next, each closing the view when its pane is already showing. The queue beside the page steps out while the view is open and returns when it closes.
- **Each pane's controls sit at its foot** in a 52px strip under a rule of the header's length: the lyric sheet's Translation and Pronunciation at the start, the timing nudge and Full screen at the end; Up next's line ("9 songs after this one", or the station) at the start, Clear and AutoPlay at the end. The header holds only tabs and Close.
- **One text edge**: tabs, both rules, lyric lines, queue numbers and the foot's line start 24px from the fold. Up next is the queue's own list (rows, keys, drag and drop; groups per Lists); on the wash its hover and focus fill is ink at 6%, the playing row's ink at 5%, and its equaliser holds still. The Next heading has no detail line here (the foot says it).
- **The sheet's reading position** is measured from the sheet's own height: the sung line stands a third of the way down, and the first line starts there too.
- **Narrow** (under 880px of column): the sleeve becomes a header (168px cover beside the label copy and Close) over the tabs and the pane at full width; no fold.
- **No lyrics**: the dashed block ("No lyrics for this song", the reason) with one link, Lyrics sources, to Settings → Playback.
- **Cost**: the page under the view stays built (keeps scroll) but is not drawn and takes no input, so motion covers don't repaint under it. Layout follows the view's last box and changes only when its size class does. The pane not shown is not built (on Up next the lyrics' timers are gone). Motion artwork plays from one rendition (asked at 560 DIPs, the largest class) at every size, so resizing never reloads it.
- **Focus**: opening focuses the shown tab; leaving full screen returns focus to Full screen; Escape closes from anywhere.

## Lyrics

A lyric sheet: words set in verses down one column in the house type, amber only where the voice is. Now Playing's lyrics column is the sheet (`internal/ui/features/player/lyrics_sheet.go`, timing in `internal/ui/lyricsync`); Full-Screen Lyrics lays the same lines out differently; the mini player shows the sung line (`internal/ui/features/miniplayer/sungline.go`).

- **One sung line**: the only line in `--ink` (timed by line only: `--amber-ink` itself); earlier lines `--ink-faint`, later `--ink-muted`, plain lyrics `--ink`. Word-timed lyrics light each word `--amber-ink` as the voice reaches it: short words light whole as they begin; held notes (≥ 600 ms) fill in the reading direction, stepped ~12 times a second behind a soft 0.5em edge. Lines change colour without a transition.
- **Words move, letter by letter** (word-timed lyrics; `internal/ui/kit/media_wordmotion.go`): a letter starts to rise as the colour reaches it, is up 0.05em (0.10em in background vocals) 180 ms later (sine out), then once lit comes straight back down over 220 ms: a short pulse running along the word. Unsung and sung words stand still. Moving letters are drawn individually at fractional pixels; at rest the word is sharp. Ligatures are off in lyrics.
  - A word held ≥ 1 s of 2 to 7 characters (CJK any length) also swells, letter by letter over the first 40% of its time: ~106% (≤ 112%) about each letter's centre, glowing in `--amber-ink`, the line's last word more strongly. Right-to-left and wrapped words rise as one unit and don't swell.
  - A word held ≥ 1 s of 2 to 7 characters (CJK of any length) also swells letter by letter, starting in turn over the first 40% of the word's time: each to ~106% (≤ 112%) about its own centre, drifting from the word's middle and up a little over its rise, glowing in `--amber-ink`, the line's last word more strongly. Right-to-left words rise as one unit and don't swell; wrapped words don't swell.
- **Verses**: a pause ≥ 3 s between lines, or a change of the song part Apple names ("Verse", "Chorus"), starts a verse: a 32px gap (0.9em in Full-Screen Lyrics). While the voice rests in a break nothing is lit; in a break ≥ 5 s the dots stand in.
- **Instrumental gaps**: where no line is sung for ≥ 5 s (between lines, or from the start to a first line ≥ 5 s in), three dots stand where a line would, sized from the next line's font (0.6em across, 0.25em apart: 14px and 6px in the sheet, 43px and 18px at 1080px in Full-Screen Lyrics). Only line- and word-timed lyrics have them; they are the sung line while the gap runs.
  - Unlit dots are `--ink-muted`; each fills with `--amber-ink` from the reading side over its own third of the gap, stepped ~12/s (whole at its third's start under reduced motion).
  - While the gap runs the dots ride a slow wave (0.22 of their width on a 2.4 s period, each a sixth of a period behind the last, growing in over 600 ms); in the last 520 ms the wave settles, the dots swell 15% (180 ms, `out`), gather into the middle dot's place and shrink away, gone as the line begins. They move by transforms painted from the lyrics clock in dot-only frames, only while a song plays; paused, still to come, or under reduced motion they stand still. Passed dots keep their place undrawn so nothing moves.
- **The sheet follows the voice**: the sung line stays a third of the way down (`readAt`); lines glide past it in a cascade (sung line and earlier first, later lines 60 ms later each, ≤ 240 ms; 600 ms each, exponential out, no bounce). A seek back glides them down. Seeks over 6 lines (or a sheet's height), the first line, a song change and reduced motion place lines without the cascade. The user's own scroll is left alone for 4 s, then the next line glides once to the reading position. Clicking a line (or Enter) seeks to it and takes the sheet back.
- **Edges**: the sheet fades over its top and bottom 3rem so a line leaving never shows clipped glyphs; it draws only while lines glide.
- **Under each line**, smaller, `--ink-muted`, each on its own line: background vocals (600; they light on their own timing), then, when switched on in the view's bar, the romanisation (400, lit like the line when word-timed) and translation (400) in the language chosen in Settings → Playback → Lyrics.
- **Duets**: the second voice is indented 1.5em and italic; lines every voice sings stay at the margin, upright, the first of each such passage headed "Together" in meta type `--ink-muted`. Never voices on opposite sides.
- **The mini player** puts the sung line in the album's place under the artist: ≤ 2 lines at 13/18 `--ink` after a 12px lyrics glyph, words lit whole in `--amber-ink` (no fill). Before the first line, in breaks and for songs without synced lyrics it shows the album in `--ink-faint`.
- **Keyboard**: in Now Playing's column the lines are one Tab stop (the sung line, or the last focused): ↑/↓ move, Home/End go to the ends, Enter or Space seeks there. Full-Screen Lyrics has its own keys, active only while it is open.
- **Motion and cost**: lines glide as poses and words are painted from the clock (`kit.SweepText`; `docs/ui-architecture.md`, "Now Playing and lyrics (`features/player`, `lyricsync`)"), asking for frames only while a word fills, rises, falls or swells and sleeping on a timer between. Under reduced motion or reduce effects every word lights whole as it begins, nothing lifts, swells or glows, and lines jump.

### Full-Screen Lyrics

The song's phrasing is the layout. Entry points: Shift+L, and Full screen in Now Playing's lyrics tools. Called Full-Screen Lyrics in menus, the palette and tooltips (`internal/ui/features/player/lyrics_stage.go`, `nowplaying_room.go`).

- **A column on the cover's wash**: starts at 8% of the window's width, ≤ 70% wide; the right third holds only the wash (`kit.Backdrop`, nothing over it: no box, card or glass). The view is dark in a light theme too (`theme.Scope` over the dark tokens and the dark scrim): it is read across a room and left on a TV.
- **One size**: the sung line and the lines around it are all 72 at 1080px of window height, scaling with height (≥ 22): ink and distance tell lines apart, not size. Weight 700, line height 1.05. A line wraps to two lines before its size steps down through 58, 46 and 40 at 1080px; plain lyrics are all 64.
- **Where lines stand**: the sung line's middle at 45% of the height; one or two earlier lines above in `--ink-faint`, the next two below in `--ink-muted`, fainter by distance; nothing beyond. In a short break nothing is lit and the coming line waits in the middle. In an instrumental gap the dots stand in the middle (gaps still to come take their own place; passed gaps fade and take none). Verse and line gaps, duets, "Together", background vocals (0.42em, 600, muted), romanisation and translation follow the sheet; words light and held notes fill as there (`kit.SweepText`).
- **Motion**: when the sung line advances every line glides to its new place in a cascade (sung line and earlier together, later lines 60 ms later each, ≤ 4 steps), 600 ms exponential out (`climb`), carrying its fade into its new rank. A glide moves and fades a line and **never scales it** (the sung line paints its fill through clips; a clip inside a scaled element is a mask the CPU rasterises every frame). Each line and each gap's dots is its own pose, so glide frames only paint; text is shaped once per line and size; the view is built when the sung line changes, not per frame. A seek of more than a few lines cuts.
  - The wash drifts (`drift`: a few percent of scale and slide over 40 s and back); it stops under reduced motion and Reduce effects, on battery and while the window is hidden (`MotionPolicy.Ambient`). Reduced motion: lines jump. At a song change the column fades out, the wash crossfades (300 ms) and the new lines rise in.
  - The wash drifts (`drift`: a few percent of scale and slide over 40 s and back); it stops under reduced motion and Reduce effects (no wash), on battery and while the window is hidden (`MotionPolicy.Ambient`). Reduced motion or Reduce effects: lines jump with no delay. At a song change the column fades out, the wash crossfades (300 ms) and the new lines rise in.
- **The strip**: hidden on open. The pointer moving or any key brings it; it goes after 3 s without either while the song plays (taking the pointer), and stays while paused, loading or failed. It is the verse block's foot: a 1px `--line` rule across the column's margins, then three parts on one line, sides sharing what the middle leaves so the middle stays at the strip's centre at any width.
  - **Left**: 56px cover, title 20/600, artists 17 `--ink-muted`.
  - **Middle**: the transport (previous, amber play/pause, next: the bar's own buttons, commands and rules, so what a live station can't skip is unavailable here too), under it the scrubber with elapsed at its start and time left at its end (15 `--ink-muted`, tabular, fixed width). The cluster is 44% of the window, ≤ 640px (scaled with the view).
  - **Right**: the timing nudge and Exit full screen.
  - **The scrubber is the bar's seek slider** (`seekPad.slider` in `bar.go`, one implementation, own drag state each): drag to seek (thumb and times show where it lands; seeks once on release), click to jump, ←/→ with focus. 3px track (5px under pointer or focus), amber fill (`--amber-ink` on the stage), ink thumb. A live station's and a non-seekable song's is disabled with times `–:––`.
- **States**: no lyrics or instrumental: the wash, the cover at 42% of the window's height in the column's place with title and artist beside it, and "No lyrics for this song" in `--ink-muted`. Loading: the layout with flat bars. A failed load: the error block with Retry.
- **Keys** (shortcuts in the `lyrics-room` context, shown in the shortcut list and rebindable): Escape and Shift+L leave; Space plays and pauses; ↑/↓ seek to the previous/next line (plain lyrics move the reading line); ←/→ seek 5 s; Home goes to the start; `[`, `]` and `\` nudge the timing. Media keys are the system's.
- **A TV left on**: while open and playing the screen is kept on (`Env.Window.KeepScreenOn`).

## Radio

`/radio` answers what is on air now and what follows. Apple's live stations open as a programme guide: a time ruler across the top, one lane per station, each programme a box set by its real start and end, one line down every lane at now. Local broadcasters follow; then Apple's radio page in bands. Headings hang in a left rail as wide as the guide's station column, so the guide, broadcasters and bands start on one vertical edge.

- **The guide** ("Live now"): the heading sits over the station column, level with the ruler; the board reaches 8px past the content on the left. Rows are 72px: **station column** (232px: art 56px, name 14/500 ≤ 2 lines, play control at its end) and **track**.
  - The track window starts 30 minutes before now and spans as much as the width allows at ~3.4px a minute, in half hours, 90 minutes to five hours (120 at 940 wide, 240 at 1440).
  - The ruler names every half hour (meta, tabular; hours `--ink-muted`, half hours `--ink-faint`) with a tick; a flag in `--ink` with `--ground` text at now carries the clock time; a `--line` hairline at every hour runs behind the boxes. **One 2px `--ink` line** runs from the flag down every lane over the boxes. The window starts on the minute and moves only when the board reads the clock (every 30 s), never per frame.
- **Programme boxes**: 56px high, radius 6, placed by start and end and clipped to the window (a programme begun earlier is cut at the left and shows "‹ 09:15"; one running past the right shows a chevron). Back-to-back slots with one title are one box.
  - **On air**: `--active`, title 600 and, with an end to count down to, "45 min left · 10:00 AM–11:00 AM" in meta (slot only if it fits) and a 2px bar along its foot up to the now line; its words sit on the wider side of the now line so it never crosses them.
  - **A named show to come**: `--hover`, title 14/500 and slot. **The station's own hours** and **a programme ended inside the window**: a 1px `--line` outline with the tagline (or description) at 13 muted; the station's own hours run to the next named show, and to the schedule's end the box shows the tagline alone, no bar.
  - A box too narrow for words keeps its name for assistive technology ("The Zane Lowe Show, 10:00–11:00"). Each box links to the station page (not a Tab stop; the station column's link is the one).
- **Play and state**: the play control is always shown (32px ghost circle). The column takes `--hover` while the pointer is on it or a control in the row has focus. The playing station takes amber where the guide shows it: its name in `--amber-ink`, the equaliser replacing the play control, its programme's bar amber; nothing else on the board is amber.
  - A station Sona can't play has no play control: its lane is one outlined box saying why with the `CircleSlash` icon. A live station with no schedule shows its tagline the same way. Below 940 the guide keeps its columns with a shorter window; bands stack headings over content.
- **Stations with nothing to open**: a station opens a page only when it has something to show (a live station's schedule, an episode's show, the songs a track station plays first). A local broadcaster has no schedule, so no page; a live station whose schedule is empty is treated the same, in the guide too.
  - **One shape everywhere** (`kit.StationLabel`, `StationCue`, `OpenWithoutPage`): one control, the name, named "{name} Play" / "{name} Pause"; a press pauses a playing station and resumes a paused one, never restarting; the mark is a 16px play triangle (pause bars while playing) in `--ink-muted`, shown on hover and focus, after the title on a wide card, link tile and the lead, over the cover on a tile or row; no second disc; a link and a button are never mixed in one tile.
  - A broadcaster's row (the shared station list) is a button "Play {name}" with the name stretched over the row and the menu beside it (Play, Copy link). While it plays, the equaliser replaces the mark and the second line is the song on air ("Artist – Title") instead of the tagline.
  - For a local broadcaster the player bar's live line, its cover, Now Playing and MPRIS show the song its stream names, with the catalogue's cover when Apple has that exact song, else the station's. Now Playing: song first, then "On air · {station} · {genre} · {place}", TuneIn's description and an Open website button. A song change is not announced.
- **Controls that don't apply to a station**: Go says which controls apply (`controls` in the playback state; `coordinator.Snapshot.Controls`) and every surface follows it. AutoPlay's own station is the user's queue and changes nothing.

  | Control | Song or album | Station of songs (Hits Station, a song or artist station) | Live station |
  | --- | --- | --- | --- |
  | Play / pause, volume | yes | yes | yes |
  | Next | at the end of the queue only with repeat all, a station or AutoPlay | yes (no limit) | no |
  | Previous | restarts after 3 s, else the song before | restarts the song only; nothing in its first 3 s | no |
  | Seek bar | yes | yes | no: the live line (dot, "Live", what is on air) |
  | Shuffle, Repeat | yes | no: "Not available while listening to a station" | no: "Not available while listening to a live station" |
  | AutoPlay toggle | yes | no (as above) | no (as above) |
  | Play next / Play last | yes | no (as above) | no (as above) |

  Each surface keeps its layout and says why, so nothing disappears quietly:
  - **Player bar and mini player buttons, the queue's AutoPlay toggle** stay at 40%, disabled in look but focusable, the reason as tooltip second line and accessible description; a press does nothing. Shuffle and Repeat read off whatever they were set to.
  - **Menus** keep Play next and Add to queue greyed, the reason under the label in `--ink-faint`.
  - **Keys** (Ctrl+←/→, Shift+←/→, S, R) do nothing and say the reason once in the notifications region. The palette leaves those commands out.
  - **MPRIS** reports `Shuffle` false, `LoopStatus` None and refuses writes; on a live station `CanGoNext`, `CanGoPrevious`, `CanSeek` are false too.
- **Bands** after the live part: Stations (the user's own first, Apple's top and genre stations), Shows and episodes, Browse (links). Apple's order holds inside; band line and heading are Discover's. Apple's own rows of live stations are left out while the board lists them. Signed out, the Stations band opens with a "Your stations" block saying what signing in adds, with Sign in.
- **Errors**: a failing block says so in place beside its rail heading; when nothing loads, the page says it once with one Retry.
- **The station page** (`/station/{id}`) keeps the station's identity in a column that stays in view as lists scroll: cover in two size classes (264px, 320px from 1500px of content), name 32/36, byline (show, host, tagline, or what a track station was made from), catalogue line, notes, Play disc and menu. The lists (the note of a station Sona can't play, "On air", the schedule, a track station's first songs) take the width left, ≤ 1100px, each under a ruled head. Under 800px of content the identity stacks over them with a 112px cover beside its lines.
  - **The schedule is a vertical timeline**: each programme not yet ended is a row: start time (14/13 tabular), a 28px rail and its box in the guide's look with art at 48 (requested at exactly 48), title, description (2 lines) and, on air, the time left. The rail is a 1px `--line` with a hollow dot at each start; for the programme on air it is inked from its start to how far through it is, ending in a larger dot (amber while Sona plays this station). Same-title back-to-back slots are one row. Read every 30 s like the guide.

## Link lists

Apple ends its catalogue pages with lists of links, "More to Explore": hubs (Browse by Genre, Decades, Charts), then every genre. They are the page's way on, so they are controls (`internal/ui/kit/collections_items_linklist.go`, one component for Discover, Radio, Home and editorial pages whenever Apple sends one).

- **A button each**: ≥ 44px, a `--hover` fill at radius 6 (`--active` on hover and press), name 14/500 in ink, two lines before cut. The one glyph is a 16px arrow out in `--ink-muted` at the end of a link that opens in the browser (named "… Opens in your browser"). Nothing else is added: Apple sends only a label and URL, and amber means playing.
  - In light the tile also has a 1px `--line` border (the one place a fill and a line go together: `--hover` is only ~1.1:1 against the ground). In dark the fill is clear alone and the border transparent (same box). Focus is the usual 2px ring.
- **Columns**: as many as hold a button of 184px, 8px apart, filled top to bottom in Apple's order (`itemsLinkGrid`) so alphabetical genres read down a column and Tab follows. A short list keeps the long list's tracks so button width is uniform. Columns fill so the last holds ≥ half of one (21 genres at five columns: 6, 6, 6 and 3).
- **Continuation**: Apple splits a long list in two; the second has no title and sits 24px under the first (the buttons are 8px apart); it is its own region, "More links". Every link is a Tab stop in reading order (navigation, not a list to arrow through).

## Concerts

`/concerts` answers what is on near me and when. Set like a sheet of tickets: each day a stub (weekday over a big number) with that day's shows beside it, read down by the venue's calendar.

- **Header**: title 32/700 with the outline location button beside it, then a 13 muted line (where the list is near, how old it is). Filters in one row of 32px controls: dates (any, this week, this weekend, next 30 days, or two date fields), genre, and a switch "Your artists (n)" shown only when the signed-in account has shows here. They live in the address (`when`, `from`, `to`, `genre`, `yours`); a change keeps the list until the new one arrives.
- **The coming days**: the next 14 days as one row of cells (≤ 72 wide): weekday 12 over day number 16/600 tabular. A day with shows is a button named "Wed, Apr 14, 2 shows" with 1 to 3 4px ink dots (not amber); a day without is `--ink-faint` and inert. A button scrolls the agenda to that day and focuses its first control. One Tab stop, arrows move along. Left out when no day has a show or the range is under a week; counts only shows the filters leave.
- **The agenda**: months under a 24/650 heading with their count at 13 muted (`April 2027 · 2 shows`; the last month's count is left out while Apple has more shows than asked for), then days. A day is a stub: weekday 12 muted over day number 32/700 tabular in a 64px column, a 1px `--line` rule the height of the day, its rows to the right. Days 8px apart, months 48px. Day, month and clock are in the venue's time zone and the interface's language (a clock that isn't this computer's carries its zone: "8:00 pm EDT"). Shows are Apple's, soonest first.
- **A row** is 72px: start time at the venue's clock 14/500, the headliner's round 56px portrait, the line-up 16/600 (link to the artist) over venue and city 13 muted with the straight-line distance at 12 faint (`6 mi away`; miles where the locale uses them), and the one action at the end; a followed artist adds a third line. `--hover` at radius 6. **Get tickets** is an outline button: one seller opens its page in the browser (trailing arrow), several are a menu (chevron), none no button.
- **Where**: the header button names the chosen city or says "Set location" while on the default (the line under the title says what that is: the storefront's main city). It opens a dialog: a search field and Sona's own city list (storefront's first, then well-known), city 14/500 left, country 13 muted right, a check slot on every row; a sentence says the choice stays on this computer and Apple is told only the area; "Use my storefront's main city" undoes it. ↓ moves field → list, Enter takes the first match, Escape returns focus to the button.
- **States**: no concerts near the city says so with Apple's "No concerts" and "Set location"; filters matching nothing: "Clear filters"; a failed load: the error block with Retry; a stale copy says when it is from.
- **Elsewhere**: an artist's page carries "Upcoming concerts" (three rows, near the chosen city first, "Show all n"); Home carries "Concerts in {city}" where Apple puts its concerts shelf (six rows in two columns, "See all"). Apple's own concerts links open this page.
- No amber: nothing here is playing.

## New from Artists You Love

The artist tracker's list (`docs/architecture.md`, "Artist tracker"): what favourited artists have put out, newest first. A shelf of For You ([Home](#home)) and behind "See all" a page (`/new-releases`). Operate, not Persuade: a plain list, each release a cover and two lines; no hero, tiles, colour beyond covers, or amber.

- **The shelf**: a ruled head over up to four rows, no group headings: upcoming (soonest first), then unread that are out. Right under the lead, only while something is unread or upcoming and the tracker is on. A row read and out is on the page only.
- **Header**: title 32/700 with outline buttons *Mark all as read* (greyed with nothing unread) and *Clear list* (left out of an empty list), and a 13 muted line: what the list is and when last checked ("Checked 3 hr. ago", `i18n.RelativeTime`, or "Not checked yet").
- **Groups**: *Coming soon*, *This week* (last seven days), *Earlier*, each under a 16/600 heading with its count in `--ink-faint`, 32px apart; empty groups not drawn; each a table for assistive technology named by its heading.
- **A row** is 64px: a 12px unread-dot slot, 48px cover (radius 4, 6% edge), title 14 and "Mia Vale · EP" at 13 muted, and the date right-aligned in a 104px column (13 muted tabular: "Out Nov 27" to come, "Nov 14" once out, the year alone when Apple gives no day). " - EP"/" - Single" suffixes come off the title.
  - **Unread is said twice**: an 8px `--ink` dot (never amber) and title at 600 (400 once read); the description starts "Unread".
  - `--hover` at radius 6; a selection takes ink at 12%; the title underlines on hover. Two 24px ghost buttons at the end: *More* (while hovered or focused) and *Remove* (a cross, pointer only). Under the keyboard a row is one Tab stop; remove is the menu's *Remove from list* and Delete.
  - **Opening a release marks it read** and goes to the album. Selection, drag and the item menu are the albums' own; the menu adds *Mark as read* (unread rows) and *Remove from list*; an upcoming release carries *Remind me*.
- **No sidebar link, unread count or go-to shortcut**: the shelf, the notification centre's "N new releases" entry and a desktop notification's click open the page.
- **States**: tracker off (default): *Release tracking is off*, a sentence naming the setting and *Open Settings*. On with nothing yet: *Nothing new yet*, one sentence saying it looks about once a day. A list found before the tracker was turned off stays readable under "Release tracking is off".

## Replay

What the account played most in a year, month or all time, as Apple keeps it (`docs/apple-music-reference.md`), set as a chart show of the user's own listening. It answers what did I play most, what climbed, what is new, and lets me play it again. Read with Operate affordances: every entry opens and plays like Home's rows.

- **Route**: `/replay?period=year-2025` (or `all-time`, `month-2025-11`; none opens the newest year). No sidebar link: Home's Replay card, Discover's Replay hero and any replay.music.apple.com link shown in the app open it, and the palette has "Open Replay". A link Sona is launched with (`app.ParseURL`) does not (that parser doesn't know the host).
- **The title line** is the h1 "Replay" and the period switcher: All Time, then years newest first (`ReplayService.Index`), one tab list; where years don't fit (tiled window, long history; `fit` estimates the tabs' width) a Select with the same choices. A chosen year shows its months under it (`Months`): "Whole Year" ("Year So Far" while running), then short month names. A month Apple has no Replay for (in progress, too little listening) is disabled with Apple's sentence as tooltip; opened anyway (a link, Back) its tab keeps the chosen tab's rule. The period is in the route (Back returns to the last); a year the route names that the index lacks is added to the switcher.
- **The opening statement** is the page's one type moment: the period's one hard fact set large, beside the Replay playlist's cover (200px, 128 under 560px of band; 32px between). Text, not a heading (the h1 stays "Replay").
  - **Minutes** at 32/36 700 ink: `52,340 minutes` (proportional figures: it neither updates nor aligns).
  - **What they were** at 16/600: `of music in 2025`; a month `of music in November 2025`; All Time `of music since 2017` (`of music over all time` with no first year); the running year `of music in 2026 so far`. With no minutes the period's name takes the large line and this is left out.
  - **The catalogue line** (meta, tabular, middle dots): `1,512 songs · 402 artists · 118 albums · 30 genres`; a missing total is left out; a copy Apple couldn't renew adds "Couldn't refresh · from 3 hr. ago".
  - **The playlist** (a year and All Time; a month has none): its name 14/500 as a link with `100 songs` at 13 muted, then the amber play disc, Shuffle (reads the playlist's songs, plays shuffled), ghost "Highlight reel" (a year only) and the item menu. A year without a playlist has the reel's button alone under the catalogue line.
  - **The wash**: title line, months and statement sit on the playlist cover's backdrop under the ground scrim, full bleed (`kit.Backdrop`, `kit.BackdropURL`). A month's statement stands washed in its number one album's backdrop where it has Top Albums, else plain ground. Reduce effects: plain ground.
- **Charts** are ruled sections (`kit.RuledShelf`) 48px apart in Apple's order, each set as what it ranks. Ten places show; "Show all N" opens the rest in place and, where the summary held fewer than Apple has, loads the rest with `ReplayService.More` page by page (a skeleton under the places; a failure is an error block with Try again, loaded places kept); "Show fewer" closes.
  - **A row** is Home's 56px row: rank (13 muted, tabular, right-aligned), the movement column, art (40; round for artists), name 14/500 with the artist at 13 muted for songs and albums, value at the right (`4,120 min`; `212 plays` on the song chart), then the more button.
  - **Top Artists is Home's A-side**: number one is the lead column: round art 160px (120 under 900px of chart), rank and movement on one line under it, name 24/650, `4,120 minutes` 16/500 muted. Places 2–10 are the running order beside it (`leadGap` 32 past the plates) with hairlines; under 900px the lead's art sits beside its words and the order runs under.
  - **Top Songs** is a track list in two columns from 1000px of chart: 1–5 left, 6–10 right; open, the first half down the left and the rest right (column-major). The two columns keep their ten places, with the skeleton under them, until every page has loaded (or a page fails and what loaded shows). One column when narrower.
  - **Top Albums** are cover tiles (160px minimum, growing to fill, `kit.CoverColumns`), wrapping: under each cover the rank and movement on one small line, then title 14/500, artist 13 muted, `2,400 min` 12 muted tabular. Hover or focus shows the amber play disc on the cover's corner and the more button on its other. Closed, it shows nine where the tenth would stand alone on the last row.
  - **Top Playlists and Top Stations** sit side by side from 900px, two half-width ruled columns of compact rows (track row's 44px with 32 art); stacked when narrower, full width when Apple gave only one.
  - **Top Genres**: one ruled section with the genres in rank order as a wrapping run of text, each `1 ▲3 Pop 6,400 min` (rank 13/600, genre 14/500, value 13 muted), 40px apart. No art, page or menu: no Tab stop; read as a list.
  - **The movement** is the design's signature: a narrow tabular column between rank and art in a row, beside the rank on a tile's or the lead's rank line and in the genre run, ink-muted: a small drawn triangle and the places moved (▲3, ▼2), a dash for the same place, NEW in the ink tier, nothing when there is no earlier period. **Never amber.** Triangles are drawn, not set (the grotesque has none). Assistive technology hears it in the place's description: "Number 3 · The Lantern Choir · up 3 places · 4,120 minutes", "same place", "new".
  - **Places behave as Home's rows** (Choosing and playing): a chart is one list and one Tab stop in rank order (the lead is its first place). Arrows, Home, End move place by place (on tiles Up/Down move by a row); Enter or click opens the artist, song, album, playlist or station page; Space plays where the item plays (an artist only opens); Shift+F10 or the Menu key opens the menu; hover or focus shows the play control and more button. Places select and drag as Home's do.
- **By Month** (a year only): a ruled ledger of up to twelve lines: short month, then the month's top artist, song and album as links with 32px art, under a head row (Artist, Song, Album at 12 `--ink-faint`). Under 640px the three stack, no head. A kind with none leaves its place empty; a month with none is absent.
- **Remember Last Year?** (a year with a year before): three pairs (Top Artist, Song, Album), this year's beside the prior year's, years labelled above names (art 48px); under 640px the kind heads its pair.
- **Milestones**: compact cells under a hairline: value 24/650 tabular over its kind at 13 muted (`10,000` / `minutes`), then "Reached Aug 18" at 12 muted (the year only for All Time; Apple's date is a day without time, read in UTC). A finished year shows only what was reached; the running year also shows the next of each kind with what is left ("7,660 to go"; "In progress" for a month). Where the last row would hold one cell alone, a row holds one fewer. Text, not links.
- **States**: signed out: Home's ledger band, "Replay needs Apple Music" with Sign in. Error: the block with Try again inside the page. Offline with no copy: says so. A copy Apple couldn't renew says how old it is. A period with a note: the dashed block "No Replay for November 2025" with Apple's sentence; an account with no Replay yet says so in one sentence, with no invented percentage.
- Every Apple name is shown as Apple sends it. Nothing animates or lays out while the page is at rest.

### Highlight Reel

A year told back to the listener as a short story over the whole window: one bold statement a page and one playful beat, no confetti (no stat strips, collage wallpaper, slogans, emoji or invented superlatives). Every clause is a fact Apple gave or plain arithmetic on one, in the second person. Code: `internal/ui/features/replay/reel*.go` (`reel_copy*.go` sentences, `reel_layers.go` transitions, `reel_wash.go` backgrounds); data from `ReplayService.Reel` and the year's `Summary`. Each page plays a song it is about, from its chorus, or nothing; the item's play disc remains the only thing that plays in the user's player.

- **Opening**: the Replay route with `reel=1` (no period → newest year), from the ghost "Highlight reel" beside Shuffle on a year, the palette's "Play Highlight Reel", or Apple links with `highlights=true`. It opens in place without a history entry; closing removes `reel`, so Back never reopens it. A year with no reel (months and All Time have none) doesn't open: a toast says "No highlight reel for 2025".
- **The stage** is the whole window (the module's `Layer`), dark in a light theme too (`theme.Scope` over dark tokens and scrim), one typeface. The page starts at 8% of the width, words ≤ 70% wide, a large picture at the end of the line (46% of the height, ≤ 32% of the width; round for an artist). Type scales with the smaller of height/1080 and width/1920 (at 1920×1080: welcome title 104, base lead 56, notes 41, small lines 22; never under 40, 24, 17, 13). Pages lay out in a box of the window's width and ≤ 16:9 height, centred between bars and strip; a taller window letterboxes the page and the wash fills the window.
- **Backgrounds**: each page stands on its cover's backdrop under the dark scrim with a treatment of the listener's own covers and artist pictures (`reel_wash.go` over `kit.Plates`): a collage, a wall of album covers, a vast portrait, columns of colour, a contact sheet.
  - Pictures stand only past the end of the page's words and dissolve to nothing at the words' edge, so words, accent figures and strip sit on the wash alone. Where words span the width only colours stand behind them under the 86% scrim: no cover is more than 14% of the colour behind a word, so `--ink-muted` keeps 5.5:1 even over white.
  - Pictures at 30 to 42%; whole pictures drift up 4% of the stage's height and back over 40 s each way (`drift`), painted from the clock. No tint that isn't the artwork's, no glass, no glow.
  - A background fades in over 300 ms after its transition settles. Covers are decoded once at shown size via the art loader, a page ahead (`washPrefetch`); ≤ 20 a page. Reduced motion: still pictures; Reduce effects, loading or failed: plain ground. Decoration only: no input, hidden from assistive technology.
- **Type**: a page is a lead, one short sentence and ≤ 2–3 notes. The lead steps down in size as it lengthens (1.6, 1.3, 1, 0.85 × the base lead; a page with a list or cards starts a step lower); notes are muted ink with names and figures in ink 600. A page about one artist, song or album takes that cover's accent for its figure (`palette.AccentOf`, fitted to 4.5:1 on the dark ground; never amber). Names may carry an inline picture and figures one Sona icon (≤ one a sentence). Each lead and note is shaped once at its width (`ui.ShapeRichTextWith`).
- **Progress row**: thin bars across the top (4 DIPs at 1080), one per page (not the welcome), clear of the window's buttons; passed full, the current filling from the clock, the rest `--ink` at 24%. Read as "Page 3 of 8".
- **The pages**, in order. A page whose facts Apple didn't give is left out, and a sentence whose fact is missing is a variant without that clause (each a whole message, `site/src/content/docs/contributing/translations.md`). The song each plays (`assignSongs`) is about the page: the top artist's page their top song, the song and album pages their top song, every other page an artist not yet heard, else the highest unplayed song, else silence; the guess is silent and no earlier page plays the top song or one of its choices.

  | Page | Shows |
  | --- | --- |
  | Welcome | "Your Replay 2025" and **Get started**; the year's top covers in depth layers. The deck waits here until started, every time |
  | The year | "You listened to 52,340 minutes of music in 2025." (the figure counts up once) and ≤ 3 notes (change on last year, the days, top genres, Apple's mood words, who led, the playlist) |
  | Top artist | The portrait (motion artwork where there is some), the lead against last year's number one, ≤ 2 notes |
  | Month by month | The lead alone ("… led 8 of your 12 months."), then the months in calendar order across the width (six a row where names fit, else four): round picture, short month, artist, arriving one by one. Names wrap to two lines then ellipsise, never mid-word; the whole name is tooltip and accessible name. Under three months with a number one the page is left out |
  | The guess | "Which of these did you play most in 2025?" over the top three songs in a non-rank order, each a button (cover, title, artist, keycap 1, 2 or 3). A pick opens the song page; Next or Space moves on; a running deck moves on after 10 s of stillness, a reduced-motion one waits |
  | Top song | Answers the guess ("You guessed right: …", "It was …, not …"), ≤ 2 notes |
  | Top album | The cover large (motion artwork where Apple has it and motion is allowed, `kit.MotionCover`), "You spent the most time with … by …." (a compilation is by no one), ≤ 2 notes |
  | Milestones | "You passed 7 milestones this year.", the longest run of days as its note, then each kind as a ladder: the highest figure at lead size, its kind under it, lower reached figures stepping down muted. Nothing is cut |
  | The year in three | The lead alone ("All three lead back to …"), the top artist's, album's and song's pictures across the width, then **Play Replay 2025** (ink), **See the charts** (outline; closes onto the page), **Watch again** (ghost). The deck stops; it does not loop |
- **Transitions** (1.4 s): the page's material (top covers, next artists, months' artists, milestone figures…) passes in two or three depth layers and settles on the picture the page opens with. Words and lists stay hidden meanwhile and enter after (rise 12 DIPs and fade in over 520 ms, 90 ms apart); months arrive 70 ms apart; minutes count up once (~1 s). Whole images only translate and fade (`kit.Artwork` decoded a page ahead, `AnimatePose`; never per-frame layout). ← / → during one jumps at once. With reduced motion or Reduce effects pages cut, nothing enters or counts, and **the deck does not move on by itself**.
- **The clock**: each page stands nine seconds, its transition included (`pageFor`). The deck pauses while paused by the visitor, the window is unfocused or hidden, or the item menu is open; the screen is kept on while it runs (`Env.Window.KeepScreenOn`).
- **Controls** (shortcuts in the `replay-reel` context, listed and rebindable; they take precedence over the window's, so Space pauses the deck not the music): Enter, Space or → start from the welcome; ← / → (and a click on the left or right third) change page, never back to the welcome; Space pauses and resumes; Home restarts; M mutes the reel's songs; Escape leaves; 1, 2, 3 or ↑/↓ and Enter answer the guess.
- **The strip** (Full-Screen Lyrics' foot): hidden as the deck runs, brought by pointer or any key, gone after 3 s (stays while paused, focused, on the welcome, loading or failed). A 1px `--line` rule, then: the page's item (amber play disc where it plays, its name which opens its page and leaves the reel, its menu); Previous, **Pause**/**Resume** (an outline button with its word, never mistaken for the item's disc), Next and `3 of 8`; the reel's mute (ghost toggle, `volume-2` "Mute" / `volume-x` "Unmute", no active fill) and Close.
- **Sound**: each page plays its song on the reel's own player (`ReelSoundService`; `docs/architecture.md`, "The Replay reel's sound"), from a second before its chorus (the section Apple's lyrics mark), fading in and out with the page, so the page hears the song's hook rather than its intro. Opening the reel pauses the user's music once and closing never resumes it; music the user starts meanwhile wins. A song Apple won't play or a failure leaves the page silent with no toast. The mute is saved as `replay.reelMuted`; with no playback host there is none.
- **States**: the reel waits for the year's summary and goes on without it if it fails (no guess, next artists or collage). A failed load is the error block with Try again; Escape still leaves.
- **Assistive technology**: one region "Highlight Reel" whose description names the keys; each page's sentences are announced in order (`Context.Announce`); inline pictures and glyphs are silent; months and milestones are lists; the guess's songs are buttons named by title.

## Video view

A music video has a page (`/music-video/{id}`, `internal/ui/features/video/page.go`) and a full-window view (`view.go`).

### The page

Set like a screening.

- **The stage** spans the content column at every width. The 16:9 picture fills it while no taller than 60% of the window's visible height (clamped 360 to 640); past that the stage keeps full width at that height with the whole picture centred on `surface` like a cinema screen (never cropped). The picture is requested at its whole-DIP box. No wash behind it.
- **The caption row** directly under the stage: at the left the title 32/36 with artist links, the catalogue line (`Music video · 2019 · 3:35 · Pop`) and the Explicit, 4K and HDR tags on one line; at the right Play (amber disc), Watch in Apple Music, Play the song and the item menu (stacking under the title block when the column is under 720 wide).
- **Below**: the note on standard definition and the song line in secondary type, Notes, then "More by {artist}" and "More like this" as rows of 16:9 tiles from 296 wide (two or three across; "See all" only with an artist page), and the release date.

### The full-window view

A music video takes the whole window, like full-screen lyrics. It opens when a video starts, and from the bar's cover or "Show video", Now Playing's "Show video" or V. Closing leaves the video playing in the bar.

- **Strips**: a 48px top strip holds Full screen and Close at the right (keeps the window's buttons clear, drags the window). The foot is the seek bar across the full width (elapsed left, time left right), then one row: the caption at the left on the stage's ground (video name at heading size as a link with the SD badge, artist under it in `--ink-muted` as a link, a status line "Loading the video…" / "Buffering…"), Previous, the 44px amber Play/Pause disc and Next in the exact middle, the bar's volume at the right. Tab order: top strip, seek bar, title and artist, transport, volume.
- **The volume** scrolls like the bar's (wheel or swipe; see the player bar), and the wheel brings faded controls back.
- **The picture** keeps its own shape in the stage (black behind the picture only; the stage is the theme's `--ground`). Before the first picture the video's artwork stands in at 16:9.
- **Fading**: while a picture plays, the strips fade after 3 s without pointer or key (the pointer hides); movement or a key brings them back. They stay while paused, loading, failed, or while a control has keyboard focus. Reduced motion makes it instant.
- **SD badge**: the house `Tag` "SD", its title explaining that Apple allows HD only on players with hardware protection. Shown while the video plays, hidden in an error state.
- **Error states** replace the picture with the dashed error block: what failed ("Couldn't play this video", or "Music videos don't play here" where Sona can't), the reason in Sona's words, "Watch in Apple Music", and "Try again" unless it can't help (Apple offers the video only in HD, or refused the licence). The bar and the mini player say "Couldn't play this video." with the reason on hover.
- **Keys**: Space or K play and pause, ←/→ seek 5 s, F toggles the window's full screen, M mutes, Escape leaves full screen then closes, V closes.

## Settings

A document with marginalia: the left column says what each section is set to before you open it, and the section is a ledger of rows on the plain board whose group headings hang in a left margin beside their rows.

- **The index** (240px) stays in view while a section scrolls, where the window is ≥ 700px tall: the h1, Find a setting, then the sections, each a 16px Lucide icon and name at 14/500 over its state at 12 muted (`High quality · Crossfade 6 s`, `Nothing connected`, `2 changed`; ≤ 2 lines, cheap data only). The current section is `--active`. Below 960px the h1 and field share a row, sections wrap under them as icon and name alone, and the h2 is visually hidden.

  | Section | Icon (Lucide) |
  | --- | --- |
  | General | `SlidersVertical` |
  | Playback | `Play` |
  | Appearance | `Moon` |
  | Connections | `Link2` |
  | Add-ons | `SquareTerminal` |
  | Shortcuts | `Keyboard` |
  | Storage | `FolderClosed` |
  | Diagnostics | `BadgeCheck` |

- **Find a setting** searches every row's title, group, section and a few other words (`dark` finds Theme) and every shortcut. With a query the section list gives way to results (title 14 ink, `Section · Group` meta); choosing one opens the section and focuses the row's control, washing the row `--hover` for two seconds. ↓ goes into the results, ↑/↓ and Home/End move, Enter in the field takes the first, Escape clears; the count is announced.
- **The ledger**: the section's h2 at 24/650 over one 1px `--ink` rule, then groups 32px apart. Wider than 960px each group's h3 (16/600) and one 13 muted line sit in a 176px left margin level with the first row's title, rows in the column 32px to its right (a block with no heading keeps the same column); at 960px and below the h3 stacks above. Every row sits under one 1px `--line`: title 14/500, description 13 muted (60ch), control at the right 40px clear; a state needing attention keeps its own line. Column ≤ 960px.
- **New releases** (General) holds two switches under their own group heading: *Track new releases from favourite artists* and *Also show releases as desktop notifications*. Releases are in the notification centre either way; the second adds desktop notifications, with or without the tracker, and keeps its place with the reason where the platform has no notifications.
- **What the platform can't do** keeps its row: the title in `--ink-muted` and, where the control would be described, a `CircleSlash` and why ("Not available on macOS yet.", or the specific reason). Nothing disappears quietly. Without any playback, Playback is that one row and the lyrics.
- **Theme** is three segments (System, Light, Dark) in one 32px outlined control, radio buttons underneath (←/→ move).
- **Add-ons** (after Connections) is a roster, not a document: one ledger row per add-on in two groups.
  - **Sona's Own** (Last.fm, ListenBrainz, Discord) first, status only: no switch, a muted *Connections ›* link at the right (their accounts and switches are there). **Installed** follows by name, its margin line saying an add-on runs in a sandbox with only what you approve; its last row is *Add-ons folder* with *Open add-ons folder* and *Look again*. With none installed, the group holds the dashed empty block.
  - **A row** is a disclosure: chevron (turns down while open), name 14/500; under it a 7 DIP state dot and the state in words at 13 muted plus how it runs ("Running · Sandboxed", "Off · WebAssembly", "Needs your approval · Sandboxed · Internet", "Running · Not isolated"), and a reason when the words don't say what to do. The dot is `--positive` while running or waiting, `--danger` when it needs you (can't run, keeps stopping, switched off, awaiting approval), `--ink-faint` when off; the word is always there. The switch (or Sona's own link) sits at the right. A refused add-on with nothing to show is plain text. State changes are announced politely.
  - **Open, one at a time**: row and details form one block on `--raised` at radius 8, 12 DIP wider than the text column each side; opening scrolls it into view. Parts named at 13/600 in a 104 DIP column, separated by space alone: Isolation, About (version, description), Permissions (each name 14/500 over what it allows, then *Not approved* or a ghost *Revoke*; Sona's own have none), Settings (the add-on's own rows), Log (selectable text in a scrolling `--raised` box).
  - **Turning one on never saves by itself**: the switch opens a panel under the row on `--raised` with a 1px `--control-line` border: each permission, the warning, *Turn on* (the one filled button) and *Cancel*; announced as a group; Escape cancels.
  - A secret field is a password field showing *Saved* as placeholder, never the value. A refused add-on has no switch: *Won't run* and the reason. Every text an add-on supplies is plain, cut, never emphasised; its name is the row's title, never a badge or picture.
  - The index line counts installed add-ons and how many need you ("3 installed · 1 needs you"), or how many are on.
- **Storage** opens with *On this computer*, one row of three 24/650 tabular figures: the artwork cache against its limit with a 4px `--ink-muted` meter, the catalogue cache, the database. *Limit and cleanup* keeps only what each does and its action, so no figure repeats.
- **Shortcuts** set groups in two columns where the section is ≥ 46rem wide, each group whole in one column; rows are the ledger's at 44px; the columns use the full width so h3s stay above their rows.
- **Diagnostics** leads with its verdict at 16/600 beside its icon ("Everything Sona needs is working", or the count of problems), warnings counted under it as the first margin note; its three actions are the first row beside it. The checks follow as groups in the margin frame: ledger rows of a 200px name column and the value; variable names break after an underscore. The last group, Developer Tools, holds the **Developer tools** switch (off by default; adds Inspect to every item's menu) and Open the inspector.
- No amber anywhere on the page.

## Item inspector

An Operate surface (Settings → Diagnostics → Developer tools, then Inspect in an item's menu): dense, precise, no amber. A bare 960-wide dialog on the ground: a header (56 artwork, name 18/600, "Kind · subtitle", IDs as 24px bordered chips), a line-variant tab strip, one fixed-height body and a foot, each divided by a 1px `--line`.

- **No monospace**: numbers use tabular figures; structure is shown by indentation guides (1px `--line` columns, 16 DIPs a level) and arrows.
- **JSON colours** reuse text tokens and add none: key `--ink-muted`, string `--ink`, number `--positive`, boolean `--danger`, null `--ink-faint` (plain hues, not statuses; quotes and the word "null" carry the type as well). Colours here are token-only (`internal/ui/features/inspect/panel.go`).
- The ledger is label (13, `--ink-muted`, 200px) and value (`--ink`, selectable) rows; a group change is a wider gap, not a rule or card.
- A tab with no data is dimmed with a tooltip saying why. Loading is flat `--hover` bars; an error sits in the tab with Retry.

## Command palette and shortcut sheet

Launcher surfaces: raised panels over the scrim, one field at the top, one list, a foot naming the keys. No amber.

- **The palette follows the rule: choosing opens, Play plays.** A library song opens its page and Shift+Enter plays it; an upload plays. The active row ends in the glyph that says which (chevron opens, play triangle plays; a command shows its keys); the foot names Shift+Enter only while the active entry is a song with a page.
- **Rows** are ≥ 36px with a 32px tile at the left (the command's 16px icon in `--ink-muted` on `--surface`, radius 6, the width of a library item's cover); label 14/400 ink; keycaps end the row. A ranked command carries its group ("Playback") as a 13 muted second line. With nothing typed, Pages come first, then Playback, View, Navigation, General, so Enter on opening goes somewhere rather than pausing the music.
- **The sheet** is 820px wide, 10% from the top: the title at 16/600 and a 268px filter field in the head; a hairline; the groups in two columns. A group is its title 14/600 over a 1px `--line`, then 32px rows: label in ink and at the right keycaps (or "Not set" 12 `--ink-faint`) in a column as wide as the group's widest chord so caps start on one edge. The foot (another hairline): "Change any of them in Settings." at the left, ↓ Browse and Esc Close at the right, 12 `--ink-faint`.
- **Filtering** narrows by words in the label, keywords, group or keys; empty groups leave with their rows; nothing left says "No shortcuts match" with one line of advice. The panel keeps its place and a minimum height while the list shortens.
