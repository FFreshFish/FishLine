package toolbox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// IPLookupResult contains observed exit IP, geo/ASN details, and risk cues.
type IPLookupResult struct {
	IP         string `json:"ip"`
	Country    string `json:"country,omitempty"`
	Region     string `json:"region,omitempty"`
	City       string `json:"city,omitempty"`
	Colo       string `json:"colo,omitempty"`
	ASN        string `json:"asn,omitempty"`
	Org        string `json:"org,omitempty"`
	RiskLevel  string `json:"riskLevel"`
	RiskReason string `json:"riskReason,omitempty"`
	RTTMs      int64  `json:"rttMs"`
}

// RunIPLookup probes Cloudflare trace and ipinfo.io (direct or via proxyURL)
// and computes a transparent heuristic risk rating without any telemetry.
func RunIPLookup(ctx context.Context, proxyURL string) (IPLookupResult, error) {
	ctx, cancel := withDefaultTimeout(ctx, 10*time.Second)
	defer cancel()
	client := HTTPClient(proxyURL, 8*time.Second)

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.cloudflare.com/cdn-cgi/trace", nil)
	if err != nil {
		return IPLookupResult{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return IPLookupResult{}, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
	_ = resp.Body.Close()

	res := IPLookupResult{RTTMs: time.Since(start).Milliseconds()}
	for _, line := range strings.Split(string(body), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "ip":
			res.IP = v
		case "loc":
			res.Country = v
		case "colo":
			res.Colo = v
		}
	}

	// Best-effort enrichment via ipinfo.io/json (no token required for basic ASN/city).
	if infoReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://ipinfo.io/json", nil); err == nil {
		infoReq.Header.Set("Accept", "application/json")
		if infoResp, err := client.Do(infoReq); err == nil {
			if infoResp.StatusCode == http.StatusOK {
				var info struct {
					IP      string `json:"ip"`
					City    string `json:"city"`
					Region  string `json:"region"`
					Country string `json:"country"`
					Org     string `json:"org"`
				}
				if json.NewDecoder(io.LimitReader(infoResp.Body, 64<<10)).Decode(&info) == nil {
					if res.IP == "" {
						res.IP = info.IP
					}
					if info.Country != "" {
						res.Country = info.Country
					}
					res.Region, res.City = info.Region, info.City
					if fields := strings.SplitN(info.Org, " ", 2); len(fields) == 2 && strings.HasPrefix(fields[0], "AS") {
						res.ASN, res.Org = fields[0], fields[1]
					} else if info.Org != "" {
						res.Org = info.Org
					}
				}
			}
			_ = infoResp.Body.Close()
		}
	}
	res.RiskLevel, res.RiskReason = assessIPRisk(res.Org)
	if res.IP == "" {
		return res, fmt.Errorf("could not determine exit IP")
	}
	return res, nil
}

func assessIPRisk(org string) (level, reason string) {
	low := strings.ToLower(org)
	if low == "" {
		return "Unknown", "ASN/Org unavailable"
	}
	for _, dc := range []string{"amazon", "aws", "google cloud", "digitalocean", "vultr", "linode", "akamai", "ovh", "hetzner", "oracle", "azure", "microsoft", "alibaba", "tencent", "choopa", "racknerd", "bandwagon", "hostinger", "contabo", "cloudflare", "datacamp", "m247"} {
		if strings.Contains(low, dc) {
			return "Medium (Datacenter)", "Cloud/hosting ASN detected"
		}
	}
	return "Low (Residential / ISP)", "ISP or enterprise network"
}

// Format renders a structured IP lookup summary.
func (r IPLookupResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Exit IP:  %s (%d ms)\n", r.IP, r.RTTMs)
	loc := strings.TrimSpace(strings.Join([]string{r.Country, r.Region, r.City}, " · "))
	if loc != "" {
		fmt.Fprintf(&b, "Location: %s", loc)
		if r.Colo != "" {
			fmt.Fprintf(&b, " (CF %s)", r.Colo)
		}
		b.WriteByte('\n')
	}
	if r.ASN != "" || r.Org != "" {
		fmt.Fprintf(&b, "Network:  %s %s\n", r.ASN, r.Org)
	}
	fmt.Fprintf(&b, "Risk:     %s — %s\n", r.RiskLevel, r.RiskReason)
	return b.String()
}
