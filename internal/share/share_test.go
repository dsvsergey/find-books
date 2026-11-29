package share

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"findbooks/internal/i18n"
)

func TestMain(m *testing.M) {
	i18n.Set(i18n.UK)
	os.Exit(m.Run())
}

var loopback = netip.MustParseAddr("127.0.0.1")

type env struct {
	*Share
	t    *testing.T
	it   *Item
	data []byte
	path string
	http *http.Client
}

func start(t *testing.T, name string, size int, b Book, o Options) *env {
	t.Helper()
	data := make([]byte, size)
	rand.Read(data)
	p := write(t, "book", data)
	it := prepare(t, p, name, "", t.TempDir())
	s, err := Start(loopback, b, it, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(); s.Wait(0) })
	tr := &http.Transport{DisableCompression: true}
	t.Cleanup(tr.CloseIdleConnections)
	return &env{s, t, it, data, p, &http.Client{Transport: tr, Timeout: 10 * time.Second}}
}

func (e *env) file() string {
	u := e.URL() + "file/"
	r, err := http.NewRequest("GET", u, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	r.URL.Path += e.it.Name
	return r.URL.String()
}

func (e *env) do(method, url string, edit func(*http.Request)) (*http.Response, []byte, error) {
	e.t.Helper()
	r, err := http.NewRequest(method, url, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	if edit != nil {
		edit(r)
	}
	resp, err := e.http.Do(r)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp, b, err
}

func (e *env) get(url string) (*http.Response, []byte) {
	e.t.Helper()
	resp, b, err := e.do("GET", url, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp, b
}

func (e *env) want(s State) {
	e.t.Helper()
	for end := time.Now().Add(2 * time.Second); e.State() != s; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			e.t.Fatalf("state = %q, want %q", e.State(), s)
		}
	}
}

func checkHeaders(t *testing.T, h http.Header) {
	t.Helper()
	for k, v := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Content-Type-Options": "nosniff", "X-Robots-Tag": "noindex"} {
		if h.Get(k) != v {
			t.Errorf("%s = %q", k, h.Get(k))
		}
	}
	c := h.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "img-src 'self'", "style-src 'sha256-", "base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'"} {
		if !strings.Contains(c, want) {
			t.Errorf("CSP %q lacks %q", c, want)
		}
	}
}

func TestPhonePage(t *testing.T) {
	e := start(t, "А - Б.epub", 1500000, Book{Title: "<script>x</script>", Author: "Кір & Ко", Cover: []byte("pic"), CoverMIME: "image/jpeg"}, Options{})
	e.want("waiting")
	resp, b := e.get(e.URL())
	page := string(b)
	checkHeaders(t, resp.Header)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("%d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	for _, want := range []string{`lang="uk"`, "&lt;script&gt;x", "Кір &amp; Ко", "1,5 МБ", "Завантажити", "/cover", "/file/%D0%90%20-%20%D0%91.epub"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "<script") {
		t.Error("a script on the page")
	}
	e.want("opened")
	resp, b = e.get(e.URL() + "cover")
	if string(b) != "pic" || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Errorf("cover %q %v", b, resp.Header)
	}
	checkHeaders(t, resp.Header)

	i18n.Set(i18n.EN)
	defer i18n.Set(i18n.UK)
	e = start(t, "a.pdf", 10, Book{Title: "T"}, Options{})
	_, b = e.get(e.URL())
	if page := string(b); strings.Contains(page, "<img") || !strings.Contains(page, `lang="en"`) || !strings.Contains(page, "1 KB") {
		t.Errorf("page without a cover:\n%s", page)
	}
	if resp, _ := e.get(e.URL() + "cover"); resp.StatusCode != 404 {
		t.Errorf("no cover: %d", resp.StatusCode)
	}
}

