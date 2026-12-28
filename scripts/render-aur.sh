#!/usr/bin/env bash
# Writes the PKGBUILD and .SRCINFO of the fish-bin AUR package, which unpacks
# the release's Debian packages. MyGo's own PKGBUILD covers one architecture
# and builds from local files, which the AUR cannot use. Also writes
# fish-bin.install, which runs scripts/linux-postrm.sh when the package is
# removed.
#
#   scripts/render-aur.sh 0.2.0 <sha256 of amd64 .deb> <sha256 of arm64 .deb> out
set -euo pipefail
VERSION="$1"
SHA_AMD64="$2"
SHA_ARM64="$3"
OUT="$4"

DESC="A desktop client for mihomo"
URL="https://github.com/fish/fish"
LICENSE="PolyForm-Noncommercial-1.0.0"
HERE="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$OUT"

# pacman calls post_remove only when the package goes, not on an upgrade.
{
	echo 'post_remove() {'
	echo "	/bin/sh -c '$(grep -v '^#' "$HERE/linux-postrm.sh" | sed "s/'/'\\\\''/g")' sh remove"
	echo '}'
} >"$OUT/fish-bin.install"

cat >"$OUT/PKGBUILD" <<EOF
# Maintainer: Fish <https://github.com/fish/fish>
# Updated by the release workflow of $URL
pkgname=fish-bin
pkgver=$VERSION
pkgrel=1
pkgdesc='$DESC'
arch=('x86_64' 'aarch64')
url='$URL'
license=('$LICENSE')
depends=('gtk4>=1:4.14')
provides=('fish')
conflicts=('fish')
options=('!strip' '!debug')
install=fish-bin.install
source_x86_64=("fish_\${pkgver}_amd64.deb::$URL/releases/download/v\${pkgver}/fish_\${pkgver}_amd64.deb")
source_aarch64=("fish_\${pkgver}_arm64.deb::$URL/releases/download/v\${pkgver}/fish_\${pkgver}_arm64.deb")
sha256sums_x86_64=('$SHA_AMD64')
sha256sums_aarch64=('$SHA_ARM64')

package() {
	tar -xf data.tar.* -C "\$pkgdir"
}
EOF

cat >"$OUT/.SRCINFO" <<EOF
pkgbase = fish-bin
	pkgdesc = $DESC
	pkgver = $VERSION
	pkgrel = 1
	url = $URL
	arch = x86_64
	arch = aarch64
	license = $LICENSE
	depends = gtk4>=1:4.14
	provides = fish
	conflicts = fish
	options = !strip
	options = !debug
	install = fish-bin.install
	source_x86_64 = fish_${VERSION}_amd64.deb::$URL/releases/download/v$VERSION/fish_${VERSION}_amd64.deb
	sha256sums_x86_64 = $SHA_AMD64
	source_aarch64 = fish_${VERSION}_arm64.deb::$URL/releases/download/v$VERSION/fish_${VERSION}_arm64.deb
	sha256sums_aarch64 = $SHA_ARM64

pkgname = fish-bin
EOF
