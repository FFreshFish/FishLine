package toolbox

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// IPRiskCheck represents a single datacenter, external blacklist, or proxy-type
// signal reported by Scamalytics or another IP intelligence source.
type IPRiskCheck struct {
	Group string `json:"group"` // "datacenter" | "blacklist" | "proxy"
	Name  string `json:"name"`
	Hit   *bool  `json:"hit,omitempty"` // nil = unknown, true = flagged, false = clean
}

// IPLookupResult contains observed exit IP, geo/ASN details, data source
// provenance, and Bettbox-aligned Scamalytics risk intelligence.
type IPLookupResult struct {
	IP          string        `json:"ip"`
	Country     string        `json:"country,omitempty"`     // ISO-2 country code (e.g. "CN", "US")
	CountryName string        `json:"countryName,omitempty"` // Full country name (e.g. "China")
	Region      string        `json:"region,omitempty"`
	City        string        `json:"city,omitempty"`
	Colo        string        `json:"colo,omitempty"`
	ASN         string        `json:"asn,omitempty"`
	Org         string        `json:"org,omitempty"`
	Hostname    string        `json:"hostname,omitempty"`
	Source      string        `json:"source,omitempty"` // Active data source (e.g. "Scamalytics", "ip-api.com")
	FraudScore  int           `json:"fraudScore"`       // 0..100 when ScoreKnown is true
	ScoreKnown  bool          `json:"scoreKnown"`
	RiskLevel   string        `json:"riskLevel"`
	RiskReason  string        `json:"riskReason,omitempty"`
	NativeIP    bool          `json:"nativeIP"`
	Datacenter  []IPRiskCheck `json:"datacenter,omitempty"`
	Blacklists  []IPRiskCheck `json:"blacklists,omitempty"`
	ProxyTypes  []IPRiskCheck `json:"proxyTypes,omitempty"`
	RTTMs       int64         `json:"rttMs"`
}

// Canonical Scamalytics check names matching Bettbox's IP Risk Detail sheet.
var (
	CanonicalBlacklistNames = []string{
		"Firehol",
		"IP2ProxyLite",
		"IPsum",
		"Spamhaus",
		"X4Bnet Spambot",
	}
	CanonicalProxyTypeNames = []string{
		"Anonymizing VPN",
		"Tor Exit Node",
		"Server",
		"Public Proxy",
		"Web Proxy",
		"Search Engine Robot",
	}
)

