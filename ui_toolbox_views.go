package main

// Dedicated Bettbox-identical full-page views for all 12 FishLine Toolbox tools.
// Every view is responsive across Desktop wide split layouts and Mobile stacked
// cards, strictly using FishLine's active skin palette and ui_design.go tokens.

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

var (
	tbBackIcon    = icon(`<path d="M19 12H5"/><path d="m12 19-7-7 7-7"/>`)
	tbPlayIcon    = icon(`<polygon points="6,4 20,12 6,20"/>`)
	tbStopIcon    = icon(`<rect x="6" y="6" width="12" height="12" rx="2"/>`)
	tbTargetIcon  = icon(`<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3"/>`)
	tbBranchIcon  = icon(`<path d="M16 3h5v5"/><path d="M8 3H3v5"/><path d="M12 22v-8.3a4 4 0 0 0-1.17-2.87L3 3"/><path d="M15 9l6-6"/>`)
	tbArrowNEIcon = icon(`<path d="M7 17 17 7"/><path d="M7 7h10v10"/>`)
	tbServerIcon  = icon(`<rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01"/>`)
	tbDownIcon    = icon(`<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>`)
	tbUpIcon      = icon(`<path d="M12 19V5"/><path d="m5 12 7-7 7 7"/>`)
	tbTimerIcon   = icon(`<circle cx="12" cy="13" r="8"/><path d="M12 9v4l2.5 1.5"/><path d="M10 2h4"/>`)
	tbPulseIcon   = icon(`<path d="M3 12h4l2.5-6 4 12 2.5-6H21"/>`)
	tbHistoryIcon = icon(`<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l3 2"/>`)
	tbInfoIcon    = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>`)
	tbCopyIcon    = icon(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	tbArrowRIcon  = icon(`<path d="M5 12h14"/><path d="m13 5 7 7-7 7"/>`)
)

// pillSegment renders a Bettbox-style full-width rounded segmented pill bar
// with a silky matched-geometry sliding selection highlight.
func pillSegment(p *pal, key string, ids, labels []string, current func() string, onChange func(string)) {
	ui.Row().Key("seg-"+key).Style(
		s.Width(s.Fill), s.Padding(space1), s.Gap(space1),
		s.Radius(p.r(radiusPill)), s.Background(p.hair2),
		s.Align(s.Center),
	).Children(func() {
		for i, id := range ids {
			itemID := id
			lbl := labels[i]
			on := func() bool { return current() == itemID }
			b := ui.ButtonBase().Key("seg-"+key+"-"+itemID).Label(lbl).
				Style(
					s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(36),
					s.Radius(p.r(radiusPill)), s.Align(s.Center), s.Justify(s.Center),
					s.Padding(0, space2),
					s.Pressed(s.Scale(.98)),
				).OnClick(func() { onChange(itemID) })
			b.Children(func() {
				ui.Show(on, func() {
					ui.Box().Key("seg-pill-"+key+"-"+itemID).Style(
						s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
						s.Radius(p.r(radiusPill)),
						s.Background(p.card.Mix(p.accent, .14)),
						s.BorderWidth(1), s.BorderColor(p.accent.Alpha(.28)),
						ui.Animate(&ui.Transition{Animation: tabPillAnim, Match: segPillMatch{key}, Colors: true, Radius: true}),
					).IgnoreInput(true).AccessHidden(true)
				})
				ui.Text(lbl).Style(
					s.FontSize(textBody), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"),
					s.TextColor(func() s.Color {
						if on() {
							return p.accent
						}
						return p.ink2
					}),
					colorsFade(),
				)
			})
		}
	})
}

// pillSearchBar renders Bettbox Screenshot-3's centered rounded pill input bar
// with leading icon, text input, and inline Run/Stop CTA pill.
func pillSearchBar(p *pal, key string, leadIcon *ui.SVG, placeholder string, sig *ui.Signal[string], actionLabel string, busy func() bool, onRun func()) {
	ui.Row().Key("pill-in-"+key).Style(
		s.Width(s.Fill), s.MinHeight(46), s.Padding(space1, space2, space1, space4),
		s.Gap(space2), s.Align(s.Center),
		s.Radius(p.r(radiusPill)), s.Background(p.card),
		s.BorderWidth(1), s.BorderColor(p.hair),
		s.Hover(s.BorderColor(p.ink2)),
		colorsFade(),
	).Children(func() {
		if leadIcon != nil {
			ui.Icon(leadIcon).Style(s.Width(18), s.Height(18), s.TextColor(p.ink2), s.NoShrink(true))
		}
		ui.TextInput(sig).Placeholder(placeholder).OnSubmit(onRun).Key(key).Label(placeholder).
			Style(
				s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(36),
				s.Background(s.Transparent), s.BorderWidth(0),
				s.FontSize(textRow), s.TextColor(p.ink),
			)
		ui.ButtonBase().Key("pill-go-"+key).Label(actionLabel).
			Style(
				s.Direction(s.Horizontal), s.Height(34), s.Padding(0, space4), s.Gap(space1),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Radius(p.r(radiusPill)),
				s.Background(func() s.Color {
					if busy() {
						return p.signal.Alpha(.16)
					}
					return p.card.Mix(p.accent, .16)
				}),
				s.Hover(s.Background(p.card.Mix(p.accent, .24))),
				s.Pressed(s.Scale(.97)),
				colorsFade(),
			).OnClick(onRun).Children(func() {
			ui.Text(func() string {
				if busy() {
					return i18n.T("停止", "Stop")
				}
				return actionLabel
			}).Style(
				s.FontSize(textBody), s.FontWeight(600), s.NoWrap(true),
				s.TextColor(func() s.Color {
					if busy() {
						return p.signal
					}
					return p.accent
				}),
			)
		})
	})
}

// metricSubCard renders Bettbox Screenshot-2's compact tinted metric tile.
// Value and unit are formatted as one clean text run so they never overlap on
// Android or Desktop CJK font shapers.
func metricSubCard(p *pal, ico *ui.SVG, tint s.Color, label string, value func() string, unit string) {
	metricSubCardActive(p, ico, tint, label, value, func() string { return unit }, nil)
}

func metricSubCardActive(p *pal, ico *ui.SVG, tint s.Color, label string, value, unit func() string, active func() bool) {
	iconBg := p.card.Mix(tint, .16)
	if p.dark {
		iconBg = p.card.Mix(tint, .24)
	}
	isActive := func() bool { return active != nil && active() }
	ui.Row().Style(
		s.Grow(1), s.Basis(0), s.MinWidth(132), s.Padding(space3, space3), s.Gap(space2),
		s.Align(s.Center), s.Radius(p.r(radiusPanel)), s.Background(p.hair2.Alpha(.65)),
		s.BorderWidth(1), s.BorderColor(p.hair2),
		s.When(isActive, s.Background(p.card.Mix(tint, .12)), s.BorderColor(tint.Alpha(.48))),
		colorsFade(),
	).Children(func() {
		ui.Box().Style(
			s.Width(32), s.Height(32), s.NoShrink(true),
			s.Radius(p.r(radiusPill)), s.Background(iconBg),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(ico).Style(s.Width(16), s.Height(16), s.TextColor(tint))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			ui.Text(label).Style(s.FontSize(textLabel), s.FontWeight(500), s.TextColor(p.mute), s.SingleLine(true))
			ui.Text(func() string {
				v := value()
				u := ""
				if unit != nil {
					u = unit()
				}
				if u != "" {
					return v + " " + u
				}
				return v
			}).Style(s.FontSize(textRow), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
		})
	})
}

// emptyStateCard renders Bettbox Screenshot-3's clean empty result card.
func emptyStateCard(p *pal, ico *ui.SVG, tint s.Color, title, sub string) {
	iconBg := p.card.Mix(tint, .15)
	if p.dark {
		iconBg = p.card.Mix(tint, .24)
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(space4, space5), s.Gap(space4), s.Align(s.Center),
		s.Radius(p.r(radiusLarge)), s.Background(p.card),
		s.BorderWidth(1), s.BorderColor(p.hair),
	).Children(func() {
		ui.Box().Style(
			s.Width(48), s.Height(48), s.NoShrink(true),
			s.Radius(p.r(radiusPill)), s.Background(iconBg),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(ico).Style(s.Width(24), s.Height(24), s.TextColor(tint))
		})
		ui.Column().Style(s.Gap(space1), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(textSection), s.FontWeight(600), s.TextColor(p.ink))
			ui.Text(sub).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.LineHeight(leadText))
		})
	})
}

func statusChip(p *pal, text string, col s.Color) {
	bg := p.card.Mix(col, .15)
	if p.dark {
		bg = p.card.Mix(col, .24)
	}
	ui.Box().Style(s.Padding(2, space2), s.Radius(p.r(radiusPill)), s.Background(bg), s.NoShrink(true)).Children(func() {
		ui.Text(text).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(col), s.NoWrap(true))
	})
}

// renderToolView dispatches to the dedicated Bettbox-style visual page for id.
func (u *UI) renderToolView(c *ui.Context, p *pal, id toolbox.ToolID, compact bool) {
	tb := &u.toolbox
	ui.Show(func() bool { return tb.errMsg.Get() != "" }, func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(space2, space3), s.Gap(space2), s.Align(s.Center),
			s.Radius(p.r(radiusCard)), s.Background(p.signal.Alpha(.12)),
			s.BorderWidth(1), s.BorderColor(p.signal.Alpha(.35)),
		).Children(func() {
			ui.Icon(ipWarnIcon).Style(s.Width(16), s.Height(16), s.TextColor(p.signal), s.NoShrink(true))
			ui.Text(tb.errMsg.Get).Style(s.FontSize(textMeta), s.TextColor(p.signal), s.LineHeight(leadText), s.Grow(1), s.Basis(0), s.MinWidth(0))
		})
	})

	switch id {
	case toolbox.ToolSpeedTest:
		u.viewSpeedTest(c, p, compact)
	case toolbox.ToolTraceroute:
		u.viewTraceroute(c, p, compact)
	case toolbox.ToolRouteTrace:
		u.viewRouteTrace(c, p, compact)
	case toolbox.ToolIPLookup:
		u.viewIPLookup(c, p, compact)
	case toolbox.ToolMRSLookup:
		u.viewMRSLookup(c, p, compact)
	case toolbox.ToolDNSQuery:
		u.viewDNSQuery(c, p, compact)
	case toolbox.ToolNATTest:
		u.viewNATTest(c, p, compact)
	case toolbox.ToolLocalPing:
		u.viewLocalPing(c, p, compact)
	case toolbox.ToolIPerf:
		u.viewIPerf(c, p, compact)
	case toolbox.ToolAgeTool:
		u.viewAgeTool(c, p, compact)
	case toolbox.ToolMediaUnlock:
		u.viewMediaUnlock(c, p, compact)
	case toolbox.ToolTrafficStats:
		u.viewTrafficStats(c, p, compact)
	}
}

// ---- 1. Speed Test (1:1 Bettbox Screenshot 2) ----

func (u *UI) viewSpeedTest(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolSpeedTest, p.accent)
	accent := vis.color

	// Responsive split: wide left hero card + right outbound/server info card
	ui.Row().Style(s.Width(s.Fill), s.Gap(space4), s.Wrap(true), s.Align(s.Start)).Children(func() {
		// Left Hero Card: Semicircular Gauge + Phase Steps + 2x2 Metric Tiles
		hero := ui.Row().Key("st-hero-card").Style(
			s.Grow(2), s.Basis(0), s.MinWidth(func() float32 {
				if compact {
					return 280
				}
				return 480
			}),
			s.Padding(space5, space5), s.Gap(space5), s.Wrap(true), s.Align(s.Center), s.Justify(s.Center),
			s.Radius(p.r(radiusLarge)), s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.hair),
		)
		hero.Children(func() {
			// Gauge + Start/Stop pill button
			ui.Column().Style(s.Align(s.Center), s.Gap(space3), s.NoShrink(true)).Children(func() {
				gSize := float32(232)
				if compact {
					gSize = 212
				}
				speedTestGauge(p, gSize, tb.speedLiveMbps.Get, tb.speedPhase.Get, tb.speedSpin.Get, accent)
				ui.ButtonBase().Key("st-start").
					Label(func() string {
						if tb.busy.Get() {
							return i18n.T("停止测速", "Stop test")
						}
						return i18n.T("开始测速", "Start test")
					}).
					Style(
						s.Direction(s.Horizontal), s.MinWidth(164), s.Height(42), s.Padding(0, space5), s.Gap(space2),
						s.Align(s.Center), s.Justify(s.Center), s.Radius(p.r(radiusPill)),
						s.Background(func() s.Color {
							if tb.busy.Get() {
								return p.signal.Alpha(.16)
							}
							return p.card.Mix(accent, .16)
						}),
						s.Hover(s.Background(p.card.Mix(accent, .24))),
						s.Pressed(s.Scale(.97)),
						colorsFade(),
					).OnClick(func() {
					if tb.busy.Peek() {
						u.cancelToolbox()
						return
					}
					u.execSpeedTest()
				}).Children(func() {
					ui.DynamicOn(tb.busy.Get, func(running bool) {
						if running {
							ui.Icon(tbStopIcon).Style(s.Width(14), s.Height(14), s.TextColor(p.signal))
							ui.Text(i18n.T("停止测速", "Stop test")).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.signal))
						} else {
							ui.Icon(tbPlayIcon).Style(s.Width(14), s.Height(14), s.TextColor(accent))
							ui.Text(i18n.T("开始测速", "Start test")).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(accent))
						}
					})
				})
			})

			// Right half of Hero Card: 3-step phase bar + 2x2 metric sub-cards
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(250), s.Gap(space4), s.Align(s.Stretch)).Children(func() {
				// 3-step progress indicator: ● 延迟 — ● 下载 — ● 上传 (Bettbox expanding active pill)
				phaseStep := func(stepID, label string, order int) {
					state := func() int {
						ph := tb.speedPhase.Get()
						cur := map[string]int{"": 0, "connecting": 1, "latency": 1, "download": 2, "upload": 3, "done": 4}[ph]
						if cur > order {
							return 2 // done
						}
						if cur == order {
							return 1 // active
						}
						return 0 // pending
					}
					ui.Row().Style(s.Gap(space1), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Box().Style(
							s.Width(func() float32 {
								if state() == 1 {
									return 16
								}
								return 7
							}),
							s.Height(7), s.Radius(p.r(radiusPill)),
							s.Background(func() s.Color {
								switch state() {
								case 2:
									return p.good
								case 1:
									return accent
								default:
									return p.faint
								}
							}),
							ui.Animate(&ui.Transition{Animation: motionShort, Colors: true, Width: true}),
						)
						ui.Text(label).Style(s.FontSize(textMeta), s.FontWeight(500), s.NoWrap(true), s.TextColor(func() s.Color {
							if state() > 0 {
								return p.ink
							}
							return p.mute
						}))
					})
				}
				ui.Row().Style(s.Gap(space2), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					phaseStep("latency", i18n.T("延迟", "Ping"), 1)
					ui.Box().Style(s.Width(20), s.Height(1), s.Background(p.hair))
					phaseStep("download", i18n.T("下载", "Download"), 2)
					ui.Box().Style(s.Width(20), s.Height(1), s.Background(p.hair))
					phaseStep("upload", i18n.T("上传", "Upload"), 3)
				})

				fmtMbps := func(sig *ui.Signal[float64]) func() string {
					return func() string {
						v := sig.Get()
						if v <= 0.01 {
							return "—"
						}
						if v >= 1000 {
							return fmt.Sprintf("%.2f", v/1000)
						}
						if v >= 10 {
							return fmt.Sprintf("%.1f", v)
						}
						return fmt.Sprintf("%.2f", v)
					}
				}
				unitMbps := func(sig *ui.Signal[float64]) func() string {
					return func() string {
						if sig.Get() >= 1000 {
							return "Gbps"
						}
						return "Mbps"
					}
				}
				fmtMs := func(sig *ui.Signal[float64]) func() string {
					return func() string {
						v := sig.Get()
						if v <= 0.01 {
							return "—"
						}
						return fmt.Sprintf("%.1f", v)
					}
				}
				unitMs := func(sig *ui.Signal[float64]) func() string {
					return func() string {
						if sig.Get() <= 0.01 {
							return ""
						}
						return "ms"
					}
				}

				// 2x2 Metric Sub-Cards (Download / Upload / Latency / Jitter)
				ui.Column().Style(s.Gap(space2)).Children(func() {
					ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
						metricSubCardActive(p, tbDownIcon, accent, i18n.T("下载", "Download"), fmtMbps(tb.speedDownMbps), unitMbps(tb.speedDownMbps), func() bool { return tb.speedPhase.Get() == "download" })
						metricSubCardActive(p, tbUpIcon, s.Hex("#8E5BD0"), i18n.T("上传", "Upload"), fmtMbps(tb.speedUpMbps), unitMbps(tb.speedUpMbps), func() bool { return tb.speedPhase.Get() == "upload" })
					})
					ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
						metricSubCardActive(p, tbTimerIcon, s.Hex("#2E7DD7"), i18n.T("延迟", "Latency"), fmtMs(tb.speedLatencyMs), unitMs(tb.speedLatencyMs), func() bool {
							ph := tb.speedPhase.Get()
							return ph == "connecting" || ph == "latency"
						})
						metricSubCardActive(p, tbPulseIcon, s.Hex("#00A3A3"), i18n.T("抖动", "Jitter"), fmtMs(tb.speedJitterMs), unitMs(tb.speedJitterMs), nil)
					})
				})
			})
		})

		// Right Info Card: Outbound Node, Route Rule, Speed Server + attribution note
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(260), s.Gap(space3)).Children(func() {
			ui.Column().Key("st-info-card").Style(
				s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space3),
				s.Radius(p.r(radiusLarge)), s.Background(p.card),
				s.BorderWidth(1), s.BorderColor(p.hair),
			).Children(func() {
				infoRow := func(ico *ui.SVG, label string, content func()) {
					ui.Row().Style(s.Gap(space3), s.Align(s.Center), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Width(86), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							ui.Icon(ico).Style(s.Width(15), s.Height(15), s.TextColor(p.mute))
							ui.Text(label).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.NoWrap(true))
						})
						ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(content)
					})
				}

				infoRow(tbArrowNEIcon, i18n.T("出站节点", "Outbound"), func() {
					ui.Text(func() string {
						out, _ := u.currentSpeedContext()
						return out
					}).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
				})
				infoRow(tbBranchIcon, i18n.T("路由规则", "Route"), func() {
					ui.Text(func() string {
						_, desc := u.currentSpeedContext()
						return desc
					}).Style(s.FontSize(textBody), s.FontWeight(500), s.TextColor(accent), s.SingleLine(true), s.Ellipsis("…"))
				})
				infoRow(tbServerIcon, i18n.T("测速服务器", "Server"), func() {
					ui.DynamicOn(tb.speedServerFlag.Get, func(cc string) {
						flagBadgeCC(p, cc, 16)
					})
					ui.Text(tb.speedServerName.Get).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
				})

				// Server selector chips directly inside the info card (Bettbox: Apple / Cloudflare / Speedtest / Custom)
				ui.Box().Style(s.Height(1), s.Background(p.hair2))
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for _, srv := range toolbox.DefaultSpeedServers {
						sv := srv
						on := func() bool { return tb.speedServerID.Get() == sv.ID }
						ui.ButtonBase().Key("st-srv-"+sv.ID).Label(sv.Name).
							Style(
								s.Direction(s.Horizontal), s.Gap(space1), s.Padding(4, space2), s.Align(s.Center),
								s.Radius(p.r(radiusPill)), s.Background(p.paper),
								s.BorderWidth(1), s.BorderColor(p.hair),
								s.When(on, s.BorderColor(accent), s.Background(p.card.Mix(accent, .14))),
								colorsFade(),
							).OnClick(func() {
							tb.speedServerID.Set(sv.ID)
							tb.speedServerName.Set(sv.Name)
							tb.speedServerFlag.Set(sv.Country)
							tb.target.Set(sv.DownloadURL)
						}).Children(func() {
							flagBadgeCC(p, sv.Country, 13)
							ui.Text(sv.Provider).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(func() s.Color {
								if on() {
									return accent
								}
								return p.ink2
							}), s.NoWrap(true))
						})
					}
					onCustom := func() bool { return tb.speedServerID.Get() == "custom" }
					ui.ButtonBase().Key("st-srv-custom").Label(i18n.T("自定义", "Custom")).
						Style(
							s.Padding(4, space2), s.Radius(p.r(radiusPill)), s.Background(p.paper),
							s.BorderWidth(1), s.BorderColor(p.hair),
							s.When(onCustom, s.BorderColor(accent), s.Background(p.card.Mix(accent, .14))),
							colorsFade(),
						).OnClick(func() {
						tb.speedServerID.Set("custom")
						tb.speedServerName.Set(i18n.T("自定义测速节点", "Custom server"))
						tb.speedServerFlag.Set("")
					}).Children(func() {
						ui.Text(i18n.T("自定义", "Custom")).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(func() s.Color {
							if onCustom() {
								return accent
							}
							return p.ink2
						}))
					})
				})

				ui.Show(func() bool { return tb.speedServerID.Get() == "custom" }, func() {
					ctlField(ui.TextInput(tb.target).Placeholder(toolbox.DefaultSpeedTestURL).Key("tb-speed-url").Label(i18n.T("自定义测速地址", "Custom speed test URL")), p, ctlM).Style(s.Width(s.Fill))
				})
			})

			// Attribution footnote matching Bettbox Screenshot 2
			ui.Row().Style(s.Gap(6), s.Align(s.Start), s.Padding(0, space1)).Children(func() {
				ui.Icon(tbInfoIcon).Style(s.Width(14), s.Height(14), s.TextColor(p.mute), s.NoShrink(true), s.Margin(2, 0, 0, 0))
				ui.Text(i18n.T("测速服务器由网络上公开的第三方提供，特别感谢 Apple、Cloudflare 以及 Speedtest by Ookla。", "Speed test endpoints are provided by public third-party CDNs including Apple, Cloudflare, and Speedtest by Ookla.")).
					Style(s.FontSize(textLabel), s.LineHeight(leadText), s.TextColor(p.mute), s.Grow(1), s.Basis(0), s.MinWidth(0))
			})
		})
	})

	// Speed Test History Section (expandable or when history exists)
	ui.Show(func() bool { return tb.speedHistoryOpen.Get() || len(tb.speedHistory.Get()) > 0 }, func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space2),
			s.Radius(p.r(radiusLarge)), s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.hair),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(space2)).Children(func() {
				ui.Icon(tbHistoryIcon).Style(s.Width(16), s.Height(16), s.TextColor(p.ink2))
				ui.Text(i18n.T("测速历史记录", "Speed Test History")).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.Grow(1))
			})
			ui.Dynamic(func() {
				hist := tb.speedHistory.Get()
				if len(hist) == 0 {
					ui.Text(i18n.T("暂无历史测速记录，点击「开始测速」后将自动保存本次结果。", "No history yet. Completed runs appear here automatically.")).
						Style(s.FontSize(textMeta), s.TextColor(p.mute))
					return
				}
				for i, rec := range hist {
					ui.Row().Key(fmt.Sprintf("sth-%d", i)).Style(
						s.Width(s.Fill), s.Padding(space2, space3), s.Gap(space3), s.Align(s.Center), s.Wrap(true),
						s.Radius(p.r(radiusBox)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair2),
					).Children(func() {
						ui.Text(rec.TestedAt.Format("15:04:05")).Style(s.Font(actMono), s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true))
						ui.Text(rec.ServerName).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true))
						ui.Spacer()
						ui.Text(fmt.Sprintf("↓ %.1f Mbps", rec.Mbps)).Style(s.Font(actMono), s.FontSize(textMeta), s.FontWeight(600), s.TextColor(accent), s.NoWrap(true))
						if rec.UploadMbps > 0 {
							ui.Text(fmt.Sprintf("↑ %.1f Mbps", rec.UploadMbps)).Style(s.Font(actMono), s.FontSize(textMeta), s.FontWeight(600), s.TextColor(s.Hex("#8E5BD0")), s.NoWrap(true))
						}
						ui.Text(fmt.Sprintf("%.0f ms", rec.LatencyMs)).Style(s.Font(actMono), s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true))
					})
				}
			})
		})
	})
}

// ---- 2. Traceroute (1:1 Bettbox Screenshot 3) ----

func (u *UI) viewTraceroute(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolTraceroute, p.accent)

	// Centered Bettbox column (max 760px on wide desktop, full width on mobile)
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(space3)).Children(func() {
			// Pill input bar: 🎯 域名或 IP 地址
			pillSearchBar(p, "tb-tr-target", tbTargetIcon,
				i18n.T("域名或 IP 地址", "Domain or IP address"),
				tb.target, i18n.T("开始追踪", "Trace"), tb.busy.Get, func() {
					if tb.busy.Peek() {
						u.cancelToolbox()
						return
					}
					u.execToolbox()
				})

			// 3-segment mode pill bar: 快速 | 标准 | 持续
			pillSegment(p, "tr-mode",
				[]string{"fast", "standard", "continuous"},
				[]string{i18n.T("快速", "Fast"), i18n.T("标准", "Standard"), i18n.T("持续", "Continuous")},
				func() string {
					m := tb.option.Get()
					if m != "fast" && m != "continuous" {
						return "standard"
					}
					return m
				},
				tb.option.Set,
			)

			// Result card (empty state matches Screenshot 3 verbatim; populated shows structured hop rows)
			ui.Dynamic(func() {
				res := tb.traceRes.Get()
				busy := tb.busy.Get()
				if res == nil || len(res.Hops) == 0 {
					sub := i18n.T("输入目标后开始追踪", "Enter a target to start tracing")
					if busy {
						sub = i18n.T("正在逐跳探测本机到目标的网络路径…", "Tracing network path hop by hop…")
					}
					emptyStateCard(p, tbBranchIcon, vis.color, i18n.T("追踪结果", "Trace Results"), sub)
					return
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space2),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(space2)).Children(func() {
						ui.Text(i18n.T("追踪结果", "Trace Results")).Style(s.FontSize(textSection), s.FontWeight(600), s.TextColor(p.ink))
						statusChip(p, fmt.Sprintf("%s · %d %s", res.Target, len(res.Hops), i18n.T("跳", "hops")), vis.color)
					})
					for _, h := range res.Hops {
						hopCol := p.good
						if h.Timeout {
							hopCol = p.mute
						} else if h.AvgRTTMs >= 160 {
							hopCol = p.signal
						} else if h.AvgRTTMs >= 70 {
							hopCol = p.warn
						}
						ui.Row().Key(fmt.Sprintf("hop-%d", h.Hop)).Style(
							s.Width(s.Fill), s.Padding(space2, space3), s.Gap(space3), s.Align(s.Center),
							s.Radius(p.r(radiusBox)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair2),
						).Children(func() {
							ui.Box().Style(s.Width(28), s.Height(24), s.Radius(p.r(radiusPill)), s.Background(p.hair2), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
								ui.Text(fmt.Sprintf("%02d", h.Hop)).Style(s.Font(actMono), s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.ink2))
							})
							addrTxt := h.Addr
							if h.Timeout {
								addrTxt = "* · " + i18n.T("请求超时", "Request timed out")
							}
							ui.Text(addrTxt).Style(s.Font(actMono), s.FontSize(textBody), s.FontWeight(600), s.TextColor(func() s.Color {
								if h.Timeout {
									return p.mute
								}
								return p.ink
							}), s.Grow(1), s.Basis(0), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
							if !h.Timeout && len(h.RTTs) > 0 {
								rttLabel := fmt.Sprintf("%.1f ms", h.AvgRTTMs)
								if h.AvgRTTMs < 1 {
									rttLabel = "<1 ms"
								}
								statusChip(p, rttLabel, hopCol)
							}
						})
					}
				})
			})

			// Muted ICMP explanation note matching Screenshot 3 verbatim
			ui.Row().Style(s.Gap(6), s.Align(s.Start), s.Padding(0, space1)).Children(func() {
				ui.Icon(tbInfoIcon).Style(s.Width(14), s.Height(14), s.TextColor(p.mute), s.NoShrink(true), s.Margin(2, 0, 0, 0))
				ui.Text(i18n.T("路由追踪不经过代理，直接从本机网卡发出 ICMP 报文，显示本地网络到目标的真实路径。无响应的跳通常是路由器不回复探测，不代表丢包", "Traceroute bypasses the proxy and sends ICMP probes directly from the local interface. Unresponsive hops usually mean routers drop ICMP probes and do not indicate packet loss.")).
					Style(s.FontSize(textLabel), s.LineHeight(leadText), s.TextColor(p.mute), s.Grow(1), s.Basis(0), s.MinWidth(0))
			})
		})
	})
}

// ---- 3. Route Trace ----

func (u *UI) viewRouteTrace(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolRouteTrace, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(space3)).Children(func() {
			pillSearchBar(p, "tb-trace-target", tbBranchIcon,
				i18n.T("输入域名、URL 或 IP（如 api.openai.com）", "Enter domain, URL, or IP (e.g. api.openai.com)"),
				tb.target, i18n.T("诊断命中", "Diagnose"), tb.busy.Get, u.execToolbox)

			// Quick preset domain chips
			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, dom := range []string{"api.openai.com", "google.com", "youtube.com", "github.com", "baidu.com", "1.1.1.1"} {
					d := dom
					ui.ButtonBase().Key("rt-q-"+d).Label(d).
						Style(s.Padding(4, space3), s.Radius(p.r(radiusPill)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair), s.Hover(s.BorderColor(vis.color)), colorsFade()).
						OnClick(func() {
							tb.target.Set(d)
							u.execToolbox()
						}).Children(func() {
						ui.Text(d).Style(s.Font(actMono), s.FontSize(textLabel), s.TextColor(p.ink2))
					})
				}
			})

			ui.Dynamic(func() {
				res := tb.routeRes.Get()
				if res == nil {
					emptyStateCard(p, tbBranchIcon, vis.color, i18n.T("路由命中结果", "Route Match Result"), i18n.T("输入任意域名或 IP，实时分析命中的规则集、策略组与当前出站节点", "Enter any domain or IP to inspect the matched rule, policy group, and exit node"))
					return
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space3),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(space2), s.Wrap(true)).Children(func() {
						ui.Text(res.Target).Style(s.Font(actMono), s.FontSize(textSection), s.FontWeight(600), s.TextColor(p.ink))
						if res.Matched {
							statusChip(p, i18n.T("规则命中", "Rule matched"), p.good)
						} else {
							statusChip(p, i18n.T("默认兜底", "Default fallback"), p.warn)
						}
						if res.Mode != "" {
							statusChip(p, strings.ToUpper(res.Mode), vis.color)
						}
					})
					ruleText := res.Rule
					if ruleText == "" {
						ruleText = "MATCH"
					}
					srcText := res.Source
					if srcText == "" {
						srcText = "default"
					}
					nodeText := res.Node
					if nodeText == "" {
						nodeText = "DIRECT"
					}
					ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
						metricSubCard(p, tbBranchIcon, vis.color, i18n.T("命中规则", "Matched Rule"), func() string { return ruleText }, "")
						metricSubCard(p, tbInfoIcon, p.ink2, i18n.T("规则来源", "Source"), func() string { return srcText }, "")
					})
					ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
						metricSubCard(p, tbServerIcon, p.accent, i18n.T("目标路由组", "Route Group"), func() string { return res.Route }, "")
						metricSubCard(p, tbArrowNEIcon, p.good, i18n.T("出站节点", "Exit Node"), func() string { return nodeText }, "")
					})
					if res.Note != "" {
						ui.Text(res.Note).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.LineHeight(leadText))
					}
				})
			})
		})
	})
}

// ---- 4. IP & Risk Lookup (Bettbox Scamalytics-Aligned IP Details) ----

var (
	ipCheckCircleIcon = icon(`<circle cx="12" cy="12" r="9"/><path d="m8.5 12.2 2.4 2.4 4.8-5.1"/>`)
	ipHollowDotIcon   = icon(`<circle cx="12" cy="12" r="7.5"/>`)
	ipAlertCircleIcon = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 8v4.5"/><path d="M12 16h.01"/>`)
)

