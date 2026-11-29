package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"findbooks/internal/index"
	"findbooks/internal/platform"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

var addressRe = regexp.MustCompile(`http://127\.0\.0\.1:\d+/\?key=\S+`)

// runWeb starts "findbooks web" and returns its address, its streams and a
// function that stops it and returns the command's error.
func runWeb(t *testing.T, args ...string) (addr string, out, errb *syncBuffer, stop func() error) {
	t.Helper()
	return runWebDB(t, filepath.Join(t.TempDir(), "index.db"), args...)
}

func runWebDB(t *testing.T, db string, args ...string) (addr string, out, errb *syncBuffer, stop func() error) {
	t.Helper()
	out, errb = &syncBuffer{}, &syncBuffer{}
	cmd := NewRootCmd()
	cmd.SetOut(out)
	cmd.SetErr(errb)
	cmd.SetArgs(append([]string{"--db", db, "web"}, args...))
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	deadline := time.After(10 * time.Second)
	for addr == "" {
		select {
		case err := <-done:
			t.Fatalf("stopped at once: %v %s", err, errb)
		case <-deadline:
			t.Fatal("no address printed")
		case <-time.After(5 * time.Millisecond):
			addr = addressRe.FindString(out.String())
		}
	}
	return addr, out, errb, func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			return errors.New("did not stop")
		}
	}
}

func fakeOpen(t *testing.T, err error) *[]string {
	t.Helper()
	var mu sync.Mutex
	var calls []string
	was := openURL
	openURL = func(u string) error { mu.Lock(); defer mu.Unlock(); calls = append(calls, u); return err }
	t.Cleanup(func() { openURL = was })
	return &calls
}

func get(t *testing.T, addr string) (int, string) {
	t.Helper()
	resp, err := http.Get(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestWebOpensThePage(t *testing.T) {
	calls := fakeOpen(t, nil)
	addr, out, errb, stop := runWeb(t)
	if code, body := get(t, addr); code != 200 || !strings.Contains(body, "findbooks") {
		t.Errorf("page: %d %s", code, body)
	}
	if err := stop(); err != nil {
		t.Errorf("stopped with %v", err)
	}
	if len(*calls) != 1 || (*calls)[0] != addr {
		t.Errorf("opened %q, want %q once", *calls, addr)
	}
	if !strings.Contains(out.String(), "findbooks зупинено") || errb.String() != "" {
		t.Errorf("out %q, err %q", out, errb)
	}
}

func TestWebNoOpen(t *testing.T) {
	calls := fakeOpen(t, nil)
	_, _, _, stop := runWeb(t, "--no-open")
	if err := stop(); err != nil || len(*calls) != 0 {
		t.Errorf("%v, opened %q", err, *calls)
	}
}

func TestWebKeepsGoingWithoutABrowser(t *testing.T) {
	fakeOpen(t, errors.New("no browser"))
	addr, _, errb, stop := runWeb(t)
	if code, _ := get(t, addr); code != 200 {
		t.Errorf("page: %d", code)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
	if !strings.Contains(errb.String(), "no browser") {
		t.Errorf("err = %q", errb)
	}
}

func TestWebPort(t *testing.T) {
	fakeOpen(t, nil)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busy := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	db := filepath.Join(t.TempDir(), "index.db")
	for _, p := range []string{busy, "-1", "65536", "x"} {
		if _, _, err := run(t, db, "web", "--no-open", "--port="+p); err == nil {
			t.Errorf("port %s: no error", p)
		}
	}
	if _, _, err := run(t, db, "web", "extra"); err == nil {
		t.Error("an argument was accepted")
	}
	ln.Close()
	addr, _, _, stop := runWeb(t, "--no-open", "--port="+busy)
	if !strings.Contains(addr, ":"+busy+"/") {
		t.Errorf("address %s, want port %s", addr, busy)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
}

func TestWebScansAtStart(t *testing.T) {
	st, err := index.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if !webDeps(st, false).ScanAtStart || webDeps(st, true).ScanAtStart {
		t.Error("ScanAtStart does not follow --no-scan")
	}
	d := webDeps(st, true)
	home, _ := os.UserHomeDir()
	if dir, err := d.PeekMain(); err != nil || dir != filepath.Join(home, "Книги") {
		t.Errorf("PeekMain = %s, %v", dir, err)
	}
	if dir, err := d.Downloads(); err != nil || dir != filepath.Join(home, "Downloads") {
		t.Errorf("Downloads = %s, %v", dir, err)
	}
	data, _ := platform.DataDir()
	if dir, err := d.ShareDir(); err != nil || dir != filepath.Join(data, "share") {
		t.Errorf("ShareDir = %s, %v", dir, err)
	}
	if !d.PhoneZip() || d.SetPhoneZip(false) != nil || d.PhoneZip() {
		t.Error("the zip setting is not kept")
	}
	d.SetPhoneZip(true)
}

// A book dropped into a library folder is in the index once the page runs.
func TestWebFindsNewFiles(t *testing.T) {
	skipUnlessDarwin(t)
	fakeOpen(t, nil)
	root, db := newLibrary(t)
	if _, _, err := run(t, db, "add", root); err != nil {
		t.Fatal(err)
	}
	copyFixture(t, "novel.fb2", filepath.Join(root, "Нова", "ще одна.fb2"))
	count := func() int {
		st, err := index.Open(db)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		fs, err := st.BookFiles()
		if err != nil {
			t.Fatal(err)
		}
		return len(fs)
	}
	for _, c := range []struct {
		args []string
		want int
	}{{[]string{"--no-scan"}, 2}, {nil, 3}} {
		_, _, _, stop := runWebDB(t, db, c.args...)
		for end := time.Now().Add(5 * time.Second); count() != c.want && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		if c.want == 2 {
			time.Sleep(300 * time.Millisecond)
		}
		if n := count(); n != c.want {
			t.Errorf("%v: %d files, want %d", c.args, n, c.want)
		}
		if err := stop(); err != nil {
			t.Error(err)
		}
	}
	home, _ := os.UserHomeDir()
	if _, err := os.Lstat(filepath.Join(home, "Книги")); !os.IsNotExist(err) {
		t.Error("the main folder was created without a book to add")
	}
}
