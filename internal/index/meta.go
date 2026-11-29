package index

import (
	"database/sql"
	"errors"
)

var ErrBookNotFound = errors.New("book not found")

type CoverRecord struct {
	MIME          string
	Width, Height int
	Data          []byte
}

// BookMeta is the descriptive data of one book, without its works. Book IDs change
// whenever a book is re-read (its row is replaced), so they must not be kept
// as lasting keys.
type BookMeta struct {
	Title, Authors, Year, Annotation, Series, SeriesNum, Genres, Lang string
	HasCover                                                          bool
}

func (s *Store) BookMeta(bookID int64) (BookMeta, error) {
	var m BookMeta
	err := s.db.QueryRow(`SELECT title, authors, year, annotation, series, series_num, genres, lang,
		EXISTS (SELECT 1 FROM covers c WHERE c.book_id = books.id)
		FROM books WHERE id = ?`, bookID).
		Scan(&m.Title, &m.Authors, &m.Year, &m.Annotation, &m.Series, &m.SeriesNum, &m.Genres, &m.Lang, &m.HasCover)
	if errors.Is(err, sql.ErrNoRows) {
		return BookMeta{}, ErrBookNotFound
	}
	return m, err
}

// Cover returns the stored cover thumbnail; false means the book has none.
func (s *Store) Cover(bookID int64) (CoverRecord, bool, error) {
	var c CoverRecord
	err := s.db.QueryRow(`SELECT mime, width, height, data FROM covers WHERE book_id = ?`, bookID).
		Scan(&c.MIME, &c.Width, &c.Height, &c.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return CoverRecord{}, false, nil
	}
	if err != nil {
		return CoverRecord{}, false, err
	}
	return c, true, nil
}
