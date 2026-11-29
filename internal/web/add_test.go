package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"findbooks/internal/catalog"
	"findbooks/internal/extract"
	"findbooks/internal/index"
	"findbooks/internal/libman"
	"findbooks/internal/platform"
	"findbooks/internal/scan"
)

// house is a server with a main folder and a Downloads folder.
type house struct {
	*env
	st        *index.Store
	lib       index.Library
	main, dl  string
	mu        sync.Mutex
	mainErr   error
	fresh     bool
	chosen    string
	chooseErr error
	setErr    error
}

func newHouse(t *testing.T) *house {
	t.Helper()
	h := &house{main: filepath.Join(t.TempDir(), "Книги"), dl: t.TempDir()}
	if err := os.Mkdir(h.main, 0o755); err != nil {
		t.Fatal(err)
	}
	h.st, _ = newStore(t)
	var err error
	if h.lib, err = h.st.AddLibrary("Книги", "VOL", "Диск", "Книги"); err != nil {
		t.Fatal(err)
	}
	if err := h.st.SetExtractVersion(h.lib.ID, extract.Version); err != nil {
		t.Fatal(err)
	}
	h.env = newEnv(t, Deps{
		Store: h.st,
		Root:  func(string, string) (string, bool) { return h.main, true },
		Scan: func(ctx context.Context, st *index.Store, l index.Library, p func(scan.Progress)) (scan.Report, error) {
			return scan.Run(ctx, st, l.ID, h.main, p)
		},
		Main: func() (libman.Main, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			m := libman.Main{Dir: filepath.Join(h.main, "sub"), Library: h.lib, Root: h.main, Prefix: "sub", New: h.fresh}
			h.fresh = false
			if h.mainErr != nil {
				return libman.Main{}, h.mainErr
			}
			return m, os.MkdirAll(m.Dir, 0o755)
		},
		PeekMain:     func() (string, error) { return filepath.Join(h.main, "sub"), h.mainErr },
		SetMain:      func(d string) error { h.chosen = d; return h.setErr },
		ChooseFolder: func(string) (string, error) { return "/picked", h.chooseErr },
		Downloads:    func() (string, error) { return h.dl, nil },
	})
	t.Cleanup(func() { h.jobs.stop(time.Second) })
	return h
}

