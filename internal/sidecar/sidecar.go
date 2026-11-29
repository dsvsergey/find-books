// Package sidecar finds and reads the Calibre metadata (metadata.opf and
// cover.jpg) that lies next to the book files of a folder.
package sidecar

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/text/unicode/norm"

	"findbooks/internal/opf"
)

// maxCover is the cover size limit; a variable so tests can shrink it.
var maxCover int64 = 20 << 20

// Ref points at the sidecar files of one book. The zero value means there is
// no sidecar.
type Ref struct {
	OPF, Cover string
	// Stamp is "size:mtime;size:mtime" for the OPF and the cover (mtime in
	// nanoseconds); the second part is empty without a cover.
	Stamp string
}

// Data is the loaded content of a Ref.
type Data struct {
	Package          *opf.Package
	Cover            []byte
	OPFErr, CoverErr error
}

// Find returns the sidecar of the folder dir (absolute) whose book files have
// the given names without extension. It returns the zero Ref unless all stems
// are the same name after NFC normalisation and metadata.opf is a regular
// file. Only regular files count: symlinks and directories are ignored.
func Find(dir string, stems []string) Ref {
	if len(stems) == 0 {
		return Ref{}
	}
	first := norm.NFC.String(stems[0])
	for _, s := range stems[1:] {
		if norm.NFC.String(s) != first {
			return Ref{}
		}
	}
	opfPath := filepath.Join(dir, "metadata.opf")
	opfStamp, ok := stat(opfPath)
	if !ok {
		return Ref{}
	}
	r := Ref{OPF: opfPath, Stamp: opfStamp + ";"}
	coverPath := filepath.Join(dir, "cover.jpg")
	if coverStamp, ok := stat(coverPath); ok {
		r.Cover = coverPath
		r.Stamp += coverStamp
	}
	return r
}

// stat returns "size:mtime" of a regular file; ok is false for anything else.
func stat(path string) (string, bool) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	return strconv.FormatInt(fi.Size(), 10) + ":" + strconv.FormatInt(fi.ModTime().UnixNano(), 10), true
}

// Load reads the files of r. Failures are reported per file; the files may
// have vanished since Find.
func Load(r Ref) Data {
	var d Data
	if r.OPF != "" {
		d.Package, d.OPFErr = loadOPF(r.OPF)
	}
	if r.Cover != "" {
		d.Cover, d.CoverErr = loadCover(r.Cover)
	}
	return d
}

func loadOPF(path string) (*opf.Package, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	p, err := opf.Parse(f)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// loadCover reads at most maxCover+1 bytes and fails with opf.ErrTooLarge when
// the file holds more than maxCover.
func loadCover(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCover+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxCover {
		return nil, fmt.Errorf("sidecar: cover: %w", opf.ErrTooLarge)
	}
	return data, nil
}
