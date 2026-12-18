# CI workflows

What each workflow does (Sona's CI runs on git.coredev.uk; GitHub keeps the macOS and Windows runners, the nightly playback tests, the release and the Pages site), the devenv shell CI runs in, and the rules for changing workflows. The threat model and the secrets are in `ci-and-secrets.md`.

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
| Shared code (anything not platform-specific, not docs-only) | + the Linux tests: core under `-race`, the UI shards, the goldens, the end-to-end smoke |
| Linux files: `*_linux.go` and `*_unix.go` (and their `_test`, `_amd64`, `.c`, `.h` forms), a `//go:build` naming only linux or unix, `build/linux/**`, `e2e/**`, `.github/actions/setup-linux/**` | + the Linux tests |
| Windows files: `*_windows.go`, a `//go:build` naming only windows, `build/windows/**`, the CDM shim (`internal/playback/widevine/shim.cc`, `shim.h` and the CDM headers), `.github/actions/setup-windows/**` | + the Windows job on GitHub (and only then) |
| macOS files: `*_darwin.go`, a `//go:build` naming only darwin, `build/darwin/**`, `.github/actions/setup-macos/**` and `setup-macos-gstreamer` | + the macOS job on GitHub (and only then) |
| `.forgejo/workflows/ci.yml`, `.forgejo/actions/devenv/**`, `go.mod`, `go.sum`, `devenv.*`, `justfile`, `.github/ci/changes*.sh` | Everything |
| A pull request whose only files are `go.mod`, `go.sum` and the vendorHash (`build/linux/nix/package.nix`) | Everything but the race passes: core without `-race`, no `ui-race` shard. The merge's push to main runs them, and Clarence checks that push |
| Renovate's pull request that moves `go.sum` without the vendorHash | Nothing: "Go vet and test (-race)" and "UI tests (goldens)" fail as held back until `nix-vendor-hash.yml` commits the hash, whose push runs CI again. If the vendorHash check passes without a commit (the hash didn't move), re-run CI |
| Docs only (`docs/**`, `site/**`, `*.md`) | Nothing heavy: the required checks still report, as skipped |
| The nightly, a dispatch (`only=all`; `pr` is the same without the full UI race pass; `macos` and `windows` run that job alone; `uiprobe`, `orca`: that job alone) | Everything |

- A change that touches several kinds runs the union.
- A file the script can't place is shared code: a path unknown to it, a `//go:build` with only negated operating systems (`!windows`), a deleted file with no platform in its name.
- A file list the API can't give (a force-push, more than about 2900 files) runs everything.
- The compile and lint of the other platforms are in the check on every commit, so a shared change can't break the Windows or macOS build unseen. Their tests and runtime checks run only for their own files, in the nightly and on dispatch: a shared change that breaks only the Mac's tests is caught by the nightly.
- A `//go:build` that builds on Linux as well as elsewhere (most of the playback engine: `linux || (cgo && (darwin || windows))`) is shared code and runs the Linux tests only. A `_unix` file runs the Linux tests; the macOS type-check and lint cover its Mac build.
- A new kind of file goes into `changes.sh` with a case in `changes_test.sh`.

## GitHub workflows

`.github/workflows/`: what stays on GitHub. Everything else is on Forgejo ("Forgejo", below).

