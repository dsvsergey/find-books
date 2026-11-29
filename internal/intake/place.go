package intake

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

const tempPattern = ".findbooks-*.part"

// ErrUnsafeDir means that the author's folder is a link or a file.
var ErrUnsafeDir = errors.New("the author's folder is a link or a file")

var errName = errors.New("bad name for a book")

// Variables for tests.
var (
	link   = os.Link
	rename = os.Rename
)

// TempFile creates a file that scans skip, on the disk where the book will be.
func TempFile(dir string) (*os.File, error) {
	return os.CreateTemp(dir, tempPattern)
}

// CleanTemp removes temporary files that an interrupted findbooks left.
func CleanTemp(dir string, olderThan time.Duration) error {
	names, err := filepath.Glob(filepath.Join(globEscape(dir), tempPattern))
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range names {
		fi, err := os.Lstat(n)
		if err == nil && fi.Mode().IsRegular() && time.Since(fi.ModTime()) > olderThan {
			errs = append(errs, os.Remove(n))
		}
	}
	return errors.Join(errs...)
}

func globEscape(dir string) string {
	if os.PathSeparator == '\\' {
		return dir // no escapes on Windows; [ in a folder name only finds nothing
	}
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(dir)
}

// Place moves the temporary file tmp, which lies in dir, to dir/name, where
// name is "Author/Title.ext". A taken name becomes "Title (2).ext" and so on:
// an existing file is never replaced. It returns the path under dir.
func Place(dir, name, tmp string) (string, error) {
	author, file := path.Split(name)
	author = strings.TrimSuffix(author, "/")
	if author == "" || file == "" || strings.Contains(author, "/") || strings.HasPrefix(author, ".") ||
		strings.HasPrefix(file, ".") || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", errName
	}
	if _, err := os.Lstat(tmp); err != nil {
		return "", err // before a folder is made for nothing
	}
	author = realName(dir, author)
	folder := filepath.Join(dir, author)
	if err := os.Mkdir(folder, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if fi, err := os.Lstat(folder); err != nil {
		return "", err
	} else if !fi.IsDir() {
		return "", ErrUnsafeDir
	}
	// as any new file, not only for its owner as temporary files are
	if err := os.Chmod(tmp, newFileMode(dir)); err != nil {
		return "", err
	}
	stem, ext := splitExt(file)
	for i := 1; i < 1000; i++ {
		f := file
		if i > 1 {
			f = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		err := put(tmp, filepath.Join(folder, f))
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return path.Join(author, f), nil
	}
	return "", fs.ErrExist
}

// realName returns how an existing folder is really spelled: the file system
// may take another case or Unicode form for the same name.
func realName(dir, name string) string {
	want, err := os.Lstat(filepath.Join(dir, name))
	if err != nil {
		return name
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return name
	}
	for _, e := range entries {
		if !strings.EqualFold(norm.NFC.String(e.Name()), norm.NFC.String(name)) {
			continue
		}
		if fi, err := os.Lstat(filepath.Join(dir, e.Name())); err == nil && os.SameFile(want, fi) {
			return e.Name()
		}
	}
	return name
}

// put gives tmp the name dst unless dst exists. The book appears whole.
func put(tmp, dst string) error {
	err := link(tmp, dst)
	if err == nil {
		return os.Remove(tmp)
	}
	if errors.Is(err, fs.ErrExist) {
		return err
	}
	// a disk without hard links, such as exFAT: take the name with an empty
	// file of our own, then move the book over it
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	mine, err := f.Stat()
	if err = errors.Join(err, f.Close()); err == nil {
		err = rename(tmp, dst)
	}
	if err != nil && mine != nil {
		if now, serr := os.Lstat(dst); serr == nil && now.Size() == 0 && os.SameFile(mine, now) {
			os.Remove(dst)
		}
	}
	return err
}

// newFileMode is the mode a plain new file gets here.
func newFileMode(dir string) os.FileMode {
	p := filepath.Join(dir, fmt.Sprintf(".findbooks-mode-%d.part", time.Now().UnixNano()))
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0o644
	}
	defer os.Remove(p)
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return 0o644
	}
	return fi.Mode().Perm()
}

func splitExt(file string) (stem, ext string) {
	ext = path.Ext(file)
	stem = strings.TrimSuffix(file, ext)
	if strings.EqualFold(ext, ".zip") && strings.EqualFold(path.Ext(stem), ".fb2") {
		ext = path.Ext(stem) + ext
		stem = strings.TrimSuffix(file, ext)
	}
	return stem, ext
}
