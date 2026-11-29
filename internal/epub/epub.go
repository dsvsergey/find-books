// Package epub reads the metadata and cover of an EPUB file. Entries are read
// from the archive in memory under size limits; nothing is extracted to disk.
package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"findbooks/internal/opf"
)

// Book is the OPF metadata plus the cover image. A missing, oversized or
// unreadable cover sets CoverErr and leaves the rest of the book intact.
type Book struct {
	opf.Package
	Cover    []byte
	CoverErr error
}

var (
	maxXML   int64 = 10 << 20 // container.xml
	maxCover int64 = 20 << 20
)

// ParseFile reads the package document named by META-INF/container.xml and,
// when it declares one, the cover image.
func ParseFile(path string) (*Book, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("epub: %w", err)
	}
	defer zr.Close()
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if _, dup := files[f.Name]; !dup {
			files[f.Name] = f
		}
	}

	cf, ok := files["META-INF/container.xml"]
	if !ok {
		return nil, errors.New("epub: no META-INF/container.xml")
	}
	data, err := readEntry(cf, maxXML)
	if err != nil {
		return nil, fmt.Errorf("epub: container.xml: %w", err)
	}
	opfPath, err := rootfile(data)
	if err != nil {
		return nil, err
	}
	of, ok := files[opfPath]
	if !ok {
		return nil, fmt.Errorf("epub: package document %q not found", opfPath)
	}
	rc, err := of.Open()
	if err != nil {
		return nil, fmt.Errorf("epub: %w", err)
	}
	pkg, err := opf.Parse(rc)
	rc.Close()
	if err != nil {
		return nil, fmt.Errorf("epub: %s: %w", opfPath, err)
	}

	b := &Book{Package: *pkg}
	if pkg.CoverHref != "" {
		b.Cover, b.CoverErr = readCover(files, opfPath, pkg.CoverHref)
	}
	return b, nil
}

// rootfile returns the full-path of the first rootfile in container.xml.
func rootfile(data []byte) (string, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = opf.CharsetReader
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return "", errors.New("epub: container.xml has no rootfile")
		}
		if err != nil {
			return "", fmt.Errorf("epub: container.xml: %w", err)
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "rootfile" {
			for _, a := range se.Attr {
				if a.Name.Local == "full-path" && a.Value != "" {
					return a.Value, nil
				}
			}
		}
	}
}

func readCover(files map[string]*zip.File, opfPath, href string) ([]byte, error) {
	rel, err := url.PathUnescape(href)
	if err != nil {
		return nil, fmt.Errorf("epub: cover href: %w", err)
	}
	name := path.Join(path.Dir(opfPath), rel)
	if name == ".." || strings.HasPrefix(name, "../") {
		return nil, fmt.Errorf("epub: cover href %q leaves the archive", href)
	}
	f, ok := files[name]
	if !ok {
		return nil, fmt.Errorf("epub: cover %q not in archive", name)
	}
	return readEntry(f, maxCover)
}

// readEntry reads an archive entry, failing with opf.ErrTooLarge when it
// holds more than limit bytes; the declared size is not trusted.
func readEntry(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, opf.ErrTooLarge
	}
	return data, nil
}
