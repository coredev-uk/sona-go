#!/usr/bin/env bash
# forgejo-status.sh: native.yml's `report` jobs. Writes the outcome of the jobs in $RESULTS (the `needs`
# context as JSON) as the commit status $CONTEXT of $SHA on git.coredev.uk, where Forgejo's CI
# dispatched the run and set the status pending. Does nothing without FORGEJO_TOKEN (a run by hand,
# before the cutover). Runs no repository code beyond this file's own lines, and the token goes in a
# header only.
set -euo pipefail
if [[ -z ${FORGEJO_TOKEN:-} ]]; then
	echo "::notice::no FORGEJO_TOKEN: nothing to report back"
	exit 0
fi
if jq -e 'all(.[]; .result == "success" or .result == "skipped")' <<<"$RESULTS" >/dev/null; then
	state=success description="passed on GitHub"
else
	state=failure description="failed on GitHub"
fi
jq -n --arg c "$CONTEXT" --arg s "$state" --arg d "$description" --arg u "$URL" \
	'{context: $c, state: $s, description: $d, target_url: $u}' |
	curl -fsS -H "Authorization: token $FORGEJO_TOKEN" -H 'Content-Type: application/json' \
		-X POST "https://git.coredev.uk/api/v1/repos/coredev/sona-go/statuses/$SHA" -d @- >/dev/null
echo "$CONTEXT: $state"
