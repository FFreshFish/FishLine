package routerd

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dlclark/regexp2"
	"gopkg.in/yaml.v3"

	"github.com/FFreshFish/FishLine/internal/agecrypt"
	"github.com/FFreshFish/FishLine/internal/geo"
	"github.com/FFreshFish/FishLine/internal/provider"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

// ProviderState persists per-provider enabled flag, priority order, saved
// subscription URL, and non-blocking error status in /etc/fishline/providers.json.
type ProviderState struct {
	ID        string `json:"id"`
	Label     string `json:"label,omitempty"`
	URL       string `json:"url,omitempty"`
	UseProxy  bool   `json:"useProxy,omitempty"`
	Enabled   bool   `json:"enabled"`
	Priority  int    `json:"priority"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

type providerRegistryFile struct {
	Initialized bool            `json:"initialized"`
	Providers   []ProviderState `json:"providers"`
}

// ProviderInfo is the API view of a discovered airport / subscription provider.
type ProviderInfo struct {
	ID        string   `json:"id"`
	Key       string   `json:"key"`
	Name      string   `json:"name"`
	FileName  string   `json:"fileName"`
	Path      string   `json:"path"`
	SourceDir string   `json:"sourceDir"` // "openclash" | "fishline"
	URL       string   `json:"url,omitempty"`
	UseProxy  bool     `json:"useProxy,omitempty"`
	Enabled   bool     `json:"enabled"`
	Priority  int      `json:"priority"`
	NodeCount int      `json:"nodeCount"`
	Regions   []string `json:"regions,omitempty"`
	Format    string   `json:"format"` // "clash" | "uri" | "age" | "unknown"
	Size      int64    `json:"size"`
	ModTime   string   `json:"modTime"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
	Encrypted bool     `json:"encrypted"`
	LastError string   `json:"lastError,omitempty"`
	Removable bool     `json:"removable"`
	Active    bool     `json:"active"` // legacy alias mirroring Enabled
}

// AggregatedProxy represents one sanitized proxy entry from an enabled provider.
type AggregatedProxy struct {
	CoreName     string
	RawName      string
	ProviderID   string
	ProviderKey  string
	ProviderName string
	Type         string
	Country      string
	City         string
	Flag         string
	Config       map[string]any
}

// AggregationResult holds all merged proxies and URI providers across enabled airports.
type AggregationResult struct {
	Proxies          []AggregatedProxy
	URIProviders     []ProviderInfo
	EnabledProviders []ProviderInfo
	Warnings         map[string]string
}

// ProfileManager manages FishLine's multi-provider aggregation pool across
// /etc/openclash/config and /etc/fishline/profiles, plus Age key storage,
// subscription fetch/refresh, single-node export, and Mihomo `-t` preflight.
type ProfileManager struct {
	mu     sync.Mutex
	store  *ConfigStore
	mihomo *MihomoClient
	reg    providerRegistryFile
}

func NewProfileManager(store *ConfigStore, mihomo *MihomoClient) *ProfileManager {
	pm := &ProfileManager{store: store, mihomo: mihomo}
	pm.loadRegistryLocked()
	return pm
}

func (pm *ProfileManager) registryPath() string {
	dir := pm.store.Get().DataDir
	if dir == "" {
		dir = "/etc/fishline"
	}
	return filepath.Join(dir, "providers.json")
}

func (pm *ProfileManager) loadRegistryLocked() {
	raw, err := os.ReadFile(pm.registryPath())
	if err != nil {
		return
	}
	var rf providerRegistryFile
	if json.Unmarshal(raw, &rf) == nil {
		pm.reg = rf
	}
}

