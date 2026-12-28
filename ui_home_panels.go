package main

// Extracted from ui_home.go (lines 2930-3887) during FishLine architecture modularization.

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
)

// ---- Mode ----

// modeWord is a mode's name.
func modeWord(m string) string {
	switch m {
	case "rule":
		return i18n.T("规则", "Rule")
	case "global":
		return i18n.T("全局", "Global")
	case "direct":
		return i18n.T("直连", "Direct")
	}
	return m
}

// modeNoteNow is modeNote for the routing in use.
func (u *UI) modeNoteNow(m string) string {
	if m == "rule" && u.snap.Get().Imported != nil {
		return i18n.T("按这份配置的规则分流", "Split by this config's rules")
	}
	return modeNote(m)
}

// modeNote is what a mode does, in a few words.
func modeNote(m string) string {
	switch m {
	case "rule":
		return i18n.T("按规则分到 5 条路由", "Split into 5 routes by rule")
	case "global":
		return i18n.T("所有流量走当前出口", "All traffic takes the current exit")
	case "direct":
		return i18n.T("不经过任何节点", "Through no node")
	}
	return ""
}

// section is a row of an expanded view: a title on the left, the
// content, and a control on the right.
func section(p *pal, title, sub string, content func(), control func()) {
	ui.Row().Style(style.Gap(18), style.Padding(14, 0), style.BorderColor(p.hair2), style.Align(style.Start), ruleB(p)).Children(func() {
		ui.Column().Style(style.Width(180), style.Gap(3)).Children(func() {
			dialogTitle(p, title)
			if sub != "" {
				ui.Text(sub).Style(style.FontSize(textMeta), style.TextColor(p.mute))
			}
		})
		ui.Column().Style(style.Grow(1)).Children(content)
		if control != nil {
			control()
		}
	})
}

// ---- Takeover ----

func (u *UI) entryNames() []string {
	var names []string
	if t := u.snap.Get().Takeover; t.On {
		if t.System.Wanted {
			names = append(names, i18n.T("系统代理", "System proxy"))
		}
		if t.Tun.Wanted {
			names = append(names, "TUN")
		}
		if t.Gateway.Wanted {
			names = append(names, i18n.T("网关", "Gateway"))
		}
	}
	return names
}

// lockWord is the exit lock's line under the entries where a group is
// locked and the lock holds by the system proxy alone or not at all:
// which groups it refuses while takeover is off, what stands in for a
// TUN that is lost, or why it can't hold. It follows the snapshot.
func (u *UI) lockWord(p *pal) {
	ui.Dynamic(func() {
		s := u.snap.Get()
		l := s.Takeover.Lock
		if l == nil {
			return
		}
		var names []string
		for _, r := range s.Routes {
			if r.Locked {
				names = append(names, r.Name)
			}
		}
		// Takeover is off, so there is no TUN: only what follows the system
		// proxy reaches fishline to be refused. The line says by what it holds,
		// before the names, which may be cut; the tooltip says what that leaves out.
		text, col := i18n.T("出口锁定 · 经系统代理拦下 ", "Exit lock · refusing via the system proxy: ")+strings.Join(names, i18n.T("、", ", ")), p.ink2
		tip := proxyOnlySay()
		if l.Detail != "" {
			text, tip = l.Detail, l.Detail
		}
		if l.Status == "error" {
			col = p.signal
		}
		ui.Box().Style(style.Height(1), style.BorderStyle(style.Dashed), style.BorderColor(p.hair), style.BorderWidth(1, 0, 0, 0))
		ui.Row().Key("lock-word").Style(style.Gap(6), style.Padding(6, 0), style.Align(style.Center)).Children(func() {
			ui.Icon(lockIcon).Style(style.Width(11), style.Height(11), style.NoShrink(true), style.TextColor(col))
			ui.Text(text).Style(style.FontSize(textMeta), style.TextColor(col), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).Tooltip(tip)
		})
	})
}

// ---- Routes ----

// The names on the board share one column, so the nodes beside them line
// up: it is as wide as the longest name, from the 58 it had when names
// were short to a share of the cell, past which a name ends in "…".
const (
	routeNameMin   = 58
	routeNameShare = .35
)

// routeNameColumn is the names' column for names this wide, in a cell
// whose rows are avail wide.
func routeNameColumn(widths []float32, avail float32) float32 {
	w := float32(routeNameMin)
	for _, x := range widths {
		w = max(w, float32(math.Ceil(float64(x))))
	}
	return min(w, max(routeNameMin, float32(math.Floor(float64(avail*routeNameShare)))))
}

// routeRowH is a route's row on the board.
const routeRowH = 34

// devNetsShown is whether the board lists 开发者网络: the developer
// networks route anything. It compiles every route (overlayOf): call it
// in a memo, which works it out again only as the snapshot or the
// settings shown change.
func (u *UI) devNetsShown() bool {
	return u.snap.Get().Imported == nil && !overlayOf(u.shownSettings(), u.snap.Get().Dev.Env).Empty()
}

