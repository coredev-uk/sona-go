# Repository, releases and dependencies

Branch protection, how releases are cut by automation, how self-updates are built, how dependencies are pinned and updated, and how the Flatpak is built. The release checklist is `release.md`.

## Branch protection

- `main` is protected by a ruleset: changes land only through a pull request,
  squash-merged (linear history), with these checks green: "Go vet and test
  (-race)", "Conventional
  Commits title" and "gitleaks". Nobody bypasses it but the review bot, and
  only through a pull request. Force pushes and deleting `main` are
  blocked. Release tags (`v*`) can't be moved or deleted. A first pull
  request from someone outside the project waits for the maintainer to
  approve its CI run. Report vulnerabilities privately (SECURITY.md).

## Release automation

Releases are automated with release-please
(`.github/workflows/release-please.yml`, config in
`release-please-config.json`). Your PR title is what it reads: PRs are
squash-merged, so the title becomes the commit subject. `feat` titles land
under Features, `fix` under Bug Fixes, `perf` under Performance and `revert`
under Reverts in `CHANGELOG.md`; `refactor`, `docs`, `test`, `ci`, `build`
and `chore` stay out of the changelog. Mark a breaking change with `!`
(`feat!: …`) or a `BREAKING CHANGE:` footer. release-please keeps one
release PR open that bumps `VERSION` and `CHANGELOG.md`; a maintainer merges
it, which tags `v<VERSION>` and runs `release.yml`: the Linux packages
(.deb, .rpm, Arch, AppImage), the macOS app for Apple silicon (`.dmg`,
GStreamer bundled, ad-hoc signed; `build/darwin`) and the Windows x64
installer and portable zip (`build/windows`), each smoke-tested, then the
signed update manifests, one `SHA256SUMS` and build attestations, published
with the release. Never edit `VERSION` or `CHANGELOG.md` by hand. Changing the packaging or
`release.yml`? Dispatch `release.yml` on your branch (`gh workflow run
release.yml --ref <branch>`): it builds and smoke-tests every platform and
publishes nothing (`-f prerelease=rc.1` publishes a test prerelease instead).
The release steps are maintainer documentation: `docs/maintainers/release.md`.

## Self-updates (macOS and Windows)

`internal/update` and `UpdatesService` update a macOS `.app` or a Windows
folder in place (design: `docs/architecture.md`, "Updates"). What a release
needs:

- The public key is `internal/update/update.pub` (embedded; empty means
  updates are off). The private key is the maintainer's, from `go tool mygo
  keygen` (`docs/maintainers/ci-and-secrets.md`); losing it strands the
  installs that exist. Never print it or commit it.
- Release builds link MyGo's updater with `-ldflags "-X
  github.com/egoist/mygo.packageUpdateFeed=https://github.com/coredev-uk/sona-go/releases/latest/download/update-<target>.json
  -X github.com/egoist/mygo.packageUpdateKey=$(cat internal/update/update.pub)"`:
  `build/darwin/bundle.sh` and `build/windows/package.sh` get both from
  `build/ldflags.sh --update <target>` in CI when `update.pub` is not empty
  (or from `UPDATE_FEED` and `UPDATE_KEY`). Other builds leave both unset.
- The update archive is a gzip tar (`sona-<version>-darwin-arm64.tar.gz` with
  one top-level `Sona.app`; `sona-<version>-windows-amd64.tar.gz` with the
  folder's files at top level, made by `build/windows/update-archive.sh`:
  never `tar -czf OUT .`, whose `./` entry MyGo's extractor refuses, which
  made every Windows update fail). `update.CheckArchive` (`go run
  ./cmd/releasesign -check -target T -archive FILE`) applies MyGo's
  extraction rules and Sona's layout; `package.sh` runs it on what it made
  and `releasesign` runs it before it signs. `go run ./cmd/releasesign
  -target T -archive FILE -version V -url URL [-notes FILE] -out
  update-T.json` signs it (key from `$SONA_UPDATE_KEY`): the digest, as MyGo
  checks it, and a statement of target, version, channel and digest that
  Sona checks (`docs/architecture.md`, "Updates"); the publish job signs
  last, after the archives are uploaded. `-release-info -version V -notes
  FILE -out release.json` signs the platform-neutral `release.json` (version,
  publication time and notes) with the same key, and `-verify FILE` checks
  one against `update.pub`: Linux's update check, the release notes and
  What's New read it instead of GitHub's rate-limited API
  (`docs/architecture.md`, "Updates").
