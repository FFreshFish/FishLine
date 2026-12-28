package toolbox

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultSpeedTestURL is Cloudflare's 10 MB download payload for quick tests.
const DefaultSpeedTestURL = "https://speed.cloudflare.com/__down?bytes=10000000"

// SpeedTestResult captures TTFB, downloaded volume, duration, and throughput.
type SpeedTestResult struct {
	URL      string        `json:"url"`
	Bytes    int64         `json:"bytes"`
	TTFB     time.Duration `json:"ttfb"`
	Duration time.Duration `json:"duration"`
	Mbps     float64       `json:"mbps"`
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
		URL:      u,
		Bytes:    n,
		TTFB:     ttfb,
		Duration: dur,
		Mbps:     mbps,
	}, nil
}

// Format renders a compact speed test report.
func (r SpeedTestResult) Format() string {
	return fmt.Sprintf("URL:        %s\nTTFB:       %d ms\nDownloaded: %.2f MB in %.2f s\nThroughput: %.2f Mbps\n",
		r.URL, r.TTFB.Milliseconds(), float64(r.Bytes)/(1024*1024), r.Duration.Seconds(), r.Mbps)
}
