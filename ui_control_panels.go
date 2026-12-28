package main

// Extracted from ui_control.go (lines 983-2074) during FishLine architecture modularization.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
)

// ---- 分组出口 ----

func groupsWord() string { return i18n.T("分组出口", "Group exits") }

// groupsHead is the cell's title, and what leads on.
func (u *UI) groupsHead(p *pal, title, more string, do func()) {
	ui.Row().Key("groups-head").Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.Height(28)).Children(func() {
		boardKicker(p, "groups", title, false)
		if more != "" {
			ui.Spacer()
			link(p, more, do).Style(s.NoShrink(true))
		}
	})
}

// groupsNormal is 分组出口 on the board: in the rule mode the groups that
// leave by a node of their own, each with it; in the global mode the nodes
// that answer fastest, as there is one exit to choose. A locked group keeps
// its node in every mode and stays.
func (u *UI) groupsNormal(p *pal, box ui.Rect) {
	fit := max(1, int((box.H-14-28)/routeRowH))
	pad(14).Style(s.Padding(14, paneX, 4, paneX)).Children(func() {
		type look struct {
			mode   string
			locked int
		}
		ui.DynamicOn(func() look {
			l := look{mode: u.snap.Get().Mode}
			if l.mode != "rule" {
				for _, r := range u.snap.Get().Routes {
					if r.Locked {
						l.locked++
					}
				}
			}
			return l
		}, func(l look) {
			if l.mode == "rule" {
				u.groupsHead(p, groupsWord(), "", nil)
				u.exitRows(p, box, fit, false)
				return
			}
			kept := 0 // rows for the locked groups, with a title over them
			if l.locked > 0 {
				kept = min(l.locked, 2)
				if fit-kept-1 < 1 {
					kept = 1
				}
			}
			if l.mode == "global" {
				n := fit
				if kept > 0 {
					n = max(1, fit-kept-1)
				}
				u.fastRows(p, n)
			} else {
				u.groupsHead(p, groupsWord(), "", nil)
				ui.Text(i18n.T("规则暂停，切换到规则模式后生效", "Rules are paused; the groups take effect again in rule mode")).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Margin(4, 0, 0, 0), s.MaxLines(2))
			}
			if kept == 0 {
				return
			}
			ui.Spacer()
			say := i18n.T("已锁定出口 · 不受全局模式影响", "Exit locked · not affected by global mode")
			if l.mode == "direct" {
				say = i18n.T("已锁定出口 · 不受直连模式影响", "Exit locked · not affected by direct mode")
				kept = min(l.locked, fit-1)
			}
			ui.Text(say).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.SingleLine(true), s.NoShrink(true), s.Margin(6, 0, 2, 0))
			u.exitRows(p, box, max(1, kept), true)
		})
	})
}

// exitItems are the groups whose node can be chosen, n rows at most, locked:
// the locked ones alone. 其他流量 is the hero's. What has no room is one row
// more that says how many; those that don't work are never among them while
// others are.
func (u *UI) exitItems(p *pal, w float32, n int, locked bool) []routeRowItem {
	all := slices.DeleteFunc(u.routeRows(p, w, 0, true, false), func(it routeRowItem) bool {
		return it.rid == routes.Default && !locked || !it.opens || locked && !it.locked
	})
	if len(all) <= n {
		return all
	}
	down := func(it routeRowItem) bool {
		_, say := lockNow(u.route(it.rid))
		return say != "" || it.hasNode && it.node.Tested && it.node.Delay <= 0 || !it.hasNode && !u.route(it.rid).Direct
	}
	keep := max(1, n-1)
	if n == 1 { // the row of how many more is all there is room for
		keep = 0
	}
	in := map[string]bool{}
	for _, bad := range []bool{true, false} {
		for _, it := range all {
			if len(in) < keep && down(it) == bad {
				in[it.rid] = true
			}
		}
	}
	more := routeRowItem{kind: "more", rid: "more"}
	out := slices.DeleteFunc(slices.Clone(all), func(it routeRowItem) bool {
		if in[it.rid] {
			return false
		}
		more.hidden = append(more.hidden, it.rid)
		if down(it) {
			more.down++
		}
		return true
	})
	return append(out, more)
}

// exitRows are exitItems' rows.
func (u *UI) exitRows(p *pal, box ui.Rect, n int, locked bool) {
	items := func() []routeRowItem { return u.exitItems(p, box.W-2*paneX, n, locked) }
	ui.Column().Key("exit-rows").Style(s.NoShrink(true), s.Margin(0, -rowReach(p))).Children(func() {
		ui.Show(func() bool { return len(items()) == 0 }, func() {
			ui.Text(i18n.T("没有可以选择节点的分组", "No group chooses a node")).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Padding(8, paneX))
		})
		ui.ForStore(items, func(r routeRowItem) string { return r.kind + ":" + r.rid }, func(rs *ui.Store[routeRowItem]) {
			if rs.Peek().kind == "more" {
				u.groupsMore(p, rs)
				return
			}
			u.exitRow(p, rs)
		})
	})
}

// exitRow is a group and the node it leaves by; a press opens the drawer,
// where the node and the strategy are chosen.
// rowReach is how far a board's rows go past its text: to the cell's
// edge, or short of it where the skin draws the cell as a plate of its own,
// smaller than the cell.
func rowReach(p *pal) float32 {
	if p.draws("cell") {
		return paneX - 5
	}
	return paneX
}