func ipRiskCheckLabel(name string) string {
	switch name {
	case "Anonymizing VPN":
		return i18n.T("匿名 VPN", "Anonymizing VPN")
	case "Tor Exit Node":
		return i18n.T("Tor 出口节点", "Tor Exit Node")
	case "Server":
		return i18n.T("服务器", "Server")
	case "Public Proxy":
		return i18n.T("公共代理", "Public Proxy")
	case "Web Proxy":
		return i18n.T("Web 代理", "Web Proxy")
	case "Search Engine Robot":
		return i18n.T("搜索引擎爬虫", "Search Engine Robot")
	case "Datacenter":
		return i18n.T("数据中心 IP", "Datacenter IP")
	case "Proxy / VPN":
		return i18n.T("代理 / VPN", "Proxy / VPN")
	default:
		return name
	}
}

func ipRiskBadgeStyle(p *pal, res *toolbox.IPLookupResult) (label string, col s.Color) {
	if res.ScoreKnown {
		switch {
		case res.FraudScore >= 75:
			return i18n.T("极高风险", "Very High Risk"), p.signal
		case res.FraudScore >= 50:
			return i18n.T("高风险", "High Risk"), p.signal
		case res.FraudScore >= 25:
			return i18n.T("中风险", "Medium Risk"), p.warn
		default:
			return i18n.T("低风险", "Low Risk"), p.good
		}
	}
	low := strings.ToLower(res.RiskLevel)
	switch {
	case strings.Contains(low, "very high"):
		return i18n.T("极高风险", "Very High Risk"), p.signal
	case strings.Contains(low, "high"):
		return i18n.T("高风险", "High Risk"), p.signal
	case strings.Contains(low, "medium"), strings.Contains(low, "datacenter"):
		return i18n.T("中风险 · 机房 ASN", "Medium · Datacenter"), p.warn
	case strings.Contains(low, "low"):
		return i18n.T("低风险 · 住宅/ISP", "Low Risk · ISP"), p.good
	default:
		return i18n.T("风险未知", "Unknown Risk"), p.mute
	}
}

