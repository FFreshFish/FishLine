package main

// Extracted from ui_control.go (lines 2075-2730) during FishLine architecture modularization.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/routes"
)

// ---- 流量 ----

// dataLeft is what the subscriptions with a quota have left in all, and
// whether one of them needs a look.
func (u *UI) dataLeft() (left int64, any, warn bool, say string) {
	var lines []string
	for _, pv := range u.snap.Get().Providers {
		us := pv.Usage
		if !pv.Enabled || us == nil || us.Total <= 0 {
			continue
		}
		l := max(0, us.Total-us.Upload-us.Download)
		left, any = left+l, true
		warn = warn || pv.Warn != ""
		line := fmt.Sprintf(i18n.T("%s 剩 %s", "%s: %s left"), pv.Name, fmtBytes(l))
		if us.Expire > 0 {
			line += i18n.T("，", ", ") + provExpiry(time.Unix(us.Expire, 0))
		}
		lines = append(lines, line)
	}
	return left, any, warn, strings.Join(lines, "\n")
}

// trafficStats are the numbers with the speed: the connections, the
// failures, today's traffic and the data left, or, with one group shown,
// its node's delay; most of them, in columns beside it, or, line, in a line
// under the bars.
func (u *UI) trafficStats(p *pal, most int, line bool) {
	stat := func(key, label string, value func() string, col func() s.Color, tip func() string) {
		var e ui.Element
		if line {
			e = ui.Row().Style(s.Gap(5), s.Align(s.Baseline))
		} else {
			e = ui.Column().Style(s.Gap(1), s.Align(s.End))
		}
		e.Key(key).Style(s.NoShrink(true)).Children(func() {
			size, weight := float32(15), 700
			if line {
				size, weight = 12.5, 650
				ui.Text(label).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.NoWrap(true))
			} else {
				ui.Text(label).Style(s.FontSize(textLabel), s.TextColor(p.mute), s.NoWrap(true))
			}
			ui.Text(value).Style(s.FontSize(size), s.FontWeight(weight), s.FontFeatures("tnum"), s.TextColor(col), s.NoWrap(true))
		})
		if tip != nil {
			e.Tooltip(tip)
		}
	}
	ink := fixedColor(p.ink)
	type look struct {
		one, left, reject bool
	}
	row := ui.Row().Key("traffic-stats").Style(s.Gap(18), s.NoShrink(true))
	if line {
		row.Style(s.Gap(8), s.Justify(s.SpaceBetween))
	}
	row.Children(func() {
		ui.DynamicOn(func() look {
			rid := u.focused()
			_, left, _, _ := u.dataLeft()
			return look{rid != "", left, rid != "" && u.route(rid).Reject}
		}, func(l look) {
			if l.reject {
				stat("blocked", i18n.T("今日拦截", "Blocked today"), func() string { return itoa(u.tick.Get().Blocked) }, ink, nil)
				return
			}
			stat("conns", i18n.T("连接", "Conns"), func() string { return itoa(u.shownFlow().conns) }, ink, nil)
			if most < 2 {
				return
			}
			stat("failed", i18n.T("失败", "Failed"), func() string { return itoa(u.shownFlow().failed) }, func() s.Color {
				if u.shownFlow().failed > 0 {
					return p.signal
				}
				return p.ink
			}, func() string {
				return i18n.T("最近 10 分钟连不上的连接", "Connections that failed in the last 10 minutes")
			})
			if most < 3 {
				return
			}
			stat("today", i18n.T("今日", "Today"), func() string { return fmtBytes(u.shownFlow().today) }, ink, func() string {
				return fmt.Sprintf(i18n.T("本月 %s", "This month %s"), fmtBytes(u.tick.Get().MonthDown))
			})
			switch {
			case most < 4:
			case l.one:
				node := func() (NodeView, bool) { n, _, ok := u.heroExitNode(u.focused()); return n, ok }
				stat("delay", i18n.T("延迟", "Delay"), func() string {
					if n, ok := node(); ok {
						return fmtDelay(n)
					}
					return "—"
				}, func() s.Color {
					if n, ok := node(); ok {
						return delayColor(p, n.Delay, n.Tested)
					}
					return p.mute
				}, nil)
			case l.left:
				stat("left", i18n.T("剩余流量", "Data left"), func() string { v, _, _, _ := u.dataLeft(); return fmtBytes(v) }, func() s.Color {
					if _, _, warn, _ := u.dataLeft(); warn {
						return p.warn
					}
					return p.ink
				}, func() string { _, _, _, say := u.dataLeft(); return say })
			}
		})
	})
}

