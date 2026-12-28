package main

// Extracted from ui_home.go (lines 531-1703) during FishLine architecture modularization.

import (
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

// ---- The board ----

func (u *UI) homePage(p *pal) {
	c := ui.Current()
	h := &u.home
	// A cell left open by another window's board (a tablet's, a phone's)
	// and not on this one shows none of them open.
	ui.Watch(h.x.Get, func(x, _ string) {
		if x == "" || h.board == nil {
			return
		}
		if l := h.layout(); !slices.Contains(l.ids[:], x) || l.control && !controlOpens(x) {
			c.Post(h.fold)
		}
	})
	// Opened in a small window that was then made large, where it is whole.
	ui.Watch(func() bool { return wideWhole(h.x.Get()) && h.board != nil && h.board.Get().wide }, func(whole, _ bool) {
		if whole {
			c.Post(h.fold)
		}
	})
	// 当前出口 open with no other group left to show, as in the global mode,
	// is put back.
	ui.Watch(func() bool { return h.x.Get() == "hero" && h.board != nil && h.layout().control && !u.exitOpens() }, func(gone, _ bool) {
		if gone {
			c.Post(h.fold)
		}
	})
	// Escape folds the open cell; only while one is open, so with the
	// board whole it puts the window away (view). The routes cell shows its
	// list and a group side by side, so it has no step back of its own.
	// While a rule is being edited in it, Escape is the editing's.
	// On a service's page in 分组规则, Escape goes back to the list first.
	ui.DynamicOn(func() bool { return u.onPage("home") && (h.x.Get() != "" || h.sub.Get() != "" || u.focused() != "") }, func(open bool) {
		if !open {
			return
		}
		escAway(func() {
			switch {
			case u.routes.editing.Peek() != "":
			case h.x.Peek() == "routes" && h.dtab.Peek() == "rules" && u.routes.svc.Peek() != "":
				u.popService()
			case h.x.Peek() == "" && h.focus.Peek() != "":
				h.focus.Set("")
			default:
				h.fold()
			}
		})
	})
	// The lines between the cells are the board showing through the gaps,
	// or, twisted, drawn over them.
	twisted := func() bool { return u.shownSettings().Borders == "twisted" }
	board := ui.Box().Style(style.Grow(1), style.Overflow(style.Clip), style.Background(func() style.Color {
		if twisted() {
			return p.paper
		}
		return p.hair
	}))
	// The board's size is the last frame's. A board that had no last frame
	// (the window just opened, or the page was just come back to) is the
	// window under the title bar: a size made up here would show the board
	// through the cells' end for a frame and then move every cell to its
	// place, which reads as a blank strip and a bounce.
	size := board.Size()
	lay := ui.NewMemo(func() boardLayout {
		s := size.Get()
		if s.Width <= 0 { // as titleBarHeight, which needs the window it runs in
			s = c.Size().Get()
			s.Height -= overPages()
		}
		return u.layBoard(s.Width, s.Height, h.x.Get(), h.colY.Get())
	})
	h.board = lay
	column := func() bool { return lay.Get().column }
	// Turned into one column, the page starts at its top; while a cell is
	// open over it, the page stays where it was.
	ui.Watch(column, func(on, was bool) {
		if on && !was {
			h.colScroll.ScrollTo(0, 0)
		}
	})
	ui.Effect(func() {
		if column() && h.x.Get() != "" {
			h.colScroll.ScrollTo(0, h.colY.Get())
		}
	})
	board.Children(func() {
		ui.Show(column, func() {
			ui.ScrollView().Key("column").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(h.colScroll).Children(func() {
				ui.Box().Key("column-in").Style(style.Width(func() float32 { return lay.Get().w }), style.Height(func() float32 { return lay.Get().contentH })).
					Children(func() { u.boardCells(p, lay, twisted) })
			})
		}, func() { u.boardCells(p, lay, twisted) })
		// The gateway's automatic step, which its switch in the hero, on
		// the board or open, asks in.
		if gatewaySupported() {
			u.gwAutoDialog(p)
		}
	})
	if topTabs() {
		u.boardFoot(p, lay, twisted)
	}
	if u.shell == "main" || topTabs() {
		u.mapHeadView(func() ui.Rect { return lay.Get().final[mapCellAt] }, overPages, func() bool { return u.mapUnderBar(lay.Get()) })
	}
	// Dock FishLine's 12-module Bettbox Toolbox strip on the Home template,
	// styled strictly with the active skin's palette tokens.
	if !ui.Untrack(onPhone) {
		u.homeToolboxStrip(p)
	}
}

// boardFoot has the board lay go on under an iPad's home indicator, down to
// the screen's edge: the lines between its last cells, and the fill of one
// open there. What the cells hold ends above it.
func (u *UI) boardFoot(p *pal, lay *ui.Memo[boardLayout], twisted func() bool) {
	safe := ui.Current().SafeArea()
	foot := ui.Box().Key("board-foot").Style(style.Position(style.Absolute), style.Left(0), style.Right(0),
		style.Bottom(func() float32 { return -safe.Get().Bottom }), style.Height(func() float32 { return safe.Get().Bottom })).
		IgnoreInput(true).AccessHidden(true)
	foot.Draw(func(pt *ui.Painter, r ui.Rect) {
		l := lay.Peek()
		if l.column && l.contentH > l.h+.5 || ui.Untrack(twisted) { // a column that scrolls ends further down
			return
		}
		open := u.home.x.Peek()
		for i, id := range l.ids {
			b := l.final[i]
			if id == "" || b.W <= 0 || b.Y+b.H < l.h-.5 {
				continue
			}
			if id == open && id != "map" {
				pt.Fill(ui.Rect{X: r.X + b.X, Y: r.Y, W: b.W, H: r.H}, p.sheet, 0)
			}
			if b.X+b.W < l.w-.5 {
				pt.Fill(ui.Rect{X: r.X + b.X + b.W, Y: r.Y, W: 1, H: r.H}, p.hair, 0)
			}
		}
	})
	ui.Watch(func() boardLayout { return lay.Get() }, func(_, _ boardLayout) { foot.Repaint() })
}

// mapUnderBar says whether the map's cell is right under the title bar, or
// an iPad's tabs, which it then goes on behind.
func (u *UI) mapUnderBar(l boardLayout) bool {
	b := l.final[mapCellAt]
	return (u.shell == "main" || topTabs()) && !l.column && b.Y < .5 && b.H > 0
}

// boardCells are the cells, and over them, twisted, the lines and then
// the walls, as they are drawn on the cells' edges.
func (u *UI) boardCells(p *pal, lay *ui.Memo[boardLayout], twisted func() bool) {
	l := lay.Peek()
	ids := l.ids[:]
	if n := slices.Index(ids, ""); n >= 0 {
		ids = ids[:n]
	}
	for i, id := range ids {
		u.cell(p, i, id, lay)
	}
	ui.Show(twisted, func() {
		for i, id := range ids {
			u.line(p, i, id, lay)
		}
		for i, id := range ids {
			u.wall(p, i, id, lay)
		}
	})
}

// The views of a cell open top-down in place, as the old one folds up
// like a drawer at its own size, fading out quickly and as a whole before
// the shared pieces flying out of it are far.
var (
	viewOpen   = ui.Animation{Duration: motion.Duration, Ease: motion.Ease, Delay: 50 * time.Millisecond}
	viewMotion = ui.Animate(&ui.Transition{Animation: viewOpen, ClipInset: true, Opacity: true, Pose: true,
		ExitDuration: foldOut, ExitEase: ui.EaseIn, ExitDelay: -1})
	viewFold = style.Of(style.ClipInset(style.Inset{Bottom: 100, Percent: true}), style.Y(-6), style.Opacity(0))
)

func (u *UI) cell(p *pal, i int, id string, lay *ui.Memo[boardLayout]) {
	h := &u.home
	box := func() ui.Rect { return lay.Get().final[i] }
	open := func() bool { return h.x.Get() == id }
	view := func() string {
		switch x := h.x.Get(); {
		case x == id:
			return "expanded"
		case lay.Get().wide && lay.Get().stays(i): // the open one took none of its room
			return "normal"
		case x != "" && (!lay.Get().column || lay.Get().control): // in the column, the open one covers the others
			return "compact"
		}
		return "normal"
	}
	paper := p.paper
	e := ui.ButtonBase().Key(id).Group().Style(style.Position(style.Absolute),
		style.Left(func() float32 { return box().X }), style.Top(func() float32 { return box().Y }),
		style.Width(func() float32 { return box().W }), style.Height(func() float32 { return box().H }),
		style.Overflow(style.Clip), style.Background(paper), style.Hover(style.Background(paper.Mix(p.ink, .035))),
		// Open, the cell is a place, not a button.
		style.When(open, style.Background(p.sheet), style.Hover(style.Background(p.sheet)), style.Cursor(style.CursorDefault)),
		// In the column, the open one is over the others.
		style.ZIndex(func() int {
			if open() && lay.Get().column {
				return 1
			}
			return 0
		}),
		ui.Animate(&ui.Transition{Animation: motion, Colors: true, Position: true, Size: true})).
		FocusRingOffset(-3) // inside: the board clips what goes past a cell, and Tab's ring on a cell showed nowhere
	// All it has is in sight already, in a large window: nothing to open.
	whole := func() bool { l := lay.Get(); return l.wide && wideWhole(id) && l.stays(i) }
	e.Style(style.When(whole, style.Hover(style.Background(paper)), style.Cursor(style.CursorDefault)))
	e.OnClick(func() {
		switch {
		case ui.Untrack(whole):
		case h.x.Peek() != id:
			u.openCell(id)
		case id != "routes":
			// Open, a press where nothing in it answers puts it back. The
			// routes cell shows its list and a group side by side.
			h.fold()
		}
	})
	// Open, the cell is a place, not a button: what is in it must reach
	// assistive technology, which a button's insides don't.
	holds := lay.Peek().control && controlHolds(id) // what is chosen there is chosen there, not open
	ui.Effect(func() {
		if open() || holds {
			e.Role(ui.RoleRegion)
		} else {
			e.Role(ui.RoleButton)
		}
	})
	u.pinchCell(e, id)
	u.remoteCell(e, id)
	if id == "map" {
		// Open, it stays on the paper, which the title bar it goes on
		// behind has too. Under the pointer, that part lights with it.
		e.Style(style.When(open, style.Background(p.paper), style.Hover(style.Background(p.paper))))
		hot := ui.NewSignal(false)
		e.OnHover(hot.Set)
		lit := ui.NewAnimated(0, motion)
		ui.Watch(func() bool { return hot.Get() && !open() }, func(on, _ bool) {
			if on {
				lit.Set(1)
			} else {
				lit.Set(0)
			}
		})
		ui.Effect(func() {
			u.hero.head.hot = lit.Get()
			u.hero.head.repaint()
		})
	}
	e.Children(func() {
		if p.draws("cell") {
			face := ui.Box().Key("face").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).AccessHidden(true).
				Draw(func(pt *ui.Painter, r ui.Rect) { drawFace(pt, r, p, "cell", ui.Untrack(open), id) })
			repaintOn(face, open)
		}
		if id == "map" {
			// The map stays one view that grows; its pieces fly as the
			// others' do. It is made again for a new size, which it is
			// fitted to (mapCell).
			type at struct {
				v    string
				w, h float32
			}
			ui.DynamicOn(func() at { b := box(); return at{view(), b.W, b.H} }, func(a at) { u.anaCell(p, a.v, ui.Untrack(box)) })
			return
		}
		was := ""
		ui.DynamicOn(view, func(v string) {
			// 路由组 opening keeps its list on the screen: the list narrows
			// from the right to its column (routesExpanded) rather than the
			// board's list folding up and the new one opening top-down.
			if id == "routes" && v == "expanded" && was == "normal" {
				h.listFrom = lay.Peek().normal[i].W
			}
			was = v
			u.cellView(p, i, id, v, lay)
		})
	})
}