func ipCheckPill(p *pal, label string, hit *bool, hitCol s.Color) {
	flagged := hit != nil && *hit
	bg := p.hair2.Alpha(.72)
	border := p.hair2
	fg := p.ink
	ico := ipHollowDotIcon
	icoCol := p.ink2
	if flagged {
		bg = p.card.Mix(hitCol, .16)
		if p.dark {
			bg = p.card.Mix(hitCol, .25)
		}
		border = hitCol.Alpha(.38)
		fg = hitCol
		ico = ipAlertCircleIcon
		icoCol = hitCol
	}
	ui.Row().Style(
		s.Padding(space1, space3), s.Gap(6), s.Align(s.Center), s.NoShrink(true),
		s.Radius(p.r(radiusPill)), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border),
	).Children(func() {
		ui.Icon(ico).Style(s.Width(13), s.Height(13), s.TextColor(icoCol), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
	})
}

func (u *UI) viewIPLookup(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolIPLookup, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.Gap(space3)).Children(func() {
			// Custom IP query bar (blank = current exit IP)
			pillSearchBar(p, "tb-ip-q", ipGlobeIcon,
				i18n.T("输入任意 IP 查询（留空自动检测当前出口 IP）", "Enter any IP (leave blank for current exit IP)"),
				tb.target, i18n.T("查询检测", "Inspect"), tb.busy.Get, u.execToolbox)

			// Bettbox data-source selector
			pillSegment(p, "ip-src",
				[]string{"scamalytics", "ip-api", "geojs", "ipip"},
				[]string{"Scamalytics", "ip-api.com", "GeoJS", i18n.T("IPIP 国内", "IPIP CN")},
				tb.ipSource.Get,
				func(src string) {
					tb.ipSource.Set(src)
					tb.option.Set(src)
					if u.app != nil && !tb.busy.Peek() {
						u.execToolbox()
					}
				},
			)

			// Quick action bar
			ui.Row().Style(s.Gap(space2), s.Wrap(true), s.Align(s.Center)).Children(func() {
				button(p, i18n.T("立即检测出口 IP", "Detect Exit IP"), ctlPrimary, ctlM).Key("ip-run").Disabled(tb.busy.Get).OnClick(func() {
					tb.target.Set("")
					u.execToolbox()
				})
				btn(p, i18n.T("隐藏 / 显示 IP", "Toggle IP mask")).Key("ip-mask").OnClick(func() {
					u.ipDetect.masked.Set(!u.ipDetect.masked.Peek())
				})
				btn(p, i18n.T("对比直连 IP", "Compare Direct IP")).Key("ip-direct").Disabled(tb.busy.Get).OnClick(u.execDirectIPCompare)
			})

			ui.Dynamic(func() {
				res := tb.ipRes.Get()
				if res == nil {
					sub := i18n.T("点击「立即检测出口 IP」查看当前公网 IP、风控评分、黑名单标记、代理类型与归属运营商", "Click Detect Exit IP to inspect public IP, fraud score, blacklists, proxy types, and ISP details")
					if tb.busy.Get() {
						sub = i18n.T("正在通过所选数据源探测 IP 风险与归属详情…", "Querying IP risk intelligence and geolocation from the selected source…")
					}
					emptyStateCard(p, ipGlobeIcon, vis.color, i18n.T("IP 与风险检测", "IP & Risk Lookup"), sub)
					return
				}
				masked := u.ipDetect.masked.Get()
				ipText := res.IP
				if masked {
					ipText = "•••.•••.•••.•••"
				}
				riskLabel, riskCol := ipRiskBadgeStyle(p, res)

				// Top Hero Summary & Fraud Score Bar Card
				ui.Column().Key("ip-hero-card").Style(
					s.Width(s.Fill), s.Padding(space3, space4), s.Gap(space2),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Gap(space3), s.Align(s.Center), s.Wrap(true)).Children(func() {
						flagBadgeCC(p, res.Country, 36)
						ui.Column().Style(s.Gap(2), s.Grow(1), s.Basis(0), s.MinWidth(160)).Children(func() {
							ui.Text(ipText).Style(s.Font(actMono), s.FontSize(textTitle), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(p.ink))
							if res.RiskReason != "" {
								ui.Text(res.RiskReason).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"))
							}
						})
						statusChip(p, riskLabel, riskCol)
						if res.RTTMs > 0 {
							statusChip(p, fmt.Sprintf("%d ms", res.RTTMs), vis.color)
						}
					})
					if res.ScoreKnown {
						ui.Column().Style(s.Width(s.Fill), s.Gap(space1)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(space2)).Children(func() {
								ui.Text(i18n.T("风控评分", "Fraud Score")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
								ui.Text(fmt.Sprintf("%d / 100", res.FraudScore)).Style(s.Font(actMono), s.FontSize(textRow), s.FontWeight(700), s.FontFeatures("tnum"), s.TextColor(riskCol))
								ui.Spacer()
								ui.Text(i18n.T("0 为极净，100 为极高风险", "0 = clean, 100 = highest risk")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
							})
							ipRiskScoreBar(p, res.FraudScore)
						})
					}
				})

				// Card 1: Bettbox "机房或代理 / 黑名单标记 / 代理类型" Card
				ui.Column().Key("ip-risk-card").Style(
					s.Width(s.Fill), s.Padding(space3, space4), s.Gap(space3),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					// 1) 机房或代理
					ui.Column().Style(s.Width(s.Fill), s.Gap(space2)).Children(func() {
						ui.Text(i18n.T("机房或代理", "Hosting or Proxy")).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(p.mute))
						ui.Row().Style(s.Wrap(true), s.Gap(space2), s.Align(s.Center)).Children(func() {
							var flaggedHosting []string
							for _, dc := range res.Datacenter {
								if dc.Hit != nil && *dc.Hit {
									flaggedHosting = append(flaggedHosting, ipRiskCheckLabel(dc.Name))
								}
							}
							for _, pt := range res.ProxyTypes {
								if pt.Hit != nil && *pt.Hit {
									lbl := ipRiskCheckLabel(pt.Name)
									dup := false
									for _, cur := range flaggedHosting {
										if cur == lbl {
											dup = true
											break
										}
									}
									if !dup {
										flaggedHosting = append(flaggedHosting, lbl)
									}
								}
							}
							switch {
							case res.NativeIP && len(flaggedHosting) == 0:
								goodBg := p.card.Mix(p.good, .16)
								if p.dark {
									goodBg = p.card.Mix(p.good, .25)
								}
								ui.Row().Key("ip-native-badge").Style(
									s.Padding(space1, space3), s.Gap(6), s.Align(s.Center), s.NoShrink(true),
									s.Radius(p.r(radiusBox)), s.Background(goodBg),
									s.BorderWidth(1), s.BorderColor(p.good.Alpha(.30)),
								).Children(func() {
									ui.Icon(ipCheckCircleIcon).Style(s.Width(15), s.Height(15), s.TextColor(p.good), s.NoShrink(true))
									ui.Text(i18n.T("优质原生 IP", "Clean Native IP")).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.good), s.NoWrap(true))
								})
							case len(flaggedHosting) > 0:
								hit := true
								for _, lbl := range flaggedHosting {
									ipCheckPill(p, lbl, &hit, p.warn)
								}
							default:
								ui.Text(i18n.T("当前数据源未返回机房/代理标记，可切换 Scamalytics 查看完整风控", "This source does not report hosting/proxy flags; switch to Scamalytics for full intelligence")).
									Style(s.FontSize(textMeta), s.TextColor(p.mute), s.LineHeight(leadText))
							}
						})
					})

					// 2) 黑名单标记 (5 canonical pills: Firehol, IP2ProxyLite, IPsum, Spamhaus, X4Bnet Spambot)
					if len(res.Blacklists) > 0 {
						ui.Column().Style(s.Width(s.Fill), s.Gap(space2)).Children(func() {
							ui.Text(i18n.T("黑名单标记", "Blacklist Flags")).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(p.mute))
							ui.Row().Style(s.Wrap(true), s.Gap(space2)).Children(func() {
								for _, bl := range res.Blacklists {
									ipCheckPill(p, bl.Name, bl.Hit, p.signal)
								}
							})
						})
					}

					// 3) 代理类型 (6 canonical pills: 匿名 VPN, Tor 出口节点, 服务器, 公共代理, Web 代理, 搜索引擎爬虫)
					if len(res.ProxyTypes) > 0 {
						ui.Column().Style(s.Width(s.Fill), s.Gap(space2)).Children(func() {
							ui.Text(i18n.T("代理类型", "Proxy Types")).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(p.mute))
							ui.Row().Style(s.Wrap(true), s.Gap(space2)).Children(func() {
								for _, pt := range res.ProxyTypes {
									ipCheckPill(p, ipRiskCheckLabel(pt.Name), pt.Hit, p.warn)
								}
							})
						})
					}
				})

				// Card 2: Bettbox Geographic & ISP Detail Card
				countryText := strings.TrimSpace(res.CountryName)
				if countryText == "" {
					countryText = strings.TrimSpace(res.Country)
				}
				if countryText == "" {
					countryText = "—"
				}
				var locParts []string
				if r := strings.TrimSpace(res.Region); r != "" {
					locParts = append(locParts, r)
				}
				if ci := strings.TrimSpace(res.City); ci != "" && !strings.EqualFold(ci, strings.TrimSpace(res.Region)) {
					locParts = append(locParts, ci)
				}
				provinceCity := strings.Join(locParts, " · ")
				if provinceCity == "" {
					provinceCity = "—"
				}
				asnText := strings.TrimSpace(res.ASN)
				if asnText == "" {
					asnText = "—"
				}
				ispText := strings.TrimSpace(res.Org)
				if ispText == "" {
					ispText = "—"
				}

				ui.Column().Key("ip-geo-card").Style(
					s.Width(s.Fill), s.Padding(space3, space4), s.Gap(space2),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					// Row 1: 国家 / 地区 | 省份 / 城市
					ui.Row().Style(s.Width(s.Fill), s.Gap(space4), s.Wrap(true), s.Align(s.Start)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(140), s.Gap(space1)).Children(func() {
							ui.Text(i18n.T("国家 / 地区", "Country / Region")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
							ui.Row().Style(s.Gap(space2), s.Align(s.Center)).Children(func() {
								flagBadgeCC(p, res.Country, 20)
								ui.Text(countryText).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.LineHeight(leadText))
							})
						})
						ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(140), s.Gap(space1)).Children(func() {
							ui.Text(i18n.T("省份 / 城市", "State / City")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
							ui.Text(provinceCity).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.LineHeight(leadText))
						})
					})

					// Row 2: 归属 / ASN
					ui.Column().Style(s.Width(s.Fill), s.Gap(space1)).Children(func() {
						ui.Text(i18n.T("归属 / ASN", "ASN")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
						ui.Text(asnText).Style(s.Font(actMono), s.FontSize(textRow), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.ink))
					})

					// Row 3: 运营商
					ui.Column().Style(s.Width(s.Fill), s.Gap(space1)).Children(func() {
						ui.Text(i18n.T("运营商", "ISP / Carrier")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
						ui.Text(ispText).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.LineHeight(leadText))
					})

					// Optional Row 4: Cloudflare Edge Colo / Hostname when present
					if res.Colo != "" || res.Hostname != "" {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hair2))
						ui.Row().Style(s.Width(s.Fill), s.Gap(space4), s.Wrap(true)).Children(func() {
							if res.Colo != "" {
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(140), s.Gap(2)).Children(func() {
									ui.Text(i18n.T("接入边缘 (CF Colo)", "Edge Colo")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
									ui.Text(res.Colo).Style(s.Font(actMono), s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink2))
								})
							}
							if res.Hostname != "" {
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(140), s.Gap(2)).Children(func() {
									ui.Text(i18n.T("反向解析主机名", "Hostname")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
									ui.Text(res.Hostname).Style(s.Font(actMono), s.FontSize(textBody), s.TextColor(p.ink2), s.SingleLine(true), s.Ellipsis("…"))
								})
							}
						})
					}
				})

				// Footer: right-aligned Data Source provenance ("数据来源 Scamalytics" etc.)
				srcName := strings.TrimSpace(res.Source)
				if srcName == "" {
					srcName = "Multi-Source"
				}
				ui.Row().Key("ip-source-footer").Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(0, space1)).Children(func() {
					ui.Text(i18n.T("数据来源", "Data Source") + " " + srcName).
						Style(s.FontSize(textMeta), s.TextColor(p.mute))
				})
			})

			// Optional Direct IP Comparison Card
			ui.Dynamic(func() {
				dir := tb.ipDirectRes.Get()
				if dir == nil {
					return
				}
				ipText := dir.IP
				if u.ipDetect.masked.Get() {
					ipText = "•••.•••.•••.•••"
				}
				country := dir.CountryName
				if country == "" {
					country = dir.Country
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(space3, space4), s.Gap(space3), s.Align(s.Center), s.Wrap(true),
					s.Radius(p.r(radiusLarge)), s.Background(p.sheet), s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					flagBadgeCC(p, dir.Country, 24)
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(160)).Children(func() {
						ui.Text(i18n.T("本机直连对照 IP", "Direct Local Comparison IP")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
						ui.Text(ipText).Style(s.Font(actMono), s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink))
					})
					meta := strings.TrimSpace(strings.Join([]string{country, dir.City, dir.Org}, " · "))
					if dir.Source != "" {
						meta += " · " + dir.Source
					}
					ui.Text(meta).Style(s.FontSize(textMeta), s.TextColor(p.ink2))
				})
			})
		})
	})
}

