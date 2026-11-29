// Package web serves the library as a page for the browser of this computer.
package web

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"findbooks/internal/index"
	"findbooks/internal/libman"
	"findbooks/internal/scan"
)

// Deps is what the page needs from the rest of the program.
type Deps struct {
	Store        *index.Store
	Root         func(volumeID, rootRel string) (string, bool)
	Open, Reveal func(path string) error
	Scan         func(context.Context, *index.Store, index.Library, func(scan.Progress)) (scan.Report, error)
	ScanAtStart  bool

	Main         func() (libman.Main, error) // ready to take books
	PeekMain     func() (string, error)      // where it is; nothing is created
	SetMain      func(dir string) error
	ChooseFolder func(prompt string) (string, error)
	Downloads    func() (string, error)

	Addresses   func() []netip.Addr // of this computer, for a phone
	CopyFile    func(path string) error
	ShareDir    func() (string, error) // for packed books
	PhoneZip    func() bool            // whether FB2 goes to the phone in a zip
	SetPhoneZip func(bool) error
}

type Server struct {
	d          Deps
	key        string // in the printed address, once
	cookie     string
	cookieName string
	hosts      [2]string
	ln         net.Listener
	jobs       *jobs
	adding     *adding
	sharing    *sharing
}

// stopTimeout bounds how long Serve waits for requests in progress.
const stopTimeout = 2 * time.Second

func New(d Deps) (*Server, error) {
	return &Server{d: d, key: secret(), cookie: secret(), jobs: newJobs(), adding: newAdding(), sharing: newSharing()}, nil
}

// Listen opens the port (0 picks a free one) on the loopback interface and
// returns the address to open, which contains the key.
func (s *Server) Listen(port int) (string, error) {
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return "", err
	}
	s.ln = ln
	p := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	s.hosts = [2]string{"127.0.0.1:" + p, "localhost:" + p}
	s.cookieName = "findbooks_" + p
	return "http://" + s.hosts[0] + "/?key=" + s.key, nil
}

// Serve answers requests until ctx is done.
func (s *Server) Serve(ctx context.Context) error {
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(s.ln) }()
	s.cleanShared()
	if s.d.ScanAtStart {
		s.jobs.add("scan", s.rescan(false))
	}
	jobsStopped := make(chan struct{})
	select {
	case err := <-failed:
		s.sharing.stop(0)
		s.jobs.stop(stopTimeout)
		return err
	case <-ctx.Done():
		go func() {
			shared := make(chan struct{})
			go func() { s.sharing.stop(stopTimeout); close(shared) }()
			defer func() { <-shared; close(jobsStopped) }()
			s.jobs.stop(stopTimeout)
			s.adding.close()
		}()
	}
	defer func() { <-jobsStopped }()
	stop, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	if err := srv.Shutdown(stop); errors.Is(err, context.DeadlineExceeded) {
		srv.Close()
	} else if err != nil {
		return err
	}
	return nil
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err) // the directory is embedded
	}
	mux.Handle("GET /", noStore(http.FileServerFS(static)))
	s.routes(mux)
	return s.protect(mux)
}

// noStore keeps a page of an older findbooks out of the browser's cache.
func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}
