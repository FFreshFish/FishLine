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
// modeled on Bettbox's ToolboxView while harmonizing with FishLine's skins.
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

// phoneToolboxTab renders FishLine's mobile Bettbox-identical Toolbox tab:
// a 2-column Bento grid where Speed Test spans full width with a subtle
// watermark icon, matching Bettbox's mobile layout natively in the active skin.
func (u *UI) phoneToolboxTab(p *pal) {
	tb := &u.toolbox
	ui.Column().Key("phone-toolbox").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.paper)).Children(func() {
		ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Padding(0, phoneX, 0, 0), s.Gap(space2)).Children(func() {
			phoneTitle(p, i18n.T("工具箱", "Toolbox")).Style(s.Grow(1))
			proxyOn := tb.useProxy.Get
			pb := ui.ButtonBase().Key("ptb-proxy").Role(ui.RoleToggleButton).Checked(proxyOn).
				Label(i18n.T("经代理执行", "Via proxy")).
				Style(
					s.Direction(s.Horizontal), s.Height(34), s.Padding(0, space3), s.Gap(6),
					s.Align(s.Center), s.Justify(s.Center), s.Radius(p.r(radiusPill)),
					s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair),
					s.Pressed(s.Background(p.hair2)),
					s.When(proxyOn, s.BorderColor(p.accent), s.Background(p.card.Mix(p.accent, .10))),
					colorsFade(),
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
				ui.Column().Style(s.Padding(space2, phoneX, space3, phoneX), s.Gap(space2)).Children(func() {
					ui.Text(i18n.T("12 项网络诊断、分流追踪、流媒体解锁与 Age 加密工具 · 直通本地内核", "12 built-in network diagnostics, routing, unlock & Age crypto tools · local core")).
						Style(s.FontSize(phoneTextMeta), s.TextColor(p.mute), s.LineHeight(leadText))

					// Bettbox-identical 2-Column Mobile Bento Grid (Speed Test wide spans 2 cols)
					ui.Dynamic(func() {
						sizes := tb.tileSizes.Get()
						ui.Box().Key("ptb-grid").Style(
							s.Columns(s.Repeat(2, s.Fr(1))),
							s.Gap(space2),
							s.Align(s.Stretch),
						).Children(func() {
							for _, tool := range toolbox.Catalog {
								u.bettboxBentoCard(p, tool, sizes[tool.ID], false, true)
							}
						})
					})
				})
			})
		if glassTabs() {
			u.tabEdge(p, "toolbox")
		}
	})
}

// phoneToolboxDetail is the pushed full-screen mobile page for one tool,
// rendering the exact same rich Bettbox visual gauges, pill bars, and cards.
func (u *UI) phoneToolboxDetail(p *pal, meta toolbox.ToolMeta) {
	c := ui.Current()
	tb := &u.toolbox
	top := float32(space2)
	if u.phone.stacked {
		top = space3
	}
	ui.ScrollView().Key("phone-tb-detail:"+string(meta.ID)).
		Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(top, phoneX, space5, phoneX)).
		Children(func() {
			ui.Column().Style(s.Gap(space3), s.MinWidth(0)).Children(func() {
				// Top compact route toggle + copy bar
				ui.Row().Style(s.Gap(space2), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					proxyOn := tb.useProxy.Get
					ui.ButtonBase().Key("ptb-detail-proxy").Role(ui.RoleToggleButton).Checked(proxyOn).
						Label(i18n.T("经代理执行", "Via proxy")).
						Style(
							s.Direction(s.Horizontal), s.Height(34), s.Padding(0, space3), s.Gap(6),
							s.Align(s.Center), s.Radius(p.r(radiusPill)), s.Background(p.card),
							s.BorderWidth(1), s.BorderColor(p.hair),
							s.When(proxyOn, s.BorderColor(p.accent), s.Background(p.card.Mix(p.accent, .12))),
							colorsFade(),
						).OnClick(func() { tb.useProxy.Set(!tb.useProxy.Peek()) }).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(radiusPill), s.Background(func() s.Color {
							if proxyOn() {
								return p.accent
							}
							return p.mute
						}))
						ui.Text(func() string {
							if proxyOn() {
								return i18n.T("当前：代理通道", "Current: Proxy")
							}
							return i18n.T("当前：本机直连", "Current: Direct")
						}).Style(s.FontSize(phoneTextMeta), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true))
					})
					ui.Spacer()
					ui.ButtonBase().Key("tb-copy").Label(i18n.T("复制结果", "Copy")).
						Style(
							s.Direction(s.Horizontal), s.Height(34), s.Padding(0, space3), s.Gap(space1),
							s.Align(s.Center), s.Radius(p.r(radiusPill)), s.Background(p.card),
							s.BorderWidth(1), s.BorderColor(p.hair), s.Pressed(s.Background(p.hair2)),
						).OnClick(func() {
						out := strings.TrimSpace(tb.output.Peek())
						if out == "" {
							return
						}
						u.copyClipboard(c, out, i18n.T("已复制工具箱输出结果", "Copied toolbox output"))
					}).Children(func() {
						ui.Icon(tbCopyIcon).Style(s.Width(14), s.Height(14), s.TextColor(p.ink2))
						ui.Text(i18n.T("复制", "Copy")).Style(s.FontSize(phoneTextMeta), s.FontWeight(500), s.TextColor(p.ink2))
					})
				})

				// Full Bettbox visual page adapted to mobile width
				u.renderToolView(c, p, meta.ID, true)
			})
		})
}
