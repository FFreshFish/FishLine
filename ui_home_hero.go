package main

// Extracted from ui_home.go (lines 1704-2929) during FishLine architecture modularization.

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
)

// ---- Hero: the exit ----

// exitNode is the node the default route uses now, if traffic goes
// through one. It is to be shown: the window tests its delay while the
// element being made lasts.
func (u *UI) exitNode() (NodeView, bool) {
	return u.heroExit(routes.Default)
}

// heroRoute is the route group the hero shows: the one chosen for it
// (settings.HeroRoute), or the default route while none is or the one
// chosen is gone or can no longer leave by a node.
func (u *UI) heroRoute() string {
	if u.hasRoutesTab() { // 总控 shows the group pressed in its list
		return cmp.Or(u.focused(), routes.Default)
	}
	var ids []string
	for _, r := range u.heroChoices() {
		ids = append(ids, r.ID)
	}
	return u.shownSettings().Hero(ids)
}

// heroChoices are the route groups the hero can show (heroRoutes).
func (u *UI) heroChoices() []RouteView {
	return heroRoutes(u.snap.Get(), u.shownSettings().Routing.GroupOrder())
}

// heroRoutes are the route groups the hero can show, the default route
// first: those whose exit can be chosen, as the route list opens them, in
// order, the groups' own.
func heroRoutes(s Snapshot, order []string) []RouteView {
	var def, rest []RouteView
	for _, r := range s.Routes {
		switch {
		case r.Direct && (!routes.ChoosesExit(r.ID) || s.ByConfig(r.ID)):
			// 直连, 拦截: nothing to watch or change
		case r.ID == routes.Default:
			def = append(def, r)
		default:
			rest = append(rest, r)
		}
	}
	if s.Imported == nil { // as the route list orders them
		slices.SortStableFunc(rest, func(a, b RouteView) int {
			return cmp.Compare(slices.Index(order, a.ID), slices.Index(order, b.ID))
		})
	}
	return append(def, rest...)
}

// heroExit is the node route rid uses now, if its traffic goes through
// one (heroExitNode), to be shown: the window tests its delay while the
// element being made lasts. Call it where elements are made, not in a
// binding.
func (u *UI) heroExit(rid string) (NodeView, bool) {
	n, url, ok := u.heroExitNode(rid)
	if ok {
		u.see(n.Name, url)
	}
	return n, ok
}

// heroExitNode is the node route rid uses now, if its traffic goes
// through one, and the address its delay is tested on: for the default
// route the core's exit, which covers a chain's end; for another, its node
// in use. It reads, and is fit for a binding.
func (u *UI) heroExitNode(rid string) (NodeView, string, bool) {
	s := u.snap.Get()
	if rid == routes.Default {
		if !s.Takeover.On || s.Mode == "direct" || s.Exit == nil {
			return NodeView{}, "", false
		}
		n, ok := u.node(s.Exit.Node)
		return n, u.route(routes.Default).Main.URL, ok
	}
	r := u.route(rid)
	if !s.Takeover.On || r.Direct || s.Mode == "direct" && !r.Locked {
		return NodeView{}, "", false
	}
	n, ok := u.node(r.Node)
	if !ok {
		return NodeView{}, "", false
	}
	return n.On(rid), r.Main.URL, true
}

// heroLabel is the hero's title: what its route is.
func (u *UI) heroLabel(rid string) string {
	if rid == routes.Default {
		return i18n.T("其他流量的出口", "Exit for other traffic")
	}
	return fmt.Sprintf(i18n.T("%s 的出口", "Exit for %s"), u.route(rid).Name)
}

// setHeroRoute shows route group rid on the hero, from now on.
func (u *UI) setHeroRoute(rid string) {
	if rid == routes.Default {
		rid = ""
	}
	u.changeRouting(func(s *settings.Settings) { s.HeroRoute = rid }, nil)
}

// The sizes of the hero's headline: from heroBig to heroSmall, and in a
// short cell from heroShort to heroLeast.
const heroBig, heroSmall, heroShort, heroLeast = 46, 30, 36, 22

// heroSize is the largest size, from big down to small, at which
// the hero's headline fits on one line in room DIPs (with its flag when
// flag): a long node name such as "Origin-Hysteria2-443" otherwise breaks
// at its hyphens and runs past the cell. one is false when it doesn't fit
// even at small. Before the room is known (0), the headline is big.
func (p *pal) heroSize(s string, room float32, flag bool, big, small float32) (size float32, one bool) {
	if room <= 0 {
		return big, true
	}
	for size = big; size >= small; size -= 2 {
		r := room
		if flag { // as flagged lays it out
			r -= round(round(size*.62)*4/3) + round(size*.36)
		}
		w := ui.ShapeText(s, style.Of(style.FontSize(p.measureSize(size)), style.FontWeight(600)), 0).Width
		w -= .8 * size / heroBig * float32(len([]rune(s))) // its letter spacing
		if w <= r {
			return size, true
		}
	}
	return small, false
}

func stabilityBars(p *pal, hist []int, w, h float32) ui.Element {
	return stabilityBarsIn(p, p.ink.Alpha(.7), hist, w, h)
}

// stabilityDots is a node's recent tests as dots, oldest first, each in
// its delay's color, a failure in the signal's; none tested, nothing.
const stabilityDot, stabilityGap = 5, 3

// stabilityDotsW is how wide stabilityDots draws hist.
func stabilityDotsW(hist []int) float32 {
	return float32(max(len(hist), 1))*(stabilityDot+stabilityGap) - stabilityGap
}

func stabilityDots(p *pal, hist []int) ui.Element {
	const d, gap = stabilityDot, stabilityGap
	return ui.Box().Style(style.Width(stabilityDotsW(hist)), style.Height(d), style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		for i, ms := range hist {
			col := p.signal
			if ms > 0 {
				col = delayColor(p, ms, true)
			}
			pt.Fill(ui.Rect{X: r.X + float32(i)*(d+gap), Y: r.Y, W: d, H: d}, col, d/2)
		}
	})
}

// protoShort is a node's protocol as people write it in short: HY2 for
// Hysteria2, SS for Shadowsocks; the core's own name for the rest.
func protoShort(t string) string {
	switch strings.ToLower(t) {
	case "shadowsocks":
		return "SS"
	case "shadowsocksr":
		return "SSR"
	case "vmess":
		return "VMess"
	case "vless":
		return "VLESS"
	case "hysteria2":
		return "HY2"
	case "hysteria":
		return "HY"
	case "tuic":
		return "TUIC"
	case "wireguard":
		return "WG"
	case "socks5":
		return "SOCKS5"
	case "http":
		return "HTTP"
	case "ssh":
		return "SSH"
	}
	return t
}

