package toolbox

import (
	"context"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/FFreshFish/FishLine/internal/nowindow"
)

// TraceHop represents one hop from a traceroute execution.
type TraceHop struct {
	Hop      int      `json:"hop"`
	Addr     string   `json:"addr"`
	RTTs     []string `json:"rtts,omitempty"`
	AvgRTTMs float64  `json:"avgRttMs,omitempty"`
	LossPct  float64  `json:"lossPct,omitempty"`
	Timeout  bool     `json:"timeout,omitempty"`
}

// TracerouteResult holds parsed hops and raw diagnostic output.
type TracerouteResult struct {
	Target string     `json:"target"`
	Mode   string     `json:"mode,omitempty"`
	Hops   []TraceHop `json:"hops"`
	Raw    string     `json:"raw,omitempty"`
}

var (
	hopLineRE = regexp.MustCompile(`^\s*(\d{1,2})\s+(.+)$`)
	ipAddrRE  = regexp.MustCompile(`(\d{1,3}(?:\.\d{1,3}){3}|[0-9a-fA-F:]+:[0-9a-fA-F:]+)`)
	rttRE     = regexp.MustCompile(`(?:<\s*\d+|\d+(?:\.\d+)?)\s*ms`)
	rttNumRE  = regexp.MustCompile(`\d+(?:\.\d+)?`)
)

// RunTraceroute runs the OS traceroute (`tracert` on Windows, `traceroute` on
// Unix) without flashing a console window and parses structured hop records.
func RunTraceroute(ctx context.Context, target string, maxHops int) (TracerouteResult, error) {
	return runTracerouteImpl(ctx, target, maxHops, 1000, "standard")
}

// RunTracerouteMode executes Bettbox's three traceroute presets:
// "fast" (12 hops, 500ms wait), "standard" (20 hops, 1000ms), or
// "continuous" (30 hops, 1500ms).
func RunTracerouteMode(ctx context.Context, target, mode string) (TracerouteResult, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "fast":
		return runTracerouteImpl(ctx, target, 12, 500, "fast")
	case "continuous":
		return runTracerouteImpl(ctx, target, 30, 1500, "continuous")
	default:
		return runTracerouteImpl(ctx, target, 20, 1000, "standard")
	}
}

func runTracerouteImpl(ctx context.Context, target string, maxHops, waitMs int, mode string) (TracerouteResult, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return TracerouteResult{}, fmt.Errorf("empty target host")
	}
	if strings.ContainsAny(target, " \t\r\n;&|`$") {
		return TracerouteResult{}, fmt.Errorf("invalid target host %q", target)
	}
	if maxHops <= 0 || maxHops > 30 {
		maxHops = 20
	}
	if waitMs < 200 || waitMs > 3000 {
		waitMs = 1000
	}
	ctx, cancel := withDefaultTimeout(ctx, 30*time.Second)
	defer cancel()

	var name string
	var args []string
	if runtime.GOOS == "windows" {
		name = "tracert"
		args = []string{"-d", "-h", strconv.Itoa(maxHops), "-w", strconv.Itoa(waitMs), target}
	} else {
		name = "traceroute"
		waitSec := max(1, (waitMs+999)/1000)
		args = []string{"-n", "-m", strconv.Itoa(maxHops), "-w", strconv.Itoa(waitSec)}
		if mode == "fast" {
			args = append(args, "-q", "1")
		}
		args = append(args, target)
	}
	out, err := nowindow.CommandContext(ctx, name, args...).CombinedOutput()
	raw := string(out)
	hops := ParseTraceroute(raw)
	if err != nil && len(hops) == 0 {
		return TracerouteResult{Target: target, Mode: mode, Raw: raw}, fmt.Errorf("%s failed: %w", name, err)
	}
	return TracerouteResult{Target: target, Mode: mode, Hops: hops, Raw: raw}, nil
}

// ParseTraceroute parses standard Windows `tracert` and Unix `traceroute` output.
func ParseTraceroute(raw string) []TraceHop {
	var hops []TraceHop
	for _, line := range strings.Split(raw, "\n") {
		m := hopLineRE.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		hopNum, err := strconv.Atoi(m[1])
		if err != nil || hopNum <= 0 {
			continue
		}
		rest := m[2]
		addr := "*"
		if ip := ipAddrRE.FindString(rest); ip != "" {
			addr = ip
		}
		rtts := rttRE.FindAllString(rest, -1)
		var sum float64
		var valid int
		for _, tok := range rtts {
			if strings.HasPrefix(strings.TrimSpace(tok), "<") {
				sum += 0.5
				valid++
				continue
			}
			if num := rttNumRE.FindString(tok); num != "" {
				if v, perr := strconv.ParseFloat(num, 64); perr == nil {
					sum += v
					valid++
				}
			}
		}
		avg := 0.0
		if valid > 0 {
			avg = sum / float64(valid)
		}
		stars := strings.Count(rest, "*")
		loss := 0.0
		totalProbes := valid + stars
		if totalProbes > 0 && stars > 0 {
			loss = float64(stars) * 100 / float64(totalProbes)
		}
		hops = append(hops, TraceHop{
			Hop:      hopNum,
			Addr:     addr,
			RTTs:     rtts,
			AvgRTTMs: avg,
			LossPct:  loss,
			Timeout:  addr == "*" && valid == 0,
		})
	}
	return hops
}

// Format renders a clean hop-by-hop table.
func (r TracerouteResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Traceroute to %s (%d hops):\n", r.Target, len(r.Hops))
	for _, h := range r.Hops {
		rtt := "*"
		if len(h.RTTs) > 0 {
			rtt = strings.Join(h.RTTs, " / ")
		}
		fmt.Fprintf(&b, "  %2d  %-24s  %s\n", h.Hop, h.Addr, rtt)
	}
	return b.String()
}
