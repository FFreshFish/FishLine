package toolbox

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultSpeedTestURL is Cloudflare's 10 MB download payload for quick tests.
const DefaultSpeedTestURL = "https://speed.cloudflare.com/__down?bytes=10000000"

// DefaultSpeedUploadURL is Cloudflare's public upload benchmark endpoint.
const DefaultSpeedUploadURL = "https://speed.cloudflare.com/__up"

const (
	appleSpeedConfigURL    = "https://mensura.cdn-apple.com/api/v1/gm/config"
	cloudflareSpeedHost    = "https://speed.cloudflare.com"
	ooklaServersURL        = "https://www.speedtest.net/api/js/servers?engine=js&limit=10&https_functional=true"
	speedMultiStreams      = 4
	speedUploadChunkBytes  = 64 * 1024
	speedDownloadChunkSize = 25_000_000
	speedUploadPerReqBytes = 8_000_000
)

var (
	uploadBufOnce sync.Once
	uploadBufData []byte
)

func getUploadPayloadChunk() []byte {
	uploadBufOnce.Do(func() {
		uploadBufData = make([]byte, speedUploadChunkBytes)
		_, _ = rand.Read(uploadBufData)
	})
	return uploadBufData
}

// SpeedServer describes a selectable speed-test provider matching Bettbox's
// three built-in providers (Apple, Cloudflare, Speedtest by Ookla) plus Custom.
type SpeedServer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Country     string `json:"country"` // ISO-2 country code for flagBadge
	Provider    string `json:"provider"`
	DownloadURL string `json:"downloadUrl"`
	UploadURL   string `json:"uploadUrl"`
	PingURL     string `json:"pingUrl"`
}

// DefaultSpeedServers mirrors Bettbox's exact 3 speed-test providers:
// Apple (default, fast on both direct CN & global proxies), Cloudflare, and Speedtest by Ookla.
var DefaultSpeedServers = []SpeedServer{
	{
		ID:       "apple",
		Name:     "Apple CDN (Auto)",
		Country:  "CN",
		Provider: "Apple",
	},
	{
		ID:          "cloudflare",
		Name:        "Cloudflare (Auto)",
		Country:     "US",
		Provider:    "Cloudflare",
		DownloadURL: cloudflareSpeedHost + "/__down?bytes=25000000",
		UploadURL:   cloudflareSpeedHost + "/__up",
		PingURL:     cloudflareSpeedHost + "/__down?bytes=0",
	},
	{
		ID:       "speedtest",
		Name:     "Speedtest (Auto)",
		Country:  "",
		Provider: "Speedtest",
	},
}

// SpeedServerByID finds a preset server by id, falling back to DefaultSpeedServers[0] (Apple).
func SpeedServerByID(id string) SpeedServer {
	for _, s := range DefaultSpeedServers {
		if s.ID == id {
			return s
		}
	}
	return DefaultSpeedServers[0]
}

// SpeedGaugeMarks are Bettbox's exact non-linear speedometer dial ticks (Mbps).
var SpeedGaugeMarks = []float64{0, 5, 10, 50, 100, 250, 500, 750, 1000}

// SpeedGaugeLabels are the dial tick labels matching Bettbox's speed gauge.
var SpeedGaugeLabels = []string{"0", "5", "10", "50", "100", "250", "500", "750", "1G+"}

// SpeedGaugeFraction maps throughput in Mbps to [0, 1] along Bettbox's
// piecewise-linear non-linear speedometer scale.
func SpeedGaugeFraction(mbps float64) float64 {
	if mbps <= 0 || math.IsNaN(mbps) || math.IsInf(mbps, 0) {
		return 0
	}
	n := len(SpeedGaugeMarks) - 1
	if mbps >= SpeedGaugeMarks[n] {
		return 1
	}
	for i := 0; i < n; i++ {
		lo, hi := SpeedGaugeMarks[i], SpeedGaugeMarks[i+1]
		if mbps <= hi {
			seg := (mbps - lo) / (hi - lo)
			return (float64(i) + seg) / float64(n)
		}
	}
	return 1
}

