# CI workflows

What each GitHub Actions workflow does, the CI image, and the rules for changing workflows. The threat model and the secrets are in `ci-and-secrets.md`.

## What runs when

**The five-minute rule: a commit's CI finishes in three to five minutes of wall time, from the push to the last per-commit job.**

- The jobs that run on every commit are sized to it: no check job (lint legs, static, scan) takes more than about two and a half minutes warm; the test shards about three and a half.
- A job that grows past it is split (more matrix legs or shards; `shard.sh` packs by `timings.txt`), not accepted. A step that is only worth its time now and then runs for the changes that need it.
- Windows and macOS runners are outside the budget (they run only when their files change), but a new step there still has to earn its minutes.
- Measure a CI change against the warm run of a recent push to main, and put what it did to the slowest job in the PR.

`.github/ci/changes.sh` (the `changes` job) reads the files of the pull request, or of the push's range, and decides. Its table-driven test, `.github/ci/changes_test.sh`, runs first in the same job and locally with `bash .github/ci/changes_test.sh`.

| Change | Runs |
|---|---|
| Every commit (push to main, pull request) that is not docs-only | The check: build, lint and type-check for Linux, Windows and macOS (cross-compiled and linted on Linux runners), gofumpt, `mygo vet`, the catalogue check, path case, `govulncheck` (not on a push to main) |
| Shared code (anything not platform-specific, not docs-only) | + the Linux tests: core and playback under `-race`, the UI shards, the goldens, the end-to-end smoke |
| Linux files: `*_linux.go` and `*_unix.go` (and their `_test`, `_amd64`, `.c`, `.h` forms), a `//go:build` naming only linux or unix, `build/linux/**`, `e2e/**`, `.github/actions/setup-linux/**` | + the Linux tests |
| Windows files: `*_windows.go`, a `//go:build` naming only windows, `build/windows/**`, the CDM shim (`internal/playback/widevine/shim.cc`, `shim.h` and the CDM headers), `.github/actions/setup-windows/**` | + the Windows job (and only then) |
| macOS files: `*_darwin.go`, a `//go:build` naming only darwin, `build/darwin/**`, `.github/actions/setup-macos/**` and `setup-macos-gstreamer` | + the macOS job (and only then) |
| `.github/workflows/ci.yml`, `go.mod`, `go.sum`, `build/ci/**` (the CI image), `devenv.*`, `justfile`, `.github/ci/changes*.sh` | Everything |
| Docs only (`docs/**`, `site/**`, `*.md`) | Nothing heavy: the required checks still report, as skipped |
| The nightly, a release (`workflow_call` with `linux-only`; `release.yml` builds the Mac and Windows), a dispatch (`only=all`; `pr` is the same without the full UI race pass; `macos` and `windows` run that job alone; `uiprobe`, `orca`: that job alone) | Everything |

- A change that touches several kinds runs the union.
- A file the script can't place is shared code: a path unknown to it, a `//go:build` with only negated operating systems (`!windows`), a deleted file with no platform in its name.
- A file list the API can't give (a force-push, more than about 2900 files) runs everything.
- The compile and lint of the other platforms are in the check on every commit, so a shared change can't break the Windows or macOS build unseen. Their tests and runtime checks run only for their own files, in the nightly and on dispatch: a shared change that breaks only the Mac's tests is caught by the nightly.
- A `//go:build` that builds on Linux as well as elsewhere (most of the playback engine: `linux || (cgo && (darwin || windows))`) is shared code and runs the Linux tests only. A `_unix` file runs the Linux tests; the macOS type-check and lint cover its Mac build.
- A new kind of file goes into `changes.sh` with a case in `changes_test.sh`.

## CI workflows

`.github/workflows/`. What each does:

