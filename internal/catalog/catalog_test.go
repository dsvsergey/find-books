package catalog

import (
	"encoding/base64"
	"reflect"
	"slices"
	"testing"

	"golang.org/x/text/unicode/norm"

	"findbooks/internal/i18n"
	"findbooks/internal/index"
)

func TestKeyRoundTrip(t *testing.T) {
	for _, rel := range []string{"a.fb2", `т/"К<н>и#г%а" 1.fb2`, "📚/e.epub", norm.NFD.String("Ёлка й.fb2"), "../x.fb2", "a\x00b"} {
		id, got, ok := MakeKey(7, rel).Split()
		if !ok || id != 7 || got != rel {
			t.Errorf("round trip of %q = %d, %q, %v", rel, id, got, ok)
		}
	}
	enc := base64.RawURLEncoding.EncodeToString
	for _, bad := range []string{"", "!!!", enc([]byte("7")), enc([]byte("x\x00a")), enc([]byte("7\x00")), enc([]byte("\x00a")), enc([]byte("07\x00a")), string(MakeKey(7, "a")) + "="} {
		if _, _, ok := Key(bad).Split(); ok {
			t.Errorf("Split(%q) ok", bad)
		}
	}
}

func bf(lib int64, rel, format, sidecar string) index.BookFile {
	return index.BookFile{LibraryID: lib, RelPath: rel, Format: format, Sidecar: sidecar, Size: 1, MTime: 1, Title: rel, Authors: "А Б"}
}

func formats(e Entry) (out []string) {
	for _, f := range e.Files {
		out = append(out, f.Format)
	}
	return out
}

func TestBuildGroups(t *testing.T) {
	nfd := norm.NFD.String("Ёлка")
	files := []index.BookFile{
		bf(1, "d/Ёлка.mobi", "mobi", "s"), bf(1, "d/Ёлка.azw3", "azw3", "s"), bf(1, "d/"+nfd+".epub", "epub", "s"),
		bf(1, "d/Ёлка.fb2.zip", "fb2", "s"), bf(1, "d/Ёлка.djvu", "djvu", "s"),
	}
	files[2].HasCover, files[0].HasCover, files[0].HasAnnotation = true, true, true
	es := Build(files)
	if len(es) != 1 {
		t.Fatalf("got %d entries: %+v", len(es), es)
	}
	e := es[0]
	if want := []string{"fb2", "epub", "mobi", "azw3", "djvu"}; !slices.Equal(formats(e), want) {
		t.Errorf("formats = %v, want %v", formats(e), want)
	}
	if e.Key != MakeKey(1, "d/Ёлка.fb2.zip") || e.Title != "d/Ёлка.fb2.zip" || e.LibraryID != 1 {
		t.Errorf("entry = %+v", e)
	}
	if e.Cover == nil || e.Cover.Key != MakeKey(1, "d/"+nfd+".epub") || e.Cover.Version != Version(files[2]) {
		t.Errorf("cover = %+v", e.Cover)
	}
	if e.AnnotationFrom != MakeKey(1, "d/Ёлка.mobi") {
		t.Errorf("annotation from %q", e.AnnotationFrom)
	}
	for _, f := range files {
		if got, ok := EntryOf(files, MakeKey(1, f.RelPath)); !ok || !reflect.DeepEqual(got, e) {
			t.Errorf("EntryOf(%s) = %+v, %v", f.RelPath, got, ok)
		}
	}
	if _, ok := EntryOf(files, MakeKey(2, "d/Ёлка.mobi")); ok {
		t.Error("EntryOf found a file of another library")
	}

	apart := []index.BookFile{
		bf(1, "d/a.fb2", "fb2", ""), bf(1, "d/a.epub", "epub", ""), // no sidecar
		bf(1, "e/b.fb2", "fb2", "s"), bf(2, "e/b.epub", "epub", "s"), // libraries
		bf(1, "f/c.fb2", "fb2", "s"), bf(1, "g/c.epub", "epub", "s"), // folders
		bf(1, "h/d.fb2", "fb2", "s"), bf(1, "h/D.epub", "epub", "s"), // stems
	}
	if es := Build(apart); len(es) != len(apart) {
		t.Errorf("got %d entries, want %d", len(es), len(apart))
	}
	if e := Build(apart[:1])[0]; e.Cover != nil || e.AnnotationFrom != "" {
		t.Errorf("no cover or annotation expected: %+v", e)
	}
}

func TestVersionChanges(t *testing.T) {
	base := []index.BookFile{bf(1, "a.fb2", "fb2", "s"), bf(1, "a.epub", "epub", "s")}
	was := Build(base)[0].Version
	if len(was) != 16 || len(Version(base[0])) != 16 {
		t.Errorf("version lengths: %q %q", was, Version(base[0]))
	}
	for i := range base {
		for name, change := range map[string]func(*index.BookFile){
			"size": func(f *index.BookFile) { f.Size++ }, "mtime": func(f *index.BookFile) { f.MTime++ }, "sidecar": func(f *index.BookFile) { f.Sidecar += "x" },
		} {
			c := slices.Clone(base)
			change(&c[i])
			if Version(c[i]) == Version(base[i]) {
				t.Errorf("file %d: %s did not change the file version", i, name)
			}
			if Build(c)[0].Version == was {
				t.Errorf("file %d: %s did not change the entry version", i, name)
			}
		}
	}
}

func TestSplitAuthors(t *testing.T) {
	for in, want := range map[string][]string{
		"": nil, "Кир Булычев": {"Кир Булычев"}, "Б В,  А Г": {"Б В", "А Г"}, "А Б, , а б, В": {"А Б", "В"},
	} {
		if got := SplitAuthors(in); !slices.Equal(got, want) {
			t.Errorf("SplitAuthors(%q) = %q, want %q", in, got, want)
		}
	}
	if Fold(" "+norm.NFD.String("Йорж Й")+" ") != "йорж й" {
		t.Errorf("Fold = %q", Fold(norm.NFD.String("Йорж Й")))
	}
}

func TestGenres(t *testing.T) {
	if uk, en := GenreName("sf_action", i18n.UK), GenreName("sf_action", i18n.EN); uk != "Бойова фантастика" || en != "Action SF" {
		t.Errorf("sf_action = %q / %q", uk, en)
	}
	if got := GenreName("popadancy", i18n.UK); got != "Попаданці" {
		t.Errorf("popadancy = %q", got)
	}
	if got := GenreName("Мій тег", i18n.UK); got != "Мій тег" {
		t.Errorf("unknown = %q", got)
	}
	for code, n := range genres {
		if n[0] == "" || n[1] == "" {
			t.Errorf("%s: missing a name", code)
		}
	}
	f := bf(1, "a.fb2", "fb2", "")
	f.Genres = "sf_action, Мій тег"
	if got := Build([]index.BookFile{f})[0].Genres; !slices.Equal(got, []string{"sf_action", "Мій тег"}) {
		t.Errorf("Genres = %q", got)
	}
}
