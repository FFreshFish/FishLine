package main

import (
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/uwploop"
)

type settingsUI struct {
	// win is the open settings window, nil when closed. Set and cleared on
	// the main thread, read from the goroutines that redraw it.
	win atomic.Pointer[mygo.Window]
	// fields are the text and list options' edits, by the option's key.
	fields map[string]*optField
	// closing: the window is closing, and the edits it held are being kept.
	closing bool
	// toasts are what the settings window says next, as it comes.
	toasts *ui.Signal[[]string]
	// section is the page the sidebar has chosen.
	section *ui.Signal[string]
	// winSec: at a phone's width, the page the window shows over its list,
	// "" the list (ui_phone_settings.go).
	winSec *ui.Signal[string]
	// query is the sidebar's search; while it holds words the pane shows
	// the options of every section that match them, in place of section.
	query *ui.Signal[string]
	pane  ui.Element // the section shown, for a remote to go into
	// find is the search field, while it shows.
	find ui.Element
	// lit is what a jump from the search lights up on its page, taken by
	// the page as it is made.
	lit *optLight
	// scrolls are where each page was scrolled, by its key: they keep it
	// as the window's tree is made anew (another skin, a theme color).
	scrolls map[string]*ui.ScrollState
	// uwp is how many of Windows' packaged apps may reach the proxy, nil
	// until read; uwpReading while it is (ui_uwp.go).
	uwp        *ui.Signal[*uwploop.Status]
	uwpReading bool
	// rec is the global shortcut being recorded (ui_hotkey.go).
	rec hotkeyRec
	// busy lists the actions running, by their button's key.
	busy *ui.Signal[map[string]bool]
	// outside counts the changes to what the settings show that no signal
	// holds, as the agents' log or the tailnet's state (settingsRedraw).
	outside *ui.Signal[int]
	// tn is the Tailscale page's own state (ui_tailnet.go).
	tn tailnetUI
	// rule is the form of a rule of 请求处理 (ui_process.go).
	rule ruleForm
	// opened counts the times a test's UI, which has no app and so no
	// windows, was asked to open the window.
	opened int
}

func newSettingsUI() settingsUI {
	first := ""
	if len(settingsSections) > 0 {
		first = settingsSections[0].id
	}
	return settingsUI{
		toasts:  ui.NewSignalFunc([]string(nil), nil),
		section: ui.NewSignal(first),
		winSec:  ui.NewSignal(""),
		query:   ui.NewSignal(""),
		uwp:     ui.NewSignal[*uwploop.Status](nil),
		rec:     hotkeyRec{on: ui.NewSignal(false), hint: ui.NewSignal("")},
		busy:    ui.NewSignalFunc(map[string]bool(nil), maps.Equal),
		outside: ui.NewSignal(0),
		rule:    newRuleForm(),
		tn:      tailnetUI{busy: ui.NewSignal(false), copy: ui.NewSignal(""), logOpen: ui.NewSignal(false), confirm: ui.NewSignal(false)},
	}
}

// openSettings brings up the settings window, opening it the first time.
// On the main thread.
func (u *UI) openSettings() {
	// A phone's system: settings are a tab of the one window
	// (ui_phone_settings.go), not a window of their own; only the first
	// run, with no tabs yet, opens it.
	if onMobile && !u.setup.on.Peek() {
		u.page.Set("settings")
		return
	}
	if w := u.set.win.Load(); w != nil {
		w.Show()
		w.Focus()
		return
	}
	if u.app == nil {
		u.set.opened++
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: i18n.T("设置", "Settings"), Width: 760, Height: 660, MinWidth: 680, MinHeight: 440,
		TitleBarStyle: mygo.TitleBarHidden, StateKey: "settings",
		TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
		TitleBarHeight:       50, // as the main window: the controls fill the bar on Windows and Linux
		BackgroundColor:      "light-dark(#f6f4ef, #171615)",
		DisableMinimize:      true, DisableFullScreen: true,
		Content: ui.View(u.settingsView),
	})
	u.set.win.Store(w)
	// Another client may have taken clash:// while the window was away.
	w.OnFocus(func() { go u.app.readClashLinks() })
	w.OnClosed(func() {
		u.set.win.CompareAndSwap(w, nil)
		if !u.app.isQuitting() {
			u.keepEdits() // closing the window is done with the field too
		}
		u.set.fields = nil
		u.endHotkeyRec()
		u.app.syncDock()
	})
	u.app.syncDock()
	w.Focus()
	mygo.App.Focus()
}

// settingsRedraw tells the settings that what they show of the app outside
// the snapshot has changed: the options reading it (settingsOutside) read
// it again. Safe from any goroutine.
func (u *UI) settingsRedraw() {
	u.settingsUpdate(func() { u.set.outside.Update(func(n int) int { return n + 1 }) })
}

// settingsOutside follows settingsRedraw, in a binding that reads what the
// app keeps outside the snapshot.
func (u *UI) settingsOutside() { u.set.outside.Get() }

// settingsUpdate runs fn on the main thread, in the settings window or
// else the main one.
func (u *UI) settingsUpdate(fn func()) {
	if w := u.set.win.Load(); w != nil {
		w.Update(fn)
	} else if u.win != nil {
		u.win.Update(fn)
	}
}

