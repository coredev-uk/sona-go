#!/usr/bin/env bash
# native.sh dispatch|cancel: hands the macOS and Windows jobs to GitHub (native.yml there) and keeps
# their commit statuses here honest. The statuses are `native / macOS` and `native / Windows`: a
# required context always has to report, so what is not needed is written as passed here.
#
#   dispatch  for each platform in WANT_MACOS / WANT_WINDOWS ("true"), or both on the nightly and on
#             a `dispatch only=all`: set the status pending, wait for the commit to reach GitHub
#             through the push mirror, dispatch native.yml and print the run's URL. native.yml writes
#             the final status itself (its token is the bot-github user's). With WAIT=true (the
#             nightly) it waits for the run and fails when it does. The other platform's status is
#             written as passed.
#   cancel    cancels the run `dispatch` started (the step `if: cancelled()`).
#
# Environment: EVENT, TOKEN (the job's), API (https://<host>/api/v1/repos/<owner>/<repo>), SHA, REF
# (a branch GitHub has through the mirror), RUN_URL, GITHUB_DISPATCH_TOKEN (a fine-grained GitHub
# token: Actions read and write on coredev-uk/sona-go; empty on a run without secrets),
# WANT_MACOS, WANT_WINDOWS, WAIT, GITHUB_RUN_ID_NATIVE (cancel).
set -euo pipefail
gh_repo=coredev-uk/sona-go
gh_api=https://api.github.com/repos/$gh_repo

status() { # status CONTEXT STATE DESCRIPTION [URL]
	jq -n --arg c "$1" --arg s "$2" --arg d "$3" --arg u "${4:-}" '{context: $c, state: $s, description: $d, target_url: $u}' |
		curl -fsS -H "Authorization: token $TOKEN" -H 'Content-Type: application/json' \
			-X POST "$API/statuses/$SHA" -d @- >/dev/null
}
gh() { curl -fsS -H "Authorization: Bearer $GITHUB_DISPATCH_TOKEN" -H 'Accept: application/vnd.github+json' -H 'X-GitHub-Api-Version: 2022-11-28' "$@"; }

if [[ ${1:-} == cancel ]]; then
	[[ -n ${GITHUB_RUN_ID_NATIVE:-} && -n ${GITHUB_DISPATCH_TOKEN:-} ]] || exit 0
	gh -X POST "$gh_api/actions/runs/$GITHUB_RUN_ID_NATIVE/cancel" >/dev/null && echo "cancelled GitHub run $GITHUB_RUN_ID_NATIVE"
	exit 0
fi

want_macos=${WANT_MACOS:-false} want_windows=${WANT_WINDOWS:-false}
if [[ ${EVENT:-} == schedule || ${ONLY:-} == all ]]; then want_macos=true want_windows=true; fi

if [[ $want_macos != true && $want_windows != true ]]; then
	status "native / macOS" success "not needed: no macOS file changed" "$RUN_URL"
	status "native / Windows" success "not needed: no Windows file changed" "$RUN_URL"
	echo "Neither platform's files changed."
	exit 0
fi
[[ $want_macos == true ]] || status "native / macOS" success "not needed: no macOS file changed" "$RUN_URL"
[[ $want_windows == true ]] || status "native / Windows" success "not needed: no Windows file changed" "$RUN_URL"

if [[ -z ${GITHUB_DISPATCH_TOKEN:-} ]]; then
	# A run without the secret (this repository before the token exists, a trial copy): say so
	# rather than pass. `warning` blocks nothing a required context does not name.
	for p in macOS Windows; do
		w=want_${p,,}
		[[ ${!w} == true ]] && status "native / $p" warning "not dispatched: no GitHub dispatch token here" "$RUN_URL"
	done
	echo "::warning::no GITHUB_DISPATCH_TOKEN secret: macOS and Windows were not dispatched"
	exit 0
fi

[[ $want_macos != true ]] || status "native / macOS" pending "dispatched to GitHub" "$RUN_URL"
[[ $want_windows != true ]] || status "native / Windows" pending "dispatched to GitHub" "$RUN_URL"

# The commit reaches GitHub through the push mirror (on commit, within a minute or so).
for _ in $(seq 1 60); do
	if gh -o /dev/null "$gh_api/commits/$SHA" 2>/dev/null; then found=1; break; fi
	echo "waiting for $SHA to reach GitHub through the mirror …"
	sleep 15
done
if [[ -z ${found:-} ]]; then
	for p in macOS Windows; do
		w=want_${p,,}
		[[ ${!w} == true ]] && status "native / $p" error "the commit did not reach GitHub in 15 minutes" "$RUN_URL"
	done
	echo "::error::$SHA is not on GitHub after 15 minutes (the push mirror)"
	exit 1
fi

# native.yml is the one on the dispatched ref (a pull request's own branch may change it; the
# workflow must exist on GitHub's default branch first). `sha` is what it builds.
full=false
if [[ ${EVENT:-} == schedule || ${ONLY:-} == all ]]; then full=true; fi
body=$(jq -n --arg ref "$REF" --arg sha "$SHA" --arg m "$want_macos" --arg w "$want_windows" --arg f "$full" --arg run "$RUN_URL" \
	'{ref: $ref, return_run_details: true, inputs: {sha: $sha, macos: $m, windows: $w, full: $f, forgejo_run: $run}}')
resp=$(gh -X POST "$gh_api/actions/workflows/native.yml/dispatches" -d "$body")
run_id=$(jq -r .workflow_run_id <<<"$resp")
url=$(jq -r .html_url <<<"$resp")
echo "dispatched native.yml: $url"
echo "github-run=$run_id" >>"$GITHUB_OUTPUT"
[[ $want_macos != true ]] || status "native / macOS" pending "running on GitHub" "$url"
[[ $want_windows != true ]] || status "native / Windows" pending "running on GitHub" "$url"

if [[ ${WAIT:-false} == true ]]; then
	while :; do
		r=$(gh "$gh_api/actions/runs/$run_id")
		[[ $(jq -r .status <<<"$r") == completed ]] && break
		sleep 30
	done
	conclusion=$(jq -r .conclusion <<<"$r")
	echo "native.yml finished: $conclusion"
	[[ $conclusion == success ]]
fi
