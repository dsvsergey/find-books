package web

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"findbooks/internal/catalog"
	"findbooks/internal/i18n"
	"findbooks/internal/index"
	"findbooks/internal/intake"
	"findbooks/internal/platform"
	"findbooks/internal/scan"
	"findbooks/internal/share"
)

const (
	packedLife = 24 * time.Hour // of packed books left for the clipboard
	shareLife  = 10 * time.Minute
	maxEnded   = 16
	noNetwork  = share.State("nonet")
	noListener = share.State("nolisten")
)

// prepareItem is replaced in tests.
var prepareItem = share.Prepare

// shareID is what the page calls a share, so that it can close one it has not
// been answered about.
var shareID = regexp.MustCompile(`^[A-Za-z0-9-]{16,64}$`)

// shared is the one book being given away.
type shared struct {
	id   string
	item *share.Item
	addr netip.Addr

	sh *share.Share // nil without a network; then state tells why
	// without sh:
	state share.State
	timer *time.Timer
}

func (x *shared) close() {
	if x.sh != nil {
		x.sh.Close() // and the item, once nothing reads it
		return
	}
	x.timer.Stop()
	x.item.Close()
}

type sharing struct {
	mu       sync.Mutex
	stopped  bool
	cur      *shared
	prepID   string // being prepared
	cancel   context.CancelFunc
	ended    []string // closed lately
	draining map[*share.Share]bool
}

func newSharing() *sharing { return &sharing{draining: map[*share.Share]bool{}} }

func (g *sharing) dropCurrent() {
	if g.cur == nil {
		return
	}
	g.cur.close()
	if sh := g.cur.sh; sh != nil {
		g.draining[sh] = true
		go func() {
			sh.Wait(time.Hour) // ends by itself much sooner
			g.mu.Lock()
			delete(g.draining, sh)
			g.mu.Unlock()
		}()
	}
	g.cur = nil
}

// begin ends whatever is shared or being prepared and claims the place for id.
func (g *sharing) begin(ctx context.Context, id string) (context.Context, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped || slices.Contains(g.ended, id) {
		return nil, false
	}
	if g.cancel != nil {
		g.cancel()
	}
	g.dropCurrent()
	ctx, g.cancel = context.WithCancel(ctx)
	g.prepID = id
	return ctx, true
}

// publish makes x current unless it was closed or replaced meanwhile.
func (g *sharing) publish(ctx context.Context, x *shared) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if ctx.Err() != nil || g.stopped {
		return false
	}
	g.dropCurrent()
	g.cur = x
	return true
}

func (g *sharing) end(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !slices.Contains(g.ended, id) {
		g.ended = append(g.ended, id)
		g.ended = g.ended[max(0, len(g.ended)-maxEnded):]
	}
	if g.prepID == id && g.cancel != nil {
		g.cancel()
	}
	if g.cur != nil && g.cur.id == id {
		g.dropCurrent()
	}
}

func (g *sharing) find(id string) *shared {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cur != nil && g.cur.id == id {
		return g.cur
	}
	return nil
}

// stop ends everything; downloads in progress get d.
func (g *sharing) stop(d time.Duration) {
	g.mu.Lock()
	g.stopped = true
	if g.cancel != nil {
		g.cancel()
	}
	g.dropCurrent()
	var wg sync.WaitGroup
	for sh := range g.draining {
		wg.Go(func() { sh.Wait(d) })
	}
	g.mu.Unlock()
	wg.Wait()
}

// cleanShared removes packed books of earlier days.
func (s *Server) cleanShared() {
	if s.d.ShareDir == nil {
		return
	}
	if dir, err := s.d.ShareDir(); err == nil {
		share.Clean(dir, packedLife) // what cannot be removed stays until the next time
	}
}

