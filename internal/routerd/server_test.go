package routerd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/FFreshFish/FishLine/internal/agecrypt"
	"github.com/FFreshFish/FishLine/internal/brand"
)

func newMockMihomoServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"version": "v1.19.34", "meta": true})
	})
	mux.HandleFunc("/configs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch || r.Method == http.MethodPut {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"mode": "rule"})
	})
	mux.HandleFunc("/proxies/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/proxies", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"proxies": map[string]any{
				"Proxy":        map[string]any{"name": "Proxy", "type": "Selector", "now": "HK-01 [kitty]", "all": []string{"HK-01 [kitty]", "JP-01 [dama]"}},
				"HK-01 [kitty]": map[string]any{"name": "HK-01 [kitty]", "type": "Vless", "alive": true, "history": []map[string]any{{"delay": 28}}},
				"JP-01 [dama]":  map[string]any{"name": "JP-01 [dama]", "type": "Hysteria2", "alive": true, "history": []map[string]any{{"delay": 52}}},
			},
		})
	})
	mux.HandleFunc("/rules", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"rules": []map[string]any{
				{"type": "DomainSuffix", "payload": "openai.com", "proxy": "Proxy"},
				{"type": "MATCH", "payload": "", "proxy": "DIRECT"},
			},
		})
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"downloadTotal": 123456, "uploadTotal": 45678, "memory": 42000000, "connections": []any{},
		})
	})
	mux.HandleFunc("/traffic", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{\"up\":1024,\"down\":8192}\n"))
	})
	return httptest.NewServer(mux)
}

