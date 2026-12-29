package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FFreshFish/FishLine/internal/agecrypt"
	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/provider"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/speed"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

// toolboxRequest holds the parameters submitted from the UI for any of the 12
// Bettbox-aligned toolbox modules.
type toolboxRequest struct {
	Tool      toolbox.ToolID
	Target    string // domain, IP, URL, host, or search query
	Secondary string // DNS server / iPerf port / STUN server / Age keys
	Option    string // DNS qtype / Age mode ("encrypt"|"decrypt"|"keygen")
	Payload   string // Age plaintext/ciphertext body
	UseProxy  bool   // route HTTP/DNS/Unlock/Speed probes through local mihomo proxy
	Reverse   bool   // iPerf3 reverse mode (-R)
}

// toolboxResponse carries both formatted diagnostic output and typed structured
// payloads so every Bettbox-aligned toolbox page renders native visual cards,
// gauges, donut charts, and badges alongside copyable reports.
type toolboxResponse struct {
	Output    string
	PublicKey string
	SecretKey string

	Speed   *toolbox.SpeedTestResult
	Route   *toolbox.RouteTraceResult
	IP      *toolbox.IPLookupResult
	Rules   []toolbox.RuleMatch
	DNS     *toolbox.DNSResult
	NAT     *toolbox.STUNResult
	Ping    *toolbox.PingResult
	Trace   *toolbox.TracerouteResult
	IPerf   *toolbox.IPerfResult
	Unlock  []toolbox.UnlockItem
	Traffic *toolbox.TrafficSnapshot
}

// exportNode extracts a single proxy node from its provider store and returns
// both its clean single-node Clash YAML and standard share URI (ss/vmess/vless/
// trojan/hysteria2/tuic/anytls/socks5/http/wireguard).
func (a *App) exportNode(providerID, nodeName string) (provider.ExportedNode, error) {
	pid := strings.TrimSpace(providerID)
	if pid == "" {
		pid = providerOf(nodeName)
	}
	if pid == "" {
		return provider.ExportedNode{}, errors.New(i18n.T("无法识别该节点所属的提供商", "Could not determine which provider owns this node"))
	}
	return a.providers.ExportNode(pid, display(nodeName))
}

