package main

// Unified silky motion primitives for FishLine across desktop, tablet, and phone.
// Every tab switch, settings section switch, segmented control, and toolbox view
// shares the same calm decelerating cubic-bezier rhythm as the Home board cards
// (ui_design.go's motion), while cleanly respecting SkinStill / reduced motion.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// tabSwitchAnim glides between top-level pages with Home-card smoothness.
	tabSwitchAnim = ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.CubicBezier(.32, .86, .22, 1)}
	// tabPillAnim glides the active indicator pill across tabs and sidebars.
	tabPillAnim = ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.CubicBezier(.32, .86, .22, 1)}
	// sectionSlideAnim brings in settings sections and toolbox detail views smoothly.
	sectionSlideAnim = ui.Animation{Duration: 340 * time.Millisecond, Ease: ui.CubicBezier(.32, .86, .22, 1)}
	// menuPopAnim glides skin-themed dropdown menus, submenus, and popovers open.
	menuPopAnim = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}
	// expandRevealAnim reveals switched detail panes and sub-tab bodies smoothly.
	expandRevealAnim = ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}
	// chevronAnim smoothly flips expandable and dropdown chevrons.
	chevronAnim = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}
	// gaugeSweepAnim drives the semicircular speedometer arc smoothly at 60fps.
	gaugeSweepAnim = ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}
)

// Shared-element Match identity types for SwiftUI-style matched geometry pills.
type (
	titleTabPillMatch       struct{}
	settingsSideMatch       struct{}
	segPillMatch            struct{ key string }
	detailTabUnderlineMatch struct{}
)

// motionStill reports whether the user disabled skin animations.
func (u *UI) motionStill() bool {
	return u.shownSettings().SkinStill
}

// animatedTabPane wraps a lazily visited keep-alive tab page so switching tabs
// glides directionally with opacity cross-fade and subtle Home-card scale,
// without destroying scroll state or intercepting input on inactive tabs.
func (u *UI) animatedTabPane(key string, idx int, activeIdx func() int, extra style.Attr, body func()) {
	active := func() bool { return activeIdx() == idx }
	seen := ui.NewSignal(ui.Untrack(active))
	lastIdx := ui.Untrack(activeIdx)
	initAlpha := float32(0)
	if ui.Untrack(active) {
		initAlpha = 1
	}
	alpha := ui.NewAnimated(initAlpha, tabSwitchAnim)
	slide := ui.NewAnimated(0, tabSwitchAnim)

	ui.Watch(activeIdx, func(cur, prev int) {
		if cur == idx && !seen.Peek() {
			seen.Set(true)
		}
		if cur == prev {
			return
		}
		dir := float32(1)
		if cur < prev {
			dir = -1
		}
		still := ui.Untrack(u.motionStill)
		if cur == idx {
			if still {
				alpha.Jump(1)
				slide.Jump(0)
			} else {
				slide.Jump(dir * 22)
				alpha.Jump(0)
				alpha.Set(1)
				slide.Set(0)
			}
		} else if prev == idx || lastIdx == idx {
			if still {
				alpha.Jump(0)
				slide.Jump(0)
			} else {
				alpha.Set(0)
				slide.Set(-dir * 14)
			}
		}
		lastIdx = cur
	})

	ui.Show(seen.Get, func() {
		col := ui.Column().Key(key).
			IgnoreInput(func() bool { return !active() }).
			AccessHidden(func() bool { return !active() }).
			Hidden(func() bool { return !active() && alpha.Get() <= .01 }).
			Style(
				style.Position(style.Absolute),
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Opacity(alpha.Get),
				style.X(slide.Get),
				style.Scale(func() float32 { return .988 + .012*alpha.Get() }),
				style.ZIndex(func() int {
					if active() {
						return 1
					}
					return 0
				}),
			)
		col.Style(extra)
		col.Children(body)
	})
}

// settingsBodyMotion applies Home-card-like slide + fade + scale transitions
// whenever the user switches Settings sections or search results.
func settingsBodyMotion() style.Attr {
	return style.Of(
		style.Enter(style.Opacity(0), style.Y(14), style.Scale(.99)),
		style.Exit(style.Opacity(0), style.Y(-8)),
		ui.Animate(&ui.Transition{
			Animation:    sectionSlideAnim,
			Opacity:      true,
			Pose:         true,
			ExitDuration: 150 * time.Millisecond,
			ExitEase:     ui.EaseIn,
		}),
	)
}

// toolboxViewMotion applies a smooth card-open / pop-back transition between
// the Bettbox Bento grid and any dedicated tool detail page.
func toolboxViewMotion(detail bool) style.Attr {
	enterY, exitY, enterScale := float32(-10), float32(8), float32(.985)
	if detail {
		enterY, exitY, enterScale = 16, 12, .975
	}
	return style.Of(
		style.Enter(style.Opacity(0), style.Y(enterY), style.Scale(enterScale)),
		style.Exit(style.Opacity(0), style.Y(exitY), style.Scale(.985)),
		ui.Animate(&ui.Transition{
			Animation:    sectionSlideAnim,
			Opacity:      true,
			Pose:         true,
			ExitDuration: 160 * time.Millisecond,
			ExitEase:     ui.EaseIn,
		}),
	)
}

// menuPopMotion gives skin-synced menus, submenus, and popovers a crisp
// fade + slide + scale reveal that matches the Home board's motion language
// and honors SkinStill. Exit transitions are skipped in non-visual unit tests
// so instant click-away assertions never observe exiting frames.
func menuPopMotion() style.Attr {
	if themeStill {
		return style.Attr{}
	}
	tr := &ui.Transition{
		Animation: menuPopAnim,
		Opacity:   true,
		Pose:      true,
	}
	if !testing.Testing() || forceSkinMenus {
		tr.ExitDuration = 120 * time.Millisecond
		tr.ExitEase = ui.EaseIn
	}
	return style.Of(
		style.Enter(style.Opacity(0), style.Y(-6), style.Scale(.97)),
		style.Exit(style.Opacity(0), style.Y(-4), style.Scale(.98)),
		ui.Animate(tr),
	)
}

// expandRevealMotion applies a gentle upward glide + fade when switching
// sub-tabs (出口/规则) or sidebar detail views (提供商/路由组).
func expandRevealMotion() style.Attr {
	if themeStill {
		return style.Attr{}
	}
	return style.Of(
		style.Enter(style.Opacity(0), style.Y(8), style.Scale(.992)),
		ui.Animate(&ui.Transition{
			Animation: expandRevealAnim,
			Opacity:   true,
			Pose:      true,
		}),
	)
}

// foldRevealMotion smoothly collapses and expands inline fold sections
// (such as 开发者配置 on the Home board), respecting SkinStill.
func foldRevealMotion() style.Attr {
	if themeStill {
		return style.Attr{}
	}
	tr := &ui.Transition{
		Animation: sectionSlideAnim,
		Size:      true,
		Opacity:   true,
	}
	if !testing.Testing() || forceSkinMenus {
		tr.ExitDuration = 160 * time.Millisecond
		tr.ExitEase = ui.EaseIn
	}
	return style.Of(
		style.Overflow(style.ClipY),
		style.Enter(style.Collapse(true), style.Opacity(0)),
		style.Exit(style.Collapse(true), style.Opacity(0)),
		ui.Animate(tr),
	)
}