func (u *UI) exitRow(p *pal, rs *ui.Store[routeRowItem]) {
	rid := rs.Peek().rid
	b := ui.ButtonBase().Key(rid).Group().Style(s.Direction(s.Horizontal), s.Gap(10), s.Height(routeRowH), s.NoShrink(true), s.Align(s.Center), s.Padding(0, rowReach(p)), s.Hover(s.Background(p.hover))).
		Label(func() string { r := rs.Get(); return strings.TrimRight(r.name+" "+r.exit+" "+r.delay, " ") }).
		Tooltip(func() string {
			return fmt.Sprintf(i18n.T("更换「%s」的节点或策略", "Change %s's node or strategy"), rs.Get().name)
		}).
		OnClick(func() {
			if ui.Untrack(func() bool { return u.flowPicks("rule", rid) }) {
				u.openDrawer(rid)
				return
			}
			u.openRoutes(rid, "")
		})
	b.Children(func() {
		u.rowSeen(rs)
		u.shareBox("card:"+rid, rowLine(p))
		u.shareMark(rid, func() ui.Element { return swatch(p.routeColor(rid), 8).Style(s.NoShrink(true)) })
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true), s.Width(func() float32 { return rs.Get().nameRoom() })).Children(func() { u.rowName(p, rs) })
		ui.Row().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).Children(func() { u.rowExit(p, rs, func() bool { return false }) })
		ui.Row().Style(s.MinWidth(48), s.NoShrink(true), s.Justify(s.End)).Children(func() { u.rowDelay(p, rs, false) })
	})
}

// nameRoom is how wide the names' column is, with the locks' beside it.
func (r routeRowItem) nameRoom() float32 {
	if r.anyLocked {
		return r.nameW + 16
	}
	return r.nameW
}

// groupsMore is the row for the groups there is no room for; it opens the
// cell, which has them all.
func (u *UI) groupsMore(p *pal, rs *ui.Store[routeRowItem]) {
	ui.ButtonBase().Key("groups-more").Group().Style(s.Direction(s.Horizontal), s.Gap(8), s.Height(routeRowH), s.NoShrink(true), s.Align(s.Center), s.Padding(0, paneX), s.Hover(s.Background(p.hover))).
		OnClick(func() { u.home.open("groups", "") }).Children(func() {
		ui.Dynamic(func() {
			r := rs.Get()
			ui.Row().Style(s.Gap(3), s.NoShrink(true)).Children(func() {
				for _, rid := range r.hidden[:min(len(r.hidden), 6)] {
					swatch(p.routeColor(rid), 7)
				}
			})
			ui.Textf(i18n.T("还有 %d 个分组", "%d more groups"), len(r.hidden)).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink2), s.NoWrap(true))
			if r.down > 0 {
				ui.Textf(i18n.T("· %d 个不可用", "· %d down"), r.down).Style(s.FontSize(textMeta), s.TextColor(p.signal), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			}
		})
		ui.Spacer()
		ui.Text(i18n.T("展开 →", "Open →")).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.NoWrap(true), s.GroupHover(s.TextColor(p.ink)))
	})
}

// fastRows are, in the global mode, the n nodes that answer fastest: a
// press sends everything by one.
func (u *UI) fastRows(p *pal, n int) {
	type head struct{ nodes int }
	ui.DynamicOn(func() head { return head{len(u.snap.Get().Nodes)} }, func(h head) {
		if h.nodes == 0 {
			u.groupsHead(p, i18n.T("延迟最低的节点", "Fastest nodes"), "", nil)
			return
		}
		u.groupsHead(p, i18n.T("延迟最低的节点", "Fastest nodes"), fmt.Sprintf(i18n.T("全部 %d 个 →", "All %d →"), h.nodes), func() { u.openDrawer(routes.Default) })
	})
	fast := func() []NodeView {
		var out []NodeView
		for _, nd := range u.snap.Get().Nodes {
			if nd = nd.On(routes.Default); nd.Tested && nd.Delay > 0 {
				nd.History = nil
				out = append(out, nd)
			}
		}
		slices.SortStableFunc(out, func(a, b NodeView) int { return cmp.Compare(a.Delay, b.Delay) })
		return out[:min(len(out), n)]
	}
	ui.Column().Key("fast").Style(s.NoShrink(true)).Children(func() {
		ui.Show(func() bool { return len(fast()) == 0 }, func() {
			ui.Text(func() string {
				if len(u.snap.Get().Nodes) == 0 {
					return i18n.T("还没有节点", "No nodes yet")
				}
				return i18n.T("还没有测速结果", "No test results yet")
			}).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Padding(8, 0))
		})
		ui.ForStore(fast, func(nd NodeView) string { return nd.Name }, func(st *ui.Store[NodeView]) {
			name := st.Peek().Name
			on := func() bool { return u.route(routes.Default).Node == name }
			ui.ButtonBase().Key(name).Style(s.Direction(s.Horizontal), s.Gap(9), s.Height(routeRowH), s.NoShrink(true), s.Align(s.Center), s.Margin(0, -paneX), s.Padding(0, paneX),
				s.Hover(s.Background(p.hover)), ruleB(p), s.BorderColor(p.hair2)).
				Label(st.Peek().Display).OnClick(func() { u.do(func() error { return u.app.selectNode(routes.Default, name) }) }).Children(func() {
				ui.DynamicOn(func() string { return nodeFlag(st.Get()) }, func(f string) { flagBadge(p, f, 14) })
				ui.Text(func() string { return st.Get().Display }).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				ui.Text(func() string {
					return protoShort(st.Get().Type) + " · " + u.providerName(st.Get().Provider)
				}).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0))
				ui.Box().Style(s.Width(12), s.NoShrink(true)).Children(func() {
					ui.Show(on, func() { ui.Text("✓").Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink)) })
				})
				ui.Text(func() string { return fmtDelay(st.Get()) }).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.FontWeight(600), s.NoWrap(true), s.NoShrink(true),
					s.TextColor(func() s.Color { n := st.Get(); return delayColor(p, n.Delay, n.Tested) }))
			})
		})
	})
}

// The table's columns, after the group and the node.
const (
	flowPolicyW = 92
	flowDelayW  = 70
	flowConnsW  = 52
	flowRateW   = 84
	flowTodayW  = 96
)

// flowToday is flowTodayW, or with large text what its words take.
func flowToday(p *pal) float32 {
	if p.largeText {
		return flowTodayW + 22
	}
	return flowTodayW
}

// flowCols are which of the table's columns there is room for.
type flowCols struct{ policy, conns bool }

