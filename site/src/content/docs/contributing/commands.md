---
title: Developer Commands
description: Every developer command, what it runs and how to run it on each system.
---

Each command is a recipe in the `justfile`, its one definition. Run it in devenv with `devenv shell -- <command>` (or bare under direnv), or anywhere [just](https://just.systems) is installed with `just <command>`, PowerShell included.

- Arguments follow the name and reach the command as you typed them: `just tests -run '^TestName$'`, or `tests -run '^TestName$'` in devenv.
- Commands run at the root of the checkout wherever you start them. `just` alone lists them.
- Every recipe runs in a POSIX shell, so it reads the same on every system: `sh` on Linux and macOS, Git for Windows' `sh` on Windows.

## Commands

| Command | Does |
| --- | --- |
| `dev` | Builds and runs the app, and rebuilds it on every change. |
| `gallery` | The same loop on the component gallery. |
| `build` | Builds the production binary, `bin/sona`. |
| `docs` | Runs the documentation site with live reload (`cd site && npm ci && npm run dev`). Needs Node, which the dev shell has for this command only. |
| `gen` | `sqlc generate`. Commit the result. |
| `fmt` | gofumpt on every tracked Go file except `internal/db/dbq` (`build/gofumpt.sh -w`). |
| `check` | The static checks, gofumpt formatting included: what CI's "Lint" jobs run. |
| `tests` | `go test -race ./...` and the tests of dev-only code. |
| `release` | `build/linux/release/release.sh`: every Linux package, built and smoke-tested in a container (podman or docker). Linux only. |
| `play-spike` | `go run ./cmd/playspike`: the DRM path regression (needs `MUSIC_USER_TOKEN`). `play-spike -preview` needs none. |
| `auth-spike` | `go run ./cmd/authspike`: the Apple sign-in flow from the terminal. |
| `headless` | Runs a command in a private headless session. Linux only. |
| `e2e` | The end-to-end smoke and the accessibility check. Linux only. |
| `orca-walk` | Walks the app with a real Orca. Linux only. |
| `probe` | The Albums scroll probe in the app's own process. |

Where a command needs Linux, elsewhere it stops at once and says so. `package` is only in `Taskfile.yml`.

## dev and gallery

`dev` builds `cmd/devloop` into `bin/devloop` and runs it on `./cmd/sona` with your arguments after `--`. The loop:

1. Builds the app with `-tags dev,sqlite_fts5` into `bin/sona-dev` (`bin\sona-dev.exe` on Windows) and runs it.
2. Rebuilds and restarts it when a Go file of the app changes.
3. Keeps the old app running during the build. A failed build prints its errors and leaves the old app.
4. Restarts on the same screen, scroll and window.

- Keys: `r` rebuilds, `q` quits.
- `dev -background -- <app args>` starts the app without taking the focus (`MYGO_DEV_BACKGROUND=1`).
- Design tokens and `.po` files reload in the running app without a build.
- Outside devenv (no `DEVENV_ROOT`), devloop also does devenv's `.env` job: each time it starts the app, it reads `.env` from the checkout (in a worktree without one, from the main checkout) and passes each variable the environment doesn't already set. `go build` never gets them, so they can't be linked into a dev build. The loop logs the names, never a value.

`gallery` is the same loop on `./cmd/uigallery`: every kit component, light and dark, with knobs.

## build

```sh
go build -tags mygo_noinspector,mygo_nowebview,sqlite_fts5 -ldflags "$(bash build/ldflags.sh --no-credentials --goos "$(go env GOOS)")" -o bin/sona ./cmd/sona
```

- There is no inspector and no web view code in the binary (every Sona window is native UI), and MyGo runs in production mode.
- `build/ldflags.sh` is the one place the link flags are assembled: `-w -s`, the version (the `VERSION` file, injected with `-X main.version`), production mode and, per OS, the macOS deployment target or `-H windowsgui`.
- `--no-credentials` leaves the Last.fm and Discord values out, which only `-trimpath` builds may carry.
- After changing queries, run `gen` (`sqlc generate -f internal/db/sqlc.yaml`). Migrations are in `internal/db/migrations` (goose).

## check and tests

`check` is the static half of the [checks](/contributing/test/#run-the-checks). CI's "Lint" jobs run the same commands, so what fails `check` fails the pull request. A command added to `check` goes into `.github/workflows/ci.yml` too, and the other way round.

`tests` runs `go test -race ./...`, including the `ui.Tester` tests.

- On Linux it runs inside `dbus-run-session`, so no test reaches your session bus.
- Each package gets 30 minutes (`-timeout 30m`), because a UI package under load takes several times its idle run.
- It then runs the tests of dev-only code:

  ```sh
  go test -race -tags dev,sqlite_fts5 ./internal/devinstance ./internal/ui/devstate ./internal/ui/app ./internal/ui/features/song ./internal/ui/features/discover ./internal/app ./internal/mpris
  ```

The command is not named `test` because the shell's `test` builtin would shadow the devenv script.

## headless, e2e and orca-walk

`headless -- <cmd>` runs a command in a private headless session with:

- sway (headless backend, pixman);
- private XDG directories, which start empty: write the fixture library first with `headless -- sh -c 'go run ./e2e/profile && <cmd>'`;
- its own session bus, with the AT-SPI bus;
- the desktop portals stubbed, so there is no 12 s wait for a portal that never starts;
- a `wtype` keep-alive that gives the seat a keyboard.

`WAYLAND_DISPLAY` is set for the command, and the session and its files are removed afterwards.

`e2e` runs `headless -- go test -tags e2e -count=1 ./e2e/...` (see [UI tests and the end-to-end smoke](/contributing/test/#the-end-to-end-smoke)). `orca-walk` runs the Orca walk:

```sh
E2E_ORCA=1 E2E_ORCA_BIN=<orca> headless -- go test -tags e2e -count=1 -v -run '^TestOrca' ./e2e/
```

Orca is built from the pinned nixpkgs on first use; it is not in the dev shell. What it says is written to `bin/orca-out` (`E2E_OUT`). See [Listening with Orca](/contributing/accessibility/#listening-with-orca).

## probe

`probe` builds the probe build (`-tags probe,sqlite_fts5`) into `bin/sona-probe` and runs `sona -probe` with your arguments: the Albums scroll probe ([Performance](/contributing/performance/)). It needs a profile with albums whose covers are cached or reachable.

- The fixture library (`go run ./e2e/profile`) has covers only behind the e2e harness's local server, so outside the e2e tests the probe waits 60 s, prints "the covers were not all drawn", measures nothing and exits 1. On empty private directories it fails with "showed no tiles".
- Run it as `headless -- probe` on a profile you copied into the private directories, or on your desktop session's own (keep that run short).

## Packages

`package` is only Taskfile's (`task package`: .deb, .rpm and Arch with nfpm, and the AppImage). It packages a build of the machine it runs on. A package built on NixOS links `/nix/store`, so release packages come from `release`.

- The macOS and Windows release builds are `build/darwin/bundle.sh` and `build/windows/package.sh`, run by `release.yml`.
- The macOS `.dmg` is made by `build/darwin/dmg.sh` with a pinned `dmgbuild` (`build/darwin/install-dmgbuild.sh`), from the art in `build/darwin/dmg`. To change the art, edit `background.svg` and run `devenv shell -- build/darwin/dmg/render.sh`.
