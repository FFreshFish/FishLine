package routerd

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FFreshFish/FishLine/internal/brand"
	"github.com/FFreshFish/FishLine/internal/brand/logo"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

//go:embed web/*
var webFS embed.FS

// Server serves FishLine's OpenWrt/iStoreOS side-router REST/SSE API and
// embedded zero-CDN Web UI.
type Server struct {
	store      *ConfigStore
	mihomo     *MihomoClient
	profiles   *ProfileManager
	guardrails *GuardrailManager
	routes     *RouteManager

	ipMu       sync.RWMutex
	lastIP     *toolbox.IPLookupResult
	lastIPTime time.Time
}

func NewServer(cfg Config) *Server {
	store := NewConfigStore(cfg)
	mihomo := NewMihomoClient(store)
	profiles := NewProfileManager(store, mihomo)
	guardrails := NewGuardrailManager(store)
	routeMgr := NewRouteManager(store, mihomo, profiles, guardrails)
	return &Server{
		store:      store,
		mihomo:     mihomo,
		profiles:   profiles,
		guardrails: guardrails,
		routes:     routeMgr,
	}
}

// StartBackground launches lightweight background watchers (route reapply +
// KWall broadband guardrails: bare-IP NTP rescue, nftables HTTPDNS, dynamic /24 ECS).
func (s *Server) StartBackground(ctx context.Context) {
	go s.routes.WatchReapply(ctx)
	go s.guardrails.WatchGuardrails(ctx, func(wctx context.Context) {
		if s.routes.IsEnabled() {
			aCtx, cancel := context.WithTimeout(wctx, 25*time.Second)
			_, _ = s.routes.Apply(aCtx)
			cancel()
		}
	})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Embedded FishLine pixel-art brand logo
	mux.HandleFunc("GET /logo.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(logo.LogoPNG())
	})

	// Core API
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("GET /api/routes", s.handleRoutesSnapshot)
	mux.HandleFunc("POST /api/routes/policy", s.handleRoutePolicy)
	mux.HandleFunc("POST /api/routes/group", s.handleRouteGroupAction)
	mux.HandleFunc("POST /api/routes/service", s.handleRouteServiceAction)
	mux.HandleFunc("POST /api/routes/rule", s.handleRouteRuleAction)
	mux.HandleFunc("POST /api/routes/apply", s.handleRouteApply)
	mux.HandleFunc("POST /api/routes/restore", s.handleRouteRestore)
	mux.HandleFunc("GET /api/proxies", s.handleProxies)
	mux.HandleFunc("POST /api/proxies/select", s.handleSelectProxy)
	mux.HandleFunc("POST /api/proxies/delay", s.handleProxyDelay)
	mux.HandleFunc("GET /api/proxies/export", s.handleExportNode)
	mux.HandleFunc("POST /api/mode", s.handleSetMode)
	mux.HandleFunc("GET /api/connections", s.handleConnections)
	mux.HandleFunc("DELETE /api/connections", s.handleCloseConnections)

	// Multi-Provider Aggregation Pool & Age encryption keys (FishLine native model)
	mux.HandleFunc("GET /api/providers", s.handleListProviders)
	mux.HandleFunc("POST /api/providers/toggle", s.handleToggleProvider)
	mux.HandleFunc("POST /api/providers/move", s.handleMoveProvider)
	mux.HandleFunc("POST /api/providers/add", s.handleAddProvider)
	mux.HandleFunc("POST /api/providers/refresh", s.handleRefreshProvider)
	mux.HandleFunc("POST /api/providers/delete", s.handleDeleteProvider)

	// Legacy profile aliases & Age keys
	mux.HandleFunc("GET /api/profiles", s.handleListProviders)
	mux.HandleFunc("POST /api/profiles/import", s.handleAddProvider)
	mux.HandleFunc("GET /api/profiles/age-keys", s.handleListAgeKeys)
	mux.HandleFunc("POST /api/profiles/age-keys", s.handleSaveAgeKey)

	// Domestic Broadband Silent Guardrails & Smart Scheduling (KWall engine)
	mux.HandleFunc("GET /api/guardrails", s.handleGetGuardrails)
	mux.HandleFunc("POST /api/guardrails", s.handleSetGuardrails)
	mux.HandleFunc("POST /api/guardrails/refresh-ecs", s.handleRefreshECS)
	mux.HandleFunc("POST /api/guardrails/ntp-sync", s.handleNTPSync)

	// Daemon settings
	mux.HandleFunc("GET /api/config", s.handleGetConfig)
	mux.HandleFunc("POST /api/config", s.handleSetConfig)

	// 12 Bettbox-aligned Toolbox endpoints
	mux.HandleFunc("GET /api/toolbox/speedtest/stream", s.handleSpeedTestStream)
	mux.HandleFunc("POST /api/toolbox/ip", s.handleIPLookup)
	mux.HandleFunc("POST /api/toolbox/unlock", s.handleMediaUnlock)
	mux.HandleFunc("POST /api/toolbox/route-trace", s.handleRouteTrace)
	mux.HandleFunc("POST /api/toolbox/mrs-lookup", s.handleMRSLookup)
	mux.HandleFunc("POST /api/toolbox/dns", s.handleDNSQuery)
	mux.HandleFunc("POST /api/toolbox/nat", s.handleNATTest)
	mux.HandleFunc("POST /api/toolbox/ping", s.handleLocalPing)
	mux.HandleFunc("POST /api/toolbox/traceroute", s.handleTraceroute)
	mux.HandleFunc("POST /api/toolbox/iperf", s.handleIPerf)
	mux.HandleFunc("POST /api/toolbox/age", s.handleAgeTool)
	mux.HandleFunc("GET /api/toolbox/traffic", s.handleTrafficStats)

	// Embedded Web SPA
	sub, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/", fileServer)

	return s.withMiddleware(mux)
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if sec := strings.TrimSpace(s.store.Get().AuthSecret); sec != "" {
				auth := strings.TrimPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
				if auth == "" {
					auth = r.URL.Query().Get("token")
				}
				if auth != sec {
					writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized", "needAuth": true})
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16<<20))
	return dec.Decode(dst)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	cfg := s.store.Get()
	sys := ReadSystemStatus()

	ver, verErr := s.mihomo.Version(ctx)
	mCfg, _ := s.mihomo.Configs(ctx)
	conns, _ := s.mihomo.Connections(ctx)
	traffic, _ := s.mihomo.SampleTraffic(ctx)
	proxies, _ := s.mihomo.Proxies(ctx)

	mode := "rule"
	if m, ok := mCfg["mode"].(string); ok && m != "" {
		mode = strings.ToLower(m)
	}

	type quickGroup struct {
		Name  string `json:"name"`
		Type  string `json:"type"`
		Now   string `json:"now"`
		Count int    `json:"count"`
		Delay int    `json:"delay"`
	}
	var groups []quickGroup
	for name, p := range proxies {
		if len(p.All) == 0 || name == "GLOBAL" {
			continue
		}
		delay := 0
		if nowP, ok := proxies[p.Now]; ok && len(nowP.History) > 0 {
			delay = nowP.History[len(nowP.History)-1].Delay
		}
		groups = append(groups, quickGroup{
			Name:  name,
			Type:  p.Type,
			Now:   p.Now,
			Count: len(p.All),
			Delay: delay,
		})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Count > groups[j].Count })
	if len(groups) > 8 {
		groups = groups[:8]
	}

	providers := s.profiles.ListProviders()
	var enabledNames []string
	enabledNodes := 0
	for _, pf := range providers {
		if pf.Enabled {
			enabledNames = append(enabledNames, pf.Name)
			enabledNodes += pf.NodeCount
		}
	}
	activeProf := strings.Join(enabledNames, " · ")

	s.ipMu.RLock()
	cachedIP := s.lastIP
	s.ipMu.RUnlock()

	coreMem := conns.Memory
	if coreMem <= 0 {
		coreMem = sys.CoreRSSBytes
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"brand": map[string]any{
			"name":         brand.Name,
			"version":      brand.Version,
			"repo":         brand.Repo,
			"repoUrl":      brand.RepoURL,
			"attribution":  brand.AttributionZH,
			"privacy":      brand.PrivacyPledgeZH,
			"disclaimerZh": brand.DisclaimerZH,
			"disclaimerEn": brand.DisclaimerEN,
			"presetUrls":   brand.PresetTestURLs,
		},
		"config": map[string]any{
			"mode":        cfg.Mode,
			"listen":      cfg.Listen,
			"mihomoApi":   cfg.MihomoAPI,
			"proxyPort":   cfg.ProxyPort,
			"testUrl":     cfg.TestURL,
			"defaultSkin": cfg.DefaultSkin,
		},
		"system": sys,
		"core": map[string]any{
			"connected":            verErr == nil,
			"error":                errStr(verErr),
			"version":              ver.Version,
			"meta":                 ver.Meta,
			"routingMode":          mode,
			"activeProfile":        activeProf,
			"profileCount":         len(providers),
			"enabledProviderCount": len(enabledNames),
			"enabledProviders":     enabledNames,
			"aggregatedNodes":      enabledNodes,
			"memory":               coreMem,
			"activeConns":          len(conns.Connections),
			"downTotal":            conns.DownloadTotal,
			"upTotal":              conns.UploadTotal,
			"downRate":             traffic.Down,
			"upRate":               traffic.Up,
		},
		"quickGroups":  groups,
		"routeSummary": s.routes.Snapshot(ctx),
		"guardrails":   s.guardrails.Status(),
		"cachedIP":     cachedIP,
		"speedServers": toolbox.DefaultSpeedServers,
	})
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ---- FishLine Route Groups & Per-Service Exit Policy Handlers ----

