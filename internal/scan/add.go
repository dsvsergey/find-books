package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"findbooks/internal/index"
	"findbooks/internal/sidecar"
)

var errNotBook = errors.New("not a book file of this library")

// AddFiles indexes single files, given by their paths under root with "/",
// as Run would, but walks nothing, deletes nothing and leaves the library's
// extraction version and scan time alone. start is what the root was when the
// files were put there (nil: now); another root is refused.
func AddFiles(ctx context.Context, st *index.Store, libraryID int64, root string, start os.FileInfo, rels []string) (Report, error) {
	var rep Report
	stored, err := st.Files(libraryID)
	if err != nil {
		return rep, err
	}
	if start == nil {
		start = rootID(root)
	}
	var recs []index.BookRecord
	for _, rel := range rels {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		j, err := singleJob(root, rel)
		if err != nil {
			rep.Errors = append(rep.Errors, FileError{RelPath: rel, Err: err})
			continue
		}
		rec, errs := buildRecord(j)
		for _, err := range errs {
			rep.Errors = append(rep.Errors, FileError{RelPath: rel, Err: err})
		}
		recs = append(recs, rec)
		if _, existed := stored[rel]; existed {
			rep.Updated++
		} else {
			rep.Added++
		}
	}
	// as in Run: what was read after the root vanished must not be written
	if err := checkRoot(root, start); err != nil {
		return rep, err
	}
	return rep, st.WriteBatch(libraryID, recs, nil)
}

// singleJob accepts only what the walk of Run would have found.
func singleJob(root, rel string) (job, error) {
	local := filepath.FromSlash(rel)
	format, ok := formatOf(filepath.Base(local))
	if !ok || !filepath.IsLocal(local) || filepath.ToSlash(filepath.Clean(local)) != rel {
		return job{}, errNotBook
	}
	p := root
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		last := i == len(parts)-1
		p = filepath.Join(p, part)
		fi, err := os.Lstat(p)
		if err != nil {
			return job{}, err
		}
		if strings.HasPrefix(part, ".") || last && !fi.Mode().IsRegular() || !last && (!fi.IsDir() || isSystemDir(part)) {
			return job{}, errNotBook
		}
		if last {
			return job{
				rel: rel, abs: p, format: format, size: fi.Size(), mtime: fi.ModTime().Unix(),
				side: sidecar.Find(filepath.Dir(p), bookStems(filepath.Dir(p))),
			}, nil
		}
	}
	return job{}, errNotBook
}

// bookStems lists the names of the books right in dir, as collect does.
func bookStems(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if _, ok := formatOf(e.Name()); ok && e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, Stem(e.Name()))
		}
	}
	return out
}
