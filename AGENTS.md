# Sona: agent instructions

Sona is a Go desktop Apple Music client with a native UI (MyGo). Go module `github.com/coredev-uk/sona-go`. These rules are for every agent and harness; they apply to people too.

## Workflow

The main checkout is read-only: it stays on `main` and you never edit, build or run in it. Every change gets its own worktree and branch. In order:

1. From the main checkout's root, create a worktree beside it: `git worktree add ../sona-go-<slug> -b <type>/<slug> origin/main` (`<type>` is the Conventional Commit type, e.g. `feat/queue-autoplay`).
2. `cd` into it, then run `pwd` and `git branch --show-current`: the path must be `…/sona-go-<slug>` and the branch must not be `main`.
3. Use absolute paths into the worktree for every file tool (read, edit, write). File tools resolve relative paths against the session's starting directory, which is often the main checkout.
4. Implement, with the docs and tests that describe the change in the same PR. A new worktree has no `.env`; symlink it from the main checkout only when a live token is needed (on Windows, `devloop` reads the main checkout's itself).
5. Run `devenv shell -- check` and `devenv shell -- tests`. After rebasing onto `main`, also run `gen` and `go run ./cmd/i18ntool extract`, and commit the results.
6. Push and open the PR with a Conventional Commit title and the template (`.github/pull_request_template.md`): What, Why, Evidence (commands with their output; light and dark screenshots for UI, no personal data, see Process), Tests, Docs, Left.
7. When CI is green and the work is done, comment `@bot-clarence merge`.
8. After the merge, remove the worktree: `git worktree remove ../sona-go-<slug>`.

## Boundaries

- Always: one change per branch and PR; run `check` and `tests` before a PR; update docs with the code; use `SONA_PRIVATE=1` for anything that plays music; read Clarence's card on your PR.
- Ask first: restarting WirePlumber, merging anything Clarence ruled `verdict/review`, `SONA_ALLOW_MAIN=1`, bumping a pinned dependency (MyGo, Go, nixpkgs), changing a DRM or security rule.
- Never: commit or push to `main` (`.githooks/` refuse both); merge with `gh pr merge` or the button; hand-edit generated files (`internal/db/dbq`, the English `.po` catalogues, `CHANGELOG.md`); print, log or commit `.env`, tokens or passwords; put anyone's personal data in what leaves the machine (Process); renumber or edit a released migration; bundle, patch or work around the CDM (Hard rules).

## Commands

Run everything as `devenv shell -- <cmd>` (devenv 2.4+; it sets `CGO_ENABLED`, `GOFLAGS=-tags=sqlite_fts5`, GStreamer paths, `.env`). Without it, `-tags` replaces `GOFLAGS`: name `sqlite_fts5` too. Each command is a recipe in the `justfile` (the devenv scripts run `just <cmd>`); on Windows, where Nix doesn't run, run `just <cmd>` with the cgo environment (`site/src/content/docs/contributing/setup.md`, "On Windows").

- `check`: golangci-lint (go vet's analyzers included) on the whole tree in six builds (host, `dev`, `probe`, `e2e`, Windows, macOS), the macOS type-check, `mygo vet internal/ui`, i18n extract check, path case. `tests`: `go test -race` in `dbus-run-session`, `ui.Tester` and golden images included.
- `fmt` (gofumpt), `gen` (sqlc into `internal/db/dbq`), `go run ./cmd/i18ntool extract` (English `.po` catalogues; a test fails when stale).
- One test: `devenv shell -- go test -race ./internal/<pkg> -run '^TestName$'`.
- The rest (`dev`, `build`, `headless`, `e2e`, `probe`, `release`, spikes): `site/src/content/docs/contributing/commands.md`. DRM regression after CDM, playback or Apple changes: `go run ./cmd/playspike -seek 90`.

## Repo map and where to look

- `cmd/sona` entry; `internal/services` Go services (contracts in `internal/services/doc.go`); `internal/ui` MyGo UI; `internal/db` SQLite, goose migrations (dense from `00001`, applied in order), sqlc. `VERSION` is the version source.
- `docs/` is for agents and maintainers: `architecture.md` (scope, process model, playback and DRM, layout, data, performance, platforms, testing: the why behind every rule here), `ui-architecture.md` UI modules, `design.md` visual direction, `auth.md` sign-in, `apple-music-reference.md` Apple endpoints (functionality only), `security-review.md` threat model, `maintainers/` the merge bot, releases, CI, repository and Flatpak.
- `site/src/content/docs/` is for users and contributors, and is the public site: `guide/` using Sona; `contributing/` setup, commands, tests, platforms, translations, performance, accessibility (keyboard and assistive-technology contracts), UI conventions, adding a feature and the PR flow; `reference/` the add-on protocol (`addons.md`), the `sona` CLI (`cli.md`) and theme files (`theme-format.md`). `CONTRIBUTING.md` is the entry point.
- A new page is a service (`internal/services/<feature>.go`, `<feature>_dto.go`, one `registry.go` line) plus a UI package (`internal/ui/features/<name>`, one `internal/ui/app/modules.go` line).
- Design every page fresh with `skill://impeccable` and `skill://design-taste-frontend`; never copy Apple's layouts.
- Work comes from the project board (<https://github.com/users/coredev-uk/projects/3>) and its issues. Milestones are releases (`0.7.0`, `0.8.0`): an issue or PR in one is wanted for that release, and the release PR waits until its milestone has nothing else open; no milestone is the backlog. Labels: `area/*` and `platform/*` say where; `decision` needs the maintainer's call, `needs-hardware` a real machine, `upstream` MyGo or Apple; `needs-triage` is a new report. `state/*`, `verdict/*`, `kind/*`, `type/*` and `clarence:*` are the bots'; leave them.
- Reference only: [vibez](https://github.com/simonepelosi/vibez) (MIT) hosts the CDM the same way; never copy it wholesale.

## Hard rules

Rationale: `docs/architecture.md`.

- Go owns all Apple HTTP traffic, tokens, sync, caching, MPRIS and artwork. The UI never holds tokens and never calls `*.apple.com`. Requests go through `applemusic.Client` with the web player developer token and `Origin: https://music.apple.com`.
- Sign-in: native in-app flow (`internal/auth/appleid`) first; loopback redirect (`internal/auth/mut`) and token paste as fallbacks. Never MusicKit popups or webview header rewriting; never store or log passwords or 2FA codes.
- DRM: protected playback runs only in the CDM host child (`internal/playback/cdmhost`). Decrypted audio never leaves it, never touches disk, never crosses the pipe; only CDM-decoded video pictures may leave, in memory, for display, and the band loudness the now-playing bars and the immersive washes follow (three bytes per 20 ms, `internal/playback/levels`), which is not audio. A clear host (no CDM loaded) may also send the Replay reel a preview's loudness contour (one number per 100 ms, `gst.Contour`), which is not audio either.
- The CDM host child makes no network requests. Never make Widevine work in the UI process.
- The CDM is never bundled, redistributed or patched; only Sona's own downloader installs it (Google's servers, Mozilla's pinned manifest, signatures verified). Never use browser, system or user-supplied copies, extracted keys or reimplemented CDMs (`openwv`).
- Secrets: never in database tables, logs or committed files; use the system keyring with the explicit 0600 file fallback.
- Go's MPRIS (`org.mpris.MediaPlayer2.sona`) is the only Sona player on D-Bus.
- Write a file Sona replaces in place with `fsutil.WriteFileAtomic`, never hand-rolled temp-and-rename.
- Performance: MyGo draws on the GPU, so no layout, text shaping or image work per frame; narrow invalidation; `Scroll` virtualises lists.
- Decode artwork at its shown size, off the main thread, cached. Pre-blur backdrops in Go, never live. Cold start reads SQLite only; network and playback host start after first paint.
- Platforms: OS-specific code goes behind the seams (`cmd/sona/platform_*.go`, `services.Platform`, `site/src/content/docs/contributing/platforms.md`). Where a platform lacks a feature, report it (`errors.ErrUnsupported`, `PlatformService.Capabilities`) and hide or explain the control; never a stub that pretends.

## Process

- Private mode: every test, smoke or live check that plays runs with `SONA_PRIVATE=1`; never play against Apple without it. `SONA_PREVIEW=1` or `playspike -preview` play 30-second previews with no account.
- Live audio goes to your own PipeWire null sink, never the default sink or source; destroy only nodes you created. Recipe: `site/src/content/docs/contributing/test.md`, "Check live playback".
- Only one Sona may own the real session bus. Everything else runs under `dbus-run-session` with private XDG dirs, never the real `~/.config/sona` or `~/.local/share/sona`. Concurrent dev builds also set `SONA_DEV_INSTANCE=<name>`.
- Personal data stays on the machine. Nothing that identifies or describes the maintainer or any user goes into commits, branches, PRs, issues, comments, docs, tests, fixtures, goldens or screenshots:
  - **identity:** names, Apple ID or email, handles, profile, account or storefront IDs, avatars, artwork or profile URLs;
  - **library and listening:** what is in a real library or playlist (artists, albums, songs, playlist names, counts), listening history, recommendations;
  - **machine:** log lines, diagnostics, database rows or file paths from a real account or a real home directory.

  Use made-up data instead ("Alex Morgan", the fixture library in `internal/ui/uitest/fixture`). Report what a real library or account showed as its shape and outcome ("a combined artist kept a credited album; the fix moves it"), not its values. GitHub keeps every edit, so check before posting; if something slips out, delete the issue or comment and post it again clean, since editing leaves the old text in the history.
- Commits and PR titles are Conventional Commits (`feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `ci`, `build`, `chore`, `revert`; scope optional); CI fails other PR titles and squash merges use the title.

## Docs

- Add a doc only where the next reader would otherwise guess wrong. Behaviour changes update their doc in the same PR; a doc made wrong by a change is fixed or deleted in that PR.
- Where: what users or contributors need goes in `site/src/content/docs/` (`guide/`, `contributing/`, `reference/`); it renders and the build checks its links. What only agents or maintainers need goes in `docs/`.
- Short sections, lists and tables; a code block over a paragraph; each page opens with one sentence on what it is for. Aim for at most 300 lines in `docs/`, 150 on the site.
- No history: no "we tried X", dated captures, run logs or issue-number narratives. A decision that still binds is a rule; its reason lives in the PR.
- Evidence (screenshots, measurements, run output) goes in the PR, never in the repo outside `testdata/` goldens.
- Cite a doc from code as `docs/<file>.md, "Heading"`, by heading, not section number. Renaming a cited heading means fixing every cite (`rg 'docs/<file>.md'`).
- Check site changes with `cd site && npm run lint && npm run build` (`devenv shell -- docs` previews); `contributing/documentation.md` has the writing rules.

## Clarence (merge bot)

- Clarence (`bot-clarence`) merges PRs. It posts one card (verdict, checks, timeline); read it before asking anyone to look.
- Merge by commenting `@bot-clarence merge`; never `gh pr merge`.
- `verdict/review` needs the maintainer (@coredev-uk); don't approve or merge on his behalf.
- Never remove `state/unhealthy` (it halts merging) or push to Renovate's (`bot-cecil`) branches.
- Commands, labels and reactions: `docs/maintainers/clarence.md`.
