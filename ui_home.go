package main

import (
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// homeUI is the board's state: what the views follow is in signals, set
// in handlers; the rest is kept by the handlers and the views that own it.
type homeUI struct {
	x      *ui.Signal[string] // the expanded cell, "" for none
	sub    *ui.Signal[string] // the group the routes cell shows, "" for the first
	dtab   *ui.Signal[string] // the group's tab: "" its strategy, "rules" its rules
	region *ui.Signal[string] // node picker filter: "", a country, or "?"
	query  *ui.Signal[string]
	// The open group's header folds its title away while its body is
	// scrolled down, and back as it is scrolled up (headFolds): dsc is
	// the body's scroll, as it last built, dscWas the one read the frame
	// before, dscY where it was at the last move read, and titleH the
	// title's height, unfolded, as last laid out, which it folds from.
	dsc, dscWas *ui.ScrollState
	dscY        float32
	dfold       bool
	titleH      float32
	// sortBy is the column the node picker's nodes are ordered by: "" the
	// route's main target (fastest first), "name", "ping", "down" or
	// "source" (the providers' order, then each provider's own node order).
	sortBy *ui.Signal[string]
	// nodeHold is whether the pointer is on the node picker's list, and
	// nodeHeld its nodes as last listed, by name: held, the nodes keep
	// their order as delays come in (holdOrder), and sort again once it
	// leaves. heldFor is the route and order they were sorted for.
	nodeHold *ui.Signal[bool]
	nodeHeld []string
	heldFor  string
	// picking is the route whose 自动最快 range is being picked by hand:
	// its node list then has every node the regions and sources allow,
	// and a click ticks one instead of fixing on it.
	picking *ui.Signal[string]
	// pickOrder is the picking list's order of nodes, kept from when the
	// picking began: ticking a node, and the results that come back while
	// it is ticked, change the numbers and not where a row is (#376).
	// pickFor is the route it belongs to, and pickSortBy is the order it
	// was frozen with.
	pickOrder  []string
	pickFor    string
	pickSortBy string
	// The 地区 row: the common regions being chosen.
	regionsEdit *ui.Signal[bool]
	// 测速's menu in the node list: delay or downloads.
	testOpen bool
	// The test sites dialog of the route being looked at.
	targetsOpen *ui.Signal[bool]
	targetsNew  *ui.Signal[string]
	targetsErr  *ui.Signal[string]
	// The download test's dialog: open while it asks, with what it would
	// test.
	bwOpen *ui.Signal[bool]
	bwPlan bandwidthPlan
	tools  toolsUI // the developer tools' preview before a write, and the tests' results
	// devOpen: 开发者配置's rows are unfolded on the board.
	devOpen *ui.Signal[bool]
	// paused holds 刚刚's events as they were when it was paused; nil while
	// they run.
	paused *ui.Signal[[]Event]
	// colScroll is the one column's scroll (columnBoard), as a tablet held
	// upright has it; colY where it was as a cell opened, which the open
	// board is laid at, so the cells fly from where they showed and back.
	colScroll *ui.ScrollState
	colY      *ui.Signal[float32]
	// board is the board's layout as its size and open cell have it; nil
	// until the board is made.
	board *ui.Memo[boardLayout]
	// listFrom is the board's width of 路由组 as it opens, which its
	// list narrows from; 0 once it has.
	listFrom float32
	// listIn is how far what 路由组's list has that the board's lacks
	// has come in, 0 to 1 (slideIn).
	listIn float32
	hist   *ui.Signal[[]Tick] // the last 90 seconds
	plain  *ui.Signal[bool]   // a large window keeps the small one's board
	// focus is the group 总控's right side shows alone, "" for all of
	// them (ui_control.go).
	focus *ui.Signal[string]
	// evAll: the open 最近事件 lists every connection rather than what
	// matters.
	evAll *ui.Signal[int]
	// The expanded map's cards: the view they came in for, till they have
	// faded after it.
	cardsAt time.Time

	pinch homePinch // the touchpad pinch going on (ui_pinch.go)
}

func newHomeUI() homeUI {
	return homeUI{
		x: ui.NewSignal(""), sub: ui.NewSignal(""), dtab: ui.NewSignal(""),
		region: ui.NewSignal(""), query: ui.NewSignal(""), sortBy: ui.NewSignal(""),
		nodeHold: ui.NewSignal(false), picking: ui.NewSignal(""), regionsEdit: ui.NewSignal(false),
		targetsOpen: ui.NewSignal(false), targetsNew: ui.NewSignal(""), targetsErr: ui.NewSignal(""),
		bwOpen: ui.NewSignal(false), devOpen: ui.NewSignal(false),
		paused: ui.NewSignalFunc[[]Event](nil, nil),
		plain:  ui.NewSignal(false),
		hist:   ui.NewSignalFunc[[]Tick](nil, nil),
		focus:  ui.NewSignal(""), evAll: ui.NewSignal(0),
		colScroll: ui.NewScrollState(), colY: ui.NewSignal[float32](0),
	}
}

// open opens cell x on group sub ("" for its first), with the node
// picker's search and region cleared; in one column, over the page where
// it is scrolled to.
func (h *homeUI) open(x, sub string) {
	if h.layout().column && h.x.Peek() == "" {
		h.colY.Set(h.colScroll.Y())
	}
	h.x.Set(x)
	h.sub.Set(sub)
	h.query.Set("")
	h.region.Set("")
}

// fold puts the open cell back, as × does.
func (h *homeUI) fold() {
	h.x.Set("")
	h.sub.Set("")
}

// layout is the board's layout as it stands, read once.
func (h *homeUI) layout() boardLayout {
	if h.board == nil {
		return boardLayout{}
	}
	return h.board.Peek()
}

func (h *homeUI) pushTick(t Tick) {
	h.hist.Update(func(hist []Tick) []Tick {
		// A new slice each time: the one a reader holds stays as it was.
		hist = hist[max(0, len(hist)-89):len(hist):len(hist)]
		return append(hist, t)
	})
}

// moved says whether any second of the history carried traffic.
func (h *homeUI) moved() bool {
	for _, t := range h.hist.Get() {
		if t.Down > 0 || t.Up > 0 {
			return true
		}
	}
	return false
}

// Matches: identities shared between a cell's views.
type exitMatch struct{ route string }
type modeMatch struct{}
type entryMatch struct{ id string }
type modeWordMatch struct{ mode string }
type routeNameMatch struct{ route string }
type swatchMatch struct{ route string }
type speedMatch struct{}
type appMatch struct{ app string }
type heroStateMatch struct{}
type heroSwitchMatch struct{}
type logoMatch struct{}
type delayMatch struct{ route string }
type rateMatch struct{ app string }
type eventMatch struct{ key string }
type kickMatch struct{ cell string }
type boxMatch struct{ key string }

// fly is the transition of a piece shared between views, m its Match: it
// comes from where the piece of the same Match showed, fading in over it
// as that fades out, scaled rather than laid out again on the way, so a
// name keeps its line as it grows from a strip's to the open cell's.
func fly(m any) style.Attr {
	return ui.Animate(&ui.Transition{Animation: motion, Match: m, Fly: true, ScaleContent: true})
}

// stay is fly for a piece of a squeezed cell's view: it eases from where
// the piece of the same Match showed, but under its cell's clip, so that
// what moves as a neighbor opens never paints over that neighbor.
func stay(m any) style.Attr {
	return ui.Animate(&ui.Transition{Animation: motion, Match: m, ScaleContent: true})
}

// stayed builds a piece with stay.
func stayed(m any, build func() ui.Element) ui.Element {
	return build().Style(stay(m))
}

// foldOut is how long a view takes to fold away.
const foldOut = 200 * time.Millisecond

var morphText = ui.ContentTransition{Morph: true}

// scrollShares fills sc, a scroll, with body. The shared pieces in it fly
// from where they show, scrolled, so there is nothing more to it; kept
// for the views that mark their scrolls.
func scrollShares(sc ui.Element, body func()) ui.Element {
	return sc.Children(body)
}

// withShareScroll builds body, for a scroll that tracks st already: see
// scrollShares.
func withShareScroll(st *ui.ScrollState, body func()) {
	body()
}

// share builds a piece of key, shared between the views of the cell, in
// place; m is its Match, with which it flies between them.
func (u *UI) share(m any, key string, build func() ui.Element) ui.Element {
	return build().Style(fly(m))
}

// shareMark is share for a group's color mark: it changes size rather
// than scaling, as a box does, so that the compact view's bar down the
// side and the rows' square swatch turn into each other.
func (u *UI) shareMark(rid string, build func() ui.Element) ui.Element {
	return build().Style(ui.Animate(&ui.Transition{Animation: motion, Match: swatchMatch{rid}, Fly: true}))
}

// shareBox is share for a row's box, the piece that fills it: it takes
// the old box's size and eases to the new one's rather than scaling, so
// that a row's line travels and stretches as one piece, as the
// prototype's card ghosts do, while the row's words fly with share.
func (u *UI) shareBox(key string, build func() ui.Element) {
	build().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
		ui.Animate(&ui.Transition{Animation: motion, Match: boxMatch{key}, Fly: true})).IgnoreInput(true).AccessHidden(true)
}