// trafficWatch is 流量 on the board and squeezed: how fast, the last 90
// seconds, and the numbers.
func (u *UI) trafficWatch(p *pal, box ui.Rect) {
	if box.H < 120 { // a strip
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, space4), s.Gap(24), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(3), s.NoShrink(true)).Children(func() {
				cellKicker(p, "traffic", trafficWord())
				u.watchSpeed(p, 20, box.W >= 500)
			})
			if box.W >= 260 {
				u.sharedBars(p, box.H-30).Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0))
			}
			if box.W >= 560 {
				u.trafficStats(p, 4, false)
			}
		})
		return
	}
	most := 4
	switch {
	case box.W < 330:
		most = 0
	case p.largeText && box.W < 440:
		most = 3
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(14, paneX, 14, paneX), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Gap(3), s.NoShrink(true)).Children(func() {
			boardKicker(p, "traffic", trafficWord(), false)
			u.watchSpeed(p, textPage, box.W >= 260)
		})
		u.sharedBars(p, 20).Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.MaxHeight(box.W*.6)).Tooltip(i18n.T("最近 90 秒，按分组着色", "Last 90 seconds, colored by group"))
		if most > 0 {
			u.trafficStats(p, most, true)
		}
	})
}

// watchSpeed is how fast the group shown, or everything, goes.
func (u *UI) watchSpeed(p *pal, size float32, up bool) ui.Element {
	return u.share(speedMatch{}, "speed", func() ui.Element {
		return speedLine(p, func() Tick { f := u.shownFlow(); return Tick{Down: f.down, Up: f.up} }, size, up)
	})
}

// ---- 应用 ----

func appsWord() string {
	if !namesApps() {
		return i18n.T("网站", "Sites")
	}
	return i18n.T("应用", "Apps")
}

// usingWord heads what goes through now, by who uses it: the apps, or
// their sites where no app is known.
func usingWord() string {
	if !namesApps() {
		return i18n.T("网站", "Sites")
	}
	return i18n.T("谁在用", "Who's using it")
}

// shownApps are the apps of the group shown, or all.
func (u *UI) shownApps() []AppRate { return u.shownFlow().apps }

// quietWord is what a list says while it has nothing.
func (u *UI) quietWord(all, one string) func() string {
	return func() string {
		if rid := u.focused(); rid != "" {
			return fmt.Sprintf(one, u.route(rid).Name)
		}
		return all
	}
}

func (u *UI) noApps() func() string {
	return u.quietWord(i18n.T("现在没有经过 FishLine 的连接", "No connections through FishLine right now"), i18n.T("「%s」现在没有连接", "%s has no connections right now"))
}

// watchFoot is a watching cell's last line: how many, and the way to all.
func (u *UI) watchFoot(p *pal, say func() string, col func() s.Color, more string, do func()) {
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.Margin(6, 0, 0, 0)).Children(func() {
		ui.Text(say).Style(s.FontSize(textMeta), s.TextColor(col), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		link(p, more, do)
	})
}

func (u *UI) openAllConns() {
	u.act.showAllConns()
	u.page.Set("activity")
}

