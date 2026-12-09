---
title: Test Your Change
description: Run the checks and tests, update golden images, and run the end-to-end and live-playback checks.
---

Run these in the [devenv environment](/contributing/setup/), or as `just <command>` on Windows. Run `check` and `tests` before every pull request. Sandbox, fuzz, packaging and VM tests are in [Test Reference](/contributing/test-reference/).

## Run the checks

```sh
devenv shell -- check
```

CI runs the same commands on every pull request, so what fails `check` fails there too.

| Check | Command |
| --- | --- |
| Lint, `go vet`'s analyzers included | `golangci-lint run ./...` for the host, then again with `--build-tags dev,sqlite_fts5`, `probe,sqlite_fts5` and `e2e,sqlite_fts5`, and with `GOOS=windows` and `GOOS=darwin` (cgo off), because a package lints only in the build that compiles it |
| macOS type-check from source | `go run ./cmd/typecheck -os darwin -arch arm64 ./...` ([Platforms](/contributing/platforms/#type-check-and-cross-build)) |
| Reads that are never followed and other mistakes the retained model allows | `go tool mygo vet internal/ui` |
| Translation catalogues | `go run ./cmd/i18ntool extract -check` ([Translations](/contributing/translations/)) |
| Paths that differ only by case | `go run ./cmd/pathcase` |
| Formatting | `sh build/gofumpt.sh` lists the tracked Go files gofumpt would change; `fmt` fixes them |
| Reachable vulnerabilities (CI's "Vulnerability scan"; needs the network) | `go tool govulncheck -show verbose -tags sqlite_fts5 ./...` |

The tests do not run on every commit in CI: a change runs the Linux tests for shared code and Linux files, the Windows job for Windows files and the macOS job for macOS files. All of them run in the nightly.

## Run the tests

```sh
devenv shell -- tests
```

`tests` runs `go test -race ./...` in a private D-Bus session, including the `ui.Tester` tests and the golden images. Extra arguments go to `go test`. To run one test:

```sh
devenv shell -- go test -race ./internal/<pkg> -run '^TestName$'
```

- Tests that need the Widevine CDM (`internal/playback/widevine`, `cdmhost`, `cdm`, `internal/diag`) find it through `internal/playback/cdm/cdmtest`: the CDM installed in `SONA_CDM_CACHE` (default `<user cache dir>/sona-tests/widevine`, shared by every checkout), downloaded and verified on first use. They skip only when the download cannot reach the network; `SONA_CDM_REQUIRE=1` makes that a failure.
- A test waits for the state it checks, never for an amount of time ([Timing in tests](/contributing/test-reference/#timing-in-tests)).

## Test UI behaviour

`go test ./internal/ui/...` needs no display. `ui.NewTester(view, width, height)` makes a view once without a window (sizes are floats): it drives keys and clicks, `Advance` moves its clock, and it takes image snapshots. A test that calls `t.Parallel()` and uses a Tester or signals calls `ui.TakeTurn(t)` first. `uitest.Env(t)` gives a test a `module.Env` over real services on a temporary SQLite library.

- The fixture (`internal/ui/uitest/fixture`) is invented artists, albums, songs and playlists with generated covers. **Never use Apple's data in a fixture.**
- Playback is a fake engine, artwork comes from a fake CDN, and the clock is a fake the test moves.
- The core is hermetic: an empty in-memory keyring, an HTTP transport that fails any host the test doesn't serve (`Harness.Network.Serve` adds one), and home, XDG and D-Bus under the test's temporary directory.
- The `TestInteraction…` tests (`interaction_test.go` in `kit`, `app` and each feature package) pin what a click, double-click, Enter, Shift+Enter, Space and the Play control do for each kind on each surface. A `// DEPARTS:` comment marks a pinned behaviour that breaks the rule and has an issue. A change to what choosing or playing an item does changes the table in the design reference and its test together.

### Update golden images

Golden images are a few shell screenshots, light and dark, in `internal/ui/app/testdata/golden/`. `uitest.Golden` compares the mean colour of 8×8-pixel blocks, so another machine's text antialiasing passes but a moved edge, a changed colour or a missing cover does not. Only Linux compares them.

When a change moves the picture on purpose:

1. Review the new picture.
2. Run `devenv shell -- go test ./internal/ui/app -run Golden -update`.
3. Commit the new PNGs and say why in the pull request.

- Run a golden's test binary inside `devenv shell`: MyGo draws Linux text with Pango, found through the shell's `LD_LIBRARY_PATH`. Outside it the picture has no text and the test reports "this system has no text engine to add fonts to".
- A failing run keeps the picture and a diff in `$SONA_TEST_ARTIFACTS/<test name>` (CI sets it and uploads the directory), else in the test's `t.ArtifactDir()` (`go test -artifacts -outputdir DIR`).
- On a Mac, or any machine whose text differs from CI's, ask a maintainer to regenerate the goldens on your pull request, or update them in the CI image:

  ```sh
  image=ghcr.io/coredev-uk/sona-ci:$(build/ci/tag.sh)
  podman pull "$image"
  gh attestation verify "oci://$image" -R coredev-uk/sona-go \
    --signer-workflow coredev-uk/sona-go/.github/workflows/images.yml --source-ref refs/heads/main
  podman run --rm -v "$PWD":/src -w /src -e MYGO_GPU=0 "$image" go test ./internal/ui/... -update
  ```

  The tag is writable by any workflow of the repository; the build provenance is not, so verify it before you run the image. A change of your own to `build/ci` is built as `pr-<tag>` and has none: build it by hand. CI is the reference: an arm64 machine may draw text a hair differently from its amd64 runners, so push and check the run.

Small marks on artwork have two more checks, the overlay assertions and the marks contact sheet ([Test Reference](/contributing/test-reference/#overlay-checks)).

## The end-to-end smoke

```sh
devenv shell -- e2e
```

The smoke (`e2e/`, build tag `e2e`) builds `bin/sona-e2e` with `-tags probe,sqlite_fts5` and drives it from outside on the fixture profile: first paint, Albums, playing an album, Space, a capture and, from the AT-SPI bus, the shell's landmarks by role and name. Nothing reaches Apple.

- The probe build adds MyGo's automation plugin and two seams: `SONA_E2E=1` swaps in the fake playback engine, and `SONA_E2E_CDN=host:port` sends all the app's HTTP to a local server of the fixture's covers.
- `E2E_OUT=<dir>` keeps the capture (`smoke.png`) and the app's stderr. `E2E_BIN=<path>` runs an existing binary.
- `headless` needs `sway`, `wtype` and `at-spi2-core`. devenv has them; elsewhere install them with your package manager.
- `headless` sets `GTK_A11Y=atspi` and drops `GTK_THEME` and `GTK_MODULES`: GTK 4 bridges the accessibility tree to AT-SPI itself, and a desktop that sets `GTK_A11Y=none` in every session would otherwise leave the app off the accessibility bus.
- Never run a probe build outside tests: anything that opens its socket can drive it.

### The Orca walk

`orca-walk` runs a real Orca beside the app in the same headless session. It presses keys with `wtype` through the sidebar, Albums, an album, the queue, Now Playing, the Seek slider, the account dialog and the first-run setup, and checks what Orca said against [the accessibility rules](/contributing/accessibility/).

- It needs `E2E_ORCA=1` (otherwise it skips) and Orca (`E2E_ORCA_BIN`, else `orca` on the `PATH`). Orca writes every utterance to its debug file, so no audio or speech-dispatcher is needed.
- `E2E_OUT` keeps `orca-walk.md` and `orca-setup.md` (what each key was answered with, and where Orca put the focus) and Orca's whole log.
- CI runs it only when dispatched, never on a pull request, and it is not a required check: its words and timing are Orca's, so a new Orca can move them.

## Check live playback

Run live checks in private mode, with audio going to your own PipeWire null sink, never the default sink or the microphone. Run `playspike -seek 90` after any change to the CDM, playback or Apple requests (needs `MUSIC_USER_TOKEN` in `.env`).

1. Create a sink:

   ```sh
   pw-cli create-node adapter '{ factory.name=support.null-audio-sink node.name=sona-test media.class=Audio/Sink object.linger=true audio.position=[FL FR] }'
   ```

2. Play to it:

   ```sh
   SONA_PRIVATE=1 devenv shell -- go run ./cmd/playspike -device sona-test -seek 90
   ```

3. Record from its monitor if you need to. Without `stream.capture.sink`, `pw-record` falls back to the default source, which is the microphone:

   ```sh
   pw-record --target sona-test -P '{ stream.capture.sink=true }' out.wav
   ```

4. Check the links with `pw-link -l`, then destroy the sink you created: `pw-cli destroy sona-test`.

Rules:

- Target a sink with `pipewiresink target-object` (`-device` in playspike). `PIPEWIRE_NODE` pins a stream and breaks device-move tests.
- Destroy only the nodes you created. If WirePlumber stops linking streams, ask before restarting it.
- Worktrees running at once must not share runtime state: give each private XDG directories and a separately named sink.

### Without an account

`MUSIC_USER_TOKEN` is not a test credential: Apple refreshes it now and then, so a stored copy goes stale. Tests and smoke runs that need audio play Apple's 30-second song previews. They need only the developer token Sona reads from Apple's web player: no `.env`, no CDM, no licence.

- `SONA_PREVIEW=1` (any build) plays every song as its preview, through a playback host that loads no CDM (still sandboxed, without network). Nothing reports a preview as a play: no Apple play activity, history or scrobble. Library uploads and radio have no preview and are skipped.
- `go run ./cmd/playspike -preview [-storefront gb] [-device <sink>]` plays a song's preview, watches it advance, plays it out and starts the next one. It ends with `licence: not requested`, and fails if any webPlayback, certificate or licence request went out.
- `TestPreviewPlaysLive` (`internal/playback/native`) plays a real preview into a fakesink. It skips only when Apple can't be reached; `SONA_PREVIEW_REQUIRE=1` (CI) makes that a failure.
