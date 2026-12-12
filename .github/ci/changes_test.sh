#!/usr/bin/env bash
# changes_test.sh: tests changes.sh against the changes that matter. CI's
# "Changed files" job runs it before it classifies a change. Each case is the
# environment, the changed paths (separated by spaces) and the keys changes.sh
# sets to true.
set -euo pipefail
cd "$(dirname "$0")"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export CHANGES_ROOT=$tmp
mkdir -p "$tmp/internal/x"
printf '//go:build windows\n\npackage x\n' >"$tmp/internal/x/wintag.go"
printf '// Copyright\n\n//go:build darwin && cgo\n\npackage x\n' >"$tmp/internal/x/mactag.go"
printf '//go:build linux || freebsd\n\npackage x\n' >"$tmp/internal/x/linuxish.go"
printf '//go:build !windows\n\npackage x\n' >"$tmp/internal/x/notwin.go"
printf '//go:build dev\n\npackage x\n' >"$tmp/internal/x/dev.go"
printf '//go:build unix\n\npackage x\n' >"$tmp/internal/x/unixtag.go"
printf '//go:build windows || darwin\n\npackage x\n' >"$tmp/internal/x/two.go"
printf '//go:build linux || (cgo && (darwin || windows))\n\npackage x\n' >"$tmp/internal/x/everywhere.go"
printf 'package x\n\n// go:build windows in a comment\n' >"$tmp/internal/x/plain.go"

fail=0
n=0
# case NAME ENV FILES WANT
case_() {
	local name=$1 env=$2 files=$3 want=$4 got list
	list=$tmp/list
	: >"$list"
	for f in $files; do echo "$f" >>"$list"; done
	# shellcheck disable=SC2086
	got=$(env -i PATH="$PATH" CHANGES_ROOT="$tmp" $env ./changes.sh "$list" 2>/dev/null | awk -F= '$1 ~ /^(check|linux|windows|macos)$/ && $2=="true"{printf "%s%s", sep, $1; sep=" "}')
	n=$((n + 1))
	if [[ $got != "$want" ]]; then
		echo "FAIL $name: got [$got], want [$want]"
		fail=1
	fi
}

# value NAME ENV FILES KEY WANT: one key's value.
value() {
	local name=$1 env=$2 files=$3 key=$4 want=$5 got list
	list=$tmp/list
	: >"$list"
	for f in $files; do echo "$f" >>"$list"; done
	# shellcheck disable=SC2086
	got=$(env -i PATH="$PATH" CHANGES_ROOT="$tmp" $env ./changes.sh "$list" 2>/dev/null | sed -n "s/^$key=//p")
	n=$((n + 1))
	if [[ $got != "$want" ]]; then
		echo "FAIL $name: $key=[$got], want [$want]"
		fail=1
	fi
}

PR="EVENT=pull_request"
PUSH="EVENT=push"

