package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/brand"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

func TestHomeToolboxStripAndToolboxPage(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	tt := ui.NewTester(u.view, 1120, 760)
	defer tt.Close()
	tt.Advance(400 * time.Millisecond)

	// Home template displays the 12-module Toolbox dock.
	if !tt.HasText("工具箱") {
		t.Fatalf("expected Toolbox dock on Home page, texts: %q", tt.Texts())
	}
	u.toolbox.homeOpen.Set(true)
	tt.Advance(200 * time.Millisecond)
	for _, tool := range toolbox.Catalog {
		if !tt.HasText(tool.Zh) {
			t.Errorf("Home expanded Toolbox missing %q (%s)", tool.Zh, tool.ID)
		}
	}

	// Switching to the dedicated Toolbox page renders all 12 modules cleanly.
	u.openToolbox(toolbox.ToolAgeTool, false)
	tt.Advance(300 * time.Millisecond)
	if u.page.Peek() != "toolbox" {
		t.Fatalf("page = %q, want toolbox", u.page.Peek())
	}
	if !tt.HasText("生成 X25519 密钥对") {
		t.Errorf("Age tool controls missing on Toolbox page")
	}
	noUntracked(t, tt)
}

func TestDrawerCardViewRendersCleanly(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings.NodeCardView = true })
	tt := ui.NewTester(u.view, 1060, 760)
	defer tt.Close()
	tt.Advance(200 * time.Millisecond)

	u.openDrawer(routes.Default)
	tt.Advance(400 * time.Millisecond)
	if !tt.HasText("卡片视图") {
		t.Errorf("expected Card view toggle in drawer, texts: %q", tt.Texts())
	}
	if len(u.snap.Peek().Nodes) > 0 {
		first := u.snap.Peek().Nodes[0].Display
		if !tt.HasText(first) {
			t.Errorf("expected card for node %q to render", first)
		}
	}
	noUntracked(t, tt)
}

func TestSettingsAboutShowsFishLineGitHub(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	u.set.section.Set("about")
	tt := ui.NewTester(u.settingsView, 760, 720)
	defer tt.Close()
	tt.Advance(300 * time.Millisecond)

	for _, want := range []string{brand.Name, brand.RepoURL, "21stware/bowel", "Bettbox"} {
		joined := strings.Join(tt.Texts(), "\n")
		if !strings.Contains(joined, want) {
			t.Errorf("About section missing %q", want)
		}
	}
	noUntracked(t, tt)
}

func TestTraceTargetAndRuleMatching(t *testing.T) {
	if got := normalizeTraceTarget("https://API.OpenAI.com:443/v1/models"); got != "api.openai.com" {
		t.Fatalf("normalizeTraceTarget = %q, want api.openai.com", got)
	}
	if !matchSimpleRule("domain-suffix", "openai.com", "api.openai.com", "") {
		t.Fatal("expected domain-suffix match for api.openai.com")
	}
	if matchSimpleRule("domain", "openai.com", "api.openai.com", "") {
		t.Fatal("exact domain should not match subdomain")
	}
	if !matchSimpleRule("domain-keyword", "google", "www.gstatic-google.com", "") {
		t.Fatal("expected domain-keyword match")
	}
	if !matchSimpleRule("ip-cidr", "10.0.0.0/8", "", "10.24.5.1") {
		t.Fatal("expected ip-cidr match")
	}
}

