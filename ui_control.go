package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
)

// directRoute is the group of what connects directly, whose color stands
// for it everywhere.
const directRoute = "direct"

// controlCells are 总控's cells, in the order they are read.
var controlCells = [nCells]string{"hero", "map", "mode", "takeover", "groups", "traffic", "apps", "events"}

// controlOpens says whether 总控's cell id opens in place. The hero does
// where there is another group to show (exitOpens).
func controlOpens(id string) bool { return slices.Contains(controlCells[:], id) }

// controlHolds says whether things are chosen in 总控's cell id as it is,
// so that it is a region rather than one button.
func controlHolds(id string) bool {
	return id == "hero" || id == "mode" || id == "takeover" || id == "groups"
}

// openCell is a press on cell id, or a pinch: it opens in place, or leads
// to where its things are changed.
func (u *UI) openCell(id string) {
	switch {
	case wideWhole(id) && u.home.layout().wide: // squeezed, it comes back whole
		u.home.fold()
	case id == "routes" && u.hasRoutesTab():
		u.openRoutes("", "")
	case id == "hero" && u.hasRoutesTab() && !ui.Untrack(u.exitOpens):
		if ui.Untrack(func() bool { return u.flowPicks(u.snap.Get().Mode, u.heroRoute()) }) {
			u.openDrawer(ui.Untrack(u.heroRoute))
		}
	default:
		u.home.open(id, "")
	}
}

// layControl lays 总控 out at w×h with cell x open, "" for none:
//
//	[出口][线路      ]
//	[模式][接管][分组]
//	[流量][应用][事件]
//
// Upright, as a tablet held so has it, see controlTall and controlTallOpen.
// Where that is taller than the board, it scrolls, and the cells with x open
// are in what is seen at colY, where it was scrolled to.
func layControl(w, h float32, x string, colY float32, large bool) boardLayout {
	if !controlOpens(x) {
		x = ""
	}
	if w > 0 && w < controlUpright && h > w {
		l := boardLayout{w: w, h: h, ids: controlCells, control: true, column: true}
		l.contentH = max(h, controlTallH(large))
		normal := controlTall(w, l.contentH, large)
		final := normal
		if x != "" {
			final = controlTallOpen(w, h, x, large)
			l.contentH = colY + h
		}
		for i, id := range l.ids {
			l.final[i], l.normal[i] = final[id], normal[id]
			if x != "" {
				l.final[i].Y += colY
			}
		}
		return l
	}
	l := boardLayout{w: w, h: h, contentH: h, ids: controlCells, control: true}
	final, normal := controlBoxes(w, h, x, large), controlBoxes(w, h, "", large)
	for i, id := range l.ids {
		l.final[i], l.normal[i] = final[id], normal[id]
	}
	return l
}

// controlAt is the row and the column of each of 总控's cells; the map
// takes the second and the third column.
var controlAt = map[string][2]int{
	"hero": {0, 0}, "map": {0, 1},
	"mode": {1, 0}, "takeover": {1, 1}, "groups": {1, 2},
	"traffic": {2, 0}, "apps": {2, 1}, "events": {2, 2},
}

// controlUpright is the width under which an upright board is laid out in
// two columns (controlTall): three of them would be too narrow to read.
const controlUpright = 900

// controlTallH is the least height controlTall's cells show all they have
// in; a lower board scrolls.
func controlTallH(large bool) float32 {
	if large {
		return 900
	}
	return 790
}

// controlTall are 总控's cells on an upright board w×h:
//
//	[出口      ]
//	[线路      ]
//	[模式][接管]
//	[分组][流量]
//	[应用][事件]
//
// 出口 is a band, its words beside its buttons (exitNormal), and the map
// has what the others leave.
func controlTall(w, h float32, large bool) map[string]ui.Rect {
	const gaps = 4
	hh := h - gaps
	row := min(round(hh*.18), 220) // the three rows of two
	hero := exitBandH
	if large {
		hero = exitBandLarge
	}
	map_ := hh - 3*row - hero
	left := round((w - 1) / 2)
	right := ui.Rect{X: left + 1, W: w - left - 1, H: row}
	out := map[string]ui.Rect{
		"hero": {W: w, H: hero},
		"map":  {Y: hero + 1, W: w, H: map_},
	}
	y := hero + map_ + 2
	for _, r := range [][2]string{{"mode", "takeover"}, {"groups", "traffic"}, {"apps", "events"}} {
		out[r[0]] = ui.Rect{Y: y, W: left, H: row}
		right.Y = y
		out[r[1]] = right
		y += row + 1
	}
	return out
}

