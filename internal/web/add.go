package web

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"findbooks/internal/catalog"
	"findbooks/internal/i18n"
	"findbooks/internal/index"
	"findbooks/internal/intake"
	"findbooks/internal/libman"
	"findbooks/internal/library"
	"findbooks/internal/platform"
	"findbooks/internal/scan"
)

// Variables for tests.
var (
	maxUpload   int64 = intake.MaxSize
	uploadLife        = time.Hour // of an upload that nobody adds
	beforePlace       = func() {}
)

const (
	uploadsAtOnce = 4
	checksAtOnce  = 4
	oldTemp       = 24 * time.Hour
)

// adding is what the server knows about books that may be added.
type adding struct {
	slots  chan struct{} // of uploads in progress
	copies *intake.Copies

	// refreshing is held while the index is read for copies and while a new
	// book is made known to them, so that an older reading cannot undo it.
	refreshing sync.Mutex

	mu      sync.Mutex
	closed  bool
	uploads map[string]*upload
	roots   map[int64]string // of connected libraries
	names   map[int64]string // of all libraries
	list    []*download
	listErr string
	stop    context.CancelFunc // of the checks of list
}

type upload struct {
	tmp, name string
	cand      intake.Candidate
	at        time.Time
}

type download struct {
	item     intake.Item
	checking bool
	cand     intake.Candidate
	match    intake.Match
	err      string
	noBook   bool // an archive without one
}

func newAdding() *adding {
	a := &adding{slots: make(chan struct{}, uploadsAtOnce), uploads: map[string]*upload{}, stop: func() {}}
	a.copies = intake.NewCopies(nil, a.path)
	return a
}

func (a *adding) path(f index.BookFile) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	root, ok := a.roots[f.LibraryID]
	return library.FilePath(root, f.RelPath), ok
}

// refreshCopies makes copies reflect the index and the connected disks.
func (s *Server) refreshCopies() error {
	s.adding.refreshing.Lock()
	defer s.adding.refreshing.Unlock()
	libs, err := s.d.Store.Libraries()
	if err != nil {
		return err
	}
	files, err := s.d.Store.BookFiles()
	if err != nil {
		return err
	}
	roots, names := map[int64]string{}, map[int64]string{}
	for _, l := range libs {
		names[l.ID] = l.Name
		if root, ok := s.d.Root(l.VolumeID, l.RootRel); ok {
			roots[l.ID] = root
		}
	}
	a := s.adding
	a.mu.Lock()
	a.roots, a.names = roots, names
	a.mu.Unlock()
	a.copies.Reset(files)
	return nil
}

type jsonCopy struct {
	Exact   bool   `json:"exact"`
	Format  string `json:"format"`
	Library string `json:"library"`
}

func (a *adding) copyOf(m intake.Match) *jsonCopy {
	if m.File == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return &jsonCopy{m.Exact, m.File.Format, a.names[m.File.LibraryID]}
}

// why explains an error to a person without naming folders.
func why(err error) string {
	for _, c := range []struct {
		is error
		k  i18n.Key
	}{
		{intake.ErrFormat, i18n.KeyWebBadFormat}, {intake.ErrTooBig, i18n.KeyWebTooBig},
		{intake.ErrNoBook, i18n.KeyWebNoBook}, {intake.ErrManyBooks, i18n.KeyWebManyBooks},
		{zip.ErrFormat, i18n.KeyWebBadArchive}, {zip.ErrChecksum, i18n.KeyWebBadArchive}, {zip.ErrAlgorithm, i18n.KeyWebBadArchive},
		{intake.ErrUnsafeDir, i18n.KeyWebUnsafeDir}, {libman.ErrCalibre, i18n.KeyWebCalibre},
		{libman.ErrNotDir, i18n.KeyWebNotDir}, {libman.ErrMainOffline, i18n.KeyWebMainOffline},
		{syscall.ENOSPC, i18n.KeyWebNoSpace}, {fs.ErrPermission, i18n.KeyWebNoPermission}, {fs.ErrNotExist, i18n.KeyWebFileGone},
		{platform.ErrUnsupported, i18n.KeyWebUnsupported},
	} {
		if errors.Is(err, c.is) {
			return i18n.T(c.k)
		}
	}
	return i18n.T(i18n.KeyWebJobFailed)
}

// ---- the main folder

func (s *Server) mainRoute(w http.ResponseWriter, _ *http.Request) {
	dir, err := s.d.PeekMain()
	problem := ""
	if err != nil {
		problem = why(err)
	}
	reply(w, http.StatusOK, map[string]string{"dir": dir, "problem": problem})
}