func TestPhoneRefuses(t *testing.T) {
	e := start(t, "b.epub", 10, Book{Title: "T"}, Options{})
	base := strings.TrimSuffix(e.URL(), e.key+"/")
	if len(e.key) != 22 || !strings.HasSuffix(e.URL(), "/"+e.key+"/") {
		t.Fatalf("key %q in %s", e.key, e.URL())
	}
	var body string
	for _, c := range []struct {
		method, url, host string
	}{
		{"GET", base, ""},
		{"GET", base + "favicon.ico", ""},
		{"GET", base + e.key, ""},
		{"GET", base + "/", ""},
		{"GET", base + e.key[1:] + "/", ""},
		{"GET", base + e.key + "x/", ""},
		{"GET", base + strings.Repeat("A", 22) + "/file/b.epub", ""},
		{"GET", e.URL() + "file/other.epub", ""},
		{"GET", e.URL() + "file/", ""},
		{"GET", e.URL() + "x", ""},
		{"GET", e.URL(), "example.com"},
		{"GET", e.file(), "localhost" + strings.TrimSuffix(base, "/")[len("http://127.0.0.1"):]},
		{"POST", e.file(), ""},
		{"PUT", e.URL(), ""},
		{"OPTIONS", e.URL(), ""},
		{"DELETE", base, ""},
	} {
		resp, b, err := e.do(c.method, c.url, func(r *http.Request) {
			if c.host != "" {
				r.Host = c.host
			}
		})
		if err != nil || resp.StatusCode != 404 {
			t.Errorf("%s %s: %v %v", c.method, c.url, resp, err)
			continue
		}
		checkHeaders(t, resp.Header)
		if body == "" {
			body = string(b)
		}
		if string(b) != body || strings.Contains(body, e.key) {
			t.Errorf("%s %s: body %q, want %q", c.method, c.url, b, body)
		}
	}
	// the client would clean this path
	c, err := net.Dial("tcp", e.host)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "GET /%s/../ HTTP/1.1\r\nHost: %s\r\n\r\n", e.key, e.host)
	if resp, err := http.ReadResponse(bufio.NewReader(c), nil); err != nil || resp.StatusCode != 404 {
		t.Errorf("..: %v %v", resp, err)
	}
	e.want("waiting")
}

func TestDisposition(t *testing.T) {
	for name, mimeType := range map[string]string{
		"Стівен Кінг - Воно.epub":         "application/epub+zip",
		"Її.fb2.zip":                      "application/zip",
		"a.PDF":                           "application/pdf",
		"a.fb2":                           "application/octet-stream",
		"a.mobi":                          "application/octet-stream",
		"📚 (1) 100% 'x'; y=z.djvu":        "application/octet-stream",
		`q"uo\te.epub`:                    "application/epub+zip",
		strings.Repeat("Ж", 57) + ".epub": "application/epub+zip",
		"plain name - with, comma;.epub":  "application/epub+zip",
		"a+b&c#d?.epub":                   "application/epub+zip",
	} {
		e := start(t, name, 10, Book{}, Options{})
		resp, b := e.get(e.file())
		if resp.StatusCode != 200 || len(b) != 10 {
			t.Errorf("%s: %d", name, resp.StatusCode)
			continue
		}
		checkHeaders(t, resp.Header)
		raw := resp.Header.Get("Content-Disposition")
		d, params, err := mime.ParseMediaType(raw)
		if err != nil || d != "attachment" || params["filename"] != name {
			t.Errorf("%s: %q -> %q %v", name, raw, params, err)
		}
		for _, r := range raw {
			if r < ' ' || r > '~' {
				t.Errorf("%s: %q is not ASCII", name, raw)
				break
			}
		}
		if !strings.Contains(raw, `filename="`) {
			t.Errorf("no plain name in %q", raw)
		}
		if resp.Header.Get("Content-Type") != mimeType {
			t.Errorf("%s: %s", name, resp.Header.Get("Content-Type"))
		}
	}
}

