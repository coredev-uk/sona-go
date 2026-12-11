#!/usr/bin/env bash
# Smoke test for one release artifact on a clean distro container; run by
# release.sh with the packages mounted at /pkg.
#
#   smoke.sh deb        # Ubuntu/Debian: install the .deb with its declared deps
#   smoke.sh rpm        # Fedora: install the .rpm with its declared deps
#   smoke.sh appimage   # Fedora: run the AppImage with no GTK installed
#   smoke.sh arch       # Arch Linux: install the .pkg.tar.zst with its declared deps
#
# Passes when `sona --version` prints SONA_VERSION (when set), `sona status`
# says Sona isn't running (exit status 3) and the packages carry the
# command's completions and manual page, the binary
# resolves every shared library, the GStreamer elements the playback host
# needs exist, and the app, run headless under Xvfb, creates its window and
# logs its first paint (MyGo's CPU renderer, MYGO_GPU=0).
#
# MyGo loads GTK 4 (>= 4.14), libepoxy, EGL and the Vulkan loader by soname
# (purego), so ldd never lists them: the smoke test checks each one resolves,
# from the package's declared dependencies or from the AppImage (which bundles
# GTK 4 and libepoxy, and leaves EGL and the Vulkan loader to the host).
set -euo pipefail
kind=$1
smoke_name="smoke($kind)"
# build/lib/smoke.sh, which release.sh mounts beside this script.
# shellcheck source=../../lib/smoke.sh
. "$(dirname "$0")/smoke-lib.sh"

# libepoxy aborts at start without libOpenGL or libGL, and the distro images
# carry neither: the package's Depends must bring one in. Checked straight
# after the install, before the test's own tools (Xvfb) could add GL.
check_gl() {
  local cache
  ldconfig
  cache=$(ldconfig -p)
  grep -qE 'libOpenGL\.so\.0|libGL\.so\.1' <<<"$cache" || fail "neither libOpenGL.so.0 nor libGL.so.1 installed by the package's dependencies"
}

case $kind in
deb)
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  # Only the package's declared Depends (no Recommends): proves they suffice.
  apt-get install -y -qq --no-install-recommends /pkg/sona_*.deb >/dev/null
  check_gl
  # What the test itself needs: Xvfb is the display.
  apt-get install -y -qq --no-install-recommends xvfb xauth dbus >/dev/null
  # Run last, after the app's first paint: the bad plugins stand in for a
  # user who took the Recommends for motion artwork (h264parse is checked
  # below), and gst-inspect for the element checks.
  add_optional() { apt-get install -y -qq --no-install-recommends gstreamer1.0-tools gstreamer1.0-plugins-bad >/dev/null; }
  exe=/usr/bin/sona
  contents() { dpkg-deb -c /pkg/sona_*.deb | awk '{print $6}' | sed 's|^\./|/|'; }
  ;;
rpm)
  dnf install -y -q --setopt=install_weak_deps=False /pkg/sona-*.rpm
  check_gl
  dnf install -y -q --setopt=install_weak_deps=False xorg-x11-server-Xvfb xorg-x11-xauth dbus-daemon which
  # Run after the app's first paint; see the deb.
  add_optional() { dnf install -y -q --setopt=install_weak_deps=False gstreamer1-plugins-base-tools gstreamer1-plugins-bad-free; }
  exe=/usr/bin/sona
  contents() { rpm -qlp /pkg/sona-*.rpm; }
  ;;
appimage)
  # Only what any desktop has: X/Xvfb, D-Bus, fonts, and the libraries the
  # AppImage excludelist leaves to the host (fontconfig, EGL/GLES, the
  # Wayland client, fribidi, ALSA) and the Vulkan loader, which appimage.sh
  # excludes too. No GTK or GStreamer from the distro; the AppImage must
  # bring them.
  dnf install -y -q --setopt=install_weak_deps=False xorg-x11-server-Xvfb xorg-x11-xauth dbus-daemon which findutils file \
    fontconfig dejavu-sans-fonts libwayland-client libglvnd-egl libglvnd-gles mesa-libEGL fribidi alsa-lib vulkan-loader
  cp /pkg/sona-*.AppImage /tmp/sona.AppImage
  chmod +x /tmp/sona.AppImage
  (cd /tmp && ./sona.AppImage --appimage-extract >/dev/null)
  root=/tmp/squashfs-root
  find "$root" -iname '*widevine*' | grep -q . && fail "AppImage contains a Widevine CDM"
  exe=$root/AppRun
  ;;
