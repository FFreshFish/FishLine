package main

// Extracted from ui_settings.go (lines 1081-1930) during FishLine architecture modularization.

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/brand"
	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/devnet"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/settings"
)

func (u *UI) generalSection(p *pal, _ settings.Settings) {
	note := i18n.T("FishLine 自己的偏好：语言、启动和快捷键", "FishLine's own preferences: language, startup and shortcuts")
	switch {
	case androidRows:
		note = i18n.T("FishLine 自己的偏好：语言和通知", "FishLine's own preferences: language and the notification")
	case mobileRows:
		note = i18n.T("FishLine 自己的偏好：语言", "FishLine's own preferences: the language")
	}
	sectionNote(p, note)
	optGroup(p, "", func() {
		optRow(p, i18n.T("语言", "Language"), i18n.T("界面使用的语言", "The language of the interface"), func() {
			names := make([]string, len(i18n.Languages))
			for i, l := range i18n.Languages {
				names[i] = i18n.Names[l]
			}
			u.optSegment(p, "lang", i18n.T("语言", "Language"), names, func() int {
				return max(0, slices.Index(i18n.Languages, u.shownSettings().Language))
			}, func(i int) {
				l := i18n.Languages[i]
				i18n.Set(l) // at once; the app saves it after
				u.setOpt(func(s *settings.Settings) { s.Language = l })
			})
		})
	})
	// A phone's system has no open at login nor global shortcut (mygo:
	// unsupported). What a restart brings back on Android is the VPN, with
	// no window (BootReceiver): 开机后恢复 VPN in the VPN's section
	// (ui_vpn_android.go), so 静默启动 has nothing to hide; on iOS the
	// system's VPN settings (断线后自动接管).
	if !mobileRows {
		optGroup(p, i18n.T("启动", "Startup"), func() {
			loginDesc := func() string {
				if s := u.snap.Get(); s.LoginNeedsAdmin && s.OpenAtLogin {
					return loginAdminNote()
				}
				return loginLabel(runtime.GOOS)
			}
			openAtLogin := func() bool { return u.snap.Get().OpenAtLogin }
			u.optToggle(p, "login", i18n.T("开机启动", "Open at login"), loginDesc, openAtLogin, nil, func(on bool) {
				u.editSnap(func(s *Snapshot) { s.OpenAtLogin = on }) // shown at once; the next snapshot says what the system did
				if u.app != nil {
					go func() {
						if err := u.app.setOpenAtLogin(on); err != nil {
							u.settingsToast(err.Error())
							u.app.refresh()
						}
					}()
				}
			})
			// 静默启动 is only for an open at login (app.go): shown under it.
			optSub(p, func() bool { return openAtLogin() || u.shownSettings().StartHidden }, func() {
				u.optSwitch(p, "hidden", i18n.T("静默启动", "Start hidden"), startHiddenDesc(), func() bool { return u.shownSettings().StartHidden },
					func(s *settings.Settings, on bool) { s.StartHidden = on })
			})
			u.hotkeyOption(p)
		})
	}

	if !mobileRows { // a phone's links are declared as it is built, clash:// not among them
		optGroup(p, i18n.T("链接", "Links"), func() {
			v := func() ClashLinksView { return u.snap.Get().ClashLinks }
			u.optToggle(p, "clash-links", i18n.T("用 FishLine 打开 clash:// 链接", "Open clash:// links with FishLine"), func() string { return clashLinkDesc(v()) },
				func() bool { return v().On() }, func() bool { return !v().Can }, func(on bool) {
					if u.app == nil {
						return
					}
					u.editSnap(func(s *Snapshot) { s.ClashLinks.Asked, s.ClashLinks.Ours = on, on }) // shown at once; the next snapshot says what the system did
					go func() {
						if err := u.app.setClashLinks(on); err != nil {
							u.settingsToast(err.Error())
						}
					}()
				})
		})
	}

	if mobileRows && !androidRows {
		return // iOS: no menu bar, and the VPN has no notification to show the rates in
	}
	optGroup(p, trayHeading(runtime.GOOS), func() {
		title, desc := traySpeedLabel(runtime.GOOS)
		if androidRows {
			// The VPN's notification has always shown the rates: on unless
			// turned off, where the menu bar's are off unless asked for.
			u.optSwitch(p, "trayspeed", title, desc, func() bool { return !u.shownSettings().NoNotifySpeed },
				func(s *settings.Settings, on bool) { s.NoNotifySpeed = !on })
			return
		}
		u.optSwitch(p, "trayspeed", title, desc, func() bool { return u.shownSettings().TraySpeed },
			func(s *settings.Settings, on bool) { s.TraySpeed = on })
		// Only the menu bar stacks them: the Windows tray tells them in a
		// tooltip, and a Linux indicator's label is one line.
		if traySpeedStacks(runtime.GOOS) {
			optSub(p, func() bool { return u.shownSettings().TraySpeed }, func() {
				title, desc := traySpeedTwoLinesLabel()
				u.optSwitch(p, "trayspeed2", title, desc, func() bool { return u.shownSettings().TraySpeedTwoLines },
					func(s *settings.Settings, on bool) { s.TraySpeedTwoLines = on })
			})
		}
		title, desc = lightweightLabel()
		u.optSwitch(p, "lightweight", title, desc, func() bool { return u.shownSettings().Lightweight },
			func(s *settings.Settings, on bool) { s.Lightweight = on })
	})
	optGroup(p, i18n.T("界面与运行优化", "Display & efficiency"), func() {
		u.optSwitch(p, "nodecards", i18n.T("卡片样式节点显示", "Card-style node view"),
			i18n.T("在节点抽屉和提供商列表中使用多列卡片样式，右键节点可直接导出到剪贴板", "Display proxy nodes as compact multi-column cards; right-click any node to export it to clipboard"),
			func() bool { return u.shownSettings().NodeCardView }, func(s *settings.Settings, on bool) { s.NodeCardView = on })
		u.optSwitch(p, "managedrouting", i18n.T("托管分流模式", "Managed routing mode"),
			i18n.T("安装后开箱即用，由 FishLine 托管分流策略组与自动故障转移", "Out-of-the-box managed routing groups and automatic failover"),
			func() bool { return u.shownSettings().ManagedRouting }, func(s *settings.Settings, on bool) {
				s.ManagedRouting = on
				if on {
					s.ImportedRouting = ""
				}
			})
		u.optSwitch(p, "lowmem", i18n.T("深度低内存常驻", "Low-memory residency"),
			i18n.T("采用更低堆上限与后台工作集回收策略，减少桌面端常驻内存占用", "Use tighter heap/GC caps and working-set trimming for low-footprint background residency"),
			func() bool { return u.shownSettings().LowMemoryMode }, func(s *settings.Settings, on bool) { s.LowMemoryMode = on })
		u.optSwitch(p, "smartstop", i18n.T("空闲休眠与智能启停", "Smart idle auto-stop"),
			i18n.T("配合移动端 Doze 休眠与长时间无流量自动降载，降低后台功耗", "Cooperates with Doze idle mode and stops idle overhead to reduce battery drain"),
			func() bool { return u.shownSettings().SmartAutoStop }, func(s *settings.Settings, on bool) { s.SmartAutoStop = on })
		optSub(p, func() bool { return u.shownSettings().SmartAutoStop }, func() {
			optRow(p, i18n.T("空闲自动休眠时长", "Idle auto-stop timeout"), i18n.T("连续无代理流量达到该分钟数后触发休眠", "Minutes of zero proxy traffic before entering idle sleep"), func() {
				u.optNumber(p, "autostopmin", i18n.T("空闲自动休眠时长", "Idle auto-stop timeout"), func() int { return u.shownSettings().AutoStopMinutes }, i18n.T("分钟", "min"), func(v int) {
					u.setOpt(func(s *settings.Settings) { s.AutoStopMinutes = v })
				})
			})
		})
	})
}

// trayHeading names the group of the options for the menu bar's icon, as
// the system goos calls the place.
func trayHeading(goos string) string {
	switch goos {
	case "windows", "linux":
		return i18n.T("托盘", "Tray")
	case "android":
		return i18n.T("通知", "Notification")
	}
	return i18n.T("菜单栏", "Menu bar")
}

