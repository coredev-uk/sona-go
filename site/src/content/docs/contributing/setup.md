---
title: Set Up Your Environment
description: Install devenv, create a worktree and run commands in the project's toolchain.
---

On Linux and macOS everything runs through [devenv](https://devenv.sh) 2.4 or newer, which pins Go, GStreamer and the system libraries Sona links. You need [Nix](https://nixos.org/download) on Linux, or on a Mac with Apple silicon. Nix doesn't run on Windows; there you run the same commands with [just](https://just.systems) (see [On Windows](#on-windows)).

## Get the code

1. Fork [coredev-uk/sona-go](https://github.com/coredev-uk/sona-go) and clone your fork, or clone it directly if you can push branches.
2. Keep that checkout on `main`. Give every change its own worktree and branch, named `<type>/<slug>` after its [Conventional Commit](/contributing/pull-requests/) type:

   ```sh
   git worktree add ../sona-go-queue-autoplay -b feat/queue-autoplay origin/main
   cd ../sona-go-queue-autoplay
   ```

Git hooks refuse commits and pushes on `main`. Worktrees keep parallel changes apart, and each one needs its own private runtime state (see [Build and Run](/contributing/build-and-run/#keep-your-session-and-library-safe)).

## Enter the environment

Run one command in the toolchain:

```sh
devenv shell -- <command>
```

Or open an interactive shell with `devenv shell`. The first run downloads the toolchain.

Without devenv installed, run it through Nix:

```sh
nix run github:NixOS/nixpkgs/nixpkgs-unstable#devenv -- shell
```

### What the shell sets

- `CGO_ENABLED=1` and `GOFLAGS=-tags=sqlite_fts5`. A build with its own `-tags` replaces `GOFLAGS`, so it must name `sqlite_fts5` too.
- The GStreamer plugin path (core, base, good, bad, libav and, on Linux, PipeWire), never the host's plugins.
- On Linux, `LD_LIBRARY_PATH` for GTK 4, the Vulkan loader and friends. MyGo loads them by soname, so they must come from the same nixpkgs pin as GStreamer: one GLib per process.
- The variables in `.env`.

### Load it automatically with direnv

With [direnv](https://direnv.net), the checked-in `.envrc` loads the same environment when you `cd` into a checkout or worktree. Run `direnv allow` once in each. After that `go`, `dev`, `check` and the other commands work without the `devenv shell --` prefix.

### On Windows

Install [just](https://just.systems) and the tools devenv would otherwise provide, then run each command as `just <command>` in PowerShell.

| Tool | Install |
| --- | --- |
| just | `winget install Casey.Just` |
| Git for Windows | `winget install Git.Git`. The recipes run in its `sh` (`C:\Program Files\Git\bin\sh.exe`), which also brings the `bash`, `grep` and `xargs` they use. Git installed elsewhere: `just --shell <path to sh.exe> --shell-arg -cu <recipe>`. |
| golangci-lint | `winget install GolangCI.golangci-lint` |
| sqlc, only for `gen` | No winget package: put `sqlc.exe` from the Windows zip of [sqlc's release](https://github.com/sqlc-dev/sqlc/releases) on `PATH` (the version in `internal/db/dbq`'s headers). |
| cgo environment | MinGW, GStreamer and the CDM shim, with `CGO_ENABLED=1` and `GOFLAGS=-tags=sqlite_fts5` in your user environment: [Platforms](/contributing/platforms/#platform-support). |

```powershell
just dev        # build and run Sona, rebuilding on every change (r rebuilds, q quits)
just check
just tests
just build      # bin\sona.exe
```

What differs from Linux:

- `dev` and `gallery` build `bin\devloop.exe`, and devloop builds `bin\sona-dev.exe`.
- `build` writes `bin\sona.exe`, a GUI executable (`-H windowsgui`).
- `tests` runs without `dbus-run-session`: there is no D-Bus.
- `check` lints the Windows build with cgo, plus the cgo-off Windows and macOS lint and the macOS type-check. The Linux-only files are checked by `check` on Linux and by CI.
- just doesn't load `.env`. `dev` and `gallery` still get it, from devloop.

Every command has one definition, in the `justfile`; devenv's scripts run the same recipes. See [Commands](/contributing/commands/).

## Add your token and keys

Most work needs no account. For live checks (`playspike`, the live tests), put your Music User Token in `.env`, which git ignores:

```sh
MUSIC_USER_TOKEN=...
```

`.env` may also hold `SONA_LASTFM_KEY`, `SONA_LASTFM_SECRET` and `SONA_DISCORD_CLIENT_ID`:

- Production builds compile them in (`-X`, with `-trimpath` so the flags stay out of the binary's build info).
- Development builds read them from the environment at run time. devenv puts them there on Linux and macOS; on Windows, `devloop` hands them to the app.
- Never pass them in the `-ldflags` of a build without `-trimpath`: Go records the flags in the build info.

Format:

- `KEY=value` lines, with an optional `export` prefix, `#` comments and blank lines.
- A value is bare (trimmed, ended by a space and `#`), `'single quoted'` (literal) or `"double quoted"` (`\n`, `\t`, `\"`, `\\`, `\$` escapes).
- There is no `$VAR` expansion and no value spans lines.

A new worktree has no `.env`. Under devenv, symlink the main checkout's when you need a live token (`ln -s ../sona-go/.env .env`). On Windows `devloop` falls back to the main checkout's `.env` itself; a symlink there needs Developer Mode or an elevated shell.

Never print, log or commit `.env` or a token.

## Next steps

- [Build and Run](/contributing/build-and-run/) your change.
- [Commands](/contributing/commands/) lists every developer command.
- [Test Your Change](/contributing/test/) before you open a pull request.
