package main

import (
	"context"
	"maps"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

// toolboxUI holds interactive state for FishLine's 12 Bettbox-identical toolbox
// modules, bento grid layout customization, live speed gauge telemetry, and
// structured results across Desktop, Tablet, and Mobile.
type toolboxUI struct {
	active   *ui.Signal[toolbox.ToolID]
	openTool *ui.Signal[toolbox.ToolID] // "" = Desktop Bento Grid, non-empty = dedicated tool view
	homeOpen *ui.Signal[bool]           // expands full 12-module grid on Home template

	editLayout *ui.Signal[bool]
	tileSizes  *ui.Signal[map[toolbox.ToolID]string] // "small", "wide", "tall"

	target    *ui.Signal[string]
	secondary *ui.Signal[string]
	option    *ui.Signal[string]
	payload   *ui.Signal[string]
	useProxy  *ui.Signal[bool]
	reverse   *ui.Signal[bool]
	busy      *ui.Signal[bool]
	output    *ui.Signal[string]
	errMsg    *ui.Signal[string]
	lastPub   *ui.Signal[string]
	lastSec   *ui.Signal[string]

	// Speed Test live telemetry & history
	speedServerID    *ui.Signal[string]
	speedServerName  *ui.Signal[string]
	speedServerFlag  *ui.Signal[string]
	speedPhase       *ui.Signal[string]
	speedSpin        *ui.Signal[float32]
	speedLiveMbps    *ui.Signal[float64]
	speedDownMbps    *ui.Signal[float64]
	speedUpMbps      *ui.Signal[float64]
	speedLatencyMs   *ui.Signal[float64]
	speedJitterMs    *ui.Signal[float64]
	speedHistory     *ui.Signal[[]toolbox.SpeedTestResult]
	speedHistoryOpen *ui.Signal[bool]

	// Structured results per module
	speedRes     *ui.Signal[*toolbox.SpeedTestResult]
	routeRes     *ui.Signal[*toolbox.RouteTraceResult]
	ipRes        *ui.Signal[*toolbox.IPLookupResult]
	ipDirectRes  *ui.Signal[*toolbox.IPLookupResult]
	rulesRes     *ui.Signal[[]toolbox.RuleMatch]
	dnsRes       *ui.Signal[*toolbox.DNSResult]
	natRes       *ui.Signal[*toolbox.STUNResult]
	pingRes      *ui.Signal[*toolbox.PingResult]
	traceRes     *ui.Signal[*toolbox.TracerouteResult]
	iperfRes     *ui.Signal[*toolbox.IPerfResult]
	unlockRes    *ui.Signal[[]toolbox.UnlockItem]
	trafficRes   *ui.Signal[*toolbox.TrafficSnapshot]
	mrsFilter    *ui.Signal[string]
	unlockFilter *ui.Signal[string]
	ipSource     *ui.Signal[string] // "scamalytics" | "ip-api" | "geojs" | "ipip"

	cancelMu     sync.Mutex
	cancelFn     context.CancelFunc
	runGen       atomic.Int64
	userCanceled atomic.Bool
}

func defaultTileSizes() map[toolbox.ToolID]string {
	m := make(map[toolbox.ToolID]string, len(toolbox.Catalog))
	for _, t := range toolbox.Catalog {
		m[t.ID] = "small"
	}
	// Bettbox Bento proportions tuned to form a 100% flush 4x4 grid on Desktop
	// (2+2+1+1+1+1 + 1+1+1+1 + 2+2 = 16) and a 100% flush 2-column grid on Mobile.
	m[toolbox.ToolSpeedTest] = "wide"
	m[toolbox.ToolRouteTrace] = "tall"
	m[toolbox.ToolMediaUnlock] = "wide"
	m[toolbox.ToolTrafficStats] = "wide"
	return m
}

func newToolboxUI() toolboxUI {
	return toolboxUI{
		active:           ui.NewSignal(toolbox.ToolSpeedTest),
		openTool:         ui.NewSignal(toolbox.ToolID("")),
		homeOpen:         ui.NewSignal(false),
		editLayout:       ui.NewSignal(false),
		tileSizes:        ui.NewSignalFunc(defaultTileSizes(), maps.Equal),
		target:           ui.NewSignal(toolbox.DefaultSpeedTestURL),
		secondary:        ui.NewSignal(""),
		option:           ui.NewSignal("A"),
		payload:          ui.NewSignal(""),
		useProxy:         ui.NewSignal(true),
		reverse:          ui.NewSignal(false),
		busy:             ui.NewSignal(false),
		output:           ui.NewSignal(""),
		errMsg:           ui.NewSignal(""),
		lastPub:          ui.NewSignal(""),
		lastSec:          ui.NewSignal(""),
		speedServerID:    ui.NewSignal(toolbox.DefaultSpeedServers[0].ID),
		speedServerName:  ui.NewSignal(toolbox.DefaultSpeedServers[0].Name),
		speedServerFlag:  ui.NewSignal(toolbox.DefaultSpeedServers[0].Country),
		speedPhase:       ui.NewSignal(""),
		speedSpin:        ui.NewSignal(float32(0)),
		speedLiveMbps:    ui.NewSignal(0.0),
		speedDownMbps:    ui.NewSignal(0.0),
		speedUpMbps:      ui.NewSignal(0.0),
		speedLatencyMs:   ui.NewSignal(0.0),
		speedJitterMs:    ui.NewSignal(0.0),
		speedHistory:     ui.NewSignalFunc([]toolbox.SpeedTestResult(nil), nil),
		speedHistoryOpen: ui.NewSignal(false),
		speedRes:         ui.NewSignal[*toolbox.SpeedTestResult](nil),
		routeRes:         ui.NewSignal[*toolbox.RouteTraceResult](nil),
		ipRes:            ui.NewSignal[*toolbox.IPLookupResult](nil),
		ipDirectRes:      ui.NewSignal[*toolbox.IPLookupResult](nil),
		rulesRes:         ui.NewSignalFunc([]toolbox.RuleMatch(nil), nil),
		dnsRes:           ui.NewSignal[*toolbox.DNSResult](nil),
		natRes:           ui.NewSignal[*toolbox.STUNResult](nil),
		pingRes:          ui.NewSignal[*toolbox.PingResult](nil),
		traceRes:         ui.NewSignal[*toolbox.TracerouteResult](nil),
		iperfRes:         ui.NewSignal[*toolbox.IPerfResult](nil),
		unlockRes:        ui.NewSignalFunc([]toolbox.UnlockItem(nil), nil),
		trafficRes:       ui.NewSignal[*toolbox.TrafficSnapshot](nil),
		mrsFilter:        ui.NewSignal("all"),
		unlockFilter:     ui.NewSignal("all"),
		ipSource:         ui.NewSignal("scamalytics"),
	}
}

func init() {
	phonePage("/toolbox", func(u *UI, p *pal, rt *ui.Route) {
		rt.Title(i18n.T("工具箱", "Toolbox"))
		u.phoneToolboxTab(p)
	})
}

func (u *UI) startToolboxRun() (int64, context.Context) {
	u.toolbox.userCanceled.Store(false)
	gen := u.toolbox.runGen.Add(1)
	ctx, cancel := context.WithCancel(context.Background())
	u.toolbox.cancelMu.Lock()
	if u.toolbox.cancelFn != nil {
		u.toolbox.cancelFn()
	}
	u.toolbox.cancelFn = cancel
	u.toolbox.cancelMu.Unlock()
	return gen, ctx
}

func (u *UI) finishToolboxRun(gen int64) {
	u.toolbox.cancelMu.Lock()
	if u.toolbox.runGen.Load() == gen {
		u.toolbox.cancelFn = nil
	}
	u.toolbox.cancelMu.Unlock()
}

func (u *UI) cancelToolbox() {
	u.toolbox.userCanceled.Store(true)
	u.toolbox.runGen.Add(1)
	u.toolbox.cancelMu.Lock()
	fn := u.toolbox.cancelFn
	u.toolbox.cancelFn = nil
	u.toolbox.cancelMu.Unlock()
	if fn != nil {
		fn()
	}
	u.toolbox.busy.Set(false)
	if u.toolbox.active.Peek() == toolbox.ToolSpeedTest {
		u.toolbox.speedPhase.Set("")
		u.toolbox.speedLiveMbps.Set(0)
	}
}

// selectToolbox prepares defaults for module id without clearing prior results
// of unrelated modules.
func (u *UI) selectToolbox(id toolbox.ToolID) {
	tb := &u.toolbox
	tb.active.Set(id)
	tb.errMsg.Set("")
	switch id {
	case toolbox.ToolSpeedTest:
		srv := toolbox.SpeedServerByID(tb.speedServerID.Peek())
		if tb.speedServerID.Peek() != "custom" {
			tb.target.Set(srv.DownloadURL)
		}
	case toolbox.ToolRouteTrace:
		if strings.TrimSpace(tb.target.Peek()) == "" || strings.HasPrefix(tb.target.Peek(), "http") {
			tb.target.Set("api.openai.com")
		}
	case toolbox.ToolIPLookup:
		// Leave empty to probe the current exit IP, or let user enter any custom IP.
		if strings.HasPrefix(strings.TrimSpace(tb.target.Peek()), "http") || strings.TrimSpace(tb.target.Peek()) == "openai" || strings.TrimSpace(tb.target.Peek()) == "www.gstatic.com" {
			tb.target.Set("")
		}
		src := tb.ipSource.Peek()
		if src == "" {
			src = "scamalytics"
			tb.ipSource.Set(src)
		}
		tb.option.Set(src)
	case toolbox.ToolMRSLookup:
		if strings.TrimSpace(tb.target.Peek()) == "" || strings.HasPrefix(tb.target.Peek(), "http") {
			tb.target.Set("openai")
		}
	case toolbox.ToolDNSQuery:
		tb.target.Set("www.gstatic.com")
		if strings.TrimSpace(tb.secondary.Peek()) == "" {
			tb.secondary.Set("223.5.5.5:53")
		}
		tb.option.Set("A")
	case toolbox.ToolNATTest:
		tb.target.Set(toolbox.DefaultSTUNServers[0])
	case toolbox.ToolLocalPing:
		tb.target.Set(u.shownSettings().TestURL)
		tb.option.Set("4")
	case toolbox.ToolTraceroute:
		tb.target.Set("")
		tb.option.Set("standard")
	case toolbox.ToolIPerf:
		tb.target.Set("")
		tb.secondary.Set("5201")
	case toolbox.ToolAgeTool:
		tb.option.Set("keygen")
		tb.secondary.Set("")
	}
}

// openToolbox navigates directly to module id's dedicated Bettbox page on both
// Desktop and Mobile, optionally launching an immediate probe.
func (u *UI) openToolbox(id toolbox.ToolID, autoRun bool) {
	u.selectToolbox(id)
	u.toolbox.homeOpen.Set(false)
	u.toolbox.openTool.Set(id)
	if u.shell == "phone" {
		u.phonePush("/toolbox/" + string(id))
	} else {
		u.page.Set("toolbox")
	}
	if autoRun {
		if id == toolbox.ToolSpeedTest {
			u.execSpeedTest()
		} else {
			u.execToolbox()
		}
	}
}

// execSpeedTest executes Bettbox's multi-phase, multi-stream speed test with
// immediate gauge scanner animation and live 100ms needle updates.
func (u *UI) execSpeedTest() {
	tb := &u.toolbox
	if tb.busy.Peek() {
		return
	}
	tb.active.Set(toolbox.ToolSpeedTest)
	tb.busy.Set(true)
	tb.errMsg.Set("")
	tb.speedPhase.Set("connecting")
	tb.speedSpin.Set(0)
	tb.speedLiveMbps.Set(0)
	tb.speedDownMbps.Set(0)
	tb.speedUpMbps.Set(0)
	tb.speedLatencyMs.Set(0)
	tb.speedJitterMs.Set(0)

	if u.app == nil {
		tb.busy.Set(false)
		tb.speedPhase.Set("")
		tb.output.Set("Preview mode: start FishLine core to run live speed tests.")
		return
	}
	sid := tb.speedServerID.Peek()
	srv := toolbox.SpeedServerByID(sid)
	if sid == "custom" {
		dl := strings.TrimSpace(tb.target.Peek())
		if dl == "" {
			dl = toolbox.DefaultSpeedTestURL
		}
		srv = toolbox.SpeedServer{
			ID:          "custom",
			Name:        i18n.T("自定义测速节点", "Custom server"),
			DownloadURL: dl,
			PingURL:     dl,
		}
	}
	tb.speedServerName.Set(srv.Name)
	tb.speedServerFlag.Set(srv.Country)
	useProxy := tb.useProxy.Peek()
	gen, ctx := u.startToolboxRun()

	// Drive Bettbox's smooth orbiting scanner arc during connecting & latency phases.
	stopSpin := make(chan struct{})
	go func() {
		ticker := time.NewTicker(40 * time.Millisecond)
		defer ticker.Stop()
		t0 := time.Now()
		for {
			select {
			case <-stopSpin:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if u.win == nil || tb.runGen.Load() != gen {
					return
				}
				ph := tb.speedPhase.Peek()
				if ph != "connecting" && ph != "latency" {
					continue
				}
				sec := time.Since(t0).Seconds()
				// Smooth 1.1s back-and-forth cosine ease (0 -> 1 -> 0) matching Bettbox _spinner.
				val := float32(0.5 - 0.5*math.Cos(sec*2*math.Pi/1.1))
				u.win.Update(func() {
					if tb.runGen.Load() == gen {
						tb.speedSpin.Set(val)
					}
				})
			}
		}
	}()

	go func() {
		defer close(stopSpin)
		defer u.finishToolboxRun(gen)
		res, err := u.app.runSpeedTestLive(ctx, srv, useProxy, func(pg toolbox.SpeedTestProgress) {
			if u.win == nil || tb.runGen.Load() != gen {
				return
			}
			u.win.Update(func() {
				if tb.runGen.Load() != gen {
					return
				}
				tb.speedPhase.Set(pg.Phase)
				if pg.ServerName != "" {
					tb.speedServerName.Set(pg.ServerName)
				}
				if pg.ServerFlag != "" {
					tb.speedServerFlag.Set(pg.ServerFlag)
				}
				tb.speedLiveMbps.Set(pg.LiveMbps)
				if pg.DownloadMbps > 0 {
					tb.speedDownMbps.Set(pg.DownloadMbps)
				}
				if pg.UploadMbps > 0 {
					tb.speedUpMbps.Set(pg.UploadMbps)
				}
				if pg.LatencyMs > 0 {
					tb.speedLatencyMs.Set(pg.LatencyMs)
				}
				if pg.JitterMs > 0 {
					tb.speedJitterMs.Set(pg.JitterMs)
				}
			})
		})
		canceled := tb.userCanceled.Load()
		if u.win == nil || tb.runGen.Load() != gen {
			return
		}
		u.win.Update(func() {
			if tb.runGen.Load() != gen {
				return
			}
			tb.busy.Set(false)
			if err != nil {
				tb.speedPhase.Set("")
				tb.speedLiveMbps.Set(0)
				if !canceled {
					tb.errMsg.Set(err.Error())
				}
				return
			}
			r := res
			tb.speedRes.Set(&r)
			tb.speedPhase.Set("done")
			if res.ServerName != "" {
				tb.speedServerName.Set(res.ServerName)
			}
			if res.ServerFlag != "" {
				tb.speedServerFlag.Set(res.ServerFlag)
			}
			tb.speedLiveMbps.Set(res.Mbps)
			tb.speedDownMbps.Set(res.Mbps)
			tb.speedUpMbps.Set(res.UploadMbps)
			tb.speedLatencyMs.Set(res.LatencyMs)
			tb.speedJitterMs.Set(res.JitterMs)
			tb.output.Set(res.Format())
			hist := append([]toolbox.SpeedTestResult{res}, tb.speedHistory.Peek()...)
			if len(hist) > 10 {
				hist = hist[:10]
			}
			tb.speedHistory.Set(hist)
		})
	}()
}

// execDirectIPCompare fetches the direct local IP for side-by-side comparison.
func (u *UI) execDirectIPCompare() {
	tb := &u.toolbox
	if tb.busy.Peek() || u.app == nil {
		return
	}
	tb.busy.Set(true)
	tb.errMsg.Set("")
	go func() {
		res, err := toolbox.RunIPLookupWithSource(context.Background(), "", "", tb.ipSource.Peek())
		if u.win == nil {
			return
		}
		u.win.Update(func() {
			tb.busy.Set(false)
			if err != nil {
				tb.errMsg.Set(err.Error())
				return
			}
			r := res
			tb.ipDirectRes.Set(&r)
		})
	}()
}

// execToolbox runs the currently selected toolbox module off the UI thread.
func (u *UI) execToolbox() {
	tb := &u.toolbox
	if tb.active.Peek() == toolbox.ToolSpeedTest {
		u.execSpeedTest()
		return
	}
	if tb.busy.Peek() {
		return
	}
	req := toolboxRequest{
		Tool:      tb.active.Peek(),
		Target:    tb.target.Peek(),
		Secondary: tb.secondary.Peek(),
		Option:    tb.option.Peek(),
		Payload:   tb.payload.Peek(),
		UseProxy:  tb.useProxy.Peek(),
		Reverse:   tb.reverse.Peek(),
	}
	tb.busy.Set(true)
	tb.errMsg.Set("")
	if u.app == nil {
		tb.busy.Set(false)
		tb.output.Set("Preview mode: start FishLine core to run live diagnostics.")
		return
	}
	gen, ctx := u.startToolboxRun()

	go func() {
		defer u.finishToolboxRun(gen)
		res, err := u.app.runToolbox(ctx, req)
		canceled := tb.userCanceled.Load()
		if u.win == nil || tb.runGen.Load() != gen {
			return
		}
		u.win.Update(func() {
			if tb.runGen.Load() != gen {
				return
			}
			tb.busy.Set(false)
			if res.Output != "" {
				tb.output.Set(res.Output)
			}
			tb.lastPub.Set(res.PublicKey)
			tb.lastSec.Set(res.SecretKey)
			if res.Speed != nil {
				tb.speedRes.Set(res.Speed)
			}
			if res.Route != nil {
				tb.routeRes.Set(res.Route)
			}
			if res.IP != nil {
				tb.ipRes.Set(res.IP)
				u.ipDetect.applyResult(*res.IP)
			}
			if req.Tool == toolbox.ToolMRSLookup {
				tb.rulesRes.Set(res.Rules)
			}
			if res.DNS != nil {
				tb.dnsRes.Set(res.DNS)
			}
			if res.NAT != nil {
				tb.natRes.Set(res.NAT)
			}
			if res.Ping != nil {
				tb.pingRes.Set(res.Ping)
			}
			if res.Trace != nil {
				tb.traceRes.Set(res.Trace)
			}
			if res.IPerf != nil {
				tb.iperfRes.Set(res.IPerf)
			}
			if len(res.Unlock) > 0 {
				tb.unlockRes.Set(res.Unlock)
			}
			if res.Traffic != nil {
				tb.trafficRes.Set(res.Traffic)
			}
			if err != nil && !canceled {
				tb.errMsg.Set(err.Error())
			}
		})
	}()
}

// homeToolboxStrip docks FishLine's Bettbox real-time "网络检测" IP Card right
// alongside the 12-module Toolbox quick-launch bar at the bottom of Desktop Home.
func (u *UI) homeToolboxStrip(p *pal) {
	tb := &u.toolbox
	expanded := tb.homeOpen.Get
	wrap := ui.Column().Key("home-toolbox").Style(
		s.NoShrink(true), s.Width(s.Fill),
		s.Background(p.paper), s.BorderColor(p.hair), ruleT(p),
	)
	wrap.Children(func() {
		ui.Row().Style(s.Gap(space3), s.Padding(6, paneX), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			// Bettbox Screenshot-1 Real-Time IP Detection Card ("网络检测")
			u.homeIPDetectCard(p)

			// Right Toolbox quick strip
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.ButtonBase().Key("htb-open").Style(
					s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Center), s.Padding(5, 10),
					s.Radius(p.r(ctlR)), s.Background(p.hair2), s.NoShrink(true),
					s.Hover(s.Background(p.hover)), colorsFade(),
				).Label(i18n.T("工具箱", "Toolbox")).
					OnClick(func() {
						tb.openTool.Set("")
						u.page.Set("toolbox")
					}).Children(func() {
					ui.Icon(tabToolbox).Style(s.Width(13), s.Height(13), s.TextColor(p.ink2))
					p.word(i18n.T("工具箱", "Toolbox")).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true))
					ui.Text("12").Style(s.FontSize(textLabel), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true))
				})
				ui.ScrollView().Key("htb-pills").Style(s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(30)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						for _, tool := range toolbox.Catalog {
							t := tool
							vis := phoneToolVisualOf(t.ID, p.accent)
							auto := phoneToolAutoRun(t.ID)
							ui.ButtonBase().Key("htb-"+string(t.ID)).Label(i18n.T(t.Zh, t.En)).
								Tooltip(i18n.T(t.DescZh, t.DescEn)).
								Style(
									s.Direction(s.Horizontal), s.Gap(5), s.Padding(4, 9), s.Align(s.Center),
									s.Radius(p.r(ctlR)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair2),
									s.NoShrink(true), s.Hover(s.Background(p.hover), s.BorderColor(vis.color)), colorsFade(),
								).OnClick(func() { u.openToolbox(t.ID, auto) }).Children(func() {
								ui.Icon(vis.icon).Style(s.Width(13), s.Height(13), s.TextColor(vis.color))
								ui.Text(i18n.T(t.Zh, t.En)).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(p.ink), s.NoWrap(true))
							})
						}
					})
				})
				ui.ButtonBase().Key("htb-expand").Label(i18n.T("展开工具箱", "Toggle toolbox")).
					Style(s.Direction(s.Horizontal), s.Gap(space1), s.Padding(5, 8), s.Radius(p.r(ctlR)), s.NoShrink(true), s.Hover(s.Background(p.hover)), colorsFade()).
					OnClick(func() { tb.homeOpen.Set(!tb.homeOpen.Peek()) }).Children(func() {
					ui.Text(func() string {
						if expanded() {
							return i18n.T("收起", "Collapse")
						}
						return i18n.T("全部栏目", "All tools")
					}).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true))
					chevron(p.mute, expanded)
				})
			})
		})

		// Smoothly animated expandable 12-card Bettbox preview right inside Home
		ui.Show(expanded, func() {
			ui.ScrollView().Key("htb-grid-scroll").Style(
				s.MaxHeight(250), s.Background(p.sheet), s.BorderColor(p.hair2), ruleT(p),
				toolboxViewMotion(false),
			).Children(func() {
				ui.Row().Style(s.Wrap(true), s.Gap(space2), s.Padding(space3, paneX, space4, paneX)).Children(func() {
					for _, tool := range toolbox.Catalog {
						t := tool
						vis := phoneToolVisualOf(t.ID, p.accent)
						badgeBg := p.card.Mix(vis.color, .15)
						if p.dark {
							badgeBg = p.card.Mix(vis.color, .22)
						}
						ui.ButtonBase().Key("htbc-"+string(t.ID)).Label(i18n.T(t.Zh, t.En)).
							Style(
								s.Direction(s.Horizontal), s.Gap(space2), s.Padding(space2, space3), s.Align(s.Center),
								s.Width(195), s.Grow(1), s.MinWidth(170), s.MaxWidth(260),
								s.Radius(p.r(radiusPanel)), s.Background(p.card),
								s.BorderWidth(1), s.BorderColor(p.hair),
								s.Hover(s.Background(p.hover), s.BorderColor(vis.color)),
								colorsFade(),
							).OnClick(func() { u.openToolbox(t.ID, phoneToolAutoRun(t.ID)) }).Children(func() {
							ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(p.r(radiusBox)), s.Background(badgeBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Icon(vis.icon).Style(s.Width(17), s.Height(17), s.TextColor(vis.color))
							})
							ui.Column().Style(s.Gap(2), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
								ui.Text(i18n.T(t.Zh, t.En)).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
								ui.Text(i18n.T(t.DescZh, t.DescEn)).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"))
							})
						})
					}
				})
			})
		})
	})
}