// routeRowItem is a row of 路由组 on the board, as it shows: a group, the
// developer networks' (kind "dev"), or the groups with no room (kind
// "more"). The rows are made again only as theirs change.
type routeRowItem struct {
	kind  string // "route", "dev" or "more"
	rid   string
	name  string
	nameW float32 // the names' column
	// policy is how the group chooses, in a word (policyShort), on 总控.
	policy string
	cut    bool // the name ends in "…"
	// opens: a click opens the group, not only the list.
	opens, dim, locked, anyLocked bool
	node                          NodeView // its node, if it leaves by one
	hasNode, busy                 bool
	url                           string // where its node's delay is tested
	exit, delay                   string
	delayShared                   bool // a delay tested and come back, shared with the list's
	// more's: the groups' ids and how many of them are down.
	hidden []string
	down   int
}

// routeNameStyle is how a group's name is laid out on the board, in the
// toolkit's face; routeNameFace, in p's.
var routeNameStyle = style.Of(style.FontSize(textBody), style.FontWeight(600))

func routeNameFace(p *pal) style.Attr { return p.face(routeNameStyle) }

func (u *UI) routesNormal(p *pal, w, h float32) {
	short := u.home.layout().short
	pad(16).Children(func() {
		boardKicker(p, "routes", i18n.T("路由组", "Route groups"), u.hasRoutesTab())
		var list ui.Element
		if short {
			// A phone on its side: too short for more than a row or two,
			// so every group is there, a scroll away.
			list = ui.ScrollView().Key("routes-normal")
		} else {
			list = ui.Column().Key("routes-normal").Style(style.Overflow(style.ClipY))
		}
		list.Style(style.Grow(1), style.MinHeight(0), style.Margin(6, 0, 0, 0)).Children(func() {
			// The window's width, read here: the rows are worked out again as
			// the snapshot changes, wherever that is written from.
			win := ui.Current().Size()
			phone := func() bool { ww := win.Get().Width; return ww > 0 && ww < phoneWidth }
			ui.ForStore(func() []routeRowItem { return u.routeRows(p, w, h, short, phone()) }, func(r routeRowItem) string { return r.kind + ":" + r.rid }, func(rs *ui.Store[routeRowItem]) {
				switch rs.Peek().kind {
				case "dev":
					u.devRow(p, rs)
				case "more":
					u.routesMore(p, rs)
				default:
					u.routeRow(p, rs)
				}
			})
		})
	})
}

// routeRows are the board's rows of 路由组 in a cell w×h.
func (u *UI) routeRows(p *pal, w, h float32, short, phone bool) []routeRowItem {
	s := u.snap.Get()
	var shown []RouteView
	var other *RouteView
	for _, r := range s.Routes {
		if r.ID == routes.Default {
			other = &r
			continue
		}
		shown = append(shown, r)
	}
	// The developer networks first, as in the list they open: before
	// every group, and kept direct.
	// Only a phone's board has the row; the desktop lists them in 路由组.
	dev := phone && u.devNetsShown()
	if s.Imported == nil { // in the order they match
		order := u.shownSettings().Routing.GroupOrder()
		slices.SortStableFunc(shown, func(a, b RouteView) int {
			return cmp.Compare(slices.Index(order, a.ID), slices.Index(order, b.ID))
		})
	}
	// As many rows as fit, 其他流量 last whatever: it is where the rest
	// goes. What doesn't fit is one row more that says how many.
	room := int((h - 16 - 18 - 30) / routeRowH)
	if dev {
		room--
	}
	var hidden []RouteView
	total := len(shown)
	if other != nil {
		total++
	}
	if h > 0 && total > room && !short {
		keep := max(1, room-2)
		if other == nil {
			keep = max(1, room-1)
		}
		if keep < len(shown) {
			shown, hidden = shown[:keep], shown[keep:]
		}
	}
	if other != nil {
		shown = append(shown, *other)
	}
	// Measured in the skin's face, which may be wider than the toolkit's: a
	// column as wide as the toolkit's cut Streaming to Stream….
	face := routeNameFace(p)
	if p.largeText {
		face = style.Of(face, style.FontSize(p.measureSize(textBody)))
	}
	var widths []float32
	for _, r := range shown {
		widths = append(widths, ui.ShapeText(r.Name, face, 0).Width)
	}
	devName := i18n.T("开发者网络", "Developer networks")
	all := widths
	if dev {
		all = append(slices.Clone(widths), ui.ShapeText(devName, face, 0).Width)
	}
	nameW := routeNameColumn(all, w-32)
	anyLocked := u.anyLocked()
	var out []routeRowItem
	if dev {
		word := i18n.T("直接连接", "Direct")
		if ts := s.Dev.Env.Tailscale; ts.Installed {
			word = "Tailscale " + meshWord(u.shownSettings(), ts)
		}
		out = append(out, routeRowItem{kind: "dev", rid: "devnets", name: devName, nameW: nameW, anyLocked: anyLocked, exit: word})
	}
	for i, r := range shown {
		rid := r.ID
		it := routeRowItem{kind: "route", rid: rid, name: r.Name, nameW: nameW, cut: widths[i] > nameW,
			opens:  !r.Direct || routes.ChoosesExit(rid) && !s.ByConfig(rid),
			policy: u.policyShort(r), dim: !u.inMode(rid), locked: r.Locked, anyLocked: anyLocked, busy: u.pending("node:" + rid)}
		it.exit, it.delay = i18n.T("直接连接", "Direct"), i18n.T("国内 · 局域网", "Domestic · LAN")
		if r.Reject || r.Ends != "" {
			it.exit, it.delay = noNodeWord(r), ""
		}
		n, ok := u.node(r.Node)
		if ok && !r.Direct {
			it.node, it.hasNode = n.On(rid), true
			it.exit, it.delay = it.node.Display, fmtDelay(it.node)
			it.delayShared = it.node.Tested && !p.timedOut(it.node.Delay, it.node.Tested)
		} else if r.Direct && routes.ChoosesExit(rid) && !s.ByConfig(rid) {
			it.delay = "—" // direct by choice, whatever it holds
		} else if !r.Direct && r.Locked {
			it.exit, it.delay = u.exitWord(r), "" // refused, where another group goes direct
		}
		if it.hasNode {
			// The row shows no history: a test coming back makes it again
			// only as its delay changes.
			it.node.History, it.url = nil, r.Main.URL
		}
		out = append(out, it)
	}
	if len(hidden) > 0 {
		more := routeRowItem{kind: "more", rid: "more"}
		for _, r := range hidden {
			more.hidden = append(more.hidden, r.ID)
			if _, say := lockNow(r); say != "" {
				more.down++
			} else if n, ok := u.node(r.Node); ok && !r.Direct && n.Tested && n.Delay <= 0 {
				more.down++
			}
		}
		out = append(out, more)
	}
	return out
}

