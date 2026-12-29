package main

// Bettbox-style real-time Network / IP Detection card ("网络检测") for both
// Desktop Home and Mobile Home: displays live country flag, exit IP, privacy
// mask toggle, IP risk alert badge, manual refresh, and click-to-inspect detail.

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

type ipDetectUI struct {
	ip         *ui.Signal[string]
	country    *ui.Signal[string]
	region     *ui.Signal[string]
	city       *ui.Signal[string]
	colo       *ui.Signal[string]
	asn        *ui.Signal[string]
	org        *ui.Signal[string]
	source     *ui.Signal[string]
	fraudScore *ui.Signal[int]
	scoreKnown *ui.Signal[bool]
	nativeIP   *ui.Signal[bool]
	riskLevel  *ui.Signal[string]
	riskReason *ui.Signal[string]
	rttMs      *ui.Signal[int64]
	errMsg     *ui.Signal[string]
	loading    *ui.Signal[bool]
	masked     *ui.Signal[bool]
	riskAlert  *ui.Signal[bool]
	useProxy   *ui.Signal[bool]
	menuOpen   *ui.Signal[bool]

	gen     atomic.Int64
	started atomic.Bool
}

func newIPDetectUI() ipDetectUI {
	return ipDetectUI{
		ip:         ui.NewSignal(""),
		country:    ui.NewSignal(""),
		region:     ui.NewSignal(""),
		city:       ui.NewSignal(""),
		colo:       ui.NewSignal(""),
		asn:        ui.NewSignal(""),
		org:        ui.NewSignal(""),
		source:     ui.NewSignal(""),
		fraudScore: ui.NewSignal(0),
		scoreKnown: ui.NewSignal(false),
		nativeIP:   ui.NewSignal(false),
		riskLevel:  ui.NewSignal(""),
		riskReason: ui.NewSignal(""),
		rttMs:      ui.NewSignal[int64](0),
		errMsg:     ui.NewSignal(""),
		loading:    ui.NewSignal(false),
		masked:     ui.NewSignal(false),
		riskAlert:  ui.NewSignal(true),
		useProxy:   ui.NewSignal(true),
		menuOpen:   ui.NewSignal(false),
	}
}

func (d *ipDetectUI) applyResult(res toolbox.IPLookupResult) {
	d.ip.Set(res.IP)
	d.country.Set(strings.ToUpper(strings.TrimSpace(res.Country)))
	d.region.Set(res.Region)
	d.city.Set(res.City)
	d.colo.Set(res.Colo)
	d.asn.Set(res.ASN)
	d.org.Set(res.Org)
	d.source.Set(res.Source)
	d.fraudScore.Set(res.FraudScore)
	d.scoreKnown.Set(res.ScoreKnown)
	d.nativeIP.Set(res.NativeIP)
	d.riskLevel.Set(res.RiskLevel)
	d.riskReason.Set(res.RiskReason)
	d.rttMs.Set(res.RTTMs)
	d.errMsg.Set("")
}

func (d *ipDetectUI) isRisky() bool {
	if d.scoreKnown.Get() {
		return d.fraudScore.Get() >= 30 || !d.nativeIP.Get()
	}
	lvl := strings.ToLower(d.riskLevel.Get())
	return strings.Contains(lvl, "medium") || strings.Contains(lvl, "high") || strings.Contains(lvl, "datacenter")
}

// refreshLiveIP queries the live exit IP off the UI thread (fast geo phase
// followed by background Scamalytics risk enrichment) and updates both the
// Home Network Detection card and the Toolbox IP Lookup result cache.
func (u *UI) refreshLiveIP() {
	d := &u.ipDetect
	gen := d.gen.Add(1)
	d.errMsg.Set("")
	d.loading.Set(true)
	if u.app == nil {
		d.loading.Set(false)
		return
	}
	useProxy := d.useProxy.Peek()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		res, err := u.app.detectLiveIP(ctx, useProxy)
		if u.win == nil || d.gen.Load() != gen {
			return
		}
		u.win.Update(func() {
			if d.gen.Load() != gen {
				return
			}
			d.loading.Set(false)
			if err != nil {
				d.errMsg.Set(err.Error())
				return
			}
			d.applyResult(res)
			r := res
			u.toolbox.ipRes.Set(&r)
		})
		if err != nil || res.IP == "" || d.gen.Load() != gen {
			return
		}
		// Phase 2: enrich silently with Bettbox's Scamalytics risk intelligence
		// so tapping the Home IP card immediately opens full blacklist & proxy data.
		enrichCtx, enrichCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer enrichCancel()
		sc, scErr := u.app.enrichLiveIPRisk(enrichCtx, res.IP, useProxy)
		if scErr != nil || sc.IP == "" || u.win == nil || d.gen.Load() != gen {
			return
		}
		if sc.RTTMs == 0 {
			sc.RTTMs = res.RTTMs
		}
		if sc.Colo == "" {
			sc.Colo = res.Colo
		}
		if sc.Country == "" {
			sc.Country = res.Country
		}
		if sc.CountryName == "" {
			sc.CountryName = res.CountryName
		}
		if sc.Region == "" {
			sc.Region = res.Region
		}
		if sc.City == "" {
			sc.City = res.City
		}
		if sc.ASN == "" {
			sc.ASN = res.ASN
		}
		if sc.Org == "" {
			sc.Org = res.Org
		}
		u.win.Update(func() {
			if d.gen.Load() != gen {
				return
			}
			d.applyResult(sc)
			sr := sc
			u.toolbox.ipRes.Set(&sr)
		})
	}()
}