// exitBandH is the height of 当前出口 as a band, its words at the left and
// its delay and buttons, exitSideW wide, at the right; exitBandLarge with
// large text.
const (
	exitBandH     float32 = 168
	exitBandLarge float32 = 200
	exitSideW     float32 = 256
)

// controlTallOpen are controlTall's cells with x open, as wide as the board;
// the others stay in sight, the choices and the watched three to a strip:
//
//	[出口][线路]
//	[模式][接管][分组]  over x where they come before it
//	[x              ]
//	[流量][应用][事件]
//
// The map open has 出口 in a strip over it, and the rest under it; 出口 open
// is at the top, the map under it.
func controlTallOpen(w, h float32, x string, large bool) map[string]ui.Rect {
	strip, top := float32(78), float32(132)
	if large {
		strip, top = 92, 156
	}
	out := map[string]ui.Rect{}
	y := float32(0)
	row := func(ids []string, rh float32) {
		n := float32(len(ids))
		cw, cx := round((w-n+1)/n), float32(0)
		for i, id := range ids {
			r := ui.Rect{X: cx, Y: y, W: cw, H: rh}
			if i == len(ids)-1 {
				r.W = w - cx
			}
			out[id] = r
			cx += cw + 1
		}
		y += rh + 1
	}
	if x == "map" {
		row([]string{"hero"}, strip)
		row([]string{"map"}, h-3*strip-3)
		row(controlCells[2:5], strip)
		row(controlCells[5:], strip)
		return out
	}
	if x == "hero" {
		row([]string{"hero"}, h-top-2*strip-3)
		row([]string{"map"}, top)
		row(controlCells[2:5], strip)
		row(controlCells[5:], strip)
		return out
	}
	var rest []string
	for _, id := range controlCells[2:] {
		if id != x {
			rest = append(rest, id)
		}
	}
	// Three of the five on one side and two on the other, or all under the
	// first two and over the last: the order stays, and x near its place.
	at := slices.Index(controlCells[:], x) - 2
	var over, under [][]string
	switch at {
	case 0, 1:
		under = [][]string{rest[:3], rest[3:]}
	case 2:
		over, under = [][]string{rest[:2]}, [][]string{rest[2:]}
	case 3, 4:
		over, under = [][]string{rest[:3]}, [][]string{rest[3:]}
	default:
		over = [][]string{rest[:3], rest[3:]}
	}
	row([]string{"hero", "map"}, top)
	for _, r := range over {
		row(r, strip)
	}
	row([]string{x}, h-top-2*strip-3)
	for _, r := range under {
		row(r, strip)
	}
	return out
}

// controlBoxes are 总控's cells at w×h with x open. An open cell leaves the
// others strips and columns of a fixed size, so that it gets all a larger
// window gives.
func controlBoxes(w, h float32, x string, large bool) map[string]ui.Rect {
	strip, top, col := float32(78), float32(150), float32(190)
	if large {
		strip, top, col = 92, 172, 212
	}
	if h < 620 { // a tablet's on its side: the open cell needs the room more
		top -= 30
	}
	ww, hh := w-2, h-2 // without the lines between the cells
	cols := [3]float32{round(ww * 400 / 1060), round(ww * 330 / 1060)}
	// The middle row, of words to choose from, grows less than the others.
	mid := min(round(hh*196/708), 236)
	if large {
		mid = min(round(hh*.29), 268)
	}
	rows := [3]float32{round((hh - mid) * 300 / 512), mid}
	if at, ok := controlAt[x]; ok {
		if x == "map" {
			cols = [3]float32{col, round((ww - col) / 2)}
			rows = [3]float32{hh - 2*strip, strip}
		} else {
			for i := range cols {
				cols[i] = col
			}
			cols[at[1]] = ww - 2*col
			// The row over the open one keeps the headline and the map.
			rows = [3]float32{top, strip, strip}
			rows[at[0]] = hh - top - strip
		}
	}
	cols[2] = ww - cols[0] - cols[1]
	rows[2] = hh - rows[0] - rows[1]
	xs := [3]float32{0, cols[0] + 1, cols[0] + cols[1] + 2}
	ys := [3]float32{0, rows[0] + 1, rows[0] + rows[1] + 2}
	out := map[string]ui.Rect{}
	for id, at := range controlAt {
		r := ui.Rect{X: xs[at[1]], Y: ys[at[0]], W: cols[at[1]], H: rows[at[0]]}
		if id == "map" {
			r.W = w - r.X
		}
		out[id] = r
	}
	return out
}

