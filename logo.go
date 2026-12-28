package main

// FishLine's logo: embedded crisp pixel-art PNG assets from internal/brand/logo,
// rendered with nearest-neighbor scaling so edges stay razor sharp across
// desktop, mobile, and system tray surfaces.

import (
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/brand"
	brandlogo "github.com/FFreshFish/FishLine/internal/brand/logo"
)

var (
	fishlineLogoOnce sync.Once
	fishlineLogoBmp  *ui.Bitmap
	fishlineCardOnce sync.Once
	fishlineCardBmp  *ui.Bitmap
)

func getFishLineLogoBitmap() *ui.Bitmap {
	fishlineLogoOnce.Do(func() {
		if img, err := brandlogo.Image(); err == nil && img != nil {
			fishlineLogoBmp = ui.NewBitmap(img).Pixelated()
		}
	})
	return fishlineLogoBmp
}

func getFishLineCardBitmap() *ui.Bitmap {
	fishlineCardOnce.Do(func() {
		if img, err := brandlogo.CardImage(); err == nil && img != nil {
			fishlineCardBmp = ui.NewBitmap(img).Pixelated()
		}
	})
	return fishlineCardBmp
}

// logoTile is the app's icon tile inside the window (Settings > About, etc.).
func logoTile(_ *pal, size float32) ui.Element {
	box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size*.225), style.Overflow(style.Clip)).AccessHidden(true)
	if bmp := getFishLineCardBitmap(); bmp != nil {
		return box.Children(func() {
			ui.Image(bmp).Fit(ui.Cover).Style(style.Width(size), style.Height(size)).AccessHidden(true)
		})
	}
	return box
}

// logoMark renders the transparent pixel-art FishLine logo at height h.
func logoMark(_ style.Color, h float32) ui.Element {
	box := ui.Box().Style(style.Width(h), style.Height(h), style.NoShrink(true)).Role(ui.RoleImage).Label(brand.Name)
	if bmp := getFishLineLogoBitmap(); bmp != nil {
		return box.Children(func() {
			ui.Image(bmp).Fit(ui.Contain).Style(style.Width(h), style.Height(h)).AccessHidden(true)
		})
	}
	return box
}

// logoDraw paints the pixel-art FishLine logo inside r (used by splash/fallback).
func logoDraw(pt *ui.Painter, r ui.Rect, _ style.Color) {
	if bmp := getFishLineLogoBitmap(); bmp != nil {
		pt.Image(bmp, r, ui.Contain)
	}
}