// devRow is the developer networks' row on the board: kept direct, before
// every group; it opens the list, where they are at the top.
func (u *UI) devRow(p *pal, rs *ui.Store[routeRowItem]) {
	b := ui.ButtonBase().Key("devnets").Style(style.Direction(style.Horizontal), style.Gap(10), style.Height(routeRowH), style.NoShrink(true), style.Align(style.Center)).
		OnClick(func() { u.openRoutes("", "") })
	b.Children(func() {
		u.shareBox("card:devnets", rowLine(p))
		u.shareMark("devnets", func() ui.Element { return swatch(p.faint, 8).Style(style.NoShrink(true)) })
		u.share(routeNameMatch{"devnets"}, "route:devnets", func() ui.Element {
			return ui.Text(func() string { return rs.Get().name }).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink), style.Width(func() float32 { return rs.Get().nameW }), style.NoShrink(true), style.SingleLine(true))
		})
		ui.Show(func() bool { return rs.Get().anyLocked }, func() {
			ui.Box().Style(style.Width(11), style.Height(11), style.NoShrink(true), style.Margin(0, 0, 0, -4))
		})
		ui.Text(func() string { return rs.Get().exit }).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true))
	})
}

// routesMore is the row for the groups the board has no room for: their
// colors, how many, how many are down, and the way to all of them.
func (u *UI) routesMore(p *pal, rs *ui.Store[routeRowItem]) {
	b := ui.ButtonBase().Key("routes-more").Style(style.Direction(style.Horizontal), style.Gap(8), style.Height(routeRowH), style.Align(style.Center)).Group().
		OnClick(func() { u.openRoutes("", "") })
	b.Children(func() {
		ui.Dynamic(func() {
			r := rs.Get()
			ui.Row().Style(style.Gap(3), style.NoShrink(true)).Children(func() {
				for _, rid := range r.hidden {
					swatch(p.routeColor(rid), 7)
				}
			})
			ui.Textf(i18n.T("+%d 个路由组", "+%d more groups"), len(r.hidden)).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true))
			if r.down > 0 {
				ui.Textf(i18n.T("· %d 条不通", "· %d down"), r.down).Style(style.FontSize(textMeta), style.TextColor(p.signal), style.NoWrap(true))
			}
		})
		ui.Spacer()
		more := i18n.T("展开 →", "Open →")
		if u.hasRoutesTab() {
			more = i18n.T("路由组 →", "Routes →")
		}
		ui.Text(more).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true))
	})
}