// cellView is view v of cell i: laid out at the size the cell will have
// when its morph ends, so nothing reflows on the way. It opens top-down
// in place, and folds up as the next one opens.
func (u *UI) cellView(p *pal, i int, id, v string, lay *ui.Memo[boardLayout]) {
	h := &u.home
	box := func() ui.Rect {
		if v == "normal" {
			return lay.Get().normal[i]
		}
		return lay.Get().final[i]
	}
	in := ui.Column().Key(v).Style(style.Position(style.Absolute), style.Left(0), style.Top(0),
		style.Width(func() float32 { return box().W }), style.Height(func() float32 { return box().H }), viewMotion)
	switch {
	case id == "routes" && v == "expanded":
		in.Style(style.Exit(viewFold)) // it narrows from the board's list: nothing to open
	case id == "routes" && v == "normal":
		in.Style(style.Enter(viewFold), style.When(func() bool { return h.x.Get() != "routes" }, style.Exit(viewFold)))
	default:
		in.Style(style.Enter(viewFold), style.Exit(viewFold))
	}
	in.Children(func() {
		// Made again only as the cell's size at rest changes, as the
		// window's does.
		size := func() ui.Rect { b := box(); return ui.Rect{W: round(b.W), H: round(b.H)} }
		ui.DynamicOn(size, func(b ui.Rect) { u.viewOf(p, id, v, b) })
	})
}

