package main

// Menus are drawn in the window with the active skin's sheet, hairline,
// corners, accent highlight, and pop animation (PopoverMenus), so dropdowns
// and nested submenus stay visually consistent across every skin and OS.
// Legacy headless unit tests that inspect the mock system menu (tt.Menu)
// keep native menu plumbing unless forceSkinMenus is enabled.

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// forceSkinMenus lets visual tests exercise GPU-drawn skin menus under go test.
var forceSkinMenus bool

// useSkinMenus reports whether menus render as GPU-drawn skin popovers.
func useSkinMenus() bool {
	return remoteUI() || !testing.Testing() || forceSkinMenus
}

// skinMenuPanelStyle styles a drawn menu panel (and its cascaded submenus)
// with the active skin's surface, border, radius, elevation, and pop motion.
func skinMenuPanelStyle(p *pal) style.Attr {
	if p == nil {
		p = palette()
	}
	return style.Of(
		style.Padding(space1),
		style.Radius(p.r(radiusPanel)),
		style.Background(p.sheet),
		style.BorderWidth(1),
		style.BorderColor(p.hair),
		style.Shadow(shadowPop),
		menuPopMotion(),
	)
}

// skinMenuItemStyle gives menu rows generous skin-aligned padding, corners,
// and smooth hover color transitions.
func skinMenuItemStyle(p *pal) style.Attr {
	if p == nil {
		p = palette()
	}
	return style.Of(
		style.Padding(6, 10),
		style.MinHeight(28),
		style.Radius(p.r(radiusInner)),
		colorsFade(),
	)
}

// skinMenuSepStyle styles separators inside skin menus.
func skinMenuSepStyle(p *pal) style.Attr {
	if p == nil {
		p = palette()
	}
	return style.Of(
		style.Margin(space1, space2),
		style.Background(p.hair),
	)
}

// skinMenuOpts builds PopoverMenuButtonOptions that bind open state and
// cascade active skin styling + animation to the menu and all submenus.
func skinMenuOpts(p *pal, open *ui.Signal[bool]) ui.PopoverMenuButtonOptions {
	if p == nil {
		p = palette()
	}
	return ui.PopoverMenuButtonOptions{
		Open:      open,
		Placement: ui.Placement{Offset: space1},
		Panel:     skinMenuPanelStyle(p),
		Item:      skinMenuItemStyle(p),
		Separator: skinMenuSepStyle(p),
	}
}

// skinMenu styles m (and any submenus created after it) directly. Used for
// ContextMenu popups and as a fallback inside Menu builders.
func skinMenu(m *ui.Menu, p *pal) {
	if m == nil {
		return
	}
	if p == nil {
		p = palette()
	}
	m.Style(skinMenuPanelStyle(p))
	m.ItemStyle(skinMenuItemStyle(p))
	m.SeparatorStyle(skinMenuSepStyle(p))
}

// attachMenu wires a dropdown menu to button b with full skin styling,
// submenu style cascading, and optional open-state tracking for animated
// chevrons and active borders.
func attachMenu(b ui.Element, p *pal, open *ui.Signal[bool], build func(*ui.Menu)) ui.Element {
	if useSkinMenus() {
		return b.PopoverMenuButton(build, skinMenuOpts(p, open))
	}
	return b.Menu(func(m *ui.Menu) {
		skinMenu(m, p)
		build(m)
	})
}

// attachContextMenu wires a right-click context menu with active skin styling.
func attachContextMenu(e ui.Element, p *pal, build func(*ui.Menu)) ui.Element {
	return e.ContextMenu(func(m *ui.Menu) {
		skinMenu(m, p)
		build(m)
	})
}

// selectMenu is a drop-down choosing one of options into cur, as
// ui.Select, opening a skin-themed animated menu: words, if given, are what the
// options read as; a value of cur that is none of them (a prompt, as
// "移到…") shows as it is. Follow a choice with ui.Watch(cur.Get, …).
func selectMenu(p *pal, cur *ui.Signal[string], options, words []string) ui.Element {
	if words == nil {
		words = options
	}
	shown := func() string {
		c := cur.Get()
		if i := slices.Index(options, c); i >= 0 {
			return words[i]
		}
		return c
	}
	open := ui.NewSignal(false)
	b := selectBtn(p, shown, ctlM, open.Get)
	attachMenu(b, p, open, func(m *ui.Menu) { radioItems(m, cur, options, words) })
	return b
}

// radioItems fills m with options as radio items, the one cur holds
// marked; a choice sets cur.
func radioItems(m *ui.Menu, cur *ui.Signal[string], options, words []string) {
	if words == nil {
		words = options
	}
	now := cur.Peek()
	for i, o := range options {
		it := m.Item(words[i])
		it.Radio(o == now)
		it.OnClick(func() { cur.Set(o) })
	}
}