- A prerelease's notes (and its manifests' and `release.json`'s notes) are `go run ./cmd/rcnotes
  -exclude <tag>`: the changes since the previous `v*` tag, by Conventional
  Commit type (`docs/maintainers/release.md`, "Release notes").
- Tests run against an `httptest` fake release server (`internal/update`, `internal/services/updates_self_test.go`): signature, replay, platform and version checks, no key, GitHub's limit, the prerelease feed, `release.json`, rollback and the archive rules (`archive_test.go`, pinned to what MyGo's extractor does with the same entries). The real run (install, relaunch, rollback) is a manual check on a Mac and a Windows machine (`docs/maintainers/release.md`, "Platform checks on real machines").

## Pinned inputs

`devenv.yaml` pins nixpkgs to one nixos-unstable revision and devenv's
modules to one revision, so every machine gets the same toolchain. To bump
nixpkgs, put the current nixos-unstable head
(`git ls-remote https://github.com/NixOS/nixpkgs refs/heads/nixos-unstable`)
in `devenv.yaml` and in `flake.nix` (the flake's packages build with the same
nixpkgs), run `devenv update` and `nix flake update`, then `check`, `tests`,
`play-spike`, `nix build .#sona-source` and the app, and commit
`devenv.yaml`, `devenv.lock`, `flake.nix` and `flake.lock` together.

Go is the one exception: `build/linux/nix/go.nix` builds Go 1.27.4 from its
source tarball on the pinned nixpkgs, because nixos-unstable still ships 1.27.3
(GO-2026-6859 needs 1.27.4; it is in staging-next only). `devenv.nix` and the
Nix package both use it. When the nixpkgs you bump to has `go_1_27` at 1.27.4
or newer, delete `go.nix` and go back to `pkgs.go_1_27`. A Go release bump
changes `go.mod`, `build/ci/go.sha256`, `build/linux/release/Containerfile`
(`GO_VERSION` and `GO_SHA256`), `go.nix`'s version and hash (all from
https://go.dev/dl/?mode=json) and `docs/architecture.md`.

golangci-lint is the other tool devenv and CI install separately: devenv from the
pinned nixpkgs, the CI image from the release archive named in
`build/ci/golangci-lint.sha256` (checked against its hash). They must be one
version, so a nixpkgs bump that changes `devenv shell -- golangci-lint --version`
changes that file (the version in its file names and both hashes, from the
release's `golangci-lint-<version>-checksums.txt`) in the same pull request.
gofumpt is not in nixpkgs' list: `go.mod` pins it (`go tool gofumpt`).

## Dependency updates

Renovate opens pull requests for Go modules, GitHub
Actions, the docs site's npm packages (`site/`, grouped into one weekly pull
request; its `overrides` in `site/package.json` pin transitive packages past
a vulnerable range, so drop one once the package that needs it has moved on) and the digests of the container base images (the `FROM` lines of
`build/ci/Containerfile` and `build/linux/release/Containerfile`, the Flatpak
workflow's `container:` image; a tag is never moved by Renovate). MyGo's are
always left for review, and so is the release image's digest. A review bot
checks and merges them; the pinned devenv inputs
are bumped by hand (see "Pinned inputs" above), and so are the downloaded
tools' hashes (`build/linux/appimage-tools.sha256`, `build/windows/*.sha256`,
`build/darwin/dmgbuild.sha256`, the Go archive hashes, `build/ci/golangci-lint.sha256`): Renovate cannot compute a hash. You
don't need to update dependencies yourself; a change that needs a newer
dependency bumps it in the same PR.

## Packaging: Flatpak

`build/linux/flatpak/dev.coredev.Sona.yml` builds Sona from source in `org.gnome.Sdk//51` (runtime `org.gnome.Platform//51`, Go from `org.freedesktop.Sdk.Extension.golang`), offline as Flathub requires. The `.deb` is not involved. The dispatch-only `Flatpak` workflow (`.github/workflows/flatpak.yml`, not a required check) builds it in `ghcr.io/flathub-infra/flatpak-github-actions:gnome-51`, pinned by digest, and uploads `sona.flatpak`.

Not yet: a metainfo file and a `git` source at a tag in place of the working-tree `dir` source, both needed for Flathub.

**Build and test**

```sh
bash build/linux/flatpak/build.sh [build-dir]        # SONA_FLATPAK_BUNDLE=sona.flatpak also writes a bundle
flatpak run dev.coredev.Sona --version               # sona <VERSION>
devenv shell -- bash build/linux/flatpak/smoke.sh    # headless sway, private HOME, SONA_PRIVATE=1
```

