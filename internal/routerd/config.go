package routerd

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/FFreshFish/FishLine/internal/brand"
)

// Config governs FishLine's OpenWrt/iStoreOS side-router daemon.
// In default "coexist" mode, fishline-routerd attaches safely to the existing
// Mihomo / OpenClash core without interrupting active LAN traffic or firewall
// rules. In "standalone" mode, fishline-routerd owns the Mihomo binary directly.
type Config struct {
	Listen        string `json:"listen"`
	Mode          string `json:"mode"` // "coexist" | "standalone"
	MihomoAPI     string `json:"mihomoApi"`
	MihomoSecret  string `json:"mihomoSecret"`
	ProxyPort     int    `json:"proxyPort"`
	ProxyAuth     string `json:"proxyAuth,omitempty"` // optional "user:pass" for local mixed_port
	CoreBin       string `json:"coreBin"`
	OpenClashDir  string `json:"openClashDir"`
	ProfilesDir   string `json:"profilesDir"`
	DataDir       string `json:"dataDir"`
	TestURL       string `json:"testUrl"`
	AuthSecret    string `json:"authSecret,omitempty"`
	ActiveProfile string `json:"activeProfile,omitempty"`
	DefaultSkin   string `json:"defaultSkin,omitempty"` // "paper" | "ocean-light" | "ocean-dark"
}

// DefaultConfig returns sensible OpenWrt/iStoreOS defaults and auto-discovers
// live OpenClash/Mihomo UCI parameters when running on a router.
func DefaultConfig() Config {
	cfg := Config{
		Listen:       "0.0.0.0:9098",
		Mode:         "coexist",
		MihomoAPI:    "http://127.0.0.1:9090",
		MihomoSecret: "",
		ProxyPort:    7893,
		CoreBin:      "/etc/openclash/core/clash_meta",
		OpenClashDir: "/etc/openclash/config",
		ProfilesDir:  "/etc/fishline/profiles",
		DataDir:      "/etc/fishline",
		TestURL:      brand.DefaultTestURL,
		DefaultSkin:  "ocean-light",
	}
	cfg.discoverOpenWrt()
	return cfg
}

func uciGet(key string) string {
	out, err := exec.Command("uci", "-q", "get", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (c *Config) discoverOpenWrt() {
	// 1. Read OpenClash runtime settings when present so FishLine works out of the box.
	if port := uciGet("openclash.config.cn_port"); port != "" {
		c.MihomoAPI = "http://127.0.0.1:" + port
	}
	if sec := uciGet("openclash.config.dashboard_password"); sec != "" {
		c.MihomoSecret = sec
	}
	if mp := uciGet("openclash.config.mixed_port"); mp != "" {
		if v, err := strconv.Atoi(mp); err == nil && v > 0 {
			c.ProxyPort = v
		}
	}
	if cp := uciGet("openclash.config.config_path"); cp != "" {
		c.ActiveProfile = cp
	}
	if auth := discoverOpenClashProxyAuth(c.ActiveProfile); auth != "" {
		c.ProxyAuth = auth
	}

	// 2. Override with explicit FishLine UCI config (/etc/config/fishline) if set.
	if v := uciGet("fishline.main.listen"); v != "" {
		c.Listen = v
	}
	if v := uciGet("fishline.main.mode"); v == "coexist" || v == "standalone" {
		c.Mode = v
	}
	if v := uciGet("fishline.main.mihomo_api"); v != "" {
		c.MihomoAPI = v
	}
	if v := uciGet("fishline.main.mihomo_secret"); v != "" {
		c.MihomoSecret = v
	}
	if v := uciGet("fishline.main.proxy_port"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			c.ProxyPort = n
		}
	}
	if v := uciGet("fishline.main.core_bin"); v != "" {
		c.CoreBin = v
	}
	if v := uciGet("fishline.main.openclash_dir"); v != "" {
		c.OpenClashDir = v
	}
	if v := uciGet("fishline.main.profiles_dir"); v != "" {
		c.ProfilesDir = v
	}
	if v := uciGet("fishline.main.data_dir"); v != "" {
		c.DataDir = v
	}
	if v := uciGet("fishline.main.test_url"); v != "" {
		c.TestURL = v
	}
	if v := uciGet("fishline.main.auth_secret"); v != "" {
		c.AuthSecret = v
	}
	if v := uciGet("fishline.main.skin"); v != "" {
		c.DefaultSkin = v
	}

	// 3. Auto-locate Mihomo binary if default path does not exist.
	for _, cand := range []string{c.CoreBin, "/etc/openclash/core/clash_meta", "/etc/openclash/clash", "/usr/bin/mihomo", "/usr/bin/clash"} {
		if cand == "" {
			continue
		}
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			c.CoreBin = cand
			break
		}
	}
}

