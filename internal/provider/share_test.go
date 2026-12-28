package provider

import (
	"strings"
	"testing"
)

func TestExportNodeYAMLAndURI(t *testing.T) {
	yamlCfg := []byte(`
proxies:
  - name: "HK-VLESS"
    type: vless
    server: hk.example.com
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    tls: true
    servername: hk.example.com
    network: ws
    ws-opts:
      path: /ws
    dialer-proxy: should-strip
  - name: "JP-HY2"
    type: hysteria2
    server: jp.example.com
    port: 8443
    password: secret
    sni: jp.example.com
`)
	got, ok := ExportNodeFromBytes(yamlCfg, "HK-VLESS")
	if !ok {
		t.Fatal("HK-VLESS not found")
	}
	if !strings.HasPrefix(got.URI, "vless://11111111-2222-3333-4444-555555555555@hk.example.com:443?") || !strings.HasSuffix(got.URI, "#HK-VLESS") {
		t.Fatalf("unexpected vless URI: %q", got.URI)
	}
	if strings.Contains(got.YAML, "dialer-proxy") || !strings.HasPrefix(got.YAML, "name: HK-VLESS") {
		t.Fatalf("unexpected YAML:\n%s", got.YAML)
	}

	hy2, ok := ExportNodeFromBytes(yamlCfg, "JP-HY2")
	if !ok || !strings.HasPrefix(hy2.URI, "hysteria2://secret@jp.example.com:8443?") {
		t.Fatalf("unexpected hy2 export: %+v", hy2)
	}
}