func (s *Server) handleRoutesSnapshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.routes.Snapshot(ctx))
}

func (s *Server) handleRoutePolicy(w http.ResponseWriter, r *http.Request) {
	var req PolicyUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	msg, err := s.routes.UpdatePolicy(ctx, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "detail": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg, "snapshot": s.routes.Snapshot(ctx)})
}

func (s *Server) handleRouteGroupAction(w http.ResponseWriter, r *http.Request) {
	var req GroupActionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	id, err := s.routes.MutateGroup(ctx, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "snapshot": s.routes.Snapshot(ctx)})
}

func (s *Server) handleRouteServiceAction(w http.ResponseWriter, r *http.Request) {
	var req ServiceActionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	splitID, err := s.routes.MutateService(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "splitId": splitID, "snapshot": s.routes.Snapshot(ctx)})
}

func (s *Server) handleRouteRuleAction(w http.ResponseWriter, r *http.Request) {
	var req RuleActionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.routes.MutateRule(req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": s.routes.Snapshot(ctx)})
}

func (s *Server) handleRouteApply(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	msg, err := s.routes.Apply(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "detail": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg, "snapshot": s.routes.Snapshot(ctx)})
}

func (s *Server) handleRouteRestore(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	msg, err := s.routes.Restore(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg, "snapshot": s.routes.Snapshot(ctx)})
}

