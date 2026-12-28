package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/brand"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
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
