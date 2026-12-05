package main

import (
    "database/sql"
    "fmt"
    "os"
    "regexp"
    "strconv"
    "strings"
)

// DB wraps *sql.DB and translates SQLite placeholders/syntax when using PostgreSQL.
type DB struct {
    *sql.DB
    isPG bool
}

var qMarkRe = regexp.MustCompile(`\?`)

func (d *DB) rebind(query string) string {
    if !d.isPG {
        return query
    }
    if strings.Contains(query, "INSERT OR IGNORE INTO upvotes") {
        query = strings.Replace(query, "INSERT OR IGNORE INTO upvotes", "INSERT INTO upvotes", 1) + " ON CONFLICT (user_id, report_id) DO NOTHING"
    }
    n := 0
    return qMarkRe.ReplaceAllStringFunc(query, func(_ string) string {
        n++
        return "$" + strconv.Itoa(n)
    })
}

func (d *DB) Exec(query string, args ...any) (sql.Result, error) {
    return d.DB.Exec(d.rebind(query), args...)
}

func (d *DB) Query(query string, args ...any) (*sql.Rows, error) {
    return d.DB.Query(d.rebind(query), args...)
}

func (d *DB) QueryRow(query string, args ...any) *sql.Row {
    return d.DB.QueryRow(d.rebind(query), args...)
}

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    student_id    TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    department    TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'student' CHECK (role IN ('student','admin')),
    created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS reports (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id            INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title              TEXT NOT NULL,
    description        TEXT NOT NULL,
    category           TEXT NOT NULL,
    building           TEXT NOT NULL,
    location           TEXT NOT NULL,
    image_url          TEXT NOT NULL,
    resolved_image_url TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'reported'
                       CHECK (status IN ('reported','verified','in_progress','resolved')),
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS upvotes (
    user_id    INTEGER NOT NULL REFERENCES users(id)   ON DELETE CASCADE,
    report_id  INTEGER NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (user_id, report_id)
);

CREATE INDEX IF NOT EXISTS idx_reports_status   ON reports(status);
CREATE INDEX IF NOT EXISTS idx_reports_building ON reports(building);
CREATE INDEX IF NOT EXISTS idx_upvotes_report   ON upvotes(report_id);
`

const pgSchema = `
CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    student_id    TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    department    TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT 'student' CHECK (role IN ('student','admin')),
    created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS reports (
    id                 BIGSERIAL PRIMARY KEY,
    user_id            BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title              TEXT NOT NULL,
    description        TEXT NOT NULL,
    category           TEXT NOT NULL,
    building           TEXT NOT NULL,
    location           TEXT NOT NULL,
    image_url          TEXT NOT NULL,
    resolved_image_url TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'reported'
                       CHECK (status IN ('reported','verified','in_progress','resolved')),
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS upvotes (
    user_id    BIGINT NOT NULL REFERENCES users(id)   ON DELETE CASCADE,
    report_id  BIGINT NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (user_id, report_id)
);

CREATE INDEX IF NOT EXISTS idx_reports_status   ON reports(status);
CREATE INDEX IF NOT EXISTS idx_reports_building ON reports(building);
CREATE INDEX IF NOT EXISTS idx_upvotes_report   ON upvotes(report_id);
`

// openDB connects to PostgreSQL if DATABASE_URL is set, otherwise falls back to SQLite.
func openDB(path string) (*DB, error) {
    if pgURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); pgURL != "" {
        raw, err := sql.Open("pgx", pgURL)
        if err != nil {
            return nil, err
        }
        if err := raw.Ping(); err != nil {
            return nil, fmt.Errorf("postgres ping: %w", err)
        }
        if _, err := raw.Exec(pgSchema); err != nil {
            return nil, fmt.Errorf("create pg schema: %w", err)
        }
        return &DB{DB: raw, isPG: true}, nil
    }

    raw, err := sql.Open(driverName, path)
    if err != nil {
        return nil, err
    }
    raw.SetMaxOpenConns(1)
    for _, p := range []string{
        "PRAGMA journal_mode = WAL",
        "PRAGMA foreign_keys = ON",
        "PRAGMA busy_timeout = 5000",
    } {
        if _, err := raw.Exec(p); err != nil {
            return nil, fmt.Errorf("%s: %w", p, err)
        }
    }
    if _, err := raw.Exec(sqliteSchema); err != nil {
        return nil, fmt.Errorf("create schema: %w", err)
    }
    return &DB{DB: raw, isPG: false}, nil
}