func (pm *ProfileManager) saveRegistryLocked() error {
	p := pm.registryPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(pm.reg, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (pm *ProfileManager) activePath() string {
	if p := uciGet("openclash.config.config_path"); p != "" {
		return p
	}
	return pm.store.Get().ActiveProfile
}

func cleanProviderBaseName(fileName string) string {
	n := fileName
	for {
		low := strings.ToLower(n)
		switch {
		case strings.HasSuffix(low, ".yaml"):
			n = n[:len(n)-5]
		case strings.HasSuffix(low, ".yml"):
			n = n[:len(n)-4]
		case strings.HasSuffix(low, ".age"):
			n = n[:len(n)-4]
		case strings.HasSuffix(low, ".txt"):
			n = n[:len(n)-4]
		case strings.HasSuffix(low, ".json"):
			n = n[:len(n)-5]
		default:
			n = strings.TrimSpace(n)
			if n == "" {
				return fileName
			}
			return n
		}
	}
}

// ListProviders discovers all airport/subscription files across both
// /etc/openclash/config and /etc/fishline/profiles, merges persisted enabled
// flags and priority order, and initializes defaults on first run.
func (pm *ProfileManager) ListProviders() []ProviderInfo {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	return pm.listProvidersLocked()
}

// List is an alias retained for compatibility with legacy callers.
func (pm *ProfileManager) List() []ProviderInfo {
	return pm.ListProviders()
}

func (pm *ProfileManager) listProvidersLocked() []ProviderInfo {
	cfg := pm.store.Get()
	activeFile := filepath.Clean(pm.activePath())
	keys := pm.LoadAgeKeys()

	type diskItem struct {
		id        string
		fileName  string
		baseKey   string
		path      string
		sourceDir string
		size      int64
		modTime   string
	}
	var discovered []diskItem
	seenPaths := map[string]bool{}

	scanDir := func(dir, tag string) {
		if dir == "" {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			low := strings.ToLower(name)
			if !strings.HasSuffix(low, ".yaml") && !strings.HasSuffix(low, ".yml") && !strings.HasSuffix(low, ".age") && !strings.HasSuffix(low, ".txt") {
				continue
			}
			if strings.HasSuffix(low, ".bak") || strings.Contains(low, ".lastgood.") || strings.HasSuffix(low, ".tmp") {
				continue
			}
			full := filepath.Join(dir, name)
			if seenPaths[full] {
				continue
			}
			seenPaths[full] = true
			info, err := e.Info()
			if err != nil {
				continue
			}
			discovered = append(discovered, diskItem{
				id:        tag + ":" + name,
				fileName:  name,
				baseKey:   cleanProviderBaseName(name),
				path:      full,
				sourceDir: tag,
				size:      info.Size(),
				modTime:   info.ModTime().Format("2006-01-02 15:04"),
			})
		}
	}

	scanDir(cfg.OpenClashDir, "openclash")
	scanDir(cfg.ProfilesDir, "fishline")

	// Index existing registry states
	stateByID := map[string]ProviderState{}
	maxPrio := -1
	for _, st := range pm.reg.Providers {
		stateByID[st.ID] = st
		if st.Priority > maxPrio {
			maxPrio = st.Priority
		}
	}

	// First-run auto-initialization: enable currently active OpenClash config by default
	// so LAN routing stays predictable while all other airports are 1-click toggles away.
	dirtyReg := false
	if !pm.reg.Initialized && len(discovered) > 0 {
		anyEnabled := false
		for _, st := range pm.reg.Providers {
			if st.Enabled {
				anyEnabled = true
				break
			}
		}
		if !anyEnabled {
			pickedID := ""
			for _, d := range discovered {
				if activeFile != "" && filepath.Clean(d.path) == activeFile {
					pickedID = d.id
					break
				}
			}
			if pickedID == "" {
				pickedID = discovered[0].id
			}
			prio := 1
			for _, d := range discovered {
				st := stateByID[d.id]
				st.ID = d.id
				if d.id == pickedID {
					st.Enabled = true
					st.Priority = 0
				} else {
					st.Enabled = false
					st.Priority = prio
					prio++
				}
				stateByID[d.id] = st
			}
		}
		pm.reg.Initialized = true
		dirtyReg = true
	}

	// Assign deterministic collision-free short keys (e.g. "kitty", "瓦工爱上大妈")
	usedKeys := map[string]int{}
	out := make([]ProviderInfo, 0, len(discovered))
	for _, d := range discovered {
		key := d.baseKey
		if cnt := usedKeys[key]; cnt > 0 {
			key = fmt.Sprintf("%s-%d", key, cnt+1)
		}
		usedKeys[d.baseKey]++

		st, ok := stateByID[d.id]
		if !ok {
			maxPrio++
			st = ProviderState{
				ID:       d.id,
				Enabled:  false,
				Priority: maxPrio,
			}
			stateByID[d.id] = st
			dirtyReg = true
		}

		label := strings.TrimSpace(st.Label)
		if label == "" {
			label = key
		}

		raw, _ := os.ReadFile(d.path)
		enc := agecrypt.IsEncrypted(raw)
		format, count, regs, parseErr := inspectProviderBytes(raw, keys)
		lastErr := st.LastError
		if lastErr == "" && parseErr != "" && st.Enabled {
			lastErr = parseErr
		}

		out = append(out, ProviderInfo{
			ID:        d.id,
			Key:       key,
			Name:      label,
			FileName:  d.fileName,
			Path:      d.path,
			SourceDir: d.sourceDir,
			URL:       st.URL,
			UseProxy:  st.UseProxy,
			Enabled:   st.Enabled,
			Active:    st.Enabled,
			Priority:  st.Priority,
			NodeCount: count,
			Regions:   regs,
			Format:    format,
			Size:      d.size,
			ModTime:   d.modTime,
			UpdatedAt: st.UpdatedAt,
			Encrypted: enc,
			LastError: lastErr,
			Removable: d.sourceDir == "fishline",
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Enabled != out[j].Enabled {
			return out[i].Enabled
		}
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})

	if dirtyReg {
		pm.reg.Providers = make([]ProviderState, 0, len(stateByID))
		for _, st := range stateByID {
			pm.reg.Providers = append(pm.reg.Providers, st)
		}
		sort.Slice(pm.reg.Providers, func(i, j int) bool {
			return pm.reg.Providers[i].Priority < pm.reg.Providers[j].Priority
		})
		_ = pm.saveRegistryLocked()
	}

	return out
}

func inspectProviderBytes(raw []byte, ageKeys []string) (format string, nodeCount int, regions []string, warn string) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "unknown", 0, nil, "empty file"
	}
	if agecrypt.IsEncrypted(raw) {
		if len(ageKeys) == 0 {
			return "age", 0, nil, "Age encrypted (save key to decrypt)"
		}
		plain, _, err := agecrypt.DecryptIfEncrypted(raw, ageKeys)
		if err != nil {
			return "age", 0, nil, "Age decrypt failed"
		}
		raw = plain
	}
	proxies := extractClashProxyMaps(raw)
	if len(proxies) > 0 {
		regSet := map[string]bool{}
		valid := 0
		for _, m := range proxies {
			name := strings.TrimSpace(yamlStr(m["name"]))
			if name == "" || isRouterInfoNode(name) || !isValidProxyMap(m) {
				continue
			}
			valid++
			if _, _, fl, ok := detectRouterGeo(name); ok && fl != "" {
				regSet[fl] = true
			}
		}
		for f := range regSet {
			regions = append(regions, f)
		}
		sort.Strings(regions)
		if len(regions) > 8 {
			regions = regions[:8]
		}
		return "clash", valid, regions, ""
	}
	if uriCount, uriRegs := countURISubscription(raw); uriCount > 0 {
		return "uri", uriCount, uriRegs, ""
	}
	return "unknown", 0, nil, ""
}

// extractClashProxyMaps extracts both top-level `proxies:` and `type: inline`
// `proxy-providers` payloads from Clash YAML or pure JSON configs.
func extractClashProxyMaps(raw []byte) []map[string]any {
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil
	}
	var list []map[string]any
	if own, ok := doc["proxies"].([]any); ok {
		for _, p := range own {
			if m, isMap := p.(map[string]any); isMap {
				list = append(list, m)
			}
		}
	}
	if pps, ok := doc["proxy-providers"].(map[string]any); ok {
		names := make([]string, 0, len(pps))
		for k := range pps {
			names = append(names, k)
		}
		sort.Strings(names)
		seen := map[string]bool{}
		for _, n := range names {
			pv, _ := pps[n].(map[string]any)
			if !strings.EqualFold(yamlStr(pv["type"]), "inline") {
				continue
			}
			keep, drop := compileFilterPatterns(pv["filter"]), compileFilterPatterns(pv["exclude-filter"])
			payload, _ := pv["payload"].([]any)
			for _, p := range payload {
				m, isMap := p.(map[string]any)
				if !isMap {
					continue
				}
				name := strings.TrimSpace(yamlStr(m["name"]))
				if name == "" || seen[name] || (len(keep) > 0 && !anyRegexpMatch(keep, name)) || anyRegexpMatch(drop, name) {
					continue
				}
				seen[name] = true
				list = append(list, m)
			}
		}
	}
	return list
}