// watchLiveIP triggers live IP detection once on mount and re-probes whenever
// Takeover, routing Mode, or default exit node changes.
func (u *UI) watchLiveIP() {
	if u.app == nil {
		return
	}
	if u.ipDetect.started.CompareAndSwap(false, true) {
		ui.Current().Post(u.refreshLiveIP)
	}
	type netKey struct {
		on   bool
		mode string
		node string
	}
	current := func() netKey {
		sn := u.snap.Get()
		node := ""
		if rv := sn.Route(routes.Default); rv.ID != "" {
			node = rv.Node
		}
		return netKey{on: sn.Takeover.On, mode: sn.Mode, node: node}
	}
	ui.Watch(current, func(cur, prev netKey) {
		if cur != prev {
			u.refreshLiveIP()
		}
	})
}

var (
	ipGlobeIcon   = icon(`<circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3a13 13 0 0 1 0 18a13 13 0 0 1 0-18z"/>`)
	ipRefreshIcon = icon(`<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/>`)
	ipWarnIcon    = icon(`<path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><path d="M12 9v4"/><path d="M12 17h.01"/>`)
	ipEyeOffIcon  = icon(`<path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19"/><path d="m1 1 22 22"/>`)
)

// flagBadgeCC renders a crisp round SVG country flag for an ISO-2 code ("CN", "US", "HK")
// or a clean globe icon when the country is not yet known.
func flagBadgeCC(p *pal, cc string, size float32) ui.Element {
	cc = strings.ToUpper(strings.TrimSpace(cc))
	pic := flagSVG(cc)
	return ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Draw(func(pt *ui.Painter, r ui.Rect) {
		rad := r.W / 2
		switch {
		case pic != nil:
			pt.Image(pic, r, ui.Contain)
			pt.Border(r, p.ink.Alpha(.14), .75, rad)
		case cc != "":
			pt.Fill(r, p.hair2, rad)
			span := ui.Span{Text: cc, Style: s.Of(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.ink2))}
			l := pt.ShapeText(cc, span.Style, 0)
			pt.RichText(r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, 0, span)
			pt.Border(r, p.ink.Alpha(.12), .75, rad)
		default:
			pt.Fill(r, p.hair2, rad)
			inset := r.W * .2
			pt.Icon(ipGlobeIcon, ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - 2*inset, H: r.H - 2*inset}, p.accent)
		}
	})
}

func (u *UI) ipDisplayText() string {
	d := &u.ipDetect
	if d.loading.Get() {
		return i18n.T("正在检测…", "Detecting…")
	}
	ip := d.ip.Get()
	if ip == "" {
		if d.errMsg.Get() != "" {
			return i18n.T("检测超时 · 点击重试", "Timeout · retry")
		}
		return i18n.T("点击检测实时 IP", "Tap to detect IP")
	}
	if d.masked.Get() {
		return "•••.•••.•••.•••"
	}
	return ip
}

func (u *UI) ipMetaTag() string {
	d := &u.ipDetect
	var parts []string
	if cc := d.country.Get(); cc != "" {
		parts = append(parts, cc)
	}
	if city := d.city.Get(); city != "" {
		parts = append(parts, city)
	} else if colo := d.colo.Get(); colo != "" {
		parts = append(parts, colo)
	}
	if rtt := d.rttMs.Get(); rtt > 0 {
		parts = append(parts, fmt.Sprintf("%dms", rtt))
	}
	return strings.Join(parts, " · ")
}

