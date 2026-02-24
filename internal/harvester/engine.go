package harvester

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"kustainer-ui/internal/connections"
	"kustainer-ui/internal/kusto"
)

// Engine orchestrates harvest execution. It is the central entry point for
// running harvests and tracking their progress.
type Engine struct {
	store    *Store
	plugins  *PluginStore
	connMgr  *connections.Manager
	ingester *Ingester

	// Active run tracking
	mu         sync.RWMutex
	activeRuns map[string]*activeRun // configID -> active run
}

type activeRun struct {
	RunID    string
	Cancel   context.CancelFunc
	Progress ProgressInfo
	groupIDs []string                 // Populated by harvestGroups for harvestGroupMembers
	spIDs    []string                 // Populated by harvestServicePrincipals for harvestAppRoleAssignments
	spData   []map[string]interface{} // Populated by harvestServicePrincipals for harvestCredentials
	appData  []map[string]interface{} // Populated by harvestApplications for harvestCredentials
}

// ProgressInfo reports real-time harvest progress to the UI.
type ProgressInfo struct {
	Stage           string  `json:"stage"`            // Current stage name
	StageIndex      int     `json:"stage_index"`      // 0-based stage index
	TotalStages     int     `json:"total_stages"`     // Total stages to run
	RecordsIngested int     `json:"records_ingested"` // Records ingested so far
	Percent         float64 `json:"percent"`          // Approximate completion %
	Message         string  `json:"message"`          // Human-readable status
}

// Store returns the underlying harvest store for config/run access.
func (e *Engine) Store() *Store {
	return e.store
}

// NewEngine creates a harvest engine wired to the store, connection manager,
// and local Kusto client for ingestion.
func NewEngine(store *Store, plugins *PluginStore, connMgr *connections.Manager, kustoClient *kusto.Client) *Engine {
	return &Engine{
		store:      store,
		plugins:    plugins,
		connMgr:    connMgr,
		ingester:   NewIngester(kustoClient),
		activeRuns: make(map[string]*activeRun),
	}
}

// Plugins returns the plugin store for API access.
func (e *Engine) Plugins() *PluginStore {
	return e.plugins
}

// IsRunning returns true if a harvest is currently executing for the given config.
func (e *Engine) IsRunning(configID string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.activeRuns[configID]
	return ok
}

// GetProgress returns the current progress for a running harvest.
func (e *Engine) GetProgress(configID string) (ProgressInfo, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if ar, ok := e.activeRuns[configID]; ok {
		return ar.Progress, true
	}
	return ProgressInfo{}, false
}

// Cancel stops a running harvest.
func (e *Engine) Cancel(configID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ar, ok := e.activeRuns[configID]; ok {
		ar.Cancel()
		delete(e.activeRuns, configID)
		return true
	}
	return false
}

// ─── Group-level execution ───────────────────────────────────────────

// activeRunKey returns the map key for group-specific run tracking.
func activeRunKey(configID, group string) string {
	if group == "" || group == "all" {
		return configID
	}
	return configID + ":" + group
}

// IsGroupRunning checks if a specific group is running for the given config.
func (e *Engine) IsGroupRunning(configID, group string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.activeRuns[activeRunKey(configID, group)]
	return ok
}

// GetGroupProgress returns progress for a specific group run.
func (e *Engine) GetGroupProgress(configID, group string) (ProgressInfo, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if ar, ok := e.activeRuns[activeRunKey(configID, group)]; ok {
		return ar.Progress, true
	}
	return ProgressInfo{}, false
}

// CancelGroup stops a specific group's harvest.
func (e *Engine) CancelGroup(configID, group string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := activeRunKey(configID, group)
	if ar, ok := e.activeRuns[key]; ok {
		ar.Cancel()
		delete(e.activeRuns, key)
		return true
	}
	return false
}

// StartGroupHarvest begins an asynchronous harvest for a specific group.
// Valid groups: "arm", "graph". Returns the run ID.
func (e *Engine) StartGroupHarvest(configID, group string) (string, error) {
	if e.IsGroupRunning(configID, group) {
		return "", fmt.Errorf("%s harvest already running for config %s", group, configID)
	}

	cfg, ok := e.store.GetConfig(configID)
	if !ok {
		return "", fmt.Errorf("harvest config not found: %s", configID)
	}

	if !cfg.HasGroup(group) {
		return "", fmt.Errorf("config %s has no %s group configured", configID, group)
	}

	// Validate connection exists
	switch group {
	case "arm":
		conn, ok := e.connMgr.Get(cfg.ARMConnectionID())
		if !ok {
			return "", fmt.Errorf("ARM connection not found: %s", cfg.ARMConnectionID())
		}
		if conn.Type != connections.ConnResourceGraph {
			return "", fmt.Errorf("ARM connection must be type 'resource-graph' (got %s)", conn.Type)
		}
	case "graph":
		conn, ok := e.connMgr.Get(cfg.GraphConnectionIDValue())
		if !ok {
			return "", fmt.Errorf("Graph connection not found: %s", cfg.GraphConnectionIDValue())
		}
		if conn.Type != connections.ConnMicrosoftGraph {
			return "", fmt.Errorf("Graph connection must be type 'graph' (got %s)", conn.Type)
		}
	default:
		return "", fmt.Errorf("unsupported group: %s", group)
	}

	run := e.store.CreateRun(HarvestRun{
		ConfigID:  configID,
		Group:     group,
		Status:    StatusRunning,
		StartedAt: time.Now(),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	key := activeRunKey(configID, group)

	e.mu.Lock()
	e.activeRuns[key] = &activeRun{
		RunID:  run.ID,
		Cancel: cancel,
		Progress: ProgressInfo{
			Stage:   "Initializing",
			Message: fmt.Sprintf("Preparing %s harvest...", group),
		},
	}
	e.mu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			e.mu.Lock()
			delete(e.activeRuns, key)
			e.mu.Unlock()
		}()

		e.executeGroupHarvest(ctx, cfg, run, group)
	}()

	return run.ID, nil
}

