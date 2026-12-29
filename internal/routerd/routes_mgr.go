package routerd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/FFreshFish/FishLine/internal/geo"
	"github.com/FFreshFish/FishLine/internal/provider"
	"github.com/FFreshFish/FishLine/internal/routes"
)

// RouterRouteState persists FishLine's exact Plan + UserRules on the router
// (/etc/fishline/routes.json) so per-service exit policies survive reboots.
type RouterRouteState struct {
	Enabled   bool              `json:"enabled"`
	Plan      routes.Plan       `json:"plan"`
	UserRules []routes.UserRule `json:"userRules,omitempty"`
	AppliedAt string            `json:"appliedAt,omitempty"`
	Dirty     bool              `json:"dirty"`
}

// RouteNodeInfo describes a real usable proxy node in FishLine's aggregated pool.
type RouteNodeInfo struct {
	Name     string `json:"name"`
	RawName  string `json:"rawName,omitempty"`
	Provider string `json:"provider,omitempty"`
	Type     string `json:"type"`
	Country  string `json:"country,omitempty"`
	City     string `json:"city,omitempty"`
	Flag     string `json:"flag,omitempty"`
	Delay    int    `json:"delay"`
}

// ProviderSummary summarizes an enabled airport in the aggregated route pool.
type ProviderSummary struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	Count    int    `json:"count"`
	Priority int    `json:"priority"`
	Enabled  bool   `json:"enabled"`
}

// RegionSummary aggregates available exit regions across the aggregated nodes.
type RegionSummary struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Flag  string `json:"flag"`
	Count int    `json:"count"`
}

// ServiceView is a JSON view of one built-in or custom service inside a route group.
type ServiceView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Group       string   `json:"group"`
	Builtin     bool     `json:"builtin"`
	Mine        bool     `json:"mine"`
	Off         bool     `json:"off"`
	RuleCount   int      `json:"ruleCount"`
	SampleRules []string `json:"sampleRules,omitempty"`
}

// RouteGroupView is the UI view of a FishLine route group with live Mihomo exit state.
type RouteGroupView struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	CoreName       string            `json:"coreName"`
	Color          string            `json:"color"`
	Summary        string            `json:"summary"`
	Direct         bool              `json:"direct"`
	Reject         bool              `json:"reject"`
	Custom         bool              `json:"custom"`
	Locked         bool              `json:"locked"`
	Lockable       bool              `json:"lockable"`
	ChoosesExit    bool              `json:"choosesExit"`
	CanFollow      bool              `json:"canFollow"`
	Movable        bool              `json:"movable"`
	FixedGroup     bool              `json:"fixedGroup"`
	Policy         routes.Policy     `json:"policy"`
	LiveNow        string            `json:"liveNow"`
	LiveExitNode   string            `json:"liveExitNode"`
	LiveDelay      int               `json:"liveDelay"`
	CandidateCount int               `json:"candidateCount"`
	RuleCount      int               `json:"ruleCount"`
	Services       []ServiceView     `json:"services"`
	UserRules      []routes.UserRule `json:"userRules"`
}

// RoutesSnapshot is returned by GET /api/routes.
type RoutesSnapshot struct {
	Enabled     bool              `json:"enabled"`
	LiveApplied bool              `json:"liveApplied"`
	Dirty       bool              `json:"dirty"`
	AppliedAt   string            `json:"appliedAt,omitempty"`
	BaseConfig  string            `json:"baseConfig,omitempty"`
	Groups      []RouteGroupView  `json:"groups"`
	Nodes       []RouteNodeInfo   `json:"nodes"`
	Providers   []ProviderSummary `json:"providers"`
	Regions     []RegionSummary   `json:"regions"`
	Restorable  []string          `json:"restorable,omitempty"`
}

// RouteManager owns FishLine's multi-provider aggregation compiler and
// per-service route groups for OpenWrt/iStoreOS side routers.
type RouteManager struct {
	mu         sync.Mutex
	store      *ConfigStore
	mihomo     *MihomoClient
	profiles   *ProfileManager
	guardrails *GuardrailManager
	path       string
	state      RouterRouteState
}

func NewRouteManager(store *ConfigStore, mihomo *MihomoClient, profiles *ProfileManager, guardrails *GuardrailManager) *RouteManager {
	dataDir := store.Get().DataDir
	if dataDir == "" {
		dataDir = "/etc/fishline"
	}
	p := filepath.Join(dataDir, "routes.json")
	rm := &RouteManager{
		store:      store,
		mihomo:     mihomo,
		profiles:   profiles,
		guardrails: guardrails,
		path:       p,
	}
	if raw, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(raw, &rm.state)
	}
	return rm
}

func (rm *RouteManager) IsEnabled() bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.state.Enabled
}

func (rm *RouteManager) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(rm.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rm.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := rm.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, rm.path)
}

// baseRuntimeYAMLPath finds the live OpenClash runtime config (containing tun,
// dns, sniffer, authentication, external-controller) or falls back to any readable profile.
func (rm *RouteManager) baseRuntimeYAMLPath() string {
	active := rm.profiles.activePath()
	if active != "" {
		ocRuntime := filepath.Join("/etc/openclash", filepath.Base(active))
		if st, err := os.Stat(ocRuntime); err == nil && !st.IsDir() {
			return ocRuntime
		}
		if st, err := os.Stat(active); err == nil && !st.IsDir() {
			return active
		}
	}
	for _, p := range rm.profiles.ListProviders() {
		if !p.Encrypted && p.Format == "clash" {
			return p.Path
		}
	}
	for _, p := range rm.profiles.ListProviders() {
		if !p.Encrypted {
			return p.Path
		}
	}
	return ""
}