func stabilityBarsIn(p *pal, ink style.Color, hist []int, w, h float32) ui.Element {
	n := len(hist)
	return ui.Box().Style(style.Width(float32(max(n, 1))*(w+3)), style.Height(h)).Draw(func(pt *ui.Painter, r ui.Rect) {
		for i, d := range hist {
			bh := h
			col := p.signal
			if d > 0 {
				bh = max(3, h-float32(d)/7)
				col = ink
			}
			x := r.X + float32(i)*(w+3)
			pt.Fill(ui.Rect{X: x, Y: r.Y + h - bh, W: w, H: bh}, col, 0)
		}
	})
}

// searchGlyph is a small magnifying glass, the mark of a search field.
func searchGlyph(col style.Color) {
	ui.Box().Style(style.Width(12), style.Height(12), style.NoShrink(true)).AccessHidden(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		var ring ui.Path
		ring.Circle(r.X+5, r.Y+5, 4)
		pt.StrokePath(&ring, 1.3, col)
		var handle ui.Path
		handle.MoveTo(r.X+8, r.Y+8).LineTo(r.X+11.5, r.Y+11.5).Cap(ui.RoundCap)
		pt.StrokePath(&handle, 1.3, col)
	})
}

// The filter row's measures: its padding, the gap before 测速, and what
// the search keeps at least twice of.
const (
	regionBarPad  = paneX
	regionBarGap  = space2
	regionSearchW = 180
)

// pickList is the node picker's rows, and the nodes its filters let
// through (the range in 自动最快, the region otherwise, and the search),
// which a download test takes its nodes from.
type pickList struct {
	rows  []pickRow
	shown []string
}

// pickRow is a row of the node picker: its head (lead, the filters, the
// notes), the columns' names, a heading, a node, or the line saying none
// match. A row holds all it shows, so that it is made again only as that
// changes; the head holds nothing, and stays.
type pickRow struct {
	kind string // "head", "cols", "heading", "node" or "empty"; an entry's "auto" and "autos"
	text string // a heading's

	n     NodeView
	place int  // its place in the order, from 1; 0 if not in it
	gone  bool // in the order, or picked, no longer among the nodes
	// on: the node the route is on; picked: ticked into the range while
	// picking; adding: a node 顺序备用 can add; sw: being switched to.
	on, picked, adding, sw bool
	// where is what the row says under the name: the place when the name
	// lacks it, then the protocol and source.
	showPlace bool
	more      string
	from      string // its provider's name, when there are several
	// words: a node with no test says so rather than "—", and one without
	// UDP says that (a composite node's entry, ui_composite_entry.go).
	words bool

	// The list's, which every row lays out by.
	byOrder, downloads, picking, except, fixed bool
	testing, downloading                       bool
	order                                      []string // 顺序备用's
	sortBy, mainName, url                      string
	cols                                       phoneNodeCols // a phone's
}

func pickKey(r pickRow) string {
	switch r.kind {
	case "node", "auto":
		return r.n.Name
	case "heading":
		return "\x01" + r.text
	}
	return "\x00" + r.kind
}

// nodeRegions are the regions the nodes are in, for the picker's region
// filter: all, each country, and unknown.
func (u *UI) nodeRegions() []nodeRegion {
	countries := map[string]string{}
	var order []string
	for _, n := range u.snap.Get().Nodes {
		if pl := n.Where.Place; pl != nil {
			if _, seen := countries[pl.Country]; !seen {
				countries[pl.Country] = pl.Flag
				order = append(order, pl.Country)
			}
		}
	}
	sort.Strings(order)
	regions := []nodeRegion{{"", "-", i18n.T("全部", "All")}}
	for _, cc := range order {
		regions = append(regions, nodeRegion{cc, countries[cc], cc})
	}
	return append(regions, nodeRegion{"?", "", i18n.T("未知", "Unknown")})
}

// goneNodes are the picks of q the core no longer lists, when it lists
// any: a pick is kept by name, so it comes back if its node does.
func (u *UI) goneNodes(q routes.Policy) []string {
	var gone []string
	if len(u.snap.Get().Nodes) > 0 {
		for _, name := range q.Nodes {
			if _, ok := u.node(name); !ok {
				gone = append(gone, name)
			}
		}
	}
	return gone
}

// nodePicker is the nodes route rid can leave by. What sits above them
// (lead, then the strategy's range, the regions, the notes and the test
// sites) is the list's first row, so it scrolls away with the nodes and
// leaves them the sheet: only the sheet's own header stays.
func (u *UI) nodePicker(p *pal, rid string, w float32, lead func(), seePage string) {
	h := &u.home
	phone := u.shell == "phone"
	ui.DynamicOn(func() bool { return u.snap.Get().ByConfig(rid) }, func(imported bool) {
		if imported {
			u.groupPicker(p, u.snap.Peek().Route(rid))
			return
		}
		u.targetsDialog(p, rid)
		u.bandwidthDialog(p, rid)
		list := ui.NewMemoFunc(func() pickList { return u.pickList(rid) }, func(a, b pickList) bool { return reflect.DeepEqual(a, b) })
		rows := func() []pickRow { return list.Get().rows }
		sorts := "pick-sort:" + seePage + ":" + rid
		var arrange func(node string)
		if phone {
			rows = u.phonePickRows(p, list)
			u.phonePickSorts(p, sorts, list)
			arrange = u.phonePickMoves(p, rid, "pick-move:"+seePage+":"+rid)
		}
		// With nothing to list, the same list holds the head and a line
		// saying so: a different container would move the search field,
		// which would lose the focus mid-word. The columns' names are a row
		// of their own, which stays at the top as the nodes scroll under it.
		lst := ui.List(rows, pickKey, func(it pickRow, _ ui.ListRow) {
			switch it.kind {
			case "head":
				ui.Column().Key("\x00head").Children(func() { u.pickHead(p, rid, lead, list, seePage) })
			case "cols":
				if phone {
					u.phonePickHead(p, sorts, it)
					return
				}
				u.pickCols(p, it)
			case "empty":
				ui.Text(i18n.T("没有符合条件的节点", "No nodes match")).Key("\x00empty").Style(style.FontSize(textBody), style.TextColor(p.mute), style.Padding(30, paneX))
			case "heading":
				ui.Text(it.text).Key(it.text).Style(style.FontSize(textMeta), style.FontWeight(600), style.TextColor(p.mute), style.Padding(12, nodeX(), 6, nodeX()))
			default:
				u.pickNode(p, rid, it, seePage, phone, arrange)
			}
		}).Header(func(it pickRow) bool { return it.kind == "cols" })
		if phone {
			lst.EstimatedRowHeight(phoneNodeH(p))
		}
		// Under the pointer, the nodes hold their order (pickList).
		u.detailScroll(lst.Key("nodes").Style(style.Grow(1)).OnHover(h.nodeHold.Set))
	})
}