// lookSection is 外观: the short rows first, light or dark, the theme
// color, the board's borders and the skin's motion, so that a remote or a
// thumb reaches them at once; then the skins, a large grid, and the skins
// to install under them. The skin and the theme color are s's: picking
// another makes the window anew.
func (u *UI) lookSection(p *pal, s settings.Settings) {
	// A tablet's title says as much.
	if !onPad() {
		sectionNote(p, i18n.T("皮肤、深浅色和主题色", "The skin, light or dark, and the theme color"))
	}
	optGroup(p, "", func() {
		optRow(p, i18n.T("深浅色", "Light and dark"), phoneSays(i18n.T("浅色、深色，或跟随 Mac 的设置", "Light, dark, or as the Mac is set")), func() {
			if f := skinByID(s.Skin).fixed(); f != "" {
				word := i18n.T("这款皮肤只有深色", "This skin is dark only")
				if f == "light" {
					word = i18n.T("这款皮肤只有浅色", "This skin is light only")
				}
				ui.Text(word).Style(style.FontSize(optSc().value), style.TextColor(p.mute))
				return
			}
			names := []string{i18n.T("跟随系统", "System"), i18n.T("浅色", "Light"), i18n.T("深色", "Dark")}
			u.optSegment(p, "appearance", i18n.T("深浅色", "Light and dark"), names, func() int {
				return max(0, slices.Index(settings.Appearances, u.shownSettings().Appearance))
			}, func(i int) {
				a := settings.Appearances[i]
				u.setOpt(func(s *settings.Settings) { s.Appearance = a })
			})
		})
		if !onMobile && !ui.Untrack(onPhone) {
			title := i18n.T("字号", "Text size")
			optRow(p, title, "", func() {
				u.optSegment(p, "largeText", title, []string{"100%", "125%"}, func() int {
					if u.shownSettings().LargeText {
						return 1
					}
					return 0
				}, func(i int) { u.setOpt(func(s *settings.Settings) { s.LargeText = i == 1 }) })
			})
		}
		optRow(p, i18n.T("主题色", "Theme color"), i18n.T("按钮、开关和选中项的颜色", "The color of buttons, switches and what is selected"), func() {
			gap := float32(4)
			if ui.Untrack(onPhone) {
				gap = 0 // the presses are wide enough apart
			}
			ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
				for _, a := range accentPresets {
					u.accentSwatch(p, a.hex, i18n.T(a.zh, a.en), strings.EqualFold(s.Accent, a.hex))
				}
			})
			custom := func() string {
				if a := u.shownSettings().Accent; a != "ink" {
					return a
				}
				return ""
			}
			u.optText(p, "accent", i18n.T("主题色", "Theme color"), custom, 86, func(v string) {
				v = strings.ToUpper(strings.TrimSpace(v))
				if v != "" && v[0] != '#' {
					v = "#" + v
				}
				if v == "" {
					v = "ink"
				}
				if !settings.ValidAccent(v) {
					u.setToast(i18n.T("主题色要写成 #RRGGBB", "The theme color must be #RRGGBB"))
					return
				}
				u.setOpt(func(s *settings.Settings) { s.Accent = v })
			}, fieldOpts{placeholder: "#RRGGBB"}).Style(style.Margin(0, 0, 0, 6))
		})
		optRow(p, i18n.T("边框", "Borders"), i18n.T("首页各块之间的线：笔直，或像 logo 一样弯曲", "The lines between the home board's blocks: straight, or bending like the logo's"), func() {
			names := []string{i18n.T("笔直", "Straight"), i18n.T("弯曲", "Twisted")}
			u.optSegment(p, "borders", i18n.T("边框", "Borders"), names, func() int {
				return max(0, slices.Index(settings.BorderStyles, u.shownSettings().Borders))
			}, func(i int) {
				b := settings.BorderStyles[i]
				u.setOpt(func(s *settings.Settings) { s.Borders = b })
			})
		})
		u.optSwitch(p, "skinmotion", i18n.T("皮肤动效", "Skin motion"),
			i18n.T("飘雪、闪烁的彩灯这类会动的装饰；关掉后静止不动，不再占用 CPU", "Decorations that move, as falling snow and twinkling lights; off, they hold still and use no CPU"),
			func() bool { return !u.shownSettings().SkinStill }, func(s *settings.Settings, on bool) { s.SkinStill = !on })
	})
	optGroup(p, "", func() { u.skinsSection(p) }) // ui_skin_gallery.go
}

// traySpeedTwoLinesLabel names the option that puts the menu bar's rates on
// two lines.
func traySpeedTwoLinesLabel() (title, desc string) {
	return i18n.T("网速分两行显示", "Show the speed on two lines"),
		i18n.T("上传在上、下载在下，在菜单栏里占的宽度更窄", "Upload on top and download below, which takes less room in the menu bar")
}

// lightweightLabel names the option that lets the interface go with its
// window (app_lightweight.go).
func lightweightLabel() (title, desc string) {
	return i18n.T("轻量模式", "Lightweight mode"),
		i18n.T("关闭窗口后释放界面占用的内存，代理照常运行；再打开时重新载入界面", "Closing the window frees the memory the interface uses while the proxy keeps running; opening it loads the interface again")
}

// loginLabel is what 开机启动 does, in the words of the system.
func loginLabel(goos string) string {
	switch goos {
	case "windows":
		return i18n.T("登录 Windows 时自动打开 FishLine", "Open FishLine when you sign in to Windows")
	case "linux":
		return i18n.T("登录桌面时自动打开 FishLine", "Open FishLine when you log in to the desktop")
	}
	return i18n.T("登录 Mac 时自动打开 FishLine", "Open FishLine when you log in to this Mac")
}

// loginAdminNote is said in place of loginLabel when Windows won't start
// fishline at login because the program is marked to run as administrator.
func loginAdminNote() string {
	return i18n.T("fishline.exe 设成了以管理员身份运行，Windows 登录时会跳过它。在 fishline.exe 的属性 › 兼容性中取消勾选「以管理员身份运行此程序」，「更改所有用户的设置」里也要取消",
		"fishline.exe is set to run as administrator, so Windows skips it at sign-in. In fishline.exe’s Properties › Compatibility, clear “Run this program as an administrator”, under “Change settings for all users” too")
}

// traySpeedLabel names the option that puts the rates by the menu bar icon,
// as the system goos shows them (trayText).
func traySpeedLabel(goos string) (title, desc string) {
	switch goos {
	case "windows":
		return i18n.T("在托盘图标上显示网速", "Show network speed on the tray icon"),
			i18n.T("接管时，鼠标停在托盘图标上会显示实时的下载和上传速度", "While taken over, hovering the tray icon shows the live download and upload rates")
	case "linux":
		return i18n.T("在托盘图标旁显示网速", "Show network speed beside the tray icon"),
			i18n.T("接管时，实时的下载和上传速度显示在图标旁边；有些桌面的面板不显示这段文字", "While taken over, the live download and upload rates stand beside the icon; some desktops’ panels don’t show this text")
	case "android":
		return i18n.T("在通知栏显示网速", "Show network speed in the notification"),
			i18n.T("接管时，实时的下载和上传速度显示在 VPN 的通知里", "While taken over, the live download and upload rates show in the VPN's notification")
	}
	return i18n.T("在菜单栏显示网速", "Show network speed in the menu bar"),
		i18n.T("接管时，实时的下载和上传速度显示在图标旁边", "While taken over, the live download and upload rates stand beside the icon")
}