func fb2Book(title, author string) []byte {
	first, last, _ := strings.Cut(author, " ")
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><FictionBook><description><title-info><author><first-name>%s</first-name><last-name>%s</last-name></author><book-title>%s</book-title></title-info></description><body><section><p>т</p></section></body></FictionBook>`, first, last, title))
}

func (h *house) upload(name string, data []byte) (int, map[string]any) {
	h.t.Helper()
	return h.postJSON("/api/upload?name="+url.QueryEscape(name), string(data))
}

func (h *house) must(name string, data []byte) string {
	h.t.Helper()
	code, m := h.upload(name, data)
	id, _ := m["id"].(string)
	if code != 200 || id == "" {
		h.t.Fatalf("upload %s: %d %v", name, code, m)
	}
	return id
}

type outcome struct {
	Added []struct {
		Key, Title string
		Broken     bool
		Copy       *struct {
			Exact           bool
			Format, Library string
		}
	}
	Skipped, Errors []struct{ Name, Why string }
}

func (h *house) add(uploads, downloads []string) (outcome, string) {
	h.t.Helper()
	body, _ := json.Marshal(map[string]any{"uploads": uploads, "downloads": downloads})
	code, m := h.postJSON("/api/add", string(body))
	id, _ := m["id"].(string)
	if code != 200 || id == "" {
		h.t.Fatalf("add: %d %v", code, m)
	}
	return h.result(id)
}

func (h *house) result(id string) (o outcome, jobErr string) {
	h.t.Helper()
	var s struct {
		Last *struct {
			Error  string
			Result outcome
		}
	}
	eventually(h.t, "the job", func() bool {
		s.Last = nil
		json.Unmarshal(h.get("/api/status?id="+id).Body.Bytes(), &s)
		return s.Last != nil
	})
	return s.Last.Result, s.Last.Error
}

// tree lists the files of the main folder with their contents.
func (h *house) tree() map[string]string {
	h.t.Helper()
	out := map[string]string{}
	filepath.WalkDir(h.main, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(h.main, p)
			out[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	return out
}

func (h *house) onlyFiles(want ...string) {
	h.t.Helper()
	var got []string
	for f := range h.tree() {
		got = append(got, f)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		h.t.Errorf("files %q, want %q", got, want)
	}
}

func TestAddEndToEnd(t *testing.T) {
	h := newHouse(t)
	book := fb2Book("Назва", "Кир Булычев")
	code, m := h.upload("../x/мій файл.fb2", book)
	wantKeys(t, "upload", m, "id", "title", "authors", "format", "copy")
	if code != 200 || m["title"] != "Назва" || m["format"] != "fb2" || m["copy"] != nil || fmt.Sprint(m["authors"]) != "[Кир Булычев]" {
		t.Fatalf("upload: %d %v", code, m)
	}
	o, e := h.add([]string{m["id"].(string)}, nil)
	if e != "" || len(o.Added) != 1 || len(o.Skipped)+len(o.Errors) != 0 {
		t.Fatalf("add: %+v %s", o, e)
	}
	rel := "sub/Кир Булычев/Назва.fb2"
	h.onlyFiles(rel)
	if h.tree()[rel] != string(book) {
		t.Error("the contents differ")
	}
	if a := o.Added[0]; a.Key != string(catalog.MakeKey(h.lib.ID, rel)) || a.Title != "Назва" || a.Broken || a.Copy != nil {
		t.Errorf("added %+v", a)
	}
	if f, err := h.st.BookFileByPath(h.lib.ID, rel); err != nil || f.Title != "Назва" {
		t.Errorf("indexed %+v, %v", f, err)
	}
	// a scan finds nothing to do
	if rep, err := scan.Run(t.Context(), h.st, h.lib.ID, h.main, nil); err != nil || rep.Added+rep.Updated+rep.Removed != 0 {
		t.Errorf("scan after: %+v, %v", rep, err)
	}
	// an upload is used once
	if o, _ := h.add([]string{m["id"].(string)}, nil); len(o.Errors) != 1 || len(o.Added) != 0 {
		t.Errorf("again: %+v", o)
	}
}

func TestAddNames(t *testing.T) {
	h := newHouse(t)
	var ids []string
	ids = append(ids, h.must("a.fb2", fb2Book("Т", "А Б")), h.must("b.fb2", append(fb2Book("Т", "А Б"), '\n')), h.must("Доповідь.pdf", []byte("%PDF")),
		h.must("k.fb2", []byte("<FictionBook><body>")))
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	w, _ := zw.Create("../../evil/Із архіву.fb2")
	w.Write(fb2Book("Із архіву", "В Г"))
	zw.Close()
	ids = append(ids, h.must("pack.zip", z.Bytes()))
	o, e := h.add(ids, nil)
	if e != "" || len(o.Added) != 5 {
		t.Fatalf("%+v %s", o, e)
	}
	h.onlyFiles("sub/А Б/Т.fb2", "sub/А Б/Т (2).fb2", "sub/Без автора/Доповідь.pdf", "sub/Без автора/k.fb2", "sub/В Г/Із архіву.fb2")
	if o.Added[1].Copy == nil || o.Added[1].Copy.Exact || o.Added[1].Copy.Library != "Книги" || o.Added[1].Copy.Format != "fb2" {
		t.Errorf("the likely copy is not told: %+v", o.Added[1])
	}
	if !o.Added[3].Broken || o.Added[0].Broken {
		t.Errorf("broken: %+v", o.Added)
	}
}

func TestSameBookTwice(t *testing.T) {
	h := newHouse(t)
	book := fb2Book("Т", "А Б")
	a, b := h.must("a.fb2", book), h.must("b.fb2", book)
	o, _ := h.add([]string{a, b}, nil)
	if len(o.Added) != 1 || len(o.Skipped) != 1 || o.Skipped[0].Name != "b.fb2" || o.Skipped[0].Why == "" {
		t.Errorf("%+v", o)
	}
	code, m := h.upload("c.fb2", book)
	wantKeys(t, "skipped", m, "skipped", "copy")
	if code != 200 || m["skipped"] != true || m["copy"].(map[string]any)["exact"] != true {
		t.Errorf("third: %d %v", code, m)
	}
	h.onlyFiles("sub/А Б/Т.fb2")
}

func TestUploadRefuses(t *testing.T) {
	h := newHouse(t)
	for name, data := range map[string]string{"x.exe": "x", "x": "x", "x.zip": "not a zip", "": "x"} {
		if code, m := h.upload(name, []byte(data)); code != 400 || m["error"] == nil {
			t.Errorf("%q: %d %v", name, code, m)
		}
	}
	for what, edit := range map[string]func(*http.Request){"no origin": nil, "foreign": func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
		"no cookie": func(r *http.Request) { h.origin(r); noCookie(r) }} {
		if w := h.do("POST", "/api/upload?name=a.fb2", "x", edit); w.Code != 403 {
			t.Errorf("%s: %d", what, w.Code)
		}
	}
	if w := h.do("POST", "/api/rescan", strings.Repeat("x", maxBody+1), h.origin); w.Code == 500 {
		t.Errorf("rescan with a body: %d", w.Code)
	}
	was := maxUpload
	maxUpload = 100
	t.Cleanup(func() { maxUpload = was })
	if code, m := h.upload("big.pdf", bytes.Repeat([]byte("x"), 101)); code != 413 || m["error"] == nil {
		t.Errorf("big: %d %v", code, m)
	}
	// the connection breaks off
	r := httptest.NewRequest("POST", "/api/upload?name=a.pdf", io.MultiReader(strings.NewReader("part"), iotest.ErrReader(errors.New("gone"))))
	r.Host = h.host
	r.AddCookie(&http.Cookie{Name: h.cookieName, Value: h.cookie})
	h.origin(r)
	w := httptest.NewRecorder()
	h.handler().ServeHTTP(w, r)
	if w.Code == 200 {
		t.Error("a broken upload was taken")
	}
	h.onlyFiles()
}

func TestUploadsWait(t *testing.T) {
	h := newHouse(t)
	var writers []*io.PipeWriter
	done := make(chan int, 9)
	for i := range 5 {
		pr, pw := io.Pipe()
		writers = append(writers, pw)
		r := httptest.NewRequest("POST", fmt.Sprintf("/api/upload?name=%d.pdf", i), pr)
		r.Host = h.host
		r.AddCookie(&http.Cookie{Name: h.cookieName, Value: h.cookie})
		h.origin(r)
		go func() {
			w := httptest.NewRecorder()
			h.handler().ServeHTTP(w, r)
			done <- w.Code
		}()
	}
	temps := func() int {
		m, _ := filepath.Glob(filepath.Join(h.main, "sub", ".findbooks-*.part"))
		return len(m)
	}
	eventually(t, "four uploads", func() bool { return temps() == 4 })
	time.Sleep(50 * time.Millisecond)
	if n := temps(); n != 4 {
		t.Errorf("%d uploads at once", n)
	}
	for i, w := range writers {
		go func() { fmt.Fprint(w, "content ", i); w.Close() }()
	}
	for range 5 {
		if code := <-done; code != 200 {
			t.Errorf("upload: %d", code)
		}
	}
}

func (h *house) download(name string, data []byte, age time.Duration) string {
	h.t.Helper()
	p := filepath.Join(h.dl, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		h.t.Fatal(err)
	}
	past := time.Now().Add(-age)
	if err := os.Chtimes(p, past, past); err != nil {
		h.t.Fatal(err)
	}
	return p
}

type listing struct {
	Items []struct {
		ID, Name, Title, Format, Error string
		Authors                        []string
		Size                           int64
		Copy                           *struct{ Exact bool }
		Checking                       bool
	}
	Hidden   int
	Checking bool
	Error    string
}

func (h *house) downloads() (l listing) {
	h.t.Helper()
	if w := h.get("/api/downloads?fresh=1"); w.Code != 200 {
		h.t.Fatalf("downloads: %d %s", w.Code, w.Body)
	}
	eventually(h.t, "checks", func() bool {
		l = listing{}
		if err := json.Unmarshal(h.get("/api/downloads").Body.Bytes(), &l); err != nil {
			h.t.Fatal(err)
		}
		return !l.Checking
	})
	return l
}

func TestAddFromDownloads(t *testing.T) {
	h := newHouse(t)
	book := fb2Book("Т", "А Б")
	orig := h.download("one.fb2", book, time.Hour)
	changed := h.download("two.fb2", fb2Book("Друга", "В Г"), 2*time.Hour)
	h.download("bad.zip", []byte("x"), 3*time.Hour)
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	if _, err := zw.Create("photo.jpg"); err != nil {
		t.Fatal(err)
	}
	zw.Close()
	h.download("photos.zip", z.Bytes(), 30*time.Minute) // no book: not listed
	before, _ := os.Stat(orig)
	l := h.downloads()
	if len(l.Items) != 3 || l.Hidden != 0 || l.Items[0].Title != "Т" || l.Items[0].Authors[0] != "А Б" || l.Items[0].Format != "fb2" || l.Items[0].Size != int64(len(book)) ||
		l.Items[2].Error == "" || l.Items[0].Error != "" {
		t.Fatalf("%+v", l)
	}
	if err := os.WriteFile(changed, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	o, _ := h.add(nil, []string{l.Items[0].ID, l.Items[1].ID, "unknown", changed})
	if len(o.Added) != 1 || len(o.Errors) != 3 {
		t.Errorf("%+v", o)
	}
	h.onlyFiles("sub/А Б/Т.fb2")
	after, err := os.Stat(orig)
	if b, _ := os.ReadFile(orig); err != nil || !bytes.Equal(b, book) || !after.ModTime().Equal(before.ModTime()) {
		t.Error("the original changed")
	}
	// now it is an exact copy: hidden; another file of the book is marked
	h.download("same title.fb2", append(fb2Book("Т", "А Б"), ' '), 4*time.Hour)
	l = h.downloads()
	if l.Hidden != 1 || len(l.Items) != 2 { // two.fb2 was changed a moment ago: it may still be downloading
		t.Fatalf("%+v", l)
	}
	for _, i := range l.Items {
		if (i.Name == "same title.fb2") != (i.Copy != nil) {
			t.Errorf("%+v", i)
		}
	}
}

func TestDownloadsTrouble(t *testing.T) {
	h := newHouse(t)
	os.RemoveAll(h.dl)
	var l listing
	w := h.get("/api/downloads?fresh=1")
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil || l.Error == "" || len(l.Items) != 0 || strings.Contains(w.Body.String(), h.dl) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestAddWhenMainGone(t *testing.T) {
	h := newHouse(t)
	id := h.must("a.fb2", fb2Book("Т", "А Б"))
	h.mu.Lock()
	h.mainErr = libman.ErrMainOffline
	h.mu.Unlock()
	if o, e := h.add([]string{id}, nil); e == "" || len(o.Added) != 0 {
		t.Errorf("%+v %q", o, e)
	}
	if code, m := h.upload("b.fb2", fb2Book("Т2", "А Б")); code != 409 || m["error"] == nil {
		t.Errorf("upload: %d %v", code, m)
	}
	h.onlyFiles() // the waiting upload is dropped, too

	// the folder goes away between two books
	h.mu.Lock()
	h.mainErr = nil
	h.mu.Unlock()
	id = h.must("c.fb2", fb2Book("Т3", "А Б"))
	if err := os.Rename(h.main, h.main+"-away"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(h.main, 0o755); err != nil { // an empty mount point
		t.Fatal(err)
	}
	if o, _ := h.add([]string{id}, nil); len(o.Added) != 0 || len(o.Errors) != 1 {
		t.Errorf("%+v", o)
	}
	h.onlyFiles()
	if fs, err := h.st.Files(h.lib.ID); err != nil || len(fs) != 0 {
		t.Errorf("indexed %v, %v", fs, err)
	}
}

func TestAddIntoCalibre(t *testing.T) {
	h := newHouse(t)
	a := h.must("a.fb2", fb2Book("Т", "Автор Один"))
	b := h.must("b.fb2", fb2Book("Т", "Автор Два"))
	dir := filepath.Join(h.main, "sub", "Автор Один")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.db"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	o, _ := h.add([]string{a, b}, nil)
	if len(o.Errors) != 1 || len(o.Added) != 1 {
		t.Errorf("%+v", o)
	}
	h.onlyFiles("sub/Автор Один/metadata.db", "sub/Автор Два/Т.fb2")
}

func TestAddToNewLibraryScansIt(t *testing.T) {
	h := newHouse(t)
	if err := h.st.SetExtractVersion(h.lib.ID, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.main, "було.pdf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.fresh = true
	h.mu.Unlock()
	if o, e := h.add([]string{h.must("a.fb2", fb2Book("Т", "А Б"))}, nil); e != "" || len(o.Added) != 1 {
		t.Fatalf("%+v %s", o, e)
	}
	if fs, _ := h.st.Files(h.lib.ID); len(fs) != 2 {
		t.Errorf("indexed %v", fs)
	}
	if v, _ := h.st.ExtractVersion(h.lib.ID); v != extract.Version {
		t.Errorf("version %d", v)
	}
}

func TestAddCanceled(t *testing.T) {
	h := newHouse(t)
	var ids []string
	for i := range 5 {
		ids = append(ids, h.must(fmt.Sprint(i, ".fb2"), fb2Book(fmt.Sprint("Т", i), "А Б")))
	}
	hold, second := make(chan struct{}), make(chan struct{})
	was := beforePlace
	n := 0
	beforePlace = func() {
		if n++; n == 2 {
			close(second)
			<-hold
		}
	}
	t.Cleanup(func() { beforePlace = was })
	body, _ := json.Marshal(map[string]any{"uploads": ids})
	_, m := h.postJSON("/api/add", string(body))
	<-second
	if s := h.env.status()["job"].(map[string]any); s["kind"] != "add" || s["done"] != 1.0 || s["total"] != 5.0 {
		t.Errorf("status %v", s)
	}
	h.postJSON("/api/cancel", `{"id":"`+m["id"].(string)+`"}`)
	close(hold)
	o, e := h.result(m["id"].(string))
	if e == "" || len(o.Added) == 0 || len(o.Added) > 2 {
		t.Errorf("%+v %q", o, e)
	}
	fs, _ := h.st.Files(h.lib.ID)
	if len(fs) != len(o.Added) || len(h.tree()) != len(o.Added) {
		t.Errorf("%d added, %d indexed, files %v", len(o.Added), len(fs), h.tree())
	}
}

func TestUnclaimedUploads(t *testing.T) {
	h := newHouse(t)
	h.must("a.pdf", []byte("1"))
	was := uploadLife
	uploadLife = 0
	h.must("b.pdf", []byte("22")) // drops a
	uploadLife = was
	if n := len(h.tree()); n != 1 {
		t.Errorf("%d files wait", n)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- h.Serve(ctx) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
	h.onlyFiles()
}

func TestMainFolderRoutes(t *testing.T) {
	h := newHouse(t)
	w := h.get("/api/main")
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	wantKeys(t, "main", m, "dir", "problem")
	if m["dir"] != filepath.Join(h.main, "sub") || m["problem"] != "" {
		t.Errorf("main = %v", m)
	}
	h.mainErr = libman.ErrMainOffline
	if b := h.get("/api/main").Body.String(); !strings.Contains(b, `"problem":"`) || strings.Contains(b, `"problem":""`) {
		t.Errorf("offline: %s", b)
	}
	h.mainErr = nil
	if code, m := h.postJSON("/api/main/choose", "{}"); code != 200 || h.chosen != "/picked" || m["dir"] == "" {
		t.Errorf("choose: %d %v", code, m)
	}
	h.chooseErr = platform.ErrCanceled
	if code, m := h.postJSON("/api/main/choose", "{}"); code != 200 || m["canceled"] != true {
		t.Errorf("canceled: %d %v", code, m)
	}
	h.chooseErr, h.setErr = nil, libman.ErrCalibre
	if code, m := h.postJSON("/api/main/choose", "{}"); code != 400 || !strings.Contains(fmt.Sprint(m["error"]), "Calibre") {
		t.Errorf("Calibre: %d %v", code, m)
	}
	for _, p := range []string{"/api/main/choose", "/api/add"} {
		if w := h.do("POST", p, "{}", nil); w.Code != 403 {
			t.Errorf("%s without Origin: %d", p, w.Code)
		}
	}
	if w := h.do("POST", "/api/add", "x", h.origin); w.Code != 400 {
		t.Errorf("bad add: %d", w.Code)
	}
}

