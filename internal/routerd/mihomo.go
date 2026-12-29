package routerd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MihomoClient talks to the live Mihomo (Clash Meta) External Controller API.
type MihomoClient struct {
	store *ConfigStore
	http  *http.Client
}

func NewMihomoClient(store *ConfigStore) *MihomoClient {
	return &MihomoClient{
		store: store,
		http:  &http.Client{Timeout: 8 * time.Second},
	}
}

func (m *MihomoClient) base() (api, secret string) {
	c := m.store.Get()
	api = strings.TrimRight(strings.TrimSpace(c.MihomoAPI), "/")
	if api == "" {
		api = "http://127.0.0.1:9090"
	}
	return api, strings.TrimSpace(c.MihomoSecret)
}

func (m *MihomoClient) do(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	api, secret := m.base()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, api+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode >= 400 {
		return out, resp.StatusCode, fmt.Errorf("mihomo HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(out)))
	}
	return out, resp.StatusCode, nil
}

type MihomoVersion struct {
	Version string `json:"version"`
	Meta    bool   `json:"meta"`
	Premium bool   `json:"premium"`
}

func (m *MihomoClient) Version(ctx context.Context) (MihomoVersion, error) {
	raw, _, err := m.do(ctx, http.MethodGet, "/version", nil)
	if err != nil {
		return MihomoVersion{}, err
	}
	var v MihomoVersion
	return v, json.Unmarshal(raw, &v)
}

func (m *MihomoClient) Configs(ctx context.Context) (map[string]any, error) {
	raw, _, err := m.do(ctx, http.MethodGet, "/configs", nil)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, json.Unmarshal(raw, &out)
}

func (m *MihomoClient) PatchConfig(ctx context.Context, patch map[string]any) error {
	_, _, err := m.do(ctx, http.MethodPatch, "/configs", patch)
	return err
}

func (m *MihomoClient) ReloadConfigPath(ctx context.Context, path string) error {
	_, _, err := m.do(ctx, http.MethodPut, "/configs?force=true", map[string]any{"path": path})
	return err
}

type MihomoProxy struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Now     string   `json:"now,omitempty"`
	All     []string `json:"all,omitempty"`
	UDP     bool     `json:"udp"`
	Alive   bool     `json:"alive"`
	History []struct {
		Time  string `json:"time"`
		Delay int    `json:"delay"`
	} `json:"history,omitempty"`
}

func (m *MihomoClient) Proxies(ctx context.Context) (map[string]MihomoProxy, error) {
	raw, _, err := m.do(ctx, http.MethodGet, "/proxies", nil)
	if err != nil {
		return nil, err
	}
	var wrap struct {
		Proxies map[string]MihomoProxy `json:"proxies"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, err
	}
	return wrap.Proxies, nil
}

func (m *MihomoClient) SelectProxy(ctx context.Context, group, node string) error {
	_, _, err := m.do(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), map[string]string{"name": node})
	return err
}

func (m *MihomoClient) TestProxyDelay(ctx context.Context, name, testURL string, timeoutMs int) (int, error) {
	if testURL == "" {
		testURL = m.store.Get().TestURL
	}
	if timeoutMs <= 0 {
		timeoutMs = 5000
	}
	q := url.Values{}
	q.Set("url", testURL)
	q.Set("timeout", fmt.Sprintf("%d", timeoutMs))
	raw, _, err := m.do(ctx, http.MethodGet, "/proxies/"+url.PathEscape(name)+"/delay?"+q.Encode(), nil)
	if err != nil {
		return 0, err
	}
	var res struct {
		Delay int `json:"delay"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return 0, err
	}
	return res.Delay, nil
}

func (m *MihomoClient) TestGroupDelay(ctx context.Context, group, testURL string, timeoutMs int) (map[string]int, error) {
	if testURL == "" {
		testURL = m.store.Get().TestURL
	}
	if timeoutMs <= 0 {
		timeoutMs = 5000
	}
	q := url.Values{}
	q.Set("url", testURL)
	q.Set("timeout", fmt.Sprintf("%d", timeoutMs))
	raw, _, err := m.do(ctx, http.MethodGet, "/group/"+url.PathEscape(group)+"/delay?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var res map[string]int
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return res, nil
}

type MihomoRule struct {
	Type    string `json:"type"`
	Payload string `json:"payload"`
	Proxy   string `json:"proxy"`
}

func (m *MihomoClient) Rules(ctx context.Context) ([]MihomoRule, error) {
	raw, _, err := m.do(ctx, http.MethodGet, "/rules", nil)
	if err != nil {
		return nil, err
	}
	var wrap struct {
		Rules []MihomoRule `json:"rules"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, err
	}
	return wrap.Rules, nil
}

type MihomoConnections struct {
	DownloadTotal int64 `json:"downloadTotal"`
	UploadTotal   int64 `json:"uploadTotal"`
	Memory        int64 `json:"memory"`
	Connections   []struct {
		ID          string   `json:"id"`
		Upload      int64    `json:"upload"`
		Download    int64    `json:"download"`
		Start       string   `json:"start"`
		Chains      []string `json:"chains"`
		Rule        string   `json:"rule"`
		RulePayload string   `json:"rulePayload"`
		Metadata    struct {
			Network         string `json:"network"`
			Type            string `json:"type"`
			SourceIP        string `json:"sourceIP"`
			DestinationIP   string `json:"destinationIP"`
			SourcePort      string `json:"sourcePort"`
			DestinationPort string `json:"destinationPort"`
			Host            string `json:"host"`
			ProcessPath     string `json:"processPath"`
		} `json:"metadata"`
	} `json:"connections"`
}

func (m *MihomoClient) Connections(ctx context.Context) (MihomoConnections, error) {
	raw, _, err := m.do(ctx, http.MethodGet, "/connections", nil)
	if err != nil {
		return MihomoConnections{}, err
	}
	var out MihomoConnections
	return out, json.Unmarshal(raw, &out)
}

func (m *MihomoClient) CloseAllConnections(ctx context.Context) error {
	_, _, err := m.do(ctx, http.MethodDelete, "/connections", nil)
	return err
}

type TrafficSample struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

// SampleTraffic reads one real-time traffic tick from Mihomo's /traffic stream.
func (m *MihomoClient) SampleTraffic(ctx context.Context) (TrafficSample, error) {
	api, secret := m.base()
	sCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(sCtx, http.MethodGet, api+"/traffic", nil)
	if err != nil {
		return TrafficSample{}, err
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return TrafficSample{}, err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	if sc.Scan() {
		var sample TrafficSample
		if err := json.Unmarshal(sc.Bytes(), &sample); err == nil {
			return sample, nil
		}
	}
	return TrafficSample{}, fmt.Errorf("no traffic frame received")
}
