package libman

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"findbooks/internal/config"
	"findbooks/internal/index"
)

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func same(t *testing.T, a, b string) {
	t.Helper()
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	if err1 != nil || err2 != nil || !os.SameFile(x, y) {
		t.Errorf("%s is not %s (%v, %v)", a, b, err1, err2)
	}
}

func libs(t *testing.T, st *index.Store) []index.Library {
	t.Helper()
	ls, err := st.Libraries()
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func TestMainDirDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if d, err := MainDir(config.Config{}); err != nil || d != filepath.Join(home, "Книги") {
		t.Errorf("MainDir = %s, %v", d, err)
	}
	if d, err := MainDir(config.Config{MainDir: "/x/y"}); err != nil || d != "/x/y" {
		t.Errorf("MainDir = %s, %v", d, err)
	}
}

func TestOpenMainCreatesOnce(t *testing.T) {
	skipUnlessDarwin(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	st := newStore(t)
	m, err := OpenMain(st, config.Config{})
	if err != nil || !m.New || m.Library.Name != "Книги" || m.Prefix != "" {
		t.Fatalf("OpenMain = %+v, %v", m, err)
	}
	same(t, m.Dir, filepath.Join(home, "Книги"))
	again, err := OpenMain(st, config.Config{})
	if err != nil || again.New || again.Library.ID != m.Library.ID || len(libs(t, st)) != 1 {
		t.Errorf("again: %+v, %v, %d libraries", again, err, len(libs(t, st)))
	}
}

func TestOpenMainInsideLibrary(t *testing.T) {
	skipUnlessDarwin(t)
	st := newStore(t)
	root := t.TempDir()
	outer := mkdir(t, root, "Бібліотека")
	mkdir(t, root, "Бібліотека2")
	inner := mkdir(t, outer, "a", "b")
	lib, _, err := Register(st, outer, "")
	if err != nil {
		t.Fatal(err)
	}
	for dir, prefix := range map[string]string{outer: "", inner: "a/b"} {
		m, err := OpenMain(st, config.Config{MainDir: dir})
		if err != nil || m.New || m.Library.ID != lib.ID || m.Prefix != prefix {
			t.Errorf("%s: %+v, %v", dir, m, err)
			continue
		}
		same(t, m.Dir, dir)
		same(t, m.Root, outer)
	}
	// the nearest library wins; a name that only starts alike is another folder
	near, _, err := Register(st, filepath.Join(outer, "a"), "")
	if err != nil {
		t.Fatal(err)
	}
	if m, err := OpenMain(st, config.Config{MainDir: inner}); err != nil || m.Library.ID != near.ID || m.Prefix != "b" {
		t.Errorf("nested: %+v, %v", m, err)
	}
	if m, err := OpenMain(st, config.Config{MainDir: filepath.Join(root, "Бібліотека2")}); err != nil || !m.New || m.Library.Name != "Бібліотека2" {
		t.Errorf("sibling: %+v, %v", m, err)
	}
}

func TestOpenMainNameTaken(t *testing.T) {
	skipUnlessDarwin(t)
	st := newStore(t)
	if _, err := st.AddLibrary("Книги", "V", "D", "r"); err != nil {
		t.Fatal(err)
	}
	if m, err := OpenMain(st, config.Config{MainDir: mkdir(t, t.TempDir(), "Книги")}); err != nil || m.Library.Name != "Книги (2)" {
		t.Errorf("%+v, %v", m, err)
	}
}

func TestCheckMain(t *testing.T) {
	root := t.TempDir()
	calibre := mkdir(t, root, "Calibre")
	if err := os.WriteFile(filepath.Join(calibre, "metadata.db"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]error{
		calibre: ErrCalibre, mkdir(t, calibre, "Автор"): ErrCalibre, mkdir(t, calibre, "a", "b"): ErrCalibre,
		filepath.Join(calibre, "new"): ErrCalibre, file: ErrNotDir,
		mkdir(t, root, "ok"): nil, filepath.Join(root, "new"): nil,
	} {
		if err := CheckMain(dir); !errors.Is(err, want) {
			t.Errorf("CheckMain(%s) = %v, want %v", dir, err, want)
		}
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(calibre, link); err == nil {
		if err := CheckMain(link); !errors.Is(err, ErrCalibre) {
			t.Errorf("through a link: %v", err)
		}
		if err := CheckMain(filepath.Join(link, "new")); !errors.Is(err, ErrCalibre) {
			t.Errorf("new folder through a link: %v", err)
		}
	}
	if _, err := OpenMain(newStore(t), config.Config{MainDir: calibre}); !errors.Is(err, ErrCalibre) {
		t.Errorf("OpenMain in Calibre: %v", err)
	}
}

func TestSetMain(t *testing.T) {
	skipUnlessDarwin(t)
	if err := config.Save(config.Config{Lang: "uk"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SetMain(dir); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load()
	if err != nil || c.Lang != "uk" || c.MainDir != dir || c.MainVolume == "" {
		t.Errorf("config %+v, %v", c, err)
	}
	if m, err := OpenMain(newStore(t), c); err != nil || !m.New {
		t.Errorf("%+v, %v", m, err)
	}
	if err := SetMain(filepath.Join(dir, "none")); err == nil {
		t.Error("a missing folder was set")
	}
	if now, _ := config.Load(); now != c {
		t.Errorf("config changed to %+v", now)
	}
}

func TestMainFolderVanishes(t *testing.T) {
	skipUnlessDarwin(t)
	st := newStore(t)
	parent := t.TempDir()
	gone := filepath.Join(parent, "disk", "Книги")
	for name, c := range map[string]config.Config{
		"no disk":    {MainDir: gone, MainVolume: "V"},
		"no folder":  {MainDir: filepath.Join(parent, "Книги"), MainVolume: "V"},
		"other disk": {MainDir: mkdir(t, parent, "stale"), MainVolume: "SOME-OTHER-DISK"},
	} {
		if m, err := OpenMain(st, c); !errors.Is(err, ErrMainOffline) {
			t.Errorf("%s: %+v, %v", name, m, err)
		}
	}
	for _, p := range []string{filepath.Join(parent, "disk"), filepath.Join(parent, "Книги")} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			t.Errorf("%s was created", p)
		}
	}
	if n := len(libs(t, st)); n != 0 {
		t.Errorf("%d libraries registered", n)
	}
}

func TestPeekMain(t *testing.T) {
	skipUnlessDarwin(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	if d, err := PeekMain(config.Config{}); err != nil || d != filepath.Join(home, "Книги") {
		t.Errorf("default: %s, %v", d, err)
	}
	if _, err := os.Lstat(filepath.Join(home, "Книги")); !os.IsNotExist(err) {
		t.Error("PeekMain created the folder")
	}
	here := mkdir(t, home, "x")
	calibre := mkdir(t, home, "c")
	if err := os.WriteFile(filepath.Join(calibre, "metadata.db"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]error{here: nil, filepath.Join(home, "gone"): ErrMainOffline, filepath.Join(home, "gone", "deep"): ErrMainOffline, calibre: ErrCalibre} {
		if d, err := PeekMain(config.Config{MainDir: dir}); d != dir || !errors.Is(err, want) {
			t.Errorf("%s: %s, %v, want %v", dir, d, err, want)
		}
	}
	if _, err := PeekMain(config.Config{MainDir: here, MainVolume: "OTHER"}); !errors.Is(err, ErrMainOffline) {
		t.Errorf("other disk: %v", err)
	}
}

func TestOpenMainAtOnce(t *testing.T) {
	skipUnlessDarwin(t)
	st := newStore(t)
	dir := mkdir(t, t.TempDir(), "Книги")
	var wg sync.WaitGroup
	fresh := make(chan bool, 40)
	for range 40 {
		wg.Go(func() {
			m, err := OpenMain(st, config.Config{MainDir: dir})
			if err != nil {
				t.Error(err)
			}
			fresh <- m.New
		})
	}
	wg.Wait()
	close(fresh)
	n := 0
	for f := range fresh {
		if f {
			n++
		}
	}
	if len(libs(t, st)) != 1 || n != 1 {
		t.Errorf("%d libraries, %d of them new", len(libs(t, st)), n)
	}
}