func TestFishLineAndroidTabBarEdgeToEdge(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	cases := []struct {
		name           string
		w, h           float32
		top, bot, side float32
	}{
		{"compact-gesture", 320, 640, 28, 20, 0},
		{"standard-gesture", 360, 800, 32, 24, 0},
		{"flagship-3button", 412, 915, 36, 48, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := snapUI()
			u.page.Set("home")
			tt := ui.NewTester(u.view, tc.w, tc.h)
			defer tt.Close()
			tt.SetInsets(tc.top, tc.side, tc.bot, tc.side)
			phoneSettle(tt)

			// Verify all 5 mobile tabs are visible and cleanly within horizontal bounds.
			var prevRight float32 = -1
			for _, label := range []string{"主控", "活动", "提供商", "工具箱", "设置"} {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("missing mobile bottom tab %q in %q", label, tt.Texts())
				}
				if r.X < -1 || r.X+r.W > tc.w+1 {
					t.Errorf("tab %q rect %v overflows width %v", label, r, tc.w)
				}
				if prevRight >= 0 && r.X < prevRight-1 {
					t.Errorf("tab %q overlaps previous tab (x=%v < prevRight=%v)", label, r.X, prevRight)
				}
				prevRight = r.X + r.W
			}

			// Switch to Settings tab and verify bottom bar background fills seamlessly
			// down to the very bottom pixel behind Android's gesture / 3-button inset.
			u.page.Set("settings")
			phoneSettle(tt)
			img := tt.Image()
			b := img.Bounds()
			barPx := img.RGBAAt(b.Dx()/2, int(float32(b.Dy())-(tc.bot+12)*float32(b.Dy())/tc.h))
			edgeLeft := img.RGBAAt(4, b.Dy()-2)
			edgeMid := img.RGBAAt(b.Dx()/2, b.Dy()-2)
			edgeRight := img.RGBAAt(b.Dx()-5, b.Dy()-2)
			if edgeLeft != barPx || edgeMid != barPx || edgeRight != barPx {
				t.Errorf("bottom inset band did not extend tab bar color %v: left=%v mid=%v right=%v", barPx, edgeLeft, edgeMid, edgeRight)
			}
			if dir := os.Getenv("FISHLINE_DUMP_SHOTS"); dir != "" && tc.name == "standard-gesture" {
				if f, err := os.Create(filepath.Join(dir, "mobile_settings.png")); err == nil {
					_ = png.Encode(f, img)
					_ = f.Close()
				}
			}
			noUntracked(t, tt)
		})
	}
}

func TestFishLineMobileToolboxBentoAndWorkbench(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	tt := ui.NewTester(u.view, 390, 844)
	defer tt.Close()
	tt.SetInsets(32, 0, 24, 0)
	phoneSettle(tt)

	if err := tt.Click("工具箱"); err != nil {
		t.Fatalf("click 工具箱 tab: %v", err)
	}
	phoneSettle(tt)
	if u.page.Peek() != "toolbox" {
		t.Fatalf("page = %q, want toolbox", u.page.Peek())
	}
	for _, tool := range toolbox.Catalog {
		if !tt.HasText(tool.Zh) {
			t.Errorf("mobile Toolbox missing %q (%s)", tool.Zh, tool.ID)
		}
	}
	if dir := os.Getenv("FISHLINE_DUMP_SHOTS"); dir != "" {
		if f, err := os.Create(filepath.Join(dir, "mobile_toolbox.png")); err == nil {
			_ = png.Encode(f, tt.Image())
			_ = f.Close()
		}
		u.editSnap(func(s *Snapshot) { s.Settings.Skin = "fish-ocean" })
		phoneSettle(tt)
		if f, err := os.Create(filepath.Join(dir, "mobile_toolbox_ocean.png")); err == nil {
			_ = png.Encode(f, tt.Image())
			_ = f.Close()
		}
		u.editSnap(func(s *Snapshot) { s.Settings.Skin = "paper" })
		phoneSettle(tt)
	}

	// Tap Age Crypto tile -> pushes dedicated mobile workbench /toolbox/ageTool.
	u.openToolbox(toolbox.ToolAgeTool, false)
	phoneSettle(tt)
	if got := u.phone.router.Path(); got != "/toolbox/ageTool" {
		t.Fatalf("router path = %q, want /toolbox/ageTool", got)
	}
	if !tt.HasText("运行检测") || !tt.HasText("生成密钥") {
		t.Errorf("mobile Age workbench missing expected controls, texts: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

func TestFishLineBundled27SkinsNoGallery(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	if len(settings.BuiltinSkins) != 27 {
		t.Fatalf("BuiltinSkins len = %d, want 27", len(settings.BuiltinSkins))
	}
	for _, want := range []string{"paper", "fish-ocean", "aurora", "shanshui", "iron-man", "christmas", "warm-clay"} {
		if !slices.Contains(settings.BuiltinSkins, want) {
			t.Errorf("BuiltinSkins missing %q", want)
		}
		if k := skinByID(want); k == nil || k.id != want {
			t.Errorf("skinByID(%q) failed to load built-in pack", want)
		}
	}

	u := fixtureUI()
	u.set.section.Set("look")
	tt := ui.NewTester(u.settingsView, 760, 720)
	defer tt.Close()
	tt.Advance(300 * time.Millisecond)

	if tt.HasText("皮肤库") {
		t.Errorf("expected 皮肤库 tab to be removed, found in texts: %q", tt.Texts())
	}
	if !tt.HasText("我的皮肤") || !tt.HasText("深海游鱼") || !tt.HasText("极光") {
		t.Errorf("expected 我的皮肤 with bundled 深海游鱼 & 极光, texts: %q", tt.Texts())
	}
	noUntracked(t, tt)
}
