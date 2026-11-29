package web

import (
	"maps"
	"regexp"
	"slices"
	"testing"
)

func TestPageTextKeys(t *testing.T) {
	used := map[string]bool{}
	for file, re := range map[string]string{
		"app.js":     `\bt\("(\w+)"`,
		"add.js":     `\bt\("(\w+)"`,
		"phone.js":   `\bt\("(\w+)"`,
		"index.html": `data-t(?:-[a-z]+)?="(\w+)"`,
	} {
		b, err := staticFiles.ReadFile("static/" + file)
		if err != nil {
			t.Fatal(err)
		}
		ms := regexp.MustCompile(re).FindAllSubmatch(b, -1)
		if len(ms) == 0 {
			t.Errorf("%s uses no texts", file)
		}
		for _, m := range ms {
			used[string(m[1])] = true
		}
	}
	for id := range used {
		if _, ok := texts[id]; !ok {
			t.Errorf("text %q is used but not defined", id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(texts)) {
		if !used[id] {
			t.Errorf("text %q is defined but not used", id)
		}
	}
}

func TestStaticServed(t *testing.T) {
	e := newEnv(t, Deps{})
	for p, want := range map[string]string{
		"/": "text/html; charset=utf-8", "/app.js": "text/javascript; charset=utf-8", "/add.js": "text/javascript; charset=utf-8",
		"/phone.js": "text/javascript; charset=utf-8", "/logic.js": "text/javascript; charset=utf-8", "/style.css": "text/css; charset=utf-8", "/icon.svg": "image/svg+xml",
	} {
		w := e.get(p)
		if w.Code != 200 || w.Header().Get("Content-Type") != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %v", p, w.Code, w.Header())
		}
	}
}