// The focused cell's wall: its edge, drawn as the logo's line, thick and
// bending. Inside the line is the cell; outside, its neighbors. Edges on the
// board's border are drawn a little inside, so that the line shows whole.
const (
	wallWidth = 2   // the line, DIPs
	wallSwing = 2.6 // how far it bends to either side of the edge
	wallWave  = 46  // DIPs from one bulge to the next, about
	wallRound = 12  // the corners' radius
	wallInk   = .5  // how strong the line is, of the ink
	wallReach = wallSwing + wallWidth/2 + 1.5
)

// wallTwist is how a wall twists in, once its cell's view has begun to
// come; it untwists at once.
var wallTwist = ui.Animation{Duration: 640 * time.Millisecond, Ease: motion.Ease, Delay: 110 * time.Millisecond}

// wall draws the wall of cell i, id: it twists in as the cell takes the
// focus and untwists as it gives it up, its bulges rolling along the edge
// as they swell or settle.
func (u *UI) wall(p *pal, i int, id string, lay *ui.Memo[boardLayout]) {
	h := &u.home
	m := float32(wallReach)
	box := func() ui.Rect { return lay.Get().final[i] }
	on := func() float32 {
		if h.x.Get() == id {
			return 1
		}
		return 0
	}
	twist := ui.NewAnimated(ui.Untrack(on), wallTwist)
	ui.Watch(on, func(v, _ float32) {
		a := wallTwist
		if v == 0 {
			a.Delay = 0
		}
		twist.Animate(v, a)
	})
	e := ui.Box().Key("wall-"+id).Style(style.Position(style.Absolute),
		style.Left(func() float32 { return box().X - m }), style.Top(func() float32 { return box().Y - m }),
		style.Width(func() float32 { return box().W + 2*m }), style.Height(func() float32 { return box().H + 2*m }),
		ui.Animate(&ui.Transition{Animation: motion, Position: true, Size: true})).
		IgnoreInput(true).AccessHidden(true)
	ui.Effect(func() {
		twist.Get()
		e.Repaint()
	})
	wp := &wallPaths{}
	e.Draw(func(pt *ui.Painter, r ui.Rect) {
		k := ui.Untrack(twist.Get)
		if k <= 0 {
			return
		}
		// Which sides are on the board's border, from the box at rest.
		l := ui.Untrack(lay.Get)
		b := l.final[i]
		left, top, right, bottom := b.X < .5, b.Y < .5, b.X+b.W > l.w-.5, b.Y+b.H > l.contentH-.5
		cell := ui.Rect{X: r.X + m, Y: r.Y + m, W: r.W - 2*m, H: r.H - 2*m}
		base := cell
		if left {
			base.X, base.W = base.X+m, base.W-m
		}
		if top {
			base.Y, base.H = base.Y+m, base.H-m
		}
		if right {
			base.W -= m
		}
		if bottom {
			base.H -= m
		}
		if key := [5]float32{base.X, base.Y, base.W, base.H, k}; key != wp.key || cell != wp.cell {
			wp.key, wp.cell = key, cell
			wp.build(cell, base, wallSwing*k, float64(1-k)*2.5*math.Pi)
		}
		// Side by side, so that each shape is a strip along an edge, not as
		// large as the cell: the shapes are rasterized anew as they change.
		// The line is opaque once k >= 0.5, so drawing it as a polyline keeps
		// it off the shared mask atlas on the GPU.
		ink := p.sheet.Mix(p.ink, wallInk).Alpha(min(1, 2*k))
		inside := p.sheet
		if id == "map" {
			inside = p.paper // the open map's ground (cell)
		}
		for i := range 4 {
			pt.FillPath(&wp.out[i], p.paper.Alpha(k))
			pt.FillPath(&wp.in[i], inside.Alpha(k))
		}
		w := wallWidth * (.5 + .5*k)
		for i := range 4 {
			if ink.A == 255 {
				pt.StrokePolyline(wp.pts[i], w, ink)
			} else {
				pt.StrokePath(&wp.wall[i], w, ink)
			}
		}
	})
}

// wallPaths are a wall's paths by side (top, right, bottom, left), kept
// while it stays put: the board is drawn often, a wall seldom changes.
type wallPaths struct {
	key           [5]float32
	cell          ui.Rect
	wall, out, in [4]ui.Path
	pts           [4][][2]float32
}

