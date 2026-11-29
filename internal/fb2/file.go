package fb2

import (
	"archive/zip"
	"bufio"
	"fmt"
	"os"
	"strings"
)

// ParseFile parses a .fb2 file or the first .fb2 entry of a .fb2.zip archive.
func ParseFile(path string) (*Book, error) { return parseFile(path, options{}) }

// ParseFileWithCover is ParseFile that also decodes the title-info cover
// image into Book.Cover. A bad or oversized cover sets Book.CoverErr and
// leaves the rest of the book intact.
func ParseFileWithCover(path string) (*Book, error) {
	return parseFile(path, options{cover: true})
}

func parseFile(path string, opts options) (*Book, error) {
	if strings.EqualFold(filepathExt(path), ".zip") {
		return parseZip(path, opts)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parse(bufio.NewReaderSize(f, 64<<10), opts)
}

func parseZip(path string, opts options) (*Book, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("fb2: %w", err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.EqualFold(filepathExt(f.Name), ".fb2") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("fb2: %w", err)
		}
		defer rc.Close()
		return parse(bufio.NewReaderSize(rc, 64<<10), opts)
	}
	return nil, fmt.Errorf("fb2: no .fb2 entry in %s", path)
}

func filepathExt(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i:]
	}
	return ""
}
