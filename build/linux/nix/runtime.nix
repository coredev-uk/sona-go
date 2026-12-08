# What Sona needs at run time, shared by both Nix packages (package.nix,
# built from the checkout, and release.nix, the published release): MyGo
# loads GTK 4 (4.14 or later), Pango, the Vulkan loader, EGL and epoxy by
# soname, and GStreamer finds its plugins on GST_PLUGIN_SYSTEM_PATH_1_0, so
# the wrapper sets both (`wrapProgram $out/bin/sona ${wrapperArgs}`). The
# loader finds the GPU's driver in /run/opengl-driver (on NixOS) like EGL
# does; with no device MyGo draws on the CPU. The tray is MyGo's own
# StatusNotifierItem over D-Bus and GTK 4's AT-SPI bridge is D-Bus too: no
# library for either. Nix has no recommends: the bad plugins stay in the
# closure, which installs whole.
{
  lib,
  gtk4,
  glib,
  pango,
  cairo,
  gdk-pixbuf,
  harfbuzz,
  fontconfig,
  freetype,
  vulkan-loader,
  libepoxy,
  libglvnd,
  libx11,
  gst_all_1,
  pipewire,
}:

let
  gst = gst_all_1;
  # The GStreamer set devenv.nix uses; the binary links the first two.
  gstreamer = [
    gst.gstreamer
    gst.gst-plugins-base
    gst.gst-plugins-good
    gst.gst-plugins-bad
    gst.gst-libav
    pipewire
  ];
  uiLibs = [
    gtk4
    glib
    pango
    cairo
    gdk-pixbuf
    harfbuzz
    fontconfig.lib
    freetype
    vulkan-loader
    libepoxy
    libglvnd
    libx11
  ];
in
{
  inherit gstreamer;
  wrapperArgs = lib.escapeShellArgs [
    "--prefix"
    "LD_LIBRARY_PATH"
    ":"
    "${lib.makeLibraryPath uiLibs}:/run/opengl-driver/lib"
    "--prefix"
    "GST_PLUGIN_SYSTEM_PATH_1_0"
    ":"
    (lib.makeSearchPathOutput "lib" "lib/gstreamer-1.0" gstreamer)
  ];
}