// cycleTileSize cycles a Bettbox Bento tile's size in layout edit mode:
// small -> wide -> tall -> small.
func (u *UI) cycleTileSize(id toolbox.ToolID) {
	cur := maps.Clone(u.toolbox.tileSizes.Peek())
	switch cur[id] {
	case "wide":
		cur[id] = "tall"
	case "tall":
		cur[id] = "small"
	default:
		cur[id] = "wide"
	}
	u.toolbox.tileSizes.Set(cur)
}

func tileSizeLabel(sz string) string {
	switch sz {
	case "wide":
		return i18n.T("宽卡片", "Wide")
	case "tall":
		return i18n.T("高卡片", "Tall")
	default:
		return i18n.T("标准", "Small")
	}
}

// toolboxPage renders the Desktop/Tablet Bettbox Toolbox:
//   - Landing state (`openTool == ""`): Bettbox Bento Grid with watermark cards,
//     wide/tall/small proportions, and layout customization.
//   - Detail state (`openTool != ""`): Dedicated full-page Bettbox view with
//     `← <Title>` header, top-right action pills, and silky card-open transition.
func (u *UI) toolboxPage(p *pal) {
	c := ui.Current()
	tb := &u.toolbox

	// Escape returns from a dedicated tool page back to the Bento Grid.
	ui.DynamicOn(func() bool { return u.onPage("toolbox") && tb.openTool.Get() != "" }, func(inDetail bool) {
		if !inDetail {
			return
		}
		escAway(func() { tb.openTool.Set("") })
	})

	ui.Box().Key("toolbox-root").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Background(p.paper), s.Overflow(s.Clip)).Children(func() {
		ui.DynamicOn(tb.openTool.Get, func(openID toolbox.ToolID) {
			if openID == "" {
				ui.Column().Key("tb-landing").Style(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
					toolboxViewMotion(false),
				).Children(func() {
					u.desktopToolboxBento(p)
				})
				return
			}
			meta, ok := phoneToolboxMeta(openID)
			if !ok {
				meta = toolbox.Catalog[0]
			}
			ui.Column().Key("tb-detail-"+string(meta.ID)).Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				toolboxViewMotion(true),
			).Children(func() {
				u.desktopToolboxDetail(c, p, meta)
			})
		})
	})
}