func (s *Server) handleProxies(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	proxies, err := s.mihomo.Proxies(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	var groups []MihomoProxy
	nodes := map[string]MihomoProxy{}
	for name, p := range proxies {
		if len(p.All) > 0 {
			groups = append(groups, p)
		}
		nodes[name] = p
	}
	// Put GLOBAL last, prioritize Selector / URLTest with most nodes first
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Name == "GLOBAL" {
			return false
		}
		if groups[j].Name == "GLOBAL" {
			return true
		}
		if groups[i].Type != groups[j].Type {
			if groups[i].Type == "Selector" {
				return true
			}
			if groups[j].Type == "Selector" {
				return false
			}
		}
		return len(groups[i].All) > len(groups[j].All)
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"groups": groups,
		"nodes":  nodes,
	})
}

func (s *Server) handleSelectProxy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Group string `json:"group"`
		Node  string `json:"node"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.mihomo.SelectProxy(r.Context(), req.Group, req.Node); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "group": req.Group, "node": req.Node})
}

func (s *Server) handleProxyDelay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Group     string `json:"group"`
		Node      string `json:"node"`
		TestURL   string `json:"testUrl"`
		TimeoutMs int    `json:"timeoutMs"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if req.Group != "" {
		delays, err := s.mihomo.TestGroupDelay(ctx, req.Group, req.TestURL, req.TimeoutMs)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"delays": delays})
		return
	}
	delay, err := s.mihomo.TestProxyDelay(ctx, req.Node, req.TestURL, req.TimeoutMs)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": req.Node, "delay": delay})
}