func TestDownload(t *testing.T) {
	const size = 600 << 10
	ranged := func(v string) func(*http.Request) { return func(r *http.Request) { r.Header.Set("Range", v) } }
	e := start(t, "b.epub", size, Book{}, Options{})
	if resp, b, err := e.do("HEAD", e.file(), nil); err != nil || resp.ContentLength != size || len(b) != 0 {
		t.Errorf("HEAD: %v %v", resp, err)
	}
	e.do("HEAD", e.URL(), nil)
	resp, b, err := e.do("GET", e.file(), ranged("bytes=0-99"))
	if err != nil || resp.StatusCode != 206 || !bytes.Equal(b, e.data[:100]) {
		t.Fatalf("range: %v %v", resp, err)
	}
	etag := resp.Header.Get("ETag")
	// several ranges, and one that is not there
	e.do("GET", e.file(), ranged("bytes=0-9,20-29"))
	e.do("GET", e.file(), ranged("bytes=9999999-"))
	time.Sleep(50 * time.Millisecond)
	e.want("waiting")

	// a client that gives up
	c, err := net.Dial("tcp", e.host)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(c, "GET /%s/file/b.epub HTTP/1.1\r\nHost: %s\r\n\r\n", e.key, e.host)
	io.ReadFull(c, make([]byte, 1000))
	c.Close()
	time.Sleep(100 * time.Millisecond)
	if s := e.State(); s != "waiting" && s != "done" { // the rest may fit in the socket's buffer
		t.Errorf("after giving up: %q", s)
	}

	e = start(t, "b.epub", size, Book{}, Options{})
	resp, b, err = e.do("GET", e.file(), func(r *http.Request) {
		r.Header.Set("Range", "bytes=100-")
		r.Header.Set("If-Range", `"other"`)
	})
	if err != nil || resp.StatusCode != 200 || !bytes.Equal(b, e.data) {
		t.Errorf("stale If-Range: %v %v", resp, err)
	}
	e.want("done")

	e = start(t, "b.epub", size, Book{}, Options{})
	resp, _, _ = e.do("HEAD", e.file(), nil)
	if etag == "" || resp.Header.Get("ETag") == etag {
		t.Errorf("ETag %q", etag)
	}
	e.get(e.URL())
	e.want("opened")
	resp, b, err = e.do("GET", e.file(), func(r *http.Request) {
		r.Header.Set("Range", "bytes=100-")
		r.Header.Set("If-Range", resp.Header.Get("ETag"))
	})
	if err != nil || resp.StatusCode != 206 || !bytes.Equal(b, e.data[100:]) {
		t.Errorf("rest: %v %v", resp, err)
	}
	e.want("done")
	e.get(e.URL())
	e.want("done")
	if resp, b := e.get(e.file()); resp.StatusCode != 200 || !bytes.Equal(b, e.data) {
		t.Error("second download differs")
	}
	if b, _ := os.ReadFile(e.path); !bytes.Equal(b, e.data) {
		t.Error("the book was changed")
	}
}

type badDisk struct {
	fail  *atomic.Bool
	f     io.ReaderAt
	after int64
}

func (d badDisk) ReadAt(p []byte, off int64) (int, error) {
	if d.fail.Load() && off+int64(len(p)) > d.after {
		return 0, errors.New("input/output error")
	}
	return d.f.ReadAt(p, off)
}

func TestBrokenRead(t *testing.T) {
	const size = 400 << 10
	e := start(t, "b.epub", size, Book{}, Options{})
	var fail atomic.Bool
	e.disk = badDisk{&fail, e.it, 200 << 10}
	for _, after := range []int64{200 << 10, 100} {
		e.disk = badDisk{&fail, e.it, after}
		fail.Store(true)
		if _, b, err := e.do("GET", e.file(), nil); err == nil {
			t.Errorf("a broken download of %d bytes looks whole", len(b))
		}
		e.want("broken")
		fail.Store(false)
		if _, b := e.get(e.file()); !bytes.Equal(b, e.data) {
			t.Error("download after the trouble differs")
		}
		e.want("done")
	}
	if err := os.Truncate(e.path, 1000); err != nil {
		t.Fatal(err)
	}
	if _, b, err := e.do("GET", e.file(), nil); err == nil {
		t.Errorf("%d bytes of a shortened book look whole", len(b))
	}
	e.want("broken")
}

// slowly starts a download that stays in progress and returns its reader.
func (e *env) slowly() *http.Response {
	e.t.Helper()
	r, _ := http.NewRequest("GET", e.file(), nil)
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(r)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { resp.Body.Close() })
	return resp
}

const big = 32 << 20 // more than sockets buffer

func refuses(e *env) {
	e.t.Helper()
	if resp, b, err := e.do("GET", e.file(), nil); err == nil && (resp.StatusCode != 404 || len(b) > 100) {
		e.t.Errorf("still serves: %d, %d bytes", resp.StatusCode, len(b))
	}
}

func TestCloseDrains(t *testing.T) {
	e := start(t, "b.epub", big, Book{}, Options{})
	early, err := net.Dial("tcp", e.host) // connected, has not asked yet
	if err != nil {
		t.Fatal(err)
	}
	defer early.Close()
	e.get(e.URL()) // leaves a kept connection
	resp := e.slowly()
	e.Close()
	e.want("closed")
	refuses(e)
	fmt.Fprintf(early, "GET /%s/file/b.epub HTTP/1.1\r\nHost: %s\r\n\r\n", e.key, e.host)
	early.SetReadDeadline(time.Now().Add(3 * time.Second))
	if r, err := http.ReadResponse(bufio.NewReader(early), nil); err == nil && r.StatusCode != 404 {
		t.Errorf("an early connection got %d", r.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil || !bytes.Equal(b, e.data) {
		t.Errorf("the download in progress: %d bytes, %v", len(b), err)
	}
	e.Wait(5 * time.Second)
	if _, err := e.it.ReadAt(make([]byte, 1), 0); !errors.Is(err, os.ErrClosed) {
		t.Errorf("the book stays open: %v", err)
	}
	e.Close()
}

func TestDrainEnds(t *testing.T) {
	e := start(t, "b.epub", big, Book{}, Options{Drain: 100 * time.Millisecond})
	resp := e.slowly()
	e.Close()
	e.Wait(5 * time.Second)
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Error("a slow download outlived the drain")
	}
}

func TestWaitCuts(t *testing.T) {
	e := start(t, "b.epub", big, Book{}, Options{})
	resp := e.slowly()
	e.Close()
	began := time.Now()
	e.Wait(50 * time.Millisecond)
	if d := time.Since(began); d > time.Second {
		t.Errorf("Wait took %v", d)
	}
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Error("the download was not cut")
	}
}