// appsWatch is 应用 on the board: the busiest, in their group's color.
func (u *UI) appsWatch(p *pal, box ui.Rect) {
	n := min(5, max(2, int((box.H-78)/26)))
	pad(14).Style(s.Padding(14, paneX, 14, paneX)).Children(func() {
		boardKicker(p, "apps", appsWord(), false)
		ui.Column().Style(s.Margin(6, 0, 0, 0), s.Grow(1), s.MinHeight(0), s.Overflow(s.ClipY)).Children(func() {
			ui.Show(func() bool { return len(u.shownApps()) == 0 }, func() {
				ui.Text(u.noApps()).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Padding(6, 0))
			})
			u.appRows(func() []AppRate { a := u.shownApps(); return a[:min(len(a), n)] }, func(app string, a func() AppRate) {
				ui.Row().Key(app).Style(s.Gap(8), s.Height(26), s.NoShrink(true), s.Align(s.Center), ui.Animate(&ui.Transition{Animation: motion, Position: true})).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(p.r(radiusTag)), s.NoShrink(true), s.Background(func() s.Color { return p.routeColor(u.toldApart(a().Route)) }))
					u.share(appMatch{app}, "app:"+app, func() ui.Element {
						return ui.Text(app).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.NoShrink(true), s.MaxWidth(130))
					})
					ui.Text(func() string { return a().Host }).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinWidth(0))
					u.share(rateMatch{app}, "rate:"+app, func() ui.Element {
						return ui.Text(func() string { return fmtRate(a().Down) }).Style(s.FontSize(textMeta), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(p.ink), s.NoWrap(true), s.NoShrink(true))
					})
				})
			})
		})
		u.watchFoot(p, func() string { return fmt.Sprintf(i18n.T("%d 个连接", "%d connections"), u.shownFlow().conns) }, fixedColor(p.mute), i18n.T("全部 →", "All →"), u.openAllConns)
	})
}

// appsWatchOpen is 应用 open; an app leads to its connections in 活动.
func (u *UI) appsWatchOpen(p *pal) {
	u.detailHead(p, "apps", appsWord(), func() {
		title := i18n.T("正在使用网络的应用", "Apps using the network")
		if !namesApps() {
			title = i18n.T("正在访问的网站", "Sites in use")
		}
		detailTitle(p, title)
	}, func() {
		btn(p, i18n.T("在活动中查看 →", "View in Activity →")).OnClick(u.openAllConns)
	})
	ui.ScrollView().Key("apps-x").Style(s.Grow(1), s.Padding(6, paneX, 18, paneX)).Children(func() {
		u.appsTable(p, u.shownApps)
		ui.Show(func() bool { return len(u.shownApps()) == 0 }, func() {
			ui.Text(u.noApps()).Style(s.FontSize(textBody), s.TextColor(p.mute), s.Padding(20, 0))
		})
	})
}

