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

// toolboxResponse carries formatted diagnostic output plus optional structured
// keys returned by Age key generation.
type toolboxResponse struct {
	Output    string
	PublicKey string
	SecretKey string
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

// toolboxProxyURL returns the local mihomo HTTP proxy URL when the core is
// running and mixed-port is active, or "" when direct mode should be used.
func (a *App) toolboxProxyURL() string {
	if a.core == nil || a.core.Status().State != core.Running {
		return ""
	}
	port := a.settings.Get().MixedPort
	if port <= 0 {
		return ""
	}
	return "http://127.0.0.1:" + strconv.Itoa(port)
}

// lastTickSnapshot returns the latest recorded traffic tick under a.mu.
func (a *App) lastTickSnapshot() Tick {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastTick
}

// trafficStatsReport builds the formatted Traffic Stats toolbox report.
func (a *App) trafficStatsReport() string {
	return toolbox.FormatTrafficStats(a.snapshot(), a.lastTickSnapshot(), a.spent(24*time.Hour, 10))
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
		target := strings.TrimSpace(req.Target)
		if target == "" {
			target = a.settings.Get().DownloadURL
		}
		res, err := toolbox.RunSpeedTest(ctx, target, proxyURL, 10<<20)
		if err != nil {
			return toolboxResponse{}, err
		}
		return toolboxResponse{Output: res.Format()}, nil

	case toolbox.ToolRouteTrace:
		res := a.traceRoute(req.Target)
		return toolboxResponse{Output: res.Format()}, nil

	case toolbox.ToolIPLookup:
		res, err := toolbox.RunIPLookup(ctx, proxyURL)
		if err != nil {
			return toolboxResponse{}, err
		}
		return toolboxResponse{Output: res.Format()}, nil

	case toolbox.ToolMRSLookup:
		q := strings.TrimSpace(req.Target)
		if q == "" {
			return toolboxResponse{}, errors.New(i18n.T("请输入域名、IP 或规则关键词", "Enter a domain, IP, or rule keyword"))
		}
		hits := toolbox.LookupRules(q, a.collectRuleCorpus(), 80)
		return toolboxResponse{Output: toolbox.FormatRuleMatches(q, hits)}, nil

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
		return toolboxResponse{Output: res.Format()}, nil

	case toolbox.ToolNATTest:
		res, err := toolbox.RunNATTest(ctx, req.Target)
		if err != nil && !res.Reachable {
			return toolboxResponse{Output: res.Format()}, err
		}
		return toolboxResponse{Output: res.Format()}, nil

	case toolbox.ToolLocalPing:
		target := strings.TrimSpace(req.Target)
		if target == "" {
			target = a.settings.Get().TestURL
		}
		res, err := toolbox.RunLocalPing(ctx, target, 4, proxyURL)
		if err != nil {
			return toolboxResponse{}, err
		}
		return toolboxResponse{Output: res.Format()}, nil

	case toolbox.ToolTraceroute:
		target := strings.TrimSpace(req.Target)
		if target == "" {
			target = "1.1.1.1"
		}
		res, err := toolbox.RunTraceroute(ctx, target, 16)
		if err != nil && len(res.Hops) == 0 {
			return toolboxResponse{Output: res.Raw}, err
		}
		return toolboxResponse{Output: res.Format()}, nil

	case toolbox.ToolIPerf:
		port := 5201
		if p, err := strconv.Atoi(strings.TrimSpace(req.Secondary)); err == nil && p > 0 {
			port = p
		}
		res, err := toolbox.RunIPerf(ctx, req.Target, port, 5, req.Reverse)
		if err != nil {
			return toolboxResponse{Output: res.Format()}, err
		}
		return toolboxResponse{Output: res.Format()}, nil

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
		return toolboxResponse{Output: toolbox.FormatMediaUnlock(items)}, nil

	case toolbox.ToolTrafficStats:
		return toolboxResponse{Output: a.trafficStatsReport()}, nil

	default:
		return toolboxResponse{}, fmt.Errorf("unknown toolbox module %q", req.Tool)
	}
}
