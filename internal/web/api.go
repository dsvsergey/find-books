package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"findbooks/internal/catalog"
	"findbooks/internal/i18n"
	"findbooks/internal/index"
	"findbooks/internal/rank"
)

// maxWorks is how many found works a search answers with.
const maxWorks = 1000

type jsonLibrary struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Volume string `json:"volume"`
	Online bool   `json:"online"`
	Count  int    `json:"count"`
	Stale  bool   `json:"stale"`
}

type jsonCover struct {
	Key catalog.Key `json:"key"`
	Ver string      `json:"ver"`
}

type jsonFile struct {
	Key    catalog.Key `json:"key"`
	Format string      `json:"format"`
	Ver    string      `json:"ver"`
}

type jsonEntry struct {
	Key        catalog.Key `json:"key"`
	Lib        int64       `json:"lib"`
	Ver        string      `json:"ver"`
	Title      string      `json:"title"`
	Authors    []string    `json:"authors"`
	Series     string      `json:"series"`
	Num        string      `json:"num"`
	Year       string      `json:"year"`
	Genres     []string    `json:"genres"`
	Collection bool        `json:"collection"`
	Cover      *jsonCover  `json:"cover"`
	Files      []jsonFile  `json:"files"`
}

type jsonWork struct {
	Title  string `json:"title"`
	Author string `json:"author"`
}

type foundWork struct {
	Ord   int    `json:"ord"`
	Title string `json:"title"`
}

type found struct {
	Key   catalog.Key `json:"key"`
	Works []foundWork `json:"works"`
}

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/list", s.list)
	mux.HandleFunc("GET /api/libraries", s.libraries)
	mux.HandleFunc("GET /api/book", s.book)
	mux.HandleFunc("GET /api/cover", s.cover)
	mux.HandleFunc("GET /api/search", s.search)
	mux.HandleFunc("GET /api/status", s.statusRoute)
	mux.HandleFunc("POST /api/rescan", s.rescanRoute)
	mux.HandleFunc("POST /api/cancel", s.cancelRoute)
	mux.HandleFunc("GET /api/main", s.mainRoute)
	mux.HandleFunc("POST /api/main/choose", s.chooseMain)
	mux.HandleFunc("POST /api/upload", s.uploadRoute)
	mux.HandleFunc("GET /api/downloads", s.downloadsRoute)
	mux.HandleFunc("POST /api/add", s.addRoute)
	mux.HandleFunc("POST /api/share", s.shareRoute)
	mux.HandleFunc("GET /api/share", s.shareState)
	mux.HandleFunc("GET /api/share/qr", s.shareQR)
	mux.HandleFunc("POST /api/share/copy", s.shareCopy)
	mux.HandleFunc("POST /api/share/close", s.shareClose)
	mux.HandleFunc("POST /api/open", s.action(s.d.Open))
	mux.HandleFunc("POST /api/reveal", s.action(s.d.Reveal))
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func replyError(w http.ResponseWriter, code int, text string) {
	reply(w, code, map[string]string{"error": text})
}

// replyFailure answers an index error; its text may hold paths, so it stays here.
func replyFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, index.ErrBookNotFound) {
		replyError(w, http.StatusNotFound, i18n.T(i18n.KeyWebGone))
		return
	}
	replyError(w, http.StatusInternalServerError, i18n.T(i18n.KeyWebIndexFailed))
}

func (s *Server) entries() ([]catalog.Entry, error) {
	files, err := s.d.Store.BookFiles()
	if err != nil {
		return nil, err
	}
	return catalog.Build(files), nil
}