// flowColsFor are the table's columns in a cell w wide. The node's name
// keeps flowNodeMin: short of that the strategy goes first, which the
// drawer has too, then the connections.
func flowColsFor(w float32) flowCols {
	const flowNodeMin, gap = 130, 10
	c := flowCols{true, true}
	left := w - 2*paneX - 8 - 70 - flowPolicyW - flowDelayW - flowConnsW - flowRateW - flowTodayW - 7*gap
	if left < flowNodeMin {
		c.policy = false
		left += flowPolicyW + gap
	}
	if left < flowNodeMin {
		c.conns = false
	}
	return c
}

// rowSeen has a row's node tested while the row shows.
func (u *UI) rowSeen(rs *ui.Store[routeRowItem]) {
	type seen struct{ name, url string }
	ui.DynamicOn(func() seen {
		if r := rs.Get(); r.hasNode {
			return seen{r.node.Name, r.url}
		}
		return seen{}
	}, func(t seen) {
		if t.name != "" {
			u.see(t.name, t.url)
		}
	})
}

// rowName is a row's group: its name, and its lock.
func (u *UI) rowName(p *pal, rs *ui.Store[routeRowItem]) {
	rid := rs.Peek().rid
	u.share(routeNameMatch{rid}, "route:"+rid, func() ui.Element {
		return ui.Text(func() string { return rs.Get().name }).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.MaxWidth(func() float32 { return rs.Get().nameW }), s.SingleLine(true)).
			Tooltip(func() string {
				if r := rs.Get(); r.cut {
					return r.name
				}
				return ""
			})
	})
	ui.Show(func() bool { return rs.Get().locked }, func() {
		lockMark(p, func() RouteView { return u.route(rid) }, 11)
	})
}

// rowExit is where a row's group leaves: its node, or what it does
// instead; under lit, underlined with the pointer on it.
func (u *UI) rowExit(p *pal, rs *ui.Store[routeRowItem], lit func() bool) {
	rid := rs.Peek().rid
	type exitKey struct {
		hasNode, busy bool
		flag          string
	}
	u.share(routeExitMatch(rid), "exit:"+rid, func() ui.Element {
		return ui.Row().Style(s.Shrink(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(func() exitKey {
				r := rs.Get()
				return exitKey{r.hasNode, r.busy, nodeFlag(r.node)}
			}, func(k exitKey) {
				text := func() ui.Element {
					return shimmer(ui.Text(func() string { return rs.Get().exit }).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.Shrink(1), s.MinWidth(0), s.SingleLine(true),
						s.When(lit, s.GroupHover(s.Underline(true)))).ContentTransition(morphText), k.busy, p)
				}
				if k.hasNode {
					flagged(p, rs.Peek().node, 13.5, func() { text() }).Style(s.Shrink(1), s.MinWidth(0))
					return
				}
				text()
			})
		})
	})
}

// rowDelay is how fast a row's node answers; dash: "—" with no node.
func (u *UI) rowDelay(p *pal, rs *ui.Store[routeRowItem], dash bool) {
	rid := rs.Peek().rid
	type delay struct {
		ok, bad bool
		text    string
	}
	ui.DynamicOn(func() delay {
		r := rs.Get()
		return delay{r.hasNode, r.hasNode && r.node.Tested && r.node.Delay <= 0, r.delay}
	}, func(d delay) {
		switch {
		case d.bad:
			failedDelay(p, rs.Peek().node, 11)
		case d.ok:
			t := ui.Text(func() string { return rs.Get().delay }).Style(s.FontSize(textMeta), s.FontWeight(600), s.FontFeatures("tnum"), s.NoWrap(true),
				s.TextColor(func() s.Color { n := rs.Get().node; return delayColor(p, n.Delay, n.Tested) }))
			if rs.Peek().delayShared {
				t.Style(fly(delayMatch{rid}))
			}
		case dash:
			ui.Text("—").Style(s.FontSize(textMeta), s.TextColor(p.mute))
		}
	})
}

