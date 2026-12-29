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

func dumpShotIfSet(tt *ui.Tester, name string) {
	dir := os.Getenv("FISHLINE_DUMP_SHOTS")
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	if f, err := os.Create(filepath.Join(dir, name)); err == nil {
		_ = png.Encode(f, tt.Image())
		_ = f.Close()
	}
}

func TestFishLineHomeLiveIPDetectCard(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	sampleIP := toolbox.IPLookupResult{
		IP:         "120.85.171.117",
		Country:    "CN",
		Region:     "Guangdong",
		City:       "Guangzhou",
		ASN:        "AS4134",
		Org:        "China Telecom",
		RiskLevel:  "Low (Residential / ISP)",
		RiskReason: "ISP or enterprise network",
		RTTMs:      38,
	}

	// 1. Desktop Home Network Detection card
	u := fixtureUI()
	u.ipDetect.applyResult(sampleIP)
	tt := ui.NewTester(u.view, 1180, 760)
	defer tt.Close()
	phoneSettle(tt)

	if !tt.HasText("网络检测") || !tt.HasText("120.85.171.117") {
		t.Fatalf("desktop Home missing live IP detection card: %q", tt.Texts())
	}
	dumpShotIfSet(tt, "desktop_home_ip.png")

	// Privacy mask toggles cleanly to dots
	u.ipDetect.masked.Set(true)
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("•••.•••.•••.•••") {
		t.Errorf("privacy mask did not hide IP on desktop Home")
	}
	u.ipDetect.masked.Set(false)
	tt.Advance(100 * time.Millisecond)
	noUntracked(t, tt)

	// 2. Mobile Home Network Detection bar (standard 390x844 phone)
	mu := fixtureUI()
	mu.ipDetect.applyResult(sampleIP)
	mtt := ui.NewTester(mu.view, 390, 844)
	defer mtt.Close()
	mtt.SetInsets(32, 0, 24, 0)
	phoneSettle(mtt)

	if !mtt.HasText("网络检测") || !mtt.HasText("120.85.171.117") {
		t.Fatalf("mobile Home missing live IP detection bar: %q", mtt.Texts())
	}
	dumpShotIfSet(mtt, "mobile_home_ip.png")
	noUntracked(t, mtt)
}