// focused is the group 总控 shows alone, "" for all. Only rule mode tells
// the groups apart. Read in a binding, it follows the choice and the mode.
func (u *UI) focused() string {
	id := u.home.focus.Get()
	if id == "" || !u.hasRoutesTab() {
		return ""
	}
	sn := u.snap.Get()
	if sn.Mode != "rule" || !slices.ContainsFunc(sn.Routes, func(r RouteView) bool { return r.ID == id }) {
		return ""
	}
	return id
}

// focusOn shows group rid alone, or all of them again if it is the one shown.
func (u *UI) focusOn(rid string) {
	if ui.Untrack(u.focused) == rid {
		rid = ""
	}
	u.home.focus.Set(rid)
}

// watchRoute shows group rid alone on 总控, from another page.
func (u *UI) watchRoute(rid string) {
	u.home.fold()
	u.home.focus.Set(rid)
	u.page.Set("home")
}

// carried is what goes through group rid now; "" is everything.
type carried struct {
	down, up, today int64
	conns, failed   int
	apps            []AppRate
}

// flowOf is what goes through group rid in tick t, "" for everything. In
// the global and the direct mode 其他流量 stands for all that is not a
// locked group's, which the core does not tell by group.
func (u *UI) flowOf(t Tick, rid string) carried {
	sn := u.snap.Get()
	all := carried{down: t.Down, up: t.Up, today: t.TodayDown, conns: t.Active, failed: t.Failed, apps: t.Apps}
	switch {
	case rid == "":
		return all
	case rid == routes.Default && sn.Mode != "rule":
		for _, r := range sn.Routes {
			if r.Locked {
				rt := t.Routes[r.ID]
				all.down, all.up, all.conns = all.down-t.ByRoute[r.ID], all.up-rt.Up, all.conns-rt.Conns
			}
		}
		all.down, all.up, all.conns = max(0, all.down), max(0, all.up), max(0, all.conns)
		return all
	}
	rt := t.Routes[rid]
	return carried{down: t.ByRoute[rid], up: rt.Up, today: int64(float64(t.TodayDown) * u.route(rid).Share), conns: rt.Conns, failed: rt.Failed, apps: rt.Apps}
}

// shownFlow is flowOf the group shown alone, or everything.
func (u *UI) shownFlow() carried { return u.flowOf(u.tick.Get(), u.focused()) }

// controlView is view v of 总控's cell id, at box's size. The map has a way
// of its own (cell).
func (u *UI) controlView(p *pal, id, v string, box ui.Rect) {
	switch id {
	case "hero":
		switch v {
		case "normal":
			if u.home.layout().wide {
				u.exitWide(p, box)
				return
			}
			u.exitNormal(p, box)
		case "expanded":
			u.exitExpanded(p, box)
		default:
			u.exitCompact(p, variant(box))
		}
	case "mode":
		switch v {
		case "normal":
			u.modeNormal(p, box)
		case "expanded":
			u.modeExpanded(p)
		default:
			u.modeCompact(p, variant(box))
		}
	case "takeover":
		switch v {
		case "normal":
			u.takeNormal(p, box)
		case "expanded":
			u.takeExpanded(p)
		default:
			u.takeCompact(p, variant(box))
		}
	case "groups":
		switch v {
		case "normal":
			if u.home.layout().wide {
				u.groupsTable(p, box, true)
				return
			}
			u.groupsNormal(p, box)
		case "expanded":
			u.groupsExpanded(p, box)
		default:
			u.groupsCompact(p, variant(box), box.H)
		}
	case "traffic":
		if v == "expanded" {
			u.trafficExpanded(p, box.W)
			return
		}
		u.trafficWatch(p, box)
	case "apps":
		switch v {
		case "normal":
			if u.home.layout().wide {
				u.appsWide(p, box)
				return
			}
			u.appsWatch(p, box)
		case "expanded":
			u.appsWatchOpen(p)
		default:
			u.appsWatchCompact(p, variant(box), box)
		}
	case "events":
		switch v {
		case "normal":
			if u.home.layout().wide {
				u.notesWide(p, box)
				return
			}
			u.notesWatch(p, box)
		case "expanded":
			u.notesOpen(p)
		default:
			u.notesCompact(p, variant(box), box)
		}
	}
}

// ---- 当前出口 ----