// groupsRow is a group's row in the table: its color and name, the node it
// leaves by, how it chooses, the delay, and what goes through it. A press
// shows the group alone; on the node or the strategy, it opens the drawer.
func (u *UI) groupsRow(p *pal, rs *ui.Store[routeRowItem], cols flowCols) {
	rid := rs.Peek().rid
	on := func() bool { return u.focused() == rid }
	dim := func() float32 {
		if rs.Get().dim {
			return .4
		}
		return 1
	}
	pick := func() bool { return u.picks(u.route(rid)) && len(u.snap.Get().Nodes) > 0 }
	openDrawer := func() {
		if ui.Untrack(pick) && !u.home.layout().wide { // there its nodes show beside the table
			u.openDrawer(rid)
			return
		}
		u.focusOn(rid)
	}
	row := ui.Row().Key(rid).Style(s.Gap(10), s.Height(40), s.NoShrink(true), s.Align(s.Center), s.Padding(0, paneX), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(p.hover)), s.When(on, s.Background(p.card), s.Hover(s.Background(p.card))), ui.LiveOpacity(dim)).
		OnClick(func() { u.focusOn(rid) })
	row.Children(func() {
		ui.Show(on, func() {
			ui.Box().Key("on").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(3), s.Background(p.routeColor(rid))).IgnoreInput(true)
		})
		u.rowSeen(rs)
		u.shareBox("card:"+rid, rowLine(p))
		u.shareMark(rid, func() ui.Element { return swatch(p.routeColor(rid), 8).Style(s.NoShrink(true)) })
		// The name is the button of the row, for the keyboard and for a
		// screen reader.
		ui.ButtonBase().Key("name").Style(s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer), s.NoShrink(true),
			s.Width(func() float32 { return rs.Get().nameRoom() })).
			Role(ui.RoleToggleButton).Checked(on).OnClick(func() { u.focusOn(rid) }).Children(func() { u.rowName(p, rs) })
		if cols.policy {
			word := func() string { return u.policyLong(u.route(rid)) }
			ui.ButtonBase().Key("policy").Group().Style(s.Width(flowPolicyW), s.NoShrink(true), s.Align(s.Start), s.Justify(s.Start)).Label(func() string { return i18n.T("节点策略", "Node strategy") + " " + word() }).OnClick(openDrawer).Children(func() {
				ui.Text(word).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.When(pick, s.GroupHover(s.TextColor(p.ink), s.Underline(true))))
			})
		}
		ui.ButtonBase().Key("node").Group().Style(s.Direction(s.Horizontal), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Start), s.Height(s.Fill)).
			OnClick(openDrawer).Children(func() { u.rowExit(p, rs, pick) })
		ui.Row().Style(s.Width(flowDelayW), s.NoShrink(true), s.Justify(s.End)).Children(func() { u.rowDelay(p, rs, true) })
		reject := func() bool { return u.route(rid).Reject }
		num := func(w float32, f func() string) {
			ui.Text(f).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.ink2), s.Width(w), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End))
		}
		if cols.conns {
			num(flowConnsW, func() string {
				if n := u.flowOf(u.tick.Get(), rid).conns; n > 0 {
					return fmt.Sprint(n)
				}
				return "—"
			})
		}
		num(flowRateW, func() string {
			if d := u.flowOf(u.tick.Get(), rid).down; d > 0 {
				return fmtRate(d)
			}
			return "—"
		})
		ui.Column().Style(s.Width(flowToday(p)), s.NoShrink(true), s.Gap(4), s.Align(s.End)).Children(func() {
			ui.Text(func() string {
				if reject() {
					return fmt.Sprintf(i18n.T("拦截 %d 次", "Blocked %d×"), u.tick.Get().Blocked)
				}
				return fmt.Sprintf("%s · %d%%", fmtBytes(int64(float64(u.tick.Get().TodayDown)*u.route(rid).Share)), sharePct(u.route(rid).Share))
			}).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.ink2), s.NoWrap(true))
			ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Radius(p.r(radiusMark)), s.Background(p.hair2)).Children(func() {
				ui.Box().Style(s.Height(s.Fill), s.Radius(p.r(radiusMark)), s.Background(p.routeColor(rid)), s.Width(func() s.Length {
					var most float64
					for _, r := range u.snap.Get().Routes {
						most = max(most, r.Share)
					}
					if most <= 0 {
						return s.Percent(0)
					}
					return s.Percent(float32(u.route(rid).Share / most * 100))
				}))
			})
		})
	})
}

// groupsExpanded is 分组出口 open: every group in a table, with what goes
// through each.
func (u *UI) groupsExpanded(p *pal, box ui.Rect) { u.groupsTable(p, box, false) }

// groupsTable is the table, as the open cell has it or, wide, as a large
// window's board does, which has no way back to show.
func (u *UI) groupsTable(p *pal, box ui.Rect, wide bool) {
	cols := flowColsFor(box.W)
	head := func(title func()) { u.detailHead(p, "groups", groupsWord(), title, nil) }
	if wide {
		head = func(func()) { u.groupsWideHead(p) }
	}
	head(func() {
		ui.DynamicOn(func() string { return u.snap.Get().Mode }, func(m string) {
			t := fmt.Sprintf(i18n.T("%d 个分组", "%d groups"), len(u.snap.Peek().Routes))
			switch m {
			case "global":
				t = i18n.T("全局模式 · 规则暂停", "Global mode · rules paused")
			case "direct":
				t = i18n.T("直连模式 · 规则暂停", "Direct mode · rules paused")
			}
			detailTitle(p, t)
		})
	})
	ui.Row().Key("flow-cols").Style(s.Gap(10), s.Padding(8, paneX, 6, paneX), s.Align(s.Center), ruleB(p), s.BorderColor(p.hair)).Children(func() {
		col := func(w float32, name string, end bool) {
			t := tableHeadText(p, name, p.mute)
			if w > 0 {
				t.Style(s.Width(w), s.NoShrink(true))
			} else {
				t.Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
			}
			if end {
				t.Style(s.TextAlign(s.End))
			}
		}
		ui.Box().Style(s.Width(8), s.NoShrink(true))
		tableHeadText(p, i18n.T("分组", "Group"), p.mute).Style(s.NoShrink(true), s.Width(func() float32 {
			rows := u.routeRows(p, box.W-2*paneX, 0, true, false)
			if len(rows) == 0 {
				return routeNameMin
			}
			return rows[0].nameRoom()
		}))
		if cols.policy {
			col(flowPolicyW, i18n.T("策略", "Strategy"), false)
		}
		col(0, i18n.T("节点", "Node"), false)
		col(flowDelayW, i18n.T("延迟", "Delay"), true)
		if cols.conns {
			col(flowConnsW, i18n.T("连接", "Conns"), true)
		}
		col(flowRateW, i18n.T("速度", "Speed"), true)
		col(flowToday(p), i18n.T("今日", "Today"), true)
	})
	ui.ScrollView().Key("flow-table").Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
		ui.ForStore(func() []routeRowItem { return u.routeRows(p, box.W-2*paneX, 0, true, false) }, func(r routeRowItem) string { return r.rid }, func(rs *ui.Store[routeRowItem]) {
			u.groupsRow(p, rs, cols)
		})
	})
	ui.Row().Style(s.Gap(12), s.Padding(10, paneX, 14, paneX), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(i18n.T("点击分组，线路、流量和应用只显示它的数据", "Press a group to show it alone on the map, in traffic and in apps")).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
		ui.DynamicOn(func() bool { return u.snap.Get().Imported != nil }, func(imported bool) {
			word := i18n.T("在「路由组」中修改规则和范围 →", "Change rules and ranges in Routes →")
			if imported { // nothing there is changed by hand
				word = i18n.T("在「路由组」中查看规则 →", "View the rules in Routes →")
			}
			link(p, word, func() { u.openRoutes(ui.Untrack(u.heroRoute), "") })
		})
	})
}