arch)
  pacman -Syu --noconfirm --noprogressbar >/dev/null
  # gst-plugins-bad stands in for a user who took the optdepends for motion
  # artwork: its h264parse is checked below.
  pacman -S --noconfirm --noprogressbar --needed base-devel namcap xorg-server-xvfb xorg-xauth dbus which gst-plugins-bad >/dev/null
  if [[ -f /pkg/aur/PKGBUILD ]]; then
    # The AUR sona-bin route: makepkg (as a user) repackages the release's
    # Arch package, with the release file standing in for the download.
    useradd -m builder
    install -d -o builder /tmp/aur
    install -o builder /pkg/aur/PKGBUILD /pkg/aur/.SRCINFO /pkg/aur/LICENSE /tmp/aur/
    # The PKGBUILD saves the download under the name its noextract gives.
    install -o builder /pkg/sona-*.pkg.tar.zst "/tmp/aur/$(sed -n 's/^\tnoextract = //p' /pkg/aur/.SRCINFO)"
    cd /tmp/aur
    runuser -u builder -- makepkg --printsrcinfo | diff -u .SRCINFO - || fail ".SRCINFO is not makepkg's"
    # --nodeps: the builder cannot install packages; repackaging needs none
    # of the runtime depends, and pacman -U below resolves them from the repos.
    runuser -u builder -- makepkg --nodeps --noconfirm >/dev/null || fail "makepkg"
    pkgfile=$(echo /tmp/aur/sona-bin-*.pkg.tar.zst)
    # namcap on the PKGBUILD and the built package: any error or warning
    # fails, except the run-time dependencies it cannot see. MyGo loads GTK
    # by soname (purego) and GStreamer loads its plugins, so namcap calls
    # them "may not be needed"; they are needed, and listed by name here.
    namcap_allowed=(gtk4 vulkan-icd-loader gst-plugins-base gst-plugins-good gst-libav)
    check_namcap() { # file...: namcap's output, minus the documented false positives
      local out line dep allowed re
      out=$(runuser -u builder -- namcap "$@" 2>&1) || fail "namcap failed: $out"
      echo "$out"
      while IFS= read -r line; do
        [[ $line == *" E: "* || $line == *" W: "* ]] || continue
        allowed=
        re="Dependency included, but may not be needed \\('([^']+)'\\)"
        if [[ $line =~ $re ]]; then
          for dep in "${namcap_allowed[@]}"; do [[ $dep == "${BASH_REMATCH[1]}" ]] && allowed=1; done
        fi
        [[ -n $allowed ]] || fail "namcap: $line"
      done <<<"$out"
    }
    # Installed first: namcap resolves the binary's libraries against the
    # installed dependencies, and reports them uninstalled otherwise.
    pacman -U --noconfirm --noprogressbar "$pkgfile" >/dev/null
    check_namcap /tmp/aur/PKGBUILD
    check_namcap "$pkgfile"
    [[ -f /usr/share/licenses/sona-bin/LICENSE.chromium ]] || fail "licence notice missing"
    cd /
  else
    pacman -U --noconfirm --noprogressbar /pkg/sona-*.pkg.tar.zst >/dev/null
    pkgfile=$(echo /pkg/sona-*.pkg.tar.zst)
  fi
  exe=/usr/bin/sona
  contents() { bsdtar -tf "$pkgfile" | sed 's|^|/|'; }
  ;;
*) fail "unknown kind" ;;
esac

if [[ -n ${SONA_VERSION:-} ]]; then
  check_version "$SONA_VERSION" "$exe"
fi

# The command line: no Sona runs here (no session bus either), so status
# says so with exit status 3.
rc=0
out=$("$exe" status 2>&1) || rc=$?
[[ $rc == 3 && $out == "Sona isn't running" ]] || fail "sona status printed '$out' (exit $rc), want 'Sona isn't running' (exit 3)"
"$exe" help >/dev/null || fail "sona help failed"
# The completions and the manual page are in the package. Checked in its
# file list, not on disk: the distro images drop documentation on install
# (Ubuntu's dpkg path-exclude for /usr/share/man, Fedora's nodocs, Arch's
# NoExtract), as a desktop install does not.
if [[ $kind != appimage ]]; then
  list=$(contents)
  for f in /usr/share/bash-completion/completions/sona /usr/share/zsh/site-functions/_sona \
    /usr/share/fish/vendor_completions.d/sona.fish /usr/share/man/man1/sona.1.gz; do
    grep -qxF "$f" <<<"$list" || fail "$f not in the package"
  done
fi

# Every shared library resolves.
if [[ $kind == appimage ]]; then
  missing=$(cd "$root/usr/lib" && LD_LIBRARY_PATH="$root/usr/lib" ldd "$root/usr/bin/sona" | grep 'not found' || true)
else
  missing=$(ldd "$exe" | grep 'not found' || true)
fi
[[ -z $missing ]] || fail "unresolved libraries: $missing"

# The libraries MyGo loads by soname: each must resolve on this clean
# system (installed by the package's dependencies) or be bundled.
sonames=(libgtk-4.so.1 libepoxy.so.0)
if [[ $kind == appimage ]]; then
  for so in "${sonames[@]}"; do
    [[ -e $root/usr/lib/$so ]] || fail "$so not bundled"
  done
  find "$root" \( -iname 'libwebkit*' -o -iname 'libsoup*' -o -iname 'libgtk-3*' -o -iname 'libvulkan*' \) | grep -q . && fail "AppImage bundles WebKitGTK, libsoup, GTK 3 or the Vulkan loader"
