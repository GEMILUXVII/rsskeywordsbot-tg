package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store manages all database operations.
type Store struct {
	db *sql.DB
}

// Source represents a monitored RSS source.
type Source struct {
	ID      int64
	Name    string
	URL     string
	AddedAt time.Time
}

// Keyword represents a user's keyword subscription.
type Keyword struct {
	ID        int64
	UserID    int64
	Keyword   string
	CreatedAt time.Time
}

// New creates a new Store and initializes the database schema.
func New(dbPath string) (*Store, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	// Enable WAL mode for better concurrent performance.
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return nil, fmt.Errorf("enable WAL mode: %w", err)
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	return s, nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS sources (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL DEFAULT '',
		url TEXT UNIQUE NOT NULL,
		added_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS keywords (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		keyword TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(user_id, keyword)
	);

	CREATE TABLE IF NOT EXISTS processed_posts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		source_id INTEGER NOT NULL,
		post_guid TEXT NOT NULL,
		processed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(source_id, post_guid)
	);

	CREATE INDEX IF NOT EXISTS idx_keywords_user_id ON keywords(user_id);
	CREATE INDEX IF NOT EXISTS idx_keywords_keyword ON keywords(keyword);
	CREATE INDEX IF NOT EXISTS idx_processed_posts_lookup ON processed_posts(source_id, post_guid);
	`
	_, err := s.db.Exec(schema)
	return err
}

// --- Source operations ---

// AddSource adds an RSS source to the monitor list.
func (s *Store) AddSource(name, url string) error {
	_, err := s.db.Exec(
		"INSERT OR IGNORE INTO sources (name, url) VALUES (?, ?)",
		name, url,
	)
	return err
}

// RemoveSource removes an RSS source by ID.
func (s *Store) RemoveSource(id int64) error {
	result, err := s.db.Exec("DELETE FROM sources WHERE id = ?", id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("source #%d not found", id)
	}
	// Also clean up processed posts for this source.
	_, _ = s.db.Exec("DELETE FROM processed_posts WHERE source_id = ?", id)
	return nil
}

// RemoveSourceByURL removes an RSS source by URL.
func (s *Store) RemoveSourceByURL(url string) error {
	// Get source ID first for cleanup.
	var id int64
	err := s.db.QueryRow("SELECT id FROM sources WHERE url = ?", url).Scan(&id)
	if err != nil {
		return fmt.Errorf("source not found")
	}
	return s.RemoveSource(id)
}

// ListSources returns all monitored RSS sources.
func (s *Store) ListSources() ([]Source, error) {
	rows, err := s.db.Query("SELECT id, name, url, added_at FROM sources ORDER BY added_at")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sources []Source
	for rows.Next() {
		var src Source
		if err := rows.Scan(&src.ID, &src.Name, &src.URL, &src.AddedAt); err != nil {
			return nil, err
		}
		sources = append(sources, src)
	}
	return sources, rows.Err()
}

// GetSourceByURL returns a source by its URL.
func (s *Store) GetSourceByURL(url string) (*Source, error) {
	var src Source
	err := s.db.QueryRow(
		"SELECT id, name, url, added_at FROM sources WHERE url = ?", url,
	).Scan(&src.ID, &src.Name, &src.URL, &src.AddedAt)
	if err != nil {
		return nil, err
	}
	return &src, nil
}

// --- Keyword operations ---

// AddKeyword adds a keyword subscription for a user.
func (s *Store) AddKeyword(userID int64, keyword string) error {
	_, err := s.db.Exec(
		"INSERT OR IGNORE INTO keywords (user_id, keyword) VALUES (?, ?)",
		userID, keyword,
	)
	return err
}

// RemoveKeyword removes a keyword subscription for a user.
func (s *Store) RemoveKeyword(userID int64, keyword string) error {
	result, err := s.db.Exec(
		"DELETE FROM keywords WHERE user_id = ? AND keyword = ?",
		userID, keyword,
	)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("keyword %q not found for user", keyword)
	}
	return nil
}

// ListKeywords returns all keyword subscriptions for a user.
func (s *Store) ListKeywords(userID int64) ([]Keyword, error) {
	rows, err := s.db.Query(
		"SELECT id, user_id, keyword, created_at FROM keywords WHERE user_id = ? ORDER BY created_at",
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keywords []Keyword
	for rows.Next() {
		var kw Keyword
		if err := rows.Scan(&kw.ID, &kw.UserID, &kw.Keyword, &kw.CreatedAt); err != nil {
			return nil, err
		}
		keywords = append(keywords, kw)
	}
	return keywords, rows.Err()
}

// GetAllKeywords returns all keyword subscriptions.
// Returns map[keyword][]userID.
func (s *Store) GetAllKeywords() (map[string][]int64, error) {
	rows, err := s.db.Query("SELECT user_id, keyword FROM keywords")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string][]int64)
	for rows.Next() {
		var userID int64
		var keyword string
		if err := rows.Scan(&userID, &keyword); err != nil {
			return nil, err
		}
		result[keyword] = append(result[keyword], userID)
	}
	return result, rows.Err()
}

// --- Post dedup operations ---

// IsPostProcessed checks if a post has already been processed.
func (s *Store) IsPostProcessed(sourceID int64, postGUID string) (bool, error) {
	var count int
	err := s.db.QueryRow(
		"SELECT COUNT(*) FROM processed_posts WHERE source_id = ? AND post_guid = ?",
		sourceID, postGUID,
	).Scan(&count)
	return count > 0, err
}

// MarkPostProcessed marks a post as processed.
func (s *Store) MarkPostProcessed(sourceID int64, postGUID string) error {
	_, err := s.db.Exec(
		"INSERT OR IGNORE INTO processed_posts (source_id, post_guid) VALUES (?, ?)",
		sourceID, postGUID,
	)
	return err
}

// CleanOldPosts removes processed posts older than the given duration.
func (s *Store) CleanOldPosts(olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	result, err := s.db.Exec(
		"DELETE FROM processed_posts WHERE processed_at < ?",
		cutoff,
	)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
