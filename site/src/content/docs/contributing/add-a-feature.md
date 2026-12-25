---
title: Add a Feature
description: Add a page or feature as a Go service plus a UI package.
---

A feature is a Go service and a UI package, each self-contained. Features never call each other's services or import each other's packages.

## Add the service

1. Create `internal/services/<feature>.go`. The UI calls its exported methods.
2. Create `internal/services/<feature>_dto.go` for its DTOs and events. DTOs are UI-shaped: durations in milliseconds, artwork as `/art/...` cache paths.
3. Add one line to `internal/services/registry.go`.

The full contract is in `internal/services/doc.go`.

## Add the UI package

1. Create `internal/ui/features/<name>`. Its factory takes a `*module.Env` and returns a `module.Module`: its routes, sidebar entries, shortcuts and event handlers. Keep state in one struct, signals in it for what a handler changes, and make views methods on it. A view is a `func()` that runs once ([How a view is written](#how-a-view-is-written)).
2. Add one line to `internal/ui/app/modules.go`. Its order decides the order of routes, handlers, shortcuts and slots.

```go
func New(env *module.Env) module.Module {
    l := &library{env: env}
    return module.Module{
        ID:     "library",
        Routes: []module.Route{{Pattern: "/library/albums", Title: func(*ui.Route) string { return i18n.T("Albums") }, Build: l.albums}},
        Nav:    []module.NavItem{{Section: module.NavLibrary, Label: func() string { return i18n.T("Albums") }, Icon: "disc-3", To: "/library/albums", Order: 1}},
        Init:   l.init,
    }
}
```

## How a view is written

A view runs once: it makes elements and binds what changes to signals, memos and followed store reads. A value read in its body is read once.

- What changes is a function, signal or memo: `ui.Text(func() string { … })`, `.Disabled(func() bool { … })`. Kit options typed `any` take a value, a function, a signal or a memo.
- State a handler changes is a `ui.Signal`, made in the component or, to outlive a visit, in the feature's struct. Write it only in handlers, a `ui.Watch`'s apply and posted functions.
- Structure that changes is `ui.Show`, `ui.For` (keyed rows) or a small `ui.Dynamic`.
- Events are handlers (`OnClick`, `OnHover`, `OnChange`, `OnSubmit`); an element kept for later (an opener) is kept with `.Ref(&el)`.

The full model is in [docs/ui-architecture.md](https://github.com/coredev-uk/sona-go/blob/main/docs/ui-architecture.md), "The UI model".

## What a module declares

`module.Module` has these fields. A route or nav item exists only when its module is registered, so nothing links to a page that is missing (`env.HasRoute(path)` says whether a path is routed).

| Field | What it is |
| --- | --- |
| `ID` | Unique. A duplicate panics at start-up |
| `Routes` | `Pattern` (MyGo router: `/album/{id}`, `/settings/{section...}`), `Title`, `Build`. The shell owns route memory, titles and the back and forward buttons |
| `Nav` | Sidebar entries: `Section` (`NavPrimary`, `NavLibrary`, `NavFooter`), `Label`, `Icon`, `To` (one of your patterns), `Order`, `Exact`, `Keys`. Each gets a go-to shortcut. An entry is always shown |
| `Shortcuts` | `ID` (`<module>.<action>`), `Label`, `Group`, `Keys`, `Scope`, `When`, `Unavailable`, `NoPalette`, `Run`. The shell's one dispatcher runs the first match |
| `Actions` | `[]kit.ActionDef`: item actions (one kind, or `Target: kit.KindSelection` for bulk). Menus, shortcuts and the palette share them by ID. A duplicate ID panics |
| `Slots` | Places in the shell (below) |
| `Init` | Runs once after the shell connects, on the main thread: subscribe to events and take first snapshots |

Shortcut IDs are stored in users' settings, so never rename one. `Keys` use the dispatcher's spelling: `Space`, `Ctrl+K`, `Shift+ArrowRight`.

## Slots

Each slot func is a component, made once where the shell places it; it makes nothing when it has nothing to show.

| Slot | Where it builds |
| --- | --- |
| `Aside` | Right of the page |
| `Overlay` | Over the page column. `Close` runs when the page changes while it is open |
| `Bottom` | The player bar |
| `Layer`, `LayerOpen` | Over the whole window. While `LayerOpen` is true it is modal: the window behind takes no input |
| `SidebarSection` | The sidebar's scrolling middle |
| `TopBarSearch`, `TopBarAccount` | The top bar's search field and trailing end (the first module's wins) |
| `TopBarNotices`, `Activity` | The notification centre's bell, and the module's live rows in it |
| `Mini` | The mini player window's content (the first module's wins) |

## What `module.Env` gives you

| Field | Use it for |
| --- | --- |
| `Core` | `services.Service[services.LibraryService](env.Core)`: a typed service |
| `Bus`, `Queries`, `Play` | Events, cached queries and the playback mirror (next section) |
| `Post` | Hand a goroutine's result to the view: runs on the main thread, where signals may be written |
| `Actions`, `Art`, `Players`, `ItemStates`, `Queue` | The shared item machinery. Play and queue through `Queue` and `Players`, and read item state through `ItemStates`; never keep your own |
| `Surfaces`, `Video` | Open the account dialog (`OpenAccount`) or the music video view (`Open`) |
| `Copy`, `OpenURL` | The clipboard and the system browser |

## Events and queries

All callbacks run on the main thread. A goroutine reaches the view only through `env.Post` or the store.

```go
// In Init: a typed subscription.
store.On(env.Bus, services.EventPlaybackState, func(s services.PlaybackState) { … })

// In the view, once: the query is held while the view lives.
lib := services.Service[services.LibraryService](l.env.Core)
q := store.Query(l.env.Queries, store.Key{"library", "albums"},
    func(ctx context.Context) (services.AlbumPage, error) { return lib.Albums(ctx, "dateAdded", false, "", 0, 1000) },
    store.Options{Stale: store.Forever})
// q.Get() is a store.Result: Data, Err, HasData, Loading, Fetching.
ui.Show(func() bool { return q.Get().HasData }, func() { l.grid(func() services.AlbumPage { return q.Get().Data }) })
```

- `store.Query` holds the query while the view lives and what reads `q.Get()` runs again when the result changes. For a key that follows a signal (a sort, a page) use `store.QueryFunc` with a function returning the key. A handler or a goroutine reads with `store.Peek`.
- A key is a path and holds every input of the fetch. `Invalidate(prefixes…)` marks everything below a prefix stale.
- Use the shared keys in `store` (`KeyLibrary…`, `CatalogAlbum`…) so prefix invalidation reaches your query.
- `store.Options`: `Stale` (`store.Forever` never goes stale), `Keep`, `NoRetry`.
- `Set` writes optimistic data. `env.Play.State()`, `Queue()` and `Position()` read playback.

The full contract, with every `Env` field and the rules behind each, is in [docs/ui-architecture.md](https://github.com/coredev-uk/sona-go/blob/main/docs/ui-architecture.md). See also [UI Conventions](/contributing/ui-conventions/).

## Add settings

Add one nested struct to `internal/config/settings.go` with its defaults and `normalized()`. Apply changes live through `Settings.OnChange`.

## Finish

1. Design the page fresh; Apple's apps are a functional reference, never a layout to copy.
2. Write strings with `i18n.T` (see [Translations](/contributing/translations/)).
3. Add tests with `ui.Tester` and run `check` and `tests` ([Test Your Change](/contributing/test/)).
4. Update the docs in the same pull request.
