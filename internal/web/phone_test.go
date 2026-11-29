package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"rsc.io/qr"

	"findbooks/internal/index"
	"findbooks/internal/platform"
	"findbooks/internal/share"
)

var (
	home    = netip.MustParseAddr("127.0.0.1")
	fb2Rec  = index.BookRecord{RelPath: "К/Кінь.fb2", Title: "Кінь <b>", Authors: "Є Ї, Ж З", MTime: 5, Size: 1, Cover: jpg("pic")}
	zipRec  = index.BookRecord{RelPath: "К/Z.FB2.ZIP", Format: "fb2", Title: "Зет", MTime: 5, Size: 1}
	epubRec = index.BookRecord{RelPath: "К/Е.epub", Title: "Еп", Authors: "Є Ї", MTime: 5, Size: 1}
)

type phone struct {
	*lib
	dir    string
	mu     sync.Mutex
	addrs  []netip.Addr
	copied []string
	copyTo error
	zip    bool
	saved  int
}

func newPhone(t *testing.T) *phone {
	t.Helper()
	p := &phone{dir: filepath.Join(t.TempDir(), "share"), addrs: []netip.Addr{home}, zip: true}
	p.lib = newLib(t, fb2Rec, zipRec, epubRec)
	d := p.lib.d
	d.Addresses = func() []netip.Addr { p.mu.Lock(); defer p.mu.Unlock(); return p.addrs }
	d.CopyFile = func(path string) error { p.copied = append(p.copied, path); return p.copyTo }
	d.ShareDir = func() (string, error) { return p.dir, nil }
	d.PhoneZip = func() bool { return p.zip }
	d.SetPhoneZip = func(on bool) error { p.zip = on; p.saved++; return nil }
	p.env = newEnv(t, d)
	t.Cleanup(func() { p.sharing.stop(0) })
	return p
}

func (p *phone) network(as ...netip.Addr) { p.mu.Lock(); p.addrs = as; p.mu.Unlock() }

func id(n int) string { return fmt.Sprintf("test-share-id-%06d", n) }

// share asks for a share of rel with more JSON fields.
func (p *phone) share(n int, rel, more string) (int, map[string]any) {
	return p.postJSON("/api/share", fmt.Sprintf(`{"id":%q,"key":%q%s}`, id(n), p.key(rel), more))
}

func (p *phone) mustShare(n int, rel, more string) map[string]any {
	p.t.Helper()
	code, m := p.share(n, rel, more)
	if code != 200 {
		p.t.Fatalf("share: %d %v", code, m)
	}
	return m
}

func (p *phone) state(n int) string {
	p.t.Helper()
	w := p.get("/api/share?id=" + id(n))
	var m map[string]any
	if json.Unmarshal(w.Body.Bytes(), &m); w.Code != 200 {
		p.t.Fatalf("%d %s", w.Code, w.Body)
	}
	return m["state"].(string)
}

func (p *phone) end(n int) { p.postJSON("/api/share/close", fmt.Sprintf(`{"id":%q}`, id(n))) }

var plain = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second}

func fetch(t *testing.T, m map[string]any) ([]byte, *http.Response) {
	t.Helper()
	u := m["url"].(string) + "file/" + url.PathEscape(m["name"].(string))
	resp, err := plain.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("%s: %d %v", u, resp.StatusCode, err)
	}
	return b, resp
}

func dead(address string) bool {
	resp, err := plain.Get(address)
	if err == nil {
		resp.Body.Close()
		return resp.StatusCode == 404
	}
	return true
}

func left(t *testing.T, dir string) int {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return len(es)
}