func (s *Server) chooseMain(w http.ResponseWriter, _ *http.Request) {
	dir, err := s.d.ChooseFolder(i18n.T(i18n.KeyWebChooseMain))
	if errors.Is(err, platform.ErrCanceled) {
		reply(w, http.StatusOK, map[string]bool{"canceled": true})
		return
	}
	if err == nil {
		err = s.d.SetMain(dir)
	}
	if err != nil {
		replyError(w, http.StatusBadRequest, why(err))
		return
	}
	s.mainRoute(w, nil)
}

// ---- uploads

func (s *Server) uploadRoute(w http.ResponseWriter, r *http.Request) {
	a := s.adding
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	case <-r.Context().Done():
		return
	}
	a.dropOld()
	m, err := s.d.Main()
	if err != nil {
		replyError(w, http.StatusConflict, why(err))
		return
	}
	s.noteMain(m)
	name := r.URL.Query().Get("name")
	tmp, err := receive(m.Dir, r.Body)
	if err != nil {
		code := http.StatusInternalServerError
		if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
			code, err = http.StatusRequestEntityTooLarge, intake.ErrTooBig
		}
		replyError(w, code, why(err))
		return
	}
	u := &upload{tmp: tmp, name: path.Base(filepath.ToSlash(name)), at: time.Now()}
	if u.cand, err = intake.Inspect(tmp, name); err != nil {
		os.Remove(tmp)
		replyError(w, http.StatusBadRequest, why(err))
		return
	}
	var match intake.Match
	if err = s.refreshCopies(); err == nil {
		match, err = a.copies.Find(r.Context(), u.cand)
	}
	if err != nil {
		os.Remove(tmp)
		replyError(w, http.StatusInternalServerError, why(err))
		return
	}
	if match.Exact {
		os.Remove(tmp)
		reply(w, http.StatusOK, map[string]any{"skipped": true, "copy": a.copyOf(match)})
		return
	}
	id := secret()
	a.mu.Lock()
	closed := a.closed
	if !closed {
		a.uploads[id] = u
	}
	a.mu.Unlock()
	if closed {
		os.Remove(tmp)
		replyError(w, http.StatusServiceUnavailable, i18n.T(i18n.KeyWebStopped))
		return
	}
	reply(w, http.StatusOK, map[string]any{"id": id, "title": u.cand.Title, "authors": append([]string{}, u.cand.Authors...),
		"format": u.cand.Format, "copy": a.copyOf(match)})
}

// receive writes a body to a temporary file in dir; nothing is left on errors.
func receive(dir string, body io.Reader) (string, error) {
	f, err := intake.TempFile(dir)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, body)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// dropOld forgets uploads that nobody added.
func (a *adding) dropOld() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, u := range a.uploads {
		if time.Since(u.at) >= uploadLife {
			os.Remove(u.tmp)
			delete(a.uploads, id)
		}
	}
}

// close forgets everything that waits.
func (a *adding) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.stop()
	for id, u := range a.uploads {
		os.Remove(u.tmp)
		delete(a.uploads, id)
	}
}

func (a *adding) take(id string) *upload {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.uploads[id]
	delete(a.uploads, id)
	return u
}

// noteMain cleans up after an earlier run and has a just registered library
// scanned: adding single files does not.
func (s *Server) noteMain(m libman.Main) {
	intake.CleanTemp(m.Dir, oldTemp) // what cannot be removed is hidden anyway
	if m.New {
		s.jobs.add("scan", func(ctx context.Context, p progress) (any, error) {
			rep, err := s.d.Scan(ctx, s.d.Store, m.Library, func(sp scan.Progress) { p(sp.Done, sp.Total, m.Library.Name) })
			return []jsonScan{{m.Library.Name, rep.Added, rep.Updated, rep.Removed, rep.ProblemFiles(), err != nil}}, ctx.Err()
		})
	}
}

// ---- Downloads

type jsonDownload struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Title    string    `json:"title"`
	Authors  []string  `json:"authors"`
	Format   string    `json:"format"`
	Size     int64     `json:"size"`
	Copy     *jsonCopy `json:"copy"`
	Checking bool      `json:"checking"`
	Error    string    `json:"error"`
}

func (s *Server) downloadsRoute(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("fresh") != "" {
		s.listDownloads(r.Context())
	}
	a := s.adding
	items, hidden, checking := []jsonDownload{}, 0, false
	a.mu.Lock()
	list, listErr := append([]*download{}, a.list...), a.listErr
	a.mu.Unlock()
	for _, d := range list {
		a.mu.Lock()
		c := *d
		a.mu.Unlock()
		checking = checking || c.checking
		if c.match.Exact {
			hidden++
		}
		if c.match.Exact || c.noBook {
			continue
		}
		items = append(items, jsonDownload{c.item.ID, c.item.Name, c.cand.Title, append([]string{}, c.cand.Authors...), c.cand.Format,
			c.item.Size, a.copyOf(c.match), c.checking, c.err})
	}
	reply(w, http.StatusOK, map[string]any{"items": items, "hidden": hidden, "checking": checking, "error": listErr})
}