func (u *UI) routeRow(p *pal, rs *ui.Store[routeRowItem]) {
	rid := rs.Peek().rid
	b := ui.ButtonBase().Key(rid).Style(style.Direction(style.Horizontal), style.Gap(10), style.Height(routeRowH), style.NoShrink(true), style.Align(style.Center),
		ui.LiveOpacity(func() float32 {
			if rs.Get().dim {
				return .35
			}
			return 1
		})).
		OnClick(func() {
			if u.hasRoutesTab() {
				u.openRoutes(rid, "")
				return
			}
			sub := ""
			if rs.Peek().opens {
				sub = rid
			}
			u.home.open("routes", sub)
		})
	b.Children(func() {
		u.shareBox("card:"+rid, rowLine(p))
		u.shareMark(rid, func() ui.Element { return swatch(p.routeColor(rid), 8).Style(style.NoShrink(true)) })
		u.share(routeNameMatch{rid}, "route:"+rid, func() ui.Element {
			return ui.Text(func() string { return rs.Get().name }).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink), style.Width(func() float32 { return rs.Get().nameW }), style.NoShrink(true), style.SingleLine(true)).
				Tooltip(func() string {
					r := rs.Get()
					if r.cut {
						return r.name
					}
					return ""
				})
		})
		// The lock's slot, on every row once one is locked, so that the
		// exits stay in a column.
		type lockSlot struct{ locked, any bool }
		ui.DynamicOn(func() lockSlot { r := rs.Get(); return lockSlot{r.locked, r.anyLocked} }, func(ls lockSlot) {
			if ls.locked {
				lockMark(p, func() RouteView { return u.route(rid) }, 11).Style(style.Margin(0, 0, 0, -4))
			} else if ls.any {
				ui.Box().Style(style.Width(11), style.Height(11), style.NoShrink(true), style.Margin(0, 0, 0, -4))
			}
		})
		type seenTarget struct{ name, url string }
		ui.DynamicOn(func() seenTarget {
			r := rs.Get()
			if !r.hasNode {
				return seenTarget{}
			}
			return seenTarget{r.node.Name, r.url}
		}, func(t seenTarget) {
			if t.name != "" {
				u.see(t.name, t.url)
			}
		})
		type exitKey struct {
			hasNode, busy bool
			nodeName      string
			flag          string
		}
		u.share(routeExitMatch(rid), "exit:"+rid, func() ui.Element {
			return ui.Row().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.Align(style.Center)).Children(func() {
				ui.DynamicOn(func() exitKey {
					r := rs.Get()
					return exitKey{r.hasNode, r.busy, r.node.Name, nodeFlag(r.node)}
				}, func(k exitKey) {
					text := func() ui.Element {
						return shimmer(ui.Text(func() string { return rs.Get().exit }).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true)).
							ContentTransition(morphText), k.busy, p)
					}
					if k.hasNode {
						flagged(p, rs.Peek().node, 14, func() { text() }).Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
						return
					}
					text()
				})
			})
		})
		delay := ui.Text(func() string { return rs.Get().delay }).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true))
		if rs.Peek().delayShared {
			delay.Style(fly(delayMatch{rid}))
		}
	})
}

// ---- Speed ----

// speed is how fast now, shared by every view of 流量, which all make it
// here, so that it only changes size between them: the download, size big,
// and, with up, the upload.
func (u *UI) speed(p *pal, size float32, up bool) ui.Element {
	return u.share(speedMatch{}, "speed", func() ui.Element { return speedLine(p, u.tick.Get, size, up) })
}

// speedLine is the rates t gives now: down, size big, then, with showUp,
// up.
func speedLine(p *pal, t func() Tick, size float32, showUp bool) ui.Element {
	k := size / textPage
	unit := max(10, 11.5*k)
	rate := func(b func() int64, i int) func() string {
		return func() string {
			v, unit := splitRate(b())
			return [2]string{v, unit}[i]
		}
	}
	down := func() int64 { return t().Down }
	up := func() int64 { return t().Up }
	return ui.Row().Style(style.Gap(20), style.Align(style.Baseline)).Children(func() {
		ui.Row().Style(style.Align(style.Baseline), style.Gap(3), style.NoShrink(true)).Children(func() {
			dv := rate(down, 0)
			disp(ui.Text(func() string { return "↓ " + dv() }), p).Style(style.FontSize(size), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.ink), style.NoWrap(true))
			ui.Text(rate(down, 1)).Style(style.FontSize(unit), style.TextColor(p.mute), style.NoWrap(true))
		})
		if !showUp {
			return // the download alone: the upload is the open 流量's
		}
		ui.Row().Style(style.Align(style.Baseline), style.Gap(3), style.NoShrink(true)).Children(func() {
			uv := rate(up, 0)
			ui.Text(func() string { return "↑ " + uv() }).Style(style.FontSize(15*k), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.ink2), style.NoWrap(true))
			ui.Text(rate(up, 1)).Style(style.FontSize(unit), style.TextColor(p.mute), style.NoWrap(true))
		})
	})
}

// sharedBars is the last 90 seconds' bars, hh tall, under the map and in
// its expanded view: one box between them, which grows and moves as the
// map opens rather than one set of bars going and another coming, the
// same seconds in both.
func (u *UI) sharedBars(p *pal, hh float32) ui.Element {
	return ui.Box().Key("bars-slot").Style(style.Height(hh), style.Width(style.Fill), style.NoShrink(true)).Children(func() {
		u.shareBox("bars", func() ui.Element { return u.trafficBars(p, 90) })
	})
}

