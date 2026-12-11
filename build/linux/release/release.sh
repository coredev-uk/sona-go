#!/usr/bin/env bash
# Builds Sona's release packages (.deb, .rpm, Arch, AppImage + .zsync) on the
# Ubuntu 24.04 baseline in a container, writes SHA256SUMS, then smoke-tests
# each package on a clean distro container (build/linux/release/smoke.sh):
# the .deb on Ubuntu 24.04, the .rpm and the AppImage on Fedora, the Arch
# package on Arch Linux.
#
#   build/linux/release/release.sh [output-dir]     # default: bin/release
#   SONA_SKIP_SMOKE=1 build/linux/release/release.sh
#   SONA_RELEASE_CACHE=~/.cache/sona-release build/linux/release/release.sh
#
# The build image is named by the hash of the Containerfile. It is taken from
# the local store if it is there and built here (about three minutes) if not;
# it is never pulled from a registry, so what the release runs in is what the
# checked-out Containerfile says. Its base image, which is, is the digest the
# Containerfile's FROM line names, so the build starts from the same bytes
# whatever the tag points at today.
#
# The Go module and build caches live in the podman/docker
# volume sona-release-cache, or in the directory SONA_RELEASE_CACHE names
# (CI keeps that one only for a dry run: a release run starts empty,
# .github/workflows/release.yml).
#
# The version is VERSION's. SONA_LASTFM_KEY / SONA_LASTFM_SECRET and
# SONA_DISCORD_CLIENT_ID, when set, are passed to the build
# (build/linux/Taskfile.yml) and never printed.
#
# The build is MyGo's production build (mygo_noinspector,mygo_nowebview,
# sqlite_fts5, with -X main.version from VERSION; build/linux/Taskfile.yml) on
# a snapshot of the working tree, so the host's bin/ is never touched.
# Secrets (.env, *.p8) and local databases are excluded from the snapshot.
#
# Needs podman or docker; falls back to `nix run nixpkgs#podman`.
set -euo pipefail

root=$(cd "$(dirname "$0")/../../.." && pwd)
out=$(realpath -m "${1:-$root/bin/release}")
here="$root/build/linux/release"
if command -v sha256sum >/dev/null 2>&1; then
  cfhash=$(sha256sum "$here/Containerfile" | cut -c1-16)
else
  cfhash=$(shasum -a 256 "$here/Containerfile" | cut -c1-16)
fi
image=localhost/sona-release:ubuntu24.04-$cfhash
version=$(<"$root/VERSION")

if command -v podman >/dev/null 2>&1; then
  engine=(podman)
elif command -v docker >/dev/null 2>&1; then
  engine=(docker)