// ---- 5. MRS / Rule Lookup ----

func (u *UI) viewMRSLookup(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolMRSLookup, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.Gap(space3)).Children(func() {
			pillSearchBar(p, "tb-mrs-q", vis.icon,
				i18n.T("搜索域名、IP CIDR 或规则关键词（如 openai / google）", "Search domain, IP CIDR, or rule keyword"),
				tb.target, i18n.T("搜索规则", "Search"), tb.busy.Get, u.execToolbox)

			pillSegment(p, "mrs-cat",
				[]string{"all", "user", "template", "ruleset"},
				[]string{i18n.T("全部", "All"), i18n.T("用户规则", "User"), i18n.T("路由模板", "Template"), i18n.T("规则集", "RuleSet")},
				tb.mrsFilter.Get, tb.mrsFilter.Set)

			ui.Dynamic(func() {
				all := tb.rulesRes.Get()
				flt := tb.mrsFilter.Get()
				var hits []toolbox.RuleMatch
				for _, h := range all {
					switch flt {
					case "user":
						if h.Source != "user" {
							continue
						}
					case "template":
						if !strings.HasPrefix(h.Source, "template:") {
							continue
						}
					case "ruleset":
						if !strings.HasPrefix(h.Source, "ruleset:") {
							continue
						}
					}
					hits = append(hits, h)
				}
				if len(hits) == 0 {
					emptyStateCard(p, vis.icon, vis.color, i18n.T("规则 / MRS 检索结果", "Rule / MRS Results"), i18n.T("输入关键词并点击「搜索规则」，快速定位用户规则、内置模板与本地规则集条目", "Enter a keyword to search active user rules, managed templates, and cached rule sets"))
					return
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space2),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(space2)).Children(func() {
						ui.Text(i18n.T("匹配条目", "Matched Entries")).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink))
						statusChip(p, fmt.Sprintf("%d", len(hits)), vis.color)
					})
					for i, h := range hits {
						col := vis.color
						if h.Source == "user" {
							col = p.accent
						} else if strings.HasPrefix(h.Source, "ruleset:") {
							col = s.Hex("#3B9C4A")
						}
						ui.Row().Key(fmt.Sprintf("mrs-%d", i)).Style(
							s.Width(s.Fill), s.Padding(space2, space3), s.Gap(space2), s.Align(s.Center), s.Wrap(true),
							s.Radius(p.r(radiusBox)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair2),
						).Children(func() {
							statusChip(p, h.Source, col)
							ui.Text(h.Rule).Style(s.Font(actMono), s.FontSize(textMeta), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(160), s.SingleLine(true), s.Ellipsis("…"))
							statusChip(p, h.Route, p.ink2)
						})
					}
				})
			})
		})
	})
}