func (u *UI) settingsToast(msg string) {
	u.settingsUpdate(func() { u.setToast(msg) })
}

// setToast adds msg to what the settings say. On the main thread.
func (u *UI) setToast(msg string) {
	u.set.toasts.Update(func(m []string) []string { return append(slices.Clone(m), msg) })
}

// showSetToasts shows the settings' toasts in the window being made, as
// they come.
func (u *UI) showSetToasts() {
	c := ui.Current()
	ui.Watch(func() int { return len(u.set.toasts.Get()) }, func(n, _ int) {
		if n == 0 {
			return
		}
		for _, m := range u.set.toasts.Peek() {
			showToast(c, m)
		}
		u.set.toasts.Set(nil)
	})
}

// optField is a text or list option's edit: what is typed, and how to
// keep it should the window close (or a TV's panel go) before the field is
// left.
type optField struct {
	text *ui.Signal[string]
	list *ui.Signal[[]string]
	keep func()
	// init: the field has been given its first value (webdavRows).
	init bool
}

// texts is what the text fields hold, by their keys, for work done off
// the main thread. On the main thread.
func (s *settingsUI) texts() map[string]string {
	m := make(map[string]string, len(s.fields))
	for k, f := range s.fields {
		m[k] = f.text.Peek()
	}
	return m
}

func (s *settingsUI) field(key string) *optField {
	if s.fields == nil {
		s.fields = map[string]*optField{}
	}
	f := s.fields[key]
	if f == nil {
		f = &optField{text: ui.NewSignal(""), list: ui.NewSignalFunc([]string(nil), slices.Equal)}
		s.fields[key] = f
	}
	return f
}

// setOpt changes an option: at once on the page, and in the app. When the
// app is done the page shows the settings as saved, kept or not.
func (u *UI) setOpt(fn func(*settings.Settings)) { u.setOptThen(fn, nil) }

// setOptThen is setOpt, and then, off the main thread and once the change
// is saved and applied, after. As changeRouting, but what goes wrong is
// said in the settings.
func (u *UI) setOptThen(fn func(*settings.Settings), after func()) {
	next := u.shownSettings().Clone()
	fn(&next)
	u.over.Set(&next)
	u.overSeq++
	if u.app == nil { // a test's UI, with no app behind it
		return
	}
	seq := u.overSeq
	go func() {
		err := u.app.updateSettings(fn)
		if err == nil && after != nil {
			after()
		}
		saved := u.app.settings.Get()
		u.settingsUpdate(func() {
			u.snap.Update(func(s *Snapshot) { s.Settings = saved })
			if u.overSeq == seq {
				u.over.Set(nil)
			}
			if err != nil {
				u.setToast(err.Error())
			}
		})
	}()
}

// mirror is a signal holding what get says, for a control the user
// changes: a value of the user's that get does not say goes to set, and
// what get says next comes back to it, the value saved or the one the app
// kept when it refused the change. It follows get each time that is
// worked out again, not only when it changes (appSwitch's): refused, get
// says what it said before.
func mirror[T comparable](get func() T, set func(T)) *ui.Signal[T] {
	s := ui.NewSignal(ui.Untrack(get))
	ui.WatchFunc(get, func(v, _ T) { s.Set(v) }, nil)
	ui.Watch(s.Get, func(v, _ T) {
		if v != ui.Untrack(get) {
			set(v)
		}
	})
	return s
}

// strOf is s, a value or a binding, as a function.
func strOf[S string | func() string](s S) func() string {
	if f, ok := any(s).(func() string); ok {
		return f
	}
	v := any(s).(string)
	return func() string { return v }
}