func (rm *RouteManager) compiledYAMLPath() string {
	if st, err := os.Stat("/etc/openclash"); err == nil && st.IsDir() {
		return "/etc/openclash/.fishline-routes.yaml"
	}
	dir := rm.store.Get().DataDir
	if dir == "" {
		dir = "/etc/fishline"
	}
	return filepath.Join(dir, "runtime-routes.yaml")
}

func (rm *RouteManager) uriProviderDir() string {
	if st, err := os.Stat("/etc/openclash"); err == nil && st.IsDir() {
		return "/etc/openclash/.fishline-providers"
	}
	dir := rm.store.Get().DataDir
	if dir == "" {
		dir = "/etc/fishline"
	}
	return filepath.Join(dir, "uri-providers")
}

// collectNodes gathers all real proxy nodes (excluding traffic/expiry info rows)
// from Mihomo's live /proxies map merged with enabled provider metadata, falling
// back to the aggregated enabled providers list if Mihomo is not yet populated.
func (rm *RouteManager) collectNodes(proxies map[string]MihomoProxy, basePath string) ([]RouteNodeInfo, []ProviderSummary, []RegionSummary) {
	skipTypes := map[string]bool{
		"Selector": true, "URLTest": true, "Fallback": true, "LoadBalance": true,
		"Relay": true, "Direct": true, "Reject": true, "RejectDrop": true,
		"Pass": true, "PassRule": true, "Compatible": true, "Dns": true, "DNS": true,
	}
	providers := rm.profiles.ListProviders()
	prioByKey := map[string]int{}
	infoByKey := map[string]ProviderInfo{}
	for idx, p := range providers {
		prioByKey[p.Key] = idx
		infoByKey[p.Key] = p
	}

	nodeMap := map[string]RouteNodeInfo{}
	for name, p := range proxies {
		if skipTypes[p.Type] || len(p.All) > 0 || name == "DIRECT" || name == "REJECT" || name == "GLOBAL" || name == "PASS" || name == "PASS-RULE" || name == "REJECT-DROP" || name == "COMPATIBLE" {
			continue
		}
		rawName, provKey := splitAggregatedNameWithKeys(name, providers)
		if isRouterInfoNode(rawName) {
			continue
		}
		delay := 0
		if len(p.History) > 0 {
			delay = p.History[len(p.History)-1].Delay
		}
		info := RouteNodeInfo{
			Name:     name,
			RawName:  rawName,
			Provider: provKey,
			Type:     p.Type,
			Delay:    delay,
		}
		if cc, ct, fl, ok := detectRouterGeo(rawName); ok {
			info.Country, info.City, info.Flag = cc, ct, fl
		}
		nodeMap[name] = info
	}

	// Fallback: inspect aggregated enabled providers when live Mihomo isn't populated yet.
	if len(nodeMap) == 0 {
		agg := rm.profiles.AggregateEnabledProxies(nil)
		for _, ap := range agg.Proxies {
			nodeMap[ap.CoreName] = RouteNodeInfo{
				Name:     ap.CoreName,
				RawName:  ap.RawName,
				Provider: ap.ProviderKey,
				Type:     ap.Type,
				Country:  ap.Country,
				City:     ap.City,
				Flag:     ap.Flag,
			}
		}
	}

	// Secondary fallback: base YAML direct proxies
	if len(nodeMap) == 0 && basePath != "" {
		if raw, err := os.ReadFile(basePath); err == nil {
			for _, item := range extractClashProxyMaps(raw) {
				name := strings.TrimSpace(yamlStr(item["name"]))
				if name == "" || provider.IsInfo(name) || !isValidProxyMap(item) {
					continue
				}
				info := RouteNodeInfo{
					Name:    name,
					RawName: name,
					Type:    strings.TrimSpace(yamlStr(item["type"])),
				}
				if cc, ct, fl, ok := detectRouterGeo(name); ok {
					info.Country, info.City, info.Flag = cc, ct, fl
				}
				nodeMap[name] = info
			}
		}
	}

	nodes := make([]RouteNodeInfo, 0, len(nodeMap))
	regCounts := map[string]int{}
	provCounts := map[string]int{}
	for _, n := range nodeMap {
		nodes = append(nodes, n)
		if n.Country != "" {
			regCounts[n.Country]++
		}
		if n.Provider != "" {
			provCounts[n.Provider]++
		}
	}
	sort.Slice(nodes, func(i, j int) bool {
		pi, okI := prioByKey[nodes[i].Provider]
		pj, okJ := prioByKey[nodes[j].Provider]
		if !okI {
			pi = 9999
		}
		if !okJ {
			pj = 9999
		}
		if pi != pj {
			return pi < pj
		}
		if nodes[i].Country != nodes[j].Country {
			return nodes[i].Country < nodes[j].Country
		}
		return nodes[i].Name < nodes[j].Name
	})

	// Build ordered ProviderSummary list covering all enabled providers
	provSummaries := make([]ProviderSummary, 0, len(providers))
	for _, p := range providers {
		if !p.Enabled && provCounts[p.Key] == 0 {
			continue
		}
		cnt := provCounts[p.Key]
		if cnt == 0 && p.Enabled {
			cnt = p.NodeCount
		}
		provSummaries = append(provSummaries, ProviderSummary{
			ID:       p.ID,
			Key:      p.Key,
			Name:     p.Name,
			Count:    cnt,
			Priority: p.Priority,
			Enabled:  p.Enabled,
		})
	}
	// Preserve any live-discovered key not in registry
	for k, cnt := range provCounts {
		if _, ok := infoByKey[k]; !ok {
			provSummaries = append(provSummaries, ProviderSummary{
				ID:      k,
				Key:     k,
				Name:    k,
				Count:   cnt,
				Enabled: true,
			})
		}
	}

	regions := make([]RegionSummary, 0, len(regCounts))
	for cc, cnt := range regCounts {
		pl, _ := geo.Country(cc)
		name := pl.City
		if name == "" {
			name = cc
		}
		regions = append(regions, RegionSummary{Code: cc, Name: name, Flag: pl.Flag, Count: cnt})
	}
	sort.Slice(regions, func(i, j int) bool {
		if regions[i].Count != regions[j].Count {
			return regions[i].Count > regions[j].Count
		}
		return regions[i].Code < regions[j].Code
	})
	return nodes, provSummaries, regions
}

