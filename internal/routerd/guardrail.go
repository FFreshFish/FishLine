package routerd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// KWall-ported constants for Domestic Broadband Silent Guardrails & Smart Scheduling
// (Reference: kiddin9/openwrt-kwall, adapted cleanly for Mihomo Meta + fw4/nftables).

const (
	AIStickyProbeURL    = "https://chat.openai.com/cdn-cgi/trace"
	AIStickyToleranceMs = 30000
	Hysteria2DefaultHop = 30
)

// PrivateHTTPDNSIPv4 are commercial private HTTPDNS endpoints (Ali/Tencent/Baidu/ByteDance)
// blocked on TCP/UDP 80/443 with instant TCP RST / ICMP Admin-Prohibited so domestic apps
// fall back to standard DNS in <5ms without touching public DoH (223.5.5.5 / 1.12.12.12).
var PrivateHTTPDNSIPv4 = []string{
	"203.107.1.0/24",
	"182.254.116.116",
	"119.29.29.98",
	"119.29.29.99",
	"180.76.76.200",
}

// PrivateHTTPDNSDomains are rejected with rcode://refused in Mihomo DNS nameserver-policy.
var PrivateHTTPDNSDomains = []string{
	"httpdns.alicdn.com", "httpdns-api.aliyuncs.com", "httpdns-sc.aliyuncs.com",
	"httpdns.volcengineapi.com", "httpdns.baidu.com", "httpdns.baidubce.com",
	"httpsdns.baidu.com", "httpdns.bilivideo.com", "httpdns.c.cdnhwc2.com",
	"httpdns.music.163.com", "httpdns.n.netease.com", "music.httpdns.c.163.com",
	"lofter.httpdns.c.163.com", "httpdns.push.oppomobile.com", "httpdns.meituan.com",
	"httpdns.jd.com", "dns.weixin.qq.com.cn", "aedns.weixin.qq.com",
}

// CommonNTPDomains are always routed DIRECT alongside UDP/123 so clock sync never deadlocks.
var CommonNTPDomains = []string{
	"ntp.aliyun.com", "ntp1.aliyun.com", "ntp.tencent.com", "time1.cloud.tencent.com",
	"ntp.ntsc.ac.cn", "cn.ntp.org.cn", "cn.pool.ntp.org", "0.openwrt.pool.ntp.org",
	"1.openwrt.pool.ntp.org", "2.openwrt.pool.ntp.org", "3.openwrt.pool.ntp.org",
	"time.apple.com", "time.asia.apple.com", "time.windows.com", "time.cloudflare.com",
}

// PublicBTTrackerSuffixes are forced DIRECT alongside standard BitTorrent ports to prevent
// P2P traffic from leaking onto proxy nodes and triggering airport bans.
var PublicBTTrackerSuffixes = []string{
	"opentrackr.org", "openbittorrent.com", "stealth.si", "torrent.eu.org",
	"exodus.desync.com", "explodie.org", "tracker.cyberia.is", "tracker.moeking.me",
	"tracker.tiny-vps.com", "tracker.dler.org", "tracker.bt4g.com", "bttrack.9you.com",
}

// DirectECSEchoDomains are pinned DIRECT so side routers behind NAT can always probe their
// true domestic broadband public IPv4 (truncated to /24) without hitting proxy exits.
var DirectECSEchoDomains = []string{
	"ip.3322.net", "4.ipw.cn", "ddns.oray.com", "myip.ipip.net",
}

