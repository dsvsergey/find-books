package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"findbooks/internal/catalog"
	"findbooks/internal/index"
	"findbooks/internal/platform"
)

// lib is a library with real files under root.
type lib struct {
	*env
	st     *index.Store
	dbPath string
	l      index.Library
	root   string
	online bool
	opened []string
	fail   error
}

func newLib(t *testing.T, recs ...index.BookRecord) *lib {
	t.Helper()
	x := &lib{root: t.TempDir(), online: true}
	x.st, x.dbPath = newStore(t)
	var err error
	if x.l, err = x.st.AddLibrary("Моя", "VOL", "Диск", "books"); err != nil {
		t.Fatal(err)
	}
	x.put(t, recs...)
	open := func(kind string) func(string) error {
		return func(p string) error {
			x.opened = append(x.opened, kind+" "+p)
			return x.fail
		}
	}
	x.env = newEnv(t, Deps{
		Store: x.st, Open: open("open"), Reveal: open("reveal"),
		Root: func(string, string) (string, bool) { return x.root, x.online },
	})
	return x
}

func (x *lib) put(t *testing.T, recs ...index.BookRecord) {
	t.Helper()
	for i := range recs {
		if recs[i].Format == "" {
			recs[i].Format = strings.TrimPrefix(filepath.Ext(recs[i].RelPath), ".")
		}
		if recs[i].Works == nil {
			recs[i].Works = []index.WorkRecord{{Title: recs[i].Title, Author: recs[i].Authors, TreePath: recs[i].Title}}
		}
		p := filepath.Join(x.root, filepath.FromSlash(recs[i].RelPath))
		if filepath.IsLocal(filepath.FromSlash(recs[i].RelPath)) {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := x.st.WriteBatch(x.l.ID, recs, nil); err != nil {
		t.Fatal(err)
	}
}

func (x *lib) key(rel string) string { return string(catalog.MakeKey(x.l.ID, rel)) }

func (x *lib) json(t *testing.T, target string, want int) map[string]any {
	t.Helper()
	w := x.get(target)
	if w.Code != want {
		t.Fatalf("GET %s: %d %s", target, w.Code, w.Body)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("GET %s: Content-Type %q", target, ct)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("GET %s: Cache-Control %q", target, w.Header().Get("Cache-Control"))
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	return m
}

func (x *lib) post(target, key string) (int, string) {
	body, _ := json.Marshal(map[string]string{"key": key})
	w := x.do("POST", target, string(body), x.origin)
	return w.Code, w.Body.String()
}

func jpg(s string) *index.CoverRecord {
	return &index.CoverRecord{MIME: "image/jpeg", Width: 1, Height: 1, Data: []byte(s)}
}

var (
	antho = index.BookRecord{RelPath: "Збірка.fb2", Title: "Збірка", Authors: "А Б, В Г", Year: "1988", IsCollection: true, MTime: 5, Size: 1,
		Annotation: "Опис\n\n<b>", Series: "С", SeriesNum: "2", Genres: "sf_action, Тег", Cover: jpg("img1"),
		Works: []index.WorkRecord{{Title: "Зоря перша", Author: "А Б"}, {Title: "Ніч", Author: "В Г"}, {Title: "Зоря друга", Author: "В Г"}}}
	duoFB2  = index.BookRecord{RelPath: "Д/Дві.fb2", Title: "Дві", Authors: "Д Е", Sidecar: "s", MTime: 6, Size: 1}
	duoEPUB = index.BookRecord{RelPath: "Д/Дві.epub", Title: "Дві", Authors: "Д Е", Sidecar: "s", MTime: 7, Size: 1, Annotation: "З епаба", Cover: jpg("img2")}
)

func keysOf(m any) (out []string) {
	for k := range m.(map[string]any) {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func wantKeys(t *testing.T, what string, m any, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := keysOf(m); !slices.Equal(got, want) {
		t.Errorf("%s fields = %v, want %v", what, got, want)
	}
}

func TestListShape(t *testing.T) {
	x := newLib(t, antho, duoFB2, duoEPUB)
	m := x.json(t, "/api/list", 200)
	wantKeys(t, "list", m, "lang", "text", "libraries", "entries", "stamp")
	if m["lang"] != "uk" {
		t.Errorf("lang = %v", m["lang"])
	}
	libs := m["libraries"].([]any)
	wantKeys(t, "library", libs[0], "id", "name", "volume", "online", "count", "stale")
	if l := libs[0].(map[string]any); l["name"] != "Моя" || l["volume"] != "Диск" || l["online"] != true || l["count"] != 2.0 {
		t.Errorf("library = %v", l)
	}
	es := m["entries"].([]any)
	if len(es) != 2 {
		t.Fatalf("%d entries", len(es))
	}
	byKey := map[string]map[string]any{}
	for _, e := range es {
		wantKeys(t, "entry", e, "key", "lib", "ver", "title", "authors", "series", "num", "year", "genres", "collection", "cover", "files")
		byKey[e.(map[string]any)["key"].(string)] = e.(map[string]any)
	}
	a := byKey[x.key("Збірка.fb2")]
	if fmt.Sprintf("%v %v %v %v %v %v", a["authors"], a["genres"], a["series"], a["num"], a["year"], a["collection"]) != "[А Б В Г] [Бойова фантастика Тег] С 2 1988 true" {
		t.Errorf("antho = %v", a)
	}
	d := byKey[x.key("Д/Дві.fb2")]
	wantKeys(t, "cover", d["cover"], "key", "ver")
	if d["cover"].(map[string]any)["key"] != x.key("Д/Дві.epub") || len(d["files"].([]any)) != 2 || len(d["genres"].([]any)) != 0 {
		t.Errorf("duo = %v", d)
	}
	wantKeys(t, "file", d["files"].([]any)[0], "key", "format", "ver")
	if s := x.get("/api/list").Body.String(); strings.Contains(s, "Опис") || strings.Contains(s, x.root) {
		t.Error("the list contains an annotation or a path")
	}
}

func TestLibraries(t *testing.T) {
	x := newLib(t, antho)
	x.online = false
	m := x.json(t, "/api/libraries", 200)
	wantKeys(t, "libraries", m, "libraries", "stamp")
	if l := m["libraries"].([]any)[0].(map[string]any); l["online"] != false || l["count"] != 1.0 {
		t.Errorf("library = %v", l)
	}
}

func TestEmptyIndex(t *testing.T) {
	st, _ := newStore(t)
	e := newEnv(t, Deps{Store: st})
	if b := e.get("/api/list").Body.String(); !strings.Contains(b, `"entries":[]`) || !strings.Contains(b, `"libraries":[]`) {
		t.Errorf("list = %s", b)
	}
}

func TestBook(t *testing.T) {
	x := newLib(t, antho, duoFB2, duoEPUB)
	m := x.json(t, "/api/book?key="+x.key("Збірка.fb2"), 200)
	wantKeys(t, "book", m, "key", "ver", "annotation", "works")
	ws := m["works"].([]any)
	if m["annotation"] != "Опис\n\n<b>" || len(ws) != 3 || fmt.Sprint(ws[1]) != "map[author:В Г title:Ніч]" {
		t.Errorf("book = %v", m)
	}
	m = x.json(t, "/api/book?key="+x.key("Д/Дві.epub"), 200) // any file of the entry
	if m["key"] != x.key("Д/Дві.fb2") || m["annotation"] != "З епаба" || len(m["works"].([]any)) != 0 {
		t.Errorf("duo = %v", m)
	}
	for _, k := range []string{"", "!!", x.key("nope.fb2")} {
		wantKeys(t, "error", x.json(t, "/api/book?key="+k, 404), "error")
	}
}

func TestCoverVersions(t *testing.T) {
	x := newLib(t, antho)
	url := func() string {
		c := x.json(t, "/api/list", 200)["entries"].([]any)[0].(map[string]any)["cover"].(map[string]any)
		return "/api/cover?key=" + c["key"].(string) + "&v=" + c["ver"].(string)
	}
	old := url()
	w := x.get(old)
	if w.Body.String() != "img1" || w.Header().Get("Content-Type") != "image/jpeg" || w.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Fatalf("cover: %v %q", w.Header(), w.Body)
	}
	changed := antho
	changed.MTime, changed.Cover = 99, jpg("img3")
	x.put(t, changed)
	if w := x.get(old); w.Body.String() != "img3" || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("old version: %v %q", w.Header(), w.Body)
	}
	if now := url(); now == old || x.get(now).Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Errorf("new version %s", now)
	}
	plain := index.BookRecord{RelPath: "p.pdf", Title: "p"}
	x.put(t, plain)
	for _, k := range []string{"", "!", x.key("nope"), x.key("p.pdf")} {
		if w := x.get("/api/cover?key=" + k); w.Code != 404 {
			t.Errorf("cover of %q: %d", k, w.Code)
		}
	}
}

func results(t *testing.T, x *lib, q string) (out []map[string]any) {
	t.Helper()
	m := x.json(t, "/api/search?"+q, 200)
	wantKeys(t, "search", m, "results", "stamp")
	for _, r := range m["results"].([]any) {
		wantKeys(t, "result", r, "key", "works")
		out = append(out, r.(map[string]any))
	}
	return out
}

func TestSearchCollapses(t *testing.T) {
	x := newLib(t, antho, duoFB2, duoEPUB, index.BookRecord{RelPath: "z.fb2", Title: "Зоря", Authors: "Я"})
	rs := results(t, x, "q="+url.QueryEscape("зоря"))
	if len(rs) != 2 || rs[0]["key"] != x.key("z.fb2") || rs[1]["key"] != x.key("Збірка.fb2") {
		t.Fatalf("results = %v", rs)
	}
	if len(rs[0]["works"].([]any)) != 0 {
		t.Errorf("works of a single book = %v", rs[0])
	}
	ords := []float64{}
	for _, w := range rs[1]["works"].([]any) {
		wantKeys(t, "work", w, "ord", "title")
		ords = append(ords, w.(map[string]any)["ord"].(float64))
	}
	slices.Sort(ords)
	if !slices.Equal(ords, []float64{0, 2}) {
		t.Errorf("ords = %v", ords)
	}
	if rs := results(t, x, "q="+url.QueryEscape("дві")); len(rs) != 1 || rs[0]["key"] != x.key("Д/Дві.fb2") {
		t.Errorf("formats are not one result: %v", rs)
	}
}

func TestSearchFiltersBeforeCut(t *testing.T) {
	var recs []index.BookRecord
	for i := range 1200 {
		recs = append(recs, index.BookRecord{RelPath: fmt.Sprintf("b%d.fb2", i), Format: "fb2", Title: "Зоря", Authors: "Інший"})
	}
	recs = append(recs, index.BookRecord{RelPath: "last.fb2", Format: "fb2", Title: "Довга назва книги про те як зоря зійшла над морем і лісом", Authors: "Хтось, Іван Є", Series: "Ряд"},
		index.BookRecord{RelPath: "no.fb2", Format: "fb2", Title: "Ще одна довга назва де зоря згадана наприкінці усіх слів"})
	x := newLib(t, recs...)
	if rs := results(t, x, "q="+url.QueryEscape("зоря")); len(rs) != 1000 {
		t.Errorf("unfiltered: %d results", len(rs))
	}
	q := func(k, v string) string {
		return "q=" + url.QueryEscape("зоря") + "&" + k + "=" + url.QueryEscape(v)
	}
	for _, c := range []struct{ query, want string }{
		{q("author", "  іван є"), "last.fb2"}, {q("series", "Ряд"), "last.fb2"}, {q("author", ""), "no.fb2"},
	} {
		if rs := results(t, x, c.query); len(rs) != 1 || rs[0]["key"] != x.key(c.want) {
			t.Errorf("%s: %d results", c.query, len(rs))
		}
	}
	if rs := results(t, x, q("lib", "999")); len(rs) != 0 {
		t.Errorf("another library: %d results", len(rs))
	}
	if rs := results(t, x, q("lib", fmt.Sprint(x.l.ID))); len(rs) != 1000 {
		t.Errorf("this library: %d results", len(rs))
	}
	if w := x.get("/api/search?" + q("lib", "x")); w.Code != 400 {
		t.Errorf("bad lib: %d", w.Code)
	}
}

func TestSearchOddInput(t *testing.T) {
	x := newLib(t, antho)
	for _, q := range []string{"", "   ", `"`, "*", "AND (", "зоря OR", "\x00", strings.Repeat("а ", 3000)} {
		results(t, x, "q="+url.QueryEscape(q))
	}
}

func TestActionsByKey(t *testing.T) {
	x := newLib(t, antho, duoFB2, duoEPUB)
	real, err := filepath.EvalSymlinks(x.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ target, rel, want string }{
		{"/api/open", "Д/Дві.epub", "open"}, {"/api/open", "Д/Дві.fb2", "open"}, {"/api/reveal", "Збірка.fb2", "reveal"},
	} {
		x.opened = nil
		code, body := x.post(c.target, x.key(c.rel))
		want := c.want + " " + filepath.Join(real, filepath.FromSlash(c.rel))
		if code != 200 || strings.TrimSpace(body) != "{}" || !slices.Equal(x.opened, []string{want}) {
			t.Errorf("%s %s: %d %s, opened %q, want %q", c.target, c.rel, code, body, x.opened, want)
		}
	}
	x.opened = nil
	if err := os.Remove(filepath.Join(x.root, "Збірка.fb2")); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"", "!", "/etc/passwd", x.key("../x.fb2"), x.key("nope.fb2"), x.key("Збірка.fb2")} {
		if code, body := x.post("/api/open", k); code != 404 || !strings.Contains(body, `"error"`) {
			t.Errorf("open %q: %d %s", k, code, body)
		}
	}
	good := `{"key":"` + x.key("Д/Дві.fb2") + `"}`
	for name, edit := range map[string]func(*http.Request){
		"none": nil, "foreign": func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
		"null": func(r *http.Request) { r.Header.Set("Origin", "null") }, "https": func(r *http.Request) { r.Header.Set("Origin", "https://"+x.host) },
	} {
		if w := x.do("POST", "/api/open", good, edit); w.Code != 403 {
			t.Errorf("Origin %s: %d", name, w.Code)
		}
	}
	if w := x.get("/api/open?key=" + x.key("Д/Дві.fb2")); w.Code != 405 && w.Code != 404 {
		t.Errorf("GET open: %d", w.Code)
	}
	for _, body := range []string{"", "x", `{"key":1}`, `{"key":"` + strings.Repeat("a", maxBody) + `"}`} {
		if w := x.do("POST", "/api/open", body, x.origin); w.Code != 400 && w.Code != 404 {
			t.Errorf("body %.20q: %d", body, w.Code)
		}
	}
	if len(x.opened) != 0 {
		t.Errorf("opened %q", x.opened)
	}
}

func TestActionsStayInLibrary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges")
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.fb2"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	x := newLib(t, duoFB2)
	if err := os.Symlink(filepath.Join(outside, "secret.fb2"), filepath.Join(x.root, "link.fb2")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(x.root, "dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(x.root, "run.command"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("run.command", filepath.Join(x.root, "inner.fb2")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("Д", filepath.Join(x.root, "innerdir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(x.root, "folder.fb2"), 0o755); err != nil {
		t.Fatal(err)
	}
	var recs []index.BookRecord
	rels := []string{"inner.fb2", "innerdir/Дві.fb2", "link.fb2", "dir/secret.fb2", "folder.fb2", "../" + filepath.Base(outside) + "/secret.fb2"}
	for _, r := range rels {
		recs = append(recs, index.BookRecord{RelPath: r, Format: "fb2", Title: "t", Works: []index.WorkRecord{{Title: "t"}}})
	}
	if err := x.st.WriteBatch(x.l.ID, recs, nil); err != nil {
		t.Fatal(err)
	}
	for _, r := range rels {
		if code, _ := x.post("/api/open", x.key(r)); code != 404 {
			t.Errorf("%s: %d", r, code)
		}
	}
	if len(x.opened) != 0 {
		t.Errorf("opened %q", x.opened)
	}
}

func TestActionErrors(t *testing.T) {
	x := newLib(t, duoFB2)
	k := x.key("Д/Дві.fb2")
	check := func(name string, want int) {
		t.Helper()
		code, body := x.post("/api/open", k)
		if code != want || !strings.Contains(body, `"error":"`) || strings.Contains(body, x.root) {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	x.fail = errors.New("boom " + x.root)
	check("failed", 500)
	x.fail = platform.ErrUnsupported
	check("unsupported", 501)
	x.fail = nil
	if err := os.RemoveAll(filepath.Join(x.root, "Д")); err != nil {
		t.Fatal(err)
	}
	check("gone", 404)
	x.online, x.opened = false, nil
	check("offline", 409)
	if len(x.opened) != 0 {
		t.Errorf("opened %q", x.opened)
	}
}

func TestNoWrites(t *testing.T) {
	x := newLib(t, antho, duoFB2, duoEPUB)
	db, err := sql.Open("sqlite", x.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	version := func() (v int) {
		if err := db.QueryRow(`PRAGMA data_version`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	was := version()
	for _, p := range []string{"/", "/api/list", "/api/libraries", "/api/book?key=" + x.key("Збірка.fb2"), "/api/cover?key=" + x.key("Збірка.fb2"), "/api/search?q=x"} {
		x.get(p)
	}
	x.post("/api/open", x.key("Д/Дві.fb2"))
	if v := version(); v != was {
		t.Error("the index was written to")
	}
	x.put(t, index.BookRecord{RelPath: "n.fb2", Title: "n"})
	if v := version(); v == was {
		t.Error("the check does not notice writes")
	}
}

func TestRequestsDuringUpdate(t *testing.T) {
	x := newLib(t, antho, duoFB2, duoEPUB)
	other, err := index.Open(x.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 30 {
			r := antho
			r.Format, r.MTime = "fb2", int64(i)
			if err := other.WriteBatch(x.l.ID, []index.BookRecord{r}, nil); err != nil {
				t.Error(err)
			}
		}
	})
	for range 3 {
		wg.Go(func() {
			for range 20 {
				for _, p := range []string{"/api/list", "/api/search?q=" + url.QueryEscape("зоря"), "/api/book?key=" + x.key("Збірка.fb2"), "/api/cover?key=" + x.key("Збірка.fb2")} {
					if w := x.get(p); w.Code != 200 {
						t.Errorf("%s: %d %s", p, w.Code, w.Body)
					}
				}
			}
		})
	}
	wg.Wait()
}

func TestStamp(t *testing.T) {
	x := newLib(t, duoEPUB)
	stamps := func() (out []string) {
		for _, p := range []string{"/api/list", "/api/libraries", "/api/search?q=x", "/api/search?q="} {
			out = append(out, x.json(t, p, 200)["stamp"].(string))
		}
		return out
	}
	was := stamps()
	for _, s := range append(was, stamps()...) {
		if s == "" || s != was[0] {
			t.Fatalf("stamps differ without a change: %q", was)
		}
	}
	x.online = false // a disk is not the index
	if now := stamps(); now[0] != was[0] {
		t.Error("the stamp changed with a disk")
	}
	x.put(t, duoFB2)
	added := stamps()
	if _, err := x.st.AddLibrary("Порожня", "V2", "D2", "r"); err != nil {
		t.Fatal(err)
	}
	if lib := stamps(); added[0] == was[0] || lib[0] == added[0] || slices.Contains(lib, added[0]) {
		t.Errorf("stamps: %s, after a book %s, after a library %s", was[0], added[0], lib[0])
	}
}
