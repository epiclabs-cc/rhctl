// Package store persists server state in SQLite (WAL mode): enrollment
// tokens, client records, agent accounts, and connection audit events.
package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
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
	user        TEXT NOT NULL DEFAULT '',
	last_seen   TIMESTAMP,
	online      INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS agents (
	id       INTEGER PRIMARY KEY,
	name     TEXT NOT NULL UNIQUE,
	secret_hash BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS audit (
	id        INTEGER PRIMARY KEY,
	ts        TIMESTAMP NOT NULL,
	event     TEXT NOT NULL,          -- connect | disconnect | agent_open | session_end | reject |
-- agent_reject | agent_connect | agent_disconnect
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

// EnrollToken records a fresh enrollment token's hash and returns its id.
func (s *Store) EnrollToken(hash []byte) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO clients (token_hash) VALUES (?)`, hash)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// RevokeToken deletes a token by id; later Hellos with it are refused. An
// already-accepted session keeps running until the client disconnects —
// severing live sessions is the client's prerogative, not the store's.
func (s *Store) RevokeToken(id int64) error {
	_, err := s.db.Exec(`DELETE FROM clients WHERE id = ?`, id)
	return err
}

// LookupToken finds a client record by token hash. ok is false when no
// matching (non-revoked) token exists. LastSeen is zero until the client's
// first successful Hello.
func (s *Store) LookupToken(hash []byte) (client Client, ok bool, err error) {
	row := s.db.QueryRow(`SELECT id, host, user, last_seen FROM clients WHERE token_hash = ?`, hash)
	var lastSeen sql.NullTime
	err = row.Scan(&client.ID, &client.Host, &client.User, &lastSeen)
	if err == sql.ErrNoRows {
		return Client{}, false, nil
	}
	if err != nil {
		return Client{}, false, err
	}
	client.LastSeen = lastSeen.Time
	return client, true, nil
}

// TouchClient records a connected client's identity and last-seen time and
// marks it online.
func (s *Store) TouchClient(id int64, host, user string) error {
	_, err := s.db.Exec(
		`UPDATE clients SET host = ?, user = ?, last_seen = ?, online = 1 WHERE id = ?`,
		host, user, time.Now().UTC(), id)
	return err
}

// ClearPresence marks a client disconnected.
func (s *Store) ClearPresence(id int64) error {
	_, err := s.db.Exec(
		`UPDATE clients SET host = '', user = '', online = 0 WHERE id = ?`, id)
	return err
}

// TouchSeen refreshes a connected client's last-seen time (heartbeat).
func (s *Store) TouchSeen(id int64) error {
	_, err := s.db.Exec(
		`UPDATE clients SET last_seen = ? WHERE id = ?`, time.Now().UTC(), id)
	return err
}

// Client is one enrolled (or connected) host.
type Client struct {
	ID       int64
	Host     string
	User     string
	LastSeen time.Time
}

// RawClientRow is an observed client row used by tests to verify what is
// actually stored (hashed tokens, never plaintext).
type RawClientRow struct {
	ID       int64
	TokenHex string
	Host     string
}

// AllClientsRaw returns raw client rows including the stored token hash as
// hex, for storage-integrity checks.
func (s *Store) AllClientsRaw() ([]RawClientRow, error) {
	rows, err := s.db.Query(`SELECT id, token_hash, host FROM clients`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RawClientRow
	for rows.Next() {
		var r RawClientRow
		var hash []byte
		if err := rows.Scan(&r.ID, &hash, &r.Host); err != nil {
			return nil, err
		}
		r.TokenHex = hex.EncodeToString(hash)
		out = append(out, r)
	}
	return out, rows.Err()
}

// HashHex is the hex SHA-256 of a token, the expected stored form.
func HashHex(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// RawAgentRow is an observed agent row used by tests to verify what is
// actually stored (hashed secrets, never plaintext).
type RawAgentRow struct {
	ID         int64
	Name       string
	SecretHash string
}

// AllAgentsRaw returns raw agent rows including the stored secret hash as
// hex, for storage-integrity checks.
func (s *Store) AllAgentsRaw() ([]RawAgentRow, error) {
	rows, err := s.db.Query(`SELECT id, name, secret_hash FROM agents`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RawAgentRow
	for rows.Next() {
		var r RawAgentRow
		var hash []byte
		if err := rows.Scan(&r.ID, &r.Name, &hash); err != nil {
			return nil, err
		}
		r.SecretHash = hex.EncodeToString(hash)
		out = append(out, r)
	}
	return out, rows.Err()
}

// OnlineClients lists currently-connected clients: enrolled tokens marked
// online (set on Hello, cleared on disconnect).
func (s *Store) OnlineClients() ([]Client, error) {
	rows, err := s.db.Query(
		`SELECT id, host, user, last_seen FROM clients WHERE online = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Client
	for rows.Next() {
		var c Client
		if err := rows.Scan(&c.ID, &c.Host, &c.User, &c.LastSeen); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateAgent adds an agent account. The secret must arrive already
// hashed; plaintext secrets never enter this layer.
func (s *Store) CreateAgent(name string, secretHash []byte) error {
	_, err := s.db.Exec(
		`INSERT INTO agents (name, secret_hash) VALUES (?, ?)`, name, secretHash)
	return err
}

// LookupAgent fetches an agent account by name. ok is false when unknown.
func (s *Store) LookupAgent(name string) (agent Agent, ok bool, err error) {
	row := s.db.QueryRow(`SELECT id, name, secret_hash FROM agents WHERE name = ?`, name)
	err = row.Scan(&agent.ID, &agent.Name, &agent.SecretHash)
	if err == sql.ErrNoRows {
		return Agent{}, false, nil
	}
	if err != nil {
		return Agent{}, false, err
	}
	return agent, true, nil
}

// Agent is one support-agent account.
type Agent struct {
	ID         int64
	Name       string
	SecretHash []byte
}

func nullable(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
