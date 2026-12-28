package pack

import "testing"

// Only a plainly written address under the index's directory, at its https
// origin, is a gallery file; one that leads there written any other way is
// still the gallery's, so that it is not fetched as an ordinary link.
func TestCatalogIn(t *testing.T) {
	const file = "files/notion-1.0.0.yaml"
	g := &Catalog{}
	for _, tc := range []struct {
		link string
		rel  string
		in   bool
	}{
		{"https://fishline.dev/packs/" + file, file, true},
		{"HTTPS://FishLine.dev:443/packs/" + file, file, true},
		{"https://fishline.dev/packs/" + file + "?from=page#top", file, true},
		{"https://fishline.dev/packs/notes.yaml", "notes.yaml", true},

		// Leads into the gallery, oddly written.
		{"https://fishline.dev/packs/../packs/" + file, "", true},
		{"https://fishline.dev/skins/../packs/" + file, "", true},
		{"https://fishline.dev/packs/files/%2e%2e/" + file, "", true},
		{"https://fishline.dev/%70acks/" + file, "", true},
		{"https://fishline.dev/packs/files%2Fnotion-1.0.0.yaml", "", true},
		{"https://fishline.dev//packs/" + file, "", true},
		{`https://fishline.dev/packs\` + file, "", true},
		{"https://fishline.dev./packs/" + file, "", true},
		{"https://ｆishline.dev/packs/" + file, "", true},

		// Not the gallery.
		{"https://fishline.dev/packs/../evil/" + file, "", false},
		{"https://fishline.dev/packs/%2e%2e/evil/" + file, "", false},
		{"https://fishline.dev/packs-evil/" + file, "", false},
		{"https://fishline.dev/evil/packs/" + file, "", false},
		{"https://fishline.dev.evil.example/packs/" + file, "", false},
		{"https://evil-fishline.dev/packs/" + file, "", false},
		{"https://www.fishline.dev/packs/" + file, "", false},
		{"https://bоwel.dev/packs/" + file, "", false}, // a Cyrillic о
		{"https://fishline.dev@evil.example/packs/" + file, "", false},
		{"https://me@fishline.dev/packs/" + file, "", false},
		{"https://fishline.dev:8443/packs/" + file, "", false},
		{"http://fishline.dev/packs/" + file, "", false},
		{"https://evil.example/?u=https://fishline.dev/packs/" + file, "", false},
		{"/packs/" + file, "", false},
	} {
		if rel, in := g.In(tc.link); rel != tc.rel || in != tc.in {
			t.Errorf("%s: %q %v, want %q %v", tc.link, rel, in, tc.rel, tc.in)
		}
	}
	dev := &Catalog{IndexURL: "https://localhost:9443/g/index.json"}
	if rel, in := dev.In("https://localhost:9443/g/" + file); rel != file || !in {
		t.Errorf("another gallery's: %q %v", rel, in)
	}
	if _, in := dev.In("https://fishline.dev/packs/" + file); in {
		t.Error("fishline.dev's file is another gallery's")
	}
	if _, in := (&Catalog{IndexURL: "http://localhost/g/index.json"}).In("https://localhost/g/" + file); in {
		t.Error("an http gallery has https files")
	}
}

// The entry is found by its id, hyphens and digits in it, whatever version
// the address names.
func TestCatalogAt(t *testing.T) {
	g := &Catalog{}
	idx := &Index{Packs: []Entry{{ID: "games"}, {ID: "games-voice"}, {ID: "games-2"}}}
	for name, want := range map[string]string{
		"games-1.0.0":          "games",
		"games-voice-1.0.0":    "games-voice",
		"games-2-0.9.1":        "games-2",
		"games-1.0.0-rc.1":     "games",
		"games-voice-9.9.9":    "games-voice",
		"games":                "",
		"games-":               "",
		"games-1.0":            "",
		"games-v1.0.0":         "",
		"games-chat-1.0.0":     "",
		"Games-1.0.0":          "",
		"sub/games-1.0.0":      "",
		"games-1.0.0.yaml/a-1": "",
	} {
		e, ok := g.At(idx, "https://fishline.dev/packs/files/"+name+".yaml")
		if ok != (want != "") || e.ID != want {
			t.Errorf("%s: %q, want %q", name, e.ID, want)
		}
	}
	for _, link := range []string{"https://fishline.dev/packs/games-1.0.0.yaml", "https://evil.example/packs/files/games-1.0.0.yaml", "https://fishline.dev/packs/files/../files/games-1.0.0.yaml"} {
		if e, ok := g.At(idx, link); ok {
			t.Errorf("%s is %s", link, e.ID)
		}
	}
	if _, ok := g.At(nil, "https://fishline.dev/packs/files/games-1.0.0.yaml"); ok {
		t.Error("found in no index")
	}
}
