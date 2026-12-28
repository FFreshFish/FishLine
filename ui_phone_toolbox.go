package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

func init() {
	phonePage("/toolbox/{id}", func(u *UI, p *pal, rt *ui.Route) {
		id := toolbox.ToolID(rt.Param("id"))
		meta, ok := phoneToolboxMeta(id)
		if !ok {
			meta = toolbox.Catalog[0]
			id = meta.ID
		}
		rt.Title(i18n.T(meta.Zh, meta.En))
		if u.toolbox.active.Peek() != id {
			u.selectToolbox(id)
		}
		u.phoneToolboxDetail(p, meta)
	})
}

func phoneToolboxMeta(id toolbox.ToolID) (toolbox.ToolMeta, bool) {
	for _, m := range toolbox.Catalog {
		if m.ID == id {
			return m, true
		}
	}
	return toolbox.ToolMeta{}, false
}

// phoneToolVisual holds the per-tool vector icon and semantic tint color
// modeled on Bettbox's mobile ToolboxView while harmonizing with FishLine's skin.
type phoneToolVisual struct {
	icon  *ui.SVG
	color s.Color
}

var phoneToolVisuals = map[toolbox.ToolID]phoneToolVisual{
	toolbox.ToolSpeedTest: {
		icon:  icon(`<path d="M12 14l4-4"/><path d="M3.34 19a10 10 0 1 1 17.32 0"/><circle cx="12" cy="14" r="1.5"/>`),
		color: s.Hex("#2F80ED"),
	},
	toolbox.ToolRouteTrace: {
		icon:  icon(`<circle cx="6" cy="19" r="2.5"/><circle cx="18" cy="5" r="2.5"/><path d="M8.5 19H14a4 4 0 0 0 0-8H10a4 4 0 0 1 0-8h5.5"/>`),
		color: s.Hex("#7B61FF"),
	},
	toolbox.ToolIPLookup: {
		icon:  icon(`<circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3a13 13 0 0 1 0 18a13 13 0 0 1 0-18z"/>`),
		color: s.Hex("#00A3A3"),
	},
	toolbox.ToolMRSLookup: {
		icon:  icon(`<circle cx="11" cy="11" r="6.5"/><path d="m20 20-4.2-4.2"/><path d="M8.5 11h5M11 8.5v5"/>`),
		color: s.Hex("#E58A00"),
	},
	toolbox.ToolDNSQuery: {
		icon:  icon(`<rect x="3" y="4" width="18" height="6.5" rx="2"/><rect x="3" y="13.5" width="18" height="6.5" rx="2"/><path d="M7 7.25h.01M7 16.75h.01M11 7.25h6M11 16.75h6"/>`),
		color: s.Hex("#3B9C4A"),
	},
	toolbox.ToolNATTest: {
		icon:  icon(`<circle cx="12" cy="12" r="2.5"/><circle cx="5" cy="6" r="2"/><circle cx="19" cy="6" r="2"/><circle cx="5" cy="18" r="2"/><circle cx="19" cy="18" r="2"/><path d="M6.8 7.5 10 10.2M17.2 7.5 14 10.2M6.8 16.5 10 13.8M17.2 16.5 14 13.8"/>`),
		color: s.Hex("#D9466F"),
	},
	toolbox.ToolLocalPing: {
		icon:  icon(`<path d="M3 12h4l2.5-6 4 12 2.5-6H21"/>`),
		color: s.Hex("#2E7DD7"),
	},
	toolbox.ToolTraceroute: {
		icon:  icon(`<path d="M6 19V5"/><path d="M6 19l5-5"/><path d="M18 5v14"/><path d="M18 5l-5 5"/><circle cx="6" cy="5" r="1.5"/><circle cx="18" cy="19" r="1.5"/>`),
		color: s.Hex("#8E5BD0"),
	},
	toolbox.ToolIPerf: {
		icon:  icon(`<rect x="4" y="4" width="16" height="6" rx="1.5"/><rect x="4" y="14" width="16" height="6" rx="1.5"/><path d="M12 10v4"/>`),
		color: s.Hex("#C2571A"),
	},
	toolbox.ToolAgeTool: {
		icon:  icon(`<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/><circle cx="12" cy="15.5" r="1"/>`),
		color: s.Hex("#5C6BC0"),
	},
	toolbox.ToolMediaUnlock: {
		icon:  icon(`<polygon points="6,4 19,12 6,20"/><path d="M19 5v14"/>`),
		color: s.Hex("#0097D6"),
	},
	toolbox.ToolTrafficStats: {
		icon:  icon(`<path d="M4 19h16"/><rect x="6" y="11" width="3" height="8" rx="1"/><rect x="11" y="7" width="3" height="12" rx="1"/><rect x="16" y="4" width="3" height="15" rx="1"/>`),
		color: s.Hex("#AA47BC"),
	},
}

