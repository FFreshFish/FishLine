package brand

import (
	"slices"
	"strings"
	"testing"
)

func TestBrandInvariants(t *testing.T) {
	if Name != "FishLine" || Slug != "fishline" || AppID != "dev.fishline.app" || URLScheme != "fishline" {
		t.Fatalf("unexpected FishLine brand identity: %s / %s / %s / %s", Name, Slug, AppID, URLScheme)
	}
	if !strings.HasPrefix(CoreBinNameDarwin, AppID+".") || !strings.Contains(CoreBinNameDarwin, ".") {
		t.Fatalf("macOS core helper %q must contain dots and share AppID prefix", CoreBinNameDarwin)
	}
	if !IsLinkScheme("fishline") || !IsLinkScheme("FISHLINE") || IsLinkScheme("http") {
		t.Fatal("IsLinkScheme case-insensitive check failed")
	}
	if got := TunTaskName("S-1-5-21"); got != "fishline-tun-S-1-5-21" {
		t.Fatalf("TunTaskName = %q", got)
	}
	if DefaultTestURL != "https://www.gstatic.com/generate_204" || !slices.Contains(PresetTestURLs, DefaultTestURL) {
		t.Fatalf("DefaultTestURL %q must match Bettbox and appear in PresetTestURLs", DefaultTestURL)
	}
	if !strings.Contains(UpstreamURL, UpstreamRepo) || !strings.Contains(ReferenceURL, ReferenceRepo) {
		t.Fatal("upstream/reference URLs mismatch")
	}
	if !strings.Contains(LicenseNotice, "Willingforce LLC") {
		t.Fatalf("PolyForm required notice missing: %q", LicenseNotice)
	}
}