// trafficBars stacks each second's download by route, in route colors.
func (u *UI) trafficBars(p *pal, n int) ui.Element {
	h := &u.home
	e := ui.Box().Style(style.Width(style.Fill))
	ui.Effect(func() {
		h.hist.Get()
		u.snap.Get()
		u.focused()
		e.Repaint()
	})
	return e.Draw(func(pt *ui.Painter, r ui.Rect) {
		hist := h.hist.Peek()
		if len(hist) > n {
			hist = hist[len(hist)-n:]
		}
		// Not taken over and nothing recorded: a flat line. What was recorded
		// is drawn either way, as an app pointed at the port makes it.
		if !u.snap.Peek().Takeover.On && !ui.Untrack(h.moved) {
			pt.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.hair, 0)
			return
		}
		var peak int64 = 1
		for _, t := range hist {
			peak = max(peak, t.Down)
		}
		bw := r.W / float32(n)
		off := float32(n - len(hist))
		for i, t := range hist {
			y := r.Y + r.H
			order, col, by := u.barColors(p, t)
			for _, id := range order {
				v := by[id]
				if v <= 0 {
					continue
				}
				bh := r.H * float32(v) / float32(peak) / 1.05
				pt.Fill(ui.Rect{X: r.X + (off+float32(i))*bw + .5, Y: y - bh, W: max(bw-1.2, .5), H: bh}, col(id), 0)
				y -= bh
			}
		}
	})
}

// ---- Apps ----

// cellNarrow is whether the cell being built is too narrow for its lines'
// furniture: a tablet upright gives 连接 and 流量 under 200 DIPs each. Its
// lines then keep their words and drop what sits beside them (an app's
// host and bar, an event's time, the foot's count, the upload speed),
// rather than run over each other. 连接's own views take it as an argument.
var cellNarrow bool

// appRows are the apps the tick has, rows with a binding of each: kept as
// the rates change, so they slide as the order does.
func (u *UI) appRows(apps func() []AppRate, row func(app string, a func() AppRate)) {
	ui.ForStore(apps, func(a AppRate) string { return a.App }, func(a *ui.Store[AppRate]) {
		row(a.Peek().App, a.Get)
	})
}

// appsPeak is the busiest app's download, which the bars are relative to.
func (u *UI) appsPeak() int64 {
	var peak int64 = 1
	for _, a := range u.tick.Get().Apps {
		peak = max(peak, a.Down)
	}
	return peak
}

func (u *UI) appsNormal(p *pal, box ui.Rect) {
	narrow := box.W < 260
	peak := ui.NewMemo(u.appsPeak)
	pad(14).Children(func() {
		boardKicker(p, "apps", connsWord(), false)
		// Who is using it, the busiest two, then what just happened, as
		// many lines as there is room for.
		ui.Column().Style(style.Gap(4), style.Margin(6, 0, 0, 0), style.NoShrink(true)).Children(func() {
			ui.Show(func() bool { return len(u.tick.Get().Apps) == 0 }, func() {
				ui.Text(i18n.T("现在没有经过 FishLine 的连接", "No connections through FishLine right now")).Style(style.FontSize(textMeta), style.TextColor(p.mute))
			})
			// One when two would push the foot past the cell's padding (960×660).
			shown := homeRows(2)
			if box.H < 130 {
				shown = 1
			}
			top := func() []AppRate { a := u.tick.Get().Apps; return a[:min(len(a), shown)] }
			u.appRows(top, func(app string, a func() AppRate) {
				ui.Row().Key(app).Style(style.Gap(10), style.Align(style.Center), ui.Animate(&ui.Transition{Animation: motion, Position: true, Size: true, Colors: true, Shadow: true})).Children(func() {
					ui.Row().Style(style.Gap(6), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						u.share(appMatch{app}, "app:"+app, func() ui.Element {
							// At most most of the room, so the host still shows.
							return ui.Text(app).Style(style.FontSize(textMeta), style.TextColor(p.ink), style.MaxLines(1), style.Ellipsis("…"), style.NoShrink(true), style.MaxWidth(110))
						})
						if !narrow {
							ui.Text(func() string { return a().Host }).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.MaxLines(1), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
						}
					})
					if !narrow {
						appBar(p, a, peak, 56)
					}
					// Its own width at the column's end, not a box it is
					// aligned in, so that it travels as the words it is.
					ui.Row().Style(style.Width(64), style.NoShrink(true), style.Justify(style.End)).Children(func() {
						u.share(rateMatch{app}, "rate:"+app, func() ui.Element {
							return ui.Text(func() string { return fmtRate(a().Down) }).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.TextColor(p.ink2), style.NoWrap(true))
						})
					})
				})
			})
		})
		ui.Box().Style(style.Height(1), style.Margin(6, 0, 5, 0), style.NoShrink(true), style.BorderStyle(style.Dashed), style.BorderColor(p.hair), style.BorderWidth(1, 0, 0, 0))
		ui.Column().Style(style.Gap(5), style.Grow(1), style.MinHeight(0), style.Overflow(style.ClipY)).Children(func() {
			ui.Show(func() bool { return len(u.events()) == 0 }, func() {
				ui.Text(i18n.T("没有经过 FishLine 的流量", "No traffic through FishLine")).Style(style.FontSize(textMeta), style.TextColor(p.mute))
			})
			// Whole lines only, as many as its height leaves room for.
			n := min(6, max(1, int((box.H-125)/20)))
			u.eventLines(p, n, narrow)
		})
		u.eventsFoot(p, narrow)
	})
}