// pickList works out the node picker's rows for route rid.
func (u *UI) pickList(rid string) pickList {
	h := &u.home
	s := u.snap.Get()
	r := s.Route(rid)
	q := u.policy(rid)
	query := strings.ToLower(strings.TrimSpace(h.query.Get()))
	region := h.region.Get()
	sortBy := h.sortBy.Get()
	picking := q.Mode == routes.ModeAuto && h.picking.Get() == rid
	hold := !picking && h.nodeHold.Get()
	testing := u.pending("test:" + rid)
	downloading := u.pending(bandwidthKey(rid))
	// listed is the range the list of 自动最快 shows: while picking, every
	// node the regions and sources allow.
	listed := q
	if picking {
		listed = withoutPicks(q)
	}
	queried := func(n NodeView) bool {
		return query == "" || strings.Contains(strings.ToLower(n.Display), query)
	}
	inTab := func(n NodeView) bool {
		return !(region == "?" && n.Where.Place != nil || region != "" && region != "?" && (n.Where.Place == nil || n.Where.Place.Country != region))
	}
	// A row is a node, or (in 顺序备用) one of the list's two headings.
	type pick struct {
		n     NodeView
		place int    // its place in the order, from 1; 0 if not in it
		head  string // a heading instead of a node
		gone  bool   // in the order, no longer among the nodes
	}
	var list []pick
	var shown []string
	for _, n := range s.Nodes {
		switch {
		case !queried(n):
		case q.Mode == routes.ModeAuto && !nodeInScope(listed, n):
		case q.Mode != routes.ModeAuto && !inTab(n):
		case q.Mode == routes.ModeOrder && slices.Contains(q.Order, n.Name):
			// Listed in the order above, which the region doesn't filter:
			// the region and the search say what a download test takes.
			shown = append(shown, n.Name)
		default:
			list = append(list, pick{n: n.On(rid)})
			shown = append(shown, n.Name)
		}
	}
	if picking {
		at := h.pickOrderOf(rid, sortBy, func() []NodeView {
			var all []NodeView
			for _, n := range s.Nodes {
				if nodeInScope(listed, n) { // withoutPicks(q) while picking
					all = append(all, n.On(rid))
				}
			}
			return all
		})
		// A node the order doesn't have (a provider brought it since) goes
		// below the rest, which are ranked as they were.
		place := func(p pick) int {
			if i, ok := at[p.n.Name]; ok {
				return i
			}
			return len(at)
		}
		sort.SliceStable(list, func(i, j int) bool { return place(list[i]) < place(list[j]) })
		var head []pick
		for _, name := range u.goneNodes(q) {
			head = append(head, pick{n: NodeView{Name: name, Display: display(name)}, gone: true})
		}
		list = append(head, list...)
	} else {
		sortNodes(list, func(p pick) NodeView { return p.n }, sortBy)
		// Held while the same nodes show for the same order: a search or
		// a region changing them sorts them afresh.
		held, prev := map[string]bool{}, make([]pick, len(h.nodeHeld))
		for i, name := range h.nodeHeld {
			held[name], prev[i].n.Name = true, name
		}
		same := h.heldFor == rid+"\x00"+sortBy && len(held) == len(list) &&
			!slices.ContainsFunc(list, func(p pick) bool { return !held[p.n.Name] })
		// Only a measured order (delay, Ping, speed) moves on its own; the
		// source and name orders follow the providers at once.
		measured := sortBy != "source" && sortBy != "name"
		if hold && same && measured {
			list = holdOrder(list, prev, func(p pick) string { return p.n.Name })
		}
		h.nodeHeld, h.heldFor = h.nodeHeld[:0], rid+"\x00"+sortBy
		for _, p := range list {
			h.nodeHeld = append(h.nodeHeld, p.n.Name)
		}
		if h.pickFor != "" {
			h.pickOrder, h.pickFor, h.pickSortBy = nil, "", ""
		}
	}
	if q.Mode == routes.ModeOrder {
		q.Order = remoteSorted(u, "order:"+rid, q.Order, func(name string) string { return name })
		head := []pick{{head: fmt.Sprintf(i18n.T("备用顺序 · %d", "Backup order · %d"), len(q.Order))}}
		for i, name := range q.Order {
			if n, ok := u.node(name); ok {
				head = append(head, pick{n: n.On(rid), place: i + 1})
			} else {
				head = append(head, pick{n: NodeView{Name: name, Display: display(name)}, place: i + 1, gone: true})
			}
		}
		list = append(append(head, pick{head: i18n.T("点击加入", "Click to add")}), list...)
	}
	out := pickList{rows: []pickRow{{kind: "head"}}, shown: shown}
	if len(list) == 0 {
		out.rows = append(out.rows, pickRow{kind: "empty"})
		return out
	}
	// In 顺序备用 every row has the same columns, in the order or not: its
	// place before the flag and the actions after the delays. A row leaves
	// empty the ones it doesn't use, so the two lists' flags, names, delays
	// and actions line up with each other and with the columns' names.
	all := pickRow{
		byOrder: q.Mode == routes.ModeOrder, picking: picking, except: q.ExceptNodes, fixed: q.Mode == routes.ModeFixed,
		testing: testing, downloading: downloading, sortBy: sortBy, mainName: r.Main.Name, url: r.Main.URL,
	}
	// The download column is there once a node in the list has been tested.
	all.downloads = slices.ContainsFunc(list, func(p pick) bool { return p.head == "" && p.n.Download != nil })
	if all.byOrder {
		all.order = q.Order
	}
	cols := all
	cols.kind = "cols"
	out.rows = append(out.rows, cols)
	switching := u.pending("node:" + rid)
	for _, item := range list {
		if item.head != "" {
			out.rows = append(out.rows, pickRow{kind: "heading", text: item.head})
			continue
		}
		row := all
		row.kind, row.n, row.place, row.gone = "node", item.n, item.place, item.gone
		ordered := item.place > 0
		row.adding = q.Mode == routes.ModeOrder && !ordered
		row.on = r.Node == item.n.Name && r.Broken == "" && !row.adding && !picking
		row.picked = picking && slices.Contains(q.Nodes, item.n.Name)
		row.sw = switching && row.on
		if !item.gone {
			// Only what the name and the flag do not say already: the
			// place when the name lacks it, and how it is known only
			// when that is news (measured, locating, unknown); "by
			// name" is most nodes' and would crowd out the rest.
			n := item.n
			row.showPlace = n.Where.Place == nil || !strings.Contains(n.Display, placeName(n))
			row.more = protoShort(n.Type)
			if len(s.Providers) > 1 {
				row.from = u.providerName(n.Provider)
				row.more += " · " + row.from
			}
			if row.showPlace || n.Where.Source != "name" {
				row.more = "· " + row.more
			}
		}
		out.rows = append(out.rows, row)
	}
	return out
}