// policyShort is how group r chooses its exit, in a word for a list.
func (u *UI) policyShort(r RouteView) string {
	switch {
	case r.Reject:
		return i18n.T("拒绝", "Block")
	case u.snap.Get().ByConfig(r.ID):
		if r.Direct {
			return i18n.T("直连", "Direct")
		}
		if !u.importedChooses(r.ID) {
			return i18n.T("自动", "Auto") // url-test, fallback, load-balance
		}
		return i18n.T("选定", "Chosen")
	case !routes.ChoosesExit(r.ID):
		return i18n.T("直连", "Direct")
	}
	switch u.policyType(r.ID) {
	case routes.ModeFixed:
		return i18n.T("选定", "Chosen")
	case routes.ModeOrder:
		return i18n.T("顺序", "Order")
	case "follow":
		return i18n.T("跟随", "Follow")
	case "direct":
		return i18n.T("直连", "Direct")
	}
	return i18n.T("自动", "Auto")
}

// importedChooses says whether route rid is an imported config's group whose
// member is chosen by hand.
func (u *UI) importedChooses(rid string) bool {
	im := u.snap.Get().Config()
	return im != nil && slices.ContainsFunc(im.Groups, func(g GroupView) bool { return g.Route == rid && g.Selectable })
}

// policyLong is the strategy's whole name (policyTypes).
func (u *UI) policyLong(r RouteView) string {
	if r.Reject || u.snap.Get().ByConfig(r.ID) || !routes.ChoosesExit(r.ID) {
		if r.Reject {
			return i18n.T("拒绝连接", "Block connections")
		}
		if r.Direct {
			return i18n.T("直接连接", "Direct")
		}
		return u.policyShort(r)
	}
	cur := u.policyType(r.ID)
	for _, t := range policyTypes(r.ID) {
		if t[0] == cur {
			return t[1]
		}
	}
	return policyTypes(r.ID)[0][1]
}

// picks says whether group r's node or strategy is chosen in the drawer.
func (u *UI) picks(r RouteView) bool {
	if u.snap.Get().ByConfig(r.ID) {
		return !r.Direct
	}
	return routes.ChoosesExit(r.ID)
}

// exitNormal is 当前出口 on the board: the node traffic leaves by, large,
// where it is, what goes through it, how fast it answers, and what changes
// it.
func (u *UI) exitNormal(p *pal, box ui.Rect) {
	now := u.heroNowOf(p, false)
	room := box.W - 2*paneX
	band := box.H <= exitBandLarge && box.W >= 560
	if band {
		room -= exitSideW + space5
	}
	type look struct {
		heroExitLook
		pick bool
	}
	big, small := float32(41), float32(22)
	low := box.H < 285 && !band
	tight := func(a, b float32) float32 {
		if low {
			return a
		}
		return b
	}
	if low {
		big = 34
	}
	words := func() {
		u.exitHead(p)
		// The whole line, the flag, and the name, opens the cell, or the
		// drawer where there is no other group to show.
		wide := u.home.layout().wide // its nodes are under it
		leads := func() bool { return !wide && u.exitOpens() || !wide && u.flowPicks(now.Get().mode, now.Get().rid) }
		line := ui.ButtonBase().Key("flow-node").Group().Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Baseline), s.Margin(tight(8, 14), -8, 0, -8), s.Padding(2, 8), s.Radius(p.r(radiusBox)), s.MinWidth(0),
			s.When(leads, s.Hover(s.Background(p.hover)), s.Pressed(s.Background(p.hair2))),
			s.Cursor(s.CursorPointer)).
			Label(func() string { return now.Get().headline }).Tooltip(func() string {
			if u.exitOpens() {
				return i18n.T("选择要显示的分组", "Choose the group to show")
			}
			return i18n.T("换节点", "Change node")
		}).Disabled(func() bool { return !leads() }).DimDisabled(false).OnClick(func() { u.openCell("hero") })
		line.Children(func() {
			u.share(exitMatch{"default"}, "exit", func() ui.Element {
				return ui.Row().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					ui.DynamicOn(func() look {
						n := now.Get()
						fit := room - 4
						if n.ok && p.pick != "" {
							fit -= 10
						}
						size := big
						for ; size > small; size-- {
							w := p.dispWidth(n.headline, size, 600)
							if n.ok { // as flagged lays it out
								w += round(size*.8) + round(size*.34)
							}
							if w <= fit {
								break
							}
						}
						return look{heroExitLook{n.ok && !n.hijacked, n.flag, size, n.switching}, u.flowPicks(n.mode, n.rid)}
					}, func(l look) {
						text := func(block bool) ui.Element {
							return heroExitText(p, now, l.size, l.switching, block).Style(s.Shrink(1), s.MinWidth(0))
						}
						ex := u.heroEx(ui.Untrack(now.Get))
						switch {
						case l.ok && p.pick != "":
							heroBlock(p, ex, l.size, text)
						case l.ok:
							flagged(p, ex, l.size, func() { text(false) }).Style(s.Shrink(1), s.MinWidth(0))
						default:
							text(false)
						}
					})
				})
			})
		})
		u.flowDeck(p, now)
		ui.Text(u.flowSay).Key("exit-flow").Style(s.FontSize(textBody), s.FontFeatures("tnum"), s.TextColor(p.mute), s.SingleLine(true), s.Margin(3, 0, 0, 0), s.MinHeight(17)).Tooltip(u.flowSay)
	}
	acts := func() {
		u.exitDelay(p, now, tight(26, 34))
		btns := ui.Row()
		if band {
			hangs(btns, p, false, true)
		}
		btns.Key("flow-btns").Style(s.Gap(8), s.MarginTop(tight(10, 16)), s.Align(s.Center), s.MinHeight(ctlM), s.NoShrink(true)).Children(func() {
			ui.DynamicOn(func() flowHeadLook {
				n := now.Get()
				r := u.route(n.rid)
				return flowHeadLook{n.rid, n.mode, n.nodes, u.snap.Get().ByConfig(n.rid), u.picks(r), u.policyLong(r)}
			}, func(l flowHeadLook) { u.flowButtons(p, l) })
		})
	}
	if band {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(18, paneX), s.Gap(space5), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).Children(words)
			ui.Column().Key("exit-side").Style(s.MinWidth(0), s.NoShrink(true), s.MaxWidth(exitSideW), s.Align(s.End), s.Justify(s.End)).Children(acts)
		})
		return
	}
	pad(16).Style(s.Padding(tight(14, 18), paneX, tight(14, 20), paneX)).Children(func() {
		words()
		ui.Spacer()
		acts()
	})
}