func (u *UI) desktopToolboxBento(p *pal) {
	tb := &u.toolbox
	// Header bar
	ui.Row().Style(s.Gap(space3), s.Padding(space4, paneX, space3, paneX), s.Align(s.Center), s.BorderColor(p.hair), ruleB(p), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			disp(ui.Text(i18n.T("工具箱", "Toolbox")), p).Style(s.FontSize(textPage), s.FontWeight(600), s.TextColor(p.ink))
			ui.Text(i18n.T("12 项网络测速、路由追踪、IP 检测、流媒体解锁与 Age 加密工具 · 零遥测直通本地内核", "12 built-in speed test, traceroute, IP lookup, media unlock, and Age crypto utilities · zero telemetry")).
				Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"))
		})

		// Layout Edit / Reset buttons (matching Bettbox's customizable Bento grid)
		ui.Show(tb.editLayout.Get, func() {
			btn(p, i18n.T("重置布局", "Reset layout")).Key("tb-layout-reset").OnClick(func() {
				tb.tileSizes.Set(defaultTileSizes())
			})
		})
		editBtn := ui.ButtonBase().Key("tb-layout-edit").Label(i18n.T("编辑布局", "Edit layout")).
			OnClick(func() { tb.editLayout.Set(!tb.editLayout.Peek()) })
		editCol := ctlFrame(editBtn, p, ctlPlain, ctlS)
		editBtn.Style(s.When(tb.editLayout.Get, s.BorderColor(p.accent), s.Background(p.card))).Children(func() {
			ui.Text(func() string {
				if tb.editLayout.Get() {
					return i18n.T("完成编辑", "Done")
				}
				return i18n.T("编辑布局", "Edit layout")
			}).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(editCol), s.NoWrap(true))
		})

		// Proxy / Direct route pill
		proxyOn := tb.useProxy.Get
		pb := ui.ButtonBase().Key("tb-proxy").Role(ui.RoleToggleButton).Checked(proxyOn).Label(i18n.T("经代理执行", "Via proxy")).
			OnClick(func() { tb.useProxy.Set(!tb.useProxy.Peek()) })
		col := ctlFrame(pb, p, ctlPlain, ctlS)
		pb.Style(s.When(proxyOn, s.BorderColor(p.accent), s.Background(p.card))).Children(func() {
			ui.Text(func() string {
				if proxyOn() {
					return i18n.T("探测通道：代理", "Route: Proxy")
				}
				return i18n.T("探测通道：直连", "Route: Direct")
			}).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(col), s.NoWrap(true))
		})
	})

	// Bettbox Bento Grid Body
	ui.ScrollView().Key("toolbox-scroll").Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Padding(space4, paneX, space5, paneX), s.Gap(space3)).Children(func() {
			ui.Show(tb.editLayout.Get, func() {
				ui.Text(i18n.T("点击任意卡片可在「标准 / 宽卡片 / 高卡片」之间切换尺寸，完成后点击「完成编辑」。", "Click any card to cycle between Small, Wide, and Tall sizes.")).
					Style(s.FontSize(textMeta), s.TextColor(p.accent))
			})
			ui.Dynamic(func() {
				sizes := tb.tileSizes.Get()
				editing := tb.editLayout.Get()
				// Responsive 4-column Bento Grid on wide desktop
				ui.Box().Key("tb-bento-grid").Style(
					s.Columns(s.Repeat(4, s.Fr(1))),
					s.Gap(space3),
					s.Align(s.Stretch),
				).Children(func() {
					for _, tool := range toolbox.Catalog {
						u.bettboxBentoCard(p, tool, sizes[tool.ID], editing, false)
					}
				})
			})
		})
	})
}

