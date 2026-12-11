#!/usr/bin/env bash
# find-image.sh: waits for the CI image of this checkout's Containerfile and go.mod (build/ci/tag.sh)
# and appends `ref=<image>@<digest>` and `id=<digest>` to $GITHUB_OUTPUT. The registry is
# git.coredev.uk, where .forgejo/workflows/images.yml builds and pushes the image; the package is
# public, so the registry is read with an anonymous token, with curl and jq (no docker in the job).
#
# Which image counts depends on who asks (images.yml pushes <tag> only from main, and any other
# ref's build under pr-<tag>):
#   - a pull request run takes <tag>, else the pr-<tag> its own change built;
#   - every other run (main, the nightly) takes only <tag>, so an image a branch built is never
#     the one the main-scope runs execute. No attestation backs <tag>: the registry's write
#     token and the digest pin are the control (docs/maintainers/ci-and-secrets.md, "Where the
#     images come from").
#
#   find-image.sh            wait, then write the outputs
#   find-image.sh --check    one attempt: exit 0 when an image is usable
#
# Environment: EVENT (forgejo.event_name; `pull_request` also for a branch's own images.yml run),
# WAIT_MINUTES (default 30).
set -euo pipefail
cd "$(dirname "$0")/../.."
tag=$(build/ci/tag.sh)
image=git.coredev.uk/coredev/sona-ci
event=${EVENT:-push}

registry_token=$(curl -fsS "https://git.coredev.uk/v2/token?service=container_registry&scope=repository:coredev/sona-ci:pull" | jq -r .token)

digest_of() { # the digest of <image>:$1, or nothing
	curl -fsSI -H "Authorization: Bearer $registry_token" \
		-H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
		"https://git.coredev.uk/v2/coredev/sona-ci/manifests/$1" 2>/dev/null |
		tr -d '\r' | awk 'tolower($1) == "docker-content-digest:" { print $2 }' || true
}

find_digest() { # prints the digest of the usable image, or nothing
	local d t
	if [[ $event == pull_request ]]; then
		for t in "$tag" "pr-$tag"; do
			d=$(digest_of "$t")
			if [[ -n $d ]]; then
				echo "$d"
				return 0
			fi
		done
		return 0
	fi
	digest_of "$tag"
}

if [[ ${1:-} == --check ]]; then
	[[ -n $(find_digest) ]]
	exit
fi

for _ in $(seq 1 $((${WAIT_MINUTES:-30} * 3))); do
	digest=$(find_digest)
	if [[ -n $digest ]]; then
		{
			echo "ref=$image@$digest"
			echo "id=${digest#sha256:}"
		} >>"${GITHUB_OUTPUT:?}"
		echo "CI image $image:$tag is $digest"
		exit 0
	fi
	echo "waiting for $image:$tag (the Images workflow) …"
	sleep 20
done
echo "::error::$image:$tag does not exist: the Images workflow builds it on a push of build/ci or go.mod"
exit 1