// pickHead is the node picker's first row: lead, then one row, as 活动's
// filter, of a box holding what narrows the list (自动最快's range, the
// region otherwise) and the search, and 测速, as 提供商's, holding the
// delay and the download tests; under it the notes and the test sites.
func (u *UI) pickHead(p *pal, rid string, lead func(), list *ui.Memo[pickList], seePage string) {
	h := &u.home
	if lead != nil {
		lead()
	}
	hangs(ui.Row(), p, true, true).Style(style.Gap(regionBarGap), style.Padding(0, regionBarPad, space4, regionBarPad), style.BorderColor(p.hair2), style.Align(style.Start), ruleB(p)).Children(func() {
		bar := ui.Row().Key("nfbar").Style(style.Wrap(true), style.GapX(6), style.GapY(4), style.Align(style.Center), style.Padding(2, 2, 2, 10), style.MinHeight(ctlH(ctlM)), style.Radius(p.r(ctlR)), controlEdge(p), style.Grow(1), style.Basis(0), style.MinWidth(0))
		// The chips are made again as the range, the regions or picking
		// change; the search after them is not, so a subscription's update
		// does not take its focus mid-word. ＋ 筛选 offers the fields the
		// chips were last made with.
		scope := func() string { return fmt.Sprint(u.policy(rid), u.nodeRegions(), u.cellPicking().Get() == rid) }
		bar.Children(func() {
			var fields []scopeField
			ui.DynamicOn(scope, func(string) {
				q := ui.Untrack(func() routes.Policy { return u.policy(rid) })
				if q.Mode != routes.ModeAuto {
					fields = u.regionChip(p, ui.Untrack(u.nodeRegions))
				} else {
					fields = u.scopeChips(p, rid, q)
				}
			})
			searchGlyph(p.faint)
			ui.TextInputBase(h.query).Placeholder(i18n.T("搜索节点", "Search nodes")).
				OnKey(func(e ui.KeyEvent) bool {
					if e.Key != ui.KeyEscape || h.query.Peek() == "" {
						return false
					}
					h.query.Set("")
					return true
				}).Key("q").Style(style.Grow(1), style.Basis(0), style.MinWidth(regionSearchW/2), style.Padding(4, 4), style.FontSize(ctlFont), style.TextColor(p.ink)).
				FocusRing(false).Label(i18n.T("搜索节点", "Search nodes"))
			ui.Show(func() bool { return h.query.Get() != "" }, func() {
				ui.ButtonBase().Key("q-clear").Style(style.Padding(0, 6), style.AlignSelf(style.Stretch), style.Align(style.Center), style.NoShrink(true)).Group().
					Label(i18n.T("清除搜索", "Clear the search")).OnClick(func() { h.query.Set("") }).Children(func() {
					ui.Text("×").Style(style.FontSize(textBody), style.TextColor(p.mute))
				})
			})
			scopeAdd(p, func() []scopeField { return fields })
		})
		fieldState(bar, p)
		type test struct{ testing, downloading, by bool }
		ui.DynamicOn(func() test {
			return test{u.pending("test:" + rid), u.pending(bandwidthKey(rid)), u.policy(rid).ByDownload() && !u.route(rid).Direct}
		}, func(t test) {
			u.routeTestBtn(p, rid, t.testing, t.downloading, t.by, func() []string { return list.Peek().shown })
		})
	})
	ui.Dynamic(func() {
		if q := u.policy(rid); q.Mode == routes.ModeAuto && h.regionsEdit.Get() {
			u.commonRegionsRow(p, q)
		}
	})
	ui.Dynamic(func() { u.pickNotes(p, rid) })
	ui.Dynamic(func() { u.siteStrip(p, u.route(rid), u.pending("test:"+rid), seePage) })
}

// pickNotes are the lines under the node picker's filters: what the
// strategy does with them, and what is wrong.
func (u *UI) pickNotes(p *pal, rid string) {
	h := &u.home
	s := u.snap.Get()
	r := s.Route(rid)
	q := u.policy(rid)
	query := strings.ToLower(strings.TrimSpace(h.query.Get()))
	picking := q.Mode == routes.ModeAuto && h.picking.Get() == rid
	listed := q
	if picking {
		listed = withoutPicks(q)
	}
	note := func(text string, bad bool) {
		col := p.mute
		if bad {
			col = p.signal
		}
		ui.Text(text).Style(style.FontSize(textMeta), style.TextColor(col), style.Padding(space3, paneX, 0, paneX))
	}
	switch q.Mode {
	case routes.ModeAuto:
		switch {
		case picking && q.ExceptNodes:
			note(i18n.T("排除划掉的节点，其余节点仍按地区和来源筛选。订阅更新后按名字保留。", "Crossed-out nodes are excluded. The remaining nodes still follow the region and source filters. Picks are kept by name when a subscription updates."), false)
		case picking:
			note(i18n.T("勾选的节点就是范围，自动最快只在它们之间选；一个都不勾就是地区和来源里的全部。订阅更新后按名字保留。", "The ticked nodes are the range, and the fastest is picked among them; none ticked is every node the regions and sources allow. Picks are kept by name when a subscription updates."), false)
		case r.Broken == "all":
			note(lockedOutSay(), true)
		case r.Broken != "":
			note(i18n.T("这个范围里没有可用节点，放宽地区、来源或勾选的节点。范围不会被悄悄放宽。", "No usable node in this range: widen the regions, sources or picked nodes. A range is never widened on its own."), true)
		case q.ByDownload():
			note(u.downloadSay(r, q), false)
		}
		if query != "" {
			// The search's hits the range leaves out, which the list
			// doesn't show: what it leaves them out by (#377).
			var found []NodeView
			for _, n := range s.Nodes {
				if strings.Contains(strings.ToLower(n.Display), query) && scopeMiss(listed, n) != "" {
					found = append(found, n)
				}
			}
			if say := foundOutSay(listed, found); say != "" {
				note(say, false)
			}
		} else if !picking {
			if say := outOfRangeSay(q, s.Nodes); say != "" {
				note(say, false)
			}
		}
		if gone := u.goneNodes(q); len(gone) > 0 && !picking {
			if q.ExceptNodes {
				note(fmt.Sprintf(i18n.T("有 %d 个排除项已不在订阅里，节点回来时仍会排除。可以在「节点 → 挑选」里移除这些记录。", "%d excluded nodes are no longer in their subscription. They will still be excluded if they return. Remove their entries under Nodes → Pick."), len(gone)), false)
			} else {
				note(fmt.Sprintf(i18n.T("勾选的节点里有 %d 个已不在订阅里，会被跳过；在「节点 → 挑选」里能看到并去掉。", "%d of the picked nodes are no longer in their subscription and are skipped; Nodes → Pick shows them, to untick."), len(gone)), false)
			}
		}
	case routes.ModeOrder:
		if r.Broken != "" {
			note(i18n.T("排好的节点都不通。加入能用的节点，或换一种策略。", "None of these nodes work. Add one that does, or change strategy."), true)
		} else {
			word := i18n.T("一直用排在最前的；不通就用下一个，恢复后回到第 1 位（◆ 为当前）。", "Uses the first in line, the next if it's down, and returns to No. 1 when it recovers (◆ is current).")
			if u.shell == "phone" { // whose rows say 在用
				word = i18n.T("一直用排在最前的；不通就用下一个，恢复后回到第 1 位。", "Uses the first in line, the next if it's down, and returns to No. 1 when it recovers.")
			}
			note(word, false)
		}
	default:
		if r.Broken != "" {
			note(fmt.Sprintf(i18n.T("%s 不通。固定节点不会自动切换，换一个能用的。", "%s is down. A fixed node doesn't switch by itself: pick one that works."), u.nodeDisplay(q.Fixed)), true)
		}
	}
	if r.Locked && r.Broken != "" && r.Broken != "all" {
		note(lockedOutSay(), true) // the lock is what refuses, not only a node that is down
	}
	if downloadsAlike(s.Nodes) {
		note(i18n.T("测出来的下载速度都差不多：瓶颈可能在本地网络，换节点帮助不大。", "The download speeds came out about the same: the limit is likely your own connection, and another node won't help much."), false)
	}
}