func (u *UI) appsWatchCompact(p *pal, v string, box ui.Rect) {
	top := func() AppRate {
		if a := u.shownApps(); len(a) > 0 {
			return a[0]
		}
		return AppRate{}
	}
	u.compactWith(p, v, "apps", appsWord(), nil, func(size float32) {
		ui.DynamicOn(func() string { return top().App }, func(app string) {
			if app == "" {
				ui.Text(i18n.T("没有连接", "None")).Style(s.FontSize(size), s.FontWeight(600), s.TextColor(p.mute), s.NoWrap(true))
				return
			}
			u.share(appMatch{app}, "app:"+app, func() ui.Element {
				return disp(ui.Text(app), p).Style(s.FontSize(size), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			})
		})
	}, nil, func() string {
		f := u.shownFlow()
		n := fmt.Sprintf(i18n.T("共 %d 个连接", "%d connections"), f.conns)
		if len(f.apps) == 0 {
			return n
		}
		return fmtRate(top().Down) + " · " + n
	}, func() {
		n := max(1, int((box.H-100)/24))
		u.appRows(func() []AppRate {
			a := u.shownApps()
			return a[min(1, len(a)):min(len(a), n+1)]
		}, func(app string, a func() AppRate) {
			ui.Row().Key(app).Style(s.Gap(8), s.MinWidth(0)).Children(func() {
				u.share(appMatch{app}, "app:"+app, func() ui.Element {
					return ui.Text(app).Style(s.FontSize(textMeta), s.TextColor(p.ink2), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				})
				u.share(rateMatch{app}, "rate:"+app, func() ui.Element {
					return ui.Text(func() string { return fmtRate(a().Down) }).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.FontFeatures("tnum"), s.NoWrap(true), s.NoShrink(true))
				})
			})
		})
	})
}

// ---- 最近事件 ----

func notesWord() string { return i18n.T("最近事件", "Recent events") }

// waysWord is takeoverWay's answer in words.
func waysWord(w string) string {
	switch w {
	case "sys", "tun":
		return wayWord(w)
	case "both":
		return wayWord("sys") + " + " + wayWord("tun")
	}
	return ""
}

// noteWords is note n in words: what happened, and to what.
func (u *UI) noteWords(n Note) (what, where string) {
	name := ""
	if n.Route != "" {
		name = u.route(n.Route).Name
	}
	join := func(a, b string) string {
		if a == "" || b == "" {
			return a + b
		}
		return a + " · " + b
	}
	switch n.Kind {
	case noteFail:
		return fmt.Sprintf(i18n.T("%s 连接失败", "%s failed"), n.Name), join(n.From, name)
	case noteSwitch:
		why := fmt.Sprintf(i18n.T("自动，原来是 %s", "automatic, was %s"), n.From)
		if n.Bad {
			why = fmt.Sprintf(i18n.T("自动，%s 没有响应", "automatic, %s didn't answer"), n.From)
		}
		return fmt.Sprintf(i18n.T("切换到 %s", "Switched to %s"), n.Name), join(name, why)
	case noteNode:
		return fmt.Sprintf(i18n.T("选定 %s", "Chose %s"), n.Name), name
	case notePolicy:
		word := n.Name
		for _, t := range policyTypes("") {
			if t[0] == n.Name {
				word = t[1]
			}
		}
		if n.Name == "follow" {
			word = followWord()
		}
		return fmt.Sprintf(i18n.T("策略改为%s", "Strategy: %s"), word), name
	case noteLock:
		if n.On {
			return i18n.T("锁定出口", "Exit locked"), name
		}
		return i18n.T("取消出口锁定", "Exit unlocked"), name
	case noteMode:
		return fmt.Sprintf(i18n.T("切换到%s模式", "%s mode"), modeWord(n.Name)), modeTip(n.Name)
	case noteTakeover:
		switch {
		case !n.On:
			return i18n.T("停止接管", "Takeover off"), i18n.T("没设代理的应用直接连接", "apps without a proxy go direct")
		case n.From != "":
			return i18n.T("更改接管方式", "Takeover changed"), waysWord(n.Name)
		}
		return i18n.T("开始接管", "Takeover on"), waysWord(n.Name)
	case noteProvider:
		if n.Bad {
			return fmt.Sprintf(i18n.T("%s 更新失败", "%s: update failed"), n.Name), n.From
		}
		var parts []string
		if n.Added > 0 {
			parts = append(parts, fmt.Sprintf(i18n.T("新增 %d 个节点", "%d nodes added"), n.Added))
		}
		if n.Removed > 0 {
			parts = append(parts, fmt.Sprintf(i18n.T("移除 %d 个", "%d removed"), n.Removed))
		}
		return fmt.Sprintf(i18n.T("%s 已更新", "%s updated"), n.Name), strings.Join(parts, i18n.T("，", ", "))
	}
	return n.Kind, name
}

// shownNotes are the events of the group shown, or all.
func (u *UI) shownNotes() []Note {
	all := u.tick.Get().Notes
	rid := u.focused()
	if rid == "" {
		return all
	}
	var out []Note
	for _, n := range all {
		if n.Route == rid {
			out = append(out, n)
		}
	}
	return out
}

func (u *UI) noNotes() func() string {
	return u.quietWord(i18n.T("最近没有事件", "Nothing lately"), i18n.T("「%s」最近没有事件", "Nothing lately for %s"))
}

func noteKey(n Note) string {
	return fmt.Sprint(n.Time.UnixNano(), n.Kind, n.Route, n.Name)
}

func noteCol(p *pal, n Note) s.Color {
	switch {
	case n.Kind == noteSwitch:
		return p.warn
	case n.Bad:
		return p.signal
	}
	return p.faint
}

// noteLine is an event: when, what, and to what.
func (u *UI) noteLine(p *pal, st *ui.Store[Note], h float32) {
	what := func() string { w, _ := u.noteWords(st.Get()); return w }
	where := func() string { _, w := u.noteWords(st.Get()); return w }
	ui.Row().Style(s.Gap(8), s.Height(h), s.NoShrink(true), s.Align(s.Center), s.Enter(s.Y(-4)), eventEnter).Tooltip(func() string { return what() + "\n" + where() }).Children(func() {
		ui.Text(func() string { return st.Get().Time.Format("15:04") }).Style(s.FontSize(textMeta), s.FontFeatures("tnum"), s.TextColor(p.mute), s.NoWrap(true), s.NoShrink(true))
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(p.r(radiusTag)), s.NoShrink(true), s.Background(func() s.Color { return noteCol(p, st.Get()) }))
		ui.Text(what).Style(s.FontSize(textBody), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Shrink(1), s.MinWidth(60))
		ui.Text(where).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.Grow(1), s.Shrink(4), s.MinWidth(0))
	})
}