// skinBoard is a small board in skin k, in its own colors, faces, corners
// and texture, as the Mac's appearance draws it.
func skinBoard(p *pal, k *skin) {
	sp := *k.pal(p.dark)
	sp.setAccent(k.accent)
	skinPicture(p, sp.r(radiusBox)).Style(style.Background(sp.paper)).Children(func() {
		ui.Column().Style(style.Padding(14, 16), style.Gap(8), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Row().Style(style.Gap(4)).Children(func() {
				lit(ui.Box().Style(style.Width(34), style.Height(10), style.Radius(sp.r(radiusTag)), style.Background(sp.accent)), &sp)
				ui.Box().Style(style.Width(24), style.Height(10), style.Radius(sp.r(radiusTag)), style.Background(sp.hair))
				ui.Box().Style(style.Width(24), style.Height(10), style.Radius(sp.r(radiusTag)), style.Background(sp.hair))
			})
			disp(ui.Text(i18n.T("香港 03", "Tokyo 03")), &sp).Style(style.FontSize(textPage), style.FontWeight(600), style.TextColor(sp.ink), style.NoWrap(true))
			// The bars are one painter call, not a box each: a page of these
			// lays out hundreds fewer, which a phone feels as it opens.
			ui.Box().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Draw(func(pt *ui.Painter, r ui.Rect) {
				ids := []string{"media", "default", "ai", "dev", "media", "default"}
				for i := 0; float32(i)*9+6 <= r.W; i++ {
					h := r.H * (.25 + .7*hash(i+len(k.id)))
					pt.Fill(ui.Rect{X: r.X + float32(i)*9, Y: r.Y + r.H - h, W: 6, H: h}, sp.routeColor(ids[i%len(ids)]), 0)
				}
			})
		})
		if sp.pack.Surface("card") != nil {
			place := pickPlace + k.id
			ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).IgnoreInput(true).Draw(func(pt *ui.Painter, r ui.Rect) { cardSurface(pt, r, &sp, place) })
		}
	})
}

// accentSwatch is one theme color to pick: a dot of it, ringed when it
// is the one in use (on).
func (u *UI) accentSwatch(p *pal, hex, name string, on bool) {
	col := p.ink
	if hex != "ink" {
		col = style.Hex(accentHex(hex, p.dark))
	}
	ring := style.Transparent
	if on {
		ring = p.ink
	}
	// On a phone a finger presses it: the press takes phoneTap and the
	// dot is 26 across in the middle, its ring around it.
	hit, dot := float32(26), float32(17)
	if ui.Untrack(onPhone) {
		hit, dot = phoneTap, 26
	} else if onPad() {
		hit, dot = 38, 24
	}
	box := dot + 2*3 + 2*1.5
	ui.ButtonBase().Key("accent-"+hex).Style(style.Width(hit), style.Height(hit), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center)).
		Label(name).Tooltip(name).OnClick(func() {
		u.setOpt(func(s *settings.Settings) { s.Accent = hex })
	}).Children(func() {
		ui.Box().Style(style.Width(box), style.Height(box), style.NoShrink(true), style.Radius(p.r(box/2)), style.Padding(3), style.BorderWidth(1.5), style.BorderColor(ring)).Children(func() {
			d := ui.Box().Style(style.Width(dot), style.Height(dot), style.Radius(p.r(dot/2)), style.Background(col), style.BorderWidth(1), style.BorderColor(p.hair))
			if hex != "ink" { // ink on the focus's plate of ink would not show
				d.FocusAsIs()
			}
		})
	})
}

func (u *UI) inboundSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("流量从哪里进到 mihomo", "Where traffic enters mihomo"))
	optGroup(p, "", func() {
		optRow(p, i18n.T("混合端口", "Mixed port"), i18n.T("HTTP 和 SOCKS5 共用一个端口，系统代理指向它", "One port for both HTTP and SOCKS5; the system proxy points at it"), func() {
			u.optNumber(p, "port", i18n.T("混合端口", "Mixed port"), func() int { return u.shownSettings().MixedPort }, "", func(v int) {
				u.setOpt(func(s *settings.Settings) { s.MixedPort = v })
			})
		})
		optRow(p, i18n.T("HTTP 端口", "HTTP port"), i18n.T("只收 HTTP 代理的端口，0 不开", "A port for HTTP proxying only; 0 is off"), func() {
			u.optNumber(p, "http", i18n.T("HTTP 端口", "HTTP port"), func() int { return u.shownSettings().HTTPPort }, "", func(v int) {
				u.setOpt(func(s *settings.Settings) { s.HTTPPort = v })
			})
		})
		optRow(p, i18n.T("SOCKS 端口", "SOCKS port"), i18n.T("只收 SOCKS5 的端口，0 不开", "A port for SOCKS5 only; 0 is off"), func() {
			u.optNumber(p, "socks", i18n.T("SOCKS 端口", "SOCKS port"), func() int { return u.shownSettings().SocksPort }, "", func(v int) {
				u.setOpt(func(s *settings.Settings) { s.SocksPort = v })
			})
		})
	})
	optGroup(p, i18n.T("局域网", "LAN"), func() {
		if gatewaySupported() {
			optRow(p, i18n.T("网关模式", "Gateway mode"), gatewayDesc(), func() {
				onLine(ui.Row(), p).Children(func() { u.gatewaySwitch(p, "gateway", u.setToast) })
			})
			if !searching() {
				optShow(u.gatewayShownOn, func() {
					ui.Column().Style(style.Padding(10, 0, 12, 0), style.BorderColor(p.hair2), ruleB(p)).Children(func() { u.gatewayGuide(p, u.setToast) })
				})
			}
		}
		lan := func() string {
			s, snap := u.shownSettings(), u.snap.Get()
			if s.AllowLan && onAndroid && len(usersOf(s.Authentication)) == 0 {
				// A phone shares only with a login (droidlock.go): say so, not "on".
				return i18n.T("没有认证：手机不会共享给局域网。在下面的「认证」里加一个用户名:密码", "No login: the phone doesn't share with the LAN. Add a user:password under Authentication below")
			}
			if !s.AllowLan || snap.Takeover.LanAddr == "" {
				return i18n.T("同一网络里的设备可以把 FishLine 当代理用", "Devices on the same network can use FishLine as their proxy")
			}
			said := i18n.T("其他设备连 ", "Other devices connect to ") + snap.Takeover.LanAddr
			if user, pass, ok := lanLoginOf(s); ok && onAndroid {
				said += fmt.Sprintf(i18n.T("，用户名 %s，密码 %s", ", user %s, password %s"), user, pass)
			}
			return said
		}
		allowLan := func() bool { return u.shownSettings().AllowLan }
		u.optToggle(p, "lan", i18n.T("允许局域网连接", "Allow LAN connections"), lan, allowLan, nil, func(on bool) {
			u.setOpt(func(s *settings.Settings) {
				s.AllowLan = on
				if on && onAndroid {
					lanLogin(s) // as setLan: a phone's shared port is never open to anyone
				}
			})
		})
		// Who may connect, and how they sign in: only while the LAN may.
		optSub(p, allowLan, func() {
			optWide(p, i18n.T("允许的地址", "Allowed addresses"), i18n.T("只有这些网段的设备能连，如 192.168.0.0/16", "Only devices in these networks may connect, as 192.168.0.0/16"), func() {
				u.optList(p, "lanips", i18n.T("允许的地址", "Allowed addresses"), func() []string { return u.shownSettings().LanAllowedIPs }, func(v []string) {
					u.setOpt(func(s *settings.Settings) { s.LanAllowedIPs = v })
				})
			})
			optWide(p, i18n.T("认证", "Authentication"), i18n.T("用户名:密码；局域网设备要先登录，本机不用", "user:password; LAN devices sign in first, this Mac never does"), func() {
				u.optList(p, "auth", i18n.T("认证", "Authentication"), func() []string { return u.shownSettings().Authentication }, func(v []string) {
					u.setOpt(func(s *settings.Settings) { s.Authentication = v })
				})
			})
		})
	})
	optGroup(p, i18n.T("系统代理", "System proxy"), func() {
		optWide(p, i18n.T("不走代理", "Bypass"), i18n.T("系统代理跳过这些域名和网段", "Domains and networks the system proxy skips"), func() {
			u.optList(p, "bypass", i18n.T("不走代理", "Bypass"), func() []string { return u.shownSettings().Bypass }, func(v []string) {
				u.setOpt(func(s *settings.Settings) { s.Bypass = v })
			})
		})
		u.uwpRow(p)
	})
}