// testSingleNode triggers an immediate latency test for one node on routeID's
// main target URL (defaulting to the global Bettbox true-connection URL).
func (a *App) testSingleNode(ctx context.Context, routeID, nodeName string) error {
	if _, err := a.core.Client(); err != nil {
		return err
	}
	s := a.settings.Get()
	rid := routeID
	if rid == "" {
		rid = routes.Default
	}
	testURL := s.TestURL
	if u := mainURLs(s)[rid]; u != "" {
		testURL = u
	}
	if testURL == "" {
		testURL = settings.Defaults.TestURL
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	a.tests.Now(ctx, []speed.Target{{Node: nodeName, URL: testURL}})
	if providerOf(nodeName) != "" {
		go a.pinger.Now(ctx, []string{nodeName})
	}
	a.readTests()
	return nil
}

// saveAgeSecretKey validates an Age private key (AGE-SECRET-KEY-1...) and adds
// it to Settings.AgeSecretKeys so encrypted subscriptions decrypt automatically.
func (a *App) saveAgeSecretKey(secret string) error {
	secret = strings.TrimSpace(secret)
	if !agecrypt.IsSecretKey(secret) {
		return errors.New(i18n.T("无效的 Age 私钥（应以 AGE-SECRET-KEY-1 开头）", "Invalid Age secret key (must start with AGE-SECRET-KEY-1)"))
	}
	return a.updateSettings(func(s *settings.Settings) {
		if !slices.Contains(s.AgeSecretKeys, secret) {
			s.AgeSecretKeys = append(s.AgeSecretKeys, secret)
		}
	})
}

// toolboxProxyURL returns the authenticated local Mihomo HTTP proxy URL when
// the core is running, or "" when direct mode should be used. On Android it
// uses lockCore's authenticated SelfPort so probes never hit HTTP 407; on
// Desktop it attaches settings.Authentication credentials when configured.
func (a *App) toolboxProxyURL() string {
	if a.core == nil || a.core.Status().State != core.Running {
		return ""
	}
	if p := a.selfProxyURL.Load(); p != nil && *p != "" {
		return *p
	}
	s := a.settings.Get()
	port := a.effectiveMixedPort(s)
	if port <= 0 {
		return ""
	}
	u := &url.URL{
		Scheme: "http",
		Host:   "127.0.0.1:" + strconv.Itoa(port),
	}
	if len(s.Authentication) > 0 {
		if user, pass, ok := strings.Cut(s.Authentication[0], ":"); ok && user != "" {
			u.User = url.UserPassword(user, pass)
		}
	}
	return u.String()
}

// lastTickSnapshot returns the latest recorded traffic tick under a.mu.
func (a *App) lastTickSnapshot() Tick {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastTick
}

// trafficStatsSnapshot returns structured live traffic data for the Traffic Stats view.
func (a *App) trafficStatsSnapshot() toolbox.TrafficSnapshot {
	return toolbox.BuildTrafficSnapshot(a.snapshot(), a.lastTickSnapshot(), a.spent(24*time.Hour, 10))
}

// trafficStatsReport builds the formatted Traffic Stats toolbox report.
func (a *App) trafficStatsReport() string {
	return toolbox.FormatTrafficStats(a.snapshot(), a.lastTickSnapshot(), a.spent(24*time.Hour, 10))
}

// detectLiveIP probes the current exit IP fast (via proxy when useProxy is true
// and the core is running, else direct) for Home's real-time Network Detection card.
func (a *App) detectLiveIP(ctx context.Context, useProxy bool) (toolbox.IPLookupResult, error) {
	proxyURL := ""
	if useProxy {
		proxyURL = a.toolboxProxyURL()
	}
	return toolbox.RunIPLookupFast(ctx, proxyURL)
}

// enrichLiveIPRisk fetches Bettbox's Scamalytics IP risk intelligence for ip so
// clicking the Home Network Detection card immediately opens full risk details.
func (a *App) enrichLiveIPRisk(ctx context.Context, ip string, useProxy bool) (toolbox.IPLookupResult, error) {
	proxyURL := ""
	if useProxy {
		proxyURL = a.toolboxProxyURL()
	}
	res, err := toolbox.FetchScamalytics(ctx, ip, proxyURL)
	if err != nil && proxyURL != "" {
		return toolbox.FetchScamalytics(ctx, ip, "")
	}
	return res, err
}

// speedTestContext describes the current outbound node and routing state shown
// on the right-hand info card of Bettbox's Speed Test page.
func (a *App) speedTestContext(useProxy bool) (outboundName, routeDesc string) {
	snap := a.snapshot()
	proxyURL := ""
	if useProxy {
		proxyURL = a.toolboxProxyURL()
	}
	if proxyURL == "" || snap.Mode == "direct" {
		if !snap.Takeover.On {
			return i18n.T("直连", "Direct"), i18n.T("未启动 · 直连测速", "Inactive · Direct test")
		}
		return i18n.T("直连", "Direct"), i18n.T("直连模式 · 本机测速", "Direct mode · Local test")
	}
	out := i18n.T("代理出口", "Proxy exit")
	if rv := snap.Route(routes.Default); rv.ID != "" {
		if rv.Direct {
			out = i18n.T("直连", "Direct")
		} else if rv.Node != "" {
			out = display(rv.Node)
		}
	}
	modeWord := i18n.T("规则模式", "Rule mode")
	if snap.Mode == "global" {
		modeWord = i18n.T("全局模式", "Global mode")
	}
	return out, modeWord + " · " + i18n.T("经代理测速", "Via proxy")
}

// runSpeedTestLive executes the 3-phase Bettbox speed test with live gauge progress.
func (a *App) runSpeedTestLive(ctx context.Context, srv toolbox.SpeedServer, useProxy bool, onProgress func(toolbox.SpeedTestProgress)) (toolbox.SpeedTestResult, error) {
	proxyURL := ""
	if useProxy {
		proxyURL = a.toolboxProxyURL()
	}
	res, err := toolbox.RunSpeedTestFull(ctx, srv, proxyURL, 10<<20, onProgress)
	res.OutboundName, res.RouteDesc = a.speedTestContext(useProxy)
	return res, err
}

// collectRuleCorpus gathers searchable rule entries from active user rules,
// FishLine's managed route templates, and cached rule-set files on disk.
func (a *App) collectRuleCorpus() []toolbox.RuleMatch {
	const maxCorpus = 8000
	var corpus []toolbox.RuleMatch
	s := a.settings.Get()
	allRoutes := a.routes()
	routeTitle := map[string]string{}
	for _, r := range allRoutes {
		routeTitle[r.ID] = r.Name
	}

	// 1. User rules
	for _, ur := range s.Rules {
		rn := routeTitle[ur.Route]
		if rn == "" {
			rn = ur.Route
		}
		corpus = append(corpus, toolbox.RuleMatch{
			Source: "user",
			Rule:   strings.ToUpper(ur.Kind) + "," + ur.Value,
			Route:  rn,
		})
	}

	// 2. Managed route template rules
	for _, r := range allRoutes {
		for _, raw := range r.Rules {
			if len(corpus) >= maxCorpus {
				return corpus
			}
			corpus = append(corpus, toolbox.RuleMatch{
				Source: "template:" + r.ID,
				Rule:   raw,
				Route:  r.Name,
			})
		}
	}

	// 3. Cached rule-set YAML files (bounded scan to stay responsive)
	if a.ruleSets != nil {
		dir := a.ruleSets.Dir()
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, ent := range entries {
				if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".yaml") {
					continue
				}
				f, err := os.Open(filepath.Join(dir, ent.Name()))
				if err != nil {
					continue
				}
				id := strings.TrimSuffix(ent.Name(), ".yaml")
				sc := bufio.NewScanner(f)
				lines := 0
				for sc.Scan() && len(corpus) < maxCorpus && lines < 1500 {
					line := strings.TrimSpace(sc.Text())
					if line == "" || strings.HasPrefix(line, "#") || line == "payload:" {
						continue
					}
					line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
					line = strings.Trim(line, `"'`)
					if line == "" {
						continue
					}
					lines++
					corpus = append(corpus, toolbox.RuleMatch{
						Source: "ruleset:" + id,
						Rule:   line,
						Route:  id,
					})
				}
				_ = f.Close()
			}
		}
	}
	return corpus
}

