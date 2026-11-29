package intake

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const tempPattern = ".findbooks-*.part"

// ErrUnsafeDir means that the author's folder is a link or a file.
var ErrUnsafeDir = errors.New("the author's folder is a link or a file")

var errName = errors.New("bad name for a book")

// Variables for tests.
var (
	link     = os.Link
	copyFile = io.Copy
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

// put gives tmp the name dst unless dst exists.
func put(tmp, dst string) error {
	err := link(tmp, dst)
	if errors.Is(err, fs.ErrExist) {
		return err
	}
	if err != nil { // a disk without hard links, such as exFAT
		if err := copyNew(tmp, dst); err != nil {
			return err
		}
	}
	return os.Remove(tmp)
}

func copyNew(tmp, dst string) (err error) {
	src, err := os.Open(tmp)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = copyFile(out, src)
	err = errors.Join(err, out.Sync(), out.Close())
	if err != nil {
		os.Remove(dst) // ours: O_EXCL created it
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