// executeGroupHarvest runs only the stages belonging to a specific group.
func (e *Engine) executeGroupHarvest(ctx context.Context, cfg HarvestConfig, run HarvestRun, group string) {
	startTime := time.Now()
	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	key := activeRunKey(cfg.ID, group)

	// Determine which stages to run for this group
	var groupEnabled map[string]bool
	switch group {
	case "arm":
		groupEnabled = make(map[string]bool)
		if cfg.ARM != nil {
			for _, s := range cfg.ARM.Enabled {
				groupEnabled[s] = true
			}
		}
	case "graph":
		groupEnabled = make(map[string]bool)
		if cfg.Graph != nil {
			for _, s := range cfg.Graph.Enabled {
				groupEnabled[s] = true
			}
		}
	}

	// Build stage list filtered to group
	stages := e.buildStageList()
	var activeStages []int
	for i, s := range stages {
		if groupEnabled[string(s.Type)] {
			activeStages = append(activeStages, i)
		}
	}
	totalStages := len(activeStages)

	// Ensure database and tables
	e.updateGroupProgress(key, ProgressInfo{
		Stage:       "Setup",
		TotalStages: totalStages,
		Message:     "Creating database and tables...",
	})

	if err := e.ingester.EnsureDatabase(dbName); err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("ensure database: %v", err), startTime)
		return
	}
	if err := e.ingester.EnsureTables(dbName, e.plugins); err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("ensure tables: %v", err), startTime)
		return
	}

	// Execute stages
	var stageResults []StageResult
	totalRecords := 0
	stageIdx := 0

	for _, si := range activeStages {
		s := stages[si]

		select {
		case <-ctx.Done():
			e.completeRun(run, StatusCancelled, "cancelled by user", startTime)
			return
		default:
		}

		e.updateGroupProgress(key, ProgressInfo{
			Stage:           s.Label,
			StageIndex:      stageIdx,
			TotalStages:     totalStages,
			RecordsIngested: totalRecords,
			Percent:         float64(stageIdx) / float64(totalStages) * 100,
			Message:         fmt.Sprintf("Harvesting %s...", s.Label),
		})

		stageStart := time.Now()
		count, err := s.Execute(ctx, cfg, run.ID)
		stageDuration := time.Since(stageStart)

		result := StageResult{
			Type:        s.Type,
			RecordCount: count,
			DurationMs:  stageDuration.Milliseconds(),
		}

		if err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			log.Printf("[Harvester] Stage %s failed: %v", s.Label, err)
			run.Statistics.Errors++
		} else {
			result.Status = "completed"
			log.Printf("[Harvester] Stage %s completed: %d records in %v", s.Label, count, stageDuration)
		}

		stageResults = append(stageResults, result)
		totalRecords += count
		stageIdx++
	}

	// Finalize
	run.StageResults = stageResults
	run.Statistics.TotalRecords = totalRecords
	run.Statistics.DurationSeconds = time.Since(startTime).Seconds()
	e.populateStageStats(&run)

	if err := e.ingester.IngestHarvestLog(dbName, run); err != nil {
		log.Printf("[Harvester] Warning: failed to write harvest log: %v", err)
	}

	status := StatusCompleted
	errMsg := ""
	if run.Statistics.Errors > 0 {
		errMsg = fmt.Sprintf("%d stage(s) had errors", run.Statistics.Errors)
	}
	e.completeRun(run, status, errMsg, startTime)

	e.updateGroupProgress(key, ProgressInfo{
		Stage:           "Complete",
		StageIndex:      totalStages,
		TotalStages:     totalStages,
		RecordsIngested: totalRecords,
		Percent:         100,
		Message:         fmt.Sprintf("Harvest complete: %d records", totalRecords),
	})

	log.Printf("[Harvester] %s harvest %s completed: %d records in %.1fs", group, run.ID, totalRecords, run.Statistics.DurationSeconds)
}

// updateGroupProgress updates progress for a group-keyed active run.
func (e *Engine) updateGroupProgress(key string, p ProgressInfo) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ar, ok := e.activeRuns[key]; ok {
		ar.Progress = p
	}
}

// ─── Blob group execution ────────────────────────────────────────────

// StartBlobHarvest begins an asynchronous blob import for a specific container.
// Returns the run ID. The group is stored as "blob:<containerName>".
func (e *Engine) StartBlobHarvest(configID, containerName string) (string, error) {
	group := "blob:" + containerName

	if e.IsGroupRunning(configID, group) {
		return "", fmt.Errorf("blob harvest already running for %s in config %s", containerName, configID)
	}

	cfg, ok := e.store.GetConfig(configID)
	if !ok {
		return "", fmt.Errorf("harvest config not found: %s", configID)
	}

	if cfg.Blob == nil {
		return "", fmt.Errorf("config %s has no blob group configured", configID)
	}

	// Find the container config
	var containerCfg *BlobContainerConfig
	for i := range cfg.Blob.Containers {
		if cfg.Blob.Containers[i].Name == containerName {
			containerCfg = &cfg.Blob.Containers[i]
			break
		}
	}
	if containerCfg == nil {
		return "", fmt.Errorf("container %s not found in config", containerName)
	}

	if !containerCfg.Enabled {
		return "", fmt.Errorf("container %s is not enabled", containerName)
	}

	if containerCfg.SchemaFile == "" {
		return "", fmt.Errorf("container %s has no schema configured", containerName)
	}

	// Validate ARM connection for storage key retrieval
	conn, ok := e.connMgr.Get(cfg.Blob.ConnectionID)
	if !ok {
		return "", fmt.Errorf("blob ARM connection not found: %s", cfg.Blob.ConnectionID)
	}
	if conn.Type != connections.ConnResourceGraph {
		return "", fmt.Errorf("blob connection must be type 'resource-graph' (got %s)", conn.Type)
	}

	run := e.store.CreateRun(HarvestRun{
		ConfigID:  configID,
		Group:     group,
		Status:    StatusRunning,
		StartedAt: time.Now(),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour) // Blob imports can be large
	key := activeRunKey(configID, group)

	e.mu.Lock()
	e.activeRuns[key] = &activeRun{
		RunID:  run.ID,
		Cancel: cancel,
		Progress: ProgressInfo{
			Stage:   "Initializing",
			Message: fmt.Sprintf("Preparing blob import for %s...", containerName),
		},
	}
	e.mu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			e.mu.Lock()
			delete(e.activeRuns, key)
			e.mu.Unlock()
		}()

		e.executeBlobHarvest(ctx, cfg, run, *containerCfg)
	}()

	return run.ID, nil
}

