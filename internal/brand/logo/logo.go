// Package logo embeds Fish's pixel-art brand assets and renders crisp
// nearest-neighbor icons for UI surfaces and the system tray.
package logo

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

//go:embed fish-logo.png
var logoPNG []byte

//go:embed fish-card.png
var cardPNG []byte

var (
	onceLogo sync.Once
	imgLogo  image.Image
	errLogo  error

	onceCard sync.Once
	imgCard  image.Image
	errCard  error
)

// LogoPNG returns the embedded transparent Fish pixel-art logo PNG bytes.
func LogoPNG() []byte { return append([]byte(nil), logoPNG...) }

// CardPNG returns the embedded square card-backed Fish app icon PNG bytes.
func CardPNG() []byte { return append([]byte(nil), cardPNG...) }

// Image decodes and caches the transparent Fish pixel-art logo.
func Image() (image.Image, error) {
	onceLogo.Do(func() {
		imgLogo, errLogo = png.Decode(bytes.NewReader(logoPNG))
	})
	return imgLogo, errLogo
}

// CardImage decodes and caches the card-backed Fish app icon.
func CardImage() (image.Image, error) {
	onceCard.Do(func() {
		imgCard, errCard = png.Decode(bytes.NewReader(cardPNG))
	})
	return imgCard, errCard
}

// DrawNearest composites src into dst at (dx, dy) scaled to (dw, dh) using
// nearest-neighbor sampling to preserve crisp pixel-art edges, multiplying
// alpha by opacity (0..1).
func DrawNearest(dst *image.NRGBA, src image.Image, dx, dy, dw, dh int, opacity float64) {
	if dst == nil || src == nil || dw <= 0 || dh <= 0 || opacity <= 0 {
		return
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	for y := 0; y < dh; y++ {
		sy := sb.Min.Y + y*sh/dh
		ty := dy + y
		if ty < dst.Bounds().Min.Y || ty >= dst.Bounds().Max.Y {
			continue
		}
		for x := 0; x < dw; x++ {
			sx := sb.Min.X + x*sw/dw
			tx := dx + x
			if tx < dst.Bounds().Min.X || tx >= dst.Bounds().Max.X {
				continue
			}
			c := color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA)
			if c.A == 0 {
				continue
			}
			a := math.Min(1, (float64(c.A)/255.0)*opacity)
			c.A = uint8(math.Round(a * 255))
			dst.SetNRGBA(tx, ty, c)
		}
	}
}

// DrawSilhouetteNearest composites the alpha silhouette of src into dst using
// a single monochrome ink color (for macOS template icons or tinted badges).
func DrawSilhouetteNearest(dst *image.NRGBA, src image.Image, dx, dy, dw, dh int, rgb uint8, opacity float64) {
	if dst == nil || src == nil || dw <= 0 || dh <= 0 || opacity <= 0 {
		return
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	for y := 0; y < dh; y++ {
		sy := sb.Min.Y + y*sh/dh
		ty := dy + y
		if ty < dst.Bounds().Min.Y || ty >= dst.Bounds().Max.Y {
			continue
		}
		for x := 0; x < dw; x++ {
			sx := sb.Min.X + x*sw/dw
			tx := dx + x
			if tx < dst.Bounds().Min.X || tx >= dst.Bounds().Max.X {
				continue
			}
			_, _, _, a32 := src.At(sx, sy).RGBA()
			if a32 == 0 {
				continue
			}
			a := math.Min(1, (float64(a32)/65535.0)*opacity)
			dst.SetNRGBA(tx, ty, color.NRGBA{R: rgb, G: rgb, B: rgb, A: uint8(math.Round(a * 255))})
		}
	}
}

// TrayPNG renders a square size×size tray icon PNG. When template is true, a
// monochrome ink silhouette is drawn (rgb=255 for white, 0 for black); when
// false, the full-color pixel-art Fish logo is rendered.
func TrayPNG(size int, on, template, white bool) []byte {
	if size <= 0 {
		size = 36
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	src, err := Image()
	if err == nil {
		op := 1.0
		if !on {
			op = 0.45
		}
		pad := max(1, size/18)
		inner := max(1, size-2*pad)
		if template {
			var rgb uint8
			if white {
				rgb = 255
			}
			DrawSilhouetteNearest(dst, src, pad, pad, inner, inner, rgb, op)
		} else {
			DrawNearest(dst, src, pad, pad, inner, inner, op)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, dst)
	return buf.Bytes()
}