// Bettbox-aligned multi-source IP endpoints (primary global + domestic CN fast
// fallbacks) so both proxied and direct mainland China networks resolve rapidly.
var (
	primaryIPSources = []string{
		"http://ip-api.com/json/?lang=zh-CN&fields=status,message,country,countryCode,regionName,city,isp,org,as,proxy,hosting,query",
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

// RunIPLookupFast quickly detects exit IP + basic Geo/ASN using concurrent
// multi-source racing without waiting on Scamalytics HTML enrichment.
func RunIPLookupFast(ctx context.Context, proxyURL string) (IPLookupResult, error) {
	ctx, cancel := withDefaultTimeout(ctx, 8*time.Second)
	defer cancel()

	sources := make([]string, 0, len(primaryIPSources)+len(domesticIPSources))
	sources = append(sources, primaryIPSources...)
	if proxyURL == "" {
		sources = append(sources, domesticIPSources...)
	}

	res, err := raceIPSources(ctx, sources, proxyURL)
	if err != nil && proxyURL != "" {
		if res2, err2 := raceIPSources(ctx, domesticIPSources, proxyURL); err2 == nil {
			res, err = res2, nil
		}
	}
	if err != nil {
		return IPLookupResult{}, err
	}
	finalizeHeuristicRisk(&res)
	return res, nil
}

// RunIPLookup performs Bettbox's default IP + Scamalytics risk lookup for the
// current exit IP (falling back gracefully to the primary geo source if
// Scamalytics is unreachable).
func RunIPLookup(ctx context.Context, proxyURL string) (IPLookupResult, error) {
	return RunIPLookupWithSource(ctx, "", proxyURL, "scamalytics")
}

// RunIPLookupWithSource resolves targetIP (or auto-detects the current exit IP
// when targetIP is empty) using the chosen data source:
//   - "scamalytics" / "auto" (default): fast exit-IP discovery + Scamalytics
//     full fraud score, 5 external blacklists, 6 proxy types, and ISP/Geo.
//   - "ip-api": ip-api.com JSON with hosting/proxy signals.
//   - "geojs": get.geojs.io GeoJSON.
//   - "ipip": myip.ipip.net domestic CN lookup.
func RunIPLookupWithSource(ctx context.Context, targetIP, proxyURL, source string) (IPLookupResult, error) {
	ctx, cancel := withDefaultTimeout(ctx, 14*time.Second)
	defer cancel()

	ip := CleanQueryIP(targetIP)
	src := strings.ToLower(strings.TrimSpace(source))
	if src == "" || src == "auto" {
		src = "scamalytics"
	}

	switch src {
	case "ip-api":
		endpoint := "http://ip-api.com/json/?lang=zh-CN&fields=status,message,country,countryCode,regionName,city,isp,org,as,proxy,hosting,query"
		if ip != "" {
			endpoint = fmt.Sprintf("http://ip-api.com/json/%s?lang=zh-CN&fields=status,message,country,countryCode,regionName,city,isp,org,as,proxy,hosting,query", url.PathEscape(ip))
		}
		client := HTTPClient(proxyURL, 7*time.Second)
		res, err := fetchIPSource(ctx, client, endpoint)
		if err != nil {
			return IPLookupResult{}, err
		}
		finalizeHeuristicRisk(&res)
		return res, nil

	case "geojs":
		endpoint := "https://get.geojs.io/v1/ip/geo.json"
		if ip != "" {
			endpoint = fmt.Sprintf("https://get.geojs.io/v1/ip/geo/%s.json", url.PathEscape(ip))
		}
		client := HTTPClient(proxyURL, 7*time.Second)
		res, err := fetchIPSource(ctx, client, endpoint)
		if err != nil {
			return IPLookupResult{}, err
		}
		finalizeHeuristicRisk(&res)
		return res, nil

	case "ipip":
		if ip != "" {
			// myip.ipip.net only returns the caller's own IP; fall back to ip-api for custom IP queries.
			return RunIPLookupWithSource(ctx, ip, proxyURL, "ip-api")
		}
		client := HTTPClient(proxyURL, 7*time.Second)
		res, err := fetchIPSource(ctx, client, "https://myip.ipip.net/json")
		if err != nil {
			return IPLookupResult{}, err
		}
		finalizeHeuristicRisk(&res)
		return res, nil

	default: // "scamalytics"
		var base IPLookupResult
		var baseErr error
		if ip == "" {
			base, baseErr = RunIPLookupFast(ctx, proxyURL)
			if baseErr != nil {
				return IPLookupResult{}, baseErr
			}
			ip = base.IP
		} else {
			base = IPLookupResult{IP: ip}
		}
		scamCtx, scamCancel := context.WithTimeout(ctx, 8*time.Second)
		defer scamCancel()
		scam, err := FetchScamalytics(scamCtx, ip, proxyURL)
		if err != nil && proxyURL != "" {
			// If Scamalytics failed over the proxy, try fetching the risk report directly for that IP.
			if scam2, err2 := FetchScamalytics(scamCtx, ip, ""); err2 == nil {
				scam, err = scam2, nil
			}
		}
		if err == nil {
			return mergeScamalytics(base, scam), nil
		}
		if base.Country != "" || base.Org != "" || base.Source != "" {
			finalizeHeuristicRisk(&base)
			return base, nil
		}
		// Custom IP lookup where Scamalytics failed: fall back to ip-api.com so user still gets real geo/ASN.
		if fb, ferr := RunIPLookupWithSource(ctx, ip, proxyURL, "ip-api"); ferr == nil {
			return fb, nil
		}
		return IPLookupResult{}, err
	}
}

// CleanQueryIP trims whitespace, IPv6 brackets, and optional IPv4 :port suffixes,
// returning the canonical IP string or "" if raw is not a valid IP address.
func CleanQueryIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "[") {
		if i := strings.Index(s, "]"); i > 1 {
			s = strings.TrimSpace(s[1:i])
		}
	} else if strings.Count(s, ":") == 1 {
		if host, port, ok := strings.Cut(s, ":"); ok {
			if _, err := strconv.Atoi(port); err == nil {
				s = strings.TrimSpace(host)
			}
		}
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return ""
	}
	return addr.String()
}