// flowHeadLook is what the hero's buttons are made by.
type flowHeadLook struct {
	rid, mode              string
	nodes, imported, picks bool
	label                  string
}

// exitLabel is whose exit the hero shows.
func (u *UI) exitLabel() string {
	switch {
	case u.snap.Get().Mode == "rule":
		return u.heroLabel(u.heroRoute())
	case u.anyLocked():
		return i18n.T("其余流量的出口", "Exit for the rest of the traffic")
	}
	return i18n.T("全部流量的出口", "Exit for all traffic")
}

// exitHead is the hero's title; where another group can be shown, with the
// mark of a cell that opens.
func (u *UI) exitHead(p *pal) {
	type look struct {
		label, rid string
		opens      bool
	}
	ui.Row().Key("exit-head").Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0), s.MinHeight(18), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(func() look { return look{u.exitLabel(), u.focused(), u.exitOpens()} }, func(l look) {
			if l.rid != "" {
				swatch(p.routeColor(l.rid), 8).Style(s.NoShrink(true))
			}
			if l.opens && !u.home.layout().wide {
				boardKicker(p, "exit", l.label, false)
				return
			}
			cellKicker(p, "exit", l.label).Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		})
	})
}

// exitOpens says whether 当前出口 opens: there is a group to choose. Only
// the rule mode tells them apart.
func (u *UI) exitOpens() bool {
	return u.hasRoutesTab() && u.snap.Get().Mode == "rule" && len(u.heroChoices()) > 1
}

// exitExpanded is 当前出口 open: the groups it can show, each with its node.
// A press on one shows it, on the whole board, and puts the cell back; its
// button changes its node, the cell staying open.
func (u *UI) exitExpanded(p *pal, box ui.Rect) {
	u.detailHead(p, "exit", i18n.T("当前出口", "Exit now"), func() {
		detailTitle(p, i18n.T("选择要显示的分组", "Choose the group to show"))
	}, nil)
	rows := func() []routeRowItem {
		all := u.routeRows(p, box.W-2*paneX, 0, true, false)
		var out []routeRowItem
		for _, r := range u.heroChoices() {
			if i := slices.IndexFunc(all, func(it routeRowItem) bool { return it.rid == r.ID }); i >= 0 {
				out = append(out, all[i])
			}
		}
		return out
	}
	ui.ScrollView().Key("exit-groups").Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Role(ui.RoleRadioGroup).Label(i18n.T("选择要显示的分组", "Choose the group to show")).Children(func() {
		ui.ForStore(rows, func(r routeRowItem) string { return r.rid }, func(rs *ui.Store[routeRowItem]) { u.exitChoice(p, rs, box.W) })
	})
	ui.Row().Style(s.Padding(10, paneX, 14, paneX), s.NoShrink(true)).Children(func() {
		ui.Text(i18n.T("线路、流量、应用和事件也只显示所选分组；选「其他流量」显示全部", "Lines, traffic, apps and events show that group alone too; Other traffic shows everything")).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.MaxLines(2), s.Shrink(1), s.MinWidth(0))
	})
}

