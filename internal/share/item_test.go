package share

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func prepare(t *testing.T, path, name, inner, dir string) *Item {
	t.Helper()
	it, err := Prepare(context.Background(), path, name, inner, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { it.Close() })
	return it
}

func content(t *testing.T, it *Item) []byte {
	t.Helper()
	b, err := io.ReadAll(io.NewSectionReader(it, 0, it.Size))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func count(t *testing.T, dir string) int {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return len(es)
}

func TestPrepareOriginal(t *testing.T) {
	p, dir := write(t, "b.epub", []byte("книга")), filepath.Join(t.TempDir(), "share")
	it := prepare(t, p, "А - Б.epub", "", dir)
	if it.Name != "А - Б.epub" || it.Size != 10 || string(content(t, it)) != "книга" {
		t.Errorf("item = %+v", it)
	}
	if got, err := it.CopyPath(); err != nil || got != p {
		t.Errorf("CopyPath = %q, %v", got, err)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("share folder was made: %v", err)
	}
	other := write(t, "o", []byte("інша книга"))
	if err := os.Rename(other, p); err != nil {
		t.Fatal(err)
	}
	if string(content(t, it)) != "книга" {
		t.Error("reads the file that replaced the book")
	}
	if _, err := it.CopyPath(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("CopyPath of a replaced file: %v", err)
	}
}

func TestPrepareRefuses(t *testing.T) {
	p := write(t, "b.epub", []byte("x"))
	ln := filepath.Join(t.TempDir(), "l")
	if err := os.Symlink(p, ln); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{filepath.Dir(p), ln, p + "x"} {
		for _, inner := range []string{"", "a.fb2"} {
			dir := t.TempDir()
			if it, err := Prepare(context.Background(), bad, "n", inner, dir); err == nil {
				it.Close()
				t.Errorf("%s: prepared", bad)
			}
			if count(t, dir) != 0 {
				t.Errorf("%s: left files", bad)
			}
		}
	}
}

func TestPrepareZip(t *testing.T) {
	data := make([]byte, 300<<10)
	rand.Read(data)
	p, dir := write(t, "b.fb2", data), filepath.Join(t.TempDir(), "share")
	before, _ := os.Stat(p)
	it := prepare(t, p, "Ї - Ґ.fb2.zip", "Ї - Ґ.fb2", dir)
	two := prepare(t, p, "Ї - Ґ.fb2.zip", "Ї - Ґ.fb2", dir)
	raw := content(t, it)
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "Ї - Ґ.fb2" || zr.File[0].NonUTF8 || zr.File[0].Method != zip.Deflate {
		t.Fatalf("entries = %+v", zr.File)
	}
	r, _ := zr.File[0].Open()
	if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, data) {
		t.Errorf("content differs: %v", err)
	}
	after, _ := os.Stat(p)
	if b, _ := os.ReadFile(p); !bytes.Equal(b, data) || !after.ModTime().Equal(before.ModTime()) {
		t.Error("the book was changed")
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Errorf("share folder mode = %v", fi.Mode())
	}
	a, _ := it.CopyPath()
	b, _ := two.CopyPath()
	if a == b || filepath.Base(a) != "Ї - Ґ.fb2.zip" || filepath.Base(b) != "Ї - Ґ.fb2.zip" {
		t.Errorf("paths %q and %q", a, b)
	}
}

type failing struct {
	r     io.Reader
	after int
}

func (f *failing) Read(p []byte) (int, error) {
	if f.after <= 0 {
		return 0, errors.New("the disk is gone")
	}
	n, err := f.r.Read(p[:min(len(p), f.after)])
	f.after -= n
	return n, err
}

func TestPrepareZipFails(t *testing.T) {
	p, dir := write(t, "b.fb2", make([]byte, 100<<10)), t.TempDir()
	orig := source
	t.Cleanup(func() { source = orig })
	source = func(r io.Reader) io.Reader { return &failing{r, 5000} }
	if _, err := Prepare(context.Background(), p, "n.fb2.zip", "n.fb2", dir); err == nil {
		t.Error("a failed read is not an error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	source = func(r io.Reader) io.Reader { cancel(); return r }
	if _, err := Prepare(ctx, p, "n.fb2.zip", "n.fb2", dir); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
	if count(t, dir) != 0 {
		t.Error("left files")
	}
}

func TestItemClose(t *testing.T) {
	p, dir := write(t, "b.fb2", []byte("x")), t.TempDir()
	it := prepare(t, p, "n.fb2.zip", "n.fb2", dir)
	if it.Close(); count(t, dir) != 0 {
		t.Error("a packed book that nobody copied stayed")
	}
	if err := it.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if _, err := it.CopyPath(); err == nil {
		t.Error("CopyPath after Close gives a path that is gone")
	}
	it = prepare(t, p, "n.fb2.zip", "n.fb2", dir)
	got, _ := it.CopyPath()
	it.Close()
	if _, err := os.Stat(got); err != nil {
		t.Errorf("the copied book is gone: %v", err)
	}
	o := prepare(t, p, "n.fb2", "", dir)
	o.Close()
	if _, err := os.Stat(p); err != nil {
		t.Errorf("the original is gone: %v", err)
	}
}

func TestClean(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "share")
	if err := Clean(dir, time.Hour); err != nil {
		t.Errorf("no folder: %v", err)
	}
	mk := func(parts ...string) string {
		p := filepath.Join(parts...)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
		return p
	}
	old := mk(dir, "share-1", "a.fb2.zip")
	young := mk(dir, "share-2", "a.fb2.zip")
	foreign := mk(dir, "other", "a.txt")
	file := mk(dir, "share-3")
	outside := mk(root, "books", "b.fb2")
	link := filepath.Join(dir, "share-4")
	nested := mk(dir, "share-5", "sub", "c.txt")
	inner := filepath.Join(dir, "share-6", "l")
	os.MkdirAll(filepath.Dir(inner), 0o755)
	if os.Symlink(filepath.Dir(outside), link) != nil || os.Symlink(outside, inner) != nil {
		t.Skip("no links")
	}
	past := time.Now().Add(-25 * time.Hour)
	for _, d := range []string{filepath.Dir(old), filepath.Dir(foreign), file, filepath.Dir(filepath.Dir(nested)), filepath.Dir(inner), filepath.Dir(outside)} {
		os.Chtimes(d, past, past)
	}
	Clean(dir, 24*time.Hour)
	if _, err := os.Lstat(filepath.Dir(old)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the old copy stayed")
	}
	for _, p := range []string{young, foreign, file, outside, link, nested} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s was removed", p)
		}
	}
}