| Workflow | When | What |
|---|---|---|
| `native.yml` | Dispatch only (Forgejo's CI sends it; by hand with a `sha`) | The macOS and Windows jobs (`macos-build`, `macos-test`, `windows`) for one commit, on GitHub-hosted runners, then `report-macos` and `report-windows` post `native / macOS` and `native / Windows` back to the commit on git.coredev.uk with the `native` environment's `FORGEJO_TOKEN` (the bot-github user's, write on `coredev/sona-go` only; none, and so no report, by hand) |
| `rerun-native.yml` | After a `native` run completes | Re-runs the jobs of a `native` run that GitHub cancelled for want of a runner (macOS arm64 capacity), with `gh run rerun --failed`, up to the third attempt. `native.yml`'s report jobs post `pending` for such a run and `failure` when the third attempt is still cancelled, so Forgejo never reads a capacity cancel as a failure. A run cancelled as a whole (by Forgejo's cancel or a newer dispatch for the commit) is left alone |
| `windows-playback.yml` | Weekly, dispatch; from main, `live` environment | playspike on windows-2025 plays a full track privately through the CDM host child to `fakesink`; its last line says whether Apple licensed the host. A failing weekly run opens an issue |
| `playback.yml` | Nightly (04:47 UTC), dispatch | The playback packages under `-race` (`shard.sh`'s `playback` pool: the CDM, the CDM host's and add-ons' sandboxes, diagnostics, the native and GStreamer engines, `ui/media`) with the real CDM, unprivileged user namespaces (AppArmor's restriction lifted by `sysctl`) and a PipeWire daemon, which the cluster's unprivileged pods don't give. A failing scheduled run opens, or comments on, an issue; no merge waits for it |
| `build-deps.yml` | Push to main changing `build/windows/gstreamer.sha256` or `build/darwin/gstreamer.sha256`; dispatch | Mirrors the pinned GStreamer packages as assets of the `build-deps` prerelease (never "latest", no `v*` tag). A Windows and a macOS job restore them from the setup actions' cache entry, fall back to gstreamer.freedesktop.org, check each against its pin and upload it. `build/gstreamer-fetch.sh` downloads from the mirror first. After bumping GStreamer, let this run on main before a release, or dispatch it |
| `release.yml` | A `v*` tag the push mirror carries from git.coredev.uk; dispatch (dry run). See `release.md` | Waits for the tagged commit's CI statuses on Forgejo; builds, smoke-tests, attests and publishes the three platforms (release, rc), or only builds them (dry run) |
| `release-secrets.yml` | Monthly, dispatch | Checks the release secrets resolve |
| `live.yml` | Weekly | Apple Music contract tests, private mode |
| `pages.yml` | Push to main and pull requests changing `site/**` | Builds the site; publishes it from main |
| `vm-tests.yml` | Dispatch | The GNOME and Plasma VM tests |
| `zizmor.yml` | Pull requests changing `.github/` | zizmor's security audit of the workflows and actions; the findings it accepts are in `.github/zizmor.yml`, each with its reason |

### `ci.yml` jobs

`.forgejo/workflows/ci.yml`. The job names are the commit statuses' (`CI / <name> (<event>)`).

| Job | Runs for | What |
|---|---|---|
| "Check" | Every commit not docs-only | `check`'s list (below): the four lint legs and `govulncheck` as steps of one job, sharing one Go and golangci-lint cache. `govulncheck` is not run on a push to main |
| Linux tests | Shared code and Linux files | Pools packed by `.github/ci/shard.sh` from `timings.txt`: core ("Race tests, core") and the UI split into `ui-race` (`ui/store`, `ui/kit`, `ui/lyricsync`, which start goroutines) and `ui` (page and app packages), dealt into two "UI shards" jobs. The playback pool runs nightly on GitHub (`playback.yml`). A pull request and a push to main run `-race` on core and `ui-race`, none on `ui`, so Clarence's check of a merge commit is the check its PR passed; a pull request that only moves dependencies runs none of them (above), and its merge's push all of them. The nightly and `only=all` run every `ui` package under `-race` in four jobs with a 20-minute limit (others keep 10), the nightly with `-count=1` so the test cache can't hide what changed outside the code |
| "Go vet and test (-race)", "UI tests (goldens)", "E2E (headless sway)" | Every commit | The required checks, which keep their names: the first gathers `check` and core; the second the UI shards; the third is the end-to-end smoke in headless sway (and, on a push to main, the UI probe). A gathering job passes when what it gathers was skipped |
| "Native (macOS, Windows)" | A change touching the Mac or Windows, the nightly, dispatch | Dispatches `native.yml`, which reports `native / macOS` and `native / Windows` on the commit (required by branch protection; written as passed here when not needed). macOS: production build, `go vet`, core and playback tests with the real CDM and Seatbelt; the UI shards only in the nightly and on dispatch with `-timeout 25m` a package (`TEST_FLAGS`; `site/src/content/docs/contributing/test-reference.md`, "Timing in tests"). GitHub runs at most five macOS jobs at a time across the account, so one job leaves room for the rest. Windows (windows-2025): GStreamer and the MSVC-built CDM shim DLL from `.github/actions/setup-windows`, `go vet` with cgo, `sona.exe`, `playspike.exe`, two previews to `fakesink` with no secret (rerun up to four times on status 75, "the network failed"), the motion artwork tests (`internal/ui/media`: a generated H.264 clip through Media Foundation that must become Ready and loop; a skipped one fails the step), the Discord pipe tests (`internal/discord`, including a server owned by another user) and the CDM tests |

**The devenv shell.** The Linux lint, scan, core, UI and end-to-end jobs run on the cluster's `ubuntu-latest-large` lane in the project's devenv shell: Go, golangci-lint, GTK, Pango, GStreamer, sway, AT-SPI and D-Bus come from `devenv.lock` (`devenv.nix`), so the system libraries the UI goldens depend on change only when the lock does. Nix is the node's (home-ops `docs/forgejo.md`, Runners: a nix-daemon per node, its store kept between jobs). `.forgejo/actions/devenv` sets a job up:

- It builds the devenv CLI of `devenv.yaml`'s nixpkgs pin and realises the shell, rooting both in the node's CI cache (`/cache/coredev/sona-go/nix/`), so the daemon's garbage collection keeps them for the next job on that node.
- It limits fontconfig to the pin's DejaVu fonts (`FONTCONFIG_FILE`, nixpkgs' `makeFontsConf`), so the goldens don't follow the runner image's fonts.
- Go's caches live in the CI cache ("Caches", below) and Go is the shell's (`GOTOOLCHAIN=local`).
- Each later step runs in the shell: `defaults.run.shell: devenv --no-tui shell bash -- --noprofile --norc -eo pipefail {0}` (about 0.2 s a step once the shell is realised; the first job on a node after a lock change builds or fetches it, about three minutes).
- The Linux release build image (`build/linux/release/Containerfile`) is not published: `release.sh` builds it in the release job (about three minutes). Its base image is named by digest; Renovate keeps the digest current weekly and never moves a tag, and its PR is labelled `verdict/review` because only a release dry run builds it. By hand: `docker buildx imagetools inspect <image>:<tag> --format '{{.Manifest.Digest}}'` into the `FROM` line. `release.sh` refuses a `FROM` line without a digest.

