package main

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

// toolboxUI holds interactive state for FishLine's 12 Bettbox-aligned toolbox
// modules, rendered natively in the active skin palette.
type toolboxUI struct {
	active    *ui.Signal[toolbox.ToolID]
	homeOpen  *ui.Signal[bool] // expands full 12-module grid on Home template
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
}

func newToolboxUI() toolboxUI {
	return toolboxUI{
		active:    ui.NewSignal(toolbox.ToolIPLookup),
		homeOpen:  ui.NewSignal(false),
		target:    ui.NewSignal(""),
		secondary: ui.NewSignal(""),
		option:    ui.NewSignal("A"),
		payload:   ui.NewSignal(""),
		useProxy:  ui.NewSignal(true),
		reverse:   ui.NewSignal(false),
		busy:      ui.NewSignal(false),
		output:    ui.NewSignal(""),
		errMsg:    ui.NewSignal(""),
		lastPub:   ui.NewSignal(""),
		lastSec:   ui.NewSignal(""),
	}
}

func init() {
	phonePage("/toolbox", func(u *UI, p *pal, rt *ui.Route) {
		rt.Title(i18n.T("工具箱", "Toolbox"))
		u.phoneToolboxTab(p)
	})
}

// selectToolbox switches the active toolbox module and fills helpful defaults.
func (u *UI) selectToolbox(id toolbox.ToolID) {
	tb := &u.toolbox
	tb.active.Set(id)
	tb.errMsg.Set("")
	tb.lastPub.Set("")
	tb.lastSec.Set("")
	switch id {
	case toolbox.ToolSpeedTest:
		tb.target.Set(toolbox.DefaultSpeedTestURL)
		tb.secondary.Set("")
	case toolbox.ToolRouteTrace:
		tb.target.Set("api.openai.com")
	case toolbox.ToolMRSLookup:
		tb.target.Set("openai")
	case toolbox.ToolDNSQuery:
		tb.target.Set("www.gstatic.com")
		tb.secondary.Set("223.5.5.5:53")
		tb.option.Set("A")
	case toolbox.ToolNATTest:
		tb.target.Set(toolbox.DefaultSTUNServers[0])
	case toolbox.ToolLocalPing:
		tb.target.Set(u.shownSettings().TestURL)
	case toolbox.ToolTraceroute:
		tb.target.Set("1.1.1.1")
	case toolbox.ToolIPerf:
		tb.target.Set("")
		tb.secondary.Set("5201")
	case toolbox.ToolAgeTool:
		tb.option.Set("keygen")
		tb.secondary.Set("")
	default:
		tb.target.Set("")
	}
}

// openToolbox navigates to the Toolbox page on module id and optionally runs it.
func (u *UI) openToolbox(id toolbox.ToolID, autoRun bool) {
	u.selectToolbox(id)
	u.toolbox.homeOpen.Set(false)
	if u.shell == "phone" {
		u.phonePush("/toolbox/" + string(id))
	} else {
		u.page.Set("toolbox")
	}
	if autoRun {
		u.execToolbox()
	}
}

// execToolbox runs the currently selected toolbox module off the UI thread.
func (u *UI) execToolbox() {
	tb := &u.toolbox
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
	go func() {
		res, err := u.app.runToolbox(context.Background(), req)
		if u.win == nil {
			return
		}
		u.win.Update(func() {
			tb.busy.Set(false)
			if res.Output != "" {
				tb.output.Set(res.Output)
			}
			tb.lastPub.Set(res.PublicKey)
			tb.lastSec.Set(res.SecretKey)
			if err != nil {
				tb.errMsg.Set(err.Error())
			}
		})
	}()
}