# What runs: check, linux, windows, macos (the keys changes.sh prints)
case_ "docs only" "$PR" "docs/architecture.md site/src/x.mdx README.md" ""
case_ "markdown anywhere" "$PR" "internal/ui/README.md CHANGELOG.md" ""
case_ "docs only push" "$PUSH" "site/src/content/docs/guide/install.md" ""
case_ "shared code" "$PR" "internal/ui/app/app.go" "check linux"
case_ "shared test data" "$PR" "internal/ui/app/testdata/shell.png" "check linux"
case_ "docs and code" "$PR" "docs/x.md internal/services/a.go" "check linux"
case_ "linux file" "$PR" "internal/diag/diag_linux.go" "check linux"
case_ "linux test file" "$PR" "internal/diag/diag_linux_test.go" "check linux"
case_ "linux arch file" "$PR" "internal/x/y_linux_amd64.go" "check linux"
case_ "unix file" "$PR" "cmd/devloop/keys_unix.go" "check linux"
case_ "build/linux" "$PR" "build/linux/nfpm/x.yaml" "check linux"
case_ "e2e" "$PR" "e2e/headless.sh" "check linux"
case_ "setup-linux" "$PR" ".github/actions/setup-linux/action.yml" "check linux"
case_ "windows file" "$PR" "internal/discord/ipc_windows.go" "check windows"
case_ "windows c file" "$PR" "internal/playback/gst/route_windows.c" "check windows"
case_ "windows build dir" "$PR" "build/windows/package.sh" "check windows"
case_ "setup-windows" "$PR" ".github/actions/setup-windows/action.yml" "check windows"
case_ "cdm shim" "$PR" "internal/playback/widevine/shim.cc" "check windows"
case_ "cdm shim header" "$PR" "internal/playback/widevine/shim.h" "check linux windows"
case_ "darwin file" "$PR" "internal/diag/diag_darwin.go" "check macos"
case_ "darwin test file" "$PR" "internal/x/y_darwin_test.go" "check macos"
case_ "build/darwin" "$PR" "build/darwin/bundle.sh" "check macos"
case_ "setup-macos" "$PR" ".github/actions/setup-macos/action.yml" "check macos"
case_ "setup-macos-gstreamer" "$PR" ".github/actions/setup-macos-gstreamer/action.yml" "check macos"
case_ "windows tag only" "$PR" "internal/x/wintag.go" "check windows"
case_ "darwin tag and cgo" "$PR" "internal/x/mactag.go" "check macos"
case_ "linux or freebsd tag" "$PR" "internal/x/linuxish.go" "check linux"
case_ "unix tag" "$PR" "internal/x/unixtag.go" "check linux"
case_ "!windows tag is shared" "$PR" "internal/x/notwin.go" "check linux"
case_ "dev tag is shared" "$PR" "internal/x/dev.go" "check linux"
case_ "windows or darwin tag" "$PR" "internal/x/two.go" "check windows macos"
case_ "linux or cgo darwin/windows tag is shared" "$PR" "internal/x/everywhere.go" "check linux"
case_ "comment is no tag" "$PR" "internal/x/plain.go" "check linux"
case_ "deleted file by tag" "$PR" "internal/x/gone.go" "check linux"
case_ "windows and linux files" "$PR" "internal/a/a_windows.go internal/a/a_linux.go" "check linux windows"
case_ "windows and darwin files" "$PR" "internal/a/a_windows.go internal/a/a_darwin.go" "check windows macos"
case_ "windows file and shared" "$PR" "internal/a/a_windows.go internal/ui/app/app.go" "check linux windows"
case_ "ci.yml" "$PR" ".forgejo/workflows/ci.yml" "check linux windows macos"
case_ "go.mod" "$PR" "go.mod" "check linux windows macos"
case_ "go.sum" "$PR" "go.sum" "check linux windows macos"
case_ "devenv action" "$PR" ".forgejo/actions/devenv/action.yml" "check linux windows macos"
case_ "devenv" "$PR" "devenv.nix" "check linux windows macos"
case_ "devenv lock" "$PR" "devenv.lock" "check linux windows macos"
case_ "justfile" "$PR" "justfile" "check linux windows macos"
case_ "changes.sh" "$PR" ".github/ci/changes.sh" "check linux windows macos"
case_ "other workflow" "$PR" ".github/workflows/release.yml" "check linux"
case_ "ci script" "$PR" ".github/ci/test.sh" "check linux"
case_ "setup-cdm" "$PR" ".github/actions/setup-cdm/action.yml" "check linux"
case_ "push to main, shared" "$PUSH" "internal/services/a.go" "check linux"
case_ "push to main, macos" "$PUSH" "build/darwin/bundle.sh" "check macos"
case_ "push to main, windows" "$PUSH" "build/windows/package.sh" "check windows"
case_ "nightly" "EVENT=schedule" "docs/x.md" "check linux windows macos"
case_ "release" "EVENT=workflow_call RELEASE=true" "docs/x.md" "check linux windows macos"
case_ "release on push" "EVENT=push RELEASE=true" "docs/x.md" "check linux windows macos"
case_ "dispatch" "EVENT=workflow_dispatch" "" "check linux windows macos"
case_ "dispatch all" "EVENT=workflow_dispatch ONLY=all" "" "check linux windows macos"
case_ "dispatch pr" "EVENT=workflow_dispatch ONLY=pr" "" "check linux windows macos"
case_ "dispatch macos" "EVENT=workflow_dispatch ONLY=macos" "" "macos"
case_ "dispatch windows"          "EVENT=workflow_dispatch ONLY=windows" "" "windows"
case_ "dispatch uiprobe" "EVENT=workflow_dispatch ONLY=uiprobe" "" ""
case_ "dispatch orca" "EVENT=workflow_dispatch ONLY=orca" "" ""