**The static checks in CI.** The "Check" job (four legs as steps: `host`, `tags`, `cross`, `static`) runs `check`'s list (`justfile`; `devenv shell -- check`): a change to one is a change to the other, and each names the other in a comment. A failing command fails the job and so the required "Go vet and test (-race)".

- There is no separate `go vet` for the covered builds: golangci-lint's `govet` linter, with defaults (no `.golangci.yml`), runs the analyzers `go vet` runs (same 35 as Go 1.27's `go tool vet help`, plus `inline`). **A golangci-lint bump re-checks this:** compare `go tool vet help` with `defaultAnalyzers` in `pkg/golinters/govet/govet.go` and add a `.golangci.yml` enabling the missing analyzers if they differ. The macOS and Windows jobs still run `go vet` with cgo on, which no cgo-off lint covers.
- *gofumpt* is a `tool` of `go.mod` (`go tool gofumpt`): a machine, `check`, `fmt` and CI run one version. `build/gofumpt.sh` holds the file list (every tracked Go file but `internal/db/dbq`).
- *golangci-lint* is not in `go.mod` (large dependency tree; its maintainers advise against `go tool`). CI runs devenv's, from the pinned nixpkgs; a nixpkgs bump moves it (`docs/maintainers/repository.md`, "Pinned inputs"). Renovate doesn't.
- The legs lint the whole tree on every run, once for each of six builds, because a package lints only in the build that compiles it: `golangci-lint run ./...` (host and e2e in `host`), `--build-tags dev,sqlite_fts5`, `--build-tags probe,sqlite_fts5` and `--build-tags e2e,sqlite_fts5` (`tags`), and `GOOS=windows GOARCH=amd64` and `GOOS=darwin GOARCH=arm64`, both `CGO_ENABLED=0` (`cross`; MyGo is pure Go there). They are steps of one job, sharing golangci-lint's and Go's build caches. A new build tag or platform seam goes into this list, `check` and the job.
- The tree has no findings in any of the six, so a new one fails the job whatever lines it touches. Fix it; a `//nolint` needs its reason on the same line.
- `go tool mygo vet internal/ui` and `go run ./cmd/i18ntool extract -check` need nothing the shell lacks.

