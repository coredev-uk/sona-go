#!/usr/bin/env bash
# changed-files.sh OUT: writes the paths a pull request or a push changed to OUT, one per line (a rename
# lists both names), for .github/ci/changes.sh. Writes nothing when the list is unknown (no
# list, a force-push whose base is gone, a list the API cut short), which changes.sh reads as "run
# everything". The Forgejo twin of ci.yml's "Which files changed?" step on GitHub.
#
# Environment: EVENT, TOKEN (the job's), API (https://<host>/api/v1/repos/<owner>/<repo>), PR (the number),
# BEFORE and SHA (a push's range).
set -euo pipefail
out=${1:?output file}
rm -f "$out"
case ${EVENT:-} in
pull_request)
	list=$(mktemp)
	page=1
	while :; do
		body=$(curl -fsS -H "Authorization: token $TOKEN" "$API/pulls/$PR/files?limit=50&page=$page") || exit 0
		n=$(jq length <<<"$body")
		jq -r '.[] | .filename, (.previous_filename // empty)' <<<"$body" >>"$list"
		[[ $n -ge 50 ]] || break
		page=$((page + 1))
		[[ $page -le 60 ]] || exit 0 # 3000 files: the script takes the change as unknown
	done
	;;
push)
	[[ ${BEFORE:-} =~ ^[0-9a-f]{40}$ && $BEFORE != 0000000000000000000000000000000000000000 ]] || exit 0
	git -c http.extraHeader="Authorization: token $TOKEN" fetch --quiet --depth 1 origin "$BEFORE" || exit 0
	list=$(mktemp)
	git diff --name-only --no-renames "$BEFORE" "${SHA:?}" >"$list" || exit 0
	;;
*) exit 0 ;;
esac
if [[ $(wc -l <"$list") -lt 2900 ]]; then
	sed 's/^/  /' "$list"
	mv "$list" "$out"
else
	echo "the changed files are unknown"
fi