else
  engine=(nix run nixpkgs#podman --)
fi
# devenv exports LD_LIBRARY_PATH (GTK, GLib of its own nixpkgs pin); the
# container engine's helpers (conmon) must not load it: they are built against
# another glibc and fail with "GLIBC_2.xx not found".
engine=(env -u LD_LIBRARY_PATH "${engine[@]}")

# Rootless podman without a policy.json (e.g. NixOS without
# virtualisation.podman) refuses to pull or build; give it an accept-all
# policy for the public base images, for this script only.
policy=()
if [[ ${engine[0]} != docker && ! -e /etc/containers/policy.json && ! -e ${XDG_CONFIG_HOME:-$HOME/.config}/containers/policy.json ]]; then
  policy_file=$(mktemp)
  trap 'rm -f "$policy_file"' EXIT
  echo '{"default":[{"type":"insecureAcceptAnything"}]}' >"$policy_file"
  policy=(--signature-policy "$policy_file")
fi
pull() { "${engine[@]}" pull "${policy[@]}" "$1"; }

cache=sona-release-cache
if [[ -n ${SONA_RELEASE_CACHE:-} ]]; then
  mkdir -p "$SONA_RELEASE_CACHE"
  cache=$(realpath "$SONA_RELEASE_CACHE")
fi

if "${engine[@]}" image inspect "$image" >/dev/null 2>&1; then
  echo "release: build image $image is in the local store"
else
  echo "release: building $image"
  base=$(awk '$1 == "FROM" { print $2; exit }' "$here/Containerfile")
  [[ $base == *@sha256:* ]] || { echo "release: the Containerfile's FROM line ($base) names no digest" >&2; exit 1; }
  pull "$base"
  "${engine[@]}" build "${policy[@]}" --pull=never -t "$image" -f "$here/Containerfile" "$here"
fi

mkdir -p "$out"
rm -rf "$out"/sona[-_]* "$out/SHA256SUMS" "$out/aur"

echo "release: building $version packages in $image"
tar -C "$root" \
  --exclude=./.git --exclude=./.devenv --exclude=./.direnv --exclude=./.task \
  --exclude=./bin --exclude=./build/bin --exclude=./build/linux/appimage \
  --exclude='./.env' --exclude='./.env.*' --exclude='*.p8' \
  --exclude='*.db' --exclude='*.db-wal' --exclude='*.db-shm' \
  -cf - . |
  "${engine[@]}" run --rm -i \
    -v "$out:/out" \
    -v "$cache:/cache" \
    -e GOMODCACHE=/cache/gomod -e GOCACHE=/cache/gobuild \
    -e SONA_LASTFM_KEY -e SONA_LASTFM_SECRET -e SONA_DISCORD_CLIENT_ID \
    -e HOST_UID="$(id -u)" -e HOST_GID="$(id -g)" \
    "$image" bash -euo pipefail -c '
      mkdir -p /src && tar -xf - -C /src && cd /src
      task linux:package
      cp bin/sona_*.deb bin/sona-*.rpm bin/sona-*.pkg.tar.zst bin/sona-*.AppImage bin/sona-*.AppImage.zsync /out/
      ldd bin/sona >/out/sona.ldd.txt
      # docker writes as root; hand the files back (no-op under rootless podman).
      chown "$HOST_UID:$HOST_GID" /out/* 2>/dev/null || :
    '

# Every artifact carries VERSION in its name.
for f in "sona_${version}_amd64.deb" "sona-$version-1.x86_64.rpm" "sona-$version-1-x86_64.pkg.tar.zst" \
  "sona-$version-x86_64.AppImage" "sona-$version-x86_64.AppImage.zsync"; do
  [[ -f $out/$f ]] || { echo "release: $f missing" >&2; exit 1; }
done
# AUR sona-bin files for this release's Arch package (attached to the
# release; the AUR maintainer copies them, with the 0BSD LICENSE, into the AUR repo).
bash "$root/build/linux/arch/update.sh" "$out/sona-$version-1-x86_64.pkg.tar.zst" "$out/aur"
tar -C "$out/aur" -czf "$out/sona-bin-$version-aur.tar.gz" PKGBUILD .SRCINFO LICENSE
(cd "$out" && sha256sum sona[-_]* >SHA256SUMS)
ls -l "$out"

if [[ ${SONA_SKIP_SMOKE:-} == 1 ]]; then
  exit 0
fi

smoke() { # image, kind: output prefixed with the kind, the runs being parallel
  {
    pull "$1"
    echo "release: smoke test ($2) on $1"
    "${engine[@]}" run --rm -e SONA_VERSION="$version" -v "$out:/pkg:ro" -v "$here/smoke.sh:/smoke.sh:ro" \
      -v "$root/build/lib/smoke.sh:/smoke-lib.sh:ro" "$1" bash /smoke.sh "$2"
  } 2>&1 | sed -u "s/^/[$2] /"
}
# Each package is smoke-tested on its own clean container, side by side. These
# images are the current distributions on purpose (the point is that the package
# installs on what users have today), so they are pulled by tag, not digest. They
# can't change what ships: they get the packages read-only and no secret, and
# only their exit status is used.
pids=()
smoke docker.io/library/ubuntu:24.04 deb & pids+=($!)
smoke registry.fedoraproject.org/fedora:45 rpm & pids+=($!)
smoke registry.fedoraproject.org/fedora:45 appimage & pids+=($!)
smoke docker.io/library/archlinux:latest arch & pids+=($!)
failed=0
for pid in "${pids[@]}"; do wait "$pid" || failed=1; done
if [[ $failed == 1 ]]; then
  echo "release: a smoke test failed" >&2
  exit 1
fi
echo "release: all smoke tests passed; packages in $out"