// appBar is an app's download as a bar w wide, relative to the busiest
// app's (peak), in its route's color.
func appBar(p *pal, a func() AppRate, peak *ui.Memo[int64], w float32) {
	ui.Box().Style(style.Width(w), style.Height(3), style.Radius(p.r(radiusMark)), style.Background(p.hair), style.NoShrink(true)).Children(func() {
		ui.Box().Style(style.Width(func() style.Length { return style.Percent(float32(a().Down) / float32(peak.Get()) * 100) }), style.Height(style.Fill), style.Radius(p.r(radiusMark)),
			style.Background(func() style.Color { return p.routeColor(a().Route) }))
	})
}

// connsWord is the connections cell's name: who is using it and what
// just happened, together.
func connsWord() string { return i18n.T("连接", "Connections") }

// appsTable is the open cell's list of apps: a press leads to an app's
// connections in 活动.
func (u *UI) appsTable(p *pal, apps func() []AppRate) {
	peak := ui.NewMemo(func() int64 {
		var peak int64 = 1
		for _, a := range apps() {
			peak = max(peak, a.Down)
		}
		return peak
	})
	nameW, barW := float32(160), float32(100)
	if l := u.home.layout(); l.column && l.w < 640 { // the host keeps room to be read
		nameW, barW = 110, 56
	}
	u.appRows(apps, func(app string, a func() AppRate) {
		// The hover reaches out past the text, which keeps to the cards' edge.
		ui.ButtonBase().Key(app).Style(style.Direction(style.Horizontal), style.Gap(14), style.Padding(11, 6), style.Margin(0, -6), style.Align(style.Center), style.Radius(p.r(radiusInner)), style.BorderColor(p.hair2), ruleB(p),
			style.Hover(style.Background(p.hover))).
			OnClick(func() { u.act.filterApp(app); u.page.Set("activity") }).Children(func() {
			u.share(appMatch{app}, "app:"+app, func() ui.Element {
				return ui.Text(app).Style(style.FontSize(textRow), style.FontWeight(700), style.TextColor(p.ink), style.Width(nameW), style.NoShrink(true), style.MaxLines(1), style.Ellipsis("…")).Tooltip(app)
			})
			ui.Text(func() string { return a().Host }).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
			appBar(p, func() AppRate { r := a(); r.Route = u.toldApart(r.Route); return r }, peak, barW)
			ui.Text(func() string { return fmtRate(a().Down) }).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.TextColor(p.ink), style.Width(80), style.NoShrink(true), style.NoWrap(true), style.TextAlign(style.End))
			ui.Text(func() string { return fmt.Sprintf(i18n.T("%d 连接", "%d conns"), a().Conns) }).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.MinWidth(54), style.NoShrink(true), style.NoWrap(true))
			ui.Text("›").Style(style.FontSize(textBody), style.TextColor(p.mute), style.NoShrink(true))
		})
	})
}

func (u *UI) appsExpanded(p *pal) {
	u.detailHead(p, "apps", connsWord(), func() {
		title := i18n.T("应用与实时事件", "Apps and live events")
		if !namesApps() {
			title = i18n.T("网站与实时事件", "Sites and live events")
		}
		detailTitle(p, title)
	}, func() {
		btn(p, i18n.T("在活动中查看 →", "View in Activity →")).OnClick(func() { u.act.showAllConns(); u.page.Set("activity") })
	})
	ui.ScrollView().Key("apps-x").Style(style.Grow(1), style.Padding(14, paneX, 18, paneX)).Children(func() {
		kicker(p, usingWord())
		u.appsTable(p, func() []AppRate { return u.tick.Get().Apps })
		ui.Show(func() bool { return len(u.tick.Get().Apps) == 0 }, func() {
			ui.Text(i18n.T("现在没有经过 FishLine 的连接", "No connections through FishLine right now")).Style(style.FontSize(textBody), style.TextColor(p.mute), style.Padding(20, 0))
		})
		ui.Box().Style(style.Height(22))
		kicker(p, i18n.T("实时事件", "Live events"))
		ui.Column().Key("events-x").Style(style.Gap(7), style.Margin(8, 0, 0, 0)).Children(func() {
			u.eventLines(p, -1, false)
		})
	})
	ui.Column().Style(style.Padding(0, paneX, 14, paneX)).Children(func() { u.eventsFoot(p, false) })
}

// ---- Events ----

