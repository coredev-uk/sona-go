#!/usr/bin/env bash
# timings.sh RESULTS_DIR...: prints timings.txt lines (unit, seconds) from the
# go test -json files of a run (the test-results-* artifacts: `gh run download
# <id> -p 'test-results-*'`), heaviest first. Files named *-dev.json and
# *-devapp.json are the -tags dev runs. A package split into parts (shard.sh)
# weighs the sum of its parts; a file's rerun of a failed test counts once
# (its longest run). Packages served from the test cache are skipped.
set -euo pipefail
for d in "$@"; do
	for f in "$d"/*.json; do
		suffix=
		[[ $f == *-dev.json || $f == *-devapp.json ]] && suffix=@dev
		jq -R -r --arg s "$suffix" --arg f "$f" 'fromjson? | select(.Test == null and (.Action == "pass" or .Action == "fail") and .Elapsed != null) | "\(.Package | sub("^github.com/coredev-uk/sona-go"; ".") + $s) \(.Elapsed) \($f)"' "$f"
	done
done | awk '
	{ k = $1 SUBSEP $3; if (!(k in m) || $2 > m[k]) m[k] = $2 }
	END { for (k in m) { split(k, p, SUBSEP); w[p[1]] += m[k] } for (u in w) printf "%s %d\n", u, w[u] + 0.5 }' | sort -k2 -rn