// pickCols is the columns' names, over the columns at the rows' end. A
// column's name orders the nodes by it when clicked; the one they are
// ordered by is in ink, with an arrow: up for a name, A to Z, down for a
// delay, fastest first. A phone has a head of its own (phonePickHead).
func (u *UI) pickCols(p *pal, it pickRow) {
	// The head's background, the detail's sheet, hides the rows it pins over.
	ground := p.sheet
	if ui.Untrack(func() bool { return u.onPage("home") }) && u.home.layout().wide { // under 当前出口, on the board
		ground = p.paper
	}
	pickColsOn(p, it, ground, u.home.setNodeSort)
}

// pickColsOn is pickCols on ground, a press on a name calling sortBy.
func pickColsOn(p *pal, it pickRow, ground style.Color, sortBy func(key string)) {
	tableHeadRule(ui.Row().Key("\x00cols").Style(style.Gap(nodeGap), style.Padding(7, nodeX(), 5, nodeX()), style.Align(style.Center), style.Background(ground)), p).Children(func() {
		columnHead := func(key, s, tip string, start bool) {
			b := tableSortHead(p, "sort"+key, s, it.sortBy == key, start, start, !start, func() { sortBy(key) }).Style(style.NoShrink(true))
			if !start {
				b.Style(style.Width(nodeColW))
			}
			b.Tooltip(tip + i18n.T("。点击按它排序", ". Click to sort by it"))
		}
		if it.byOrder {
			ui.Box().Style(style.Width(14), style.NoShrink(true))
		}
		columnHead("name", i18n.T("名称", "Name"), i18n.T("按节点名称", "By the node's name"), true)
		columnHead("source", i18n.T("来源顺序", "Source order"), i18n.T("按来源顺序", "By source order"), true)
		ui.Spacer()
		columnHead("ping", "Ping", i18n.T("从这台电脑 ping 节点服务器的耗时，不经过节点；服务器不回应时显示 —", "Time for the node's server to answer a ping from this computer, not going through the node. — if it doesn't answer"), false)
		main := it.mainName
		if main == "" {
			main = "URL"
		}
		columnHead("", main, fmt.Sprintf(i18n.T("经节点请求 %s 的耗时，自动选择也按它", "Time to request %s through the node, which Auto also goes by"), it.url), false)
		if it.downloads {
			columnHead("down", i18n.T("下载", "Down"), i18n.T("经节点下载测速文件的速度，点「测下载」时才测", "How fast the test file came down through the node, tested when you click Downloads"), false)
		}
		ui.Box().Style(style.Width(nodeMarkW), style.NoShrink(true))
		if it.byOrder {
			ui.Box().Style(style.Width(nodeActW), style.NoShrink(true))
		}
	})
}