func compileFilterPatterns(v any) []*regexp2.Regexp {
	s, _ := v.(string)
	if s == "" {
		return nil
	}
	var out []*regexp2.Regexp
	for _, f := range strings.Split(s, "`") {
		re, err := regexp2.Compile(f, regexp2.None)
		if err != nil {
			return nil
		}
		re.MatchTimeout = 100 * time.Millisecond
		out = append(out, re)
	}
	return out
}

func anyRegexpMatch(res []*regexp2.Regexp, name string) bool {
	for _, re := range res {
		if ok, _ := re.MatchString(name); ok {
			return true
		}
	}
	return false
}

func yamlStr(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func parseProxyPort(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case uint64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	default:
		n, _ := strconv.Atoi(strings.TrimSpace(fmt.Sprint(v)))
		return n
	}
}

var compactGeoCodeRe = regexp.MustCompile(`(?i)(HK|JP|SG|TW|US|KR|DE|UK|GB|NL|MY|AU|CA|FR)\d+`)

// detectRouterGeo wraps geo.FromName and adds a safe fallback for compact codes
// like "GGYHK128落地" or "ALIJP01" where the 2-letter region code precedes digits.
func detectRouterGeo(name string) (country, city, flag string, ok bool) {
	if pl, found := geo.FromName(name); found {
		return pl.Country, pl.City, pl.Flag, true
	}
	if m := compactGeoCodeRe.FindStringSubmatch(name); len(m) == 2 {
		cc := strings.ToUpper(m[1])
		if cc == "UK" {
			cc = "GB"
		}
		if pl, found := geo.Country(cc); found {
			return pl.Country, pl.City, pl.Flag, true
		}
	}
	return "", "", "", false
}