// traceRoute evaluates which FishLine rule and route group a domain or IP hits.
func (a *App) traceRoute(rawTarget string) toolbox.RouteTraceResult {
	target := normalizeTraceTarget(rawTarget)
	snap := a.snapshot()
	s := a.settings.Get()
	res := toolbox.RouteTraceResult{
		Target: target,
		Mode:   s.Mode,
	}
	if target == "" {
		res.Note = "Enter a domain (e.g. api.openai.com) or IP (e.g. 1.1.1.1)"
		return res
	}
	if s.Mode == "direct" {
		res.RouteID = "direct"
		res.Route = "DIRECT"
		res.Node = "DIRECT"
		res.Note = "Direct mode bypasses routing rules (except exit-locked groups)."
		return res
	}

	host, ip := target, ""
	if addr, err := netip.ParseAddr(target); err == nil {
		ip, host = addr.String(), ""
	}
	allRoutes := a.routes()
	routeByID := map[string]routes.Route{}
	for _, r := range allRoutes {
		routeByID[r.ID] = r
	}
	routeNode := func(rid string) (name, node string) {
		if r, ok := routeByID[rid]; ok {
			name = r.Name
		} else {
			name = rid
		}
		if rv := snap.Route(rid); rv.ID != "" {
			if rv.Direct {
				node = "DIRECT"
			} else if rv.Node != "" {
				node = display(rv.Node)
			}
		}
		return name, node
	}

	// 1. Check user rules first (highest priority).
	for _, ur := range routes.Active(allRoutes, s.Rules) {
		if matchSimpleRule(ur.Kind, ur.Value, host, ip) {
			rn, nd := routeNode(ur.Route)
			res.Matched = true
			res.Source = "user"
			res.Rule = strings.ToUpper(ur.Kind) + "," + ur.Value
			res.RouteID = ur.Route
			res.Route = rn
			res.Node = nd
			return res
		}
	}

	// 2. Check route templates and attached rule sets.
	for _, r := range allRoutes {
		if r.ID == routes.Default {
			continue
		}
		for _, rule := range r.Rules {
			kind, val, ok := strings.Cut(rule, ",")
			if !ok {
				continue
			}
			val, _, _ = strings.Cut(val, ",")
			if matchSimpleRule(strings.ToLower(strings.TrimSpace(kind)), strings.TrimSpace(val), host, ip) {
				rn, nd := routeNode(r.ID)
				res.Matched = true
				res.Source = "template:" + r.ID
				res.Rule = rule
				res.RouteID = r.ID
				res.Route = rn
				res.Node = nd
				return res
			}
		}
		if a.ruleSets != nil {
			for _, svc := range r.Services {
				if svc.Off || svc.Builtin {
					continue
				}
				if hit, ok := a.ruleSets.Match(svc.ID, host, ip); ok {
					rn, nd := routeNode(r.ID)
					res.Matched = true
					res.Source = "ruleset:" + svc.Name
					res.Rule = hit
					res.RouteID = r.ID
					res.Route = rn
					res.Node = nd
					return res
				}
			}
		}
	}

	// 3. Fallback to default route (or GLOBAL in global mode).
	rn, nd := routeNode(routes.Default)
	res.RouteID = routes.Default
	res.Route = rn
	res.Node = nd
	if s.Mode == "global" {
		res.Note = "Global mode sends unmatched traffic through the active default exit."
	}
	return res
}