// ipv6Note says what the IPv6 setting does, and what Auto is doing now.
func ipv6Note(mode core.IPv6Mode, st devnet.IPv6State) string {
	switch {
	case mode == core.IPv6Off:
		return i18n.T("只用 IPv4", "IPv4 only")
	case mode == core.IPv6On:
		return i18n.T("总是解析和连接 IPv6 地址，当前网络没有 IPv6 时可能连不上", "Always resolve and connect to IPv6 addresses. Sites may fail on a network without IPv6")
	case st.Usable:
		return fmt.Sprintf(i18n.T("现在已启用：%s 上的 IPv6 可用", "On now: IPv6 works on %s"), st.Iface)
	case st.Reason == devnet.IPv6NoAddress:
		return i18n.T("现在已停用：当前网络没有公网 IPv6 地址", "Off now: this network has no public IPv6 address")
	case st.Reason == devnet.IPv6Unreachable:
		return i18n.T("现在已停用：当前网络的 IPv6 连不通", "Off now: IPv6 doesn't reach the internet on this network")
	}
	return i18n.T("只在当前网络真正有 IPv6 时启用", "On only while the current network really has IPv6")
}

func (u *UI) coreSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("mihomo 自己的行为", "How mihomo itself behaves"))
	optGroup(p, "", func() {
		optRow(p, i18n.T("日志级别", "Log level"), i18n.T("「活动 · 日志」里内核日志的详细程度", "How detailed the core's log under Activity · Log is"), func() {
			// Five levels: a menu, not a row of segments.
			u.optSelect(p, "log", i18n.T("日志级别", "Log level"), settings.LogLevels, settings.LogLevels, func() string { return u.shownSettings().LogLevel }, func(v string) {
				u.setOpt(func(s *settings.Settings) { s.LogLevel = v })
			})
		})
		optRow(p, "IPv6", func() string { return ipv6Note(u.shownSettings().IPv6, u.snap.Get().Dev.Env.IPv6) }, func() {
			labels := []string{i18n.T("关闭", "Off"), i18n.T("自动", "Auto"), i18n.T("开启", "On")}
			u.optSegment(p, "ipv6", "IPv6", labels, func() int {
				return max(0, slices.Index(core.IPv6Modes, string(u.shownSettings().IPv6)))
			}, func(i int) {
				u.setOpt(func(s *settings.Settings) { s.IPv6 = core.IPv6Mode(core.IPv6Modes[i]) })
			})
		})
		u.optSwitch(p, "unified", i18n.T("统一延迟", "Unified delay"), i18n.T("测速时扣掉握手，不同协议的延迟可以直接比较", "Leave out the handshake when testing, so delays of different protocols compare"),
			func() bool { return u.shownSettings().UnifiedDelay }, func(s *settings.Settings, on bool) { s.UnifiedDelay = on })
		u.optSwitch(p, "tcpc", i18n.T("TCP 并发", "TCP concurrent"), i18n.T("一个域名有多个 IP 时同时连，用最先连上的", "When a domain has several IPs, dial them all and use the first to connect"),
			func() bool { return u.shownSettings().TCPConcurrent }, func(s *settings.Settings, on bool) { s.TCPConcurrent = on })
		if namesApps() {
			optRow(p, i18n.T("进程匹配", "Process matching"), i18n.T("找出连接来自哪个 App；strict 只在规则用到时找", "Find the app behind a connection; strict only when a rule needs it"), func() {
				u.optChoice(p, "findproc", i18n.T("进程匹配", "Process matching"), core.FindProcess, func() string { return u.shownSettings().FindProcess }, func(v string) {
					u.setOpt(func(s *settings.Settings) { s.FindProcess = v })
				})
			})
		}
		optRow(p, i18n.T("TLS 指纹", "TLS fingerprint"), i18n.T("所有节点的 TLS 握手模仿的浏览器", "The browser every node's TLS handshake imitates"), func() {
			labels := make([]string, len(core.Fingerprints))
			for i, f := range core.Fingerprints {
				labels[i] = f
				if f == "" {
					labels[i] = i18n.T("不模仿", "None")
				}
			}
			u.optSelect(p, "fp", i18n.T("TLS 指纹", "TLS fingerprint"), core.Fingerprints, labels, func() string { return u.shownSettings().Fingerprint }, func(v string) {
				u.setOpt(func(s *settings.Settings) { s.Fingerprint = v })
			})
		})
		optRow(p, i18n.T("出站网卡", "Outbound interface"), i18n.T("流量从哪块网卡出去，如 en0；留空自动", "The interface traffic leaves by, as en0; empty picks it"), func() {
			u.optText(p, "iface", i18n.T("出站网卡", "Outbound interface"), func() string { return u.shownSettings().Interface }, 120, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { s.Interface = v })
			}, fieldOpts{placeholder: i18n.T("自动", "Automatic")})
		})
	})
	optGroup(p, i18n.T("连接保活", "Keep-alive"), func() {
		optRow(p, i18n.T("保活间隔", "Keep-alive interval"), i18n.T("TCP keep-alive 探测的间隔", "How often TCP keep-alive probes"), func() {
			u.optNumber(p, "keepalive", i18n.T("保活间隔", "Keep-alive interval"), func() int { return u.shownSettings().KeepAliveInterval }, i18n.T("秒", "s"), func(v int) {
				u.setOpt(func(s *settings.Settings) { s.KeepAliveInterval = v })
			})
		})
		u.optSwitch(p, "nokeepalive", i18n.T("关闭保活", "Disable keep-alive"), i18n.T("省电，但空闲连接可能被中间设备断开", "Saves power, but idle connections may be dropped on the way"),
			func() bool { return u.shownSettings().DisableKeepAlive }, func(s *settings.Settings, on bool) { s.DisableKeepAlive = on })
	})
	optGroup(p, i18n.T("测速", "Testing"), func() {
		optWide(p, i18n.T("真连接测速地址", "True-connection test URL"), i18n.T("默认采用 Bettbox 同款 gstatic 204 真连接检测地址，可一键切换下方常用预设", "Uses the Bettbox gstatic 204 true-connection URL by default; click any preset below to switch"), func() {
			ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
				u.optText(p, "testurl", i18n.T("测速地址", "Test URL"), func() string { return u.shownSettings().TestURL }, 0, func(v string) {
					v = strings.TrimSpace(v)
					u.setOpt(func(s *settings.Settings) { s.TestURL = v })
				})
				ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
					labels := []string{"gstatic 204", "apple 204", "google 204", "cloudflare 204", "apple html"}
					for i, preset := range brand.PresetTestURLs {
						uVal := preset
						lbl := preset
						if i < len(labels) {
							lbl = labels[i]
						}
						on := func() bool { return u.shownSettings().TestURL == uVal }
						b := ui.ButtonBase().Key("preset-url-"+lbl).Label(lbl).Tooltip(uVal).
							Style(style.Padding(3, 8), style.Radius(p.r(ctlR)), style.BorderWidth(1), style.BorderColor(p.hair), style.Background(p.card), style.Hover(style.Background(p.hover)),
								style.When(on, style.BorderColor(p.accent), style.Background(p.card.Mix(p.accent, .12)))).
							OnClick(func() { u.setOpt(func(s *settings.Settings) { s.TestURL = uVal }) })
						b.Children(func() {
							ui.Text(lbl).Style(style.FontSize(textLabel), style.FontWeight(500), style.TextColor(p.ink), style.NoWrap(true))
						})
					}
				})
			})
		})
		optWide(p, i18n.T("下载测速文件", "Download test file"), i18n.T("「测下载」经节点下载的文件，要够大，能下几秒；可以换成你常用的下载源。留空用默认的", "The file Downloads fetches through each node. It should be big enough to take a few seconds; your usual download source works too. Empty uses the default"), func() {
			u.optText(p, "downloadurl", i18n.T("下载测速文件", "Download test file"), func() string { return u.shownSettings().DownloadURL }, 0, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { s.DownloadURL = v })
			})
		})
		optWide(p, i18n.T("订阅 User-Agent", "Subscription User-Agent"), i18n.T("下载订阅时发送的客户端标识；有的服务商会按它放行", "The client identity sent when downloading subscriptions; some services use it to allow access"), func() {
			u.optText(p, "subua", i18n.T("订阅 User-Agent", "Subscription User-Agent"), func() string { return u.shownSettings().SubscriptionUserAgent }, 0, func(v string) {
				u.setOpt(func(s *settings.Settings) { s.SubscriptionUserAgent = strings.TrimSpace(v) })
			}, fieldOpts{placeholder: "clash.meta/v1.19.35"})
		})
		if !onMobile { // a phone's go through the core already
			u.optSwitch(p, "subproxy", i18n.T("通过 FishLine 的代理下载订阅", "Download subscriptions through FishLine"), i18n.T("没有接管时也经代理下载，去向由当前模式和规则决定；代理用不了时改为直连", "Goes through the proxy even with takeover off, by the current mode and rules; connects directly when the proxy doesn't work"),
				func() bool { return u.shownSettings().SubscriptionViaProxy }, func(s *settings.Settings, on bool) { s.SubscriptionViaProxy = on })
		}

		for _, n := range []struct {
			key, zh, en, dzh, den, unit string
			get                         func(settings.Settings) int
			set                         func(*settings.Settings, int)
		}{
			{"urltest", "自动测速间隔", "Test interval", "「自动」多久测一次所有节点", "How often Auto tests every node", i18n.T("秒", "s"),
				func(s settings.Settings) int { return s.URLTestInterval }, func(s *settings.Settings, v int) { s.URLTestInterval = v }},
			{"tolerance", "切换容差", "Tolerance", "别的节点快过这么多，「自动」才换过去", "How much faster another node must be before Auto switches", "ms",
				func(s settings.Settings) int { return s.URLTestTolerance }, func(s *settings.Settings, v int) { s.URLTestTolerance = v }},
			{"health", "健康检查间隔", "Health check interval", "Provider 多久检查一次节点是否可用", "How often providers check that their nodes work", i18n.T("秒", "s"),
				func(s settings.Settings) int { return s.HealthInterval }, func(s *settings.Settings, v int) { s.HealthInterval = v }},
		} {
			optRow(p, i18n.T(n.zh, n.en), i18n.T(n.dzh, n.den), func() {
				u.optNumber(p, n.key, i18n.T(n.zh, n.en), func() int { return n.get(u.shownSettings()) }, n.unit, func(v int) {
					u.setOpt(func(s *settings.Settings) { n.set(s, v) })
				})
			})
		}
	})
	optGroup(p, i18n.T("Age 加密配置保护", "Age config encryption"), func() {
		optWide(p, i18n.T("Age 解密私钥 / 口令", "Age secret keys / passphrases"),
			i18n.T("填入 AGE-SECRET-KEY-1... 私钥或解密口令后，导入或更新 Age 加密订阅时会自动解密；密钥仅保存在本机，不会随配置导出", "Add AGE-SECRET-KEY-1... identities or passphrases to transparently decrypt Age-encrypted subscriptions; stored locally only and never exported"), func() {
				u.optList(p, "agekeys", i18n.T("Age 解密私钥 / 口令", "Age secret keys / passphrases"), func() []string { return u.shownSettings().AgeSecretKeys }, func(v []string) {
					u.setOpt(func(s *settings.Settings) { s.AgeSecretKeys = v })
				})
			})
	})
}