// SpeedTestProgress streams live phase, discovered server, and real-time Mbps to the UI gauge.
type SpeedTestProgress struct {
	Phase        string  `json:"phase"` // "connecting", "latency", "download", "upload", "done"
	ServerName   string  `json:"serverName,omitempty"`
	ServerFlag   string  `json:"serverFlag,omitempty"`
	LiveMbps     float64 `json:"liveMbps"`
	DownloadMbps float64 `json:"downloadMbps"`
	UploadMbps   float64 `json:"uploadMbps"`
	LatencyMs    float64 `json:"latencyMs"`
	JitterMs     float64 `json:"jitterMs"`
}

// SpeedTestResult captures latency, jitter, download, and upload metrics.
type SpeedTestResult struct {
	ServerID     string        `json:"serverId,omitempty"`
	ServerName   string        `json:"serverName,omitempty"`
	ServerFlag   string        `json:"serverFlag,omitempty"`
	URL          string        `json:"url"`
	Bytes        int64         `json:"bytes"`
	UploadBytes  int64         `json:"uploadBytes,omitempty"`
	TTFB         time.Duration `json:"ttfb"`
	LatencyMs    float64       `json:"latencyMs"`
	JitterMs     float64       `json:"jitterMs"`
	Duration     time.Duration `json:"duration"`
	Mbps         float64       `json:"mbps"`
	UploadMbps   float64       `json:"uploadMbps"`
	OutboundName string        `json:"outboundName,omitempty"`
	RouteDesc    string        `json:"routeDesc,omitempty"`
	TestedAt     time.Time     `json:"testedAt"`
}

func speedHTTPClient(proxyURL string, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   min(timeout, 6*time.Second),
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   min(timeout, 6*time.Second),
		ResponseHeaderTimeout: timeout,
		MaxIdleConnsPerHost:   16,
		DisableCompression:    true,
	}
	if proxyURL != "" {
		if u, err := url.Parse(proxyURL); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Transport: tr,
	}
}

// RunSpeedTest measures HTTP download throughput and TTFB through proxyURL
// (or directly when proxyURL is empty), bounded to maxBytes and timeout.
func RunSpeedTest(ctx context.Context, rawURL, proxyURL string, maxBytes int64) (SpeedTestResult, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		u = DefaultSpeedTestURL
	}
	if maxBytes <= 0 || maxBytes > 50<<20 {
		maxBytes = 10 << 20
	}
	ctx, cancel := withDefaultTimeout(ctx, 12*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return SpeedTestResult{}, err
	}
	start := time.Now()
	resp, err := HTTPClient(proxyURL, 12*time.Second).Do(req)
	if err != nil {
		return SpeedTestResult{URL: u}, err
	}
	defer resp.Body.Close()
	ttfb := time.Since(start)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SpeedTestResult{URL: u, TTFB: ttfb}, fmt.Errorf("HTTP %s", resp.Status)
	}
	dlStart := time.Now()
	n, err := io.Copy(io.Discard, io.LimitReader(resp.Body, maxBytes))
	dur := time.Since(dlStart)
	if err != nil && n == 0 {
		return SpeedTestResult{URL: u, TTFB: ttfb, Duration: dur}, err
	}
	if dur <= 0 {
		dur = time.Microsecond
	}
	mbps := (float64(n) * 8) / (dur.Seconds() * 1_000_000)
	return SpeedTestResult{
		URL:       u,
		Bytes:     n,
		TTFB:      ttfb,
		LatencyMs: float64(ttfb) / float64(time.Millisecond),
		Duration:  dur,
		Mbps:      mbps,
		TestedAt:  time.Now(),
	}, nil
}

type resolvedSpeedTarget struct {
	latencyURL  string
	downloadURL string
	uploadURL   string
	serverName  string
	serverFlag  string
}

func resolveSpeedTarget(ctx context.Context, client *http.Client, srv SpeedServer) (resolvedSpeedTarget, error) {
	switch srv.ID {
	case "apple":
		return prepareAppleTarget(ctx, client)
	case "cloudflare":
		return prepareCloudflareTarget(ctx, client)
	case "speedtest":
		return prepareOoklaTarget(ctx, client)
	default:
		dl := strings.TrimSpace(srv.DownloadURL)
		if dl == "" {
			dl = DefaultSpeedTestURL
		}
		ping := strings.TrimSpace(srv.PingURL)
		if ping == "" {
			ping = dl
		}
		name := srv.Name
		if name == "" {
			name = dl
		}
		return resolvedSpeedTarget{
			latencyURL:  ping,
			downloadURL: dl,
			uploadURL:   strings.TrimSpace(srv.UploadURL),
			serverName:  name,
			serverFlag:  srv.Country,
		}, nil
	}
}

