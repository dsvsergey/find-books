package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Book is what the phone shows before the download.
type Book struct {
	Title, Author string
	Cover         []byte
	CoverMIME     string
}

// Options are the times of a share; zeros mean the usual ones.
type Options struct {
	Life  time.Duration // until it closes by itself
	Drain time.Duration // how long downloads in progress go on after that
	Now   func() time.Time

	idle time.Duration // of a connection that does not ask for anything
}

type State string

const (
	Waiting State = "waiting"
	Opened  State = "opened" // the phone has the page
	Done    State = "done"   // the phone has the book
	Broken  State = "broken" // the book could not be read while being sent
	Closed  State = "closed"
)

const maxConns = 8

// Share serves one book at one address under a random key. It owns the item.
type Share struct {
	b    Book
	it   *Item
	disk io.ReaderAt // it, or what a test replaces it with
	o    Options
	key  string
	host string

	srv      *http.Server
	deadline time.Time // by the wall clock: timers stop while the computer sleeps
	timer    *time.Timer
	finished chan struct{} // nothing is served any more and the item is closed

	mu     sync.Mutex
	state  State
	closed bool
	active sync.WaitGroup
}

// Start serves it at the private address ip and a free port.
func Start(ip netip.Addr, b Book, it *Item, o Options) (*Share, error) {
	if !ip.Is4() || !ip.IsPrivate() && !ip.IsLoopback() {
		return nil, fmt.Errorf("not a private address: %v", ip)
	}
	if o.Life == 0 {
		o.Life = 10 * time.Minute
	}
	if o.Drain == 0 {
		o.Drain = 5 * time.Minute
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.idle == 0 {
		o.idle = 5 * time.Second
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		return nil, err
	}
	key := make([]byte, 16)
	rand.Read(key) // never fails
	s := &Share{
		b: b, it: it, disk: it, o: o, state: Waiting, finished: make(chan struct{}),
		key: base64.RawURLEncoding.EncodeToString(key), host: ln.Addr().String(),
		deadline: o.Now().Round(0).Add(o.Life),
	}
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: o.idle, IdleTimeout: o.idle, MaxHeaderBytes: 16 << 10, DisableGeneralOptionsHandler: true}
	s.timer = time.AfterFunc(o.Life, s.Close)
	go s.srv.Serve(limit(ln, maxConns))
	return s, nil
}

func (s *Share) URL() string { return "http://" + s.host + "/" + s.key + "/" }

func (s *Share) Left() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0
	}
	return max(0, s.deadline.Sub(s.o.Now().Round(0)))
}

func (s *Share) State() State {
	if s.Left() == 0 {
		s.Close()
		return Closed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Close refuses new requests from now on. Downloads in progress go on in the
// background for the drain time.
func (s *Share) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.timer.Stop()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.o.Drain)
		defer cancel()
		if s.srv.Shutdown(ctx) != nil {
			s.srv.Close()
		}
		s.active.Wait()
		s.it.Close()
		close(s.finished)
	}()
}

// Wait waits for downloads after Close, at most d, then cuts them.
func (s *Share) Wait(d time.Duration) {
	select {
	case <-s.finished:
		return
	case <-time.After(d):
	}
	s.srv.Close()
	select {
	case <-s.finished:
	case <-time.After(time.Second): // a disk that does not answer
	}
}

// enter counts a request in, unless the share is over.
func (s *Share) enter() bool {
	if s.Left() == 0 {
		s.Close()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.active.Add(1)
	return true
}

func (s *Share) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Robots-Tag", "noindex")
	key, rest, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if !ok || subtle.ConstantTimeCompare([]byte(key), []byte(s.key)) != 1 || r.Host != s.host ||
		r.Method != http.MethodGet && r.Method != http.MethodHead || !s.enter() {
		refuse(w)
		return
	}
	defer s.active.Done()
	switch {
	case rest == "":
		var b bytes.Buffer
		if err := s.writePage(&b); err != nil {
			refuse(w)
			return
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b.Bytes())
		if r.Method == http.MethodGet {
			s.advance(Opened)
		}
	case rest == "cover" && len(s.b.Cover) > 0:
		h.Set("Content-Type", s.b.CoverMIME)
		w.Write(s.b.Cover)
	case rest == "file/"+s.it.Name:
		s.serveFile(w, r)
	default:
		refuse(w)
	}
}

