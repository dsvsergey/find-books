package intake

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"findbooks/internal/platform"
)

func TestListDownloads(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	put := func(rel string, age time.Duration) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	for i, rel := range []string{"c/d/e/deep3.mobi", "a.fb2", "B.EPUB", "x.zip", "y.fb2.zip", "c/one.pdf", "c/d/two.djvu"} {
		put(rel, time.Duration(i+1)*time.Hour)
	}
	for _, rel := range []string{"n.txt.crdownload", "n.part", "n.exe", ".hid.fb2", ".dir/h.fb2", "App.app/Contents/r.fb2", "c/d/e/f/deep4.fb2"} {
		put(rel, time.Hour)
	}
	put("fresh.fb2", 2*time.Second)
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(dir, "a.fb2"), filepath.Join(dir, "l.fb2")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(dir, filepath.Join(dir, "loop")); err != nil {
			t.Fatal(err)
		}
	}
	items, err := ListDownloads(t.Context(), dir, now)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	ids := map[string]bool{}
	for _, i := range items {
		names = append(names, i.Name)
		ids[i.ID] = true
		if len(i.ID) < 16 || i.Size != 1 || filepath.Base(i.Path) != i.Name || !i.Unchanged() {
			t.Errorf("item %+v", i)
		}
	}
	if want := []string{"deep3.mobi", "a.fb2", "B.EPUB", "x.zip", "y.fb2.zip", "one.pdf", "two.djvu"}; !slices.Equal(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
	if len(ids) != len(items) {
		t.Error("ids repeat")
	}
	if err := os.WriteFile(items[1].Path, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(items[2].Path); err != nil {
		t.Fatal(err)
	}
	if items[1].Unchanged() || items[2].Unchanged() || !items[3].Unchanged() {
		t.Error("Unchanged is wrong")
	}
}

func TestListDownloadsLimits(t *testing.T) {
	was := maxDownloads
	maxDownloads = 50
	t.Cleanup(func() { maxDownloads = was })
	dir, old := t.TempDir(), time.Now().Add(time.Minute)
	for i := range 60 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i, ".fb2")), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if items, err := ListDownloads(t.Context(), dir, old); err != nil || len(items) != 50 {
		t.Errorf("%d items, %v", len(items), err)
	}
	if _, err := ListDownloads(t.Context(), filepath.Join(dir, "none"), old); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	if items, err := ListDownloads(t.Context(), dir, old); err != nil || len(items) != 50 {
		t.Errorf("a locked subfolder: %d, %v", len(items), err)
	}
	if _, err := ListDownloads(t.Context(), locked, old); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("locked: %v", err)
	}
}

func TestDataless(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(p)
	if err != nil || platform.Dataless(fi) {
		t.Errorf("a plain file is dataless (%v)", err)
	}
	if d, err := platform.DownloadsDir(); err != nil || filepath.Base(d) != "Downloads" {
		t.Errorf("DownloadsDir = %s, %v", d, err)
	}
}
