// Package toolbox provides FishLine's built-in network diagnostics, privacy
// crypto, and analytics backend matching all 12 Bettbox toolbox modules:
// speedTest, routeTrace, ipLookup, mrsLookup, dnsQuery, natTest, localPing,
// traceroute, iperf, ageTool, mediaUnlock, and trafficStats.
package toolbox

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"time"
)

// ToolID identifies one of the 12 built-in FishLine toolbox modules.
type ToolID string

const (
	ToolSpeedTest    ToolID = "speedTest"
	ToolRouteTrace   ToolID = "routeTrace"
	ToolIPLookup     ToolID = "ipLookup"
	ToolMRSLookup    ToolID = "mrsLookup"
	ToolDNSQuery     ToolID = "dnsQuery"
	ToolNATTest      ToolID = "natTest"
	ToolLocalPing    ToolID = "localPing"
	ToolTraceroute   ToolID = "traceroute"
	ToolIPerf        ToolID = "iperf"
	ToolAgeTool      ToolID = "ageTool"
	ToolMediaUnlock  ToolID = "mediaUnlock"
	ToolTrafficStats ToolID = "trafficStats"
)

// ToolMeta describes a toolbox module for Home board shortcuts and the Toolbox page.
type ToolMeta struct {
	ID     ToolID
	Zh     string
	En     string
	DescZh string
	DescEn string
	Tag    string
}

// Catalog lists all 12 Bettbox-aligned toolbox modules in display order.
var Catalog = []ToolMeta{
	{ToolSpeedTest, "网速测试", "Speed Test", "实时测试下行 / 上行吞吐、延迟与抖动", "Measure download/upload throughput, latency & jitter", "NET"},
	{ToolRouteTrace, "路由命中诊断", "Route Trace", "检测域名或 IP 命中的规则与出口策略组", "Inspect matching rule and target route group", "ROUTE"},
	{ToolIPLookup, "IP 与风险检测", "IP Lookup", "查询出口 IP、归属地、ASN 与机房风险评级", "Check exit IP, geo, ASN, and risk score", "IP"},
	{ToolMRSLookup, "规则 / MRS 查询", "Rule Lookup", "检索已加载规则集与模板中的域名/IP条目", "Search user rules, rule sets, and templates", "RULE"},
	{ToolDNSQuery, "DNS 查询", "DNS Query", "通过 UDP / DoH 解析记录并查看延迟与 TTL", "Query A/AAAA/CNAME/TXT/MX records with RTT", "DNS"},
	{ToolNATTest, "NAT / STUN 检测", "NAT / STUN", "RFC 5389 STUN 探测公网映射与 NAT 类型", "Probe NAT mapping and cone/symmetric type", "NAT"},
	{ToolLocalPing, "本机 Ping", "Local Ping", "多轮 TCP/HTTP 连通性、延迟与抖动测试", "Multi-probe latency, jitter, and loss check", "PING"},
	{ToolTraceroute, "路由追踪", "Traceroute", "逐跳追踪数据包路径与每跳响应耗时", "Trace hop-by-hop network path and RTT", "HOP"},
	{ToolIPerf, "iPerf3 测速", "iPerf3 Test", "运行 iPerf3 客户端或 TCP 吞吐基准测试", "Run iPerf3 client bandwidth benchmark", "BW"},
	{ToolAgeTool, "Age 加密工具", "Age Crypto", "生成 X25519 密钥并对配置文件加解密保护", "Generate X25519 keys and encrypt/decrypt configs", "AGE"},
	{ToolMediaUnlock, "流媒体解锁检测", "Media Unlock", "检测 OpenAI、Claude、Netflix、Disney+ 等解锁", "Check AI and streaming service region unlock", "MEDIA"},
	{ToolTrafficStats, "流量统计", "Traffic Stats", "查看今日/本月分路由流量与热点主机排行", "View per-route usage and top active hosts", "STAT"},
}

// HTTPClient returns an *http.Client routed optionally through proxyURL
// (e.g. "http://127.0.0.1:7899") with bounded timeouts and zero telemetry.
func HTTPClient(proxyURL string, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   min(timeout, 6*time.Second),
			KeepAlive: 15 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   min(timeout, 6*time.Second),
		ResponseHeaderTimeout: timeout,
		DisableKeepAlives:     true,
	}
	if proxyURL != "" {
		if u, err := url.Parse(proxyURL); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}