func (u *UI) dnsSection(p *pal, _ settings.Settings) {
	tunOn := func() bool { return u.snap.Get().Takeover.Tun.Status == "on" }
	sectionNote(p, func() string {
		if tunOn() {
			return i18n.T("TUN 开着，内置 DNS 总是启用", "TUN is on, so the built-in DNS is always on")
		}
		return i18n.T("域名怎么解析成 IP", "How domains resolve to IPs")
	})
	optGroup(p, "", func() {
		u.optSwitch(p, "dns", i18n.T("内置 DNS", "Built-in DNS"), i18n.T("不开 TUN 时也由 mihomo 解析域名，而不是系统", "Let mihomo resolve domains instead of the system, even without TUN"),
			func() bool { return u.shownSettings().DNS || tunOn() }, func(s *settings.Settings, on bool) { s.DNS = on }, tunOn)
		optRow(p, i18n.T("增强模式", "Enhanced mode"), i18n.T("fake-ip 更快；redir-host 返回真实 IP，兼容性更好", "fake-ip is faster; redir-host returns real IPs and is more compatible"), func() {
			u.optChoice(p, "dnsmode", i18n.T("增强模式", "Enhanced mode"), core.DNSModes, func() string { return u.shownSettings().DNSMode }, func(v string) {
				u.setOpt(func(s *settings.Settings) { s.DNSMode = v })
			})
		})
		optShow(func() bool { return u.shownSettings().DNSMode == "fake-ip" }, func() {
			optRow(p, i18n.T("Fake-IP 网段", "Fake-IP range"), i18n.T("分给域名的假地址从这里取", "Where the fake addresses for domains come from"), func() {
				u.optText(p, "fakerange", i18n.T("Fake-IP 网段", "Fake-IP range"), func() string { return u.shownSettings().FakeIPRange }, 150, func(v string) {
					v = strings.TrimSpace(v)
					u.setOpt(func(s *settings.Settings) { s.FakeIPRange = v })
				})
			})
			optRow(p, i18n.T("IPv6 Fake-IP 网段", "IPv6 Fake-IP range"), i18n.T("IPv6 开着时，AAAA 查询从这里拿假地址；留空只用 IPv4 假地址", "With IPv6 on, AAAA queries get fake addresses from here; empty uses IPv4 fake addresses alone"), func() {
				u.optText(p, "fakerange6", i18n.T("IPv6 Fake-IP 网段", "IPv6 Fake-IP range"), func() string { return u.shownSettings().FakeIPRangeV6 }, 150, func(v string) {
					v = strings.TrimSpace(v)
					u.setOpt(func(s *settings.Settings) { s.FakeIPRangeV6 = v })
				}, fieldOpts{placeholder: "fdfe:dcba:9877::1/64"})
			})
			optWide(p, i18n.T("Fake-IP 过滤", "Fake-IP filter"), i18n.T("这些域名拿真实 IP，如 +.lan、time.*.com", "These domains get real IPs, as +.lan or time.*.com"), func() {
				u.optList(p, "fakefilter", i18n.T("Fake-IP 过滤", "Fake-IP filter"), func() []string { return u.shownSettings().FakeIPFilter }, func(v []string) {
					u.setOpt(func(s *settings.Settings) { s.FakeIPFilter = v })
				})
			})
		})
	})
	optGroup(p, i18n.T("服务器", "Servers"), func() {
		for _, l := range []optListOf{
			{"ns", "上游服务器", "Upstream servers", "DoH、DoT 链接或 IP", "DoH or DoT links, or IPs",
				func(s settings.Settings) []string { return s.Nameservers }, func(s *settings.Settings, v []string) { s.Nameservers = v }},
			{"defns", "引导服务器", "Bootstrap servers", "解析上面服务器自己的域名，要写 IP", "Resolve the servers above by name; must be IPs",
				func(s settings.Settings) []string { return s.DefaultNameservers }, func(s *settings.Settings, v []string) { s.DefaultNameservers = v }},
			{"fallback", "备用服务器", "Fallback servers", "上游的结果不可信时（如境外 IP）改问它们；可留空", "Asked when the upstream answer looks wrong, as a foreign IP; may be empty",
				func(s settings.Settings) []string { return s.Fallback }, func(s *settings.Settings, v []string) { s.Fallback = v }},
			{"proxyns", "节点域名服务器", "Servers for node names", "只用来解析节点的地址；可留空", "Only resolve the nodes' addresses; may be empty",
				func(s settings.Settings) []string { return s.ProxyNameservers }, func(s *settings.Settings, v []string) { s.ProxyNameservers = v }},
			{"proxypolicy", "节点域名策略", "Policy for node names", "域名=服务器，只用来解析这些节点的地址，如 +.example.com=https://dns.example/dns-query；其余节点照旧", "domain=server, only for these nodes' addresses, as +.example.com=https://dns.example/dns-query; other nodes stay as they are",
				func(s settings.Settings) []string { return s.ProxyNameserverPolicy }, func(s *settings.Settings, v []string) { s.ProxyNameserverPolicy = v }},
			{"directns", "直连域名服务器", "Servers for direct connections", "解析走直连的域名；留空用上游服务器，写 system 用系统的 DNS", "Resolve names that connect directly; empty uses the upstream servers, system the system's DNS",
				func(s settings.Settings) []string { return s.DirectNameservers }, func(s *settings.Settings, v []string) { s.DirectNameservers = v }},
			{"policy", "域名策略", "Nameserver policy", "域名=服务器，如 +.corp.example=10.0.0.53；同一域名可写多条", "domain=server, as +.corp.example=10.0.0.53; a domain may repeat",
				func(s settings.Settings) []string { return s.NameserverPolicy }, func(s *settings.Settings, v []string) { s.NameserverPolicy = v }},
		} {
			u.optListRow(p, l)
		}
		u.optSwitch(p, "respect", i18n.T("遵循规则", "Respect rules"), i18n.T("DNS 查询也按分流规则走代理；要先填节点域名服务器", "DNS queries follow the routing rules too; needs servers for node names"),
			func() bool { return u.shownSettings().RespectRules }, func(s *settings.Settings, on bool) { s.RespectRules = on })
		u.optSwitch(p, "h3", i18n.T("优先 HTTP/3", "Prefer HTTP/3"), i18n.T("DoH 服务器支持时用 HTTP/3", "Use HTTP/3 with DoH servers that support it"),
			func() bool { return u.shownSettings().PreferH3 }, func(s *settings.Settings, on bool) { s.PreferH3 = on })
	})
	optGroup(p, "Hosts", func() {
		u.optSwitch(p, "usehosts", i18n.T("使用 Hosts", "Use hosts"), i18n.T("先查下面的 Hosts", "Look up the hosts below first"),
			func() bool { return u.shownSettings().UseHosts }, func(s *settings.Settings, on bool) { s.UseHosts = on })
		u.optSwitch(p, "syshosts", i18n.T("使用系统 Hosts", "Use the system's hosts"), i18n.T("也查 /etc/hosts", "Look up /etc/hosts too"),
			func() bool { return u.shownSettings().UseSystemHosts }, func(s *settings.Settings, on bool) { s.UseSystemHosts = on })
		u.optListRow(p, optListOf{"hosts", "Hosts", "Hosts", "域名=IP，如 router.lan=192.168.1.1", "domain=IP, as router.lan=192.168.1.1",
			func(s settings.Settings) []string { return s.Hosts }, func(s *settings.Settings, v []string) { s.Hosts = v }})
		optRow(p, i18n.T("清除 DNS 缓存", "Flush DNS cache"), i18n.T("忘掉解析结果和 Fake-IP 映射，下次重新解析", "Forget resolved names and fake-ip mappings; they resolve again"), func() {
			u.optAction(p, "flush", i18n.T("清除", "Flush"), i18n.T("已清除 DNS 缓存", "DNS cache flushed"), func() error { return u.app.flushDNS() })
		})
	})
}