func TestShareStart(t *testing.T) {
	p := newPhone(t)
	m := p.mustShare(1, "К/Кінь.fb2", "")
	wantKeys(t, "share", m, "id", "url", "name", "size", "fb2", "zip", "address", "addresses", "state", "left")
	if m["id"] != id(1) || m["name"] != "Є Ї - Кінь b.fb2.zip" || m["fb2"] != true || m["zip"] != true || m["state"] != "waiting" ||
		m["address"] != "127.0.0.1" || len(m["addresses"].([]any)) != 1 || m["left"].(float64) < 590 || m["left"].(float64) > 600 {
		t.Errorf("share = %v", m)
	}
	b, _ := fetch(t, m)
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(zr.File) != 1 || zr.File[0].Name != "Є Ї - Кінь b.fb2" {
		t.Fatalf("zip: %v %v", zr, err)
	}
	if float64(len(b)) != m["size"] {
		t.Errorf("size = %v of %d", m["size"], len(b))
	}
	eventually(t, "done", func() bool { return p.state(1) == "done" })
	resp, err := plain.Get(m["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(page), "Кінь &lt;b&gt;") || !strings.Contains(string(page), "Є Ї, Ж З") || !strings.Contains(string(page), "<img") {
		t.Errorf("page:\n%s", page)
	}
	if p.saved != 0 {
		t.Error("saved a choice nobody made")
	}

	m = p.mustShare(2, "К/Кінь.fb2", `,"zip":false`)
	if b, _ := fetch(t, m); string(b) != "x" || m["name"] != "Є Ї - Кінь b.fb2" || m["zip"] != false || p.zip {
		t.Errorf("plain: %q %v", b, m)
	}
	if m = p.mustShare(3, "К/Кінь.fb2", ""); m["zip"] != false {
		t.Error("the choice was forgotten")
	}
	p.saved = 0
	for n, c := range []struct{ rel, name string }{{"К/Z.FB2.ZIP", "Зет.fb2.zip"}, {"К/Е.epub", "Є Ї - Еп.epub"}} {
		m = p.mustShare(10+n, c.rel, `,"zip":true`)
		if b, _ := fetch(t, m); string(b) != "x" || m["name"] != c.name || m["fb2"] != false || m["zip"] != false {
			t.Errorf("%s: %q %v", c.rel, b, m)
		}
	}
	if p.saved != 0 || left(t, p.dir) != 0 {
		t.Errorf("saved %d, left %d", p.saved, left(t, p.dir))
	}
}

func TestShareErrors(t *testing.T) {
	p := newPhone(t)
	bad := func(what string, want int, body string) {
		t.Helper()
		code, m := p.postJSON("/api/share", body)
		text, _ := m["error"].(string)
		if code != want || text == "" || strings.Contains(text, p.root) || strings.Contains(text, p.dir) {
			t.Errorf("%s: %d %v", what, code, m)
		}
	}
	req := func(rel, more string) string {
		return fmt.Sprintf(`{"id":%q,"key":%q%s}`, id(1), p.key(rel), more)
	}
	bad("json", 400, `{`)
	for _, badID := range []string{"", "short", strings.Repeat("a", 65), "../../etc/passwd/abc", "пппппппппппппппп"} {
		bad("id "+badID, 400, fmt.Sprintf(`{"id":%q,"key":%q}`, badID, p.key("К/Е.epub")))
	}
	bad("key", 404, req("К/нема.epub", ""))
	for _, a := range []string{"0.0.0.0", "127.0.0.2", "8.8.8.8", "x", "::1"} {
		bad("address "+a, 400, req("К/Е.epub", `,"address":"`+a+`"`))
	}
	p.online = false
	bad("disk", 409, req("К/Е.epub", ""))
	p.online = true
	orig := prepareItem
	t.Cleanup(func() { prepareItem = orig })
	prepareItem = func(context.Context, string, string, string, string) (*share.Item, error) {
		return nil, &fs.PathError{Op: "write", Path: p.dir, Err: syscall.ENOSPC}
	}
	bad("space", 500, req("К/Кінь.fb2", ""))
	prepareItem = orig
	file := filepath.Join(p.root, "К", "Е.epub")
	os.Remove(file)
	bad("gone", 404, req("К/Е.epub", ""))
	outside := filepath.Join(t.TempDir(), "s.epub")
	os.WriteFile(outside, []byte("secret"), 0o644)
	if os.Symlink(outside, file) == nil {
		bad("link", 404, req("К/Е.epub", ""))
	}
	// nothing is being served
	for _, state := range []string{p.state(1)} {
		if state != "closed" {
			t.Errorf("state = %s", state)
		}
	}
}

func TestShareReplaces(t *testing.T) {
	p := newPhone(t)
	a := p.mustShare(1, "К/Кінь.fb2", "")
	b := p.mustShare(2, "К/Кінь.fb2", "")
	ua, _ := url.Parse(a["url"].(string))
	ub, _ := url.Parse(b["url"].(string))
	if ua.Port() == ub.Port() || ua.Path == ub.Path {
		t.Errorf("%v and %v", ua, ub)
	}
	if !dead(a["url"].(string)) || p.state(1) != "closed" || p.state(2) != "waiting" {
		t.Errorf("the first is alive: %s %s", p.state(1), p.state(2))
	}
	eventually(t, "temporary files gone", func() bool { return left(t, p.dir) == 1 })
	p.end(1)
	if p.state(2) != "waiting" {
		t.Error("closing the old one closed the new one")
	}
	p.end(2)
	if p.state(2) != "closed" || !dead(b["url"].(string)) {
		t.Error("not closed")
	}
	eventually(t, "temporary files gone", func() bool { return left(t, p.dir) == 0 })
}

func TestShareAddress(t *testing.T) {
	p := newPhone(t)
	p.network(netip.MustParseAddr("10.1.2.3"), home)
	m := p.mustShare(1, "К/Е.epub", `,"address":"127.0.0.1"`)
	if m["address"] != "127.0.0.1" || len(m["addresses"].([]any)) != 2 {
		t.Errorf("share = %v", m)
	}
	fetch(t, m)
}

func TestShareNoNetwork(t *testing.T) {
	p := newPhone(t)
	p.network()
	m := p.mustShare(1, "К/Кінь.fb2", "")
	if m["state"] != "nonet" || m["url"] != "" || m["addresses"] == nil || p.state(1) != "nonet" {
		t.Errorf("share = %v", m)
	}
	if code, r := p.postJSON("/api/share/copy", fmt.Sprintf(`{"id":%q}`, id(1))); code != 200 || len(p.copied) != 1 {
		t.Errorf("copy: %d %v", code, r)
	}
	if w := p.get("/api/share/qr?id=" + id(1)); w.Code != 404 {
		t.Errorf("qr: %d", w.Code)
	}
	p.end(1)
	if p.state(1) != "closed" {
		t.Error("not closed")
	}

	p.network(home)
	m = p.mustShare(2, "К/Е.epub", "")
	fetch(t, m)
	eventually(t, "done", func() bool { return p.state(2) == "done" })
	p.network(netip.MustParseAddr("10.1.2.3"))
	if p.state(2) != "nonet" {
		t.Errorf("address gone: %s", p.state(2))
	}
	p.network(home)
	if p.state(2) != "done" {
		t.Errorf("address back: %s", p.state(2))
	}

	p.network(netip.MustParseAddr("10.255.254.253")) // not an address of this computer
	m = p.mustShare(3, "К/Е.epub", "")
	if m["state"] != "nolisten" || m["url"] != "" || p.state(3) != "nolisten" {
		t.Errorf("no listener: %v", m)
	}
}

func TestCloseBeforeReady(t *testing.T) {
	p := newPhone(t)
	orig := prepareItem
	t.Cleanup(func() { prepareItem = orig })
	started, release := make(chan struct{}, 1), make(chan struct{})
	prepareItem = func(_ context.Context, path, name, inner, dir string) (*share.Item, error) {
		started <- struct{}{}
		<-release
		return orig(context.Background(), path, name, inner, dir) // finished in spite of the cancel
	}
	run := func(end func()) (int, map[string]any) {
		type answer struct {
			code int
			m    map[string]any
		}
		out := make(chan answer, 1)
		go func() {
			code, m := p.share(1, "К/Кінь.fb2", "")
			out <- answer{code, m}
		}()
		<-started
		end()
		release <- struct{}{}
		a := <-out
		return a.code, a.m
	}
	nothing := func(what string) {
		t.Helper()
		p.sharing.mu.Lock()
		cur := p.sharing.cur
		p.sharing.mu.Unlock()
		if cur != nil {
			t.Errorf("%s: shared", what)
		}
		eventually(t, "no temporary files", func() bool { return left(t, p.dir) == 0 })
	}
	if code, m := run(func() { p.end(1) }); code != 409 || m["url"] != nil {
		t.Errorf("closed: %d %v", code, m)
	}
	nothing("closed")
	if code, m := p.share(1, "К/Кінь.fb2", ""); code != 409 { // asked after it was closed
		t.Errorf("same id: %d %v", code, m)
	}
	nothing("same id")

	p.sharing.mu.Lock()
	p.sharing.ended = nil
	p.sharing.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		body := fmt.Sprintf(`{"id":%q,"key":%q}`, id(2), p.key("К/Кінь.fb2"))
		p.do("POST", "/api/share", body, func(r *http.Request) { p.origin(r); *r = *r.WithContext(ctx) })
	}()
	<-started
	cancel()
	release <- struct{}{}
	<-done
	nothing("gone client")

	// a close that comes before the request it closes
	p.end(3)
	prepareItem = orig
	if code, m := p.share(3, "К/Кінь.fb2", ""); code != 409 {
		t.Errorf("closed early: %d %v", code, m)
	}
	nothing("closed early")
}