// ---- 6. DNS Query ----

func (u *UI) viewDNSQuery(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolDNSQuery, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.Gap(space3)).Children(func() {
			pillSearchBar(p, "tb-dns-dom", vis.icon,
				i18n.T("输入查询域名（如 www.gstatic.com）", "Enter domain (e.g. www.gstatic.com)"),
				tb.target, i18n.T("查询", "Query"), tb.busy.Get, u.execToolbox)

			// Record type segmented pill bar
			qtypes := []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS", "HTTPS"}
			pillSegment(p, "dns-qt", qtypes, qtypes, tb.option.Get, tb.option.Set)

			// DNS Server presets + custom server input
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(space3, space4), s.Gap(space2),
				s.Radius(p.r(radiusLarge)), s.Background(p.card),
				s.BorderWidth(1), s.BorderColor(p.hair),
			).Children(func() {
				ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ui.Text(i18n.T("DNS 服务器", "DNS Server")).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.mute))
					presets := [][2]string{
						{"阿里 223.5.5.5", "223.5.5.5:53"},
						{"腾讯 119.29.29.29", "119.29.29.29:53"},
						{"Cloudflare 1.1.1.1", "1.1.1.1:53"},
						{"Google 8.8.8.8", "8.8.8.8:53"},
						{"AliDNS DoH", "https://dns.alidns.com/dns-query"},
						{"CF DoH", "https://cloudflare-dns.com/dns-query"},
					}
					for _, pr := range presets {
						lbl, addr := pr[0], pr[1]
						on := func() bool { return tb.secondary.Get() == addr }
						ui.ButtonBase().Key("dns-s-"+lbl).Label(lbl).
							Style(
								s.Padding(3, space2), s.Radius(p.r(radiusPill)), s.Background(p.paper),
								s.BorderWidth(1), s.BorderColor(p.hair),
								s.When(on, s.BorderColor(vis.color), s.Background(p.card.Mix(vis.color, .14))),
								colorsFade(),
							).OnClick(func() { tb.secondary.Set(addr) }).Children(func() {
							ui.Text(lbl).Style(s.FontSize(textLabel), s.FontWeight(500), s.TextColor(func() s.Color {
								if on() {
									return vis.color
								}
								return p.ink2
							}))
						})
					}
				})
				ctlField(ui.TextInput(tb.secondary).Placeholder("223.5.5.5:53 / https://dns.alidns.com/dns-query").Key("tb-dns-srv").Label(i18n.T("DNS 服务器", "DNS Server")), p, ctlM).Style(s.Width(s.Fill))
			})

			ui.Dynamic(func() {
				res := tb.dnsRes.Get()
				if res == nil {
					emptyStateCard(p, vis.icon, vis.color, i18n.T("DNS 解析记录", "DNS Records"), i18n.T("支持 UDP 与 DoH 加密查询，展示完整记录值、TTL 与响应耗时", "Supports UDP and DoH queries with structured answers, TTL, and latency"))
					return
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space2),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(space2), s.Wrap(true)).Children(func() {
						ui.Text(res.Domain).Style(s.Font(actMono), s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink))
						rcCol := p.good
						if res.RCode != "NOERROR" {
							rcCol = p.warn
						}
						statusChip(p, res.RCode, rcCol)
						statusChip(p, fmt.Sprintf("%d ms", res.RTT.Milliseconds()), vis.color)
						statusChip(p, fmt.Sprintf("%d %s", len(res.Records), i18n.T("条记录", "records")), p.ink2)
					})
					if len(res.Records) == 0 {
						ui.Text(i18n.T("该域名未返回对应类型的解析记录。", "No records returned for this query type.")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
						return
					}
					for i, rec := range res.Records {
						val := rec.Value
						ui.ButtonBase().Key(fmt.Sprintf("dns-r-%d", i)).Label(val).
							Style(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(space2, space3), s.Gap(space2), s.Align(s.Center),
								s.Radius(p.r(radiusBox)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair2),
								s.Hover(s.BorderColor(vis.color)), colorsFade(),
							).OnClick(func() {
							u.copyClipboard(c, val, i18n.T("已复制 DNS 记录", "Copied DNS record"))
						}).Children(func() {
							statusChip(p, rec.Type, vis.color)
							ui.Text(val).Style(s.Font(actMono), s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
							ui.Text(fmt.Sprintf("TTL %d", rec.TTL)).Style(s.Font(actMono), s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true))
						})
					}
				})
			})
		})
	})
}