// groupsCompact is 分组出口 squeezed.
func (u *UI) groupsCompact(p *pal, v string, h float32) {
	paused := func() bool { return u.snap.Get().Mode != "rule" }
	// With a narrow column there is room for the groups themselves.
	if v == "column" && h >= 150 {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(space3, space4), s.Gap(space1), s.Overflow(s.Clip), s.ClipInset(s.Inset{Bottom: 12})).Children(func() {
			cellKicker(p, "groups", groupsWord())
			ui.Show(paused, func() {
				ui.Text(i18n.T("规则暂停", "Rules paused")).Style(s.FontSize(textMeta), s.TextColor(p.mute))
			}, func() {
				ui.Column().Key("rows").Style(s.Margin(4, 0, 0, 0), s.MinWidth(0)).Children(func() { u.compactRouteRows(p) })
			})
		})
		return
	}
	own := func() []RouteView {
		return slices.DeleteFunc(slices.Clone(u.heroChoices()), func(r RouteView) bool { return r.ID == routes.Default })
	}
	u.compactWith(p, v, "groups", groupsWord(), nil, func(size float32) {
		ui.Text(func() string {
			if paused() {
				return i18n.T("规则暂停", "Rules paused")
			}
			return fmt.Sprintf(i18n.T("%d 个分组", "%d groups"), len(own()))
		}).Style(s.FontSize(size), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true), s.NoShrink(true))
	}, nil, func() string {
		if paused() {
			return ""
		}
		var parts []string
		for _, r := range own() {
			word := u.exitWord(r)
			if n, ok := u.node(r.Node); ok && !r.Direct {
				word = n.Display // without its flag
			}
			parts = append(parts, r.Name+" "+word)
		}
		return strings.Join(parts, " · ")
	}, nil)
}

// flowExitLine is the headline in a squeezed cell.
func (u *UI) flowExitLine(p *pal, size float32) {
	now := u.heroNowOf(p, false)
	u.share(exitMatch{"default"}, "exit", func() ui.Element {
		return ui.Row().Style(s.Shrink(1), s.MinWidth(0), s.MaxWidth(s.Fill), s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(func() heroExitLook {
				n := now.Get()
				return heroExitLook{n.ok && !n.hijacked, n.flag, size, n.switching}
			}, func(l heroExitLook) {
				text := func() { heroExitText(p, now, size, l.switching, false).Style(s.Shrink(1), s.MinWidth(0)) }
				if l.ok {
					flagged(p, u.heroEx(ui.Untrack(now.Get)), size, text).Style(s.Shrink(1), s.MinWidth(0))
					return
				}
				text()
			})
		})
	})
}

// ---- 接管 ----

// takeHeadWord is 接管's state, in a word.
func (u *UI) takeHeadWord() (string, bool) {
	t := u.snap.Get().Takeover
	switch {
	case u.pending("takeover") && !t.On:
		return i18n.T("正在关闭…", "Turning off…"), false
	case u.pending("takeover"):
		return i18n.T("正在接管…", "Taking over…"), false
	case t.On && t.System.Wanted && t.System.Status == "hijacked":
		return i18n.T("接管失效", "Takeover lost"), true
	case t.On:
		return i18n.T("正在接管", "Taking over"), false
	}
	return i18n.T("未接管", "Not taken over"), false
}

// takeState is the dot and the word of 接管's state.
func (u *UI) takeState(p *pal) ui.Element {
	return u.share(heroStateMatch{}, "state", func() ui.Element {
		return ui.Row().Key("take-state").Style(s.Gap(6), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(func() {
			col := func() s.Color {
				_, bad := u.takeHeadWord()
				switch {
				case bad:
					return p.signal
				case u.snap.Get().Takeover.On:
					return p.good
				}
				return p.faint
			}
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(p.r(radiusTag)), s.NoShrink(true), s.Background(col))
			ui.DynamicOn(func() bool { return u.pending("takeover") }, func(busy bool) {
				shimmer(ui.Text(func() string { w, _ := u.takeHeadWord(); return w }).Style(s.FontSize(textMeta), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
					s.TextColor(func() s.Color {
						if _, bad := u.takeHeadWord(); bad {
							return p.signal
						}
						return p.ink
					})), busy, p)
			})
		})
	})
}

// choiceWord is a word that is a choice: in ink and underlined while it is
// on, gray while not. one: it is one
// of a set, rather than a switch.
func (u *UI) choiceWord(p *pal, key, word, tip string, one bool, size float32, on, busy func() bool, m any, click func()) ui.Element {
	role := ui.RoleSwitch
	if one {
		role = ui.RoleRadio
	}
	b := ui.ButtonBase().Key(key).Group().Style(s.Direction(s.Vertical), s.Align(s.Start), s.NoShrink(true), s.Cursor(s.CursorPointer)).
		Label(word).Tooltip(tip).Role(role).Checked(on).OnClick(click)
	if p.brackets() {
		picked(b.Style(s.Padding(3, 8), s.Margin(-3, -8)), p, on)
	}
	type look struct{ on, busy bool }
	return b.Children(func() {
		ui.DynamicOn(func() look { return look{on(), busy()} }, func(l look) {
			col := offWord(p)
			if l.on {
				col = p.ink
			}
			u.share(m, key, func() ui.Element {
				t := dispIn(ui.Text(word), p, col).Style(s.FontSize(size), s.FontWeight(600), s.TextColor(col), s.NoWrap(true))
				if !l.on {
					t.Style(s.GroupHover(s.TextColor(p.ink2)))
				}
				return shimmer(t, l.busy, p)
			})
			line := ui.Box().Style(s.Height(2), s.Margin(2, 0, 0, 0), s.AlignSelf(s.Stretch))
			if l.on && !p.brackets() {
				line.Style(s.Background(p.ink))
			}
		})
	})
}

func wayTip(id string) string {
	if id == "tun" {
		return i18n.T("接管所有应用，包括命令行、Docker 和游戏", "Takes over every app, command lines, Docker and games among them")
	}
	return i18n.T("接管使用系统代理设置的应用，例如浏览器", "Takes over apps that use the system proxy setting, such as browsers")
}

// wayOn says whether way id takes over now: each is turned by itself, and
// both may be.
func (u *UI) wayOn(id string) bool { return u.snap.Get().Takeover.On && u.wayPicked(id) }