// rowLine is a route row's box: its line under it.
func rowLine(p *pal) func() ui.Element {
	return func() ui.Element {
		return ui.Box().Style(style.BorderColor(p.hair2), ruleB(p))
	}
}

// ---- Layout ----

type cell struct {
	id   string
	rows []int // rows 1–4
	cols []int // columns 1–3
}

// The board, in the order it is read: top left the switch, whether it
// takes over and where traffic leaves (主控), beside the map; under it how
// it takes over, the proxy's ways (开发者配置), beside the route groups;
// along the bottom the traffic and who is using it.
//
//	[主控][map ][map ]
//	[主控][map ][map ]
//	[代理][分组][分组]
//	[代理][分组][分组]
//	[代理][流量][连接]
var cells = []cell{
	{"hero", []int{1, 2}, []int{1}}, {"map", []int{1, 2}, []int{2, 3}},
	{"takeover", []int{3, 4, 5}, []int{1}}, {"routes", []int{3, 4}, []int{2, 3}},
	{"traffic", []int{5}, []int{2}}, {"apps", []int{5}, []int{3}},
}

const mapCellAt = 1 // the map's place in cells

const sqRow, sqCol = 78, 190

// shortBoard is the height under which the board is a short one: a phone
// on its side, or a tablet's window as short (never the desktop's, whose
// window is 660 high at least). Its tracks, shortCols and shortRows, give
// the hero room
// and squeeze who is using it and what just happened into strips along the
// bottom (normalView), as an open cell squeezes the others.
const shortBoard = 480

