package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func reset(t *testing.T) string {
	t.Helper()
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(p)
	t.Cleanup(func() { os.Remove(p) })
	return p
}

func TestLoadMissing(t *testing.T) {
	reset(t)
	c, err := Load()
	if err != nil || c != (Config{}) {
		t.Fatalf("Load() = %+v, %v", c, err)
	}
}

func TestLoadCorrupt(t *testing.T) {
	p := reset(t)
	for _, data := range []string{"", "{not json", `{"lang": 7}`} {
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if c, err := Load(); err != nil || c != (Config{}) {
			t.Errorf("Load(%q) = %+v, %v", data, c, err)
		}
	}
}

func TestSaveLoad(t *testing.T) {
	p := reset(t)
	if err := Save(Config{Lang: "uk"}); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil || c.Lang != "uk" {
		t.Fatalf("Load() = %+v, %v", c, err)
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	for _, e := range entries {
		if e.Name() != "config.json" && filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestZipForPhone(t *testing.T) {
	reset(t)
	if c, _ := Load(); !c.ZipForPhone() {
		t.Error("without a file: want zip")
	}
	if err := Save(Config{Lang: "uk", MainDir: "/b"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := Load(); !c.ZipForPhone() {
		t.Error("without the field: want zip")
	}
	no := false
	if err := Update(func(c *Config) { c.PhoneZip = &no }); err != nil {
		t.Fatal(err)
	}
	c, _ := Load()
	if c.ZipForPhone() || c.Lang != "uk" || c.MainDir != "/b" {
		t.Errorf("after the choice: %+v", c)
	}
}

func TestUpdateParallel(t *testing.T) {
	reset(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			Update(func(c *Config) {
				if i%2 == 0 {
					c.Lang += "x"
				} else {
					c.MainDir += "y"
				}
			})
		})
	}
	wg.Wait()
	if c, _ := Load(); len(c.Lang) != 10 || len(c.MainDir) != 10 {
		t.Errorf("a change was lost: %+v", c)
	}
}
