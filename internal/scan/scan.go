// Package scan walks a library folder and keeps the index in sync with it.
package scan

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"findbooks/internal/extract"
	"findbooks/internal/i18n"
	"findbooks/internal/index"
	"findbooks/internal/sidecar"
)

type Progress struct{ Done, Total int }

type FileError struct {
	RelPath string
	Err     error
}

type Report struct {
	Added, Updated, Removed, Unchanged int
	Errors                             []FileError
}

// ProblemFiles returns the number of files in Errors; one file may have
// several errors.
func (r Report) ProblemFiles() int {
	files := map[string]bool{}
	for _, e := range r.Errors {
		files[e.RelPath] = true
	}
	return len(files)
}

// batchSize is the number of books written at once; a variable so tests can
// shrink it.
var batchSize = 200

var formats = map[string]string{
	".fb2": "fb2", ".pdf": "pdf", ".djvu": "djvu", ".djv": "djvu", ".doc": "doc",
	".docx": "docx", ".rtf": "rtf", ".txt": "txt", ".epub": "epub", ".mobi": "mobi",
}

const zipFB2 = ".fb2.zip"

func hasZipFB2Suffix(name string) bool {
	return len(name) >= len(zipFB2) && strings.EqualFold(name[len(name)-len(zipFB2):], zipFB2)
}

// formatOf returns the book format of a file name, or false for non-books.
func formatOf(name string) (string, bool) {
	if hasZipFB2Suffix(name) {
		return "fb2", true
	}
	f, ok := formats[strings.ToLower(filepath.Ext(name))]
	return f, ok
}

// Format returns the book format of a file name, or false for non-books.
func Format(name string) (string, bool) { return formatOf(name) }

// Stem strips the book extension (".fb2.zip" counts as one).
func Stem(name string) string {
	if hasZipFB2Suffix(name) {
		return name[:len(name)-len(zipFB2)]
	}
	return strings.TrimSuffix(name, filepath.Ext(name))
}

type job struct {
	rel, abs, format string
	size, mtime      int64
	existed          bool
	side             sidecar.Ref
}

type result struct {
	rec     index.BookRecord
	existed bool
	errs    []error
}

// Run brings the index of one library in line with the folder at root:
// new and changed files (by size, mtime and Calibre sidecar) are parsed in
// parallel and written in batches, vanished files are deleted. Unreadable
// files are indexed by sidecar or file name and listed in Report.Errors, as
// are bad covers and sidecars. When root becomes unavailable during the scan,
// what is not written yet is dropped and Run fails, so that the next scan
// does it again.
func Run(ctx context.Context, st *index.Store, libraryID int64, root string, onProgress func(Progress)) (Report, error) {
	var rep Report
	stored, err := st.Files(libraryID)
	if err != nil {
		return rep, err
	}
	ver, err := st.ExtractVersion(libraryID)
	if err != nil {
		return rep, err
	}
	// Indexed by another version of the extraction: re-parse everything.
	force := ver != extract.Version
	start := rootID(root)
	jobs, seen, failed, err := collect(ctx, root, stored, force, &rep)
	if err != nil {
		return rep, err
	}
	// A root that vanished mid-walk (disk ejected) would make every book look
	// deleted; refuse to touch the index instead.
	if err := checkRoot(root, start); err != nil {
		return rep, err
	}
	del := deletions(stored, seen, failed)
	rep.Removed = len(del)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := parseAll(ctx, jobs)

	batch := make([]index.BookRecord, 0, batchSize)
	// Books read after the root vanished look broken, so the root is checked
	// after reading a batch and before writing it - also when there is nothing
	// to write, because success marks the library as scanned.
	flush := func() error {
		if err := checkRoot(root, start); err != nil {
			return err
		}
		if len(batch) == 0 && len(del) == 0 {
			return nil
		}
		err := st.WriteBatch(libraryID, batch, del)
		batch, del = batch[:0], nil
		return err
	}
	done := 0
	for r := range results {
		done++
		for _, err := range r.errs {
			rep.Errors = append(rep.Errors, FileError{RelPath: r.rec.RelPath, Err: err})
		}
		if r.existed {
			rep.Updated++
		} else {
			rep.Added++
		}
		batch = append(batch, r.rec)
		if len(batch) >= batchSize {
			if err := flush(); err != nil {
				cancel()
				for range results {
				}
				return rep, err
			}
		}
		if onProgress != nil {
			onProgress(Progress{Done: done, Total: len(jobs)})
		}
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	if err := flush(); err != nil {
		return rep, err
	}
	if err := st.SetExtractVersion(libraryID, extract.Version); err != nil {
		return rep, err
	}
	return rep, st.MarkScanned(libraryID, time.Now())
}

// statRoot checks that the library root still exists; a variable for tests.
var statRoot = defaultStatRoot

func defaultStatRoot(root string) error {
	_, err := os.Stat(root)
	return err
}

// rootID returns the identity of the root folder, nil if it cannot be read.
func rootID(root string) os.FileInfo {
	fi, err := os.Stat(root)
	if err != nil {
		return nil // the walk reports it
	}
	os.SameFile(fi, fi) // makes Windows read the file ID now, not on first use
	return fi
}

// checkRoot fails unless root is still the folder start was taken from: an
// ejected disk may leave an empty mount point behind.
func checkRoot(root string, start os.FileInfo) error {
	err := statRoot(root)
	if err == nil {
		var now os.FileInfo
		if now, err = os.Stat(root); err == nil && !os.SameFile(start, now) {
			err = &fs.PathError{Op: "stat", Path: root, Err: fs.ErrNotExist}
		}
	}
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(i18n.KeyLibraryFolderUnavailable), err)
	}
	return nil
}