## Forgejo

`.forgejo/workflows/` is Sona's CI on git.coredev.uk, run by the home cluster's runner; GitHub ignores the directory. Forgejo runs `.github/workflows` only while `.forgejo/workflows` doesn't exist, so keep the directory. The runner's labels: `ubuntu-latest-large` (an unprivileged pod, 2 CPUs and 3Gi booked, 6 CPUs and 8Gi limit, preferring the high-CPU node) for the Linux build and test jobs and the Nix jobs, and `ubuntu-latest` for the rest (home-ops `docs/forgejo.md`, Runners).

| Workflow | What |
|---|---|
| `ci.yml` | Push to main, pull requests, the nightly (`schedule`) and dispatch. The jobs: `changes` (`changes.sh`, the same script), `check` (the lint legs, the checks and `govulncheck` as steps of one job), `test` (core, race), `ui` (the UI shards of `changes.sh`, dealt into two jobs, four on the nightly), `e2e` (and, on a push to main, the UI probe), `native` (dispatches `native.yml` when macOS or Windows files changed, and always on the nightly), the required checks `go` ("Go vet and test (-race)") and `ui-gate` ("UI tests (goldens)"), and on the nightly `nightly-tag`, which tags the commit `v<next>-rc.<n>` (`.forgejo/ci/rc-tag.sh`) when every job passed |
| `release.yml` | knope keeps the release PR open (opened as bot-cecil); merging it tags `v<VERSION>` here |
| `golden-update.yml`, `nix-vendor-hash.yml`, `nix-branch.yml` | As on GitHub, committing as bot-cecil through Authorized Integrations; `nix-branch.yml` reads the GitHub releases and runs on its schedule and on dispatch |
| `pr-title.yml`, `issue-labels.yml`, `secret-scan.yml`, `fuzz.yml` | As on GitHub |

- The Linux jobs set up with `.forgejo/actions/devenv` ("The devenv shell", above). `.forgejo/actions/finish-tests` replaces GitHub's `finish-tests`, whose artifact action does not work against Forgejo.
- The runner reports a job's outputs only when the job succeeded: a dependant of a failed job reads `needs.<job>.result` but every `needs.<job>.outputs.*` is empty. A job that has to hand something over on a failure succeeds and says so in an output, and a later job (the required check, with `if: always()`) fails (`nix-vendor-hash.yml`: `build`, `check`, `fix`).
- No `permissions:`, `environment:` or `workflow_run`. The job token writes commit statuses on pull requests of this repository too, and secrets reach those runs; a fork's pull request gets neither.
- The `native` job needs the repository secret `NATIVE_DISPATCH_TOKEN` (the scripts read it as `GITHUB_DISPATCH_TOKEN`; Forgejo refuses secret names starting with `GITHUB_`) (fine-grained, Actions read and write on `coredev-uk/sona-go` only; without it the statuses read `warning`) and the push mirror to have carried the commit to GitHub. A cancelled run cancels the GitHub run it started.
- Secrets and variables of the Forgejo repository: `NATIVE_DISPATCH_TOKEN`, `MIRROR_READ_TOKEN` (read only: releases), and the variables `SONA_RELEASE_AUDIENCE`, `SONA_VENDORHASH_AUDIENCE`, `SONA_GOLDEN_AUDIENCE` and `SONA_NIXBRANCH_AUDIENCE`: the audiences of bot-cecil's Authorized Integrations "sona-go release PR", "sona-go vendorHash", "sona-go golden update" and "sona-go nix branch" (`forgejo admin user create-authorized-integration --username bot-cecil --issuer urn:forgejo:authorized-integrations:actions`, claim rules on `repository`, `event_name`, `ref` or `actor`, and `workflow_ref` of the workflow file, `--scope write:repository --repo coredev/sona-go`).