// pickNode is a node's row in the node picker. On a phone its name, place
// and numbers are the two lines every phone list of nodes has
// (phoneNodeCells), between the same place in the order and actions; with
// no room there for ↑ and ↓, the row and its grip call arrange instead.
func (u *UI) pickNode(p *pal, rid string, it pickRow, seePage string, phone bool, arrange func(node string)) {
	n := it.n
	fold := it.cols.fold
	if !it.gone {
		u.seeOn(seePage, n.Name, it.url)
		u.seePingOn(seePage, n.Name)
	}
	ordered := it.place > 0
	ink := p.ink
	row := pickRowBtn(p, n.Name, it.on, it.byOrder, phone)
	row.OnClick(func() {
		switch {
		case it.picking:
			name := n.Name
			u.draftPolicy(rid, func(q *routes.Policy) { q.Nodes = toggled(q.Nodes, name) })
		case ordered:
			if fold {
				arrange(n.Name)
			}
		case it.adding:
			u.draftPolicy(rid, func(q *routes.Policy) { q.Order = append(slices.Clone(q.Order), n.Name) })
		case !it.on || !it.fixed:
			u.do(func() error { return u.app.selectNode(rid, n.Name) })
		}
	})
	dropMark := func() {}
	if ordered {
		// Its click does nothing its grip doesn't, and its ↑ ↓ × must reach
		// assistive technology, which a button's insides don't: a group,
		// not a button.
		row.Role(ui.RoleGroup)
		dropMark = u.sortsOrder(p, row, rid, n.Name, it.order)
		if remoteUI() {
			row.Label(n.Display) // the focus stops on it
		}
		u.remoteMoves(row, "order:"+rid, n.Name, n.Display, func() []string { return it.order }, func(to string) {
			u.draftPolicy(rid, func(q *routes.Policy) { q.MoveOrder(n.Name, to) })
		})
	}
	if phone {
		row.Style(style.Height(phoneNodeH(p)), style.Padding(0, nodeRowX))
	}
	row.Children(func() {
		if it.on && phone {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(2), style.Background(p.ink))
		}
		if ordered {
			dropMark()
			g := u.orderGrip(p, row, rid, n.Name)
			if fold {
				g.Role(ui.RoleButton).Label(i18n.T("调整顺序", "Reorder") + ", " + n.Display).AccessHidden(false).Focusable().OnClick(func() { arrange(n.Name) })
				u.takesOrderFocus(g, rid, n.Name, "grip")
			}
		}
		if it.byOrder {
			place := ""
			if ordered {
				place = fmt.Sprint(it.place)
			}
			ui.Text(place).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.TextColor(p.mute), style.Width(14), style.NoShrink(true)).
				IgnoreInput(phone) // it lies on the grip
		}
		if phone {
			phonePickCells(p, it)
		} else {
			pickCells(p, it)
		}
		if !it.byOrder {
			return
		}
		ui.Row().Style(style.Width(pickActW(fold)), style.NoShrink(true), style.Gap(nodeActGap), style.Justify(style.End), style.Align(style.Center)).Children(func() {
			if it.adding {
				// ＋ stands where the rows above have ×, as wide as that button.
				ui.Row().Style(style.Width(32), style.Height(20), style.NoShrink(true), style.Margin(0, -6, 0, 0), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					ui.Text("＋").Style(style.FontSize(textMeta), style.TextColor(ink))
				})
				return
			}
			at := it.place - 1
			name := n.Name
			// ↑ and ↓ move the row without a pointer; the focus stays
			// on the row as it moves (shiftOrder).
			move := func(what, glyph, label string, by int, there bool) {
				if !there {
					ui.Box().Style(style.Width(26), style.NoShrink(true))
					return
				}
				b := iconBtn(p, glyph, 13, label).Style(style.Margin(-6, -6, -6, 0))
				u.takesOrderFocus(b, rid, name, what)
				b.OnClick(func() { u.shiftOrder(rid, name, by) })
			}
			if !fold && !remoteUI() {
				move("up", "↑", i18n.T("上移", "Move up"), -1, at > 0)
				move("down", "↓", i18n.T("下移", "Move down"), 1, at < len(it.order)-1)
			}
			iconBtn(p, "×", 15, i18n.T("移除", "Remove")).Style(style.Margin(-6, -6, -6, 0)).OnClick(func() {
				u.draftPolicy(rid, func(q *routes.Policy) {
					q.Order = slices.DeleteFunc(slices.Clone(q.Order), func(s string) bool { return s == name })
				})
			})
		})
	})
}

// pickRowBtn is a row of the node picker as a button, key its key: on is
// whether it is the current one, grip whether a handle leads it.
func pickRowBtn(p *pal, key string, on, grip, phone bool) ui.Element {
	row := ui.ButtonBase().Key(key).Style(style.Padding(8, nodeX()), style.Gap(nodeGap), style.Direction(style.Horizontal), style.Align(style.Center), style.BorderColor(p.hair2), ruleB(p))
	// The current node is marked quietly: a faint wash, not an inverted row
	// that outshines the whole sheet. On a desktop a row is a block in from
	// the sheet's edges, with no line under it.
	if !phone {
		in := float32(space3)
		if grip {
			in = space1 // the handle stands before its place
		}
		row.Style(style.Margin(0, space3, 0, in), style.Padding(8, nodeX()-space3, 8, nodeX()-in), style.Radius(p.r(radiusInner)), style.BorderWidth(0))
	}
	return tableRowFill(row, p, on)
}

// goneWord says why a row's node can't be used: it is no longer listed.
func goneWord(it pickRow) string {
	if it.picked && it.except {
		return i18n.T("已不存在的节点", "Node no longer exists")
	}
	return i18n.T("节点已不存在，会被跳过", "This node is gone and will be skipped")
}

// pickCells are a node's name, place and numbers on a row of the picker's
// table, and the mark of the one chosen.
func pickCells(p *pal, it pickRow) {
	n, ink, sub := it.n, p.ink, p.mute
	// The name and its line give way to the delay: a long name ends
	// in "…" (its tooltip has it whole) instead of pushing the delay
	// past the sheet's edge. The flag leads the name on its line
	// rather than taking a column of its own, so the name has room.
	ui.Column().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			flagBadge(p, nodeFlag(n), 12)
			name := ui.Text(n.Display).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(ink), style.MaxLines(1), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0),
				style.Strikethrough(it.picked && it.except)).Tooltip(n.Display)
			shimmer(name, it.sw, p)
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			if it.gone {
				ui.Text(goneWord(it)).Style(style.FontSize(textLabel), style.TextColor(sub), style.NoWrap(true))
				return
			}
			if it.showPlace {
				ui.Text(placeName(n)).Style(style.FontSize(textLabel), style.TextColor(sub), style.NoWrap(true), style.NoShrink(true))
			}
			if n.Where.Source != "name" {
				locTag(p, n.Where.Source)
			}
			ui.Text(it.more).Style(style.FontSize(textLabel), style.TextColor(sub), style.MaxLines(1), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
			if it.words && !n.UDP {
				ui.Text(noUDPWord()).Style(style.FontSize(textLabel), style.TextColor(p.warn), style.NoWrap(true), style.NoShrink(true))
			}
		})
	})
	// Ping, with the recent tests as dots under it: one column, not
	// two, so the name keeps the room.
	dots := float32(nodeColW)
	if !it.testing { // as many as there are, clear of the line before them
		dots = max(dots, stabilityDotsW(n.History))
	}
	ui.Column().Style(style.Width(dots), style.NoShrink(true), style.Gap(4), style.Align(style.End)).Children(func() {
		ui.Text(fmtMs(n.Ping, n.Ping > 0)).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.Width(nodeColW), style.NoWrap(true), style.TextAlign(style.End), style.TextColor(delayColor(p, n.Ping, n.Ping > 0)))
		if it.testing {
			ui.Box().Style(style.Width(36), style.Height(5), style.Radius(p.r(radiusPill)), style.Background(sub.Alpha(.2)))
		} else {
			stabilityDots(p, n.History)
		}
	})
	if p.timedOut(n.Delay, n.Tested) {
		ui.Row().Style(style.Width(nodeColW), style.NoShrink(true), style.Justify(style.End), style.Align(style.Center)).Children(func() { failTag(p, fmtDelay(n), 11) })
	} else if it.words && !n.Tested {
		ui.Text(untestedWord()).Style(style.FontSize(textLabel), style.Width(nodeColW), style.NoShrink(true), style.NoWrap(true), style.TextAlign(style.End), style.TextColor(p.mute))
	} else {
		ui.Text(fmtDelay(n)).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.Width(nodeColW), style.NoShrink(true), style.NoWrap(true), style.TextAlign(style.End), style.TextColor(delayColor(p, n.Delay, n.Tested)))
	}
	if it.downloads {
		downloadCell(p, n.Download, it.downloading)
	}
	// ✓ for a node chosen (fixed, or picked into the range); a dot
	// for the one Auto or the order is on now.
	ui.Row().Style(style.Width(nodeMarkW), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
		switch {
		case it.picked && !it.except, it.on && it.fixed:
			ui.Icon(checkIcon).Style(style.Width(13), style.Height(13), style.TextColor(ink))
		case it.on:
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(radiusPill), style.Background(ink))
		}
	})
}