// listDownloads lists the folder anew; what each file is gets found out in
// the background.
func (s *Server) listDownloads(ctx context.Context) {
	a := s.adding
	dir, err := s.d.Downloads()
	var items []intake.Item
	if err == nil {
		items, err = intake.ListDownloads(ctx, dir, time.Now())
	}
	if err == nil {
		err = s.refreshCopies()
	}
	list := make([]*download, 0, len(items))
	for _, i := range items {
		list = append(list, &download{item: i, checking: true})
	}
	checks, stop := context.WithCancel(context.Background())
	a.mu.Lock()
	a.stop()
	a.list, a.listErr, a.stop = list, "", stop
	switch {
	case errors.Is(err, fs.ErrPermission):
		a.listErr = i18n.T(i18n.KeyWebDownloadsDenied)
	case err != nil:
		a.listErr = why(err)
	}
	a.mu.Unlock()
	if err != nil {
		return
	}
	next := make(chan *download)
	go func() {
		defer close(next)
		for _, d := range list {
			select {
			case next <- d:
			case <-checks.Done():
				return
			}
		}
	}()
	for range checksAtOnce {
		go func() {
			for d := range next {
				a.check(checks, d)
			}
		}()
	}
}

func (a *adding) check(ctx context.Context, d *download) {
	cand, err := intake.Inspect(d.item.Path, d.item.Name)
	var match intake.Match
	if err == nil {
		match, err = a.copies.Find(ctx, cand)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	d.cand, d.match, d.checking = cand, match, false
	d.noBook = errors.Is(err, intake.ErrNoBook)
	if err != nil {
		d.err = why(err)
	}
}

func (a *adding) downloadItem(id string) (intake.Item, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, d := range a.list {
		if d.item.ID == id {
			return d.item, true
		}
	}
	return intake.Item{}, false
}

// ---- adding

type jsonAdded struct {
	Key    catalog.Key `json:"key"`
	Title  string      `json:"title"`
	Broken bool        `json:"broken"`
	Copy   *jsonCopy   `json:"copy"`
}

type jsonWhy struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

type addResult struct {
	Added   []jsonAdded `json:"added"`
	Skipped []jsonWhy   `json:"skipped"`
	Errors  []jsonWhy   `json:"errors"`
}

func (s *Server) addRoute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Uploads   []string `json:"uploads"`
		Downloads []string `json:"downloads"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		replyError(w, http.StatusBadRequest, i18n.T(i18n.KeyWebJobFailed))
		return
	}
	// taken now: an upload must not grow old while it waits in the queue
	ups := make([]*upload, 0, len(req.Uploads))
	for _, id := range req.Uploads {
		ups = append(ups, s.adding.take(id))
	}
	// so are the files of Downloads: a new list has other ids
	downs := make([]*intake.Item, 0, len(req.Downloads))
	for _, id := range req.Downloads {
		var item *intake.Item
		if i, ok := s.adding.downloadItem(id); ok {
			item = &i
		}
		downs = append(downs, item)
	}
	a := &addJob{s: s, ups: ups, downloads: downs}
	id := s.jobs.add("add", a.run, a.drop)
	reply(w, http.StatusOK, map[string]string{"id": id})
}

type addJob struct {
	s         *Server
	ups       []*upload
	downloads []*intake.Item
	main      libman.Main
	root, dir os.FileInfo // what the folders were at the start
	res       addResult
}

// drop removes the uploads that were not placed.
func (a *addJob) drop() {
	for _, u := range a.ups {
		if u != nil {
			os.Remove(u.tmp)
		}
	}
}

func (a *addJob) run(ctx context.Context, p progress) (any, error) {
	defer a.drop()
	a.res = addResult{Added: []jsonAdded{}, Skipped: []jsonWhy{}, Errors: []jsonWhy{}}
	total := len(a.ups) + len(a.downloads)
	m, err := a.s.d.Main()
	if err == nil {
		err = libman.CheckMain(m.Dir)
	}
	if err != nil {
		return a.res, shownError{why(err)}
	}
	a.main = m
	if a.root, err = folderID(m.Root); err == nil {
		a.dir, err = folderID(m.Dir)
	}
	if err != nil {
		return a.res, shownError{why(err)}
	}
	a.s.noteMain(m)
	if err := a.s.refreshCopies(); err != nil {
		return a.res, err
	}
	for i := range total {
		if err := ctx.Err(); err != nil {
			return a.res, err
		}
		var name string
		if i < len(a.ups) {
			name, err = a.addUpload(ctx, p, i, total)
		} else {
			name, err = a.addDownload(ctx, p, i, total, a.downloads[i-len(a.ups)])
		}
		if ctx.Err() != nil {
			return a.res, ctx.Err()
		}
		if err != nil {
			a.res.Errors = append(a.res.Errors, jsonWhy{name, why(err)})
		}
	}
	p(total, total, "")
	return a.res, nil
}

func (a *addJob) addUpload(ctx context.Context, p progress, i, total int) (string, error) {
	u := a.ups[i]
	if u == nil {
		return "", fs.ErrNotExist
	}
	p(i, total, u.name)
	if filepath.Dir(u.tmp) != a.main.Dir { // the main folder was changed meanwhile
		return u.name, a.addCopy(ctx, u.name, u.cand)
	}
	if u.cand.Inner != "" {
		return u.name, a.addCopy(ctx, u.name, u.cand)
	}
	return u.name, a.place(ctx, u.name, u.cand, u.tmp)
}

func (a *addJob) addDownload(ctx context.Context, p progress, i, total int, item *intake.Item) (string, error) {
	if item == nil {
		return "", fs.ErrNotExist
	}
	p(i, total, item.Name)
	if !item.Unchanged() {
		return item.Name, fs.ErrNotExist
	}
	cand, err := intake.Inspect(item.Path, item.Name)
	if err != nil {
		return item.Name, err
	}
	return item.Name, a.addCopy(ctx, item.Name, cand)
}

func folderID(dir string) (os.FileInfo, error) {
	fi, err := os.Stat(dir)
	if err == nil {
		os.SameFile(fi, fi) // makes Windows read the file ID now
	}
	return fi, err
}

// sameFolders fails when the disk went away: an empty folder in its place
// must not take the books.
func (a *addJob) sameFolders() error {
	for dir, was := range map[string]os.FileInfo{a.main.Root: a.root, a.main.Dir: a.dir} {
		if now, err := os.Stat(dir); err != nil || !os.SameFile(was, now) {
			return libman.ErrMainOffline
		}
	}
	return nil
}

// addCopy adds a book from a file that must stay where it is.
func (a *addJob) addCopy(ctx context.Context, name string, cand intake.Candidate) error {
	if err := a.sameFolders(); err != nil {
		return err
	}
	f, err := intake.TempFile(a.main.Dir)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // if it was not placed
	_, err = cand.WriteTo(ctxWriter{ctx, f})
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return a.place(ctx, name, cand, f.Name())
}

func (a *addJob) place(ctx context.Context, name string, cand intake.Candidate, tmp string) error {
	ad := a.s.adding
	match, err := ad.copies.Find(ctx, cand)
	if err != nil {
		return err
	}
	if match.Exact {
		a.res.Skipped = append(a.res.Skipped, jsonWhy{name, i18n.T(i18n.KeyWebHave, ad.copyOf(match).Library)})
		return os.Remove(tmp)
	}
	author := ""
	if len(cand.Authors) > 0 {
		author = cand.Authors[0]
	}
	to := intake.Name(intake.Labels{NoAuthor: i18n.T(i18n.KeyPageNoAuthor), Untitled: i18n.T(i18n.KeyWebUntitled)}, author, cand.Title, cand.Stem, cand.Ext)
	if err := libman.CheckMain(filepath.Join(a.main.Dir, path.Dir(to))); err != nil {
		return err
	}
	beforePlace()
	if err := a.sameFolders(); err != nil {
		return err
	}
	rel, err := intake.Place(a.main.Dir, to, tmp)
	if err != nil {
		return err
	}
	rel = path.Join(a.main.Prefix, rel)
	// the file is there: a cancel now must not leave it out of the index
	lib := a.main.Library
	if _, err := scan.AddFiles(context.WithoutCancel(ctx), a.s.d.Store, lib.ID, a.main.Root, a.root, []string{rel}); err != nil {
		return err
	}
	ad.refreshing.Lock()
	f, err := a.s.d.Store.BookFileByPath(lib.ID, rel)
	if err == nil {
		ad.copies.Add(f)
	}
	ad.refreshing.Unlock()
	if err != nil {
		return err
	}
	a.res.Added = append(a.res.Added, jsonAdded{catalog.MakeKey(lib.ID, rel), f.Title, cand.Broken, ad.copyOf(match)})
	return nil
}

// ctxWriter stops a copy when ctx is done.
type ctxWriter struct {
	ctx context.Context
	w   io.Writer
}

func (w ctxWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.w.Write(p)
}
