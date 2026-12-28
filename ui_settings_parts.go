package main

// Extracted from ui_settings.go (lines 1931-2411) during FishLine architecture modularization.

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/settings"
)

// ---- Parts ----

// optScale is the settings' one type scale and row rhythm on a platform:
// a row's title, the line under it, a value or a control's word, a group's
// heading; how tall a row is at least, the room above and below its words,
// and between its words and its control. Every row of every section takes
// it, so a page reads in one rhythm.
type optScale struct {
	title, desc, value, head float32
	rowH, padY, gap          float32
}

var (
	// optDesk: the settings window.
	optDesk = optScale{title: textRow, desc: textMeta, value: textBody, head: textMeta, rowH: 52, padY: 11, gap: 18}
	// optPhone: a finger's rows (phoneRowH), the phone's type scale (ui_phone.go).
	optPhone = optScale{title: phoneTextRow, desc: phoneTextMeta, value: phoneTextBody, head: phoneTextMeta, rowH: phoneRowH, padY: 10, gap: 8}
	// optPad: a tablet's page, a finger's rows at the phone's type sizes.
	optPad = optScale{title: phoneTextRow, desc: phoneTextMeta, value: phoneTextBody, head: phoneTextMeta, rowH: 60, padY: space3, gap: space4}
)

// optSc is the scale the settings being made take. The window is made anew
// when it turns into a phone's, so it is read as they are made.
func optSc() optScale {
	switch {
	case ui.Untrack(onPhone):
		return optPhone
	case onPad():
		return optPad
	}
	return optDesk
}

// optHeading starts a group of options within a section: a quiet word,
// in the muted ink (faint is for marks, not words), set apart above.
func optHeading(p *pal, s string) {
	if searching() {
		return
	}
	sc := optSc()
	p.word(s).Style(style.FontSize(sc.head), style.FontWeight(600), style.TextColor(p.mute), style.Padding(sc.rowH*0.42, 0, 2, 0))
}

// optGroup is a group of a section's options, under a heading if it has one:
// on a tablet a card with its rows parted by lines, as its system's settings
// have them; elsewhere the rows alone.
func optGroup(p *pal, title string, body func()) {
	if !onPad() || searching() {
		if title != "" {
			optHeading(p, title)
		}
		body()
		return
	}
	if title != "" {
		p.word(title).Style(style.FontSize(optPad.head), style.FontWeight(500), style.TextColor(p.mute), style.Padding(space4, optCardX, space2, optCardX))
	}
	cardFrame(ui.Column().Style(style.Margin(0, 0, padGutter, 0), style.NoShrink(true)), p).Children(func() {
		// The last row's line is cut off, at the card's sides nothing: a
		// control's ground goes past its word.
		ui.Column().Style(style.Overflow(style.Clip)).Children(func() {
			ui.Column().Style(style.Padding(0, optCardX), style.Margin(0, 0, -1, 0)).Children(body)
		})
	})
}

// optCardX is the room either side of a group's rows in its card.
const optCardX = 20

// optSub makes the options that depend on the one above them, in from its
// edge, only while they apply (show, a value or a binding). A search shows
// them always: it must find every option.
func optSub[V bool | func() bool](p *pal, show V, body func()) {
	if searching() {
		body()
		return
	}
	optShow(show, func() { ui.Column().Style(style.Padding(0, 0, 0, 16)).Children(body) })
}

// optLabel is an option's name and what it does, a value or a binding.
func optLabel[D string | func() string](p *pal, title string, desc D) ui.Element {
	sc := optSc()
	say := strOf(desc)
	weight := style.Weight(600)
	if onPad() {
		weight = 500 // as its system's: the larger size tells it from the line under it
	}
	return ui.Column().Style(style.Gap(2)).Children(func() {
		if f := optFind; f != nil && f.jump != nil {
			// Among search results, the title opens the option's page.
			jump := f.jump
			b := ui.ButtonBase().Key("title").Group().Style(style.AlignSelf(style.Start), style.Radius(p.r(radiusTag))).Label(title).
				Tooltip(i18n.T("在设置页中显示", "Show on its page"))
			b.OnClick(func() { jump(title) }).Children(func() {
				ui.Text(title).Style(style.FontSize(sc.title), style.FontWeight(600), style.TextColor(p.ink), style.GroupHover(style.TextColor(p.accentLine)))
			})
		} else {
			optFlash(ui.Text(title).Style(style.FontSize(sc.title), style.FontWeight(weight), style.TextColor(p.ink), style.AlignSelf(style.Start)), p, title, ui.Untrack(say))
		}
		if _, follows := any(desc).(func() string); follows || ui.Untrack(say) != "" {
			ui.Text(say).Style(style.FontSize(sc.desc), style.LineHeight(leadText), style.TextColor(p.mute))
		}
	})
}

