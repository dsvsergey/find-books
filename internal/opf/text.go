package opf

import (
	"html"
	"strings"
	"unicode"
)

// blockTags end a paragraph; they are the only tags besides br that matter.
var blockTags = map[string]bool{
	"p": true, "div": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true,
	"h6": true, "li": true, "ul": true, "ol": true, "blockquote": true, "pre": true,
	"table": true, "tr": true, "section": true, "article": true, "hr": true,
	"dl": true, "dt": true, "dd": true, "header": true, "footer": true,
}

var inlineTags = map[string]bool{
	"a": true, "b": true, "i": true, "u": true, "em": true, "strong": true, "span": true,
	"font": true, "small": true, "big": true, "sub": true, "sup": true, "s": true,
	"strike": true, "code": true, "cite": true, "td": true, "th": true, "tbody": true,
	"thead": true, "body": true, "html": true, "center": true, "img": true,
}

// PlainText turns a description, which may be HTML or plain text with bare
// "<" and "&", into text. Paragraphs are separated by "\n\n", <br> by "\n".
// A blank line in plain text is a paragraph break.
func PlainText(s string) string {
	w := &textWriter{}
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			w.text(s)
			break
		}
		w.text(s[:i])
		s = s[i:]
		n, name, closing := tagAt(s)
		if n == 0 {
			w.text("<")
			s = s[1:]
			continue
		}
		switch {
		case name == "!--":
		case name == "br":
			w.br()
		case blockTags[name]:
			w.flush()
		case (name == "script" || name == "style") && !closing:
			// Skip the element body up to its closing tag.
			if end := strings.Index(strings.ToLower(s[n:]), "</"+name); end >= 0 {
				n += end
			} else {
				n = len(s)
			}
		}
		s = s[n:]
	}
	w.flush()
	return strings.Join(w.paras, "\n\n")
}

// tagAt reports the length of the known HTML tag, comment or declaration
// that s starts with, its lower-case name and whether it is a closing tag.
// Length 0 means the "<" is ordinary text.
func tagAt(s string) (n int, name string, closing bool) {
	if strings.HasPrefix(s, "<!--") {
		end := strings.Index(s[4:], "-->")
		if end < 0 {
			return 0, "", false
		}
		return 4 + end + 3, "!--", false
	}
	j := 1
	if j < len(s) && s[j] == '/' {
		closing = true
		j++
	}
	k := j
	for k < len(s) && (s[k] >= 'a' && s[k] <= 'z' || s[k] >= 'A' && s[k] <= 'Z' || s[k] >= '0' && s[k] <= '9') {
		k++
	}
	name = strings.ToLower(s[j:k])
	if !blockTags[name] && !inlineTags[name] && name != "br" && name != "script" && name != "style" {
		return 0, "", false
	}
	if k < len(s) && s[k] != '>' && s[k] != '/' && !unicode.IsSpace(rune(s[k])) {
		return 0, "", false
	}
	end := strings.IndexByte(s[k:], '>')
	if end < 0 {
		return 0, "", false
	}
	return k + end + 1, name, closing
}

type textWriter struct {
	paras   []string
	cur     strings.Builder
	space   bool // whitespace seen since the last word
	newline int  // newlines in that whitespace
}

func (w *textWriter) text(s string) {
	for _, r := range html.UnescapeString(s) {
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