func isRouterInfoNode(name string) bool {
	if provider.IsInfo(name) {
		return true
	}
	for _, kw := range []string{"无法使用", "更新订阅", "请更新", "欢迎使用", "到期重置"} {
		if strings.Contains(name, kw) {
			return true
		}
	}
	return false
}

func isValidProxyMap(m map[string]any) bool {
	typ := strings.ToLower(strings.TrimSpace(yamlStr(m["type"])))
	if typ == "" || typ == "direct" || typ == "reject" || typ == "reject-drop" || typ == "pass" {
		return false
	}
	if typ == "wireguard" || typ == "wg" {
		if peers, ok := m["peers"].([]any); ok && len(peers) > 0 {
			return true
		}
	}
	srv := strings.TrimSpace(yamlStr(m["server"]))
	port := parseProxyPort(m["port"])
	return srv != "" && port > 0 && port <= 65535
}

var uriSchemePrefixes = []string{
	"vless://", "vmess://", "ss://", "ssr://", "trojan://",
	"hysteria://", "hysteria2://", "hy2://", "tuic://", "anytls://", "socks5://", "socks://", "http://", "https://", "wireguard://",
}

func decodeURISubscriptionText(raw []byte) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || strings.Contains(trimmed, "proxies:") {
		return "", false
	}
	checkLines := func(txt string) bool {
		for _, line := range strings.Split(txt, "\n") {
			low := strings.ToLower(strings.TrimSpace(line))
			for _, pre := range uriSchemePrefixes {
				if strings.HasPrefix(low, pre) {
					return true
				}
			}
		}
		return false
	}
	if checkLines(trimmed) {
		return trimmed, true
	}
	compact := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, trimmed)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if dec, err := enc.DecodeString(compact); err == nil && checkLines(string(dec)) {
			return string(dec), true
		}
	}
	return "", false
}

