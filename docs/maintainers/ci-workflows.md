# CI workflows

What each GitHub Actions workflow does, the CI image, and the rules for changing workflows. The threat model and the secrets are in `ci-and-secrets.md`.

## What runs when, and the five-minute budget

**The rule: a commit's CI finishes in three to five minutes of wall time, from the push to the last per-commit job.** The jobs that run on every commit are sized to it: none of the check's jobs (lint legs, static, scan) takes more than about two and a half minutes warm, the test shards about three and a half. A job that grows past it is split (more matrix legs, more shards; `shard.sh` packs by `timings.txt`), not accepted; a step that is only worth its time now and then runs for the changes that need it. What a Windows or macOS runner does is outside the budget (they only run when their files change), but a new step there still has to earn its minutes. Measure a change to CI against the warm run of a recent push to main, and write down what it did to the slowest job.

`.github/ci/changes.sh` (the `changes` job; its table-driven test, `.github/ci/changes_test.sh`, runs before it in the same job, and runs locally with `bash .github/ci/changes_test.sh`) reads the files of the pull request, or of the push's range, and decides:

| Change | Runs |
|---|---|
| Every commit (push to main, pull request) that is not docs-only | The check: build, lint and type-check for Linux, Windows and macOS (cross-compiled and linted on Linux runners), gofumpt, `mygo vet`, the catalogue check, path case, `govulncheck` (not on a push to main) |
| Shared code (anything not platform-specific, not docs-only) | + the Linux tests: core and playback under `-race`, the UI shards, the goldens, the end-to-end smoke |
| Linux files: `*_linux.go` and `*_unix.go` (and their `_test`, `_amd64`, `.c`, `.h` forms), a `//go:build` naming only linux or unix, `build/linux/**`, `e2e/**`, `.github/actions/setup-linux/**` | + the Linux tests |
| Windows files: `*_windows.go`, a `//go:build` naming only windows, `build/windows/**`, the CDM shim (`internal/playback/widevine/shim.cc`, `shim.h` and the CDM headers) and `.github/actions/setup-windows/**` | + the Windows job (and only then) |
| macOS files: `*_darwin.go`, a `//go:build` naming only darwin, `build/darwin/**`, `.github/actions/setup-macos/**` and `setup-macos-gstreamer` | + the macOS job (and only then) |
| `.github/workflows/ci.yml`, `go.mod`, `go.sum`, `build/ci/**` (the CI image), `devenv.*`, `justfile`, `.github/ci/changes*.sh` | Everything |
| Docs only (`docs/**`, `site/**`, `*.md`) | Nothing heavy: the required checks still report, as skipped |
| The nightly, a release (`workflow_call` with `linux-only`; the Mac and Windows are built by `release.yml`), a dispatch (`only=all`; `pr` is the same without the full UI race pass; `macos` and `windows` run that job alone; `uiprobe`, `orca`: that job alone) | Everything |

A change that touches several kinds runs the union. A file the script can't place (a path unknown to it, a `//go:build` with only negated operating systems such as `!windows`, a file that was deleted and has no platform in its name) is shared code. A file list the API can't give (a force-push, more than about 2900 files) runs everything. The compile and lint of the other platforms are in the check on every commit, so a shared change can't break the Windows or macOS build unseen, but their tests and runtime checks run only for their own files, in the nightly and on dispatch: a shared change that breaks only the Mac's tests is caught by the nightly. A `_unix` file runs the Linux tests (as the table says); the macOS type-check and lint cover its build for the Mac.

A `//go:build` that builds on Linux as well as elsewhere is shared code too, so it runs the Linux tests only: most of the playback engine is `linux || (cgo && (darwin || windows))`, and the Linux tests cover it. Only a file that does not build on Linux runs the Windows or macOS job.

Where a change adds a kind of file, add it to `changes.sh` and a case to `changes_test.sh`.

## Workflows

`.github/workflows/`: `ci.yml` (every push to main, every pull request and a
nightly schedule; what runs for a change is decided by `.github/ci/changes.sh`, below):