// deletions returns the IDs of stored books that were not seen in the walk,
// except those under a directory that could not be read (failed prefixes):
// their files may well still exist.
func deletions(stored map[string]index.FileStamp, seen map[string]bool, failed []string) []int64 {
	var del []int64
	for rel, f := range stored {
		if seen[rel] || underAny(rel, failed) {
			continue
		}
		del = append(del, f.BookID)
	}
	return del
}

func underAny(rel string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

// collect walks root and returns the files to parse, the set of book paths
// seen, and the rel paths of directories that could not be read. With force,
// every book is parsed regardless of its stored stamp. Which files changed is
// decided after the walk: a sidecar belongs to a book only if the names of
// all books in the folder allow it.
func collect(ctx context.Context, root string, stored map[string]index.FileStamp, force bool, rep *Report) ([]job, map[string]bool, []string, error) {
	var found []job
	var failed []string
	stems := map[string][]string{} // by absolute folder
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if p == root {
				return err
			}
			rel := relPath(root, p)
			rep.Errors = append(rep.Errors, FileError{RelPath: rel, Err: err})
			if d != nil && d.IsDir() {
				failed = append(failed, rel)
				return fs.SkipDir
			}
			return nil
		}
		if p != root && (strings.HasPrefix(d.Name(), ".") || d.IsDir() && isSystemDir(d.Name())) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		format, ok := formatOf(d.Name())
		if !ok {
			return nil
		}
		dir := filepath.Dir(p)
		stems[dir] = append(stems[dir], Stem(d.Name()))
		info, err := d.Info()
		if err != nil {
			rep.Errors = append(rep.Errors, FileError{RelPath: relPath(root, p), Err: err})
			return nil
		}
		rel := relPath(root, p)
		seen[rel] = true
		found = append(found, job{rel: rel, abs: p, format: format, size: info.Size(), mtime: info.ModTime().Unix()})
		return nil
	})
	if err != nil {
		return nil, seen, failed, err
	}
	var jobs []job
	sides := make(map[string]sidecar.Ref, len(stems))
	for _, j := range found {
		if err := ctx.Err(); err != nil {
			return nil, seen, failed, err
		}
		dir := filepath.Dir(j.abs)
		side, ok := sides[dir]
		if !ok {
			side = sidecar.Find(dir, stems[dir])
			sides[dir] = side
		}
		j.side = side
		old, existed := stored[j.rel]
		j.existed = existed
		if !force && existed && old.Size == j.size && old.MTime == j.mtime && old.Sidecar == side.Stamp {
			rep.Unchanged++
			continue
		}
		jobs = append(jobs, j)
	}
	return jobs, seen, failed, nil
}

// isSystemDir reports Windows system folders found on NTFS/exFAT disks.
func isSystemDir(name string) bool {
	return strings.EqualFold(name, "$RECYCLE.BIN") || strings.EqualFold(name, "System Volume Information")
}

func relPath(root, p string) string {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

func parseAll(ctx context.Context, jobs []job) <-chan result {
	jobCh := make(chan job)
	results := make(chan result)
	go func() {
		defer close(jobCh)
		for _, j := range jobs {
			select {
			case jobCh <- j:
			case <-ctx.Done():
				return
			}
		}
	}()
	var wg sync.WaitGroup
	for range runtime.NumCPU() {
		wg.Go(func() {
			for j := range jobCh {
				select {
				case results <- process(j):
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	return results
}

func process(j job) result {
	rec, errs := buildRecord(j)
	return result{rec: rec, existed: j.existed, errs: errs}
}