// build makes the wall round cell, bending about base: the line; the paper
// outside it, over the gap past the cell's edge and its line; and the sheet
// inside it, where it bulges past the cell's edge.
func (wp *wallPaths) build(cell, base ui.Rect, swing float32, roll float64) {
	line, cuts := wobblyFrame(base, wallRound, swing, wallWave, roll)
	n := len(line)
	if n == 0 {
		for i := range 4 {
			wp.wall[i].Reset()
			wp.out[i].Reset()
			wp.in[i].Reset()
			wp.pts[i] = wp.pts[i][:0]
		}
		return
	}
	reach := float32(lineReach)
	// The outer corners, clockwise from the top left's.
	outer := [4][2]float32{
		{cell.X - reach, cell.Y - reach}, {cell.X + cell.W + reach, cell.Y - reach},
		{cell.X + cell.W + reach, cell.Y + cell.H + reach}, {cell.X - reach, cell.Y + cell.H + reach},
	}
	// past puts q on the cell's edge on side i unless it is past it.
	past := func(i int, q [2]float32) ([2]float32, bool) {
		switch i {
		case 0:
			return [2]float32{q[0], min(q[1], cell.Y)}, q[1] < cell.Y
		case 1:
			return [2]float32{max(q[0], cell.X+cell.W), q[1]}, q[0] > cell.X+cell.W
		case 2:
			return [2]float32{q[0], max(q[1], cell.Y+cell.H)}, q[1] > cell.Y+cell.H
		}
		return [2]float32{min(q[0], cell.X), q[1]}, q[0] < cell.X
	}
	for i := range 4 {
		// Side i runs from the middle of the corner before it to that of
		// the corner after.
		from, to := cuts[(i+3)%4], cuts[i]
		if to < from {
			to += n
		}
		side := make([][2]float32, 0, to-from+1)
		for j := from; j <= to; j++ {
			side = append(side, line[j%n])
		}
		w := wp.wall[i].Reset()
		w.MoveTo(side[0][0], side[0][1])
		for j := 1; j < len(side)-1; j++ {
			w.QuadTo(side[j][0], side[j][1], (side[j][0]+side[j+1][0])/2, (side[j][1]+side[j+1][1])/2)
		}
		w.LineTo(side[len(side)-1][0], side[len(side)-1][1])
		wp.pts[i] = smoothPolyline(side, wp.pts[i][:0])
		// Outside: between the line, its bulges in, and the outer edge.
		o := wp.out[i].Reset()
		o.MoveTo(side[0][0], side[0][1])
		for _, q := range side[1:] {
			o.LineTo(q[0], q[1])
		}
		o.LineTo(outer[(i+1)%4][0], outer[(i+1)%4][1]).LineTo(outer[i][0], outer[i][1]).Close()
		// Inside, past the cell's edge: between its bulges out and the edge.
		in := wp.in[i].Reset()
		bulges := false
		for j, q := range side {
			e, out := past(i, q)
			bulges = bulges || out
			if j == 0 {
				in.MoveTo(e[0], e[1])
			} else {
				in.LineTo(e[0], e[1])
			}
		}
		if !bulges {
			in.Reset()
			continue
		}
		last, _ := past(i, side[len(side)-1])
		first, _ := past(i, side[0])
		// Back along the edge.
		if i%2 == 0 {
			in.LineTo(last[0], cellEdge(cell, i)).LineTo(first[0], cellEdge(cell, i))
		} else {
			in.LineTo(cellEdge(cell, i), last[1]).LineTo(cellEdge(cell, i), first[1])
		}
		in.Close()
	}
}

// cellEdge is where side i of cell is: its y for the top and bottom, its x
// for the right and left.
func cellEdge(cell ui.Rect, i int) float32 {
	switch i {
	case 0:
		return cell.Y
	case 1:
		return cell.X + cell.W
	case 2:
		return cell.Y + cell.H
	}
	return cell.X
}

// wobblyFrame is the rounded rectangle r, corners rad, its line swung swing
// to either side of the edge about every wave DIPs, as points eight a wave,
// clockwise from the top's left end; cuts are the indexes of the middles of
// the corners, clockwise from the top right's. The bulges go round a whole
// number of times, so the line meets itself smoothly; a slower second wave
// makes them unequal, as a drawn line's are. roll moves them along the
// edge, in radians of a wave.
func wobblyFrame(r ui.Rect, rad, swing, wave float32, roll float64) (pts [][2]float32, cuts [4]int) {
	rad = min(rad, r.W/2, r.H/2)
	if rad < 0 {
		return nil, cuts
	}
	sw, sh := float64(r.W-2*rad), float64(r.H-2*rad)
	R := float64(rad)
	arc := math.Pi / 2 * R
	total := 2*(sw+sh) + 4*arc
	if total <= 0 {
		return nil, cuts
	}
	k := math.Max(3, math.Round(total/float64(wave)))
	x0, y0 := float64(r.X), float64(r.Y)
	// at is the point s along the edge and the outward normal there.
	at := func(s float64) (x, y, nx, ny float64) {
		corner := func(cx, cy, from float64) (float64, float64, float64, float64) {
			a := from + s/R
			return cx + R*math.Cos(a), cy + R*math.Sin(a), math.Cos(a), math.Sin(a)
		}
		if s < sw {
			return x0 + R + s, y0, 0, -1
		}
		if s -= sw; s < arc {
			return corner(x0+R+sw, y0+R, -math.Pi/2)
		}
		if s -= arc; s < sh {
			return x0 + 2*R + sw, y0 + R + s, 1, 0
		}
		if s -= sh; s < arc {
			return corner(x0+R+sw, y0+R+sh, 0)
		}
		if s -= arc; s < sw {
			return x0 + R + sw - s, y0 + 2*R + sh, 0, 1
		}
		if s -= sw; s < arc {
			return corner(x0+R, y0+R+sh, math.Pi/2)
		}
		if s -= arc; s < sh {
			return x0, y0 + R + sh - s, -1, 0
		}
		s -= sh
		return corner(x0+R, y0+R, math.Pi)
	}
	n := int(k) * 8
	pts = make([][2]float32, n)
	for i := range pts {
		s := total * float64(i) / float64(n)
		x, y, nx, ny := at(s)
		t := 2 * math.Pi * s / total
		d := float64(swing) * (.8*math.Sin(k*t+roll) + .2*math.Sin(math.Round(k/3)*t+1-roll/2))
		pts[i] = [2]float32{float32(x + nx*d), float32(y + ny*d)}
	}
	for i, s := range [4]float64{sw + arc/2, sw + sh + arc*1.5, 2*sw + sh + arc*2.5, 2*sw + 2*sh + arc*3.5} {
		cuts[i] = int(math.Round(s/total*float64(n))) % n
	}
	return pts, cuts
}

