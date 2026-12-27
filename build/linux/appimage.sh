#!/usr/bin/env bash
# Builds Sona's AppImage from a release binary.
#
#   build/linux/appimage.sh <binary> <output-dir> <version>
#
# MyGo loads GTK 4 (>= 4.14), Pango, cairo, gdk-pixbuf and libepoxy by soname
# at run time (purego), so linuxdeploy cannot see them in the binary: this
# script names each one (--library) and linuxdeploy bundles it with its
# dependencies. linuxdeploy's GTK plugin (DEPLOY_GTK_VERSION=4) adds what
# GTK 4 reads from disk (GSettings schemas, pixbuf loaders, GTK's modules).
# The GStreamer plugins the playback host uses are dlopened too: they are
# copied in, GStreamer is pointed at the bundled copies only, and their own
# libraries (libavcodec, libpulse, ...) are deployed. No WebKitGTK and no
# libsoup (Sona makes no web view), and no tray or AT-SPI library: MyGo's
# tray and GTK 4's accessibility bridge speak D-Bus themselves.
#
# What belongs to the host's graphics stack is never bundled: EGL/GL
# (libglvnd, the GPU driver; linuxdeploy's own exclude list) and the Vulkan
# loader. libvulkan.so.1 finds the GPU's ICD through the host's manifests, so
# a bundled loader could not see a driver newer than itself; it is excluded
# explicitly, because libgtk-4 links it, and by LINUXDEPLOY_EXCLUDED_LIBRARIES
# rather than --exclude-library, because the GTK plugin runs linuxdeploy again
# and only the environment reaches that run. With no Vulkan device on the host,
# MyGo draws on the CPU. The build fails if one ends up in the AppDir.
#
# Audio output inside the AppImage is pulsesink, which talks to PipeWire
# through pipewire-pulse or to PulseAudio. pipewiresink is not bundled: a
# private libpipewire would have to match the host's PipeWire modules.
#
# libwidevinecdm.so is never bundled: Sona downloads it from Google into its
# data directory at runtime (internal/playback/cdm). The build fails if one
# appears in the AppDir.
#
# Run it on the release baseline (build/linux/release/Containerfile), not on
# NixOS: it bundles the build machine's libraries. Needs network on first
# use (the pinned linuxdeploy, its GTK and AppImage plugins).
set -euo pipefail

bin=$(realpath "$1")
out=$(realpath -m "$2")
version=$3
root=$(cd "$(dirname "$0")/../.." && pwd)
work="$root/build/linux/appimage" # gitignored scratch
arch=x86_64
appdir="$work/Sona.AppDir"
tools="$work/tools"

rm -rf "$work"
mkdir -p "$tools" "$appdir/usr/bin" "$appdir/usr/share/applications" "$out"

# linuxdeploy, its AppImage plugin (must sit next to it) and the GTK plugin:
# the releases and commit appimage-tools.sha256 names, each checked against
# its SHA-256 before it may run (it runs as root in the release container,
# next to the packages it could otherwise change).
pins="$root/build/linux/appimage-tools.sha256"
while read -r sum name url; do
  case $sum in '' | '#'*) continue ;; esac
  curl -fsSL --retry 3 -o "$tools/$name" "$url"
  got=$(sha256sum <"$tools/$name" | awk '{print $1}')
  [[ $got == "$sum" ]] || { echo "appimage.sh: $name sha256 $got, want $sum ($pins)" >&2; exit 1; }
  chmod +x "$tools/$name"
done <"$pins"
for t in "linuxdeploy-$arch.AppImage" "linuxdeploy-plugin-appimage-$arch.AppImage" linuxdeploy-plugin-gtk.sh; do
  [[ -x $tools/$t ]] || { echo "appimage.sh: $t is not pinned in $pins" >&2; exit 1; }
done
export APPIMAGE_EXTRACT_AND_RUN=1 # no FUSE in containers

cp "$bin" "$appdir/usr/bin/sona"
cp "$root/build/linux/dev.coredev.Sona.desktop" "$appdir/usr/share/applications/"
# Icons at every size, for desktop integration (appimaged, AppImageLauncher).
mkdir -p "$appdir/usr/share/icons"
cp -r "$root/build/linux/icons/hicolor" "$appdir/usr/share/icons/"

# The sonames MyGo loads that the AppImage carries (the list in mygo's Linux
# backends: GTK 4 and its stack, the GL loader). Left to the host: the Vulkan
# loader and EGL/GL (above), fontconfig, freetype, harfbuzz and X11 (linuxdeploy's
# exclude list), libgtk4-layer-shell (optional), libsecret and XTest (MyGo's
# keyring and test hooks; Sona uses neither).
sonames=(
  libgtk-4.so.1 libepoxy.so.0
  libcairo.so.2 libgdk_pixbuf-2.0.so.0
  libpangocairo-1.0.so.0 libpangoft2-1.0.so.0
)
libs=()
for so in "${sonames[@]}"; do
  path=$(ldconfig -p | awk -v so="$so" '$1 == so && /x86-64/ {print $NF; exit}')
  [[ -n $path ]] || { echo "appimage.sh: $so not found on the build machine" >&2; exit 1; }
  libs+=(--library "$path")
done