// DefaultFakeIPFilterEntries merges KWall's industrial-grade FakeIP exemption whitelist
// (OS captive probes, gaming consoles & STUN, LAN/Tailscale/ZeroTier, NTP, CN banks, Bilibili MCDN).
var DefaultFakeIPFilterEntries = []string{
	// Exact hosts (OS probes, QQ/WeCom localhost auth, STUN)
	"localhost", "wpad", "isatap", "router.asus.com",
	"msftconnecttest.com", "www.msftconnecttest.com", "msftncsi.com", "www.msftncsi.com",
	"dns.msftncsi.com", "ipv6.msftconnecttest.com",
	"captive.apple.com", "gsp1.apple.com", "mesu.apple.com", "time-ios.apple.com",
	"connectivitycheck.gstatic.com", "connectivitycheck.android.com",
	"connectivitycheck.platform.hicloud.com", "connect.rom.miui.com",
	"detectportal.firefox.com", "nmcheck.gnome.org", "network-test.debian.org",
	"localhost.ptlogin2.qq.com", "localhost.sec.qq.com", "localhost.work.weixin.qq.com",
	"stun.l.google.com", "stun1.l.google.com", "stun2.l.google.com", "stun.qq.com",
	// Suffix patterns (Mihomo `+.domain` matches domain and all subdomains)
	"+.lan", "+.local", "+.localdomain", "+.localhost", "+.home.arpa", "+.in-addr.arpa", "+.ip6.arpa",
	"+.invalid", "+.example", "+.test", "+.ts.net", "+.tailscale.com", "+.zerotier.com",
	"+.pool.ntp.org", "+.ntp.org.cn", "+.ntp.aliyun.com", "+.ntp.tencent.com",
	"+.srv.nintendo.net", "+.n.n.srv.nintendo.net", "+.playstation.net",
	"+.xboxlive.com", "+.battlenet.com.cn", "+.cmbchina.com", "+.95555.com.cn",
	"+.icbc.com.cn", "+.ccb.com", "+.abchina.com", "+.boc.cn", "+.bankcomm.com",
	"+.mcdn.bilivideo.cn", "+.cm.bilibili.com",
}

// AIRestrictedCountries are regions commonly blocked by OpenAI / Claude / Gemini that
// are silently excluded from AI 服务's automatic sticky pool when clean regions exist.
var AIRestrictedCountries = []string{"HK", "MO", "CN", "RU", "BY", "IR", "KP"}

// GuardrailConfig persists the 5 silent broadband guardrails + 3 smart schedulers.
// All 8 default to true (zero-config silent protection matching openwrt-kwall).
type GuardrailConfig struct {
	HTTPDNSGuard      bool `json:"httpdnsGuard"`      // Guardrail 1: nftables TCP RST/UDP reject + Mihomo rcode://refused
	FakeIPWhitelist   bool `json:"fakeipWhitelist"`   // Guardrail 2: Industrial FakeIP filter whitelist
	NTPDirectRescue   bool `json:"ntpDirectRescue"`   // Guardrail 3: UDP 123 + NTP domains DIRECT + bare-IP cold-boot rescue
	StripOverseasAAAA bool `json:"stripOverseasAaaa"` // Guardrail 4: Domestic dual-stack A+AAAA, strip overseas proxy AAAA
	DirectDNSECS      bool `json:"directDnsEcs"`      // Guardrail 5: Dynamic public WAN /24 privacy ECS on domestic DoH
	AIStickyPool      bool `json:"aiStickyPool"`      // Scheduler 6: AI 服务 chat.openai.com/cdn-cgi/trace + 30000ms sticky + strip restricted regions
	Hysteria2Optimize bool `json:"hysteria2Optimize"` // Scheduler 7: Hysteria2 multi-port hop-interval=30s auto-fill
	BitTorrentDirect  bool `json:"bittorrentDirect"`  // Scheduler 8: BT ports + 12 public Tracker suffixes DIRECT anti-ban
}

func DefaultGuardrailConfig() GuardrailConfig {
	return GuardrailConfig{
		HTTPDNSGuard:      true,
		FakeIPWhitelist:   true,
		NTPDirectRescue:   true,
		StripOverseasAAAA: true,
		DirectDNSECS:      true,
		AIStickyPool:      true,
		Hysteria2Optimize: true,
		BitTorrentDirect:  true,
	}
}

