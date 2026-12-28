// Package brand centralizes Fish's product identity, identifiers, protocol
// schemes, environment variable names, and upstream attribution.
//
// This package has zero external dependencies so CLI, core, UI, and platform
// adapters can share a single source of truth without creating import cycles.
package brand

import "strings"

const (
	// Product naming.
	Name        = "Fish"
	Slug        = "fish"
	DisplayName = "Fish"
	Module      = "github.com/fish/fish"
	Version     = "0.1.0"

	// Platform and bundle identifiers.
	AppID                = "dev.fish.app"
	IOSBundleID          = "com.fish.app"
	AndroidPackage       = "com.fish.app"
	AndroidLauncherAlias = "com.fish.app.MainActivity"
	CoreBinNameDarwin    = "dev.fish.app.core.bin"

	// Protocols, discovery, and storage names.
	URLScheme         = "fish"
	BonjourService    = "_fish._tcp"
	DataDirName       = "fish"
	TrayID            = "fish"
	TunLauncherExe    = "fish-tun.exe"
	TunStageDirName   = "fish-tun"
	TunTaskPrefix     = "fish-tun-"
	ProcessedListener = "fish-processed"
	ProcessPrefix     = "fish-process@"
	ProcessSitesName  = "fish-process-sites"
	ProcessRulesName  = "fish-process-rules"
	ShellMarker       = "__FISH__"
	Domain            = "fish.dev"
	LinkPrefix        = "https://fish.dev/s#"
	PackIndexURL      = "https://fish.dev/packs/index.json"
	SkinIndexURL      = "https://fish.dev/skins/index.json"
	Repo              = "fish/fish"

	// Environment variable names.
	EnvDataDir        = "FISH_DATA_DIR"
	EnvCore           = "FISH_CORE"
	EnvDebugDir       = "FISH_DEBUG_DIR"
	EnvIcons          = "FISH_ICONS"
	EnvContainer      = "FISH_CONTAINER"
	EnvMCPHTTP        = "FISH_MCP_HTTP"
	EnvMCPTLSHosts    = "FISH_MCP_TLS_HOSTS"
	EnvAgent          = "FISH_AGENT"
	EnvBackupPassword = "FISH_BACKUP_PASSWORD"
	EnvQRFile         = "FISH_QR_FILE"
	EnvTestCoreOwner  = "FISH_TEST_CORE_OWNER"
	EnvSkinDev        = "FISH_SKIN_DEV"
	EnvSkinIndex      = "FISH_SKIN_INDEX"
	EnvSkinKey        = "FISH_SKIN_KEY"
	EnvPackIndex      = "FISH_PACK_INDEX"
	EnvPackKey        = "FISH_PACK_KEY"
	EnvOwnerSocket    = "FISH_OWNER_SOCKET"

	// Upstream attribution and licensing (PolyForm Noncommercial 1.0.0).
	UpstreamRepo   = "21stware/bowel"
	UpstreamURL    = "https://github.com/21stware/bowel"
	UpstreamCommit = "d25e1800d72c7246ef4447d8705f613aef939e99"
	LicenseNotice  = "Copyright (c) 2026 Willingforce LLC"
	AttributionZH  = "基于 https://github.com/21stware/bowel 修改"
	AttributionEN  = "Modified from https://github.com/21stware/bowel"
)

// TunTaskName returns the Windows elevated launcher task name for user SID.
func TunTaskName(sid string) string {
	return TunTaskPrefix + sid
}

// IsLinkScheme reports whether scheme matches Fish's URL scheme ignoring case.
func IsLinkScheme(scheme string) bool {
	return strings.EqualFold(scheme, URLScheme)
}
