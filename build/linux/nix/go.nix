# Go 1.27.5, on the pinned nixpkgs' Go 1.27 build. go.mod names 1.27.5 (the
# December 2026 security release: GO-2026-7037, -7038, -7039, -7049, -7051 and
# -7052 in net/http, encoding/json and mime/multipart), and the pinned
# nixos-unstable ships 1.27.3; moving the whole pin would rebuild GTK,
# GStreamer and the rest. This takes the source tarball of 1.27.5 (SHA-256 from
# https://go.dev/dl/?mode=json) and builds it with nixpkgs' recipe. Delete this
# file, and its three users (devenv.nix, package.nix, tests/vm via
# package.nix), when the pinned nixpkgs' go_1_27 is 1.27.5 or newer ("Pinned
# inputs" in docs/maintainers/repository.md).
{ go_1_27, fetchurl }:
go_1_27.overrideAttrs (_: rec {
  version = "1.27.5";
  src = fetchurl {
    url = "https://go.dev/dl/go${version}.src.tar.gz";
    hash = "sha256-cri6xmlmaxpycG8HA7q/iTbzFhg6/UzcR5rbKlmzR3k=";
  };
})
