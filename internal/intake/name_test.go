package intake

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var labels = Labels{NoAuthor: "Без автора", Untitled: "Без назви"}

func checkName(t *testing.T, got, ext string) {
	t.Helper()
	parts := strings.Split(got, "/")
	if len(parts) != 2 || !filepath.IsLocal(filepath.FromSlash(got)) || !utf8.ValidString(got) || got != norm.NFC.String(got) {
		t.Fatalf("bad name %q", got)
	}
	if !strings.HasSuffix(parts[1], ext) || parts[1] == ext {
		t.Fatalf("name %q lost its extension %q or stem", got, ext)
	}
	for _, p := range parts {
		stem := strings.TrimSuffix(p, ext)
		if len(p) > 120 || p == "" || strings.HasPrefix(p, ".") || strings.HasSuffix(p, ".") || strings.TrimSpace(p) != p || strings.TrimSpace(stem) != stem {
			t.Fatalf("bad part %q of %q", p, got)
		}
		for _, r := range p {
			if r < ' ' || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
				t.Fatalf("bad rune %q in %q", r, got)
			}
		}
	}
}

func TestName(t *testing.T) {
	long := strings.Repeat("Ж", 300)
	for _, c := range []struct{ author, title, stem, ext, want string }{
		{"Кир Булычев", "Заповедник сказок", "x", ".fb2", "Кир Булычев/Заповедник сказок.fb2"},
		{"", "", "файл", ".pdf", "Без автора/файл.pdf"},
		{"А", "", "файл", ".fb2", "А/файл.fb2"},
		{"..", ".", "", ".fb2", "Без автора/Без назви.fb2"},
		{"/etc", "../passwd", "", ".fb2", "etc/passwd.fb2"},
		{`a/b\c:d*?"<>|e`, "x\x00\n\ty", "", ".epub", "a b c d e/x y.epub"},
		{"CON", "con", "", ".fb2", "_CON/_con.fb2"},
		{"lpt1.x", "nul.tar", "", ".fb2", "_lpt1.x/_nul.tar.fb2"},
		{" .А. ", " ..Назва.. ", "", ".fb2", "А/Назва.fb2"},
		{"📚", "🚀", "", ".fb2", "📚/🚀.fb2"},
		{norm.NFD.String("Йорж"), norm.NFD.String("Ёж"), "", ".fb2", "Йорж/Ёж.fb2"},
		{"???", "***", "///", ".fb2", "Без автора/Без назви.fb2"},
		{"А", "Том 1. Початок", "", ".fb2.zip", "А/Том 1. Початок.fb2.zip"},
		{"\xff\xfe", "ok\xff", "", ".fb2", "Без автора/ok.fb2"},
	} {
		got := Name(labels, c.author, c.title, c.stem, c.ext)
		checkName(t, got, c.ext)
		if got != c.want {
			t.Errorf("Name(%q, %q, %q, %q) = %q, want %q", c.author, c.title, c.stem, c.ext, got, c.want)
		}
	}
	got := Name(labels, long, long, "", ".fb2.zip")
	checkName(t, got, ".fb2.zip")
	if a, _, _ := strings.Cut(got, "/"); len(a) != 120 {
		t.Errorf("long author is %d bytes", len(a))
	}
}

func FuzzName(f *testing.F) {
	f.Add("Кир", "Назва", "stem")
	f.Add("..", "a/../b", "CON")
	f.Add("  .", "‮", "́")
	f.Fuzz(func(t *testing.T, author, title, stem string) {
		checkName(t, Name(labels, author, title, stem, ".fb2"), ".fb2")
	})
}

func TestFileName(t *testing.T) {
	long := strings.Repeat("Ж", 300)
	for _, c := range []struct{ author, title, stem, ext, want string }{
		{"Стівен Кінг", "Воно", "x", ".epub", "Стівен Кінг - Воно.epub"},
		{"", "Воно", "x", ".epub", "Воно.epub"},
		{"А", "", "файл", ".pdf", "А - файл.pdf"},
		{"", "..", "", ".fb2.zip", "Без назви.fb2.zip"},
		{"А", "a/b:c\n\"d\"", "", ".fb2", "А - a b c d.fb2"},
		{"", "CON", "", ".fb2", "_CON.fb2"},
		{"📚", "🚀", "", ".fb2", "📚 - 🚀.fb2"},
		{"..", "Назва", "", ".fb2", "Назва.fb2"},
	} {
		got := FileName("Без назви", c.author, c.title, c.stem, c.ext)
		checkName(t, "x/"+got, c.ext)
		if got != c.want {
			t.Errorf("FileName(%q, %q, %q, %q) = %q, want %q", c.author, c.title, c.stem, c.ext, got, c.want)
		}
	}
	got := FileName("Без назви", long, "Воно "+long, "", ".fb2.zip")
	if checkName(t, "x/"+got, ".fb2.zip"); len(got) > 120 || !strings.Contains(got, "Ж - Воно Ж") {
		t.Errorf("long: %d bytes, %q", len(got), got)
	}
}