func mergeScamalytics(base, scam IPLookupResult) IPLookupResult {
	out := scam
	if out.IP == "" {
		out.IP = base.IP
	}
	if out.Country == "" {
		out.Country = base.Country
	}
	if out.CountryName == "" {
		out.CountryName = base.CountryName
	}
	if out.Region == "" {
		out.Region = base.Region
	}
	if out.City == "" {
		out.City = base.City
	}
	if out.Colo == "" {
		out.Colo = base.Colo
	}
	if out.ASN == "" {
		out.ASN = base.ASN
	}
	if out.Org == "" {
		out.Org = base.Org
	}
	if base.RTTMs > 0 {
		out.RTTMs = base.RTTMs
	}
	return out
}

// FetchScamalytics retrieves and parses Scamalytics' public IP fraud/risk page
// (matching Bettbox's lib/common/ip_risk.dart).
func FetchScamalytics(ctx context.Context, ip, proxyURL string) (IPLookupResult, error) {
	ip = CleanQueryIP(ip)
	if ip == "" {
		return IPLookupResult{}, fmt.Errorf("empty IP for Scamalytics lookup")
	}
	endpoint := "https://scamalytics.com/ip/" + url.PathEscape(ip)
	client := HTTPClient(proxyURL, 7*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return IPLookupResult{}, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return IPLookupResult{}, err
	}
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	_ = resp.Body.Close()
	rtt := time.Since(start).Milliseconds()
	if rerr != nil {
		return IPLookupResult{}, rerr
	}
	if resp.StatusCode != http.StatusOK {
		return IPLookupResult{}, fmt.Errorf("Scamalytics HTTP %s", resp.Status)
	}
	res, ok := ParseScamalyticsHTML(ip, string(body))
	if !ok {
		return IPLookupResult{}, fmt.Errorf("could not parse Scamalytics risk page")
	}
	res.RTTMs = rtt
	return res, nil
}

var (
	scamCommentRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	scamScoreRe     = regexp.MustCompile(`Fraud Score:\s*(\d+)`)
	scamJSONScoreRe = regexp.MustCompile(`"score"\s*:\s*"(\d+)"`)
	scamJSONRiskRe  = regexp.MustCompile(`"risk"\s*:\s*"([^"]+)"`)
	scamPanelRiskRe = regexp.MustCompile(`class="panel_title[^"]*"[^>]*>([^<]+)<`)
	scamRowRe       = regexp.MustCompile(`(?s)<th\s+(?:class="title[^"]*"[^>]*|[^>]*colspan="2"[^>]*)>(.*?)</th>|<th>(.*?)</th>\s*<td[^>]*>(.*?)</td>`)
	scamTagRe       = regexp.MustCompile(`<[^>]+>`)
	scamSpaceRe     = regexp.MustCompile(`\s+`)
)

func scamCleanText(raw string) string {
	s := html.UnescapeString(scamTagRe.ReplaceAllString(raw, " "))
	return strings.TrimSpace(scamSpaceRe.ReplaceAllString(s, " "))
}

func boolPtr(v bool) *bool { return &v }