// executeBlobHarvest runs the blob import pipeline for a single container.
func (e *Engine) executeBlobHarvest(ctx context.Context, cfg HarvestConfig, run HarvestRun, containerCfg BlobContainerConfig) {
	startTime := time.Now()
	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}
	key := activeRunKey(cfg.ID, run.Group)

	// Step 1: Load and execute schema
	e.updateGroupProgress(key, ProgressInfo{
		Stage:   "Schema",
		Message: "Loading schema and creating tables...",
	})

	schemaName := containerCfg.SchemaFile
	schema, err := GetSchema(e.store.DataDir(), schemaName)
	if err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("load schema: %v", err), startTime)
		return
	}

	// Ensure database exists
	if err := e.ingester.EnsureDatabase(dbName); err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("ensure database: %v", err), startTime)
		return
	}

	// Execute schema commands (create tables, mappings, functions, update policies)
	schemaContent, err := GetSchemaContent(e.store.DataDir(), schemaName)
	if err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("read schema content: %v", err), startTime)
		return
	}

	if err := ExecuteSchema(e.ingester, dbName, schemaContent); err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("execute schema: %v", err), startTime)
		return
	}

	// Step 2: Get storage account key via ARM API
	e.updateGroupProgress(key, ProgressInfo{
		Stage:   "Authentication",
		Message: "Retrieving storage account key...",
	})

	arm, err := e.getARMClient(cfg.Blob.ConnectionID)
	if err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("create ARM client: %v", err), startTime)
		return
	}

	// We need subscription + resource group to call listKeys.
	conn, _ := e.connMgr.Get(cfg.Blob.ConnectionID)
	subscriptionID := conn.SubscriptionID

	// Find the storage account's resource group
	accounts, err := ListStorageAccounts(arm, subscriptionID)
	if err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("list storage accounts: %v", err), startTime)
		return
	}

	var accountInfo *StorageAccountInfo
	for i, a := range accounts {
		if a.Name == cfg.Blob.StorageAccount {
			accountInfo = &accounts[i]
			break
		}
	}
	if accountInfo == nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("storage account %s not found in subscription", cfg.Blob.StorageAccount), startTime)
		return
	}

	storageKey, err := GetStorageAccountKey(arm, subscriptionID, accountInfo.ResourceGroup, accountInfo.Name)
	if err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("get storage key: %v", err), startTime)
		return
	}

	blobClient := NewBlobClient(cfg.Blob.StorageAccount, storageKey)

	// Step 3: Ingest blobs
	e.updateGroupProgress(key, ProgressInfo{
		Stage:   "Ingesting",
		Message: fmt.Sprintf("Importing %s...", containerCfg.Name),
	})

	totalRecords, err := e.IngestBlobContainer(
		ctx,
		blobClient,
		e.ingester,
		dbName,
		containerCfg,
		schema,
		run.ID,
		func(stats BlobIngestionStats) {
			pct := float64(0)
			if stats.BlobsTotal > 0 {
				pct = float64(stats.BlobsProcessed) / float64(stats.BlobsTotal) * 100
			}
			e.updateGroupProgress(key, ProgressInfo{
				Stage:           "Ingesting",
				StageIndex:      stats.BlobsProcessed,
				TotalStages:     stats.BlobsTotal,
				RecordsIngested: stats.RecordsIngested,
				Percent:         pct,
				Message: fmt.Sprintf("Blob %d/%d — %d records ingested",
					stats.BlobsProcessed, stats.BlobsTotal, stats.RecordsIngested),
			})
		},
	)

	// Finalize
	run.Statistics.TotalRecords = totalRecords
	run.Statistics.DurationSeconds = time.Since(startTime).Seconds()

	status := StatusCompleted
	errMsg := ""
	if err != nil {
		status = StatusFailed
		errMsg = err.Error()
	}

	e.completeRun(run, status, errMsg, startTime)

	e.updateGroupProgress(key, ProgressInfo{
		Stage:           "Complete",
		RecordsIngested: totalRecords,
		Percent:         100,
		Message:         fmt.Sprintf("Import complete: %d records from %s", totalRecords, containerCfg.Name),
	})

	log.Printf("[Harvester] Blob import %s completed: %d records in %.1fs", run.ID, totalRecords, run.Statistics.DurationSeconds)
}

// ─── Original "run all" entry point ──────────────────────────────────