// homeToolboxStrip renders the Bettbox 12-module Toolbox dock directly on the
// Home page template, styled strictly with FishLine's native skin palette so
// every theme stays visually consistent.
func (u *UI) homeToolboxStrip(p *pal) {
	tb := &u.toolbox
	expanded := tb.homeOpen.Get
	wrap := ui.Column().Key("home-toolbox").Style(
		s.NoShrink(true), s.Width(s.Fill),
		s.Background(p.paper), s.BorderColor(p.hair), ruleT(p),
	)
	wrap.Children(func() {
		// Compact single-line header + scrollable 12-tool quick-launch strip
		ui.Row().Style(s.Gap(6), s.Padding(5, paneX), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.ButtonBase().Key("htb-open").Style(s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Center), s.Padding(3, 8), s.Radius(p.r(ctlR)), s.Background(p.hair2), s.NoShrink(true), s.Hover(s.Background(p.hover))).
				Label(i18n.T("工具箱", "Toolbox")).
				OnClick(func() { u.page.Set("toolbox") }).Children(func() {
				p.word(i18n.T("工具箱", "Toolbox")).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true))
				ui.Text("12").Style(s.FontSize(textLabel), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true))
			})
			ui.ScrollView().Key("htb-pills").Style(s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(26)).Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					for _, tool := range toolbox.Catalog {
						t := tool
						auto := t.ID == toolbox.ToolIPLookup || t.ID == toolbox.ToolMediaUnlock || t.ID == toolbox.ToolTrafficStats || t.ID == toolbox.ToolNATTest
						ui.ButtonBase().Key("htb-"+string(t.ID)).Label(i18n.T(t.Zh, t.En)).
							Tooltip(i18n.T(t.DescZh, t.DescEn)).
							Style(s.Direction(s.Horizontal), s.Gap(4), s.Padding(3, 8), s.Radius(p.r(ctlR)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair2), s.NoShrink(true), s.Hover(s.Background(p.hover), s.BorderColor(p.ink2))).
							OnClick(func() { u.openToolbox(t.ID, auto) }).Children(func() {
							ui.Text(t.Tag).Style(s.Font(actMono), s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.accent), s.NoWrap(true))
							ui.Text(i18n.T(t.Zh, t.En)).Style(s.FontSize(textMeta), s.TextColor(p.ink), s.NoWrap(true))
						})
					}
				})
			})
			ui.ButtonBase().Key("htb-expand").Label(i18n.T("展开工具箱", "Toggle toolbox")).
				Style(s.Direction(s.Horizontal), s.Gap(4), s.Padding(3, 8), s.Radius(p.r(ctlR)), s.NoShrink(true), s.Hover(s.Background(p.hover))).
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
		// Expandable 12-card grid preview right inside the Home page template
		ui.Show(expanded, func() {
			ui.ScrollView().Key("htb-grid-scroll").Style(s.MaxHeight(220), s.Background(p.sheet), s.BorderColor(p.hair2), ruleT(p)).Children(func() {
				ui.Row().Style(s.Wrap(true), s.Gap(8), s.Padding(10, paneX, 12, paneX)).Children(func() {
					for _, tool := range toolbox.Catalog {
						t := tool
						auto := t.ID == toolbox.ToolIPLookup || t.ID == toolbox.ToolMediaUnlock || t.ID == toolbox.ToolTrafficStats || t.ID == toolbox.ToolNATTest
						ui.ButtonBase().Key("htbc-"+string(t.ID)).Label(i18n.T(t.Zh, t.En)).
							Style(
								s.Direction(s.Vertical), s.Gap(3), s.Padding(8, 10),
								s.Width(175), s.Grow(1), s.MinWidth(155), s.MaxWidth(240),
								s.Radius(p.r(radiusCard)), s.Background(p.card),
								s.BorderWidth(1), s.BorderColor(p.hair),
								s.Hover(s.Background(p.hover), s.BorderColor(p.accent)),
							).OnClick(func() { u.openToolbox(t.ID, auto) }).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Box().Style(s.Padding(1, 5), s.Radius(p.r(radiusTag)), s.Background(p.hair2), s.NoShrink(true)).Children(func() {
									ui.Text(t.Tag).Style(s.Font(actMono), s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.accent), s.NoWrap(true))
								})
								ui.Text(i18n.T(t.Zh, t.En)).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true))
							})
							ui.Text(i18n.T(t.DescZh, t.DescEn)).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.MaxLines(2), s.Ellipsis("…"))
						})
					}
				})
			})
		})
	})
}