func TestRouterdMultiProviderAggregationAndRoutes(t *testing.T) {
	mock := newMockMihomoServer(t)
	defer mock.Close()

	tmp := t.TempDir()
	ocDir := filepath.Join(tmp, "openclash")
	profDir := filepath.Join(tmp, "profiles")
	_ = os.MkdirAll(ocDir, 0o755)
	_ = os.MkdirAll(profDir, 0o755)

	// Airport 1: block YAML with info row + HK + JP
	kittyYAML := `mixed-port: 7893
geodata-mode: true
tun:
  enable: true
  device: utun
proxies:
  - name: 本周期剩余流量：350GB
    type: vless
    server: 1.1.1.1
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
  - name: 🇭🇰 香港-01
    type: vless
    server: 1.2.3.4
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    tls: true
    servername: kitty.example.com
  - name: 🇯🇵 日本-01
    type: vless
    server: 1.2.3.5
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
`
	// Airport 2: pure JSON Clash config (like iepl.yaml) with colliding HK name + JP + US
	damaJSON := `{
  "mixed-port": 7890,
  "proxies": [
    {"name": "🇭🇰 香港-01", "type": "vless", "server": "8.8.8.8", "port": 443, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "tls": true, "servername": "dama.example.com"},
    {"name": "🇯🇵 日本东京-01", "type": "vless", "server": "8.8.4.4", "port": 443, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"},
    {"name": "🇺🇸 美国-01", "type": "vless", "server": "9.9.9.9", "port": 443, "uuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}
  ]
}`
	_ = os.WriteFile(filepath.Join(ocDir, "kitty.yaml"), []byte(kittyYAML), 0o644)
	_ = os.WriteFile(filepath.Join(ocDir, "dama.yaml"), []byte(damaJSON), 0o644)

	srv := NewServer(Config{
		Listen:        "127.0.0.1:0",
		Mode:          "coexist",
		MihomoAPI:     mock.URL,
		ProxyPort:     0,
		OpenClashDir:  ocDir,
		ProfilesDir:   profDir,
		DataDir:       tmp,
		TestURL:       brand.DefaultTestURL,
		ActiveProfile: filepath.Join(ocDir, "kitty.yaml"),
		DefaultSkin:   "ocean-light",
	})
	h := srv.Handler()

	// 1. Embedded index & logo
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), brand.DisclaimerZH) || !strings.Contains(rec.Body.String(), "提供商聚合池") {
		t.Fatalf("GET / failed or missing Providers UI: code=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/logo.png", nil))
	if rec.Code != 200 || !bytes.HasPrefix(rec.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("GET /logo.png invalid PNG: code=%d len=%d", rec.Code, rec.Body.Len())
	}

	// 2. Providers discovery: kitty auto-enabled on first run, dama discovered with 3 JSON nodes
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/providers", nil))
	if rec.Code != 200 {
		t.Fatalf("GET /api/providers failed: %d %s", rec.Code, rec.Body.String())
	}
	var provResp struct {
		EnabledCount int            `json:"enabledCount"`
		TotalNodes   int            `json:"totalNodes"`
		Providers    []ProviderInfo `json:"providers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &provResp); err != nil {
		t.Fatalf("decode /api/providers: %v", err)
	}
	if provResp.EnabledCount != 1 || len(provResp.Providers) != 2 {
		t.Fatalf("expected 1 enabled out of 2 providers, got enabled=%d total=%d", provResp.EnabledCount, len(provResp.Providers))
	}

	// 3. Toggle ON dama.yaml -> instant multi-airport aggregation!
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/providers/toggle", strings.NewReader(`{"id":"openclash:dama.yaml","enabled":true}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"enabledCount":2`) {
		t.Fatalf("POST /api/providers/toggle failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Single-node export strips deterministic [provider] suffix and exports exact server!
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/proxies/export?name=%F0%9F%87%AD%F0%9F%87%B0+%E9%A6%99%E6%B8%AF-01+%5Bdama%5D", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "8.8.8.8") || strings.Contains(rec.Body.String(), "1.2.3.4") {
		t.Fatalf("single-node export [dama] failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5. Age-encrypted provider auto-decrypts, enables, and aggregates immediately!
	pub, sec, err := agecrypt.GenerateKey()
	if err != nil {
		t.Fatalf("age keygen: %v", err)
	}
	sub3YAML := `proxies:
  - name: 🇸🇬 新加坡-01
    type: vless
    server: 4.3.2.1
    port: 443
    uuid: 22222222-3333-4444-5555-666666666666
`
	cipherBytes, err := agecrypt.Encrypt([]byte(sub3YAML), []string{pub}, true)
	if err != nil {
		t.Fatalf("age encrypt: %v", err)
	}
	impBody, _ := json.Marshal(ImportRequest{
		Name:    "my-age-airport",
		Content: string(cipherBytes),
		AgeKey:  sec,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/providers/add", bytes.NewReader(impBody)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"decryptedAge":true`) || !strings.Contains(rec.Body.String(), `"enabledCount":3`) {
		t.Fatalf("POST /api/providers/add Age failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 6. Cross-Provider Route Groups Compilation:
	//    - AI 服务 scoped ONLY to provider "dama" + region "JP" + blockQuic
	//    - 流媒体 uses cross-airport Order failover: [dama] HK -> [kitty] HK -> [my-age-airport] SG
	//    - 开发 uses Auto across ALL 3 enabled airports!
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/routes/policy", strings.NewReader(`{"id":"ai","mode":"auto","providers":["dama"],"regions":["JP"],"blockQuic":true,"locked":true,"applyNow":false}`)))
	if rec.Code != 200 {
		t.Fatalf("update AI policy failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/routes/policy", strings.NewReader(`{"id":"media","mode":"order","order":["🇭🇰 香港-01 [dama]","🇭🇰 香港-01 [kitty]","🇸🇬 新加坡-01 [my-age-airport]"],"applyNow":false}`)))
	if rec.Code != 200 {
		t.Fatalf("update media cross-airport order failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/routes/group", strings.NewReader(`{"action":"add","name":"游戏专线"}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "游戏专线") {
		t.Fatalf("add custom route group failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	compiled, desired, err := srv.routes.CompileOverlay([]byte(kittyYAML), brand.DefaultTestURL)
	if err != nil {
		t.Fatalf("CompileOverlay failed: %v", err)
	}
	var outDoc struct {
		TUN         map[string]any   `yaml:"tun"`
		Proxies     []map[string]any `yaml:"proxies"`
		ProxyGroups []struct {
			Name    string   `yaml:"name"`
			Type    string   `yaml:"type"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(compiled, &outDoc); err != nil {
		t.Fatalf("unmarshal compiled YAML: %v", err)
	}
	if outDoc.TUN["device"] != "utun" {
		t.Fatalf("expected TUN device utun preserved, got %v", outDoc.TUN)
	}
	proxyNames := map[string]bool{}
	for _, p := range outDoc.Proxies {
		n := yamlStr(p["name"])
		proxyNames[n] = true
		if strings.Contains(n, "本周期剩余流量") {
			t.Fatalf("traffic info row leaked into compiled proxies: %q", n)
		}
	}
	for _, want := range []string{
		"🇭🇰 香港-01 [kitty]",
		"🇯🇵 日本-01 [kitty]",
		"🇭🇰 香港-01 [dama]",
		"🇯🇵 日本东京-01 [dama]",
		"🇺🇸 美国-01 [dama]",
		"🇸🇬 新加坡-01 [my-age-airport]",
	} {
		if !proxyNames[want] {
			t.Fatalf("compiled proxies missing %q (have %v)", want, proxyNames)
		}
	}
	groupByName := map[string]struct {
		Type    string
		Proxies []string
	}{}
	for _, g := range outDoc.ProxyGroups {
		groupByName[g.Name] = struct {
			Type    string
			Proxies []string
		}{Type: g.Type, Proxies: g.Proxies}
	}
	for _, wantGrp := range []string{"AI 服务", "AI 服务·自动", "流媒体", "流媒体·备用", "开发", "游戏专线", "默认"} {
		if _, ok := groupByName[wantGrp]; !ok {
			t.Fatalf("compiled proxy-groups missing %q", wantGrp)
		}
	}
	if desired["流媒体"] != "流媒体·备用" {
		t.Fatalf("desired[流媒体] = %q, want 流媒体·备用", desired["流媒体"])
	}
	// Verify AI 服务·自动 ONLY contains dama's JP node (+ REJECT due to locked=true) and NOT kitty's JP node!
	aiAuto := groupByName["AI 服务·自动"]
	if aiAuto.Type != "url-test" || len(aiAuto.Proxies) != 2 || aiAuto.Proxies[0] != "🇯🇵 日本东京-01 [dama]" || aiAuto.Proxies[1] != "REJECT" {
		t.Fatalf("AI 服务·自动 provider+region scoping unexpected: %+v", aiAuto)
	}
	// Verify 流媒体·备用 preserves exact cross-airport failover order across 3 airports!
	mediaBak := groupByName["流媒体·备用"]
	wantOrder := []string{"🇭🇰 香港-01 [dama]", "🇭🇰 香港-01 [kitty]", "🇸🇬 新加坡-01 [my-age-airport]"}
	if mediaBak.Type != "fallback" || strings.Join(mediaBak.Proxies, "|") != strings.Join(wantOrder, "|") {
		t.Fatalf("流媒体·备用 cross-airport order unexpected: %+v", mediaBak)
	}
	// Verify 开发·自动 aggregates ALL 6 nodes across ALL 3 airports!
	devAuto := groupByName["开发·自动"]
	if devAuto.Type != "url-test" || len(devAuto.Proxies) != 6 {
		t.Fatalf("开发·自动 should aggregate all 6 nodes across 3 airports, got %+v", devAuto)
	}
	rulesJoined := strings.Join(outDoc.Rules, "\n")
	for _, wantRule := range []string{
		"AND,((NETWORK,UDP),(DST-PORT,443),(DOMAIN-SUFFIX,openai.com)),REJECT",
		"DOMAIN-SUFFIX,openai.com,AI 服务",
		"MATCH,默认",
	} {
		if !strings.Contains(rulesJoined, wantRule) {
			t.Fatalf("compiled rules missing %q", wantRule)
		}
	}

	// 7. Route trace against Mihomo rules
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/toolbox/route-trace", strings.NewReader(`{"target":"api.openai.com"}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "DOMAIN-SUFFIX,openai.com") || !strings.Contains(rec.Body.String(), "HK-01 [kitty]") {
		t.Fatalf("POST /api/toolbox/route-trace failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestKWallBroadbandGuardrailsAndSmartScheduling(t *testing.T) {
	// 1. Public unicast IPv4 strict RFC1918 + CGNAT rejection
	for _, bad := range []string{"10.0.0.1", "100.64.1.2", "100.127.255.1", "127.0.0.1", "169.254.1.1", "172.16.0.1", "192.168.1.223", "198.18.0.1", "224.0.0.1"} {
		if IsPublicUnicastIPv4(netip.MustParseAddr(bad)) {
			t.Fatalf("IsPublicUnicastIPv4(%s) = true, want false", bad)
		}
	}
	for _, good := range []string{"125.93.9.184", "114.114.114.114", "100.63.1.1", "100.128.0.1"} {
		if !IsPublicUnicastIPv4(netip.MustParseAddr(good)) {
			t.Fatalf("IsPublicUnicastIPv4(%s) = false, want true", good)
		}
	}

	// 2. End-to-end compilation verifying all 5 Guardrails + 3 Smart Schedulers
	mock := newMockMihomoServer(t)
	defer mock.Close()
	tmp := t.TempDir()
	ocDir := filepath.Join(tmp, "openclash")
	profDir := filepath.Join(tmp, "profiles")
	_ = os.MkdirAll(ocDir, 0o755)
	_ = os.MkdirAll(profDir, 0o755)

	baseYAML := `mixed-port: 7893
geodata-mode: true
dns:
  enable: true
  ipv6: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  direct-nameserver:
    - https://doh.pub/dns-query
    - https://dns.alidns.com/dns-query
  nameserver:
    - https://dns.cloudflare.com/dns-query#节点选择
    - https://dns.google/dns-query#节点选择
  nameserver-policy:
    rule-set:cn:
      - https://doh.pub/dns-query
proxies:
  - name: 🇭🇰 香港-01
    type: vless
    server: 1.1.1.2
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
  - name: 🇯🇵 日本-HY2
    type: hysteria2
    server: 5.6.7.8
    port: 443
    ports: 20000-30000
    password: secret
`
	_ = os.WriteFile(filepath.Join(ocDir, "kitty.yaml"), []byte(baseYAML), 0o644)

	srv := NewServer(Config{
		Listen:        "127.0.0.1:0",
		Mode:          "coexist",
		MihomoAPI:     mock.URL,
		OpenClashDir:  ocDir,
		ProfilesDir:   profDir,
		DataDir:       tmp,
		ActiveProfile: filepath.Join(ocDir, "kitty.yaml"),
	})
	// Inject a deterministic WAN public /24 ECS for unit test verification
	srv.guardrails.mu.Lock()
	srv.guardrails.directECS24 = "125.93.9.0/24"
	srv.guardrails.ecsSource = "direct:ip.3322.net"
	srv.guardrails.mu.Unlock()

	compiled, _, err := srv.routes.CompileOverlay([]byte(baseYAML), brand.DefaultTestURL)
	if err != nil {
		t.Fatalf("CompileOverlay with guardrails failed: %v", err)
	}

	var doc struct {
		DNS struct {
			DirectNS []string       `yaml:"direct-nameserver"`
			NS       []string       `yaml:"nameserver"`
			Policy   map[string]any `yaml:"nameserver-policy"`
			FakeIP   []string       `yaml:"fake-ip-filter"`
		} `yaml:"dns"`
		Proxies     []map[string]any `yaml:"proxies"`
		ProxyGroups []struct {
			Name      string   `yaml:"name"`
			Type      string   `yaml:"type"`
			URL       string   `yaml:"url"`
			Tolerance int      `yaml:"tolerance"`
			Proxies   []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(compiled, &doc); err != nil {
		t.Fatalf("unmarshal guardrail YAML: %v", err)
	}

	// Guardrail 1: 18 Private HTTPDNS domains -> rcode://refused
	if doc.DNS.Policy["httpdns.alicdn.com"] != "rcode://refused" || doc.DNS.Policy["dns.weixin.qq.com.cn"] != "rcode://refused" {
		t.Fatalf("missing HTTPDNS rcode://refused in nameserver-policy: %v", doc.DNS.Policy)
	}
	// Guardrail 2: Industrial FakeIP Filter whitelist merged
	if !slices.Contains(doc.DNS.FakeIP, "captive.apple.com") || !slices.Contains(doc.DNS.FakeIP, "+.srv.nintendo.net") || !slices.Contains(doc.DNS.FakeIP, "+.mcdn.bilivideo.cn") {
		t.Fatalf("missing industrial FakeIP whitelist entries: %v", doc.DNS.FakeIP)
	}
	// Guardrail 4: Overseas proxy DNS rewritten from #节点选择 -> #默认 + disable-ipv6=true
	if len(doc.DNS.NS) != 2 || !strings.Contains(doc.DNS.NS[0], "#默认&disable-ipv6=true") {
		t.Fatalf("overseas nameserver not rewritten with #默认&disable-ipv6=true: %v", doc.DNS.NS)
	}
	// Guardrail 5: Domestic DoH injected with /24 privacy ECS and NO disable-ipv6
	if len(doc.DNS.DirectNS) != 2 || !strings.Contains(doc.DNS.DirectNS[0], "ecs=125.93.9.0/24") || strings.Contains(doc.DNS.DirectNS[0], "disable-ipv6") {
		t.Fatalf("direct-nameserver ECS/dual-stack mismatch: %v", doc.DNS.DirectNS)
	}
	// Guardrail 3 & Scheduler 8: UDP 123 NTP pre-rule + BitTorrent & Tracker post-rules
	if len(doc.Rules) < 20 || doc.Rules[0] != "AND,((NETWORK,UDP),(DST-PORT,123)),DIRECT" {
		t.Fatalf("expected UDP 123 NTP DIRECT first, got %q", doc.Rules[0])
	}
	joinedRules := strings.Join(doc.Rules, "\n")
	for _, want := range []string{"DOMAIN,ntp.aliyun.com,DIRECT", "DOMAIN,ip.3322.net,DIRECT", "DST-PORT,6881-6889,DIRECT", "DOMAIN-SUFFIX,opentrackr.org,DIRECT"} {
		if !strings.Contains(joinedRules, want) {
			t.Fatalf("missing guardrail rule %q", want)
		}
	}
	// Scheduler 6: AI 服务 sticky probe + 30000ms tolerance + excludes HK node automatically!
	foundAI := false
	for _, g := range doc.ProxyGroups {
		if g.Name == "AI 服务·自动" {
			foundAI = true
			if g.URL != AIStickyProbeURL || g.Tolerance != AIStickyToleranceMs {
				t.Fatalf("AI sticky probe/tolerance mismatch: url=%q tol=%d", g.URL, g.Tolerance)
			}
			if len(g.Proxies) != 1 || g.Proxies[0] != "🇯🇵 日本-HY2 [kitty]" {
				t.Fatalf("AI pool should auto-exclude HK and keep JP only, got %v", g.Proxies)
			}
		}
	}
	if !foundAI {
		t.Fatalf("AI 服务·自动 group missing")
	}
	// Scheduler 7: Hysteria2 multi-port hop-interval=30 auto-filled
	foundHY2 := false
	for _, p := range doc.Proxies {
		if yamlStr(p["type"]) == "hysteria2" {
			foundHY2 = true
			if parseProxyPort(p["hop-interval"]) != 30 {
				t.Fatalf("Hysteria2 hop-interval not auto-filled to 30: %v", p)
			}
		}
	}
	if !foundHY2 {
		t.Fatalf("hysteria2 proxy missing")
	}

	// API check: GET /api/guardrails
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/guardrails", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"directEcs24":"125.93.9.0/24"`) || !strings.Contains(rec.Body.String(), `"activeCount":8`) {
		t.Fatalf("GET /api/guardrails failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