func (s *Server) libraryList(entries []catalog.Entry) ([]jsonLibrary, error) {
	libs, err := s.d.Store.Libraries()
	if err != nil {
		return nil, err
	}
	count := map[int64]int{}
	for _, e := range entries {
		count[e.LibraryID]++
	}
	out := make([]jsonLibrary, 0, len(libs))
	for _, l := range libs {
		_, online := s.d.Root(l.VolumeID, l.RootRel)
		stale, err := s.isStale(l)
		if err != nil {
			return nil, err
		}
		out = append(out, jsonLibrary{l.ID, l.Name, l.VolumeName, online, count[l.ID], stale})
	}
	return out, nil
}

// stamp tells the page whether its list is still what the index holds.
func (s *Server) stamp(entries []catalog.Entry) (string, error) {
	libs, err := s.d.Store.Libraries()
	if err != nil {
		return "", err
	}
	out := catalog.Stamp(entries)
	for _, l := range libs {
		out += fmt.Sprintf("-%d%s", l.ID, l.Name)
	}
	return out, nil
}

func (s *Server) list(w http.ResponseWriter, _ *http.Request) {
	entries, err := s.entries()
	if err != nil {
		replyFailure(w, err)
		return
	}
	libs, err := s.libraryList(entries)
	if err != nil {
		replyFailure(w, err)
		return
	}
	stamp, err := s.stamp(entries)
	if err != nil {
		replyFailure(w, err)
		return
	}
	lang := i18n.Current()
	out := make([]jsonEntry, 0, len(entries))
	for _, e := range entries {
		j := jsonEntry{
			Key: e.Key, Lib: e.LibraryID, Ver: e.Version, Title: e.Title, Authors: append([]string{}, e.Authors...),
			Series: e.Series, Num: e.SeriesNum, Year: e.Year, Genres: make([]string, 0, len(e.Genres)), Collection: e.Collection,
		}
		for _, g := range e.Genres {
			if n := catalog.GenreName(g, lang); !slices.Contains(j.Genres, n) {
				j.Genres = append(j.Genres, n)
			}
		}
		if e.Cover != nil {
			j.Cover = &jsonCover{e.Cover.Key, e.Cover.Version}
		}
		for _, f := range e.Files {
			j.Files = append(j.Files, jsonFile{f.Key, f.Format, f.Version})
		}
		out = append(out, j)
	}
	reply(w, http.StatusOK, map[string]any{"lang": lang, "text": pageText(), "libraries": libs, "entries": out, "stamp": stamp})
}

func (s *Server) libraries(w http.ResponseWriter, _ *http.Request) {
	entries, err := s.entries()
	if err != nil {
		replyFailure(w, err)
		return
	}
	libs, err := s.libraryList(entries)
	if err != nil {
		replyFailure(w, err)
		return
	}
	stamp, err := s.stamp(entries)
	if err != nil {
		replyFailure(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"libraries": libs, "stamp": stamp})
}

// withFile calls fn for the file k names. A running update may replace the
// file's row, and with it the ID, between two queries; then fn is repeated.
func (s *Server) withFile(k catalog.Key, fn func(index.BookFile) error) error {
	lib, rel, ok := k.Split()
	if !ok {
		return index.ErrBookNotFound
	}
	for try := 0; ; try++ {
		f, err := s.d.Store.BookFileByPath(lib, rel)
		if err != nil {
			return err
		}
		err = fn(f)
		if now, e := s.d.Store.BookFileByPath(lib, rel); try == 9 || e == nil && now == f {
			return err
		}
	}
}

func (s *Server) book(w http.ResponseWriter, r *http.Request) {
	files, err := s.d.Store.BookFiles()
	if err != nil {
		replyFailure(w, err)
		return
	}
	e, ok := catalog.EntryOf(files, catalog.Key(r.URL.Query().Get("key")))
	if !ok {
		replyFailure(w, index.ErrBookNotFound)
		return
	}
	annotation, works := "", []jsonWork{}
	if e.AnnotationFrom != "" {
		err = s.withFile(e.AnnotationFrom, func(f index.BookFile) error {
			m, err := s.d.Store.BookMeta(f.ID)
			annotation = m.Annotation
			return err
		})
	}
	if err == nil && e.Collection {
		err = s.withFile(e.Key, func(f index.BookFile) error {
			ws, err := s.d.Store.Works(f.ID)
			works = works[:0]
			for _, wk := range ws {
				works = append(works, jsonWork{wk.Title, wk.Author})
			}
			return err
		})
	}
	if err != nil {
		replyFailure(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"key": e.Key, "ver": e.Version, "annotation": annotation, "works": works})
}

