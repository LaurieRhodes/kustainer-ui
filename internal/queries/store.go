// Package queries provides saved query persistence.
package queries

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// SavedQuery represents a named, persisted query.
type SavedQuery struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	Query          string    `json:"query"`
	Database       string    `json:"database,omitempty"`
	ConnectionID   string    `json:"connection_id,omitempty"`
	ConnectionName string    `json:"connection_name,omitempty"`
	Folder         string    `json:"folder,omitempty"`
	Tags           []string  `json:"tags,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Store manages saved query persistence.
type Store struct {
	mu       sync.RWMutex
	queries  []SavedQuery
	filePath string
}

// NewStore creates a query store, loading existing queries from disk.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}

	s := &Store{
		filePath: filepath.Join(dataDir, "queries.json"),
	}
	s.load()
	return s, nil
}

// Create adds a new saved query. Returns the created query with ID.
func (s *Store) Create(q SavedQuery) SavedQuery {
	s.mu.Lock()
	defer s.mu.Unlock()

	q.ID = fmt.Sprintf("q_%d", time.Now().UnixNano())
	q.CreatedAt = time.Now()
	q.UpdatedAt = time.Now()

	s.queries = append(s.queries, q)
	s.save()
	return q
}

// Update modifies an existing saved query.
func (s *Store) Update(id string, q SavedQuery) (SavedQuery, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.queries {
		if existing.ID == id {
			q.ID = id
			q.CreatedAt = existing.CreatedAt
			q.UpdatedAt = time.Now()
			s.queries[i] = q
			s.save()
			return q, true
		}
	}
	return q, false
}

// Delete removes a saved query by ID.
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, q := range s.queries {
		if q.ID == id {
			s.queries = append(s.queries[:i], s.queries[i+1:]...)
			s.save()
			return true
		}
	}
	return false
}

// List returns all queries, optionally filtered by folder.
func (s *Store) List(folder string) []SavedQuery {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if folder == "" {
		result := make([]SavedQuery, len(s.queries))
		copy(result, s.queries)
		return result
	}

	var result []SavedQuery
	for _, q := range s.queries {
		if q.Folder == folder {
			result = append(result, q)
		}
	}
	return result
}

// Folders returns a list of distinct folder names.
func (s *Store) Folders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	seen := make(map[string]bool)
	for _, q := range s.queries {
		if q.Folder != "" {
			seen[q.Folder] = true
		}
	}

	var folders []string
	for f := range seen {
		folders = append(folders, f)
	}
	return folders
}

// Get returns a single query by ID.
func (s *Store) Get(id string) (SavedQuery, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, q := range s.queries {
		if q.ID == id {
			return q, true
		}
	}
	return SavedQuery{}, false
}

func (s *Store) load() {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	json.Unmarshal(data, &s.queries)
}

func (s *Store) save() {
	data, err := json.MarshalIndent(s.queries, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(s.filePath, data, 0600)
}