func (s *Server) handleExportNode(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	exp, err := s.profiles.ExportNode(name)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, exp)
}

func (s *Server) handleSetMode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	m := strings.ToLower(strings.TrimSpace(req.Mode))
	if m != "rule" && m != "global" && m != "direct" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid mode"})
		return
	}
	if err := s.mihomo.PatchConfig(r.Context(), map[string]any{"mode": m}); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": m})
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	c, err := s.mihomo.Connections(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCloseConnections(w http.ResponseWriter, r *http.Request) {
	if err := s.mihomo.CloseAllConnections(r.Context()); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) providerListPayload() map[string]any {
	list := s.profiles.ListProviders()
	enabledCnt := 0
	totalNodes := 0
	for _, p := range list {
		if p.Enabled {
			enabledCnt++
			totalNodes += p.NodeCount
		}
	}
	return map[string]any{
		"providers":    list,
		"profiles":     list, // legacy alias
		"enabledCount": enabledCnt,
		"totalNodes":   totalNodes,
		"ageKeys":      len(s.profiles.LoadAgeKeys()),
	}
}

func (s *Server) handleListProviders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.providerListPayload())
}

func (s *Server) handleToggleProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	info, err := s.profiles.SetProviderEnabled(req.ID, req.Enabled)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	msg, applyErr := s.routes.Apply(ctx)
	if applyErr != nil {
		// Roll back toggle cleanly so existing healthy pool stays untouched
		_, _ = s.profiles.SetProviderEnabled(info.ID, !req.Enabled)
		s.profiles.SetProviderError(info.ID, shortKernelError(applyErr.Error()))
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":     applyErr.Error(),
			"detail":    msg,
			"providers": s.profiles.ListProviders(),
		})
		return
	}
	resp := s.providerListPayload()
	resp["ok"] = true
	resp["message"] = msg
	resp["routes"] = s.routes.Snapshot(ctx)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMoveProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID        string `json:"id"`
		Direction string `json:"direction"` // "up" | "down"
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if _, err := s.profiles.MoveProviderPriority(req.ID, req.Direction); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	msg, _ := s.routes.Apply(ctx)
	resp := s.providerListPayload()
	resp["ok"] = true
	resp["message"] = msg
	resp["routes"] = s.routes.Snapshot(ctx)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAddProvider(w http.ResponseWriter, r *http.Request) {
	var req ImportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	res, err := s.profiles.Import(ctx, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "coreOutput": res.CoreOutput})
		return
	}
	// Immediately aggregate into live Mihomo without requiring manual switching!
	applyMsg, applyErr := s.routes.Apply(ctx)
	if applyErr != nil {
		// Keep saved file disabled with warning so existing network is untouched
		_, _ = s.profiles.SetProviderEnabled(res.Provider.ID, false)
		s.profiles.SetProviderError(res.Provider.ID, shortKernelError(applyErr.Error()))
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":     applyErr.Error(),
			"detail":    applyMsg,
			"providers": s.profiles.ListProviders(),
		})
		return
	}
	resp := s.providerListPayload()
	resp["ok"] = true
	resp["provider"] = res.Provider
	resp["profile"] = res.Profile
	resp["decryptedAge"] = res.DecryptedAge
	resp["coreValidated"] = true
	resp["message"] = applyMsg
	resp["routes"] = s.routes.Snapshot(ctx)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRefreshProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID  string `json:"id"`
		All bool   `json:"all"`
	}
	_ = decodeJSON(r, &req)
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	refreshed := 0
	var errs []string
	if req.All || req.ID == "" {
		for _, p := range s.profiles.ListProviders() {
			if p.URL == "" {
				continue
			}
			if _, err := s.profiles.RefreshProvider(ctx, p.ID); err != nil {
				errs = append(errs, p.Name+": "+err.Error())
			} else {
				refreshed++
			}
		}
	} else {
		if _, err := s.profiles.RefreshProvider(ctx, req.ID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		refreshed = 1
	}

	applyMsg, applyErr := s.routes.Apply(ctx)
	if applyErr != nil && refreshed == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": applyErr.Error()})
		return
	}
	resp := s.providerListPayload()
	resp["ok"] = true
	resp["refreshed"] = refreshed
	resp["warnings"] = errs
	resp["message"] = applyMsg
	resp["routes"] = s.routes.Snapshot(ctx)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDeleteProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.profiles.DeleteProvider(req.ID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	msg, _ := s.routes.Apply(ctx)
	resp := s.providerListPayload()
	resp["ok"] = true
	resp["message"] = msg
	resp["routes"] = s.routes.Snapshot(ctx)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListAgeKeys(w http.ResponseWriter, r *http.Request) {
	keys := s.profiles.LoadAgeKeys()
	masked := make([]string, 0, len(keys))
	for _, k := range keys {
		if len(k) > 22 {
			masked = append(masked, k[:18]+"••••"+k[len(k)-4:])
		} else {
			masked = append(masked, "••••")
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(keys), "keys": masked})
}

func (s *Server) handleSaveAgeKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Secret string `json:"secret"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.profiles.SaveAgeKey(req.Secret); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetGuardrails(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.guardrails.Status())
}

func (s *Server) handleSetGuardrails(w http.ResponseWriter, r *http.Request) {
	var next GuardrailConfig
	if err := decodeJSON(r, &next); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.guardrails.SetConfig(next); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	nftErr := s.guardrails.SyncNFTables(ctx)
	if next.DirectDNSECS && s.guardrails.ActiveECS24() == "" {
		_, _ = s.guardrails.RefreshECS(ctx)
	}
	var applyMsg string
	if s.routes.IsEnabled() {
		applyMsg, _ = s.routes.Apply(ctx)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"status":   s.guardrails.Status(),
		"nftError": errStr(nftErr),
		"message":  applyMsg,
		"routes":   s.routes.Snapshot(ctx),
	})
}

func (s *Server) handleRefreshECS(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	prev := s.guardrails.ActiveECS24()
	ecs, src := s.guardrails.RefreshECS(ctx)
	var applyMsg string
	if ecs != "" && ecs != prev && s.routes.IsEnabled() && s.guardrails.GetConfig().DirectDNSECS {
		applyMsg, _ = s.routes.Apply(ctx)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"ecs24":   ecs,
		"source":  src,
		"message": applyMsg,
		"status":  s.guardrails.Status(),
	})
}

func (s *Server) handleNTPSync(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	msg, err := s.guardrails.RescueBareIPNTP(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":  err.Error(),
			"detail": msg,
			"status": s.guardrails.Status(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": msg,
		"status":  s.guardrails.Status(),
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleSetConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode         string `json:"mode"`
		MihomoAPI    string `json:"mihomoApi"`
		MihomoSecret string `json:"mihomoSecret"`
		ProxyPort    int    `json:"proxyPort"`
		TestURL      string `json:"testUrl"`
		DefaultSkin  string `json:"defaultSkin"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	err := s.store.Update(func(c *Config) {
		if req.Mode == "coexist" || req.Mode == "standalone" {
			c.Mode = req.Mode
		}
		if strings.TrimSpace(req.MihomoAPI) != "" {
			c.MihomoAPI = strings.TrimSpace(req.MihomoAPI)
		}
		if req.MihomoSecret != "" {
			c.MihomoSecret = strings.TrimSpace(req.MihomoSecret)
		}
		if req.ProxyPort > 0 && req.ProxyPort < 65536 {
			c.ProxyPort = req.ProxyPort
		}
		if strings.TrimSpace(req.TestURL) != "" {
			c.TestURL = strings.TrimSpace(req.TestURL)
		}
		if req.DefaultSkin == "paper" || req.DefaultSkin == "ocean-light" || req.DefaultSkin == "ocean-dark" {
			c.DefaultSkin = req.DefaultSkin
		}
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": s.store.Get()})
}

// ---- 12 Bettbox Toolbox Handlers ----

func (s *Server) toolboxProxy(useProxy bool) string {
	if !useProxy {
		return ""
	}
	return s.store.Get().ProxyURL()
}

func (s *Server) handleSpeedTestStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "streaming unsupported"})
		return
	}
	srvID := r.URL.Query().Get("server")
	customURL := strings.TrimSpace(r.URL.Query().Get("customUrl"))
	useProxy := r.URL.Query().Get("useProxy") != "0"

	srv := toolbox.SpeedServerByID(srvID)
	if customURL != "" {
		srv = toolbox.SpeedServer{
			ID:          "custom",
			Name:        "Custom Endpoint",
			Country:     "GL",
			Provider:    "Custom",
			DownloadURL: customURL,
		}
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	sendEvt := func(ev string, data any) {
		raw, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev, raw)
		flusher.Flush()
	}

	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()

	res, err := toolbox.RunSpeedTestFull(ctx, srv, s.toolboxProxy(useProxy), 12<<20, func(p toolbox.SpeedTestProgress) {
		sendEvt("progress", p)
	})
	if err != nil {
		sendEvt("error", map[string]any{"error": err.Error()})
		return
	}
	sendEvt("done", res)
}

