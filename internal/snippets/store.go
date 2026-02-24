// Package snippets provides code snippet persistence for reusable KQL queries.
package snippets

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Snippet represents a reusable KQL code snippet scoped to connection types.
type Snippet struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Description     string     `json:"description,omitempty"`
	Query           string     `json:"query"`
	Folder          string     `json:"folder,omitempty"`
	Tags            []string   `json:"tags,omitempty"`
	ConnectionTypes []string   `json:"connection_types,omitempty"` // e.g. ["sentinel","defender"] — empty means all
	Variables       []Variable `json:"variables,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Variable represents a template parameter in a snippet query.
// Variables use {{Name}} syntax in the query text.
type Variable struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Default     string `json:"default,omitempty"`
}

// Store manages snippet persistence.
type Store struct {
	mu       sync.RWMutex
	snippets []Snippet
	filePath string
}

// NewStore creates a snippet store, loading existing snippets from disk.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}

	s := &Store{
		filePath: filepath.Join(dataDir, "snippets.json"),
	}
	s.load()
	return s, nil
}

// Create adds a new snippet. Returns the created snippet with ID.
func (s *Store) Create(sn Snippet) Snippet {
	s.mu.Lock()
	defer s.mu.Unlock()

	sn.ID = fmt.Sprintf("sn_%d", time.Now().UnixNano())
	sn.CreatedAt = time.Now()
	sn.UpdatedAt = time.Now()

	s.snippets = append(s.snippets, sn)
	s.save()
	return sn
}

// Update modifies an existing snippet.
func (s *Store) Update(id string, sn Snippet) (Snippet, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.snippets {
		if existing.ID == id {
			sn.ID = id
			sn.CreatedAt = existing.CreatedAt
			sn.UpdatedAt = time.Now()
			s.snippets[i] = sn
			s.save()
			return sn, true
		}
	}
	return sn, false
}

// Delete removes a snippet by ID.
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, sn := range s.snippets {
		if sn.ID == id {
			s.snippets = append(s.snippets[:i], s.snippets[i+1:]...)
			s.save()
			return true
		}
	}
	return false
}

// List returns all snippets, optionally filtered by connection type and/or folder.
func (s *Store) List(connType, folder string) []Snippet {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []Snippet
	for _, sn := range s.snippets {
		if folder != "" && sn.Folder != folder {
			continue
		}
		if connType != "" && len(sn.ConnectionTypes) > 0 {
			found := false
			for _, ct := range sn.ConnectionTypes {
				if ct == connType {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		result = append(result, sn)
	}
	return result
}

// Get returns a single snippet by ID.
func (s *Store) Get(id string) (Snippet, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, sn := range s.snippets {
		if sn.ID == id {
			return sn, true
		}
	}
	return Snippet{}, false
}

// Folders returns a list of distinct folder names.
func (s *Store) Folders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	seen := make(map[string]bool)
	for _, sn := range s.snippets {
		if sn.Folder != "" {
			seen[sn.Folder] = true
		}
	}

	var folders []string
	for f := range seen {
		folders = append(folders, f)
	}
	sort.Strings(folders)
	return folders
}

// Tags returns a list of distinct tags across all snippets.
func (s *Store) Tags() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	seen := make(map[string]bool)
	for _, sn := range s.snippets {
		for _, t := range sn.Tags {
			seen[strings.TrimSpace(t)] = true
		}
	}

	var tags []string
	for t := range seen {
		if t != "" {
			tags = append(tags, t)
		}
	}
	sort.Strings(tags)
	return tags
}

func (s *Store) load() {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	json.Unmarshal(data, &s.snippets)
}

func (s *Store) save() {
	data, err := json.MarshalIndent(s.snippets, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(s.filePath, data, 0600)
}
