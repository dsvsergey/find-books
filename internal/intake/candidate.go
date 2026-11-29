package intake

import (
	"archive/zip"
	"bufio"
	"errors"
	"io"
	"os"
	"path"
	"strings"

	"findbooks/internal/epub"
	"findbooks/internal/fb2"
	"findbooks/internal/scan"
)

// MaxSize is the largest book taken, packed or unpacked.
const MaxSize = 500 << 20

var maxSize int64 = MaxSize // a variable for tests

var (
	ErrFormat    = errors.New("not a book format")
	ErrTooBig    = errors.New("the book is too big")
	ErrNoBook    = errors.New("no book in the archive")
	ErrManyBooks = errors.New("more than one book in the archive")
)

// Candidate is a file that may become a book of the library. A plain .zip
// stands for the one book inside it; .fb2.zip stays packed.
type Candidate struct {
	Path, Format, Ext, Stem, Title string
	Authors                        []string
	Size                           int64
	Broken                         bool // its metadata could not be read
	Inner                          string
	InnerSize                      int64 // as the archive declares
}

func isFB2Zip(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".fb2.zip") }

// base is the last part of a name from another system or an archive.
func base(name string) string { return path.Base(strings.ReplaceAll(name, `\`, "/")) }

// Inspect reads what the file at p is. Of name only the extension and, for
// want of a better one, the title are used.
func Inspect(p, name string) (Candidate, error) {
	name = base(name)
	fi, err := os.Stat(p)
	if err != nil {
		return Candidate{}, err
	}
	c := Candidate{Path: p, Size: fi.Size()}
	if c.Size > maxSize {
		return Candidate{}, ErrTooBig
	}
	packed := strings.EqualFold(path.Ext(name), ".zip")
	if packed {
		f, err := c.onlyBook()
		if err != nil {
			return Candidate{}, err
		}
		if !isFB2Zip(name) {
			c.Inner, c.InnerSize = f.Name, int64(f.UncompressedSize64)
			name = base(f.Name)
		}
	}
	format, ok := scan.Format(name)
	if !ok {
		return Candidate{}, ErrFormat
	}
	c.Format, c.Stem = format, scan.Stem(name)
	c.Ext = strings.ToLower(strings.TrimPrefix(name, c.Stem))
	c.Title, c.Authors, err = c.metadata(packed)
	if errors.Is(err, ErrTooBig) {
		return Candidate{}, err
	}
	c.Broken = err != nil
	if c.Title == "" {
		c.Title = c.Stem
	}
	return c, nil
}

// onlyBook returns the one book of the archive.
func (c Candidate) onlyBook() (*zip.File, error) {
	zr, err := zip.OpenReader(c.Path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var book *zip.File
	for _, f := range zr.File {
		b := base(f.Name)
		if _, ok := scan.Format(b); !ok || f.FileInfo().IsDir() || strings.HasPrefix(b, ".") || strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		if book != nil {
			return nil, ErrManyBooks
		}
		book = f
	}
	if book == nil {
		return nil, ErrNoBook
	}
	if book.UncompressedSize64 > uint64(maxSize) {
		return nil, ErrTooBig
	}
	return book, nil
}

// open returns the book's bytes, unpacked if packed.
func (c Candidate) open(unpack bool) (io.ReadCloser, error) {
	if !unpack {
		return os.Open(c.Path)
	}
	zr, err := zip.OpenReader(c.Path)
	if err != nil {
		return nil, err
	}
	book, err := c.onlyBook()
	if err != nil {
		zr.Close()
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == book.Name && f.UncompressedSize64 == book.UncompressedSize64 {
			r, err := f.Open()
			if err != nil {
				zr.Close()
				return nil, err
			}
			return struct {
				io.Reader
				io.Closer
			}{r, closers{r, zr}}, nil
		}
	}
	zr.Close()
	return nil, ErrNoBook
}

type closers []io.Closer

func (cs closers) Close() error {
	var errs []error
	for _, c := range cs {
		errs = append(errs, c.Close())
	}
	return errors.Join(errs...)
}

// limited fails with ErrTooBig instead of giving more than left bytes,
// whatever an archive declared.
type limited struct {
	r    io.Reader
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left == 0 {
		var one [1]byte
		if n, err := l.r.Read(one[:]); n == 0 {
			return 0, err
		}
		return 0, ErrTooBig
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	return n, err
}

// WriteTo writes the book that will be kept.
func (c Candidate) WriteTo(dst io.Writer) (int64, error) {
	r, err := c.open(c.Inner != "")
	if err != nil {
		return 0, err
	}
	defer r.Close()
	return io.Copy(dst, &limited{r, maxSize})
}

func (c Candidate) metadata(packed bool) (title string, authors []string, err error) {
	switch c.Format {
	case "fb2":
		r, err := c.open(packed)
		if err != nil {
			return "", nil, err
		}
		defer r.Close()
		b, err := parseFB2(&limited{r, maxSize})
		if err != nil {
			return "", nil, err
		}
		for _, a := range b.Authors {
			if n := a.Name(); n != "" {
				authors = append(authors, n)
			}
		}
		return b.Title, authors, nil
	case "epub":
		p := c.Path
		if packed {
			if p, err = c.unpacked(); err != nil {
				return "", nil, err
			}
			defer os.Remove(p)
		}
		b, err := parseEPUB(p)
		if err != nil {
			return "", nil, err
		}
		return b.Title, b.Authors, nil
	}
	return "", nil, nil
}

var errParser = errors.New("the parser failed")

func parseFB2(r io.Reader) (b *fb2.Book, err error) {
	defer func() {
		if recover() != nil {
			b, err = nil, errParser
		}
	}()
	return fb2.Parse(bufio.NewReaderSize(r, 64<<10))
}

func parseEPUB(p string) (b *epub.Book, err error) {
	defer func() {
		if recover() != nil {
			b, err = nil, errParser
		}
	}()
	return epub.ParseFile(p)
}

// unpacked extracts the inner book to a temporary file.
func (c Candidate) unpacked() (string, error) {
	f, err := os.CreateTemp("", "findbooks-*")
	if err != nil {
		return "", err
	}
	c.Inner = "x" // WriteTo unpacks
	_, err = c.WriteTo(f)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