// bettboxBentoCard renders one Bettbox Bento tile supporting small, wide, and
// tall proportions with tinted icon box, subtle vector watermark, and arrow pill.
func (u *UI) bettboxBentoCard(p *pal, meta toolbox.ToolMeta, tileSize string, editing, mobile bool) {
	vis := phoneToolVisualOf(meta.ID, p.accent)
	badgeBg := p.card.Mix(vis.color, .14)
	if p.dark {
		badgeBg = p.card.Mix(vis.color, .22)
	}
	wmCol := vis.color.Alpha(.08)
	if p.dark {
		wmCol = vis.color.Alpha(.12)
	}

	isWide := tileSize == "wide"
	if mobile && meta.ID == toolbox.ToolMediaUnlock {
		// On 2-column Mobile, keep Media Unlock 1-col so indices 1..10 form
		// 5 even 2-column rows between the wide Speed Test header and wide Traffic Stats footer.
		isWide = false
	}
	isTall := tileSize == "tall" && !mobile

	minH := float32(126)
	if mobile {
		minH = 108
		if isWide {
			minH = 114
		}
	} else {
		if isWide {
			minH = 138
		} else if isTall {
			minH = 264
		}
	}

	card := ui.ButtonBase().Key("tb-card-"+string(meta.ID)).Label(i18n.T(meta.Zh, meta.En)).
		Style(
			s.Direction(s.Vertical), s.MinHeight(minH), s.MinWidth(0),
			s.Padding(space4, space4), s.Gap(space2), s.Justify(s.SpaceBetween), s.Align(s.Stretch),
			s.Radius(p.r(radiusLarge)), s.Background(p.card), s.Overflow(s.Clip),
			s.BorderWidth(1), s.BorderColor(p.hair),
			s.Hover(s.Background(p.card.Mix(vis.color, .04)), s.BorderColor(vis.color)),
			s.Pressed(s.Scale(.985)),
			colorsFade(),
		).OnClick(func() {
		if editing {
			u.cycleTileSize(meta.ID)
			return
		}
		u.openToolbox(meta.ID, phoneToolAutoRun(meta.ID))
	})

	if isWide {
		card.Style(s.ColumnSpan(2))
	} else if isTall {
		card.Style(s.RowSpan(2))
	}
	if editing {
		card.Style(s.BorderColor(p.accent.Alpha(.55)))
	}

	card.Children(func() {
		// Subtle Bettbox-style decorative watermark vector icon on wide & tall cards
		if isWide {
			ui.Box().Style(s.Position(s.Absolute), s.Right(-10), s.Bottom(-12)).IgnoreInput(true).AccessHidden(true).Children(func() {
				ui.Icon(vis.icon).Style(s.Width(96), s.Height(96), s.TextColor(wmCol))
			})
		} else if isTall {
			ui.Box().Style(s.Position(s.Absolute), s.Right(-12), s.Top(8)).IgnoreInput(true).AccessHidden(true).Children(func() {
				ui.Icon(vis.icon).Style(s.Width(104), s.Height(104), s.TextColor(wmCol))
			})
		}

		// Top row: tinted icon badge + optional size tag when editing
		ui.Row().Style(s.Align(s.Center), s.Gap(space2)).Children(func() {
			iconBox := float32(42)
			icoSz := float32(21)
			if mobile && !isWide {
				iconBox, icoSz = 34, 18
			}
			ui.Box().Style(
				s.Width(iconBox), s.Height(iconBox), s.NoShrink(true),
				s.Radius(p.r(radiusPanel)), s.Background(badgeBg),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(vis.icon).Style(s.Width(icoSz), s.Height(icoSz), s.TextColor(vis.color))
			})
			ui.Spacer()
			if editing {
				statusChip(p, tileSizeLabel(tileSize), p.accent)
			} else if isWide {
				statusChip(p, meta.Tag, vis.color)
			}
		})

		// Bottom text block + tall arrow badge
		ui.Row().Style(s.Align(s.End), s.Gap(space2)).Children(func() {
			ui.Column().Style(s.Gap(space1), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				titleSz := float32(textRow)
				if isWide || isTall {
					titleSz = textSection
				}
				if mobile && !isWide {
					titleSz = phoneTextNote
				}
				p.word(i18n.T(meta.Zh, meta.En)).Style(s.FontSize(titleSz), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(i18n.T(meta.DescZh, meta.DescEn)).Style(
					s.FontSize(textLabel), s.LineHeight(leadText), s.TextColor(p.mute),
					s.MaxLines(2), s.Ellipsis("…"),
				)
			})
			if isTall {
				ui.Box().Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(p.r(radiusPill)), s.Background(badgeBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(tbArrowRIcon).Style(s.Width(16), s.Height(16), s.TextColor(vis.color))
				})
			}
		})
	})
}