// toolboxPage is the full interactive 12-module Bettbox Toolbox tab, rendered
// completely in FishLine's native skin palette.
func (u *UI) toolboxPage(p *pal) {
	c := ui.Current()
	tb := &u.toolbox
	ui.Column().Key("toolbox-root").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Background(p.paper)).Children(func() {
		// Page header
		ui.Row().Style(s.Gap(12), s.Padding(14, paneX, 10, paneX), s.Align(s.Center), s.BorderColor(p.hair), ruleB(p), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				disp(ui.Text(i18n.T("工具箱", "Toolbox")), p).Style(s.FontSize(textPage), s.FontWeight(600), s.TextColor(p.ink))
				ui.Text(i18n.T("12 项网络诊断、规则检索、流媒体解锁与 Age 加密工具 · 零遥测直通本地内核", "12 built-in network diagnostics, rule lookup, media unlock, and Age crypto utilities · zero telemetry")).
					Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"))
			})
			// Proxy / Direct switch
			proxyOn := tb.useProxy.Get
			pb := ui.ButtonBase().Key("tb-proxy").Role(ui.RoleToggleButton).Checked(proxyOn).Label(i18n.T("经代理执行", "Via proxy")).
				Tooltip(i18n.T("开启后 HTTP/DNS/测速/IP/解锁探测走本地 Mihomo 代理；关闭则直连本机网络", "When on, HTTP/DNS/Speed/IP/Unlock probes go through local Mihomo proxy; off uses direct connection")).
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

		// Body: Top/Left 12-module catalog grid + Active workbench
		ui.ScrollView().Key("toolbox-scroll").Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Padding(12, paneX, 24, paneX), s.Gap(14)).Children(func() {
				// 12-module selector grid
				ui.Row().Key("tb-grid").Style(s.Wrap(true), s.Gap(8)).Children(func() {
					for _, tool := range toolbox.Catalog {
						t := tool
						on := func() bool { return tb.active.Get() == t.ID }
						card := ui.ButtonBase().Key("tb-card-"+string(t.ID)).Label(i18n.T(t.Zh, t.En)).
							Style(
								s.Direction(s.Vertical), s.Gap(4), s.Padding(9, 11),
								s.Width(178), s.Grow(1), s.MinWidth(156), s.MaxWidth(240),
								s.Radius(p.r(radiusCard)), s.Background(p.card),
								s.BorderWidth(1), s.BorderColor(p.hair),
								s.Hover(s.Background(p.hover), s.BorderColor(p.ink2)),
								s.When(on, s.BorderWidth(1.5), s.BorderColor(p.accent), s.Background(p.card.Mix(p.accent, .08))),
							).OnClick(func() { u.selectToolbox(t.ID) })
						card.Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Box().Style(s.Padding(1, 5), s.Radius(p.r(radiusTag)), s.Background(p.hair2), s.NoShrink(true)).Children(func() {
									ui.Text(t.Tag).Style(s.Font(actMono), s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.accent), s.NoWrap(true))
								})
								ui.Text(i18n.T(t.Zh, t.En)).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
							})
							ui.Text(i18n.T(t.DescZh, t.DescEn)).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.MaxLines(2), s.Ellipsis("…"))
						})
					}
				})

				// Active tool workbench
				ui.DynamicOn(tb.active.Get, func(id toolbox.ToolID) {
					meta := toolbox.Catalog[0]
					for _, item := range toolbox.Catalog {
						if item.ID == id {
							meta = item
							break
						}
					}
					u.toolboxWorkbench(c, p, meta)
				})
			})
		})
	})
}

