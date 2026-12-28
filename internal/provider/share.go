package provider

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ExportedNode holds the clean single-node YAML and standard share URI for
// clipboard export (right-click single-node export matching Bettbox UX).
type ExportedNode struct {
	Name string `json:"name"`
	Type string `json:"type"`
	YAML string `json:"yaml"`
	URI  string `json:"uri"`
}

// ExportNode extracts a single node by its display name from provider id's
// stored file (supporting Clash YAML, plain URI lists, and Base64 URI lists).
// If providerID is empty, all stored providers are searched in order.
func (s *Store) ExportNode(providerID, displayName string) (ExportedNode, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return ExportedNode{}, errors.New("empty node name")
	}
	var ids []string
	if providerID != "" {
		ids = []string{providerID}
	} else {
		for _, p := range s.List() {
			ids = append(ids, p.ID)
		}
	}
	for _, id := range ids {
		raw, err := os.ReadFile(s.Path(id))
		if err != nil {
			continue
		}
		if res, ok := ExportNodeFromBytes(raw, displayName); ok {
			return res, nil
		}
	}
	return ExportedNode{}, fmt.Errorf("node %q not found in provider configs", displayName)
}

// ExportNodeFromBytes finds and exports displayName from raw provider content.
func ExportNodeFromBytes(raw []byte, displayName string) (ExportedNode, bool) {
	// 1. Try Clash YAML (`proxies: [...]`).
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(raw, &doc); err == nil && len(doc.Proxies) > 0 {
		for _, item := range doc.Proxies {
			if strings.TrimSpace(fmt.Sprint(item["name"])) == displayName {
				clean := maps.Clone(item)
				delete(clean, "dialer-proxy")
				delete(clean, "state-dir")
				y, _ := orderedNodeYAML(clean)
				return ExportedNode{
					Name: displayName,
					Type: strings.ToLower(fmt.Sprint(clean["type"])),
					YAML: y,
					URI:  NodeShareURI(clean),
				}, true
			}
		}
	}

	// 2. Try plain or Base64 URI list.
	text := string(raw)
	if decoded, ok := decodeBase64Lines(text); ok {
		text = decoded
	}
	for _, line := range strings.Split(text, "\n") {
		u := strings.TrimSpace(line)
		if u == "" || !strings.Contains(u, "://") {
			continue
		}
		if uriNodeName(u) == displayName {
			scheme, _, _ := strings.Cut(u, "://")
			return ExportedNode{
				Name: displayName,
				Type: strings.ToLower(scheme),
				YAML: fmt.Sprintf("# Raw URI node\n# %s\n", u),
				URI:  u,
			}, true
		}
	}
	return ExportedNode{}, false
}

func decodeBase64Lines(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.Contains(trimmed, "://") || strings.Contains(trimmed, "proxies:") {
		return "", false
	}
	compact := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, trimmed)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if out, err := enc.DecodeString(compact); err == nil && bytes.Contains(out, []byte("://")) {
			return string(out), true
		}
	}
	return "", false
}

func uriNodeName(raw string) string {
	if strings.HasPrefix(strings.ToLower(raw), "vmess://") {
		payload := strings.TrimSpace(raw[len("vmess://"):])
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			if out, err := enc.DecodeString(payload); err == nil {
				var obj struct {
					PS string `json:"ps"`
				}
				if json.Unmarshal(out, &obj) == nil && obj.PS != "" {
					return strings.TrimSpace(obj.PS)
				}
			}
		}
	}
	if u, err := url.Parse(raw); err == nil && u.Fragment != "" {
		if dec, err := url.QueryUnescape(u.Fragment); err == nil {
			return strings.TrimSpace(dec)
		}
		return strings.TrimSpace(u.Fragment)
	}
	return ""
}

var leadingNodeKeys = []string{"name", "type", "server", "port"}