| Workflow | When | What |
|---|---|---|
| `ci.yml` | Push to main, pull requests, nightly; dispatch | The jobs in the next table; `changes.sh` decides what runs |
| `windows-playback.yml` | Weekly, dispatch; from main, `live` environment | playspike on windows-2025 plays a full track privately through the CDM host child to `fakesink`; its last line says whether Apple licensed the host. A failing weekly run opens an issue |
| `native.yml` | Dispatch only (Forgejo's CI sends it; by hand with a `sha`) | The macOS and Windows jobs of `ci.yml` (`macos-build`, `macos-test`, `windows`) for one commit, on GitHub-hosted runners, then `report-macos` and `report-windows` post `native / macOS` and `native / Windows` back to the commit on git.coredev.uk with the `native` environment's `FORGEJO_TOKEN` (the bot-github user's, write on `coredev/sona-go` only; none, and so no report, by hand). Until Forgejo's CI replaces `ci.yml`, `ci.yml` keeps its own copies of these jobs |
| `build-deps.yml` | Push to main changing `build/windows/gstreamer.sha256` or `build/darwin/gstreamer.sha256`; dispatch | Mirrors the pinned GStreamer packages as assets of the `build-deps` prerelease (never "latest", no `v*` tag). A Windows and a macOS job restore them from the setup actions' cache entry, fall back to gstreamer.freedesktop.org, check each against its pin and upload it. `build/gstreamer-fetch.sh` downloads from the mirror first. After bumping GStreamer, let this run on main before a release, or dispatch it |
| `images.yml` | `build/ci/**` or `go.mod` change (pull requests of this repository too), weekly, dispatch | Builds the CI image (below) |
| `golden-update.yml`, `nix-vendor-hash.yml`, `nix-branch.yml` | See `ci-and-secrets.md` | Commit as the bot-cecil App: golden updates, the Nix `vendorHash` of `build/linux/nix/package.nix`, the flake's `nix` branch |
| `cache-prune.yml` | After each CI run on main (`workflow_run`) | Prunes caches ("Caches"); checks out and runs nothing from the repository |
| `pr-title.yml` | Pull requests | Conventional Commits title |
| `issue-labels.yml` | Issues | The issue forms' `platform/*` and `area/*` labels (`cmd/issuelabels`) |
| `live.yml` | Weekly | Apple Music contract tests, private mode |
| `fuzz.yml` | Sundays 04:41 UTC, dispatch with `fuzztime` | Every Go fuzz target, one job per target ("Fuzzing") |
| `release-please.yml`, `release.yml` | See `release.md` | The release PR and tag; builds, smoke-tests, attests and publishes the three platforms (nightly rc, dry run, prerelease) |
| `release-secrets.yml` | Monthly, dispatch | Checks the release secrets resolve |
| `zizmor.yml` | Pull requests changing `.github/` | zizmor's security audit of the workflows and actions; the findings it accepts are in `.github/zizmor.yml`, each with its reason |
| `renovate.yaml` | Schedule | Dependency updates |

### `ci.yml` jobs

| Job | Runs for | What |
|---|---|---|
| "Lint (host)", "Lint (tags)", "Lint (cross)", "Lint (static)" | Every commit not docs-only | `check`'s list (below) |
| "Vulnerability scan" | Every commit not docs-only, except a push to main | `govulncheck` (below) |
| Linux tests | Shared code and Linux files | Pools packed by `.github/ci/shard.sh` from `timings.txt`: core, playback, and the UI split into `ui-race` (`ui/store`, `ui/kit`, `ui/lyricsync`, which start goroutines) and `ui` (page and app packages), in three shards. A pull request and a push to main run `-race` on core, playback and `ui-race`, none on `ui`, so Clarence's check of a merge commit is the check its PR passed. The nightly, a release and `only=all` run every `ui` package under `-race` in four shards with a 20-minute limit (others keep 10), the nightly with `-count=1` so the test cache can't hide what changed outside the code. A release or nightly build skips its checks only when the nightly's full pass already passed on that commit |
| "Go vet and test (-race)", "UI tests (goldens)", "E2E (headless sway)" | Every commit | The required checks, which keep their names: the first gathers the lint legs, the scan, core and playback; the second the UI shards; the third is the end-to-end smoke in headless sway. A gathering job passes when what it gathers was skipped |
| "macOS build, vet, core and playback tests", "macOS build and test" | A change touching the Mac, the nightly, dispatch | Production build, `go vet`, core and playback tests with the real CDM and Seatbelt. The second gathers the first and reports on every commit. The UI shards run only in the nightly and on dispatch with `-timeout 25m` a package (`TEST_FLAGS`; `site/src/content/docs/contributing/test-reference.md`, "Timing in tests"). GitHub runs at most five macOS jobs at a time across the account, so one job leaves room for the rest |
| "Windows build" | A change touching Windows, the nightly, dispatch | windows-2025: GStreamer and the MSVC-built CDM shim DLL from `.github/actions/setup-windows`, `go vet` with cgo, `sona.exe`, `playspike.exe`, two previews to `fakesink` with no secret (rerun up to four times on status 75, "the network failed"), the motion artwork tests (`internal/ui/media`: a generated H.264 clip through Media Foundation that must become Ready and loop; a skipped one fails the step), the Discord pipe tests (`internal/discord`, including a server owned by another user) and the CDM tests |

**The CI image.** The Linux lint, scan, core, UI and end-to-end jobs (and the dispatch-only probe and Orca walk) run in `ghcr.io/coredev-uk/sona-ci` (`build/ci/Containerfile`: Ubuntu 26.04, GTK, GStreamer, sway, AT-SPI, PipeWire, Node.js (a JavaScript action runs on the container's own `node` where the runner is Forgejo's) and fonts, Go and gotestsum at `go.mod`'s versions, golangci-lint per `build/ci/golangci-lint.sha256`; amd64 and arm64). The system libraries the UI goldens depend on change only when the image is rebuilt. The playback job stays on the bare runner: it lifts the host's user-namespace restriction.

- `images.yml` builds it; `build/ci/tag.sh` names the tag from the Containerfile, the Go and gotestsum versions and the two checksum files. The CI job "CI image" waits for a pull request's build.
- Only a run on main writes that tag and attests the manifest's build provenance. It also moves `ghcr.io/coredev-uk/sona-ci:main` to the manifest, which only warms the CI nodes' image stores: no job runs from it. A pull request (or a branch dispatch) writes `pr-<tag>`, which only pull request runs read.
- `build/ci/find-image.sh` takes `<tag>` for a pull request run (else `pr-<tag>`); for every other run (main, nightly, release) only a `<tag>` whose provenance says `images.yml` built it on `refs/heads/main` (`gh attestation verify`). An image without the attestation is rebuilt by the next main run of `images.yml`. A run pins the digest it finds and keys Go's caches by it.
- The Linux release build image (`build/linux/release/Containerfile`) is not published: `release.sh` builds it in the release job (about three minutes).
- Rebuild by hand: `podman build $(build/ci/tag.sh args) -f build/ci/Containerfile build/ci`.
- Base images are named by digest (`FROM` lines of the CI and release images). Renovate keeps the digests current weekly and never moves a tag; the release image's digest PR is labelled `verdict/review` because only a release dry run builds it. By hand: `docker buildx imagetools inspect <image>:<tag> --format '{{.Manifest.Digest}}'` into the `FROM` line. `release.sh` refuses a `FROM` line without a digest.

**The static checks in CI.** The "Lint" jobs (four legs: `host`, `tags`, `cross`, `static`) run `check`'s list (`justfile`; `devenv shell -- check`): a change to one is a change to the other, and each names the other in a comment. A failing command fails its leg and so the required "Go vet and test (-race)".

- There is no separate `go vet` for the covered builds: golangci-lint's `govet` linter, with defaults (no `.golangci.yml`), runs the analyzers `go vet` runs (same 35 as Go 1.27's `go tool vet help`, plus `inline`). **A golangci-lint bump re-checks this:** compare `go tool vet help` with `defaultAnalyzers` in `pkg/golinters/govet/govet.go` and add a `.golangci.yml` enabling the missing analyzers if they differ. The macOS and Windows jobs still run `go vet` with cgo on, which no cgo-off lint covers.
- *gofumpt* is a `tool` of `go.mod` (`go tool gofumpt`): a machine, `check`, `fmt` and CI run one version. `build/gofumpt.sh` holds the file list (every tracked Go file but `internal/db/dbq`).
- *golangci-lint* is not in `go.mod` (large dependency tree; its maintainers advise against `go tool`). The CI image has the release binary, checked against `build/ci/golangci-lint.sha256`; that version is the one devenv's pinned nixpkgs ships. **The two pins move together:** a nixpkgs bump that moves golangci-lint changes that file in the same PR (`docs/maintainers/repository.md`, "Pinned inputs"). Renovate moves neither.
- The legs lint the whole tree on every run, once for each of six builds, because a package lints only in the build that compiles it: `golangci-lint run ./...` (host and e2e in `host`), `--build-tags dev,sqlite_fts5`, `--build-tags probe,sqlite_fts5` and `--build-tags e2e,sqlite_fts5` (`tags`), and `GOOS=windows GOARCH=amd64` and `GOOS=darwin GOARCH=arm64`, both `CGO_ENABLED=0` (`cross`; MyGo is pure Go there). They are steps of one job, sharing golangci-lint's and Go's build caches. A new build tag or platform seam goes into this list, `check` and the job.
- The tree has no findings in any of the six, so a new one fails the job whatever lines it touches. Fix it; a `//nolint` needs its reason on the same line.
- `go tool mygo vet internal/ui` and `go run ./cmd/i18ntool extract -check` need nothing the image lacks.

## Forgejo

`.forgejo/workflows/` is Sona's CI on git.coredev.uk, run by the home cluster's runner; GitHub ignores the directory. Forgejo runs `.github/workflows` until `.forgejo/workflows` exists, so what is there replaces GitHub's copies at the cutover. The runner's labels for this repository: `sona-ci` (an unprivileged pod, 3Gi requested and 6Gi limit, 4 CPUs), `sona-ci-vm` (a Kata VM, privileged inside it, uid 1000: playback only) and `ubuntu-latest`; `nix` for the Nix jobs.

| Workflow | What |
|---|---|
| `ci.yml` | Push to main, pull requests, the nightly (`schedule`) and dispatch. The jobs: `changes` (`changes.sh`, the same script), `image` (`.forgejo/ci/find-image.sh`: the image of this commit on ghcr, waiting for GitHub's `images.yml`), `check` (the lint legs, the checks and `govulncheck` as steps of one job), `test` (core, race), `playback` (`sona-ci-vm`), `ui` (the UI shards of `changes.sh`, dealt into two jobs, four on the nightly), `e2e` (and, on a push to main, the UI probe), `native` (dispatches `native.yml` when macOS or Windows files changed, and always on the nightly), the required checks `go` ("Go vet and test (-race)") and `ui-gate` ("UI tests (goldens)"), and on the nightly `nightly-tag`, which tags the commit `v<next>-rc.<n>` (`.forgejo/ci/rc-tag.sh`) when every job passed |
| `release.yml` | knope keeps the release PR open (opened as bot-cecil); merging it tags `v<VERSION>` here |
| `golden-update.yml`, `nix-vendor-hash.yml`, `nix-branch.yml` | As on GitHub, committing as bot-cecil through Authorized Integrations; `nix-branch.yml` reads the GitHub releases and runs on its schedule and on dispatch |
| `pr-title.yml`, `issue-labels.yml`, `secret-scan.yml`, `fuzz.yml` | As on GitHub |

- Jobs on `sona-ci` and `sona-ci-vm` run in `container: image: <ghcr ref>@<digest>` from `image`; `setup-linux` and `setup-cdm` are GitHub's composite actions, used as they are (`.forgejo/actions/finish-tests` replaces `finish-tests`, whose artifact action does not work against Forgejo).
- No `permissions:`, `environment:` or `workflow_run`. The job token writes commit statuses on pull requests of this repository too, and secrets reach those runs; a fork's pull request gets neither.
- The `native` job needs the repository secret `NATIVE_DISPATCH_TOKEN` (the scripts read it as `GITHUB_DISPATCH_TOKEN`; Forgejo refuses secret names starting with `GITHUB_`) (fine-grained, Actions read and write on `coredev-uk/sona-go` only; without it the statuses read `warning`) and the push mirror to have carried the commit to GitHub. A cancelled run cancels the GitHub run it started.
- Secrets and variables of the Forgejo repository: `NATIVE_DISPATCH_TOKEN`, `MIRROR_READ_TOKEN` (read only: attestations and releases; optional for `find-image.sh`), and the variables `SONA_RELEASE_AUDIENCE`, `SONA_VENDORHASH_AUDIENCE`, `SONA_GOLDEN_AUDIENCE` and `SONA_NIXBRANCH_AUDIENCE`: the audiences of bot-cecil's Authorized Integrations "sona-go release PR", "sona-go vendorHash", "sona-go golden update" and "sona-go nix branch" (`forgejo admin user create-authorized-integration --username bot-cecil --issuer urn:forgejo:authorized-integrations:actions`, claim rules on `repository`, `event_name`, `ref` or `actor`, and `workflow_ref` of the workflow file, `--scope write:repository --repo coredev/sona-go`).

## Vulnerability scan

The "Vulnerability scan" job runs `go tool govulncheck -show verbose -tags sqlite_fts5 ./...`. The tool is a `tool` of `go.mod`, so Renovate moves it like any module.

- A vulnerability the code can **reach** (govulncheck's symbol-level result, including the standard library of the Go release `go.mod` names) fails the job, and so the required "Go vet and test (-race)". One in a package or module the code never calls is listed and doesn't fail it.
- It runs on pull requests, the nightly, a release and a dispatch, **not on a push to main**: the scan reads a database that changes daily, and an advisory published after a PR passed would otherwise fail the merge and have Clarence revert a change that did nothing wrong. A new advisory turns the next PR, the nightly and the next release red until fixed.
- The fix is the release the finding names: a Go bump (`go.mod`, the CI and release images' Go, the Go archive hashes, `build/linux/nix/go.nix`) or a module bump. There is no allowlist; a finding that can't be fixed yet is stated in the PR, not muted.
- It scans the host build only; the Windows and macOS-only files are type-checked by the lint jobs, not scanned.
- Run it locally: `devenv shell -- go tool govulncheck -show verbose -tags sqlite_fts5 ./...`. A finding in Sona's own not-yet-public code is the only one to handle through a private security advisory; one in the standard library or a dependency is already public (pkg.go.dev/vuln) and is fixed in a PR.

## Fuzzing

`ci.yml` runs every fuzz target's seed corpus (`testdata/fuzz/<Target>`) as ordinary tests in the test shards. `fuzz.yml` is the search (what the targets assert: `site/src/content/docs/contributing/test-reference.md`, "Fuzzing").

| | |
|---|---|
| When | Weekly (Sundays 04:41 UTC) and on dispatch (`fuzztime`, default `2m`). Never on a pull request: a change to a parser is already tested through its seeds |
| How | The `targets` job runs `.github/ci/fuzz-targets.sh`, which finds Go files with a `func Fuzz…`, lists each package's targets with `go test -list '^Fuzz'` and prints the matrix. The `fuzz` job is one row per target (`fail-fast: false`, 30 minutes): its seeds, then `go test -run '^$' -fuzz '^<Target>$' -fuzztime 2m <package>`. A new target needs no workflow change |
| Where | The bare runner (`ubuntu-26.04`), pure Go (`CGO_ENABLED=0`, no system packages, no Go cache). A package that needs cgo, or whose targets a build tag hides, fails the `targets` job rather than being skipped: give a cgo-only test in a fuzzed package a `cgo` constraint, as `internal/diag/diag_linux_test.go` does |
| Permissions | `contents: read` and nothing else, at the workflow and on each job; no secret, no environment, no checkout credentials; the dispatch input reaches the script only through `env:` |
| A finding | `go test` fails, the job is red, and `Collect the crashers` copies the untracked files under `testdata/fuzz` into the artifact `fuzz-crashers-<package>-<target>` (14 days; `gh run download <run> -n fuzz-crashers-<id>`). No issue is opened and `report-failure.sh` is not used: a crasher a hostile server can reach is a vulnerability, reported through a private advisory (`SECURITY.md`) before the input is committed with its fix. Anyone who can read the repository's Actions can read the log and artifact, so look at a red run the day it fails |
| Not stored | Go's fuzz cache is not saved between runs: each week starts from the seeds, so a run is reproducible from the repository alone |

## Caches

A per-commit job is only as fast as its caches are warm, and the repository's Actions cache holds 10 GB, evicting the least recently used entry above it.

- **One cache per kind of job**, named by its `flavor` (`lint-host`, `lint-tags`, `lint-cross`, `lint-static`, `vuln`, `e2e`, `race-core-1`, `race-playback`, `ui-<pool>-<index>of<count>-<race|norace>`, `mac-…`, `go-windows`), holding `~/.cache/go-build` and `~/go/pkg/mod`; the lint legs add golangci-lint's analysis cache. A cache is never shared between kinds.
- **Prefix fallback.** The key ends with the go.mod hash, the date and the run ID (`go-<flavor>-<OS>-<arch>-<image>-<go.mod hash>-<YYYYMMDD>-<run>`), so an exact hit never happens and every restore is the newest entry of a prefix: same image and go.mod, then same image with another go.mod, and, for jobs that run no tests (`across-images: true`: the lint legs and the scan), another image too. A job that runs tests never restores across a CI or runner image: the image's Pango and fonts decide what a cached test pass means. Pull requests restore main's caches this way.
- **Only main saves, at most once a day** (`period: day`). A run on `refs/heads/main` saves when what it restored is not from today (or from nothing, or another go.mod or image). A pull request or a branch dispatch saves nothing, so no cache is written under a `refs/pull` or branch scope. The nightly's four extra full-race UI shards save once a week (`period: week`): they are 1 GB each and nothing else restores them.
- **`cache-prune.yml`** keeps the newest entry of each kind (Go's, the `.deb`s', the GStreamer installers', CodeQL's) after every push to main and removes what nothing can restore: a pull request's caches of those kinds and the older `.deb`, GStreamer-installer and CodeQL entries.
- **When the cap thrashes** (a cold run takes about twice as long): `gh cache list --limit 100 --sort size`. Split what is big (a UI shard is a package list: `shard.sh`) or save it less often (`period`) before adding a kind.
- A release, the nightly and a prerelease restore no Go cache and save none; only a dry run has one (`release-dry-…`).

## What a release build downloads

Every tool is fixed to a version and a checksum in the repository before it runs: linuxdeploy and its plugins (`build/linux/appimage-tools.sha256`), NSIS and pkg-config-lite (`build/windows/tools.sha256`), dmgbuild and its two dependencies (`build/darwin/dmgbuild.sha256`), GStreamer (`build/*/gstreamer.sha256`) and the Go toolchain of both images (`ARG GO_SHA256` in the release Containerfile, `build/ci/go.sha256`; a Go bump changes version and hash together). Renovate cannot compute a hash, so a bump is a PR that a release dry run (Actions → Release → Run workflow, no prerelease) checks.

## Rules for workflow changes

- Trigger pull requests with `pull_request`, never `pull_request_target` or `workflow_run`. The two `workflow_run` triggers react to CI on main only: `cache-prune.yml` to its pushes, running no repository code, and `release.yml` to its scheduled run of this repository (the plan job's `if`), building the commit that run tested.
- Start from `permissions: contents: read` and widen per job only where needed.
- Pin every action to a full commit SHA with the version in a comment (`uses: actions/checkout@<sha> # v7.0.1`); Renovate keeps pins current.
- `persist-credentials: false` on every checkout that doesn't push.
- Pass expressions to scripts through `env:`, never inline in `run:`.
- Secrets live in environments that only `main` (and release tags) deploy to, or, for a job that must run on a pull request's ref, that require a reviewer's approval, so no pull request run reads them unattended (`docs/maintainers/ci-and-secrets.md`).
- Run `actionlint` on changed workflows. zizmor runs on the pull request; to accept a finding, add an ignore with its reason to `.github/zizmor.yml` (`nix run nixpkgs#zizmor -- --offline --min-severity medium .` runs it locally).
- The test jobs run `.github/ci/test.sh` (gotestsum: a failing test is rerun twice; one that passes on a rerun passes the job and is listed in the job summary as flaky), then `.github/ci/skips.sh` (the `finish-tests` action), which fails the job on any skipped test that `.github/ci/skips-linux.txt` (or `skips-darwin.txt`) does not name. A skip means a missing prerequisite or a test nobody runs: add a test that can't run on a platform to the list with its reason; fix anything else in the job's setup.
- Go's caches are restored by the key they were saved under (the CI image's digest, or the runner image's version on the bare runner, is part of the Linux key, so an image update never serves a cached pass), and `test.sh` leaves out `-artifacts` so unchanged packages report `(cached)`.