func phoneToolVisualOf(id toolbox.ToolID, fallback s.Color) phoneToolVisual {
	if v, ok := phoneToolVisuals[id]; ok {
		return v
	}
	return phoneToolVisual{icon: tabToolbox, color: fallback}
}

func phoneToolAutoRun(id toolbox.ToolID) bool {
	return id == toolbox.ToolIPLookup || id == toolbox.ToolMediaUnlock || id == toolbox.ToolTrafficStats || id == toolbox.ToolNATTest
}

// phoneToolboxTab renders FishLine's mobile Bettbox-aligned Toolbox tab:
// a full-width hero Speed Test card over a responsive 2-column bento tile grid
// for all 12 diagnostic & crypto tools, styled natively in the active skin.
func (u *UI) phoneToolboxTab(p *pal) {
	tb := &u.toolbox
	ui.Column().Key("phone-toolbox").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.paper)).Children(func() {
		// Header: page title + compact Proxy/Direct toggle pill
		ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Padding(0, phoneX, 0, 0), s.Gap(space2)).Children(func() {
			phoneTitle(p, i18n.T("工具箱", "Toolbox")).Style(s.Grow(1))
			proxyOn := tb.useProxy.Get
			pb := ui.ButtonBase().Key("ptb-proxy").Role(ui.RoleToggleButton).Checked(proxyOn).
				Label(i18n.T("经代理执行", "Via proxy")).
				Style(
					s.Direction(s.Horizontal), s.Height(34), s.Padding(0, 12), s.Gap(6),
					s.Align(s.Center), s.Justify(s.Center), s.Radius(p.r(radiusPill)),
					s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair),
					s.Pressed(s.Background(p.hair2)),
					s.When(proxyOn, s.BorderColor(p.accent), s.Background(p.card.Mix(p.accent, .10))),
				).OnClick(func() { tb.useProxy.Set(!tb.useProxy.Peek()) })
			pb.Children(func() {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.NoShrink(true), s.Background(func() s.Color {
					if proxyOn() {
						return p.accent
					}
					return p.mute
				}))
				p.wordOf(func() string {
					if proxyOn() {
						return i18n.T("走代理", "Proxy")
					}
					return i18n.T("直连", "Direct")
				}).Style(s.FontSize(phoneTextMeta), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true))
			})
		})

		at := ui.NewScrollState()
		phoneTitleEdge(p, at)

		ui.ScrollView().Key("phone-toolbox-scroll").TrackScroll(at).
			Style(s.Grow(1), s.Basis(0), s.MinHeight(0), u.underTabs("toolbox", 0, space5)).
			Children(func() {
				ui.Column().Style(s.Padding(space2, phoneX, space3, phoneX), s.Gap(10)).Children(func() {
					// Subtle capability tagline
					ui.Text(i18n.T("12 项网络诊断、分流追踪、流媒体解锁与 Age 加密工具 · 直通本地内核", "12 built-in network diagnostics, routing, unlock & Age crypto tools · local core")).
						Style(s.FontSize(phoneTextMeta), s.TextColor(p.mute), s.LineHeight(leadText))

					// Bettbox-style Hero Wide Card (Speed Test)
					hero := toolbox.Catalog[0]
					u.phoneToolboxHeroCard(p, hero)

					// Bettbox-style 2-Column Adaptive Bento Grid for the remaining 11 tools
					ui.Box().Key("ptb-grid").Style(
						s.Columns(s.Repeat(2, s.Fr(1))),
						s.Gap(10),
						s.Align(s.Stretch),
					).Children(func() {
						for _, tool := range toolbox.Catalog[1:] {
							u.phoneToolboxTile(p, tool)
						}
					})
				})
			})
		if glassTabs() {
			u.tabEdge(p, "toolbox")
		}
	})
}