// StartHarvest begins an asynchronous harvest for the given config (all groups).
// Returns the run ID immediately; the harvest runs in the background.
func (e *Engine) StartHarvest(configID string) (string, error) {
	if e.IsRunning(configID) {
		return "", fmt.Errorf("harvest already running for config %s", configID)
	}

	cfg, ok := e.store.GetConfig(configID)
	if !ok {
		return "", fmt.Errorf("harvest config not found: %s", configID)
	}

	// Validate ARM connection if ARM group is configured
	if cfg.HasGroup("arm") {
		conn, ok := e.connMgr.Get(cfg.ARMConnectionID())
		if !ok {
			return "", fmt.Errorf("ARM connection not found: %s", cfg.ARMConnectionID())
		}
		if conn.Type != connections.ConnResourceGraph {
			return "", fmt.Errorf("ARM connection must be type 'resource-graph' (got %s)", conn.Type)
		}
	}

	// Validate Graph connection if Graph group is configured
	if cfg.HasGroup("graph") {
		graphConnID := cfg.GraphConnectionIDValue()
		if graphConnID == "" {
			return "", fmt.Errorf("Graph stages require a Microsoft Graph connection -- add one in the harvest config")
		}
		graphConn, ok := e.connMgr.Get(graphConnID)
		if !ok {
			return "", fmt.Errorf("Graph connection not found: %s", graphConnID)
		}
		if graphConn.Type != connections.ConnMicrosoftGraph {
			return "", fmt.Errorf("Graph connection must be type 'graph' (got %s)", graphConn.Type)
		}
	}

	if !cfg.HasGroup("arm") && !cfg.HasGroup("graph") {
		return "", fmt.Errorf("config has no ARM or Graph stages enabled")
	}

	// Create the run record
	run := e.store.CreateRun(HarvestRun{
		ConfigID:  configID,
		Group:     "all",
		Status:    StatusRunning,
		StartedAt: time.Now(),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)

	e.mu.Lock()
	e.activeRuns[configID] = &activeRun{
		RunID:  run.ID,
		Cancel: cancel,
		Progress: ProgressInfo{
			Stage:   "Initializing",
			Message: "Preparing harvest...",
		},
	}
	e.mu.Unlock()

	// Run harvest in background
	go func() {
		defer cancel()
		defer func() {
			e.mu.Lock()
			delete(e.activeRuns, configID)
			e.mu.Unlock()
		}()

		e.executeHarvest(ctx, cfg, run)
	}()

	return run.ID, nil
}

// executeHarvest runs the full harvest pipeline synchronously.
func (e *Engine) executeHarvest(ctx context.Context, cfg HarvestConfig, run HarvestRun) {
	startTime := time.Now()
	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	// Build the list of enabled stages
	enabledSet := make(map[string]bool)
	for _, t := range cfg.Enabled {
		enabledSet[t] = true
	}

	stages := e.buildStageList()

	// Count enabled stages
	var activeStages []int
	for i, s := range stages {
		if enabledSet[string(s.Type)] {
			activeStages = append(activeStages, i)
		}
	}
	totalStages := len(activeStages)

	// Step 0: Ensure database and tables
	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:       "Setup",
		TotalStages: totalStages,
		Message:     "Creating database and tables...",
	})

	if err := e.ingester.EnsureDatabase(dbName); err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("ensure database: %v", err), startTime)
		return
	}
	if err := e.ingester.EnsureTables(dbName, e.plugins); err != nil {
		e.completeRun(run, StatusFailed, fmt.Sprintf("ensure tables: %v", err), startTime)
		return
	}

	// Execute each enabled stage
	var stageResults []StageResult
	totalRecords := 0
	stageIdx := 0

	for _, si := range activeStages {
		s := stages[si]

		// Check for cancellation
		select {
		case <-ctx.Done():
			e.completeRun(run, StatusCancelled, "cancelled by user", startTime)
			return
		default:
		}

		e.updateProgress(cfg.ID, ProgressInfo{
			Stage:           s.Label,
			StageIndex:      stageIdx,
			TotalStages:     totalStages,
			RecordsIngested: totalRecords,
			Percent:         float64(stageIdx) / float64(totalStages) * 100,
			Message:         fmt.Sprintf("Harvesting %s...", s.Label),
		})

		stageStart := time.Now()
		count, err := s.Execute(ctx, cfg, run.ID)
		stageDuration := time.Since(stageStart)

		result := StageResult{
			Type:        s.Type,
			RecordCount: count,
			DurationMs:  stageDuration.Milliseconds(),
		}

		if err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			log.Printf("[Harvester] Stage %s failed: %v", s.Label, err)
			run.Statistics.Errors++
		} else {
			result.Status = "completed"
			log.Printf("[Harvester] Stage %s completed: %d records in %v", s.Label, count, stageDuration)
		}

		stageResults = append(stageResults, result)
		totalRecords += count
		stageIdx++
	}

	// Finalize
	run.StageResults = stageResults
	run.Statistics.TotalRecords = totalRecords
	run.Statistics.DurationSeconds = time.Since(startTime).Seconds()
	e.populateStageStats(&run)

	// Write harvest log to Kusto
	run.Status = StatusCompleted
	run.CompletedAt = time.Now()
	if run.Statistics.Errors > 0 {
		run.Error = fmt.Sprintf("%d stage(s) had errors", run.Statistics.Errors)
	}

	if err := e.ingester.IngestHarvestLog(dbName, run); err != nil {
		log.Printf("[Harvester] Warning: failed to write harvest log: %v", err)
	}

	e.store.UpdateRun(run.ID, run)

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:           "Complete",
		StageIndex:      totalStages,
		TotalStages:     totalStages,
		RecordsIngested: totalRecords,
		Percent:         100,
		Message:         fmt.Sprintf("Harvest complete: %d records", totalRecords),
	})

	log.Printf("[Harvester] Harvest %s completed: %d records in %.1fs", run.ID, totalRecords, run.Statistics.DurationSeconds)
}

// --- Stage implementations ---

func (e *Engine) harvestResources(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	arm, err := e.getARMClient(cfg.ConnectionID)
	if err != nil {
		return 0, err
	}

	subIDs, err := e.resolveSubscriptions(cfg, arm)
	if err != nil {
		return 0, fmt.Errorf("resolve subscriptions: %w", err)
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	total := 0
	for _, subID := range subIDs {
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}

		// Step 1: Discover API versions for enrichment
		e.updateProgress(cfg.ID, ProgressInfo{
			Stage:           "Subscription Resources",
			RecordsIngested: total,
			Message:         "Discovering API versions...",
		})

		apiVersions, err := arm.DiscoverAPIVersions(subID)
		if err != nil {
			log.Printf("[Harvester] Warning: API version discovery failed for %s, will use lightweight data: %v", subID, err)
			apiVersions = nil // Fall back to lightweight-only
		} else {
			log.Printf("[Harvester] Discovered %d API version mappings for subscription %s", len(apiVersions), subID)
		}

		// Step 2: Lightweight list of all resources
		resources, err := arm.ListSubscriptionResources(subID)
		if err != nil {
			log.Printf("[Harvester] Error listing resources for subscription %s: %v", subID, err)
			continue
		}

		log.Printf("[Harvester] Listed %d resources for subscription %s", len(resources), subID)

		// Step 3: Enrich each resource with full detail (properties, sku, identity, etc.)
		if apiVersions != nil && len(resources) > 0 {
			e.updateProgress(cfg.ID, ProgressInfo{
				Stage:           "Subscription Resources",
				RecordsIngested: total,
				Message:         fmt.Sprintf("Enriching %d resources with full properties...", len(resources)),
			})

			enriched := 0
			failed := 0
			for i, res := range resources {
				select {
				case <-ctx.Done():
					return total, ctx.Err()
				default:
				}

				resID, _ := res["id"].(string)
				if resID == "" {
					continue
				}

				detail, err := arm.EnrichResource(resID, apiVersions)
				if err != nil {
					// Keep the lightweight version — don't lose the resource
					log.Printf("[Harvester] Enrich failed for %s: %v", resID, err)
					failed++
					continue
				}

				// Merge enriched data onto the lightweight record.
				// The detail call returns the full resource body; use it directly
				// but preserve any fields from the list response that might be missing.
				if detail != nil {
					// Carry over list-only fields that might not be in the detail response
					if _, ok := detail["resourceGroup"]; !ok {
						if rg, ok := res["resourceGroup"]; ok {
							detail["resourceGroup"] = rg
						}
					}
					resources[i] = detail
					enriched++
				}

				// Progress update every 50 resources
				if (i+1)%50 == 0 || i == len(resources)-1 {
					e.updateProgress(cfg.ID, ProgressInfo{
						Stage:           "Subscription Resources",
						RecordsIngested: total,
						Message:         fmt.Sprintf("Enriching resources: %d/%d (failed: %d)", i+1, len(resources), failed),
					})
				}
			}
			log.Printf("[Harvester] Enrichment complete: %d enriched, %d failed out of %d", enriched, failed, len(resources))
		}

		// Step 4: Ingest
		count, err := e.ingester.IngestResources(dbName, resources, runID)
		if err != nil {
			log.Printf("[Harvester] Error ingesting resources for subscription %s: %v", subID, err)
			continue
		}
		total += count
	}
	return total, nil
}