func TestRelistingDuringAdd(t *testing.T) {
	h := newHouse(t)
	for i := range 3 {
		h.download(fmt.Sprint(i, ".fb2"), fb2Book(fmt.Sprint("Т", i), "А Б"), time.Hour)
	}
	var ids []string
	for _, i := range h.downloads().Items {
		ids = append(ids, i.ID)
	}
	hold := make(chan struct{})
	h.jobs.add("x", func(context.Context, progress) (any, error) { <-hold; return nil, nil })
	body, _ := json.Marshal(map[string]any{"downloads": ids})
	_, m := h.postJSON("/api/add", string(body))
	h.downloads() // another list, with other ids
	close(hold)
	if o, e := h.result(m["id"].(string)); e != "" || len(o.Added) != 3 || len(o.Errors) != 0 {
		t.Errorf("%+v %q", o, e)
	}
}

// The folder is replaced by an empty one, as an ejected disk may leave it.
func TestMainReplacedBetweenBooks(t *testing.T) {
	for _, what := range []string{"download", "upload"} {
		t.Run(what, func(t *testing.T) {
			h := newHouse(t)
			h.d.Main = func() (libman.Main, error) { return libman.Main{Dir: h.main, Library: h.lib, Root: h.main}, nil }
			var ups, downs []string
			for i := range 3 {
				b := fb2Book(fmt.Sprint("Т", i), "А Б")
				if what == "upload" {
					ups = append(ups, h.must(fmt.Sprint(i, ".fb2"), b))
				} else {
					h.download(fmt.Sprint(i, ".fb2"), b, time.Hour)
				}
			}
			if what == "download" {
				for _, i := range h.downloads().Items {
					downs = append(downs, i.ID)
				}
			}
			n, was := 0, beforePlace
			beforePlace = func() {
				if n++; n == 1 {
					return
				}
				if n == 2 {
					os.Rename(h.main, h.main+"-away")
					os.Mkdir(h.main, 0o755)
				}
			}
			t.Cleanup(func() { beforePlace = was })
			o, _ := h.add(ups, downs)
			if len(o.Added) != 1 || len(o.Errors) != 2 {
				t.Errorf("%+v", o)
			}
			if e, _ := os.ReadDir(h.main); len(e) != 0 {
				t.Errorf("the empty folder got %v", e)
			}
			if fs, _ := h.st.Files(h.lib.ID); len(fs) != 1 {
				t.Errorf("indexed %v", fs)
			}
		})
	}
}

