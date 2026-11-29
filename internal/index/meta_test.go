package index

import (
	"bytes"
	"errors"
	"testing"
)

func TestBookMetaAndCover(t *testing.T) {
	st := newStore(t)
	lib := addLib(t, st, "A")
	b := rumby
	b.Annotation, b.Series, b.SeriesNum, b.Genres, b.Lang, b.Sidecar = "Анотація", "Румбы", "2", "sf, adv", "ru", "a.jpg"
	b.Cover = &CoverRecord{MIME: "image/jpeg", Width: 40, Height: 60, Data: []byte{1, 2, 3}}
	if err := st.WriteBatch(lib.ID, []BookRecord{b, belyaev}, nil); err != nil {
		t.Fatal(err)
	}
	files, err := st.Files(lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	id := files[b.RelPath].BookID
	if files[b.RelPath].Sidecar != "a.jpg" || files[belyaev.RelPath].Sidecar != "" {
		t.Fatalf("sidecars = %q, %q", files[b.RelPath].Sidecar, files[belyaev.RelPath].Sidecar)
	}
	m, err := st.BookMeta(id)
	if err != nil {
		t.Fatal(err)
	}
	want := BookMeta{Title: b.Title, Authors: b.Authors, Year: "1988", Annotation: "Анотація", Series: "Румбы",
		SeriesNum: "2", Genres: "sf, adv", Lang: "ru", HasCover: true}
	if m != want {
		t.Fatalf("meta = %+v, want %+v", m, want)
	}
	c, ok, err := st.Cover(id)
	if err != nil || !ok || c.MIME != "image/jpeg" || c.Width != 40 || c.Height != 60 || !bytes.Equal(c.Data, []byte{1, 2, 3}) {
		t.Fatalf("cover = %+v, %v, %v", c, ok, err)
	}
	if _, ok, err := st.Cover(files[belyaev.RelPath].BookID); ok || err != nil {
		t.Fatalf("book without cover: ok=%v err=%v", ok, err)
	}

	// Replacing the book without a cover drops the old one.
	b.Cover = nil
	if err := st.WriteBatch(lib.ID, []BookRecord{b}, nil); err != nil {
		t.Fatal(err)
	}
	files, _ = st.Files(lib.ID)
	id = files[b.RelPath].BookID
	if m, _ := st.BookMeta(id); m.HasCover {
		t.Fatal("HasCover after replace without cover")
	}
	if n := countRows(t, st, "covers"); n != 0 {
		t.Fatalf("covers rows = %d, want 0", n)
	}

	// Removing the library leaves no covers behind.
	b.Cover = &CoverRecord{MIME: "image/png", Width: 1, Height: 1, Data: []byte{9}}
	if err := st.WriteBatch(lib.ID, []BookRecord{b}, nil); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, st, "covers"); n != 1 {
		t.Fatalf("covers rows = %d, want 1", n)
	}
	if err := st.RemoveLibrary("A"); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, st, "covers"); n != 0 {
		t.Fatalf("covers rows after RemoveLibrary = %d, want 0", n)
	}

	if _, err := st.BookMeta(424242); !errors.Is(err, ErrBookNotFound) {
		t.Fatalf("unknown id: err = %v, want ErrBookNotFound", err)
	}
}

func countRows(t *testing.T, st *Store, table string) int {
	t.Helper()
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
