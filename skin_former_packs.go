//go:build !ios

package main

import "embed"

// All original bowel skins are now embedded directly as first-class built-in
// packs in skin_pack.go, so no separate legacy formerFS copy is needed.
var (
	formerFS    embed.FS
	formerSkins []string
)
