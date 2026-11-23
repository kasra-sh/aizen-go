package store

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// SQLite is a durable Store backed by a single database file.
type SQLite struct {
	mu sync.Mutex
	db *sql.DB
}

// OpenSQLite opens or creates a SQLite store at path.
func OpenSQLite(path string) (*SQLite, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &SQLite{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLite) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS sessions (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL,
  workdir TEXT,
  title TEXT,
  parent_id TEXT,
  updated_at TEXT NOT NULL,
  snapshot_json TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_workspace ON sessions(workspace_id);
CREATE TABLE IF NOT EXISTS kv (
  scope TEXT NOT NULL,
  workspace_id TEXT NOT NULL DEFAULT '',
  k TEXT NOT NULL,
  v TEXT NOT NULL,
  PRIMARY KEY (scope, workspace_id, k)
);
`)
	if err != nil {
		return err
	}
	// Fresh cut: drop legacy session-scoped kv if present (column was session_id).
	var col string
	err = s.db.QueryRow(`SELECT name FROM pragma_table_info('kv') WHERE name='session_id'`).Scan(&col)
	if err == nil && col == "session_id" {
		if _, err := s.db.Exec(`DROP TABLE kv`); err != nil {
			return err
		}
		_, err = s.db.Exec(`
CREATE TABLE kv (
  scope TEXT NOT NULL,
  workspace_id TEXT NOT NULL DEFAULT '',
  k TEXT NOT NULL,
  v TEXT NOT NULL,
  PRIMARY KEY (scope, workspace_id, k)
);
`)
		return err
	}
	return nil
}

// Close closes the database.
func (s *SQLite) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

// SaveSession implements Store.
func (s *SQLite) SaveSession(snap Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if snap.UpdatedAt.IsZero() {
		snap.UpdatedAt = time.Now().UTC()
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO sessions (id, workspace_id, workdir, title, parent_id, updated_at, snapshot_json)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  workspace_id=excluded.workspace_id,
  workdir=excluded.workdir,
  title=excluded.title,
  parent_id=excluded.parent_id,
  updated_at=excluded.updated_at,
  snapshot_json=excluded.snapshot_json
`, snap.ID, snap.WorkspaceID, snap.WorkDir, snap.Title, snap.ParentID,
		snap.UpdatedAt.UTC().Format(time.RFC3339Nano), string(raw))
	return err
}

// LoadSession implements Store.
func (s *SQLite) LoadSession(id string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var raw string
	err := s.db.QueryRow(`SELECT snapshot_json FROM sessions WHERE id = ?`, id).Scan(&raw)
	if err == sql.ErrNoRows {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// ListSessions implements Store.
func (s *SQLite) ListSessions(workspaceID string) ([]Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`
SELECT id, workspace_id, workdir, title, parent_id, updated_at
FROM sessions
WHERE workspace_id = ? AND (parent_id IS NULL OR parent_id = '')
ORDER BY updated_at DESC
`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Meta
	for rows.Next() {
		var m Meta
		var updated string
		var parent sql.NullString
		if err := rows.Scan(&m.ID, &m.WorkspaceID, &m.WorkDir, &m.Title, &parent, &updated); err != nil {
			return nil, err
		}
		if parent.Valid {
			m.ParentID = parent.String
		}
		if t, err := time.Parse(time.RFC3339Nano, updated); err == nil {
			m.UpdatedAt = t
		} else if t, err := time.Parse(time.RFC3339, updated); err == nil {
			m.UpdatedAt = t
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetGlobal implements Store.
func (s *SQLite) SetGlobal(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`
INSERT INTO kv (scope, workspace_id, k, v) VALUES ('global', '', ?, ?)
ON CONFLICT(scope, workspace_id, k) DO UPDATE SET v=excluded.v
`, key, value)
	return err
}

// SetWorkspaceKey implements Store.
func (s *SQLite) SetWorkspaceKey(workspaceID, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`
INSERT INTO kv (scope, workspace_id, k, v) VALUES ('workspace', ?, ?, ?)
ON CONFLICT(scope, workspace_id, k) DO UPDATE SET v=excluded.v
`, workspaceID, key, value)
	return err
}

// ResolveKey implements Store.
func (s *SQLite) ResolveKey(workspaceID, key string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if workspaceID != "" {
		var v string
		err := s.db.QueryRow(`SELECT v FROM kv WHERE scope='workspace' AND workspace_id=? AND k=?`, workspaceID, key).Scan(&v)
		if err == nil {
			return v, true, nil
		}
		if err != sql.ErrNoRows {
			return "", false, err
		}
	}
	var v string
	err := s.db.QueryRow(`SELECT v FROM kv WHERE scope='global' AND workspace_id='' AND k=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}