func resolveExitChain(proxies map[string]MihomoProxy, group string) (directNow, leafNode string, delay int) {
	p, ok := proxies[group]
	if !ok {
		return "", "", 0
	}
	directNow = p.Now
	cur := p.Now
	seen := map[string]bool{group: true}
	for cur != "" && !seen[cur] {
		seen[cur] = true
		next, ok := proxies[cur]
		if !ok {
			break
		}
		if next.Now == "" {
			leafNode = cur
			if len(next.History) > 0 {
				delay = next.History[len(next.History)-1].Delay
			}
			return directNow, leafNode, delay
		}
		cur = next.Now
	}
	return directNow, cur, 0
}

// scopeNodes filters all aggregated router nodes according to FishLine's Policy
// (Providers + Regions + hand-picked Nodes / ExceptNodes).
func scopeNodes(pol routes.Policy, nodes []RouteNodeInfo) []string {
	var out []string
	for _, n := range nodes {
		if !pol.FromProvider(n.Provider) {
			continue
		}
		if len(pol.Regions) > 0 && !slices.Contains(pol.Regions, n.Country) {
			continue
		}
		if !pol.PicksAllow(n.Name) {
			continue
		}
		out = append(out, n.Name)
	}
	return out
}

// scopeNodesForRoute applies scopeNodes plus KWall's AI Restricted-Region Exclusion
// when AI Sticky Pool is enabled and the user has not explicitly restricted regions/nodes.
func scopeNodesForRoute(r routes.Route, nodes []RouteNodeInfo, aiSticky bool) []string {
	base := scopeNodes(r.Policy, nodes)
	if !aiSticky || r.ID != "ai" || len(r.Policy.Regions) > 0 || len(r.Policy.Nodes) > 0 {
		return base
	}
	nodeCountry := make(map[string]string, len(nodes))
	for _, n := range nodes {
		nodeCountry[n.Name] = n.Country
	}
	clean := make([]string, 0, len(base))
	for _, name := range base {
		if !slices.Contains(AIRestrictedCountries, nodeCountry[name]) {
			clean = append(clean, name)
		}
	}
	if len(clean) > 0 {
		return clean
	}
	return base
}

func routerGroupName(r routes.Route) string {
	if r.Custom && strings.TrimSpace(r.Label) != "" {
		return strings.TrimSpace(r.Label)
	}
	return routes.Group(r)
}

func routerAutoName(r routes.Route) string   { return routerGroupName(r) + "·自动" }
func routerBackupName(r routes.Route) string { return routerGroupName(r) + "·备用" }

// Snapshot builds the full FishLine Route Group view merged with live Mihomo state.
func (rm *RouteManager) Snapshot(ctx context.Context) RoutesSnapshot {
	rm.mu.Lock()
	st := rm.state
	plan := st.Plan.Clone()
	userRules := slices.Clone(st.UserRules)
	rm.mu.Unlock()

	proxies, _ := rm.mihomo.Proxies(ctx)
	basePath := rm.baseRuntimeYAMLPath()
	nodes, provSummaries, regions := rm.collectNodes(proxies, basePath)

	all := routes.Build(plan, userRules)
	_, hasDefault := proxies[routes.Group(routes.Route{ID: routes.Default, Name: "默认"})]
	_, hasAI := proxies["AI 服务"]
	liveApplied := hasDefault || hasAI

	views := make([]RouteGroupView, 0, len(all))
	for _, r := range all {
		pol := r.Policy
		if pol.Mode == "" {
			pol.Mode = routes.ModeAuto
		}
		coreName := routerGroupName(r)
		liveNow, leaf, delay := resolveExitChain(proxies, coreName)
		if r.Reject {
			liveNow, leaf = "REJECT", "REJECT"
		} else if r.Direct && !r.OwnExit() {
			liveNow, leaf = "DIRECT", "DIRECT"
		}

		aiSticky := rm.guardrails != nil && rm.guardrails.GetConfig().AIStickyPool
		cands := scopeNodesForRoute(r, nodes, aiSticky)
		svcs := make([]ServiceView, 0, len(r.Services))
		ruleTotal := 0
		for _, sv := range r.Services {
			liveRules := sv.Live()
			if !sv.Off {
				ruleTotal += len(liveRules)
			}
			var samples []string
			for i, rl := range sv.Rules {
				if i >= 4 {
					break
				}
				samples = append(samples, rl.Shown())
			}
			svcs = append(svcs, ServiceView{
				ID:          sv.ID,
				Name:        routes.ServiceTitle(sv),
				Group:       sv.Group,
				Builtin:     sv.Builtin,
				Mine:        sv.Mine,
				Off:         sv.Off,
				RuleCount:   len(sv.Rules),
				SampleRules: samples,
			})
		}

		var grpRules []routes.UserRule
		for _, ur := range userRules {
			if ur.Route == r.ID {
				grpRules = append(grpRules, ur)
			}
		}

		views = append(views, RouteGroupView{
			ID:             r.ID,
			Name:           routes.Title(r),
			CoreName:       coreName,
			Color:          r.Color,
			Summary:        routes.Describe(r),
			Direct:         r.Direct,
			Reject:         r.Reject,
			Custom:         r.Custom,
			Locked:         r.Locked,
			Lockable:       routes.Lockable(r.ID),
			ChoosesExit:    routes.ChoosesExit(r.ID),
			CanFollow:      routes.CanFollow(r.ID),
			Movable:        routes.Movable(r.ID),
			FixedGroup:     routes.Fixed(r.ID),
			Policy:         pol,
			LiveNow:        liveNow,
			LiveExitNode:   leaf,
			LiveDelay:      delay,
			CandidateCount: len(cands),
			RuleCount:      ruleTotal,
			Services:       svcs,
			UserRules:      grpRules,
		})
	}

	return RoutesSnapshot{
		Enabled:     st.Enabled,
		LiveApplied: liveApplied,
		Dirty:       st.Dirty,
		AppliedAt:   st.AppliedAt,
		BaseConfig:  filepath.Base(basePath),
		Groups:      views,
		Nodes:       nodes,
		Providers:   provSummaries,
		Regions:     regions,
		Restorable:  plan.Restorable(),
	}
}

