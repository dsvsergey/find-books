// Package opf reads the metadata of an OPF package document, as found in EPUB
// files and in Calibre's metadata.opf sidecars.
package opf

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"golang.org/x/text/encoding/htmlindex"
)

// Package is the metadata of one book. Empty fields mean "not stated".
type Package struct {
	Title, Year, Description, Lang, Series, SeriesNum string
	Authors, Subjects                                 []string
	CoverHref                                         string // as in the manifest; "" - none
}

// ErrTooLarge reports that an XML document or image exceeds its size limit.
var ErrTooLarge = errors.New("opf: too large")

// maxSize caps the OPF document, counted on bytes actually read.
var maxSize int64 = 10 << 20

var yearRe = regexp.MustCompile(`\b(1[5-9]\d\d|20\d\d)\b`)

// Parse reads one OPF document of at most 10 MB.
func Parse(r io.Reader) (*Package, error) {
	d := xml.NewDecoder(&capReader{r: r, max: maxSize})
	d.Entity = xml.HTMLEntity
	d.CharsetReader = CharsetReader
	s := &state{refines: map[string]map[string]string{}}
	depth := 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("opf: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 && t.Name.Local == "package" {
				s.seenRoot = true
			}
			s.start(t, depth)
		case xml.CharData:
			if s.cur != nil {
				s.cur.addText(string(t))
			}
		case xml.EndElement:
			s.end(t.Name.Local, depth)
			depth--
		}
	}
	if !s.seenRoot {
		return nil, errors.New("opf: no <package> root element")
	}
	return s.result(), nil
}

// CharsetReader decodes known encodings and reads an unknown label as UTF-8.
func CharsetReader(label string, input io.Reader) (io.Reader, error) {
	enc, err := htmlindex.Get(label)
	if err != nil {
		return input, nil
	}
	return enc.NewDecoder().Reader(input), nil
}

// capReader fails with ErrTooLarge once more than max bytes have been read.
type capReader struct {
	r     io.Reader
	max   int64
	total int64
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.total > c.max {
		return 0, ErrTooLarge
	}
	if room := c.max + 1 - c.total; int64(len(p)) > room {
		p = p[:room]
	}
	n, err := c.r.Read(p)
	c.total += int64(n)
	if c.total > c.max {
		return 0, ErrTooLarge
	}
	return n, err
}

type creator struct{ id, role, name string }

type collection struct{ id, name string }

type item struct{ id, href, props string }

// element is a direct child of <metadata> whose text is being collected.
type element struct {
	name  string
	attrs []xml.Attr
	depth int
	text  strings.Builder
	// events replay the content of a description, including nested elements.
	events    []event
	hasNested bool
}

// event is a piece of element content: text, or a nested block/br element.
type event struct {
	text  string
	block bool
	br    bool
}

type state struct {
	seenRoot  bool
	metaDepth int // depth of <metadata>; 0 outside it
	cur       *element

	title, lang, description string
	creators                 []creator
	dates, subjects          []string
	calSeries, calIndex      string
	coverID                  string
	collections              []collection
	refines                  map[string]map[string]string // id -> property -> value
	items                    []item
}