// optListOf is a list option as a section lists it: its key, its name and
// what it does in either language, and its field of the settings.
type optListOf struct {
	key, zh, en, dzh, den string
	get                   func(settings.Settings) []string
	set                   func(*settings.Settings, []string)
}

// optListRow is l's row: its words, and its list under them.
func (u *UI) optListRow(p *pal, l optListOf) {
	title := i18n.T(l.zh, l.en)
	optWide(p, title, i18n.T(l.dzh, l.den), func() {
		u.optList(p, l.key, title, func() []string { return l.get(u.shownSettings()) }, func(v []string) {
			u.setOpt(func(s *settings.Settings) { l.set(s, v) })
		})
	})
}

func (u *UI) snifferSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("从流量里读出域名，让只有 IP 的连接也能按域名分流", "Read domains from the traffic, so connections with only an IP route by domain too"))
	optGroup(p, "", func() {
		u.optSwitch(p, "sniff", i18n.T("域名嗅探", "Sniffing"), i18n.T("读 HTTP 的 Host、TLS 和 QUIC 的 SNI", "Read HTTP's Host, and TLS's and QUIC's SNI"),
			func() bool { return u.shownSettings().Sniff }, func(s *settings.Settings, on bool) { s.Sniff = on })
		u.optSwitch(p, "override", i18n.T("覆盖目标地址", "Override destination"), i18n.T("用嗅到的域名替换连接的目标，而不只用来匹配规则", "Connect to the sniffed domain, not only match rules with it"),
			func() bool { return u.shownSettings().SniffOverride }, func(s *settings.Settings, on bool) { s.SniffOverride = on })
		u.optSwitch(p, "forcedns", i18n.T("强制 DNS 映射", "Force DNS mapping"), i18n.T("经 DNS 映射来的连接也嗅探", "Sniff connections mapped by DNS too"),
			func() bool { return u.shownSettings().SniffForceDNSMapping }, func(s *settings.Settings, on bool) { s.SniffForceDNSMapping = on })
		u.optSwitch(p, "pureip", i18n.T("嗅探纯 IP", "Sniff pure IPs"), i18n.T("直接连 IP 的连接也嗅探", "Sniff connections made straight to an IP"),
			func() bool { return u.shownSettings().SniffParsePureIP }, func(s *settings.Settings, on bool) { s.SniffParsePureIP = on })
	})
	optGroup(p, i18n.T("端口", "Ports"), func() {
		for _, pr := range []struct {
			key, name string
			get       func(settings.Settings) []string
			set       func(*settings.Settings, []string)
		}{
			{"shttp", "HTTP", func(s settings.Settings) []string { return s.SniffHTTP }, func(s *settings.Settings, v []string) { s.SniffHTTP = v }},
			{"stls", "TLS", func(s settings.Settings) []string { return s.SniffTLS }, func(s *settings.Settings, v []string) { s.SniffTLS = v }},
			{"squic", "QUIC", func(s settings.Settings) []string { return s.SniffQUIC }, func(s *settings.Settings, v []string) { s.SniffQUIC = v }},
		} {
			optWide(p, pr.name, i18n.T("在这些端口上嗅探 ", "Sniff ")+pr.name+i18n.T("，如 443 或 8080-8880", " on these ports, as 443 or 8080-8880"), func() {
				u.optList(p, pr.key, pr.name, func() []string { return pr.get(u.shownSettings()) }, func(v []string) {
					u.setOpt(func(s *settings.Settings) { pr.set(s, v) })
				})
			})
		}
		u.optListRow(p, optListOf{"sskip", "跳过", "Skip", "这些域名不嗅探，如 +.push.apple.com", "Domains never sniffed, as +.push.apple.com",
			func(s settings.Settings) []string { return s.SniffSkip }, func(s *settings.Settings, v []string) { s.SniffSkip = v }})
	})
}

