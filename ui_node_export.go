package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/toolbox"
)

// copyClipboard writes text to the OS clipboard on the current UI context and
// shows a confirmation toast.
func (u *UI) copyClipboard(c *ui.Context, text, toastMsg string) {
	if c != nil {
		c.Clipboard().SetText(text)
	}
	if toastMsg != "" {
		u.toast(toastMsg)
	}
}

// copyNodeURI exports a single node from its provider store and copies its
// share URI (ss/vmess/vless/trojan/hysteria2/tuic/anytls/socks5/http/wireguard)
// to the clipboard, falling back to single-node YAML when the protocol has no
// standard URI scheme.
func (u *UI) copyNodeURI(c *ui.Context, n NodeView) {
	if u.app == nil {
		u.copyClipboard(c, n.Display, i18n.T("已复制节点名称：", "Copied node name: ")+n.Display)
		return
	}
	u.do(func() error {
		exp, err := u.app.exportNode(n.Provider, n.Name)
		if err != nil {
			return err
		}
		text := exp.URI
		msg := i18n.T("已复制节点链接：", "Copied node URI: ") + n.Display
		if text == "" {
			text = exp.YAML
			msg = i18n.T("该协议无标准分享链接，已复制 YAML：", "No standard URI for this protocol; copied YAML: ") + n.Display
		}
		if u.win != nil {
			u.win.Update(func() {
				if c != nil {
					c.Clipboard().SetText(text)
				}
				u.toasts.Update(func(m []string) []string { return append(m, msg) })
			})
		}
		return nil
	})
}

// copyNodeYAML exports a single node from its provider store and copies its
// clean single-node Clash/Mihomo YAML snippet to the clipboard.
func (u *UI) copyNodeYAML(c *ui.Context, n NodeView) {
	if u.app == nil {
		u.copyClipboard(c, n.Display, i18n.T("已复制节点名称：", "Copied node name: ")+n.Display)
		return
	}
	u.do(func() error {
		exp, err := u.app.exportNode(n.Provider, n.Name)
		if err != nil {
			return err
		}
		msg := i18n.T("已复制节点 YAML：", "Copied node YAML: ") + n.Display
		if u.win != nil {
			u.win.Update(func() {
				if c != nil {
					c.Clipboard().SetText(exp.YAML)
				}
				u.toasts.Update(func(m []string) []string { return append(m, msg) })
			})
		}
		return nil
	})
}

// nodeContextMenu builds the Bettbox-style right-click context menu for any
// proxy node (List row, Card tile, or Provider node row), supporting single-node
// clipboard export (URI / YAML / Name), quick latency test, and Toolbox jump.
func (u *UI) nodeContextMenu(c *ui.Context, m *ui.Menu, rid string, n NodeView) {
	skinMenu(m, palette())
	m.Item(i18n.T("导出节点链接到剪贴板 (URI)", "Copy node share URI")).
		Subtitle(i18n.T("导出单个节点为标准分享链接", "Export this single node as a share URI")).
		OnClick(func() { u.copyNodeURI(c, n) })
	m.Item(i18n.T("导出节点配置到剪贴板 (YAML)", "Copy node YAML")).
		Subtitle(i18n.T("导出单个节点为 Mihomo YAML 片段", "Export this single node as Mihomo YAML")).
		OnClick(func() { u.copyNodeYAML(c, n) })
	m.Item(i18n.T("复制节点名称", "Copy node name")).
		OnClick(func() { u.copyClipboard(c, n.Display, i18n.T("已复制节点名称：", "Copied node name: ")+n.Display) })
	m.Separator()
	m.Item(i18n.T("测试此节点延迟", "Test this node")).
		OnClick(func() {
			if u.app != nil {
				u.do(func() error { return u.app.testSingleNode(bg(), rid, n.Name) })
			}
		})
	m.Item(i18n.T("在工具箱检测出口 IP", "Check exit IP in Toolbox")).
		OnClick(func() {
			u.drawer.close()
			u.openToolbox(toolbox.ToolIPLookup, true)
		})
	m.Item(i18n.T("在工具箱检测流媒体解锁", "Check media unlock in Toolbox")).
		OnClick(func() {
			u.drawer.close()
			u.openToolbox(toolbox.ToolMediaUnlock, true)
		})
}

