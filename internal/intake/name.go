// Package intake takes new books into the main folder: what they are, whether
// they are there already, and where they go. It never changes a file that
// exists.
package intake

import (
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Labels are the names used where a book does not say its own.
type Labels struct{ NoAuthor, Untitled string }

// maxPart is how many bytes a folder or file name may take.
const maxPart = 120

// Name returns where a book goes under the main folder: "Author/Title.ext".
// ext is the extension with its dot (".fb2.zip" counts as one).
func Name(l Labels, author, title, stem, ext string) string {
	a := part(author, maxPart)
	if a == "" {
		a = l.NoAuthor
	}
	limit := maxPart - len(ext)
	t := part(title, limit)
	if t == "" {
		t = part(stem, limit)
	}
	if t == "" {
		t = l.Untitled
	}
	return path.Join(a, t+ext)
}

// FileName returns a file name for a book outside the library: "Author -
// Title.ext", or without the author if it is not known.
func FileName(untitled, author, title, stem, ext string) string {
	limit := maxPart - len(ext)
	t := part(title, limit)
	if t == "" {
		t = part(stem, limit)
	}
	if t == "" {
		t = untitled
	}
	if a := part(author, maxPart/2); a != "" {
		t = part(a+" - "+t, limit)
	}
	return t + ext
}

// reserved are the names Windows keeps for devices, with any extension.
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])(\.|$)`)

// part makes s a safe folder or file name of at most limit bytes; "" if
// nothing is left of it.
func part(s string, limit int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.IsSpace(r) || strings.ContainsRune(`/\:*?"<>|`, r) || r == utf8.RuneError {
			return ' '
		}
		return r
	}, s)
	s = trim(norm.NFC.String(strings.Join(strings.Fields(s), " ")))
	if reserved.MatchString(s) {
		s = "_" + s
	}
	if len(s) > limit {
		for limit > 0 && !utf8.RuneStart(s[limit]) {
			limit--
		}
		// the cut must not leave half of a character with its marks behind
		s = trim(norm.NFC.String(s[:limit]))
	}
	return s
}

func trim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r == '.' || unicode.IsSpace(r) })
}