// nodeColW is the width of the node rows' Ping and main target columns.
// nodeActW is the width of the actions after them in 顺序备用: three icon
// buttons, ↑ ↓ ×, (each 26 wide in the row, its last 6 DIPs hanging into
// the row's padding) nodeActGap apart.
// nodeRowX is a node row's inset at either side, nodeGap the room between
// its columns and nodeMarkW the width of the ✓ at its end. On a desktop a
// row starts where the head over it does, at paneX (nodeX).
const (
	nodeRowX  = space3
	nodeGap   = space2
	nodeMarkW = 14
)

// nodeX is a node row's inset as it is made.
func nodeX() float32 {
	if ui.Untrack(onPhone) {
		return nodeRowX
	}
	return paneX
}

const (
	nodeColW   = 56
	nodeActGap = 10
	nodeActW   = 3*26 + 2*nodeActGap
)

// siteStrip shows how long the route's other test sites take through the
// node it uses, and opens the dialog that changes them.
func (u *UI) siteStrip(p *pal, r RouteView, testing bool, seePage string) {
	if len(r.Sites) == 0 { // the sites are set in 测速's menu
		return
	}
	ui.Row().Style(style.Gap(space3), style.Padding(space3, paneX), style.BorderColor(p.hair2), style.Align(style.Center), ruleB(p)).Children(func() {
		ui.Row().Style(style.Wrap(true), style.GapX(space5), style.GapY(4), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			ui.Text(i18n.T("经当前节点", "Through this node")).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.NoWrap(true), style.NoShrink(true)).
				Tooltip(i18n.T("经当前节点请求各站点的耗时，不是下载速度", "Time to request each site through this node, not its download speed"))
			_, node := u.node(r.Node)
			for _, s := range r.Sites {
				if node {
					u.seeOn(seePage, r.Node, s.URL)
				}
				ui.Row().Key(s.URL).Style(style.Gap(6), style.Align(style.Baseline), style.NoShrink(true)).Tooltip(s.URL).Children(func() {
					ui.Text(s.Name).Style(style.FontSize(textMeta), style.FontWeight(500), style.TextColor(p.ink2), style.MaxWidth(150), style.MaxLines(1), style.Ellipsis("…"))
					if testing {
						ui.Box().Style(style.Width(36), style.Height(10), style.Radius(p.r(radiusTag)), style.Background(p.mute.Alpha(.2)))
						return
					}
					if p.timedOut(s.Delay, s.Tested) {
						failTag(p, fmtSite(s), 11)
						return
					}
					ui.Text(fmtSite(s)).Style(style.FontSize(textMeta), style.FontFeatures("tnum"), style.NoWrap(true), style.TextColor(siteColor(p, s.Delay, s.Tested)))
				})
			}
		})
	})
}

// targetsDialog changes what route rid is tested against. Each change
// takes effect at once; a new main target is tried first and refused if
// it fails.
func (u *UI) targetsDialog(p *pal, rid string) {
	h := &u.home
	ui.Dialog(h.targetsOpen, func(panel ui.Element) {
		panel.Key("targets-dialog")
		dialogBox(panel, p, 440, func() { u.targetsBody(p, rid, func() { h.targetsOpen.Set(false) }) })
	})
}

// targetsBody is what targetsDialog has; done ends it.
func (u *UI) targetsBody(p *pal, rid string, done func()) {
	h := &u.home
	busy := func() bool { return u.pending("targets:" + rid) }
	targets := func() []routes.Target { return u.route(rid).Targets }
	save := func(list []routes.Target) {
		h.targetsErr.Set("")
		if u.app == nil {
			return
		}
		go func() {
			err := u.app.setRouteTargets(rid, list)
			if err != nil && u.win != nil {
				u.win.Update(func() { h.targetsErr.Set(err.Error()) })
			}
		}()
	}
	add := func() {
		if strings.TrimSpace(h.targetsNew.Peek()) == "" || ui.Untrack(busy) {
			return
		}
		t, err := routes.ParseTarget(h.targetsNew.Peek())
		if err != nil {
			h.targetsErr.Set(err.Error())
			return
		}
		h.targetsNew.Set("")
		save(append(slices.Clone(ui.Untrack(targets)), t))
	}
	dialogTitle(p, func() string { return fmt.Sprintf(i18n.T("%s的测速站点", "Test sites of %s"), u.route(rid).Name) })
	ui.Text(i18n.T("第一个是主目标：节点列表的延迟和自动选择都按它。其余的只经当前节点测，用来参考。", "The first is the main target: the node list's delays and Auto go by it. The others are only tested through the current node, for reference.")).Style(style.FontSize(textMeta), style.TextColor(p.mute))
	ui.Column().Children(func() {
		ui.Dynamic(func() {
			list := targets()
			for i, t := range list {
				ui.Row().Key(t.URL).Style(style.Gap(10), style.Padding(7, 0), style.Align(style.Center), style.BorderColor(p.hair2), ruleB(p)).Children(func() {
					ui.Column().Style(style.Gap(1), style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
						ui.Text(t.Name).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink), style.MaxLines(1), style.Ellipsis("…"))
						ui.Text(t.URL).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.MaxLines(1), style.Ellipsis("…")).Tooltip(t.URL)
					})
					if i == 0 {
						ui.Text(i18n.T("主目标", "Main")).Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true), style.NoShrink(true))
						return
					}
					btn(p, i18n.T("设为主目标", "Make main")).Style(style.NoShrink(true)).Disabled(busy).OnClick(func() {
						l := slices.Clone(list)
						l[0], l[i] = l[i], l[0]
						save(l)
					})
					btn(p, i18n.T("移除", "Remove")).Style(style.NoShrink(true)).Disabled(busy).OnClick(func() {
						save(slices.Delete(slices.Clone(list), i, i+1))
					})
				})
			}
		})
	})
	ui.Show(func() bool { return len(targets()) < routes.MaxTargets }, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			label := i18n.T("网址，比如 www.bilibili.com", "An address, like www.bbc.com")
			in := ui.TextInput(h.targetsNew).Placeholder(label).OnSubmit(add)
			ctlField(in.Key("target-new").Label(label), p, ctlM).Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
			button(p, i18n.T("添加", "Add"), ctlPlain, ctlM).Disabled(func() bool { return busy() || strings.TrimSpace(h.targetsNew.Get()) == "" }).OnClick(add)
		})
	})
	ui.Show(func() bool { return h.targetsErr.Get() != "" }, func() {
		ui.Text(h.targetsErr).Style(style.FontSize(textMeta), style.TextColor(p.warn))
	})
	dialogFoot(func() {
		button(p, i18n.T("恢复默认", "Reset"), ctlPlain, ctlM).Disabled(busy).OnClick(func() { save(nil) })
		ui.Box().Style(style.Grow(1))
		ui.Show(busy, func() {
			ui.Text(i18n.T("测试中…", "Trying…")).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true))
		})
		button(p, i18n.T("完成", "Done"), ctlPlain, ctlM).OnClick(done)
	})
}

