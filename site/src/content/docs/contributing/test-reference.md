---
title: Test Reference
description: Timing rules for tests, overlay and contact-sheet checks, sandbox, packaging, VM and fuzz tests, and secret scanning.
---

The detail behind [Test Your Change](/contributing/test/): the rules a test follows, and the tests that need a special environment.

## Timing in tests

CI runners are shared and run everything under `-race`, and so does `tests` on a busy workstation. A test waits for the state it checks, never for an amount of time. The check that this holds: `devenv shell -- tests` passes five times in a row while another `go test -race ./...` runs beside it.

| Rule | How |
| --- | --- |
| **Wait on what the test checks.** | An event, a channel the fake closes, a post to the main thread (`uitest.MainThread.Wait` and `Drain`, `uitest.Session.Until`), the artwork loader's `Pending()`, a text on screen. Never `time.Sleep(20 * time.Millisecond)` to let a goroutine finish. |
| **Wait for the last step, not the first.** | Code that publishes a state and then finishes its work shows the first state before the rest is there. Wait on the last step (the entry, the runner's `done`, `waitSwitchedOff`) before reading any of them. |
| **Wait for the whole text of what you click.** | `HasText` and `Shows` match parts of a text, so `Shows("Play")` holds on "Player" before the Play button is there. `ShowsExactly` matches a whole text or label, as `MustClick` does: wait with it for a control the test clicks next. |
| **Move a clock the test owns.** | The `ui.Tester`'s clock stands still until `Advance`, which runs the frames and timers due on the way; a step that sends input also adds one 16 ms frame. The harness has `Clock`; the services' clock is `uitest.ServiceClock(now)`; stores and loaders take a `now`. Goroutines with timers of their own run under `testing/synctest`, where `synctest.Wait` (`Session.Quiesce`) is the barrier for "everything that was going to happen has happened". A test that a thing did not happen ends in such a barrier, not in a sleep. |
| **A wait on typing or loading is a timer at its end.** | `kit.NewDebounce` and `kit.NewSlowLoad` wait on a timer (`After`), which the tester runs when `Advance` reaches it. `Advance` past `kit.TypingRest` before waiting for a debounced result, and past `kit.LoadingDelay` to see the loading state. `Until` does not move the clock. To put an answer inside or past the delay, hold the fake service's read on a channel, move the clock, then release it. |
| **A deadline is a hang guard, not a speed limit.** | It is `uitest.HangGuard` (30 s; `hangGuard` in a package that cannot import `uitest`) and only turns a lost wake-up into a failure. A test never asserts that something took less than some milliseconds: it asserts what would make it slow (a request count, a plan with no table scanned per row). |
| **The tester's clock starts at `time.Unix(1_000_000, 0)`.** | What is drawn from the clock modulo a period (the skeleton's pulse, the equaliser's bars) depends on where that falls. `Advance` to the phase the test needs, or pin the state. |
| **A timer in the code under test needs a seam.** | Where a batch waits on a real timer, the test sets a wait too long to fire and calls the flush itself, or runs in a bubble. A wait measured on `Env.Now` is moved with a clock the test owns. |
| **Settle after the data.** | `Session.Settle` knows covers and posts only. `Until` the page's own text first, or the golden is a picture of the loading state. |
| **Leave no process-wide switch behind.** | `theme.SetReducedMotion`, `SetReduceEffects` and `SetMode` are process-wide: restore them in `t.Cleanup`. |

## Overlay checks

A flat fixture tile and a golden compared in 8×8 blocks hide a mark that sits one pixel off its cover, so the small marks have two checks of their own.

`internal/ui/uitest/overlay` asserts where one mark lies against what it sits on. Rectangles are a `ui.Tester`'s (`Find`), in DIPs, and every check allows 1/100 DIP:

- `Same(t, what, overlay, target)`: the overlay's bounds equal its target's.
- `OnArtwork(t, what, img, scale, r)`: the same, but the target is found in the picture: the box of the cover's saturated pixels. Measure with the mark at rest.
- `Inside`, `InsetBottomLeft`, `Centred`: a disc inside its cover, 8 DIPs from the corner, in the middle of a button.
- `WholePixels(t, what, r, scale)`: every edge of `r` falls on a device pixel at that scale.

Every overlay that sits on artwork has a test that runs them at scale 1 and 2. A new overlay gets a case in the test of its package, with covers from the fixture or the kit's `paletteArt`, never a flat colour.

| Overlay | Test |
| --- | --- |
| A track row's play wash and the playing glyph | `kit` `TestTrackRowOverlaysLieOnTheirCover` |
| A tile's play disc | `kit` `TestTilePlayDiscSitsInItsCoversCorner` |
| A home row's play wash and a home tile's play disc | `home` `TestRowOverlaysLieOnTheirCover` |
| The sidebar's shuffle button | `playlist` `TestShuffleButtonLiesOnTheArtworkAndItsGlyphIsCentred` |

## The marks contact sheet

`internal/ui/app/testdata/golden/marks-contact-sheet.png` is every small mark that sits on or beside artwork, cropped from the shell over the synthetic library and magnified so one DIP is 4 pixels, with no smoothing. A half-pixel offset, a lopsided glyph or a corner that does not match its cover shows. Each row is a mark; the columns are light and dark at 1x and 2x. Look at it when you add or change a mark.

- `go test ./internal/ui/app -run MarksContactSheet` draws it and compares it like a golden; `-update` redraws it after a change on purpose. It runs with reduced motion on, so the playing glyph rests.
- It runs without `-race` only (sixteen renders of the whole shell take about 5 minutes under the race detector), so `tests` skips it and CI's `ui` shards without `-race` draw it.
- A mark is one entry in `sheetRoutes` (`internal/ui/app/marks_sheet_test.go`): the page it is on, the state to show (hover, focus) and where to crop.
- It is a golden: Linux only, compared in blocks.
- Pixel readings of a drawn glyph (the sidebar shuffle's centring) are Linux's too, because macOS draws the system's SF Symbol. Such a test skips with "pixel readings are asserted on Linux only" after anything it asserts without pixels.

## Sandbox tests

### Linux and Ubuntu

The CDM host sandbox tests (`TestChildCannotOpenInetSockets`, `TestSandboxConfinesChild/namespaces`) need unprivileged user namespaces in which the child may change its mounts.

- Where the system refuses them (EPERM or EACCES: Flatpak, user namespaces disabled, or Ubuntu 24.04's `kernel.apparmor_restrict_unprivileged_userns=1`), they skip and say why. Any other failure fails them.
- On Ubuntu, lift the restriction for the session: `sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0`. CI does that and sets `SONA_CDMHOST_REQUIRE_NAMESPACES=1`, which turns a skip into a failure.
- To run them with the shipped configuration (restriction on, the package's AppArmor profile `build/linux/apparmor/sona`): build the test binary (`go test -c ./internal/playback/cdmhost`), install it as `/usr/bin/sona` (the path the profile matches), load the profile (`sudo apparmor_parser -r /etc/apparmor.d/sona`) and run it as an ordinary user with `-test.run 'TestSandboxConfinesChild|TestChildCannotOpenInetSockets'`.

The add-on sandbox's tests (`internal/addons/sandbox`) need the same namespaces. They skip where the system refuses, and `SONA_ADDON_REQUIRE_SANDBOX=1` (CI) fails them instead.

- The test binary is the add-on too: `TestMain` calls `sandbox.Main`, the sandbox starts the binary again as an add-on's init, and the add-on (the binary with `SONA_SANDBOX_TEST_PROBE` set) reports what it could reach.
- The supervisor's tests (`internal/services`, `internal/addons`) run their fake add-ons without the sandbox through `SONA_ADDON_UNSANDBOXED=1`, which only a test binary honours.

### Windows

The CDM host child runs in an AppContainer. `sandbox_windows_test.go` uses a probe child that must fail to connect, fail to read outside its folders, fail to write under the profile or start a process, and load the CDM.

- The whole host suite runs through the sandbox. A machine that refuses AppContainers skips the probe tests and fails the host ones. CI sets `SONA_CDMHOST_REQUIRE_SANDBOX=1`, which turns the skip into a failure. A test binary alone honours `SONA_CDMHOST_ALLOW_UNSANDBOXED=1`.
- `TestRemoveSandbox` (`internal/appcontainer`) covers the uninstaller's cleanup on a profile of its own, never `sona.cdmhost`. A new grant of the sandbox's SID to a folder (`appcontainer.Grant`) must be one `appcontainer.Remove` also removes.
- `TestRemoveProfiles` (`internal/addons/sandbox`) does the same for add-on profiles. The package's tests skip on a machine that refuses AppContainers; `SONA_APPCONTAINER_REQUIRE=1` (CI) fails them instead.

## Packaging checks

`bash build/linux/release/release.sh` builds every package on Ubuntu 24.04 and smoke-tests it on clean Ubuntu, Fedora and Arch containers, plus the AppImage on Fedora. On Arch it also runs `namcap` on the PKGBUILD and the built package, failing on any error or warning except the run-time dependencies MyGo and GStreamer load by soname. It needs podman or docker and takes a while, so CI runs it. `task package` packages your local build for a look at the files; a devenv build links `/nix/store` and is not a release.

For changes to `build/linux/flatpak` or `go.mod`:

- `bash build/linux/flatpak/build.sh` builds the Flatpak offline from the working tree and installs it `--user`.
- `devenv shell -- bash build/linux/flatpak/smoke.sh` runs it in the headless session.
- Both need flatpak-builder with the GNOME 51 runtime, SDK and Go extension from Flathub.
- After a `go.mod` change, regenerate the sources file:

  ```sh
  go run build/linux/flatpak/gosources.go > build/linux/flatpak/go-sources.json
  ```

The dispatch-only `Flatpak` workflow builds it in CI.

## Desktop VM tests

`tests/vm` holds NixOS VM tests that run Sona in real GNOME and KDE Plasma sessions (headless QEMU, no network, private mode). They check first paint and the title bar's buttons, the launcher entry and single instance, MPRIS in the shell, notifications and the tray, X11 (XWayland) and HiDPI scaling, and `sona private status`.

```sh
nix-build tests/vm -A gnome     # or -A plasma; -A all runs every test
nix-build tests/vm -A sona      # the Nix package the VMs install
```

They need Linux with KVM and Nix (no devenv). Screenshots land in `result/`. `tests/vm/README.md` lists each check, the interactive driver, and how to update the package's hashes after a lockfile change. They never run on pull requests (a run takes about an hour of runner time): start the "VM tests" workflow by hand before a major release, or run them locally.

## Fuzzing

The parsers that read bytes from outside Sona (a CDN, Apple's API, a lyrics provider, a release asset, a file the user picks) have Go fuzz targets, `func FuzzXxx(f *testing.F)`. A target checks more than that the parser does not panic: its doc comment lists the invariants it asserts. They are allocation bounded by the input, offsets and slices within the buffer, counts consistent with sizes, numbers that do not wrap, and a round trip wherever the package has a writer.

| Package | Targets read |
| --- | --- |
| `internal/playback/cdm` | A CRX3 header's protobuf, a CRX3 package, Mozilla's Widevine manifest |
| `internal/playback/fmp4` | An init segment, a fragment, an MP4's duration, loudness tags |
| `internal/playback/hls` | Media and master playlists, attribute lists |
| `internal/motion` | A motion rendition's fragmented MP4, its playlists |
| `internal/artwork` | Source images, uploaded covers, Exif orientation |
| `internal/lyrics` | LRC, Apple TTML, LRCLIB, NetEase and Musixmatch answers |
| `internal/applemusic` | Normalised amp-api responses, resource pages, lyrics TTML |
| `internal/i18n/applestrings` | Apple's string bundle, its locale table, message text |
| `internal/config` | A settings export, export round trips |
| `internal/update` | The update manifest, signed statements, release info, the releases feed, an update archive |
| `internal/diag` | The diagnostics bundle's anonymising passes |

- **The seeds run in every test run.** A target's seed corpus is committed under `testdata/fuzz/<Target>/` in Go's corpus format: valid inputs built by the package's test helpers, and the shape of each advisory found in that parser. `go test ./...` runs them as ordinary tests, so `check`, `tests` and CI run them on every change.
- **The search runs weekly in CI** (`.github/workflows/fuzz.yml`, Sundays 04:41 UTC, and "Run workflow"): one job per target, `go test -fuzz` for two minutes each. `.github/ci/fuzz-targets.sh` finds the targets with `go test -list '^Fuzz'`, so a new target needs no workflow change. A target that finds an input fails its job, and the input (an untracked file under `testdata/fuzz`) is kept for 14 days as the artifact `fuzz-crashers-<package>-<target>`. No issue is opened.

Run a target yourself:

```sh
go test -run '^$' -list '^Fuzz' ./internal/...                                     # every target
go test -run 'Fuzz' ./internal/playback/fmp4/                                      # a package's seeds, as tests
go test -run '^$' -fuzz '^FuzzParseInit$' -fuzztime 2m ./internal/playback/fmp4/   # search one target
```

`-fuzz` takes one target in one package, and `-parallel` limits the workers. The "execs/sec" figure drops to 0 for tens of seconds while the engine minimises a new input; that is not a hang. Go keeps what it learns in its build cache, and only a failing input is written into the repository.

### When a target finds something

`go test` writes the input to `testdata/fuzz/<Target>/<hash>` and fails; `go test -run '<Target>/<hash>' <package>` reproduces it.

1. **Decide whether a hostile server, file or peer can reach it.** Most of what a target finds is reachable. A reachable crash, unbounded allocation or wrong result is a vulnerability: report it as [SECURITY.md](https://github.com/coredev-uk/sona-go/blob/main/SECURITY.md) says, and keep the input out of public branches, issues and logs until the fix is released. The failing run of the weekly job, its log and its artifact are public.
2. **Fix the parser**, not the target. An invariant that fails is a claim about the parser. Change a target only where the invariant itself was wrong, and say why in its comment.
3. **Commit the input as a seed** with the fix, under a name that says what it is (`wrapping-saio-x52q`, not the hash), and add a plain unit test beside the code that states the property in words.

### Writing a target

- Put it in the package's `_test.go` files, and take its seeds from those tests' builders: nothing personal, nothing downloaded.
- Write what it asserts in its doc comment, as a list, and make the assertions independent of the code under test where you can (re-walk the boxes, re-compute the bound, write the value out and parse it back).
- Keep an execution fast. Where the parser's own limit is large (artwork's 40 megapixels), skip decoding past a small size after checking the parser's refusal, and say so.
- Commit three to eight seeds, a few KB each. The corpus format is `go test fuzz v1` followed by one line per argument (`[]byte("…")`, `string("…")`, `uint8(3)`); generate the files with a throwaway test and delete it.
- The package must build with the default tags and without cgo, as the weekly job does.

## Secret scanning

CI runs [gitleaks](https://github.com/gitleaks/gitleaks) on every pull request and every push to `main` (`.github/workflows/secret-scan.yml`). It scans every commit of every branch and tag, your pull request's own commits included, and the pull request's title and body. `.gitleaks.toml` adds Sona's rules to gitleaks' defaults: JWTs (the Apple developer token), Music User Tokens, the Last.fm key and secret, the Discord application ID and credential files (`.env`, `.p8`, `.pem`, keys, keystores). The public log shows only each finding's rule, commit, file and line.

- Run it before pushing: `nix run nixpkgs#gitleaks -- git --config .gitleaks.toml --redact .` (CI pins gitleaks 8.30.1).
- Test fixtures that need token-shaped input use obviously fake values. An allowlist entry in `.gitleaks.toml` names the file and the exact fake value, with a comment saying why it is fake.
- A commit that ever held a real secret stays public through its pull request, even after a squash merge or force-push. Rotate the secret first, then tell the maintainer.
