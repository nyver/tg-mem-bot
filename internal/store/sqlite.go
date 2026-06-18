package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type SQLite struct {
	db *sql.DB
}

func OpenSQLite(ctx context.Context, path string) (*SQLite, error) {
	if path != ":memory:" && filepath.Dir(path) != "." {
		// SQLite creates the DB file, but not parent directories.
		// The container image mounts /data; local paths still benefit from this.
		if err := ensureDir(filepath.Dir(path)); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &SQLite{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLite) migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS posted (
			id TEXT PRIMARY KEY,
			posted_at TIMESTAMP NOT NULL
		);
		CREATE INDEX IF NOT EXISTS posted_posted_at_idx ON posted(posted_at);
	`)
	return err
}

func (s *SQLite) AlreadyPosted(ctx context.Context, id string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM posted WHERE id = ? LIMIT 1`, id).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *SQLite) PostedToday(ctx context.Context, loc *time.Location) (bool, error) {
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UTC()
	end := start.Add(24 * time.Hour)

	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM posted WHERE posted_at >= ? AND posted_at < ? LIMIT 1`, start, end).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *SQLite) MarkPosted(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("posted id is empty")
	}
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO posted(id, posted_at) VALUES(?, ?)`, id, time.Now().UTC())
	return err
}

func (s *SQLite) DeletePostedBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM posted WHERE posted_at < ?`, cutoff.UTC())
	if err != nil {
		return 0, err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return deleted, nil
}

func (s *SQLite) Close() error {
	return s.db.Close()
}