// optLabelMinW is the narrowest an option's words get beside its control.
const optLabelMinW = 180

// optRow is an option with its control on the right; what it does, desc,
// a value or a binding.
func optRow[D string | func() string](p *pal, title string, desc D, control func()) {
	if !optMatch(title, ui.Untrack(strOf(desc))) {
		return
	}
	sc := optSc()
	// The words keep room for a few words a line; a control too wide to
	// leave them that, as the four languages on a narrow tablet, goes on a
	// line of its own under them. A phone's control keeps a finger's height.
	basis, ctl := float32(optLabelMinW), style.Of(style.Gap(6))
	if ui.Untrack(onPhone) {
		basis, ctl = 180, style.Of(style.MinHeight(phoneTap), style.Gap(8))
	}
	ui.Row().Style(style.Wrap(true), style.Gap(sc.gap), style.Padding(sc.padY, 0), style.MinHeight(sc.rowH), style.Align(style.Center), style.BorderColor(p.hair2), ruleRow()).Children(func() {
		optLabel(p, title, desc).Style(style.Grow(1), style.Basis(basis), style.MinWidth(0))
		hangs(ui.Row(), p, false, true).Style(style.NoShrink(true), ctl, style.Align(style.Center), style.MaxWidth(style.Percent(100))).Children(control)
	})
}

// optWide is an option whose control, a long text or a list, goes under it.
func optWide[D string | func() string](p *pal, title string, desc D, control func()) {
	if !optMatch(title, ui.Untrack(strOf(desc))) {
		return
	}
	sc := optSc()
	ui.Column().Style(style.Gap(sc.gap/2), style.Padding(sc.padY+1, 0), style.BorderColor(p.hair2), ruleRow()).Children(func() {
		optLabel(p, title, desc)
		ui.Row().Children(control)
	})
}

// optDangerFor is how long a destructive action waits for its second press.
const optDangerFor = 4 * time.Second

// optDanger is an option that takes something away: set apart under its
// own heading by the caller, its button in the signal color, and done only
// on a second press within optDangerFor, the button asking for it.
func (u *UI) optDanger(p *pal, key, title, desc, label string, run func()) {
	optRow(p, title, desc, func() {
		c := ui.Current()
		armed := ui.NewSignal(false)
		var disarm func()
		ui.OnCleanup(func() {
			if disarm != nil {
				disarm()
			}
		})
		word := func() string {
			if armed.Get() {
				return i18n.T("再按一次确认", "Press again to confirm")
			}
			return label
		}
		press := func() {
			if disarm != nil {
				disarm()
				disarm = nil
			}
			if armed.Peek() {
				armed.Set(false)
				run()
				return
			}
			armed.Set(true)
			disarm = c.After(optDangerFor, func() { armed.Set(false) })
		}
		// Asking for the second press, it is filled with the signal color
		// and its word white: the skin's onAccent is made for its accent.
		fill, black, white := p.signal, style.RGB(0, 0, 0), style.Hex("#ffffff")
		armedFace := style.When(armed.Get, style.Background(fill), style.BorderColor(fill),
			style.Pressed(style.Background(fill.Mix(black, .15)), style.BorderColor(fill.Mix(black, .15))))
		col := func() style.Color {
			if armed.Get() {
				return white
			}
			return p.signal
		}
		b := ui.ButtonBase().Key(key).Label(word)
		size := float32(ctlFont)
		switch {
		case !ui.Untrack(onPhone):
			// The form controls' danger button (ui_controls.go).
			ctlFrame(b, p, ctlDanger, ctlS)
		default: // a phone
			b.Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
				style.MinHeight(phoneTap), style.Padding(0, 16), style.Radius(p.r(radiusCard)), style.BorderWidth(1), style.BorderColor(p.hair))
			size = optSc().value - .5
		}
		b.Style(armedFace).OnClick(press).Children(func() {
			p.wordOf(word).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(col), style.NoWrap(true))
		})
	})
}

// optSwitch is an option that is on or off in the settings: val, a
// binding, as the page is built once and a value given then would be what
// the switch goes back to whatever is saved since; what it does, desc, a
// value or a binding; and set, which changes it. It can't be changed while
// disabled, if given, says so.
func (u *UI) optSwitch[D string | func() string](p *pal, key, title string, desc D, val func() bool, set func(*settings.Settings, bool), disabled ...func() bool) {
	var off func() bool
	if len(disabled) > 0 {
		off = disabled[0]
	}
	u.optToggle(p, key, title, desc, val, off, func(on bool) {
		u.setOpt(func(s *settings.Settings) { set(s, on) })
	})
}

