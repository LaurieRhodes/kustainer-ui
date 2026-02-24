// Package history provides query execution history storage.
package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry represents a single query execution record.
type Entry struct {
	ID             string    `json:"id"`
	Query          string    `json:"query"`
	Database       string    `json:"database"`
	ConnectionID   string    `json:"connection_id"`
	ConnectionName string    `json:"connection_name"`
	ExecutedAt     time.Time `json:"executed_at"`
	DurationMs     int64     `json:"duration_ms"`
	RowCount       int       `json:"row_count"`
	Status         string    `json:"status"` // "success" or "error"
	ErrorMessage   string    `json:"error_message,omitempty"`
}

// Store manages query history persistence.
type Store struct {
	mu       sync.RWMutex
	entries  []Entry
	filePath string
	maxSize  int
}

// NewStore creates a history store, loading existing entries from disk.
func NewStore(dataDir string, maxEntries int) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}

	s := &Store{
		filePath: filepath.Join(dataDir, "history.json"),
		maxSize:  maxEntries,
	}

	s.load()
	return s, nil
}

// Add records a new query execution. Thread-safe.
func (s *Store) Add(e Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e.ID = time.Now().Format("20060102150405.000000")
	e.ExecutedAt = time.Now()

	// Prepend (newest first)
	s.entries = append([]Entry{e}, s.entries...)

	// Trim to max size
	if len(s.entries) > s.maxSize {
		s.entries = s.entries[:s.maxSize]
	}

	s.save()
}

// List returns the most recent entries, optionally filtered.
func (s *Store) List(limit int, connectionID, database, status string) []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []Entry
	for _, e := range s.entries {
		if connectionID != "" && e.ConnectionID != connectionID {
			continue
		}
		if database != "" && e.Database != database {
			continue
		}
		if status != "" && e.Status != status {
			continue
		}
		results = append(results, e)
		if limit > 0 && len(results) >= limit {
			break
		}
	}
	return results
}

// Clear removes all history entries.
func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries = nil
	s.save()
}

// Count returns total entries.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.entries)
}

func (s *Store) load() {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return // File doesn't exist yet — that's fine
	}
	json.Unmarshal(data, &s.entries)
}

func (s *Store) save() {
	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(s.filePath, data, 0600)
}