// GuardrailStatus reports live runtime telemetry for all guardrails & schedulers.
type GuardrailStatus struct {
	Config                GuardrailConfig `json:"config"`
	ActiveCount           int             `json:"activeCount"`
	TotalCount            int             `json:"totalCount"`
	NFTActive             bool            `json:"nftActive"`
	NFTTable              string          `json:"nftTable"`
	HTTPDNSPackets        int64           `json:"httpdnsPackets"`
	HTTPDNSBytes          int64           `json:"httpdnsBytes"`
	HTTPDNSDomainCount    int             `json:"httpdnsDomainCount"`
	HTTPDNSIPCount        int             `json:"httpdnsIpCount"`
	FakeIPWhitelistCount  int             `json:"fakeipWhitelistCount"`
	DirectECS24           string          `json:"directEcs24"`
	ECSSource             string          `json:"ecsSource"`
	ECSCheckedAt          string          `json:"ecsCheckedAt,omitempty"`
	HasGlobalIPv6         bool            `json:"hasGlobalIpv6"`
	SystemTime            string          `json:"systemTime"`
	ClockHealthy          bool            `json:"clockHealthy"`
	LastNTPSync           string          `json:"lastNtpSync,omitempty"`
	LastNTPResult         string          `json:"lastNtpResult,omitempty"`
	AIStickyURL           string          `json:"aiStickyUrl"`
	AIStickyToleranceMs   int             `json:"aiStickyToleranceMs"`
	AIRestrictedCountries []string        `json:"aiRestrictedCountries"`
	BTTrackerCount        int             `json:"btTrackerCount"`
}

// GuardrailManager owns persistence, live nftables HTTPDNS enforcement, WAN /24 ECS
// discovery, bare-IP NTP clock rescue, and Mihomo DNS/Proxy/Rule guardrail injection.
type GuardrailManager struct {
	mu            sync.RWMutex
	store         *ConfigStore
	path          string
	cfg           GuardrailConfig
	directECS24   string
	ecsSource     string
	ecsCheckedAt  string
	lastNTPSync   string
	lastNTPResult string
}

func NewGuardrailManager(store *ConfigStore) *GuardrailManager {
	dir := store.Get().DataDir
	if dir == "" {
		dir = "/etc/fishline"
	}
	gm := &GuardrailManager{
		store: store,
		path:  filepath.Join(dir, "guardrails.json"),
		cfg:   DefaultGuardrailConfig(),
	}
	if raw, err := os.ReadFile(gm.path); err == nil {
		var saved GuardrailConfig
		if json.Unmarshal(raw, &saved) == nil {
			gm.cfg = saved
		}
	}
	return gm
}

func (gm *GuardrailManager) GetConfig() GuardrailConfig {
	gm.mu.RLock()
	defer gm.mu.RUnlock()
	return gm.cfg
}

func (gm *GuardrailManager) SetConfig(next GuardrailConfig) error {
	gm.mu.Lock()
	gm.cfg = next
	gm.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(gm.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmp := gm.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, gm.path)
}

func (gm *GuardrailManager) ActiveECS24() string {
	gm.mu.RLock()
	defer gm.mu.RUnlock()
	return gm.directECS24
}

// RefreshECS discovers the router's public broadband IPv4 and truncates it to a privacy-safe
// /24 prefix (strictly rejecting RFC1918 and 100.64.0.0/10 ISP CGNAT).
func (gm *GuardrailManager) RefreshECS(ctx context.Context) (ecs24, source string) {
	// 1. Check local non-LAN / WAN Linux interfaces first (works directly on main PPPoE routers)
	if ip, iface := findLocalPublicIPv4(); ip.IsValid() {
		ecs24 = truncateIPv4To24(ip)
		source = "interface:" + iface
	}
	// 2. Fallback for side-router topologies behind NAT: direct domestic IPv4 echo (no proxy)
	if ecs24 == "" {
		if ip, host := probeDirectPublicIPv4(ctx); ip.IsValid() {
			ecs24 = truncateIPv4To24(ip)
			source = "direct:" + host
		}
	}
	gm.mu.Lock()
	if ecs24 != "" {
		gm.directECS24 = ecs24
		gm.ecsSource = source
	} else if gm.directECS24 == "" {
		gm.ecsSource = "cgnat-or-offline"
	}
	gm.ecsCheckedAt = time.Now().Format("2006-01-02 15:04:05")
	ecs24 = gm.directECS24
	source = gm.ecsSource
	gm.mu.Unlock()
	return ecs24, source
}

