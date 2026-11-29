package fb2

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const fbOpen = `<?xml version="1.0" encoding="utf-8"?><FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">`

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func bookWithCover(href, binaries string) string {
	return fbOpen + `<description><title-info><book-title>T</book-title>` +
		`<coverpage><image ` + href + `/></coverpage></title-info></description>` +
		`<body><section><title><p>Один</p></title><p>text</p></section></body>` + binaries + `</FictionBook>`
}

func TestParseMetadata(t *testing.T) {
	src := fbOpen + `<description><title-info>
<genre>sf</genre><genre> sf_action </genre><book-title>T</book-title>
<annotation><p>Раз <emphasis>два</emphasis></p><empty-line/><p>три   чотири</p></annotation>
<lang>ru</lang>
<sequence name="Перша" number="1.5"/><sequence name="Друга" number="2"/>
</title-info></description><body><section><p>x</p></section></body></FictionBook>`
	b, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := "Раз два\n\nтри чотири"; b.Annotation != want {
		t.Errorf("Annotation = %q, want %q", b.Annotation, want)
	}
	if b.Series != "Перша" || b.SeriesNum != "1.5" {
		t.Errorf("series = %q %q", b.Series, b.SeriesNum)
	}
	if want := []string{"sf", "sf_action"}; !reflect.DeepEqual(b.Genres, want) {
		t.Errorf("Genres = %q", b.Genres)
	}
	if b.Lang != "ru" {
		t.Errorf("Lang = %q", b.Lang)
	}
}

func TestParseAnnotationBareText(t *testing.T) {
	src := fbOpen + `<description><title-info><annotation> просто   текст </annotation></title-info></description></FictionBook>`
	b, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if b.Annotation != "просто текст" {
		t.Errorf("Annotation = %q", b.Annotation)
	}
}

func TestParseMetadataIgnoresSource(t *testing.T) {
	src := fbOpen + `<description><title-info><book-title>T</book-title></title-info>
<src-title-info><genre>fantasy</genre><lang>en</lang><annotation><p>чужа</p></annotation>
<sequence name="Чужа" number="9"/></src-title-info>
<publish-info><sequence name="Видавнича" number="3"/></publish-info>
<document-info><lang>de</lang></document-info></description></FictionBook>`
	b, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if b.Annotation != "" || b.Series != "" || b.SeriesNum != "" || b.Lang != "" || len(b.Genres) != 0 {
		t.Errorf("leaked: %+v", b)
	}
}

func TestParseCover(t *testing.T) {
	raw := []byte("\xff\xd8\xffJPEGDATA-1234567")
	enc := base64.StdEncoding.EncodeToString(raw)
	enc = strings.TrimRight(enc, "=")
	wrapped := enc[:8] + "\n  " + enc[8:16] + "\r\n" + enc[16:]
	other := base64.StdEncoding.EncodeToString([]byte("other"))
	bins := `<binary id="x.png" content-type="image/png">` + other + `</binary>` +
		`<binary id="c.jpg" content-type="image/jpeg">` + wrapped + `</binary>` +
		`<binary id="c.jpg" content-type="image/jpeg">!!!bad!!!</binary>`
	for _, href := range []string{`l:href="#c.jpg"`, `href="c.jpg"`, `xlink:href="#c.jpg"`} {
		p := writeFile(t, "a.fb2", bookWithCover(href, bins))
		b, err := ParseFileWithCover(p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b.Cover, raw) || b.CoverErr != nil {
			t.Errorf("%s: Cover = %q err %v", href, b.Cover, b.CoverErr)
		}
	}

	zp := filepath.Join(t.TempDir(), "a.fb2.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("a.fb2")
	w.Write([]byte(bookWithCover(`l:href="#c.jpg"`, bins)))
	zw.Close()
	f.Close()
	b, err := ParseFileWithCover(zp)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.Cover, raw) {
		t.Errorf("zip Cover = %q", b.Cover)
	}
}