// exitChoice is a group to show, in 当前出口 open.
func (u *UI) exitChoice(p *pal, rs *ui.Store[routeRowItem], w float32) {
	rid := rs.Peek().rid
	on := func() bool { return u.heroRoute() == rid }
	show := func() {
		if rid == routes.Default { // the hero as it is, beside everything
			u.home.focus.Set("")
		} else {
			u.home.focus.Set(rid)
		}
		u.home.fold()
	}
	chosen := p.card
	if flat(p) {
		chosen = focusFill(p)
	}
	ui.Row().Key(rid).Style(s.Gap(12), s.MinHeight(56), s.NoShrink(true), s.Align(s.Center), s.Padding(0, paneX), s.BorderColor(p.hair2), ruleB(p), s.When(on, s.Background(chosen))).Children(func() {
		ui.Show(on, func() {
			ui.Box().Key("on").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(3), s.Background(p.routeColor(rid))).IgnoreInput(true)
		})
		u.rowSeen(rs)
		ui.ButtonBase().Key("show").Style(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.Justify(s.Start), s.Height(s.Fill), s.MinHeight(55), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).
			Role(ui.RoleRadio).Checked(on).Label(func() string { return rs.Get().name }).OnClick(show).Children(func() {
			swatch(p.routeColor(rid), 8).Style(s.NoShrink(true))
			ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
					ui.Text(func() string { return rs.Get().name }).Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
					ui.Show(func() bool { return rs.Get().locked }, func() { lockMark(p, func() RouteView { return u.route(rid) }, 11) })
				})
				ui.Text(func() string { return u.policyLong(u.route(rid)) }).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true))
			})
			type exit struct {
				has  bool
				flag string
			}
			ui.Row().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center)).Children(func() {
				ui.DynamicOn(func() exit { r := rs.Get(); return exit{r.hasNode, nodeFlag(r.node)} }, func(e exit) {
					text := func() {
						ui.Text(func() string { return rs.Get().exit }).Style(s.FontSize(textBody), s.TextColor(p.ink), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
					}
					if e.has {
						flagged(p, rs.Peek().node, 13.5, text).Style(s.Shrink(1), s.MinWidth(0))
						return
					}
					text()
				})
			})
			ui.Row().Style(s.Width(flowDelayW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
				type delay struct{ ok, bad bool }
				ui.DynamicOn(func() delay {
					r := rs.Get()
					return delay{r.hasNode, r.hasNode && r.node.Tested && r.node.Delay <= 0}
				}, func(d delay) {
					switch {
					case d.bad:
						failedDelay(p, rs.Peek().node, 11)
					case d.ok:
						ui.Text(func() string { return rs.Get().delay }).Style(s.FontSize(textMeta), s.FontWeight(600), s.FontFeatures("tnum"), s.NoWrap(true),
							s.TextColor(func() s.Color { n := rs.Get().node; return delayColor(p, n.Delay, n.Tested) }))
					default:
						ui.Text("—").Style(s.FontSize(textMeta), s.TextColor(p.mute))
					}
				})
			})
			if w >= 560 { // what goes through it, where there is room
				ui.Text(func() string {
					if d := u.flowOf(u.tick.Get(), rid).down; d > 0 {
						return fmtRate(d)
					}
					return "—"
				}).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.ink2), s.Width(flowRateW), s.NoShrink(true), s.NoWrap(true), s.TextAlign(s.End))
			}
		})
		ui.Show(func() bool { return u.flowPicks(u.snap.Get().Mode, rid) }, func() {
			pill(p, i18n.T("换节点", "Change node"), false).Key("change").Style(s.NoShrink(true)).OnClick(func() { u.openDrawer(rid) })
		})
	})
}