func (e *Engine) harvestManagementGroups(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	arm, err := e.getARMClient(cfg.ConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	mgList, err := arm.ListManagementGroups()
	if err != nil {
		return 0, fmt.Errorf("list management groups: %w", err)
	}

	log.Printf("[Harvester] Found %d management groups", len(mgList))
	count, err := e.ingester.IngestManagementGroups(dbName, mgList, arm, runID)
	if err != nil {
		return count, fmt.Errorf("ingest management groups: %w", err)
	}
	return count, nil
}

func (e *Engine) harvestResourceGroups(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	arm, err := e.getARMClient(cfg.ConnectionID)
	if err != nil {
		return 0, err
	}

	subIDs, err := e.resolveSubscriptions(cfg, arm)
	if err != nil {
		return 0, fmt.Errorf("resolve subscriptions: %w", err)
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	total := 0
	for _, subID := range subIDs {
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}

		rgs, err := arm.ListResourceGroups(subID)
		if err != nil {
			log.Printf("[Harvester] Error listing resource groups for subscription %s: %v", subID, err)
			continue
		}

		count, err := e.ingester.IngestResourceGroups(dbName, rgs, runID)
		if err != nil {
			log.Printf("[Harvester] Error ingesting resource groups for subscription %s: %v", subID, err)
			continue
		}
		total += count
	}
	return total, nil
}

func (e *Engine) harvestRoleAssignments(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	arm, err := e.getARMClient(cfg.ConnectionID)
	if err != nil {
		return 0, err
	}

	subIDs, err := e.resolveSubscriptions(cfg, arm)
	if err != nil {
		return 0, fmt.Errorf("resolve subscriptions: %w", err)
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	total := 0
	for _, subID := range subIDs {
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}

		assignments, err := arm.ListRoleAssignments(subID)
		if err != nil {
			log.Printf("[Harvester] Error listing role assignments for subscription %s: %v", subID, err)
			continue
		}

		count, err := e.ingester.IngestRoleAssignments(dbName, assignments, runID)
		if err != nil {
			log.Printf("[Harvester] Error ingesting role assignments for subscription %s: %v", subID, err)
			continue
		}
		total += count
	}
	return total, nil
}

func (e *Engine) harvestRoleDefinitions(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	arm, err := e.getARMClient(cfg.ConnectionID)
	if err != nil {
		return 0, err
	}

	subIDs, err := e.resolveSubscriptions(cfg, arm)
	if err != nil {
		return 0, fmt.Errorf("resolve subscriptions: %w", err)
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	// Deduplicate: built-in roles repeat across subscriptions
	seen := make(map[string]bool)
	total := 0
	for _, subID := range subIDs {
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}

		definitions, err := arm.ListRoleDefinitions(subID)
		if err != nil {
			log.Printf("[Harvester] Error listing role definitions for subscription %s: %v", subID, err)
			continue
		}

		// Filter out already-seen built-in roles (by name GUID)
		var unique []map[string]interface{}
		for _, d := range definitions {
			name := ""
			if n, ok := d["name"].(string); ok {
				name = n
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			unique = append(unique, d)
		}

		count, err := e.ingester.IngestRoleDefinitions(dbName, unique, runID)
		if err != nil {
			log.Printf("[Harvester] Error ingesting role definitions for subscription %s: %v", subID, err)
			continue
		}
		total += count
	}
	return total, nil
}

// --- Graph API Stage Implementations ---

func (e *Engine) harvestUsers(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Entra ID Users",
		Message: "Listing all users from Microsoft Graph...",
	})

	users, err := graph.ListUsers()
	if err != nil {
		return 0, fmt.Errorf("list users: %w", err)
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Entra ID Users",
		Message: fmt.Sprintf("Ingesting %d users...", len(users)),
	})

	count, err := e.ingester.IngestUsers(dbName, users, runID)
	if err != nil {
		return count, fmt.Errorf("ingest users: %w", err)
	}
	return count, nil
}

func (e *Engine) harvestGroups(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Entra ID Groups",
		Message: "Listing all groups from Microsoft Graph...",
	})

	groups, err := graph.ListGroups()
	if err != nil {
		return 0, fmt.Errorf("list groups: %w", err)
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Entra ID Groups",
		Message: fmt.Sprintf("Ingesting %d groups...", len(groups)),
	})

	count, err := e.ingester.IngestGroups(dbName, groups, runID)
	if err != nil {
		return count, fmt.Errorf("ingest groups: %w", err)
	}

	// Store group IDs in context for membership enumeration
	e.mu.Lock()
	if ar, ok := e.activeRuns[cfg.ID]; ok {
		ar.groupIDs = make([]string, 0, len(groups))
		for _, g := range groups {
			if id, ok := g["id"].(string); ok {
				ar.groupIDs = append(ar.groupIDs, id)
			}
		}
	}
	e.mu.Unlock()

	return count, nil
}