func (u *UI) noteLines(p *pal, n int, h float32) {
	ui.Show(func() bool { return len(u.shownNotes()) == 0 }, func() {
		ui.Text(u.noNotes()).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.Padding(6, 0))
	})
	ui.ForStore(func() []Note { a := u.shownNotes(); return a[:min(len(a), n)] }, noteKey, func(st *ui.Store[Note]) { u.noteLine(p, st, h) })
}

func (u *UI) failedSay() string {
	return fmt.Sprintf(i18n.T("10 分钟内 %d 个连接失败", "%d failed in 10 minutes"), u.shownFlow().failed)
}

func (u *UI) failedCol(p *pal) func() s.Color {
	return func() s.Color {
		if u.shownFlow().failed > 0 {
			return p.signal
		}
		return p.mute
	}
}

// notesWatch is 最近事件 on the board: what failed, and what changed, by
// itself or by hand. Every connection is 活动's.
func (u *UI) notesWatch(p *pal, box ui.Rect) {
	n := min(6, max(2, int((box.H-78)/26)))
	pad(14).Style(s.Padding(14, paneX, 14, paneX)).Children(func() {
		boardKicker(p, "events", notesWord(), false)
		ui.Column().Style(s.Margin(6, 0, 0, 0), s.Grow(1), s.MinHeight(0), s.Overflow(s.ClipY)).Children(func() { u.noteLines(p, n, 26) })
		u.watchFoot(p, u.failedSay, u.failedCol(p), i18n.T("全部连接 →", "All connections →"), u.openAllConns)
	})
}

// notesOpen is 最近事件 open: the events, or every connection as it comes,
// which can be held still.
func (u *UI) notesOpen(p *pal) {
	all := u.home.evAll
	u.detailHead(p, "events", notesWord(), func() {
		ui.Row().Children(func() {
			actSeg(p, all, []string{i18n.T("重要事件", "What matters"), i18n.T("全部连接", "All connections")})
		})
	}, nil)
	ui.DynamicOn(all.Get, func(which int) {
		ui.ScrollView().Key("events-x").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(10, paneX)).Children(func() {
			if which == 0 {
				u.noteLines(p, maxNotes, 30)
				return
			}
			ui.Column().Style(s.Gap(7)).Children(func() { u.eventLines(p, -1, false) })
		})
		ui.Column().Style(s.Padding(0, paneX, 14, paneX), s.NoShrink(true)).Children(func() {
			if which == 1 {
				u.eventsFoot(p, false)
				return
			}
			u.watchFoot(p, u.failedSay, u.failedCol(p), i18n.T("在活动中查看 →", "View in Activity →"), u.openAllConns)
		})
	})
}