// ---- 7. NAT / STUN Test ----

func (u *UI) viewNATTest(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolNATTest, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(space3)).Children(func() {
			pillSearchBar(p, "tb-stun-srv", vis.icon,
				toolbox.DefaultSTUNServers[0],
				tb.target, i18n.T("检测 NAT", "Probe NAT"), tb.busy.Get, u.execToolbox)

			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, srv := range toolbox.DefaultSTUNServers {
					sv := srv
					ui.ButtonBase().Key("nat-s-"+sv).Label(sv).
						Style(s.Padding(4, space3), s.Radius(p.r(radiusPill)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair), s.Hover(s.BorderColor(vis.color)), colorsFade()).
						OnClick(func() {
							tb.target.Set(sv)
							u.execToolbox()
						}).Children(func() {
						ui.Text(sv).Style(s.Font(actMono), s.FontSize(textLabel), s.TextColor(p.ink2))
					})
				}
			})

			ui.Dynamic(func() {
				res := tb.natRes.Get()
				if res == nil {
					emptyStateCard(p, vis.icon, vis.color, i18n.T("NAT 类型检测", "NAT Type Detection"), i18n.T("使用 RFC 5389 双 STUN 节点比对 UDP 映射端口，判定 Cone / Symmetric NAT", "Sends dual RFC 5389 STUN probes to classify Cone vs Symmetric NAT behavior"))
					return
				}
				natCol := p.good
				if !res.Reachable {
					natCol = p.signal
				} else if strings.Contains(strings.ToLower(res.NATType), "symmetric") {
					natCol = p.warn
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space5, space5), s.Gap(space3),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(space3), s.Wrap(true)).Children(func() {
						ui.Text(res.NATType).Style(s.FontSize(textSection), s.FontWeight(700), s.TextColor(natCol), s.Grow(1))
						statusChip(p, fmt.Sprintf("%d ms", res.RTT.Milliseconds()), vis.color)
					})
					ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
						m1 := res.Mapped1
						if m1 == "" {
							m1 = "—"
						}
						m2 := res.Mapped2
						if m2 == "" {
							m2 = "—"
						}
						metricSubCard(p, tbServerIcon, p.ink2, i18n.T("本机 UDP 端口", "Local Socket"), func() string { return res.LocalAddr }, "")
						metricSubCard(p, ipGlobeIcon, vis.color, i18n.T("主 STUN 映射", "STUN 1 Mapped"), func() string { return m1 }, "")
						metricSubCard(p, tbBranchIcon, p.accent, i18n.T("副 STUN 映射", "STUN 2 Mapped"), func() string { return m2 }, "")
					})
				})
			})
		})
	})
}

// ---- 8. Local Ping ----

func (u *UI) viewLocalPing(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolLocalPing, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(space3)).Children(func() {
			pillSearchBar(p, "tb-ping-target", vis.icon,
				"https://www.gstatic.com/generate_204",
				tb.target, i18n.T("开始 Ping", "Ping"), tb.busy.Get, u.execToolbox)

			pillSegment(p, "ping-cnt",
				[]string{"4", "8", "12"},
				[]string{i18n.T("4 次探测", "4 probes"), i18n.T("8 次探测", "8 probes"), i18n.T("12 次探测", "12 probes")},
				func() string {
					o := tb.option.Get()
					if o != "8" && o != "12" {
						return "4"
					}
					return o
				}, tb.option.Set)

			ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
				for _, preset := range [][2]string{
					{"Google 204", "https://www.gstatic.com/generate_204"},
					{"Cloudflare", "https://cp.cloudflare.com/generate_204"},
					{"Apple Captive", "http://captive.apple.com/hotspot-detect.html"},
					{"TCP 1.1.1.1:443", "1.1.1.1:443"},
				} {
					lbl, tgt := preset[0], preset[1]
					ui.ButtonBase().Key("ping-p-"+lbl).Label(lbl).
						Style(s.Padding(4, space3), s.Radius(p.r(radiusPill)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair), s.Hover(s.BorderColor(vis.color)), colorsFade()).
						OnClick(func() {
							tb.target.Set(tgt)
							u.execToolbox()
						}).Children(func() {
						ui.Text(lbl).Style(s.FontSize(textLabel), s.TextColor(p.ink2))
					})
				}
			})

			ui.Dynamic(func() {
				res := tb.pingRes.Get()
				if res == nil {
					emptyStateCard(p, vis.icon, vis.color, i18n.T("本机 Ping 统计", "Local Ping Metrics"), i18n.T("支持 HTTP 204 与 TCP 握手延迟探测，展示最小/平均/最大延迟、抖动与柱状图", "Probes HTTP 204 or TCP handshake latency with min/avg/max, jitter, and bar chart"))
					return
				}
				msStr := func(d time.Duration) func() string {
					return func() string { return fmt.Sprintf("%.1f", float64(d)/float64(time.Millisecond)) }
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space3),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
						metricSubCard(p, tbTimerIcon, vis.color, i18n.T("平均延迟", "Average"), msStr(res.Avg), "ms")
						metricSubCard(p, tbDownIcon, p.good, i18n.T("最小延迟", "Min"), msStr(res.Min), "ms")
						metricSubCard(p, tbUpIcon, p.warn, i18n.T("最大延迟", "Max"), msStr(res.Max), "ms")
						metricSubCard(p, tbPulseIcon, s.Hex("#00A3A3"), i18n.T("抖动 / 丢包", "Jitter / Loss"), func() string {
							return fmt.Sprintf("%.1fms · %.0f%%", float64(res.Jitter)/float64(time.Millisecond), res.LossPct)
						}, "")
					})
					if len(res.Samples) > 0 {
						pingBarChart(p, res.Samples, res.Avg)
					}
				})
			})
		})
	})
}