func TestFishLineBettboxToolboxPagesAndCharts(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	u := fixtureUI()
	tt := ui.NewTester(u.view, 1180, 760)
	defer tt.Close()
	u.page.Set("toolbox")
	u.toolbox.openTool.Set("")
	phoneSettle(tt)

	// 1. Bettbox Bento Grid landing shows all 12 tools + layout editor
	for _, tool := range toolbox.Catalog {
		if !tt.HasText(tool.Zh) {
			t.Errorf("desktop Bento Grid missing %q", tool.Zh)
		}
	}
	if !tt.HasText("编辑布局") {
		t.Errorf("desktop Bento Grid missing 编辑布局 button")
	}
	dumpShotIfSet(tt, "desktop_toolbox_bento.png")

	// 2. Speed Test page (Screenshot 2): semicircular gauge + 3-phase bar + 2x2 tiles + info card
	u.openToolbox(toolbox.ToolSpeedTest, false)
	phoneSettle(tt)
	for _, want := range []string{"网速测试", "开始测速", "下载", "上传", "延迟", "抖动", "出站节点", "路由规则", "测速服务器"} {
		if !tt.HasText(want) {
			t.Errorf("Speed Test page missing %q, texts: %q", want, tt.Texts())
		}
	}
	dumpShotIfSet(tt, "desktop_speedtest_ready.png")

	// Populate live speed metrics to verify active gauge arc rendering
	u.toolbox.speedPhase.Set("done")
	u.toolbox.speedLiveMbps.Set(248.6)
	u.toolbox.speedDownMbps.Set(248.6)
	u.toolbox.speedUpMbps.Set(92.4)
	u.toolbox.speedLatencyMs.Set(24.5)
	u.toolbox.speedJitterMs.Set(2.1)
	phoneSettle(tt)
	dumpShotIfSet(tt, "desktop_speedtest_live.png")

	// 3. Traceroute page (Screenshot 3): pill input + 3-segment mode + empty card + ICMP note
	u.openToolbox(toolbox.ToolTraceroute, false)
	phoneSettle(tt)
	for _, want := range []string{"路由追踪", "快速", "标准", "持续", "追踪结果", "输入目标后开始追踪"} {
		if !tt.HasText(want) {
			t.Errorf("Traceroute page missing %q, texts: %q", want, tt.Texts())
		}
	}
	dumpShotIfSet(tt, "desktop_traceroute.png")

	// 4. Traffic Stats page: Bettbox Donut Ring Chart + KPI tiles
	u.tick.Update(func(tk *Tick) {
		tk.Down = 3_800_000
		tk.Up = 620_000
		tk.TodayDown = 1_450_000_000
		tk.TodayUp = 380_000_000
		tk.Active = 24
	})
	u.openToolbox(toolbox.ToolTrafficStats, false)
	phoneSettle(tt)
	for _, want := range []string{"流量统计", "上传", "下载", "实时下载", "实时上传", "活跃连接"} {
		if !tt.HasText(want) {
			t.Errorf("Traffic Stats page missing %q, texts: %q", want, tt.Texts())
		}
	}
	dumpShotIfSet(tt, "desktop_traffic_donut.png")

	// 5. Mobile Speed Test & Traceroute pages
	mu := fixtureUI()
	mtt := ui.NewTester(mu.view, 390, 844)
	defer mtt.Close()
	mtt.SetInsets(32, 0, 24, 0)
	phoneSettle(mtt)
	mu.openToolbox(toolbox.ToolSpeedTest, false)
	phoneSettle(mtt)
	if !mtt.HasText("开始测速") || !mtt.HasText("出站节点") {
		t.Errorf("mobile Speed Test missing expected widgets: %q", mtt.Texts())
	}
	dumpShotIfSet(mtt, "mobile_speedtest.png")

	// Mobile connecting scanner animation & live download needle states
	mu.toolbox.busy.Set(true)
	mu.toolbox.speedPhase.Set("connecting")
	mu.toolbox.speedSpin.Set(0.45)
	phoneSettle(mtt)
	dumpShotIfSet(mtt, "mobile_speedtest_connecting.png")

	mu.toolbox.busy.Set(false)
	mu.toolbox.speedPhase.Set("done")
	mu.toolbox.speedServerName.Set("CN · SHA · Apple")
	mu.toolbox.speedServerFlag.Set("CN")
	mu.toolbox.speedLiveMbps.Set(248.6)
	mu.toolbox.speedDownMbps.Set(248.6)
	mu.toolbox.speedUpMbps.Set(92.4)
	mu.toolbox.speedLatencyMs.Set(18.4)
	mu.toolbox.speedJitterMs.Set(1.6)
	phoneSettle(mtt)
	dumpShotIfSet(mtt, "mobile_speedtest_live.png")

	mu.phoneBack()
	phoneSettle(mtt)
	mu.openToolbox(toolbox.ToolTraceroute, false)
	phoneSettle(mtt)
	if !mtt.HasText("追踪结果") || !mtt.HasText("标准") {
		t.Errorf("mobile Traceroute missing expected widgets: %q", mtt.Texts())
	}
	dumpShotIfSet(mtt, "mobile_traceroute.png")

	noUntracked(t, tt)
	noUntracked(t, mtt)
}

func TestFishLineSilkyTabAndSettingsTransitions(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	// Desktop tab glide across all 5 pages
	u := fixtureUI()
	tt := ui.NewTester(u.view, 1180, 760)
	defer tt.Close()
	phoneSettle(tt)

	for _, pg := range []string{"activity", "providers", "routes", "toolbox", "home"} {
		u.page.Set(pg)
		// Step mid-animation frames to ensure zero panics or untracked reads during glide
		for range 8 {
			tt.Frame()
			tt.Advance(24 * time.Millisecond)
		}
		phoneSettle(tt)
		if u.page.Peek() != pg {
			t.Fatalf("desktop page = %q, want %q", u.page.Peek(), pg)
		}
	}
	noUntracked(t, tt)

	// Desktop settings section glide across General -> Look -> TUN -> About
	su := fixtureUI()
	stt := ui.NewTester(su.settingsView, 780, 680)
	defer stt.Close()
	phoneSettle(stt)
	for _, sec := range []string{"look", "tun", "dns", "about", "general"} {
		su.set.section.Set(sec)
		for range 8 {
			stt.Frame()
			stt.Advance(24 * time.Millisecond)
		}
		phoneSettle(stt)
	}
	noUntracked(t, stt)

	// Mobile bottom tab directional glide across all 5 tabs
	mu := fixtureUI()
	mtt := ui.NewTester(mu.view, 390, 844)
	defer mtt.Close()
	mtt.SetInsets(32, 0, 24, 0)
	phoneSettle(mtt)
	for _, pg := range []string{"activity", "providers", "toolbox", "settings", "home"} {
		mu.page.Set(pg)
		for range 8 {
			mtt.Frame()
			mtt.Advance(24 * time.Millisecond)
		}
		phoneSettle(mtt)
		if mu.page.Peek() != pg {
			t.Fatalf("mobile page = %q, want %q", mu.page.Peek(), pg)
		}
	}
	noUntracked(t, mtt)
}