// PolicyUpdateRequest updates exit policy flags for a single route group.
type PolicyUpdateRequest struct {
	ID              string   `json:"id"`
	Mode            string   `json:"mode"` // "auto" | "order" | "fixed"
	Providers       []string `json:"providers"`
	ExceptProviders bool     `json:"exceptProviders"`
	Regions         []string `json:"regions"`
	Nodes           []string `json:"nodes"`
	ExceptNodes     bool     `json:"exceptNodes"`
	Order           []string `json:"order"`
	Fixed           string   `json:"fixed"`
	Direct          bool     `json:"direct"`
	Follow          bool     `json:"follow"`
	Locked          bool     `json:"locked"`
	BlockQUIC       bool     `json:"blockQuic"`
	ApplyNow        bool     `json:"applyNow"`
}

func (rm *RouteManager) UpdatePolicy(ctx context.Context, req PolicyUpdateRequest) (string, error) {
	if req.ID == "" {
		return "", errors.New("missing route group id")
	}
	rm.mu.Lock()
	if routes.ChoosesExit(req.ID) {
		rm.state.Plan.ChangePolicy(req.ID, func(q *routes.Policy) {
			if req.Mode == routes.ModeAuto || req.Mode == routes.ModeOrder || req.Mode == routes.ModeFixed {
				q.Mode = req.Mode
			}
			q.Providers = slices.Clone(req.Providers)
			q.ExceptProviders = req.ExceptProviders
			q.Regions = slices.Clone(req.Regions)
			q.Nodes = slices.Clone(req.Nodes)
			q.ExceptNodes = req.ExceptNodes
			q.Order = slices.Clone(req.Order)
			q.Fixed = strings.TrimSpace(req.Fixed)
			q.Direct = req.Direct
			q.Follow = req.Follow && routes.CanFollow(req.ID) && !req.Direct
			q.BlockQUIC = req.BlockQUIC
		})
		rm.state.Plan.SetLocked(req.ID, req.Locked)
		rm.state.Dirty = true
	}
	err := rm.saveLocked()
	enabled := rm.state.Enabled
	rm.mu.Unlock()
	if err != nil {
		return "", err
	}
	if req.ApplyNow || enabled {
		return rm.Apply(ctx)
	}
	return "saved", nil
}

type GroupActionRequest struct {
	Action    string `json:"action"` // "add" | "rename" | "delete" | "move" | "restore"
	ID        string `json:"id"`
	Name      string `json:"name"`
	MoveTo    string `json:"moveTo"`
	Direction string `json:"direction"` // "up" | "down"
}

func (rm *RouteManager) MutateGroup(ctx context.Context, req GroupActionRequest) (string, error) {
	rm.mu.Lock()
	var createdID string
	switch req.Action {
	case "add":
		name := strings.TrimSpace(req.Name)
		if name == "" {
			rm.mu.Unlock()
			return "", errors.New("group name is empty")
		}
		createdID = rm.state.Plan.AddGroup(rm.state.UserRules, name)
	case "rename":
		name := strings.TrimSpace(req.Name)
		if name == "" {
			rm.mu.Unlock()
			return "", errors.New("group name is empty")
		}
		rm.state.Plan.RenameGroup(req.ID, name)
	case "delete":
		to := req.MoveTo
		if to == "" {
			to = routes.Default
		}
		if !rm.state.Plan.DeleteGroup(rm.state.UserRules, req.ID, to) {
			rm.mu.Unlock()
			return "", errors.New("cannot delete built-in fixed group")
		}
	case "move":
		order := rm.state.Plan.MovableOrder()
		idx := slices.Index(order, req.ID)
		if idx >= 0 {
			target := idx - 1
			if req.Direction == "down" {
				target = idx + 1
			}
			if target >= 0 && target < len(order) {
				rm.state.Plan.MoveGroup(req.ID, order[target])
			}
		}
	case "restore":
		rm.state.Plan.RestoreGroup(rm.state.UserRules, req.ID, routes.Restore{MoveBack: true})
	default:
		rm.mu.Unlock()
		return "", errors.New("unknown group action")
	}
	rm.state.Dirty = true
	err := rm.saveLocked()
	rm.mu.Unlock()
	if err != nil {
		return "", err
	}
	return createdID, nil
}