func (u *UI) phoneToolboxHeroCard(p *pal, meta toolbox.ToolMeta) {
	vis := phoneToolVisualOf(meta.ID, p.accent)
	badgeBg := p.card.Mix(vis.color, .15)
	if p.dark {
		badgeBg = p.card.Mix(vis.color, .22)
	}
	rad := p.r(radiusPanel)
	b := ui.ButtonBase().Key("ptb-card-"+string(meta.ID)).Label(i18n.T(meta.Zh, meta.En)).
		Style(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(82),
			s.Padding(14, 16), s.Gap(14), s.Align(s.Center),
			s.Radius(rad), s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.hair),
			s.Pressed(s.Background(p.hair2)),
		).OnClick(func() { u.openToolbox(meta.ID, phoneToolAutoRun(meta.ID)) })
	b.Children(func() {
		ui.Box().Style(
			s.Width(42), s.Height(42), s.NoShrink(true),
			s.Radius(p.r(12)), s.Background(badgeBg),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(vis.icon).Style(s.Width(22), s.Height(22), s.TextColor(vis.color))
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				p.word(i18n.T(meta.Zh, meta.En)).Style(s.FontSize(phoneTextHead), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
				ui.Box().Style(s.Padding(1, 6), s.Radius(p.r(radiusTag)), s.Background(badgeBg), s.NoShrink(true)).Children(func() {
					ui.Text(meta.Tag).Style(s.Font(actMono), s.FontSize(10), s.FontWeight(600), s.TextColor(vis.color), s.NoWrap(true))
				})
			})
			ui.Text(i18n.T(meta.DescZh, meta.DescEn)).Style(s.FontSize(phoneTextMeta), s.TextColor(p.mute), s.MaxLines(2), s.Ellipsis("…"), s.LineHeight(1.35))
		})
		phoneChevron(p.faint, false)
	})
}

func (u *UI) phoneToolboxTile(p *pal, meta toolbox.ToolMeta) {
	vis := phoneToolVisualOf(meta.ID, p.accent)
	badgeBg := p.card.Mix(vis.color, .14)
	if p.dark {
		badgeBg = p.card.Mix(vis.color, .22)
	}
	rad := p.r(radiusPanel)
	b := ui.ButtonBase().Key("ptb-card-"+string(meta.ID)).Label(i18n.T(meta.Zh, meta.En)).
		Style(
			s.Direction(s.Vertical), s.MinHeight(104), s.MinWidth(0),
			s.Padding(12, 12), s.Gap(8), s.Justify(s.SpaceBetween), s.Align(s.Stretch),
			s.Radius(rad), s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.hair),
			s.Pressed(s.Background(p.hair2)),
		).OnClick(func() { u.openToolbox(meta.ID, phoneToolAutoRun(meta.ID)) })
	b.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			ui.Box().Style(
				s.Width(30), s.Height(30), s.NoShrink(true),
				s.Radius(p.r(9)), s.Background(badgeBg),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(vis.icon).Style(s.Width(17), s.Height(17), s.TextColor(vis.color))
			})
			p.word(i18n.T(meta.Zh, meta.En)).Style(
				s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.ink),
				s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Basis(0), s.MinWidth(0),
			)
		})
		ui.Text(i18n.T(meta.DescZh, meta.DescEn)).Style(
			s.FontSize(phoneTextLabel), s.TextColor(p.mute),
			s.MaxLines(2), s.Ellipsis("…"), s.LineHeight(1.35),
		)
	})
}

