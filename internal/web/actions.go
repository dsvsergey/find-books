package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"findbooks/internal/catalog"
	"findbooks/internal/i18n"
	"findbooks/internal/index"
	"findbooks/internal/library"
	"findbooks/internal/platform"
)

// action answers a request to run do on an indexed file, named by its key.
func (s *Server) action(do func(path string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Key catalog.Key `json:"key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			replyError(w, http.StatusBadRequest, i18n.T(i18n.KeyWebGone))
			return
		}
		p, ok := s.locate(w, req.Key)
		if !ok {
			return
		}
		switch err := do(p); {
		case errors.Is(err, platform.ErrUnsupported):
			replyError(w, http.StatusNotImplemented, i18n.T(i18n.KeyWebUnsupported))
		case err != nil:
			replyError(w, http.StatusInternalServerError, i18n.T(i18n.KeyWebOpenFailed, filepath.Base(p)))
		default:
			reply(w, http.StatusOK, struct{}{})
		}
	}
}

// locate returns where the indexed file k is, or answers why it cannot be read.
func (s *Server) locate(w http.ResponseWriter, k catalog.Key) (string, bool) {
	lib, rel, ok := k.Split()
	if !ok {
		replyFailure(w, index.ErrBookNotFound)
		return "", false
	}
	if _, err := s.d.Store.BookFileByPath(lib, rel); err != nil {
		replyFailure(w, err)
		return "", false
	}
	l, ok, err := s.libraryByID(lib)
	if err == nil && !ok {
		err = index.ErrBookNotFound
	}
	if err != nil {
		replyFailure(w, err)
		return "", false
	}
	root, online := s.d.Root(l.VolumeID, l.RootRel)
	if !online {
		replyError(w, http.StatusConflict, i18n.T(i18n.KeyDiskOfflineOpen, l.VolumeName))
		return "", false
	}
	p, ok := insideLibrary(root, rel)
	if !ok {
		replyError(w, http.StatusNotFound, i18n.T(i18n.KeyFileNotFound, path.Base(rel)))
	}
	return p, ok
}

func (s *Server) libraryByID(id int64) (index.Library, bool, error) {
	libs, err := s.d.Store.Libraries()
	for _, l := range libs {
		if l.ID == id {
			return l, true, nil
		}
	}
	return index.Library{}, false, err
}

// insideLibrary returns the path of an indexed file if it is a regular file
// under root, reached without links: the scanner never indexes links, so one
// met here replaced the indexed file after the fact.
func insideLibrary(root, rel string) (string, bool) {
	realRoot, err := filepath.EvalSymlinks(root)
	rel = filepath.FromSlash(rel)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	p := library.FilePath(realRoot, filepath.ToSlash(rel))
	for d := filepath.Dir(p); d != realRoot; d = filepath.Dir(d) {
		if fi, err := os.Lstat(d); err != nil || !fi.IsDir() {
			return "", false
		}
	}
	fi, err := os.Lstat(p)
	return p, err == nil && fi.Mode().IsRegular()
}
