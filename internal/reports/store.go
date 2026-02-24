// Package reports provides persistence for saved Security Graph queries.
package reports

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// SavedReport represents a saved Security Graph query that can be re-run.
type SavedReport struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description,omitempty"`
	Category      string          `json:"category,omitempty"`   // "privileged-access", "identity-hygiene", "policy-coverage", "network-exposure"
	Severity      string          `json:"severity,omitempty"`   // "critical", "high", "medium", "low", "info"
	Folder        string          `json:"folder,omitempty"`     // legacy — replaced by category
	Query         json.RawMessage `json:"query"`                // serialized query state
	QueryType     string          `json:"query_type,omitempty"` // "insight" (stored function), "query-builder", "graph"
	IsBuiltin     bool            `json:"is_builtin,omitempty"` // true for system-seeded reports
	LastRunAt     *time.Time      `json:"last_run_at,omitempty"`
	LastCount     int             `json:"last_count,omitempty"`
	PreviousCount int             `json:"previous_count,omitempty"` // count from prior run for trend
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// Store manages report persistence.
type Store struct {
	mu       sync.RWMutex
	reports  []SavedReport
	filePath string
}

// NewStore creates a report store, loading existing reports from disk.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}

	s := &Store{
		filePath: filepath.Join(dataDir, "reports.json"),
	}
	s.load()
	s.seedBuiltins()
	return s, nil
}

// Create adds a new saved report.
func (s *Store) Create(r SavedReport) SavedReport {
	s.mu.Lock()
	defer s.mu.Unlock()

	r.ID = fmt.Sprintf("rpt_%d", time.Now().UnixNano())
	r.CreatedAt = time.Now()
	r.UpdatedAt = time.Now()

	s.reports = append(s.reports, r)
	s.save()
	return r
}

// Get returns a single report by ID.
func (s *Store) Get(id string) (SavedReport, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, r := range s.reports {
		if r.ID == id {
			return r, true
		}
	}
	return SavedReport{}, false
}

// Update modifies an existing report. Built-in reports only allow run stats updates.
func (s *Store) Update(id string, r SavedReport) (SavedReport, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.reports {
		if existing.ID == id {
			if existing.IsBuiltin {
				return existing, false
			}
			r.ID = id
			r.CreatedAt = existing.CreatedAt
			r.UpdatedAt = time.Now()
			if r.LastRunAt == nil {
				r.LastRunAt = existing.LastRunAt
				r.LastCount = existing.LastCount
				r.PreviousCount = existing.PreviousCount
			}
			s.reports[i] = r
			s.save()
			return r, true
		}
	}
	return r, false
}

// Delete removes a report by ID. Built-in reports cannot be deleted.
func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, r := range s.reports {
		if r.ID == id {
			if r.IsBuiltin {
				return false
			}
			s.reports = append(s.reports[:i], s.reports[i+1:]...)
			s.save()
			return true
		}
	}
	return false
}

// List returns all reports, optionally filtered by category.
func (s *Store) List(folder string) []SavedReport {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []SavedReport
	for _, r := range s.reports {
		if folder != "" && r.Folder != folder && r.Category != folder {
			continue
		}
		result = append(result, r)
	}
	return result
}

// Folders returns a list of distinct folder names (legacy compat).
func (s *Store) Folders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	seen := make(map[string]bool)
	for _, r := range s.reports {
		if r.Folder != "" {
			seen[r.Folder] = true
		}
	}

	var folders []string
	for f := range seen {
		folders = append(folders, f)
	}
	sort.Strings(folders)
	return folders
}

// UpdateRunStats records last run time and result count, preserving previous count for trend.
func (s *Store) UpdateRunStats(id string, count int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, r := range s.reports {
		if r.ID == id {
			now := time.Now()
			s.reports[i].PreviousCount = r.LastCount
			s.reports[i].LastRunAt = &now
			s.reports[i].LastCount = count
			s.save()
			return true
		}
	}
	return false
}

// builtinInsight defines a system report backed by a KQL stored function.
type builtinInsight struct {
	ID          string
	Name        string
	Description string
	Category    string
	Severity    string
	Function    string
}

var builtinReports = []builtinInsight{
	{
		ID:          "builtin_uncontrolled_admins",
		Name:        "Uncontrolled Admin Access",
		Description: "Admin RBAC assignments with no enforced MFA or deny — report-only doesn't count",
		Category:    "privileged-access",
		Severity:    "critical",
		Function:    "InsightUncontrolledAdmins()",
	},
	{
		ID:          "builtin_ownership_kill_chains",
		Name:        "Ownership Kill Chains",
		Description: "App owners whose service principals have privileged RBAC — identity persistence risk",
		Category:    "privileged-access",
		Severity:    "high",
		Function:    "InsightOwnershipKillChains()",
	},
	{
		ID:          "builtin_control_gaps",
		Name:        "No Enforced Controls",
		Description: "Identity edges with no enforced Conditional Access policies (report-only only)",
		Category:    "policy-coverage",
		Severity:    "high",
		Function:    "InsightControlGaps()",
	},
	{
		ID:          "builtin_report_only",
		Name:        "Report-Only Policies",
		Description: "Conditional Access policies in audit mode — not yet enforcing access controls",
		Category:    "policy-coverage",
		Severity:    "medium",
		Function:    "InsightReportOnlyControls()",
	},
	{
		ID:          "builtin_stale_credentials",
		Name:        "Credential Hygiene",
		Description: "Credential status across all identities: stale, expired, expiring soon, active",
		Category:    "identity-hygiene",
		Severity:    "medium",
		Function:    "InsightStaleCredentials()",
	},
	{
		ID:          "builtin_exposed_endpoints",
		Name:        "Exposed Endpoints",
		Description: "VMs with public IPs — shows NSG rules, open ports, internet exposure",
		Category:    "network-exposure",
		Severity:    "high",
		Function:    "InsightExposedEndpoints()",
	},
}

// seedBuiltins ensures built-in reports exist, updating definitions if they change.
func (s *Store) seedBuiltins() {
	s.mu.Lock()
	defer s.mu.Unlock()

	changed := false
	existing := make(map[string]int)
	for i, r := range s.reports {
		if r.IsBuiltin {
			existing[r.ID] = i
		}
	}

	for _, b := range builtinReports {
		query, _ := json.Marshal(map[string]string{"fn": b.Function})
		now := time.Now()

		if idx, ok := existing[b.ID]; ok {
			r := &s.reports[idx]
			if r.Name != b.Name || r.Description != b.Description || r.Category != b.Category || r.Severity != b.Severity || string(r.Query) != string(query) {
				r.Name = b.Name
				r.Description = b.Description
				r.Category = b.Category
				r.Severity = b.Severity
				r.Folder = "" // migrate away from folder
				r.Query = query
				r.QueryType = "insight"
				r.UpdatedAt = now
				changed = true
			}
		} else {
			s.reports = append(s.reports, SavedReport{
				ID:          b.ID,
				Name:        b.Name,
				Description: b.Description,
				Category:    b.Category,
				Severity:    b.Severity,
				Query:       query,
				QueryType:   "insight",
				IsBuiltin:   true,
				CreatedAt:   now,
				UpdatedAt:   now,
			})
			changed = true
		}
	}

	if changed {
		s.save()
	}
}

func (s *Store) load() {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	json.Unmarshal(data, &s.reports)
}

func (s *Store) save() {
	data, err := json.MarshalIndent(s.reports, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(s.filePath, data, 0600)
}