func (u *UI) toolboxWorkbench(c *ui.Context, p *pal, meta toolbox.ToolMeta) {
	tb := &u.toolbox
	ui.Column().Key("tb-work-"+string(meta.ID)).Style(
		s.Padding(14, 16), s.Gap(12), s.Radius(p.r(radiusCard)),
		s.Background(p.sheet), s.BorderWidth(1), s.BorderColor(p.hair),
	).Children(func() {
		// Workbench top bar
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(200)).Children(func() {
				ui.Text(i18n.T(meta.Zh, meta.En)).Style(s.FontSize(textSection), s.FontWeight(600), s.TextColor(p.ink))
				ui.Text(i18n.T(meta.DescZh, meta.DescEn)).Style(s.FontSize(textMeta), s.TextColor(p.mute))
			})
			runLabel := func() string {
				if tb.busy.Get() {
					return i18n.T("执行中…", "Running…")
				}
				return i18n.T("运行检测", "Run")
			}
			button(p, ui.Untrack(runLabel), ctlPrimary, ctlM).Key("tb-run").Disabled(tb.busy.Get).OnClick(u.execToolbox)
			btn(p, i18n.T("复制结果", "Copy output")).Key("tb-copy").OnClick(func() {
				out := strings.TrimSpace(tb.output.Peek())
				if out == "" {
					return
				}
				u.copyClipboard(c, out, i18n.T("已复制工具箱输出结果", "Copied toolbox output"))
			})
		})

		// Tool-specific inputs
		u.toolboxInputs(p, meta.ID)

		// Age quick-save key action when a fresh X25519 key pair was generated
		ui.Show(func() bool { return meta.ID == toolbox.ToolAgeTool && tb.lastSec.Get() != "" }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				btn(p, i18n.T("保存私钥到 FishLine 配置", "Save secret key to Settings")).Key("tb-age-save").OnClick(func() {
					sec := tb.lastSec.Peek()
					if u.app == nil || sec == "" {
						return
					}
					u.do(func() error {
						if err := u.app.saveAgeSecretKey(sec); err != nil {
							return err
						}
						u.toast(i18n.T("已保存 Age 私钥，后续导入加密订阅将自动解密", "Saved Age secret key; encrypted subscriptions will decrypt automatically"))
						return nil
					})
				})
				btn(p, i18n.T("复制公钥", "Copy public key")).Key("tb-age-pub").OnClick(func() {
					u.copyClipboard(c, tb.lastPub.Peek(), i18n.T("已复制 Age 公钥", "Copied Age public key"))
				})
			})
		})

		// Error banner
		ui.Show(func() bool { return tb.errMsg.Get() != "" }, func() {
			ui.Box().Style(s.Padding(8, 10), s.Radius(p.r(ctlR)), s.Background(p.signal.Alpha(.12)), s.BorderWidth(1), s.BorderColor(p.signal.Alpha(.35))).Children(func() {
				ui.Text(tb.errMsg.Get).Style(s.FontSize(textMeta), s.TextColor(p.signal))
			})
		})

		// Output panel
		ui.Column().Style(s.Padding(12, 14), s.MinHeight(140), s.Radius(p.r(ctlR)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair2)).Children(func() {
			ui.Text(func() string {
				if tb.busy.Get() {
					return i18n.T("正在执行，结果将实时返回，不阻塞主界面…", "Running asynchronously without blocking the UI…")
				}
				if out := tb.output.Get(); out != "" {
					return out
				}
				return i18n.T("点击「运行检测」开始诊断。", "Click Run to start diagnostics.")
			}).Style(s.Font(actMono), s.FontSize(textMeta), s.LineHeight(1.45), s.TextColor(p.ink))
		})
	})
}

