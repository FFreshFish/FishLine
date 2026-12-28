#!/usr/bin/env bash
# Prints the Homebrew cask of a release, for Casks/fishline.rb in
# FishLine/homebrew-tap.
#
#   scripts/render-cask.sh 0.2.0 <sha256 of the arm64 dmg> <sha256 of the amd64 dmg> >Casks/fishline.rb
set -euo pipefail
VERSION="$1"
ARM64="$2"
AMD64="$3"

cat <<EOF
cask "fishline" do
  arch arm: "arm64", intel: "amd64"

  version "$VERSION"
  sha256 arm:   "$ARM64",
         intel: "$AMD64"

  url "https://github.com/FFreshFish/FishLine/releases/download/v#{version}/fishline-#{version}-#{arch}.dmg"
  name "fishline"
  desc "Desktop client for mihomo"
  homepage "https://fishline.dev/"

  livecheck do
    url :url
    strategy :github_latest
  end

  auto_updates true
  depends_on macos: :monterey

  app "fishline.app"
  binary "#{appdir}/fishline.app/Contents/MacOS/fishline"

  uninstall quit: "dev.fishline.app"

  zap trash: "~/Library/Application Support/fishline"
end
EOF