// Across the board's five rows, of 600: the hero over 230, 路由组 over
// 240 (tall enough to list every group in a scroll, not squeezed into a
// strip) and the strip along the bottom 130.
var shortCols, shortRows = []float32{460, 300, 300}, []float32{150, 80, 190, 50, 130}

// columnBoard is the width under which the board, tall enough not to be
// a short one, is one column that scrolls: a tablet held upright, beside
// the rail (the phone's own home is under phoneWidth; the desktop's window
// is 960 wide at least). Two columns there left 主控's lines cut short and
// a third of the page empty under 开发者配置.
const columnBoard = 700

// columnOrder is the column's order: 主控, the map, 开发者配置, 路由组,
// 流量 and 连接.
var columnOrder = []string{"hero", "map", "takeover", "routes", "traffic", "apps"}

// columnBoxes are the cells one under the other in a board w wide, each as
// tall as it needs (路由组 every group), and the column's height.
func (u *UI) columnBoxes(w float32) (map[string]ui.Rect, float32) {
	groups := len(u.snap.Get().Routes) + 1 // and 开发者网络's
	takeH := float32(284)
	if len(u.snap.Get().Sources) > 0 {
		takeH += 48 // 下载源's row
	}
	hs := map[string]float32{
		"hero": 340, "map": max(260, w*.5), "takeover": takeH,
		"routes":  16 + 18 + 30 + routeRowH*float32(groups) + 12,
		"traffic": 210, "apps": 250,
	}
	out := map[string]ui.Rect{}
	var y float32
	for _, id := range columnOrder {
		out[id] = ui.Rect{Y: y, W: w, H: hs[id]}
		y += hs[id] + 1
	}
	return out, y - 1
}

// boardH is the board's height in the tracks' units.
const boardH = 686

// nCols, nRows are the board's tracks.
const nCols, nRows = 3, 5

// tracks are the board's column widths and row heights (relative) for the
// state: normal, or a cell expanded. The open cell's rows share what the
// squeezed rows, strips, leave. The map is twice the traffic's height.
func (u *UI) tracks(x string) (cols, rows []float32) {
	// 主控 and the map (rows 1–2) are two fifths of the board's height;
	// under them 开发者配置 (3–5), 路由组 (3–4), and 流量 with 连接.
	cols, rows = []float32{400, 330, 330}, []float32{180, 94, 134, 138, 140}
	for _, c := range cells {
		if c.id != x {
			continue
		}
		big := (boardH - float32(nRows-len(c.rows))*sqRow) / float32(len(c.rows))
		for i := range rows {
			rows[i] = sqRow
			if slices.Contains(c.rows, i+1) {
				rows[i] = big
			}
		}
		// 主控 open picks a node from a list: it takes half of two of the
		// 接管 cell's squeezed rows too.
		if x == "hero" {
			rows[2], rows[3] = sqRow/2, sqRow/2
			rows[0] += sqRow / 2
			rows[1] += sqRow / 2
		}
		// Its columns share what the squeezed ones leave.
		wide := (1060 - float32(nCols-len(c.cols))*sqCol) / float32(len(c.cols))
		for i := range cols {
			cols[i] = sqCol
			if slices.Contains(c.cols, i+1) {
				cols[i] = wide
			}
		}
	}
	return cols, rows
}