func TestShareCopy(t *testing.T) {
	p := newPhone(t)
	body := func(n int) string { return fmt.Sprintf(`{"id":%q}`, id(n)) }
	copyOf := func(n int) (int, map[string]any) { return p.postJSON("/api/share/copy", body(n)) }

	old := filepath.Join(p.dir, "share-old")
	os.MkdirAll(old, 0o700)
	past := time.Now().Add(-25 * time.Hour)
	os.Chtimes(old, past, past)

	p.mustShare(1, "К/Кінь.fb2", "")
	p.end(1)
	if code, _ := copyOf(1); code != 404 || len(p.copied) != 0 {
		t.Errorf("copy of a closed share: %d %q", code, p.copied)
	}
	p.mustShare(2, "К/Кінь.fb2", "")
	if code, m := copyOf(2); code != 200 || len(m) != 0 {
		t.Errorf("copy: %d %v", code, m)
	}
	if len(p.copied) != 1 || filepath.Base(p.copied[0]) != "Є Ї - Кінь b.fb2.zip" || !strings.HasPrefix(p.copied[0], p.dir) {
		t.Fatalf("copied %q", p.copied)
	}
	if _, err := os.Stat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Error("an old copy stayed")
	}
	p.end(2)
	p.sharing.stop(time.Second)
	if _, err := os.Stat(p.copied[0]); err != nil {
		t.Error("the copied file is gone")
	}

	p2 := newPhone(t)
	p = p2
	p.mustShare(3, "К/Z.FB2.ZIP", "")
	if code, _ := copyOf(3); code != 200 {
		t.Errorf("copy: %d", code)
	}
	root, _ := filepath.EvalSymlinks(p.root)
	if p.copied[0] != filepath.Join(root, "К", "Z.FB2.ZIP") {
		t.Errorf("copied %q", p.copied)
	}
	for err, want := range map[error]int{platform.ErrUnsupported: 501, errors.New("boom " + p.root): 500} {
		p.copyTo = err
		if code, m := copyOf(3); code != want || m["error"] == "" || strings.Contains(fmt.Sprint(m), p.root) {
			t.Errorf("%v: %d %v", err, code, m)
		}
	}
	other := filepath.Join(t.TempDir(), "o")
	os.WriteFile(other, []byte("y"), 0o644)
	os.Rename(other, filepath.Join(p.root, "К", "Z.FB2.ZIP"))
	n := len(p.copied)
	if code, _ := copyOf(3); code != 404 || len(p.copied) != n {
		t.Errorf("replaced original: %d", code)
	}
	if code, _ := p.postJSON("/api/share/copy", "{"); code != 400 {
		t.Errorf("json: %d", code)
	}
}