// setNodeCardView persists the List/Card node view preference.
func (u *UI) setNodeCardView(card bool) {
	u.changeRouting(func(st *settings.Settings) { st.NodeCardView = card }, nil)
}

// nodeViewToggle renders a compact native-themed 列表 / 卡片 view toggle button.
func (u *UI) nodeViewToggle(p *pal, key string) {
	card := func() bool { return u.shownSettings().NodeCardView }
	label := func() string {
		if card() {
			return i18n.T("卡片视图", "Cards")
		}
		return i18n.T("列表视图", "List")
	}
	b := ui.ButtonBase().Key(key).Role(ui.RoleToggleButton).Checked(card).Label(label).
		Tooltip(i18n.T("切换节点列表 / 卡片样式显示（右键节点可导出到剪贴板）", "Switch between List and Card node layout (right-click a node to export)")).
		OnClick(func() { u.setNodeCardView(!ui.Untrack(card)) })
	col := ctlFrame(b, p, ctlPlain, ctlS)
	onStyle := s.Of(s.BorderColor(p.ink), s.Background(p.card))
	if flat(p) {
		onStyle = s.Background(focusFill(p))
	}
	b.Style(s.When(card, onStyle)).Children(func() {
		ui.Text(label).Style(s.FontSize(textMeta), s.FontWeight(500), s.TextColor(col), s.NoWrap(true))
	})
}

// drawerNodeCards renders the drawer's nodes in Bettbox-style multi-column
// cards, strictly styled with FishLine's active skin palette tokens.
func (u *UI) drawerNodeCards(p *pal, rid string, rows *ui.Memo[[]drawRow]) {
	c := ui.Current()
	d := &u.drawer
	ui.ScrollView().Key("drawer-cards").Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).OnHover(d.hold.Set).Children(func() {
		ui.Dynamic(func() {
			list := rows.Get()
			type section struct {
				head, sub string
				items     []drawRow
			}
			var secs []section
			cur := section{}
			for _, r := range list {
				if r.head != "" {
					if len(cur.items) > 0 || cur.head != "" {
						secs = append(secs, cur)
					}
					cur = section{head: r.head, sub: r.sub}
					continue
				}
				cur.items = append(cur.items, r)
			}
			if len(cur.items) > 0 || cur.head != "" {
				secs = append(secs, cur)
			}
			ui.Column().Style(s.Padding(8, paneX, 16, paneX), s.Gap(10)).Children(func() {
				for si, sec := range secs {
					if sec.head != "" {
						ui.Row().Key(fmt.Sprintf("ch:%d:%s", si, sec.head)).Style(s.Padding(4, 2, 2, 2), s.Align(s.Baseline), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(sec.head).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink))
							ui.Text(sec.sub).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.mute))
						})
					}
					ui.Row().Key(fmt.Sprintf("cg:%d", si)).Style(s.Wrap(true), s.Gap(8), s.Align(s.Stretch)).Children(func() {
						for _, r := range sec.items {
							u.drawerNodeCard(c, p, rid, r)
						}
					})
				}
			})
		})
	})
}