// ipDetectSettingsPopover attaches Bettbox's compact gear menu to anchor:
// manual refresh, privacy IP mask, IP risk alert toggle, route channel toggle,
// and direct link to full IP & Risk Lookup.
func (u *UI) ipDetectSettingsPopover(p *pal, anchor ui.Element, side ui.Side) {
	d := &u.ipDetect
	ui.PopoverBase(anchor, d.menuOpen, func(panel ui.Element) {
		popFrame(panel, p)
		panel.Key("ipd-menu").Style(s.Padding(space1), s.Width(220), s.Margin(6, 0, 6, 0))
		row := func(key, label, trailing string, active bool, onClick func()) {
			ui.ButtonBase().Key(key).Label(label).
				Style(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(7, 10), s.Gap(space2),
					s.Align(s.Center), s.Radius(p.r(radiusInner)),
					s.Hover(s.Background(p.hover)),
					colorsFade(),
				).OnClick(onClick).Children(func() {
				ui.Text(label).Style(s.FontSize(textBody), s.FontWeight(500), s.TextColor(p.ink), s.Grow(1), s.Basis(0), s.MinWidth(0), s.SingleLine(true))
				if trailing != "" {
					col := p.mute
					if active {
						col = p.accent
					}
					ui.Text(trailing).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(col), s.NoWrap(true))
				}
			})
		}
		ui.Column().Style(s.Gap(2)).Children(func() {
			row("ipd-act-refresh", i18n.T("手动刷新检测", "Refresh now"), "", false, func() {
				d.menuOpen.Set(false)
				u.refreshLiveIP()
			})
			row("ipd-act-mask", i18n.T("IP 隐私保护", "Hide IP"), func() string {
				if d.masked.Get() {
					return i18n.T("已隐藏", "Hidden")
				}
				return i18n.T("显示", "Shown")
			}(), d.masked.Get(), func() {
				d.masked.Set(!d.masked.Peek())
			})
			row("ipd-act-risk", i18n.T("IP 风险提示", "Risk alert"), func() string {
				if d.riskAlert.Get() {
					return i18n.T("开启", "On")
				}
				return i18n.T("关闭", "Off")
			}(), d.riskAlert.Get(), func() {
				d.riskAlert.Set(!d.riskAlert.Peek())
			})
			row("ipd-act-chan", i18n.T("检测通道", "Probe route"), func() string {
				if d.useProxy.Get() {
					return i18n.T("代理", "Proxy")
				}
				return i18n.T("直连", "Direct")
			}(), d.useProxy.Get(), func() {
				d.useProxy.Set(!d.useProxy.Peek())
				u.refreshLiveIP()
			})
			ui.Box().Style(s.Height(1), s.Background(p.hair2), s.Margin(space1, space2))
			row("ipd-act-detail", i18n.T("查看完整 IP 详情", "Open IP Lookup"), "→", true, func() {
				d.menuOpen.Set(false)
				u.openToolbox(toolbox.ToolIPLookup, d.ip.Peek() == "")
			})
		})
	}, ui.Placement{Side: side, Align: s.End})
}

// homeIPDetectCard renders the Bettbox Screenshot-1 "网络检测" live IP card on
// Desktop Home (flag + title + gear + clean monospace IP + risk indicator).
func (u *UI) homeIPDetectCard(p *pal) {
	u.watchLiveIP()
	d := &u.ipDetect

	card := ui.Row().Key("home-ip-detect").Style(
		s.Gap(space2), s.Padding(5, 10), s.Align(s.Center), s.NoShrink(true),
		s.MinWidth(232), s.MaxWidth(310),
		s.Radius(p.r(radiusCard)), s.Background(p.card),
		s.BorderWidth(1), s.BorderColor(p.hair),
		s.Hover(s.BorderColor(p.ink2)),
		colorsFade(),
	)
	card.Children(func() {
		// Left clickable body: flag + "网络检测" + live IP
		body := ui.ButtonBase().Key("home-ip-open").
			Label(i18n.T("网络检测", "Network check")).
			Tooltip(i18n.T("点击查看完整出口 IP、归属地、ASN 与风险评级", "Click for full exit IP, geo, ASN, and risk report")).
			Style(s.Direction(s.Vertical), s.Gap(2), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Stretch)).
			OnClick(func() {
				if d.ip.Peek() == "" {
					u.refreshLiveIP()
					return
				}
				u.openToolbox(toolbox.ToolIPLookup, false)
			})
		body.Children(func() {
			// Top row: Country flag + "网络检测" + risk mark
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				ui.DynamicOn(d.country.Get, func(cc string) {
					flagBadgeCC(p, cc, 16)
				})
				p.word(i18n.T("网络检测", "Network")).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true))
				ui.Show(func() bool { return d.riskAlert.Get() && d.isRisky() }, func() {
					ui.Icon(ipWarnIcon).Style(s.Width(13), s.Height(13), s.TextColor(p.warn), s.NoShrink(true))
				})
				ui.Show(d.masked.Get, func() {
					ui.Icon(ipEyeOffIcon).Style(s.Width(12), s.Height(12), s.TextColor(p.mute), s.NoShrink(true))
				})
				ui.Text(u.ipMetaTag).Style(s.FontSize(textLabel), s.FontFeatures("tnum"), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			})
			// Bottom row: Monospace IP readout
			ui.DynamicOn(d.loading.Get, func(busy bool) {
				shimmer(
					ui.Text(u.ipDisplayText).Style(
						s.Font(actMono), s.FontSize(textRow), s.FontWeight(600),
						s.FontFeatures("tnum"), s.TextColor(p.ink),
						s.SingleLine(true), s.Ellipsis("…"),
					),
					busy, p,
				)
			})
		})

		// Right action icons: quick refresh + Bettbox gear menu
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.ButtonBase().Key("home-ip-refresh").
				Label(i18n.T("刷新 IP 检测", "Refresh IP check")).
				Tooltip(i18n.T("重新检测实时出口 IP", "Re-check live exit IP")).
				Style(s.Width(26), s.Height(26), s.Radius(p.r(radiusInner)), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)), colorsFade()).
				OnClick(u.refreshLiveIP).Children(func() {
				ui.Icon(ipRefreshIcon).Style(s.Width(14), s.Height(14), s.TextColor(p.ink2))
			})
			gearBtn := ui.ButtonBase().Key("home-ip-gear").
				Label(i18n.T("网络检测设置", "Network check settings")).
				Tooltip(i18n.T("隐私遮罩、风险提示与通道设置", "Privacy mask, risk alert, and route settings")).
				Style(s.Width(26), s.Height(26), s.Radius(p.r(radiusInner)), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(p.hover)), colorsFade()).
				OnClick(func() { d.menuOpen.Set(!d.menuOpen.Peek()) })
			gearBtn.Children(func() {
				ui.Icon(gear).Style(s.Width(14), s.Height(14), s.TextColor(p.ink2))
			})
			u.ipDetectSettingsPopover(p, gearBtn, ui.SideTop)
		})
	})
}

