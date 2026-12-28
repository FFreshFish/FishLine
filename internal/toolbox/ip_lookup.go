package toolbox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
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

// Bettbox-aligned multi-source IP endpoints (primary global + domestic CN fast
// fallbacks) so both proxied and direct mainland China networks resolve rapidly.
var (
	primaryIPSources = []string{
		"http://ip-api.com/json/?lang=zh-CN",
		"https://get.geojs.io/v1/ip/geo.json",
		"https://api.ip.sb/cdn-cgi/trace",
		"https://www.cloudflare.com/cdn-cgi/trace",
	}
	domesticIPSources = []string{
		"https://myip.ipip.net/json",
		"https://www.qualcomm.cn/cdn-cgi/trace",
		"https://www.teamviewer.cn/cdn-cgi/trace",
	}
)

// RunIPLookup concurrently races Bettbox's primary IP sources (and domestic
// fallbacks when direct) so both proxied and direct networks return an accurate
// exit IP, country code, city, ASN, and risk score without stalling on any
// single blocked endpoint.
func RunIPLookup(ctx context.Context, proxyURL string) (IPLookupResult, error) {
	ctx, cancel := withDefaultTimeout(ctx, 8*time.Second)
	defer cancel()

	sources := make([]string, 0, len(primaryIPSources)+len(domesticIPSources))
	sources = append(sources, primaryIPSources...)
	if proxyURL == "" {
		sources = append(sources, domesticIPSources...)
	}

	res, err := raceIPSources(ctx, sources, proxyURL)
	if err != nil && proxyURL != "" {
		// If all global endpoints failed over proxy, also try domestic trace sources over proxy.
		if res2, err2 := raceIPSources(ctx, domesticIPSources, proxyURL); err2 == nil {
			res, err = res2, nil
		}
	}
	if err != nil {
		return IPLookupResult{}, err
	}
	res.RiskLevel, res.RiskReason = assessIPRisk(res.Org)
	return res, nil
}

func raceIPSources(ctx context.Context, sources []string, proxyURL string) (IPLookupResult, error) {
	raceCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	client := HTTPClient(proxyURL, 5*time.Second)

	type outcome struct {
		idx int
		res IPLookupResult
		err error
	}
	ch := make(chan outcome, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Add(1)
		go func(idx int, endpoint string) {
			defer wg.Done()
			r, err := fetchIPSource(raceCtx, client, endpoint)
			ch <- outcome{idx: idx, res: r, err: err}
		}(i, src)
	}
	go func() {
		wg.Wait()
		close(ch)
	}()

	var best *IPLookupResult
	var lastErr error
	var grace <-chan time.Time
	var graceTimer *time.Timer
	defer func() {
		if graceTimer != nil {
			graceTimer.Stop()
		}
	}()

	for {
		select {
		case out, ok := <-ch:
			if !ok {
				if best != nil {
					return *best, nil
				}
				if lastErr != nil {
					return IPLookupResult{}, lastErr
				}
				return IPLookupResult{}, fmt.Errorf("could not determine exit IP")
			}
			if out.err != nil || out.res.IP == "" {
				if out.err != nil {
					lastErr = out.err
				}
				continue
			}
			// Rich JSON result (with city/org/country) wins immediately!
			if out.res.Org != "" || out.res.City != "" {
				cancel()
				return out.res, nil
			}
			// Keep first trace-only result (IP + country + colo) and wait at most 1.2s
			// for a richer geo/ASN JSON response before returning immediately.
			if best == nil {
				cp := out.res
				best = &cp
				graceTimer = time.NewTimer(1200 * time.Millisecond)
				grace = graceTimer.C
			}
		case <-grace:
			cancel()
			return *best, nil
		}
	}
}

func fetchIPSource(ctx context.Context, client *http.Client, endpoint string) (IPLookupResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return IPLookupResult{}, err
	}
	req.Header.Set("Accept", "application/json, text/plain")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return IPLookupResult{}, err
	}
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	rtt := time.Since(start).Milliseconds()
	if rerr != nil {
		return IPLookupResult{}, rerr
	}
	if resp.StatusCode != http.StatusOK {
		return IPLookupResult{}, fmt.Errorf("HTTP %s", resp.Status)
	}
	return parseIPSourceBody(endpoint, string(body), rtt)
}

func parseIPSourceBody(endpoint, raw string, rttMs int64) (IPLookupResult, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return IPLookupResult{}, fmt.Errorf("empty response")
	}
	res := IPLookupResult{RTTMs: rttMs}
	if strings.HasPrefix(text, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(text), &m); err != nil {
			return IPLookupResult{}, err
		}
		// 1. ip-api.com format
		if strings.Contains(endpoint, "ip-api.com") {
			if st, _ := m["status"].(string); st != "success" {
				return IPLookupResult{}, fmt.Errorf("ip-api status=%q", st)
			}
			res.IP, _ = m["query"].(string)
			res.Country, _ = m["countryCode"].(string)
			res.Region, _ = m["regionName"].(string)
			res.City, _ = m["city"].(string)
			asStr, _ := m["as"].(string)
			org, _ := m["org"].(string)
			isp, _ := m["isp"].(string)
			if fields := strings.SplitN(asStr, " ", 2); len(fields) >= 1 && strings.HasPrefix(fields[0], "AS") {
				res.ASN = fields[0]
				if org == "" && len(fields) == 2 {
					org = fields[1]
				}
			}
			if org == "" {
				org = isp
			}
			res.Org = org
			return res, nil
		}
		// 2. myip.ipip.net/json format: {"ret":"ok","data":{"ip":"...","location":["中国","广东","广州","","电信"]}}
		if data, ok := m["data"].(map[string]any); ok {
			res.IP, _ = data["ip"].(string)
			if locs, ok := data["location"].([]any); ok {
				get := func(i int) string {
					if i < len(locs) {
						s, _ := locs[i].(string)
						return strings.TrimSpace(s)
					}
					return ""
				}
				if get(0) == "中国" || strings.EqualFold(get(0), "China") {
					res.Country = "CN"
				}
				res.Region = get(1)
				res.City = get(2)
				res.Org = get(4)
			}
			return res, nil
		}
		// 3. geojs.io / ipinfo.io generic JSON format
		res.IP, _ = m["ip"].(string)
		if cc, _ := m["country_code"].(string); cc != "" {
			res.Country = cc
		} else if cc, _ := m["country"].(string); len(cc) == 2 {
			res.Country = cc
		}
		res.Region, _ = m["region"].(string)
		res.City, _ = m["city"].(string)
		if org, _ := m["organization_name"].(string); org != "" {
			res.Org = org
		} else if org, _ := m["org"].(string); org != "" {
			if fields := strings.SplitN(org, " ", 2); len(fields) == 2 && strings.HasPrefix(fields[0], "AS") {
				res.ASN, res.Org = fields[0], fields[1]
			} else {
				res.Org = org
			}
		}
		if asn, ok := m["asn"].(float64); ok && asn > 0 && res.ASN == "" {
			res.ASN = fmt.Sprintf("AS%.0f", asn)
		}
		return res, nil
	}

	// Cloudflare / ip.sb / qualcomm.cn / teamviewer.cn cdn-cgi/trace format
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "ip":
			res.IP = v
		case "loc":
			res.Country = strings.ToUpper(v)
		case "colo":
			res.Colo = strings.ToUpper(v)
		}
	}
	if res.IP == "" {
		return IPLookupResult{}, fmt.Errorf("missing ip in trace response")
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
