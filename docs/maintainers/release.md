# Release checklist

How a release is cut and what to check before merging the release PR: work through "Automated gates" and "Desktop matrix" on the release PR's branch. Automated gates come first; the desktop matrix needs real sessions (GNOME and KDE in VMs, Hyprland on real hardware). Record a run's evidence in the release PR, not here.

## Releasing

A release has Linux packages (.deb, .rpm, Arch, AppImage), a macOS app for Apple silicon (`.dmg`), Windows x64 builds (a per-user installer and a portable `.zip`) and the signed update manifests that macOS and Windows installs update from.

[knope](https://knope.tech) (`knope.toml`) reads the Conventional Commits subjects merged since the last release (PRs are squash-merged, so these are the PR titles) and keeps one release PR on git.coredev.uk, `chore: release X.Y.Z` on the branch `release`, which bumps `VERSION` and `CHANGELOG.md`. `.forgejo/workflows/release.yml` runs it on every push to `main` and opens or updates the PR as bot-cecil (an Authorized Integration, so CI runs on it); the knope CLI is pinned in `.forgejo/actions/knope`. The version is the last `v*` tag's plus the bump.

| PR title type | Changelog section | Bump before 1.0 |
| --- | --- | --- |
| `feat` | Features | minor |
| `fix`, including Renovate's `fix(deps)` | Bug Fixes | patch |
| `perf` | Performance | patch |
| `revert` | Reverts | patch |
| `refactor`, `docs`, `test`, `ci`, `build`, `chore` (Renovate's `chore(deps)`) | hidden | none on their own |
| `type!:` or a `BREAKING CHANGE:` footer | ⚠ BREAKING CHANGES, first | minor |

- Hidden types never open a release PR by themselves: `chore(deps)` waits for the next release; `fix(deps)` (Go modules, which ship in the binary) opens or updates a patch release PR.
- 1.0.0 is a choice, not a bump: write `1.0.0` to `VERSION` on the `release` branch's PR by hand; knope keeps it until the next release.
### Merging a release

1. Run "Automated gates" and "Desktop matrix" against the release PR's head. The release's milestone (`X.Y.Z`) has no other open issue or PR: move what will not make it to the next one.
2. the release PR is pushed as bot-cecil (Forgejo's `bot-cecil` user, [ci-and-secrets.md](ci-and-secrets.md)), so CI and the PR title check run on it. Wait for the required checks ("CI / Go vet and test (-race) (pull_request)", "CI / UI tests (goldens) (pull_request)", "CI / E2E (headless sway) (pull_request)", "PR title / Conventional Commits title (pull_request)", "Secret scan / gitleaks (pull_request)", and "native / macOS" and "native / Windows", which GitHub posts back).
3. Merge it through Clarence (`@bot-clarence merge`, [clarence.md](clarence.md)) with its title unchanged: `release.yml` on git.coredev.uk recognises the merge by it.
4. The Forgejo `Release` run for that merge tags `vX.Y.Z` on the merge commit (`POST /repos/coredev/sona-go/tags`). The push mirror carries the tag to GitHub, where `release.yml` runs on `push: tags`:
   - `plan`: the tag must equal `VERSION` and tag a commit of `main`.
   - `checks`: waits (up to 90 minutes) for the required CI statuses of the tagged commit on git.coredev.uk: the three gathers of the push run and `native / macOS` and `native / Windows`. Red or missing after the wait fails the run.
   - `linux`, `macos`, `windows` (environment `release`, in parallel): each builds and smoke-tests its files with `VERSION` in `main.version`, attests their build provenance and keeps them as the `linux-release`, `macos-release` and `windows-release` run artifacts. `linux` also writes its `SHA256SUMS`.
   - `publish` (environment `release`, with the job's own `GITHUB_TOKEN`): checks the Linux checksums, makes the draft release from the changelog section (`--verify-tag`: the tag exists), signs the update manifests and `release.json`, writes one `SHA256SUMS` over everything and attests it, uploads everything to the draft (`--clobber`) and publishes it as `Sona X.Y.Z`, marked latest. `releases/latest` never returns a draft, so the update notice, AppImageUpdate and the self-updaters only see a release once its files are on it.
5. Check a download: `sha256sum -c SHA256SUMS` and `gh attestation verify sona_X.Y.Z_amd64.deb --repo coredev-uk/sona-go` (any file; the attestation is the build's signed provenance from the workflow's OIDC token).
6. Stable releases only (never an rc): update the AUR `sona-bin` package by hand. Unpack `sona-bin-<v>-aur.tar.gz` (`PKGBUILD`, `.SRCINFO`, the 0BSD `LICENSE`).
   - First time: `git -c init.defaultBranch=master clone ssh://aur@aur.archlinux.org/sona-bin.git` (AUR user `coredev`), copy the three files in, `git add PKGBUILD .SRCINFO LICENSE`, commit, `git push`.
   - Later: copy `PKGBUILD` and `.SRCINFO` over the clone's, commit (`Update to <v>`), push.
   - Both files are generated (`build/linux/arch/update.sh`; never edit by hand). `depends` comes from the `archlinux` override in `build/linux/nfpm/nfpm.yaml`; the optional features are the script's `optdepends`.
7. Nothing to do for Nix: `nix-branch.yml` moves the flake's `nix` branch (`build/linux/nix/pins.json`) to the release once its Arch package matched `SHA256SUMS` and its attestation, and does the same for each nightly rc. If that run failed, dispatch "Nix branch" after fixing the cause.
8. Stable releases only: publish the repository security advisories whose fix the release carries (Security → Advisories, or `gh api -X PATCH repos/coredev-uk/sona-go/security-advisories/<GHSA> -f state=published`), as `SECURITY.md` promises. Check each fix is in the tag (`git log vPREV..vX.Y.Z`) and the patched version reads `X.Y.Z`. Publishing deletes the advisory's private fork. For a finding about a credential, rotate it first.

### When a release build fails

- Transient: "Re-run failed jobs" on that Release run (on GitHub) builds the same tag again. `publish` uploads over what an earlier attempt attached and leaves an already published release alone.
- Needs a code change: delete only the draft (`gh release delete vX.Y.Z --yes`, keeping the tag) and merge the fix on git.coredev.uk; knope takes the `vX.Y.Z` tag as the last release and the fix ships as the next patch release. Never delete or move the tag on GitHub: the mirror would put it back from Forgejo.
- Never revert the merged release PR: `VERSION` and the tag would disagree.

### Dry run

Before merging a release, and after any change to `release.yml`, `release.sh`, `build/darwin`, `build/windows` or the packaging, build the packages without publishing:

```sh
gh workflow run release.yml --ref <branch>
gh run watch
gh run download <run-id> -n linux-release    # also -n macos-release, -n windows-release
```

- The run builds and smoke-tests all three platforms and uploads them as run artifacts (kept 7 days). It never attests, signs or publishes. The branch must be on GitHub (the push mirror carries branches from git.coredev.uk).
- It runs without the `release` environment (which deploys only from `main`), so these builds have no Last.fm or Discord credentials compiled in. `release-secrets.yml` checks that the Proton Pass token and all four items resolve (monthly and on dispatch; [ci-and-secrets.md](ci-and-secrets.md)).
- A dry run has no signing key, so the `release-info` job stands in: it makes a throwaway key (`go tool mygo keygen`), signs a sample release body with `releasesign -release-info`, verifies it with `releasesign -verify -pub-env` and checks with `jq` that the notes were cut at the install-notes marker and lost the version's heading. The run is red if the asset can't be built, signed or verified.
- A prerelease is an rc tag made on git.coredev.uk, not a dispatch: `POST /repos/coredev/sona-go/tags` with `{"tag_name":"v<VERSION>-rc.1","target":"<sha of a commit on main>"}`. The mirror carries it and `release.yml` builds it in the `release` environment, signs the manifests and publishes a GitHub prerelease. Only builds with Settings → Updates → Test versions on update to it. Never create a tag on GitHub: the mirror deletes it at its next sync.

### Nightly rc

- Each night at 03:23 UTC, the schedule of `.forgejo/workflows/ci.yml` on git.coredev.uk runs the full pass (every package under `-race`, `native` waited on). Its last job, `nightly-tag` (`.forgejo/ci/rc-tag.sh`), tags the commit it tested as `v<next>-rc.<n>`; the mirror carries the tag and `release.yml` builds it and publishes a prerelease. A red night tags nothing.
- `<next>` is the open release PR's version (`VERSION` on the `release` branch), else the patch after `VERSION`. `<n>` is one past the highest `v<next>-rc.*` tag, so a nightly is newer than the last rc and older than its release. A hand-made rc takes a free number from the same sequence.
- It tags only when something landed since the last nightly or release: each nightly tags the commit it built, and a night whose commit already has a `v*` tag creates none (a failed night is retried the next).
- Run one now: dispatch `CI` on git.coredev.uk with `only=all` (it tags too on a schedule only: create the rc tag by hand, above). macOS and Windows update to it with Test versions on; Linux takes the files from the prerelease's page.

### Platforms in a release

`release.yml` runs `plan`, `checks` (the CI statuses of the tagged commit on git.coredev.uk) with `linux`, `macos` and `windows` in parallel, then `publish`.

| Job | Runner | Builds | Smoke test in the job |
| --- | --- | --- | --- |
| `linux` | ubuntu-26.04 | the Linux packages (`build/linux/release/release.sh`) | each package on clean Ubuntu, Fedora and Arch containers |
| `macos` | macos-26 | `Sona-<v>-macos-arm64.dmg`, `sona-<v>-darwin-arm64.tar.gz` (`build/darwin/bundle.sh`; the image by `dmg.sh`) | `build/darwin/smoke.sh`: the `.dmg` layout, `--version`, first paint, no video plugin in the bundle, a preview played from the bundle's GStreamer (`avdec_aac`), no `/nix`, `/opt/homebrew` or `/Library/Frameworks` paths, `codesign --verify` |
| `windows` | windows-2025 | `Sona-<v>-windows-x64.zip`, `Sona-<v>-windows-x64-setup.exe`, `sona-<v>-windows-amd64.tar.gz` (`build/windows/package.sh`) | `build/windows/smoke.sh` with GStreamer off `PATH`: layout (shim, GStreamer runtime and plugins, no CDM), the zip's `--version`, first paint and audio stack, two previews to `fakesink`, the update archive's files and `releasesign -check`, silent install (files, `music:`/`itms:` keys) and uninstall (also removes the playback sandbox's AppContainer profile and folder) |
| `release-info` | ubuntu-26.04 | `release.json` for a dry run only, with a throwaway key | `releasesign -verify` with the throwaway key's public half; `jq` checks the notes |
| `publish` | ubuntu-26.04 | `update-darwin-arm64.json`, `update-windows-amd64.json`, `release.json`, `SHA256SUMS` | checks the Linux checksums; `releasesign -verify release.json` against `update.pub`; attests the manifests, `release.json` and `SHA256SUMS` |

#### macOS app

- Plain Go and Xcode's clang against the official GStreamer framework. The version and package hashes are pinned in `build/darwin/gstreamer.sha256` (same 1.28 minor as devenv's); change both together.
- `bundle.sh` copies the framework's libraries and the plugins Sona uses into `Sona.app/Contents/Frameworks/GStreamer` (a plain folder: codesign treats a `.framework` without an Info.plist as malformed), thins them to arm64, rewrites install names to relative paths, signs ad hoc (`codesign --force --deep -s -`, no hardened runtime: the Widevine library must load) and checks nothing points at the build machine.
- The app sets `GST_PLUGIN_SYSTEM_PATH_1_0`, `GST_PLUGIN_SCANNER` and `GST_REGISTRY_1_0` at start (`cmd/sona/bundle_darwin.go`).
- The minimum macOS is `build/darwin/MIN_MACOS` = devenv's `darwinMinVersion` (keep them equal).
- Build one on a Mac:

  ```sh
  build/darwin/install-gstreamer.sh        # sudo, into /Library/Frameworks; or --extract DIR with GSTREAMER_ROOT
  build/darwin/bundle.sh bin/macos
  SONA_SMOKE_TOOLS=1 build/darwin/smoke.sh bin/macos   # builds with it set for the preview check
  ```

  Where Xcode's tools can't link, build inside devenv with `SONA_DEVENV_BUILD=1` (CI never sets it).

#### The `.dmg` window

- `build/darwin/dmg.sh` makes the image: Sona.app and an `Applications` alias on the volume `Sona`, compressed as ULMO (LZMA; macOS 10.15+ opens it), with the Sona icon as the volume's.
- The window is the art in `build/darwin/dmg`: a 640 × 400 pt board (`background.svg`, rendered to `background.png` and `background@2x.png`, joined into one 1x/2x TIFF) with "Drag Sona to Applications" and the first-open line, whose wording matches `.github/release-notes/install.md` and the site's install page (change them together). Finder draws the icons and labels (labels are black in light and dark mode, so the board is light).
- `build/darwin/dmg/settings.py` holds every number (window, icon size and positions, hidden toolbar, sidebar, path bar and status bar). The window height adds the 28 pt title bar.
- Do not hide the app's extension in the image: dmgbuild's `hide_extensions` sets a Finder flag on the bundle root, `codesign --verify --strict` then fails ("detritus not allowed") and Gatekeeper may call the app damaged. `smoke.sh` fails on it.
- dmgbuild writes the `.DS_Store` and the background's alias itself (no Finder, no AppleScript), so CI and a Mac build the same image. It is pinned with its dependencies by version and wheel hash in `build/darwin/dmgbuild.sha256` (`install-dmgbuild.sh` downloads, checks and unpacks into `bin/dmgbuild`; needs Python 3.11+). To move it, change the version and hash together, plus any dependency the new wheel adds. `bundle.sh` runs it before the update archive exists and fails if `Sona.app` hashes differently afterwards.
- Change the art: edit `background.svg`, run `devenv shell -- build/darwin/dmg/render.sh`, commit all three files. Preview: `build/darwin/install-dmgbuild.sh`, then `build/darwin/dmg.sh Sona.app /tmp/Sona.dmg`.
- `smoke.sh` reads the layout back with `dmgcheck.py` (window bounds, icon view and positions, hidden chrome, the background's alias, the TIFF's 1x/2x pictures, the volume icon, exactly Sona.app and the alias, no Finder information on the app) and checks `Sona.app` in the image against `codesign --verify --deep --strict` and the update archive's files. Finder's own look is a manual check ("Platform checks on real machines").

#### Windows build

- Go, the runner's MinGW-w64 gcc, NSIS from Chocolatey (`build/windows/tools.sha256`, `install-tool.sh`) and, from `.github/actions/setup-windows`, the official GStreamer MinGW package (`build/windows/gstreamer.sha256`, same 1.28 minor as macOS and devenv), pkg-config-lite (pinned the same way) and the MSVC-built CDM shim DLL (`build-shim.sh`).
- `package.sh` links `sona.exe` against that GStreamer and puts into every artefact: `sona.exe`, `sona_cdm_shim.dll`, the GStreamer DLLs the executables and kept plugins import (a closure over `objdump -p`, MinGW runtime included), the plugins playback uses in `lib\gstreamer-1.0\` (`required` and `optional` in `package.sh`; audio only, so no video plugin: `smoke.sh` fails if one is), `libexec\gstreamer-1.0\gst-plugin-scanner.exe` and `licenses\`.
- To add a plugin, add it to `package.sh`; a missing `required` one fails the build. At start the app points GStreamer at the bundle (`internal/playback/gstbundle`).
- The Widevine CDM is never in a package: `package.sh` and `smoke.sh` fail on any `widevinecdm*` file.
- `smoke.sh` runs with GStreamer off `PATH` and no `GST_*` variable: `sona.exe` must paint and ready the audio stack, and `smoke-tools\playspike.exe` (built with `SONA_SMOKE_TOOLS=1`) plays two 30-second previews to `fakesink` with no token and no CDM. Motion artwork is Media Foundation's; the windows job of `ci.yml` plays a generated clip through it.
- By hand in Git Bash: `SONA_SMOKE_TOOLS=1 build/windows/package.sh OUTDIR && build/windows/smoke.sh OUTDIR` (what the release job runs). `package.sh` fetches GStreamer and builds the shim unless `GSTREAMER_ROOT`, `PKG_CONFIG_PATH` and `SONA_CDM_SHIM` are set.
- `package.sh` runs `makensis` before the zip and the update archive are written (the archive is what the update key signs), checks the package folder's hash afterwards and moves the installer into `OUTDIR` last.

#### Update archives

- `sona-<v>-darwin-arm64.tar.gz` holds `Sona.app/` alone. `sona-<v>-windows-amd64.tar.gz` holds the install folder's files at top level, every entry named from there.
- MyGo's updater refuses the whole archive at an entry named `./` (what `tar -czf OUT .` writes first). `build/windows/update-archive.sh` makes the archive; `package.sh` and `smoke.sh` run `go run ./cmd/releasesign -check -target windows-amd64 -archive FILE`, and `publish` refuses to sign an archive that fails the same check (`update.CheckArchive`).
- The archives are what the updater installs; the `.dmg`, `.zip` and installer are for people.
- A published archive can only be fixed by uploading a corrected one with its re-signed manifest (the key is the `release` environment's), or by the next release: the signature covers the bytes.

#### Signing the manifests

- `go run ./cmd/releasesign` signs each archive's SHA-256 with the Ed25519 key `SONA_UPDATE_KEY` (public key `internal/update/update.pub`, linked into the macOS and Windows builds): the signature MyGo checks.
- It also writes the hex digest (`sha256`) and a second signature (`statement_signature`) over `sona-update-v1 NUL target NUL version NUL channel NUL hex(sha256)` (`update.Statement`), so version and platform are signed too. The version is the release's (`-version`, the tag without `v`); the channel is `prerelease` when it has a pre-release part.
- Sona refuses a manifest without a valid statement, so every manifest must come from this tool: one signed by an older `releasesign` is not offered to current builds (`update_signature`) until it is re-signed.
- Manifests are signed last, after the archives are uploaded. Without the key a release has no `update-<target>.json` or `release.json`, so installs don't self-update; `publish` refuses to run without it.
- Where the key lives and how to rotate it: [ci-and-secrets.md](ci-and-secrets.md).

#### `release.json`

- Linux's update check, the release notes and What's New read it instead of GitHub's API (anonymous limit: 60 calls an hour per IP address).
- `go run ./cmd/releasesign -release-info -version X -notes changelog.md -out release/release.json` writes `{"version","published","notes","signature"}`, the same for every platform. The notes are the release body cut at the `<!-- sona-install-notes -->` marker with the version's heading removed (`update.ReleaseNotes`). `signature` is an Ed25519 signature by the manifests' key over `sona-release-v1 NUL version NUL channel NUL published NUL hex(sha256(notes))` (`update.ReleaseStatement`).
- `publish` signs it after the manifests, then runs `releasesign -verify release/release.json` against `update.pub`, which fails the job when `SONA_UPDATE_KEY` isn't the key installs carry. It is uploaded with the manifests for releases, nightlies and prereleases alike.
- Sona reads `releases/latest/download/release.json` (with Test versions, the newest tag's; What's New, `releases/download/v<version>/release.json`) and falls back to the API only on a 404.
- A release edited later keeps its signed notes until `releasesign -release-info` is run again over its body and the file uploaded with `--clobber`.

#### The release list

With Test versions Sona finds the newest tag in `https://github.com/coredev-uk/sona-go/releases.atom`, which GitHub's API limit doesn't cover. It reads only the entries' `link rel="alternate"` URLs and takes the highest version; nothing else in the feed is used or trusted.

#### Release notes

- A release's draft holds the section knope wrote to `CHANGELOG.md` under the heading `## <version> (<date>)`, the only form knope knows a release by; without one for the version the run fails; `publish` appends `.github/release-notes/install.md` (first-run steps, verifying downloads) after the `<!-- sona-install-notes -->` line.
- The marker is a contract: Sona shows the notes in a dialog ("What's new", Settings → General), from the update manifest where it updates itself and from the signed `release.json` elsewhere. Both end before the marker (`update.InstallNotesMarker`) and lose the version's heading, so they match.
- A prerelease has no changelog section, so `publish` writes its notes: the "Test build" line, then `go run ./cmd/rcnotes`'s list of changes since the previous prerelease or release (the nearest `v*` tag in the built commit's history, never the tag being built). The same text is the manifests' and `release.json`'s notes.
  - Features, fixes, performance changes, reverts and breaking changes are listed with their `(#N)`, at most 30; docs, CI, tests, build, refactor, chore and style are one count line.
  - The first prerelease of a version lists every change since the previous release; a commit that already has a tag says "No changes".
  - Preview: `go run ./cmd/rcnotes -exclude v<VERSION>-rc.<N>` (reads git only; `-since <tag>` and `-ref <commit>` pick the range).

### Platform checks on real machines

Before merging a release PR, install the release candidate's files:

- **macOS 14+ on Apple silicon**
  - The `.dmg` opens at 640 × 400 on the Sona background in light and dark mode: no toolbar, sidebar, path bar or status bar; icon left, Applications right, level with the arrow; no label cut off.
  - Sona drags to Applications; the first open is blocked, then works through "Open Anyway" or `xattr -dr com.apple.quarantine /Applications/Sona.app`.
  - `music://` and `itms://` open Music.app until Settings → General → Open Apple Music links in Sona → "Make Sona the default" is used (macOS may ask to confirm). Then `open 'music://music.apple.com/us/album/abbey-road/1441164426'`, the Open in Music button on a music.apple.com page and `musics://` and `itmss://` links open Sona, and the row says "Sona opens them".
  - Sign-in works; a preview plays; motion artwork moves; settings, sign-in and the queue survive a restart.
- **Windows 11 x64**
  - The installer runs without administrator rights and makes a Start-menu entry; SmartScreen's "More info" → "Run anyway" works; `music:` and `itms:` links open Sona; the portable zip runs from a writable folder.
  - The uninstaller removes the app, the URL handlers and the sandboxes' AppContainer profiles (`%LOCALAPPDATA%\Packages\sona.cdmhost` and the add-ons' `sona.addon.<id>` folders; `sona.exe --remove-sandbox` is the same step for the zip), and keeps the user's data.
  - A setup run while Sona runs (also from the tray) says "Sona is running" with Retry and Cancel; Retry after quitting goes on. A setup over an install where an update kept a previous version leaves Settings → Diagnostics → Updates with no previous version.
- **Updates (macOS and Windows)**
  - Install rc.N, publish rc.N+1 (tag the next rc on git.coredev.uk), turn Test versions on, see the notice, "Install and restart"; settings, sign-in and the queue survive. A deliberately broken build rolls back.
  - On Windows, do it with a track playing (the host child exits, so no host outlives the swap), then play a song after the restart: the host starts in the AppContainer (the log has `cdmhost: granted the sandbox read access to a folder` if the update's files lacked the entry) and Diagnostics → Updates shows `previous` rc.N.
  - Also make one install fail (hold a file in `lib\` open without delete sharing, e.g. PowerShell's `[IO.File]::Open($path,'Open','Read','None')`): the slip offers "Try again" and "View release", Diagnostics' `installError.detail` names the cause, and playing works again without restarting Sona.
- **Restoring the previous version (macOS and Windows)**
  - After that update, Settings → Diagnostics → Updates → Previous version names rc.N. "Restore…" asks first, then Sona quits and starts rc.N with settings, sign-in and the queue kept.
  - The sidebar does not offer rc.N+1 again, Settings → General still says it is available, and "Check now" brings the notice back. Copy diagnostics shows `lastRollback` with `"manual": true`. Linux and development builds have no row.
  - On Windows restore once within 5 minutes of playing (the log has `ending the playback host: Sona is replacing its files` first), and once with a file in `lib\` held open as above: the restore fails, `sona.exe --version` still says rc.N+1, no `.*.old-*` entry is left and `previous\` is whole, so a retry after closing the file works.

### Repository settings the release needs

- On git.coredev.uk: squash merging, the merge message the PR title. A protected-tag rule on `v*` lets only the Forgejo `Release` and `CI` workflows' job token and admins create tags. The variable `SONA_RELEASE_AUDIENCE` is the audience of bot-cecil's Authorized Integration "sona-go release PR" ([ci-and-secrets.md](ci-and-secrets.md)).
- On GitHub: the `release` environment allows branch `main` and tags `v*`, the refs of the tag push and of the dry run's checks; the `release tags` ruleset keeps `v*` tags immutable, and lets only repository admins and the push mirror's deploy key create them.
- `release.yml` has a `push: tags` trigger and nothing else that starts it but a dispatch (the dry run).

## 1. Automated gates

- [ ] `VERSION` holds the new version (the release PR writes it); nothing else carries it (the build scripts read it).
- [ ] CI is green on the release PR's head (`.forgejo/workflows/ci.yml`: "Go vet and test (-race)", "UI tests (goldens)", "E2E (headless sway)" and, where they run, `native / macOS` and `native / Windows`).
- [ ] Locally in devenv: `go test -race ./internal/playback/...` with the real CDM (found by `cdmtest`; `SONA_CDM_REQUIRE=1` so none skip) and `go run ./cmd/playspike -seek 90`.
- [ ] `bash build/linux/release/release.sh` (devenv `release`) passes: builds .deb, .rpm, Arch package, AppImage + .zsync, the AUR files and SHA256SUMS; smoke-tests the .deb (Ubuntu 24.04), .rpm and AppImage (Fedora 45) and the Arch package through the AUR PKGBUILD (`sona --version`, every library resolves, the GStreamer elements exist, first frame under Xvfb).
- [ ] The dry run ("Dry run") on the release PR's branch passes.
- [ ] After the merge, `release.yml` re-checks the CI statuses, attests and publishes; then the checksum and attestation check and the AUR push ("Releasing", steps 5 and 6).

## 2. Desktop matrix

Install the package for that distro on a clean VM (or a real Hyprland session), sign in and play something.

The VM column says what the desktop VM tests (`tests/vm`, README there) cover on GNOME 50 and KDE Plasma 6.8 (Wayland, plus XWayland). They run for major releases only (about an hour of runner time): locally with `nix-build tests/vm -A all`, or the "VM tests" workflow by hand; never on pull requests. "Manual" rows need a person or a signed-in, playing session; "Part" rows still need the hand check for what the VM can't show.

| # | Check | How | VM |
| --- | --- | --- | --- |
| D1 | Package installs with only its declared dependencies | `.deb` on Ubuntu 24.04 GNOME (`sudo apt install ./sona_*.deb`), `.rpm` on Fedora KDE (`sudo dnf install ./sona-*.rpm`), Arch package or `sona-bin` on Arch, AppImage anywhere. `sona --version` prints the version | Part: the Nix package and the AppImage under `appimage-run`; .deb/.rpm/Arch by `release.sh`'s container smoke tests |
| D2 | Launcher entry and icon | Sona appears in the app grid with its icon; the window groups under it (app id `dev.coredev.Sona`) | Yes |
| D3 | CDM downloaded | Settings → Diagnostics shows the CDM version and Source "Downloaded from Google"; on Linux arm64 the playback area says songs can't play on this computer | No (offline); the VMs check a failed CDM check leaves Sona running |
| D4 | Full-track playback | Play an album track to the end; seek; next/previous; audio on the default PipeWire/Pulse output | Manual |
| D5 | MPRIS in the shell's media widget | GNOME's media card and KDE's media plasmoid show title, artist, artwork and working buttons (on a live station next, previous and seek are greyed). Hyprland: `playerctl -p sona metadata`. Media keys work | Part: one MPRIS name, metadata, `Quit`; GNOME's card shows the track |
| D6 | Notifications | Track-change notification with artwork (Settings → General → Track notifications on); none while the window is focused if that is the setting | Part: the notification client against GNOME's and Plasma's servers |
| D7 | Tray | GNOME needs the AppIndicator extension (without it: no tray, close quits or minimises per setting). KDE: icon and menu entries work. Hyprland: in the bar's tray | Part: item and menu registered and shown; clicking is manual |
| D8 | Single instance across two real launches | Launch from the launcher, then again (launcher and `sona music://music.apple.com/…`): the second exits at once, the first comes forward and opens the link; one window, one `org.mpris.MediaPlayer2.sona` | Yes, except "comes forward and opens the link" |
| D9 | `music://` links | Settings → General → Open Apple Music links in Sona → "Make Sona the default" (needs the installed desktop file), then a `music://` / `itms://` link in a browser opens Sona | Manual |
| D10 | Wayland scaling | Native Wayland at 100 %, 150 % and 200 %: sharp text and artwork, layout fits; move between monitors of different scales | Part: 200 % on GNOME, 200 % and 150 % on Plasma; mixed scales manual |
| D11 | X11 session | GNOME on Xorg / Plasma X11 (or `GDK_BACKEND=x11`): window, playback, MPRIS, tray, single instance work | Part: XWayland on both; playback manual |
| D12 | Secrets | Token stored in GNOME Keyring / KWallet (Settings shows Secret Service); sign out removes it; restart stays signed in | Manual |
| D13 | Sleep inhibit | While playing the session does not suspend on idle (`systemd-inhibit --list` shows Sona); paused, it does | Manual |
| D14 | Restart persistence | Quit and relaunch: signed in, library from cache before any network, last route and queue restored per settings | Part: the saved queue is restored |
| D15 | Uninstall | Removing the package leaves no launcher entry; user data stays in XDG dirs | Manual |
| D16 | Sign-in flows | Native sign-in with 2FA; loopback and token-paste fallbacks reachable | Manual |
| D17 | Large-library sync | A large library syncs fully; lists scroll smoothly; restart shows it from cache | Manual |
| D18 | Queue, stations, live radio | Queue add/reorder/remove; a song station and a live radio station play and advance | Manual |
| D19 | AppArmor profile on Ubuntu | On Ubuntu 24.04 (`kernel.apparmor_restrict_unprivileged_userns=1`), after `sudo apt install ./sona_*.deb`: `sudo aa-status` lists `sona` and Settings → Diagnostics → Host sandbox says "Sandboxed". `apt remove sona` unloads it, `apt purge sona` deletes `/etc/apparmor.d/sona`. The AppImage shows "Not fully sandboxed" with the sockets sentence | Manual (the VM tests are NixOS) |