func prepareAppleTarget(ctx context.Context, client *http.Client) (resolvedSpeedTarget, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, appleSpeedConfigURL, nil)
	if err != nil {
		return resolvedSpeedTarget{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return resolvedSpeedTarget{}, fmt.Errorf("Apple speed config failed: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resolvedSpeedTarget{}, fmt.Errorf("Apple speed config HTTP %s", resp.Status)
	}
	var cfg struct {
		TestEndpoint string `json:"test_endpoint"`
		Urls         struct {
			Small  string `json:"small_https_download_url"`
			Large  string `json:"large_https_download_url"`
			Upload string `json:"https_upload_url"`
		} `json:"urls"`
	}
	if err := json.Unmarshal(body, &cfg); err != nil || cfg.Urls.Large == "" {
		return resolvedSpeedTarget{}, fmt.Errorf("invalid Apple speed config response")
	}
	latURL := cfg.Urls.Small
	if latURL == "" {
		latURL = cfg.Urls.Large
	}
	cc, colo := parseAppleEndpointCode(cfg.TestEndpoint)
	parts := []string{}
	if cc != "" {
		parts = append(parts, cc)
	}
	if colo != "" {
		parts = append(parts, colo)
	}
	parts = append(parts, "Apple")
	return resolvedSpeedTarget{
		latencyURL:  latURL,
		downloadURL: cfg.Urls.Large,
		uploadURL:   cfg.Urls.Upload,
		serverName:  strings.Join(parts, " · "),
		serverFlag:  cc,
	}, nil
}

func parseAppleEndpointCode(host string) (country, colo string) {
	label, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(host)), "-")
	if len(label) < 5 {
		return "", ""
	}
	for _, r := range label[:5] {
		if r < 'a' || r > 'z' {
			return "", ""
		}
	}
	return strings.ToUpper(label[:2]), strings.ToUpper(label[2:5])
}

func prepareCloudflareTarget(ctx context.Context, client *http.Client) (resolvedSpeedTarget, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, cloudflareSpeedHost+"/cdn-cgi/trace", nil)
	if err != nil {
		return resolvedSpeedTarget{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return resolvedSpeedTarget{}, fmt.Errorf("Cloudflare trace failed: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resolvedSpeedTarget{}, fmt.Errorf("Cloudflare trace HTTP %s", resp.Status)
	}
	var loc, colo string
	for _, line := range strings.Split(string(body), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "loc":
			loc = strings.ToUpper(v)
		case "colo":
			colo = strings.ToUpper(v)
		}
	}
	parts := []string{}
	if loc != "" {
		parts = append(parts, loc)
	}
	if colo != "" {
		parts = append(parts, colo)
	}
	parts = append(parts, "Cloudflare")
	return resolvedSpeedTarget{
		latencyURL:  cloudflareSpeedHost + "/__down?bytes=0",
		downloadURL: cloudflareSpeedHost + "/__down?bytes=" + strconv.Itoa(speedDownloadChunkSize),
		uploadURL:   cloudflareSpeedHost + "/__up",
		serverName:  strings.Join(parts, " · "),
		serverFlag:  loc,
	}, nil
}

