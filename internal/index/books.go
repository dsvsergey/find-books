package index

import (
	"database/sql"
	"fmt"
	"path"
	"strings"

	"findbooks/internal/textnorm"
)

type FileStamp struct {
	BookID, Size, MTime int64
	Sidecar             string
}

type WorkRecord struct{ Title, Author, TreePath string }

type BookRecord struct {
	RelPath, Format      string
	Size, MTime          int64
	Title, Authors, Year string
	IsCollection         bool
	Works                []WorkRecord

	Annotation, Series, SeriesNum, Genres, Lang, Sidecar string
	Cover                                                *CoverRecord
}

// Files returns the stored size/mtime of every book in the library, keyed by rel_path.
func (s *Store) Files(libraryID int64) (map[string]FileStamp, error) {
	rows, err := s.db.Query(`SELECT id, rel_path, size, mtime, sidecar FROM books WHERE library_id = ?`, libraryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]FileStamp{}
	for rows.Next() {
		var rel string
		var f FileStamp
		if err := rows.Scan(&f.BookID, &rel, &f.Size, &f.MTime, &f.Sidecar); err != nil {
			return nil, err
		}
		out[rel] = f
	}
	return out, rows.Err()
}

// WriteBatch deletes the books in del and inserts or replaces the books in
// put, all in one transaction.
func (s *Store) WriteBatch(libraryID int64, put []BookRecord, del []int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range del {
		if _, err := tx.Exec(`DELETE FROM books WHERE id = ?`, id); err != nil {
			return err
		}
	}
	for _, b := range put {
		if err := putBook(tx, libraryID, b); err != nil {
			return fmt.Errorf("%s: %w", b.RelPath, err)
		}
	}
	return tx.Commit()
}

func putBook(tx *sql.Tx, libraryID int64, b BookRecord) error {
	if _, err := tx.Exec(`DELETE FROM books WHERE library_id = ? AND rel_path = ?`, libraryID, b.RelPath); err != nil {
		return err
	}
	res, err := tx.Exec(`INSERT INTO books(library_id, rel_path, format, size, mtime, title, authors, year, is_collection,
			annotation, series, series_num, genres, lang, sidecar)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		libraryID, b.RelPath, b.Format, b.Size, b.MTime, b.Title, b.Authors, b.Year, b.IsCollection,
		b.Annotation, b.Series, b.SeriesNum, b.Genres, b.Lang, b.Sidecar)
	if err != nil {
		return err
	}
	bookID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if c := b.Cover; c != nil {
		if _, err := tx.Exec(`INSERT INTO covers(book_id, mime, width, height, data) VALUES (?, ?, ?, ?, ?)`,
			bookID, c.MIME, c.Width, c.Height, c.Data); err != nil {
			return err
		}
	}
	text := bookText(b)
	for i, w := range b.Works {
		res, err := tx.Exec(`INSERT INTO works(book_id, ord, title, author, tree_path) VALUES (?, ?, ?, ?, ?)`,
			bookID, i, w.Title, w.Author, w.TreePath)
		if err != nil {
			return err
		}
		workID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO works_fts(rowid, title, author, book_title) VALUES (?, ?, ?, ?)`,
			workID, textnorm.Normalize(w.Title), textnorm.Normalize(w.Author), text); err != nil {
			return err
		}
	}
	return nil
}

// bookText is what finds every work of the book: its title and folder and,
// except for FB2, the file name - the metadata of other formats may hide it
// behind a title such as "Unknown".
func bookText(b BookRecord) string {
	text := b.Title
	if b.Format != "fb2" {
		name := path.Base(b.RelPath)
		stem := strings.TrimSuffix(name, path.Ext(name))
		if textnorm.Normalize(stem) != textnorm.Normalize(b.Title) {
			text += " " + stem
		}
	}
	return textnorm.Normalize(text + " " + folderOf(b.RelPath))
}

func folderOf(rel string) string {
	if d := path.Dir(rel); d != "." {
		return d
	}
	return ""
}