func (s *Server) handleIPLookup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target   string `json:"target"`
		Source   string `json:"source"`
		UseProxy bool   `json:"useProxy"`
		Fast     bool   `json:"fast"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 16*time.Second)
	defer cancel()

	proxyURL := s.toolboxProxy(req.UseProxy)
	var (
		res toolbox.IPLookupResult
		err error
	)
	if req.Fast && strings.TrimSpace(req.Target) == "" {
		res, err = toolbox.RunIPLookupFast(ctx, proxyURL)
	} else {
		res, err = toolbox.RunIPLookupWithSource(ctx, req.Target, proxyURL, req.Source)
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	if strings.TrimSpace(req.Target) == "" && req.UseProxy {
		s.ipMu.Lock()
		cp := res
		s.lastIP = &cp
		s.lastIPTime = time.Now()
		s.ipMu.Unlock()
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMediaUnlock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UseProxy bool `json:"useProxy"`
	}
	_ = decodeJSON(r, &req)
	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	items := toolbox.RunMediaUnlock(ctx, s.toolboxProxy(req.UseProxy))
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleRouteTrace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target string `json:"target"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	target := strings.TrimSpace(req.Target)
	target = strings.TrimPrefix(strings.TrimPrefix(target, "https://"), "http://")
	if i := strings.IndexByte(target, '/'); i >= 0 {
		target = target[:i]
	}
	if h, _, ok := strings.Cut(target, ":"); ok && !strings.Contains(target, "]") {
		target = h
	}
	target = strings.ToLower(strings.TrimSpace(target))
	if target == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请输入域名、URL 或 IP"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	rules, err := s.mihomo.Rules(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	proxies, _ := s.mihomo.Proxies(ctx)
	matched, ruleDesc := matchMihomoRules(target, rules)
	group := matched
	node := group
	if _, leaf, _ := resolveExitChain(proxies, group); leaf != "" {
		node = leaf
	} else if p, ok := proxies[group]; ok && p.Now != "" {
		node = p.Now
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"target":  target,
		"rule":    ruleDesc,
		"route":   group,
		"node":    node,
		"total":   len(rules),
		"matched": ruleDesc != "MATCH (Default)",
	})
}