func (e *Engine) harvestGroupMembers(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	// Get group IDs — either from the groups stage (same run) or by listing groups fresh
	var groupIDs []string
	e.mu.RLock()
	if ar, ok := e.activeRuns[cfg.ID]; ok && len(ar.groupIDs) > 0 {
		groupIDs = ar.groupIDs
	}
	e.mu.RUnlock()

	if len(groupIDs) == 0 {
		e.updateProgress(cfg.ID, ProgressInfo{
			Stage:   "Group Memberships",
			Message: "Listing groups for membership enumeration...",
		})
		groups, err := graph.ListGroups()
		if err != nil {
			return 0, fmt.Errorf("list groups for membership: %w", err)
		}
		for _, g := range groups {
			if id, ok := g["id"].(string); ok {
				groupIDs = append(groupIDs, id)
			}
		}
	}

	log.Printf("[Harvester] Enumerating members for %d groups", len(groupIDs))

	total := 0
	failed := 0

	for i, gid := range groupIDs {
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}

		members, err := graph.ListGroupMembers(gid)
		if err != nil {
			log.Printf("[Harvester] Failed to get members for group %s: %v", gid[:8], err)
			failed++
			continue
		}

		// Tag each member with the group ID for the ingest function
		for j := range members {
			members[j]["groupId"] = gid
		}

		count, err := e.ingester.IngestGroupMembers(dbName, members, runID)
		if err != nil {
			log.Printf("[Harvester] Failed to ingest members for group %s: %v", gid[:8], err)
			failed++
			continue
		}
		total += count

		// Progress update every 25 groups
		if (i+1)%25 == 0 || i == len(groupIDs)-1 {
			e.updateProgress(cfg.ID, ProgressInfo{
				Stage:           "Group Memberships",
				RecordsIngested: total,
				Message:         fmt.Sprintf("Groups: %d/%d (members: %d, failed: %d)", i+1, len(groupIDs), total, failed),
			})
		}
	}

	if failed > 0 {
		log.Printf("[Harvester] Group membership enumeration: %d total members, %d groups failed out of %d", total, failed, len(groupIDs))
	}
	return total, nil
}

// --- Service Principal & Application Stages ---

func (e *Engine) harvestServicePrincipals(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Service Principals",
		Message: "Listing all service principals from Microsoft Graph...",
	})

	sps, err := graph.ListServicePrincipals()
	if err != nil {
		return 0, fmt.Errorf("list service principals: %w", err)
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Service Principals",
		Message: fmt.Sprintf("Ingesting %d service principals...", len(sps)),
	})

	count, err := e.ingester.IngestServicePrincipals(dbName, sps, runID)
	if err != nil {
		return count, fmt.Errorf("ingest service principals: %w", err)
	}

	// Store SP IDs for app role assignment enumeration
	e.mu.Lock()
	if ar, ok := e.activeRuns[cfg.ID]; ok {
		ar.spIDs = make([]string, 0, len(sps))
		for _, sp := range sps {
			if id, ok := sp["id"].(string); ok {
				ar.spIDs = append(ar.spIDs, id)
			}
		}
		ar.spData = sps // Cache for credential extraction
	}
	e.mu.Unlock()

	return count, nil
}

func (e *Engine) harvestApplications(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "App Registrations",
		Message: "Listing all app registrations from Microsoft Graph...",
	})

	apps, err := graph.ListApplications()
	if err != nil {
		return 0, fmt.Errorf("list applications: %w", err)
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "App Registrations",
		Message: fmt.Sprintf("Ingesting %d app registrations...", len(apps)),
	})

	count, err := e.ingester.IngestApplications(dbName, apps, runID)
	if err != nil {
		return count, fmt.Errorf("ingest applications: %w", err)
	}

	// Cache app data for credential extraction
	e.mu.Lock()
	if ar, ok := e.activeRuns[cfg.ID]; ok {
		ar.appData = apps
	}
	e.mu.Unlock()

	return count, nil
}

func (e *Engine) harvestAppRoleAssignments(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	// Get SP IDs — either from the service_principals stage or list fresh
	var spIDs []string
	e.mu.RLock()
	if ar, ok := e.activeRuns[cfg.ID]; ok && len(ar.spIDs) > 0 {
		spIDs = ar.spIDs
	}
	e.mu.RUnlock()

	if len(spIDs) == 0 {
		e.updateProgress(cfg.ID, ProgressInfo{
			Stage:   "App Role Assignments",
			Message: "Listing service principals for assignment enumeration...",
		})
		sps, err := graph.ListServicePrincipals()
		if err != nil {
			return 0, fmt.Errorf("list service principals for assignments: %w", err)
		}
		for _, sp := range sps {
			if id, ok := sp["id"].(string); ok {
				spIDs = append(spIDs, id)
			}
		}
	}

	log.Printf("[Harvester] Enumerating app role assignments for %d service principals", len(spIDs))

	total := 0
	failed := 0

	for i, spID := range spIDs {
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		default:
		}

		assignments, err := graph.ListAppRoleAssignments(spID)
		if err != nil {
			// Many SPs have zero assignments; 404 or permission errors are expected for some
			log.Printf("[Harvester] Failed to get app role assignments for SP %s: %v", spID[:8], err)
			failed++
			continue
		}

		if len(assignments) == 0 {
			continue
		}

		count, err := e.ingester.IngestAppRoleAssignments(dbName, assignments, runID)
		if err != nil {
			log.Printf("[Harvester] Failed to ingest app role assignments for SP %s: %v", spID[:8], err)
			failed++
			continue
		}
		total += count

		if (i+1)%100 == 0 || i == len(spIDs)-1 {
			e.updateProgress(cfg.ID, ProgressInfo{
				Stage:           "App Role Assignments",
				RecordsIngested: total,
				Message:         fmt.Sprintf("Service principals: %d/%d (assignments: %d, failed: %d)", i+1, len(spIDs), total, failed),
			})
		}
	}

	if failed > 0 {
		log.Printf("[Harvester] App role assignment enumeration: %d total, %d SPs failed out of %d", total, failed, len(spIDs))
	}
	return total, nil
}

func (e *Engine) harvestDirectoryRoles(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Directory Roles",
		Message: "Listing activated directory roles...",
	})

	roles, err := graph.ListDirectoryRoles()
	if err != nil {
		return 0, fmt.Errorf("list directory roles: %w", err)
	}

	log.Printf("[Harvester] Found %d activated directory roles, enumerating members", len(roles))

	roleMembers := make(map[string][]map[string]interface{})
	failed := 0

	for i, role := range roles {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		default:
		}

		roleID := getStr(role, "id")
		if roleID == "" {
			continue
		}

		members, err := graph.ListDirectoryRoleMembers(roleID)
		if err != nil {
			log.Printf("[Harvester] Failed to get members for directory role %s: %v", roleID[:8], err)
			failed++
			continue
		}
		roleMembers[roleID] = members

		if (i+1)%10 == 0 || i == len(roles)-1 {
			e.updateProgress(cfg.ID, ProgressInfo{
				Stage:   "Directory Roles",
				Message: fmt.Sprintf("Enumerating role members: %d/%d roles", i+1, len(roles)),
			})
		}
	}

	count, err := e.ingester.IngestDirectoryRoles(dbName, roles, roleMembers, runID)
	if err != nil {
		return count, fmt.Errorf("ingest directory roles: %w", err)
	}
	return count, nil
}

