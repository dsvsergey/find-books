package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// schemaV1 is the schema of the first release, as it was in schema.go.
const schemaV1 = `
CREATE TABLE IF NOT EXISTS libraries (
	id           INTEGER PRIMARY KEY,
	name         TEXT NOT NULL UNIQUE,
	volume_id    TEXT NOT NULL,
	volume_name  TEXT NOT NULL,
	root_rel     TEXT NOT NULL,
	last_scan_at INTEGER NOT NULL DEFAULT 0,
	extract_version INTEGER NOT NULL DEFAULT 0,
	UNIQUE (volume_id, root_rel)
);
CREATE TABLE IF NOT EXISTS books (
	id            INTEGER PRIMARY KEY,
	library_id    INTEGER NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
	rel_path      TEXT NOT NULL,
	format        TEXT NOT NULL,
	size          INTEGER NOT NULL,
	mtime         INTEGER NOT NULL,
	title         TEXT NOT NULL,
	authors       TEXT NOT NULL,
	year          TEXT NOT NULL,
	is_collection INTEGER NOT NULL,
	UNIQUE (library_id, rel_path)
);
CREATE TABLE IF NOT EXISTS works (
	id        INTEGER PRIMARY KEY,
	book_id   INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
	ord       INTEGER NOT NULL,
	title     TEXT NOT NULL,
	author    TEXT NOT NULL,
	tree_path TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS works_book ON works(book_id);
CREATE VIRTUAL TABLE IF NOT EXISTS works_fts USING fts5(
	title, author, book_title,
	tokenize = 'unicode61 remove_diacritics 0',
	prefix = '2 3'
);
CREATE TRIGGER IF NOT EXISTS works_fts_delete AFTER DELETE ON works BEGIN
	DELETE FROM works_fts WHERE rowid = old.id;
END;
`

// makeV1 creates a version 1 index with two works in one book and returns its path.
func makeV1(t *testing.T) string { return makeV1Mode(t, false) }

// makeV1Mode builds the v1 index; wal=true leaves it in WAL journal mode.
func makeV1Mode(t *testing.T, wal bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "index.db")
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		schemaV1,
		`INSERT INTO libraries(id, name, volume_id, volume_name, root_rel) VALUES (1, 'A', 'V', 'Disk', 'lib')`,
		`INSERT INTO books(id, library_id, rel_path, format, size, mtime, title, authors, year, is_collection)
			VALUES (7, 1, 'a.fb2', 'fb2', 1, 1, 'Румбы', 'Носов', '1988', 1), (9, 1, 'b.fb2', 'fb2', 1, 1, 'Ёлка', '', '', 0)`,
		`INSERT INTO works(id, book_id, ord, title, author, tree_path) VALUES
			(1, 7, 0, 'ЧУЖИЕ ДЕТИ', 'Пидоренко', 'x'), (2, 9, 0, 'Ёлка', '', 'y')`,
		`INSERT INTO works_fts(rowid, title, author, book_title) VALUES (1, 'чужие дети', 'пидоренко', 'румбы'), (2, 'ёлка', '', 'ёлка')`,
		`PRAGMA user_version = 1`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if wal {
		if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMigrateV1(t *testing.T) {
	path := makeV1(t)
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if v := userVersion(t, st.db); v != 2 {
		t.Fatalf("user_version = %d, want 2", v)
	}
	hits, err := st.Search(Query{Text: "чужие дети", Limit: 10})
	if err != nil || len(hits) != 1 {
		t.Fatalf("search = %v, %v; want 1 hit", hits, err)
	}
	for _, id := range []int64{7, 9} {
		m, err := st.BookMeta(id)
		if err != nil {
			t.Fatal(err)
		}
		if m.HasCover || m.Annotation != "" || m.Series != "" || m.Genres != "" || m.Lang != "" {
			t.Fatalf("book %d meta = %+v, want empty", id, m)
		}
	}
	if m, _ := st.BookMeta(7); m.Title != "Румбы" || m.Authors != "Носов" || m.Year != "1988" {
		t.Fatalf("meta = %+v", m)
	}
}

func schemaDump(t *testing.T, db *sql.DB) (cols map[string]string, names []string) {
	t.Helper()
	cols = map[string]string{}
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		rows.Scan(&n)
		names = append(names, n)
	}
	rows.Close()
	for _, n := range names {
		r, err := db.Query(fmt.Sprintf(`PRAGMA table_info(%q)`, n))
		if err != nil {
			t.Fatal(err)
		}
		var sb strings.Builder
		for r.Next() {
			var cid, notnull, pk int
			var name, typ string
			var dflt sql.NullString
			r.Scan(&cid, &name, &typ, &notnull, &dflt, &pk)
			fmt.Fprintf(&sb, "%d|%s|%s|%d|%v|%d\n", cid, name, typ, notnull, dflt, pk)
		}
		r.Close()
		cols[n] = sb.String()
	}
	return cols, names
}