func TestExpires(t *testing.T) {
	e := start(t, "b.epub", 10, Book{}, Options{Life: 100 * time.Millisecond})
	if l := e.Left(); l <= 0 || l > 100*time.Millisecond {
		t.Errorf("Left = %v", l)
	}
	e.want("closed")
	e.Wait(time.Second)
	if c, err := net.Dial("tcp", e.host); err == nil {
		c.Close()
		t.Error("still listens")
	}
	if e.Left() != 0 {
		t.Errorf("Left = %v", e.Left())
	}
}

func TestExpiresByWallClock(t *testing.T) {
	var ahead atomic.Int64
	e := start(t, "b.epub", 10, Book{}, Options{Now: func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }})
	if l := e.Left(); l < 9*time.Minute || l > 10*time.Minute {
		t.Errorf("Left = %v", l)
	}
	ahead.Store(int64(time.Hour)) // the computer slept
	refuses(e)
	e.want("closed")
	e.Wait(time.Second)
}

func TestConnectionLimit(t *testing.T) {
	e := start(t, "b.epub", 10, Book{}, Options{idle: 400 * time.Millisecond})
	for range maxConns {
		c, err := net.Dial("tcp", e.host)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
	time.Sleep(50 * time.Millisecond)
	began := time.Now()
	e.get(e.URL())
	if d := time.Since(began); d < 200*time.Millisecond || d > 3*time.Second {
		t.Errorf("the ninth waited %v", d)
	}
}

func TestSlowBodyFreesConnection(t *testing.T) {
	e := start(t, "b.epub", 10, Book{}, Options{})
	c, err := net.Dial("tcp", e.host)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "POST / HTTP/1.1\r\nHost: %s\r\nContent-Length: 100\r\n\r\n", e.host)
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if b, err := io.ReadAll(c); err != nil || !bytes.HasPrefix(b, []byte("HTTP/1.1 404")) {
		t.Errorf("%q %v", b, err)
	}
}

func TestKeysDiffer(t *testing.T) {
	a, b := start(t, "b.epub", 10, Book{}, Options{}), start(t, "b.epub", 10, Book{}, Options{})
	if a.key == b.key || a.host == b.host {
		t.Errorf("%s %s", a.URL(), b.URL())
	}
}

func TestStartRefusesEverywhere(t *testing.T) {
	it := prepare(t, write(t, "b", nil), "b", "", filepath.Join(t.TempDir(), "x"))
	for _, ip := range []string{"0.0.0.0", "::", "::1", "8.8.8.8"} {
		if s, err := Start(netip.MustParseAddr(ip), Book{}, it, Options{}); err == nil {
			s.Close()
			t.Errorf("listens on %s", ip)
		}
	}
}

// net/http answers "OPTIONS *" by itself unless told not to.
func TestOptionsStar(t *testing.T) {
	e := start(t, "b.epub", 10, Book{}, Options{})
	for _, more := range []string{"", "Content-Length: 4000\r\n"} {
		c, err := net.Dial("tcp", e.host)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		fmt.Fprintf(c, "OPTIONS * HTTP/1.1\r\nHost: evil\r\n%s\r\n", more)
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		b, err := io.ReadAll(c)
		if err != nil || !bytes.HasPrefix(b, []byte("HTTP/1.1 404")) {
			t.Errorf("%q: %q %v", more, b, err)
			continue
		}
		resp, _ := http.ReadResponse(bufio.NewReader(bytes.NewReader(b)), nil)
		checkHeaders(t, resp.Header)
	}
}

// Comparing with a time that has no monotonic part goes by the wall clock,
// which runs while the computer sleeps.
func TestDeadlineIsWallClock(t *testing.T) {
	e := start(t, "b.epub", 10, Book{}, Options{})
	if e.deadline != e.deadline.Round(0) {
		t.Errorf("deadline %v has a monotonic part", e.deadline)
	}
}
