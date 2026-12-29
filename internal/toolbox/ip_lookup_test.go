package toolbox

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCleanQueryIP(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", ""},
		{"  1.1.1.1  ", "1.1.1.1"},
		{"1.1.1.1:443", "1.1.1.1"},
		{"[2001:db8::1]:8080", "2001:db8::1"},
		{"2001:db8::1", "2001:db8::1"},
		{"not-an-ip", ""},
	}
	for _, tc := range cases {
		if got := CleanQueryIP(tc.in); got != tc.want {
			t.Errorf("CleanQueryIP(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseScamalyticsHTMLNativeResidential(t *testing.T) {
	rawHTML := `<!doctype html>
<html><body>
<pre>{
  "ip":"120.85.171.117",
  "score":"0",
  "risk":"low"
}</pre>
<table>
  <tr><th colspan="2">Operator</th></tr>
  <tr><th>ASN</th><td>17622</td></tr>
  <tr><th>ISP Name</th><td><a href="/ip/isp/china-unicom">China Unicom</a></td></tr>
  <tr><th colspan="2">Location</th></tr>
  <tr><th>Country Name</th><td>China</td></tr>
  <tr><th>Country Code</th><td>CN</td></tr>
  <tr><th>State / Province</th><td>Guangdong</td></tr>
  <tr><th>City</th><td>Guangzhou</td></tr>
  <tr><th colspan="2">Datacenter</th></tr>
  <tr><th>Datacenter</th><td><div class="risk no">No</div></td></tr>
  <tr><th colspan="2">External Blacklists</th></tr>
  <tr><th>Firehol</th><td><div class="risk no">No</div></td></tr>
  <tr><th>IP2ProxyLite</th><td><div class="risk no">No</div></td></tr>
  <tr><th>IPsum</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Spamhaus</th><td><div class="risk no">No</div></td></tr>
  <tr><th>X4Bnet Spambot</th><td><div class="risk no">No</div></td></tr>
  <tr><th colspan="2">Proxies</th></tr>
  <tr><th>Anonymizing VPN</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Tor Exit Node</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Server</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Public Proxy</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Web Proxy</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Search Engine Robot</th><td><div class="risk no">No</div></td></tr>
</table>
</body></html>`

	res, ok := ParseScamalyticsHTML("120.85.171.117", rawHTML)
	if !ok {
		t.Fatalf("ParseScamalyticsHTML returned ok=false")
	}
	if res.Source != "Scamalytics" {
		t.Fatalf("Source = %q, want Scamalytics", res.Source)
	}
	if !res.ScoreKnown || res.FraudScore != 0 {
		t.Fatalf("FraudScore = %d (known=%v), want 0 (true)", res.FraudScore, res.ScoreKnown)
	}
	if !res.NativeIP {
		t.Fatalf("NativeIP = false, want true for clean residential IP")
	}
	if res.Country != "CN" || res.CountryName != "China" || res.Region != "Guangdong" || res.City != "Guangzhou" {
		t.Fatalf("geo mismatch: %+v", res)
	}
	if res.ASN != "AS17622" || res.Org != "China Unicom" {
		t.Fatalf("asn/org mismatch: asn=%q org=%q", res.ASN, res.Org)
	}
	if len(res.Blacklists) != 5 {
		t.Fatalf("Blacklists len = %d, want 5", len(res.Blacklists))
	}
	for _, bl := range res.Blacklists {
		if bl.Hit == nil || *bl.Hit {
			t.Errorf("blacklist %s hit = %v, want false", bl.Name, bl.Hit)
		}
	}
	if len(res.ProxyTypes) != 6 {
		t.Fatalf("ProxyTypes len = %d, want 6", len(res.ProxyTypes))
	}
	for _, pt := range res.ProxyTypes {
		if pt.Hit == nil || *pt.Hit {
			t.Errorf("proxy type %s hit = %v, want false", pt.Name, pt.Hit)
		}
	}
	formatted := res.Format()
	if !strings.Contains(formatted, "Scamalytics") || !strings.Contains(formatted, "AS17622") {
		t.Fatalf("Format() missing expected summary fields: %s", formatted)
	}
}

func TestParseScamalyticsHTMLDatacenterFlagged(t *testing.T) {
	rawHTML := `<!doctype html>
<html><body>
<pre>{"ip":"1.1.1.1","score":"65","risk":"high"}</pre>
<table>
  <tr><th colspan="2">Operator</th></tr>
  <tr><th>ASN</th><td>AS13335</td></tr>
  <tr><th>ISP Name</th><td>Cloudflare, Inc.</td></tr>
  <tr><th colspan="2">Location</th></tr>
  <tr><th>Country Name</th><td>Australia</td></tr>
  <tr><th>Country Code</th><td>AU</td></tr>
  <tr><th colspan="2">Datacenter</th></tr>
  <tr><th>Datacenter</th><td><div class="risk yes">Yes</div></td></tr>
  <tr><th colspan="2">External Blacklists</th></tr>
  <tr><th>Firehol</th><td><div class="risk yes">Yes</div></td></tr>
  <tr><th>IP2ProxyLite</th><td><div class="risk no">No</div></td></tr>
  <tr><th>IPsum</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Spamhaus</th><td><div class="risk no">No</div></td></tr>
  <tr><th>X4Bnet Spambot</th><td><div class="risk no">No</div></td></tr>
  <tr><th colspan="2">Proxies</th></tr>
  <tr><th>Anonymizing VPN</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Tor Exit Node</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Server</th><td><div class="risk yes">Yes</div></td></tr>
  <tr><th>Public Proxy</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Web Proxy</th><td><div class="risk no">No</div></td></tr>
  <tr><th>Search Engine Robot</th><td><div class="risk no">No</div></td></tr>
</table>
</body></html>`

	res, ok := ParseScamalyticsHTML("1.1.1.1", rawHTML)
	if !ok {
		t.Fatalf("ParseScamalyticsHTML returned ok=false")
	}
	if !res.ScoreKnown || res.FraudScore != 65 {
		t.Fatalf("FraudScore = %d (known=%v), want 65", res.FraudScore, res.ScoreKnown)
	}
	if res.NativeIP {
		t.Fatalf("NativeIP = true, want false for datacenter/server IP")
	}
	if res.RiskLevel != "high" {
		t.Fatalf("RiskLevel = %q, want high", res.RiskLevel)
	}
	hitFirehol := false
	for _, bl := range res.Blacklists {
		if bl.Name == "Firehol" && bl.Hit != nil && *bl.Hit {
			hitFirehol = true
		}
	}
	if !hitFirehol {
		t.Fatalf("expected Firehol blacklist hit")
	}
	hitServer := false
	for _, pt := range res.ProxyTypes {
		if pt.Name == "Server" && pt.Hit != nil && *pt.Hit {
			hitServer = true
		}
	}
	if !hitServer {
		t.Fatalf("expected Server proxy type hit")
	}
}

func TestLiveScamalyticsSmoke(t *testing.T) {
	if os.Getenv("FISHLINE_LIVE_PROBE") == "" {
		t.Skip("set FISHLINE_LIVE_PROBE=1 to run live Scamalytics probe")
	}
	proxy := os.Getenv("FISHLINE_LIVE_PROXY")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	res, err := FetchScamalytics(ctx, "1.1.1.1", proxy)
	if err != nil {
		t.Fatalf("FetchScamalytics(1.1.1.1) failed: %v", err)
	}
	t.Logf("\n%sScoreKnown=%v FraudScore=%d NativeIP=%v Blacklists=%d ProxyTypes=%d",
		res.Format(), res.ScoreKnown, res.FraudScore, res.NativeIP, len(res.Blacklists), len(res.ProxyTypes))
	if res.Source != "Scamalytics" || !res.ScoreKnown || len(res.Blacklists) != 5 || len(res.ProxyTypes) != 6 {
		t.Fatalf("unexpected live Scamalytics result: %+v", res)
	}
	for _, b := range res.Blacklists {
		if b.Hit == nil {
			t.Errorf("live blacklist %q was nil", b.Name)
		}
	}
	for _, p := range res.ProxyTypes {
		if p.Hit == nil {
			t.Errorf("live proxy type %q was nil", p.Name)
		}
	}
}
