#!/usr/bin/env bash
# Builds Sona.app for Apple silicon (docs/maintainers/release.md, "Platforms in a release").
#
#   build/darwin/bundle.sh OUTDIR
#
# Writes into OUTDIR: Sona.app (ad-hoc signed), Sona-<version>-macos-arm64.dmg
# and sona-<version>-darwin-arm64.tar.gz (Sona.app alone, the archive the
# updater installs). Plain Go and Xcode's clang, linked against the official
# GStreamer framework (build/darwin/install-gstreamer.sh), whose lib/ and
# libexec/ are copied into Sona.app/Contents/Frameworks/GStreamer, trimmed to
# the plugins Sona uses and made relocatable.
#
# Installs dmgbuild (build/darwin/install-dmgbuild.sh: Python 3.11 or later and
# network access to PyPI) for the .dmg's window.
#
# Environment:
#   GSTREAMER_ROOT  the framework's Versions/1.0 directory
#                   (default /Library/Frameworks/GStreamer.framework/Versions/1.0)
#   VERSION         default: the VERSION file
#   DMGBUILD_DIR    where install-dmgbuild.sh put dmgbuild (default bin/dmgbuild)
#   SONA_SMOKE_TOOLS=1   also build OUTDIR/smoke-tools (playspike) for smoke.sh
#   UPDATE_FEED, UPDATE_KEY, SONA_LASTFM_KEY, SONA_LASTFM_SECRET,
#                   SONA_DISCORD_CLIENT_ID   linked in as build/ldflags.sh says
#                   (in CI, with internal/update/update.pub committed, the
#                   update feed of the latest release is linked without them)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
out=${1:?usage: bundle.sh OUTDIR}
mkdir -p "$out"
out=$(cd "$out" && pwd)
version=${VERSION:-$(cat "$repo/VERSION")}
gst=${GSTREAMER_ROOT:-/Library/Frameworks/GStreamer.framework/Versions/1.0}
minos=$(tr -d '[:space:]' <"$here/MIN_MACOS")
[[ -d $gst/lib/gstreamer-1.0 ]] || { echo "bundle: no GStreamer framework at $gst (build/darwin/install-gstreamer.sh)" >&2; exit 1; }
# The .dmg's window is made by dmgbuild at the versions dmgbuild.sha256 pins:
# fetched and checked now, so a bad pin fails here and not after the Go build.
export DMGBUILD_DIR=${DMGBUILD_DIR:-$repo/bin/dmgbuild}
bash "$here/install-dmgbuild.sh" "$DMGBUILD_DIR"

# Plugins Sona uses: playback (decodebin, the preview and CDM host engines:
# AAC through libav's avdec_aac) and osxaudiosink. Motion artwork needs none of
# GStreamer: AVFoundation plays it (MyGo's ui/video, internal/ui/media), so
# the video plugins it once needed (videoconvertscale, videoparsersbad) and
# applemedia (VideoToolbox's vtdec, AVFoundation's capture; its AudioToolbox
# decoder atdec ranks below avdec_aac, which Sona names) are not bundled.
# required ones must exist; optional ones are kept when present.
required=(coreelements typefindfunctions playback app audioconvert audioresample volume audioparsers
  isomp4 osxaudio libav)