// IsPublicUnicastIPv4 strictly rejects RFC1918, ISP CGNAT (100.64.0.0/10), FakeIP (198.18/15),
// link-local, loopback, TEST-NET, and multicast/reserved ranges (matching kwall's get_public_wan_ecs24).
func IsPublicUnicastIPv4(addr netip.Addr) bool {
	if !addr.IsValid() || !addr.Is4() {
		return false
	}
	b := addr.As4()
	o1, o2, o3 := int(b[0]), int(b[1]), int(b[2])
	if o1 <= 0 || o1 >= 224 || o1 == 10 || o1 == 127 {
		return false
	}
	if o1 == 100 && o2 >= 64 && o2 <= 127 { // ISP CGNAT 100.64.0.0/10
		return false
	}
	if o1 == 169 && o2 == 254 { // link-local
		return false
	}
	if o1 == 172 && o2 >= 16 && o2 <= 31 { // RFC1918
		return false
	}
	if o1 == 192 && o2 == 168 { // RFC1918
		return false
	}
	if o1 == 192 && o2 == 0 && (o3 == 0 || o3 == 2) {
		return false
	}
	if o1 == 198 && (o2 == 18 || o2 == 19 || (o2 == 51 && o3 == 100)) { // FakeIP / benchmark / TEST-NET-2
		return false
	}
	if o1 == 203 && o2 == 0 && o3 == 113 { // TEST-NET-3
		return false
	}
	return true
}

func truncateIPv4To24(addr netip.Addr) string {
	b := addr.As4()
	return fmt.Sprintf("%d.%d.%d.0/24", b[0], b[1], b[2])
}

func findLocalPublicIPv4() (netip.Addr, string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return netip.Addr{}, ""
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		if strings.HasPrefix(ifc.Name, "utun") || strings.HasPrefix(ifc.Name, "tun") || strings.HasPrefix(ifc.Name, "docker") {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				addr, ok := netip.AddrFromSlice(v4)
				if ok && IsPublicUnicastIPv4(addr) {
					return addr, ifc.Name
				}
			}
		}
	}
	return netip.Addr{}, ""
}

var ipv4ExtractRe = regexp.MustCompile(`\b(\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})\b`)

func probeDirectPublicIPv4(ctx context.Context) (netip.Addr, string) {
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(dctx context.Context, _, address string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 2500 * time.Millisecond}).DialContext(dctx, "tcp4", address)
		},
	}
	client := &http.Client{Transport: tr, Timeout: 3500 * time.Millisecond}
	endpoints := []struct {
		host string
		url  string
	}{
		{"ip.3322.net", "http://ip.3322.net"},
		{"4.ipw.cn", "http://4.ipw.cn"},
		{"ddns.oray.com", "http://ddns.oray.com/checkip"},
	}
	for _, ep := range endpoints {
		pCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
		req, err := http.NewRequestWithContext(pCtx, http.MethodGet, ep.url, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "curl/8.5 FishLine-Guardrail")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		cancel()
		if resp.StatusCode != http.StatusOK {
			continue
		}
		for _, m := range ipv4ExtractRe.FindAllString(string(body), 4) {
			if addr, err := netip.ParseAddr(m); err == nil && IsPublicUnicastIPv4(addr) {
				return addr, ep.host
			}
		}
	}
	return netip.Addr{}, ""
}

func hasGlobalIPv6Address() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		if strings.HasPrefix(ifc.Name, "utun") || strings.HasPrefix(ifc.Name, "tun") {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.To4() != nil {
				continue
			}
			addr, ok := netip.AddrFromSlice(ip)
			if ok && addr.IsGlobalUnicast() && !addr.IsPrivate() {
				return true
			}
		}
	}
	return false
}

