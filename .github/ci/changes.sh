#!/usr/bin/env bash
# changes.sh [FILES]: decides which CI jobs a change needs (ci.yml, "changes"
# job; docs/maintainers/ci-workflows.md, "What runs when"). FILES is a file
# with one changed path per line (renames list both names); without it, or
# when it can't be read, the change is unknown and everything runs. Prints
# key=value lines for $GITHUB_OUTPUT:
#
#   check      the general check: build, lint and type-check for Linux,
#              Windows and macOS, gofumpt, mygo vet, the catalogue, path case
#              and the vulnerability scan (everything but a docs-only change)
#   linux      the Linux tests: core and playback under -race, the UI shards,
#              the goldens, the end-to-end smoke
#   windows    the Windows runner job
#   macos      the macOS runner job
#   ui-matrix  the UI shards (JSON, for the matrix)
#   race       false for a pull request that only moves dependencies (below):
#              core runs without -race, the playback job and the ui-race
#              shard don't run
#   vendorhash-pending
#              true while Renovate's pull request waits for its vendorHash
#              commit (below): nothing runs, and the aggregators fail
#
# Environment (all optional):
#   EVENT         github.event_name
#   ONLY          the dispatch input of that name
#   RELEASE       "true" in release.yml's call (linux-only): the nightly's
#                 pass, which release.yml's other jobs make up for on the
#                 other platforms
#   PR_AUTHOR     the pull request's author
#   VENDORHASH_OK "true" when the Nix vendorHash check passed on the head commit
#   CHANGES_ROOT  where the files are, to read their build constraints (default: .)
#
# What a path means:
#   docs only (docs/**, site/**, *.md)          nothing runs but the aggregators
#   ci.yml, the devenv action, go.mod, go.sum,  everything
#   devenv.*, justfile, this script and its test
#   *_windows.go (also _amd64 and the like, and *_test, .c, .h, .cc),
#   a //go:build that names only windows,       windows
#   build/windows/**, setup-windows, the CDM shim
#   the same for darwin, build/darwin/**,       macos
#   setup-macos, setup-macos-gstreamer
#   the same for linux and unix, build/linux/**,   linux
#   e2e/**, setup-linux, with-pipewire.sh
#   anything else                               linux (shared code)
# Every change that is not docs-only gets the check; a platform's file runs
# its own platform's job and, for Linux, only the Linux tests. Shared code
# runs the Linux tests only: the other platforms' jobs run when a file of
# theirs changes, in the nightly and on dispatch, and their compile and lint
# are in the check on every commit.
#
# A //go:build line that names an OS only negated (!windows) is shared code,
# and so is one that builds on Linux as well as elsewhere
# (linux || (cgo && (darwin || windows))): the Linux tests cover it. Only code
# that does not build on Linux runs the other platforms' jobs.
# `unix` counts as Linux, as the other _unix files do.
#
# A pull request that only moves dependencies (go.mod, go.sum and the
# vendorHash in build/linux/nix/package.nix) runs everything but the race
# passes: its merge's push to main runs them, and Clarence checks that push.
# Renovate's pull request that moves go.sum without the vendorHash is held
# back: nix-vendor-hash.yml commits the hash to it, and that push runs CI
# again. If the vendorHash check passes on the commit instead (the hash didn't
# move), a rerun of CI runs the jobs.
set -euo pipefail

files=${1:-}
event=${EVENT:-}
only=${ONLY:-}
root=${CHANGES_ROOT:-.}

check=false linux=false windows=false macos=false race=true vendorhash_pending=false

everything() { check=true linux=true windows=true macos=true; }

# The UI shards (shard.sh pools: ui-race holds the packages that start
# goroutines, ui the rest). A pull request and a push to main run ui without
# -race and ui-race with it, so main's merge commit gets the same check its
# pull request passed. The nightly, a release and a dispatch with only=all also
# run all of ui under -race, in four shards of up to 20 min; too long for every
# merge. The same pool, shard count and mode make the same cache flavour, so a
# pull request restores what main saved.
ui='{"pool":"ui","index":1,"count":3,"race":"0"},{"pool":"ui","index":2,"count":3,"race":"0"},{"pool":"ui","index":3,"count":3,"race":"0"}'
ui_race='{"pool":"ui-race","index":1,"count":1,"race":"1"}'
full_ui=false