// phoneToolboxDetail is the pushed full-screen mobile workbench for one tool.
func (u *UI) phoneToolboxDetail(p *pal, meta toolbox.ToolMeta) {
	c := ui.Current()
	tb := &u.toolbox
	vis := phoneToolVisualOf(meta.ID, p.accent)
	top := float32(space2)
	if u.phone.stacked {
		top = space3
	}
	ui.ScrollView().Key("phone-tb-detail:"+string(meta.ID)).
		Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(top, phoneX, space5, phoneX)).
		Children(func() {
			ui.Column().Style(s.Gap(12), s.MinWidth(0)).Children(func() {
				// Tool summary & Proxy/Direct switch row
				ui.Row().Style(
					s.Padding(12, 14), s.Gap(10), s.Align(s.Center),
					s.Radius(p.r(radiusPanel)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Box().Style(
						s.Width(36), s.Height(36), s.NoShrink(true),
						s.Radius(p.r(10)), s.Background(p.card.Mix(vis.color, .16)),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Icon(vis.icon).Style(s.Width(19), s.Height(19), s.TextColor(vis.color))
					})
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(i18n.T(meta.DescZh, meta.DescEn)).Style(s.FontSize(phoneTextMeta), s.TextColor(p.ink2), s.LineHeight(1.35))
					})
				})

				// Route channel switch (Proxy vs Direct)
				proxyOn := tb.useProxy.Get
				u.phoneSwitch(p, "ptb-detail-proxy", i18n.T("经本地 Mihomo 代理通道执行", "Route probe through local Mihomo proxy"), func() string {
					if proxyOn() {
						return i18n.T("当前：代理通道", "Current: Proxy")
					}
					return i18n.T("当前：本机直连", "Current: Direct")
				}, proxyOn, func() bool { return false }, tb.useProxy.Set)

				// Stacked mobile inputs
				u.phoneToolboxInputs(p, meta.ID)

				// Primary Run & Copy action buttons
				ui.Row().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
					phoneBtn(p, i18n.T("运行检测", "Run"), true).Key("tb-run").
						Disabled(tb.busy.Get).
						Style(s.Grow(1), s.Basis(0)).
						OnClick(u.execToolbox)
					phoneBtn(p, i18n.T("复制结果", "Copy"), false).Key("tb-copy").
						OnClick(func() {
							out := strings.TrimSpace(tb.output.Peek())
							if out == "" {
								return
							}
							u.copyClipboard(c, out, i18n.T("已复制工具箱输出结果", "Copied toolbox output"))
						})
				})

				// Age quick-save key action
				ui.Show(func() bool { return meta.ID == toolbox.ToolAgeTool && tb.lastSec.Get() != "" }, func() {
					ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
						phoneBtnSmall(p, i18n.T("保存私钥到设置", "Save secret key")).Key("tb-age-save").OnClick(func() {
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
						phoneBtnSmall(p, i18n.T("复制公钥", "Copy public key")).Key("tb-age-pub").OnClick(func() {
							u.copyClipboard(c, tb.lastPub.Peek(), i18n.T("已复制 Age 公钥", "Copied Age public key"))
						})
					})
				})

				// Error banner
				ui.Show(func() bool { return tb.errMsg.Get() != "" }, func() {
					ui.Box().Style(s.Padding(10, 12), s.Radius(p.r(radiusBox)), s.Background(p.signal.Alpha(.12)), s.BorderWidth(1), s.BorderColor(p.signal.Alpha(.35))).Children(func() {
						ui.Text(tb.errMsg.Get).Style(s.FontSize(phoneTextMeta), s.TextColor(p.signal), s.LineHeight(1.4))
					})
				})

				// Output result card
				ui.Column().Style(
					s.Padding(12, 14), s.MinHeight(160), s.Width(s.Fill),
					s.Radius(p.r(radiusPanel)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Text(func() string {
						if tb.busy.Get() {
							return i18n.T("正在执行，结果将实时返回，不阻塞主界面…", "Running asynchronously without blocking UI…")
						}
						if out := tb.output.Get(); out != "" {
							return out
						}
						return i18n.T("点击「运行检测」开始诊断。", "Tap Run to start diagnostics.")
					}).Style(s.Font(actMono), s.FontSize(phoneTextMeta), s.LineHeight(1.48), s.TextColor(p.ink))
				})
			})
		})
}