func prepareOoklaTarget(ctx context.Context, client *http.Client) (resolvedSpeedTarget, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, ooklaServersURL, nil)
	if err != nil {
		return resolvedSpeedTarget{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return resolvedSpeedTarget{}, fmt.Errorf("Speedtest server list failed: %w", err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resolvedSpeedTarget{}, fmt.Errorf("Speedtest server list HTTP %s", resp.Status)
	}
	type ooklaSrv struct {
		Host    string `json:"host"`
		Name    string `json:"name"`
		Cc      string `json:"cc"`
		Sponsor string `json:"sponsor"`
	}
	var servers []ooklaSrv
	if err := json.Unmarshal(body, &servers); err != nil {
		return resolvedSpeedTarget{}, fmt.Errorf("parse Speedtest server list: %w", err)
	}
	servers = slices.DeleteFunc(servers, func(s ooklaSrv) bool { return strings.TrimSpace(s.Host) == "" })
	if len(servers) == 0 {
		return resolvedSpeedTarget{}, fmt.Errorf("no Speedtest servers available")
	}

	// Probe servers concurrently and pick lowest latency
	type ranked struct {
		srv ooklaSrv
		rtt float64
	}
	results := make([]ranked, len(servers))
	var wg sync.WaitGroup
	for i, s := range servers {
		wg.Add(1)
		go func(idx int, sv ooklaSrv) {
			defer wg.Done()
			rtt, err := measureSingleRTT(ctx, client, "https://"+sv.Host+"/latency.txt")
			if err == nil && rtt > 0 {
				results[idx] = ranked{srv: sv, rtt: rtt}
			}
		}(i, s)
	}
	wg.Wait()
	bestIdx := -1
	for i, r := range results {
		if r.rtt > 0 && (bestIdx < 0 || r.rtt < results[bestIdx].rtt) {
			bestIdx = i
		}
	}
	chosen := servers[0]
	if bestIdx >= 0 {
		chosen = results[bestIdx].srv
	}
	cc := strings.ToUpper(strings.TrimSpace(chosen.Cc))
	parts := []string{}
	if cc != "" {
		parts = append(parts, cc)
	}
	if chosen.Name != "" {
		parts = append(parts, chosen.Name)
	}
	if chosen.Sponsor != "" {
		parts = append(parts, chosen.Sponsor)
	}
	parts = append(parts, "Speedtest")
	base := "https://" + chosen.Host
	return resolvedSpeedTarget{
		latencyURL:  base + "/latency.txt",
		downloadURL: base + "/download?size=" + strconv.Itoa(speedDownloadChunkSize),
		uploadURL:   base + "/upload",
		serverName:  strings.Join(parts, " · "),
		serverFlag:  cc,
	}, nil
}

func measureSingleRTT(ctx context.Context, client *http.Client, targetURL string) (float64, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var wrote, first time.Time
	trace := &httptrace.ClientTrace{
		WroteRequest:         func(httptrace.WroteRequestInfo) { wrote = time.Now() },
		GotFirstResponseByte: func() { first = time.Now() },
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(reqCtx, trace), http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	headers := time.Now()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("HTTP %s", resp.Status)
	}
	if wrote.IsZero() {
		wrote = start
	}
	if first.IsZero() {
		first = headers
	}
	ms := float64(first.Sub(wrote).Microseconds()) / 1000.0
	if ms < 0.1 {
		ms = float64(headers.Sub(start).Microseconds()) / 1000.0
	}
	return ms, nil
}

type speedSample struct {
	at    time.Duration
	bytes int64
}

func windowMbps(samples []speedSample, window time.Duration) float64 {
	n := len(samples)
	if n < 2 {
		return 0
	}
	latest := samples[n-1]
	cut := latest.at - window
	base := samples[0]
	for i := n - 2; i >= 0; i-- {
		base = samples[i]
		if samples[i].at <= cut {
			break
		}
	}
	dt := (latest.at - base.at).Seconds()
	db := latest.bytes - base.bytes
	if dt <= 0.01 || db <= 0 {
		return 0
	}
	return (float64(db) * 8) / (dt * 1_000_000)
}

func stableMbps(samples []speedSample) float64 {
	n := len(samples)
	if n < 2 {
		return 0
	}
	last := samples[n-1]
	// Skip initial 25% TCP slow-start ramp-up when duration > 1s
	base := samples[0]
	if last.at > time.Second {
		ramp := time.Duration(float64(last.at) * 0.25)
		for _, s := range samples {
			if s.at >= ramp {
				base = s
				break
			}
		}
	}
	dt := (last.at - base.at).Seconds()
	db := last.bytes - base.bytes
	if dt <= 0 {
		dt = 0.000001
	}
	if db <= 0 {
		db = last.bytes
		dt = max(0.000001, last.at.Seconds())
	}
	return (float64(db) * 8) / (dt * 1_000_000)
}

// RunSpeedTestFull executes Bettbox's exact multi-phase, multi-stream speed test:
// 0) Connecting & server discovery (Apple config / Cloudflare trace / Ookla nearest),
// 1) Latency & jitter (8 keep-alive probes),
// 2) Concurrent download throughput with 100ms sliding-window gauge updates,
// 3) Concurrent upload throughput with 100ms sliding-window gauge updates.
func RunSpeedTestFull(ctx context.Context, srv SpeedServer, proxyURL string, maxBytes int64, onProgress func(SpeedTestProgress)) (SpeedTestResult, error) {
	ctx, cancel := withDefaultTimeout(ctx, 30*time.Second)
	defer cancel()

	client := speedHTTPClient(proxyURL, 8*time.Second)
	defer client.CloseIdleConnections()

	emit := func(p SpeedTestProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	res := SpeedTestResult{
		ServerID:   srv.ID,
		ServerName: srv.Name,
		ServerFlag: srv.Country,
		TestedAt:   time.Now(),
	}

	// Phase 0: Connecting & discovering nearest server (Apple / Cloudflare / Speedtest)
	emit(SpeedTestProgress{Phase: "connecting", ServerName: res.ServerName, ServerFlag: res.ServerFlag})
	target, err := resolveSpeedTarget(ctx, client, srv)
	if err != nil {
		return res, err
	}
	res.URL = target.downloadURL
	if target.serverName != "" {
		res.ServerName = target.serverName
	}
	if target.serverFlag != "" {
		res.ServerFlag = target.serverFlag
	}

	// Phase 1: Latency & Jitter (6 rapid probes; 2 for loopback tests)
	emit(SpeedTestProgress{Phase: "latency", ServerName: res.ServerName, ServerFlag: res.ServerFlag})
	probeCount := 6
	if srv.ID == "loopback" {
		probeCount = 2
	}
	var rttSamples []float64
	for i := 0; i < probeCount; i++ {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		rtt, perr := measureSingleRTT(ctx, client, target.latencyURL)
		if perr == nil && rtt > 0 {
			rttSamples = append(rttSamples, rtt)
			res.LatencyMs, res.JitterMs = avgAndJitter(rttSamples)
			if i == 0 {
				res.TTFB = time.Duration(rtt * float64(time.Millisecond))
			}
			emit(SpeedTestProgress{
				Phase:      "latency",
				ServerName: res.ServerName,
				ServerFlag: res.ServerFlag,
				LatencyMs:  res.LatencyMs,
				JitterMs:   res.JitterMs,
			})
		}
	}

	// Phase 2: Download throughput
	emit(SpeedTestProgress{
		Phase:      "download",
		ServerName: res.ServerName,
		ServerFlag: res.ServerFlag,
		LatencyMs:  res.LatencyMs,
		JitterMs:   res.JitterMs,
	})
	if srv.ID == "loopback" || maxBytes > 0 && maxBytes < 2<<20 {
		// Deterministic single-stream bounded download for loopback unit tests
		dlStart := time.Now()
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, target.downloadURL, nil)
		if rerr != nil {
			return res, rerr
		}
		resp, derr := client.Do(req)
		if derr != nil {
			return res, derr
		}
		n, cerr := io.Copy(io.Discard, io.LimitReader(resp.Body, maxBytes))
		_ = resp.Body.Close()
		if cerr != nil && n == 0 {
			return res, cerr
		}
		dlDur := time.Since(dlStart)
		if dlDur <= 0 {
			dlDur = time.Microsecond
		}
		res.Bytes = n
		res.Duration = dlDur
		res.Mbps = (float64(n) * 8) / (dlDur.Seconds() * 1_000_000)
	} else {
		dlDur := 6 * time.Second
		dlBytes, dlMbps, dlErr := runMultiStreamPhase(ctx, dlDur, speedMultiStreams, func(pCtx context.Context, counter *atomic.Int64) error {
			req, rerr := http.NewRequestWithContext(pCtx, http.MethodGet, target.downloadURL, nil)
			if rerr != nil {
				return rerr
			}
			resp, derr := client.Do(req)
			if derr != nil {
				return derr
			}
			defer resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return fmt.Errorf("download HTTP %s", resp.Status)
			}
			buf := make([]byte, 64*1024)
			_, cerr := io.CopyBuffer(&atomicCountWriter{counter: counter}, resp.Body, buf)
			return cerr
		}, func(live float64) {
			emit(SpeedTestProgress{
				Phase:        "download",
				ServerName:   res.ServerName,
				ServerFlag:   res.ServerFlag,
				LiveMbps:     live,
				DownloadMbps: live,
				LatencyMs:    res.LatencyMs,
				JitterMs:     res.JitterMs,
			})
		})
		if dlErr != nil && dlBytes == 0 {
			return res, dlErr
		}
		res.Bytes = dlBytes
		res.Duration = dlDur
		res.Mbps = dlMbps
	}
	emit(SpeedTestProgress{
		Phase:        "download",
		ServerName:   res.ServerName,
		ServerFlag:   res.ServerFlag,
		LiveMbps:     res.Mbps,
		DownloadMbps: res.Mbps,
		LatencyMs:    res.LatencyMs,
		JitterMs:     res.JitterMs,
	})

	// Phase 3: Upload throughput (soft-fails gracefully if endpoint declines POST)
	if target.uploadURL != "" && ctx.Err() == nil {
		emit(SpeedTestProgress{
			Phase:        "upload",
			ServerName:   res.ServerName,
			ServerFlag:   res.ServerFlag,
			LiveMbps:     0,
			DownloadMbps: res.Mbps,
			LatencyMs:    res.LatencyMs,
			JitterMs:     res.JitterMs,
		})
		if srv.ID == "loopback" {
			pr := &countingZeroReader{limit: 256 * 1024}
			upStart := time.Now()
			upReq, uerr := http.NewRequestWithContext(ctx, http.MethodPost, target.uploadURL, pr)
			if uerr == nil {
				upReq.ContentLength = pr.limit
				upReq.Header.Set("Content-Type", "application/octet-stream")
				upResp, derr := client.Do(upReq)
				upDur := time.Since(upStart)
				if upResp != nil {
					_, _ = io.Copy(io.Discard, io.LimitReader(upResp.Body, 4096))
					_ = upResp.Body.Close()
				}
				if derr == nil && upResp != nil && upResp.StatusCode < 400 && pr.sent > 0 {
					if upDur <= 0 {
						upDur = time.Microsecond
					}
					res.UploadBytes = pr.sent
					res.UploadMbps = (float64(pr.sent) * 8) / (upDur.Seconds() * 1_000_000)
				}
			}
		} else {
			payload := getUploadPayloadChunk()
			upBytes, upMbps, _ := runMultiStreamPhase(ctx, 5*time.Second, speedMultiStreams, func(pCtx context.Context, counter *atomic.Int64) error {
				body := &streamUploadReader{payload: payload, remaining: speedUploadPerReqBytes, counter: counter}
				req, rerr := http.NewRequestWithContext(pCtx, http.MethodPost, target.uploadURL, body)
				if rerr != nil {
					return rerr
				}
				req.ContentLength = speedUploadPerReqBytes
				req.Header.Set("Content-Type", "application/octet-stream")
				resp, derr := client.Do(req)
				if derr != nil {
					return derr
				}
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				_ = resp.Body.Close()
				if resp.StatusCode >= 400 {
					return fmt.Errorf("upload HTTP %s", resp.Status)
				}
				return nil
			}, func(live float64) {
				emit(SpeedTestProgress{
					Phase:        "upload",
					ServerName:   res.ServerName,
					ServerFlag:   res.ServerFlag,
					LiveMbps:     live,
					DownloadMbps: res.Mbps,
					UploadMbps:   live,
					LatencyMs:    res.LatencyMs,
					JitterMs:     res.JitterMs,
				})
			})
			if upBytes > 0 {
				res.UploadBytes = upBytes
				res.UploadMbps = upMbps
			}
		}
	}

	res.TestedAt = time.Now()
	emit(SpeedTestProgress{
		Phase:        "done",
		ServerName:   res.ServerName,
		ServerFlag:   res.ServerFlag,
		LiveMbps:     res.Mbps,
		DownloadMbps: res.Mbps,
		UploadMbps:   res.UploadMbps,
		LatencyMs:    res.LatencyMs,
		JitterMs:     res.JitterMs,
	})
	return res, nil
}

