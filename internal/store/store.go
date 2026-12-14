// Package store persists server state in SQLite (WAL mode): enrollment
// tokens, client records, agent accounts, and connection audit events.
package store

import (
	"database/sql"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver
)

// Store wraps the SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the database at path and applies the schema.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS clients (
	id          INTEGER PRIMARY KEY,
	token_hash  BLOB NOT NULL UNIQUE,
	host        TEXT NOT NULL DEFAULT '',
	last_seen   TIMESTAMP
);
CREATE TABLE IF NOT EXISTS agents (
	id       INTEGER PRIMARY KEY,
	name     TEXT NOT NULL UNIQUE,
	secret_hash BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS audit (
	id        INTEGER PRIMARY KEY,
	ts        TIMESTAMP NOT NULL,
	event     TEXT NOT NULL,          -- connect | disconnect | agent_open | session_end
	client_id INTEGER,
	detail    TEXT NOT NULL DEFAULT ''
);`)
	return err
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Audit records one event.
func (s *Store) Audit(event string, clientID int64, detail string) error {
	_, err := s.db.Exec(
		`INSERT INTO audit (ts, event, client_id, detail) VALUES (?, ?, ?, ?)`,
		time.Now().UTC(), event, nullable(clientID), detail)
	return err
}

// RecentAudit returns the last n audit events.
func (s *Store) RecentAudit(n int) ([]AuditEntry, error) {
	rows, err := s.db.Query(
		`SELECT ts, event, COALESCE(client_id, 0), detail FROM audit ORDER BY id DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.TS, &e.Event, &e.ClientID, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AuditEntry is one audit-log row.
type AuditEntry struct {
	TS       time.Time
	Event    string
	ClientID int64
	Detail   string
}

func nullable(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
