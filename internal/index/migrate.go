package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"findbooks/internal/i18n"

	"modernc.org/sqlite"
)

// schemaVersion is stored in PRAGMA user_version.
const schemaVersion = 2

// migrations[i] upgrades an index of version i+1 to i+2. A step only runs
// inside a transaction opened by migrate, which also bumps user_version.
var migrations = []func(*sql.Conn) error{migrate1to2}

func migrate1to2(c *sql.Conn) error {
	for _, col := range []string{"annotation", "series", "series_num", "genres", "lang", "sidecar"} {
		if _, err := c.ExecContext(context.Background(),
			`ALTER TABLE books ADD COLUMN `+col+` TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	_, err := c.ExecContext(context.Background(), `CREATE TABLE covers (
	book_id INTEGER PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
	mime    TEXT NOT NULL,
	width   INTEGER NOT NULL,
	height  INTEGER NOT NULL,
	data    BLOB NOT NULL
)`)
	return err
}

func initSchema(db *sql.DB, path string) error {
	ctx := context.Background()
	conn, err := connectRetry(ctx, db)
	if err != nil {
		return fmt.Errorf("index %s: %w", path, err)
	}
	defer conn.Close()
	// Cheap check without a write lock: an up-to-date index needs nothing, an
	// unsupported one is rejected even while its writer is busy.
	if v, err := readVersion(ctx, conn); err != nil {
		return fmt.Errorf("index %s: %w", path, err)
	} else if v == schemaVersion {
		return nil
	} else if err := checkVersion(v, path); err != nil {
		return err
	}
	for {
		done, err := migrateStep(ctx, conn, path)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

// checkVersion rejects versions that no migration starts from.
func checkVersion(v int, path string) error {
	switch {
	case v > schemaVersion:
		return i18n.Errorf(nil, i18n.KeySchemaNewer, v, path)
	case v < 0:
		return versionError(v, path)
	}
	return nil
}

func readVersion(ctx context.Context, conn *sql.Conn) (int, error) {
	var v int
	err := conn.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v)
	return v, err
}

// migrateStep performs one step (creating the schema or one upgrade) in its
// own write transaction. The version is re-read under the lock because
// another process may have migrated the index in the meantime.
func migrateStep(ctx context.Context, conn *sql.Conn, path string) (done bool, err error) {
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return false, fmt.Errorf("index %s: %w", path, err)
	}
	committed := false
	defer func() {
		if !committed {
			conn.ExecContext(ctx, `ROLLBACK`)
		}
	}()
	fail := func(err error) (bool, error) { return false, fmt.Errorf("index %s: %w", path, err) }

	v, err := readVersion(ctx, conn)
	if err != nil {
		return fail(err)
	}
	if err := checkVersion(v, path); err != nil {
		return false, err
	}
	switch v {
	case schemaVersion:
		return true, nil // someone else finished; the deferred rollback ends the empty tx
	case 0:
		// user_version 0 is a fresh file — unless it already has tables,
		// i.e. it was made by a findbooks that did not set the version.
		var n int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE name = 'libraries'`).Scan(&n); err != nil {
			return fail(err)
		}
		if n > 0 {
			return false, versionError(v, path)
		}
		if _, err := conn.ExecContext(ctx, schema); err != nil {
			return fail(err)
		}
		v = schemaVersion
	default:
		if err := migrations[v-1](conn); err != nil {
			return fail(err)
		}
		v++
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, v)); err != nil {
		return fail(err)
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return fail(err)
	}
	committed = true
	return v == schemaVersion, nil
}

const (
	sqliteBusy     = 5 // SQLITE_BUSY primary result code
	connectTimeout = 10 * time.Second
)

// connectRetry opens the first connection. Its per-connection pragmas
// (notably the switch to WAL) can fail with SQLITE_BUSY without consulting
// the busy handler when several processes open a fresh index at once, so
// BUSY is retried for a bounded time; any other error returns at once.
func connectRetry(ctx context.Context, db *sql.DB) (*sql.Conn, error) {
	deadline := time.Now().Add(connectTimeout)
	for delay := 5 * time.Millisecond; ; delay = min(delay*2, 200*time.Millisecond) {
		conn, err := db.Conn(ctx)
		if err == nil {
			return conn, nil
		}
		var se *sqlite.Error
		if !errors.As(err, &se) || se.Code()&0xff != sqliteBusy || time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(delay)
	}
}
