package toolbox

import (
	"fmt"
	"sort"
	"strings"

	"github.com/FFreshFish/FishLine/internal/model"
)

// FormatTrafficStats turns live Tick, Snapshot, and Spent data into a compact
// Traffic Stats summary for the Toolbox page and CLI.
func FormatTrafficStats(snap model.Snapshot, tick model.Tick, spent model.Spent) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Live Rate:   ↓ %s/s   ↑ %s/s   Active Conns: %d\n",
		humanBytes(tick.Down), humanBytes(tick.Up), tick.Active)
	fmt.Fprintf(&b, "Today:       ↓ %s   ↑ %s\n",
		humanBytes(tick.TodayDown), humanBytes(tick.TodayUp))
	fmt.Fprintf(&b, "This Month:  ↓ %s   Blocked: %d   Failed (10m): %d\n",
		humanBytes(tick.MonthDown), tick.Blocked, tick.Failed)

	type kv struct {
		name  string
		bytes int64
	}
	routeNames := map[string]string{}
	for _, r := range snap.Routes {
		routeNames[r.ID] = r.Name
	}
	var byRoute []kv
	for id, n := range spent.ByRoute {
		if n <= 0 {
			continue
		}
		name := routeNames[id]
		if name == "" {
			name = id
		}
		byRoute = append(byRoute, kv{name, n})
	}
	sort.Slice(byRoute, func(i, j int) bool { return byRoute[i].bytes > byRoute[j].bytes })
	if len(byRoute) > 0 {
		b.WriteString("\nBy Route (recent window):\n")
		for _, item := range byRoute {
			fmt.Fprintf(&b, "  %-20s %s\n", item.name, humanBytes(item.bytes))
		}
	}
	if len(spent.Hosts) > 0 {
		b.WriteString("\nTop Hosts:\n")
		limit := min(10, len(spent.Hosts))
		for _, h := range spent.Hosts[:limit] {
			fmt.Fprintf(&b, "  %-32s %-14s %s\n", h.Host, h.App, humanBytes(h.Bytes))
		}
	}
	return b.String()
}

func humanBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/gb)
	case n >= mb:
		return fmt.Sprintf("%.2f MB", float64(n)/mb)
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