func (u *UI) phoneToolboxInputs(p *pal, id toolbox.ToolID) {
	tb := &u.toolbox
	field := func(key, label, placeholder string, sig *ui.Signal[string]) {
		ui.Column().Style(s.Gap(5), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			ui.Text(label).Style(s.FontSize(phoneTextMeta), s.FontWeight(500), s.TextColor(p.mute))
			ctlField(ui.TextInput(sig).Placeholder(placeholder).Key(key).Label(label), p, ctlL).Style(s.Width(s.Fill), s.Height(phoneTap))
		})
	}
	switch id {
	case toolbox.ToolSpeedTest:
		field("tb-speed-url", i18n.T("测速下载地址", "Download test URL"), toolbox.DefaultSpeedTestURL, tb.target)
	case toolbox.ToolRouteTrace:
		field("tb-trace-target", i18n.T("目标域名或 IP", "Target domain or IP"), "api.openai.com / 1.1.1.1", tb.target)
	case toolbox.ToolMRSLookup:
		field("tb-mrs-q", i18n.T("关键词 / 域名 / CIDR", "Keyword / domain / CIDR"), "openai / google / 192.168", tb.target)
	case toolbox.ToolDNSQuery:
		ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
			field("tb-dns-dom", i18n.T("域名", "Domain"), "www.gstatic.com", tb.target)
			field("tb-dns-srv", i18n.T("DNS 服务器 (UDP / DoH)", "DNS server (UDP / DoH)"), "223.5.5.5:53 / https://dns.alidns.com/dns-query", tb.secondary)
			qtypes := []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "HTTPS"}
			phoneSeg(p, qtypes[:4], qtypes[:4], tb.option.Get, func() bool { return false }, tb.option.Set)
		})
	case toolbox.ToolNATTest:
		field("tb-stun-srv", i18n.T("STUN 服务器", "STUN server"), toolbox.DefaultSTUNServers[0], tb.target)
	case toolbox.ToolLocalPing:
		field("tb-ping-target", i18n.T("HTTP URL 或 主机:端口", "HTTP URL or host:port"), "https://www.gstatic.com/generate_204", tb.target)
	case toolbox.ToolTraceroute:
		field("tb-tr-target", i18n.T("目标主机或 IP", "Target host or IP"), "1.1.1.1", tb.target)
	case toolbox.ToolIPerf:
		ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
			field("tb-iperf-host", i18n.T("iPerf3 服务器", "iPerf3 server"), "iperf.he.net", tb.target)
			field("tb-iperf-port", i18n.T("端口", "Port"), "5201", tb.secondary)
			u.phoneSwitch(p, "tb-iperf-rev", i18n.T("反向下载测试 (-R)", "Reverse download (-R)"), func() string {
				return i18n.T("开启测试下行带宽，关闭测试上行带宽", "On tests download; off tests upload")
			}, tb.reverse.Get, func() bool { return false }, tb.reverse.Set)
		})
	case toolbox.ToolAgeTool:
		ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
			phoneSeg(p,
				[]string{"keygen", "encrypt", "decrypt"},
				[]string{i18n.T("生成密钥", "Keygen"), i18n.T("加密", "Encrypt"), i18n.T("解密", "Decrypt")},
				tb.option.Get,
				func() bool { return false },
				tb.option.Set,
			)
			ui.Show(func() bool { return tb.option.Get() != "keygen" }, func() {
				ui.Column().Style(s.Gap(10), s.Width(s.Fill)).Children(func() {
					field("tb-age-keys", i18n.T("公钥 / 私钥 / 口令（解密留空自动用已存私钥）", "Public key, secret key, or passphrase"), "age1... / AGE-SECRET-KEY-1...", tb.secondary)
					ui.Column().Style(s.Gap(5), s.Width(s.Fill)).Children(func() {
						ui.Text(i18n.T("待处理配置内容", "Config payload")).Style(s.FontSize(phoneTextMeta), s.FontWeight(500), s.TextColor(p.mute))
						ui.TextAreaBase(tb.payload).
							Placeholder(i18n.T("粘贴 YAML 明文或 AGE 密文", "Paste YAML plaintext or AGE ciphertext")).
							Key("tb-age-payload").
							Style(s.Width(s.Fill), s.Height(120), s.Padding(10, 12), s.Radius(p.r(radiusBox)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair), s.Font(actMono), s.FontSize(phoneTextMeta), s.TextColor(p.ink))
					})
				})
			})
		})
	}
}
