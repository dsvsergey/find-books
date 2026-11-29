package scan

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"findbooks/internal/index"
)

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func stored(t *testing.T, st *index.Store, lib index.Library) (rels []string) {
	t.Helper()
	fs, err := st.Files(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	for r := range fs {
		rels = append(rels, r)
	}
	slices.Sort(rels)
	return rels
}

func TestAddFiles(t *testing.T) {
	st, lib, root := setup(t)
	if _, err := Run(t.Context(), st, lib.ID, root, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetExtractVersion(lib.ID, 2); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkScanned(lib.ID, time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	before := stored(t, st, lib)
	gone := "Бойцов - Рассказы.txt"
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".txt" {
			gone = e.Name()
		}
	}
	if err := os.Remove(filepath.Join(root, gone)); err != nil {
		t.Fatal(err)
	}
	novel := fixture(t, "novel.fb2")
	write(t, filepath.Join(root, "Н", "a.fb2"), novel)
	write(t, filepath.Join(root, "Н", "b.fb2.zip"), zipOf(t, "b.fb2", novel))
	write(t, filepath.Join(root, "Н", "c.pdf"), []byte("%PDF"))
	write(t, filepath.Join(root, "Н", "not asked.fb2"), novel)
	write(t, filepath.Join(root, "К", "k.mobi"), []byte("x"))
	write(t, filepath.Join(root, "К", "metadata.opf"), []byte(`<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>З Calibre</dc:title></metadata></package>`))
	rels := []string{"Н/a.fb2", "Н/b.fb2.zip", "Н/c.pdf", "К/k.mobi"}

	rep, err := AddFiles(t.Context(), st, lib.ID, root, nil, rels)
	if err != nil || rep.Added != 4 || rep.Updated != 0 || rep.Removed != 0 || len(rep.Errors) != 0 {
		t.Fatalf("AddFiles = %+v, %v", rep, err)
	}
	want := append(slices.Clone(before), rels...)
	slices.Sort(want)
	if got := stored(t, st, lib); !slices.Equal(got, want) {
		t.Errorf("stored %q, want %q", got, want)
	}
	if hits(t, st, "З Calibre") == nil {
		t.Error("the Calibre title is not found")
	}
	if v, _ := st.ExtractVersion(lib.ID); v != 2 {
		t.Errorf("extract version became %d", v)
	}
	if l, _ := st.Library(lib.Name); l.LastScan.Unix() != 1000 {
		t.Errorf("last scan became %v", l.LastScan)
	}
	if rep, err := AddFiles(t.Context(), st, lib.ID, root, nil, rels); err != nil || rep.Updated != 4 || rep.Added != 0 {
		t.Errorf("again: %+v, %v", rep, err)
	}
	// what AddFiles wrote is what a scan would have written
	if _, err := Run(t.Context(), st, lib.ID, root, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := AddFiles(t.Context(), st, lib.ID, root, nil, rels); err != nil {
		t.Fatal(err)
	}
	if rep, err := Run(t.Context(), st, lib.ID, root, nil); err != nil || rep.Updated != 1 && rep.Updated != 0 || rep.Added != 0 {
		t.Errorf("scan after: %+v, %v", rep, err)
	} else if rep.Updated == 1 && len(rep.Errors) != 1 { // broken.fb2 is always retried
		t.Errorf("scan re-read an added file: %+v", rep)
	}
}

func TestAddFilesRefuses(t *testing.T) {
	st, lib, root := setup(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "o.fb2"), fixture(t, "novel.fb2"))
	write(t, filepath.Join(root, "ok.fb2"), fixture(t, "novel.fb2"))
	write(t, filepath.Join(root, "x.exe"), []byte("x"))
	write(t, filepath.Join(root, ".h.fb2"), fixture(t, "novel.fb2"))
	write(t, filepath.Join(root, ".d", "h.fb2"), fixture(t, "novel.fb2"))
	if err := os.Mkdir(filepath.Join(root, "dir.fb2"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := []string{"../" + filepath.Base(outside) + "/o.fb2", filepath.ToSlash(filepath.Join(outside, "o.fb2")), "", "dir.fb2", "x.exe", ".h.fb2", ".d/h.fb2", "none.fb2"}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(outside, "o.fb2"), filepath.Join(root, "l.fb2")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, "ld")); err != nil {
			t.Fatal(err)
		}
		bad = append(bad, "l.fb2", "ld/o.fb2")
	}
	rep, err := AddFiles(t.Context(), st, lib.ID, root, nil, append(slices.Clone(bad), "ok.fb2"))
	if err != nil || rep.Added != 1 || len(rep.Errors) != len(bad) {
		t.Fatalf("AddFiles = %+v, %v; want %d errors", rep, err, len(bad))
	}
	if got := stored(t, st, lib); !slices.Equal(got, []string{"ok.fb2"}) {
		t.Errorf("stored %q", got)
	}
}

func TestAddFilesRootGone(t *testing.T) {
	st, lib, root := setup(t)
	write(t, filepath.Join(root, "ok.fb2"), fixture(t, "novel.fb2"))
	if _, err := AddFiles(t.Context(), st, lib.ID, root, nil, []string{"ok.fb2"}); err != nil {
		t.Fatal(err)
	}
	old := readers["fb2"]
	t.Cleanup(func() { readers["fb2"] = old })
	var restore func()
	readers["fb2"] = func(abs, stem string) (bookData, error) {
		restore = eject(t, root, true)
		return bookData{}, os.ErrNotExist
	}
	if _, err := AddFiles(t.Context(), st, lib.ID, root, nil, []string{"ok.fb2"}); err == nil {
		t.Error("no error after the root vanished")
	}
	restore()
	if hs := hits(t, st, "амфибия"); len(hs) != 1 || hs[0].Size <= 0 {
		t.Errorf("the stored book was spoiled: %+v", hs)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := AddFiles(ctx, st, lib.ID, root, nil, []string{"ok.fb2"}); err == nil {
		t.Error("no error when canceled")
	}
}