func TestShareQR(t *testing.T) {
	p := newPhone(t)
	m := p.mustShare(1, "К/Е.epub", "")
	w := p.get("/api/share/qr?id=" + id(1))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	img, err := png.Decode(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	want, err := qr.Encode(m["url"].(string), qr.M)
	if err != nil {
		t.Fatal(err)
	}
	const border = 4
	side := img.Bounds().Dx()
	scale := side / (want.Size + 2*border)
	if side != scale*(want.Size+2*border) || side < 240 {
		t.Fatalf("side %d, %d modules", side, want.Size)
	}
	for y := -border; y < want.Size+border; y++ {
		for x := -border; x < want.Size+border; x++ {
			r, _, _, _ := img.At((x+border)*scale+scale/2, (y+border)*scale+scale/2).RGBA()
			if (r == 0) != want.Black(x, y) {
				t.Fatalf("module %d,%d differs", x, y)
			}
		}
	}
	if w := p.get("/api/share/qr?id=" + id(2)); w.Code != 404 {
		t.Errorf("foreign id: %d", w.Code)
	}
}

func TestShareProtected(t *testing.T) {
	p := newPhone(t)
	m := p.mustShare(1, "К/Е.epub", "")
	body := fmt.Sprintf(`{"id":%q,"key":%q}`, id(1), p.key("К/Е.epub"))
	for _, path := range []string{"/api/share", "/api/share/copy", "/api/share/close"} {
		for what, edit := range map[string]func(*http.Request){
			"no cookie":   func(r *http.Request) { p.origin(r); noCookie(r) },
			"no origin":   nil,
			"null origin": func(r *http.Request) { r.Header.Set("Origin", "null") },
			"phone":       func(r *http.Request) { r.Header.Set("Origin", strings.TrimSuffix(m["url"].(string), "/")) },
		} {
			if w := p.do("POST", path, body, edit); w.Code != 403 {
				t.Errorf("%s, %s: %d", path, what, w.Code)
			}
		}
	}
	for _, path := range []string{"/api/share?id=" + id(1), "/api/share/qr?id=" + id(1)} {
		if w := p.do("GET", path, "", noCookie); w.Code != 403 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if p.state(1) != "waiting" {
		t.Error("closed by a stranger")
	}
}

func TestStopClosesShare(t *testing.T) {
	p := newPhone(t)
	old := filepath.Join(p.dir, "share-old")
	os.MkdirAll(old, 0o700)
	past := time.Now().Add(-25 * time.Hour)
	os.Chtimes(old, past, past)
	big := filepath.Join(p.root, "К", "Е.epub")
	if err := os.Truncate(big, 64<<20); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- p.Serve(ctx) }()
	eventually(t, "old copies cleaned", func() bool { return left(t, p.dir) == 0 })
	m := p.mustShare(1, "К/Е.epub", "")
	resp, err := plain.Get(m["url"].(string) + "file/" + url.PathEscape(m["name"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	began := time.Now()
	cancel()
	if err := <-done; err != nil || time.Since(began) > stopTimeout+2*time.Second {
		t.Errorf("Serve = %v after %v", err, time.Since(began))
	}
	if n, err := io.Copy(io.Discard, resp.Body); err == nil {
		t.Errorf("the download outlived findbooks: %d bytes", n)
	}
	if !dead(m["url"].(string)) {
		t.Error("still served")
	}
	if code, _ := p.share(2, "К/Е.epub", ""); code == 200 {
		t.Error("shared after the stop")
	}
}

func TestMainStaysLoopback(t *testing.T) {
	p := newPhone(t)
	m := p.mustShare(1, "К/Е.epub", "")
	if ip := p.ln.Addr().(*net.TCPAddr).IP; !ip.IsLoopback() {
		t.Errorf("main server on %v", ip)
	}
	u, _ := url.Parse(m["url"].(string))
	if u.Hostname() != m["address"] {
		t.Errorf("shared on %v, chosen %v", u.Hostname(), m["address"])
	}
}