// turnWay turns way id on or off.
func (u *UI) turnWay(id string) {
	if u.app == nil || u.pending("entry:sys") || u.pending("entry:tun") || u.pending("takeover") {
		return
	}
	on := !ui.Untrack(func() bool { return u.wayOn(id) })
	u.do(func() error {
		if id == "tun" {
			return u.app.setTun(on)
		}
		return u.app.setSystemProxy(on)
	})
}

// takeWays are the ways of taking over, as words.
func (u *UI) takeWays(p *pal, size float32) {
	ui.Row().Key("ways").Style(s.Gap(choiceGap), s.Align(s.Start)).Children(func() {
		for _, id := range []string{"sys", "tun"} {
			u.choiceWord(p, id, wayWord(id), wayTip(id), false, size, func() bool { return u.wayOn(id) }, func() bool { return u.pending("entry:" + id) }, entryMatch{id}, func() { u.turnWay(id) })
		}
	})
}

// takeVPN is the one way a tablet's system has, its VPN, in place of the
// ways: there is nothing to choose, and the cell's switch turns it.
func (u *UI) takeVPN(p *pal) {
	on := func() bool { return u.snap.Get().Takeover.On }
	ui.DynamicOn(on, func(on bool) {
		col := offWord(p)
		if on {
			col = p.ink
		}
		dispIn(ui.Text("VPN"), p, col).Key("vpn").Style(s.FontSize(textPage), s.FontWeight(600), s.TextColor(col), s.NoWrap(true))
	})
}

// takeSay is what the ways chosen take over.
func (u *UI) takeSay() (string, bool) {
	t := u.snap.Get().Takeover
	switch {
	case t.Tun.Asking:
		return tunAskWait(), false
	case u.pending("entry:tun") && t.Tun.Status == "install":
		return i18n.T("正在安装，请在系统弹窗中确认…", "Installing; confirm in the system dialog…"), false
	case u.pending("entry:sys"), u.pending("entry:tun"), u.pending("takeover"):
		return i18n.T("正在切换…", "Switching…"), false
	case t.On && t.Tun.Wanted && t.Tun.Status == "error":
		return t.Tun.Detail, true
	case t.On && t.System.Wanted && t.System.Status == "hijacked":
		return i18n.T("系统代理已被其他程序修改", "Another app changed the system proxy"), true
	case t.On && t.System.Wanted && t.System.Status == "error":
		return i18n.T("接管失败 · ", "Takeover failed · ") + t.System.Detail, true
	case !t.Tun.Wanted && t.Tun.Status == "install" && t.Tun.Detail != "": // the last try stopped half way
		return t.Tun.Detail, true
	case !t.On:
		return i18n.T("未接管，没设代理的应用直接连接", "Not taken over: apps without a proxy go direct"), false
	case t.Tun.Wanted, onMobile, tabletTest:
		return i18n.T("接管所有应用", "Taking over every app"), false
	}
	return i18n.T("接管使用系统代理的应用，例如浏览器", "Taking over apps that use the system proxy, such as browsers"), false
}

func modeTip(m string) string {
	switch m {
	case "global":
		return i18n.T("所有流量使用「其他流量」的节点，规则暂停", "All traffic uses Other's node; rules are paused")
	case "direct":
		return i18n.T("所有流量直接连接，不经过节点，用于排查网络问题", "All traffic connects directly, through no node. For troubleshooting the network")
	}
	return i18n.T("按规则把流量分到各个分组，适合日常使用", "Sends traffic to the groups by rule. For day to day use")
}

// modeSay is what the mode in use does.
func (u *UI) modeSay() string {
	sn := u.snap.Get()
	kept := u.anyLocked() // locked groups keep their nodes in every mode
	switch sn.Mode {
	case "global":
		ex, _, ok := u.heroExitNode(routes.Default)
		if !ok {
			ex, ok = u.node(u.route(routes.Default).Node)
			ok = ok && !u.route(routes.Default).Direct
		}
		switch {
		case ok && kept:
			return fmt.Sprintf(i18n.T("除已锁定的分组外，流量都使用 %s，规则暂停", "All but the locked groups use %s; rules are paused"), ex.Display)
		case ok:
			return fmt.Sprintf(i18n.T("所有流量使用 %s，规则暂停", "All traffic uses %s; rules are paused"), ex.Display)
		}
		return i18n.T("所有流量使用同一个节点，规则暂停", "All traffic uses one node; rules are paused")
	case "direct":
		if kept {
			return i18n.T("除已锁定的分组外，流量都直接连接，规则暂停", "All but the locked groups connect directly; rules are paused")
		}
		return i18n.T("所有流量直接连接，规则暂停", "All traffic connects directly; rules are paused")
	}
	if sn.Imported != nil {
		return fmt.Sprintf(i18n.T("按导入配置「%s」的规则分流", "By the rules of the imported config %s"), sn.Imported.Name)
	}
	if sn.Below != nil {
		return fmt.Sprintf(i18n.T("先按你的规则分流，其余按「%s」的规则", "Your rules first, then those of %s"), sn.Below.Name)
	}
	return fmt.Sprintf(i18n.T("按 %d 条规则分到各组，其余使用「其他流量」", "%d rules send traffic to the groups, the rest is Other's"), sn.RuleCount)
}

// takeModes are the three modes, as words.
func (u *UI) takeModes(p *pal, size float32) {
	ui.Row().Key("modes").Role(ui.RoleRadioGroup).Label(i18n.T("模式", "Mode")).Style(s.Gap(choiceGap), s.Align(s.Start)).Children(func() {
		for _, m := range []string{"rule", "global", "direct"} {
			on := func() bool { return u.snap.Get().Mode == m }
			u.choiceWord(p, m, modeWord(m), modeTip(m), true, size, on, func() bool { return on() && u.pending("mode") }, modeWordMatch{m}, func() { u.setMode(m) })
		}
	})
}