// The twisted lines between the cells: thin, bending less, their bulges
// fixed to the board so that they stay put as the cells move.
const (
	lineSwing = 1.4
	lineReach = lineSwing + 2 // how far past a cell's edge its line goes
)

// line draws the twisted lines of cell i, id: its right and bottom edges,
// unless they are the board's, so that each line between two cells is
// drawn once.
func (u *UI) line(p *pal, i int, id string, lay *ui.Memo[boardLayout]) {
	twistedLines("line-"+id, func() ui.Rect { return lay.Get().final[i] }, func() boardEdges {
		l := ui.Untrack(lay.Get)
		return edgesOf(l.final[i], l.w, l.contentH)
	}, p.hair.Over(p.paper)) // opaque, so that lines crossing don't darken
}

// boardEdges are which sides of a cell are on the board's border.
type boardEdges struct{ left, top, right, bottom bool }

// edgesOf is which sides of cell b are on the border of a board w×h.
func edgesOf(b ui.Rect, w, h float32) boardEdges {
	return boardEdges{b.X < .5, b.Y < .5, b.X+b.W > w-.5, b.Y+b.H > h-.5}
}

// twistedLines draws, over the cell at box, its twisted right and bottom
// lines, unless edges (from the box at rest) puts them on the board's
// border; col is opaque. The desktop's board and the phone's draw them.
func twistedLines(key string, box func() ui.Rect, edges func() boardEdges, col style.Color) {
	m := float32(lineReach)
	lp := &linePaths{}
	ui.Box().Key(key).Style(style.Position(style.Absolute),
		style.Left(func() float32 { return box().X - m }), style.Top(func() float32 { return box().Y - m }),
		style.Width(func() float32 { return box().W + 2*m }), style.Height(func() float32 { return box().H + 2*m }),
		ui.Animate(&ui.Transition{Animation: motion, Position: true, Size: true})).
		IgnoreInput(true).AccessHidden(true).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			e := edges()
			left, top, right, bottom := e.left, e.top, e.right, e.bottom
			if right && bottom {
				return
			}
			cell := ui.Rect{X: r.X + m, Y: r.Y + m, W: r.W - 2*m, H: r.H - 2*m}
			if cell != lp.cell || lp.rightEdge != !right || lp.bottomEdge != !bottom {
				lp.cell, lp.rightEdge, lp.bottomEdge = cell, !right, !bottom
				lp.right, lp.bottom = lp.right[:0], lp.bottom[:0]
				// The gaps' middles round the cell. A line ends where it meets
				// the line across it, which bends about the gap too: both lines
				// pass there, so they join. At the board's border it runs off.
				lx, ty := cell.X-.5, cell.Y-.5
				rx, by := cell.X+cell.W+.5, cell.Y+cell.H+.5
				meet := func(x, y float32) [2]float32 { return [2]float32{x + lineBend(y), y + lineBend(x)} }
				off := func(x, y float32, down bool) [2]float32 {
					if down {
						return [2]float32{x + lineBend(y), y}
					}
					return [2]float32{x, y + lineBend(x)}
				}
				if !right {
					from, to := meet(rx, ty), meet(rx, by)
					if top {
						from = off(rx, cell.Y-m, true)
					}
					if bottom {
						to = off(rx, cell.Y+cell.H+m, true)
					}
					lp.right = wavyPolyline(lp.right, rx, from, to, true)
				}
				if !bottom {
					from, to := meet(lx, by), meet(rx, by)
					if left {
						from = off(cell.X-m, by, false)
					}
					if right {
						to = off(cell.X+cell.W+m, by, false)
					}
					lp.bottom = wavyPolyline(lp.bottom, by, from, to, false)
				}
			}
			// Drawn separately as opaque polylines instead of one L-shaped
			// path spanning W×H, so the GPU draws them directly with zero
			// mask-atlas allocation and software rasterization keeps thin bounds.
			// In pieces of 64 points, about 180 DIPs, each sharing the last
			// one's end: on the CPU a long line redrawn every frame as its
			// cell moves (主控's, tall with 开发者配置 folded) leaves the mask
			// atlas no room.
			for _, pts := range [2][][2]float32{lp.right, lp.bottom} {
				for i := 0; i+1 < len(pts); i += 64 {
					pt.StrokePolyline(pts[i:min(i+65, len(pts))], 1, col)
				}
			}
		})
}

// linePaths are a cell's twisted lines, kept while it stays put.
type linePaths struct {
	cell       ui.Rect
	rightEdge  bool
	bottomEdge bool
	right      [][2]float32
	bottom     [][2]float32
}

// lineBend is how far a twisted line at t along the board's x (or y) bends
// from its gap: the bulges are the board's, not the line's, so that a line
// moved along keeps them where they were, and lines that cross meet.
func lineBend(t float32) float32 {
	u := 2 * math.Pi * float64(t) / wallWave
	return lineSwing * float32(.8*math.Sin(u)+.2*math.Sin(u/3+1))
}