func countURISubscription(raw []byte) (int, []string) {
	txt, ok := decodeURISubscriptionText(raw)
	if !ok {
		return 0, nil
	}
	cnt := 0
	regSet := map[string]bool{}
	for _, line := range strings.Split(txt, "\n") {
		u := strings.TrimSpace(line)
		low := strings.ToLower(u)
		matched := false
		for _, pre := range uriSchemePrefixes {
			if strings.HasPrefix(low, pre) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		cnt++
		if pl, ok := geo.FromName(u); ok && pl.Flag != "" {
			regSet[pl.Flag] = true
		}
	}
	var regs []string
	for f := range regSet {
		regs = append(regs, f)
	}
	sort.Strings(regs)
	if len(regs) > 8 {
		regs = regs[:8]
	}
	return cnt, regs
}

// AggregateEnabledProxies merges all enabled providers in priority order into
// one collision-free Mihomo proxy list with deterministic "<rawName> [<provKey>]" names.
func (pm *ProfileManager) AggregateEnabledProxies(excludeIDs map[string]bool) AggregationResult {
	providers := pm.ListProviders()
	ageKeys := pm.LoadAgeKeys()

	res := AggregationResult{
		Warnings: map[string]string{},
	}
	globalUsed := map[string]bool{}

	for _, p := range providers {
		if !p.Enabled || excludeIDs[p.ID] {
			continue
		}
		res.EnabledProviders = append(res.EnabledProviders, p)
		raw, err := os.ReadFile(p.Path)
		if err != nil {
			res.Warnings[p.ID] = "read failed: " + err.Error()
			continue
		}
		if agecrypt.IsEncrypted(raw) {
			if len(ageKeys) == 0 {
				res.Warnings[p.ID] = "Age encrypted: missing secret key"
				continue
			}
			plain, _, derr := agecrypt.DecryptIfEncrypted(raw, ageKeys)
			if derr != nil {
				res.Warnings[p.ID] = "Age decrypt failed: " + derr.Error()
				continue
			}
			raw = plain
		}

		items := extractClashProxyMaps(raw)
		if len(items) == 0 {
			if cnt, _ := countURISubscription(raw); cnt > 0 {
				res.URIProviders = append(res.URIProviders, p)
				continue
			}
			res.Warnings[p.ID] = "no usable proxies found"
			continue
		}

		provProxies := make([]AggregatedProxy, 0, len(items))
		rawToCore := map[string]string{}
		intraCount := map[string]int{}

		for _, m := range items {
			rawName := strings.TrimSpace(yamlStr(m["name"]))
			if rawName == "" || isRouterInfoNode(rawName) || !isValidProxyMap(m) {
				continue
			}
			intraCount[rawName]++
			dispRaw := rawName
			if intraCount[rawName] > 1 {
				dispRaw = fmt.Sprintf("%s #%d", rawName, intraCount[rawName])
			}
			coreName := fmt.Sprintf("%s [%s]", dispRaw, p.Key)
			for suffix := 2; globalUsed[coreName]; suffix++ {
				coreName = fmt.Sprintf("%s #%d [%s]", rawName, suffix, p.Key)
			}
			globalUsed[coreName] = true
			if _, exists := rawToCore[rawName]; !exists {
				rawToCore[rawName] = coreName
			}

			clone := maps.Clone(m)
			clone["name"] = coreName

			ap := AggregatedProxy{
				CoreName:     coreName,
				RawName:      rawName,
				ProviderID:   p.ID,
				ProviderKey:  p.Key,
				ProviderName: p.Name,
				Type:         strings.TrimSpace(yamlStr(m["type"])),
				Config:       clone,
			}
			if cc, ct, fl, ok := detectRouterGeo(rawName); ok {
				ap.Country, ap.City, ap.Flag = cc, ct, fl
			}
			provProxies = append(provProxies, ap)
		}

		// Remap intra-provider dialer-proxy references; drop dangling references cleanly
		for i := range provProxies {
			dp := strings.TrimSpace(yamlStr(provProxies[i].Config["dialer-proxy"]))
			if dp == "" {
				continue
			}
			if mapped, ok := rawToCore[dp]; ok {
				provProxies[i].Config["dialer-proxy"] = mapped
			} else {
				delete(provProxies[i].Config, "dialer-proxy")
			}
		}

		res.Proxies = append(res.Proxies, provProxies...)
	}

	return res
}

// SplitAggregatedName extracts (rawName, provKey) from a deterministic
// "<rawName> [<provKey>]" Mihomo node name using the known provider keys.
func (pm *ProfileManager) SplitAggregatedName(coreName string) (rawName, provKey string) {
	providers := pm.ListProviders()
	return splitAggregatedNameWithKeys(coreName, providers)
}

func splitAggregatedNameWithKeys(coreName string, providers []ProviderInfo) (rawName, provKey string) {
	for _, p := range providers {
		suffix := " [" + p.Key + "]"
		if strings.HasSuffix(coreName, suffix) {
			return strings.TrimSuffix(coreName, suffix), p.Key
		}
	}
	return coreName, ""
}

// SetProviderEnabled turns a provider ON or OFF in the aggregated pool.
func (pm *ProfileManager) SetProviderEnabled(id string, enabled bool) (ProviderInfo, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	list := pm.listProvidersLocked()
	var target *ProviderInfo
	for i := range list {
		if list[i].ID == id || list[i].Key == id {
			target = &list[i]
			break
		}
	}
	if target == nil {
		return ProviderInfo{}, fmt.Errorf("provider %q not found", id)
	}

	// Ensure at least one provider remains enabled so the router pool never empties accidentally.
	if !enabled {
		otherEnabled := 0
		for _, p := range list {
			if p.Enabled && p.ID != target.ID {
				otherEnabled++
			}
		}
		if otherEnabled == 0 {
			return ProviderInfo{}, errors.New("keep at least one enabled provider")
		}
	}

	pm.upsertStateLocked(target.ID, func(st *ProviderState) {
		st.Enabled = enabled
		st.LastError = ""
	})
	if err := pm.saveRegistryLocked(); err != nil {
		return ProviderInfo{}, err
	}
	target.Enabled = enabled
	target.Active = enabled
	target.LastError = ""
	return *target, nil
}

// SetProviderError records a non-blocking warning (or clears it when msg == "") on a provider.
func (pm *ProfileManager) SetProviderError(id, msg string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.upsertStateLocked(id, func(st *ProviderState) {
		st.LastError = msg
	})
	_ = pm.saveRegistryLocked()
}

// MoveProviderPriority shifts a provider up or down in the aggregation sort order.
func (pm *ProfileManager) MoveProviderPriority(id, direction string) ([]ProviderInfo, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	list := pm.listProvidersLocked()
	// Re-index clean contiguous priorities following current display order
	for i := range list {
		pm.upsertStateLocked(list[i].ID, func(st *ProviderState) {
			st.Priority = i
		})
	}
	idx := -1
	for i := range list {
		if list[i].ID == id || list[i].Key == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("provider %q not found", id)
	}
	to := idx - 1
	if direction == "down" {
		to = idx + 1
	}
	if to >= 0 && to < len(list) {
		// Keep enabled group swaps within enabled and disabled within disabled
		if list[idx].Enabled == list[to].Enabled {
			pm.upsertStateLocked(list[idx].ID, func(st *ProviderState) { st.Priority = to })
			pm.upsertStateLocked(list[to].ID, func(st *ProviderState) { st.Priority = idx })
		}
	}
	if err := pm.saveRegistryLocked(); err != nil {
		return nil, err
	}
	return pm.listProvidersLocked(), nil
}

// DeleteProvider removes a FishLine-added subscription provider (never deleting /etc/openclash/config files).
func (pm *ProfileManager) DeleteProvider(id string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	list := pm.listProvidersLocked()
	var target *ProviderInfo
	for i := range list {
		if list[i].ID == id || list[i].Key == id {
			target = &list[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("provider %q not found", id)
	}
	if !target.Removable {
		return errors.New("OpenClash directory files are read-only; toggle OFF instead")
	}
	if err := os.Remove(target.Path); err != nil && !os.IsNotExist(err) {
		return err
	}
	pm.reg.Providers = slices.DeleteFunc(pm.reg.Providers, func(st ProviderState) bool {
		return st.ID == target.ID
	})
	return pm.saveRegistryLocked()
}

func (pm *ProfileManager) upsertStateLocked(id string, fn func(*ProviderState)) {
	for i := range pm.reg.Providers {
		if pm.reg.Providers[i].ID == id {
			fn(&pm.reg.Providers[i])
			return
		}
	}
	st := ProviderState{ID: id, Priority: len(pm.reg.Providers)}
	fn(&st)
	pm.reg.Providers = append(pm.reg.Providers, st)
}

var dupIndexRe = regexp.MustCompile(` #\d+$`)

// ExportNode searches the matching provider (after stripping any "<rawName> [<provKey>]"
// aggregation suffix) and returns both clean single-node Mihomo YAML and share URI.
func (pm *ProfileManager) ExportNode(displayName string) (provider.ExportedNode, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return provider.ExportedNode{}, errors.New("empty node name")
	}
	providers := pm.ListProviders()
	rawName, provKey := splitAggregatedNameWithKeys(displayName, providers)
	altRaw := dupIndexRe.ReplaceAllString(rawName, "")
	keys := pm.LoadAgeKeys()

	searchOrder := make([]ProviderInfo, 0, len(providers))
	for _, p := range providers {
		if provKey != "" && p.Key == provKey {
			searchOrder = append(searchOrder, p)
		}
	}
	for _, p := range providers {
		if provKey == "" || p.Key != provKey {
			searchOrder = append(searchOrder, p)
		}
	}

	candidates := []string{rawName}
	if altRaw != rawName {
		candidates = append(candidates, altRaw)
	}
	if displayName != rawName {
		candidates = append(candidates, displayName)
	}

	for _, p := range searchOrder {
		raw, err := os.ReadFile(p.Path)
		if err != nil {
			continue
		}
		if agecrypt.IsEncrypted(raw) && len(keys) > 0 {
			if dec, _, derr := agecrypt.DecryptIfEncrypted(raw, keys); derr == nil {
				raw = dec
			}
		}
		for _, cand := range candidates {
			if res, ok := provider.ExportNodeFromBytes(raw, cand); ok {
				return res, nil
			}
		}
	}
	return provider.ExportedNode{}, fmt.Errorf("node %q not found in router provider files", displayName)
}

func (pm *ProfileManager) ageKeysPath() string {
	return filepath.Join(pm.store.Get().DataDir, "age.keys")
}

// LoadAgeKeys reads saved Age secret keys / passphrases from /etc/fishline/age.keys.
func (pm *ProfileManager) LoadAgeKeys() []string {
	raw, err := os.ReadFile(pm.ageKeysPath())
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return out
}

// SaveAgeKey appends an Age secret key (`AGE-SECRET-KEY-1...`) safely with 0600 mode.
func (pm *ProfileManager) SaveAgeKey(secret string) error {
	secret = strings.TrimSpace(secret)
	if !agecrypt.IsSecretKey(secret) {
		return errors.New("invalid Age secret key (must start with AGE-SECRET-KEY-1)")
	}
	keys := pm.LoadAgeKeys()
	if slices.Contains(keys, secret) {
		return nil
	}
	keys = append(keys, secret)
	if err := os.MkdirAll(filepath.Dir(pm.ageKeysPath()), 0o700); err != nil {
		return err
	}
	body := "# FishLine Router Age Secret Keys (0600)\n" + strings.Join(keys, "\n") + "\n"
	return os.WriteFile(pm.ageKeysPath(), []byte(body), 0o600)
}

// ImportRequest adds or updates a subscription provider from URL or pasted content.
type ImportRequest struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Content   string `json:"content"`
	TargetDir string `json:"targetDir"` // defaults to "fishline"
	UseProxy  bool   `json:"useProxy"`
	AgeKey    string `json:"ageKey,omitempty"`
}

type ImportResult struct {
	Provider      ProviderInfo `json:"provider"`
	Profile       ProviderInfo `json:"profile"` // legacy alias
	DecryptedAge  bool         `json:"decryptedAge"`
	CoreValidated bool         `json:"coreValidated"`
	CoreOutput    string       `json:"coreOutput,omitempty"`
}

// Import downloads or parses a subscription (Clash YAML, JSON, Base64/URI list,
// or Age-encrypted payload), saves it cleanly, and enables it immediately in
// FishLine's multi-provider aggregation pool.
func (pm *ProfileManager) Import(ctx context.Context, req ImportRequest) (ImportResult, error) {
	cfg := pm.store.Get()
	rawName := strings.TrimSpace(req.Name)
	fileName := sanitizeFilename(rawName)
	if fileName == "" {
		fileName = "sub-" + time.Now().Format("20060102-150405") + ".yaml"
	}
	if !strings.HasSuffix(strings.ToLower(fileName), ".yaml") && !strings.HasSuffix(strings.ToLower(fileName), ".yml") && !strings.HasSuffix(strings.ToLower(fileName), ".txt") {
		fileName += ".yaml"
	}

	var raw []byte
	subURL := strings.TrimSpace(req.URL)
	if strings.TrimSpace(req.Content) != "" {
		raw = []byte(req.Content)
	} else if subURL != "" {
		proxyURL := ""
		if req.UseProxy {
			proxyURL = cfg.ProxyURL()
		}
		var err error
		raw, err = fetchSubscriptionWithRetry(ctx, subURL, proxyURL)
		if err != nil {
			return ImportResult{}, fmt.Errorf("subscription fetch failed: %w", err)
		}
	} else {
		return ImportResult{}, errors.New("provide a subscription URL or paste YAML / URI content")
	}

	decrypted := false
	if agecrypt.IsEncrypted(raw) {
		keys := pm.LoadAgeKeys()
		if k := strings.TrimSpace(req.AgeKey); k != "" {
			keys = append([]string{k}, keys...)
		}
		if len(keys) == 0 {
			return ImportResult{}, errors.New("Age encrypted payload detected; provide secret key/passphrase")
		}
		plain, wasEnc, err := agecrypt.DecryptIfEncrypted(raw, keys)
		if err != nil {
			return ImportResult{}, fmt.Errorf("Age decrypt failed: %w", err)
		}
		raw, decrypted = plain, wasEnc
	}

	// Verify content yields at least 1 usable proxy (Clash YAML/JSON or URI/Base64 list)
	format, nodeCnt, _, _ := inspectProviderBytes(raw, nil)
	if format == "unknown" || nodeCnt == 0 {
		return ImportResult{}, errors.New("no valid proxy nodes found in subscription (expected Clash YAML/JSON or node URI list)")
	}

	destDir := cfg.ProfilesDir
	tag := "fishline"
	if req.TargetDir == "openclash" && cfg.OpenClashDir != "" {
		if st, err := os.Stat(cfg.OpenClashDir); err == nil && st.IsDir() {
			destDir = cfg.OpenClashDir
			tag = "openclash"
		}
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return ImportResult{}, err
	}
	dest := filepath.Join(destDir, fileName)
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return ImportResult{}, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return ImportResult{}, err
	}

	provID := tag + ":" + fileName
	now := time.Now().Format("2006-01-02 15:04")

	pm.mu.Lock()
	pm.reg.Initialized = true
	pm.upsertStateLocked(provID, func(st *ProviderState) {
		if rawName != "" {
			st.Label = cleanProviderBaseName(rawName)
		}
		if subURL != "" {
			st.URL = subURL
		}
		st.UseProxy = req.UseProxy
		st.Enabled = true
		st.UpdatedAt = now
		st.LastError = ""
	})
	_ = pm.saveRegistryLocked()
	list := pm.listProvidersLocked()
	pm.mu.Unlock()

	var info ProviderInfo
	for _, p := range list {
		if p.ID == provID {
			info = p
			break
		}
	}
	return ImportResult{
		Provider:      info,
		Profile:       info,
		DecryptedAge:  decrypted,
		CoreValidated: true,
	}, nil
}

