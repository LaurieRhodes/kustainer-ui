// Package detections provides detection rule persistence and testing.
package detections

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DetectionRule represents a KQL detection/analytics rule.
type DetectionRule struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Description     string          `json:"description,omitempty"`
	Query           string          `json:"query"`
	Database        string          `json:"database,omitempty"`
	Severity        string          `json:"severity,omitempty"`
	MitreTactics    []string        `json:"mitre_tactics,omitempty"`
	MitreTechniques []string        `json:"mitre_techniques,omitempty"`
	TestCases       []DetectionTest `json:"test_cases,omitempty"`
	Folder          string          `json:"folder,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`

	// Deployment spec (imported from Sentinel or manually configured)
	QueryFrequency      string            `json:"query_frequency,omitempty"`  // ISO 8601 duration, e.g. "PT5H"
	QueryPeriod         string            `json:"query_period,omitempty"`     // ISO 8601 duration, e.g. "P2DT1H30M"
	TriggerOperator     string            `json:"trigger_operator,omitempty"` // "GreaterThan", "LessThan", "Equal", "NotEqual"
	TriggerThreshold    int               `json:"trigger_threshold"`
	EventGrouping       string            `json:"event_grouping,omitempty"` // "SingleAlert" or "AlertPerResult"
	EntityMappings      []EntityMapping   `json:"entity_mappings,omitempty"`
	CustomDetails       map[string]string `json:"custom_details,omitempty"`
	SuppressionEnabled  bool              `json:"suppression_enabled,omitempty"`
	SuppressionDuration string            `json:"suppression_duration,omitempty"` // ISO 8601

	// Lineage / source tracking
	Source         string     `json:"source,omitempty"`           // "manual", "sentinel-import"
	SentinelRuleID string     `json:"sentinel_rule_id,omitempty"` // Original Sentinel rule GUID
	TemplateID     string     `json:"template_id,omitempty"`      // Content Hub template ID
	ConnectionID   string     `json:"connection_id,omitempty"`    // Which connection this was imported from
	ConnectionName string     `json:"connection_name,omitempty"`  // Friendly name for display
	ImportedAt     *time.Time `json:"imported_at,omitempty"`
	RemoteEnabled  bool       `json:"remote_enabled,omitempty"`  // Was it enabled in Sentinel?
	RemoteModified string     `json:"remote_modified,omitempty"` // Last modified in Sentinel (ISO string)
}

// EntityMapping maps query columns to Sentinel entity types.
type EntityMapping struct {
	EntityType    string         `json:"entity_type"` // "Account", "Host", "IP", "URL", etc.
	FieldMappings []FieldMapping `json:"field_mappings"`
}

// FieldMapping maps a query column to an entity field.
type FieldMapping struct {
	Identifier string `json:"identifier"`  // Entity field, e.g. "FullName", "Address"
	ColumnName string `json:"column_name"` // KQL column name
}

// DetectionTest represents a test case for a detection rule.
type DetectionTest struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Description     string            `json:"description,omitempty"`
	SetupQuery      string            `json:"setup_query,omitempty"`
	ExpectedRows    int               `json:"expected_rows"`
	ExpectedColumns map[string]string `json:"expected_columns,omitempty"`
	Status          string            `json:"status"`
	LastResult      string            `json:"last_result,omitempty"`
	LastRunAt       *time.Time        `json:"last_run_at,omitempty"`
}

// Store manages detection rule persistence.
type Store struct {
	mu       sync.RWMutex
	rules    []DetectionRule
	filePath string
}

// NewStore creates a detection store, loading existing rules from disk.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}

	s := &Store{
		filePath: filepath.Join(dataDir, "detections.json"),
	}
	s.load()
	return s, nil
}

func (s *Store) Create(r DetectionRule) DetectionRule {
	s.mu.Lock()
	defer s.mu.Unlock()

	r.ID = fmt.Sprintf("det_%d", time.Now().UnixNano())
	r.CreatedAt = time.Now()
	r.UpdatedAt = time.Now()
	for i := range r.TestCases {
		if r.TestCases[i].ID == "" {
			r.TestCases[i].ID = fmt.Sprintf("tc_%d_%d", time.Now().UnixNano(), i)
		}
		if r.TestCases[i].Status == "" {
			r.TestCases[i].Status = "untested"
		}
	}

	s.rules = append(s.rules, r)
	s.save()
	return r
}

func (s *Store) Update(id string, r DetectionRule) (DetectionRule, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.rules {
		if existing.ID == id {
			r.ID = id
			r.CreatedAt = existing.CreatedAt
			r.UpdatedAt = time.Now()
			s.rules[i] = r
			s.save()
			return r, true
		}
	}
	return r, false
}

func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, r := range s.rules {
		if r.ID == id {
			s.rules = append(s.rules[:i], s.rules[i+1:]...)
			s.save()
			return true
		}
	}
	return false
}

func (s *Store) List() []DetectionRule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]DetectionRule, len(s.rules))
	copy(result, s.rules)
	return result
}

func (s *Store) Get(id string) (DetectionRule, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.rules {
		if r.ID == id {
			return r, true
		}
	}
	return DetectionRule{}, false
}

// UpdateTestStatus updates the status and result of a specific test case.
func (s *Store) UpdateTestStatus(ruleID, testID, status, result string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, rule := range s.rules {
		if rule.ID == ruleID {
			for j, tc := range rule.TestCases {
				if tc.ID == testID {
					now := time.Now()
					s.rules[i].TestCases[j].Status = status
					s.rules[i].TestCases[j].LastResult = result
					s.rules[i].TestCases[j].LastRunAt = &now
				}
			}
			s.save()
			return
		}
	}
}

// ImportedSentinelRuleIDs returns the set of Sentinel rule GUIDs already imported.
func (s *Store) ImportedSentinelRuleIDs() map[string]bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make(map[string]bool)
	for _, r := range s.rules {
		if r.SentinelRuleID != "" {
			ids[r.SentinelRuleID] = true
		}
	}
	return ids
}

// BulkImport adds multiple detection rules at once. Returns the number imported.
func (s *Store) BulkImport(rules []DetectionRule) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	for _, r := range rules {
		// Ensure unique IDs
		if r.ID == "" {
			r.ID = fmt.Sprintf("det_%d_%d", time.Now().UnixNano(), count)
		}
		if r.CreatedAt.IsZero() {
			r.CreatedAt = time.Now()
		}
		if r.UpdatedAt.IsZero() {
			r.UpdatedAt = time.Now()
		}
		s.rules = append(s.rules, r)
		count++
	}

	if count > 0 {
		s.save()
	}
	return count
}

func (s *Store) load() {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	json.Unmarshal(data, &s.rules)
}

func (s *Store) save() {
	data, err := json.MarshalIndent(s.rules, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(s.filePath, data, 0600)
}