// wavyPolyline appends to dst the twisted line of the gap at gap along the
// board's y (or, down, its x), from a to b: across the board, or down it.
func wavyPolyline(dst [][2]float32, gap float32, a, b [2]float32, down bool) [][2]float32 {
	along := func(q [2]float32) float32 {
		if down {
			return q[1]
		}
		return q[0]
	}
	at := func(t float32) [2]float32 {
		if down {
			return [2]float32{gap + lineBend(t), t}
		}
		return [2]float32{t, gap + lineBend(t)}
	}
	step := float32(wallWave) / 16
	ta, tb := along(a), along(b)
	dst = append(dst, a)
	for t := float32(math.Floor(float64(ta/step))+1) * step; t < tb-step/4; t += step {
		dst = append(dst, at(t))
	}
	return append(dst, b)
}

// smoothPolyline samples the quadratic midpoint spline through pts into dst
// (two chords per quad) so StrokePolyline matches the smoothed Path curve.
func smoothPolyline(pts [][2]float32, dst [][2]float32) [][2]float32 {
	if len(pts) < 2 {
		return append(dst, pts...)
	}
	p0 := pts[0]
	dst = append(dst, p0)
	for i := 1; i < len(pts)-1; i++ {
		c := pts[i]
		p2 := [2]float32{(c[0] + pts[i+1][0]) / 2, (c[1] + pts[i+1][1]) / 2}
		// Midpoint of quadratic Bezier (p0, c, p2) at t=0.5.
		dst = append(dst, [2]float32{0.25*p0[0] + 0.5*c[0] + 0.25*p2[0], 0.25*p0[1] + 0.5*c[1] + 0.25*p2[1]}, p2)
		p0 = p2
	}
	return append(dst, pts[len(pts)-1])
}

// viewOf is view v of cell id, at box's size.
func (u *UI) viewOf(p *pal, id, v string, box ui.Rect) {
	if u.home.layout().control {
		u.controlView(p, id, v, box)
		return
	}
	switch v {
	case "normal":
		u.normalView(p, id, box)
	case "compact":
		u.compactView(p, id, variant(box))
	default:
		u.expandedView(p, id, box.W)
	}
}

func (u *UI) normalView(p *pal, id string, box ui.Rect) {
	if ui.Untrack(onPhone) { // a phone's own board (ui_phone_home.go)
		u.phoneCellNormal(p, id, box)
		return
	}
	// On a short board (shortRows), a cell too short for its view shows
	// its strip, as squeezed.
	if box.H < 120 && id != "hero" {
		u.compactView(p, id, variant(box))
		return
	}
	switch id {
	case "hero":
		u.heroNormal(p, box)
	case "routes":
		u.routesNormal(p, box.W, box.H)
	case "apps":
		u.appsNormal(p, box)
	case "traffic":
		u.trafficNormal(p, box)
	case "takeover":
		if u.home.layout().short {
			// A phone on its side: its rows scroll, as 路由组's do,
			// rather than the last showing half.
			ui.ScrollView().Key("takeover-scroll").Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() { u.takeoverNormal(p) })
			return
		}
		u.takeoverNormal(p)
	}
}

func (u *UI) expandedView(p *pal, id string, w float32) {
	if ui.Untrack(onPhone) {
		u.phoneCellExpanded(p, id, w)
		return
	}
	switch id {
	case "hero":
		u.heroExpanded(p, w)
	case "routes":
		u.routesExpanded(p, w)
	case "apps":
		u.appsExpanded(p)
	case "traffic":
		u.trafficExpanded(p, w)
	case "takeover":
		u.takeoverExpanded(p)
	}
}

// pad is the padding of a normal view.
func pad(top float32) ui.Element {
	return ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(top, paneX, 18, paneX))
}

// cellKicker is the cell's title in one of its views: one piece for all
// of them, which flies from view to view with the cell (cell "" for a
// title that stays where it is).
func cellKicker(p *pal, cell, text string) ui.Element {
	k := kicker(p, text).ContentTransition(morphText)
	if cell != "" {
		k.Style(fly(kickMatch{cell}))
	}
	return k
}

// foldBtn puts an open cell back: × at the right end of its head, in every
// cell, where the mark that opens it (boardKicker) is not.
func foldBtn(p *pal, fn func()) ui.Element {
	return remoteSkips(iconBtn(p, "×", 18, i18n.T("收起", "Collapse"))).OnClick(fn)
}

// boardKicker is a cell's title on the board, with the mark of what a press
// on the cell does: it opens in place, or, away, goes to the tab that has
// all of it. The mark darkens as the pointer comes over the cell.
func boardKicker(p *pal, cell, text string, away bool) {
	ui.Row().Style(style.Gap(space1), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		cellKicker(p, cell, text)
		g := openIcon
		if away {
			g = awayIcon
		}
		ui.Icon(g).Style(style.Width(11), style.Height(11), style.NoShrink(true), style.TextColor(p.faint)).AccessHidden(true)
	})
}

// detailHead is the header of an expanded view: its label, a title, controls, and ×.
func (u *UI) detailHead(p *pal, cell, label string, title func(), right func()) {
	// The label has a line of its own, so the controls and × center on the
	// title rather than on label and title together, which left them
	// floating between the two.
	ui.Column().Style(style.Gap(space1), style.Padding(space4, paneX, space3, paneX), style.BorderColor(p.hair), ruleB(p)).Children(func() {
		cellKicker(p, cell, label)
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1)).Children(title)
			if right != nil {
				right()
			}
			foldBtn(p, u.home.fold).Style(style.Margin(-4, -8, -4, 0))
		})
	})
}

func detailTitle(p *pal, s string) ui.Element {
	return disp(ui.Text(s), p).Style(style.FontSize(textTitle), style.FontWeight(600), style.TextColor(p.ink))
}

// ---- Compact summaries ----