// optToggle is an option that is on or off, as val says, change taking the
// user's new value: a switch at the row's right; on a phone the whole row,
// a finger's size. It can't be changed while off, if given, says so.
func (u *UI) optToggle[D string | func() string](p *pal, key, title string, desc D, val func() bool, off func() bool, change func(bool)) {
	if ui.Untrack(onPhone) && !searching() {
		if off == nil {
			off = func() bool { return false }
		}
		u.phoneSwitch(p, key, title, strOf(desc), val, off, change)
		return
	}
	optRow(p, title, desc, func() {
		on := mirror(val, change)
		sw := onLine(toggle(p, on), p).Key(key).Label(title)
		if off != nil {
			sw.Disabled(off)
		}
	})
}

// optSegment is a choice among a few labels, sel the one chosen, followed,
// set taking the user's: a segmented control, or a menu for more than it
// takes (segFits); a list that opens on a phone (phoneChoice).
func (u *UI) optSegment(p *pal, key, title string, labels []string, sel func() int, set func(int)) {
	if ui.Untrack(onPhone) {
		phoneChoice(p, key, title, labels, sel, set)
		return
	}
	if !segFits(labels) {
		u.optSelect(p, key, title, labels, labels, func() string { return labels[max(0, sel())] }, func(l string) { set(max(0, slices.Index(labels, l))) })
		return
	}
	cur := mirror(sel, set)
	seg := ui.SegmentedBase(cur)
	track := segTrack(seg.Group, p, ctlS).Key(key).Label(title)
	if flat(p) {
		track.Style(style.MarginRight(-ctlSegPad))
	}
	track.Children(func() {
		for i, l := range labels {
			s := seg.Segment()
			word := segItem(s, p, func() bool { return cur.Get() == i })
			s.Children(func() { ctlWord(p, l, p.ink2, 500).Style(word) })
		}
	})
}

// optChoice is a segmented choice among a few values, val the one chosen.
func (u *UI) optChoice(p *pal, key, title string, values []string, val func() string, set func(string)) {
	u.optSegment(p, key, title, values, func() int { return max(0, slices.Index(values, val())) }, func(i int) { set(values[i]) })
}

// optSelect is a drop-down choice among values, shown as labels, val the
// one chosen.
func (u *UI) optSelect(p *pal, key, label string, values, labels []string, val func() string, set func(string)) {
	at := func() int { return max(0, slices.Index(values, val())) }
	if ui.Untrack(onPhone) {
		phoneChoice(p, key, label, labels, at, func(i int) { set(values[i]) })
		return
	}
	cur := mirror(func() string { return labels[at()] }, func(l string) { set(values[max(0, slices.Index(labels, l))]) })
	selectMenu(p, cur, labels, nil).Key(key).Label(label).Style(style.Width(140))
}

// fieldOpts are what a text option may also be: a placeholder while it is
// empty, a password's dots, and off while off says so.
type fieldOpts struct {
	placeholder string
	hint        func() string // a placeholder that follows, in place of placeholder
	password    bool
	off         func() bool
}

// optText is a text option. It shows the saved value, followed, until it
// is edited, and keeps the edit on Enter or when the focus leaves it.
// width 0 fills the row.
func (u *UI) optText(p *pal, key, label string, saved func() string, width float32, commit func(string), opts ...fieldOpts) ui.Element {
	var o fieldOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	f := u.set.field(key)
	in := ui.TextInput(f.text)
	if o.hint != nil {
		in.Placeholder(o.hint)
	} else if o.placeholder != "" {
		in.Placeholder(o.placeholder)
	}
	if o.password {
		in.Password(true)
	}
	// keep keeps the edit, when there is one: as the field is left, or
	// the window closes on it.
	keep := func() {
		f.keep = nil
		if v := f.text.Peek(); strings.TrimSpace(v) != ui.Untrack(saved) {
			commit(v)
		}
	}
	in.OnChange(func() { f.keep = keep })
	in.OnSubmit(keep)
	in.OnFocusLeave(func() {
		keep()
		// What was kept, as saved; or, refused, what was saved before.
		f.text.Set(ui.Untrack(saved))
	})
	// The saved value, while the field is not being edited.
	ui.Watch(saved, func(v, _ string) {
		if !in.Focused() {
			f.text.Set(v)
		}
	})
	e := ctlField(in.Key(key).Label(label), p, ctlM).Style(style.Font("SF Mono, Menlo"))
	if o.off != nil {
		e.Disabled(o.off)
	}
	switch {
	case ui.Untrack(onPhone):
		e.Style(style.Height(phoneTap), style.Padding(0, 12), style.FontSize(phoneTextBody), style.Radius(p.r(radiusCard)))
		// One width for every short field, so their left edges line up
		// down a page; it fits beside the words at 360 wide.
		if width > 0 {
			width = optPhoneFieldW
		}
	}
	if width > 0 {
		e.Style(style.Width(width))
		if flat(p) { // a value at the row's end
			e.Style(style.TextAlign(style.End))
		}
	} else {
		e.Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
	}
	return e
}

