package toolbox

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
}

func TestParsersAndFormatters(t *testing.T) {
	hops := ParseTraceroute("  1    <1 ms     1 ms     1 ms  192.168.1.1\n  2     *        *        *     Request timed out.\n  3    12 ms    11 ms    13 ms  1.1.1.1\n")
	if len(hops) != 3 || hops[0].Addr != "192.168.1.1" || hops[1].Addr != "*" || hops[2].Addr != "1.1.1.1" {
		t.Fatalf("unexpected hops: %+v", hops)
	}
	matches := LookupRules("openai", []RuleMatch{
		{Source: "template:ai", Rule: "DOMAIN-SUFFIX,openai.com", Route: "AI 服务"},
		{Source: "template:dev", Rule: "DOMAIN-SUFFIX,github.com", Route: "开发"},
	}, 10)
	if len(matches) != 1 || matches[0].Route != "AI 服务" {
		t.Fatalf("unexpected rule matches: %+v", matches)
	}
	stats := FormatTrafficStats(
		model.Snapshot{Routes: []model.RouteView{{ID: "ai", Name: "AI 服务"}}},
		model.Tick{Down: 2048, Up: 1024, Active: 3, TodayDown: 10 << 20},
		model.Spent{ByRoute: map[string]int64{"ai": 5 << 20}},
	)
	if !strings.Contains(stats, "AI 服务") || !strings.Contains(stats, "Active Conns: 3") {
		t.Fatalf("unexpected traffic stats:\n%s", stats)
	}
}