- Needs the Flathub remote and `org.gnome.Platform//51`, `org.gnome.Sdk//51`, `org.freedesktop.Sdk.Extension.golang//26.08`. On NixOS `build.sh` borrows flatpak and flatpak-builder from nixpkgs and drops devenv's `LD_LIBRARY_PATH`, whose newer glibc breaks them.
- The smoke test passes when `--version` prints `sona <VERSION>`, the log has `startup: first paint` with `sandbox_app_id` `dev.coredev.Sona`, `org.mpris.MediaPlayer2.sona` and `dev.coredev.Sona` are owned on the session bus, a second `flatpak run` reaches the running instance (`sona status`) and the Widevine CDM has downloaded into `~/.var/app/dev.coredev.Sona/data/sona/widevine` (`SONA_FLATPAK_SMOKE_OFFLINE=1` skips that). It does not cover playback, which needs a PipeWire sink.
- Go modules are checksummed sources in `go-sources.json` (`GOPROXY=file://$PWD/go-proxy`, `GOSUMDB=off`; `go.sum` still verifies every module). **Regenerate it after any `go.mod` or `go.sum` change** (Renovate does not); a stale list fails the build with a missing module:

  ```sh
  devenv shell -- go run build/linux/flatpak/gosources.go > build/linux/flatpak/go-sources.json
  ```

**Finish-args**

| Permission | Reason |
| --- | --- |
| `--socket=wayland`, `--socket=fallback-x11`, `--share=ipc`, `--device=dri` | GTK 4 window (MyGo), Vulkan and GL |
| `--share=network` | Apple Music API, licences and segments, the loopback sign-in redirect (`internal/auth/mut`) |
| `--filesystem=xdg-run/pipewire-0` | `pipewiresink`, the first sink tried (`internal/playback/gst/output_linux.go`: `pipewiresink, pulsesink, autoaudiosink`) |
| `--socket=pulseaudio` | `pulsesink` fallback; the only audio socket a portal subsandbox can share |
| `--own-name=org.mpris.MediaPlayer2.sona` | `internal/mpris` `BusName`; Flatpak grants only `org.mpris.MediaPlayer2.dev.coredev.Sona` by default |
| `--talk-name=org.freedesktop.secrets` | go-keyring calls the Secret Service directly; without it `store.Open` falls back to the 0600 file in the sandbox's `XDG_CONFIG_HOME` (the Secret portal's `RetrieveSecret` does not fit go-keyring) |
| `--talk-name=org.freedesktop.Notifications` | `internal/desktop/notify` calls the server directly |
| `--talk-name=org.kde.StatusNotifierWatcher`, `--own-name=org.kde.*` | Tray: MyGo registers its StatusNotifierItem with the watcher and owns `org.kde.StatusNotifierItem-<pid>-<n>-<unique>`, a name the sandbox grants only under `org.kde.*` |

Not needed: the single-instance name `dev.coredev.Sona` (equals the app ID), portals (`org.freedesktop.portal.*` is always reachable: sleep inhibit fallback, the settings file chooser, the Realtime portal for the playback host's audio thread, opening URLs), `flatpak-spawn --sandbox`, `--system-talk-name` (Sona does not watch logind's sleep events) and a tray library (MyGo serves the item itself).

**CDM**

- Sona downloads the Widevine CDM into its own data directory, so the manifest grants no `--filesystem` for it. It is never bundled in the Flatpak or patched (`AGENTS.md`, "Hard rules"). Verification: `docs/security-review.md`, "Widevine CDM downloader".
- The CDM host cannot get its own user and network namespace inside Flatpak: Flatpak's seccomp filter refuses `unshare`, `setns`, `mount`, `pivot_root`, `clone(CLONE_NEWUSER)` and `clone3`, with or without `--devel`. `cdmhost` logs `no namespaces for the playback host; starting it without` and uses its fallback: Landlock where the kernel has it plus the seccomp filter that denies inet sockets. Diagnostics shows `NetNS: false` with the reason. The host still makes no network requests.
- **Plan:** restore the network namespace for Flatpak through the Flatpak portal (`flatpak-spawn --sandbox --no-network --watch-bus --sandbox-flag=share-sound --sandbox-expose-path-ro=<cdm dir>`), started by `cdmhost.spawn` when `/.flatpak-info` exists, with today's path as the fallback when the portal is missing. Still to do: report the child's real PID (the portal's is `flatpak-spawn`'s), test a full playback session through it and word the Diagnostics reason for Flatpak.

**Runtime**

- GNOME 51's GStreamer 1.28 has every element Sona uses (`appsrc`, `appsink`, `avdec_aac`, `audioconvert`, `audioresample`, `volume`, `pipewiresink`, `pulsesink`, `autoaudiosink`) and the parsers motion artwork needs; `org.freedesktop.Platform.ffmpeg-full` is not needed.
- GTK 4 (4.14 or later), the Vulkan loader, libepoxy and EGL come from the runtime; the manifest builds nothing but Sona. GTK 4's AT-SPI bridge and MyGo's tray use D-Bus, so no ATK or appindicator library is needed.
- The exported desktop file keeps `MimeType=x-scheme-handler/music;…;itmss;`; `rename-icon: sona` renames the icons to `dev.coredev.Sona`. Settings → General → Open Apple Music links in Sona is not offered inside the sandbox, which can't change the host's default applications.