else
  sonames+=(libEGL.so.1 libvulkan.so.1)
  ldconfig # a container may not have run the distro's cache hook after the install
  # Captured first: `grep -q` closing the pipe early makes ldconfig die of
  # SIGPIPE, which pipefail reports as a missing library.
  cache=$(ldconfig -p)
  for so in "${sonames[@]}"; do
    grep -qF "$so" <<<"$cache" || fail "$so not installed by the package's dependencies"
  done
  # GTK 4 is loaded, never linked; the binary has no WebKitGTK or libsoup 3 either.
  if ldd "$exe" | grep -qE 'libgtk-|libwebkit|libsoup|libvulkan'; then fail "binary links GTK, WebKitGTK, libsoup or the Vulkan loader"; fi
  # Built with mygo_nowebview (contributing/platforms): no WebKitGTK loader.
  if grep -qa libwebkitgtk "$exe"; then fail "binary holds MyGo's WebKitGTK loader: build it with mygo_nowebview"; fi
fi

# Run it headless under Xvfb: MyGo's CPU renderer (MYGO_GPU=0), as no GPU
# is here, and private mode so nothing reaches Apple's servers or a
# scrobbler. The log path is the same on every platform: ~/.local/state.
# On the deb and rpm this runs before the optional packages are added, so it
# sees the package's hard dependencies alone (plus Xvfb, which may itself
# pull in libgl: hence check_gl right after the install).
run_app() {
  export HOME=/tmp/home XDG_RUNTIME_DIR=/tmp/run
  mkdir -p "$HOME" "$XDG_RUNTIME_DIR"
  chmod 700 "$XDG_RUNTIME_DIR"
  export MYGO_GPU=0 LIBGL_ALWAYS_SOFTWARE=1 SONA_PRIVATE=1
  log=$HOME/.local/state/sona/sona.log
  timeout 40 dbus-run-session -- xvfb-run -a -s "-screen 0 1280x800x24" "$exe" >/tmp/sona.out 2>&1 &
  pid=$!
  wait_for_log "$log" '"startup: first paint"' 35 "$pid" || true
  stop_app "$pid"

  grep -q '"startup: process start"' "$log" 2>/dev/null || { cat /tmp/sona.out; fail "no startup log"; }
  grep -q '"startup: window created"' "$log" || { cat /tmp/sona.out "$log"; fail "window not created"; }
  grep -q '"startup: first paint"' "$log" || { cat /tmp/sona.out "$log"; fail "no first paint"; }
  echo "smoke($kind): log excerpt:"
  grep -o '"msg":"startup[^"]*"[^}]*' "$log" | head -8
}
if [[ $kind == deb || $kind == rpm ]]; then
  run_app
  add_optional
else
  run_app
fi

# GStreamer elements for appsrc ! avdec_aac ! audioconvert ! audioresample ! volume ! <sink>,
# and what Sona's motion artwork pipeline needs: playbin3/decodebin3
# (playback), typefind, qtdemux (isomp4), h264parse (videoparsersbad),
# videoconvert (videoconvertscale), videoflip (videofilter), avdec_h264 (libav).
if [[ $kind == appimage ]]; then
  # The bundled registry: scan the bundled plugin dir with the bundled scanner.
  for p in app libav audioconvert audioresample volume pulseaudio \
    playback typefindfunctions isomp4 videoparsersbad videoconvertscale videofilter; do
    [[ -f $root/usr/lib/gstreamer-1.0/libgst$p.so ]] || fail "plugin $p not bundled"
  done
  missing=$(cd "$root/usr/lib" && for f in gstreamer-1.0/*.so; do LD_LIBRARY_PATH="$root/usr/lib" ldd "$f" | grep 'not found' || true; done)
  [[ -z $missing ]] || fail "plugin libraries unresolved: $missing"
else
  for e in appsrc avdec_aac audioconvert audioresample volume \
    playbin3 decodebin3 qtdemux h264parse videoconvert videoflip; do
    gst-inspect-1.0 "$e" >/dev/null 2>&1 || fail "GStreamer element $e missing"
  done
  # Fedora's gst-libav is built on ffmpeg-free, which has no H.264 decoder:
  # motion artwork needs RPM Fusion's there (Diagnostics says so).
  if gst-inspect-1.0 avdec_h264 >/dev/null 2>&1; then
    echo "smoke($kind): avdec_h264 present"
  elif [[ $kind == rpm ]]; then
    echo "smoke($kind): no avdec_h264 (ffmpeg-free); motion artwork needs RPM Fusion's gst-libav"
  else
    fail "GStreamer element avdec_h264 missing"
  fi
  gst-inspect-1.0 pipewiresink >/dev/null 2>&1 || gst-inspect-1.0 pulsesink >/dev/null 2>&1 || fail "no PipeWire/Pulse sink"
fi

echo "smoke($kind): PASS"
