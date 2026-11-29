package fb2

import (
	"encoding/base64"
	"encoding/xml"
	"errors"
	"strings"
)

// maxCoverBytes caps a decoded cover image.
const maxCoverBytes = 20 << 20

// maxCoverBase64 is the most base64 characters (whitespace excluded) a cover
// binary may hold; the buffer never grows past it, the rest is discarded.
const maxCoverBase64 = maxCoverBytes/3*4 + 8

var errCoverTooBig = errors.New("fb2: cover image too large")

// options selects what parse keeps besides metadata.
type options struct {
	text  bool // section text in Section.Blocks
	cover bool // cover image in Book.Cover
}

// annotation collects the paragraphs of <annotation> in title-info.
type annotation struct {
	paras []string
	cur   strings.Builder
}

func (a *annotation) flush() {
	if s := collapse(a.cur.String()); s != "" {
		a.paras = append(a.paras, s)
	}
	a.cur.Reset()
}

func (a *annotation) String() string { return strings.Join(a.paras, "\n\n") }

// annotationBreak reports whether element name separates annotation
// paragraphs; inline markup (emphasis, strong, a, ...) does not.
func annotationBreak(name string) bool {
	switch name {
	case "p", "v", "subtitle", "text-author", "td", "th", "tr", "title",
		"empty-line", "poem", "stanza", "cite", "epigraph", "table":
		return true
	}
	return false
}

// startMeta handles the title-info metadata elements that are not in the
// original title/author/date set. It runs before name is pushed on p.path.
func (p *parser) startMeta(t xml.StartElement) {
	name := t.Name.Local
	switch p.parent() {
	case "title-info":
		switch name {
		case "annotation":
			if p.ann == nil && !p.annDone {
				p.ann = &annotation{}
				p.annDepth = len(p.path)
			}
		case "sequence":
			if p.book.Series == "" {
				p.book.Series = collapse(attr(t, "name"))
				p.book.SeriesNum = collapse(attr(t, "number"))
			}
		}
	case "coverpage":
		if name == "image" && p.coverID == "" && len(p.path) >= 2 && p.path[len(p.path)-2] == "title-info" {
			p.coverID = strings.TrimPrefix(strings.TrimSpace(attr(t, "href")), "#")
		}
	}
	if p.ann != nil && annotationBreak(name) {
		p.ann.flush()
	}
}

func (p *parser) endMeta(name string) {
	if p.ann == nil {
		return
	}
	if annotationBreak(name) {
		p.ann.flush()
	}
	// p.path has already been popped: the annotation closed when it is
	// back to the depth recorded at its start tag.
	if name == "annotation" && len(p.path) == p.annDepth {
		p.ann.flush()
		p.book.Annotation = p.ann.String()
		p.ann, p.annDone = nil, true
	}
}

// textMeta handles character data of the metadata elements.
func (p *parser) textMeta(s string) {
	switch {
	case p.ann != nil:
		p.ann.cur.WriteString(s)
	case p.at("title-info", "genre"):
		p.genre += s
	case p.at("title-info", "lang"):
		p.lang += s
	}
}

// endTitleInfoChild stores genre and lang when they close; p.path is
// already popped.
func (p *parser) endTitleInfoChild(name string) {
	switch {
	case name == "genre" && p.parent() == "title-info":
		if g := collapse(p.genre); g != "" {
			p.book.Genres = append(p.book.Genres, g)
		}
		p.genre = ""
	case name == "lang" && p.parent() == "title-info":
		if p.book.Lang == "" {
			p.book.Lang = collapse(p.lang)
		}
		p.lang = ""
	}
}

// binary handles a <binary> start tag: the cover is decoded, anything else
// is skipped undecoded.
func (p *parser) binary(t xml.StartElement) error {
	if !p.opts.cover || p.coverID == "" || p.coverDone || attr(t, "id") != p.coverID {
		return p.d.Skip()
	}
	p.coverDone = true
	var (
		b      []byte
		tooBig bool
	)
	for depth := 1; depth > 0; {
		tok, err := p.d.Token()
		if err != nil {
			return err
		}
		switch c := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if tooBig {
				continue
			}
			for i := 0; i < len(c); i++ {
				ch := c[i]
				if ch == ' ' || ch == '\n' || ch == '\r' || ch == '\t' {
					continue
				}
				if len(b) >= maxCoverBase64 {
					tooBig, b = true, nil
					break
				}
				if len(b) == cap(b) {
					// Double (append grows large slices by 1.25x, which
					// allocates several times the limit in total).
					nb := make([]byte, len(b), min(max(2*cap(b), 4096), maxCoverBase64))
					copy(nb, b)
					b = nb
				}
				b = append(b, ch)
			}
		}
	}
	if tooBig {
		p.book.CoverErr = errCoverTooBig
		return nil
	}
	b = []byte(strings.TrimRight(string(b), "="))
	decoded := make([]byte, base64.RawStdEncoding.DecodedLen(len(b)))
	n, err := base64.RawStdEncoding.Decode(decoded, b)
	if err != nil {
		p.book.CoverErr = err
		return nil
	}
	if n > maxCoverBytes {
		p.book.CoverErr = errCoverTooBig
		return nil
	}
	if n > 0 {
		p.book.Cover = decoded[:n]
	}
	return nil
}
