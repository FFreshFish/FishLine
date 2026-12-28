package main

// Fish's logo: embedded crisp pixel-art PNG assets from internal/brand/logo,
// rendered with nearest-neighbor scaling so edges stay razor sharp across
// desktop, mobile, and system tray surfaces.

import (
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fish/fish/internal/brand"
	brandlogo "github.com/fish/fish/internal/brand/logo"
)

var (
	fishLogoOnce sync.Once
	fishLogoBmp  *ui.Bitmap
	fishCardOnce sync.Once
	fishCardBmp  *ui.Bitmap
)

func getFishLogoBitmap() *ui.Bitmap {
	fishLogoOnce.Do(func() {
		if img, err := brandlogo.Image(); err == nil && img != nil {
			fishLogoBmp = ui.NewBitmap(img).Pixelated()
		}
	})
	return fishLogoBmp
}

func getFishCardBitmap() *ui.Bitmap {
	fishCardOnce.Do(func() {
		if img, err := brandlogo.CardImage(); err == nil && img != nil {
			fishCardBmp = ui.NewBitmap(img).Pixelated()
		}
	})
	return fishCardBmp
}

// logoTile is the app's icon tile inside the window (Settings > About, etc.).
func logoTile(_ *pal, size float32) ui.Element {
	box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size*.225), style.Overflow(style.Clip)).AccessHidden(true)
	if bmp := getFishCardBitmap(); bmp != nil {
		return box.Children(func() {
			ui.Image(bmp).Fit(ui.Cover).Style(style.Width(size), style.Height(size)).AccessHidden(true)
		})
	}
	return box
}

// logoMark renders the transparent pixel-art Fish logo at height h.
func logoMark(_ style.Color, h float32) ui.Element {
	box := ui.Box().Style(style.Width(h), style.Height(h), style.NoShrink(true)).Role(ui.RoleImage).Label(brand.Name)
	if bmp := getFishLogoBitmap(); bmp != nil {
		return box.Children(func() {
			ui.Image(bmp).Fit(ui.Contain).Style(style.Width(h), style.Height(h)).AccessHidden(true)
		})
	}
	return box
}

// logoDraw paints the pixel-art Fish logo inside r (used by splash/fallback).
func logoDraw(pt *ui.Painter, r ui.Rect, _ style.Color) {
	if bmp := getFishLogoBitmap(); bmp != nil {
		pt.Image(bmp, r, ui.Contain)
	}
}