func (u *UI) tunSection(p *pal, _ settings.Settings) {
	sectionNote(p, func() string {
		if onMobile { // the one way there: nothing to pick
			return i18n.T("VPN 靠它承载所有应用的流量", "How the VPN carries every app's traffic")
		}
		return u.homeTab("在「主控」页的接管里选用", "Picked under Takeover on the Control page", "在「总控」页的接管里选用", "Picked under Takeover on the Control page")
	})
	optGroup(p, "", func() {
		if onIOS {
			// The system's own on-demand rule for the VPN, as the Flutter app
			// had it: set as the tunnel starts (iosvpn.VPN.Start).
			u.optSwitch(p, "ondemand", i18n.T("断线后自动接管", "Reconnect automatically"), i18n.T("网络恢复或切换后自动重连，下次开启 VPN 时生效", "Reconnects when the network returns or changes; applies the next time the VPN turns on"),
				func() bool { return u.shownSettings().VPNOnDemand }, func(s *settings.Settings, on bool) { s.VPNOnDemand = on })
		}
		// A phone's system has no system proxy, and its VPN names the device
		// (Android's VpnService, iOS's packet tunnel): neither row is there.
		if !mobileRows {
			u.optToggle(p, "both", i18n.T("同时开系统代理", "System proxy too"), i18n.T("TUN 开着时也设置系统代理", "Set the system proxy too while TUN is on"),
				func() bool { s := u.shownSettings(); return s.SystemProxy && s.Tun },
				func() bool { return u.pending("entry:sys") || u.pending("entry:tun") }, func(on bool) {
					if u.app != nil {
						u.do(func() error { return u.app.setBoth(on) })
					}
				})
		}
		optRow(p, i18n.T("协议栈", "Stack"), i18n.T("mixed：TCP 用 system，UDP 用 gVisor；mips：内核自己的协议栈", "mixed: system for TCP, gVisor for UDP; mips: the core's own stack"), func() {
			u.optChoice(p, "stack", i18n.T("协议栈", "Stack"), core.TunStacks, func() string { return u.shownSettings().TunStack }, func(v string) {
				u.setOpt(func(s *settings.Settings) { s.TunStack = v })
			})
		})
		u.optSwitch(p, "strict", i18n.T("严格路由", "Strict route"), i18n.T("不让流量绕过 TUN；可能影响访问局域网", "Keep traffic from going around TUN; may affect reaching the LAN"),
			func() bool { return u.shownSettings().StrictRoute }, func(s *settings.Settings, on bool) { s.StrictRoute = on })
		u.optSwitch(p, "autoif", i18n.T("自动选择网卡", "Detect interface"), i18n.T("出站跟着系统的默认网卡走", "Send traffic out by the system's default interface"),
			func() bool { return u.shownSettings().AutoDetectInterface }, func(s *settings.Settings, on bool) { s.AutoDetectInterface = on })
		u.optSwitch(p, "einat", i18n.T("端点独立 NAT", "Endpoint-independent NAT"), i18n.T("改善游戏和语音通话的 UDP；略增开销", "Better UDP for games and calls, at a little cost"),
			func() bool { return u.shownSettings().EndpointIndependentNAT }, func(s *settings.Settings, on bool) { s.EndpointIndependentNAT = on })
		if !mobileRows {
			optRow(p, i18n.T("网卡名", "Device"), i18n.T("TUN 网卡的名字，如 utun1024；留空由系统分配", "The TUN device's name, as utun1024; empty lets the system pick"), func() {
				u.optText(p, "device", i18n.T("网卡名", "Device"), func() string { return u.shownSettings().TunDevice }, 120, func(v string) {
					v = strings.TrimSpace(v)
					u.setOpt(func(s *settings.Settings) { s.TunDevice = v })
				}, fieldOpts{placeholder: i18n.T("自动", "Automatic")})
			})
		}
		optRow(p, "MTU", i18n.T("一个包最大多少字节", "The largest packet, in bytes"), func() {
			u.optNumber(p, "mtu", "MTU", func() int { return u.shownSettings().TunMTU }, "", func(v int) {
				u.setOpt(func(s *settings.Settings) { s.TunMTU = v })
			})
		})
		takeDNS := func() bool { return !u.shownSettings().TunKeepDNS }
		if osDNS.firewall {
			u.optSwitch(p, "sysdns", i18n.T("接管系统 DNS", "Take over system DNS"), i18n.T("TUN 开着时用防火墙挡住发往其他 DNS 服务器（如路由器）的查询，让查询都进 TUN；内核停下时一起撤掉。会顺带打开严格路由", "While TUN is on, the firewall stops queries to other DNS servers (as the router's), so that they all enter TUN; gone when the core stops. Turns on strict route with it"),
				takeDNS, func(s *settings.Settings, on bool) { s.TunKeepDNS = !on })
		} else if osDNS.supported {
			u.optSwitch(p, "sysdns", i18n.T("接管系统 DNS", "Take over system DNS"), i18n.T("TUN 开着时把各网络服务的 DNS 设为 1.0.0.1 等公网地址，让查询进 TUN；关闭 TUN 或退出时还原", "While TUN is on, set every network service's DNS to public addresses such as 1.0.0.1, so that queries enter TUN; put back when TUN goes off or FishLine quits"),
				takeDNS, func(s *settings.Settings, on bool) { s.TunKeepDNS = !on })
		}
		u.optListRow(p, optListOf{"hijack", "DNS 劫持", "DNS hijack", "发到这些地址的 DNS 查询交给 mihomo，如 any:53", "DNS queries to these addresses go to mihomo, as any:53",
			func(s settings.Settings) []string { return s.DNSHijack }, func(s *settings.Settings, v []string) { s.DNSHijack = v }})
	})
}

func (u *UI) geoSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("GEOIP、GEOSITE 规则用的地址库", "The databases GEOIP and GEOSITE rules look up"))
	optGroup(p, "", func() {
		if !onIOS { // the tunnel's core downloads none by itself (tunnelConfig)
			u.optSwitch(p, "geoauto", i18n.T("自动更新", "Update automatically"), i18n.T("按下面的间隔重新下载", "Download them again at the interval below"),
				func() bool { return u.shownSettings().GeoAutoUpdate }, func(s *settings.Settings, on bool) { s.GeoAutoUpdate = on })
			optRow(p, i18n.T("更新间隔", "Interval"), i18n.T("多久下载一次", "How often to download them"), func() {
				u.optNumber(p, "geoint", i18n.T("更新间隔", "Interval"), func() int { return u.shownSettings().GeoUpdateInterval }, i18n.T("小时", "h"), func(v int) {
					u.setOpt(func(s *settings.Settings) { s.GeoUpdateInterval = v })
				})
			})
		}
		optRow(p, i18n.T("立即更新", "Update now"), i18n.T("从下面的地址重新下载，在后台进行", "Download again from the links below, in the background"), func() {
			u.optAction(p, "geonow", i18n.T("更新", "Update"), i18n.T("已开始下载，内核下载完会自动载入", "Downloading; the core loads the files when done"), func() error { return u.app.updateGeo() })
		})
	})
	optGroup(p, i18n.T("下载地址", "Links"), func() {
		for _, g := range []struct {
			key, name string
			get       func(settings.Settings) string
			set       func(*settings.Settings, string)
		}{
			{"geoip", "GeoIP", func(s settings.Settings) string { return s.GeoIPURL }, func(s *settings.Settings, v string) { s.GeoIPURL = v }},
			{"geosite", "GeoSite", func(s settings.Settings) string { return s.GeoSiteURL }, func(s *settings.Settings, v string) { s.GeoSiteURL = v }},
			{"mmdb", "MMDB", func(s settings.Settings) string { return s.MMDBURL }, func(s *settings.Settings, v string) { s.MMDBURL = v }},
		} {
			optWide(p, g.name, fmt.Sprintf(i18n.T("%s 的下载链接", "Where %s downloads from"), g.name), func() {
				u.optText(p, g.key, g.name, func() string { return g.get(u.shownSettings()) }, 0, func(v string) {
					v = strings.TrimSpace(v)
					u.setOpt(func(s *settings.Settings) { g.set(s, v) })
				})
			})
		}
	})
}

func (u *UI) controllerSection(p *pal, _ settings.Settings) {
	own := func() string { return u.snap.Get().ControllerTCP }
	sectionNote(p, func() string {
		if o := own(); o != "" {
			return i18n.T("FishLine 当前控制接口是 ", "FishLine's controller is ") + o + i18n.T("，外部面板可直接使用这里的地址和密钥", "; dashboards can use this address and the secret below")
		}
		return i18n.T("给 metacubexd、yacd 等网页面板一个控制接口", "A controller for web dashboards such as metacubexd and yacd")
	})
	taken := func() bool { return false }

	optGroup(p, "", func() {
		optRow(p, i18n.T("地址", "Address"), i18n.T("如 127.0.0.1:9090；留空关闭。0.0.0.0 会让局域网也能控制，要设密钥", "As 127.0.0.1:9090; empty is off. 0.0.0.0 lets the LAN control it too, so set a secret"), func() {
			u.optText(p, "ctl", i18n.T("地址", "Address"), func() string { return u.shownSettings().ExtController }, 170, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { s.ExtController = v })
			}, fieldOpts{placeholder: i18n.T("关闭", "Off"), off: taken})
		})
		optRow(p, i18n.T("密钥", "Secret"), i18n.T("面板连接时要填的密钥", "What dashboards enter to connect"), func() {
			u.optText(p, "secret", i18n.T("密钥", "Secret"), func() string { return u.shownSettings().ExtSecret }, 170, func(v string) {
				v = strings.TrimSpace(v)
				u.setOpt(func(s *settings.Settings) { s.ExtSecret = v })
			}, fieldOpts{password: true, off: taken})
		})
	})
}