// compact is a squeezed cell: a label, the value, and only what fits.
// value and list are made again as what they read changes.
func (u *UI) compact(p *pal, v, cell, label string, value func(size float32), sub string, list func()) {
	u.compactWith(p, v, cell, label, nil, value, nil, func() string { return sub }, list)
}

// compactWith is compact with beside, drawn after the kicker, and trail,
// at the end of the value's line: the hero's state and its switch, which
// stay as the value changes. sub is a binding. value and list manage
// their own reactivity so shared-element transitions do not detach and
// fly on every tick.
func (u *UI) compactWith(p *pal, v, cell, label string, beside func(), value func(size float32), trail func(), sub func() string, list func()) {
	col := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(space3, space4), style.Gap(space1), style.Overflow(style.Clip))
	if cell == "routes" {
		// 路由组's rows, longer than the cell, end at its padding: a row
		// cut there shows no sliver of its color on the cell's bottom
		// edge. The other cells' lists keep their whole last line.
		col.Style(style.ClipInset(style.Inset{Bottom: 12}))
	}
	col.Children(func() {
		var k ui.Element
		// The hero is named by the logo's line, as on the board; in a
		// narrow column what is beside the name gets a line of its own.
		own := v == "column" && beside != nil
		ui.Row().Style(style.Gap(10), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			if cell == "hero" {
				k = u.heroLogo(p, 13)
			} else {
				k = cellKicker(p, cell, label).Style(style.NoShrink(true))
			}
			if beside != nil && !own {
				beside()
			}
			// Narrow, the switch goes up beside the logo: the value
			// keeps the whole line, and one line, as in every view,
			// so that it travels between them without rewrapping.
			if own && trail != nil {
				ui.Spacer()
				ui.Row().Style(style.NoShrink(true)).Children(trail)
			}
		})
		if own {
			ui.Row().Style(style.MinWidth(0)).Children(beside)
		}
		if v == "strip" {
			k.Style(style.Margin(4, 0, 0, 0))
		}
		size := float32(17)
		if v == "wide" {
			size = 24
		}
		shown := func() bool { return sub != nil && sub() != "" }
		ui.Row().Style(style.Gap(10), style.Align(style.Baseline), style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
			value(size)
			if v == "strip" {
				ui.Show(shown, func() {
					ui.Text(sub).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true), style.Shrink(1), style.MinWidth(0), style.Ellipsis("…"))
				})
			}
			if trail != nil && !own {
				ui.Spacer()
				ui.Row().Style(style.AlignSelf(style.Center), style.NoShrink(true)).Children(trail)
			}
		})
		if v != "column" && v != "wide" {
			return
		}
		ui.Show(shown, func() {
			ui.Text(sub).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.MaxLines(2), style.Ellipsis("…"))
		})
		if list != nil {
			ui.Column().Style(style.Gap(8), style.Margin(8, 0, 0, 0), style.MinWidth(0)).Children(list)
		}
	})
}

func (u *UI) compactView(p *pal, id, v string) {
	if ui.Untrack(onPhone) {
		u.phoneStrip(p, id, v)
		return
	}
	switch id {
	case "hero":
		u.heroCompact(p, v)
	case "routes":
		u.routesCompact(p, v)
	case "apps":
		u.appsCompact(p, v)
	case "traffic":
		u.trafficCompact(p, v)
	case "takeover":
		u.takeoverCompact(p, v)
	}
}

// heroCompact is 主控 squeezed: where traffic leaves, and how.
func (u *UI) heroCompact(p *pal, v string) {
	// The state beside FISHLINE and the switch stay in every view but the
	// smallest, so that they move with the cell as the exit does.
	var beside, trail func()
	if v != "mini" {
		beside = func() { u.heroState(p) }
		trail = func() { u.heroSwitch(p) }
	}
	sub := func() string {
		sub := ""
		if names := u.entryNames(); len(names) > 0 {
			sub = modeWord(u.snap.Get().Mode) + " · " + strings.Join(names, " + ")
		}
		if ex, _, ok := u.heroExitNode(u.heroRoute()); ok {
			sub = strings.TrimPrefix(sub+" · "+fmt.Sprintf("%s · %s", fmtDelay(ex), placeName(ex)), " · ")
		}
		return sub
	}
	type heroCompactState struct {
		val, flag     string
		hasFlag, busy bool
	}
	state := ui.NewMemo(func() heroCompactState {
		s := u.snap.Get()
		rid := u.heroRoute()
		ex, ok := u.heroExit(rid)
		val, flag, hasFlag := i18n.T("未接管", "Not taken over"), "", false
		switch {
		case !s.Takeover.On:
		case ok:
			val, flag, hasFlag = ex.Display, nodeFlag(ex), true
		case s.Mode == "direct":
			val = i18n.T("直接连接", "Direct")
		case len(s.Nodes) == 0:
			val = i18n.T("还没有节点", "No nodes yet")
		case rid != routes.Default || u.route(rid).Ends != "":
			val = u.exitWord(u.route(rid))
		}
		return heroCompactState{val: val, flag: flag, hasFlag: hasFlag, busy: u.pending("node:" + rid)}
	})
	u.compactWith(p, v, "hero", "FISHLINE", beside, func(size float32) {
		// Keep u.share outside DynamicOn so delay/snapshot ticks update
		// the text in place instead of launching spurious flights, and
		// shrink to the cell width so long node names never overflow.
		u.share(exitMatch{"default"}, "exit", func() ui.Element {
			return ui.Row().Style(style.Shrink(1), style.MinWidth(0), style.MaxWidth(style.Fill), style.Overflow(style.Clip)).Children(func() {
				type look struct {
					hasFlag bool
					flag    string
					busy    bool
				}
				ui.DynamicOn(func() look {
					st := state.Get()
					return look{hasFlag: st.hasFlag, flag: st.flag, busy: st.busy}
				}, func(l look) {
					text := func() ui.Element {
						t := disp(ui.Text(func() string { return state.Get().val }), p).Style(style.FontSize(size), style.FontWeight(600), style.LetterSpacing(-.8*size/heroBig), style.TextColor(p.ink), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).ContentTransition(morphText).
							Tooltip(func() string { return state.Get().val })
						return shimmer(t, l.busy, p)
					}
					if l.hasFlag {
						ui.Row().Style(style.Gap(round(size*.34)), style.Align(style.Baseline), style.Shrink(1), style.MinWidth(0)).Children(func() {
							flagBadge(p, l.flag, round(size*.8))
							text()
						})
						return
					}
					text()
				})
			})
		})
	}, trail, sub, func() {
		type meta struct {
			ok   bool
			prov string
			mode string
		}
		ui.DynamicOn(func() meta {
			rid := u.heroRoute()
			ex, _, ok := u.heroExitNode(rid)
			if !ok {
				return meta{}
			}
			mode := i18n.T("手动选择", "Manual")
			if u.route(rid).Auto {
				mode = i18n.T("自动选最快", "Auto-pick fastest")
			}
			return meta{ok: true, prov: u.providerName(ex.Provider), mode: mode}
		}, func(m meta) {
			if !m.ok {
				return
			}
			ui.Text(i18n.T("来自 ", "From ")+m.prov).Style(style.FontSize(textMeta), style.TextColor(p.ink2), style.MaxLines(1), style.Ellipsis("…"))
			ui.Text(m.mode).Style(style.FontSize(textMeta), style.TextColor(p.ink2))
		})
	})
}

