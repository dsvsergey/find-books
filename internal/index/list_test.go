package index

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

func TestBookFiles(t *testing.T) {
	st := newStore(t)
	a, b := addLib(t, st, "A"), addLib(t, st, "B")
	full := BookRecord{
		RelPath: "x/Книга.fb2", Format: "fb2", Size: 10, MTime: 20, Title: "Книга", Authors: "Автор", Year: "1999",
		IsCollection: true, Annotation: "Опис", Series: "Серія", SeriesNum: "1.5", Genres: "sf, sf_action", Sidecar: "1:2;",
		Cover: &CoverRecord{MIME: "image/jpeg", Width: 1, Height: 2, Data: []byte("img")},
		Works: []WorkRecord{{Title: "т1"}, {Title: "т2"}},
	}
	plain := BookRecord{RelPath: "y.pdf", Format: "pdf", Size: 1, MTime: 2, Title: "y", Works: []WorkRecord{{Title: "y"}}}
	if err := st.WriteBatch(a.ID, []BookRecord{full}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.WriteBatch(b.ID, []BookRecord{plain}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := st.BookFiles()
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i].ID == 0 {
			t.Errorf("file %d: no ID", i)
		}
		got[i].ID = 0
	}
	want := []BookFile{
		{LibraryID: a.ID, RelPath: "x/Книга.fb2", Format: "fb2", Size: 10, MTime: 20, Title: "Книга", Authors: "Автор", Year: "1999",
			Series: "Серія", SeriesNum: "1.5", Genres: "sf, sf_action", Sidecar: "1:2;", IsCollection: true, HasCover: true, HasAnnotation: true},
		{LibraryID: b.ID, RelPath: "y.pdf", Format: "pdf", Size: 1, MTime: 2, Title: "y"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("BookFiles:\n got %+v\nwant %+v", got, want)
	}

	f, err := st.BookFileByPath(a.ID, "x/Книга.fb2")
	if err != nil {
		t.Fatal(err)
	}
	if f.ID == 0 {
		t.Error("BookFileByPath: no ID")
	}
	works, err := st.Works(f.ID)
	if err != nil || len(works) != 2 || works[0].Title != "т1" || works[1].Title != "т2" {
		t.Errorf("Works = %+v, %v", works, err)
	}
	f.ID = 0
	if f != want[0] {
		t.Errorf("BookFileByPath = %+v", f)
	}
	for _, c := range []struct {
		lib int64
		rel string
	}{{b.ID, "x/Книга.fb2"}, {a.ID, "nope"}, {999, "y.pdf"}} {
		if _, err := st.BookFileByPath(c.lib, c.rel); !errors.Is(err, ErrBookNotFound) {
			t.Errorf("BookFileByPath(%d, %q) err = %v, want ErrBookNotFound", c.lib, c.rel, err)
		}
	}
}

func TestSearchWhere(t *testing.T) {
	st := newStore(t)
	lib := addLib(t, st, "A")
	var recs []BookRecord
	for i := range 60 {
		recs = append(recs, BookRecord{RelPath: fmt.Sprintf("%d.fb2", i), Format: "fb2", Title: "Зоря", Works: []WorkRecord{{Title: "Зоря"}}})
	}
	if err := st.WriteBatch(lib.ID, recs, nil); err != nil {
		t.Fatal(err)
	}
	mustHits(t, st, Query{Text: "зоря"}, 50)
	all := mustHits(t, st, Query{Text: "зоря", Limit: 100}, 60)
	for _, h := range all {
		if h.LibraryID != lib.ID {
			t.Fatalf("LibraryID = %d, want %d", h.LibraryID, lib.ID)
		}
	}
	// the filter comes before the limit and keeps the order
	last := all[40:]
	keep := map[int64]bool{}
	for _, h := range last {
		keep[h.BookID] = true
	}
	got, err := st.SearchWhere(Query{Text: "зоря", Limit: 5}, func(id int64) bool { return keep[id] })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, last[:5]) {
		t.Errorf("SearchWhere = %+v\nwant %+v", got, last[:5])
	}
	for _, q := range []Query{{}, {Text: "немає"}} {
		if got, err := st.SearchWhere(q, func(int64) bool { return true }); err != nil || len(got) != 0 {
			t.Errorf("SearchWhere(%+v) = %v, %v", q, got, err)
		}
	}
	if got, err := st.SearchWhere(Query{Text: "зоря"}, func(int64) bool { return false }); err != nil || len(got) != 0 {
		t.Errorf("nothing kept: %v, %v", got, err)
	}
}
