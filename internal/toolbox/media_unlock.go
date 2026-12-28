package toolbox

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// UnlockItem holds the probe outcome for one AI or streaming service.
type UnlockItem struct {
	Service string `json:"service"`
	Status  string `json:"status"` // Unlocked, Originals Only, Restricted, Failed
	Detail  string `json:"detail,omitempty"`
	RTTMs   int64  `json:"rttMs"`
}

type unlockTarget struct {
	name  string
	url   string
	check func(status int, body string, hdr http.Header) (string, string)
}

var defaultUnlockTargets = []unlockTarget{
	{
		name: "OpenAI",
		url:  "https://api.openai.com/v1/models",
		check: func(code int, _ string, _ http.Header) (string, string) {
			switch code {
			case 401, 200:
				return "Unlocked", fmt.Sprintf("HTTP %d", code)
			case 403:
				return "Restricted", "Region/exit blocked (HTTP 403)"
			default:
				return "Failed", fmt.Sprintf("HTTP %d", code)
			}
		},
	},
	{
		name: "Claude",
		url:  "https://api.anthropic.com/v1/messages",
		check: func(code int, _ string, _ http.Header) (string, string) {
			switch code {
			case 401, 405, 400:
				return "Unlocked", fmt.Sprintf("HTTP %d", code)
			case 403:
				return "Restricted", "Region/exit blocked (HTTP 403)"
			default:
				return "Failed", fmt.Sprintf("HTTP %d", code)
			}
		},
	},
	{
		name: "Gemini",
		url:  "https://gemini.google.com/",
		check: func(code int, body string, _ http.Header) (string, string) {
			if code == 200 && !strings.Contains(body, "not available in your country") {
				return "Unlocked", "HTTP 200"
			}
			if code == 403 || strings.Contains(body, "not available") {
				return "Restricted", fmt.Sprintf("HTTP %d", code)
			}
			return "Failed", fmt.Sprintf("HTTP %d", code)
		},
	},
	{
		name: "Netflix",
		url:  "https://www.netflix.com/title/80018499",
		check: func(code int, _ string, _ http.Header) (string, string) {
			switch code {
			case 200:
				return "Unlocked", "Full catalog accessible"
			case 404:
				return "Originals Only", "Licensed title unavailable (HTTP 404)"
			case 403:
				return "Restricted", "Blocked (HTTP 403)"
			default:
				return "Failed", fmt.Sprintf("HTTP %d", code)
			}
		},
	},
	{
		name: "Disney+",
		url:  "https://www.disneyplus.com/",
		check: func(code int, body string, _ http.Header) (string, string) {
			if code == 200 && !strings.Contains(strings.ToLower(body), "unavailable") {
				return "Unlocked", "HTTP 200"
			}
			if code == 403 || code == 451 {
				return "Restricted", fmt.Sprintf("HTTP %d", code)
			}
			return "Failed", fmt.Sprintf("HTTP %d", code)
		},
	},
	{
		name: "YouTube",
		url:  "https://www.youtube.com/premium",
		check: func(code int, body string, _ http.Header) (string, string) {
			if code == 200 && !strings.Contains(body, "not available in your country") {
				return "Unlocked", "HTTP 200"
			}
			if code == 403 {
				return "Restricted", "HTTP 403"
			}
			return "Failed", fmt.Sprintf("HTTP %d", code)
		},
	},
	{
		name: "TikTok",
		url:  "https://www.tiktok.com/api/v1/web-cookie-privacy/config?appId=1988",
		check: func(code int, _ string, _ http.Header) (string, string) {
			if code == 200 {
				return "Unlocked", "HTTP 200"
			}
			if code == 403 || code == 451 {
				return "Restricted", fmt.Sprintf("HTTP %d", code)
			}
			return "Failed", fmt.Sprintf("HTTP %d", code)
		},
	},
	{
		name: "GitHub Copilot",
		url:  "https://api.githubcopilot.com/_ping",
		check: func(code int, _ string, _ http.Header) (string, string) {
			if code == 200 || code == 401 {
				return "Unlocked", fmt.Sprintf("HTTP %d", code)
			}
			if code == 403 {
				return "Restricted", "HTTP 403"
			}
			return "Failed", fmt.Sprintf("HTTP %d", code)
		},
	},
}

// RunMediaUnlock concurrently checks AI & streaming unlock availability.
func RunMediaUnlock(ctx context.Context, proxyURL string) []UnlockItem {
	ctx, cancel := withDefaultTimeout(ctx, 12*time.Second)
	defer cancel()
	client := HTTPClient(proxyURL, 8*time.Second)
	results := make([]UnlockItem, len(defaultUnlockTargets))
	var wg sync.WaitGroup
	for i, tgt := range defaultUnlockTargets {
		wg.Add(1)
		go func(idx int, t unlockTarget) {
			defer wg.Done()
			start := time.Now()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.url, nil)
			if err != nil {
				results[idx] = UnlockItem{Service: t.name, Status: "Failed", Detail: err.Error()}
				return
			}
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
			resp, err := client.Do(req)
			rtt := time.Since(start).Milliseconds()
			if err != nil {
				results[idx] = UnlockItem{Service: t.name, Status: "Failed", Detail: err.Error(), RTTMs: rtt}
				return
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
			_ = resp.Body.Close()
			st, detail := t.check(resp.StatusCode, string(body), resp.Header)
			results[idx] = UnlockItem{Service: t.name, Status: st, Detail: detail, RTTMs: rtt}
		}(i, tgt)
	}
	wg.Wait()
	return results
}

// FormatMediaUnlock formats unlock probe outcomes into a compact report.
func FormatMediaUnlock(items []UnlockItem) string {
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%-16s %-15s %4dms  %s\n", it.Service, it.Status, it.RTTMs, it.Detail)
	}
	return b.String()
}