# classify PATH: sets what PATH needs (docs only sets nothing).
classify() {
	local p=$1 base ext stem
	base=${p##*/}
	ext=${base##*.}
	stem=${base%.*}
	case $p in
	docs/* | site/* | *.md) return ;;
	.forgejo/workflows/ci.yml | .forgejo/actions/devenv/* | go.mod | go.sum | devenv.* | justfile | .github/ci/changes.sh | .github/ci/changes_test.sh)
		everything
		return
		;;
	build/windows/* | .github/actions/setup-windows/*)
		check=true windows=true
		return
		;;
	build/darwin/* | .github/actions/setup-macos/* | .github/actions/setup-macos-gstreamer/* | .github/ci/skips-darwin.txt)
		check=true macos=true
		return
		;;
	build/linux/* | e2e/* | .github/actions/setup-linux/* | .github/ci/with-pipewire.sh | .github/ci/session-bus.sh | .github/ci/skips-linux.txt)
		check=true linux=true
		return
		;;
	# The CDM shim (build/windows/build-shim.sh builds it into a DLL); its
	# header is also cdm.go's, so Linux's tests see a change to it.
	internal/playback/widevine/shim.cc)
		check=true windows=true
		return
		;;
	internal/playback/widevine/shim.h | internal/playback/widevine/content_decryption_module*.h)
		check=true linux=true windows=true
		return
		;;
	esac

	# GOOS (and GOARCH) in the file's name: sources of Go, C and C++, assembly.
	case $ext in
	go | c | h | cc | cpp | m | mm | s)
		stem=${stem%_test}
		stem=${stem%_amd64}
		stem=${stem%_arm64}
		stem=${stem%_386}
		case $stem in
		*_windows)
			check=true windows=true
			return
			;;
		*_darwin)
			check=true macos=true
			return
			;;
		*_linux | *_unix)
			check=true linux=true
			return
			;;
		esac
		;;
	esac

	# A build constraint that names only some of the platforms.
	if [[ $ext == go && -f $root/$p ]]; then
		local expr
		expr=$(sed -n -e '/^package /q' -e 's|^//go:build ||p' "$root/$p" | head -n 1)
		if [[ -n $expr ]]; then
			local os only_os=false any_neg=false w=false d=false l=false
			for os in windows darwin linux unix; do
				if [[ $expr =~ (^|[^A-Za-z0-9_])!$os($|[^A-Za-z0-9_]) ]]; then
					any_neg=true
				elif [[ $expr =~ (^|[^A-Za-z0-9_])$os($|[^A-Za-z0-9_]) ]]; then
					only_os=true
					case $os in
					windows) w=true ;;
					darwin) d=true ;;
					*) l=true ;;
					esac
				fi
			done
			if $only_os && ! $any_neg; then
				check=true
				if $l; then
					linux=true
					return
				fi
				if $w; then windows=true; fi
				if $d; then macos=true; fi
				return
			fi
		fi
	fi

	check=true linux=true
}

if [[ ${RELEASE:-} == true || $event == schedule ]]; then
	everything
	full_ui=true
elif [[ $event == workflow_dispatch ]]; then
	# uiprobe and orca (the other values of `only`) need no file-based job:
	# the probe and Orca jobs and the image have their own conditions.
	case $only in
	"" | all)
		everything
		full_ui=true
		;;
	pr) everything ;;
	macos) macos=true ;;
	windows) windows=true ;;
	esac
else
	if [[ -z $files || ! -r $files ]]; then
		echo "changes.sh: the changed files are unknown: everything runs" >&2
		everything
	else
		# What the dependency rules above need besides the classes.
		n=0 deps_only=true gosum=false vendorhash=false
		while IFS= read -r p || [[ -n $p ]]; do
			[[ -n $p ]] || continue
			classify "$p"
			n=$((n + 1))
			case $p in
			go.mod) ;;
			go.sum) gosum=true ;;
			build/linux/nix/package.nix) vendorhash=true ;;
			*) deps_only=false ;;
			esac
		done <"$files"
		if [[ $event == pull_request && $n -gt 0 ]]; then
			if $deps_only; then
				race=false
			fi
			if [[ ${PR_AUTHOR:-} == bot-cecil && $gosum == true && $vendorhash == false && ${VENDORHASH_OK:-} != true ]]; then
				echo "changes.sh: held back until the vendorHash commit (nix-vendor-hash.yml)" >&2
				check=false linux=false windows=false macos=false vendorhash_pending=true
			fi
		fi
	fi
fi

if [[ $race == true ]]; then
	ui="$ui,$ui_race"
fi

if [[ $full_ui == true ]]; then
	ui="$ui"',{"pool":"ui","index":1,"count":4,"race":"1"},{"pool":"ui","index":2,"count":4,"race":"1"},{"pool":"ui","index":3,"count":4,"race":"1"},{"pool":"ui","index":4,"count":4,"race":"1"}'
fi

echo "check=$check"
echo "linux=$linux"
echo "windows=$windows"
echo "macos=$macos"
echo "race=$race"
echo "vendorhash-pending=$vendorhash_pending"
echo "ui-matrix=[$ui]"