func (e *Engine) harvestOAuth2Grants(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "OAuth2 Permission Grants",
		Message: "Listing all delegated permission grants...",
	})

	grants, err := graph.ListOAuth2PermissionGrants()
	if err != nil {
		return 0, fmt.Errorf("list oauth2 permission grants: %w", err)
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "OAuth2 Permission Grants",
		Message: fmt.Sprintf("Ingesting %d permission grants...", len(grants)),
	})

	count, err := e.ingester.IngestOAuth2Grants(dbName, grants, runID)
	if err != nil {
		return count, fmt.Errorf("ingest oauth2 grants: %w", err)
	}
	return count, nil
}

func (e *Engine) harvestConditionalAccess(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Conditional Access Policies",
		Message: "Listing conditional access policies...",
	})

	policies, err := graph.ListConditionalAccessPolicies()
	if err != nil {
		return 0, fmt.Errorf("list conditional access policies: %w", err)
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Conditional Access Policies",
		Message: fmt.Sprintf("Ingesting %d conditional access policies...", len(policies)),
	})

	count, err := e.ingester.IngestConditionalAccessPolicies(dbName, policies, runID)
	if err != nil {
		return count, fmt.Errorf("ingest conditional access policies: %w", err)
	}
	return count, nil
}

func (e *Engine) harvestAppOwners(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	graph, err := e.getGraphClient(cfg.GraphConnectionID)
	if err != nil {
		return 0, err
	}

	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	// Get app and SP lists — reuse from prior stages if available, otherwise fetch fresh
	var appIDs []struct{ id, name string }
	var spIDs []struct{ id, name string }

	e.mu.RLock()
	ar, hasRun := e.activeRuns[cfg.ID]
	e.mu.RUnlock()

	// Fetch applications list
	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Application Owners",
		Message: "Listing applications and service principals for owner enumeration...",
	})

	apps, err := graph.ListApplications()
	if err != nil {
		log.Printf("[Harvester] Warning: could not list applications for owner enumeration: %v", err)
	} else {
		for _, a := range apps {
			if id, ok := a["id"].(string); ok {
				name, _ := a["displayName"].(string)
				appIDs = append(appIDs, struct{ id, name string }{id, name})
			}
		}
	}

	// Get SP IDs from prior stage or fetch fresh
	if hasRun && len(ar.spIDs) > 0 {
		// We have SP IDs but not names; fetch fresh for names
		sps, err := graph.ListServicePrincipals()
		if err != nil {
			log.Printf("[Harvester] Warning: could not list service principals for owner enumeration: %v", err)
		} else {
			for _, sp := range sps {
				if id, ok := sp["id"].(string); ok {
					name, _ := sp["displayName"].(string)
					spIDs = append(spIDs, struct{ id, name string }{id, name})
				}
			}
		}
	} else {
		sps, err := graph.ListServicePrincipals()
		if err != nil {
			log.Printf("[Harvester] Warning: could not list service principals for owner enumeration: %v", err)
		} else {
			for _, sp := range sps {
				if id, ok := sp["id"].(string); ok {
					name, _ := sp["displayName"].(string)
					spIDs = append(spIDs, struct{ id, name string }{id, name})
				}
			}
		}
	}

	log.Printf("[Harvester] Enumerating owners for %d applications and %d service principals", len(appIDs), len(spIDs))

	var allOwners []map[string]interface{}
	failed := 0
	processed := 0
	total := len(appIDs) + len(spIDs)

	// Enumerate application owners
	for i, app := range appIDs {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		default:
		}

		owners, err := graph.ListApplicationOwners(app.id)
		if err != nil {
			failed++
			continue
		}
		for _, o := range owners {
			o["_objectType"] = "Application"
			o["_objectId"] = app.id
			o["_objectDisplayName"] = app.name
			allOwners = append(allOwners, o)
		}
		processed++

		if (i+1)%50 == 0 || i == len(appIDs)-1 {
			e.updateProgress(cfg.ID, ProgressInfo{
				Stage:           "Application Owners",
				RecordsIngested: len(allOwners),
				Message:         fmt.Sprintf("Apps: %d/%d, owners found: %d", i+1, len(appIDs), len(allOwners)),
			})
		}
	}

	// Enumerate service principal owners
	for i, sp := range spIDs {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		default:
		}

		owners, err := graph.ListServicePrincipalOwners(sp.id)
		if err != nil {
			failed++
			continue
		}
		for _, o := range owners {
			o["_objectType"] = "ServicePrincipal"
			o["_objectId"] = sp.id
			o["_objectDisplayName"] = sp.name
			allOwners = append(allOwners, o)
		}
		processed++

		if (i+1)%100 == 0 || i == len(spIDs)-1 {
			e.updateProgress(cfg.ID, ProgressInfo{
				Stage:           "Application Owners",
				RecordsIngested: len(allOwners),
				Message:         fmt.Sprintf("SPs: %d/%d, total owners: %d", i+1, len(spIDs), len(allOwners)),
			})
		}
	}

	if failed > 0 {
		log.Printf("[Harvester] App owner enumeration: %d owners found, %d objects failed out of %d", len(allOwners), failed, total)
	}

	count, err := e.ingester.IngestAppOwners(dbName, allOwners, runID)
	if err != nil {
		return count, fmt.Errorf("ingest app owners: %w", err)
	}
	return count, nil
}

// getGraphClient creates a Graph REST client using the Graph connection's token function.
func (e *Engine) getGraphClient(connectionID string) (*GraphClient, error) {
	if connectionID == "" {
		return nil, fmt.Errorf("no Graph connection configured — add a Microsoft Graph connection to the harvest config")
	}
	tokenFunc := func() (string, error) {
		return e.connMgr.GetAccessToken(connectionID)
	}
	return NewGraphClient(tokenFunc), nil
}

// --- Helpers ---

// getARMClient creates an ARM REST client using the connection's token function.
func (e *Engine) getARMClient(connectionID string) (*ARMClient, error) {
	tokenFunc := func() (string, error) {
		return e.connMgr.GetAccessToken(connectionID)
	}
	return NewARMClient(tokenFunc), nil
}