type ServiceActionRequest struct {
	Action string `json:"action"` // "toggle" | "move" | "split"
	ID     string `json:"id"`
	Group  string `json:"group"`
}

func (rm *RouteManager) MutateService(req ServiceActionRequest) (string, error) {
	rm.mu.Lock()
	var splitID string
	switch req.Action {
	case "toggle":
		rm.state.Plan.ToggleService(req.ID)
	case "move":
		rm.state.Plan.MoveService(rm.state.UserRules, req.ID, req.Group)
	case "split":
		splitID = rm.state.Plan.SplitService(rm.state.UserRules, req.ID)
	default:
		rm.mu.Unlock()
		return "", errors.New("unknown service action")
	}
	rm.state.Dirty = true
	err := rm.saveLocked()
	rm.mu.Unlock()
	return splitID, err
}

type RuleActionRequest struct {
	Action string `json:"action"` // "add" | "remove"
	Route  string `json:"route"`
	Kind   string `json:"kind"`
	Value  string `json:"value"`
}

func (rm *RouteManager) MutateRule(req RuleActionRequest) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	switch req.Action {
	case "add":
		ur, err := routes.ParseRule(req.Kind, req.Value, req.Route)
		if err != nil {
			return err
		}
		rm.state.UserRules = routes.Upsert(rm.state.UserRules, ur)
	case "remove":
		rm.state.UserRules = routes.Remove(rm.state.UserRules, routes.UserRule{
			Kind:  req.Kind,
			Value: req.Value,
			Route: req.Route,
		})
	default:
		return errors.New("unknown rule action")
	}
	rm.state.Dirty = true
	return rm.saveLocked()
}

// CompileOverlay merges ALL enabled FishLine providers + Route Groups onto the
// router's base YAML (preserving TUN, DNS, Sniffer, Auth, and Controller).
func (rm *RouteManager) CompileOverlay(baseYAML []byte, testURL string) ([]byte, map[string]string, error) {
	compiled, desired, _, err := rm.compileOverlayEx(baseYAML, testURL, nil)
	return compiled, desired, err
}