func TestFishLineSkinMenusAndExpandables(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")
	prevSkinMenus := forceSkinMenus
	forceSkinMenus = true
	defer func() { forceSkinMenus = prevSkinMenus }()

	u := fixtureUI()
	u.editSnap(func(s *Snapshot) { s.Settings.Skin = "fish-ocean" })
	tt := ui.NewTester(u.view, 1180, 760)
	defer tt.Close()
	phoneSettle(tt)

	// 1. Providers page: GPU skin-themed 测速 & 更多 menus in fish-ocean skin
	u.page.Set("providers")
	phoneSettle(tt)

	if err := tt.Click("测速"); err != nil {
		t.Fatalf("click providers test menu: %v", err)
	}
	for range 12 {
		tt.Frame()
		tt.Advance(24 * time.Millisecond)
	}
	if !tt.HasText("检测连通性") {
		t.Fatalf("expected GPU skin menu item 检测连通性, texts: %q", tt.Texts())
	}
	dumpShotIfSet(tt, "desktop_menu_prov_test_ocean.png")

	tt.Key(0, ui.KeyEscape)
	phoneSettle(tt)

	if err := tt.Click("更多"); err != nil {
		t.Fatalf("click providers more menu: %v", err)
	}
	for range 12 {
		tt.Frame()
		tt.Advance(24 * time.Millisecond)
	}
	if !tt.HasText("重命名") || !tt.HasText("删除") {
		t.Fatalf("expected GPU skin more menu items 重命名 & 删除, texts: %q", tt.Texts())
	}
	dumpShotIfSet(tt, "desktop_menu_prov_more_ocean.png")
	tt.Key(0, ui.KeyEscape)
	phoneSettle(tt)

	// 2. Routes page: select AI 服务 (has nodes + ＋ 筛选 + 测速 + 更多),
	// verify ＋ 筛选 -> 地区 nested skin submenu + 出口/规则 matched underline glide.
	u.page.Set("routes")
	phoneSettle(tt)
	if err := tt.Click("AI 服务"); err != nil {
		t.Fatalf("select AI 服务 route group: %v", err)
	}
	phoneSettle(tt)
	if err := tt.Click("＋ 筛选"); err != nil {
		t.Fatalf("click routes + filter menu: %v", err)
	}
	for range 12 {
		tt.Frame()
		tt.Advance(24 * time.Millisecond)
	}
	if !tt.HasText("地区") {
		t.Fatalf("expected + filter skin menu item 地区, texts: %q", tt.Texts())
	}
	// Open nested 地区 submenu so visual shot verifies cascaded submenu styling too
	_ = tt.Hover("地区")
	for range 14 {
		tt.Frame()
		tt.Advance(30 * time.Millisecond)
	}
	if !tt.HasText("全部地区") {
		_ = tt.Click("地区")
		for range 12 {
			tt.Frame()
			tt.Advance(24 * time.Millisecond)
		}
	}
	dumpShotIfSet(tt, "desktop_menu_routes_filter_ocean.png")
	tt.Key(0, ui.KeyEscape)
	phoneSettle(tt)

	// Verify 出口 <-> 规则 tab glide and expandRevealMotion
	if err := tt.Click("规则"); err != nil {
		t.Fatalf("click rules sub-tab: %v", err)
	}
	for range 10 {
		tt.Frame()
		tt.Advance(24 * time.Millisecond)
	}
	if err := tt.Click("出口"); err != nil {
		t.Fatalf("click exit sub-tab: %v", err)
	}
	phoneSettle(tt)

	// 3. Home page: smooth expandable 工具箱 grid fold on desktop board
	u.page.Set("home")
	phoneSettle(tt)
	if err := tt.Click("展开工具箱"); err != nil {
		t.Fatalf("click expand toolbox: %v", err)
	}
	for range 10 {
		tt.Frame()
		tt.Advance(24 * time.Millisecond)
	}
	if !u.toolbox.homeOpen.Peek() {
		t.Fatalf("home toolbox fold did not open")
	}
	if err := tt.Click("展开工具箱"); err != nil {
		t.Fatalf("collapse toolbox: %v", err)
	}
	phoneSettle(tt)

	noUntracked(t, tt)
}

