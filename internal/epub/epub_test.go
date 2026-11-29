package epub

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"findbooks/internal/opf"
)

const container = `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`

func opfDoc(cover string) string {
	return `<package xmlns="http://www.idpf.org/2007/opf" version="2.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:title>Книга</dc:title><dc:creator>Автор</dc:creator><dc:date>2001</dc:date>` + cover + `</metadata>
<manifest><item id="c" href="` + `HREF` + `"/></manifest></package>`
}

func makeEPUB(t *testing.T, files map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	zw.Close()
	p := filepath.Join(t.TempDir(), "b.epub")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func epubWith(t *testing.T, href string, extra map[string][]byte) string {
	t.Helper()
	files := map[string][]byte{
		"META-INF/container.xml": []byte(container),
		"OEBPS/content.opf":      []byte(strings.Replace(opfDoc(`<meta name="cover" content="c"/>`), "HREF", href, 1)),
	}
	for k, v := range extra {
		files[k] = v
	}
	return makeEPUB(t, files)
}

func TestParseFile(t *testing.T) {
	jpg := []byte("JPEGDATA")
	for name, c := range map[string]struct {
		href  string
		entry string
	}{
		"escaped": {"images/%D0%BE.jpg", "OEBPS/images/о.jpg"},
		"parent":  {"../c.jpg", "c.jpg"},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := ParseFile(epubWith(t, c.href, map[string][]byte{c.entry: jpg}))
			if err != nil {
				t.Fatal(err)
			}
			if b.Title != "Книга" || b.Year != "2001" || len(b.Authors) != 1 {
				t.Errorf("%+v", b.Package)
			}
			if b.CoverErr != nil || !bytes.Equal(b.Cover, jpg) {
				t.Errorf("Cover=%q err=%v", b.Cover, b.CoverErr)
			}
		})
	}
}

func TestParseFileEPUB3(t *testing.T) {
	o := `<package version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>T3</dc:title></metadata>
<manifest><item id="i" href="cov.png" properties="cover-image"/></manifest></package>`
	p := makeEPUB(t, map[string][]byte{
		"META-INF/container.xml": []byte(container),
		"OEBPS/content.opf":      []byte(o),
		"OEBPS/cov.png":          []byte("PNG"),
	})
	b, err := ParseFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(b.Cover) != "PNG" || b.CoverErr != nil || b.Title != "T3" {
		t.Errorf("%+v %q %v", b.Package, b.Cover, b.CoverErr)
	}
}

func TestParseFileNoCover(t *testing.T) {
	p := makeEPUB(t, map[string][]byte{
		"META-INF/container.xml": []byte(container),
		"OEBPS/content.opf":      []byte(`<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>X</dc:title></metadata></package>`),
	})
	b, err := ParseFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if b.Cover != nil || b.CoverErr != nil || b.Title != "X" {
		t.Errorf("%+v %v", b.Cover, b.CoverErr)
	}
}

func TestParseFileMissingCoverEntry(t *testing.T) {
	b, err := ParseFile(epubWith(t, "nope.jpg", nil))
	if err != nil {
		t.Fatal(err)
	}
	if b.CoverErr == nil || b.Cover != nil || b.Title != "Книга" {
		t.Errorf("CoverErr=%v Cover=%v", b.CoverErr, b.Cover)
	}
}

func TestParseFileBadCoverHref(t *testing.T) {
	for _, href := range []string{"../../etc/passwd", "../../../x.jpg", "%zz.jpg", "/../x"} {
		b, err := ParseFile(epubWith(t, href, map[string][]byte{"x.jpg": []byte("a")}))
		if err != nil {
			t.Fatalf("%s: %v", href, err)
		}
		if b.CoverErr == nil || b.Cover != nil {
			t.Errorf("%s: want CoverErr, got %v / %q", href, b.CoverErr, b.Cover)
		}
	}
}

func TestParseFileCoverTooLarge(t *testing.T) {
	old := maxCover
	maxCover = 10
	t.Cleanup(func() { maxCover = old })
	p := epubWith(t, "c.jpg", map[string][]byte{"OEBPS/c.jpg": bytes.Repeat([]byte("x"), 11)})
	b, err := ParseFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(b.CoverErr, opf.ErrTooLarge) || b.Cover != nil {
		t.Errorf("CoverErr = %v", b.CoverErr)
	}
	p = epubWith(t, "c.jpg", map[string][]byte{"OEBPS/c.jpg": bytes.Repeat([]byte("x"), 10)})
	b, err = ParseFile(p)
	if err != nil || b.CoverErr != nil || len(b.Cover) != 10 {
		t.Errorf("at limit: %v %v %d", err, b.CoverErr, len(b.Cover))
	}
}

func TestParseFileContainerTooLarge(t *testing.T) {
	old := maxXML
	maxXML = 50
	t.Cleanup(func() { maxXML = old })
	_, err := ParseFile(epubWith(t, "c.jpg", nil))
	if !errors.Is(err, opf.ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseFileBroken(t *testing.T) {
	dir := t.TempDir()
	notZip := filepath.Join(dir, "n.epub")
	os.WriteFile(notZip, []byte("not a zip"), 0o644)
	cases := map[string]string{
		"not zip":      notZip,
		"no container": makeEPUB(t, map[string][]byte{"a.txt": []byte("x")}),
		"bad container": makeEPUB(t, map[string][]byte{
			"META-INF/container.xml": []byte(`<container><rootfiles/></container>`)}),
		"missing opf": makeEPUB(t, map[string][]byte{
			"META-INF/container.xml": []byte(container)}),
		"missing file": filepath.Join(dir, "absent.epub"),
	}
	for name, p := range cases {
		if _, err := ParseFile(p); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestParseFileContainerCharset(t *testing.T) {
	c := strings.Replace(container, `version="1.0"?>`, `version="1.0" encoding="us-ascii"?>`, 1)
	p := epubWith(t, "c.jpg", map[string][]byte{"META-INF/container.xml": []byte(c), "OEBPS/c.jpg": []byte("J")})
	b, err := ParseFile(p)
	if err != nil || b.Title != "Книга" {
		t.Fatalf("%v %+v", err, b)
	}
}