func (rm *RouteManager) compileOverlayEx(baseYAML []byte, testURL string, excludeProvIDs map[string]bool) ([]byte, map[string]string, AggregationResult, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(baseYAML, &doc); err != nil {
		return nil, nil, AggregationResult{}, fmt.Errorf("parse base YAML: %w", err)
	}
	if len(doc) == 0 {
		return nil, nil, AggregationResult{}, errors.New("base YAML is empty")
	}
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}

	// Ensure geodata-mode is enabled so GEOSITE/GEOIP rules resolve against GeoSite.dat/GeoIP.dat.
	doc["geodata-mode"] = true

	// Aggregate proxies from ALL enabled providers in priority order!
	agg := rm.profiles.AggregateEnabledProxies(excludeProvIDs)

	var validNodes []RouteNodeInfo
	validNames := map[string]bool{}
	rawToCore := map[string]string{}
	var uriProvKeys []string
	uriProvKeyByProv := map[string]string{}

	if len(agg.Proxies) > 0 || len(agg.URIProviders) > 0 {
		mergedProxies := make([]any, 0, len(agg.Proxies))
		for _, ap := range agg.Proxies {
			mergedProxies = append(mergedProxies, ap.Config)
			validNodes = append(validNodes, RouteNodeInfo{
				Name:     ap.CoreName,
				RawName:  ap.RawName,
				Provider: ap.ProviderKey,
				Type:     ap.Type,
				Country:  ap.Country,
				City:     ap.City,
				Flag:     ap.Flag,
			})
			validNames[ap.CoreName] = true
			if _, exists := rawToCore[ap.RawName]; !exists {
				rawToCore[ap.RawName] = ap.CoreName
			}
		}
		doc["proxies"] = mergedProxies

		// Wire any raw/Base64 URI subscription files via Mihomo file proxy-providers
		if len(agg.URIProviders) > 0 {
			pDir := rm.uriProviderDir()
			_ = os.MkdirAll(pDir, 0o755)
			pps := map[string]any{}
			for i, up := range agg.URIProviders {
				raw, err := os.ReadFile(up.Path)
				if err != nil {
					continue
				}
				safe := fmt.Sprintf("fl-uri-%d-%s.txt", i, sanitizeFilename(up.Key))
				dst := filepath.Join(pDir, safe)
				if err := os.WriteFile(dst, raw, 0o644); err != nil {
					continue
				}
				ppKey := fmt.Sprintf("fishline-uri-%d", i+1)
				pps[ppKey] = map[string]any{
					"type": "file",
					"path": dst,
					"override": map[string]any{
						"additional-suffix": " [" + up.Key + "]",
					},
					"health-check": map[string]any{
						"enable":   true,
						"url":      testURL,
						"interval": 300,
					},
				}
				uriProvKeys = append(uriProvKeys, ppKey)
				uriProvKeyByProv[up.Key] = ppKey
			}
			if len(pps) > 0 {
				doc["proxy-providers"] = pps
			} else {
				delete(doc, "proxy-providers")
			}
		} else {
			delete(doc, "proxy-providers")
		}
	} else {
		// Fallback when zero providers are enabled/present on disk (e.g. unit test passing inline baseYAML)
		for _, m := range extractClashProxyMaps(baseYAML) {
			name := strings.TrimSpace(yamlStr(m["name"]))
			if name == "" || provider.IsInfo(name) || !isValidProxyMap(m) {
				continue
			}
			info := RouteNodeInfo{
				Name:    name,
				RawName: name,
				Type:    strings.TrimSpace(yamlStr(m["type"])),
			}
			if pl, ok := geo.FromName(name); ok {
				info.Country, info.City, info.Flag = pl.Country, pl.City, pl.Flag
			}
			validNodes = append(validNodes, info)
			validNames[name] = true
			rawToCore[name] = name
		}
		if pp, ok := doc["proxy-providers"].(map[string]any); ok {
			for k := range pp {
				uriProvKeys = append(uriProvKeys, k)
			}
			sort.Strings(uriProvKeys)
		}
	}

	resolveNodeName := func(n string) string {
		if validNames[n] {
			return n
		}
		if mapped, ok := rawToCore[n]; ok {
			return mapped
		}
		return ""
	}

	allNodeNames := make([]string, 0, len(validNodes))
	for _, n := range validNodes {
		allNodeNames = append(allNodeNames, n.Name)
	}

	rm.mu.Lock()
	plan := rm.state.Plan.Clone()
	userRules := slices.Clone(rm.state.UserRules)
	rm.mu.Unlock()

	all := routes.Build(plan, userRules)
	var def routes.Route
	for _, r := range all {
		if r.ID == routes.Default {
			def = r
			break
		}
	}

	var proxyGroups []any
	desiredSelect := map[string]string{}

	for _, r := range all {
		grpName := routerGroupName(r)
		pol := r.Policy
		if pol.Mode == "" {
			pol.Mode = routes.ModeAuto
		}
		if r.OwnExit() {
			proxyGroups = append(proxyGroups, map[string]any{
				"name":    grpName,
				"type":    "select",
				"proxies": []string{"DIRECT"},
			})
			desiredSelect[grpName] = "DIRECT"
			continue
		}
		if r.Follows() {
			to := routerGroupName(def)
			if def.Direct {
				to = "DIRECT"
			}
			proxyGroups = append(proxyGroups, map[string]any{
				"name":    grpName,
				"type":    "select",
				"proxies": []string{to},
			})
			desiredSelect[grpName] = to
			continue
		}
		if !r.NodeGroups() {
			continue
		}

		// 1. Auto (url-test) helper group scoped by Providers + Regions + Nodes across ALL enabled airports
		aiSticky := rm.guardrails != nil && rm.guardrails.GetConfig().AIStickyPool
		scoped := scopeNodesForRoute(r, validNodes, aiSticky)
		autoName := routerAutoName(r)
		probeURL := testURL
		tolMs := 50
		if r.ID == "ai" && aiSticky {
			probeURL = AIStickyProbeURL
			tolMs = AIStickyToleranceMs
		}
		autoGrp := map[string]any{
			"name":      autoName,
			"type":      "url-test",
			"url":       probeURL,
			"interval":  300,
			"tolerance": tolMs,
			"lazy":      true,
		}
		var matchingURIProvs []string
		for provKey, ppKey := range uriProvKeyByProv {
			if pol.FromProvider(provKey) && len(pol.Regions) == 0 && len(pol.Nodes) == 0 {
				matchingURIProvs = append(matchingURIProvs, ppKey)
			}
		}
		sort.Strings(matchingURIProvs)

		if len(scoped) > 0 {
			autoProxies := slices.Clone(scoped)
			if r.Locked {
				autoProxies = append(autoProxies, "REJECT")
			}
			autoGrp["proxies"] = autoProxies
			if len(matchingURIProvs) > 0 {
				autoGrp["use"] = matchingURIProvs
			}
		} else if len(matchingURIProvs) > 0 {
			autoGrp["use"] = matchingURIProvs
			if r.Locked {
				autoGrp["proxies"] = []string{"REJECT"}
			}
		} else if len(uriProvKeys) > 0 && !pol.Scoped() {
			autoGrp["use"] = uriProvKeys
			if r.Locked {
				autoGrp["proxies"] = []string{"REJECT"}
			}
		} else {
			if r.Locked {
				autoGrp["proxies"] = []string{"REJECT"}
			} else {
				autoGrp["proxies"] = []string{"DIRECT"}
			}
		}
		proxyGroups = append(proxyGroups, autoGrp)

		// 2. Optional Order (fallback) helper group across any combination of airports
		backupName := ""
		if len(pol.Order) > 0 {
			var ord []string
			for _, n := range pol.Order {
				if rn := resolveNodeName(n); rn != "" && !slices.Contains(ord, rn) {
					ord = append(ord, rn)
				}
			}
			if len(ord) > 0 {
				backupName = routerBackupName(r)
				if r.Locked {
					ord = append(ord, "REJECT")
				}
				proxyGroups = append(proxyGroups, map[string]any{
					"name":             backupName,
					"type":             "fallback",
					"url":              testURL,
					"interval":         180,
					"max-failed-times": 2,
					"lazy":             true,
					"proxies":          ord,
				})
			}
		}

		// 3. Main selector group for this route: put active strategy first!
		var members []string
		addMember := func(m string) {
			if m != "" && !slices.Contains(members, m) {
				members = append(members, m)
			}
		}
		switch pol.Mode {
		case routes.ModeFixed:
			if rf := resolveNodeName(pol.Fixed); rf != "" {
				addMember(rf)
				desiredSelect[grpName] = rf
			}
			addMember(autoName)
			if backupName != "" {
				addMember(backupName)
			}
		case routes.ModeOrder:
			if backupName != "" {
				addMember(backupName)
				desiredSelect[grpName] = backupName
			}
			addMember(autoName)
		default:
			addMember(autoName)
			desiredSelect[grpName] = autoName
			if backupName != "" {
				addMember(backupName)
			}
		}
		for _, n := range allNodeNames {
			addMember(n)
		}
		if !r.Locked {
			addMember("DIRECT")
		} else {
			addMember("REJECT")
		}
		selGrp := map[string]any{
			"name":    grpName,
			"type":    "select",
			"proxies": members,
		}
		if len(uriProvKeys) > 0 {
			selGrp["use"] = uriProvKeys
		}
		proxyGroups = append(proxyGroups, selGrp)
	}

	// Compile ordered FishLine rules across all route groups (with QUIC blocking!)
	exitTarget := func(id string) string {
		for _, r := range all {
			if r.ID == id {
				if r.Reject {
					return "REJECT"
				}
				if r.Direct && !r.OwnExit() {
					return "DIRECT"
				}
				return routerGroupName(r)
			}
		}
		return routerGroupName(def)
	}
	blocksQUIC := func(id string) bool {
		for _, r := range all {
			if r.ID == id {
				return r.BlocksQUIC()
			}
		}
		return false
	}

	var preDirectRules, postDirectRules []string
	if rm.guardrails != nil {
		preDirectRules, postDirectRules = rm.guardrails.ApplyToMihomoDoc(doc, routerGroupName(def))
	}

	var rulesOut []string
	rulesOut = append(rulesOut, preDirectRules...)
	for _, r := range routes.Listed(all) {
		for _, l := range routes.Lines([]routes.Route{r}, userRules) {
			if l.Set != "" {
				continue
			}
			tgt := exitTarget(l.Route)
			coreRule := l.Core()
			if blocksQUIC(l.Route) && tgt != "DIRECT" && tgt != "REJECT" {
				if qb, ok := routerQuicBlock(coreRule); ok {
					rulesOut = append(rulesOut, qb)
				}
			}
			rulesOut = append(rulesOut, appendRuleTarget(coreRule, tgt))
		}
	}
	rulesOut = append(rulesOut, postDirectRules...)
	defTarget := exitTarget(routes.Default)
	if blocksQUIC(routes.Default) && defTarget != "DIRECT" && defTarget != "REJECT" {
		rulesOut = append(rulesOut, "AND,((NETWORK,UDP),(DST-PORT,443)),REJECT")
	}
	rulesOut = append(rulesOut, "MATCH,"+defTarget)

	doc["proxy-groups"] = proxyGroups
	doc["rules"] = rulesOut

	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, nil, agg, err
	}
	return out, desiredSelect, agg, nil
}