func attr(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func (s *state) start(t xml.StartElement, depth int) {
	switch {
	case t.Name.Local == "metadata" && s.metaDepth == 0:
		s.metaDepth = depth
	case t.Name.Local == "item":
		s.items = append(s.items, item{attr(t.Attr, "id"), strings.TrimSpace(attr(t.Attr, "href")), attr(t.Attr, "properties")})
	}
	if s.cur != nil && depth > s.cur.depth {
		s.cur.nested(t.Name.Local)
	}
	if s.metaDepth > 0 && depth == s.metaDepth+1 {
		s.cur = &element{name: t.Name.Local, attrs: t.Attr, depth: depth}
	}
}

func (s *state) end(name string, depth int) {
	if s.cur != nil && depth > s.cur.depth && !strings.EqualFold(name, "br") {
		s.cur.nested(name)
	}
	if s.cur != nil && s.cur.depth == depth {
		s.finish(s.cur)
		s.cur = nil
	}
	if depth == s.metaDepth {
		s.metaDepth = 0
	}
}

// replayed reports whether the content of e is kept as events.
func (e *element) replayed() bool { return e.name == "description" }

func (e *element) addText(s string) {
	e.text.WriteString(s)
	if e.replayed() {
		e.events = append(e.events, event{text: s})
	}
}

// nested handles a start or end tag inside e; names are case-insensitive as
// in HTML.
func (e *element) nested(name string) {
	e.hasNested = true
	name = strings.ToLower(name)
	switch {
	case !e.replayed():
	case name == "br":
		e.events = append(e.events, event{br: true})
	case blockTags[name]:
		e.events = append(e.events, event{block: true})
	}
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func (s *state) finish(e *element) {
	text := collapse(e.text.String())
	switch e.name {
	case "title":
		if s.title == "" {
			s.title = text
		}
	case "creator":
		if text != "" {
			s.creators = append(s.creators, creator{attr(e.attrs, "id"), attr(e.attrs, "role"), text})
		}
	case "date":
		s.dates = append(s.dates, text)
	case "language":
		if s.lang == "" {
			s.lang = text
		}
	case "subject":
		if text != "" {
			s.subjects = append(s.subjects, text)
		}
	case "description":
		if s.description == "" {
			s.description = e.description()
		}
	case "meta":
		s.meta(e, text)
	}
}

func (s *state) meta(e *element, text string) {
	if name := attr(e.attrs, "name"); name != "" {
		content := collapse(attr(e.attrs, "content"))
		switch name {
		case "calibre:series":
			if s.calSeries == "" {
				s.calSeries = content
			}
		case "calibre:series_index":
			if s.calIndex == "" {
				s.calIndex = content
			}
		case "cover":
			if s.coverID == "" {
				s.coverID = content
			}
		}
		return
	}
	prop := attr(e.attrs, "property")
	if ref := strings.TrimPrefix(attr(e.attrs, "refines"), "#"); ref != "" {
		if s.refines[ref] == nil {
			s.refines[ref] = map[string]string{}
		}
		if _, ok := s.refines[ref][prop]; !ok {
			s.refines[ref][prop] = text
		}
		return
	}
	if prop == "belongs-to-collection" && text != "" {
		s.collections = append(s.collections, collection{attr(e.attrs, "id"), text})
	}
}

func (s *state) result() *Package {
	p := &Package{Title: s.title, Lang: s.lang, Description: s.description, Subjects: s.subjects}
	for _, c := range s.creators {
		role := c.role
		if role == "" && c.id != "" {
			role = s.refines[c.id]["role"]
		}
		if role == "" || strings.EqualFold(role, "aut") {
			p.Authors = append(p.Authors, c.name)
		}
	}
	for _, d := range s.dates {
		if y := yearRe.FindString(d); y != "" {
			p.Year = y
			break
		}
	}
	if s.calSeries != "" {
		p.Series, p.SeriesNum = s.calSeries, s.calIndex
	} else {
		for _, c := range s.collections {
			ref := s.refines[c.id]
			if typ := ref["collection-type"]; c.id != "" && typ != "" && typ != "series" {
				continue
			}
			p.Series, p.SeriesNum = c.name, ref["group-position"]
			break
		}
	}
	p.CoverHref = s.cover()
	return p
}

func (s *state) cover() string {
	for _, it := range s.items {
		for _, prop := range strings.Fields(it.props) {
			if prop == "cover-image" && it.href != "" {
				return it.href
			}
		}
	}
	if s.coverID != "" {
		for _, it := range s.items {
			if it.id == s.coverID {
				return it.href
			}
		}
	}
	return ""
}

// description returns the element content as plain text. Text without nested
// elements is HTML or plain text; with nested elements it is replayed
// literally, so text the author wrote as "&lt;" is not read as markup.
func (e *element) description() string {
	if !e.hasNested {
		return PlainText(e.text.String())
	}
	w := &textWriter{}
	for _, ev := range e.events {
		switch {
		case ev.br:
			w.br()
		case ev.block:
			w.flush()
		default:
			w.literal(ev.text)
		}
	}
	return w.result()
}