// proxiedRoutes are the route groups that leave by a node, other traffic
// aside.
func (u *UI) proxiedRoutes() []RouteView {
	var out []RouteView
	for _, r := range u.snap.Get().Routes {
		if r.ID != routes.Default && !r.Direct {
			out = append(out, r)
		}
	}
	return out
}

// routesCompact is 路由组 squeezed.
func (u *UI) routesCompact(p *pal, v string) {
	label := i18n.T("路由组", "Route groups")
	if v == "strip" {
		u.compact(p, v, "routes", label, func(float32) {
			ui.Dynamic(func() {
				ui.Row().Style(style.Gap(14)).Children(func() {
					for _, r := range u.proxiedRoutes() {
						name := "—"
						if n, ok := u.node(r.Node); ok {
							name = n.Display
						}
						ui.Row().Style(style.Gap(5)).Children(func() {
							swatch(p.routeColor(r.ID), 8)
							ui.Text(r.Name+" → "+name).Style(style.FontSize(textBody), style.TextColor(p.ink2), style.NoWrap(true))
						})
					}
				})
			})
		}, "", nil)
		return
	}
	// Taller: today's traffic as one bar in the groups' colors, then
	// each group on its exit as a row with its color down the side,
	// 其他流量 last, where the rest goes.
	u.compact(p, v, "routes", label, func(float32) {
		bar := ui.Box().Key("share-bar").Style(style.Height(6), style.Grow(1), style.AlignSelf(style.Center), style.Radius(p.r(radiusPill)), style.Background(p.hair2)).
			Tooltip(i18n.T("今日流量按分组", "Today's traffic by group")).Draw(func(pt *ui.Painter, b ui.Rect) {
			rs := u.snap.Peek().Routes
			var total float32
			for _, r := range rs {
				total += float32(r.Share)
			}
			if total <= 0 {
				return
			}
			x := b.X
			for _, r := range rs {
				w := b.W * float32(r.Share) / total
				if w >= 1 {
					pt.Fill(ui.Rect{X: x, Y: b.Y, W: max(1, w-1.5), H: b.H}, p.routeColor(r.ID), 0)
				}
				x += w
			}
		})
		ui.Effect(func() {
			_ = u.snap.Get().Routes
			bar.Repaint()
		})
	}, "", func() {
		ui.Column().Key("rows").Children(func() { u.compactRouteRows(p) })
	})
}

// appsCompact is 连接 squeezed: the busiest app, then the next two and
// what just happened.
func (u *UI) appsCompact(p *pal, v string) {
	sub := func() string {
		t := u.tick.Get()
		sub := fmt.Sprintf(i18n.T("共 %d 个连接", "%d connections"), t.Active)
		if len(t.Apps) > 0 {
			sub = fmtRate(t.Apps[0].Down) + " · " + sub
		}
		return sub
	}
	topName := func() string {
		if apps := u.tick.Get().Apps; len(apps) > 0 {
			return apps[0].App
		}
		return "—"
	}
	restApps := func() []AppRate {
		apps := u.tick.Get().Apps
		if len(apps) <= 1 {
			return nil
		}
		return apps[1:min(len(apps), 3)]
	}
	topEvs := func() []keyedEvent {
		evs := keyEvents(u.events())
		return evs[:min(len(evs), 3)]
	}
	u.compactWith(p, v, "apps", connsWord(), nil, func(size float32) {
		ui.DynamicOn(topName, func(top string) {
			u.share(appMatch{top}, "app:"+top, func() ui.Element {
				return disp(ui.Text(top), p).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(p.ink), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
			})
		})
	}, nil, sub, func() {
		u.appRows(restApps, func(app string, a func() AppRate) {
			ui.Row().Key(app).Style(style.Gap(8), style.MinWidth(0)).Children(func() {
				u.share(appMatch{app}, "app:"+app, func() ui.Element {
					return ui.Text(app).Style(style.FontSize(textMeta), style.TextColor(p.ink2), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
				})
				u.share(rateMatch{app}, "rate:"+app, func() ui.Element {
					return ui.Text(func() string { return fmtRate(a().Down) }).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.FontFeatures("tnum"), style.NoWrap(true), style.NoShrink(true))
				})
			})
		})
		ui.For(topEvs, func(ev keyedEvent) string { return ev.key }, func(ev keyedEvent) {
			u.eventText(p, ev.Event, ev.key, textMeta, p.mute)
		})
	})
}

