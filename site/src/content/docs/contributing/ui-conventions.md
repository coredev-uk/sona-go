---
title: UI Conventions
description: The UI's modules, kit, design tokens, performance rules and accessibility checks.
---

Sona's interface is Go all the way down: no web view and no IPC. A view calls a typed service and reads the result. Full references: [docs/ui-architecture.md](https://github.com/coredev-uk/sona-go/blob/main/docs/ui-architecture.md), [docs/design.md](https://github.com/coredev-uk/sona-go/blob/main/docs/design.md) and [Accessibility Rules](/contributing/accessibility/).

## Modules

| Package | Holds |
| --- | --- |
| `internal/ui/app` | The windows, sidebar, router and shortcut dispatcher. `modules.go` lists the features. |
| `internal/ui/module` | The contract between the shell and a feature. Types only. |
| `internal/ui/features/<name>` | One package per feature. Features never import each other. |
| `internal/ui/store` | The event bus, cached queries and the playback mirror. |
| `internal/ui/theme` | Design tokens, icons, fonts. |
| `internal/ui/kit` | Shared components. |
| `internal/ui/i18n` | `T`, `TC` and the locale. |

A feature reaches another's state only through `store` or a hook on `module.Env`. To add one, see [Add a Feature](/contributing/add-a-feature/).

- A view is a `func()` on the feature's state struct and runs once. What changes is a signal, memo or followed store read bound in it; an element needed later is kept with `.Ref`. `go tool mygo vet internal/ui` (part of `check`) finds the mistakes this model allows, such as a read that is never followed.
- Service calls, decoding and file I/O run off the main thread. Results come back through `store` or the Poster.
- Logs never carry tokens or personal data.

## Kit

Components are functions that run once and make elements: `kit.Button(label, kit.ButtonOpts{...}).OnClick(fn)`. A parameter that can change while the component lives takes a plain value, a function, a signal or a memo. Give repeated elements a key with `.Key(id)` or their `ui.For`'s key. Reuse a kit component before building a new one. Browse them all in the [gallery](/contributing/build-and-run/#browse-the-component-gallery), and add a gallery section with any new kit component.

| Need | Use |
| --- | --- |
| A button, icon button, toggle | `Button`, `IconButton`, `PlayButton`, `CopyButton` |
| A form field | `Input`, `SearchField`, `TextArea`, `Combobox`, `Select`, `Switch`, `Slider`, `Segmented`, `Tabs` |
| A tooltip, badge, avatar | `Tooltip`, `Badge`, `Avatar`, `PersonAvatar` |
| A page that scrolls | `PageFrame` and its `Scroll` |
| A list that scrolls inside a panel, menu or pane, with rows to its end edge | `BarRoom(base, pos)` on the scroll container (`TrackScroll(pos)`): the rows leave the scroll bar's 12 DIP when the desktop keeps scroll bars shown and the list overflows (`BarRoomWidth` inside a `Dynamic`) |
| An empty, loading or failed state | `EmptyState`, `Skeleton`, `ErrorBlock`, `QueryError` |
| A page header | `PageHeader`, `CollectionHeader` |
| Cover art, with motion | `Artwork`, `FluidArtwork`, `MotionCover`, `TileMotion` |
| Covers in a grid, row or shelf | `CoverGrid`, `CoverRow`, `CoverShelf` |
| A track table | `TrackList` (sort, selection, drag and a row menu included) |
| A dialog, confirm, menu, popover | `Dialog`, `Confirm`, `Menu`, `Popover` |
| An item's "more" menu | `ActionMenus.Trigger`, which also wires right-click and Shift+F10 |
| A toast | `ShowToast`, `ToastSuccessf`, `ToastErrorf` |
| Markdown from outside | `NewMarkdown` (only `http`, `https` and `mailto` links open) |
| Delaying typed input or a loading state | `Debounce`, `SlowLoad` |

Slow, ambient motion (a spinner, a level meter) paints from the clock in a `Draw` and asks for its paints with `kit.AmbientFrames`; only what follows the eye or the pointer uses the display's rate.

## Strings

Every string a person reads goes through `internal/ui/i18n`:

```go
i18n.T("Add music by {name} to collect it here.", "name", artist)
i18n.TC("verb", "Play")                                      // with a context
i18n.T("{0, plural, one {# album} other {# albums}}", 0, n)  // ICU MessageFormat
```

- The message and the context must be string literals; the English text is the message ID. `go run ./cmd/i18ntool extract` writes `en.po`, and `extract -check` (part of `check`) fails when it is stale.
- Format dates, numbers, durations and relative times with the `i18n.Format…` and `RelativeTime` helpers, never your own.
- Go sends error codes, not text. Word one with `i18n.ErrorText`.
- Details: [Translations](/contributing/translations/).

## Tokens

`internal/ui/theme/tokens.json` is the one source of colours, type, radii, space and motion, light and dark. Read them by name and never hard-code a colour or a size:

```go
theme.C("ink")
theme.Current().Radius["md"]
```

Colours, type and radii are plain values read when an element is made: the shell makes the window's content again when the theme, accent, mode or language changes, so keep state in signals and stores, not in what a view makes. A development build reloads the tokens file without a rebuild. Themes users write are described in [Theme File Format](/reference/theme-format/).

## Design rules

- Fast before pretty: nothing visual may cost first paint or scroll smoothness.
- The cover is the colour. Chrome stays neutral so artwork reads true.
- The spot colour (amber in Sona's own theme) means "playing" and nothing else.
- Light and dark follow the system. Everything works from the keyboard.
- State plainly what is missing: signed out, syncing, offline, no CDM.
- Design every page fresh. Apple's apps are a functional reference, never a layout to copy.

## Performance rules

- Do no layout, text shaping or image work per frame. Bind what changes to signals; keep `ui.Dynamic` small.
- Use `ui.List` or `Scroll` (or your own virtualisation) for long lists.
- Decode artwork at the size it is shown, off the main thread, and cache it.
- Pre-blur backdrops in Go. Never blur live.
- Respect Reduce effects and reduced motion (`theme.ReduceEffects()`, `theme.ReducedMotion()`).

To measure a change, see [Performance](/contributing/performance/).

## Accessibility

Sona targets WCAG 2.2 AA in both themes. Every control needs a role and a name, and a control is never nested inside a button or link, because assistive technology reads those as one piece. Text tokens keep at least 4.5:1 contrast.

The checks run in `tests` and `e2e`:

- `uitest/access` reads a `ui.Tester` window's accessibility tree and walks Tab round it. It fails a nested control or a keyboard trap.
- Per-feature `a11y_test.go` files check each page's tree and focus order.
- `TestContrastFloors` checks the text tokens' contrast.
- `e2e` reads the real app's tree over AT-SPI.

A person with a screen reader still checks what these can't. The rules and the `orca-walk` script are in [Accessibility Rules](/contributing/accessibility/).