// gear is the settings icon (Lucide's, ISC licence).
var gear = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/></svg>`))

// settingsButton is the title bar's last control: a gear and its name. It
// opens the settings window. On a TV, which has no keys for its shortcut,
// it takes the remote's focus as the TV's other controls do (tvFocusRoom).
func (u *UI) settingsButton(p *pal) ui.Element {
	b := ui.ButtonBase().Key("settings")
	col := ctlFrame(b, p, ctlQuiet, ctlS)
	word := ctlQuietWord(p)
	if tvMode() {
		tvFocusRoom(b, p)
	} else {
		b.Tooltip(i18n.T("设置", "Settings") + " " + shortcutLabel(","))
	}
	b.Style(style.Gap(5))
	return b.OnClick(u.openSettings).Children(func() {
		ui.Icon(gear).Style(style.Width(ctlIcon), style.Height(ctlIcon), style.TextColor(col), word)
		p.word(i18n.T("设置", "Settings")).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(col), word)
	})
}

// ---- The window ----

// setLook is what a window's tree is made from: the look, and the
// language, which its words are written in as they are made.
type setLook struct {
	look
	lang  string
	large bool
}

// setLookIn is the look of the window whose theme is theme, followed. It
// reads theme, not ui.Current: the snapshot may change from another
// window's update, or from none (look's).
func (u *UI) setLookIn(theme func() *ui.Theme) setLook {
	s := u.shownSettings()
	return setLook{look{s.Skin, s.Accent, s.SkinStill, theme().Dark}, s.Language, (!onMobile || tvMode()) && s.LargeText}
}

func (u *UI) settingsView() {
	c := ui.Current()
	if useSkinMenus() {
		c.SetMenuPresentation(ui.PopoverMenus)
	}
	u.showSetToasts()
	u.settingsKeys()
	ui.DynamicOn(func() setLook { return u.setLookIn(c.Theme) }, func(lk setLook) {
		lk.use()
		settingsTheme(lk.large)
		p := windowPal(palette())
		c.Root().Style(style.CaretColor(p.ink))
		ui.DynamicOn(onPhone, func(phone bool) {
			if phone {
				u.phoneSettingsWindow(p)
				return
			}
			u.settingsPane(p, false)
		})
	})
}

// settingsKeys are the settings window's keys: ⌘W closes it, ⌘F goes to
// the search, while no shortcut is being recorded, whose keys they would
// be; Escape clears a search, then (on a phone's width) goes back to the
// list, then closes the window as ⌘W does. Not in a text field, whose edit
// is kept only as the focus leaves it; the search field, focused, clears
// itself on Escape.
func (u *UI) settingsKeys() {
	c := ui.Current()
	ui.Show(func() bool { return !u.set.rec.on.Get() }, func() {
		ui.Shortcut(ui.Cmd, ui.KeyW, func() { u.closeWin(&u.set.win) })
		ui.Shortcut(ui.Cmd, ui.KeyF, func() {
			if u.set.find.Valid() {
				u.set.find.Focus()
			}
		})
	})
	escAway(func() {
		// A TV's window opens with the focus on the search field, which
		// takes no Back while it is empty: Android's own back would then
		// put the whole app away, with the settings still open in it.
		onEmptyFind := tvMode() && u.set.query.Peek() == "" && u.set.find.Valid() && u.set.find.Focused()
		switch {
		case u.set.rec.on.Peek(): // as the recording takes it
			u.endHotkeyRec()
		case c.FocusTakesText() && !onEmptyFind:
		case u.set.query.Peek() != "":
			u.set.query.Set("")
		case u.set.winSec.Peek() != "" && ui.Untrack(onPhone): // a phone's back: to the list first
			u.set.winSec.Set("")
		default:
			u.closeWin(&u.set.win)
		}
	})
}

// settingsTheme is applyTheme for the settings: it rings what has the
// keyboard focus in the ink, a little out from its edge. The theme's ring
// is the accent, which a switch that is on is filled with, and there the
// ring would vanish.
func settingsTheme(large bool) {
	k := skinByID(themeSkin)
	var ts [2]*ui.Theme
	for i, p := range []*pal{k.pal(false), k.pal(true)} {
		if p.accentOf != themeAccent {
			p.setAccent(themeAccent)
		}
		t := themeOf(p, large)
		t.Focus, t.FocusRingWidth, t.FocusRingOffset = p.ink.Alpha(.75), 2, 2
		ts[i] = t
	}
	ui.Current().SetThemes(ts[0], ts[1])
}

// settingsPane is the sections' sidebar and the chosen one's options: the
// settings window, or (page) the main window's 设置 page, on an Android
// tablet or a phone turned wide, where they have no window of their own.
func (u *UI) settingsPane(p *pal, page bool) {
	padX := func() float32 {
		if flat(p) || settingsNarrow() && (!page || onPad()) {
			return padGutter
		}
		return 26
	}
	titleSize := float32(textSection)
	if onPad() {
		titleSize = textPage
	}
	row := ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch))
	if page {
		row.Key("settings-page").Style(style.BorderColor(p.hair2), ruleT(p))
	} else {
		row.Style(style.Background(p.paper))
	}
	row.Children(func() {
		u.settingsSidebar(p, page)
		pane := remoteRegion(ui.Column(), ui.FocusRegion{Direct: true, Flow: true}).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
		u.set.pane = pane
		pane.Children(func() {
			// The pane's title; in the window, in the title bar, which it
			// drags by.
			head := ui.Row().Style(style.NoShrink(true), style.Gap(12), style.Align(style.Center), style.PaddingLeft(padX))
			if page {
				head.Style(style.Height(56), style.PaddingRight(padX))
				if onPad() { // in line with the words in the cards
					head.Style(style.PaddingLeft(func() float32 { return padX() + optCardX }))
				}
			} else {
				c := ui.Current()
				head.Style(style.Height(titleBarHeight), style.PaddingRight(func() float32 { return c.TitleBar().Get().Right + padX() })).DragWindow()
			}
			head.Children(func() {
				disp(ui.Text(func() string {
					if u.searchingNow() {
						return i18n.T("搜索", "Search")
					}
					return u.settingsSection().name()
				}), p).Style(style.FontSize(titleSize), style.FontWeight(600), style.TextColor(p.ink), style.Grow(1))
				if !page {
					ui.Show(func() bool { return u.settingsSection().id == "nearby" && !u.searchingNow() }, func() { u.nearbyNetChip(p) })
				}
				ui.Show(func() bool { return u.pending("settings") }, func() {
					shimmer(ui.Text(i18n.T("正在应用…", "Applying…")).Style(style.FontSize(textMeta), style.FontWeight(500), style.TextColor(p.mute)), true, p)
				})
			})
			u.settingsBody(p, page, padX)
		})
		if !page {
			skinDeco(p, "settings")
		}
	})
}

// searchKey is the search's words, as the pane is made from them: a space
// more or a letter's case makes the same results.
func (u *UI) searchKey() string { return strings.Join(searchWords(u.set.query.Get()), " ") }

// searchingNow says whether the pane shows search results, followed.
func (u *UI) searchingNow() bool { return u.searchKey() != "" }

// settingsBody is the pane's scrolling options: the chosen section's, or
// the search's results. Each section switch glides in smoothly like Home's
// board cards without jumping the scroll area.
func (u *UI) settingsBody(p *pal, page bool, padX func() float32) {
	type at struct{ sec, words string }
	ui.Box().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		ui.DynamicOn(func() at { return at{u.settingsSection().id, u.searchKey()} }, func(k at) {
			scroll := k.sec
			if k.words != "" {
				scroll = "search"
			}
			if page {
				scroll = "set:" + scroll
			}
			ui.ScrollView().Key(scroll).TrackScroll(u.set.scrollOf(scroll)).
				Style(
					style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.PaddingTop(0), style.PaddingBottom(24),
					style.PaddingLeft(padX), style.PaddingRight(padX),
					settingsBodyMotion(),
				).Children(func() {
				s := ui.Untrack(u.shownSettings)
				if k.words != "" {
					u.searchResults(p, strings.Fields(k.words))
					return
				}
				sec := sectionByID(k.sec)
				optLit = u.set.lighting(sec.id)
				defer func() { optLit = nil }()
				ui.Column().Children(func() { sec.body(u, p, s) })
			})
		})
	})
}

// scrollOf is where the page keyed key was scrolled.
func (s *settingsUI) scrollOf(key string) *ui.ScrollState {
	if s.scrolls == nil {
		s.scrolls = map[string]*ui.ScrollState{}
	}
	st := s.scrolls[key]
	if st == nil {
		st = ui.NewScrollState()
		s.scrolls[key] = st
	}
	return st
}

// settingsSection is a page of the settings window, as the sidebar lists it.
// Its body makes its options: s is the settings as the page is made, for
// what stays as long as the page does (the skin, the theme color, whose
// change makes the window anew); what changes is read in bindings, from
// u.shownSettings.
type settingsSection struct {
	id, zh, en string
	icon       *ui.SVG
	body       func(u *UI, p *pal, s settings.Settings)
}

func (sec settingsSection) name() string { return i18n.T(sec.zh, sec.en) }

// settingsSections is filled in init: its bodies reach the window that
// lists it, which a variable's initializer may not.
var settingsSections []settingsSection

func init() {
	all := []settingsSection{
		{"general", "通用", "General", icon(`<path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0"/><circle cx="16" cy="6" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="18" cy="18" r="2"/>`), (*UI).generalSection},
		{"look", "外观", "Appearance", icon(`<path d="M12 3a9 9 0 1 0 0 18c1.1 0 2-.9 2-2 0-.5-.2-1-.5-1.3-.3-.4-.5-.8-.5-1.3 0-1.1.9-2 2-2h2.4A4.6 4.6 0 0 0 21 9.8C21 6 17 3 12 3z"/><circle cx="7.5" cy="11" r="1.2"/><circle cx="10.5" cy="7" r="1.2"/><circle cx="15.5" cy="7.5" r="1.2"/>`), (*UI).lookSection},
		{"inbound", "入站", "Inbound", icon(`<path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`), (*UI).inboundSection},
		{"core", "内核", "Core", icon(`<rect x="5" y="5" width="14" height="14" rx="2"/><rect x="9" y="9" width="6" height="6" rx="1"/><path d="M9 2v3M15 2v3M9 19v3M15 19v3M2 9h3M2 15h3M19 9h3M19 15h3"/>`), (*UI).coreSection},
		{"dns", "DNS", "DNS", icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a14 14 0 0 1 0 18a14 14 0 0 1 0-18z"/>`), (*UI).dnsSection},
		{"sniffer", "嗅探", "Sniffing", icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/><path d="M8 11h6"/>`), (*UI).snifferSection},
		{"tun", "TUN", "TUN", icon(`<path d="M12 3 3 8l9 5 9-5-9-5z"/><path d="m3 13 9 5 9-5"/>`), (*UI).tunSection},
		{"devnet", "开发者网络", "Developer networks", icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3"/><path d="M13 15h4"/>`), (*UI).devnetSection},
		{"process", "请求处理", "Requests", processIcon, (*UI).processSection},
		{"geo", "GeoData", "GeoData", icon(`<circle cx="12" cy="12" r="9"/><path d="M3.6 9h16.8M3.6 15h16.8"/><path d="M12 3c2.5 2.7 3.8 5.7 3.8 9s-1.3 6.3-3.8 9c-2.5-2.7-3.8-5.7-3.8-9S9.5 5.7 12 3z"/>`), (*UI).geoSection},
		{"controller", "外部控制", "Controller", icon(`<rect x="3" y="4" width="18" height="14" rx="2"/><path d="M7 9l3 3-3 3M12 15h5"/>`), (*UI).controllerSection},
		{"mcp", "MCP", "MCP", icon(`<path d="M12 8V4H8"/><rect x="4" y="8" width="16" height="12" rx="2"/><path d="M2 14h2M20 14h2M9 13v2M15 13v2"/>`), (*UI).mcpSection},
		{"nearby", "附近的 FishLine", "Nearby", icon(`<circle cx="12" cy="12" r="2"/><path d="M7.8 7.8a6 6 0 0 0 0 8.4M16.2 7.8a6 6 0 0 1 0 8.4M4.9 4.9a10 10 0 0 0 0 14.2M19.1 4.9a10 10 0 0 1 0 14.2"/>`), (*UI).nearbySection},
		{"backup", "备份与恢复", "Backup & restore", icon(`<path d="M7 18a4 4 0 0 1 0-8 5.5 5.5 0 0 1 10.6-1.5A4 4 0 0 1 18 18"/><path d="M12 19v-6"/><path d="m9 15 3-3 3 3"/>`), (*UI).backupSection},
		{"about", "关于", "About", icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>`), (*UI).aboutSection},
		{"disclaimer", "免责声明", "Disclaimer", icon(`<path d="M12 3 4 6.5v5.2c0 4.6 3.4 8.7 8 9.8 4.6-1.1 8-5.2 8-9.8V6.5L12 3z"/><path d="M12 8.5v4.5"/><path d="M12 16h.01"/>`), (*UI).disclaimerSection},
	}
	// The sections in the groups' order (settingsGroups): every one is
	// listed by a group, so none drops out of the window.
	for _, g := range settingsGroups {
		for _, id := range g.ids {
			if i := slices.IndexFunc(all, func(sec settingsSection) bool { return sec.id == id }); i >= 0 {
				settingsSections = append(settingsSections, all[i])
				all = slices.Delete(all, i, i+1)
			}
		}
	}
	settingsSections = append(settingsSections, all...) // a section a group forgot still shows, last
	settingsSections = platformSections(settingsSections, onMobile, onIOS)
}

// platformSections are secs without those the system has no use for: on a
// phone's, MCP, as no MCP server runs there (app_mcp.go), nor any agent to
// use one; on iOS, 入站 too, the core's ports and who may use them, of
// which the tunnel has none (corePorts); 请求处理 where there is none
// (processHere).
func platformSections(secs []settingsSection, mobile, ios bool) []settingsSection {
	return slices.DeleteFunc(slices.Clone(secs), func(sec settingsSection) bool {
		return mobile && sec.id == "mcp" || ios && sec.id == "inbound" || (mobile && !ios || appleTV) && sec.id == "process"
	})
}

// settingsGroups order the sections and gather them under a few names, in
// the desktop's sidebar, the phone's list and the TV's: what most people
// change first, then what joins FishLine to other devices and keeps its data,
// then the core's own options, which a default suits; 关于, with what
// resets, last. The TV's 手机 (ui_tv.go) goes first where it is added.
var settingsGroups = []struct {
	zh, en string
	ids    []string
}{
	{"常用", "Common", []string{"phone", "general", "look", "tun", "inbound", "dns"}},
	{"设备与数据", "Devices & data", []string{"nearby", "devnet", "tailnet", "backup"}}, // tailnet: Android's alone (ui_tailnet.go)
	{"高级", "Advanced", []string{"process", "core", "sniffer", "geo", "controller", "mcp"}},
	{"", "", []string{"about", "disclaimer"}},
}

// groupSections are the sections of group g there are on this platform.
func groupSections(ids []string) []settingsSection {
	var out []settingsSection
	for _, id := range ids {
		if sec := sectionByID(id); sec.id != "" {
			out = append(out, sec)
		}
	}
	return out
}

// settingsSection is the page chosen in the sidebar, the first while none
// is. Read in a binding, it follows the choice.
func (u *UI) settingsSection() settingsSection {
	if sec := sectionByID(u.set.section.Get()); sec.id != "" {
		return sec
	}
	return settingsSections[0]
}

func coreStateWord(state string) string {
	switch state {
	case "running":
		return i18n.T("运行中", "Running")
	case "starting":
		return i18n.T("正在启动", "Starting")
	case "stopped":
		return i18n.T("未运行", "Stopped")
	case "error":
		return i18n.T("出错", "Error")
	}
	return ""
}

// sideItem is a sidebar's item. The toolkit draws every icon in the theme
// color, and the chosen row too while the sidebar has the focus; here the
// icon is painted gray in the room left for it, and the chosen row is as
// any side list's (sideRowOn), its icon in ink, focus or not. In a skin
// with a terminal's manners it is filled with the theme color, or in a box
// of brackets where the skin has those. on follows whether it is the one chosen.
func sideItem(p *pal, id string, icon *ui.SVG, label string, on func() bool) ui.Element {
	e := ui.SidebarItem(id, nil, label).Key(id).Style(style.Padding(6, 8, 6, 32))
	size, left := float32(16), float32(8)
	if onPad() { // a finger's row, its words the options' values'
		size = 20
		e.Style(style.Height(ctlTouch), style.Padding(0, 8, 0, 8+size+space2), style.FontSize(optPad.value))
		if flat(p) {
			left = 14
			e.Style(style.Height(48), style.PaddingLeft(left+size+space3), style.Radius(p.r(sideRowR(p))))
		}
	}
	col := func() style.Color {
		switch {
		case on() && p.brackets():
			return p.accentLine
		case on() && p.console:
			return p.onAccent
		case on():
			return p.ink
		}
		return p.mute
	}
	switch fill := p.ink.Alpha(.06); {
	case !p.console:
		e.Style(style.Hover(style.Background(p.hover)),
			style.When(on, style.Background(fill), style.TextColor(p.ink), style.FontWeight(500), style.Hover(style.Background(fill))),
			colorsFade())
	case p.brackets():
		e.Style(style.When(on, style.Background(style.Transparent), style.TextColor(p.accentLine)), colorsFade())
	default:
		e.Style(style.When(on, style.Background(p.accent), style.TextColor(p.onAccent)), colorsFade())
	}
	repaintOn(e, on)
	e.Draw(func(pt *ui.Painter, r ui.Rect) {
		if ui.Untrack(on) && p.brackets() {
			if p.draws("picked") {
				drawFace(pt, r, p, "picked", true, "")
			} else {
				bracketBox(pt, r, p.accentLine, false)
			}
		}
		pt.Icon(icon, ui.Rect{X: r.X + left, Y: r.Y + (r.H-size)/2, W: size, H: size}, ui.Untrack(col))
	})
	return e
}

// settingsNarrow is a window too narrow for the section list and the
// options at their full widths, as a tablet held upright (640 wide, with
// the rail): the list and the margins give the options room for two skin
// cards a row and words beside their controls. Followed in a binding.
func settingsNarrow() bool {
	w := ui.Current().Size().Get().Width
	return w > 0 && w < 720
}

// settingsSidebar lists the sections, under the window's controls (none on
// a page of the main window), with the core's version and state at its
// foot.
func (u *UI) settingsSidebar(p *pal, page bool) {
	w := float32(196)
	if flat(p) {
		w = 248 // a card, and the room before it
	}
	if p.mono() {
		w = 220 // "Developer networks" in a monospace
	}
	ground, narrow, side, end := p.paper2, float32(12), float32(10), float32(10)
	foot := float32(18)
	if flat(p) {
		ground, narrow, side, end = p.paper, 48, padGutter, 0
		foot = padGutter + sideInset + 14
	}
	remoteRegion(ui.Column(), ui.FocusRegion{Direct: true, Flow: true}).Style(style.Width(func() float32 {
		if settingsNarrow() {
			return w - narrow // a tablet held upright: the options get the room
		}
		return w
	}), style.NoShrink(true), style.Background(ground), style.BorderColor(p.hair2), ruleR(p)).Children(func() {
		if page {
			ui.Box().Style(style.Height(12), style.NoShrink(true))
		} else {
			ui.Row().Style(style.Height(titleBarHeight), style.NoShrink(true)).DragWindow()
		}
		ui.Row().Style(style.NoShrink(true), style.Padding(0, end, side, side)).Children(func() {
			box := ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Center))
			if flat(p) { // the pill, whose round end the glass stands clear of
				onGround(box, p).Style(style.PaddingLeft(space2), style.PaddingRight(space2))
			}
			box.Children(func() {
				find := ui.SearchField(u.set.query).
					Placeholder(i18n.T("搜索设置", "Search settings")).Ref(&u.set.find).Key("find").
					Label(i18n.T("搜索设置", "Search settings")).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
				if !remoteUI() { // no keys to press on a remote
					find.Tooltip(i18n.T("搜索设置", "Search settings") + " " + shortcutLabel("F"))
				}
				if onPad() {
					find.Style(style.Height(ctlH(ctlM)), style.FontSize(ctlWordSize()), style.Radius(p.r(ctlR)), controlEdge(p))
					if !flat(p) {
						fieldState(find, p)
					}
				}
			})
		})
		// While searching no page is chosen, so a click on any goes to it
		// and ends the search.
		sel := ui.NewSignal("")
		ui.Watch(func() string {
			if u.searchingNow() {
				return ""
			}
			return u.settingsSection().id
		}, func(v, _ string) { sel.Set(v) })
		ui.Watch(sel.Get, func(v, _ string) {
			if v == "" || (v == u.set.section.Peek() && u.set.query.Peek() == "") {
				return
			}
			if u.set.query.Peek() != "" {
				u.searchJump(v, "")
			} else {
				u.set.section.Set(v)
				u.set.lit = nil
			}
		})
		ui.Sidebar(sel, func() {
			item := func(sec settingsSection) {
				b := sideItem(p, sec.id, sec.icon, sec.name(), func() bool { return sel.Get() == sec.id })
				remoteFollows(b, func() bool { return sel.Get() == sec.id }, func() { sel.Set(sec.id) })
				if remoteUI() {
					b.OnClick(func() {
						sel.Set(sec.id)
						ui.Current().EnterFocusRegion(u.set.pane)
					})
				}
			}
			// The sections under their groups' names (settingsGroups);
			// 关于, in a group of its own, after a gap.
			for gi, g := range settingsGroups {
				secs := groupSections(g.ids)
				if len(secs) == 0 {
					continue
				}
				if flat(p) { // a card to a group, which needs no name
					padCard(ui.Column().Key(gi).Style(style.NoShrink(true), style.Gap(2), style.Padding(sideInset), style.Margin(0, 0, padGutter, 0)), p).Children(func() {
						for _, sec := range secs {
							item(sec)
						}
					})
					continue
				}
				if g.zh == "" {
					ui.Box().Key(gi).Style(style.Height(10))
					for _, sec := range secs {
						item(sec)
					}
					continue
				}
				ui.SidebarSection(i18n.T(g.zh, g.en), nil, func() {
					for _, sec := range secs {
						item(sec)
					}
				}).Key(gi)
			}
		}).Key("nav").
			Style(style.Grow(1), style.Padding(0, end, 0, side), style.Background(ground)).Label(i18n.T("设置", "Settings"))
		ui.Row().Style(style.Gap(7), style.Padding(12, 18, 16, foot), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(p.r(radiusPill)), style.NoShrink(true), style.Background(func() style.Color {
				switch u.snap.Get().Core.State {
				case "running":
					return p.good
				case "error":
					return p.signal
				case "starting":
					return p.warn
				}
				return p.faint
			}))
			ver := func() string {
				if v := u.snap.Get().Core.Version; v != "" {
					return "mihomo " + v
				}
				return "mihomo"
			}
			// MinWidth(0): a line that doesn't wrap is otherwise as wide as
			// its words, and a long version runs into the pane.
			ui.Text(ver).Style(style.FontSize(textMeta), style.TextColor(p.mute), style.NoWrap(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Tooltip(ver)
		})
	})
}

// ---- Search ----

// optFinder is the settings search as the results are made: the words
// typed, and the section being made, whose title goes before its first
// option that matches.
type optFinder struct {
	words []string
	sec   string
	head  func()
	jump  func(title string)
	hits  int
	// turns are what optShow showed or left out by, as the results were
	// made: one of them changing makes the results anew.
	turns []*ui.Memo[bool]
}

// optFind is the search whose results are being made; nil while a section
// is made whole. Set and read on the main thread, as the results are made
// (optScope keeps it for what they make later).
var optFind *optFinder

func searchWords(q string) []string { return strings.Fields(strings.ToLower(q)) }

// searching tells whether search results are being made, which leave out
// what isn't an option: a section's note, its headings, its other parts.
func searching() bool { return optFind != nil }

// optMatch tells whether an option, by its name and what it does, is
// made: always, outside a search; in one, when each word typed is in them
// or in its section's name. The first in a section makes its title.
func optMatch(texts ...string) bool {
	f := optFind
	if f == nil {
		return true
	}
	hay := strings.ToLower(f.sec + "\n" + strings.Join(texts, "\n"))
	for _, w := range f.words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	if h := f.head; h != nil {
		f.head = nil
		h()
	}
	f.hits++
	return true
}

// searchResults makes every section's options that match words, under
// their sections' titles.
//
// A section's title is made by its first option that matches, and the
// word that nothing matches by there being none: both are known only as
// the options are made, one after another. So an option shown only while
// another holds (optShow) is here made or left out as that holds now, and
// all the results are made anew when it turns: made later, on its own, it
// had the last section's title and name, or none.
func (u *UI) searchResults(p *pal, words []string) {
	phone := ui.Untrack(onPhone)
	ui.Dynamic(func() {
		f := &optFinder{words: words}
		s := ui.Untrack(u.shownSettings)
		optFind = f
		defer func() { optFind = nil }()
		for _, sec := range settingsSections {
			f.sec, f.head = sec.name(), func() { u.searchHead(p, sec) }
			f.jump = func(title string) { u.searchJump(sec.id, title) }
			if phone { // a phone has no sidebar: the section is a page pushed
				f.jump = func(title string) {
					u.searchJump(sec.id, title)
					u.phoneShowSection(sec.id)
				}
			}
			ui.Column().Key(sec.id).Children(func() { sec.body(u, p, s) })
		}
		if f.hits == 0 {
			ui.Text(i18n.T("没有相符的设置", "No settings match")).Style(style.FontSize(textBody), style.TextColor(p.mute), style.Padding(48, 0), style.AlignSelf(style.Center))
		}
		for _, m := range f.turns { // followed here, not where the options are made
			m.Get()
		}
	})
}

// searchHead is a section's title among the search results; a click opens
// the section and ends the search.
func (u *UI) searchHead(p *pal, sec settingsSection) {
	ui.Row().Style(style.Padding(16, 0, 0, 0)).Children(func() {
		b := ui.ButtonBase().Key("head").Group().Style(style.Padding(3, 7, 3, 5), style.Radius(p.r(radiusInner))).Label(sec.name()).
			Tooltip(i18n.T("打开这一页", "Open this page"))
		word := style.Of(style.TextColor(p.mute))
		b.OnClick(func() {
			u.searchJump(sec.id, "")
			if ui.Untrack(onPhone) {
				u.phoneShowSection(sec.id)
			}
		}).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Icon(sec.icon).Style(style.Width(13), style.Height(13), word)
				ui.Text(sec.name()).Style(style.FontSize(textMeta), style.FontWeight(600), word)
			})
		})
	})
}

// optLight is what a jump from the search lights up on the section it
// opens: the one option it named, or else every option the search's words
// match there. Its titles flash, and the page scrolls to the first.
type optLight struct {
	sec    string
	words  []string
	title  string
	at     time.Time
	scroll bool // still to scroll to the first
}

// optLit is the light of the section being made, nil when none; as
// optFind, set and read on the main thread as the section is made.
var optLit *optLight

// litFor is how long a jump's flash lasts.
const litFor = 1900 * time.Millisecond

// litFrames is the flash: on, a blink, on, and fading.
var litFrames = []ui.Keyframe{
	{At: 0, Value: 0},
	{At: 120 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	{At: 420 * time.Millisecond, Value: 1},
	{At: 600 * time.Millisecond, Value: .15, Ease: ui.EaseInOut},
	{At: 780 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
	{At: 1200 * time.Millisecond, Value: 1},
	{At: litFor, Value: 0, Ease: ui.EaseInOut},
}

// searchJump ends the search on section sec, lighting the option titled
// title there, or with none every option the search matched in it. In a
// handler.
func (u *UI) searchJump(sec, title string) {
	u.set.lit = &optLight{sec: sec, words: searchWords(u.set.query.Peek()), title: title, at: time.Now(), scroll: true}
	u.set.section.Set(sec)
	u.set.query.Set("")
}

// lighting is the light for section sec as it is made: the last jump's,
// once, while it is new.
func (s *settingsUI) lighting(sec string) *optLight {
	l := s.lit
	s.lit = nil
	if l == nil || l.sec != sec || time.Since(l.at) > litFor+100*time.Millisecond {
		return nil
	}
	if lightTrace != nil {
		lightTrace(l)
	}
	return l
}

// lightTrace, if set, sees the light a section is made with.
var lightTrace func(l *optLight)

// lights tells whether an option, by its title and what it does, is lit.
// Without a title named, a word may be in the section's name, as in the
// search, but one at least must be in the option's own words.
func (l *optLight) lights(texts []string) bool {
	if l.title != "" {
		return len(texts) > 0 && texts[0] == l.title
	}
	hay := strings.ToLower(strings.Join(texts, "\n"))
	own := false
	for _, w := range l.words {
		if strings.Contains(hay, w) {
			own = true
		} else if sec := sectionByID(l.sec); !strings.Contains(strings.ToLower(sec.name()), w) {
			return false
		}
	}
	return own
}

func sectionByID(id string) settingsSection {
	for _, sec := range settingsSections {
		if sec.id == id {
			return sec
		}
	}
	return settingsSection{}
}

// optFlash lights an option's title, e, when the jump that opened its page
// lit it: its title, and texts after, the rest of what it says. The first
// lit comes into view. The flash fades to gray while the window is not
// active, as AppKit fades an inactive window's selection.
func optFlash(e ui.Element, p *pal, texts ...string) ui.Element {
	l := optLit
	if l == nil || !l.lights(texts) {
		return e
	}
	a := ui.Keyframes(litFrames, ui.KeyframeOptions{NonMotion: true})
	col := func() style.Color {
		if !p.drawnActive() {
			return p.mute.Alpha(.22 * a.Get())
		}
		return p.accent.Alpha(.3 * a.Get())
	}
	e.Style(style.Background(col), style.Shadow(func() style.BoxShadow { return style.BoxShadow{Spread: 4, Color: col()} }), style.Radius(p.r(radiusTag)))
	if l.scroll {
		l.scroll = false
		c := ui.Current()
		c.After(0, func() { e.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center, Animation: &ui.Smooth}) })
	}
	return e
}

// optScope is what the options being made are made for: a search, a lit
// jump. optShow makes what it shows later in the same.
type optScope struct {
	find *optFinder
	lit  *optLight
}

func optNow() optScope { return optScope{optFind, optLit} }

// in runs fn with o as what the options are made for.
func (o optScope) in(fn func()) {
	was := optNow()
	optFind, optLit = o.find, o.lit
	defer func() { optFind, optLit = was.find, was.lit }()
	fn()
}

// optShow is ui.Show for options: what then makes, while cond holds, is
// made for what the options around it are (optScope). Among a search's
// results it is made now or not at all, and the results are made anew when
// cond turns (searchResults).
func optShow[V bool | func() bool](cond V, then func()) {
	o := optNow()
	if f := o.find; f != nil {
		on, _ := any(cond).(bool)
		if fn, ok := any(cond).(func() bool); ok {
			m := ui.NewMemo(fn)
			f.turns = append(f.turns, m)
			on = ui.Untrack(m.Get)
		}
		if on {
			then()
		}
		return
	}
	ui.Show(cond, func() { o.in(then) })
}

// sectionNote is the line under a section's title saying what it is about,
// a value or a binding.
func sectionNote[S string | func() string](p *pal, s S) {
	if searching() {
		return
	}
	sc := optSc()
	if onPad() { // over the cards, in line with their words
		ui.Text(strOf(s)).Style(style.FontSize(sc.desc), style.LineHeight(leadText), style.TextColor(p.mute), style.Padding(0, optCardX, space3, optCardX))
		return
	}
	ui.Text(strOf(s)).Style(style.FontSize(sc.desc), style.TextColor(p.mute), style.Padding(0, 0, sc.padY/2+1, 0), style.BorderColor(p.hair), ruleB(p))
}

// androidRows is onAndroid as the settings' rows go by it, for those only
// Android has (the VPN's notification); a test sets it to see Android's
// rows.
var androidRows = onAndroid

// mobileRows is onMobile as the settings' rows go by it; a test sets it.
var mobileRows = onMobile

