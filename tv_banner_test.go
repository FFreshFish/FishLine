package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tvBanner is Android TV's launcher banner of the mygo build (mygo.json's
// android.tvBanner): the FishLine pixel-art logo centered on 320 by 180 dp.
const tvBanner = "assets/android/tv_banner.xml"

// TestTVBanner verifies the Android TV banner matches FishLine's vector format.
func TestTVBanner(t *testing.T) {
	got, err := os.ReadFile(filepath.FromSlash(tvBanner))
	if err != nil {
		t.Fatalf("read %s: %v", tvBanner, err)
	}
	s := string(got)
	for _, want := range []string{
		`android:viewportWidth="320"`,
		`android:viewportHeight="180"`,
		`#F4F8FF`,
		`<path android:fillColor=`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("%s missing %q", tvBanner, want)
		}
	}
}
