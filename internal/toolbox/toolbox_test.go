package toolbox

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/FFreshFish/FishLine/internal/model"
)

func TestCatalogCoversAll12BettboxTools(t *testing.T) {
	if len(Catalog) != 12 {
		t.Fatalf("expected 12 toolbox modules, got %d", len(Catalog))
	}
	seen := map[ToolID]bool{}
	for _, item := range Catalog {
		if item.ID == "" || item.Zh == "" || item.En == "" || seen[item.ID] {
			t.Fatalf("invalid or duplicate catalog entry: %+v", item)
		}
		seen[item.ID] = true
	}
}

func TestAgeToolboxFlow(t *testing.T) {
	kp, err := RunAgeKeygen()
	if err != nil {
		t.Fatalf("RunAgeKeygen: %v", err)
	}
	enc, err := RunAgeCrypt("encrypt", "proxies:\n  - name: test\n", kp.PublicKey)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	dec, err := RunAgeCrypt("decrypt", enc.Output, kp.SecretKey)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !strings.Contains(dec.Output, "name: test") {
		t.Fatalf("unexpected decrypted output: %q", dec.Output)
	}
}

func TestSTUNPacketParse(t *testing.T) {
	_, txID, err := buildSTUNRequest()
	if err != nil {
		t.Fatal(err)
	}
	// Construct a valid RFC 5389 Binding Response with XOR-MAPPED-ADDRESS 203.0.113.5:54321
	pkt := make([]byte, 32)
	binary.BigEndian.PutUint16(pkt[0:2], stunBindingResponse)
	binary.BigEndian.PutUint16(pkt[2:4], 12)
	binary.BigEndian.PutUint32(pkt[4:8], stunMagicCookie)
	copy(pkt[8:20], txID[:])
	binary.BigEndian.PutUint16(pkt[20:22], stunAttrXorMapped)
	binary.BigEndian.PutUint16(pkt[22:24], 8)
	pkt[25] = 0x01 // IPv4
	binary.BigEndian.PutUint16(pkt[26:28], uint16(54321)^uint16(stunMagicCookie>>16))
	ip := net.IPv4(203, 0, 113, 5).To4()
	var cookie [4]byte
	binary.BigEndian.PutUint32(cookie[:], stunMagicCookie)
	for i := range 4 {
		pkt[28+i] = ip[i] ^ cookie[i]
	}
	got, err := parseSTUNResponse(pkt, txID)
	if err != nil {
		t.Fatalf("parseSTUNResponse: %v", err)
	}
	if got != "203.0.113.5:54321" {
		t.Fatalf("got %q, want 203.0.113.5:54321", got)
	}
}