// ---- 9. iPerf3 ----

func (u *UI) viewIPerf(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolIPerf, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(760), s.Gap(space3)).Children(func() {
			ui.Row().Style(s.Gap(space2), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Grow(3), s.Basis(0), s.MinWidth(220)).Children(func() {
					pillSearchBar(p, "tb-iperf-host", vis.icon,
						i18n.T("iPerf3 服务器主机（如 iperf.he.net）", "iPerf3 server host (e.g. iperf.he.net)"),
						tb.target, i18n.T("开始基准", "Run"), tb.busy.Get, u.execToolbox)
				})
				ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(100)).Children(func() {
					ctlField(ui.TextInput(tb.secondary).Placeholder("5201").Key("tb-iperf-port").Label(i18n.T("端口", "Port")), p, ctlL).Style(s.Width(s.Fill), s.Height(46), s.Radius(p.r(radiusPill)))
				})
			})

			pillSegment(p, "iperf-dir",
				[]string{"send", "recv"},
				[]string{i18n.T("上行发送测试", "Upload (Client → Server)"), i18n.T("反向下载测试 (-R)", "Reverse Download (-R)")},
				func() string {
					if tb.reverse.Get() {
						return "recv"
					}
					return "send"
				},
				func(v string) { tb.reverse.Set(v == "recv") },
			)

			ui.Dynamic(func() {
				res := tb.iperfRes.Get()
				if res == nil {
					emptyStateCard(p, vis.icon, vis.color, i18n.T("iPerf3 吞吐结果", "iPerf3 Benchmark"), i18n.T("调用本地 iperf3 执行精确 TCP 带宽测试；未安装时自动回退为端口可达性与延迟检测", "Runs local iperf3 client benchmarks, falling back to TCP reachability if iperf3 is not installed"))
					return
				}
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space3),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
						metricSubCard(p, tbUpIcon, vis.color, i18n.T("上传吞吐", "Upload"), func() string { return fmt.Sprintf("%.2f", res.SentMbps) }, "Mbps")
						metricSubCard(p, tbDownIcon, p.accent, i18n.T("下载吞吐", "Download"), func() string { return fmt.Sprintf("%.2f", res.RecvMbps) }, "Mbps")
						metricSubCard(p, tbPulseIcon, p.warn, i18n.T("TCP 重传", "Retransmits"), func() string { return fmt.Sprintf("%d", res.Retransmits) }, "")
					})
					if res.Note != "" {
						ui.Text(res.Note).Style(s.FontSize(textMeta), s.TextColor(p.ink2), s.LineHeight(leadText))
					}
				})
			})
		})
	})
}

// ---- 10. Age Crypto ----

func (u *UI) viewAgeTool(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolAgeTool, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(820), s.Gap(space3)).Children(func() {
			// Mode selector keeps clear Chinese labels for both desktop & mobile tests
			keygenLbl := i18n.T("生成 X25519 密钥对", "Generate X25519 Key")
			if compact {
				keygenLbl = i18n.T("生成密钥", "Keygen")
			}
			pillSegment(p, "age-mode",
				[]string{"keygen", "encrypt", "decrypt"},
				[]string{keygenLbl, i18n.T("加密配置文本", "Encrypt Config"), i18n.T("解密配置文本", "Decrypt Config")},
				func() string {
					m := tb.option.Get()
					if m != "encrypt" && m != "decrypt" {
						return "keygen"
					}
					return m
				}, tb.option.Set)

			// Key / Payload inputs when encrypt or decrypt
			ui.Show(func() bool { return tb.option.Get() != "keygen" }, func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space3),
					s.Radius(p.r(radiusLarge)), s.Background(p.card),
					s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Column().Style(s.Gap(space1)).Children(func() {
						ui.Text(i18n.T("公钥 / 私钥 / 口令（解密留空则自动使用设置中的私钥）", "Recipient public key, secret key, or passphrase (empty decrypt uses saved keys)")).
							Style(s.FontSize(textLabel), s.TextColor(p.mute))
						ctlField(ui.TextInput(tb.secondary).Placeholder("age1... / AGE-SECRET-KEY-1... / passphrase").Key("tb-age-keys").Label(i18n.T("Age 密钥或口令", "Age key or passphrase")), p, ctlM).Style(s.Width(s.Fill))
					})
					ui.Column().Style(s.Gap(space1)).Children(func() {
						ui.Text(i18n.T("待处理配置内容", "Config payload")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
						ui.TextAreaBase(tb.payload).
							Placeholder(i18n.T("粘贴 YAML 明文或 -----BEGIN AGE ENCRYPTED FILE----- 密文", "Paste YAML plaintext or -----BEGIN AGE ENCRYPTED FILE----- ciphertext")).
							Key("tb-age-payload").
							Style(s.Width(s.Fill), s.Height(120), s.Padding(space2, space3), s.Radius(p.r(radiusBox)), s.Background(p.paper), s.BorderWidth(1), s.BorderColor(p.hair), s.Font(actMono), s.FontSize(textMeta), s.TextColor(p.ink))
					})
				})
			})

			// Primary execute & quick copy/save actions
			ui.Row().Style(s.Gap(space2), s.Wrap(true), s.Align(s.Center)).Children(func() {
				button(p, i18n.T("运行检测", "Run"), ctlPrimary, ctlM).Key("tb-run").Disabled(tb.busy.Get).OnClick(u.execToolbox)
				ui.Show(func() bool { return tb.lastSec.Get() != "" }, func() {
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
				})
			})

			// Dedicated X25519 Key Pair Cards when generated
			ui.Show(func() bool { return tb.lastPub.Get() != "" && tb.lastSec.Get() != "" }, func() {
				keyCard := func(key, title, val, copiedMsg string, tint s.Color) {
					ui.Row().Key(key).Style(
						s.Width(s.Fill), s.Padding(space3, space4), s.Gap(space3), s.Align(s.Center),
						s.Radius(p.r(radiusLarge)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair),
					).Children(func() {
						ui.Column().Style(s.Gap(2), s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
							ui.Text(title).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(tint))
							ui.Text(val).Style(s.Font(actMono), s.FontSize(textMeta), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"))
						})
						btn(p, i18n.T("复制", "Copy")).OnClick(func() { u.copyClipboard(c, val, copiedMsg) })
					})
				}
				ui.Column().Style(s.Gap(space2)).Children(func() {
					keyCard("age-pub-card", i18n.T("Age 公钥 (Recipient)", "Age Public Key"), tb.lastPub.Get(), i18n.T("已复制 Age 公钥", "Copied Age public key"), vis.color)
					keyCard("age-sec-card", i18n.T("Age 私钥 (请妥善保管)", "Age Secret Key"), tb.lastSec.Get(), i18n.T("已复制 Age 私钥", "Copied Age secret key"), p.warn)
				})
			})

			// Output preview card for encrypt/decrypt
			ui.Show(func() bool { return tb.output.Get() != "" && tb.lastPub.Get() == "" }, func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(space4, space4), s.Gap(space2),
					s.Radius(p.r(radiusLarge)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair),
				).Children(func() {
					ui.Text(tb.output.Get).Style(s.Font(actMono), s.FontSize(textMeta), s.LineHeight(leadCode), s.TextColor(p.ink))
				})
			})
		})
	})
}

// ---- 11. Media Unlock ----