// keepEdits keeps the edit of a field, as leaving it would: the window is
// closing, and with it the field.
func (u *UI) keepEdits() {
	u.set.closing = true
	defer func() { u.set.closing = false }()
	for _, f := range u.set.fields {
		if f.keep != nil {
			f.keep()
		}
	}
}

// optPhoneFieldW is a short text or number field's width on a phone.
const optPhoneFieldW = 140

// optNumber is a whole-number option, kept as optText keeps text, with
// its unit after it.
func (u *UI) optNumber(p *pal, key, label string, saved func() int, unit string, commit func(int)) {
	c := ui.Current()
	u.optText(p, key, label, func() string { return strconv.Itoa(saved()) }, 76, func(v string) {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			if !u.set.closing { // no window left to say it in
				showToast(c, label+i18n.T("要是整数", " must be a whole number"))
			}
			return
		}
		if n != ui.Untrack(saved) {
			commit(n)
		}
	})
	if unit != "" {
		ui.Text(unit).Style(style.FontSize(optSc().desc+0.5), style.TextColor(p.mute), style.MinWidth(26))
	}
}

// optList is a list option, saved its entries, followed: they show as
// chips; Enter or a comma adds what was typed, each chip's button takes it
// out. Every change applies.
func (u *UI) optList(p *pal, key, label string, saved func() []string, commit func([]string)) {
	f := u.set.field(key)
	ui.WatchFunc(saved, func(v, _ []string) { f.list.Set(slices.Clone(v)) }, slices.Equal)
	// An edit: its entries made clean, and kept.
	ui.WatchFunc(f.list.Get, func(v, _ []string) {
		var clean []string
		for _, e := range v {
			if e = strings.TrimSpace(e); e != "" {
				if k, v, ok := core.Pair(e); ok {
					e = k + "=" + v // "a = b" as "a=b"
				}
				clean = append(clean, e)
			}
		}
		if !slices.Equal(clean, ui.Untrack(saved)) {
			commit(clean)
		}
		if !slices.Equal(clean, v) {
			f.list.Set(clean)
		}
	}, slices.Equal)
	tf := ui.TokenField(f.list, []string(nil)).Label(label)
	tf.Key(key).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.FontSize(textBody))
	if onPad() {
		tf.Style(style.MinHeight(ctlH(ctlM)), style.Padding(7, space3), style.Align(style.Center), style.FontSize(ctlWordSize()), style.Radius(p.r(ctlR)), controlEdge(p))
		hangs(fieldState(tf.Element, p), p, true, true)
		tf.Placeholder(i18n.T("输入后按回车添加", "Type, then Enter to add"))
	} else if ui.Untrack(onPhone) { // a finger's height, as optText's, and a word on how to add
		tf.Style(style.MinHeight(phoneTap), style.FontSize(phoneTextBody), style.Radius(p.r(radiusCard)))
		tf.Placeholder(i18n.T("输入后按回车添加", "Type, then Enter to add"))
	}
}

// setBusy says whether the action of the button keyed key runs. On the
// main thread.
func (u *UI) setBusy(key string, on bool) {
	u.set.busy.Update(func(m map[string]bool) map[string]bool {
		m = maps.Clone(m)
		if m == nil {
			m = map[string]bool{}
		}
		if on {
			m[key] = true
		} else {
			delete(m, key)
		}
		return m
	})
}

// actionBtn is the button of an action of the app, label, saying so while
// it runs (busy, followed).
func actionBtn(p *pal, label string, busy func() bool) ui.Element {
	return busyButton(p, label, label+"…", ctlPlain, ctlS, busy)
}

// optAction is a button running an action of the app, which says when it
// is done.
func (u *UI) optAction(p *pal, key, label, done string, run func() error) {
	busy := func() bool { return u.set.busy.Get()[key] }
	actionBtn(p, label, busy).Key(key).OnClick(func() {
		if u.app == nil || u.set.busy.Peek()[key] {
			return
		}
		u.setBusy(key, true)
		go func() {
			err := run()
			u.settingsUpdate(func() {
				u.setBusy(key, false)
				if err != nil {
					u.setToast(err.Error())
				} else {
					u.setToast(done)
				}
			})
		}()
	})
}

// settingsPage is the settings as a page of the main window, on an
// Android tablet or a phone turned wide, where they have no window of
// their own: the settings window's sidebar of sections and its pane, as
// a list and its detail, which a wide screen has room for side by side.
func (u *UI) settingsPage(p *pal) {
	u.showSetToasts()
	u.settingsPane(p, true)
}