func appendRuleTarget(rule, target string) string {
	if strings.HasSuffix(rule, ",no-resolve") {
		base := strings.TrimSuffix(rule, ",no-resolve")
		return base + "," + target + ",no-resolve"
	}
	return rule + "," + target
}

func routerQuicBlock(coreRule string) (string, bool) {
	if strings.HasPrefix(coreRule, "AND,") || strings.HasPrefix(coreRule, "OR,") || strings.HasPrefix(coreRule, "NOT,") {
		return "", false
	}
	sub := strings.TrimSuffix(coreRule, ",no-resolve")
	return "AND,((NETWORK,UDP),(DST-PORT,443),(" + sub + ")),REJECT", true
}

func shortKernelError(out string) string {
	out = strings.TrimSpace(out)
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		ln := strings.TrimSpace(lines[i])
		if ln != "" {
			if len(ln) > 180 {
				return ln[:180] + "..."
			}
			return ln
		}
	}
	return "mihomo validation error"
}

// validateProxiesFast validates all aggregated proxies and proxy-groups using
// real `clash_meta -t` while substituting minimal `MATCH,DIRECT` rules so
// `-t` skips re-parsing 28 MB of GeoSite.dat/GeoIP.dat from flash (~0.2s vs ~6s).
// The full ruleset is then atomically validated by Mihomo on PUT /configs?force=true.
func (rm *RouteManager) validateProxiesFast(ctx context.Context, compiled []byte) (bool, string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(compiled, &doc); err != nil {
		return false, "", err
	}
	doc["geodata-mode"] = false
	doc["rules"] = []string{"MATCH,DIRECT"}
	if dnsMap, ok := doc["dns"].(map[string]any); ok && dnsMap != nil {
		// Strip geosite/rule-set policies only for the fast proxy-only -t pass
		// (full DNS + GeoSite policies are atomically validated by Mihomo PUT /configs)
		delete(dnsMap, "nameserver-policy")
		delete(dnsMap, "fake-ip-filter")
	}
	fastRaw, err := yaml.Marshal(doc)
	if err != nil {
		return false, "", err
	}
	return rm.profiles.ValidateWithMihomo(ctx, fastRaw)
}

// isolateBrokenProviders tests each enabled provider independently when the
// merged YAML fails `clash_meta -t`, isolating only the offending airport(s)
// so all healthy airports still aggregate and stay online.
func (rm *RouteManager) isolateBrokenProviders(ctx context.Context, baseRaw []byte, enabled []ProviderInfo) map[string]bool {
	bad := map[string]bool{}
	var baseDoc map[string]any
	if yaml.Unmarshal(baseRaw, &baseDoc) != nil || len(baseDoc) == 0 {
		return bad
	}
	for _, p := range enabled {
		// Build minimal probe YAML with ONLY provider p's proxies
		excludeOthers := map[string]bool{}
		for _, o := range enabled {
			if o.ID != p.ID {
				excludeOthers[o.ID] = true
			}
		}
		agg := rm.profiles.AggregateEnabledProxies(excludeOthers)
		probe := map[string]any{
			"geodata-mode": false,
			"rules":        []string{"MATCH,DIRECT"},
		}
		if len(agg.Proxies) > 0 {
			plist := make([]any, 0, len(agg.Proxies))
			for _, ap := range agg.Proxies {
				plist = append(plist, ap.Config)
			}
			probe["proxies"] = plist
		} else {
			continue
		}
		rawProbe, err := yaml.Marshal(probe)
		if err != nil {
			continue
		}
		if _, out, verr := rm.profiles.ValidateWithMihomo(ctx, rawProbe); verr != nil {
			bad[p.ID] = true
			rm.profiles.SetProviderError(p.ID, shortKernelError(out))
		} else {
			rm.profiles.SetProviderError(p.ID, "")
		}
	}
	return bad
}

