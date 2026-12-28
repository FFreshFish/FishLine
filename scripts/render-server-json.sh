#!/usr/bin/env bash
# Prints the server.json that publishes a release's MCPB bundle to the MCP
# Registry as io.github.fish/fish (.github/workflows/mcp-registry.yml).
#
#   scripts/render-server-json.sh 0.4.7 <sha256 of fish-0.4.7.mcpb> >server.json
set -euo pipefail
VERSION="$1"
SHA256="$2"

cat <<EOF
{
  "\$schema": "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
  "name": "io.github.fish/fish",
  "title": "fish",
  "description": "Read and troubleshoot fish, a mihomo (Clash Meta) proxy client; changes ask you first.",
  "websiteUrl": "https://fish.dev/en/",
  "repository": {
    "url": "https://github.com/fish/fish",
    "source": "github"
  },
  "icons": [
    {
      "src": "https://fish.dev/icon.png",
      "mimeType": "image/png",
      "sizes": ["256x256"]
    }
  ],
  "version": "$VERSION",
  "packages": [
    {
      "registryType": "mcpb",
      "identifier": "https://github.com/fish/fish/releases/download/v$VERSION/fish-$VERSION.mcpb",
      "fileSha256": "$SHA256",
      "transport": {
        "type": "stdio"
      }
    }
  ]
}
EOF