func orderedNodeYAML(mapping map[string]any) (string, error) {
	extra := make([]string, 0, len(mapping))
	for k := range mapping {
		if !slices.Contains(leadingNodeKeys, k) {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	ordered := make([]string, 0, len(mapping))
	for _, k := range leadingNodeKeys {
		if _, ok := mapping[k]; ok {
			ordered = append(ordered, k)
		}
	}
	ordered = append(ordered, extra...)
	root := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range ordered {
		var val yaml.Node
		if err := val.Encode(mapping[k]); err != nil {
			return "", err
		}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, &val)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return "", err
	}
	_ = enc.Close()
	return strings.TrimRight(buf.String(), "\n"), nil
}

// NodeShareURI builds a standard single-node share URI from a Clash/Mihomo
// proxy YAML mapping, supporting ss, ssr, vmess, vless, trojan, hysteria,
// hysteria2, tuic, anytls, socks5, http, and wireguard.
func NodeShareURI(mapping map[string]any) string {
	m := shareMap(mapping)
	if m.str("server") == "" {
		return ""
	}
	switch strings.ToLower(m.str("type")) {
	case "ss":
		return ssURI(m)
	case "ssr":
		return ssrURI(m)
	case "vmess":
		return vmessURI(m)
	case "vless":
		return vlessURI(m)
	case "trojan":
		return trojanURI(m)
	case "hysteria":
		return hysteriaURI(m)
	case "hysteria2", "hy2":
		return hysteria2URI(m)
	case "tuic":
		return tuicURI(m)
	case "anytls":
		return anytlsURI(m)
	case "socks5", "http":
		return socksHTTPURI(m)
	case "wireguard", "wg":
		return wireguardURI(m)
	}
	return ""
}

type shareMap map[string]any

func (m shareMap) str(key string) string {
	switch v := m[key].(type) {
	case string:
		return v
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func (m shareMap) boolean(key string) bool {
	switch v := m[key].(type) {
	case bool:
		return v
	case string:
		b, _ := strconv.ParseBool(v)
		return b
	}
	return false
}

func (m shareMap) strs(key string) []string {
	switch v := m[key].(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			out = append(out, fmt.Sprint(item))
		}
		return out
	case string:
		if v != "" {
			return []string{v}
		}
	}
	return nil
}

func (m shareMap) first(key string) string {
	if vs := m.strs(key); len(vs) > 0 {
		return vs[0]
	}
	return ""
}

func (m shareMap) sub(key string) shareMap {
	switch v := m[key].(type) {
	case map[string]any:
		return v
	case shareMap:
		return v
	}
	return shareMap{}
}

func (m shareMap) hostPort() string {
	host := m.str("server")
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return host + ":" + m.str("port")
}

func setQ(q url.Values, k, v string) {
	if v != "" {
		q.Set(k, v)
	}
}

func buildShareURL(scheme string, user *url.Userinfo, host string, q url.Values, name string) string {
	u := url.URL{Scheme: scheme, User: user, Host: host, RawQuery: q.Encode()}
	if len(q) == 0 {
		u.RawQuery = ""
	}
	return u.String() + "#" + (&url.URL{Fragment: name}).EscapedFragment()
}

func ssURI(m shareMap) string {
	cipher, pass := m.str("cipher"), m.str("password")
	var user *url.Userinfo
	if strings.HasPrefix(cipher, "2022-") {
		user = url.UserPassword(cipher, pass)
	} else {
		user = url.User(base64.RawURLEncoding.EncodeToString([]byte(cipher + ":" + pass)))
	}
	q := url.Values{}
	if m.boolean("udp-over-tcp") {
		q.Set("uot", "1")
	}
	opts := m.sub("plugin-opts")
	switch m.str("plugin") {
	case "obfs":
		p := "obfs-local;obfs=" + opts.str("mode")
		if h := opts.str("host"); h != "" {
			p += ";obfs-host=" + h
		}
		q.Set("plugin", p)
	case "v2ray-plugin":
		p := "v2ray-plugin;mode=" + opts.str("mode")
		if h := opts.str("host"); h != "" {
			p += ";host=" + h
		}
		if pa := opts.str("path"); pa != "" {
			p += ";path=" + pa
		}
		if opts.boolean("tls") {
			p += ";tls"
		}
		q.Set("plugin", p)
	}
	return buildShareURL("ss", user, m.hostPort(), q, m.str("name"))
}

func ssrURI(m shareMap) string {
	enc := func(v string) string { return base64.RawURLEncoding.EncodeToString([]byte(v)) }
	body := strings.Join([]string{m.str("server"), m.str("port"), m.str("protocol"), m.str("cipher"), m.str("obfs"), enc(m.str("password"))}, ":")
	qs := []string{"remarks=" + enc(m.str("name"))}
	if v := m.str("obfs-param"); v != "" {
		qs = append(qs, "obfsparam="+enc(v))
	}
	if v := m.str("protocol-param"); v != "" {
		qs = append(qs, "protoparam="+enc(v))
	}
	return "ssr://" + enc(body+"/?"+strings.Join(qs, "&"))
}

func vmessURI(m shareMap) string {
	obj := map[string]any{
		"v": "2", "ps": m.str("name"), "add": m.str("server"), "port": m.str("port"),
		"id": m.str("uuid"), "aid": m.str("alterId"), "scy": m.str("cipher"),
		"net": "tcp", "type": "none", "tls": "",
	}
	if obj["aid"] == "" {
		obj["aid"] = "0"
	}
	if obj["scy"] == "" {
		obj["scy"] = "auto"
	}
	if m.boolean("tls") {
		obj["tls"] = "tls"
		if sni := m.str("servername"); sni != "" {
			obj["sni"] = sni
		}
		if alpn := m.strs("alpn"); len(alpn) > 0 {
			obj["alpn"] = strings.Join(alpn, ",")
		}
		if fp := m.str("client-fingerprint"); fp != "" {
			obj["fp"] = fp
		}
	}
	switch m.str("network") {
	case "", "tcp":
	case "ws":
		opts := m.sub("ws-opts")
		obj["net"] = "ws"
		if opts.boolean("v2ray-http-upgrade") {
			obj["net"] = "httpupgrade"
		}
		obj["host"] = opts.sub("headers").str("Host")
		obj["path"] = opts.str("path")
	case "grpc":
		obj["net"] = "grpc"
		obj["path"] = m.sub("grpc-opts").str("grpc-service-name")
	case "h2":
		opts := m.sub("h2-opts")
		obj["net"] = "h2"
		obj["host"] = opts.first("host")
		obj["path"] = opts.str("path")
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return ""
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(b)
}

func vlessURI(m shareMap) string {
	q := url.Values{}
	setQ(q, "encryption", m.str("encryption"))
	if q.Get("encryption") == "" {
		q.Set("encryption", "none")
	}
	setQ(q, "flow", m.str("flow"))
	reality := m.sub("reality-opts")
	switch {
	case reality.str("public-key") != "":
		q.Set("security", "reality")
		q.Set("pbk", reality.str("public-key"))
		setQ(q, "sid", reality.str("short-id"))
	case m.boolean("tls"):
		q.Set("security", "tls")
	default:
		q.Set("security", "none")
	}
	setQ(q, "sni", m.str("servername"))
	setQ(q, "fp", m.str("client-fingerprint"))
	if alpn := m.strs("alpn"); len(alpn) > 0 {
		q.Set("alpn", strings.Join(alpn, ","))
	}
	if m.boolean("skip-cert-verify") {
		q.Set("allowInsecure", "1")
	}
	switch m.str("network") {
	case "", "tcp":
		q.Set("type", "tcp")
	case "ws":
		opts := m.sub("ws-opts")
		q.Set("type", "ws")
		setQ(q, "host", opts.sub("headers").str("Host"))
		setQ(q, "path", opts.str("path"))
	case "grpc":
		q.Set("type", "grpc")
		setQ(q, "serviceName", m.sub("grpc-opts").str("grpc-service-name"))
	case "xhttp":
		opts := m.sub("xhttp-opts")
		q.Set("type", "xhttp")
		setQ(q, "host", opts.str("host"))
		setQ(q, "path", opts.str("path"))
		setQ(q, "mode", opts.str("mode"))
	}
	return buildShareURL("vless", url.User(m.str("uuid")), m.hostPort(), q, m.str("name"))
}

func trojanURI(m shareMap) string {
	q := url.Values{}
	setQ(q, "sni", m.str("sni"))
	setQ(q, "fp", m.str("client-fingerprint"))
	if alpn := m.strs("alpn"); len(alpn) > 0 {
		q.Set("alpn", strings.Join(alpn, ","))
	}
	if m.boolean("skip-cert-verify") {
		q.Set("allowInsecure", "1")
	}
	switch m.str("network") {
	case "ws":
		opts := m.sub("ws-opts")
		q.Set("type", "ws")
		setQ(q, "host", opts.sub("headers").str("Host"))
		setQ(q, "path", opts.str("path"))
	case "grpc":
		q.Set("type", "grpc")
		setQ(q, "serviceName", m.sub("grpc-opts").str("grpc-service-name"))
	}
	return buildShareURL("trojan", url.User(m.str("password")), m.hostPort(), q, m.str("name"))
}

func hysteriaURI(m shareMap) string {
	q := url.Values{}
	setQ(q, "peer", m.str("sni"))
	setQ(q, "obfs", m.str("obfs"))
	auth := m.str("auth-str")
	if auth == "" {
		auth = m.str("auth_str")
	}
	setQ(q, "auth", auth)
	setQ(q, "protocol", m.str("protocol"))
	setQ(q, "upmbps", m.str("up"))
	setQ(q, "downmbps", m.str("down"))
	if m.boolean("skip-cert-verify") {
		q.Set("insecure", "1")
	}
	return buildShareURL("hysteria", nil, m.hostPort(), q, m.str("name"))
}

func hysteria2URI(m shareMap) string {
	q := url.Values{}
	setQ(q, "sni", m.str("sni"))
	setQ(q, "obfs", m.str("obfs"))
	setQ(q, "obfs-password", m.str("obfs-password"))
	setQ(q, "mport", m.str("ports"))
	if alpn := m.strs("alpn"); len(alpn) > 0 {
		q.Set("alpn", strings.Join(alpn, ","))
	}
	if m.boolean("skip-cert-verify") {
		q.Set("insecure", "1")
	}
	return buildShareURL("hysteria2", url.User(m.str("password")), m.hostPort(), q, m.str("name"))
}

func tuicURI(m shareMap) string {
	q := url.Values{}
	setQ(q, "sni", m.str("sni"))
	setQ(q, "congestion_control", m.str("congestion-controller"))
	setQ(q, "udp_relay_mode", m.str("udp-relay-mode"))
	if alpn := m.strs("alpn"); len(alpn) > 0 {
		q.Set("alpn", strings.Join(alpn, ","))
	}
	if m.boolean("skip-cert-verify") {
		q.Set("allow_insecure", "1")
	}
	return buildShareURL("tuic", url.UserPassword(m.str("uuid"), m.str("password")), m.hostPort(), q, m.str("name"))
}

func anytlsURI(m shareMap) string {
	q := url.Values{}
	setQ(q, "sni", m.str("sni"))
	setQ(q, "fp", m.str("client-fingerprint"))
	if alpn := m.strs("alpn"); len(alpn) > 0 {
		q.Set("alpn", strings.Join(alpn, ","))
	}
	if m.boolean("skip-cert-verify") {
		q.Set("insecure", "1")
	}
	return buildShareURL("anytls", url.User(m.str("password")), m.hostPort(), q, m.str("name"))
}

func socksHTTPURI(m shareMap) string {
	scheme := strings.ToLower(m.str("type"))
	if scheme == "http" && m.boolean("tls") {
		scheme = "https"
	}
	var user *url.Userinfo
	if u := m.str("username"); u != "" || m.str("password") != "" {
		user = url.UserPassword(u, m.str("password"))
	}
	return buildShareURL(scheme, user, m.hostPort(), nil, m.str("name"))
}

func wireguardURI(m shareMap) string {
	q := url.Values{}
	setQ(q, "publickey", m.str("public-key"))
	setQ(q, "address", m.str("ip"))
	setQ(q, "mtu", m.str("mtu"))
	return buildShareURL("wireguard", url.User(m.str("private-key")), m.hostPort(), q, m.str("name"))
}
