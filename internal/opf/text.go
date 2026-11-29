package opf

import (
	"html"
	"strings"
	"unicode"
)

// maxTag bounds how far a single "<" is followed while deciding whether it
// starts a tag, so that hostile input costs linear time overall.
const maxTag = 64 << 10

var blockTags = setOf("p div h1 h2 h3 h4 h5 h6 li ul ol blockquote pre table tr section article hr dl dt dd header footer main figure figcaption nav aside address form fieldset tbody thead tfoot caption details summary body html")

// inlineTags are the remaining HTML elements; their tags are dropped and
// their text is kept.
var inlineTags = setOf("a abbr acronym applet area audio b base basefont bdi bdo big button canvas center cite code col colgroup data datalist del dfn dialog dir em embed font frame frameset i iframe img input ins kbd label legend link map mark menu meta meter noframes noscript object optgroup option output param picture progress q rp rt ruby s samp select slot small source span strike strong sub sup svg td template textarea th time title track tt u var video wbr")

// droppedTags lose their content when the element is closed.
var droppedTags = setOf("script style head")

func setOf(names string) map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(names) {
		m[n] = true
	}
	return m
}

// PlainText turns a description, which may be HTML or plain text with bare
// "<" and "&", into text. Paragraphs are separated by "\n\n", <br> by "\n".
// A blank line in plain text is a paragraph break. "<...>" is markup only
// when it names an HTML element (or a namespaced one such as o:p) and has
// well-formed name=value attributes; anything else stays literal.
func PlainText(s string) string {
	w := &textWriter{}
	var noComment, noGT bool
	noClose := map[string]bool{}
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			w.text(s)
			break
		}
		w.text(s[:i])
		s = s[i:]
		switch {
		case strings.HasPrefix(s, "<!--"):
			if !noComment {
				if e := strings.Index(s[4:], "-->"); e >= 0 {
					s = s[4+e+3:]
					continue
				}
				noComment = true
			}
			s = s[4:] // unclosed: drop the opener only
			continue
		case hasPrefixFold(s, "<!doctype") || strings.HasPrefix(s, "<?"):
			if !noGT {
				if e := strings.IndexByte(s, '>'); e >= 0 {
					s = s[e+1:]
					continue
				}
				noGT = true
			}
			w.text("<")
			s = s[1:]
			continue
		}
		t, ok := parseTag(s)
		if !ok {
			w.text("<")
			s = s[1:]
			continue
		}
		s = s[t.n:]
		switch {
		case t.name == "br":
			w.br()
		case blockTags[t.name]:
			w.flush()
		case droppedTags[t.name] && !t.closing && !t.self && !noClose[t.name]:
			if k := closeEnd(s, t.name); k >= 0 {
				s = s[k:]
			} else {
				noClose[t.name] = true // unclosed: only the opener goes
			}
		}
	}
	return w.result()
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && lowerASCII(s[:len(prefix)]) == prefix
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// closeEnd returns the offset just past the next </name> tag in s, or -1.
func closeEnd(s, name string) int {
	pat := "</" + name
	for from := 0; from < len(s); {
		k := strings.IndexByte(s[from:], '<')
		if k < 0 {
			return -1
		}
		p := from + k
		from = p + 1
		if len(s)-p < len(pat) || lowerASCII(s[p:p+len(pat)]) != pat {
			continue
		}
		if q := p + len(pat); q < len(s) && isNameChar(s[q]) {
			continue
		}
		if e := strings.IndexByte(s[p:], '>'); e >= 0 {
			return p + e + 1
		}
		return len(s)
	}
	return -1
}

type tag struct {
	n             int
	name          string
	closing, self bool
}

func isLetter(c byte) bool   { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isNameChar(c byte) bool { return isLetter(c) || c >= '0' && c <= '9' }
func isSpace(c byte) bool    { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// parseTag recognises a known HTML tag at the start of s.
func parseTag(s string) (tag, bool) {
	if len(s) > maxTag {
		s = s[:maxTag]
	}
	var t tag
	i := 1
	if i < len(s) && s[i] == '/' {
		t.closing = true
		i++
	}
	start := i
	if i >= len(s) || !isLetter(s[i]) {
		return t, false
	}
	for i < len(s) && isNameChar(s[i]) {
		i++
	}
	ns := false
	if i+1 < len(s) && s[i] == ':' && isLetter(s[i+1]) {
		ns = true
		i++
		for i < len(s) && isNameChar(s[i]) {
			i++
		}
	}
	t.name = lowerASCII(s[start:i])
	if !ns && !blockTags[t.name] && !inlineTags[t.name] && !droppedTags[t.name] && t.name != "br" {
		return t, false
	}
	for {
		j := i
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			return t, false
		}
		switch s[i] {
		case '>':
			t.n = i + 1
			return t, true
		case '/':
			i++
			for i < len(s) && isSpace(s[i]) {
				i++
			}
			if i >= len(s) || s[i] != '>' {
				return t, false
			}
			t.self = true
			t.n = i + 1
			return t, true
		}
		if t.closing || i == j { // closing tags take no attributes; attributes need a space
			return t, false
		}
		k := i
		for i < len(s) && (isNameChar(s[i]) || s[i] == '-' || s[i] == '_' || s[i] == ':' || s[i] == '.') {
			i++
		}
		if i == k {
			return t, false
		}
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i >= len(s) || s[i] != '=' {
			return t, false
		}
		i++
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			return t, false
		}
		if q := s[i]; q == '"' || q == '\'' {
			e := strings.IndexByte(s[i+1:], q)
			if e < 0 {
				return t, false
			}
			i += e + 2
			continue
		}
		k = i
		for i < len(s) && !isSpace(s[i]) && s[i] != '>' && !strings.ContainsRune("\"'=<`", rune(s[i])) {
			i++
		}
		if i == k {
			return t, false
		}
	}
}

type textWriter struct {
	paras   []string
	cur     strings.Builder
	space   bool // whitespace seen since the last word
	newline int  // newlines in that whitespace
}

// text adds text that may contain HTML entities.
func (w *textWriter) text(s string) { w.literal(html.UnescapeString(s)) }

// literal adds text as it is, apart from whitespace handling.
func (w *textWriter) literal(s string) {
	for _, r := range s {
		if unicode.IsSpace(r) {
			w.space = true
			if r == '\n' {
				w.newline++
			}
			continue
		}
		switch {
		case w.newline >= 2:
			w.flush()
		case w.space && w.cur.Len() > 0 && !strings.HasSuffix(w.cur.String(), "\n"):
			w.cur.WriteByte(' ')
		}
		w.space, w.newline = false, 0
		w.cur.WriteRune(r)
	}
}

func (w *textWriter) br() {
	w.cur.WriteByte('\n')
	w.space, w.newline = false, 0
}

func (w *textWriter) flush() {
	if p := strings.Trim(w.cur.String(), " \n"); p != "" {
		w.paras = append(w.paras, p)
	}
	w.cur.Reset()
	w.space, w.newline = false, 0
}

func (w *textWriter) result() string {
	w.flush()
	return strings.Join(w.paras, "\n\n")
}
