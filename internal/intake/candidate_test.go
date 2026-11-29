package intake

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"findbooks/internal/index"
)

func fb2Book(title, author string) []byte {
	first, last, _ := strings.Cut(author, " ")
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><FictionBook><description><title-info><author><first-name>%s</first-name><last-name>%s</last-name></author><book-title>%s</book-title></title-info></description><body><section><p>т</p></section></body></FictionBook>`, first, last, title))
}

func zipped(t *testing.T, files ...any) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := zw.Create(files[i].(string))
		if err != nil {
			t.Fatal(err)
		}
		w.Write(files[i+1].([]byte))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func epubFile(t *testing.T, title, author string) []byte {
	return zipped(t, "META-INF/container.xml", []byte(`<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>`),
		"c.opf", []byte(`<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>`+title+`</dc:title><dc:creator>`+author+`</dc:creator></metadata></package>`))
}

func save(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "upload.part")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInspect(t *testing.T) {
	book := fb2Book("Назва", "Кир Булычев")
	ep := epubFile(t, "Е", "А Б")
	for name, c := range map[string]struct {
		data []byte
		want Candidate
		err  error
	}{
		"a.fb2":       {book, Candidate{Format: "fb2", Ext: ".fb2", Stem: "a", Title: "Назва", Authors: []string{"Кир Булычев"}}, nil},
		"A.FB2":       {book, Candidate{Format: "fb2", Ext: ".fb2", Stem: "A", Title: "Назва", Authors: []string{"Кир Булычев"}}, nil},
		"b.epub":      {ep, Candidate{Format: "epub", Ext: ".epub", Stem: "b", Title: "Е", Authors: []string{"А Б"}}, nil},
		"c.pdf":       {[]byte("%PDF"), Candidate{Format: "pdf", Ext: ".pdf", Stem: "c", Title: "c"}, nil},
		"d.fb2.zip":   {zipped(t, "x.fb2", book), Candidate{Format: "fb2", Ext: ".fb2.zip", Stem: "d", Title: "Назва", Authors: []string{"Кир Булычев"}}, nil},
		"e.zip":       {zipped(t, "dir/Моя.fb2", book, "readme.md", []byte("x"), "__MACOSX/._Моя.fb2", []byte("x")), Candidate{Format: "fb2", Ext: ".fb2", Stem: "Моя", Title: "Назва", Authors: []string{"Кир Булычев"}, Inner: "dir/Моя.fb2", InnerSize: int64(len(book))}, nil},
		"f.zip":       {zipped(t, "../../x.epub", ep), Candidate{Format: "epub", Ext: ".epub", Stem: "x", Title: "Е", Authors: []string{"А Б"}, Inner: "../../x.epub", InnerSize: int64(len(ep))}, nil},
		"g.zip":       {zipped(t, "a.fb2", book, "b.epub", ep), Candidate{}, ErrManyBooks},
		"h.zip":       {zipped(t, "a.exe", []byte("x")), Candidate{}, ErrNoBook},
		"i.fb2.zip":   {zipped(t, "a.fb2", book, "b.fb2", book), Candidate{}, ErrManyBooks},
		"j.zip":       {[]byte("not a zip"), Candidate{}, zip.ErrFormat},
		"k.fb2":       {[]byte("<FictionBook><body>"), Candidate{Format: "fb2", Ext: ".fb2", Stem: "k", Title: "k", Broken: true}, nil},
		"l.epub":      {[]byte("x"), Candidate{Format: "epub", Ext: ".epub", Stem: "l", Title: "l", Broken: true}, nil},
		"m.exe":       {[]byte("x"), Candidate{}, ErrFormat},
		"n":           {book, Candidate{}, ErrFormat},
		"../../o.fb2": {book, Candidate{Format: "fb2", Ext: ".fb2", Stem: "o", Title: "Назва", Authors: []string{"Кир Булычев"}}, nil},
		`c:\d\p.fb2`:  {book, Candidate{Format: "fb2", Ext: ".fb2", Stem: "p", Title: "Назва", Authors: []string{"Кир Булычев"}}, nil},
		"q.fb2":       {fb2Book("", "А Б"), Candidate{Format: "fb2", Ext: ".fb2", Stem: "q", Title: "q", Authors: []string{"А Б"}}, nil},
	} {
		p := save(t, c.data)
		got, err := Inspect(p, name)
		if !errors.Is(err, c.err) || c.err == nil && err != nil {
			t.Errorf("%s: err %v, want %v", name, err, c.err)
			continue
		}
		if c.err != nil {
			continue
		}
		c.want.Path, c.want.Size = p, int64(len(c.data))
		if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, c.want)
		}
		var out bytes.Buffer
		n, err := got.WriteTo(&out)
		want := c.data
		if got.Inner == "dir/Моя.fb2" {
			want = book
		} else if got.Inner != "" {
			want = ep
		}
		if err != nil || n != int64(len(want)) || !bytes.Equal(out.Bytes(), want) {
			t.Errorf("%s: WriteTo = %d bytes, %v", name, n, err)
		}
	}
}

// bomb is a zip whose entry says it is small but is not.
func bomb(t *testing.T, name string, real int) []byte {
	t.Helper()
	var packed bytes.Buffer
	zw := zip.NewWriter(&packed)
	w, _ := zw.Create("x")
	data := bytes.Repeat([]byte(" "), real)
	w.Write(data)
	zw.Close()
	zr, err := zip.NewReader(bytes.NewReader(packed.Bytes()), int64(packed.Len()))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := zr.File[0].OpenRaw()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw = zip.NewWriter(&out)
	rw, err := zw.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(data),
		CompressedSize64: zr.File[0].CompressedSize64, UncompressedSize64: 10})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rw.Write(func() []byte { var b bytes.Buffer; b.ReadFrom(raw); return b.Bytes() }()); err != nil {
		t.Fatal(err)
	}
	zw.Close()
	return out.Bytes()
}

func TestInspectLimits(t *testing.T) {
	was := maxSize
	maxSize = 1000
	t.Cleanup(func() { maxSize = was })
	for name, data := range map[string][]byte{
		"big.pdf": bytes.Repeat([]byte("x"), 1001), "declared.zip": zipped(t, "a.fb2", bytes.Repeat([]byte(" "), 5000)),
		"declared.fb2.zip": zipped(t, "a.fb2", bytes.Repeat([]byte(" "), 5000)),
	} {
		if _, err := Inspect(save(t, data), name); !errors.Is(err, ErrTooBig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// lying archives: nothing more than the limit comes out
	for _, name := range []string{"a.fb2", "a.epub", "a.pdf"} {
		c, err := Inspect(save(t, bomb(t, name, 50000)), "bomb.zip")
		if err != nil {
			continue
		}
		var out bytes.Buffer
		if _, err := c.WriteTo(&out); err == nil || out.Len() > 1000 {
			t.Errorf("%s: %d bytes, %v", name, out.Len(), err)
		}
	}
	if _, err := Inspect(save(t, bytes.Repeat([]byte("x"), 1000)), "ok.pdf"); err != nil {
		t.Error(err)
	}
}

// shelf is indexed files with contents on disk.
type shelf struct {
	dir    string
	files  []index.BookFile
	online map[int64]bool
}

func newShelf(t *testing.T) *shelf {
	return &shelf{dir: t.TempDir(), online: map[int64]bool{1: true, 2: false}}
}

func (s *shelf) add(t *testing.T, lib int64, rel, title, authors string, data []byte) {
	t.Helper()
	p := filepath.Join(s.dir, fmt.Sprint(lib), rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	s.files = append(s.files, index.BookFile{LibraryID: lib, RelPath: rel, Format: strings.TrimPrefix(filepath.Ext(rel), "."), Title: title, Authors: authors, Size: int64(len(data))})
}

func (s *shelf) path(f index.BookFile) (string, bool) {
	return filepath.Join(s.dir, fmt.Sprint(f.LibraryID), f.RelPath), s.online[f.LibraryID]
}

func TestCopies(t *testing.T) {
	a, b := fb2Book("Ёлка", "Кир Булычев"), fb2Book("Інша", "Хтось Там")
	s := newShelf(t)
	s.add(t, 1, "a.fb2", "Ёлка", "Кир Булычев, Другий", a)
	s.add(t, 1, "same size.fb2", "Зовсім", "Не Той", bytes.Repeat([]byte("z"), len(b)))
	s.add(t, 2, "off.pdf", "Документ", "", []byte("%PDF off"))
	s.add(t, 1, "failed.fb2", "failed", "", []byte("broken one"))
	s.files[3].Size = -1
	c := NewCopies(s.files, s.path)
	inspect := func(data []byte, name string) Candidate {
		t.Helper()
		x, err := Inspect(save(t, data), name)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, tc := range []struct {
		what string
		cand Candidate
		rel  string
		ex   bool
	}{
		{"same bytes", inspect(a, "x.fb2"), "a.fb2", true},
		{"zip with an indexed book", inspect(zipped(t, "q.fb2", a), "x.zip"), "a.fb2", true},
		{"same size, other bytes", inspect(b, "x.fb2"), "", false},
		{"same title and an author", inspect(fb2Book("ЕЛКА", "кир булычев"), "x.fb2"), "a.fb2", false},
		{"same title, other author", inspect(fb2Book("Ёлка", "Не Він"), "x.fb2"), "", false},
		{"same title, no author", inspect([]byte("%PDF longer"), "Ёлка.pdf"), "", false},
		{"offline: same size and title", inspect([]byte("%PDF OFF"), "Документ.pdf"), "off.pdf", false},
		{"offline: same size only", inspect([]byte("%PDF OFF"), "Інше.pdf"), "", false},
		{"a file whose parsing failed", inspect([]byte("broken one"), "y.fb2"), "failed.fb2", true},
	} {
		m, err := c.Find(t.Context(), tc.cand)
		if err != nil {
			t.Errorf("%s: %v", tc.what, err)
			continue
		}
		got := ""
		if m.File != nil {
			got = m.File.RelPath
		}
		if got != tc.rel || m.Exact != tc.ex {
			t.Errorf("%s: %q exact %v, want %q %v", tc.what, got, m.Exact, tc.rel, tc.ex)
		}
	}
	// what was just added counts
	s.add(t, 1, "new.fb2", "Інша", "Хтось Там", b)
	c.Add(s.files[len(s.files)-1])
	if m, err := c.Find(t.Context(), inspect(b, "x.fb2")); err != nil || !m.Exact || m.File.RelPath != "new.fb2" {
		t.Errorf("after Add: %+v, %v", m, err)
	}
	// an indexed file that is gone is no copy
	if err := os.Remove(filepath.Join(s.dir, "1", "a.fb2")); err != nil {
		t.Fatal(err)
	}
	if m, err := NewCopies(s.files, s.path).Find(t.Context(), inspect(a, "x.fb2")); err != nil || m.Exact {
		t.Errorf("gone: %+v, %v", m, err)
	}
}

func TestCopiesPreferOnline(t *testing.T) {
	s := newShelf(t)
	s.add(t, 2, "off.fb2", "Т", "А Б", []byte("1"))
	s.add(t, 1, "on.fb2", "Т", "А Б", []byte("22"))
	x, err := Inspect(save(t, fb2Book("Т", "А Б")), "x.fb2")
	if err != nil {
		t.Fatal(err)
	}
	if m, err := NewCopies(s.files, s.path).Find(t.Context(), x); err != nil || m.File == nil || m.File.RelPath != "on.fb2" {
		t.Errorf("%+v, %v", m, err)
	}
}

func TestCopiesHashOnce(t *testing.T) {
	var hashed []string
	was := onHash
	onHash = func(p string) { hashed = append(hashed, filepath.Base(p)) }
	t.Cleanup(func() { onHash = was })
	a := fb2Book("А", "Б В")
	s := newShelf(t)
	s.add(t, 1, "a.fb2", "А", "Б В", a)
	c := NewCopies(s.files, s.path)
	x, err := Inspect(save(t, a), "x.fb2")
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if m, err := c.Find(t.Context(), x); err != nil || !m.Exact {
			t.Fatal(m, err)
		}
	}
	slices.Sort(hashed)
	if !slices.Equal(hashed, []string{"a.fb2", "upload.part"}) {
		t.Errorf("hashed %q", hashed)
	}
	// the book changed on disk, size kept
	p, _ := s.path(s.files[0])
	if err := os.WriteFile(p, bytes.ToUpper(a), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	if m, err := c.Find(t.Context(), x); err != nil || m.Exact {
		t.Errorf("changed file is still a copy: %+v, %v", m, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := NewCopies(s.files, s.path).Find(ctx, x); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestCopiesResetIsAtomic(t *testing.T) {
	a := fb2Book("А", "Б В")
	s := newShelf(t)
	s.add(t, 1, "a.fb2", "А", "Б В", a)
	for i := range 3000 {
		s.files = append(s.files, index.BookFile{LibraryID: 1, RelPath: fmt.Sprint(i), Title: fmt.Sprint("т", i), Size: int64(1e6 + i)})
	}
	s.files[0], s.files[3000] = s.files[3000], s.files[0]
	c := NewCopies(s.files, s.path)
	x, err := Inspect(save(t, a), "x.fb2")
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					c.Reset(s.files)
				}
			}
		})
	}
	for range 300 {
		if m, err := c.Find(t.Context(), x); err != nil || !m.Exact {
			t.Errorf("the copy was missed: %+v, %v", m, err)
			break
		}
	}
	close(stop)
	wg.Wait()
}