// ParseScamalyticsHTML parses the public Scamalytics HTML page into structured
// fraud score, risk level, 5 external blacklists, 6 proxy types, datacenter
// flags, and geo/ASN/ISP metadata (1:1 aligned with Bettbox ip_risk.dart).
func ParseScamalyticsHTML(ip, rawHTML string) (IPLookupResult, bool) {
	body := scamCommentRe.ReplaceAllString(rawHTML, "")
	scoreStr := ""
	if m := scamScoreRe.FindStringSubmatch(body); len(m) > 1 {
		scoreStr = m[1]
	} else if m := scamJSONScoreRe.FindStringSubmatch(body); len(m) > 1 {
		scoreStr = m[1]
	}
	score, err := strconv.Atoi(scoreStr)
	if err != nil {
		return IPLookupResult{}, false
	}
	if score < 0 {
		score = 0
	} else if score > 100 {
		score = 100
	}

	riskRaw := ""
	if m := scamJSONRiskRe.FindStringSubmatch(body); len(m) > 1 {
		riskRaw = m[1]
	} else if m := scamPanelRiskRe.FindStringSubmatch(body); len(m) > 1 {
		riskRaw = m[1]
	}

	info := map[string]string{}
	dcMap := map[string]*bool{}
	blMap := map[string]*bool{}
	pxMap := map[string]*bool{}
	section := ""

	for _, m := range scamRowRe.FindAllStringSubmatch(body, -1) {
		if m[1] != "" {
			section = strings.ToLower(scamCleanText(m[1]))
			continue
		}
		name := scamCleanText(m[2])
		val := scamCleanText(m[3])
		if name == "" {
			continue
		}
		var hit *bool
		switch strings.ToLower(val) {
		case "yes":
			hit = boolPtr(true)
		case "no":
			hit = boolPtr(false)
		}
		switch {
		case section == "datacenter":
			if _, exists := dcMap[name]; !exists || hit != nil {
				dcMap[name] = hit
			}
		case section == "residential proxy" && name == "Residential Proxy":
			dcMap[name] = hit
		case section == "external blacklists":
			blMap[name] = hit
		case section == "proxies":
			pxMap[name] = hit
		default:
			if val != "" && !strings.EqualFold(val, "n/a") {
				if _, exists := info[name]; !exists {
					info[name] = val
				}
			}
		}
	}

	// If Proxies -> Server is Yes and Datacenter wasn't explicitly set, mirror Bettbox's rule.
	if srv, ok := pxMap["Server"]; ok && srv != nil && *srv {
		if dc, exists := dcMap["Datacenter"]; !exists || dc == nil {
			dcMap["Datacenter"] = boolPtr(true)
		}
	}

	var blacklists []IPRiskCheck
	for _, name := range CanonicalBlacklistNames {
		blacklists = append(blacklists, IPRiskCheck{Group: "blacklist", Name: name, Hit: blMap[name]})
	}
	var proxyTypes []IPRiskCheck
	for _, name := range CanonicalProxyTypeNames {
		proxyTypes = append(proxyTypes, IPRiskCheck{Group: "proxy", Name: name, Hit: pxMap[name]})
	}
	var datacenter []IPRiskCheck
	for _, name := range []string{"Datacenter", "Residential Proxy", "VPN"} {
		if h, ok := dcMap[name]; ok && h != nil {
			datacenter = append(datacenter, IPRiskCheck{Group: "datacenter", Name: name, Hit: h})
		}
	}

	asn := strings.TrimSpace(info["ASN"])
	if asn != "" && !strings.HasPrefix(strings.ToUpper(asn), "AS") {
		asn = "AS" + asn
	}
	org := strings.TrimSpace(info["ISP Name"])
	if org == "" {
		org = strings.TrimSpace(info["Organization Name"])
	}
	cc := strings.ToUpper(strings.TrimSpace(info["Country Code"]))
	countryName := strings.TrimSpace(info["Country Name"])
	region := strings.TrimSpace(info["State / Province"])
	city := strings.TrimSpace(info["City"])

	level := normalizeScamRiskLevel(riskRaw, score)
	anyHit := false
	for _, c := range datacenter {
		if c.Hit != nil && *c.Hit {
			anyHit = true
		}
	}
	for _, c := range proxyTypes {
		if c.Hit != nil && *c.Hit {
			anyHit = true
		}
	}
	for _, c := range blacklists {
		if c.Hit != nil && *c.Hit {
			anyHit = true
		}
	}
	nativeIP := !anyHit && score < 30

	reason := "Scamalytics native/residential IP"
	if !nativeIP {
		reason = fmt.Sprintf("Scamalytics fraud score %d/100 (%s)", score, level)
	}

	return IPLookupResult{
		IP:          ip,
		Country:     cc,
		CountryName: countryName,
		Region:      region,
		City:        city,
		ASN:         asn,
		Org:         org,
		Hostname:    strings.TrimSpace(info["Hostname"]),
		Source:      "Scamalytics",
		FraudScore:  score,
		ScoreKnown:  true,
		RiskLevel:   level,
		RiskReason:  reason,
		NativeIP:    nativeIP,
		Datacenter:  datacenter,
		Blacklists:  blacklists,
		ProxyTypes:  proxyTypes,
	}, true
}

