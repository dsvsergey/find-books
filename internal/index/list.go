package index

import (
	"database/sql"
	"errors"
)

// BookFile is one indexed file without its annotation, cover and works. ID is
// not a lasting key (see BookMeta); LibraryID and RelPath are.
type BookFile struct {
	ID, LibraryID, Size, MTime            int64
	RelPath, Format                       string
	Title, Authors, Year                  string
	Series, SeriesNum, Genres, Sidecar    string
	IsCollection, HasCover, HasAnnotation bool
}

const bookFileSelect = `SELECT id, library_id, size, mtime, rel_path, format, title, authors, year,
	series, series_num, genres, sidecar, is_collection,
	EXISTS (SELECT 1 FROM covers c WHERE c.book_id = books.id), annotation <> ''
FROM books`

func scanBookFile(row interface{ Scan(...any) error }) (f BookFile, err error) {
	err = row.Scan(&f.ID, &f.LibraryID, &f.Size, &f.MTime, &f.RelPath, &f.Format, &f.Title, &f.Authors, &f.Year,
		&f.Series, &f.SeriesNum, &f.Genres, &f.Sidecar, &f.IsCollection, &f.HasCover, &f.HasAnnotation)
	return f, err
}

// BookFiles lists every indexed file, ordered by library and path.
func (s *Store) BookFiles() ([]BookFile, error) {
	rows, err := s.db.Query(bookFileSelect + ` ORDER BY library_id, rel_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BookFile
	for rows.Next() {
		f, err := scanBookFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// BookFileByPath finds a file by its lasting key; ErrBookNotFound if there is none.
func (s *Store) BookFileByPath(libraryID int64, relPath string) (BookFile, error) {
	f, err := scanBookFile(s.db.QueryRow(bookFileSelect+` WHERE library_id = ? AND rel_path = ?`, libraryID, relPath))
	if errors.Is(err, sql.ErrNoRows) {
		return BookFile{}, ErrBookNotFound
	}
	return f, err
}

// Works returns a book's works in book order.
func (s *Store) Works(bookID int64) ([]WorkRecord, error) {
	rows, err := s.db.Query(`SELECT title, author, tree_path FROM works WHERE book_id = ? ORDER BY ord`, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkRecord
	for rows.Next() {
		var w WorkRecord
		if err := rows.Scan(&w.Title, &w.Author, &w.TreePath); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}