// drawerNodeCard renders one Bettbox-style proxy card with native skin tokens,
// click-to-select, and right-click single-node export context menu.
func (u *UI) drawerNodeCard(c *ui.Context, p *pal, rid string, r drawRow) {
	n := r.n
	d := &u.drawer
	u.see(n.Name, ui.Untrack(func() string { return u.route(rid).Main.URL }))
	if site := d.site.Peek(); r.sites && site != "" {
		u.see(n.Name, site)
	}
	u.seePing(n.Name)

	hi := func() bool { return d.hi.Get() == r.i }
	borderCol := p.hair
	borderW := float32(1)
	bg := p.card
	if r.on {
		borderCol = p.accent
		borderW = 1.5
		bg = p.card.Mix(p.accent, .08)
	}
	card := ui.ButtonBase().Key("card:"+n.Name).Label(n.Display).
		Style(
			s.Direction(s.Vertical), s.Gap(6), s.Padding(10, 12),
			s.Width(222), s.Grow(1), s.MinWidth(198), s.MaxWidth(280),
			s.Radius(p.r(radiusCard)), s.Background(bg),
			s.BorderWidth(borderW), s.BorderColor(borderCol),
			s.Hover(s.Background(p.hover), s.BorderColor(p.ink2)),
			s.When(hi, s.BorderColor(p.ink)),
		).
		Tooltip(fmt.Sprintf(i18n.T("%s · 右键可导出节点到剪贴板", "%s · Right-click to export node to clipboard"), display(n.Name))).
		OnClick(func() { u.pickDrawn(rid, n.Name) }).
		ContextMenu(func(m *ui.Menu) { u.nodeContextMenu(c, m, rid, n) })

	card.Children(func() {
		// Top row: Flag + Node Name + Active Indicator
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			flagBadge(p, nodeFlag(n), 14)
			shimmer(ui.Text(n.Display).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)), r.sw, p)
			switch {
			case r.on && r.fixed:
				ui.Icon(checkIcon).Style(s.Width(13), s.Height(13), s.TextColor(p.accent), s.NoShrink(true))
			case r.on:
				ui.Text("◆").Style(s.FontSize(textLabel), s.TextColor(p.accent), s.NoShrink(true))
			}
		})
		// Middle row: Protocol badge + Provider + UDP status
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			proto := strings.ToUpper(protoShort(n.Type))
			if proto == "" {
				proto = "PROXY"
			}
			ui.Box().Style(s.Padding(1, 5), s.Radius(p.r(radiusTag)), s.Background(p.hair2), s.NoShrink(true)).Children(func() {
				ui.Text(proto).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true))
			})
			if n.UDP {
				ui.Box().Style(s.Padding(1, 5), s.Radius(p.r(radiusTag)), s.Background(p.hair2), s.NoShrink(true)).Children(func() {
					ui.Text("UDP").Style(s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true))
				})
			}
			ui.Text(r.from).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0))
		})
		// Bottom row: Stability bars + Ping + True-connection delay
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			if hist := n.History; len(hist) > 0 && !r.testing {
				stabilityBars(p, hist[max(0, len(hist)-6):], 3, 10)
			} else {
				ui.Text(placeName(n)).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			}
			ui.Spacer()
			if n.Ping > 0 {
				ui.Text(fmt.Sprintf("P %s", fmtMs(n.Ping, true))).Style(s.FontSize(textLabel), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true))
			}
			switch {
			case r.testing && !n.Tested:
				ui.Text("…").Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.mute), s.NoWrap(true))
			case p.timedOut(n.Delay, n.Tested):
				failedDelay(p, n, 11)
			default:
				ui.Text(fmtDelay(n)).Style(s.FontSize(textMeta), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(delayColor(p, n.Delay, n.Tested)), s.NoWrap(true))
			}
		})
	})
}

