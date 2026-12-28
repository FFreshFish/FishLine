#!/usr/bin/env bash
# Repackages a Debian package from `mygo build` as an rpm, so that both install
# the same files and run the same script when removed (scripts/linux-postrm.sh).
# Needs dpkg-deb and nfpm.
#
#   scripts/build-rpm.sh build/linux-amd64/fishline_0.2.0_amd64.deb build/linux-amd64
set -euo pipefail
DEB="$1"
OUT="$2"
HERE="$(cd "$(dirname "$0")" && pwd)"

WORK="$(mktemp -d)"; trap 'rm -rf "$WORK"' EXIT
dpkg-deb -x "$DEB" "$WORK/root"

# nfpm maps amd64 and arm64 to x86_64 and aarch64 itself. Only the files of the
# app are listed under /usr/share: a tree there would make the rpm own
# directories that belong to the system.
cat >"$WORK/nfpm.yaml" <<EOF
name: fishline
version: "$(dpkg-deb -f "$DEB" Version)"
release: 1
arch: $(dpkg-deb -f "$DEB" Architecture)
platform: linux
section: Applications/Internet
vendor: fishline
homepage: https://github.com/FFreshFish/FishLine
license: PolyForm-Noncommercial-1.0.0
description: $(dpkg-deb -f "$DEB" Description | head -1)
depends:
  - (gtk4 >= 4.14 or libgtk-4-1 >= 4.14)
contents:
  - src: $WORK/root/opt/fishline
    dst: /opt/fishline
    type: tree
  - src: $WORK/root/usr/share/applications/fishline.desktop
    dst: /usr/share/applications/fishline.desktop
  - src: $WORK/root/usr/share/icons/hicolor/256x256/apps/fishline.png
    dst: /usr/share/icons/hicolor/256x256/apps/fishline.png
  - src: $WORK/root/usr/share/icons/hicolor/512x512/apps/fishline.png
    dst: /usr/share/icons/hicolor/512x512/apps/fishline.png
scripts:
  postremove: $HERE/linux-postrm.sh
EOF

mkdir -p "$OUT"
nfpm package --config "$WORK/nfpm.yaml" --packager rpm --target "$OUT"
