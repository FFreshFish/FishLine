// Package brand centralizes FishLine's product identity, identifiers, protocol
// schemes, environment variable names, open-source metadata, and upstream
// attribution.
//
// This package has zero external dependencies so CLI, core, toolbox, UI, and
// platform adapters can share a single source of truth without import cycles.
package brand

import "strings"

const (
	// Product naming and open-source repository identity.
	// Update Repo / RepoURL / Module when pointing to your own GitHub owner.
	Name        = "FishLine"
	Slug        = "fishline"
	DisplayName = "FishLine"
	Module      = "github.com/FFreshFish/FishLine"
	Repo        = "FFreshFish/FishLine"
	RepoURL     = "https://github.com/FFreshFish/FishLine"
	ReleasesURL = "https://github.com/FFreshFish/FishLine/releases"
	IssuesURL   = "https://github.com/FFreshFish/FishLine/issues"
	Version     = "0.1.6"

	// Platform and bundle identifiers.
	AppID                = "dev.fishline.app"
	IOSBundleID          = "com.fishline.app"
	AndroidPackage       = "com.fishline.app"
	AndroidLauncherAlias = "com.fishline.app.MainActivity"
	CoreBinNameDarwin    = "dev.fishline.app.core.bin"

	// Protocols, discovery, and storage names.
	URLScheme         = "fishline"
	BonjourService    = "_fishline._tcp"
	DataDirName       = "fishline"
	TrayID            = "fishline"
	TunLauncherExe    = "fishline-tun.exe"
	TunStageDirName   = "fishline-tun"
	TunTaskPrefix     = "fishline-tun-"
	ProcessedListener = "fishline-processed"
	ProcessPrefix     = "fishline-process@"
	ProcessSitesName  = "fishline-process-sites"
	ProcessRulesName  = "fishline-process-rules"
	ShellMarker       = "__FISHLINE__"
	Domain            = "fishline.dev"
	LinkPrefix        = "https://fishline.dev/s#"
	PackIndexURL      = "https://fishline.dev/packs/index.json"
	SkinIndexURL      = "https://fishline.dev/skins/index.json"

	// Environment variable names.
	EnvDataDir        = "FISHLINE_DATA_DIR"
	EnvCore           = "FISHLINE_CORE"
	EnvDebugDir       = "FISHLINE_DEBUG_DIR"
	EnvIcons          = "FISHLINE_ICONS"
	EnvContainer      = "FISHLINE_CONTAINER"
	EnvMCPHTTP        = "FISHLINE_MCP_HTTP"
	EnvMCPTLSHosts    = "FISHLINE_MCP_TLS_HOSTS"
	EnvAgent          = "FISHLINE_AGENT"
	EnvBackupPassword = "FISHLINE_BACKUP_PASSWORD"
	EnvQRFile         = "FISHLINE_QR_FILE"
	EnvTestCoreOwner  = "FISHLINE_TEST_CORE_OWNER"
	EnvSkinDev        = "FISHLINE_SKIN_DEV"
	EnvSkinIndex      = "FISHLINE_SKIN_INDEX"
	EnvSkinKey        = "FISHLINE_SKIN_KEY"
	EnvPackIndex      = "FISHLINE_PACK_INDEX"
	EnvPackKey        = "FISHLINE_PACK_KEY"
	EnvOwnerSocket    = "FISHLINE_OWNER_SOCKET"

	// Upstream attribution, references, and privacy commitments.
	UpstreamRepo     = "21stware/bowel"
	UpstreamURL      = "https://github.com/21stware/bowel"
	UpstreamCommit   = "d25e1800d72c7246ef4447d8705f613aef939e99"
	ReferenceRepo    = "appshubcc/Bettbox"
	ReferenceURL     = "https://github.com/appshubcc/Bettbox"
	LicenseNotice    = "Copyright (c) 2026 Willingforce LLC"
	AttributionZH    = "基于 https://github.com/21stware/bowel 修改，并参考 https://github.com/appshubcc/Bettbox 工具箱与节点体验"
	AttributionEN    = "Modified from https://github.com/21stware/bowel with toolbox & proxy UX inspired by https://github.com/appshubcc/Bettbox"
	PrivacyPledgeZH  = "全平台最小权限 · 无广告 · 零后台数据收集 · Age 配置加密保护"
	PrivacyPledgeEN  = "Minimal permissions · No ads · Zero background telemetry · Age encrypted config protection"
	DisclaimerZH     = "本软件为开源免费软件，仅供学习交流等非商业性质的个人测试使用，代理和代理服务商的行为均与本软件无关，同意声明代表您已完全知晓并确认了这一点，如不同意，请选择退出！"
	DisclaimerEN     = "This software is free and open-source, intended strictly for learning, communication, and non-commercial personal testing only. The behavior of proxies and proxy service providers is unrelated to this software. Agreeing to this notice means you fully understand and confirm this; if you do not agree, please exit!"
	DefaultTestURL   = "https://www.gstatic.com/generate_204"
)

// PresetTestURLs are the Bettbox-aligned true-connection latency probe endpoints.
var PresetTestURLs = []string{
	"https://www.gstatic.com/generate_204",
	"https://captive.apple.com",
	"https://www.google.com/generate_204",
	"https://cp.cloudflare.com/generate_204",
	"https://www.apple.com/library/test/success.html",
}

// TunTaskName returns the Windows elevated launcher task name for user SID.
func TunTaskName(sid string) string {
	return TunTaskPrefix + sid
}

// IsLinkScheme reports whether scheme matches FishLine's URL scheme ignoring case.
func IsLinkScheme(scheme string) bool {
	return strings.EqualFold(scheme, URLScheme)
}