// provNodeCards renders the Providers page's nodes as a responsive Bettbox-style
// card grid with enable/disable ticks and right-click single-node export.
func (u *UI) provNodeCards(p *pal, items *ui.Memo[[]provTableItem], side float32) {
	c := ui.Current()
	ui.ScrollView().Key("prov-cards").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(8, side, 18, side)).Children(func() {
		ui.Dynamic(func() {
			list := items.Get()
			if len(list) == 0 {
				ui.Text(i18n.T("没有符合条件的节点。", "No node matches.")).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Padding(10, 4))
				return
			}
			type sec struct {
				head    bool
				group   string
				key     string
				members []provNode
				nodes   []provNode
			}
			var secs []sec
			cur := sec{}
			for _, it := range list {
				if it.head {
					if cur.head || len(cur.nodes) > 0 {
						secs = append(secs, cur)
					}
					cur = sec{head: true, group: it.group, key: it.key, members: it.members}
					continue
				}
				cur.nodes = append(cur.nodes, it.r)
			}
			if cur.head || len(cur.nodes) > 0 {
				secs = append(secs, cur)
			}
			ui.Column().Style(s.Gap(10)).Children(func() {
				for si, sc := range secs {
					if sc.head {
						u.provGroupRow(p, sc.group, sc.key, sc.members)
					}
					if len(sc.nodes) == 0 {
						continue
					}
					ui.Row().Key(fmt.Sprintf("pcg:%d", si)).Style(s.Wrap(true), s.Gap(8), s.Align(s.Stretch), expandRevealMotion()).Children(func() {
						for _, r := range sc.nodes {
							u.provNodeCard(c, p, r)
						}
					})
				}
			})
		})
	})
}

// provNodeCard draws one node card inside the Providers page.
func (u *UI) provNodeCard(c *ui.Context, p *pal, r provNode) {
	n := r.n
	bg := p.card
	border := p.hair
	if r.used > 0 && !r.hidden {
		border = p.accent
		bg = p.card.Mix(p.accent, .06)
	}
	card := ui.Box().Key("pcard:"+n.Name).Style(
		s.Direction(s.Vertical), s.Gap(6), s.Padding(10, 12),
		s.Width(228), s.Grow(1), s.MinWidth(200), s.MaxWidth(288),
		s.Radius(p.r(radiusCard)), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border),
	).ContextMenu(func(m *ui.Menu) { u.nodeContextMenu(c, m, routes.Default, n) })

	if !r.hidden {
		ui.Show(card.InView(ui.InViewOptions{}).Get, func() {
			u.seeOn("providers", n.Name, ui.Untrack(func() string { return u.route("default").Main.URL }))
			u.seePingOn("providers", n.Name)
		})
	}

	card.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			if r.ticks() {
				label := i18n.T("不再使用", "Take out of use")
				if r.hidden {
					label = i18n.T("恢复使用", "Bring back into use")
				}
				ui.ButtonBase().Key("ck").Style(s.Width(18), s.Height(18), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Label(label).
					OnClick(func() {
						if r.hidden {
							u.provRestore(n.Name)
						} else {
							u.provHide(n.Name, n.Display)
						}
					}).Children(func() { provCheckMark(p, !r.hidden, false) })
			}
			if !r.hidden {
				flagBadge(p, nodeFlag(n), 14)
			}
			nameCol := p.ink
			if r.hidden {
				nameCol = p.mute
			}
			ui.Text(n.Display).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(nameCol), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).
				Tooltip(fmt.Sprintf(i18n.T("%s · 右键可导出节点到剪贴板", "%s · Right-click to export node to clipboard"), n.Display))
		})
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			if !r.hidden {
				proto := strings.ToUpper(protoShort(n.Type))
				if proto == "" {
					proto = strings.ToUpper(n.Type)
				}
				ui.Box().Style(s.Padding(1, 5), s.Radius(p.r(radiusTag)), s.Background(p.hair2), s.NoShrink(true)).Children(func() {
					ui.Text(proto).Style(s.FontSize(textLabel), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true))
				})
				ui.Text(placeName(n)).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0))
			} else {
				ui.Text(i18n.T("已停用", "Disabled")).Style(s.FontSize(textLabel), s.TextColor(p.mute))
			}
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			if !r.hidden && len(n.History) > 0 {
				provHistory(p, n.History)
			}
			ui.Spacer()
			if !r.hidden {
				switch {
				case p.timedOut(n.Delay, n.Tested):
					failTag(p, fmtDelay(n), 11)
				default:
					ui.Text(fmtDelay(n)).Style(s.FontSize(textMeta), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(delayColor(p, n.Delay, n.Tested)), s.NoWrap(true))
				}
			}
		})
	})
}
