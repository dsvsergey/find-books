package scan

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"findbooks/internal/index"
	"findbooks/internal/opf"
	"findbooks/internal/sidecar"
)

// pngImage returns a PNG of the given size; covers below 300x450 keep their
// size, so it tells which image ended up in the index.
func pngImage(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fb2Doc builds an FB2 book with the given title-info elements; a non-empty
// binary becomes its cover.
func fb2Doc(titleInfo, binary string) []byte {
	var cover, bin string
	if binary != "" {
		cover = `<coverpage><image l:href="#c.png"/></coverpage>`
		bin = `<binary id="c.png" content-type="image/png">` + binary + `</binary>`
	}
	return []byte(`<?xml version="1.0" encoding="utf-8"?>` +
		`<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">` +
		`<description><title-info>` + titleInfo + cover + `</title-info></description>` +
		`<body><section><p>text</p></section></body>` + bin + `</FictionBook>`)
}

func b64(data []byte) string { return base64.StdEncoding.EncodeToString(data) }

// opfDoc builds an OPF document with the given metadata elements; the cover
// entry is c.png in the same folder.
func opfDoc(metadata string) []byte {
	return []byte(`<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` + metadata +
		`</metadata><manifest><item id="c" href="c.png"/></manifest></package>`)
}

const epubCoverMeta = `<meta name="cover" content="c"/>`

func epubDoc(t *testing.T, metadata string, coverImage []byte) []byte {
	t.Helper()
	files := map[string][]byte{
		"META-INF/container.xml": []byte(`<container><rootfiles><rootfile full-path="content.opf"/></rootfiles></container>`),
		"content.opf":            opfDoc(metadata),
	}
	if coverImage != nil {
		files["c.png"] = coverImage
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// bookJob writes a book and, when opfData is not nil, its sidecar to a fresh
// folder and returns the job for it.
func bookJob(t *testing.T, name string, data, opfData, coverJPG []byte) job {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, name), data)
	if opfData != nil {
		write(t, filepath.Join(dir, "metadata.opf"), opfData)
	}
	if coverJPG != nil {
		write(t, filepath.Join(dir, "cover.jpg"), coverJPG)
	}
	format, ok := formatOf(name)
	if !ok {
		t.Fatalf("%s is not a book", name)
	}
	return job{
		rel: "dir/" + name, abs: filepath.Join(dir, name), format: format,
		size: int64(len(data)), mtime: 7, side: sidecar.Find(dir, []string{Stem(name)}),
	}
}

const (
	fileInfo = `<genre>sf</genre><genre>sf_action</genre>` +
		`<author><first-name>Файл</first-name><last-name>Один</last-name></author>` +
		`<author><first-name>Файл</first-name><last-name>Два</last-name></author>` +
		`<book-title>Файлова</book-title><annotation><p>Анотація файлу</p></annotation>` +
		`<date>1988</date><lang>ru</lang><sequence name="Серія файлу" number="3"/>`
	calibreInfo = `<dc:title>Каліброва</dc:title><dc:creator>Опф Один</dc:creator><dc:creator>Опф Два</dc:creator>` +
		`<dc:date>2001-05-06</dc:date><dc:description>&lt;p&gt;Опис&lt;/p&gt;</dc:description>` +
		`<dc:language>uk</dc:language><dc:subject>Тег А</dc:subject><dc:subject>Тег Б</dc:subject>` +
		`<meta name="calibre:series" content="Серія OPF"/><meta name="calibre:series_index" content="1.5"/>`
)

func singleWork(title, author string) []index.WorkRecord {
	return []index.WorkRecord{{Title: title, Author: author, TreePath: title}}
}

func TestBuildRecordMerge(t *testing.T) {
	fromFile := index.BookRecord{
		Title: "Файлова", Authors: "Файл Один, Файл Два", Year: "1988", Annotation: "Анотація файлу",
		Series: "Серія файлу", SeriesNum: "3", Genres: "sf, sf_action", Lang: "ru",
		Works: singleWork("Файлова", "Файл Один, Файл Два"),
	}
	fromOPF := index.BookRecord{
		Title: "Каліброва", Authors: "Опф Один, Опф Два", Year: "2001", Annotation: "Опис",
		Series: "Серія OPF", SeriesNum: "1.5", Genres: "Тег А, Тег Б", Lang: "uk",
		Works: singleWork("Каліброва", "Опф Один, Опф Два"),
	}
	seriesOnly := fromFile
	seriesOnly.Series, seriesOnly.SeriesNum = "Серія OPF", ""
	titleOnly := fromFile
	titleOnly.Title, titleOnly.Works = "Каліброва", singleWork("Каліброва", "Файл Один, Файл Два")
	numberOnly := fromFile
	name := index.BookRecord{Title: "Ім'я", Works: singleWork("Ім'я", "")}
	fb2 := fb2Doc(fileInfo, "")
	for _, tc := range []struct {
		name, file string
		data, opf  []byte
		want       index.BookRecord
	}{
		{"fb2 alone", "Ім'я.fb2", fb2, nil, fromFile},
		{"fb2 without title", "Ім'я.fb2", fb2Doc("", ""), nil, name},
		{"epub alone", "Ім'я.epub", epubDoc(t, calibreInfo, nil), nil, fromOPF},
		{"epub without title", "Ім'я.epub", epubDoc(t, "", nil), nil, name},
		{"full OPF wins", "Ім'я.fb2", fb2, opfDoc(calibreInfo), fromOPF},
		{"empty OPF", "Ім'я.fb2", fb2, opfDoc(""), fromFile},
		{"OPF title only", "Ім'я.fb2", fb2, opfDoc(`<dc:title>Каліброва</dc:title>`), titleOnly},
		{"OPF series without number", "Ім'я.fb2", fb2, opfDoc(`<meta name="calibre:series" content="Серія OPF"/>`), seriesOnly},
		{"OPF number without series", "Ім'я.fb2", fb2, opfDoc(`<meta name="calibre:series_index" content="9"/>`), numberOnly},
		{"format without metadata", "Ім'я.pdf", []byte("%PDF"), opfDoc(calibreInfo), fromOPF},
		{"format without metadata or OPF", "Ім'я.pdf", []byte("%PDF"), nil, name},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := bookJob(t, tc.file, tc.data, tc.opf, nil)
			got, errs := buildRecord(j)
			if len(errs) != 0 {
				t.Fatalf("errors: %v", errs)
			}
			want := tc.want
			want.RelPath, want.Format, want.Size, want.MTime, want.Sidecar = j.rel, j.format, j.size, j.mtime, j.side.Stamp
			if (tc.opf != nil) != (got.Sidecar != "") {
				t.Errorf("Sidecar = %q", got.Sidecar)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestBuildRecordCover(t *testing.T) {
	fileCover, sideCover, bad := pngImage(t, 30, 50), pngImage(t, 40, 60), []byte("not an image")
	withFile := fb2Doc(fileInfo, b64(fileCover))
	badB64 := fb2Doc(fileInfo, "!!!!")
	badImage := fb2Doc(fileInfo, b64(bad))
	noOPFCover := epubDoc(t, calibreInfo+epubCoverMeta, nil)
	for _, tc := range []struct {
		name, file      string
		data, side      []byte
		wantW, wantH    int // 0 - no cover
		wantErr         []string
		withOPF, badOPF bool
	}{
		{name: "fb2", file: "a.fb2", data: withFile, wantW: 30, wantH: 50},
		{name: "epub", file: "a.epub", data: epubDoc(t, epubCoverMeta, fileCover), wantW: 30, wantH: 50},
		{name: "epub cover not in archive", file: "a.epub", data: noOPFCover, wantErr: []string{"embedded cover: "}},
		{name: "bad base64", file: "a.fb2", data: badB64, wantErr: []string{"embedded cover: illegal base64"}},
		{name: "bad image", file: "a.fb2", data: badImage, wantErr: []string{"embedded cover: cover: image: unknown format"}},
		{name: "sidecar wins", file: "a.fb2", data: withFile, withOPF: true, side: sideCover, wantW: 40, wantH: 60},
		{name: "sidecar without cover", file: "a.fb2", data: withFile, withOPF: true, wantW: 30, wantH: 50},
		{name: "sidecar hides a bad file cover", file: "a.fb2", data: badB64, withOPF: true, side: sideCover, wantW: 40, wantH: 60},
		{name: "bad sidecar cover", file: "a.fb2", data: withFile, withOPF: true, side: bad, wantW: 30, wantH: 50, wantErr: []string{"cover.jpg: cover: image: unknown format"}},
		{name: "empty sidecar cover", file: "a.fb2", data: withFile, withOPF: true, side: []byte{}, wantW: 30, wantH: 50, wantErr: []string{"cover.jpg: cover: image: unknown format"}},
		{name: "both covers bad", file: "a.fb2", data: badB64, withOPF: true, side: bad, wantErr: []string{"cover.jpg: cover: image: unknown format", "embedded cover: illegal base64"}},
		{name: "bad OPF keeps its cover", file: "a.fb2", data: withFile, withOPF: true, badOPF: true, side: sideCover, wantW: 40, wantH: 60, wantErr: []string{"metadata.opf: opf: no <package>"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var o []byte
			if tc.withOPF {
				o = opfDoc("")
			}
			if tc.badOPF {
				o = []byte("<html/>")
			}
			j := bookJob(t, tc.file, tc.data, o, tc.side)
			rec, errs := buildRecord(j)
			if rec.Size != j.size {
				t.Errorf("Size = %d, want %d: a bad cover or OPF is not a failed parse", rec.Size, j.size)
			}
			wantErrs(t, errs, tc.wantErr...)
			if tc.wantW == 0 {
				if rec.Cover != nil {
					t.Fatalf("unexpected cover %dx%d", rec.Cover.Width, rec.Cover.Height)
				}
				return
			}
			if rec.Cover == nil || rec.Cover.Width != tc.wantW || rec.Cover.Height != tc.wantH || rec.Cover.MIME != "image/jpeg" {
				t.Fatalf("cover = %+v, want %dx%d", rec.Cover, tc.wantW, tc.wantH)
			}
			if _, format, err := image.Decode(bytes.NewReader(rec.Cover.Data)); err != nil || format != "jpeg" {
				t.Errorf("cover data: %q, %v", format, err)
			}
		})
	}
}

// wantErrs checks that errs has exactly one error per prefix, in order.
func wantErrs(t *testing.T, errs []error, prefixes ...string) {
	t.Helper()
	if len(errs) != len(prefixes) {
		t.Fatalf("errors = %v, want %q", errs, prefixes)
	}
	for i, s := range prefixes {
		if !strings.HasPrefix(errs[i].Error(), s) {
			t.Errorf("error %d = %v, want %q", i, errs[i], s)
		}
	}
}

// A cover.jpg that cannot be read behaves like one that cannot be decoded.
func TestBuildRecordUnreadableSidecarCover(t *testing.T) {
	j := bookJob(t, "a.fb2", fb2Doc(fileInfo, b64(pngImage(t, 30, 50))), opfDoc(calibreInfo), pngImage(t, 40, 60))
	if err := os.Remove(j.side.Cover); err != nil {
		t.Fatal(err)
	}
	rec, errs := buildRecord(j)
	if len(errs) != 1 || !errors.Is(errs[0], os.ErrNotExist) {
		t.Fatalf("errors = %v", errs)
	}
	if rec.Title != "Каліброва" || rec.Cover == nil || rec.Cover.Width != 30 {
		t.Fatalf("record = %+v", rec)
	}
}

// Only a read error leaves a stamp that the next scan does not match.
func TestBuildRecordSidecarStamp(t *testing.T) {
	readErr := &fs.PathError{Op: "read", Path: "x", Err: errors.New("input/output error")}
	old := loadSidecar
	t.Cleanup(func() { loadSidecar = old })
	for _, name := range []string{"a.mobi", "a.fb2"} {
		for _, tc := range []struct {
			name  string
			data  sidecar.Data
			retry bool
		}{
			{"fine", sidecar.Data{}, false},
			{"OPF read error", sidecar.Data{OPFErr: fmt.Errorf("opf: %w", readErr)}, true},
			{"cover read error", sidecar.Data{CoverErr: readErr}, true},
			{"OPF malformed", sidecar.Data{OPFErr: errors.New("opf: no <package> root element")}, false},
			{"OPF too large", sidecar.Data{OPFErr: fmt.Errorf("opf: %w", opf.ErrTooLarge)}, false},
			{"cover malformed", sidecar.Data{Cover: []byte("not an image")}, false},
			{"cover too large", sidecar.Data{CoverErr: fmt.Errorf("sidecar: cover: %w", opf.ErrTooLarge)}, false},
		} {
			loadSidecar = func(sidecar.Ref) sidecar.Data { return tc.data }
			j := bookJob(t, name, fb2Doc(fileInfo, ""), opfDoc(calibreInfo), nil)
			rec, _ := buildRecord(j)
			want := j.side.Stamp
			if tc.retry {
				want = "!" + want
			}
			if rec.Sidecar != want || rec.Size != j.size {
				t.Errorf("%s, %s: stamp %q, size %d; want %q, %d", name, tc.name, rec.Sidecar, rec.Size, want, j.size)
			}
		}
	}
}

func TestBuildRecordParserPanic(t *testing.T) {
	for _, format := range []string{"fb2", "epub"} {
		old := readers[format]
		readers[format] = func(string, string) (bookData, error) { panic("boom") }
		t.Cleanup(func() { readers[format] = old })

		j := bookJob(t, "a."+format, []byte("x"), opfDoc(calibreInfo), pngImage(t, 40, 60))
		rec, errs := buildRecord(j)
		wantErrs(t, errs, "parser panic: boom")
		if rec.Size != failedSize || rec.Title != "Каліброва" || rec.Cover == nil || rec.Sidecar != j.side.Stamp ||
			!reflect.DeepEqual(rec.Works, singleWork("Каліброва", "Опф Один, Опф Два")) {
			t.Errorf("%s: record = %+v", format, rec)
		}

		rec, errs = buildRecord(bookJob(t, "a."+format, []byte("x"), nil, nil))
		wantErrs(t, errs, "parser panic: boom")
		if rec.Size != failedSize || rec.Title != "a" || !reflect.DeepEqual(rec.Works, singleWork("a", "")) {
			t.Errorf("%s without sidecar: record = %+v", format, rec)
		}
	}
}

func TestBuildRecordSidecarPanic(t *testing.T) {
	old := loadSidecar
	loadSidecar = func(sidecar.Ref) sidecar.Data { panic("boom") }
	t.Cleanup(func() { loadSidecar = old })
	j := bookJob(t, "a.fb2", fb2Doc(fileInfo, ""), opfDoc(calibreInfo), nil)
	rec, errs := buildRecord(j)
	wantErrs(t, errs, "sidecar panic: boom")
	if rec.Size != j.size || rec.Title != "Файлова" || rec.Sidecar != j.side.Stamp {
		t.Errorf("record = %+v", rec)
	}
}

// newLibrary returns an empty library in a fresh store and its root folder.
func newLibrary(t *testing.T) (*index.Store, index.Library, string) {
	t.Helper()
	st, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	lib, err := st.AddLibrary("test", "VOL", "Test", ".")
	if err != nil {
		t.Fatal(err)
	}
	return st, lib, t.TempDir()
}

// runWant scans the library and checks the report counts and the paths of
// the problem files, in any order.
func runWant(t *testing.T, st *index.Store, lib index.Library, root string, want Report, problems ...string) Report {
	t.Helper()
	rep, err := Run(context.Background(), st, lib.ID, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, e := range rep.Errors {
		got[e.RelPath]++
	}
	wantPaths := map[string]int{}
	for _, p := range problems {
		wantPaths[p]++
	}
	if rep.Added != want.Added || rep.Updated != want.Updated || rep.Removed != want.Removed ||
		rep.Unchanged != want.Unchanged || !reflect.DeepEqual(got, wantPaths) {
		t.Fatalf("report = %+v, want %+v with problems %q", rep, want, problems)
	}
	return rep
}

func storedBook(t *testing.T, st *index.Store, lib index.Library, rel string) (index.FileStamp, index.BookMeta) {
	t.Helper()
	files, err := st.Files(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := files[rel]
	if !ok {
		t.Fatalf("%s is not in the index: %v", rel, files)
	}
	m, err := st.BookMeta(f.BookID)
	if err != nil {
		t.Fatal(err)
	}
	return f, m
}

// wantCover checks the stored cover size of a book; w == 0 means no cover.
func wantCover(t *testing.T, st *index.Store, lib index.Library, rel string, w, h int) {
	t.Helper()
	f, m := storedBook(t, st, lib, rel)
	c, ok, err := st.Cover(f.BookID)
	if err != nil {
		t.Fatal(err)
	}
	if ok != (w > 0) || m.HasCover != ok || c.Width != w || c.Height != h {
		t.Errorf("%s: cover = %v %dx%d, want %dx%d", rel, ok, c.Width, c.Height, w, h)
	}
}

func TestRunStoresMetadata(t *testing.T) {
	st, lib, root := newLibrary(t)
	write(t, filepath.Join(root, "a.fb2"), fb2Doc(fileInfo, b64(pngImage(t, 30, 50))))
	write(t, filepath.Join(root, "b.epub"), epubDoc(t, calibreInfo+epubCoverMeta, pngImage(t, 40, 60)))
	runWant(t, st, lib, root, Report{Added: 2})

	_, m := storedBook(t, st, lib, "a.fb2")
	if want := (index.BookMeta{
		Title: "Файлова", Authors: "Файл Один, Файл Два", Year: "1988", Annotation: "Анотація файлу",
		Series: "Серія файлу", SeriesNum: "3", Genres: "sf, sf_action", Lang: "ru", HasCover: true,
	}); m != want {
		t.Errorf("fb2 meta = %+v", m)
	}
	_, m = storedBook(t, st, lib, "b.epub")
	if want := (index.BookMeta{
		Title: "Каліброва", Authors: "Опф Один, Опф Два", Year: "2001", Annotation: "Опис",
		Series: "Серія OPF", SeriesNum: "1.5", Genres: "Тег А, Тег Б", Lang: "uk", HasCover: true,
	}); m != want {
		t.Errorf("epub meta = %+v", m)
	}
	wantCover(t, st, lib, "a.fb2", 30, 50)
	wantCover(t, st, lib, "b.epub", 40, 60)
	for _, q := range []string{"каліброва", "опф два"} {
		if h := hits(t, st, q); len(h) != 1 || h[0].RelPath != "b.epub" || h[0].Title != "Каліброва" || h[0].Author != "Опф Один, Опф Два" {
			t.Errorf("%q: %+v", q, h)
		}
	}
}

func TestRunCalibreFolder(t *testing.T) {
	st, lib, root := newLibrary(t)
	dir := filepath.Join(root, "Папка")
	write(t, filepath.Join(dir, "Книга.fb2"), fb2Doc(fileInfo, b64(pngImage(t, 30, 50))))
	write(t, filepath.Join(dir, "Книга.epub"), epubDoc(t, `<dc:title>Епубна</dc:title>`, nil))
	write(t, filepath.Join(dir, "Книга.mobi"), []byte("x"))
	write(t, filepath.Join(dir, "._Інша.fb2"), []byte("x")) // hidden files do not count
	write(t, filepath.Join(dir, "metadata.opf"), opfDoc(`<dc:title>Каліброва</dc:title><meta name="calibre:series" content=""/>`))
	write(t, filepath.Join(dir, "cover.jpg"), pngImage(t, 40, 60))
	runWant(t, st, lib, root, Report{Added: 3})

	for rel, series := range map[string]string{"Папка/Книга.fb2": "Серія файлу", "Папка/Книга.epub": "", "Папка/Книга.mobi": ""} {
		_, m := storedBook(t, st, lib, rel)
		if m.Title != "Каліброва" || m.Series != series {
			t.Errorf("%s: %+v", rel, m)
		}
		wantCover(t, st, lib, rel, 40, 60)
	}
	if h := hits(t, st, "каліброва"); len(h) != 3 {
		t.Errorf("OPF title: %+v", h)
	}
	for _, q := range []string{"файлова", "епубна"} {
		if h := hits(t, st, q); len(h) != 0 {
			t.Errorf("%q: %+v", q, h)
		}
	}
}

func TestRunCalibreCollection(t *testing.T) {
	works := func(opfData []byte) ([]index.WorkRecord, index.BookMeta) {
		st, lib, root := newLibrary(t)
		write(t, filepath.Join(root, "Румбы.fb2"), fixture(t, "rumby.fb2"))
		if opfData != nil {
			write(t, filepath.Join(root, "metadata.opf"), opfData)
		}
		runWant(t, st, lib, root, Report{Added: 1})
		var ws []index.WorkRecord
		for _, q := range []string{"землей рожденные", "чужие дети", "на олимпе все спокойно"} {
			h := hits(t, st, q)
			if len(h) != 1 || !h[0].IsCollection || h[0].WorkOrd != len(ws) {
				t.Fatalf("%q: %+v", q, h)
			}
			ws = append(ws, index.WorkRecord{Title: h[0].Title, Author: h[0].Author, TreePath: h[0].TreePath})
		}
		_, m := storedBook(t, st, lib, "Румбы.fb2")
		// Every work is found by the book title, so this counts them all.
		if h := hits(t, st, m.Title); len(h) != len(ws) {
			t.Fatalf("works of %q: %+v", m.Title, h)
		}
		return ws, m
	}
	plain, m := works(nil)
	if m.Title != "Румбы фантастики. 1988 год. Том II" {
		t.Fatalf("title = %q", m.Title)
	}
	calibre, m := works(opfDoc(`<dc:title>Каліброва</dc:title><dc:creator>Упорядник</dc:creator>`))
	if m.Title != "Каліброва" || m.Authors != "Упорядник" {
		t.Errorf("meta = %+v", m)
	}
	if !reflect.DeepEqual(plain, calibre) || calibre[1].TreePath != "Игорь Пидоренко › ЧУЖИЕ ДЕТИ" {
		t.Errorf("works without OPF %+v\nwith OPF %+v", plain, calibre)
	}
}

func TestRunStrayCover(t *testing.T) {
	st, lib, root := newLibrary(t)
	write(t, filepath.Join(root, "a", "Книга.fb2"), fb2Doc(fileInfo, ""))
	write(t, filepath.Join(root, "a", "cover.jpg"), pngImage(t, 40, 60))
	// Two different books: neither the OPF nor the cover belongs to them.
	for _, name := range []string{"Раз.mobi", "Два.mobi"} {
		write(t, filepath.Join(root, "b", name), []byte("x"))
	}
	write(t, filepath.Join(root, "b", "metadata.opf"), opfDoc(calibreInfo))
	write(t, filepath.Join(root, "b", "cover.jpg"), pngImage(t, 40, 60))
	runWant(t, st, lib, root, Report{Added: 3})
	for _, rel := range []string{"a/Книга.fb2", "b/Раз.mobi", "b/Два.mobi"} {
		wantCover(t, st, lib, rel, 0, 0)
		if f, m := storedBook(t, st, lib, rel); f.Sidecar != "" || m.Title == "Каліброва" {
			t.Errorf("%s: %+v %+v", rel, f, m)
		}
	}
}

func TestRunRescansOnSidecarChange(t *testing.T) {
	st, lib, root := newLibrary(t)
	dir := filepath.Join(root, "dir")
	opfPath, coverPath := filepath.Join(dir, "metadata.opf"), filepath.Join(dir, "cover.jpg")
	write(t, filepath.Join(root, "other.mobi"), []byte("x"))
	write(t, filepath.Join(dir, "Книга.mobi"), []byte("x"))
	runWant(t, st, lib, root, Report{Added: 2})

	const rel = "dir/Книга.mobi"
	remove := func(p string) {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		name  string
		do    func()
		title string
		w, h  int
	}{
		{"OPF added", func() { write(t, opfPath, opfDoc(`<dc:title>Перша</dc:title>`)) }, "Перша", 0, 0},
		{"OPF changed", func() { write(t, opfPath, opfDoc(`<dc:title>Друга назва</dc:title>`)) }, "Друга назва", 0, 0},
		{"cover added", func() { write(t, coverPath, pngImage(t, 40, 60)) }, "Друга назва", 40, 60},
		{"cover removed", func() { remove(coverPath) }, "Друга назва", 0, 0},
		{"OPF removed", func() { remove(opfPath) }, "Книга", 0, 0},
	} {
		step.do()
		runWant(t, st, lib, root, Report{Updated: 1, Unchanged: 1})
		f, m := storedBook(t, st, lib, rel)
		if m.Title != step.title {
			t.Errorf("%s: title = %q", step.name, m.Title)
		}
		if want := sidecar.Find(dir, []string{"Книга"}).Stamp; f.Sidecar != want {
			t.Errorf("%s: stamp = %q, want %q", step.name, f.Sidecar, want)
		}
		wantCover(t, st, lib, rel, step.w, step.h)
		runWant(t, st, lib, root, Report{Unchanged: 2})
	}

	// A book with another name makes the sidecar ambiguous.
	write(t, opfPath, opfDoc(`<dc:title>Перша</dc:title>`))
	runWant(t, st, lib, root, Report{Updated: 1, Unchanged: 1})
	write(t, filepath.Join(dir, "Чужа.mobi"), []byte("x"))
	runWant(t, st, lib, root, Report{Added: 1, Updated: 1, Unchanged: 1})
	if f, m := storedBook(t, st, lib, rel); m.Title != "Книга" || f.Sidecar != "" {
		t.Errorf("after a second book: %+v %+v", f, m)
	}
}

func TestRunBadCover(t *testing.T) {
	st, lib, root := newLibrary(t)
	write(t, filepath.Join(root, "bad64.fb2"), fb2Doc(fileInfo, "!!!!"))
	write(t, filepath.Join(root, "dir", "Бита.fb2"), fb2Doc(`<book-title>Зі зламаним описом</book-title>`, ""))
	write(t, filepath.Join(root, "dir", "metadata.opf"), []byte("<html/>"))
	rep := runWant(t, st, lib, root, Report{Added: 2}, "bad64.fb2", "dir/Бита.fb2")
	for _, e := range rep.Errors {
		switch e.RelPath {
		case "bad64.fb2":
			var corrupt base64.CorruptInputError
			if !errors.As(e.Err, &corrupt) || !strings.HasPrefix(e.Err.Error(), "embedded cover: ") {
				t.Errorf("bad64.fb2: %v", e.Err)
			}
		default:
			if _, want := opf.Parse(strings.NewReader("<html/>")); e.Err.Error() != "metadata.opf: "+want.Error() {
				t.Errorf("%s: %v, want %v", e.RelPath, e.Err, want)
			}
		}
	}
	for _, q := range []string{"файлова", "зі зламаним описом"} {
		if h := hits(t, st, q); len(h) != 1 {
			t.Errorf("%q: %+v", q, h)
		}
	}
	runWant(t, st, lib, root, Report{Unchanged: 2})
}

func TestRunBrokenFileWithSidecar(t *testing.T) {
	st, lib, root := newLibrary(t)
	rels := []string{"a/Книга.fb2", "b/Книга.epub"}
	for _, rel := range rels {
		p := filepath.Join(root, filepath.FromSlash(rel))
		write(t, p, []byte("<FictionBook><body><section>"))
		write(t, filepath.Join(filepath.Dir(p), "metadata.opf"), opfDoc(calibreInfo))
		write(t, filepath.Join(filepath.Dir(p), "cover.jpg"), pngImage(t, 40, 60))
	}
	for i, want := range []Report{{Added: 2}, {Updated: 2}} {
		rep := runWant(t, st, lib, root, want, rels...)
		for _, e := range rep.Errors {
			if want := strings.TrimPrefix(filepath.Ext(e.RelPath), ".") + ": "; !strings.HasPrefix(e.Err.Error(), want) {
				t.Errorf("run %d: %s: %v", i, e.RelPath, e.Err)
			}
		}
		for _, rel := range rels {
			f, m := storedBook(t, st, lib, rel)
			if f.Size != failedSize || f.Sidecar == "" || m.Title != "Каліброва" {
				t.Errorf("run %d: %s: %+v %+v", i, rel, f, m)
			}
			wantCover(t, st, lib, rel, 40, 60)
		}
		if h := hits(t, st, "каліброва опф один"); len(h) != 2 {
			t.Errorf("run %d: %+v", i, h)
		}
	}
}

func TestRunMigratedLibraryReparses(t *testing.T) {
	st, lib, root := newLibrary(t)
	write(t, filepath.Join(root, "a.fb2"), fb2Doc(fileInfo, ""))
	write(t, filepath.Join(root, "b.pdf"), []byte("%PDF"))
	runWant(t, st, lib, root, Report{Added: 2})
	if err := st.SetExtractVersion(lib.ID, 2); err != nil {
		t.Fatal(err)
	}
	runWant(t, st, lib, root, Report{Updated: 2})
	runWant(t, st, lib, root, Report{Unchanged: 2})
}