// setNodeSort changes the picker's order explicitly. A frozen picking order
// notices the changed key as the list is worked out again; test results
// and search do not.
func (h *homeUI) setNodeSort(by string) {
	h.sortBy.Set(by)
}

// pickOrderOf is each node's place in the picking list of route rid: the
// order the nodes ranked in by sortBy when the picking began, which it
// keeps until the picking ends or the user explicitly chooses another order.
func (h *homeUI) pickOrderOf(rid, sortBy string, nodes func() []NodeView) map[string]int {
	if h.pickFor != rid || h.pickSortBy != sortBy {
		all := nodes()
		sortNodes(all, func(n NodeView) NodeView { return n }, sortBy)
		h.pickOrder, h.pickFor, h.pickSortBy = nil, rid, sortBy
		for _, n := range all {
			h.pickOrder = append(h.pickOrder, n.Name)
		}
	}
	at := make(map[string]int, len(h.pickOrder))
	for i, name := range h.pickOrder {
		at[name] = i
	}
	return at
}

// missTally counts nodes out of a range by what leaves them out, in the
// order the range's rows go: "地区 8 · 来源 3".
func missTally(q routes.Policy, nodes []NodeView) string {
	n := map[string]int{}
	for _, x := range nodes {
		n[scopeMiss(q, x)]++
	}
	var parts []string
	for _, w := range []struct{ why, say string }{
		{"region", i18n.T("地区 %d", "%d by region")},
		{"provider", i18n.T("来源 %d", "%d by source")},
		{"node", i18n.T("未勾选 %d", "%d not picked")},
		{"except", i18n.T("已排除 %d", "%d excluded")},
	} {
		if n[w.why] > 0 {
			parts = append(parts, fmt.Sprintf(w.say, n[w.why]))
		}
	}
	return strings.Join(parts, " · ")
}

// outOfRangeSay is how many nodes range q leaves out and by what, "" for
// none: only a count, as a list of them would be tested on the group's
// target, where they mostly fail (#282, #377).
func outOfRangeSay(q routes.Policy, nodes []NodeView) string {
	var out []NodeView
	for _, n := range nodes {
		if scopeMiss(q, n) != "" {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return fmt.Sprintf(i18n.T("范围外还有 %d 个节点：%s", "%d more nodes are out of range: %s"), len(out), missTally(q, out))
}

// foundOutSay is what the search found that range q leaves out, "" for
// nothing: one node by name, more by count.
func foundOutSay(q routes.Policy, found []NodeView) string {
	switch len(found) {
	case 0:
		return ""
	case 1:
		why := map[string]string{
			"region":   i18n.T("地区", "its region"),
			"provider": i18n.T("来源", "its source"),
			"node":     i18n.T("没有勾选", "not picked"),
			"except":   i18n.T("已排除", "excluded"),
		}[scopeMiss(q, found[0])]
		return fmt.Sprintf(i18n.T("「%s」不在范围内：%s", "%s is out of range: %s"), found[0].Display, why)
	}
	return fmt.Sprintf(i18n.T("搜到的节点里有 %d 个不在范围内：%s", "%d of the nodes found are out of range: %s"), len(found), missTally(q, found))
}

// rankOf orders the node lists: fastest first, then the failed, then the
// untested last. A row that shows is tested (keepMeasured), and its result
// must not bring another untested row into view: a failure ranked below the
// untested ones did, and the list, row by row, tested every node it has
// while it never stopped moving (#282).
// sortNodes orders items by the node picker's column by: "" the delay to
// the main target, "ping", "down" (fastest first), "name" or "source".
// "source" leaves the providers' original order alone. Nodes with no measure
// go last, and ties keep their order.
func sortNodes[T any](items []T, node func(T) NodeView, by string) {
	if by == "source" {
		return
	}
	const none = 1 << 30
	key := func(n NodeView) float64 {
		switch by {
		case "ping":
			if n.Ping <= 0 {
				return none
			}
			return float64(n.Ping)
		case "down":
			if n.Download == nil || n.Download.Failed || n.Download.Mbps <= 0 {
				return none
			}
			return -n.Download.Mbps
		}
		return float64(rankOf(n))
	}
	if by == "name" {
		slices.SortStableFunc(items, func(a, b T) int { return naturalCompare(node(a).Display, node(b).Display) })
		return
	}
	slices.SortStableFunc(items, func(a, b T) int {
		ka, kb := key(node(a)), key(node(b))
		switch {
		case ka < kb:
			return -1
		case ka > kb:
			return 1
		}
		return 0
	})
}

// naturalCompare compares names as people read them: letters without case,
// and a run of digits by its number, so 香港 2 comes before 香港 10.
func naturalCompare(a, b string) int {
	ar, br := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	digit := func(r rune) bool { return r >= '0' && r <= '9' }
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		if digit(ar[i]) && digit(br[j]) {
			si, sj := i, j
			for i < len(ar) && digit(ar[i]) {
				i++
			}
			for j < len(br) && digit(br[j]) {
				j++
			}
			na := strings.TrimLeft(string(ar[si:i]), "0")
			nb := strings.TrimLeft(string(br[sj:j]), "0")
			if len(na) != len(nb) {
				return cmp.Compare(len(na), len(nb))
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			continue
		}
		if ar[i] != br[j] {
			return cmp.Compare(ar[i], br[j])
		}
		i, j = i+1, j+1
	}
	return cmp.Compare(len(ar)-i, len(br)-j)
}

func rankOf(n NodeView) int {
	switch {
	case !n.Tested:
		return 1 << 21
	case n.Delay <= 0:
		return 1 << 20
	}
	return n.Delay
}