func (s *Server) shareRoute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID      string      `json:"id"`
		Key     catalog.Key `json:"key"`
		Zip     *bool       `json:"zip"`
		Address string      `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !shareID.MatchString(req.ID) {
		replyError(w, http.StatusBadRequest, i18n.T(i18n.KeyWebBadShare))
		return
	}
	addrs := s.d.Addresses()
	if len(addrs) > 0 && req.Address == "" {
		req.Address = addrs[0].String()
	}
	addr, err := netip.ParseAddr(req.Address)
	if req.Address != "" && (err != nil || !slices.Contains(addrs, addr)) {
		replyError(w, http.StatusBadRequest, i18n.T(i18n.KeyWebBadAddress))
		return
	}
	ctx, ok := s.sharing.begin(r.Context(), req.ID)
	if !ok {
		replyError(w, http.StatusConflict, i18n.T(i18n.KeyWebShareClosed))
		return
	}
	p, ok := s.locate(w, req.Key)
	if !ok {
		return
	}
	e, b, err := s.phoneBook(req.Key)
	if err != nil {
		replyFailure(w, err)
		return
	}
	base := filepath.Base(p)
	stem := scan.Stem(base)
	ext := strings.ToLower(base[len(stem):])
	isFB2, inZip := ext == ".fb2", false
	if isFB2 {
		if inZip = s.d.PhoneZip(); req.Zip != nil && *req.Zip != inZip {
			inZip = *req.Zip
			s.d.SetPhoneZip(inZip) // the choice holds for this book even if it cannot be saved
		}
	}
	name := func(ext string) string {
		author := ""
		if len(e.Authors) > 0 {
			author = e.Authors[0]
		}
		return intake.FileName(i18n.T(i18n.KeyWebUntitled), author, e.Title, stem, ext)
	}
	dir, err := s.d.ShareDir()
	var item *share.Item
	if err == nil && inZip {
		item, err = prepareItem(ctx, p, name(".fb2.zip"), name(".fb2"), dir)
	} else if err == nil {
		item, err = prepareItem(ctx, p, name(ext), "", dir)
	}
	switch {
	case err == nil:
	case ctx.Err() != nil:
		replyError(w, http.StatusConflict, i18n.T(i18n.KeyWebShareClosed))
		return
	default:
		code := http.StatusInternalServerError
		if errors.Is(err, fs.ErrNotExist) {
			code = http.StatusNotFound
		}
		replyError(w, code, why(err))
		return
	}
	x := &shared{id: req.ID, item: item, addr: addr, state: noNetwork}
	if len(addrs) > 0 {
		if x.sh, err = share.Start(addr, b, item, share.Options{Life: shareLife}); err != nil {
			x.sh, x.state = nil, noListener
		}
	}
	if x.sh == nil {
		x.timer = time.AfterFunc(shareLife, func() { s.sharing.end(req.ID) })
	}
	if !s.sharing.publish(ctx, x) {
		x.close()
		replyError(w, http.StatusConflict, i18n.T(i18n.KeyWebShareClosed))
		return
	}
	m := map[string]any{
		"id": x.id, "url": "", "name": item.Name, "size": item.Size, "fb2": isFB2, "zip": inZip,
		"address": req.Address, "addresses": append([]netip.Addr{}, addrs...),
	}
	if x.sh != nil {
		m["url"] = x.sh.URL()
	}
	m["state"], m["left"] = s.stateOf(x)
	reply(w, http.StatusOK, m)
}

// phoneBook returns the entry of the file k and what the phone shows of it.
func (s *Server) phoneBook(k catalog.Key) (e catalog.Entry, b share.Book, err error) {
	files, err := s.d.Store.BookFiles()
	if err != nil {
		return e, b, err
	}
	e, ok := catalog.EntryOf(files, k)
	if !ok {
		return e, b, index.ErrBookNotFound
	}
	b.Title, b.Author = e.Title, strings.Join(e.Authors, ", ")
	if e.Cover != nil {
		err = s.withFile(e.Cover.Key, func(f index.BookFile) error {
			c, _, err := s.d.Store.Cover(f.ID)
			b.Cover, b.CoverMIME = c.Data, c.MIME
			return err
		})
	}
	return e, b, err
}

// stateOf returns the state of x and the seconds left.
func (s *Server) stateOf(x *shared) (share.State, int) {
	switch {
	case x == nil:
		return share.Closed, 0
	case x.sh == nil:
		return x.state, 0
	}
	st := x.sh.State()
	if st != share.Closed && !slices.Contains(s.d.Addresses(), x.addr) {
		st = noNetwork
	}
	return st, int((x.sh.Left() + time.Second - 1) / time.Second)
}

func (s *Server) shareState(w http.ResponseWriter, r *http.Request) {
	st, left := s.stateOf(s.sharing.find(r.URL.Query().Get("id")))
	reply(w, http.StatusOK, map[string]any{"state": st, "left": left})
}

func (s *Server) shareQR(w http.ResponseWriter, r *http.Request) {
	x := s.sharing.find(r.URL.Query().Get("id"))
	if x == nil || x.sh == nil {
		replyError(w, http.StatusNotFound, i18n.T(i18n.KeyWebShareClosed))
		return
	}
	code, err := qr.Encode(x.sh.URL(), qr.M)
	if err != nil {
		replyError(w, http.StatusInternalServerError, i18n.T(i18n.KeyWebJobFailed))
		return
	}
	data := code.PNG()
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

// sharedID reads the id of a request, or answers that there is none.
func sharedID(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !shareID.MatchString(req.ID) {
		replyError(w, http.StatusBadRequest, i18n.T(i18n.KeyWebBadShare))
		return "", false
	}
	return req.ID, true
}

func (s *Server) shareCopy(w http.ResponseWriter, r *http.Request) {
	id, ok := sharedID(w, r)
	if !ok {
		return
	}
	x := s.sharing.find(id)
	if st, _ := s.stateOf(x); st == share.Closed {
		replyError(w, http.StatusNotFound, i18n.T(i18n.KeyWebShareClosed))
		return
	}
	s.cleanShared()
	p, err := x.item.CopyPath()
	if err != nil {
		replyError(w, http.StatusNotFound, i18n.T(i18n.KeyWebFileGone))
		return
	}
	switch err := s.d.CopyFile(p); {
	case errors.Is(err, platform.ErrUnsupported):
		replyError(w, http.StatusNotImplemented, i18n.T(i18n.KeyWebUnsupported))
	case err != nil:
		replyError(w, http.StatusInternalServerError, i18n.T(i18n.KeyWebCopyFailed))
	default:
		reply(w, http.StatusOK, struct{}{})
	}
}

func (s *Server) shareClose(w http.ResponseWriter, r *http.Request) {
	id, ok := sharedID(w, r)
	if !ok {
		return
	}
	s.sharing.end(id)
	reply(w, http.StatusOK, struct{}{})
}
