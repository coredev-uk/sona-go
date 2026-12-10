#!/usr/bin/env bash
# find-image.sh: waits for the CI image of this checkout's Containerfile and go.mod (build/ci/tag.sh)
# and appends `ref=<image>@<digest>` and `id=<digest>` to $GITHUB_OUTPUT. The Forgejo twin of
# build/ci/find-image.sh: no docker and no gh in the runner's image, so the registry and GitHub's API
# are read with curl and jq. Only images.yml on GitHub builds the image (the push mirror carries
# build/ci/** and go.mod there); this waits for it. Reads nothing private: the package is public.
#
# Which image counts depends on who asks, as in the GitHub twin:
#   - a pull request run takes <tag>, else the pr-<tag> its own change built;
#   - every other run (main, the nightly) takes only a <tag> whose build provenance, stored by
#     GitHub's attestation API for the manifest digest, says images.yml built it on refs/heads/main.
#     The attestation's signature is not checked here (no gh, no cosign in the job): the claim is
#     read from GitHub over TLS, which only stores attestations a workflow of that repository made
#     with its own OIDC token, naming its own ref.
#
#   find-image.sh            wait, then write the outputs
#   find-image.sh --check    one attempt: exit 0 when an image is usable
#
# Environment: EVENT (forgejo.event_name), GITHUB_READ_TOKEN (optional, raises GitHub's rate limit),
# WAIT_MINUTES (default 30).
set -euo pipefail
cd "$(dirname "$0")/../.."
tag=$(build/ci/tag.sh)
image=ghcr.io/coredev-uk/sona-ci
repo=coredev-uk/sona-go
event=${EVENT:-push}

registry_token=$(curl -fsS "https://ghcr.io/token?scope=repository:coredev-uk/sona-ci:pull" | jq -r .token)

digest_of() { # the digest of <image>:$1, or nothing
	curl -fsSI -H "Authorization: Bearer $registry_token" \
		-H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json' \
		"https://ghcr.io/v2/coredev-uk/sona-ci/manifests/$1" 2>/dev/null |
		tr -d '\r' | awk 'tolower($1) == "docker-content-digest:" { print $2 }' || true
}

# built_on_main DIGEST: the stored provenance names images.yml on refs/heads/main.
built_on_main() {
	local auth=()
	[[ -z ${GITHUB_READ_TOKEN:-} ]] || auth=(-H "Authorization: Bearer $GITHUB_READ_TOKEN")
	curl -fsS "${auth[@]}" -H 'Accept: application/vnd.github+json' \
		"https://api.github.com/repos/$repo/attestations/$1" 2>/dev/null |
		jq -e --arg repo "https://github.com/$repo" '
			[.attestations[]?.bundle.dsseEnvelope.payload | @base64d | fromjson
			 | select(.predicate.buildDefinition.externalParameters.workflow
			   | (.ref == "refs/heads/main" and .path == ".github/workflows/images.yml" and .repository == $repo))
			] | length > 0' >/dev/null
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
	d=$(digest_of "$tag")
	[[ -n $d ]] || return 0
	if built_on_main "$d"; then
		echo "$d"
	else
		echo "sona-ci:$tag ($d) has no build provenance from images.yml on main yet" >&2
	fi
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
	echo "waiting for $image:$tag (the Images workflow on GitHub) …"
	sleep 20
done
echo "::error::$image:$tag does not exist or has no provenance from main: the Images workflow on GitHub builds it from the mirror's push of build/ci or go.mod"
exit 1