optional=(audiomixer audiorate autodetect videorate gio rawparse tcp)

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# 1. Build against the framework wherever it is installed: its pkg-config
# files say ${pcfiledir}/../.. (which only pkgconf resolves) or name the
# default prefix, so point both at gst.
mkdir "$work/pc"
for f in "$gst"/lib/pkgconfig/*.pc; do
  sed -e "s|/Library/Frameworks/GStreamer.framework/Versions/1.0|$gst|g" -e "s|\${pcfiledir}/../..|$gst|g" "$f" >"$work/pc/$(basename "$f")"
done
ldflags=$(VERSION=$version MACOSX_DEPLOYMENT_TARGET=$minos bash "$repo/build/ldflags.sh" --goos darwin --update darwin-arm64)
gocmd() { # go ARGS...: with the framework and the deployment target
  (
    cd "$repo"
    export GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=$minos
    export PKG_CONFIG_PATH=$work/pc CGO_CFLAGS="-mmacosx-version-min=$minos" CGO_LDFLAGS="-mmacosx-version-min=$minos -Wl,-headerpad_max_install_names"
    go "$@"
  )
}
gocmd build -tags mygo_noinspector,mygo_nowebview,mygo_updates,sqlite_fts5 -trimpath -buildvcs=false -ldflags "$ldflags" -o "$work/sona" ./cmd/sona
# smoke.sh also runs playspike against the bundle's framework; it is built
# here (beside the bundle, never in it).
if [[ -n ${SONA_SMOKE_TOOLS:-} ]]; then
  gocmd build -tags sqlite_fts5 -trimpath -buildvcs=false -o "$work/playspike" ./cmd/playspike
fi

# 2. The bundle.
app=$out/Sona.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$work/sona" "$app/Contents/MacOS/sona"
sed -e "s|@VERSION@|$version|g" -e "s|@MINOS@|$minos|g" "$here/Info.plist.in" >"$app/Contents/Info.plist"
printf 'APPL????' >"$app/Contents/PkgInfo"
iconset=$work/Sona.iconset
mkdir "$iconset"
for s in 16 32 128 256 512; do
  sips -z $s $s "$repo/build/appicon.png" --out "$iconset/icon_${s}x${s}.png" >/dev/null
  sips -z $((s * 2)) $((s * 2)) "$repo/build/appicon.png" --out "$iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/Sona.icns"

# 3. The framework, trimmed. Dependencies of the binary and of the kept
# plugins are copied to lib/; everything else is left out.
fw=$app/Contents/Frameworks/GStreamer
# (no dots in folder names: codesign takes "gstreamer-1.0" for a bundle)
mkdir -p "$fw/lib/plugins" "$fw/libexec"
# put SRC DST copies a framework file and thins it to arm64 (the framework's
# libraries are universal; Apple silicon only needs one slice).
put() {
  cp "$1" "$2"
  case $(lipo -archs "$2" 2>/dev/null) in
  *x86_64*arm64* | *arm64*x86_64*) lipo -thin arm64 "$2" -output "$2.thin" && mv "$2.thin" "$2" ;;
  esac
}
put "$gst/libexec/gstreamer-1.0/gst-plugin-scanner" "$fw/libexec/gst-plugin-scanner"
for p in "${required[@]}"; do
  [[ -f $gst/lib/gstreamer-1.0/libgst$p.dylib ]] || { echo "bundle: required plugin $p is missing from $gst" >&2; exit 1; }
  put "$gst/lib/gstreamer-1.0/libgst$p.dylib" "$fw/lib/plugins/libgst$p.dylib"
done
for p in "${optional[@]}"; do
  if [[ -f $gst/lib/gstreamer-1.0/libgst$p.dylib ]]; then put "$gst/lib/gstreamer-1.0/libgst$p.dylib" "$fw/lib/plugins/libgst$p.dylib"; fi
done

# deps FILE prints each dependency's install name (not the file's own id).
deps() {
  local id
  id=$(otool -D "$1" | tail -n +2)
  otool -L "$1" | grep -E '^[[:space:]]' | awk '{print $1}' | { grep -vxF -- "${id:-/nonexistent}" || true; }
}
# fwpath resolves an install name to the file in the framework, or nothing
# for a system library; a path outside the framework and the system fails.
fwpath() {
  case $1 in
  "$gst"/*) echo "$1" ;;
  /Library/Frameworks/GStreamer.framework/Versions/1.0/*) echo "$gst/${1#/Library/Frameworks/GStreamer.framework/Versions/1.0/}" ;;
  @rpath/*) echo "$gst/lib/${1##*/}" ;;
  /usr/lib/* | /System/*) ;;
  # A devenv build (SONA_DEVENV_BUILD=1, for trying this script on a Mac that
  # builds with devenv's clang) links the nix copies of macOS's own libraries,
  # which relocate() points back at /usr/lib. CI builds with Xcode: never set.
  /nix/store/*/lib/libresolv.* | /nix/store/*/lib/libiconv.* | /nix/store/*/lib/libc++*)
    [[ -n ${SONA_DEVENV_BUILD:-} ]] || { echo "bundle: $2 links $1, outside the framework and the system" >&2; return 1; } ;;
  *) echo "bundle: $2 links $1, outside the framework and the system" >&2; return 1 ;;
  esac
}
queue=("$fw"/lib/plugins/*.dylib "$fw/libexec/gst-plugin-scanner" "$work/sona")
[[ -n ${SONA_SMOKE_TOOLS:-} ]] && queue+=("$work/playspike")
seen=" "
for ((i = 0; i < ${#queue[@]}; i++)); do
  f=${queue[i]}
  while read -r d; do
    s=$(fwpath "$d" "$f") || exit 1
    [[ -n $s ]] || continue
    n=${s##*/}
    [[ $seen == *" $n "* ]] && continue
    seen+="$n "
    [[ -e $fw/lib/$n ]] || put "$s" "$fw/lib/$n"
    queue+=("$fw/lib/$n")
  done < <(deps "$f")
