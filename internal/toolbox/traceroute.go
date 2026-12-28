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
	Hop  int      `json:"hop"`
	Addr string   `json:"addr"`
	RTTs []string `json:"rtts,omitempty"`
}

// TracerouteResult holds parsed hops and raw diagnostic output.
type TracerouteResult struct {
	Target string     `json:"target"`
	Hops   []TraceHop `json:"hops"`
	Raw    string     `json:"raw,omitempty"`
}

var (
	hopLineRE = regexp.MustCompile(`^\s*(\d{1,2})\s+(.+)$`)
	ipAddrRE  = regexp.MustCompile(`(\d{1,3}(?:\.\d{1,3}){3}|[0-9a-fA-F:]+:[0-9a-fA-F:]+)`)
	rttRE     = regexp.MustCompile(`(?:<\s*\d+|\d+(?:\.\d+)?)\s*ms`)
)

// RunTraceroute runs the OS traceroute (`tracert` on Windows, `traceroute` on
// Unix) without flashing a console window and parses structured hop records.
func RunTraceroute(ctx context.Context, target string, maxHops int) (TracerouteResult, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return TracerouteResult{}, fmt.Errorf("empty target host")
	}
	if strings.ContainsAny(target, " \t\r\n;&|`$") {
		return TracerouteResult{}, fmt.Errorf("invalid target host %q", target)
	}
	if maxHops <= 0 || maxHops > 30 {
		maxHops = 16
	}
	ctx, cancel := withDefaultTimeout(ctx, 25*time.Second)
	defer cancel()

	var name string
	var args []string
	if runtime.GOOS == "windows" {
		name = "tracert"
		args = []string{"-d", "-h", strconv.Itoa(maxHops), "-w", "1000", target}
	} else {
		name = "traceroute"
		args = []string{"-n", "-m", strconv.Itoa(maxHops), "-w", "1", target}
	}
	out, err := nowindow.CommandContext(ctx, name, args...).CombinedOutput()
	raw := string(out)
	hops := ParseTraceroute(raw)
	if err != nil && len(hops) == 0 {
		return TracerouteResult{Target: target, Raw: raw}, fmt.Errorf("%s failed: %w", name, err)
	}
	return TracerouteResult{Target: target, Hops: hops, Raw: raw}, nil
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
		hops = append(hops, TraceHop{Hop: hopNum, Addr: addr, RTTs: rtts})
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