// exitDelay is how fast the node answers, large, its last tests, and the
// address it leaves by.
func (u *UI) exitDelay(p *pal, now *ui.Memo[heroNow], size float32) {
	type delay struct {
		ok, tested, timedOut bool
		ms                   int
		hist                 string
		ip                   string
	}
	ui.DynamicOn(func() delay {
		n := now.Get()
		d := delay{n.ok && n.on && !n.hijacked, n.tested, n.timedOut, n.delay, n.hist, ""}
		if d.ok {
			d.ip = u.heroEx(n).Where.IP
		}
		return d
	}, func(d delay) {
		if !d.ok {
			return
		}
		ex := u.heroEx(ui.Untrack(now.Get))
		ui.Row().Key("exit-delay").Style(s.Gap(14), s.Align(s.End), s.NoShrink(true), s.MinHeight(size)).Children(func() {
			switch {
			case !d.tested:
				ui.Text(i18n.T("未测速", "Not tested")).Style(s.FontSize(textSection), s.TextColor(p.mute), s.NoWrap(true), s.NoShrink(true))
			case d.timedOut || d.ms <= 0:
				failedDelay(p, ex, 17)
			default:
				col := delayColor(p, ex.Delay, ex.Tested)
				ui.Row().Style(s.Gap(5), s.Align(s.Baseline), s.NoShrink(true)).Children(func() {
					disp(ui.Text(itoa(d.ms)), p).Style(s.FontSize(size), s.LineHeight(1), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(col), s.NoWrap(true)).ContentTransition(morphText)
					ui.Text("ms").Style(s.FontSize(textRow), s.FontWeight(600), s.TextColor(col))
				})
			}
			if hist := ex.History; len(hist) > 0 {
				hist = hist[max(0, len(hist)-10):]
				stabilityBars(p, hist, 5, 16).Style(s.NoShrink(true), s.Margin(0, 0, 4, 0)).Tooltip(fmt.Sprintf(i18n.T("最近 %d 次测速", "Last %d tests"), len(hist)))
			}
			if d.ip != "" {
				ui.Spacer()
				ui.Text(d.ip).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.mute), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Margin(0, 0, 2, 0)).Tooltip(i18n.T("出口 IP ", "Exit IP ") + exitNet(ex.Where))
			}
		})
	})
}

// flowPicks says whether, in mode, group rid's node can be changed from the
// hero.
func (u *UI) flowPicks(mode, rid string) bool {
	return mode != "direct" && len(u.snap.Get().Nodes) > 0 && (mode == "global" || u.picks(u.route(rid)))
}

// flowWho is whose exit the headline is.
func (u *UI) flowWho() string {
	if u.snap.Get().Mode == "rule" {
		return u.route(u.heroRoute()).Name
	}
	if u.anyLocked() {
		return i18n.T("其余流量", "The rest of the traffic")
	}
	return i18n.T("全部流量", "All traffic")
}

// flowSay is what goes through the group shown now.
func (u *UI) flowSay() string {
	sn := u.snap.Get()
	if !sn.Takeover.On && u.tick.Get().Active == 0 {
		return ""
	}
	rid := u.heroRoute()
	r := u.route(rid)
	if r.Reject && sn.Mode == "rule" {
		return fmt.Sprintf(i18n.T("今日拦截 %d 次", "Blocked %d× today"), u.tick.Get().Blocked)
	}
	f := u.flowOf(u.tick.Get(), rid)
	say := fmtRate(f.down) + " · " + fmt.Sprintf(i18n.T("%d 个连接", "%d connections"), f.conns)
	if sn.Mode == "rule" {
		say += " · " + fmt.Sprintf(i18n.T("今日 %d%%", "%d%% of today"), sharePct(r.Share))
	}
	return say
}

