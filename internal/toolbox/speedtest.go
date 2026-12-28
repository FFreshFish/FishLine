package toolbox

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

// DefaultSpeedTestURL is Cloudflare's 10 MB download payload for quick tests.
const DefaultSpeedTestURL = "https://speed.cloudflare.com/__down?bytes=10000000"

// DefaultSpeedUploadURL is Cloudflare's public upload benchmark endpoint.
const DefaultSpeedUploadURL = "https://speed.cloudflare.com/__up"

// SpeedServer describes a selectable speed-test node matching Bettbox's presets.
type SpeedServer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Country     string `json:"country"` // ISO-2 country code for flagBadge (e.g. "US", "CN", "SG")
	Provider    string `json:"provider"`
	DownloadURL string `json:"downloadUrl"`
	UploadURL   string `json:"uploadUrl"`
	PingURL     string `json:"pingUrl"`
}

// DefaultSpeedServers lists Bettbox-aligned public third-party speed-test servers.
var DefaultSpeedServers = []SpeedServer{
	{
		ID:          "cloudflare",
		Name:        "Global · Cloudflare",
		Country:     "US",
		Provider:    "Cloudflare",
		DownloadURL: "https://speed.cloudflare.com/__down?bytes=10000000",
		UploadURL:   "https://speed.cloudflare.com/__up",
		PingURL:     "https://speed.cloudflare.com/cdn-cgi/trace",
	},
	{
		ID:          "apple",
		Name:        "CN · Apple CDN",
		Country:     "CN",
		Provider:    "Apple",
		DownloadURL: "https://mensura.cdn-apple.com/api/v1/gm/large",
		UploadURL:   "https://speed.cloudflare.com/__up",
		PingURL:     "https://captive.apple.com/hotspot-detect.html",
	},
	{
		ID:          "cloudflare-25",
		Name:        "SG · Cloudflare 25MB",
		Country:     "SG",
		Provider:    "CF 25MB",
		DownloadURL: "https://speed.cloudflare.com/__down?bytes=25000000",
		UploadURL:   "https://speed.cloudflare.com/__up",
		PingURL:     "https://www.gstatic.com/generate_204",
	},
}

// SpeedServerByID finds a preset server by id, falling back to DefaultSpeedServers[0].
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
// piecewise-linear non-linear speedometer scale so low and high speeds both
// read with clear visual resolution.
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