// dispWidth is how wide word is as disp draws it, in p's display face.
func (p *pal) dispWidth(word string, size float32, weight int) float32 {
	face := p.face(s.Of(s.FontSize(p.measureSize(size)), s.FontWeight(weight)))
	if p.display != "" {
		face = s.Of(face, s.Font(p.display))
	}
	return ui.ShapeText(word, face, 0).Width
}

// choiceGap is what is between the words of a choiceCell.
const choiceGap = 20

// choiceSize is how large words are in a cell w wide: as large as 25, and
// all on one line.
func choiceSize(p *pal, w float32, words ...string) float32 {
	room := w - 2*paneX - choiceGap*float32(len(words)-1)
	size := float32(25)
	for ; size > 14; size-- {
		var sum float32
		for _, word := range words {
			sum += p.dispWidth(word, size, 600)
		}
		if sum <= room {
			break
		}
	}
	return size
}

// choiceCell is a cell of words to choose from: its title, with what
// stands beside it, the words, a sentence on what is chosen, and a foot.
// 模式 and 接管 are both one, so that their words are in line.
func (u *UI) choiceCell(p *pal, title, words func(), say func() (string, bool), foot func()) {
	pad(14).Style(s.Padding(14, paneX, 14, paneX)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.Height(28)).Children(title)
		ui.Column().Style(s.Margin(8, 0, 0, 0), s.NoShrink(true)).Children(words)
		get := func() string { t, _ := say(); return t }
		ui.Text(get).Style(s.FontSize(textMeta), s.MaxLines(2), s.Ellipsis("…"), s.Margin(9, 0, 0, 0), s.TextColor(func() s.Color {
			if _, bad := say(); bad {
				return p.signal
			}
			return p.mute
		})).Tooltip(get)
		ui.Spacer()
		if foot != nil {
			foot()
		}
	})
}

// ---- 模式 ----

func modesWord() string { return i18n.T("模式", "Mode") }

// modeNormal is 模式 on the board.
func (u *UI) modeNormal(p *pal, box ui.Rect) {
	u.choiceCell(p, func() { boardKicker(p, "mode", modesWord(), false) },
		func() { u.takeModes(p, choiceSize(p, box.W, modeWord("rule"), modeWord("global"), modeWord("direct"))) },
		func() (string, bool) { return u.modeSay(), false }, nil)
}

// modeCompact is 模式 squeezed.
func (u *UI) modeCompact(p *pal, v string) {
	u.compactWith(p, v, "mode", modesWord(), nil, func(size float32) {
		ui.DynamicOn(func() string { return u.snap.Get().Mode }, func(m string) {
			u.share(modeWordMatch{m}, m, func() ui.Element {
				return dispIn(ui.Text(modeWord(m)), p, p.ink).Style(s.FontSize(size), s.FontWeight(600), s.TextColor(p.ink), s.NoWrap(true))
			})
		})
	}, nil, u.modeSay, nil)
}

// modeExpanded is 模式 open: what each mode does, the groups that keep their
// node in all of them, and what always connects directly.
func (u *UI) modeExpanded(p *pal) {
	u.detailHead(p, "mode", modesWord(), func() {
		ui.DynamicOn(func() string { return u.snap.Get().Mode }, func(m string) { detailTitle(p, fmt.Sprintf(i18n.T("%s模式", "%s mode"), modeWord(m))) })
	}, nil)
	scrollShares(ui.ScrollView().Key("mode-x").Style(s.Grow(1), s.Padding(14, paneX, 18, paneX)), func() {
		u.goSec("modes", func() {
			u.modeCards(p)
			ui.Text(u.modeSay).Style(s.FontSize(textMeta), s.Margin(8, 0, 0, 0), s.TextColor(p.mute))
			u.lockSummary(p)
		})
		u.goSec("dev", func() {
			kicker(p, i18n.T("始终直连", "Always direct")).Style(s.Margin(22, 0, 0, 0))
			ui.DynamicOn(func() any { return u.shownSettings() }, func(st any) { u.devnetSection(p, st.(settings.Settings)) })
		})
	})
}

// goSec is section id of an open cell, brought into view when the board
// asked for it (takeGo).
func (u *UI) goSec(id string, body func()) {
	h := &u.hero
	e := ui.Column().Key("sec-" + id).Children(body)
	eh := e.Size()
	ui.Watch(func() bool { return h.goSec.Get() == id && eh.Get().Height > 0 }, func(go_, _ bool) {
		if go_ {
			h.goSec.Set("")
			e.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, Animation: &ui.Smooth})
		}
	})
}

// ---- 接管 ----

// takeNormal is 接管 on the board: the switch, the ways, and one line for
// what else there is, what needs doing first.
func (u *UI) takeNormal(p *pal, box ui.Rect) {
	u.choiceCell(p, func() {
		boardKicker(p, "takeover", i18n.T("接管", "Takeover"), false)
		u.takeState(p)
		ui.Spacer()
		u.heroSwitch(p)
	}, func() {
		if onMobile || tabletTest {
			u.takeVPN(p)
			return
		}
		u.takeWays(p, choiceSize(p, box.W, wayWord("sys"), wayWord("tun")))
	}, u.takeSay, func() { u.takeHint(p) })
}

// takeGo opens 接管 at its section sec, or 模式 at one of its.
func (u *UI) takeGo(sec string) {
	cell := "takeover"
	if sec == "modes" || sec == "dev" {
		cell = "mode"
	}
	u.home.open(cell, "")
	switch sec {
	case "tools":
		u.showTools()
	case "sources":
		u.hero.srcList.Set(true)
	}
	u.hero.goSec.Set(sec)
}

