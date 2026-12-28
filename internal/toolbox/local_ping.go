package toolbox

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/http"
	"strings"
	"time"
)

// PingResult summarizes a multi-round local TCP or HTTP ping check.
type PingResult struct {
	Target   string          `json:"target"`
	Sent     int             `json:"sent"`
	Received int             `json:"received"`
	LossPct  float64         `json:"lossPct"`
	Min      time.Duration   `json:"min"`
	Avg      time.Duration   `json:"avg"`
	Max      time.Duration   `json:"max"`
	Jitter   time.Duration   `json:"jitter"`
	Samples  []time.Duration `json:"samples"`
}

// RunLocalPing probes host:port (TCP connect) or http(s):// URL for count rounds.
func RunLocalPing(ctx context.Context, target string, count int, proxyURL string) (PingResult, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		target = "1.1.1.1:443"
	}
	if count <= 0 || count > 20 {
		count = 4
	}
	isHTTP := strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://")
	addr := target
	if !isHTTP {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(addr, "443")
		}
	}

	res := PingResult{Target: target, Sent: count}
	var sum time.Duration
	var client *http.Client
	if isHTTP {
		client = HTTPClient(proxyURL, 5*time.Second)
	}
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			break
		}
		start := time.Now()
		var err error
		if isHTTP {
			req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
			if rerr != nil {
				return res, rerr
			}
			resp, derr := client.Do(req)
			err = derr
			if resp != nil {
				_ = resp.Body.Close()
			}
		} else {
			d := net.Dialer{Timeout: 3 * time.Second}
			conn, derr := d.DialContext(ctx, "tcp", addr)
			err = derr
			if conn != nil {
				_ = conn.Close()
			}
		}
		if err != nil {
			continue
		}
		rtt := time.Since(start)
		res.Received++
		res.Samples = append(res.Samples, rtt)
		sum += rtt
		if res.Min == 0 || rtt < res.Min {
			res.Min = rtt
		}
		if rtt > res.Max {
			res.Max = rtt
		}
	}
	if res.Sent > 0 {
		res.LossPct = float64(res.Sent-res.Received) * 100 / float64(res.Sent)
	}
	if res.Received > 0 {
		res.Avg = sum / time.Duration(res.Received)
		if len(res.Samples) > 1 {
			var diff float64
			for i := 1; i < len(res.Samples); i++ {
				diff += math.Abs(float64(res.Samples[i] - res.Samples[i-1]))
			}
			res.Jitter = time.Duration(diff / float64(len(res.Samples)-1))
		}
	}
	if res.Received == 0 {
		return res, fmt.Errorf("all %d probes to %s failed", res.Sent, target)
	}
	return res, nil
}

// Format renders a concise ping report.
func (r PingResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Target: %s\n", r.Target)
	fmt.Fprintf(&b, "Packets: sent=%d received=%d loss=%.0f%%\n", r.Sent, r.Received, r.LossPct)
	if r.Received > 0 {
		fmt.Fprintf(&b, "RTT: min=%.1fms avg=%.1fms max=%.1fms jitter=%.1fms\n",
			float64(r.Min)/float64(time.Millisecond),
			float64(r.Avg)/float64(time.Millisecond),
			float64(r.Max)/float64(time.Millisecond),
			float64(r.Jitter)/float64(time.Millisecond),
		)
	}
	return b.String()
}