func runMultiStreamPhase(
	ctx context.Context,
	duration time.Duration,
	streams int,
	worker func(context.Context, *atomic.Int64) error,
	onSample func(liveMbps float64),
) (int64, float64, error) {
	phaseCtx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()

	var counter atomic.Int64
	var failures atomic.Int32
	var firstErrMu sync.Mutex
	var firstErr error
	var wg sync.WaitGroup

	for i := 0; i < streams; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for phaseCtx.Err() == nil {
				if err := worker(phaseCtx, &counter); err != nil && phaseCtx.Err() == nil {
					firstErrMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					firstErrMu.Unlock()
					if failures.Add(1) > int32(streams*2) {
						return
					}
					time.Sleep(150 * time.Millisecond)
				}
			}
		}()
	}

	start := time.Now()
	samples := make([]speedSample, 0, int(duration/(100*time.Millisecond))+4)
	samples = append(samples, speedSample{at: 0, bytes: 0})
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

loop:
	for {
		select {
		case <-phaseCtx.Done():
			break loop
		case <-ticker.C:
			curBytes := counter.Load()
			samples = append(samples, speedSample{at: time.Since(start), bytes: curBytes})
			if onSample != nil {
				onSample(windowMbps(samples, time.Second))
			}
		}
	}
	samples = append(samples, speedSample{at: time.Since(start), bytes: counter.Load()})
	cancel()
	wg.Wait()

	total := counter.Load()
	if total == 0 {
		firstErrMu.Lock()
		err := firstErr
		firstErrMu.Unlock()
		return 0, 0, err
	}
	return total, stableMbps(samples), nil
}