done

# 4. Relocate: every framework dependency becomes a path relative to the
# file that loads it.
relocate() { # file prefix-for-lib-dir
  local f=$1 prefix=$2 d s
  while read -r d; do
    s=$(fwpath "$d" "$f") || exit 1
    if [[ $d == /nix/store/* ]]; then
      install_name_tool -change "$d" "/usr/lib/${d##*/}" "$f"
      continue
    fi
    [[ -n $s ]] || continue
    install_name_tool -change "$d" "$prefix/${s##*/}" "$f"
  done < <(deps "$f")
}
chmod -R u+w "$app"
for f in "$fw"/lib/*.dylib; do
  install_name_tool -id "@loader_path/${f##*/}" "$f"
  relocate "$f" @loader_path
done
for f in "$fw"/lib/plugins/*.dylib; do
  install_name_tool -id "@loader_path/${f##*/}" "$f"
  relocate "$f" @loader_path/..
done
relocate "$fw/libexec/gst-plugin-scanner" @loader_path/../lib
relocate "$app/Contents/MacOS/sona" @executable_path/../Frameworks/GStreamer/lib

if [[ -n ${SONA_SMOKE_TOOLS:-} ]]; then
  mkdir -p "$out/smoke-tools"
  relocate "$work/playspike" @executable_path/../Sona.app/Contents/Frameworks/GStreamer/lib
  cp "$work/playspike" "$out/smoke-tools/playspike"
  codesign --force -s - "$out/smoke-tools/playspike"
fi

# The bundle must not point at a build machine.
if bad=$(find "$app" -type f \( -perm -u+x -o -name '*.dylib' \) -exec sh -c 'otool -L "$1" 2>/dev/null | grep -E "(^|[[:space:]])(/nix/store|/opt/homebrew|/usr/local|/Library/Frameworks)" && echo "  in $1"' _ {} \;) && [[ -n $bad ]]; then
  echo "bundle: build-machine paths remain:" >&2
  echo "$bad" >&2
  exit 1
fi

# 5. Apple silicon runs only signed code: sign ad hoc after the edits, with no
# hardened runtime so the Google-signed Widevine library loads. The copied
# GStreamer is a plain folder (a .framework would be a bundle codesign wants an
# Info.plist and Versions/Current for), so every Mach-O is signed by itself.
while IFS= read -r -d '' f; do
  if file -b "$f" | grep -q Mach-O; then codesign --force -s - "$f" 2>/dev/null; fi
done < <(find "$app/Contents/Frameworks" -type f -print0)
codesign --force -s - "$app"
codesign --verify --deep --strict "$app"

# 6. The artefacts. dmgbuild is a third-party tool (a pinned set of wheels,
# install-dmgbuild.sh), so it runs first, before any file the updater trusts
# exists: it reads Sona.app, writes the image into a scratch folder of its
# own, and the bundle must hash the same afterwards. The update archive (the
# one the manifest signs) is then written by tar alone, and the image is moved
# into OUTDIR last. Sona.app/ is the only top-level entry of the update
# archive (MyGo's updater requires it).
tree_hash() {
  (cd "$1" && LC_ALL=C find . -type f -print0 | LC_ALL=C sort -z | while IFS= read -r -d '' f; do
    printf '%s  %s\n' "$(shasum -a 256 <"$f" | awk '{print $1}')" "$f"
  done | shasum -a 256 | awk '{print $1}')
}
before=$(tree_hash "$app")
mkdir "$work/image"
bash "$here/dmg.sh" "$app" "$work/image/Sona-$version-macos-arm64.dmg"
[[ $(tree_hash "$app") == "$before" ]] || { echo "bundle: dmgbuild changed Sona.app" >&2; exit 1; }
tar -C "$out" --no-xattrs -czf "$out/sona-$version-darwin-arm64.tar.gz" Sona.app
mv -f "$work/image/Sona-$version-macos-arm64.dmg" "$out/Sona-$version-macos-arm64.dmg"
echo "bundle: $app, $out/Sona-$version-macos-arm64.dmg, $out/sona-$version-darwin-arm64.tar.gz"