func (s *Server) cover(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var c index.CoverRecord
	var ver string
	err := s.withFile(catalog.Key(q.Get("key")), func(f index.BookFile) error {
		var ok bool
		var err error
		c, ok, err = s.d.Store.Cover(f.ID)
		if err == nil && !ok {
			err = index.ErrBookNotFound
		}
		ver = catalog.Version(f)
		return err
	})
	if err != nil {
		replyFailure(w, err)
		return
	}
	cache := "no-store"
	if q.Get("v") == ver {
		cache = "private, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("Content-Type", c.MIME)
	w.Header().Set("Content-Length", strconv.Itoa(len(c.Data)))
	w.Write(c.Data)
}

// matcher returns the filter that the query's lib, author and series ask for.
func matcher(r *http.Request) (func(catalog.Entry) bool, error) {
	q := r.URL.Query()
	var lib int64
	if q.Get("lib") != "" {
		var err error
		if lib, err = strconv.ParseInt(q.Get("lib"), 10, 64); err != nil {
			return nil, err
		}
	}
	byAuthor, author := q.Has("author"), catalog.Fold(q.Get("author"))
	series := q.Get("series")
	return func(e catalog.Entry) bool {
		return (lib == 0 || e.LibraryID == lib) && (series == "" || e.Series == series) &&
			(!byAuthor || author == "" && len(e.Authors) == 0 ||
				slices.ContainsFunc(e.Authors, func(a string) bool { return catalog.Fold(a) == author }))
	}, nil
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	match, err := matcher(r)
	if err != nil {
		replyError(w, http.StatusBadRequest, i18n.T(i18n.KeyWebIndexFailed))
		return
	}
	text := r.URL.Query().Get("q")
	out := []found{}
	files, err := s.d.Store.BookFiles()
	if err != nil {
		replyFailure(w, err)
		return
	}
	entries := catalog.Build(files)
	stamp, err := s.stamp(entries)
	if err != nil {
		replyFailure(w, err)
		return
	}
	if strings.TrimSpace(text) == "" {
		reply(w, http.StatusOK, map[string]any{"results": out, "stamp": stamp})
		return
	}
	byFile := make(map[catalog.Key]*catalog.Entry, len(files))
	for i := range entries {
		if e := &entries[i]; match(*e) {
			for _, f := range e.Files {
				byFile[f.Key] = e
			}
		}
	}
	books := make(map[int64]bool, len(files))
	for _, f := range files {
		books[f.ID] = byFile[catalog.MakeKey(f.LibraryID, f.RelPath)] != nil
	}
	hits, err := s.d.Store.SearchWhere(index.Query{Text: text, Limit: maxWorks}, func(id int64) bool { return books[id] })
	if err != nil {
		replyFailure(w, err)
		return
	}
	place := map[catalog.Key]int{}
	for _, h := range rank.Hits(text, hits) {
		k := catalog.MakeKey(h.LibraryID, h.RelPath)
		e := byFile[k]
		if e == nil {
			continue // an update gave its book ID to another file
		}
		i, seen := place[e.Key]
		if !seen {
			i = len(out)
			place[e.Key] = i
			out = append(out, found{e.Key, []foundWork{}})
		}
		if e.Collection && k == e.Key {
			out[i].Works = append(out[i].Works, foundWork{h.WorkOrd, h.Title})
		}
	}
	reply(w, http.StatusOK, map[string]any{"results": out, "stamp": stamp})
}