func TestParseCoverMissing(t *testing.T) {
	none := fbOpen + `<description><title-info><book-title>T</book-title></title-info></description><body><section><p>x</p></section></body><binary id="c.jpg">AAAA</binary></FictionBook>`
	for name, src := range map[string]string{
		"no coverpage": none,
		"unknown id":   bookWithCover(`l:href="#nope"`, `<binary id="c.jpg">AAAA</binary>`),
	} {
		b, err := ParseFileWithCover(writeFile(t, "a.fb2", src))
		if err != nil {
			t.Fatal(err)
		}
		if b.Cover != nil || b.CoverErr != nil {
			t.Errorf("%s: Cover %v err %v", name, b.Cover, b.CoverErr)
		}
	}
}

func TestParseCoverBad(t *testing.T) {
	p := writeFile(t, "a.fb2", bookWithCover(`l:href="#c.jpg"`, `<binary id="c.jpg">@@@not base64@@@</binary>`))
	b, err := ParseFileWithCover(p)
	if err != nil {
		t.Fatal(err)
	}
	if b.CoverErr == nil || errors.Is(b.CoverErr, errCoverTooBig) || b.Cover != nil {
		t.Errorf("bad base64: Cover %v err %v", b.Cover, b.CoverErr)
	}
	if b.Title != "T" || len(b.Sections) != 1 || b.Sections[0].Title != "Один" {
		t.Errorf("book not parsed: %+v", b)
	}

	setMaxCover(t, 3000)
	big := base64.StdEncoding.EncodeToString(make([]byte, maxCoverBytes+1))
	p = writeFile(t, "b.fb2", bookWithCover(`l:href="#c.jpg"`, `<binary id="c.jpg">`+big+`</binary><binary id="d">AAAA</binary>`))
	b, err = ParseFileWithCover(p)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(b.CoverErr, errCoverTooBig) || b.Cover != nil {
		t.Errorf("oversize: len %d err %v", len(b.Cover), b.CoverErr)
	}
	if len(b.Sections) != 1 {
		t.Errorf("sections lost")
	}
}

func TestParseKeepsNoCover(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString([]byte("img"))
	p := writeFile(t, "a.fb2", bookWithCover(`l:href="#c.jpg"`, `<binary id="c.jpg">`+enc+`</binary>`))
	for name, fn := range map[string]func(string) (*Book, error){"ParseFile": ParseFile, "ParseTextFile": ParseTextFile} {
		b, err := fn(p)
		if err != nil {
			t.Fatal(err)
		}
		if b.Cover != nil || b.CoverErr != nil {
			t.Errorf("%s: cover kept", name)
		}
	}
}

func totalAlloc(t *testing.T, fn func(string) (*Book, error), path string) (*Book, uint64) {
	t.Helper()
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	b, err := fn(path)
	runtime.ReadMemStats(&m1)
	if err != nil {
		t.Fatal(err)
	}
	return b, m1.TotalAlloc - m0.TotalAlloc
}

// A cover binary far over the limit must stop accumulating at the limit
// instead of being copied whole first.
func TestParseCoverHugeStopsAccumulating(t *testing.T) {
	setMaxCover(t, 1<<20)
	const size = 4 << 20 // three times the limit of 4/3 MB in base64
	p := writeFile(t, "huge.fb2", bookWithCover(`l:href="#c.jpg"`, `<binary id="c.jpg">`+strings.Repeat("A", size)+`</binary>`))

	_, plain := totalAlloc(t, ParseFile, p)
	b, withCover := totalAlloc(t, ParseFileWithCover, p)
	if !errors.Is(b.CoverErr, errCoverTooBig) || b.Cover != nil {
		t.Fatalf("Cover %d err %v", len(b.Cover), b.CoverErr)
	}
	if len(b.Sections) != 1 {
		t.Errorf("sections lost")
	}
	// The buffer doubles up to the limit: 3.4 MB in all; without it 20 MB.
	extra := int64(withCover) - int64(plain)
	t.Logf("%d KB more than ParseFile", extra>>10)
	if extra > 6<<20 {
		t.Errorf("cover parsing allocated %d KB more than ParseFile", extra>>10)
	}
}

func setMaxCover(t *testing.T, n int) {
	old := maxCoverBytes
	maxCoverBytes = n
	t.Cleanup(func() { maxCoverBytes = old })
}
