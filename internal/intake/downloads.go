package intake

import (
	"context"
	"crypto/rand"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"findbooks/internal/platform"
	"findbooks/internal/scan"
)

const (
	downloadsDepth = 3               // folders below the Downloads folder
	settleTime     = 5 * time.Second // a younger file may still be downloading
)

var maxDownloads = 5000 // a variable for tests

// Item is a file in the Downloads folder that may be a book.
type Item struct {
	ID, Path, Name string
	Size           int64
	MTime          time.Time
}

// Unchanged reports whether the file is still what was listed.
func (i Item) Unchanged() bool {
	fi, err := os.Lstat(i.Path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() == i.Size && fi.ModTime().Equal(i.MTime)
}

// ListDownloads finds book files and archives under dir, the newest first.
func ListDownloads(ctx context.Context, dir string, now time.Time) ([]Item, error) {
	var out []Item
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if p == dir {
			return err
		}
		if d != nil && d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			if err != nil || skipFolder(d.Name()) || strings.Count(rel, string(filepath.Separator)) >= downloadsDepth {
				return fs.SkipDir
			}
			return nil
		}
		if err != nil || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if _, ok := scan.Format(d.Name()); !ok && !strings.EqualFold(filepath.Ext(d.Name()), ".zip") {
			return nil
		}
		fi, err := d.Info()
		if err != nil || now.Sub(fi.ModTime()) < settleTime || platform.Dataless(fi) {
			return nil
		}
		out = append(out, Item{ID: rand.Text(), Path: p, Name: d.Name(), Size: fi.Size(), MTime: fi.ModTime()})
		if len(out) >= maxDownloads {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(out, func(a, b Item) int { return b.MTime.Compare(a.MTime) })
	return out, nil
}

// skipFolder skips what is not a folder for people: hidden ones and macOS
// bundles.
func skipFolder(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".app", ".bundle", ".framework", ".photoslibrary", ".xcodeproj", ".pkg":
		return true
	}
	return strings.HasPrefix(name, ".")
}