func (u *UI) notesCompact(p *pal, v string, box ui.Rect) {
	top := func() (Note, bool) {
		if a := u.shownNotes(); len(a) > 0 {
			return a[0], true
		}
		return Note{}, false
	}
	u.compactWith(p, v, "events", notesWord(), nil, func(size float32) {
		ui.Text(func() string {
			if n, ok := top(); ok {
				w, _ := u.noteWords(n)
				return w
			}
			return i18n.T("没有事件", "None")
		}).Style(s.FontSize(min(size, 17)), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.TextColor(func() s.Color {
			if n, ok := top(); ok && n.Kind == noteFail {
				return p.signal
			}
			return p.ink
		}))
	}, nil, func() string {
		n, ok := top()
		if !ok {
			return ""
		}
		_, w := u.noteWords(n)
		return w
	}, func() {
		n := max(1, int((box.H-100)/24))
		ui.ForStore(func() []Note {
			a := u.shownNotes()
			return a[min(1, len(a)):min(len(a), n+1)]
		}, noteKey, func(st *ui.Store[Note]) {
			ui.Text(func() string { w, _ := u.noteWords(st.Get()); return w }).Style(s.FontSize(textMeta), s.TextColor(p.ink2), s.SingleLine(true))
		})
	})
}

// ---- 线路 ----

func linesWord() string { return i18n.T("线路", "Lines") }

// mapSay is what the lines on the map say together.
func (u *UI) mapSay(full bool) string {
	sn := u.snap.Get()
	none := i18n.T("所有流量直接连接，不经过节点", "All traffic connects directly, through no node")
	n := 0
	for _, a := range u.mapArcs(false) {
		if a.live {
			n++
		}
	}
	switch {
	case !sn.Takeover.On:
		return i18n.T("未接管，没设代理的应用直接连接", "Not taken over: apps without a proxy go direct")
	case n == 0 && sn.Mode != "direct" && len(sn.Nodes) == 0:
		return i18n.T("还没有节点，流量正在直连", "No nodes yet; traffic is going direct")
	case n == 0:
		return none
	case !full:
		return fmt.Sprintf(i18n.T("%d 条线路", "%d lines"), n)
	}
	return fmt.Sprintf(i18n.T("%d 条线路 · 线越粗流量越大", "%d lines · the thicker, the more traffic"), n)
}