func matchMihomoRules(target string, rules []MihomoRule) (proxy, ruleDesc string) {
	ip, ipErr := netip.ParseAddr(target)
	isIP := ipErr == nil
	for _, r := range rules {
		t := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(r.Type)), "-", "")
		p := strings.ToLower(strings.TrimSpace(r.Payload))
		switch t {
		case "DOMAIN":
			if !isIP && target == p {
				return r.Proxy, "DOMAIN," + r.Payload
			}
		case "DOMAINSUFFIX":
			if !isIP && (target == p || strings.HasSuffix(target, "."+p)) {
				return r.Proxy, "DOMAIN-SUFFIX," + r.Payload
			}
		case "DOMAINKEYWORD":
			if !isIP && p != "" && strings.Contains(target, p) {
				return r.Proxy, "DOMAIN-KEYWORD," + r.Payload
			}
		case "IPCIDR", "IPCIDR6":
			if isIP {
				if pref, err := netip.ParsePrefix(strings.Split(r.Payload, ",")[0]); err == nil && pref.Contains(ip) {
					return r.Proxy, "IP-CIDR," + r.Payload
				}
			}
		case "MATCH":
			return r.Proxy, "MATCH (Default)"
		}
	}
	return "DIRECT", "MATCH (Default)"
}