func TestMigratedSchemaEqualsFresh(t *testing.T) {
	fresh := newStore(t)
	mig, err := Open(makeV1(t))
	if err != nil {
		t.Fatal(err)
	}
	defer mig.Close()
	fc, fn := schemaDump(t, fresh.db)
	mc, mn := schemaDump(t, mig.db)
	if strings.Join(fn, ",") != strings.Join(mn, ",") {
		t.Fatalf("objects differ:\nfresh    %v\nmigrated %v", fn, mn)
	}
	for _, n := range fn {
		if fc[n] != mc[n] {
			t.Errorf("table_info(%s) differs:\nfresh:\n%s\nmigrated:\n%s", n, fc[n], mc[n])
		}
	}
}

func TestMigrateRollsBack(t *testing.T) {
	path := makeV1(t)
	old := migrations
	defer func() { migrations = old }()
	migrations = []func(*sql.Conn) error{func(c *sql.Conn) error {
		if _, err := c.ExecContext(context.Background(), `ALTER TABLE books ADD COLUMN extra TEXT`); err != nil {
			return err
		}
		return errors.New("boom")
	}}
	if st, err := Open(path); err == nil {
		st.Close()
		t.Fatal("expected migration error")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v := userVersion(t, db); v != 1 {
		t.Fatalf("user_version = %d, want 1", v)
	}
	cols, _ := schemaDump(t, db)
	if strings.Contains(cols["books"], "extra") {
		t.Fatal("column survived the rollback")
	}
}

func TestMigrateConcurrentOpen(t *testing.T) {
	for name, path := range map[string]string{
		"v1":     makeV1Mode(t, false),
		"v1-wal": makeV1Mode(t, true),
		"fresh":  filepath.Join(t.TempDir(), "index.db"),
	} {
		t.Run(name, func(t *testing.T) {
			var wg sync.WaitGroup
			errs := make(chan error, 8)
			for i := 0; i < 8; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					st, err := Open(path)
					if err != nil {
						errs <- err
						return
					}
					st.Close()
				}()
			}
			wg.Wait()
			close(errs)
			for err := range errs {
				t.Error(err)
			}
			st, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if v := userVersion(t, st.db); v != 2 {
				t.Fatalf("user_version = %d, want 2", v)
			}
		})
	}
}

func TestOpenRejectsNewerVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	setVersion(t, path, 99)
	st, err := Open(path)
	if err == nil {
		st.Close()
		t.Fatal("expected an error for schema version 99")
	}
	msg := err.Error()
	if !strings.Contains(msg, "оновіть findbooks") || strings.Contains(msg, "видаліть") || !strings.Contains(msg, "99") || !strings.Contains(msg, path) {
		t.Fatalf("err = %q", msg)
	}
}

func TestOpenRejectsNegativeVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	setVersion(t, path, -1)
	st, err := Open(path)
	if err == nil {
		st.Close()
		t.Fatal("expected an error for schema version -1")
	}
	if want := versionError(-1, path); err.Error() != want.Error() {
		t.Fatalf("err = %q, want %q", err, want)
	}
}

// A newer index is rejected even while another process is writing to it.
func TestOpenRejectsNewerVersionWithoutLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.db")
	st, err := Open(path) // a WAL file, as a newer findbooks leaves it
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, q := range []string{`PRAGMA user_version = 99`, `BEGIN IMMEDIATE`} {
		if _, err := st.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	st2, err := Open(path)
	if err == nil {
		st2.Close()
		t.Fatal("expected an error for schema version 99")
	}
	if !strings.Contains(err.Error(), "оновіть findbooks") {
		t.Fatalf("err = %q", err)
	}
}

func TestMigrationsReachSchemaVersion(t *testing.T) {
	if len(migrations) != schemaVersion-1 {
		t.Fatalf("%d migrations for schema version %d", len(migrations), schemaVersion)
	}
}

func setVersion(t *testing.T, path string, v int) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v)); err != nil {
		t.Fatal(err)
	}
}
