package catalog

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"findbooks/internal/index"
)

type File struct {
	Key             Key
	Format, Version string
}

// Entry is one book. Files come in order of preference; the first one names
// the entry and gives its data.
type Entry struct {
	Key                            Key
	LibraryID                      int64
	Version                        string // of all files
	Title, Year, Series, SeriesNum string
	Authors, Genres                []string
	Collection                     bool
	Cover                          *File // the file whose cover is shown
	Files                          []File
	AnnotationFrom                 Key // "" if no file has an annotation
}

// Stamp changes whenever the set of entries does.
func Stamp(entries []Entry) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(string(e.Key) + " " + e.Version + "\n")
	}
	return digest(b.String())
}

type groupKey struct {
	lib  int64
	path string
}

// groupOf says which entry a file belongs to. Only files with Calibre data
// share an entry: equal names elsewhere may be different books.
func groupOf(f index.BookFile) groupKey {
	if f.Sidecar == "" {
		return groupKey{f.LibraryID, f.RelPath}
	}
	dir, name := path.Split(f.RelPath)
	stem := strings.TrimSuffix(name, path.Ext(name))
	if f.Format == "fb2" && strings.EqualFold(path.Ext(name), ".zip") {
		stem = strings.TrimSuffix(stem, path.Ext(stem))
	}
	return groupKey{f.LibraryID, dir + "\x00" + norm.NFC.String(stem)}
}

// Build groups files into entries, in the order their first files appear.
func Build(files []index.BookFile) []Entry {
	groups := make(map[groupKey][]index.BookFile, len(files))
	var order []groupKey
	for _, f := range files {
		g := groupOf(f)
		if _, seen := groups[g]; !seen {
			order = append(order, g)
		}
		groups[g] = append(groups[g], f)
	}
	out := make([]Entry, 0, len(order))
	for _, g := range order {
		out = append(out, entry(groups[g]))
	}
	return out
}

// EntryOf returns the entry that contains the file k.
func EntryOf(files []index.BookFile, k Key) (Entry, bool) {
	lib, rel, ok := k.Split()
	if !ok {
		return Entry{}, false
	}
	i := slices.IndexFunc(files, func(f index.BookFile) bool { return f.LibraryID == lib && f.RelPath == rel })
	if i < 0 {
		return Entry{}, false
	}
	g := groupOf(files[i])
	var group []index.BookFile
	for _, f := range files {
		if f.LibraryID == lib && groupOf(f) == g {
			group = append(group, f)
		}
	}
	return entry(group), true
}

func formatRank(format string) int {
	if i := slices.Index([]string{"fb2", "epub", "mobi"}, format); i >= 0 {
		return i
	}
	return 3
}

func entry(files []index.BookFile) Entry {
	files = slices.Clone(files)
	slices.SortFunc(files, func(a, b index.BookFile) int {
		return cmp.Or(cmp.Compare(formatRank(a.Format), formatRank(b.Format)), cmp.Compare(a.Format, b.Format), cmp.Compare(a.RelPath, b.RelPath))
	})
	m := files[0]
	e := Entry{
		Key: MakeKey(m.LibraryID, m.RelPath), LibraryID: m.LibraryID,
		Title: m.Title, Year: m.Year, Series: m.Series, SeriesNum: m.SeriesNum,
		Authors: SplitAuthors(m.Authors), Genres: splitList(m.Genres), Collection: m.IsCollection,
	}
	var versions strings.Builder
	for _, f := range files {
		file := File{Key: MakeKey(f.LibraryID, f.RelPath), Format: f.Format, Version: Version(f)}
		e.Files = append(e.Files, file)
		versions.WriteString(string(file.Key) + " " + file.Version + "\n")
		if f.HasCover && e.Cover == nil {
			e.Cover = &file
		}
		if f.HasAnnotation && e.AnnotationFrom == "" {
			e.AnnotationFrom = file.Key
		}
	}
	e.Version = digest(versions.String())
	return e
}

// Fold is the form in which author names are compared.
func Fold(s string) string { return strings.ToLower(strings.TrimSpace(norm.NFC.String(s))) }

// SplitAuthors splits an index author list, dropping blanks and repeats.
func SplitAuthors(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range splitList(s) {
		if f := Fold(a); !seen[f] {
			seen[f] = true
			out = append(out, a)
		}
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ", ") {
		if part = strings.Trim(part, ", "); part != "" {
			out = append(out, part)
		}
	}
	return out
}