func normalizeTraceTarget(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			return strings.ToLower(u.Hostname())
		}
	}
	if h, _, err := net.SplitHostPort(s); err == nil && h != "" {
		s = h
	}
	s = strings.TrimSuffix(s, ".")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(strings.TrimSpace(s))
}

func matchSimpleRule(kind, val, host, ip string) bool {
	val = strings.ToLower(strings.TrimSpace(val))
	switch kind {
	case "domain":
		return host != "" && host == val
	case "domain-suffix", "suffix":
		return host != "" && (host == val || strings.HasSuffix(host, "."+val))
	case "domain-keyword", "keyword":
		return host != "" && strings.Contains(host, val)
	case "ip-cidr", "ip-cidr6", "ip":
		if ip == "" {
			return false
		}
		addr, err := netip.ParseAddr(ip)
		if err != nil {
			return false
		}
		pfx, err := netip.ParsePrefix(val)
		if err != nil {
			if targetAddr, aerr := netip.ParseAddr(val); aerr == nil {
				return addr == targetAddr
			}
			return false
		}
		return pfx.Contains(addr)
	default:
		return false
	}
}

// runToolbox executes any of FishLine's 12 built-in Bettbox-aligned toolbox modules.
func (a *App) runToolbox(ctx context.Context, req toolboxRequest) (toolboxResponse, error) {
	proxyURL := ""
	if req.UseProxy {
		proxyURL = a.toolboxProxyURL()
	}

	switch req.Tool {
	case toolbox.ToolSpeedTest:
		srv := toolbox.SpeedServerByID(req.Option)
		if target := strings.TrimSpace(req.Target); target != "" {
			srv.DownloadURL = target
			if req.Option == "custom" {
				srv.ID = "custom"
				srv.Name = i18n.T("自定义测速节点", "Custom server")
				srv.Country = ""
				srv.UploadURL = ""
				srv.PingURL = target
			}
		} else if dl := a.settings.Get().DownloadURL; dl != "" && srv.DownloadURL == "" {
			srv.DownloadURL = dl
		}
		res, err := a.runSpeedTestLive(ctx, srv, req.UseProxy, nil)
		if err != nil {
			return toolboxResponse{}, err
		}
		return toolboxResponse{Output: res.Format(), Speed: &res}, nil

	case toolbox.ToolRouteTrace:
		res := a.traceRoute(req.Target)
		return toolboxResponse{Output: res.Format(), Route: &res}, nil

	case toolbox.ToolIPLookup:
		res, err := toolbox.RunIPLookupWithSource(ctx, req.Target, proxyURL, req.Option)
		if err != nil {
			return toolboxResponse{}, err
		}
		return toolboxResponse{Output: res.Format(), IP: &res}, nil

	case toolbox.ToolMRSLookup:
		q := strings.TrimSpace(req.Target)
		if q == "" {
			return toolboxResponse{}, errors.New(i18n.T("请输入域名、IP 或规则关键词", "Enter a domain, IP, or rule keyword"))
		}
		hits := toolbox.LookupRules(q, a.collectRuleCorpus(), 80)
		return toolboxResponse{Output: toolbox.FormatRuleMatches(q, hits), Rules: hits}, nil

	case toolbox.ToolDNSQuery:
		domain := strings.TrimSpace(req.Target)
		if domain == "" {
			domain = "www.gstatic.com"
		}
		qtype := strings.TrimSpace(req.Option)
		if qtype == "" {
			qtype = "A"
		}
		server := strings.TrimSpace(req.Secondary)
		res, err := toolbox.RunDNSQuery(ctx, domain, qtype, server, proxyURL)
		if err != nil {
			return toolboxResponse{}, err
		}
		return toolboxResponse{Output: res.Format(), DNS: &res}, nil

	case toolbox.ToolNATTest:
		res, err := toolbox.RunNATTest(ctx, req.Target)
		if err != nil && !res.Reachable {
			return toolboxResponse{Output: res.Format(), NAT: &res}, err
		}
		return toolboxResponse{Output: res.Format(), NAT: &res}, nil

	case toolbox.ToolLocalPing:
		target := strings.TrimSpace(req.Target)
		if target == "" {
			target = a.settings.Get().TestURL
		}
		count := 4
		if n, err := strconv.Atoi(strings.TrimSpace(req.Option)); err == nil && n >= 2 && n <= 20 {
			count = n
		}
		res, err := toolbox.RunLocalPing(ctx, target, count, proxyURL)
		if err != nil {
			return toolboxResponse{Output: res.Format(), Ping: &res}, err
		}
		return toolboxResponse{Output: res.Format(), Ping: &res}, nil

	case toolbox.ToolTraceroute:
		target := strings.TrimSpace(req.Target)
		if target == "" {
			target = "1.1.1.1"
		}
		mode := strings.TrimSpace(req.Option)
		if mode == "" {
			mode = "standard"
		}
		res, err := toolbox.RunTracerouteMode(ctx, target, mode)
		if err != nil && len(res.Hops) == 0 {
			return toolboxResponse{Output: res.Raw, Trace: &res}, err
		}
		return toolboxResponse{Output: res.Format(), Trace: &res}, nil

	case toolbox.ToolIPerf:
		port := 5201
		if p, err := strconv.Atoi(strings.TrimSpace(req.Secondary)); err == nil && p > 0 {
			port = p
		}
		res, err := toolbox.RunIPerf(ctx, req.Target, port, 5, req.Reverse)
		if err != nil {
			return toolboxResponse{Output: res.Format(), IPerf: &res}, err
		}
		return toolboxResponse{Output: res.Format(), IPerf: &res}, nil

	case toolbox.ToolAgeTool:
		mode := strings.ToLower(strings.TrimSpace(req.Option))
		if mode == "" || mode == "keygen" {
			res, err := toolbox.RunAgeKeygen()
			if err != nil {
				return toolboxResponse{}, err
			}
			return toolboxResponse{Output: res.Output, PublicKey: res.PublicKey, SecretKey: res.SecretKey}, nil
		}
		keys := strings.TrimSpace(req.Secondary)
		if keys == "" && mode == "decrypt" {
			keys = strings.Join(a.settings.Get().AgeSecretKeys, "\n")
		}
		res, err := toolbox.RunAgeCrypt(mode, req.Payload, keys)
		if err != nil {
			return toolboxResponse{}, err
		}
		return toolboxResponse{Output: res.Output}, nil

	case toolbox.ToolMediaUnlock:
		items := toolbox.RunMediaUnlock(ctx, proxyURL)
		return toolboxResponse{Output: toolbox.FormatMediaUnlock(items), Unlock: items}, nil

	case toolbox.ToolTrafficStats:
		ts := a.trafficStatsSnapshot()
		return toolboxResponse{Output: a.trafficStatsReport(), Traffic: &ts}, nil

	default:
		return toolboxResponse{}, fmt.Errorf("unknown toolbox module %q", req.Tool)
	}
}