func (u *UI) viewMediaUnlock(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolMediaUnlock, p.accent)

	ui.Column().Style(s.Width(s.Fill), s.Gap(space3)).Children(func() {
		ui.Row().Style(s.Gap(space3), s.Wrap(true), s.Align(s.Center)).Children(func() {
			button(p, i18n.T("开始全面检测", "Run Unlock Check"), ctlPrimary, ctlM).Key("unlock-run").Disabled(tb.busy.Get).OnClick(u.execToolbox)
			ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(240)).Children(func() {
				pillSegment(p, "unlock-cat",
					[]string{"all", "ai", "stream", "dev"},
					[]string{i18n.T("全部", "All"), i18n.T("AI 平台", "AI"), i18n.T("流媒体", "Streaming"), i18n.T("开发", "Dev")},
					tb.unlockFilter.Get, tb.unlockFilter.Set)
			})
		})

		ui.Dynamic(func() {
			items := tb.unlockRes.Get()
			if len(items) == 0 {
				sub := i18n.T("并发探测 OpenAI、Claude、Gemini、Netflix、Disney+、YouTube、TikTok 与 GitHub Copilot 区域解锁状态", "Concurrently checks region availability for AI and streaming platforms")
				if tb.busy.Get() {
					sub = i18n.T("正在并发检测 8 个平台解锁状态…", "Checking 8 platforms concurrently…")
				}
				emptyStateCard(p, vis.icon, vis.color, i18n.T("流媒体与 AI 解锁检测", "Media & AI Unlock"), sub)
				return
			}
			flt := tb.unlockFilter.Get()
			matchCat := func(name string) bool {
				switch flt {
				case "ai":
					return name == "OpenAI" || name == "Claude" || name == "Gemini"
				case "stream":
					return name == "Netflix" || name == "Disney+" || name == "YouTube" || name == "TikTok"
				case "dev":
					return name == "GitHub Copilot"
				default:
					return true
				}
			}
			unlocked := 0
			for _, it := range items {
				if it.Status == "Unlocked" {
					unlocked++
				}
			}
			ui.Row().Style(s.Gap(space2), s.Align(s.Center)).Children(func() {
				statusChip(p, fmt.Sprintf("%s %d / %d", i18n.T("已解锁", "Unlocked"), unlocked, len(items)), p.good)
			})
			ui.Row().Style(s.Wrap(true), s.Gap(space2)).Children(func() {
				for _, it := range items {
					if !matchCat(it.Service) {
						continue
					}
					stCol := p.mute
					stText := i18n.T("失败", "Failed")
					switch it.Status {
					case "Unlocked":
						stCol = p.good
						stText = i18n.T("已解锁", "Unlocked")
					case "Originals Only":
						stCol = p.warn
						stText = i18n.T("仅自制剧", "Originals")
					case "Restricted":
						stCol = p.signal
						stText = i18n.T("区域受限", "Restricted")
					}
					ui.Column().Key("mu-"+it.Service).Style(
						s.Grow(1), s.Basis(0), s.MinWidth(func() float32 {
							if compact {
								return 152
							}
							return 190
						}),
						s.MaxWidth(280), s.Padding(space3, space4), s.Gap(space2),
						s.Radius(p.r(radiusLarge)), s.Background(p.card),
						s.BorderWidth(1), s.BorderColor(p.hair),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(space2)).Children(func() {
							ui.Text(it.Service).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
							statusChip(p, stText, stCol)
						})
						ui.Row().Style(s.Align(s.Center), s.Gap(space2)).Children(func() {
							ui.Text(it.Detail).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
							if it.RTTMs > 0 {
								ui.Text(fmt.Sprintf("%dms", it.RTTMs)).Style(s.Font(actMono), s.FontSize(textLabel), s.TextColor(p.ink2), s.NoWrap(true))
							}
						})
					})
				}
			})
		})
	})
}

// ---- 12. Traffic Stats (Bettbox Screenshot-1 Donut Ring + Live KPIs) ----

func (u *UI) viewTrafficStats(c *ui.Context, p *pal, compact bool) {
	tb := &u.toolbox
	vis := phoneToolVisualOf(toolbox.ToolTrafficStats, p.accent)
	upCol := p.accent
	downCol := p.accent.Mix(p.paper, .48)
	if p.dark {
		downCol = p.accent.Mix(p.ink2, .45)
	}

	// Build a live snapshot from reactive tick + cached spent breakdown
	liveSnap := func() toolbox.TrafficSnapshot {
		if ts := tb.trafficRes.Get(); ts != nil {
			// Overlay live rate counters so numbers stay real-time!
			tk := u.tick.Get()
			out := *ts
			if tk.Down > 0 || tk.Up > 0 || tk.Active > 0 {
				out.DownRate, out.UpRate, out.ActiveConns = tk.Down, tk.Up, tk.Active
				if tk.TodayDown > out.TodayDown {
					out.TodayDown = tk.TodayDown
				}
				if tk.TodayUp > out.TodayUp {
					out.TodayUp = tk.TodayUp
				}
			}
			return out
		}
		tk := u.tick.Get()
		return toolbox.TrafficSnapshot{
			DownRate:    tk.Down,
			UpRate:      tk.Up,
			TodayDown:   tk.TodayDown,
			TodayUp:     tk.TodayUp,
			MonthDown:   tk.MonthDown,
			ActiveConns: tk.Active,
			Blocked:     tk.Blocked,
			Failed:      tk.Failed,
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(space4)).Children(func() {
		// Top Row: Bettbox Donut Ring Card + 2x2 KPI Cards
		ui.Row().Style(s.Width(s.Fill), s.Gap(space4), s.Wrap(true), s.Align(s.Stretch)).Children(func() {
			// Bettbox Screenshot-1 Donut Card
			ui.Column().Key("ts-donut-card").Style(
				s.Grow(1), s.Basis(0), s.MinWidth(270), s.Padding(space4, space5), s.Gap(space3),
				s.Radius(p.r(radiusLarge)), s.Background(p.card),
				s.BorderWidth(1), s.BorderColor(p.hair),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(space2)).Children(func() {
					ui.Icon(vis.icon).Style(s.Width(16), s.Height(16), s.TextColor(vis.color))
					ui.Text(i18n.T("流量统计", "Traffic Stats")).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.Grow(1))
					btn(p, i18n.T("刷新统计", "Refresh")).Key("ts-refresh").OnClick(u.execToolbox)
				})
				ui.Row().Style(s.Gap(space5), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					trafficDonutChart(p, 124,
						func() int64 { return liveSnap().TodayUp },
						func() int64 { return liveSnap().TodayDown },
						upCol, downCol,
					)
					ui.Column().Style(s.Gap(space2), s.NoShrink(true)).Children(func() {
						legend := func(col s.Color, label string, val func() string) {
							ui.Row().Style(s.Gap(space2), s.Align(s.Center)).Children(func() {
								ui.Box().Style(s.Width(14), s.Height(7), s.Radius(p.r(radiusPill)), s.Background(col))
								ui.Text(label).Style(s.FontSize(textMeta), s.TextColor(p.ink2), s.Width(36))
								ui.Text(val).Style(s.Font(actMono), s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink))
							})
						}
						legend(upCol, i18n.T("上传", "Up"), func() string { return toolbox.HumanBytes(liveSnap().TodayUp) })
						legend(downCol, i18n.T("下载", "Down"), func() string { return toolbox.HumanBytes(liveSnap().TodayDown) })
					})
				})
			})

			// 2x2 Live KPI Cards
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(280), s.Gap(space2), s.Justify(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
					metricSubCard(p, tbDownIcon, p.accent, i18n.T("实时下载", "Down Rate"), func() string { return toolbox.HumanBytes(liveSnap().DownRate) + "/s" }, "")
					metricSubCard(p, tbUpIcon, vis.color, i18n.T("实时上传", "Up Rate"), func() string { return toolbox.HumanBytes(liveSnap().UpRate) + "/s" }, "")
				})
				ui.Row().Style(s.Gap(space2), s.Wrap(true)).Children(func() {
					metricSubCard(p, tbPulseIcon, p.good, i18n.T("活跃连接", "Active Conns"), func() string { return fmt.Sprintf("%d", liveSnap().ActiveConns) }, "")
					metricSubCard(p, tbServerIcon, p.ink2, i18n.T("本月下载", "This Month"), func() string { return toolbox.HumanBytes(liveSnap().MonthDown) }, "")
				})
			})
		})

		// Bottom Row: Per-Route Breakdown + Top Hosts
		ui.Dynamic(func() {
			ts := liveSnap()
			if len(ts.ByRoute) == 0 && len(ts.TopHosts) == 0 {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(space4), s.Wrap(true), s.Align(s.Start)).Children(func() {
				if len(ts.ByRoute) > 0 {
					ui.Column().Style(
						s.Grow(1), s.Basis(0), s.MinWidth(270), s.Padding(space4, space4), s.Gap(space2),
						s.Radius(p.r(radiusLarge)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair),
					).Children(func() {
						ui.Text(i18n.T("分路由流量占比", "Usage by Route")).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink))
						for _, r := range ts.ByRoute {
							col := p.routeColor(r.ID)
							ui.Column().Key("ts-r-"+r.ID).Style(s.Gap(space1)).Children(func() {
								ui.Row().Style(s.Align(s.Center)).Children(func() {
									ui.Text(r.Name).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(p.ink), s.Grow(1))
									ui.Text(toolbox.HumanBytes(r.Bytes)).Style(s.Font(actMono), s.FontSize(textLabel), s.TextColor(p.mute))
								})
								meter(p, float32(r.Share), col, 5).Style(s.Width(s.Fill))
							})
						}
					})
				}
				if len(ts.TopHosts) > 0 {
					ui.Column().Style(
						s.Grow(1), s.Basis(0), s.MinWidth(270), s.Padding(space4, space4), s.Gap(space2),
						s.Radius(p.r(radiusLarge)), s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.hair),
					).Children(func() {
						ui.Text(i18n.T("热点主机排行", "Top Active Hosts")).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink))
						for i, h := range ts.TopHosts {
							ui.Row().Key(fmt.Sprintf("ts-h-%d", i)).Style(
								s.Width(s.Fill), s.Padding(space1, space2), s.Gap(space2), s.Align(s.Center),
								s.Radius(p.r(radiusBox)), s.Background(p.paper),
							).Children(func() {
								ui.Text(h.Host).Style(s.Font(actMono), s.FontSize(textMeta), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
								if h.App != "" {
									statusChip(p, h.App, p.ink2)
								}
								ui.Text(toolbox.HumanBytes(h.Bytes)).Style(s.Font(actMono), s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.accent), s.NoWrap(true))
							})
						}
					})
				}
			})
		})
	})
}

// currentSpeedContext returns live outbound node & routing description for the
// Speed Test right-hand info card without blocking on App locks.
func (u *UI) currentSpeedContext() (outbound, routeDesc string) {
	sn := u.snap.Get()
	proxyOn := u.toolbox.useProxy.Get()
	if !proxyOn || !sn.Takeover.On || sn.Mode == "direct" {
		if !sn.Takeover.On {
			return i18n.T("直连", "Direct"), i18n.T("未启动 · 直连测速", "Inactive · Direct test")
		}
		return i18n.T("直连", "Direct"), i18n.T("直连模式 · 本机测速", "Direct mode · Local test")
	}
	out := i18n.T("代理出口", "Proxy exit")
	if rv := sn.Route(routes.Default); rv.ID != "" {
		if rv.Direct {
			out = i18n.T("直连", "Direct")
		} else if rv.Node != "" {
			out = display(rv.Node)
		}
	}
	modeWord := i18n.T("规则模式", "Rule mode")
	if sn.Mode == "global" {
		modeWord = i18n.T("全局模式", "Global mode")
	}
	return out, modeWord + " · " + i18n.T("经代理测速", "Via proxy")
}
