package opf

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const calibreOPF = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="uuid_id" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:title>  Майстер   і Маргарита </dc:title>
    <dc:creator opf:role="aut" opf:file-as="Булгаков">Михайло  Булгаков</dc:creator>
    <dc:creator>Другий Автор</dc:creator>
    <dc:creator opf:role="trl">Перекладач</dc:creator>
    <dc:contributor opf:role="bkp">calibre (5.0)</dc:contributor>
    <dc:date>2012-09-15T10:00:00+00:00</dc:date>
    <dc:language>uk</dc:language>
    <dc:subject>Класика</dc:subject>
    <dc:subject> </dc:subject>
    <dc:subject>Роман</dc:subject>
    <dc:description>&lt;p&gt;Опис&lt;/p&gt;</dc:description>
    <meta name="calibre:series" content="Серія А"/>
    <meta name="calibre:series_index" content="2.0"/>
    <meta name="cover" content="cover"/>
  </metadata>
  <manifest>
    <item id="cover" href="cover.jpg" media-type="image/jpeg"/>
  </manifest>
</package>`

func TestParseCalibre(t *testing.T) {
	p, err := Parse(strings.NewReader(calibreOPF))
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Майстер і Маргарита" {
		t.Errorf("Title = %q", p.Title)
	}
	if got := strings.Join(p.Authors, "|"); got != "Михайло Булгаков|Другий Автор" {
		t.Errorf("Authors = %q", got)
	}
	if p.Year != "2012" || p.Lang != "uk" {
		t.Errorf("Year=%q Lang=%q", p.Year, p.Lang)
	}
	if got := strings.Join(p.Subjects, "|"); got != "Класика|Роман" {
		t.Errorf("Subjects = %q", got)
	}
	if p.Description != "Опис" {
		t.Errorf("Description = %q", p.Description)
	}
	if p.Series != "Серія А" || p.SeriesNum != "2.0" {
		t.Errorf("Series=%q/%q", p.Series, p.SeriesNum)
	}
	if p.CoverHref != "cover.jpg" {
		t.Errorf("CoverHref = %q", p.CoverHref)
	}
}

func TestParseYear(t *testing.T) {
	for date, want := range map[string]string{
		"0101-01-01T00:00:00+00:00": "",
		"1999":                      "1999",
		"":                          "",
	} {
		src := `<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:date>` + date + `</dc:date></metadata></package>`
		p, err := Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		if p.Year != want {
			t.Errorf("date %q: Year = %q, want %q", date, p.Year, want)
		}
	}
}

const epub3OPF = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>Назва</dc:title>
    <dc:creator id="a1">Автор Один</dc:creator>
    <dc:creator id="a2">Перекладач</dc:creator>
    <dc:creator id="a3">Автор Два</dc:creator>
    <dc:creator id="a4">Без Ролі</dc:creator>
    <meta refines="#a1" property="role" scheme="marc:relators">aut</meta>
    <meta refines="#a2" property="role" scheme="marc:relators">trl</meta>
    <meta refines="#a3" property="role">aut</meta>
    <meta property="belongs-to-collection" id="c1">Перша серія</meta>
    <meta refines="#c1" property="collection-type">series</meta>
    <meta refines="#c1" property="group-position">3</meta>
    <meta property="belongs-to-collection" id="c2">Друга серія</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/>
    <item id="ci" href="images/%D0%BE.jpg" properties="scripted cover-image" media-type="image/jpeg"/>
  </manifest>
</package>`

func TestParseEPUB3(t *testing.T) {
	p, err := Parse(strings.NewReader(epub3OPF))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.Authors, "|"); got != "Автор Один|Автор Два|Без Ролі" {
		t.Errorf("Authors = %q", got)
	}
	if p.Series != "Перша серія" || p.SeriesNum != "3" {
		t.Errorf("Series=%q/%q", p.Series, p.SeriesNum)
	}
	if p.CoverHref != "images/%D0%BE.jpg" {
		t.Errorf("CoverHref = %q", p.CoverHref)
	}
}