func normalizeScamRiskLevel(text string, score int) string {
	low := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.Contains(low, "very high"):
		return "very high"
	case strings.Contains(low, "high"):
		return "high"
	case strings.Contains(low, "medium"):
		return "medium"
	case strings.Contains(low, "low"):
		return "low"
	}
	switch {
	case score >= 90:
		return "very high"
	case score >= 60:
		return "high"
	case score >= 30:
		return "medium"
	default:
		return "low"
	}
}

func finalizeHeuristicRisk(res *IPLookupResult) {
	if res.ScoreKnown {
		return
	}
	if res.RiskLevel == "" {
		res.RiskLevel, res.RiskReason = assessIPRisk(res.Org)
	}
	low := strings.ToLower(res.RiskLevel)
	if !res.NativeIP && strings.Contains(low, "low") {
		res.NativeIP = true
	}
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
			res.Source = "ip-api.com"
			res.IP, _ = m["query"].(string)
			res.Country, _ = m["countryCode"].(string)
			res.CountryName, _ = m["country"].(string)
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
			if isp != "" {
				res.Org = isp
			} else {
				res.Org = org
			}
			hosting, hasHosting := m["hosting"].(bool)
			proxy, hasProxy := m["proxy"].(bool)
			if hasHosting || hasProxy {
				res.Datacenter = []IPRiskCheck{{Group: "datacenter", Name: "Datacenter", Hit: boolPtr(hosting)}}
				res.ProxyTypes = []IPRiskCheck{
					{Group: "proxy", Name: "Server", Hit: boolPtr(hosting)},
					{Group: "proxy", Name: "Public Proxy", Hit: boolPtr(proxy)},
				}
				res.NativeIP = !hosting && !proxy
				if proxy {
					res.RiskLevel = "high"
					res.RiskReason = "ip-api flagged proxy/VPN"
				} else if hosting {
					res.RiskLevel = "medium"
					res.RiskReason = "ip-api flagged datacenter/hosting"
				} else {
					res.RiskLevel = "low"
					res.RiskReason = "ip-api residential/ISP IP"
				}
			}
			return res, nil
		}
		// 2. myip.ipip.net/json format: {"ret":"ok","data":{"ip":"...","location":["中国","广东","广州","","电信"]}}
		if data, ok := m["data"].(map[string]any); ok {
			res.Source = "IPIP.net"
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
					res.CountryName = "China"
				} else if get(0) != "" {
					res.CountryName = get(0)
				}
				res.Region = get(1)
				res.City = get(2)
				res.Org = get(4)
			}
			return res, nil
		}
		// 3. geojs.io / ipinfo.io generic JSON format
		if strings.Contains(endpoint, "geojs.io") {
			res.Source = "GeoJS"
		} else {
			res.Source = "IP JSON"
		}
		res.IP, _ = m["ip"].(string)
		if cc, _ := m["country_code"].(string); cc != "" {
			res.Country = strings.ToUpper(cc)
		} else if cc, _ := m["country"].(string); len(cc) == 2 {
			res.Country = strings.ToUpper(cc)
		}
		if cn, _ := m["country"].(string); len(cn) > 2 {
			res.CountryName = cn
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
	res.Source = "Cloudflare Trace"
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

// Format renders a structured IP lookup summary suitable for clipboard export.
func (r IPLookupResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Exit IP:  %s (%d ms)\n", r.IP, r.RTTMs)
	country := r.CountryName
	if country == "" {
		country = r.Country
	}
	loc := strings.TrimSpace(strings.Join([]string{country, r.Region, r.City}, " · "))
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
	if r.ScoreKnown {
		fmt.Fprintf(&b, "Risk:     %d/100 (%s) — Native=%v\n", r.FraudScore, r.RiskLevel, r.NativeIP)
	} else {
		fmt.Fprintf(&b, "Risk:     %s — %s\n", r.RiskLevel, r.RiskReason)
	}
	if r.Source != "" {
		fmt.Fprintf(&b, "Source:   %s\n", r.Source)
	}
	return b.String()
}