# A pull request that only moves dependencies runs without the race passes;
# its merge's push and anything else keep them.
VH=build/linux/nix/package.nix
value "deps only" "$PR" "go.mod go.sum" race false
value "deps and vendorHash" "$PR" "go.mod go.sum $VH" race false
value "go.mod alone (toolchain)" "$PR" "go.mod" race false
value "deps and code" "$PR" "go.mod go.sum internal/services/a.go" race true
value "vendorHash alone" "$PR" "$VH" race false
value "deps push to main" "$PUSH" "go.mod go.sum" race true
value "shared code race" "$PR" "internal/ui/app/app.go" race true
value "nightly race" "EVENT=schedule" "go.mod go.sum" race true
case_ "deps only runs the rest" "$PR" "go.mod go.sum" "check linux windows macos"

# Renovate's go.sum change waits for its vendorHash commit, unless the
# vendorHash check already passed on the commit.
BOT="EVENT=pull_request PR_AUTHOR=bot-cecil"
value "renovate go.sum" "$BOT" "go.mod go.sum" vendorhash-pending true
case_ "renovate go.sum runs nothing" "$BOT" "go.mod go.sum" ""
value "renovate with vendorHash" "$BOT" "go.mod go.sum $VH" vendorhash-pending false
case_ "renovate with vendorHash runs" "$BOT" "go.mod go.sum $VH" "check linux windows macos"
value "renovate, vendorHash passed" "$BOT VENDORHASH_OK=true" "go.mod go.sum" vendorhash-pending false
value "renovate go.mod alone" "$BOT" "go.mod" vendorhash-pending false
value "renovate code" "$BOT" "internal/services/a.go" vendorhash-pending false
value "person's go.sum" "EVENT=pull_request PR_AUTHOR=core" "go.mod go.sum" vendorhash-pending false
value "renovate push" "EVENT=push PR_AUTHOR=bot-cecil" "go.mod go.sum" vendorhash-pending false

# The UI shards: a pull request's, and the nightly's with the full race pass.
matrix() { env -i PATH="$PATH" CHANGES_ROOT="$tmp" "$@" ./changes.sh /dev/null | sed -n 's/^ui-matrix=//p'; }
[[ $(matrix EVENT=pull_request | jq length) == 4 ]] || { echo "FAIL ui-matrix of a pull request"; fail=1; }
printf 'go.mod\ngo.sum\n' >"$tmp/deps"
[[ $(env -i PATH="$PATH" CHANGES_ROOT="$tmp" EVENT=pull_request ./changes.sh "$tmp/deps" | sed -n 's/^ui-matrix=//p' | jq length) == 3 ]] || { echo "FAIL ui-matrix of a dependency-only pull request"; fail=1; }
[[ $(matrix EVENT=schedule | jq length) == 8 ]] || { echo "FAIL ui-matrix of the nightly"; fail=1; }
[[ $(matrix EVENT=workflow_dispatch ONLY=pr | jq length) == 4 ]] || { echo "FAIL ui-matrix of dispatch pr"; fail=1; }
[[ $(matrix EVENT=workflow_call RELEASE=true | jq length) == 8 ]] || { echo "FAIL ui-matrix of a release"; fail=1; }

# A change whose file list is unknown runs everything.
unknown=$(env -i PATH="$PATH" EVENT=pull_request ./changes.sh "$tmp/missing" 2>/dev/null | awk -F= '$1 ~ /^(check|linux|windows|macos)$/ && $2=="true"{printf "%s%s", sep, $1; sep=" "}')
[[ $unknown == "check linux windows macos" ]] || { echo "FAIL unknown change: [$unknown]"; fail=1; }

if [[ $fail -ne 0 ]]; then
	echo "changes_test.sh: failed"
	exit 1
fi
echo "changes_test.sh: $n cases passed"