// refuse says nothing about what is here, and does not wait for the rest of
// the request.
func refuse(w http.ResponseWriter) {
	w.Header().Set("Connection", "close")
	http.NewResponseController(w).SetReadDeadline(time.Now())
	http.Error(w, "404", http.StatusNotFound)
}

func (s *Share) advance(to State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if to != Opened || s.state == Waiting {
		s.state = to
	}
}

func (s *Share) serveFile(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", contentType(s.it.Name))
	h.Set("Content-Disposition", disposition(s.it.Name))
	h.Set("ETag", `"`+s.key+`"`)
	from := &reader{r: io.NewSectionReader(s.disk, 0, s.it.Size), size: s.it.Size}
	to := &counter{ResponseWriter: w}
	http.ServeContent(to, r, "", time.Time{}, from)
	if from.err != nil {
		s.advance(Broken)
		panic(http.ErrAbortHandler) // what was sent must not look whole
	}
	if r.Method == http.MethodGet && to.reachedEnd(s.it.Size) && http.NewResponseController(w).Flush() == nil {
		s.advance(Done)
	}
}

// reader remembers why a book could not be read to the end.
type reader struct {
	r    *io.SectionReader
	size int64
	pos  int64
	err  error
}

func (r *reader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.pos += int64(n)
	if err == io.EOF && r.pos < r.size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil && err != io.EOF {
		r.err = err
	}
	return n, err
}

func (r *reader) Seek(off int64, whence int) (int64, error) {
	n, err := r.r.Seek(off, whence)
	r.pos = n
	return n, err
}

// counter counts what was sent.
type counter struct {
	http.ResponseWriter
	code   int
	n      int64
	failed bool
}

func (c *counter) WriteHeader(code int) {
	c.code = code
	c.ResponseWriter.WriteHeader(code)
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	c.failed = c.failed || err != nil
	return n, err
}

// reachedEnd tells whether the whole response was sent and it ended where the
// book of that size ends.
func (c *counter) reachedEnd(size int64) bool {
	switch {
	case c.failed:
		return false
	case c.code == http.StatusOK:
		return c.n == size
	case c.code != http.StatusPartialContent:
		return false
	}
	span, _, _ := strings.Cut(strings.TrimPrefix(c.Header().Get("Content-Range"), "bytes "), "/")
	first, last, _ := strings.Cut(span, "-")
	a, err1 := strconv.ParseInt(first, 10, 64)
	z, err2 := strconv.ParseInt(last, 10, 64)
	return errors.Join(err1, err2) == nil && z == size-1 && c.n == z-a+1
}

// limited accepts no more connections than there are slots; the rest wait.
type limited struct {
	net.Listener
	slots  chan struct{}
	closed chan struct{}
	once   sync.Once
}

func limit(ln net.Listener, n int) net.Listener {
	return &limited{Listener: ln, slots: make(chan struct{}, n), closed: make(chan struct{})}
}

func (l *limited) Accept() (net.Conn, error) {
	select {
	case l.slots <- struct{}{}:
	case <-l.closed:
		return nil, net.ErrClosed
	}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err
	}
	return &slotConn{Conn: c, slots: l.slots}, nil
}

func (l *limited) Close() error {
	l.once.Do(func() { close(l.closed) })
	return l.Listener.Close()
}

type slotConn struct {
	net.Conn
	slots chan struct{}
	once  sync.Once
}

func (c *slotConn) Close() error {
	c.once.Do(func() { <-c.slots })
	return c.Conn.Close()
}

// CloseWrite lets the server end a refused request without resetting it.
func (c *slotConn) CloseWrite() error {
	if tc, ok := c.Conn.(*net.TCPConn); ok {
		return tc.CloseWrite()
	}
	return nil
}