// SyncNFTables installs or removes the isolated `inet fishline_guard` nftables table
// for Guardrail #1 (domestic private HTTPDNS instant TCP RST / UDP reject).
// Never touches `inet fw4` or OpenClash tables.
func (gm *GuardrailManager) SyncNFTables(ctx context.Context) error {
	if _, err := exec.LookPath("nft"); err != nil {
		return nil // non-OpenWrt host (e.g. unit test on Windows/Linux dev box)
	}
	cfg := gm.GetConfig()
	if !cfg.HTTPDNSGuard {
		_ = exec.CommandContext(ctx, "nft", "delete", "table", "inet", "fishline_guard").Run()
		return nil
	}
	script := fmt.Sprintf(`table inet fishline_guard
flush table inet fishline_guard
table inet fishline_guard {
	set httpdns_priv_v4 {
		type ipv4_addr
		flags interval
		elements = { %s }
	}
	chain prerouting {
		type filter hook prerouting priority mangle - 5; policy accept;
		ip daddr @httpdns_priv_v4 tcp dport { 80, 443 } counter reject with tcp reset comment "FISHLINE_HTTPDNS"
		ip daddr @httpdns_priv_v4 udp dport { 80, 443 } counter reject with icmpx admin-prohibited comment "FISHLINE_HTTPDNS"
	}
	chain output {
		type filter hook output priority mangle - 5; policy accept;
		ip daddr @httpdns_priv_v4 tcp dport { 80, 443 } counter reject with tcp reset comment "FISHLINE_HTTPDNS"
		ip daddr @httpdns_priv_v4 udp dport { 80, 443 } counter reject with icmpx admin-prohibited comment "FISHLINE_HTTPDNS"
	}
}
`, strings.Join(PrivateHTTPDNSIPv4, ", "))

	cmd := exec.CommandContext(ctx, "nft", "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft apply inet fishline_guard: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

var nftCounterRe = regexp.MustCompile(`counter packets (\d+) bytes (\d+)`)

func readNFTGuardCounters() (active bool, packets, bytes int64) {
	if _, err := exec.LookPath("nft"); err != nil {
		return false, 0, 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "nft", "list", "table", "inet", "fishline_guard").Output()
	if err != nil {
		return false, 0, 0
	}
	active = true
	for _, m := range nftCounterRe.FindAllStringSubmatch(string(out), -1) {
		if len(m) == 3 {
			if p, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				packets += p
			}
			if b, err := strconv.ParseInt(m[2], 10, 64); err == nil {
				bytes += b
			}
		}
	}
	return active, packets, bytes
}

// RescueBareIPNTP performs a 3-second hard-timeout bare-IP NTP clock rescue (zero DNS
// dependency) using AliDNS/DNSPod public NTP IPv4s (203.107.6.88, 119.29.29.29).
func (gm *GuardrailManager) RescueBareIPNTP(ctx context.Context) (string, error) {
	var cmd *exec.Cmd
	nCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if _, err := os.Stat("/usr/sbin/ntpd"); err == nil {
		cmd = exec.CommandContext(nCtx, "/usr/sbin/ntpd", "-n", "-q", "-p", "203.107.6.88", "-p", "119.29.29.29")
	} else if _, err := exec.LookPath("busybox"); err == nil {
		cmd = exec.CommandContext(nCtx, "busybox", "ntpd", "-n", "-q", "-p", "203.107.6.88", "-p", "119.29.29.29")
	} else {
		return "", fmt.Errorf("ntpd not available on this host")
	}
	out, err := cmd.CombinedOutput()
	nowStr := time.Now().Format("2006-01-02 15:04:05")
	msg := "synced via bare IP 203.107.6.88 / 119.29.29.29"
	if err != nil {
		msg = strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
	}
	gm.mu.Lock()
	gm.lastNTPSync = nowStr
	gm.lastNTPResult = msg
	gm.mu.Unlock()
	if err != nil {
		return msg, err
	}
	return msg, nil
}

// Status returns the full real-time observability snapshot of all 5 guardrails + 3 schedulers.
func (gm *GuardrailManager) Status() GuardrailStatus {
	gm.mu.RLock()
	cfg := gm.cfg
	ecs := gm.directECS24
	ecsSrc := gm.ecsSource
	ecsAt := gm.ecsCheckedAt
	lastNTP := gm.lastNTPSync
	lastNTPRes := gm.lastNTPResult
	gm.mu.RUnlock()

	activeCnt := 0
	for _, on := range []bool{
		cfg.HTTPDNSGuard, cfg.FakeIPWhitelist, cfg.NTPDirectRescue, cfg.StripOverseasAAAA,
		cfg.DirectDNSECS, cfg.AIStickyPool, cfg.Hysteria2Optimize, cfg.BitTorrentDirect,
	} {
		if on {
			activeCnt++
		}
	}
	nftOn, pkts, bytesCnt := readNFTGuardCounters()
	now := time.Now()
	return GuardrailStatus{
		Config:                cfg,
		ActiveCount:           activeCnt,
		TotalCount:            8,
		NFTActive:             nftOn,
		NFTTable:              "inet fishline_guard",
		HTTPDNSPackets:        pkts,
		HTTPDNSBytes:          bytesCnt,
		HTTPDNSDomainCount:    len(PrivateHTTPDNSDomains),
		HTTPDNSIPCount:        len(PrivateHTTPDNSIPv4),
		FakeIPWhitelistCount:  len(DefaultFakeIPFilterEntries),
		DirectECS24:           ecs,
		ECSSource:             ecsSrc,
		ECSCheckedAt:          ecsAt,
		HasGlobalIPv6:         hasGlobalIPv6Address(),
		SystemTime:            now.Format("2006-01-02 15:04:05"),
		ClockHealthy:          now.Year() >= 2026,
		LastNTPSync:           lastNTP,
		LastNTPResult:         lastNTPRes,
		AIStickyURL:           AIStickyProbeURL,
		AIStickyToleranceMs:   AIStickyToleranceMs,
		AIRestrictedCountries: slices.Clone(AIRestrictedCountries),
		BTTrackerCount:        len(PublicBTTrackerSuffixes),
	}
}

// ApplyToMihomoDoc injects Guardrails #1/#2/#4/#5 into `doc["dns"]` and Scheduler #7 into
// Hysteria2 proxies in `doc["proxies"]`, returning extra top-priority and tail DIRECT rules
// for Guardrail #3 (NTP) and Scheduler #8 (BitTorrent / Public Trackers).
func (gm *GuardrailManager) ApplyToMihomoDoc(doc map[string]any, defaultGroupName string) (preDirectRules, postDirectRules []string) {
	cfg := gm.GetConfig()
	ecs24 := gm.ActiveECS24()

	// ---- DNS Guardrails (#1 HTTPDNS rcode://refused, #2 FakeIP Filter, #4 Overseas AAAA Strip, #5 Domestic DoH /24 ECS) ----
	dnsMap, ok := doc["dns"].(map[string]any)
	if !ok || dnsMap == nil {
		dnsMap = map[string]any{"enable": true}
		doc["dns"] = dnsMap
	}

	// #1 + #5: nameserver-policy
	policyMap, ok := dnsMap["nameserver-policy"].(map[string]any)
	if !ok || policyMap == nil {
		policyMap = map[string]any{}
	}
	if cfg.HTTPDNSGuard {
		for _, dom := range PrivateHTTPDNSDomains {
			policyMap[dom] = "rcode://refused"
		}
	}
	if cfg.DirectDNSECS && ecs24 != "" {
		// Inject /24 privacy ECS onto domestic direct DoH entries only
		if list := toStringSlice(dnsMap["direct-nameserver"]); len(list) > 0 {
			dnsMap["direct-nameserver"] = applyECSAndDualStack(list, ecs24)
		}
		if list := toStringSlice(dnsMap["proxy-server-nameserver"]); len(list) > 0 {
			dnsMap["proxy-server-nameserver"] = applyECSAndDualStack(list, ecs24)
		}
		hasCNPolicy := false
		for k, v := range policyMap {
			if s, isStr := v.(string); isStr && strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "rcode://") {
				continue
			}
			kl := strings.ToLower(strings.TrimSpace(k))
			if kl == "geosite:cn" || kl == "rule-set:cn" || strings.Contains(kl, ":cn") || strings.Contains(kl, "-cn") || strings.Contains(kl, "china") {
				if sl := toStringSlice(v); len(sl) > 0 {
					policyMap[k] = applyECSAndDualStack(sl, ecs24)
					hasCNPolicy = true
				}
			}
		}
		if !hasCNPolicy {
			policyMap["geosite:cn"] = applyECSAndDualStack([]string{
				"https://doh.pub/dns-query",
				"https://dns.alidns.com/dns-query",
			}, ecs24)
		}
	}
	if len(policyMap) > 0 {
		dnsMap["nameserver-policy"] = policyMap
	}

	// #2: Industrial FakeIP Filter whitelist (merged cleanly without dropping existing entries)
	if cfg.FakeIPWhitelist {
		mode := strings.ToLower(strings.TrimSpace(yamlStr(dnsMap["enhanced-mode"])))
		if mode == "" || mode == "fake-ip" {
			existing := toStringSlice(dnsMap["fake-ip-filter"])
			seen := map[string]bool{}
			merged := make([]string, 0, len(existing)+len(DefaultFakeIPFilterEntries))
			for _, e := range DefaultFakeIPFilterEntries {
				k := strings.ToLower(strings.TrimSpace(e))
				if k != "" && !seen[k] {
					seen[k] = true
					merged = append(merged, e)
				}
			}
			for _, e := range existing {
				k := strings.ToLower(strings.TrimSpace(e))
				if k != "" && !seen[k] {
					seen[k] = true
					merged = append(merged, e)
				}
			}
			dnsMap["fake-ip-filter"] = merged
		}
	}

	// #4: Overseas proxy DNS AAAA stripping + rewrite stale `#<oldGroup>` to `#<defaultGroupName>`
	if nsList := toStringSlice(dnsMap["nameserver"]); len(nsList) > 0 {
		updated := make([]string, 0, len(nsList))
		for _, entry := range nsList {
			u := rewriteMihomoDNSFragment(entry, defaultGroupName, cfg.StripOverseasAAAA)
			updated = append(updated, u)
		}
		dnsMap["nameserver"] = updated
	}

	// ---- Scheduler #7: Hysteria2 Multi-Port Hop-Interval Auto-Fill (30s) ----
	if cfg.Hysteria2Optimize {
		if rawList, ok := doc["proxies"].([]any); ok {
			for _, item := range rawList {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				typ := strings.ToLower(strings.TrimSpace(yamlStr(m["type"])))
				if typ != "hysteria2" && typ != "hy2" {
					continue
				}
				ports := strings.TrimSpace(yamlStr(m["ports"]))
				if ports != "" {
					if _, hasHop := m["hop-interval"]; !hasHop {
						m["hop-interval"] = Hysteria2DefaultHop
					}
				}
			}
		}
	}

	// ---- Guardrail #3: Pre-rules for UDP 123 & NTP domains + Direct ECS echo domains ----
	if cfg.NTPDirectRescue {
		preDirectRules = append(preDirectRules, "AND,((NETWORK,UDP),(DST-PORT,123)),DIRECT")
		for _, dom := range CommonNTPDomains {
			preDirectRules = append(preDirectRules, "DOMAIN,"+dom+",DIRECT")
		}
	}
	if cfg.DirectDNSECS {
		for _, dom := range DirectECSEchoDomains {
			preDirectRules = append(preDirectRules, "DOMAIN,"+dom+",DIRECT")
		}
	}

	// ---- Scheduler #8: Post-rules for BitTorrent ports & 12 Public Tracker suffixes DIRECT ----
	if cfg.BitTorrentDirect {
		postDirectRules = append(postDirectRules, "DST-PORT,6881-6889,DIRECT")
		for _, suf := range PublicBTTrackerSuffixes {
			postDirectRules = append(postDirectRules, "DOMAIN-SUFFIX,"+suf+",DIRECT")
		}
	}

	return preDirectRules, postDirectRules
}

func toStringSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return slices.Clone(t)
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if s := strings.TrimSpace(yamlStr(x)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if s := strings.TrimSpace(t); s != "" {
			return []string{s}
		}
	}
	return nil
}

func isEncryptedDomesticDNS(entry string) bool {
	low := strings.ToLower(strings.TrimSpace(entry))
	if !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "tls://") && !strings.HasPrefix(low, "quic://") {
		return false
	}
	for _, kw := range []string{"alidns", "doh.pub", "dot.pub", "223.5.5.5", "223.6.6.6", "1.12.12.12", "120.53.53.53", "119.29.29.29", "dns.pub", "360.cn"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func applyECSAndDualStack(list []string, ecs24 string) []string {
	out := make([]string, 0, len(list))
	for _, entry := range list {
		if !isEncryptedDomesticDNS(entry) {
			out = append(out, entry)
			continue
		}
		base, frag, _ := strings.Cut(entry, "#")
		params := parseDNSFragmentParams(frag)
		params.Set("ecs", ecs24)
		params.Set("ecs-override", "true")
		params.Del("disable-ipv6") // Preserve full domestic dual-stack A + AAAA!
		out = append(out, base+"#"+encodeDNSFragmentParams(params))
	}
	return out
}

// rewriteMihomoDNSFragment updates an overseas DNS server URL fragment so it routes
// through FishLine's active default group (`#默认`) instead of a stale OpenClash group name,
// and attaches `disable-ipv6=true` when StripOverseasAAAA is active.
func rewriteMihomoDNSFragment(entry, defaultGroup string, stripAAAA bool) string {
	low := strings.ToLower(strings.TrimSpace(entry))
	// Only rewrite proxy/overseas DNS entries (leave domestic plain IP or domestic DoH alone)
	if isEncryptedDomesticDNS(entry) || strings.HasPrefix(low, "rcode://") || strings.HasPrefix(low, "system") {
		return entry
	}
	base, frag, hasFrag := strings.Cut(entry, "#")
	if !hasFrag && !stripAAAA {
		return entry
	}
	var proxyPart string
	params := url.Values{}
	if hasFrag {
		for _, tok := range strings.Split(frag, "&") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			if k, v, isKV := strings.Cut(tok, "="); isKV {
				params.Set(k, v)
			} else if proxyPart == "" {
				proxyPart = tok
			}
		}
	}
	if proxyPart != "" && defaultGroup != "" && !strings.EqualFold(proxyPart, "DIRECT") {
		proxyPart = defaultGroup
	}
	if stripAAAA {
		params.Set("disable-ipv6", "true")
	}
	var parts []string
	if proxyPart != "" {
		parts = append(parts, proxyPart)
	}
	if enc := encodeDNSFragmentParams(params); enc != "" {
		parts = append(parts, enc)
	}
	if len(parts) == 0 {
		return base
	}
	return base + "#" + strings.Join(parts, "&")
}

