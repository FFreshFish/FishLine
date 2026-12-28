#!/usr/bin/env bash
# Prints the Homebrew cask of a release, for Casks/fish.rb in
# fish/homebrew-tap.
#
#   scripts/render-cask.sh 0.2.0 <sha256 of the arm64 dmg> <sha256 of the amd64 dmg> >Casks/fish.rb
set -euo pipefail
VERSION="$1"
ARM64="$2"
AMD64="$3"

cat <<EOF
cask "fish" do
  arch arm: "arm64", intel: "amd64"

  version "$VERSION"
  sha256 arm:   "$ARM64",
         intel: "$AMD64"

  url "https://github.com/fish/fish/releases/download/v#{version}/fish-#{version}-#{arch}.dmg"
  name "fish"
  desc "Desktop client for mihomo"
  homepage "https://fish.dev/"

  livecheck do
    url :url
    strategy :github_latest
  end

  auto_updates true
  depends_on macos: :monterey

  app "fish.app"
  binary "#{appdir}/fish.app/Contents/MacOS/fish"

  uninstall quit: "dev.fish.app"

  zap trash: "~/Library/Application Support/fish"
end
EOF