func TestFishLineBettboxIPDetailsAndDisclaimer(t *testing.T) {
	defer i18n.Set("zh")
	i18n.Set("zh")

	no := false
	sample := toolbox.IPLookupResult{
		IP:          "120.85.171.117",
		Country:     "CN",
		CountryName: "China",
		Region:      "Guangdong",
		City:        "Guangzhou",
		ASN:         "AS17622",
		Org:         "China Unicom",
		Source:      "Scamalytics",
		FraudScore:  0,
		ScoreKnown:  true,
		RiskLevel:   "Low",
		RiskReason:  "Fraud Score 0/100 (low)",
		NativeIP:    true,
		Datacenter:  []toolbox.IPRiskCheck{{Group: "datacenter", Name: "Datacenter", Hit: &no}},
		Blacklists: []toolbox.IPRiskCheck{
			{Group: "blacklist", Name: "Firehol", Hit: &no},
			{Group: "blacklist", Name: "IP2ProxyLite", Hit: &no},
			{Group: "blacklist", Name: "IPsum", Hit: &no},
			{Group: "blacklist", Name: "Spamhaus", Hit: &no},
			{Group: "blacklist", Name: "X4Bnet Spambot", Hit: &no},
		},
		ProxyTypes: []toolbox.IPRiskCheck{
			{Group: "proxy", Name: "Anonymizing VPN", Hit: &no},
			{Group: "proxy", Name: "Tor Exit Node", Hit: &no},
			{Group: "proxy", Name: "Server", Hit: &no},
			{Group: "proxy", Name: "Public Proxy", Hit: &no},
			{Group: "proxy", Name: "Web Proxy", Hit: &no},
			{Group: "proxy", Name: "Search Engine Robot", Hit: &no},
		},
		RTTMs: 36,
	}

	// 1. Desktop Bettbox IP Details (Scamalytics)
	u := fixtureUI()
	u.toolbox.ipRes.Set(&sample)
	u.ipDetect.applyResult(sample)
	u.openToolbox(toolbox.ToolIPLookup, false)

	tt := ui.NewTester(u.view, 1120, 820)
	defer tt.Close()
	phoneSettle(tt)

	for _, want := range []string{
		"120.85.171.117", "风控评分", "0 / 100",
		"机房或代理", "优质原生 IP",
		"黑名单标记", "Firehol", "IP2ProxyLite", "IPsum", "Spamhaus", "X4Bnet Spambot",
		"代理类型", "匿名 VPN", "Tor 出口节点", "服务器", "公共代理", "Web 代理", "搜索引擎爬虫",
		"国家 / 地区", "China", "省份 / 城市", "Guangdong · Guangzhou",
		"归属 / ASN", "AS17622", "运营商", "China Unicom",
		"数据来源 Scamalytics",
	} {
		if !tt.HasText(want) {
			t.Fatalf("desktop IP detail missing %q; texts=%q", want, tt.Texts())
		}
	}
	dumpShotIfSet(tt, "desktop_ip_detail_scamalytics.png")
	noUntracked(t, tt)

	// 2. Desktop Settings: 免责声明 directly below 关于 with exact verbatim text
	su := fixtureUI()
	su.set.section.Set("disclaimer")
	stt := ui.NewTester(su.settingsView, 820, 680)
	defer stt.Close()
	phoneSettle(stt)

	for _, want := range []string{"关于", "免责声明", "开源免费软件免责声明", brand.DisclaimerZH, "不同意并退出"} {
		if !stt.HasText(want) {
			t.Fatalf("settings disclaimer view missing %q; texts=%q", want, stt.Texts())
		}
	}
	dumpShotIfSet(stt, "desktop_settings_disclaimer.png")
	noUntracked(t, stt)

	// 3. Changelog: 0.1.6 down to 0.1.0 only, zero legacy 0.5.x bowel entries
	cu := fixtureUI()
	entries := parseChangelog(changelogText)
	if len(entries) < 7 {
		t.Fatalf("expected 7 FishLine changelog versions (0.1.6..0.1.0), got %d", len(entries))
	}
	for _, wantVer := range []string{"0.1.6", "0.1.5", "0.1.4", "0.1.3", "0.1.2", "0.1.1", "0.1.0"} {
		found := false
		for _, e := range entries {
			if e.Version == wantVer {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("CHANGELOG.md missing FishLine version %s", wantVer)
		}
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Version, "0.5.") {
			t.Fatalf("CHANGELOG.md still contains legacy bowel version %s", e.Version)
		}
	}
	ctt := ui.NewTester(cu.changelogView, 560, 720)
	defer ctt.Close()
	phoneSettle(ctt)
	if !ctt.HasText("0.1.6") || ctt.HasText("0.5.3") {
		t.Fatalf("changelog window texts mismatch: %q", ctt.Texts())
	}
	dumpShotIfSet(ctt, "desktop_changelog_015.png")
	noUntracked(t, ctt)
}
