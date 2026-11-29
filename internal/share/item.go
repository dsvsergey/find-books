// Package share gives one book to a device in the same network: it prepares
// the file and serves it, and nothing else, for a short time.
package share

import (
	"archive/zip"
	"compress/flate"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Item is the file to send, opened once: a file put in its place later is not
// sent.
type Item struct {
	Name string
	Size int64

	f    *os.File
	info fs.FileInfo
	path string
	temp string // the folder made for a packed book

	mu     sync.Mutex
	keep   bool // the packed book was copied
	closed bool
}

const tempPrefix = "share-"

// source is replaced in tests.
var source = func(r io.Reader) io.Reader { return r }

// Prepare opens the regular file path to be sent as name. If inner is not
// empty, what is sent is a zip with the file inside under that name; it is
// written into a new folder under dir.
func Prepare(ctx context.Context, path, name, inner, dir string) (*Item, error) {
	it, err := open(path, name)
	if err != nil || inner == "" {
		return it, err
	}
	defer it.f.Close()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp(dir, tempPrefix)
	if err != nil {
		return nil, err
	}
	p := filepath.Join(temp, name)
	if err := pack(ctx, p, inner, it.f, it.info.ModTime()); err != nil {
		return nil, errors.Join(err, os.RemoveAll(temp))
	}
	packed, err := open(p, name)
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(temp))
	}
	packed.temp = temp
	return packed, nil
}

func open(path, name string) (*Item, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrInvalid}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !os.SameFile(fi, info) {
		err = &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Item{Name: name, Size: info.Size(), f: f, info: info, path: path}, nil
}

func pack(ctx context.Context, path, inner string, from io.Reader, modified time.Time) (err error) {
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	zw := zip.NewWriter(out)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestSpeed)
	})
	w, err := zw.CreateHeader(&zip.FileHeader{Name: inner, Method: zip.Deflate, Modified: modified})
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, canceling{ctx, source(from)}); err != nil {
		return err
	}
	return zw.Close()
}

// canceling stops reading when ctx is done.
type canceling struct {
	ctx context.Context
	r   io.Reader
}

func (c canceling) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func (it *Item) ReadAt(p []byte, off int64) (int, error) { return it.f.ReadAt(p, off) }

// CopyPath returns the path to copy to the clipboard. A packed book then
// stays after Close, until Clean.
func (it *Item) CopyPath() (string, error) {
	it.mu.Lock()
	defer it.mu.Unlock()
	fi, err := os.Lstat(it.path)
	if err != nil {
		return "", err
	}
	if it.closed || !os.SameFile(fi, it.info) {
		return "", &fs.PathError{Op: "copy", Path: it.path, Err: fs.ErrNotExist}
	}
	if it.temp != "" {
		it.keep = true
		now := time.Now() // what Clean counts from
		os.Chtimes(it.temp, now, now)
	}
	return it.path, nil
}

// Close also removes a packed book that was not copied.
func (it *Item) Close() error {
	it.mu.Lock()
	defer it.mu.Unlock()
	if it.closed {
		return nil
	}
	it.closed = true
	err := it.f.Close()
	if it.temp != "" && !it.keep {
		err = errors.Join(err, os.RemoveAll(it.temp))
	}
	return err
}

// Clean removes packed books that were left in dir.
func Clean(dir string, olderThan time.Duration) error {
	es, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	errs := []error{err}
	for _, e := range es {
		fi, err := e.Info()
		if err != nil || !fi.IsDir() || !strings.HasPrefix(e.Name(), tempPrefix) || time.Since(fi.ModTime()) < olderThan {
			continue
		}
		sub := filepath.Join(dir, e.Name())
		files, err := os.ReadDir(sub)
		errs = append(errs, err)
		for _, f := range files {
			if f.Type().IsRegular() {
				errs = append(errs, os.Remove(filepath.Join(sub, f.Name())))
			}
		}
		errs = append(errs, os.Remove(sub)) // fails if something else is in it
	}
	return errors.Join(errs...)
}