func (u *UI) toolboxInputs(p *pal, id toolbox.ToolID) {
	tb := &u.toolbox
	field := func(key, label, placeholder string, sig *ui.Signal[string], minW float32) {
		ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(minW)).Children(func() {
			ui.Text(label).Style(s.FontSize(textLabel), s.TextColor(p.mute))
			ctlField(ui.TextInput(sig).Placeholder(placeholder).Key(key).Label(label), p, ctlM).Style(s.Width(s.Fill))
		})
	}
	switch id {
	case toolbox.ToolSpeedTest:
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			field("tb-speed-url", i18n.T("测速下载地址", "Download test URL"), toolbox.DefaultSpeedTestURL, tb.target, 280)
		})
	case toolbox.ToolRouteTrace:
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			field("tb-trace-target", i18n.T("目标域名或 IP", "Target domain or IP"), "api.openai.com / 1.1.1.1", tb.target, 260)
		})
	case toolbox.ToolMRSLookup:
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			field("tb-mrs-q", i18n.T("关键词 / 域名 / CIDR", "Keyword / domain / CIDR"), "openai / google / 192.168", tb.target, 260)
		})
	case toolbox.ToolDNSQuery:
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.End)).Children(func() {
			field("tb-dns-dom", i18n.T("域名", "Domain"), "www.gstatic.com", tb.target, 200)
			field("tb-dns-srv", i18n.T("DNS 服务器 (UDP / DoH)", "DNS server (UDP / DoH)"), "223.5.5.5:53 / https://dns.alidns.com/dns-query", tb.secondary, 240)
			ui.Column().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
				ui.Text(i18n.T("记录类型", "Record")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
				qtypes := []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "HTTPS"}
				selectMenu(p, tb.option, qtypes, qtypes).Key("tb-dns-type").Label(i18n.T("记录类型", "Record"))
			})
		})
	case toolbox.ToolNATTest:
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			field("tb-stun-srv", i18n.T("STUN 服务器", "STUN server"), toolbox.DefaultSTUNServers[0], tb.target, 240)
		})
	case toolbox.ToolLocalPing:
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			field("tb-ping-target", i18n.T("HTTP URL 或 主机:端口", "HTTP URL or host:port"), "https://www.gstatic.com/generate_204", tb.target, 260)
		})
	case toolbox.ToolTraceroute:
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			field("tb-tr-target", i18n.T("目标主机或 IP", "Target host or IP"), "1.1.1.1", tb.target, 240)
		})
	case toolbox.ToolIPerf:
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.End)).Children(func() {
			field("tb-iperf-host", i18n.T("iPerf3 服务器", "iPerf3 server"), "iperf.he.net", tb.target, 200)
			field("tb-iperf-port", i18n.T("端口", "Port"), "5201", tb.secondary, 100)
			rev := tb.reverse.Get
			rb := ui.ButtonBase().Key("tb-iperf-rev").Role(ui.RoleToggleButton).Checked(rev).Label(i18n.T("反向下载 (-R)", "Reverse (-R)")).
				OnClick(func() { tb.reverse.Set(!tb.reverse.Peek()) })
			col := ctlFrame(rb, p, ctlPlain, ctlM)
			rb.Style(s.When(rev, s.BorderColor(p.accent), s.Background(p.card))).Children(func() {
				ui.Text(i18n.T("反向下载 (-R)", "Reverse (-R)")).Style(s.FontSize(textMeta), s.TextColor(col), s.NoWrap(true))
			})
		})
	case toolbox.ToolAgeTool:
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
				modes := [][3]string{
					{"keygen", "生成 X25519 密钥对", "Generate X25519 Key"},
					{"encrypt", "加密配置文本", "Encrypt Config"},
					{"decrypt", "解密配置文本", "Decrypt Config"},
				}
				for _, m := range modes {
					mk := m[0]
					on := func() bool { return tb.option.Get() == mk }
					b := ui.ButtonBase().Key("tb-age-m-"+mk).Label(i18n.T(m[1], m[2])).OnClick(func() { tb.option.Set(mk) })
					col := ctlFrame(b, p, ctlPlain, ctlS)
					b.Style(s.When(on, s.BorderColor(p.accent), s.Background(p.card))).Children(func() {
						ui.Text(i18n.T(m[1], m[2])).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(col), s.NoWrap(true))
					})
				}
			})
			ui.Show(func() bool { return tb.option.Get() != "keygen" }, func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					field("tb-age-keys", i18n.T("公钥 / 私钥 / 口令（解密留空则自动使用设置中的私钥）", "Recipient public key, secret key, or passphrase (empty decrypt uses saved keys)"), "age1... / AGE-SECRET-KEY-1... / passphrase", tb.secondary, 260)
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text(i18n.T("待处理配置内容", "Config payload")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
						ui.TextAreaBase(tb.payload).
							Placeholder(i18n.T("粘贴 YAML 明文或 -----BEGIN AGE ENCRYPTED FILE----- 密文", "Paste YAML plaintext or -----BEGIN AGE ENCRYPTED FILE----- ciphertext")).
							Key("tb-age-payload").
							Style(s.Width(s.Fill), s.Height(110), s.Padding(8, 10), s.Radius(p.r(ctlR)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair), s.Font(actMono), s.FontSize(textMeta), s.TextColor(p.ink))
					})
				})
			})
		})
	}
}
