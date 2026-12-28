package brand

import (
	"strings"
	"testing"
)

func TestBrandInvariants(t *testing.T) {
	if Name == "" || Slug == "" || AppID == "" || URLScheme == "" {
		t.Fatal("brand identity fields must be non-empty")
	}
	if !strings.HasPrefix(CoreBinNameDarwin, AppID+".") || !strings.Contains(CoreBinNameDarwin, ".") {
		t.Fatalf("macOS core helper %q must contain dots and share AppID prefix", CoreBinNameDarwin)
	}
	if !IsLinkScheme("fish") || !IsLinkScheme("FISH") || IsLinkScheme("http") {
		t.Fatal("IsLinkScheme case-insensitive check failed")
	}
	if got := TunTaskName("S-1-5-21"); got != "fish-tun-S-1-5-21" {
		t.Fatalf("TunTaskName = %q", got)
	}
	if !strings.Contains(UpstreamURL, UpstreamRepo) {
		t.Fatalf("UpstreamURL %q does not reference %q", UpstreamURL, UpstreamRepo)
	}
	if !strings.Contains(LicenseNotice, "Willingforce LLC") {
		t.Fatalf("PolyForm required notice missing: %q", LicenseNotice)
	}
}