// Apply aggregates ALL enabled providers + FishLine route groups on top of the
// router's base runtime settings, silently validates with `clash_meta -t`
// (isolating any broken airport without failing healthy ones), and hot-reloads
// Mihomo without dropping TUN or interrupting LAN connectivity.
func (rm *RouteManager) Apply(ctx context.Context) (string, error) {
	basePath := rm.baseRuntimeYAMLPath()
	if basePath == "" {
		return "", errors.New("no base Clash/Mihomo YAML found on router")
	}
	baseRaw, err := os.ReadFile(basePath)
	if err != nil {
		return "", fmt.Errorf("read base YAML: %w", err)
	}

	testURL := rm.store.Get().TestURL
	compiled, desiredSelect, agg, err := rm.compileOverlayEx(baseRaw, testURL, nil)
	if err != nil {
		return "", err
	}

	skippedCount := 0
	if _, out, verr := rm.validateProxiesFast(ctx, compiled); verr != nil {
		// Per-provider fault isolation when >1 providers are enabled
		if len(agg.EnabledProviders) > 1 {
			bad := rm.isolateBrokenProviders(ctx, baseRaw, agg.EnabledProviders)
			if len(bad) > 0 && len(bad) < len(agg.EnabledProviders) {
				skippedCount = len(bad)
				compiled, desiredSelect, agg, err = rm.compileOverlayEx(baseRaw, testURL, bad)
				if err != nil {
					return out, err
				}
				if _, out2, verr2 := rm.validateProxiesFast(ctx, compiled); verr2 != nil {
					return out2, fmt.Errorf("Mihomo -t validation failed: %w", verr2)
				}
			} else {
				return out, fmt.Errorf("Mihomo -t validation failed: %w", verr)
			}
		} else {
			for _, p := range agg.EnabledProviders {
				rm.profiles.SetProviderError(p.ID, shortKernelError(out))
			}
			return out, fmt.Errorf("Mihomo -t validation failed: %w", verr)
		}
	} else {
		for _, p := range agg.EnabledProviders {
			if w := agg.Warnings[p.ID]; w != "" {
				rm.profiles.SetProviderError(p.ID, w)
			} else {
				rm.profiles.SetProviderError(p.ID, "")
			}
		}
	}

	outPath := rm.compiledYAMLPath()
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}
	_ = os.WriteFile(filepath.Join(filepath.Dir(outPath), "config.lastgood.yaml"), baseRaw, 0o644)
	tmp := outPath + ".tmp"
	if err := os.WriteFile(tmp, compiled, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, outPath); err != nil {
		return "", err
	}

	if err := rm.mihomo.ReloadConfigPath(ctx, outPath); err != nil {
		return "", fmt.Errorf("Mihomo hot-reload failed: %w", err)
	}

	if rm.guardrails != nil {
		_ = rm.guardrails.SyncNFTables(ctx)
	}

	for grp, member := range desiredSelect {
		_ = rm.mihomo.SelectProxy(ctx, grp, member)
	}

	now := time.Now().Format("2006-01-02 15:04:05")
	rm.mu.Lock()
	rm.state.Enabled = true
	rm.state.Dirty = false
	rm.state.AppliedAt = now
	_ = rm.saveLocked()
	rm.mu.Unlock()

	if skippedCount > 0 {
		return fmt.Sprintf("Aggregated %d providers (%d nodes, %d groups; skipped %d invalid)", len(agg.EnabledProviders), len(agg.Proxies), len(desiredSelect), skippedCount), nil
	}
	return fmt.Sprintf("Aggregated %d providers (%d nodes, %d groups, zero downtime)", len(agg.EnabledProviders), len(agg.Proxies), len(desiredSelect)), nil
}

// Restore disables FishLine's route overlay and hot-reloads the untouched original OpenClash config.
func (rm *RouteManager) Restore(ctx context.Context) (string, error) {
	basePath := rm.baseRuntimeYAMLPath()
	if basePath == "" {
		return "", errors.New("original config not found")
	}
	if err := rm.mihomo.ReloadConfigPath(ctx, basePath); err != nil {
		return "", err
	}
	rm.mu.Lock()
	rm.state.Enabled = false
	rm.state.Dirty = false
	_ = rm.saveLocked()
	rm.mu.Unlock()
	return "Restored original subscription rules: " + filepath.Base(basePath), nil
}

// WatchReapply runs in the background so if OpenClash restarts or the router
// reboots while FishLine Managed Route Groups / Multi-Provider Aggregation are
// enabled, FishLine automatically re-applies the compiled aggregated config.
func (rm *RouteManager) WatchReapply(ctx context.Context) {
	checkOnce := func() {
		rm.mu.Lock()
		enabled := rm.state.Enabled
		rm.mu.Unlock()
		if !enabled {
			return
		}
		pCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		proxies, err := rm.mihomo.Proxies(pCtx)
		cancel()
		if err != nil {
			return
		}
		if _, ok := proxies["默认"]; !ok {
			aCtx, aCancel := context.WithTimeout(ctx, 25*time.Second)
			_, _ = rm.Apply(aCtx)
			aCancel()
		}
	}

	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Second):
		checkOnce()
	}

	ticker := time.NewTicker(12 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			checkOnce()
		}
	}
}
