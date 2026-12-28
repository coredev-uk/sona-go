---
title: Build and Run
description: Run Sona from a checkout, with live reload, the component gallery, previews, private mode and the Widevine CDM.
---

Run these in the [devenv environment](/contributing/setup/): prefix each command with `devenv shell --`, or use direnv. On Windows, run each as `just <command>` (see [On Windows](/contributing/setup/#on-windows)). Every command is listed in [Commands](/contributing/commands/).

## Run with live reload

```sh
devenv shell -- dev
```

`dev` builds a development build into `bin/sona-dev`, runs it, and rebuilds and restarts it when a Go file changes. The restart returns to the same page, scroll position and window.

- Press `r` to rebuild and `q` to quit.
- Run `dev -background -- <app args>` to start the app without taking focus.
- Design tokens (`internal/ui/theme/tokens.json`) and `.po` catalogues reload in the running app with no build.

A development build starts in [private mode](#use-private-mode). A plain `go build ./cmd/sona` is not a development build; only `-tags dev` is. Development builds also panic on a message that doesn't parse.

## Browse the component gallery

```sh
devenv shell -- gallery
```

The gallery shows every kit component in light and dark, with knobs, and restarts like `dev`. A kit change adds its own section in `cmd/uigallery`.

## Build a release-style binary

```sh
devenv shell -- build
```

This writes `bin/sona`: no inspector, MyGo in production mode. A build that sets its own `-tags` must name `sqlite_fts5` too, because `-tags` replaces devenv's `GOFLAGS`.

## Debug the UI

- `SONA_INSPECTOR=1 dev` opens MyGo's inspector; F12 or Ctrl+Shift+I toggles it. Other builds never show it.
- **Inspect** is in every item's right-click menu (song, album, playlist, artist, station, music video). It shows the item's IDs, artwork URLs, what Sona mapped, what Apple sent as Go's cache holds it and what an add-on receives for it, with Copy as JSON, Copy ID and Copy artwork URL. It is redacted like the logs.
  - A development build always has it.
  - A release build has it while **Settings → Diagnostics → Developer tools** is on (off by default), so add-on developers can use it on an installed Sona ([Add-on Reference](/reference/addons/#developing-an-add-on)).
- `go tool mygo vet internal/ui` finds build values kept past their frame, the usual cause of a view that updates one frame late.
- MyGo loads GTK 4 (4.14 or later), the Vulkan loader and the GL libraries by soname. Inside devenv `LD_LIBRARY_PATH` carries them; elsewhere install GTK 4.14 or later, Pango, the Vulkan loader, libepoxy and a GPU driver (without a Vulkan device MyGo draws on the CPU).
- UI behaviour is tested without a window by `ui.Tester` ([Test Your Change](/contributing/test/#test-ui-behaviour)).

## Play without an account

`SONA_PREVIEW=1` plays every song as its 30-second preview, with no account, no Widevine CDM and no licence. The player bar shows "Preview" beside the title.

```sh
SONA_PRIVATE=1 SONA_PREVIEW=1 devenv shell -- bin/sona
```

For the command line, `go run ./cmd/playspike -preview` plays a preview and watches it advance.

## Use private mode

Private mode stops Sona reporting plays to Apple and scrobbling them. Every test, smoke or live check that plays music runs in it.

| Setting | Effect |
| --- | --- |
| Development build | Starts private, whatever the saved setting says. Toggling it lasts for the session and never writes the setting. |
| `SONA_PRIVATE=1` | Forces private mode in any build, and it cannot be turned off for that run. |
| `SONA_PRIVATE=0` | A development build follows the saved setting, for a deliberate live check. |

- `cmd/playspike -activity` is private by default; `-private=false` reports the plays to the account.
- The live tests refuse to run without `SONA_PRIVATE=1`.

## Keep your session and library safe

Only one Sona may own your real session bus (the single-instance lock and the MPRIS name). Keep real-session runs short and quit the app yourself.

For anything that doesn't need your desktop, start the app under `dbus-run-session` with private XDG directories, so it neither clashes with a running Sona nor touches your real settings and library:

```sh
env XDG_CONFIG_HOME=$PWD/.tmp/config XDG_DATA_HOME=$PWD/.tmp/data \
    XDG_STATE_HOME=$PWD/.tmp/state XDG_CACHE_HOME=$PWD/.tmp/cache \
    dbus-run-session -- bin/sona
```

- Set the XDG variables outside `dbus-run-session`, so the services the private bus starts use them too. Started the other way round, GNOME Keyring opens your real, locked keyring and Sona waits on its unlock prompt.
- Data, settings and the cache are not separated otherwise, so give each worktree its own XDG directories, and a separately named null sink if it plays.
- To run two development builds on one session bus, give each a name with `SONA_DEV_INSTANCE=<name>` (development builds only). It suffixes the single-instance and MPRIS D-Bus names and the dev-restore directory, and `sona status` reaches the instance the same variable names.

## The Widevine CDM

devenv ships no CDM. The app downloads it itself, with no prompt, once the network opens after the first paint. Browser and system copies are never used.

- The version and SHA-512 come from Mozilla's Firefox GMP manifest, the package from Google's servers, and its CRX3 signatures are verified (`internal/playback/cdm`).
- It lives in `<data>/widevine/<version>/<platform>/` behind `current.json`. The platform is `linux_x64`, `mac_arm64` or `mac_x64` (where the `.sig` file stays beside the dylib), or Windows'.
- It is checked for updates daily. A library that no longer matches the SHA-256 recorded at install is removed and downloaded again. Three failed host starts roll back to the previous version.
- Settings → Playback shows its state with a Retry button. Where Mozilla's manifest lists no CDM (Linux on arm64), playback is unavailable with the code `unsupported_platform`.

A new version becomes current only after a load check: a sandboxed child that loads the CDM and nothing else, bounded at a minute.

- Only a CDM that fails to load or initialise is deleted.
- A check that runs out of time or cannot start its child keeps the verified files; the next check or Retry loads them again without downloading (`load_check_incomplete`).
- A play that comes while the first version is being checked waits up to 20 s for it instead of failing at once.
- After the first paint a short-lived child also readies GStreamer's plugin registry (`playback: audio stack ready took=…` in the log), so the first play doesn't wait for the plugin scan.

Tools:

- `go run ./cmd/cdmfetch` downloads, verifies and installs the CDM the way the app does. `-dir DIR` installs elsewhere, `-platform goos/goarch` fetches another platform's and `-version` only prints the manifest's version.
- `playspike` uses the downloaded CDM, installing it on first use. `-cdm-dir DIR` picks the install directory.

## Preview the docs

`devenv shell -- docs` starts the documentation site. See [Writing Docs](/contributing/documentation/).