// resolveSubscriptions determines which subscription(s) to harvest.
// If the config has explicit subscription IDs, use those.
// Otherwise, use the connection's subscription ID.
// If neither is specified, discover subscriptions from the ARM API.
func (e *Engine) resolveSubscriptions(cfg HarvestConfig, arm *ARMClient) ([]string, error) {
	if len(cfg.SubscriptionIDs) > 0 {
		return cfg.SubscriptionIDs, nil
	}

	// Get subscription from the connection
	conn, ok := e.connMgr.Get(cfg.ConnectionID)
	if ok && conn.SubscriptionID != "" {
		return []string{conn.SubscriptionID}, nil
	}

	// Discover subscriptions
	subs, err := arm.ListSubscriptions()
	if err != nil {
		return nil, fmt.Errorf("discover subscriptions: %w", err)
	}

	var ids []string
	for _, s := range subs {
		if id, ok := s["subscriptionId"].(string); ok {
			ids = append(ids, id)
		}
	}

	if len(ids) == 0 {
		return nil, fmt.Errorf("no subscriptions found")
	}

	log.Printf("[Harvester] Discovered %d subscriptions", len(ids))
	return ids, nil
}

// updateProgress updates the real-time progress for a running harvest.
func (e *Engine) updateProgress(configID string, p ProgressInfo) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ar, ok := e.activeRuns[configID]; ok {
		ar.Progress = p
	}
}

// harvestCredentials flattens keyCredentials and passwordCredentials from cached
// ServicePrincipals and Applications into the derived Credentials table.
// Must run after harvestServicePrincipals and harvestApplications.
func (e *Engine) harvestCredentials(ctx context.Context, cfg HarvestConfig, runID string) (int, error) {
	dbName := cfg.Database
	if dbName == "" {
		dbName = DefaultDatabase
	}

	// Read cached data from prior stages
	e.mu.RLock()
	ar, hasRun := e.activeRuns[cfg.ID]
	var spData []map[string]interface{}
	var appData []map[string]interface{}
	if hasRun {
		spData = ar.spData
		appData = ar.appData
	}
	e.mu.RUnlock()

	if len(spData) == 0 && len(appData) == 0 {
		log.Printf("[Harvester] No cached SP/App data for credential extraction — skipping")
		return 0, nil
	}

	e.updateProgress(cfg.ID, ProgressInfo{
		Stage:   "Identity Credentials",
		Message: fmt.Sprintf("Extracting credentials from %d service principals and %d applications...", len(spData), len(appData)),
	})

	count, err := e.ingester.IngestCredentials(dbName, spData, appData, runID)
	if err != nil {
		return count, fmt.Errorf("ingest credentials: %w", err)
	}

	return count, nil
}

// ─── Shared helpers ──────────────────────────────────────────────────

// stageEntry defines a harvest stage with its type, label, and execute function.
type stageEntry struct {
	Type    HarvestType
	Label   string
	Execute func(ctx context.Context, cfg HarvestConfig, runID string) (int, error)
}

// buildStageList returns the ordered list of all harvest stages.
func (e *Engine) buildStageList() []stageEntry {
	return []stageEntry{
		{HarvestManagementGroups, "Management Groups", e.harvestManagementGroups},
		{HarvestResourceGroups, "Resource Groups", e.harvestResourceGroups},
		{HarvestResources, "Subscription Resources", e.harvestResources},
		{HarvestRoleAssignments, "Role Assignments", e.harvestRoleAssignments},
		{HarvestRoleDefinitions, "Role Definitions", e.harvestRoleDefinitions},
		{HarvestUsers, "Entra ID Users", e.harvestUsers},
		{HarvestGroups, "Entra ID Groups", e.harvestGroups},
		{HarvestGroupMembers, "Group Memberships", e.harvestGroupMembers},
		{HarvestServicePrincipals, "Service Principals", e.harvestServicePrincipals},
		{HarvestApplications, "App Registrations", e.harvestApplications},
		{HarvestAppRoleAssignments, "App Role Assignments", e.harvestAppRoleAssignments},
		{HarvestDirectoryRoles, "Directory Roles", e.harvestDirectoryRoles},
		{HarvestOAuth2Grants, "OAuth2 Permission Grants", e.harvestOAuth2Grants},
		{HarvestConditionalAccess, "Conditional Access Policies", e.harvestConditionalAccess},
		{HarvestAppOwners, "Application Owners", e.harvestAppOwners},
		{HarvestCredentials, "Identity Credentials", e.harvestCredentials},
	}
}

// populateStageStats maps StageResult counts into the run's HarvestStats fields.
func (e *Engine) populateStageStats(run *HarvestRun) {
	for _, sr := range run.StageResults {
		switch sr.Type {
		case HarvestResources:
			run.Statistics.Resources = sr.RecordCount
		case HarvestResourceGroups:
			run.Statistics.ResourceGroups = sr.RecordCount
		case HarvestRoleAssignments:
			run.Statistics.RoleAssignments = sr.RecordCount
		case HarvestRoleDefinitions:
			run.Statistics.RoleDefinitions = sr.RecordCount
		case HarvestUsers:
			run.Statistics.Users = sr.RecordCount
		case HarvestGroups:
			run.Statistics.Groups = sr.RecordCount
		case HarvestGroupMembers:
			run.Statistics.GroupMembers = sr.RecordCount
		case HarvestServicePrincipals:
			run.Statistics.ServicePrincipals = sr.RecordCount
		case HarvestApplications:
			run.Statistics.Applications = sr.RecordCount
		case HarvestAppRoleAssignments:
			run.Statistics.AppRoleAssignments = sr.RecordCount
		case HarvestDirectoryRoles:
			run.Statistics.DirectoryRoles = sr.RecordCount
		case HarvestOAuth2Grants:
			run.Statistics.OAuth2Grants = sr.RecordCount
		case HarvestConditionalAccess:
			run.Statistics.ConditionalAccess = sr.RecordCount
		case HarvestAppOwners:
			run.Statistics.AppOwners = sr.RecordCount
		case HarvestCredentials:
			run.Statistics.Credentials = sr.RecordCount
		case HarvestManagementGroups:
			run.Statistics.ManagementGroups = sr.RecordCount
		}
	}
}

// completeRun finalizes a harvest run with the given status and persists it.
func (e *Engine) completeRun(run HarvestRun, status HarvestStatus, errMsg string, startTime time.Time) {
	run.Status = status
	run.Error = errMsg
	run.CompletedAt = time.Now()
	run.Statistics.DurationSeconds = time.Since(startTime).Seconds()
	e.store.UpdateRun(run.ID, run)
	log.Printf("[Harvester] Run %s: %s — %s", run.ID, status, errMsg)
}