func (s *Server) handleMRSLookup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query string `json:"query"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	rules, err := s.mihomo.Rules(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	corpus := make([]toolbox.RuleMatch, 0, len(rules))
	for _, ru := range rules {
		corpus = append(corpus, toolbox.RuleMatch{
			Source: ru.Type,
			Rule:   ru.Type + "," + ru.Payload,
			Route:  ru.Proxy,
		})
	}
	hits := toolbox.LookupRules(req.Query, corpus, 150)
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "total": len(rules)})
}

func (s *Server) handleDNSQuery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain   string `json:"domain"`
		QType    string `json:"qtype"`
		Server   string `json:"server"`
		UseProxy bool   `json:"useProxy"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := toolbox.RunDNSQuery(ctx, req.Domain, req.QType, req.Server, s.toolboxProxy(req.UseProxy))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleNATTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Server string `json:"server"`
	}
	_ = decodeJSON(r, &req)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := toolbox.RunNATTest(ctx, req.Server)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLocalPing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target   string `json:"target"`
		Count    int    `json:"count"`
		UseProxy bool   `json:"useProxy"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.Count <= 0 || req.Count > 20 {
		req.Count = 4
	}
	ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
	defer cancel()
	res, err := toolbox.RunLocalPing(ctx, req.Target, req.Count, s.toolboxProxy(req.UseProxy))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTraceroute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target string `json:"target"`
		Mode   string `json:"mode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	res, err := toolbox.RunTracerouteMode(ctx, req.Target, req.Mode)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleIPerf(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Duration int    `json:"duration"`
		Reverse  bool   `json:"reverse"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.Port <= 0 {
		req.Port = 5201
	}
	if req.Duration <= 0 || req.Duration > 15 {
		req.Duration = 5
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	res, err := toolbox.RunIPerf(ctx, req.Host, req.Port, req.Duration, req.Reverse)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAgeTool(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"` // "keygen" | "encrypt" | "decrypt"
		Keys string `json:"keys"`
		Data string `json:"data"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.Mode == "keygen" {
		res, err := toolbox.RunAgeKeygen()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}
	res, err := toolbox.RunAgeCrypt(req.Mode, req.Data, req.Keys)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTrafficStats(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	conns, err := s.mihomo.Connections(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	sample, _ := s.mihomo.SampleTraffic(ctx)

	type aggItem struct {
		Name  string `json:"name"`
		Bytes int64  `json:"bytes"`
		Conns int    `json:"conns"`
	}
	byClient := map[string]*aggItem{}
	byHost := map[string]*aggItem{}
	byChain := map[string]*aggItem{}
	for _, c := range conns.Connections {
		tot := c.Download + c.Upload
		src := c.Metadata.SourceIP
		if src == "" {
			src = "local"
		}
		if _, ok := byClient[src]; !ok {
			byClient[src] = &aggItem{Name: src}
		}
		byClient[src].Bytes += tot
		byClient[src].Conns++

		host := c.Metadata.Host
		if host == "" {
			host = c.Metadata.DestinationIP
		}
		if host != "" {
			if _, ok := byHost[host]; !ok {
				byHost[host] = &aggItem{Name: host}
			}
			byHost[host].Bytes += tot
			byHost[host].Conns++
		}

		ch := "DIRECT"
		if len(c.Chains) > 0 {
			ch = c.Chains[0]
		}
		if _, ok := byChain[ch]; !ok {
			byChain[ch] = &aggItem{Name: ch}
		}
		byChain[ch].Bytes += tot
		byChain[ch].Conns++
	}
	topN := func(m map[string]*aggItem, n int) []aggItem {
		list := make([]aggItem, 0, len(m))
		for _, v := range m {
			list = append(list, *v)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Bytes > list[j].Bytes })
		if len(list) > n {
			list = list[:n]
		}
		return list
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"downRate":    sample.Down,
		"upRate":      sample.Up,
		"downTotal":   conns.DownloadTotal,
		"upTotal":     conns.UploadTotal,
		"memory":      conns.Memory,
		"activeConns": len(conns.Connections),
		"topClients":  topN(byClient, 10),
		"topHosts":    topN(byHost, 12),
		"byChain":     topN(byChain, 8),
	})
}

// Helper for query parsing if needed
var _ = strconv.Itoa
