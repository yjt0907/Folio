package notes

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Note represents a user annotation attached to a file or directory.
type Note struct {
	FileID    string
	LastPath  string
	Content   string
	UpdatedAt time.Time
}

// Bookmark represents a pinned directory in the sidebar.
type Bookmark struct {
	Name      string
	Path      string
	CreatedAt time.Time
}

// RecentDir represents a recently visited directory.
type RecentDir struct {
	Path      string
	VisitedAt time.Time
}

// Store persists notes, bookmarks, and recent directories in SQLite (WAL mode).
type Store struct {
	db *sql.DB
}

// Open opens (and migrates if needed) the SQLite store at dbPath.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, err
	}
	dsn := dbPath + "?_pragma=busy_timeout(3000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`PRAGMA busy_timeout=3000;`,
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA foreign_keys=ON;`,
		`CREATE TABLE IF NOT EXISTS notes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			file_id TEXT UNIQUE NOT NULL,
			last_path TEXT NOT NULL,
			content TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_notes_last_path ON notes(last_path);`,
		`CREATE TABLE IF NOT EXISTS bookmarks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			path TEXT UNIQUE NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS recents (
			path TEXT PRIMARY KEY,
			visited_at INTEGER NOT NULL
		);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// NormalizeKeyPath returns the canonical path lookup key for the current OS.
func NormalizeKeyPath(p string) string {
	clean := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

// GetNote fetches a note by stable fileID first, falling back to normalized path.
func (s *Store) GetNote(fileID, path string) (*Note, error) {
	normPath := NormalizeKeyPath(path)

	if fileID != "" {
		n, err := s.queryNote(`SELECT file_id, last_path, content, updated_at FROM notes WHERE file_id = ?`, fileID)
		if err == nil && n != nil {
			if n.LastPath != normPath && normPath != "" {
				_, _ = s.db.Exec(`UPDATE notes SET last_path = ? WHERE file_id = ?`, normPath, fileID)
				n.LastPath = normPath
			}
			return n, nil
		}
		if err != nil {
			return nil, err
		}
	}

	if normPath != "" {
		n, err := s.queryNote(`SELECT file_id, last_path, content, updated_at FROM notes WHERE last_path = ? ORDER BY updated_at DESC LIMIT 1`, normPath)
		if err != nil {
			return nil, err
		}
		if n != nil {
			if fileID != "" && n.FileID != fileID {
				if _, uerr := s.db.Exec(`UPDATE notes SET file_id = ? WHERE file_id = ?`, fileID, n.FileID); uerr == nil {
					n.FileID = fileID
				}
			}
			return n, nil
		}
	}
	return nil, nil
}

func (s *Store) queryNote(query string, arg any) (*Note, error) {
	var n Note
	var ts int64
	err := s.db.QueryRow(query, arg).Scan(&n.FileID, &n.LastPath, &n.Content, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.UpdatedAt = time.Unix(ts, 0)
	return &n, nil
}

// SetNote saves or updates a note. If content is blank, the note is deleted.
func (s *Store) SetNote(fileID, path, content string) error {
	normPath := NormalizeKeyPath(path)
	key := fileID
	if key == "" {
		key = "path:" + normPath
	}

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		_, err := s.db.Exec(`DELETE FROM notes WHERE file_id = ? OR last_path = ?`, key, normPath)
		return err
	}

	now := time.Now().Unix()
	_, err := s.db.Exec(`
		INSERT INTO notes (file_id, last_path, content, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(file_id) DO UPDATE SET
			last_path = excluded.last_path,
			content = excluded.content,
			updated_at = excluded.updated_at
	`, key, normPath, trimmed, now)
	return err
}

// NotedSets returns maps of fileIDs and normalized paths that currently have notes.
func (s *Store) NotedSets() (map[string]bool, map[string]bool, error) {
	byID := make(map[string]bool)
	byPath := make(map[string]bool)

	rows, err := s.db.Query(`SELECT file_id, last_path FROM notes`)
	if err != nil {
		return byID, byPath, err
	}
	defer rows.Close()

	for rows.Next() {
		var id, lp string
		if err := rows.Scan(&id, &lp); err != nil {
			return byID, byPath, err
		}
		if id != "" {
			byID[id] = true
		}
		if lp != "" {
			byPath[lp] = true
		}
	}
	return byID, byPath, rows.Err()
}

// ListBookmarks returns all pinned directories ordered by sort_order and creation time.
func (s *Store) ListBookmarks() ([]Bookmark, error) {
	rows, err := s.db.Query(`SELECT name, path, created_at FROM bookmarks ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Bookmark
	for rows.Next() {
		var b Bookmark
		var ts int64
		if err := rows.Scan(&b.Name, &b.Path, &ts); err != nil {
			return nil, err
		}
		b.CreatedAt = time.Unix(ts, 0)
		out = append(out, b)
	}
	return out, rows.Err()
}

// ToggleBookmark adds a directory bookmark if absent, or removes it if present.
// Returns true if added, false if removed.
func (s *Store) ToggleBookmark(path string) (bool, error) {
	clean := filepath.Clean(path)
	var exists int
	var err error
	if runtime.GOOS == "windows" {
		err = s.db.QueryRow(`SELECT COUNT(1) FROM bookmarks WHERE lower(path) = lower(?)`, clean).Scan(&exists)
	} else {
		err = s.db.QueryRow(`SELECT COUNT(1) FROM bookmarks WHERE path = ?`, clean).Scan(&exists)
	}
	if err != nil {
		return false, err
	}
	if exists > 0 {
		if runtime.GOOS == "windows" {
			_, err = s.db.Exec(`DELETE FROM bookmarks WHERE lower(path) = lower(?)`, clean)
		} else {
			_, err = s.db.Exec(`DELETE FROM bookmarks WHERE path = ?`, clean)
		}
		return false, err
	}

	name := filepath.Base(clean)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = clean
	}
	_, err = s.db.Exec(
		`INSERT INTO bookmarks (name, path, created_at) VALUES (?, ?, ?)`,
		name, clean, time.Now().Unix(),
	)
	return err == nil, err
}

// RemoveBookmark removes a bookmark by path.
func (s *Store) RemoveBookmark(path string) error {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		_, err := s.db.Exec(`DELETE FROM bookmarks WHERE lower(path) = lower(?)`, clean)
		return err
	}
	_, err := s.db.Exec(`DELETE FROM bookmarks WHERE path = ?`, clean)
	return err
}

// TouchRecent records a visited directory and trims history to the latest 15 entries.
func (s *Store) TouchRecent(path string) error {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		_, _ = s.db.Exec(`DELETE FROM recents WHERE lower(path) = lower(?) AND path <> ?`, clean, clean)
	}
	now := time.Now().Unix()
	_, err := s.db.Exec(`
		INSERT INTO recents (path, visited_at) VALUES (?, ?)
		ON CONFLICT(path) DO UPDATE SET visited_at = excluded.visited_at
	`, clean, now)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		DELETE FROM recents WHERE path NOT IN (
			SELECT path FROM recents ORDER BY visited_at DESC LIMIT 15
		)
	`)
	return err
}

// ListRecents returns recently visited directories ordered newest first.
func (s *Store) ListRecents(limit int) ([]RecentDir, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT path, visited_at FROM recents ORDER BY visited_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RecentDir
	for rows.Next() {
		var r RecentDir
		var ts int64
		if err := rows.Scan(&r.Path, &ts); err != nil {
			return nil, err
		}
		r.VisitedAt = time.Unix(ts, 0)
		out = append(out, r)
	}
	return out, rows.Err()
}