// phoneHomeIPDetectCard renders the compact Bettbox "网络检测" live IP bar on
// Mobile Home: flag + title + monospace IP + risk indicator + refresh + gear.
func (u *UI) phoneHomeIPDetectCard(p *pal) {
	u.watchLiveIP()
	d := &u.ipDetect

	ui.Row().Key("phone-ip-detect").Style(
		s.Width(s.Fill), s.Height(46), s.NoShrink(true),
		s.Padding(0, phoneX), s.Gap(space2), s.Align(s.Center),
		s.Background(p.card), s.BorderColor(p.hair2), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		ui.ButtonBase().Key("phone-ip-open").
			Label(i18n.T("网络检测", "Network check")).
			Style(s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.Gap(space2), s.Align(s.Center)).
			OnClick(func() {
				if d.ip.Peek() == "" {
					u.refreshLiveIP()
					return
				}
				u.openToolbox(toolbox.ToolIPLookup, false)
			}).Children(func() {
			ui.DynamicOn(d.country.Get, func(cc string) {
				flagBadgeCC(p, cc, 18)
			})
			p.word(i18n.T("网络检测", "Network")).Style(s.FontSize(phoneTextMeta), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true), s.NoShrink(true))
			ui.Show(func() bool { return d.riskAlert.Get() && d.isRisky() }, func() {
				ui.Icon(ipWarnIcon).Style(s.Width(14), s.Height(14), s.TextColor(p.warn), s.NoShrink(true))
			})
			ui.Spacer()
			ui.DynamicOn(d.loading.Get, func(busy bool) {
				shimmer(
					ui.Text(u.ipDisplayText).Style(
						s.Font(actMono), s.FontSize(phoneTextNote), s.FontWeight(600),
						s.FontFeatures("tnum"), s.TextColor(p.ink2),
						s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0),
					),
					busy, p,
				)
			})
		})
		ui.ButtonBase().Key("phone-ip-refresh").
			Label(i18n.T("刷新 IP 检测", "Refresh IP check")).
			Style(s.Width(32), s.Height(32), s.Radius(p.r(radiusPill)), s.Align(s.Center), s.Justify(s.Center), s.Pressed(s.Background(p.hair2)), s.NoShrink(true)).
			OnClick(u.refreshLiveIP).Children(func() {
			ui.Icon(ipRefreshIcon).Style(s.Width(16), s.Height(16), s.TextColor(p.ink2))
		})
		gearBtn := ui.ButtonBase().Key("phone-ip-gear").
			Label(i18n.T("网络检测设置", "Network check settings")).
			Style(s.Width(32), s.Height(32), s.Radius(p.r(radiusPill)), s.Align(s.Center), s.Justify(s.Center), s.Pressed(s.Background(p.hair2)), s.NoShrink(true)).
			OnClick(func() { d.menuOpen.Set(!d.menuOpen.Peek()) })
		gearBtn.Children(func() {
			ui.Icon(gear).Style(s.Width(16), s.Height(16), s.TextColor(p.ink2))
		})
		u.ipDetectSettingsPopover(p, gearBtn, ui.SideBottom)
	})
}
