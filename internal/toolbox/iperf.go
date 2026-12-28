package toolbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/FFreshFish/FishLine/internal/nowindow"
)

// IPerfResult summarizes an iPerf3 client run (or fallback TCP check).
type IPerfResult struct {
	Server      string  `json:"server"`
	Port        int     `json:"port"`
	DurationSec int     `json:"durationSec"`
	Reverse     bool    `json:"reverse"`
	SentMbps    float64 `json:"sentMbps"`
	RecvMbps    float64 `json:"recvMbps"`
	Retransmits int     `json:"retransmits,omitempty"`
	UsingBinary bool    `json:"usingBinary"`
	Note        string  `json:"note,omitempty"`
}

// RunIPerf runs `iperf3 -c host -p port -t seconds -J` when `iperf3` is on
// PATH; otherwise performs a direct TCP reachability probe and explains how to
// enable full iPerf3 tests.
func RunIPerf(ctx context.Context, host string, port, durationSec int, reverse bool) (IPerfResult, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return IPerfResult{}, fmt.Errorf("enter an iPerf3 server host (e.g. iperf.he.net)")
	}
	if strings.ContainsAny(host, " \t\r\n;&|`$") {
		return IPerfResult{}, fmt.Errorf("invalid host %q", host)
	}
	if port <= 0 || port > 65535 {
		port = 5201
	}
	if durationSec <= 0 || durationSec > 30 {
		durationSec = 5
	}
	res := IPerfResult{Server: host, Port: port, DurationSec: durationSec, Reverse: reverse}

	bin, err := exec.LookPath("iperf3")
	if err != nil {
		// Clean fallback: verify TCP port reachability so the tool still gives useful diagnostics.
		start := time.Now()
		d := net.Dialer{Timeout: 4 * time.Second}
		conn, derr := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if derr != nil {
			res.Note = "iperf3 binary not found on PATH; fallback TCP connect also failed."
			return res, fmt.Errorf("iperf3 not installed & TCP connect %s:%d failed: %w", host, port, derr)
		}
		_ = conn.Close()
		res.Note = fmt.Sprintf("TCP %s:%d reachable (%d ms). Install iperf3 on PATH for full bandwidth benchmarks.", host, port, time.Since(start).Milliseconds())
		return res, nil
	}

	ctx, cancel := withDefaultTimeout(ctx, time.Duration(durationSec+10)*time.Second)
	defer cancel()

	args := []string{"-c", host, "-p", strconv.Itoa(port), "-t", strconv.Itoa(durationSec), "-J"}
	if reverse {
		args = append(args, "-R")
	}
	out, err := nowindow.CommandContext(ctx, bin, args...).CombinedOutput()
	res.UsingBinary = true
	if err != nil {
		return res, fmt.Errorf("iperf3 error: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	var parsed struct {
		End struct {
			SumSent struct {
				BitsPerSecond float64 `json:"bits_per_second"`
				Retransmits   int     `json:"retransmits"`
			} `json:"sum_sent"`
			SumReceived struct {
				BitsPerSecond float64 `json:"bits_per_second"`
			} `json:"sum_received"`
		} `json:"end"`
		Error string `json:"error"`
	}
	if jerr := json.Unmarshal(out, &parsed); jerr != nil {
		return res, fmt.Errorf("parse iperf3 JSON: %w", jerr)
	}
	if parsed.Error != "" {
		return res, fmt.Errorf("iperf3: %s", parsed.Error)
	}
	res.SentMbps = parsed.End.SumSent.BitsPerSecond / 1_000_000
	res.RecvMbps = parsed.End.SumReceived.BitsPerSecond / 1_000_000
	res.Retransmits = parsed.End.SumSent.Retransmits
	return res, nil
}

// Format renders a readable iPerf3 summary.
func (r IPerfResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Server: %s:%d (%ds, reverse=%v)\n", r.Server, r.Port, r.DurationSec, r.Reverse)
	if r.UsingBinary {
		fmt.Fprintf(&b, "Upload:   %.2f Mbps (retransmits: %d)\n", r.SentMbps, r.Retransmits)
		fmt.Fprintf(&b, "Download: %.2f Mbps\n", r.RecvMbps)
	}
	if r.Note != "" {
		fmt.Fprintf(&b, "Note: %s\n", r.Note)
	}
	return b.String()
}