type atomicCountWriter struct {
	counter *atomic.Int64
}

func (w *atomicCountWriter) Write(p []byte) (int, error) {
	w.counter.Add(int64(len(p)))
	return len(p), nil
}

type streamUploadReader struct {
	payload   []byte
	remaining int64
	counter   *atomic.Int64
}

func (r *streamUploadReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, io.EOF
	}
	n := len(p)
	if int64(n) > r.remaining {
		n = int(r.remaining)
	}
	if n > len(r.payload) {
		n = len(r.payload)
	}
	copy(p[:n], r.payload[:n])
	r.remaining -= int64(n)
	r.counter.Add(int64(n))
	return n, nil
}

type countingZeroReader struct {
	limit int64
	sent  int64
}

func (r *countingZeroReader) Read(p []byte) (int, error) {
	if r.sent >= r.limit {
		return 0, io.EOF
	}
	n := int64(len(p))
	if rem := r.limit - r.sent; rem < n {
		n = rem
	}
	for i := int64(0); i < n; i++ {
		p[i] = 0x55
	}
	r.sent += n
	return int(n), nil
}

func avgAndJitter(samples []float64) (avg, jitter float64) {
	if len(samples) == 0 {
		return 0, 0
	}
	var sum float64
	for _, v := range samples {
		sum += v
	}
	avg = sum / float64(len(samples))
	if len(samples) > 1 {
		var diff float64
		for i := 1; i < len(samples); i++ {
			diff += math.Abs(samples[i] - samples[i-1])
		}
		jitter = diff / float64(len(samples)-1)
	}
	return avg, jitter
}

// Format renders a compact speed test report.
func (r SpeedTestResult) Format() string {
	var b strings.Builder
	if r.ServerName != "" {
		fmt.Fprintf(&b, "Server:     %s\n", r.ServerName)
	}
	fmt.Fprintf(&b, "URL:        %s\n", r.URL)
	if r.OutboundName != "" {
		fmt.Fprintf(&b, "Outbound:   %s (%s)\n", r.OutboundName, r.RouteDesc)
	}
	fmt.Fprintf(&b, "Latency:    %.1f ms   Jitter: %.1f ms   TTFB: %d ms\n", r.LatencyMs, r.JitterMs, r.TTFB.Milliseconds())
	fmt.Fprintf(&b, "Download:   %.2f Mbps (%.2f MB in %.2f s)\n", r.Mbps, float64(r.Bytes)/(1024*1024), r.Duration.Seconds())
	if r.UploadMbps > 0 {
		fmt.Fprintf(&b, "Upload:     %.2f Mbps (%.2f MB)\n", r.UploadMbps, float64(r.UploadBytes)/(1024*1024))
	}
	return b.String()
}