// flowDeck is the line under the headline: where the node is and what it
// is, or what there is to say instead.
func (u *UI) flowDeck(p *pal, now *ui.Memo[heroNow]) {
	ui.Row().Key("flow-deck").Style(s.Gap(8), s.Margin(4, 0, 0, 0), s.Align(s.Center), s.MinWidth(0), s.MinHeight(17)).Children(func() {
		say := func(text string, col s.Color) ui.Element {
			return ui.Text(text).Style(s.FontSize(textBody), s.TextColor(col), s.MaxLines(1), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0)).Tooltip(text)
		}
		addr := func(l Located) {
			if l.IP == "" {
				return
			}
			ui.Spacer()
			ui.Text(l.IP).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.mute), s.SingleLine(true), s.MaxWidth(150), s.NoShrink(true)).Tooltip(i18n.T("出口 IP ", "Exit IP ") + exitNet(l))
		}
		type look struct {
			n       heroNow
			you     string
			blocked int
		}
		ui.DynamicOn(func() look {
			l := look{n: now.Get()}
			if y := u.snap.Get().You; y != nil {
				l.you = fmt.Sprint(y.Place, exitNet(*y))
			}
			if u.route(l.n.rid).Reject {
				l.blocked = u.tick.Get().Blocked
			}
			return l
		}, func(l look) {
			n := l.n
			r := u.routeNow(n.rid)
			direct := func() {
				word := i18n.T("不经过节点", "No node")
				you := u.snap.Peek().You
				if you == nil {
					say(word, p.ink2)
					return
				}
				if you.Org != "" {
					word = you.Org + " · " + word
				}
				if you.Place != nil {
					word = placeName(NodeView{Where: *you}) + " · " + word
				}
				say(word, p.ink2)
				addr(*you)
			}
			switch {
			case n.switching:
				shimmer(say(i18n.T("正在切换并测速…", "Switching and testing…"), p.ink2), true, p)
			case n.bad:
				say(i18n.T("网页流量没有经过 FishLine", "Web traffic isn't going through FishLine"), p.ink2)
			case !n.on:
				say(i18n.T("没设代理的应用直接连接 · 现在也可以先选好", "Apps without a proxy go direct · you can choose ahead of time"), p.ink2)
			case n.ok:
				ui.Text(n.place).Style(s.FontSize(textBody), s.TextColor(p.ink2), s.NoWrap(true), s.NoShrink(true))
				locTag(p, n.src)
				parts := []string{}
				for _, w := range []string{n.typ, n.provider} {
					if w != "" {
						parts = append(parts, w)
					}
				}
				say("· "+strings.Join(parts, " · "), p.ink2)
			case n.mode == "direct":
				direct()
			case r.Reject:
				say(fmt.Sprintf(i18n.T("命中规则的连接会被断开 · 今日 %d 次", "Connections its rules match are cut · %d today"), l.blocked), p.ink2)
			case n.direct:
				direct()
			case !n.nodes:
				say(i18n.T("添加提供商后，这里显示正在用的节点", "Once you add a provider, the node in use shows here"), p.ink2)
			case n.ends == "DIRECT":
				direct()
			case n.ends != "":
				say(endsLine(n), p.ink2)
			case n.locked:
				say(i18n.T("没有可用节点，连接已断开，不改为直接连接", "No usable node: connections are cut, not sent direct"), p.signal)
			default:
				say(fmt.Sprintf(i18n.T("「%s」范围内的节点都不可用", "None of the nodes %s may use work"), n.name), p.signal)
			}
		})
	})
}

// flowButtons are the headline's: the node, the strategy, or what there is
// to do when there is neither.
func (u *UI) flowButtons(p *pal, l flowHeadLook) {
	switch {
	case l.mode == "direct":
		pill(p, i18n.T("切换到规则模式", "Switch to rule mode"), false).OnClick(func() { u.setMode("rule") })
	case !l.nodes:
		pill(p, i18n.T("添加提供商", "Add provider"), true).OnClick(func() { u.page.Set("providers") })
	case l.mode == "rule" && !l.picks:
		pill(p, i18n.T("查看规则", "View rules"), false).OnClick(func() {
			u.openRoutes(l.rid, "")
			u.cellTab().Set("rules")
		})
	default:
		if !u.home.layout().wide { // its nodes are in sight
			pill(p, i18n.T("换节点", "Change node"), true).Key("change").OnClick(func() { u.openDrawer(l.rid) })
		}
		if l.imported {
			return
		}
		b := ui.ButtonBase().Key("policy").Label(i18n.T("节点策略", "Node strategy") + " " + l.label).Tooltip(i18n.T("换策略", "Change the strategy")).OnClick(func() { u.openDrawer(l.rid) })
		col := ctlFrame(b, p, ctlPlain, ctlM)
		b.Children(func() {
			ctlWord(p, i18n.T("策略", "Strategy"), p.mute, 500)
			ctlWord(p, l.label, col, 600)
			chevron(p.ink2, false)
		})
	}
}

// setMode asks the app for mode m, unless it is the one in use.
func (u *UI) setMode(m string) {
	if u.snap.Peek().Mode != m && u.app != nil {
		u.do(func() error { return u.app.setMode(m) })
	}
}

// exitCompact is 当前出口 squeezed.
func (u *UI) exitCompact(p *pal, v string) {
	now := u.heroNowOf(p, false)
	sub := func() string {
		var parts []string
		if n := now.Get(); n.ok && n.on && !n.hijacked && n.tested && !n.timedOut && n.delay > 0 {
			parts = append(parts, fmt.Sprintf("%d ms", n.delay))
		}
		if say := u.flowSay(); say != "" {
			parts = append(parts, say)
		}
		return strings.Join(parts, " · ")
	}
	ui.DynamicOn(u.exitLabel, func(label string) {
		u.compactWith(p, v, "exit", label, nil, func(size float32) { u.flowExitLine(p, size) }, nil, sub, nil)
	})
}

