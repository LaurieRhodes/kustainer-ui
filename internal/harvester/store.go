package harvester

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Store manages harvest configuration and run history persistence.
type Store struct {
	mu      sync.RWMutex
	configs []HarvestConfig
	runs    []HarvestRun
	dataDir string
}

// NewStore creates a harvest store, loading existing data from disk.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}

	// Ensure schemas directory exists for future blob schema files
	schemasDir := filepath.Join(dataDir, "schemas")
	if err := os.MkdirAll(schemasDir, 0700); err != nil {
		log.Printf("[Store] Warning: could not create schemas dir: %v", err)
	}

	s := &Store{dataDir: dataDir}
	s.loadConfigs()
	s.loadRuns()
	return s, nil
}

// DataDir returns the data directory path.
func (s *Store) DataDir() string {
	return s.dataDir
}

// --- Config CRUD ---

// CreateConfig adds a new harvest configuration.
func (s *Store) CreateConfig(cfg HarvestConfig) HarvestConfig {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg.ID = fmt.Sprintf("hc_%d", time.Now().UnixNano())
	cfg.CreatedAt = time.Now()
	cfg.UpdatedAt = time.Now()

	if cfg.Database == "" {
		cfg.Database = DefaultDatabase
	}

	cfg.populateLegacyFields()

	s.configs = append(s.configs, cfg)
	s.saveConfigs()
	return cfg
}

// UpdateConfig modifies an existing harvest configuration.
func (s *Store) UpdateConfig(id string, cfg HarvestConfig) (HarvestConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.configs {
		if existing.ID == id {
			cfg.ID = id
			cfg.CreatedAt = existing.CreatedAt
			cfg.UpdatedAt = time.Now()
			if cfg.Database == "" {
				cfg.Database = DefaultDatabase
			}
			cfg.populateLegacyFields()
			s.configs[i] = cfg
			s.saveConfigs()
			return cfg, true
		}
	}
	return cfg, false
}

// DeleteConfig removes a harvest configuration by ID.
func (s *Store) DeleteConfig(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, cfg := range s.configs {
		if cfg.ID == id {
			s.configs = append(s.configs[:i], s.configs[i+1:]...)
			s.saveConfigs()
			return true
		}
	}
	return false
}

// GetConfig returns a single harvest config by ID.
func (s *Store) GetConfig(id string) (HarvestConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, cfg := range s.configs {
		if cfg.ID == id {
			return cfg, true
		}
	}
	return HarvestConfig{}, false
}

// ListConfigs returns all harvest configurations.
func (s *Store) ListConfigs() []HarvestConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]HarvestConfig, len(s.configs))
	copy(result, s.configs)
	return result
}

// --- Run History ---

// CreateRun records a new harvest run.
func (s *Store) CreateRun(run HarvestRun) HarvestRun {
	s.mu.Lock()
	defer s.mu.Unlock()

	run.ID = fmt.Sprintf("hr_%d", time.Now().UnixNano())
	s.runs = append(s.runs, run)
	s.saveRuns()
	return run
}

// UpdateRun modifies an existing harvest run (e.g. to record completion).
func (s *Store) UpdateRun(id string, run HarvestRun) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, existing := range s.runs {
		if existing.ID == id {
			run.ID = id
			s.runs[i] = run
			s.saveRuns()
			return true
		}
	}
	return false
}

// GetRun returns a single harvest run by ID.
func (s *Store) GetRun(id string) (HarvestRun, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, run := range s.runs {
		if run.ID == id {
			return run, true
		}
	}
	return HarvestRun{}, false
}

// ListRuns returns runs for a config, most recent first. Limit 0 = all.
func (s *Store) ListRuns(configID string, limit int) []HarvestRun {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []HarvestRun
	for _, run := range s.runs {
		if configID == "" || run.ConfigID == configID {
			result = append(result, run)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].StartedAt.After(result[j].StartedAt)
	})

	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result
}