// keyedEvent is an event with a key of its own among those shown: its
// time and words, and how many older ones had the same, so that it keeps
// its key as newer ones come.
type keyedEvent struct {
	Event
	key string
}

func keyEvents(evs []Event) []keyedEvent {
	out := make([]keyedEvent, len(evs))
	seen := map[string]int{}
	for i := len(evs) - 1; i >= 0; i-- { // oldest first
		ev := evs[i]
		k := fmt.Sprintf("%d:%s", ev.Time.UnixNano(), ev.Text)
		out[i] = keyedEvent{ev, fmt.Sprintf("%s:%d", k, seen[k])}
		seen[k]++
	}
	return out
}

// eventLines are 刚刚's lines, the newest n (all for n < 0); a new one
// comes in from above.
func (u *UI) eventLines(p *pal, n int, narrow bool) {
	evs := func() []keyedEvent {
		e := keyEvents(u.events())
		if n >= 0 {
			e = e[:min(len(e), n)]
		}
		return e
	}
	ui.For(evs, func(ev keyedEvent) string { return ev.key }, func(ev keyedEvent) {
		u.eventLine(p, ev.Event, ev.key, narrow)
	})
}

var eventEnter = ui.Animate(&ui.Transition{Animation: motion})

// eventLine is an event's line, key its own among those shown; narrow,
// its words alone.
func (u *UI) eventLine(p *pal, ev Event, key string, narrow bool) {
	ui.Row().Key(key).Style(style.Gap(8), style.Enter(style.Y(-4)), eventEnter).Children(func() {
		if !narrow {
			ui.Text(ev.Time.Format("04:05")).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(40))
		}
		col := p.ink2
		if ev.Failed {
			col = p.signal
		}
		if narrow {
			// Its words alone, ellipsized at the cell's edge: not the shared
			// piece, which keeps its whole line to fly with.
			ui.Text(ev.Text).Style(style.FontSize(textMeta), style.TextColor(col), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			return
		}
		// The words are a piece of their own, which 刚刚's other views
		// have too: they travel between them.
		u.eventText(p, ev, key, textMeta, col)
		// The group as it is called now: an event's line is made once.
		where := func() string {
			where := u.route(ev.Route).Name
			if ev.Node != "" {
				where += " · " + ev.Node
			}
			if ev.Failed {
				where += i18n.T(" · 失败", " · Failed")
			}
			return where
		}
		ui.Text(where).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.MaxLines(1), style.Ellipsis("…"), style.Grow(1), style.Shrink(1), style.MinWidth(0))
	})
}

// eventText is an event's words, shared between 刚刚's views; key is its
// own among those shown (keyEvents).
func (u *UI) eventText(p *pal, ev Event, key string, size float32, col style.Color) ui.Element {
	return u.share(eventMatch{key}, "ev:"+key, func() ui.Element {
		return ui.Text(ev.Text).Style(style.FontSize(size), style.TextColor(col), style.NoWrap(true), style.NoShrink(true))
	})
}

// routeExitMatch is the Match of route rid's exit in 路由组: the default
// route's own, apart from the hero's exit, which is the same node.
func routeExitMatch(rid string) any {
	if rid == routes.Default {
		return exitMatch{"routes:" + rid}
	}
	return exitMatch{rid}
}

// colorsMove eases an element's colors as they change.
var colorsMove = ui.Animate(&ui.Transition{Animation: motion, Colors: true})

// heroLogo is the logo's line on top of the hero, shared by its views.
func (u *UI) heroLogo(p *pal, h float32) ui.Element {
	return u.share(logoMatch{}, "logo", func() ui.Element { return logoMark(p.ink2, h) }).Style(style.Margin(0, 2, 0, 0))
}

// events are 刚刚's events: those held while paused, the live ones otherwise.
func (u *UI) events() []Event {
	if p := u.home.paused.Get(); p != nil {
		return p
	}
	return u.tick.Get().Events
}

// eventsFoot is 刚刚's last line: how it stands, pause or go on, the log;
// narrow, without how it stands.
func (u *UI) eventsFoot(p *pal, narrow bool) {
	h := &u.home
	ui.Row().Key("events-foot").Style(style.Gap(12), style.Margin(6, 0, 0, 0), style.Align(style.Center)).Children(func() {
		if narrow {
			ui.Spacer()
		} else {
			st := func() string {
				t := u.tick.Get()
				st := i18n.T("实时", "Live")
				if paused := h.paused.Get(); paused != nil {
					n := 0
					var last time.Time
					if len(paused) > 0 {
						last = paused[0].Time
					}
					for _, ev := range t.Events {
						if ev.Time.After(last) {
							n++
						}
					}
					st = fmt.Sprintf(i18n.T("已暂停 · %d 条新事件", "Paused · %d new"), n)
				}
				return fmt.Sprintf(i18n.T("%d 个连接 · ", "%d connections · "), t.Active) + st
			}
			ui.Text(st).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.Grow(1), style.NoWrap(true), style.Shrink(1), style.MinWidth(0), style.MaxLines(1), style.Ellipsis("…"))
		}
		ui.DynamicOn(func() bool { return h.paused.Get() != nil }, func(paused bool) {
			label := i18n.T("暂停", "Pause")
			if paused {
				label = i18n.T("继续", "Resume")
			}
			link(p, label, func() {
				if h.paused.Peek() != nil {
					h.paused.Set(nil)
				} else {
					h.paused.Set(append([]Event{}, u.tick.Peek().Events...))
				}
			})
		})
		link(p, i18n.T("完整日志 →", "Full log →"), func() { u.act.showLogs(); u.page.Set("activity") })
	})
}