func TestDroppedJobsLeaveNothing(t *testing.T) {
	parts := func(h *house) int {
		m, _ := filepath.Glob(filepath.Join(h.main, "sub", ".findbooks-*.part"))
		return len(m)
	}
	for _, how := range []string{"cancel", "stop"} {
		h := newHouse(t)
		started := make(chan string, 1)
		h.jobs.add("x", block(started, "x", nil))
		<-started
		body, _ := json.Marshal(map[string]any{"uploads": []string{h.must("a.fb2", fb2Book("Т", "А Б"))}})
		_, m := h.postJSON("/api/add", string(body))
		if parts(h) != 1 {
			t.Fatal("no upload waits")
		}
		if how == "cancel" {
			h.postJSON("/api/cancel", `{"id":"`+m["id"].(string)+`"}`)
		} else {
			h.jobs.stop(time.Second)
		}
		if n := parts(h); n != 0 {
			t.Errorf("%s: %d files left", how, n)
		}
	}
	h := newHouse(t)
	h.adding.close()
	if code, _ := h.upload("a.fb2", fb2Book("Т", "А Б")); code == 200 || parts(h) != 0 {
		t.Errorf("an upload after the stop: %d, %d files", code, parts(h))
	}
}

func TestNeverScannedIsNotStale(t *testing.T) {
	sc := &scans{}
	e := newScanEnv(t, sc, false)
	if _, err := e.d.Store.AddLibrary("Щойно", "V-Щойно", "D", "r"); err != nil {
		t.Fatal(err)
	}
	if b := e.get("/api/libraries").Body.String(); strings.Count(b, `"stale":true`) != 1 {
		t.Errorf("libraries %s", b)
	}
	e.jobs.add("scan", e.rescan(false))
	eventually(t, "scan", func() bool { return e.status()["last"] != nil })
	if got := sc.names(); !slices.Equal(got, []string{"Нова", "Щойно"}) {
		t.Errorf("scanned %q", got)
	}
}

func TestRescanIsNotSwallowed(t *testing.T) {
	sc := &scans{hold: make(chan struct{})}
	e := newScanEnv(t, sc, false)
	e.postJSON("/api/rescan", "{}")
	eventually(t, "first", func() bool { return len(sc.names()) == 1 })
	l, err := e.d.Store.Library("Нова")
	if err != nil {
		t.Fatal(err)
	}
	e.noteMain(libman.Main{Dir: t.TempDir(), Library: l, New: true})
	_, r := e.postJSON("/api/rescan", "{}")
	if e.status()["queued"] != 2.0 {
		t.Errorf("queued %v", e.status())
	}
	close(sc.hold)
	eventually(t, "the round", func() bool {
		return e.get("/api/status?id="+r["id"].(string)).Body.Len() > 0 && strings.Contains(e.get("/api/status?id="+r["id"].(string)).Body.String(), "Стара")
	})
}
