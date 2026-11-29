package index

import (
	"encoding/json"
	"strings"

	"findbooks/internal/textnorm"
)

type Query struct {
	Text, Author string
	Limit        int
}

type Hit struct {
	WorkID                        int64
	WorkOrd                       int // position of the work in its book
	Title, Author, TreePath       string
	BookID                        int64
	BookTitle, BookYear           string
	IsCollection                  bool
	RelPath, Format               string
	Size, MTime                   int64 // as indexed; Size -1 if the parse failed
	LibraryID                     int64
	LibraryName                   string
	VolumeID, VolumeName, RootRel string
}

// MatchExpr turns free text into an FTS5 expression: every normalized word
// becomes a quoted prefix term; terms are ANDed. Normalization strips quotes
// and operators, so user input can never inject FTS5 syntax.
func MatchExpr(text string) string {
	words := strings.Fields(textnorm.Normalize(text))
	for i, w := range words {
		words[i] = `"` + w + `"*`
	}
	return strings.Join(words, " ")
}

const hitSelect = `
SELECT w.id, w.ord, w.title, w.author, w.tree_path,
       b.id, b.title, b.year, b.is_collection, b.rel_path, b.format, b.size, b.mtime,
       l.id, l.name, l.volume_id, l.volume_name, l.root_rel`

const (
	searchSQL = hitSelect + `
FROM works_fts
JOIN works w ON w.id = works_fts.rowid
JOIN books b ON b.id = w.book_id
JOIN libraries l ON l.id = b.library_id
WHERE works_fts MATCH ?
ORDER BY bm25(works_fts, 10.0, 3.0, 1.0)
LIMIT ?`

	// SearchWhere first finds which works match, then reads only those it keeps.
	matchSQL = `
SELECT w.id, w.book_id
FROM works_fts
JOIN works w ON w.id = works_fts.rowid
WHERE works_fts MATCH ?
ORDER BY bm25(works_fts, 10.0, 3.0, 1.0)`

	hitsByIDSQL = hitSelect + `
FROM json_each(?) j
JOIN works w ON w.id = j.value
JOIN books b ON b.id = w.book_id
JOIN libraries l ON l.id = b.library_id
ORDER BY j.key`
)

// expr returns the FTS5 expression of the query; "" matches nothing.
func (q Query) expr() string {
	expr := MatchExpr(q.Text)
	if a := MatchExpr(q.Author); a != "" {
		col := "author : (" + a + ")"
		if expr == "" {
			return col
		}
		return "(" + expr + ") AND " + col
	}
	return expr
}

func (q Query) limit() int {
	if q.Limit <= 0 {
		return 50
	}
	return q.Limit
}

func (s *Store) Search(q Query) ([]Hit, error) {
	expr := q.expr()
	if expr == "" {
		return nil, nil
	}
	return s.hits(searchSQL, expr, q.limit())
}

// SearchWhere is Search among the books that keep accepts: the limit counts
// only their works.
func (s *Store) SearchWhere(q Query, keep func(bookID int64) bool) ([]Hit, error) {
	expr := q.expr()
	if expr == "" {
		return nil, nil
	}
	rows, err := s.db.Query(matchSQL, expr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for len(ids) < q.limit() && rows.Next() {
		var work, book int64
		if err := rows.Scan(&work, &book); err != nil {
			return nil, err
		}
		if keep(book) {
			ids = append(ids, work)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // the only connection is needed below
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	return s.hits(hitsByIDSQL, string(list))
}

func (s *Store) hits(query string, args ...any) ([]Hit, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.WorkID, &h.WorkOrd, &h.Title, &h.Author, &h.TreePath,
			&h.BookID, &h.BookTitle, &h.BookYear, &h.IsCollection, &h.RelPath, &h.Format, &h.Size, &h.MTime,
			&h.LibraryID, &h.LibraryName, &h.VolumeID, &h.VolumeName, &h.RootRel); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// BookWorks returns the titles of a book's works in book order.
func (s *Store) BookWorks(bookID int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT title FROM works WHERE book_id = ? ORDER BY ord`, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) TotalWorks() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM works`).Scan(&n)
	return n, err
}