# GStreamer: appsrc ! avdec_aac ! audioconvert ! audioresample ! volume ! pulsesink
# (autoaudiosink as the fallback sink), plus the registry scanner. Motion
# artwork decodes through Sona's own pipeline: playbin3/decodebin3
# (playback), typefind (typefindfunctions), qtdemux (isomp4), h264parse
# (videoparsersbad), videoconvert (videoconvertscale), videoflip
# (videofilter) and avdec_h264 (libav). The bundled set is all GStreamer the
# AppImage sees.
gst_plugins=$(pkg-config --variable=pluginsdir gstreamer-1.0)
gst_scanner="$(pkg-config --variable=pluginscannerdir gstreamer-1.0)/gst-plugin-scanner"
mkdir -p "$appdir/usr/lib/gstreamer-1.0" "$appdir/usr/libexec/gstreamer-1.0"
for p in coreelements app audioconvert audioresample volume autodetect libav pulseaudio \
  playback typefindfunctions isomp4 videoparsersbad videoconvertscale videofilter; do
  cp "$gst_plugins/libgst$p.so" "$appdir/usr/lib/gstreamer-1.0/"
done
cp "$gst_scanner" "$appdir/usr/libexec/gstreamer-1.0/"

# Our own AppRun: the bundled libraries first, GStreamer pointed at the
# bundled plugins only (with a registry of their own so the host's is never
# mixed in), then the GTK plugin's hook (schemas, pixbuf loaders, IM
# modules), then Sona.
cat >"$appdir/AppRun" <<'RUN'
#!/bin/sh
here=$(dirname "$(readlink -f "$0")")
usr="$here/usr"
export APPDIR="$here"
export LD_LIBRARY_PATH="$usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
export GST_PLUGIN_SYSTEM_PATH_1_0="$usr/lib/gstreamer-1.0"
export GST_PLUGIN_PATH_1_0=""
export GST_PLUGIN_SCANNER_1_0="$usr/libexec/gstreamer-1.0/gst-plugin-scanner"
export GST_REGISTRY_1_0="${XDG_CACHE_HOME:-$HOME/.cache}/sona/gstreamer-registry-appimage.bin"
for hook in "$here"/apprun-hooks/*.sh; do
  [ -f "$hook" ] && . "$hook"
done
exec "$usr/bin/sona" "$@"
RUN
chmod +x "$appdir/AppRun"

# Licence notices (as in the deb/rpm/Arch packages).
mkdir -p "$appdir/usr/share/doc/sona"
cp "$root/LICENSE" "$root/internal/playback/widevine/LICENSE.chromium" "$appdir/usr/share/doc/sona/"

# Deploy: the dlopened libraries, the GStreamer plugins' and scanner's
# dependencies, then the GTK plugin; repack with update information, so
# AppImageUpdate can fetch the newest GitHub release (the plugin writes
# <name>.zsync next to the AppImage, a release asset alongside it).
deps=()
for f in "$appdir"/usr/lib/gstreamer-1.0/*.so "$appdir/usr/libexec/gstreamer-1.0/gst-plugin-scanner"; do
  deps+=(--deploy-deps-only "$f")
done
name="sona-$version-$arch.AppImage"
(
  cd "$work"
  NO_STRIP=1 OUTPUT="$name" DEPLOY_GTK_VERSION=4 PATH="$tools:$PATH" \
    LINUXDEPLOY_EXCLUDED_LIBRARIES='libvulkan.so*' \
    LDAI_UPDATE_INFORMATION="gh-releases-zsync|coredev-uk|sona-go|latest|sona-*-$arch.AppImage.zsync" \
    "$tools/linuxdeploy-$arch.AppImage" --appdir "$appdir" \
    --executable "$appdir/usr/bin/sona" \
    --desktop-file "$appdir/usr/share/applications/dev.coredev.Sona.desktop" \
    --icon-file "$root/build/linux/icons/hicolor/512x512/apps/sona.png" --icon-filename sona \
    "${libs[@]}" "${deps[@]}" --plugin gtk --output appimage
)

# linuxdeploy replaced our AppRun with a symlink only if none existed; make
# sure ours is the one that shipped, and that no CDM got in.
[[ -x $appdir/AppRun && ! -L $appdir/AppRun ]] || { echo "appimage.sh: AppRun was replaced" >&2; exit 1; }
if find "$appdir" -iname '*widevine*' | grep -q .; then
  echo "appimage.sh: a Widevine CDM ended up in the AppDir; refusing to package it" >&2
  exit 1
fi
unwanted=$(find "$appdir" \( -iname 'libwebkit*' -o -iname 'libsoup*' -o -iname 'libvulkan*' -o -iname 'libgtk-3*' \))
if [[ -n $unwanted ]]; then
  echo "appimage.sh: WebKitGTK, libsoup, GTK 3 or the Vulkan loader ended up in the AppDir:" "$unwanted" >&2
  exit 1
fi
[[ -e $appdir/usr/lib/libgtk-4.so.1 ]] || { echo "appimage.sh: GTK 4 is not in the AppDir" >&2; exit 1; }
mv "$work/$name" "$out/$name"
mv "$work/$name.zsync" "$out/$name.zsync"
echo "appimage.sh: $out/$name"