- *The check*, on every commit that is not docs-only, in parallel jobs: "Lint (host)", "Lint (tags)", "Lint (cross)" and "Lint (static)" (what `check` runs: `golangci-lint` on the whole tree in six builds, whose `govet` linter is `go vet`'s analyzer set; the macOS type-check; path case; `mygo vet internal/ui`; the catalogue check; gofumpt) and "Vulnerability scan" (`govulncheck`; not on a push to main).
- *The Linux tests*, for shared code and Linux files: pools that `.github/ci/shard.sh` packs by measured time (`timings.txt`): core, playback, and the native UI's, split into `ui-race` (`ui/store`, `ui/kit`, `ui/lyricsync`, which start goroutines) and `ui` (the page and app packages), in three shards. A pull request and a push to main run `-race` on core, playback and `ui-race` and none on `ui`, a couple of minutes a job, so Clarence's check of each merge commit is the same check its pull request passed. The nightly, a release (`release.yml`'s call) and a dispatch with `only=all` also run every `ui` package under `-race`, in four shards with a 20-minute limit each (every other shard keeps 10), which is too slow for every merge (the nightly with `-count=1`, so the test cache can't hide what changed outside the code). A release or nightly build skips its checks only when the nightly's full pass already passed on that commit.
- *The required checks* keep their names: "Go vet and test (-race)" gathers the lint legs, the vulnerability scan, core and playback; "UI tests (goldens)" the UI shards; "E2E (headless sway)" is the end-to-end smoke in headless sway. Each reports on every commit: a gathering job passes when what it gathers was skipped, and a skipped job counts as passed.
- *macOS*, only when a change touches the Mac (below), in the nightly and on dispatch: "macOS build, vet, core and playback tests" (production build, go vet, core and playback tests with the real CDM and Seatbelt); "macOS build and test" gathers it and reports on every commit, passing when the job was skipped. The macOS UI shards run only in the nightly and on dispatch, with `-timeout 25m` a package (`TEST_FLAGS`: `go test`'s 10 minutes is a hang guard a UI package under `-race` on a shared runner can pass, site/src/content/docs/contributing/test-reference.md, "Timing in tests"); the UI tests run on Linux whenever shared code changes. GitHub runs at most five macOS jobs at a time across all of the account's repositories, so one job leaves room for the rest.
- *Windows*, only when a change touches Windows (below), in the nightly and on dispatch: "Windows build" (windows-2025: the official GStreamer packages and the MSVC-built CDM shim DLL from `.github/actions/setup-windows`, `go vet` with cgo, `sona.exe`, `playspike.exe`, two preview songs played to `fakesink` with no secret (the step runs again, up to four attempts, when `playspike -preview` exits with status 75, "the network failed"; any other failure fails it), the motion artwork tests (`internal/ui/media`: a generated H.264 clip played through Media Foundation by MyGo's `ui/video`, which must become Ready and loop, with the open and loop-point timings in the log; a skipped one fails the step), the Discord pipe tests (`internal/discord` over named pipes, including one whose server is another user's), the CDM tests))
`windows-playback.yml` (weekly and on dispatch, from main, `live` environment: playspike on windows-2025 plays a full track privately through the CDM host child to `fakesink`; its last line says whether Apple licensed the host; a failing weekly run opens an issue),
`build-deps.yml` (on a push to main that changes `build/windows/gstreamer.sha256` or `build/darwin/gstreamer.sha256`, and on dispatch: mirrors the pinned GStreamer packages as assets of the `build-deps` prerelease, which never becomes "latest" and has no v* tag. A Windows and a macOS job restore them from the setup actions' Actions cache entry, falling back to gstreamer.freedesktop.org on a miss, check each against its pin, and upload it. `build/gstreamer-fetch.sh` downloads from the mirror first and falls back to upstream. GitHub serves the 1 GB Windows installer in seconds and keeps it. freedesktop.org is slow and behind a bot check, and has timed a release out; the cache drops an entry 7 days after its last use, sooner near the 10 GB cap. After bumping GStreamer, let this run on main before a release, or dispatch it),
`images.yml` (builds the CI image, below),
`golden-update.yml`, `nix-vendor-hash.yml` ("Nix vendorHash": builds the Go
modules of `build/linux/nix/package.nix` on pushes to main and on pull requests
that touch `go.mod`, `go.sum`, the flake or the package) and `nix-branch.yml`
(the flake's `nix` branch) commit as the bot-cecil App; how they work is
maintainer documentation (`docs/maintainers/ci-and-secrets.md`),
`cache-prune.yml` (after each CI run on main: keeps the newest cache of each
kind (Go's, the `.deb`s', the GStreamer installers', CodeQL's) and deletes the
rest and every pull request's cache of those kinds, so the 10 GB cap never
evicts what matters; a `workflow_run` job that checks out and runs nothing
from the repository),
`pr-title.yml` (Conventional Commits title),
`issue-labels.yml` (the issue forms' `platform/*` and `area/*` labels, with
`cmd/issuelabels`),
`live.yml` (weekly Apple Music contract tests, private mode),
`fuzz.yml` (weekly, Sundays 04:41 UTC, and on dispatch with a `fuzztime`: every Go fuzz target of the repository, one job
per target, `go test -fuzz` for two minutes each, below),
`release-please.yml` (the release PR and tag), `release.yml`
(builds, smoke-tests, attests and publishes the Linux, macOS and Windows
releases; nightly, the rc of main as a prerelease; dispatch = dry run, a
prerelease with `-f prerelease=rc.1`, or the nightly now with `-f nightly=true`),
`release-secrets.yml` (maintainers: checks the release secrets resolve),
`renovate.yaml` (dependency updates; maintained with Renovate).

**The CI image.** The Linux lint, vulnerability scan, core, UI and end-to-end jobs (and
the dispatch-only probe and Orca walk) run
in `ghcr.io/coredev-uk/sona-ci` (`build/ci/Containerfile`: Ubuntu 26.04, the
GTK, GStreamer, sway, AT-SPI, PipeWire and font packages, Go and gotestsum at
`go.mod`'s versions, golangci-lint at the version of `build/ci/golangci-lint.sha256`; amd64 and arm64), so they start with the toolchain ready
and the system libraries, which the UI goldens depend on, change only when the
image is rebuilt. `images.yml` builds it when `build/ci/**` or `go.mod`
changes (on a pull request of this repository too: the CI job named "CI image"
waits for it), weekly and on dispatch; `build/ci/tag.sh` names the tag from the
Containerfile, the Go and gotestsum versions and the two checksum files. Only a run on main writes that
tag, and it attests the manifest's build provenance; a pull request (or a
dispatch from a branch) writes `pr-<tag>`, which only pull request runs read.
`build/ci/find-image.sh` takes `<tag>` for a pull request run (else `pr-<tag>`)
and, for every other run (main, the nightly, a release), only a `<tag>` whose
provenance says `images.yml` built it on `refs/heads/main`
(`gh attestation verify`); an image that predates the attestation is rebuilt by
the next main run of `images.yml`. A run pins the digest it finds
and keys Go's caches by it. The Linux release build image
(`build/linux/release/Containerfile`) is not published at all: `release.sh`
builds it in the release job (about three minutes). Each kind of job (a lint leg, e2e, one shard of a test pool with or without `-race`) has its own Go cache; see "Caches". The playback job stays on the bare runner (it
lifts the user-namespace restriction of the host). To rebuild it by hand:
`podman build $(build/ci/tag.sh args) -f build/ci/Containerfile build/ci`.

Base images are named by digest: the CI image's and the release image's
`FROM` lines and the Flatpak workflow's `container:` image carry
`@sha256:…`, so a rebuild starts from the bytes the file names. Renovate
(`dockerfile` and `github-actions` managers) keeps those digests current once
a week and never moves a tag; the release image's digest pull request is
labelled `verdict/review`, because only a release dry run builds it. To move
one by hand, put the new digest of the same tag in the `FROM` line
(`docker buildx imagetools inspect <image>:<tag> --format '{{.Manifest.Digest}}'`).
`release.sh` pulls the digest the Containerfile's `FROM` line names and refuses
a line without one.

**The static checks in CI.** The "Lint" jobs (a matrix of four legs, `host`, `tags`, `cross` and `static`, side by side) run `check`'s list (`justfile`; `devenv shell -- check`): a change to one is a change to the other, and each names the other in a comment. A failing `check` command fails its leg, and so the required "Go vet and test (-race)" check. There is no separate `go vet` for the builds the lint covers: golangci-lint's `govet` linter, with golangci-lint's defaults (there is no `.golangci.yml`), runs the analyzers `go vet` runs (checked for golangci-lint 2.15 against `go tool vet help` of Go 1.27: the same 35 analyzers, plus `inline`, which reports calls of functions marked `//go:fix inline` and has no findings here). **A golangci-lint bump re-checks this**: compare `go tool vet help` with `defaultAnalyzers` in `pkg/golinters/govet/govet.go` of the new version, and add a `.golangci.yml` that enables `govet` with the missing analyzers if they differ. The macOS and Windows jobs still run `go vet` with cgo on, which no cgo-off lint covers. Three of the commands need a note:

- *gofumpt* is a `tool` of `go.mod` (`go tool gofumpt`), so a machine, `check`, `fmt` and CI run one version, and Renovate moves it like any module. `build/gofumpt.sh` holds the file list (every tracked Go file but `internal/db/dbq`) for all three; the step prints the files it would change.
- *golangci-lint* is not in `go.mod` (its dependency tree is large, and its maintainers advise against `go tool`). The CI image has the release binary, checked against `build/ci/golangci-lint.sha256` before it is unpacked, like the Go archive; the version in that file is the one devenv's pinned nixpkgs ships (`devenv shell -- golangci-lint --version`). **The two pins move together:** a nixpkgs bump that moves golangci-lint changes that file in the same pull request (`docs/maintainers/repository.md`, "Pinned inputs"). Renovate moves neither: it cannot compute a hash. The legs lint the whole tree on every run (a pull request, a push to main, the nightly and a release), as `check` does, once for each of six builds (host and e2e in `host`, dev and probe in `tags`, Windows and macOS in `cross`), because a package lints only in the build that compiles it and a finding in Windows-only, macOS-only or tag-gated code shows only there: `golangci-lint run ./...` for the host, `--build-tags dev,sqlite_fts5`, `--build-tags probe,sqlite_fts5` and `--build-tags e2e,sqlite_fts5`, and `GOOS=windows GOARCH=amd64` and `GOOS=darwin GOARCH=arm64`, both with `CGO_ENABLED=0` as the type-checks (no cross C compiler; MyGo is pure Go there). They are separate steps of the one job, so they share golangci-lint's cache and the Go build cache: a build compiles only what differs from the ones before it. A new build tag or platform seam goes into this list, in `check` and in the job. The tree has no findings in any of the six, so a new one fails the job whatever lines it touches; fix it, and don't add a `//nolint` without its reason on the same line.
- *`go tool mygo vet internal/ui` and `go run ./cmd/i18ntool extract -check`* need nothing the image lacks: the first is a `tool` of `go.mod`, the second is pure Go.

**Vulnerability scan.** The "Vulnerability scan" job runs `go tool govulncheck -show verbose -tags sqlite_fts5 ./...`. The tool is a `tool` of `go.mod`, so Renovate moves it like any module. The policy:

- A vulnerability the code can **reach** (govulncheck's symbol-level result, including the standard library of the Go release `go.mod` names) fails the job, and so the required "Go vet and test (-race)" check, which gathers it. One in an imported package or required module that the code never calls is listed (`-show verbose`) and doesn't fail it.
- It runs on pull requests, the nightly, a release (through `release.yml`'s call) and a dispatch, but **not on a push to main**: the scan reads a database that changes daily, and an advisory published after a pull request passed would otherwise fail the merge and have Clarence revert a change that did nothing wrong. A new advisory therefore turns the next pull request, the nightly and the next release red until it is fixed.
- The fix is the release the finding names: a Go release bump (`go.mod`, the CI and release images' Go, the Go archive hashes, `build/linux/nix/go.nix`) or a module bump. There is no allowlist; a finding that can't be fixed yet is stated in the pull request, not muted.
- It scans the host build (`-tags sqlite_fts5`); the Windows and macOS-only files are type-checked by the lint jobs but not scanned.
- Run it locally with `devenv shell -- go tool govulncheck -show verbose -tags sqlite_fts5 ./...`. The CI log of a public repository shows the findings and their call stacks, so nothing here is private: a finding in Sona's own code that is not yet public is the only one to handle through a private security advisory; one in the standard library or a dependency is already public (pkg.go.dev/vuln), and is fixed in a pull request.

**Fuzzing.** `ci.yml` runs every fuzz target's seed corpus (`testdata/fuzz/<Target>`) as ordinary tests, in the test shards. `fuzz.yml` is the search (what the targets are and assert: `site/src/content/docs/contributing/test-reference.md`, "Fuzzing"):

- **When.** Weekly (Sundays 04:41 UTC) and on dispatch (`fuzztime`, default `2m`). Never on a pull request: a run costs two minutes of runner time for every target, plus its build, and a change to a parser is already tested through its seeds.
- **How.** The `targets` job runs `.github/ci/fuzz-targets.sh`, which finds the Go files with a `func Fuzz…`, lists each package's targets with `go test -list '^Fuzz'` and prints the job matrix; the `fuzz` job is one matrix row per target (`fail-fast: false`, 30 minutes), which runs the target's seeds and then `go test -run '^$' -fuzz '^<Target>$' -fuzztime 2m <package>`. A new target needs no change to the workflow. A package whose test binary does not build without cgo, or whose targets the default build does not list (a build tag), fails the `targets` job rather than being skipped: give a cgo-only test in a fuzzed package a `cgo` constraint, as `internal/diag/diag_linux_test.go` has.
- **Where.** The bare runner (`ubuntu-26.04`), pure Go (`CGO_ENABLED=0`, no system packages, no Go cache: the packages build in a minute), as `live.yml` does. A package that needs cgo fails the listing, and the fix is in the package, not a heavier job.
- **Permissions.** `contents: read` and nothing else, at the workflow and on each job; no secret is read, no environment is used, the checkout keeps no credentials and the dispatch input reaches the script only through `env:`.
- **A finding.** `go test` fails, the job is red, and the `Collect the crashers` step copies the untracked files under `testdata/fuzz` into the artifact `fuzz-crashers-<package>-<target>` (14 days). No issue is opened and `report-failure.sh` is not used: a crasher that a hostile server can reach is a vulnerability, which is reported through a private advisory (`SECURITY.md`) before the input is committed with its fix. The run's log and the artifact are readable by anyone who can read the repository's Actions, so look at a red run the day it fails. Download the artifact with `gh run download <run> -n fuzz-crashers-<id>`.
- **Not stored.** Go's fuzz cache (the inputs that only found new coverage) is not saved between runs: each week starts from the seeds, which keeps a run reproducible from the repository alone.

**Caches.** A per-commit job is only as fast as its caches are warm, and the repository's Actions cache holds 10 GB, evicting the least recently used entry above it (measured 2026-12: the vet job's cache was evicted, and a push ran it cold in eleven minutes instead of four and a half). What keeps them warm:

- *One cache per kind of job*, named by its `flavor` (`lint-host`, `lint-tags`, `lint-cross`, `lint-static`, `vuln`, `e2e`, `race-core-1`, `race-playback`, `ui-<pool>-<index>of<count>-<race|norace>`, `mac-…`, `go-windows`), holding `~/.cache/go-build` and `~/go/pkg/mod`; the lint legs add golangci-lint's analysis cache, so a leg lints what changed. A cache is never shared between kinds, so a restore carries no other kind's objects.
- *Prefix fallback.* The key ends with the go.mod hash, the date and the run ID (`go-<flavor>-<OS>-<arch>-<image>-<go.mod hash>-<YYYYMMDD>-<run>`), so an exact hit never happens and every restore is the newest entry of a prefix: the same image and go.mod, then the same image with another go.mod (Go rebuilds what changed), and, for the jobs that run no tests (`across-images: true`: the lint legs and the scan), another image too. A job that runs tests never restores across a CI image or runner image: the image's Pango and fonts decide what a cached test pass means. Pull requests restore main's caches this way.
- *Only main saves, and at most once a day (`period: day`).* A run on `refs/heads/main` saves when what it restored is not from today (or from nothing, or from another go.mod or image): the key's date tells. A pull request, or a dispatch from a branch, saves nothing, so no cache is ever written under a `refs/pull` or branch scope. The saves that were 40 seconds on the critical path of every push now happen once a day per kind (the first push of the day pays it). The nightly's four extra full-race UI shards save once a week (`period: week`): they are 1 GB each and nothing else restores them.
- *`cache-prune.yml`* keeps the newest entry of each kind after every push to main, and removes entries nothing can restore: a pull request's caches of Go, apt, GStreamer and CodeQL, and the older CodeQL, `.deb` and GStreamer-installer entries of a kind.
- *The sizes* are the lever when the cap thrashes again: `gh cache list --limit 100 --sort size`. Split what is big (a UI shard is a package list: `shard.sh`), or save it less often (`period`), before adding a kind.

**What a release build downloads.** Every tool is fixed to a version and a
checksum in the repository before it runs: linuxdeploy and its plugins
(`build/linux/appimage-tools.sha256`), NSIS and pkg-config-lite
(`build/windows/tools.sha256`), dmgbuild and its two dependencies
(`build/darwin/dmgbuild.sha256`), GStreamer (`build/*/gstreamer.sha256`), and the
Go toolchain of both images (`ARG GO_SHA256` in the release Containerfile,
`build/ci/go.sha256` for the CI image; a Go bump changes the version and the
hash together). Renovate does not move these: it cannot compute a hash, and a
bump is a pull request that a release dry run (Actions → Release → Run
workflow, no prerelease) checks. A release, the nightly and a prerelease
restore no Go cache and save none; only a dry run has one (`release-dry-…`).

Rules for workflow changes: trigger pull requests with `pull_request`, never
`pull_request_target` or `workflow_run` (`cache-prune.yml` is the one
`workflow_run`: it reacts to pushes to main only and runs no repository code); start from `permissions: contents:
read` and widen per job only where needed; pin every action to a full commit
SHA with the version in a comment (`uses: actions/checkout@<sha> # v7.0.1`;
Renovate keeps pins current); `persist-credentials: false` on every checkout
that doesn't push; pass expressions to scripts through `env:`, never inline
in `run:`; the secrets are in environments that only `main` (and release
tags) deploy to, or, for a job that must run on a pull request's ref, that
require a reviewer's approval, so no pull request run can read them unattended
(`docs/maintainers/ci-and-secrets.md`). Run `actionlint` on changed
workflows. The test jobs run `.github/ci/test.sh` (gotestsum: a failing test
is rerun twice; one that passes on a rerun passes the job and is listed in the
job summary as flaky) and then `.github/ci/skips.sh` (the `finish-tests`
action, which also keeps the results), which fails the job on
any skipped test that `.github/ci/skips-linux.txt` (or `skips-darwin.txt`)
does not name: a skip means a missing prerequisite or a test nobody runs, so a
test that cannot run on a platform is added to the list with its reason, and
anything else is fixed in the job's setup. Go's caches are restored by the key
they were saved under (the CI image's digest, or the runner image's version on
the bare runner, is part of the Linux key, so an image update never serves a
cached pass), and `test.sh` leaves out
`-artifacts` so unchanged packages report `(cached)`.
