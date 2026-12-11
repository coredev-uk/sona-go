#!/usr/bin/env bash
# rc-tag.sh: tags the nightly's commit as the next release candidate, v<next>-rc.<n>, through the API.
# <next> is the open release PR's version (VERSION on the `release` branch knope keeps), else the
# patch after VERSION; <n> is one past the highest rc of <next>, so nightlies and hand-made rcs are
# one sequence and each is newer than the last for the updater. A night whose head already carries a
# v* tag creates none (a failed night is retried the next). The tag reaches GitHub through the push
# mirror, where release.yml builds, signs and publishes it.
#
# Environment: TOKEN (the job's), API (https://<host>/api/v1/repos/<owner>/<repo>), SHA.
set -euo pipefail
api() { curl -fsS -H "Authorization: token $TOKEN" -H 'Content-Type: application/json' "$@"; }

base=$(tr -d '[:space:]' <VERSION)
next=$(api "$API/raw/VERSION?ref=release" 2>/dev/null | tr -d '[:space:]') || next=
# A release PR's branch left behind by a merge holds VERSION itself.
if [[ -z $next || $next == "$base" || $(printf '%s\n%s\n' "$base" "$next" | sort -V | tail -n 1) != "$next" ]]; then
	IFS=. read -r major minor patch <<<"$base"
	next=$major.$minor.$((patch + 1))
fi

tags=$(mktemp)
page=1
while :; do
	body=$(api "$API/tags?limit=50&page=$page")
	jq -r '.[] | "\(.name) \(.commit.sha)"' <<<"$body" >>"$tags"
	[[ $(jq length <<<"$body") -ge 50 ]] || break
	page=$((page + 1))
done
if awk '$1 ~ /^v[0-9]/ { print $2 }' "$tags" | grep -qxF "$SHA"; then
	echo "::notice::$SHA already carries a v* tag: nothing new since the last nightly or release"
	exit 0
fi
n=$(sed -nE "s|^v${next//./\\.}-rc\.([0-9]+) .*|\1|p" "$tags" | sort -n | tail -n 1)
tag=v$next-rc.$((${n:-0} + 1))
jq -n --arg t "$tag" --arg sha "$SHA" '{tag_name: $t, target: $sha, message: $t}' |
	api -X POST "$API/tags" -d @- >/dev/null
echo "Tagged $SHA as $tag"
