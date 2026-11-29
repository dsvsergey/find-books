package web

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"findbooks/internal/i18n"
	"findbooks/internal/index"
)

func TestMain(m *testing.M) {
	i18n.Set(i18n.UK)
	os.Exit(m.Run())
}

func newStore(t *testing.T) (*index.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "index.db")
	st, err := index.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, path
}

// env is a listening (but not serving) server whose handler tests call directly.
type env struct {
	*Server
	t    *testing.T
	host string
	url  *url.URL
}

func newEnv(t *testing.T, d Deps) *env {
	t.Helper()
	if d.Store == nil {
		d.Store, _ = newStore(t)
	}
	s, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	addr, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.ln.Close() })
	u, err := url.Parse(addr)
	if err != nil {
		t.Fatal(err)
	}
	return &env{s, t, u.Host, u}
}

func (e *env) do(method, target, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
	e.t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = e.host
	r.AddCookie(&http.Cookie{Name: e.cookieName, Value: e.cookie})
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	e.handler().ServeHTTP(w, r)
	return w
}

func (e *env) origin(r *http.Request) { r.Header.Set("Origin", "http://"+e.host) }

func noCookie(r *http.Request) { r.Header.Del("Cookie") }

func (e *env) get(target string) *httptest.ResponseRecorder { return e.do("GET", target, "", nil) }

func TestKeyPageThenCookie(t *testing.T) {
	e := newEnv(t, Deps{})
	w := e.do("GET", "/?"+e.url.RawQuery, "", noCookie)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `<meta http-equiv="refresh" content="0;url=/">`) {
		t.Fatalf("key page: %d %s", w.Code, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", w.Header().Get("Cache-Control"))
	}
	cs := w.Result().Cookies()
	if len(cs) != 1 || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteStrictMode || cs[0].Path != "/" || cs[0].Value == e.url.Query().Get("key") {
		t.Fatalf("cookies = %v", cs)
	}
	if w := e.do("GET", "/", "", func(r *http.Request) { noCookie(r); r.AddCookie(cs[0]) }); w.Code != 200 {
		t.Errorf("/ with the cookie: %d", w.Code)
	}
	for _, key := range []string{"", "wrong", e.url.Query().Get("key") + "0"} {
		w := e.do("GET", "/?key="+key, "", noCookie)
		if w.Code != 403 || len(w.Result().Cookies()) != 0 {
			t.Errorf("key %q: %d %v", key, w.Code, w.Result().Cookies())
		}
	}
	if len(e.url.Query().Get("key")) < 43 {
		t.Errorf("key is shorter than 256 bits: %s", e.url)
	}
}

func TestForbiddenWithoutCookie(t *testing.T) {
	e := newEnv(t, Deps{})
	for _, p := range []string{"/", "/app.js", "/style.css", "/nope", "/api/list", "/api/libraries", "/api/book", "/api/cover", "/api/search"} {
		for name, edit := range map[string]func(*http.Request){
			"none": noCookie,
			"wrong": func(r *http.Request) {
				noCookie(r)
				r.AddCookie(&http.Cookie{Name: e.cookieName, Value: "wrong"})
			},
		} {
			if w := e.do("GET", p, "", edit); w.Code != 403 {
				t.Errorf("%s, %s cookie: %d", p, name, w.Code)
			}
		}
	}
	for _, p := range []string{"/api/open", "/api/reveal"} {
		if w := e.do("POST", p, `{"key":"x"}`, noCookie); w.Code != 403 {
			t.Errorf("POST %s: %d", p, w.Code)
		}
	}
}

func TestHostCheck(t *testing.T) {
	e := newEnv(t, Deps{})
	_, port, _ := net.SplitHostPort(e.host)
	for host, want := range map[string]int{
		e.host: 200, "localhost:" + port: 200,
		"": 403, "evil.example": 403, "evil.example:" + port: 403, "127.0.0.1": 403, "127.0.0.1:1": 403, "localhost": 403, "[::1]:" + port: 403,
	} {
		if w := e.do("GET", "/", "", func(r *http.Request) { r.Host = host }); w.Code != want {
			t.Errorf("Host %q: %d, want %d", host, w.Code, want)
		}
		if w := e.do("GET", "/?"+e.url.RawQuery, "", func(r *http.Request) { noCookie(r); r.Host = host }); w.Code != want {
			t.Errorf("Host %q with the key: %d, want %d", host, w.Code, want)
		}
	}
}

func TestCookieNamePerPort(t *testing.T) {
	a, b := newEnv(t, Deps{}), newEnv(t, Deps{})
	if a.cookieName == b.cookieName || a.cookie == b.cookie {
		t.Errorf("shared cookie: %s %s", a.cookieName, b.cookieName)
	}
	_, port, _ := net.SplitHostPort(a.host)
	if a.cookieName != "findbooks_"+port {
		t.Errorf("cookie name %q", a.cookieName)
	}
}

func TestHeaders(t *testing.T) {
	e := newEnv(t, Deps{})
	for name, w := range map[string]*httptest.ResponseRecorder{
		"page": e.get("/"), "key": e.do("GET", "/?"+e.url.RawQuery, "", noCookie), "403": e.do("GET", "/", "", noCookie),
		"404": e.get("/nope"), "host": e.do("GET", "/", "", func(r *http.Request) { r.Host = "x" }), "405": e.do("POST", "/", "", e.origin),
	} {
		for h, want := range map[string]string{
			"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
			"X-Content-Type-Options":  "nosniff", "Referrer-Policy": "no-referrer",
		} {
			if got := w.Header().Get(h); got != want {
				t.Errorf("%s: %s = %q", name, h, got)
			}
		}
	}
}

func TestForbiddenSaysWhatToDo(t *testing.T) {
	e := newEnv(t, Deps{})
	w := e.do("GET", "/", "", noCookie)
	if !strings.Contains(w.Body.String(), "findbooks web") || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("403: %v %q", w.Header(), w.Body)
	}
}

func TestMethods(t *testing.T) {
	e := newEnv(t, Deps{})
	if w := e.do("POST", "/", "", e.origin); w.Code != 405 {
		t.Errorf("POST /: %d", w.Code)
	}
	if w := e.get("/nope"); w.Code != 404 {
		t.Errorf("GET /nope: %d", w.Code)
	}
}

func TestListenLoopback(t *testing.T) {
	e := newEnv(t, Deps{})
	a := e.ln.Addr().(*net.TCPAddr)
	if !a.IP.Equal(net.IPv4(127, 0, 0, 1)) || !strings.HasPrefix(e.url.String(), "http://127.0.0.1:") {
		t.Errorf("listening on %v, url %s", a, e.url)
	}
	s, err := New(Deps{Store: e.d.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Listen(a.Port); err == nil {
		t.Error("a busy port was accepted")
	}
}

func TestServeStops(t *testing.T) {
	st, _ := newStore(t)
	s, err := New(Deps{Store: st})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	// a request that never finishes its headers must not hold the server up
	c, err := net.Dial("tcp", s.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("GET / HTTP/1.1\r\n"))
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil || time.Since(start) > 3*time.Second {
			t.Errorf("Serve = %v after %v", err, time.Since(start))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not stop")
	}
	if _, err := net.DialTimeout("tcp", s.ln.Addr().String(), time.Second); err == nil {
		t.Error("still listening")
	}
}