// SpeedTestProgress streams live phase and instantaneous metrics to the UI gauge.
type SpeedTestProgress struct {
	Phase        string  `json:"phase"` // "latency", "download", "upload", "done"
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
	mbps := 0.0
	if dur > 0 {
		mbps = (float64(n) * 8) / (dur.Seconds() * 1_000_000)
	}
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

// RunSpeedTestFull executes Bettbox's 3-phase speed test:
// 1) Latency & jitter probe, 2) Download throughput with live gauge updates,
// 3) Upload throughput with live gauge updates.
func RunSpeedTestFull(ctx context.Context, srv SpeedServer, proxyURL string, maxBytes int64, onProgress func(SpeedTestProgress)) (SpeedTestResult, error) {
	dlURL := strings.TrimSpace(srv.DownloadURL)
	if dlURL == "" {
		dlURL = DefaultSpeedTestURL
	}
	pingURL := strings.TrimSpace(srv.PingURL)
	if pingURL == "" {
		pingURL = dlURL
	}
	if maxBytes <= 0 || maxBytes > 50<<20 {
		maxBytes = 10 << 20
	}
	ctx, cancel := withDefaultTimeout(ctx, 25*time.Second)
	defer cancel()

	emit := func(p SpeedTestProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	res := SpeedTestResult{
		ServerID:   srv.ID,
		ServerName: srv.Name,
		ServerFlag: srv.Country,
		URL:        dlURL,
		TestedAt:   time.Now(),
	}

	// Phase 1: Latency & Jitter (4 quick probes)
	emit(SpeedTestProgress{Phase: "latency"})
	pingClient := HTTPClient(proxyURL, 4*time.Second)
	var samples []float64
	for i := 0; i < 4; i++ {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		method := http.MethodGet
		if pingURL == dlURL {
			method = http.MethodHead
		}
		req, err := http.NewRequestWithContext(ctx, method, pingURL, nil)
		if err != nil {
			break
		}
		t0 := time.Now()
		resp, err := pingClient.Do(req)
		elapsed := float64(time.Since(t0)) / float64(time.Millisecond)
		if resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
		}
		if err == nil {
			samples = append(samples, elapsed)
			res.LatencyMs, res.JitterMs = avgAndJitter(samples)
			emit(SpeedTestProgress{
				Phase:     "latency",
				LatencyMs: res.LatencyMs,
				JitterMs:  res.JitterMs,
			})
		}
	}

	// Phase 2: Download throughput (bounded by maxBytes and 9s window)
	emit(SpeedTestProgress{Phase: "download", LatencyMs: res.LatencyMs, JitterMs: res.JitterMs})
	dlCtx, dlCancel := context.WithTimeout(ctx, 9*time.Second)
	defer dlCancel()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, dlURL, nil)
	if err != nil {
		return res, err
	}
	start := time.Now()
	resp, err := HTTPClient(proxyURL, 10*time.Second).Do(req)
	if err != nil {
		return res, err
	}
	ttfb := time.Since(start)
	res.TTFB = ttfb
	if res.LatencyMs <= 0 {
		res.LatencyMs = float64(ttfb) / float64(time.Millisecond)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return res, fmt.Errorf("HTTP %s", resp.Status)
	}

	buf := make([]byte, 32*1024)
	dlStart := time.Now()
	lastEmit := dlStart
	var total int64
	for total < maxBytes {
		want := len(buf)
		if rem := maxBytes - total; rem < int64(want) {
			want = int(rem)
		}
		n, rerr := resp.Body.Read(buf[:want])
		if n > 0 {
			total += int64(n)
			now := time.Now()
			if now.Sub(lastEmit) >= 100*time.Millisecond {
				if el := now.Sub(dlStart).Seconds(); el > 0.02 {
					cur := (float64(total) * 8) / (el * 1_000_000)
					emit(SpeedTestProgress{
						Phase:        "download",
						LiveMbps:     cur,
						DownloadMbps: cur,
						LatencyMs:    res.LatencyMs,
						JitterMs:     res.JitterMs,
					})
				}
				lastEmit = now
			}
		}
		if rerr != nil {
			if rerr != io.EOF && total == 0 {
				_ = resp.Body.Close()
				return res, rerr
			}
			break
		}
	}
	_ = resp.Body.Close()
	dlDur := time.Since(dlStart)
	res.Bytes = total
	res.Duration = dlDur
	if total > 0 {
		if dlDur <= 0 {
			dlDur = time.Microsecond
		}
		res.Mbps = (float64(total) * 8) / (dlDur.Seconds() * 1_000_000)
	}
	emit(SpeedTestProgress{
		Phase:        "download",
		LiveMbps:     res.Mbps,
		DownloadMbps: res.Mbps,
		LatencyMs:    res.LatencyMs,
		JitterMs:     res.JitterMs,
	})

	// Phase 3: Upload throughput (soft-fails gracefully if endpoint declines POST)
	upURL := strings.TrimSpace(srv.UploadURL)
	if upURL != "" && ctx.Err() == nil {
		emit(SpeedTestProgress{
			Phase:        "upload",
			LiveMbps:     0,
			DownloadMbps: res.Mbps,
			LatencyMs:    res.LatencyMs,
			JitterMs:     res.JitterMs,
		})
		const uploadCap int64 = 4 << 20
		upCtx, upCancel := context.WithTimeout(ctx, 7*time.Second)
		defer upCancel()
		upStart := time.Now()
		lastUpEmit := upStart
		pr := &countingZeroReader{
			limit: uploadCap,
			onRead: func(sent int64) {
				now := time.Now()
				if now.Sub(lastUpEmit) >= 100*time.Millisecond {
					if el := now.Sub(upStart).Seconds(); el > 0.02 {
						cur := (float64(sent) * 8) / (el * 1_000_000)
						emit(SpeedTestProgress{
							Phase:        "upload",
							LiveMbps:     cur,
							DownloadMbps: res.Mbps,
							UploadMbps:   cur,
							LatencyMs:    res.LatencyMs,
							JitterMs:     res.JitterMs,
						})
					}
					lastUpEmit = now
				}
			},
		}
		upReq, uerr := http.NewRequestWithContext(upCtx, http.MethodPost, upURL, pr)
		if uerr == nil {
			upReq.ContentLength = uploadCap
			upReq.Header.Set("Content-Type", "application/octet-stream")
			upResp, derr := HTTPClient(proxyURL, 8*time.Second).Do(upReq)
			upDur := time.Since(upStart)
			if upResp != nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(upResp.Body, 4096))
				_ = upResp.Body.Close()
			}
			if derr == nil && upResp != nil && upResp.StatusCode >= 200 && upResp.StatusCode < 300 && pr.sent > 0 {
				if upDur <= 0 {
					upDur = time.Microsecond
				}
				res.UploadBytes = pr.sent
				res.UploadMbps = (float64(pr.sent) * 8) / (upDur.Seconds() * 1_000_000)
			}
		}
	}

	res.TestedAt = time.Now()
	emit(SpeedTestProgress{
		Phase:        "done",
		LiveMbps:     res.Mbps,
		DownloadMbps: res.Mbps,
		UploadMbps:   res.UploadMbps,
		LatencyMs:    res.LatencyMs,
		JitterMs:     res.JitterMs,
	})
	return res, nil
}

type countingZeroReader struct {
	limit  int64
	sent   int64
	onRead func(int64)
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
	if r.onRead != nil {
		r.onRead(r.sent)
	}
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