func TestParseCalibreSeriesWins(t *testing.T) {
	src := `<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<meta property="belongs-to-collection" id="c">Колекція</meta>
<meta name="calibre:series" content="Калібр"/>
</metadata></package>`
	p, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if p.Series != "Калібр" || p.SeriesNum != "" {
		t.Errorf("Series=%q/%q", p.Series, p.SeriesNum)
	}
}

func TestParseEPUB2(t *testing.T) {
	src := `<package version="2.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:title>T</dc:title><meta name="cover" content="img1"/></metadata>
<manifest><item id="x" href="x.html"/><item id="img1" href="pics/c.png" media-type="image/png"/></manifest></package>`
	p, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if p.CoverHref != "pics/c.png" {
		t.Errorf("CoverHref = %q", p.CoverHref)
	}
	if p.Title != "T" || len(p.Authors) != 0 {
		t.Errorf("%+v", p)
	}
}

func TestParseCP1251(t *testing.T) {
	src := "<?xml version=\"1.0\" encoding=\"windows-1251\"?><package><metadata xmlns:dc=\"http://purl.org/dc/elements/1.1/\"><dc:title>\xcf\xf0\xe8\xe2\xb3\xf2</dc:title></metadata></package>"
	p, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Привіт" {
		t.Errorf("Title = %q", p.Title)
	}
}

func TestParseBad(t *testing.T) {
	for name, src := range map[string]string{
		"truncated": `<package><metadata><dc:title xmlns:dc="http://purl.org/dc/elements/1.1/">abc`,
		"no root":   `<html><body>hi</body></html>`,
		"empty":     ``,
	} {
		if _, err := Parse(strings.NewReader(src)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestParseTooLarge(t *testing.T) {
	old := maxSize
	maxSize = 100
	t.Cleanup(func() { maxSize = old })
	src := `<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + strings.Repeat("x", 200) + `</dc:title></metadata></package>`
	if _, err := Parse(strings.NewReader(src)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	ok := `<package><metadata/></package>`
	if _, err := Parse(strings.NewReader(ok)); err != nil {
		t.Fatalf("under limit: %v", err)
	}
}

func TestParseDescription(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"nested":         {"<p>A</p><p>B</p>", "A\n\nB"},
		"nested br":      {"x<br/>y", "x\ny"},
		"nested literal": {"<p>1 < 2 &amp;lt;b&amp;gt;</p>", "1 < 2 &lt;b&gt;"},
		"escaped":        {"&lt;p&gt;A&lt;/p&gt;&lt;p&gt;B&lt;/p&gt;", "A\n\nB"},
		"plain":          {"one\n\ntwo", "one\n\ntwo"},
	} {
		src := `<package><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:description>` + c.in + `</dc:description></metadata></package>`
		if name == "nested literal" {
			src = strings.Replace(src, "1 < 2", "1 &lt; 2", 1)
		}
		p, err := Parse(strings.NewReader(src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if p.Description != c.want {
			t.Errorf("%s: Description = %q, want %q", name, p.Description, c.want)
		}
	}
}

func TestParseDescriptionTagCase(t *testing.T) {
	const doc = `<package xmlns:dc="x"><metadata><dc:description>%s</dc:description></metadata></package>`
	for in, want := range map[string]string{
		`<P>A</P><P>B</P>`:         "A\n\nB",
		`<Div>A</Div>B`:            "A\n\nB",
		`<p>A<BR/>B<Br></Br>C</p>`: "A\nB\nC",
		`A<EM>B</EM>C`:             "ABC",
	} {
		p, err := Parse(strings.NewReader(fmt.Sprintf(doc, in)))
		if err != nil {
			t.Fatal(err)
		}
		if p.Description != want {
			t.Errorf("%s: %q, want %q", in, p.Description, want)
		}
	}
}

// Only a description is replayed; other elements need no events.
func TestEventsOnlyForDescription(t *testing.T) {
	for name, want := range map[string]int{"description": 2, "title": 0, "meta": 0} {
		e := &element{name: name}
		e.addText("a")
		e.nested("p")
		if len(e.events) != want || e.text.String() != "a" {
			t.Errorf("%s: %d events, want %d; text %q", name, len(e.events), want, e.text.String())
		}
	}
}