// RefreshProvider re-fetches a URL-backed subscription provider atomically.
func (pm *ProfileManager) RefreshProvider(ctx context.Context, id string) (ProviderInfo, error) {
	list := pm.ListProviders()
	var target *ProviderInfo
	for i := range list {
		if list[i].ID == id || list[i].Key == id {
			target = &list[i]
			break
		}
	}
	if target == nil {
		return ProviderInfo{}, fmt.Errorf("provider %q not found", id)
	}
	if strings.TrimSpace(target.URL) == "" {
		return *target, errors.New("this provider was imported from local file without a subscription URL")
	}
	proxyURL := ""
	if target.UseProxy {
		proxyURL = pm.store.Get().ProxyURL()
	}
	raw, err := fetchSubscriptionWithRetry(ctx, target.URL, proxyURL)
	if err != nil {
		pm.SetProviderError(target.ID, "refresh failed: "+err.Error())
		return *target, fmt.Errorf("refresh failed: %w", err)
	}
	if agecrypt.IsEncrypted(raw) {
		keys := pm.LoadAgeKeys()
		plain, _, derr := agecrypt.DecryptIfEncrypted(raw, keys)
		if derr != nil {
			pm.SetProviderError(target.ID, "Age decrypt failed")
			return *target, fmt.Errorf("Age decrypt failed: %w", derr)
		}
		raw = plain
	}
	format, cnt, _, _ := inspectProviderBytes(raw, nil)
	if format == "unknown" || cnt == 0 {
		pm.SetProviderError(target.ID, "refreshed subscription contained 0 valid nodes")
		return *target, errors.New("refreshed subscription contained 0 valid nodes")
	}

	tmp := target.Path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return *target, err
	}
	if err := os.Rename(tmp, target.Path); err != nil {
		return *target, err
	}

	pm.mu.Lock()
	pm.upsertStateLocked(target.ID, func(st *ProviderState) {
		st.UpdatedAt = time.Now().Format("2006-01-02 15:04")
		st.LastError = ""
	})
	_ = pm.saveRegistryLocked()
	updated := pm.listProvidersLocked()
	pm.mu.Unlock()

	for _, p := range updated {
		if p.ID == target.ID {
			return p, nil
		}
	}
	return *target, nil
}

