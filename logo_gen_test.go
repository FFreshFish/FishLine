package main

import (
	"image"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/FFreshFish/FishLine/internal/brand"
	brandlogo "github.com/FFreshFish/FishLine/internal/brand/logo"
)

// TestLogoIcons writes the tray's icons to $FISHLINE_ICONS when set:
// go test -run TestLogoIcons.
func TestLogoIcons(t *testing.T) {
	dir := os.Getenv(brand.EnvIcons)
	if dir == "" {
		t.Skip(brand.EnvIcons + " not set")
	}
	for on, name := range map[bool]string{false: "off", true: "on"} {
		for white, ink := range map[bool]string{false: "", true: "-white"} {
			if err := os.WriteFile(filepath.Join(dir, "tray-"+name+ink+".png"), trayIcon(on, white), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Verify color tray icon output too.
	if raw := brandlogo.TrayPNG(36, true, false, false); len(raw) == 0 {
		t.Fatal("empty color tray PNG")
	}
}

func TestLogoGrainsPopulate(t *testing.T) {
	dots := logoGrains()
	if len(dots) < 50 {
		t.Fatalf("expected >= 50 logo dots from FishLine pixel-art logo, got %d", len(dots))
	}
	for _, d := range dots {
		if math.IsNaN(float64(d.x)) || math.IsNaN(float64(d.y)) {
			t.Fatalf("NaN dot in logoGrains: %+v", d)
		}
	}
	// Sanity-check unused import guard in case future icon export tests are added.
	_ = image.Rect
	_ = rand.New
}
