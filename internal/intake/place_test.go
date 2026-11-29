package intake

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/text/unicode/norm"
)

func temp(t *testing.T, dir, content string) string {
	t.Helper()
	f, err := TempFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, content); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if b := filepath.Base(f.Name()); !strings.HasPrefix(b, ".findbooks-") || !strings.HasSuffix(b, ".part") || filepath.Dir(f.Name()) != dir {
		t.Fatalf("temp file %s", f.Name())
	}
	return f.Name()
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func place(t *testing.T, dir, name, content string) string {
	t.Helper()
	tmp := temp(t, dir, content)
	rel, err := Place(dir, name, tmp)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, filepath.FromSlash(rel))); got != content {
		t.Fatalf("%s holds %q, want %q", rel, got, content)
	}
	if _, err := os.Lstat(tmp); !os.IsNotExist(err) {
		t.Errorf("temp file is left: %v", err)
	}
	return rel
}

func TestPlaceNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	for i, want := range []string{"А/Назва.fb2", "А/Назва (2).fb2", "А/Назва (3).fb2"} {
		if rel := place(t, dir, "А/Назва.fb2", fmt.Sprint("v", i)); rel != want {
			t.Errorf("placed %s, want %s", rel, want)
		}
	}
	if rel := place(t, dir, "А/Том.fb2.zip", "z"); rel != "А/Том.fb2.zip" {
		t.Error(rel)
	}
	if rel := place(t, dir, "А/Том.fb2.zip", "z2"); rel != "А/Том (2).fb2.zip" {
		t.Errorf("placed %s", rel)
	}
	// whatever the file system thinks of case and normalization, all stay
	place(t, dir, "А/НАЗВА.fb2", "upper")
	place(t, dir, "А/Йорж.fb2", "nfc")
	if err := os.WriteFile(filepath.Join(dir, "А", norm.NFD.String("Їжак.fb2")), []byte("old nfd"), 0o644); err != nil {
		t.Fatal(err)
	}
	place(t, dir, "А/Їжак.fb2", "new nfc")
	var all []string
	entries, _ := os.ReadDir(filepath.Join(dir, "А"))
	for _, e := range entries {
		all = append(all, read(t, filepath.Join(dir, "А", e.Name())))
	}
	slices.Sort(all)
	if want := []string{"new nfc", "nfc", "old nfd", "upper", "v0", "v1", "v2", "z", "z2"}; !slices.Equal(all, want) {
		t.Errorf("contents %q, want %q", all, want)
	}
}

func TestPlaceParallel(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := range 20 {
		tmp := temp(t, dir, fmt.Sprint(i))
		wg.Go(func() {
			if _, err := Place(dir, "А/н.fb2", tmp); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	seen := map[string]bool{}
	entries, _ := os.ReadDir(filepath.Join(dir, "А"))
	for _, e := range entries {
		seen[read(t, filepath.Join(dir, "А", e.Name()))] = true
	}
	if len(seen) != 20 {
		t.Errorf("%d books of 20", len(seen))
	}
}

func TestPlaceUnsafe(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	names := []string{"file/a.fb2"}
	if runtime.GOOS != "windows" {
		for l, to := range map[string]string{"out": outside, "in": "real", "dangling": "nowhere"} {
			if err := os.Symlink(to, filepath.Join(dir, l)); err != nil {
				t.Fatal(err)
			}
			names = append(names, l+"/a.fb2")
		}
	}
	for _, n := range names {
		if _, err := Place(dir, n, temp(t, dir, "x")); !errors.Is(err, ErrUnsafeDir) {
			t.Errorf("%s: %v", n, err)
		}
	}
	for _, n := range []string{"../a.fb2", "a.fb2", "a/b/c.fb2", "/a/b.fb2", "a/.h.fb2", "", "a/"} {
		if rel, err := Place(dir, n, temp(t, dir, "x")); err == nil {
			t.Errorf("%q placed as %s", n, rel)
		}
	}
	for _, d := range []string{outside, filepath.Join(dir, "real")} {
		if e, _ := os.ReadDir(d); len(e) != 0 {
			t.Errorf("%s got %v", d, e)
		}
	}
}

func TestPlaceWithoutLinks(t *testing.T) {
	was := link
	t.Cleanup(func() { link = was })
	link = func(string, string) error { return errors.New("links are not supported") }
	dir := t.TempDir()
	place(t, dir, "А/н.fb2", "1")
	if rel := place(t, dir, "А/н.fb2", "2"); rel != "А/н (2).fb2" || read(t, filepath.Join(dir, "А", "н.fb2")) != "1" {
		t.Errorf("placed %s", rel)
	}
	// the book never shows up in part: the name is taken empty, then filled at once
	renameWas := rename
	t.Cleanup(func() { rename = renameWas })
	rename = func(from, to string) error {
		if fi, err := os.Stat(to); err != nil || fi.Size() != 0 {
			t.Errorf("before the rename: %v, %v", fi, err)
		}
		return renameWas(from, to)
	}
	place(t, dir, "А/н.fb2", "3")
	rename = func(string, string) error { return errors.New("disk gone") }
	if _, err := Place(dir, "А/н.fb2", temp(t, dir, "4")); err == nil {
		t.Error("no error")
	}
	if e, _ := os.ReadDir(filepath.Join(dir, "А")); len(e) != 3 {
		t.Errorf("left %v", e)
	}
}

func TestPlaceUsesTheRealFolderName(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"кир", norm.NFD.String("Йорж")} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"Кир/а.fb2", "Йорж/б.fb2"} {
		rel := place(t, dir, n, "x")
		author, _, _ := strings.Cut(rel, "/")
		entries, _ := os.ReadDir(dir)
		if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == author }) {
			t.Errorf("%s: there is no folder %q", rel, author)
		}
	}
}

func TestPlaceWithoutTemp(t *testing.T) {
	dir := t.TempDir()
	if _, err := Place(dir, "А/н.fb2", filepath.Join(dir, "gone")); err == nil {
		t.Error("no error")
	}
	if e, _ := os.ReadDir(dir); len(e) != 0 {
		t.Errorf("a folder was made for nothing: %v", e)
	}
}

func TestPlaceMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no modes")
	}
	dir := t.TempDir()
	want := filepath.Join(dir, "w")
	if err := os.WriteFile(want, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	w, _ := os.Stat(want)
	got, err := os.Stat(filepath.Join(dir, filepath.FromSlash(place(t, dir, "А/н.fb2", "x"))))
	if err != nil || got.Mode() != w.Mode() {
		t.Errorf("mode %v, want %v (%v)", got.Mode(), w.Mode(), err)
	}
}

func TestCleanTemp(t *testing.T) {
	dir := t.TempDir()
	old, fresh := temp(t, dir, "o"), temp(t, dir, "f")
	others := []string{filepath.Join(dir, ".part"), filepath.Join(dir, "findbooks-1.part"), filepath.Join(dir, ".findbooks-1.fb2")}
	past := time.Now().Add(-48 * time.Hour)
	for _, p := range others {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range append(others, old) {
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatal(err)
		}
	}
	if err := CleanTemp(dir, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("the old temp file is left")
	}
	for _, p := range append(others, fresh) {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}