func TestLocalPingAndSpeedTestLoopback(t *testing.T) {
	payload := bytes.Repeat([]byte("A"), 256*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	pingRes, err := RunLocalPing(context.Background(), srv.URL, 2, "")
	if err != nil || pingRes.Received != 2 {
		t.Fatalf("RunLocalPing failed: %+v %v", pingRes, err)
	}
	spdRes, err := RunSpeedTest(context.Background(), srv.URL, "", int64(len(payload)))
	if err != nil || spdRes.Bytes != int64(len(payload)) {
		t.Fatalf("RunSpeedTest failed: %+v %v", spdRes, err)
	}

	// Verify Bettbox 3-phase full speed test (latency + download + upload + progress callbacks).
	var phases []string
	fullRes, err := RunSpeedTestFull(context.Background(), SpeedServer{
		ID:          "loopback",
		Name:        "Loopback",
		Country:     "CN",
		DownloadURL: srv.URL,
		UploadURL:   srv.URL,
		PingURL:     srv.URL,
	}, "", int64(len(payload)), func(p SpeedTestProgress) {
		phases = append(phases, p.Phase)
	})
	if err != nil || fullRes.Bytes != int64(len(payload)) || fullRes.UploadBytes == 0 || fullRes.LatencyMs < 0 {
		t.Fatalf("RunSpeedTestFull failed: %+v %v", fullRes, err)
	}
	if len(phases) < 3 {
		t.Fatalf("expected live progress phases, got %v", phases)
	}
}

func TestIPSourceBodyParsers(t *testing.T) {
	r1, err := parseIPSourceBody("http://ip-api.com/json/?lang=zh-CN", `{"status":"success","query":"120.85.171.117","countryCode":"CN","regionName":"广东省","city":"广州市","as":"AS4134 Chinanet","org":"China Telecom"}`, 25)
	if err != nil || r1.IP != "120.85.171.117" || r1.Country != "CN" || r1.ASN != "AS4134" || r1.City != "广州市" {
		t.Fatalf("ip-api parse failed: %+v %v", r1, err)
	}
	r2, err := parseIPSourceBody("https://myip.ipip.net/json", `{"ret":"ok","data":{"ip":"120.85.171.117","location":["中国","广东","广州","","电信"]}}`, 18)
	if err != nil || r2.IP != "120.85.171.117" || r2.Country != "CN" || r2.Org != "电信" {
		t.Fatalf("ipip parse failed: %+v %v", r2, err)
	}
	r3, err := parseIPSourceBody("https://www.qualcomm.cn/cdn-cgi/trace", "ip=120.85.171.117\nloc=CN\ncolo=HKG\n", 12)
	if err != nil || r3.IP != "120.85.171.117" || r3.Colo != "HKG" {
		t.Fatalf("trace parse failed: %+v %v", r3, err)
	}
	if cc, colo := parseAppleEndpointCode("cnsha1-edge-bx-001.aaplimg.com"); cc != "CN" || colo != "SHA" {
		t.Fatalf("parseAppleEndpointCode = (%q, %q), want (CN, SHA)", cc, colo)
	}
}

func TestSpeedGaugeFraction(t *testing.T) {
	if got := SpeedGaugeFraction(0); got != 0 {
		t.Fatalf("SpeedGaugeFraction(0) = %v, want 0", got)
	}
	if got := SpeedGaugeFraction(100); got != 0.5 {
		t.Fatalf("SpeedGaugeFraction(100) = %v, want 0.5 (midpoint of 9 Bettbox marks)", got)
	}
	if got := SpeedGaugeFraction(1500); got != 1 {
		t.Fatalf("SpeedGaugeFraction(1500) = %v, want 1", got)
	}
}

func TestParsersAndFormatters(t *testing.T) {
	hops := ParseTraceroute("  1    <1 ms     1 ms     1 ms  192.168.1.1\n  2     *        *        *     Request timed out.\n  3    12 ms    11 ms    13 ms  1.1.1.1\n")
	if len(hops) != 3 || hops[0].Addr != "192.168.1.1" || hops[1].Addr != "*" || !hops[1].Timeout || hops[2].Addr != "1.1.1.1" || hops[2].AvgRTTMs < 11 {
		t.Fatalf("unexpected hops: %+v", hops)
	}
	matches := LookupRules("openai", []RuleMatch{
		{Source: "template:ai", Rule: "DOMAIN-SUFFIX,openai.com", Route: "AI 服务"},
		{Source: "template:dev", Rule: "DOMAIN-SUFFIX,github.com", Route: "开发"},
	}, 10)
	if len(matches) != 1 || matches[0].Route != "AI 服务" {
		t.Fatalf("unexpected rule matches: %+v", matches)
	}
	snap := model.Snapshot{Routes: []model.RouteView{{ID: "ai", Name: "AI 服务"}}}
	tick := model.Tick{Down: 2048, Up: 1024, Active: 3, TodayDown: 10 << 20, TodayUp: 2 << 20}
	spent := model.Spent{ByRoute: map[string]int64{"ai": 5 << 20}}
	ts := BuildTrafficSnapshot(snap, tick, spent)
	if ts.ActiveConns != 3 || ts.TodayUp != 2<<20 || len(ts.ByRoute) != 1 || ts.ByRoute[0].Share != 1 {
		t.Fatalf("unexpected TrafficSnapshot: %+v", ts)
	}
	stats := FormatTrafficStats(snap, tick, spent)
	if !strings.Contains(stats, "AI 服务") || !strings.Contains(stats, "Active Conns: 3") {
		t.Fatalf("unexpected traffic stats:\n%s", stats)
	}
}

// TestLiveNetworkSmoke exercises real IP lookup and Bettbox speed-test providers
// when FISHLINE_LIVE_PROBE=1 is explicitly set. Normal unit tests and CI skip it.
func TestLiveNetworkSmoke(t *testing.T) {
	if os.Getenv("FISHLINE_LIVE_PROBE") != "1" {
		t.Skip("set FISHLINE_LIVE_PROBE=1 to run live network smoke checks")
	}
	proxy := os.Getenv("FISHLINE_LIVE_PROXY")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	// 1. Direct IP Lookup (mainland CN / local network)
	ipDirect, err := RunIPLookup(ctx, "")
	if err != nil {
		t.Errorf("direct RunIPLookup failed: %v", err)
	} else {
		t.Logf("DIRECT IP: ip=%s cc=%s city=%s asn=%s org=%q rtt=%dms", ipDirect.IP, ipDirect.Country, ipDirect.City, ipDirect.ASN, ipDirect.Org, ipDirect.RTTMs)
	}

	// 2. Proxied IP Lookup (when proxy provided)
	if proxy != "" {
		ipProxy, err := RunIPLookup(ctx, proxy)
		if err != nil {
			t.Errorf("proxied RunIPLookup(%s) failed: %v", proxy, err)
		} else {
			t.Logf("PROXY IP: ip=%s cc=%s city=%s colo=%s asn=%s org=%q rtt=%dms", ipProxy.IP, ipProxy.Country, ipProxy.City, ipProxy.Colo, ipProxy.ASN, ipProxy.Org, ipProxy.RTTMs)
		}
	}

	// 3. Bettbox Speed Test providers (Apple & Cloudflare; Ookla discovery check)
	for _, id := range []string{"apple", "cloudflare"} {
		srv := SpeedServerByID(id)
		var ticks int
		phases := map[string]bool{}
		res, err := RunSpeedTestFull(ctx, srv, proxy, 10<<20, func(pg SpeedTestProgress) {
			ticks++
			phases[pg.Phase] = true
		})
		if err != nil {
			t.Errorf("RunSpeedTestFull(%s) failed: %v", id, err)
			continue
		}
		t.Logf("SPEED[%s]: server=%q flag=%s down=%.2fMbps up=%.2fMbps ping=%.1fms jitter=%.1fms ticks=%d phases=%v",
			id, res.ServerName, res.ServerFlag, res.Mbps, res.UploadMbps, res.LatencyMs, res.JitterMs, ticks, phases)
		if ticks < 5 || res.Mbps <= 0 {
			t.Errorf("SPEED[%s]: expected live ticks >= 5 and Mbps > 0, got ticks=%d mbps=%.2f", id, ticks, res.Mbps)
		}
	}

	// 4. Ookla Speedtest server discovery check
	client := speedHTTPClient(proxy, 8*time.Second)
	defer client.CloseIdleConnections()
	ookla, err := prepareOoklaTarget(ctx, client)
	if err != nil {
		t.Logf("OOKLA discovery note (non-fatal): %v", err)
	} else {
		t.Logf("OOKLA discovered: name=%q flag=%s dl=%s", ookla.serverName, ookla.serverFlag, ookla.downloadURL)
	}
}