// mapCaption is the map's name and what its lines say, at the top left; or
// the group shown alone, a press on which shows all of them again.
func (u *UI) mapCaption(p *pal, box ui.Rect, ground s.Color) ui.Element {
	return ui.Row().Key("map-caption").Style(s.Position(s.Absolute), s.Left(paneX), s.Top(14), s.MaxWidth(box.W-2*paneX), s.Height(20), s.Background(ground.Alpha(.8)), s.Radius(p.r(radiusTag)), s.Gap(12), s.Align(s.Center)).Children(func() {
		cellKicker(p, "map", linesWord()).Style(s.NoShrink(true))
		type only struct{ rid, name string }
		ui.DynamicOn(func() only {
			if rid := u.focused(); rid != "" {
				return only{rid, u.route(rid).Name}
			}
			return only{}
		}, func(o only) {
			if o.rid == "" {
				if box.W >= 260 {
					ui.Text(func() string { return u.mapSay(box.W >= 420 && box.H >= 170) }).Style(s.FontSize(textMeta), s.TextColor(p.mute), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				}
				return
			}
			word := fmt.Sprintf(i18n.T("仅显示 %s", "Only %s"), o.name)
			ui.ButtonBase().Key("unfocus").Style(s.Direction(s.Horizontal), s.Gap(6), s.Height(20), s.Padding(0, 8), s.Align(s.Center), s.Radius(p.r(radiusCard)), s.Background(p.sheet), s.BorderWidth(1), s.BorderColor(p.hair), s.Shrink(1), s.MinWidth(0),
				s.Hover(s.Background(p.card))).
				Label(word + i18n.T("，显示全部分组", ", show every group")).Tooltip(i18n.T("显示全部分组", "Show every group")).OnClick(func() { u.home.focus.Set("") }).Children(func() {
				swatch(p.routeColor(o.rid), 7).Style(s.NoShrink(true))
				ui.Text(word+" ×").Style(s.FontSize(textMeta), s.FontWeight(600), s.TextColor(p.ink), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			})
		})
	})
}

// youPlace is where you are, in a word, "" while it isn't known.
func (u *UI) youPlace() string {
	if y := u.snap.Peek().You; y != nil && y.Place != nil {
		return placeName(NodeView{Where: *y})
	}
	return ""
}

// toldApart is the group whose color group rid's traffic has: its own in
// the rules' mode, or what all that is no locked group's shares.
func (u *UI) toldApart(rid string) string {
	sn := u.snap.Get()
	switch {
	case !u.hasRoutesTab() || sn.Mode == "rule" || sn.Route(rid).Locked:
		return rid
	case sn.Mode == "direct":
		return directRoute
	}
	return routes.Default
}

// unsortedBar is the id, no group's, of what barColors knows no group for.
const unsortedBar = ""

// barColors are the groups the bars of a second stack, from the bottom up,
// and the color of each. On 总控 the group shown alone is at the bottom and
// the rest are faint; where the groups are not told apart, what is no
// locked group's is one color.
func (u *UI) barColors(p *pal, t Tick) ([]string, func(string) s.Color, map[string]int64) {
	order := []string{directRoute, "dev", "ai", routes.Default, "media"}
	for _, r := range u.snap.Peek().Routes {
		if !slices.Contains(order, r.ID) {
			order = append(order, r.ID)
		}
	}
	// What no group is known for goes on top, in grey, so that a bar is as
	// tall as the speed says.
	colorOf := func(id string, a float32) s.Color {
		if id == unsortedBar {
			return p.faint.Alpha(a)
		}
		return p.routeColor(id).Alpha(a)
	}
	col := func(id string) s.Color { return colorOf(id, .85) }
	sorted := func() map[string]int64 {
		by, left := maps.Clone(t.ByRoute), t.Down
		for _, v := range t.ByRoute {
			left -= v
		}
		if left > 0 {
			if by == nil {
				by = map[string]int64{}
			}
			by[unsortedBar] = left
		}
		return by
	}
	if !u.hasRoutesTab() {
		return append(order, unsortedBar), col, sorted()
	}
	if mode := u.snap.Peek().Mode; mode != "rule" {
		rest := routes.Default
		if mode == "direct" {
			rest = directRoute
		}
		by, left := map[string]int64{}, t.Down
		for _, r := range u.snap.Peek().Routes {
			if r.Locked {
				by[r.ID] = t.ByRoute[r.ID]
				left -= t.ByRoute[r.ID]
			}
		}
		by[rest] += max(0, left)
		return order, col, by
	}
	order = append(order, unsortedBar)
	if one := ui.Untrack(u.focused); one != "" {
		order = append([]string{one}, slices.DeleteFunc(order, func(id string) bool { return id == one })...)
		return order, func(id string) s.Color {
			if id != one {
				return colorOf(id, .18)
			}
			return colorOf(id, .9)
		}, sorted()
	}
	return order, col, sorted()
}
