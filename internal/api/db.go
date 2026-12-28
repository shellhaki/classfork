package api

import (
	"database/sql"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS classes (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, code TEXT NOT NULL UNIQUE,
  point TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS teaching (
  token_hash TEXT NOT NULL,
  class_id TEXT NOT NULL REFERENCES classes(id),
  PRIMARY KEY (token_hash, class_id)
);
CREATE TABLE IF NOT EXISTS machines (
  id TEXT PRIMARY KEY,
  class_id TEXT NOT NULL REFERENCES classes(id),
  kind TEXT NOT NULL CHECK (kind IN ('teacher', 'student', 'debug')),
  owner TEXT NOT NULL,
  state TEXT NOT NULL DEFAULT 'waiting',
  stuck_since TEXT, debug_of TEXT, fork_ms INTEGER, problem TEXT,
  vx_machine TEXT NOT NULL DEFAULT '',
  vx_network TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  role TEXT NOT NULL CHECK (role IN ('teacher', 'student')),
  machine_id TEXT NOT NULL DEFAULT '',
  expires_at INTEGER NOT NULL
); CREATE INDEX IF NOT EXISTS by_class ON machines(class_id,kind);`

func OpenDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	for _, column := range []string{"password", "teacher_key", "seen_at", "ending"} {
		var has bool
		err := db.QueryRow("SELECT count(*) FROM pragma_table_info('classes') WHERE name = ?", column).Scan(&has)
		if err == nil && !has {
			_, err = db.Exec("ALTER TABLE classes ADD COLUMN " + column + " TEXT NOT NULL DEFAULT ''")
		}
		if err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