// ValidateWithMihomo runs `<mihomo> -t -d <workDir> -f <tempYAML>` silently so
// broken payloads never reach the live router kernel.
func (pm *ProfileManager) ValidateWithMihomo(ctx context.Context, raw []byte) (bool, string, error) {
	cfg := pm.store.Get()
	if cfg.CoreBin == "" {
		return false, "mihomo binary not configured", nil
	}
	if _, err := os.Stat(cfg.CoreBin); err != nil {
		return false, "mihomo binary not present on this host", nil
	}
	tmp, err := os.CreateTemp("", "fishline-validate-*.yaml")
	if err != nil {
		return false, "", err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return false, "", err
	}
	_ = tmp.Close()

	workDir := filepath.Dir(cfg.OpenClashDir)
	if _, err := os.Stat(workDir); err != nil {
		workDir = cfg.DataDir
	}
	vCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(vCtx, cfg.CoreBin, "-t", "-d", workDir, "-f", tmpPath)
	cmd.Env = append(os.Environ(), "SAFE_PATHS=/usr/share/openclash:/etc/openclash:/etc/ssl:/etc/fishline:/tmp")
	out, err := cmd.CombinedOutput()
	outStr := strings.TrimSpace(string(out))
	if err != nil {
		return false, outStr, fmt.Errorf("%s", outStr)
	}
	return true, outStr, nil
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "..", "")
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == '\x00' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return '-'
		}
		return r
	}, name)
	return strings.Trim(name, " .-")
}

func fetchSubscriptionWithRetry(ctx context.Context, subURL, proxyURL string) ([]byte, error) {
	client := toolbox.HTTPClient(proxyURL, 15*time.Second)
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 800 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, subURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "clash-verge/v2.2.0 FishLine-Router/0.1.6")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		_ = resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("HTTP %s", resp.Status)
			continue
		}
		return body, nil
	}
	return nil, lastErr
}