// boxes turns tracks into cell rectangles for a board of w×h (1 DIP gaps).
func boxes(cols, rows []float32, w, h float32) map[string]ui.Rect {
	// sizes scales a to total less its gaps; at are where they start.
	sizes := func(a []float32, total float32) (out, at []float32) {
		var sum float32
		for _, v := range a {
			sum += v
		}
		gaps := float32(len(a) - 1)
		var x float32
		for _, v := range a {
			out = append(out, (total-gaps)*v/sum)
			at = append(at, x)
			x += out[len(out)-1] + 1
		}
		return out, at
	}
	cw, x := sizes(cols, w)
	rh, y := sizes(rows, h)
	out := map[string]ui.Rect{}
	for _, c := range cells {
		r := ui.Rect{X: x[c.cols[0]-1], Y: y[c.rows[0]-1]}
		for _, col := range c.cols {
			r.W += cw[col-1]
		}
		for _, row := range c.rows {
			r.H += rh[row-1]
		}
		r.W += float32(len(c.cols) - 1)
		r.H += float32(len(c.rows) - 1)
		out[c.id] = r
	}
	return out
}

// foldTakeover moves the line between 主控 and 模式与接管 down to y,
// giving 主控 what 模式与接管 gives up.
func foldTakeover(b map[string]ui.Rect, y float32) {
	hero, tk := b["hero"], b["takeover"]
	d := y - tk.Y
	if d <= 0 {
		return
	}
	hero.H += d
	tk.Y, tk.H = y, tk.H-d
	b["hero"], b["takeover"] = hero, tk
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// variant is the summary a squeezed cell shows, chosen from its size.
func variant(r ui.Rect) string {
	switch {
	case r.H < 120 && r.W < 260:
		return "mini"
	case r.H < 120:
		return "strip"
	case r.W < 260:
		return "column"
	}
	return "wide"
}

// nCells is how many cells a board has at most: 总控's. cells is shorter,
// and the ids past its end are "".
const nCells = 8

// boardLayout is the board as its size and the open cell lay it out:
// final where each cell goes, normal where it is with none open, both in
// the order of cells.
type boardLayout struct {
	final, normal [nCells]ui.Rect
	w, h          float32 // the board's size
	contentH      float32 // the column's height, as tall as the board at least
	// short: the board is a short one (shortBoard), whose route groups
	// scroll rather than fold into a row of how many more.
	short bool
	// column: the board is one column that scrolls (columnBoard), as a
	// tablet held upright has it.
	column bool
	// heroH is 主控's height in the grid, 开发者配置 unfolded: folded, it
	// is taller, and what it shows keeps this height, at its top.
	heroH float32
	// ids are the cells, in the order of final and normal. control: they
	// are 总控's (ui_control.go), the desktop's.
	ids     [nCells]string
	control bool
	// wide: 总控 as a large window has it (ui_wide.go).
	wide bool
}

// layBoard lays the board out at w×hh with cell x open ("" for none); in
// one column, x opens over the page at colY, where it was scrolled to,
// the page's size, the others staying as they are under it.
func (u *UI) layBoard(w, hh float32, x string, colY float32) boardLayout {
	if u.hasRoutesTab() {
		l := layControl(w, hh, x, colY, u.shownSettings().LargeText)
		if u.wideBoard(w, hh) {
			l.layWide(len(u.snap.Get().Routes), x, u.shownSettings().LargeText)
		}
		return l
	}
	l := boardLayout{w: w, h: hh, contentH: hh, short: hh < shortBoard}
	for i, cl := range cells {
		l.ids[i] = cl.id
	}
	cols, rows := u.tracks(x)
	ncols, nrows := u.tracks("")
	if l.short {
		if x == "" {
			cols, rows = shortCols, shortRows
		}
		ncols, nrows = shortCols, shortRows
	}
	// 开发者配置 folded, 模式与接管 is the board's last row beside 流量,
	// under the line over 流量, and 主控 has the rows above it; with another
	// cell open the line between them stays where it was. Unfolded or
	// 模式与接管 open, the grid.
	final := boxes(cols, rows, w, hh)
	normal := boxes(ncols, nrows, w, hh)
	if !l.short && !u.home.devOpen.Get() {
		foldTakeover(normal, normal["traffic"].Y)
		if x != "takeover" {
			foldTakeover(final, normal["takeover"].Y)
		}
	}
	l.column = w > 0 && w < columnBoard && hh >= shortBoard
	if !l.column {
		// 主控 lays out what it shows as the grid has it, folded or not.
		// One column has no grid: 主控 there is as tall as what it shows.
		l.heroH = boxes(ncols, nrows, w, hh)["hero"].H
	}
	if l.column {
		col, colH := u.columnBoxes(w)
		normal, final, l.contentH = col, col, max(colH, hh)
		if x != "" {
			final = maps.Clone(col)
			final[x] = ui.Rect{Y: colY, W: w, H: hh}
		}
	}
	for i, cl := range cells {
		l.final[i], l.normal[i] = final[cl.id], normal[cl.id]
	}
	return l
}