## Vulnerability scan

The "Vulnerability scan" job runs `go tool govulncheck -show verbose -tags sqlite_fts5 ./...`. The tool is a `tool` of `go.mod`, so Renovate moves it like any module.

- A vulnerability the code can **reach** (govulncheck's symbol-level result, including the standard library of the Go release `go.mod` names) fails the job, and so the required "Go vet and test (-race)". One in a package or module the code never calls is listed and doesn't fail it.
- It runs on pull requests, the nightly, a release and a dispatch, **not on a push to main**: the scan reads a database that changes daily, and an advisory published after a PR passed would otherwise fail the merge and have Clarence revert a change that did nothing wrong. A new advisory turns the next PR, the nightly and the next release red until fixed.
- The fix is the release the finding names: a Go bump (`go.mod`, the release image's Go, the Go archive hashes, `build/linux/nix/go.nix`) or a module bump. There is no allowlist; a finding that can't be fixed yet is stated in the PR, not muted.
- It scans the host build only; the Windows and macOS-only files are type-checked by the lint jobs, not scanned.
- Run it locally: `devenv shell -- go tool govulncheck -show verbose -tags sqlite_fts5 ./...`. A finding in Sona's own not-yet-public code is the only one to handle through a private security advisory; one in the standard library or a dependency is already public (pkg.go.dev/vuln) and is fixed in a PR.

## Fuzzing

`ci.yml` runs every fuzz target's seed corpus (`testdata/fuzz/<Target>`) as ordinary tests in the test shards. `fuzz.yml` is the search (what the targets assert: `site/src/content/docs/contributing/test-reference.md`, "Fuzzing").

| | |
|---|---|
| When | Weekly (Sundays 04:41 UTC) and on dispatch (`fuzztime`, default `2m`). Never on a pull request: a change to a parser is already tested through its seeds |
| How | The `targets` job runs `.github/ci/fuzz-targets.sh`, which finds Go files with a `func Fuzz…`, lists each package's targets with `go test -list '^Fuzz'` and prints the matrix. The `fuzz` job is one row per target (`fail-fast: false`, 30 minutes): its seeds, then `go test -run '^$' -fuzz '^<Target>$' -fuzztime 2m <package>`. A new target needs no workflow change |
| Where | The plain `ubuntu-latest` lane, pure Go (`CGO_ENABLED=0`, no system packages, no Go cache). A package that needs cgo, or whose targets a build tag hides, fails the `targets` job rather than being skipped: give a cgo-only test in a fuzzed package a `cgo` constraint, as `internal/diag/diag_linux_test.go` does |
| Permissions | No secret, no environment, no checkout credentials (Forgejo ignores `permissions:`); the dispatch input reaches the script only through `env:` |
| A finding | `go test` fails, the job is red, and `Collect the crashers` copies the untracked files under `testdata/fuzz` into the artifact `fuzz-crashers-<package>-<target>` (14 days, from the run's page on git.coredev.uk). No issue is opened and `report-failure.sh` is not used: a crasher a hostile server can reach is a vulnerability, reported through a private advisory (`SECURITY.md`) before the input is committed with its fix. Anyone who can read the repository's Actions can read the log and artifact, so look at a red run the day it fails |
| Not stored | Go's fuzz cache is not saved between runs: each week starts from the seeds, so a run is reproducible from the repository alone |

## Caches

A per-commit job is only as fast as its caches are warm.

**The Forgejo jobs keep Go's caches on the node**, in the CI cache (home-ops `docs/forgejo.md`, Runners: `/cache/coredev/sona-go/`, through [coredev/actions](https://git.coredev.uk/coredev/actions) `cache`'s `go` preset). `GOCACHE`, `GOMODCACHE` and `GOLANGCI_LINT_CACHE` point there and are written in place: nothing is restored or saved, and every job of the repository on that node, pull requests and main alike, shares them. Unpacking a restored cache wrote 8-10 GB to the node's system disk in every job. The build cache is one directory per `devenv.lock` (a cached test pass holds only for the Pango and fonts it ran with); one no job has used for a week is removed, and Go trims entries itself. The module and golangci-lint caches are shared across locks. Each node has its own, so the first job on a node is cold. GitHub's 10 GB Actions cache is for the jobs that run there (`native.yml`, `playback.yml`, the release), which follow the rules below.

- **One cache per kind of job**, named by its `flavor` (`race-playback`, `mac-…`, `go-windows`), holding `~/.cache/go-build` and `~/go/pkg/mod`. A cache is never shared between kinds.
- **Prefix fallback.** The key ends with the go.mod hash, the date and the run ID (`go-<flavor>-<OS>-<arch>-<image>-<go.mod hash>-<YYYYMMDD>-<run>`), so an exact hit never happens and every restore is the newest entry of a prefix: same image and go.mod, then same image with another go.mod, and, for jobs that run no tests (`across-images: true`), another image too. A job that runs tests never restores across a runner image: the image's Pango and fonts decide what a cached test pass means.
- **Only main saves, at most once a day** (`period: day`). A run on `refs/heads/main` saves when what it restored is not from today (or from nothing, or another go.mod or image). A pull request or a branch dispatch saves nothing, so no cache is written under a `refs/pull` or branch scope.
- **When the CI cache fills** (a cold run takes about twice as long): the janitor beside each node's nix-daemon removes a repository's least recently used caches over 30 GiB (home-ops `docs/forgejo.md`, Runners).
- A release, the nightly and a prerelease restore no Go cache and save none; only a dry run has one (`release-dry-…`).

## What a release build downloads

Every tool is fixed to a version and a checksum in the repository before it runs: linuxdeploy and its plugins (`build/linux/appimage-tools.sha256`), NSIS and pkg-config-lite (`build/windows/tools.sha256`), dmgbuild and its two dependencies (`build/darwin/dmgbuild.sha256`), GStreamer (`build/*/gstreamer.sha256`) and the release image's Go toolchain (`ARG GO_SHA256` in the release Containerfile; a Go bump changes version and hash together). Renovate cannot compute a hash, so a bump is a PR that a release dry run (Actions → Release → Run workflow, no prerelease) checks.

## Rules for workflow changes

- Trigger pull requests with `pull_request`, never `pull_request_target` or `workflow_run`. Forgejo has no `workflow_run`, and nothing here needs it.
- On GitHub, start from `permissions: contents: read` and widen per job only where needed. Forgejo ignores `permissions:`: its job token writes on a push and on a same-repository pull request's run, a fork's run gets neither it nor secrets.
- Pin every action to a full commit SHA with the version in a comment (`uses: actions/checkout@<sha> # v7.0.1`); Renovate keeps pins current.
- `persist-credentials: false` on every checkout that doesn't push.
- Pass expressions to scripts through `env:`, never inline in `run:`.
- On GitHub, secrets live in environments that only `main` (and release tags) deploy to, or, for a job that must run on a pull request's ref, that require a reviewer's approval, so no pull request run reads them unattended (`docs/maintainers/ci-and-secrets.md`). Forgejo has no environments: its repository secrets reach pushes and same-repository pull requests, so a Forgejo workflow that holds a secret runs nothing a fork controls.
- Run `actionlint` on changed workflows. zizmor runs on a pull request that changes `.github/`; to accept a finding, add an ignore with its reason to `.github/zizmor.yml` (`nix run nixpkgs#zizmor -- --offline --min-severity medium .` runs it locally).
- The test jobs run `.github/ci/test.sh` (gotestsum: a failing test is rerun twice; one that passes on a rerun passes the job and is listed in the job summary as flaky), then `.github/ci/skips.sh` (the `finish-tests` action), which fails the job on any skipped test that `.github/ci/skips-linux.txt` (or `skips-darwin.txt`) does not name. A skip means a missing prerequisite or a test nobody runs: add a test that can't run on a platform to the list with its reason; fix anything else in the job's setup.
- GitHub's Go caches are restored by the key they were saved under (the runner image's version is part of the Linux key, so an image update never serves a cached pass); on Forgejo the build cache is one per `devenv.lock`. `test.sh` leaves out `-artifacts` so unchanged packages report `(cached)`.
