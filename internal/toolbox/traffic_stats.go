package toolbox

import (
	"fmt"
	"sort"
	"strings"

	"github.com/FFreshFish/FishLine/internal/model"
)

// TrafficRouteItem holds one route group's volume for Traffic Stats cards.
type TrafficRouteItem struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Bytes int64   `json:"bytes"`
	Share float64 `json:"share"`
}

// TrafficHostItem holds one top host's traffic details.
type TrafficHostItem struct {
	Host  string `json:"host"`
	App   string `json:"app"`
	Bytes int64  `json:"bytes"`
}

// TrafficSnapshot is the structured payload powering Bettbox's Traffic Stats
// donut ring chart, KPI tiles, route breakdown, and top host ranking.
type TrafficSnapshot struct {
	DownRate    int64              `json:"downRate"`
	UpRate      int64              `json:"upRate"`
	TodayDown   int64              `json:"todayDown"`
	TodayUp     int64              `json:"todayUp"`
	MonthDown   int64              `json:"monthDown"`
	ActiveConns int                `json:"activeConns"`
	Blocked     int                `json:"blocked"`
	Failed      int                `json:"failed"`
	ByRoute     []TrafficRouteItem `json:"byRoute"`
	TopHosts    []TrafficHostItem  `json:"topHosts"`
}

// BuildTrafficSnapshot aggregates live Tick, Snapshot, and Spent data into a
// structured snapshot for both visual charts and text reports.
func BuildTrafficSnapshot(snap model.Snapshot, tick model.Tick, spent model.Spent) TrafficSnapshot {
	out := TrafficSnapshot{
		DownRate:    tick.Down,
		UpRate:      tick.Up,
		TodayDown:   tick.TodayDown,
		TodayUp:     tick.TodayUp,
		MonthDown:   tick.MonthDown,
		ActiveConns: tick.Active,
		Blocked:     tick.Blocked,
		Failed:      tick.Failed,
	}
	routeNames := map[string]string{}
	for _, r := range snap.Routes {
		routeNames[r.ID] = r.Name
	}
	var totalRoute int64
	for id, n := range spent.ByRoute {
		if n <= 0 {
			continue
		}
		name := routeNames[id]
		if name == "" {
			name = id
		}
		totalRoute += n
		out.ByRoute = append(out.ByRoute, TrafficRouteItem{ID: id, Name: name, Bytes: n})
	}
	sort.Slice(out.ByRoute, func(i, j int) bool { return out.ByRoute[i].Bytes > out.ByRoute[j].Bytes })
	if totalRoute > 0 {
		for i := range out.ByRoute {
			out.ByRoute[i].Share = float64(out.ByRoute[i].Bytes) / float64(totalRoute)
		}
	}
	limit := min(10, len(spent.Hosts))
	for _, h := range spent.Hosts[:limit] {
		out.TopHosts = append(out.TopHosts, TrafficHostItem{Host: h.Host, App: h.App, Bytes: h.Bytes})
	}
	return out
}

// FormatTrafficStats turns live Tick, Snapshot, and Spent data into a compact
// Traffic Stats summary for the Toolbox page and CLI.
func FormatTrafficStats(snap model.Snapshot, tick model.Tick, spent model.Spent) string {
	ts := BuildTrafficSnapshot(snap, tick, spent)
	var b strings.Builder
	fmt.Fprintf(&b, "Live Rate:   ↓ %s/s   ↑ %s/s   Active Conns: %d\n",
		HumanBytes(ts.DownRate), HumanBytes(ts.UpRate), ts.ActiveConns)
	fmt.Fprintf(&b, "Today:       ↓ %s   ↑ %s\n",
		HumanBytes(ts.TodayDown), HumanBytes(ts.TodayUp))
	fmt.Fprintf(&b, "This Month:  ↓ %s   Blocked: %d   Failed (10m): %d\n",
		HumanBytes(ts.MonthDown), ts.Blocked, ts.Failed)

	if len(ts.ByRoute) > 0 {
		b.WriteString("\nBy Route (recent window):\n")
		for _, item := range ts.ByRoute {
			fmt.Fprintf(&b, "  %-20s %s\n", item.Name, HumanBytes(item.Bytes))
		}
	}
	if len(ts.TopHosts) > 0 {
		b.WriteString("\nTop Hosts:\n")
		for _, h := range ts.TopHosts {
			fmt.Fprintf(&b, "  %-32s %-14s %s\n", h.Host, h.App, HumanBytes(h.Bytes))
		}
	}
	return b.String()
}

// HumanBytes formats byte counts cleanly (B / KB / MB / GB).
func HumanBytes(n int64) string {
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
