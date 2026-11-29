package scan

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"findbooks/internal/cover"
	"findbooks/internal/epub"
	"findbooks/internal/extract"
	"findbooks/internal/fb2"
	"findbooks/internal/index"
	"findbooks/internal/opf"
	"findbooks/internal/sidecar"
)

// failedSize is stored as the size of a book whose parse failed, so the
// next scan sees a size mismatch and retries it (e.g. after a transient
// read error or permission problem).
const failedSize = -1

// unreadMark starts the stored stamp of a sidecar that could not be read. No
// real stamp starts with it, so the next scan retries. A sidecar with bad
// content keeps its real stamp: reading it again would not help.
const unreadMark = "!"

// isReadError reports a failure to open or read a file, as opposed to bad
// content.
func isReadError(err error) bool {
	var pathErr *fs.PathError
	return errors.As(err, &pathErr)
}

// bookData is what a book file says about itself; empty fields mean "not
// stated".
type bookData struct {
	title, authors, year, annotation string
	series, seriesNum, genres, lang  string
	works                            []index.WorkRecord // only of a collection
	cover                            []byte
	coverErr                         error
}

// readers holds the metadata reader of each format that has one. stem is the
// file name without extension. Tests replace the entries.
var readers = map[string]func(abs, stem string) (bookData, error){
	"fb2":  readFB2,
	"epub": readEPUB,
}

// loadSidecar is sidecar.Load; a variable so tests can make it panic.
var loadSidecar = sidecar.Load

// buildRecord assembles the index record of one book from its Calibre
// sidecar, its own metadata and its file name, in that order of preference.
// It always returns a usable record; the errors are the problems met.
func buildRecord(j job) (index.BookRecord, []error) {
	var errs []error
	stem := Stem(path.Base(j.rel))

	side, err := readSidecar(j.side)
	if err != nil {
		errs = append(errs, err)
	}
	if side.OPFErr != nil {
		errs = append(errs, fmt.Errorf("metadata.opf: %w", side.OPFErr))
	}
	stamp := j.side.Stamp
	if isReadError(side.OPFErr) || isReadError(side.CoverErr) {
		stamp = unreadMark + stamp
	}
	calibre := side.Package
	if calibre == nil {
		calibre = &opf.Package{}
	}
	// Scaled before the book is read, so that one original is held at a time.
	thumb, err := thumbnail(side.Cover, side.CoverErr)
	if err != nil {
		errs = append(errs, fmt.Errorf("cover.jpg: %w", err))
	}
	side.Cover = nil

	size := j.size
	file, err := readBook(j, stem)
	if err != nil {
		errs = append(errs, err)
		file, size = bookData{}, failedSize
	}
	if thumb == nil {
		if thumb, err = thumbnail(file.cover, file.coverErr); err != nil {
			errs = append(errs, fmt.Errorf("embedded cover: %w", err))
		}
	}

	rec := index.BookRecord{
		RelPath: j.rel, Format: j.format, Size: size, MTime: j.mtime, Sidecar: stamp,
		Title:        firstOf(calibre.Title, file.title, stem),
		Authors:      firstOf(joinList(calibre.Authors), file.authors),
		Year:         firstOf(calibre.Year, file.year),
		Annotation:   firstOf(calibre.Description, file.annotation),
		Series:       file.series,
		SeriesNum:    file.seriesNum,
		Genres:       firstOf(joinList(calibre.Subjects), file.genres),
		Lang:         firstOf(calibre.Lang, file.lang),
		IsCollection: file.works != nil,
		Works:        file.works,
		Cover:        thumb,
	}
	if calibre.Series != "" {
		// The number of another source would belong to another series.
		rec.Series, rec.SeriesNum = calibre.Series, calibre.SeriesNum
	}
	if !rec.IsCollection {
		rec.Works = []index.WorkRecord{{Title: rec.Title, Author: rec.Authors, TreePath: rec.Title}}
	}
	return rec, errs
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func joinList(values []string) string { return strings.Join(values, ", ") }

// thumbnail scales a cover that was read with err; no data and no error
// mean there is no cover.
func thumbnail(data []byte, err error) (*index.CoverRecord, error) {
	if err != nil || data == nil {
		return nil, err
	}
	th, err := cover.Thumbnail(data)
	if err != nil {
		return nil, err
	}
	return &index.CoverRecord{MIME: th.MIME, Width: th.Width, Height: th.Height, Data: th.Data}, nil
}

// readSidecar loads the sidecar files; the error is a recovered panic.
func readSidecar(ref sidecar.Ref) (d sidecar.Data, err error) {
	defer func() {
		if p := recover(); p != nil {
			d, err = sidecar.Data{}, fmt.Errorf("sidecar panic: %v", p)
		}
	}()
	return loadSidecar(ref), nil
}

// readBook reads the metadata of the book file. Formats without a reader
// yield empty data.
func readBook(j job, stem string) (d bookData, err error) {
	read, ok := readers[j.format]
	if !ok {
		return bookData{}, nil
	}
	defer func() {
		if p := recover(); p != nil {
			d, err = bookData{}, fmt.Errorf("parser panic: %v", p)
		}
	}()
	return read(j.abs, stem)
}

func readFB2(abs, stem string) (bookData, error) {
	b, err := fb2.ParseFileWithCover(abs)
	if err != nil {
		return bookData{}, err
	}
	d := bookData{
		title: b.Title, authors: b.AuthorNames(), year: b.Year, annotation: b.Annotation,
		series: b.Series, seriesNum: b.SeriesNum, genres: joinList(b.Genres), lang: b.Lang,
		cover: b.Cover, coverErr: b.CoverErr,
	}
	// The works are those of the file, whatever the sidecar says: the preview
	// finds them again without it.
	if b.Title == "" {
		b.Title = stem
	}
	works, isCollection := extract.Works(b)
	if isCollection {
		for _, w := range works {
			d.works = append(d.works, index.WorkRecord{Title: w.Title, Author: w.Author, TreePath: w.TreePath})
		}
	}
	return d, nil
}

func readEPUB(abs, _ string) (bookData, error) {
	b, err := epub.ParseFile(abs)
	if err != nil {
		return bookData{}, err
	}
	return bookData{
		title: b.Title, authors: joinList(b.Authors), year: b.Year, annotation: b.Description,
		series: b.Series, seriesNum: b.SeriesNum, genres: joinList(b.Subjects), lang: b.Lang,
		cover: b.Cover, coverErr: b.CoverErr,
	}, nil
}