func parseDNSFragmentParams(frag string) url.Values {
	q := url.Values{}
	for _, tok := range strings.Split(frag, "&") {
		tok = strings.TrimSpace(tok)
		if k, v, ok := strings.Cut(tok, "="); ok && k != "" {
			q.Set(k, v)
		}
	}
	return q
}

func encodeDNSFragmentParams(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+q.Get(k))
	}
	return strings.Join(parts, "&")
}

// WatchGuardrails maintains bare-IP cold-boot NTP rescue, nftables HTTPDNS enforcement,
// and periodic WAN public /24 ECS tracking (auto-reapplying if ISP PPPoE redials!).
func (gm *GuardrailManager) WatchGuardrails(ctx context.Context, onECSChanged func(context.Context)) {
	// 1. Cold-boot RTC rescue if system clock year < 2026
	if gm.GetConfig().NTPDirectRescue && time.Now().Year() < 2026 {
		rCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		_, _ = gm.RescueBareIPNTP(rCtx)
		cancel()
	}
	// 2. Enforce nftables HTTPDNS guardrail immediately on startup
	nCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_ = gm.SyncNFTables(nCtx)
	cancel()

	// 3. Initial WAN /24 ECS discovery (and trigger reapply if found)
	eCtx, eCancel := context.WithTimeout(ctx, 8*time.Second)
	prevECS, _ := gm.RefreshECS(eCtx)
	eCancel()
	if prevECS != "" && gm.GetConfig().DirectDNSECS && onECSChanged != nil {
		onECSChanged(ctx)
	}

	// 4. Periodic 30-minute ECS refresh + nftables drift self-heal
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cfg := gm.GetConfig()
			sCtx, sCancel := context.WithTimeout(ctx, 5*time.Second)
			_ = gm.SyncNFTables(sCtx)
			sCancel()
			if cfg.DirectDNSECS {
				pCtx, pCancel := context.WithTimeout(ctx, 8*time.Second)
				curECS, _ := gm.RefreshECS(pCtx)
				pCancel()
				if curECS != "" && curECS != prevECS {
					prevECS = curECS
					if onECSChanged != nil {
						onECSChanged(ctx)
					}
				}
			}
		}
	}
}
