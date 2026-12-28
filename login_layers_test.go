package main

import "testing"

func TestHasRunAsAdmin(t *testing.T) {
	for v, want := range map[string]bool{
		"~ RUNASADMIN":                     true,
		"~ WIN8RTM RUNASADMIN":             true,
		"runasadmin":                       true,
		"~ HIGHDPIAWARE":                   false,
		"~ RUNASADMINX":                    false,
		"":                                 false,
		"~ DISABLEDXMAXIMIZEDWINDOWEDMODE": false,
	} {
		if got := hasRunAsAdmin(v); got != want {
			t.Errorf("hasRunAsAdmin(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestLayerIsExe(t *testing.T) {
	paths := []string{`C:\Users\a\scoop\apps\fishline\current\fishline.exe`, `C:\Users\a\scoop\apps\fishline\0.4.12\fishline.exe`}
	if !layerIsExe(`c:\users\a\scoop\apps\fishline\0.4.12\FISHLINE.EXE`, paths) {
		t.Error("a path in other case is the same program")
	}
	if layerIsExe(`C:\Users\a\scoop\shims\fishline.exe`, paths) {
		t.Error("the shim is another program")
	}
	if layerIsExe("", []string{""}) {
		t.Error("an empty path matches nothing")
	}
}