// takeHint is the line at 接管's foot: the first thing that needs doing, or
// else how it is shared.
func (u *UI) takeHint(p *pal) {
	type hint struct {
		key, text string
		col       s.Color
		busy      bool
	}
	ui.DynamicOn(func() hint {
		sn := u.snap.Get()
		t := sn.Takeover
		var locked []string
		for _, r := range sn.Routes {
			if r.Locked && (r.Refused || r.Unheld) {
				locked = append(locked, r.Name)
			}
		}
		down := sourcesDown(sn.Sources)
		switch {
		case u.pending("retake"):
			return hint{"retake", i18n.T("正在重新接管…", "Retaking…"), p.signal, true}
		case t.On && t.System.Wanted && t.System.Status == "hijacked":
			return hint{"retake", i18n.T("重新接管系统代理 ›", "Take the system proxy back ›"), p.signal, false}
		case t.Lock != nil && t.Lock.Detail != "":
			col := p.ink2
			if t.Lock.Status == "error" {
				col = p.signal
			}
			return hint{"lock", t.Lock.Detail, col, false}
		case len(sn.Nodes) == 0 && sn.Mode != "direct":
			return hint{"providers", i18n.T("添加提供商，节点会出现在分组里 ›", "Add a provider and its nodes show up in the groups ›"), p.ink, false}
		case !t.On && len(locked) > 0:
			return hint{"lock", fmt.Sprintf(i18n.T("已锁定出口的「%s」现在断开 ›", "%s: exit locked, cut off now ›"), strings.Join(locked, i18n.T("、", ", "))), p.warn, false}
		case len(toolsMissing(sn.Tools)) > 0:
			return hint{"tools", fmt.Sprintf(i18n.T("%d 个开发工具未接入流量 ›", "%d developer tools aren't on the proxy ›"), len(toolsMissing(sn.Tools))), p.warn, false}
		case len(down) > 0:
			return hint{"sources", sourcesLine(down) + " ›", p.warn, false}
		}
		if !corePorts() {
			return hint{}
		}
		if t.Lan || gatewaySupported() && u.gatewayShownOn() {
			return hint{"lan", i18n.T("局域网共享 · 已开 ›", "LAN sharing · on ›"), p.ink2, false}
		}
		return hint{"lan", i18n.T("局域网共享 · 关 ›", "LAN sharing · off ›"), p.ink2, false}
	}, func(h hint) {
		if h.key == "" {
			return
		}
		ui.ButtonBase().Key("take-hint").Style(s.AlignSelf(s.Start), s.MaxWidth(s.Fill), s.NoShrink(true)).Label(h.text).OnClick(func() {
			switch h.key {
			case "retake":
				u.issueAction("retake")
			case "providers":
				u.page.Set("providers")
			case "lock":
				u.takeGo("modes")
			default:
				u.takeGo(h.key)
			}
		}).Children(func() {
			shimmer(ui.Text(h.text).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(h.col), s.SingleLine(true)).Tooltip(h.text), h.busy, p)
		})
	})
}

// takeCompact is 接管 squeezed: whether it takes over, and how.
func (u *UI) takeCompact(p *pal, v string) {
	sub := func() string {
		sn := u.snap.Get()
		var parts []string
		if names := u.entryNames(); (onMobile || tabletTest) && sn.Takeover.On {
			parts = append(parts, "VPN")
		} else if len(names) > 0 {
			parts = append(parts, strings.Join(names, " + "))
		}
		if sn.Takeover.Lan || gatewaySupported() && u.gatewayShownOn() {
			parts = append(parts, i18n.T("局域网共享", "LAN sharing"))
		}
		return strings.Join(parts, " · ")
	}
	var trail func()
	if v != "mini" {
		trail = func() { u.heroSwitch(p) }
	}
	u.compactWith(p, v, "takeover", i18n.T("接管", "Takeover"), nil, func(size float32) {
		if v == "mini" {
			size = 15
		}
		ui.Text(func() string { w, _ := u.takeHeadWord(); return w }).Style(s.FontSize(size), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.TextColor(func() s.Color {
			switch _, bad := u.takeHeadWord(); {
			case bad:
				return p.signal
			case !u.snap.Get().Takeover.On:
				return p.mute
			}
			return p.ink
		}))
	}, trail, sub, nil)
}

// takeExpanded is 接管 open, one page: the ways with their settings,
// sharing, the developer tools and where they download from.
func (u *UI) takeExpanded(p *pal) {
	u.detailHead(p, "takeover", i18n.T("接管", "Takeover"), func() {
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() { u.takeState(p) })
	}, func() { u.heroSwitch(p) })
	scrollShares(ui.ScrollView().Key("takeover-x").Style(s.Grow(1), s.Padding(14, paneX, 18, paneX)), func() {
		u.goSec("ways", func() {
			u.takeoverWays(p)
		})
		if corePorts() {
			u.goSec("lan", func() {
				kicker(p, i18n.T("局域网共享", "LAN sharing")).Style(s.Margin(22, 0, 0, 0))
				u.takeoverShare(p)
			})
		}
		u.goSec("tools", func() { u.toolsSection(p) })
		u.goSec("sources", func() { u.sourcesSection(p) })
	})
}

// lockSummary says which groups have the exit lock and what that does now.
func (u *UI) lockSummary(p *pal) {
	type look struct {
		names string
		on    bool
	}
	ui.DynamicOn(func() look {
		var names []string
		for _, r := range u.snap.Get().Routes {
			if r.Locked {
				names = append(names, r.Name)
			}
		}
		return look{strings.Join(names, i18n.T("、", ", ")), u.snap.Get().Takeover.On}
	}, func(l look) {
		if l.names == "" {
			return
		}
		say := i18n.T("在任何模式下都使用自己的节点，节点不可用时断开", "use their own nodes in every mode, cut off when none works")
		if !l.on {
			say = i18n.T("未接管，这些分组的连接已被拦截", "not taken over: these groups' connections are refused")
		}
		ui.Row().Key("lock-summary").Style(s.Gap(6), s.Margin(10, 0, 0, 0), s.Align(s.Center)).Children(func() {
			ui.Icon(lockIcon).Style(s.Width(11), s.Height(11), s.NoShrink(true), s.TextColor(p.ink2))
			ui.RichText(func() {
				ui.Text(i18n.T("出口锁定", "Exit lock")).Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink))
				ui.Text(" · "+l.names+i18n.T("：", ": ")+say).Style(s.FontSize(textMeta), s.TextColor(p.ink2))
			}).Style(s.Shrink(1), s.MinWidth(0))
		})
	})
}