// LatestRun returns the most recent run for a config, if any.
// If groups are specified, filters to those groups only.
func (s *Store) LatestRun(configID string, groups ...string) (HarvestRun, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var best *HarvestRun
	for i, run := range s.runs {
		if run.ConfigID != configID {
			continue
		}
		if len(groups) > 0 {
			matched := false
			for _, g := range groups {
				if run.Group == g || (g == "" && run.Group == "") {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if best == nil || run.StartedAt.After(best.StartedAt) {
			best = &s.runs[i]
		}
	}

	if best == nil {
		return HarvestRun{}, false
	}
	return *best, true
}

// PruneRuns removes old runs, keeping at most maxKeep per config.
func (s *Store) PruneRuns(maxKeep int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	byConfig := make(map[string][]int)
	for i := range s.runs {
		byConfig[s.runs[i].ConfigID] = append(byConfig[s.runs[i].ConfigID], i)
	}

	removeSet := make(map[int]bool)
	for _, indices := range byConfig {
		sort.Slice(indices, func(a, b int) bool {
			return s.runs[indices[a]].StartedAt.After(s.runs[indices[b]].StartedAt)
		})
		if len(indices) > maxKeep {
			for _, idx := range indices[maxKeep:] {
				removeSet[idx] = true
			}
		}
	}

	if len(removeSet) == 0 {
		return
	}

	var kept []HarvestRun
	for i, run := range s.runs {
		if !removeSet[i] {
			kept = append(kept, run)
		}
	}
	s.runs = kept
	s.saveRuns()
}

// --- Persistence & Migration ---

func (s *Store) loadConfigs() {
	data, err := os.ReadFile(filepath.Join(s.dataDir, "harvest_configs.json"))
	if err != nil {
		return
	}

	// Try loading as new grouped format first
	var configs []HarvestConfig
	if err := json.Unmarshal(data, &configs); err != nil {
		log.Printf("[Store] Failed to parse harvest configs: %v", err)
		return
	}

	// Peek at raw JSON to detect legacy format (has "connection_id" at top level
	// but no "arm" or "graph" group)
	var rawConfigs []json.RawMessage
	json.Unmarshal(data, &rawConfigs)

	migrated := false
	for i, raw := range rawConfigs {
		var peek map[string]json.RawMessage
		if err := json.Unmarshal(raw, &peek); err != nil {
			continue
		}

		_, hasConnID := peek["connection_id"]
		_, hasEnabled := peek["enabled"]
		_, hasARM := peek["arm"]
		_, hasGraph := peek["graph"]

		if (hasConnID || hasEnabled) && !hasARM && !hasGraph {
			var legacy legacyHarvestConfig
			if err := json.Unmarshal(raw, &legacy); err != nil {
				continue
			}
			configs[i] = migrateConfig(legacy)
			migrated = true
			log.Printf("[Store] Migrated legacy harvest config: %s (%s)", legacy.Name, legacy.ID)
		}
	}

	// Populate legacy fields on all configs for engine compatibility
	for i := range configs {
		configs[i].populateLegacyFields()
	}

	s.configs = configs

	if migrated {
		s.saveConfigs()
		log.Printf("[Store] Saved migrated harvest configs to new grouped format")
	}
}

// migrateConfig converts a legacy flat config to the new grouped format.
func migrateConfig(old legacyHarvestConfig) HarvestConfig {
	cfg := HarvestConfig{
		ID:        old.ID,
		Name:      old.Name,
		Database:  old.Database,
		CreatedAt: old.CreatedAt,
		UpdatedAt: old.UpdatedAt,
	}

	var armEnabled []string
	var graphEnabled []string
	for _, stage := range old.Enabled {
		if ARMStages[stage] {
			armEnabled = append(armEnabled, stage)
		} else if GraphStages[stage] {
			graphEnabled = append(graphEnabled, stage)
		}
	}

	if len(armEnabled) > 0 && old.ConnectionID != "" {
		cfg.ARM = &ARMGroupConfig{
			ConnectionID:    old.ConnectionID,
			Enabled:         armEnabled,
			SubscriptionIDs: old.SubscriptionIDs,
		}
	}

	if len(graphEnabled) > 0 && old.GraphConnectionID != "" {
		cfg.Graph = &GraphGroupConfig{
			ConnectionID: old.GraphConnectionID,
			Enabled:      graphEnabled,
		}
	}

	return cfg
}

func (s *Store) saveConfigs() {
	data, _ := json.MarshalIndent(s.configs, "", "  ")
	os.WriteFile(filepath.Join(s.dataDir, "harvest_configs.json"), data, 0600)
}

func (s *Store) loadRuns() {
	data, err := os.ReadFile(filepath.Join(s.dataDir, "harvest_runs.json"))
	if err != nil {
		return
	}
	json.Unmarshal(data, &s.runs)
}

func (s *Store) saveRuns() {
	data, _ := json.MarshalIndent(s.runs, "", "  ")
	os.WriteFile(filepath.Join(s.dataDir, "harvest_runs.json"), data, 0600)
}
