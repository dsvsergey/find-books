package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"findbooks/internal/extract"
	"findbooks/internal/index"
)

// eject makes root unavailable; the returned function brings it back.
func eject(t *testing.T, root string, leaveEmpty bool) (restore func()) {
	t.Helper()
	away := root + "-away"
	if err := os.Rename(root, away); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("cannot rename a folder in use: %v", err)
		}
		t.Fatal(err)
	}
	if leaveEmpty {
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		if leaveEmpty {
			if err := os.Remove(root); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Rename(away, root); err != nil {
			t.Fatal(err)
		}
	}
}

// A disk ejected during the scan must not spoil the index: whatever was not
// written while the root was there is dropped.
func TestRunRootEjectedDuringScan(t *testing.T) {
	old := batchSize
	batchSize = 10
	t.Cleanup(func() { batchSize = old })
	for _, tc := range []struct {
		name   string
		books  int
		at     int // progress callback that ejects; 0 - right after the walk
		kept   bool
		stored int // books written before the ejection
	}{
		{"after walk", 3, 0, true, 0},
		{"last batch", 3, 1, true, 0},
		{"full batch", batchSize + 5, 1, true, 0},
		{"second batch", 2*batchSize + 5, batchSize, false, batchSize},
		{"after last full batch", batchSize, batchSize, false, batchSize},
	} {
		for _, leaveEmpty := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/empty folder %v", tc.name, leaveEmpty), func(t *testing.T) {
				testEjected(t, tc.books, tc.at, tc.stored, tc.kept, leaveEmpty)
			})
		}
	}
}

func testEjected(t *testing.T, books, at, stored int, kept, leaveEmpty bool) {
	st, lib, parent := newLibrary(t)
	root := filepath.Join(parent, "lib")
	for i := range books {
		write(t, filepath.Join(root, fmt.Sprintf("%03d.fb2", i)), fb2Doc(fileInfo, ""))
	}
	write(t, filepath.Join(root, "gone.fb2"), fb2Doc(fileInfo, ""))
	runWant(t, st, lib, root, Report{Added: books + 1})

	if err := os.Remove(filepath.Join(root, "gone.fb2")); err != nil {
		t.Fatal(err)
	}
	if err := st.SetExtractVersion(lib.ID, extract.Version-1); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkScanned(lib.ID, time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	for i := range books { // a new mtime tells which books are written again
		p := filepath.Join(root, fmt.Sprintf("%03d.fb2", i))
		if err := os.Chtimes(p, time.Unix(2000, 0), time.Unix(2000, 0)); err != nil {
			t.Fatal(err)
		}
	}

	var restore func()
	if at == 0 {
		// The root check itself succeeds: a mount point may stay as a folder.
		statRoot = func(root string) error {
			if restore == nil {
				restore = eject(t, root, leaveEmpty)
			}
			return defaultStatRoot(root)
		}
		t.Cleanup(func() { statRoot = defaultStatRoot })
	}
	_, err := Run(context.Background(), st, lib.ID, root, func(p Progress) {
		if p.Done == at {
			restore = eject(t, root, leaveEmpty)
		}
	})
	statRoot = defaultStatRoot
	if err == nil || !strings.Contains(err.Error(), "тека бібліотеки недоступна") {
		t.Errorf("err = %v", err)
	}
	if v, err := st.ExtractVersion(lib.ID); err != nil || v != extract.Version-1 {
		t.Errorf("ExtractVersion = %d, %v", v, err)
	}
	if l, err := st.Library(lib.Name); err != nil || l.LastScan.Unix() != 1000 {
		t.Errorf("LastScan = %v, %v", l.LastScan, err)
	}
	after := filesOf(t, st, lib)
	if _, ok := after["gone.fb2"]; ok != kept {
		t.Errorf("gone.fb2 in the index: %v, want %v", ok, kept)
	}
	rewritten := 0
	for rel, f := range after {
		if f.MTime == 2000 {
			rewritten++
		}
		m, err := st.BookMeta(f.BookID)
		if err != nil || f.Size == failedSize || m.Title != "Файлова" || m.Annotation == "" {
			t.Fatalf("%s lost its data: %+v %+v %v", rel, f, m, err)
		}
	}
	if rewritten != stored {
		t.Errorf("%d books rewritten, want %d", rewritten, stored)
	}

	restore()
	want := Report{Updated: books}
	if kept {
		want.Removed = 1
	}
	runWant(t, st, lib, root, want)
	if v, err := st.ExtractVersion(lib.ID); err != nil || v != extract.Version {
		t.Errorf("after restore: ExtractVersion = %d, %v", v, err)
	}
	runWant(t, st, lib, root, Report{Unchanged: books})
}

func filesOf(t *testing.T, st *index.Store, lib index.Library) map[string]index.FileStamp {
	t.Helper()
	files, err := st.Files(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A sidecar file that could not be read is retried by the next scan, unlike
// one whose content is bad.
func TestRunRetriesUnreadableSidecar(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not stop this user")
	}
	for _, bookName := range []string{"Книга.mobi", "Книга.fb2"} {
		for _, name := range []string{"metadata.opf", "cover.jpg"} {
			t.Run(bookName+"/"+name, func(t *testing.T) {
				st, lib, root := newLibrary(t)
				write(t, filepath.Join(root, bookName), fb2Doc(fileInfo, ""))
				write(t, filepath.Join(root, "metadata.opf"), opfDoc(calibreInfo))
				write(t, filepath.Join(root, "cover.jpg"), pngImage(t, 40, 60))
				p := filepath.Join(root, name)
				if err := os.Chmod(p, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(p, 0o644) })
				for i, want := range []Report{{Added: 1}, {Updated: 1}} {
					rep := runWant(t, st, lib, root, want, bookName)
					if err := rep.Errors[0].Err; !errors.Is(err, fs.ErrPermission) || !strings.HasPrefix(err.Error(), name+": ") {
						t.Errorf("run %d: %v", i, err)
					}
				}
				if err := os.Chmod(p, 0o644); err != nil {
					t.Fatal(err)
				}
				runWant(t, st, lib, root, Report{Updated: 1})
				if _, m := storedBook(t, st, lib, bookName); m.Title != "Каліброва" {
					t.Errorf("meta = %+v", m)
				}
				wantCover(t, st, lib, bookName, 40, 60)
				runWant(t, st, lib, root, Report{Unchanged: 1})
			})
		}
	}
}