// aboutRows are what 关于 tells of FishLine and its core, as kv lists them.
func (u *UI) aboutRows() [][2]string {
	snap := u.snap.Get()
	cs := snap.Core
	ver := cs.Version
	if ver == "" {
		ver = "—"
	}
	state := coreStateWord(cs.State)
	if cs.Error != "" {
		state += " · " + firstLine(cs.Error)
	}
	path := snap.ConfigPath
	if path == "" {
		path = "—"
	}
	rows := [][2]string{
		{i18n.T("开源仓库", "Open-source repo"), brand.RepoURL},
		{i18n.T("项目来源", "Origin"), i18n.T(brand.AttributionZH, brand.AttributionEN)},
		{i18n.T("隐私与权限", "Privacy & permissions"), i18n.T(brand.PrivacyPledgeZH, brand.PrivacyPledgeEN)},
		{i18n.T("内核版本", "Core version"), ver},
		{i18n.T("内核状态", "Core state"), state},
	}
	if !onIOS { // a path nothing on an iPhone can open, wider than its screen
		rows = append(rows, [2]string{i18n.T("运行配置", "Running config"), path})
	}
	rows = append(rows, [2]string{i18n.T("代理内核", "Proxy core"), i18n.T("mihomo · GPL-3.0 · 不提供任何担保 · 许可证随应用附带，源码见 github.com/FFreshFish/FishLine/releases", "mihomo · GPL-3.0 · no warranty · license included in the app, source at github.com/FFreshFish/FishLine/releases")})
	if snap.Core.Memory > 0 {
		rows = append(rows, [2]string{i18n.T("内核内存", "Core memory"), fmtBytes(snap.Core.Memory)})
	}
	if runtime.GOOS != "darwin" { // a Mac draws with its own PingFang
		rows = append(rows, [2]string{i18n.T("界面字体", "Interface font"), i18n.T("Raise Sans · 由 Figtree 与思源黑体合成 · SIL OFL 1.1 · 许可证随应用附带", "Raise Sans · made from Figtree and Noto Sans SC · SIL OFL 1.1 · license included in the app")})
	}
	return append(rows, [2]string{i18n.T("网络归属数据", "Network data"), i18n.T("本产品包含 MaxMind 制作的 GeoLite2 数据，来自 https://www.maxmind.com。", "This product includes GeoLite2 data created by MaxMind, available from https://www.maxmind.com.")})
}

func (u *UI) aboutSection(p *pal, _ settings.Settings) {
	optGroup(p, "", func() {
		if !searching() {
			top := float32(4)
			if onPad() { // within its card
				top = optCardX
			}
			ui.Row().Style(style.Align(style.Center), style.Gap(14), style.Padding(top, 0, 18, 0)).Children(func() {
				logoTile(p, 56)
				ui.Column().Style(style.Gap(2)).Children(func() {
					ui.Text(brand.Name).Style(style.FontSize(textTitle), style.FontWeight(600), style.TextColor(p.ink))
					ui.Text(func() string {
						if v := u.snap.Get().Version; v != "" {
							return v
						}
						return "—"
					}).Style(style.FontSize(textBody), style.TextColor(p.mute))
				})
			})
			ui.Column().Style(style.Padding(4, 0, 14, 0), style.BorderColor(p.hair), ruleB(p)).Children(func() {
				// The rows as they are now: kv lays out words it is given.
				ui.DynamicOn(func() string { return fmt.Sprint(u.aboutRows()) }, func(string) { kv(p, ui.Untrack(u.aboutRows)) })
			})
		}
		where := i18n.T("开源代码、Issue 反馈与后续版本迭代均托管在 GitHub：", "Source code, issues, and releases are hosted on GitHub: ") + brand.Repo
		optRow(p, i18n.T("项目主页", "Project"), where, func() {
			btn(p, "GitHub").Key("github").OnClick(func() { u.browse(projectURL) })
			btn(p, i18n.T("中文 / 英文文档", "Documentation")).Key("guide").OnClick(func() { u.browse(docsURL()) })
			if onIOS {
				btn(p, i18n.T("隐私声明", "Privacy")).Key("privacy").OnClick(func() { u.browse(privacyURL()) })
			}
		})
		if !onIOS { // the App Store updates it, and there is no Finder to show a file in
			u.updateRow(p)
			optRow(p, i18n.T("运行配置", "Running config"), i18n.T("FishLine 生成、mihomo 正在用的配置文件", "The config file FishLine writes and mihomo runs on"), func() {
				btn(p, revealLabel()).Key("reveal").OnClick(func() {
					if u.app != nil {
						go func() {
							if err := u.app.revealConfig(); err != nil {
								u.settingsToast(err.Error())
							}
						}()
					}
				})
			})
		}
	})
	u.appleTVGroup(p)
	optGroup(p, i18n.T("重置", "Reset"), func() {
		u.optDanger(p, "reset", i18n.T("恢复默认", "Restore defaults"), i18n.T("内核的选项回到 FishLine 的默认；端口、局域网、接管和语言不变", "The core's options go back to FishLine's defaults; the port, LAN, takeover and language stay"),
			i18n.T("恢复默认", "Restore defaults"), func() { u.setOpt((*settings.Settings).ResetCore) })
	})
}

var disclaimerShieldIcon = icon(`<path d="M12 3 4 6.5v5.2c0 4.6 3.4 8.7 8 9.8 4.6-1.1 8-5.2 8-9.8V6.5L12 3z"/><path d="M12 8.5v4.5"/><path d="M12 16h.01"/>`)

func (u *UI) disclaimerSection(p *pal, _ settings.Settings) {
	sectionNote(p, i18n.T("使用 FishLine 前请仔细阅读并确认以下免责声明", "Please read and confirm this disclaimer before using FishLine"))
	optGroup(p, i18n.T("免责声明", "Disclaimer"), func() {
		if !searching() {
			badgeBg := p.card.Mix(p.warn, .14)
			if p.dark {
				badgeBg = p.card.Mix(p.warn, .24)
			}
			ui.Column().Key("disclaimer-card").Style(
				style.Width(style.Fill), style.Padding(space4, space4), style.Gap(space3),
				style.Radius(p.r(radiusCard)), style.Background(p.sheet),
				style.BorderWidth(1), style.BorderColor(p.hair),
			).Children(func() {
				ui.Row().Style(style.Gap(space2), style.Align(style.Center)).Children(func() {
					ui.Box().Style(
						style.Width(30), style.Height(30), style.NoShrink(true),
						style.Radius(p.r(radiusBox)), style.Background(badgeBg),
						style.Align(style.Center), style.Justify(style.Center),
					).Children(func() {
						ui.Icon(disclaimerShieldIcon).Style(style.Width(16), style.Height(16), style.TextColor(p.warn))
					})
					ui.Text(i18n.T("开源免费软件免责声明", "Open-Source Software Disclaimer")).
						Style(style.FontSize(textRow), style.FontWeight(600), style.TextColor(p.ink))
				})
				ui.Text(i18n.T(brand.DisclaimerZH, brand.DisclaimerEN)).
					Style(style.FontSize(optSc().value), style.TextColor(p.ink), style.LineHeight(leadText))
			})
		}
		optRow(p, i18n.T("声明确认", "Confirmation"),
			i18n.T("同意声明代表您已完全知晓并确认上述条款；如不同意，请选择退出", "Agreeing confirms you fully understand the notice above; if you do not agree, please exit"),
			func() {
				if !onIOS {
					button(p, i18n.T("不同意并退出", "Disagree & Quit"), ctlDanger, ctlS).Key("disclaimer-quit").OnClick(u.askQuit)
				}
			})
	})
}