// rulesWord is "rule" or "rules" for n, in English; Chinese has no plural
// and its format strings leave the word out.
func rulesWord(n int) string {
	if n == 1 {
		return "rule"
	}
	return "rules"
}

// compactRouteItem is one row of 路由组's taller compact view, updated in
// place through ui.ForStore so delay and share ticks never recreate the
// row's shared elements or trigger spurious flights over neighboring cells.
type compactRouteItem struct {
	id    string
	name  string
	share float64
	last  bool
	has   bool
	node  NodeView
	word  string
}

// compactRouteRows are the groups in 路由组's taller compact view: each
// on its exit, its color down the side, its share of today and its delay.
func (u *UI) compactRouteRows(p *pal) {
	items := func() []compactRouteItem {
		rows := u.proxiedRoutes()
		for _, r := range u.snap.Get().Routes {
			if r.ID == routes.Default && !u.hasRoutesTab() { // 总控's hero has it
				rows = append(rows, r)
			}
		}
		out := make([]compactRouteItem, len(rows))
		for i, r := range rows {
			n, ok := u.node(r.Node)
			n = n.On(r.ID) // the delay of the group's own site, as in the board's row
			word := ""
			if !ok {
				word = u.exitWord(r)
			}
			out[i] = compactRouteItem{
				id:    r.ID,
				name:  r.Name,
				share: r.Share,
				last:  i == len(rows)-1,
				has:   ok,
				node:  n,
				word:  word,
			}
		}
		return out
	}
	ui.ForStore(items, func(it compactRouteItem) string { return it.id }, func(st *ui.Store[compactRouteItem]) {
		rid := st.Peek().id
		row := ui.Row().Key(rid).Style(style.Gap(10), style.Align(style.Stretch), style.Padding(8, 0))
		row.Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), stay(boxMatch{"card:" + rid}),
				ruleB(p), style.BorderColor(func() style.Color {
					if st.Get().last {
						return style.Transparent
					}
					return p.hair2
				})).IgnoreInput(true).AccessHidden(true)
			swatch(p.routeColor(rid), 8).Style(style.NoShrink(true), style.Margin(4, 0, 0, 0), stay(swatchMatch{rid}))
			ui.Column().Style(style.Gap(3), style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						ui.Text(func() string { return st.Get().name }).Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.mute), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), stay(routeNameMatch{rid}))
					})
					ui.Show(func() bool { return st.Get().share > 0 && !u.hasRoutesTab() }, func() {
						ui.Text(func() string { return fmt.Sprintf("%d%%", int(st.Get().share*100+.5)) }).Style(style.FontSize(textLabel), style.FontFeatures("tnum"), style.TextColor(p.faint), style.NoWrap(true), style.NoShrink(true))
					})
				})
				ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MinWidth(0)).Children(func() {
					// The same node, name and delay as the board's row
					// has: they travel between the two lists.
					stayed(routeExitMatch(rid), func() ui.Element {
						return ui.Row().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
							type exitKey struct {
								has  bool
								flag string
							}
							ui.DynamicOn(func() exitKey {
								it := st.Get()
								return exitKey{has: it.has, flag: nodeFlag(it.node)}
							}, func(ek exitKey) {
								if !ek.has {
									ui.Text(func() string { return st.Get().word }).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink2), style.SingleLine(true), style.Grow(1), style.Basis(0), style.MinWidth(0))
									return
								}
								flagged(p, st.Peek().node, textRow, func() {
									ui.Text(func() string { return st.Get().node.Display }).Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).Tooltip(func() string { return st.Get().node.Display })
								}).Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
							})
						})
					})
					stayed(delayMatch{rid}, func() ui.Element {
						return ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(func() {
							ui.DynamicOn(func() uint8 {
								it := st.Get()
								switch {
								case !it.has || !it.node.Tested:
									return 0
								case p.timedOut(it.node.Delay, it.node.Tested):
									return 1
								default:
									return 2
								}
							}, func(kind uint8) {
								switch kind {
								case 1:
									failTag(p, fmtDelay(st.Peek().node), 10.5)
								case 2:
									ui.Text(func() string { return fmtDelay(st.Get().node) }).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(func() style.Color {
										n := st.Get().node
										return delayColor(p, n.Delay, n.Tested)
									}), style.NoWrap(true), style.NoShrink(true))
								}
							})
						})
					})
				})
			})
		})
	})
}