// desktopToolboxDetail renders Bettbox Screenshot-2 & Screenshot-3's dedicated
// full-page tool header (`← <Tool Title>` + top-right action pills) and view.
func (u *UI) desktopToolboxDetail(c *ui.Context, p *pal, meta toolbox.ToolMeta) {
	tb := &u.toolbox
	// Dedicated Bettbox Header: `← 网速测试` / `← 路由追踪` + top-right pill controls
	ui.Row().Style(s.Gap(space3), s.Padding(space3, paneX, space3, paneX), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.ButtonBase().Key("tb-back").Label(i18n.T("返回工具箱", "Back to Toolbox")).
			Style(
				s.Width(36), s.Height(36), s.Radius(p.r(radiusPill)),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Hover(s.Background(p.hover)), s.Pressed(s.Scale(.95)), colorsFade(),
			).OnClick(func() {
			if tb.busy.Peek() {
				u.cancelToolbox()
			}
			tb.openTool.Set("")
		}).Children(func() {
			ui.Icon(tbBackIcon).Style(s.Width(20), s.Height(20), s.TextColor(p.ink))
		})
		disp(ui.Text(i18n.T(meta.Zh, meta.En)), p).Style(s.FontSize(textTitle), s.FontWeight(600), s.TextColor(p.ink))
		ui.Spacer()

		// Right-hand Bettbox rounded action pill group
		ui.Row().Style(
			s.Gap(space1), s.Padding(space1, space2), s.Align(s.Center),
			s.Radius(p.r(radiusPill)), s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.hair),
		).Children(func() {
			// Proxy / Direct toggle pill
			proxyOn := tb.useProxy.Get
			ui.ButtonBase().Key("tb-detail-proxy").Label(i18n.T("经代理执行", "Via proxy")).
				Style(
					s.Padding(4, space2), s.Radius(p.r(radiusPill)),
					s.When(proxyOn, s.Background(p.card.Mix(p.accent, .16))),
					s.Hover(s.Background(p.hover)), colorsFade(),
				).OnClick(func() { tb.useProxy.Set(!tb.useProxy.Peek()) }).Children(func() {
				ui.Text(func() string {
					if proxyOn() {
						return i18n.T("走代理", "Proxy")
					}
					return i18n.T("直连", "Direct")
				}).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(func() s.Color {
					if proxyOn() {
						return p.accent
					}
					return p.ink2
				}))
			})

			// Speed Test History toggle icon
			if meta.ID == toolbox.ToolSpeedTest {
				ui.ButtonBase().Key("tb-st-hist").Label(i18n.T("测速历史", "History")).
					Tooltip(i18n.T("显示 / 隐藏测速历史记录", "Toggle speed test history")).
					Style(s.Width(30), s.Height(30), s.Radius(p.r(radiusPill)), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)), colorsFade()).
					OnClick(func() { tb.speedHistoryOpen.Set(!tb.speedHistoryOpen.Peek()) }).Children(func() {
					ui.Icon(tbHistoryIcon).Style(s.Width(16), s.Height(16), s.TextColor(p.ink2))
				})
			}

			// Copy formatted diagnostic report icon
			ui.ButtonBase().Key("tb-copy").Label(i18n.T("复制结果", "Copy output")).
				Tooltip(i18n.T("复制当前工具诊断报告", "Copy diagnostic report")).
				Style(s.Width(30), s.Height(30), s.Radius(p.r(radiusPill)), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)), colorsFade()).
				OnClick(func() {
					out := strings.TrimSpace(tb.output.Peek())
					if out == "" {
						return
					}
					u.copyClipboard(c, out, i18n.T("已复制工具箱输出结果", "Copied toolbox output"))
				}).Children(func() {
				ui.Icon(tbCopyIcon).Style(s.Width(15), s.Height(15), s.TextColor(p.ink2))
			})
		})
	})

	// Dedicated Tool Body
	ui.ScrollView().Key("tb-detail-scroll").Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Padding(space2, paneX, space5, paneX), s.Gap(space4)).Children(func() {
			u.renderToolView(c, p, meta.ID, false)
		})
	})
}
