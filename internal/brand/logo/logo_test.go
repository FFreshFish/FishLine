package logo

import (
	"bytes"
	"image/png"
	"testing"
)

func TestEmbeddedLogosDecode(t *testing.T) {
	img, err := Image()
	if err != nil {
		t.Fatalf("Image() failed: %v", err)
	}
	if img.Bounds().Dx() != 192 || img.Bounds().Dy() != 192 {
		t.Fatalf("unexpected logo bounds: %v", img.Bounds())
	}
	card, err := CardImage()
	if err != nil {
		t.Fatalf("CardImage() failed: %v", err)
	}
	if card.Bounds().Dx() != 192 || card.Bounds().Dy() != 192 {
		t.Fatalf("unexpected card bounds: %v", card.Bounds())
	}
}

func TestTrayPNGRenders(t *testing.T) {
	for _, tc := range []struct {
		name            string
		on, tpl, white  bool
	}{
		{"color-on", true, false, false},
		{"color-off", false, false, false},
		{"tpl-on-black", true, true, false},
		{"tpl-off-white", false, true, true},
	} {
		raw := TrayPNG(36, tc.on, tc.tpl, tc.white)
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s decode failed: %v", tc.name, err)
		}
		if img.Bounds().Dx() != 36 || img.Bounds().Dy() != 36 {
			t.Fatalf("%s unexpected size: %v", tc.name, img.Bounds())
		}
		nonEmpty := 0
		for y := 0; y < 36; y++ {
			for x := 0; x < 36; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					nonEmpty++
				}
			}
		}
		if nonEmpty < 200 {
			t.Fatalf("%s looks empty (%d opaque pixels)", tc.name, nonEmpty)
		}
	}
}