// ConfigStore persists runtime configuration overrides under <DataDir>/config.json
// and mirrors primary fields back into OpenWrt UCI when available.
type ConfigStore struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

func NewConfigStore(cfg Config) *ConfigStore {
	if cfg.DataDir == "" {
		cfg.DataDir = "/etc/fishline"
	}
	path := filepath.Join(cfg.DataDir, "config.json")
	if raw, err := os.ReadFile(path); err == nil {
		var saved Config
		if json.Unmarshal(raw, &saved) == nil {
			mergeConfig(&cfg, saved)
		}
	}
	return &ConfigStore{path: path, cfg: cfg}
}

func mergeConfig(dst *Config, src Config) {
	if src.Listen != "" {
		dst.Listen = src.Listen
	}
	if src.Mode == "coexist" || src.Mode == "standalone" {
		dst.Mode = src.Mode
	}
	if src.MihomoAPI != "" {
		dst.MihomoAPI = src.MihomoAPI
	}
	if src.MihomoSecret != "" {
		dst.MihomoSecret = src.MihomoSecret
	}
	if src.ProxyPort > 0 {
		dst.ProxyPort = src.ProxyPort
	}
	if src.CoreBin != "" {
		dst.CoreBin = src.CoreBin
	}
	if src.OpenClashDir != "" {
		dst.OpenClashDir = src.OpenClashDir
	}
	if src.ProfilesDir != "" {
		dst.ProfilesDir = src.ProfilesDir
	}
	if src.TestURL != "" {
		dst.TestURL = src.TestURL
	}
	if src.AuthSecret != "" {
		dst.AuthSecret = src.AuthSecret
	}
	if src.DefaultSkin != "" {
		dst.DefaultSkin = src.DefaultSkin
	}
	if src.ActiveProfile != "" {
		dst.ActiveProfile = src.ActiveProfile
	}
}

func (s *ConfigStore) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *ConfigStore) Update(fn func(*Config)) error {
	s.mu.Lock()
	fn(&s.cfg)
	snap := s.cfg
	s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	syncConfigToUCI(snap)
	return nil
}

func syncConfigToUCI(c Config) {
	if _, err := exec.LookPath("uci"); err != nil {
		return
	}
	pairs := [][2]string{
		{"fishline.main.mode", c.Mode},
		{"fishline.main.mihomo_api", c.MihomoAPI},
		{"fishline.main.mihomo_secret", c.MihomoSecret},
		{"fishline.main.proxy_port", strconv.Itoa(c.ProxyPort)},
		{"fishline.main.test_url", c.TestURL},
		{"fishline.main.skin", c.DefaultSkin},
	}
	for _, kv := range pairs {
		if kv[1] == "" {
			continue
		}
		_ = exec.Command("uci", "-q", "set", kv[0]+"="+kv[1]).Run()
	}
	_ = exec.Command("uci", "-q", "commit", "fishline").Run()
}

// ProxyURL returns the authenticated local Mihomo HTTP proxy URL for toolbox probes.
func (c Config) ProxyURL() string {
	if c.ProxyPort <= 0 {
		return ""
	}
	auth := strings.TrimSpace(c.ProxyAuth)
	if auth == "" {
		auth = discoverOpenClashProxyAuth(c.ActiveProfile)
	}
	u := &url.URL{
		Scheme: "http",
		Host:   "127.0.0.1:" + strconv.Itoa(c.ProxyPort),
	}
	if user, pass, ok := strings.Cut(auth, ":"); ok && user != "" {
		u.User = url.UserPassword(user, pass)
	}
	return u.String()
}

// discoverOpenClashProxyAuth inspects OpenClash's active runtime YAML
// (/etc/openclash/<basename>) and UCI authentication sections so router-local
// toolbox probes authenticate cleanly without hitting HTTP 407.
func discoverOpenClashProxyAuth(activeConfigPath string) string {
	candidates := []string{}
	if activeConfigPath != "" {
		base := filepath.Base(activeConfigPath)
		candidates = append(candidates, filepath.Join("/etc/openclash", base), activeConfigPath)
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var doc struct {
			Authentication []string `yaml:"authentication"`
		}
		if yaml.Unmarshal(raw, &doc) == nil && len(doc.Authentication) > 0 {
			for _, entry := range doc.Authentication {
				if strings.Contains(entry, ":") {
					return strings.TrimSpace(entry)
				}
			}
		}
	}
	if u := uciGet("openclash.@authentication[0].username"); u != "" {
		p := uciGet("openclash.@authentication[0].password")
		return u + ":" + p
	}
	return ""
}
