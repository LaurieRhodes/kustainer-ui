package api

import (
	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/harvester"
)

// HarvesterPage renders the Data Harvester management page.
func (h *Handler) HarvesterPage(c *fiber.Ctx) error {
	return c.Render("pages/harvester", fiber.Map{
		"Title":  "Data Harvester",
		"Active": "harvester",
		"Config": h.Config,
	}, "layout/base")
}

// --- Harvest Config Endpoints ---

// ListHarvestConfigs returns all harvest configurations.
func (h *Handler) ListHarvestConfigs(c *fiber.Ctx) error {
	configs := h.Harvester.Store().ListConfigs()
	return c.JSON(configs)
}

// CreateHarvestConfig creates a new harvest configuration.
func (h *Handler) CreateHarvestConfig(c *fiber.Ctx) error {
	var cfg harvester.HarvestConfig
	if err := c.BodyParser(&cfg); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid request body"})
	}

	if cfg.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}

	// Must have at least one group configured
	if cfg.ARM == nil && cfg.Graph == nil && cfg.Blob == nil {
		return c.Status(400).JSON(fiber.Map{"error": "at least one group (ARM, Graph, or Blob) must be configured"})
	}

	if cfg.ARM != nil {
		if cfg.ARM.ConnectionID == "" {
			return c.Status(400).JSON(fiber.Map{"error": "ARM group requires a connection_id"})
		}
		if len(cfg.ARM.Enabled) == 0 {
			return c.Status(400).JSON(fiber.Map{"error": "ARM group requires at least one enabled stage"})
		}
	}

	if cfg.Graph != nil {
		if cfg.Graph.ConnectionID == "" {
			return c.Status(400).JSON(fiber.Map{"error": "Graph group requires a connection_id"})
		}
		if len(cfg.Graph.Enabled) == 0 {
			return c.Status(400).JSON(fiber.Map{"error": "Graph group requires at least one enabled stage"})
		}
	}

	created := h.Harvester.Store().CreateConfig(cfg)
	return c.Status(201).JSON(created)
}

// UpdateHarvestConfig updates an existing harvest configuration.
func (h *Handler) UpdateHarvestConfig(c *fiber.Ctx) error {
	id := c.Params("id")
	var cfg harvester.HarvestConfig
	if err := c.BodyParser(&cfg); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid request body"})
	}

	updated, ok := h.Harvester.Store().UpdateConfig(id, cfg)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "config not found"})
	}
	return c.JSON(updated)
}

// DeleteHarvestConfig deletes a harvest configuration.
func (h *Handler) DeleteHarvestConfig(c *fiber.Ctx) error {
	id := c.Params("id")
	if !h.Harvester.Store().DeleteConfig(id) {
		return c.Status(404).JSON(fiber.Map{"error": "config not found"})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// GetHarvestConfig returns a single harvest configuration.
func (h *Handler) GetHarvestConfig(c *fiber.Ctx) error {
	id := c.Params("id")
	cfg, ok := h.Harvester.Store().GetConfig(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "config not found"})
	}
	return c.JSON(cfg)
}

// --- Harvest Execution ---

// StartHarvest triggers a harvest run for all groups in a config.
func (h *Handler) StartHarvest(c *fiber.Ctx) error {
	id := c.Params("id")

	runID, err := h.Harvester.StartHarvest(id)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"status": "started",
		"run_id": runID,
	})
}

// StartGroupHarvest triggers a harvest run for a specific group (arm or graph).
func (h *Handler) StartGroupHarvest(c *fiber.Ctx) error {
	id := c.Params("id")
	group := c.Params("group")

	if group != "arm" && group != "graph" {
		return c.Status(400).JSON(fiber.Map{"error": "group must be 'arm' or 'graph'"})
	}

	runID, err := h.Harvester.StartGroupHarvest(id, group)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"status": "started",
		"group":  group,
		"run_id": runID,
	})
}

// CancelHarvest cancels a running harvest (all groups).
func (h *Handler) CancelHarvest(c *fiber.Ctx) error {
	id := c.Params("id")
	if !h.Harvester.Cancel(id) {
		return c.Status(404).JSON(fiber.Map{"error": "no active harvest for this config"})
	}
	return c.JSON(fiber.Map{"status": "cancelled"})
}

// CancelGroupHarvest cancels a running harvest for a specific group.
func (h *Handler) CancelGroupHarvest(c *fiber.Ctx) error {
	id := c.Params("id")
	group := c.Params("group")

	if !h.Harvester.CancelGroup(id, group) {
		return c.Status(404).JSON(fiber.Map{"error": "no active harvest for this config/group"})
	}
	return c.JSON(fiber.Map{"status": "cancelled", "group": group})
}

// HarvestProgress returns real-time progress for a running harvest (all groups).
func (h *Handler) HarvestProgress(c *fiber.Ctx) error {
	id := c.Params("id")

	progress, ok := h.Harvester.GetProgress(id)
	if !ok {
		return c.JSON(fiber.Map{
			"running": false,
		})
	}

	return c.JSON(fiber.Map{
		"running":  true,
		"progress": progress,
	})
}

// GroupHarvestProgress returns real-time progress for a specific group's harvest.
func (h *Handler) GroupHarvestProgress(c *fiber.Ctx) error {
	id := c.Params("id")
	group := c.Params("group")

	progress, ok := h.Harvester.GetGroupProgress(id, group)
	if !ok {
		return c.JSON(fiber.Map{
			"running": false,
			"group":   group,
		})
	}

	return c.JSON(fiber.Map{
		"running":  true,
		"group":    group,
		"progress": progress,
	})
}

// --- Harvest History ---

// ListHarvestRuns returns harvest runs, optionally filtered by config.
func (h *Handler) ListHarvestRuns(c *fiber.Ctx) error {
	configID := c.Query("config_id")
	limit := c.QueryInt("limit", 20)

	runs := h.Harvester.Store().ListRuns(configID, limit)
	return c.JSON(runs)
}

// GetHarvestRun returns a single harvest run.
func (h *Handler) GetHarvestRun(c *fiber.Ctx) error {
	id := c.Params("id")
	run, ok := h.Harvester.Store().GetRun(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "run not found"})
	}
	return c.JSON(run)
}

// HarvestStatusOverview returns overall status: configs with per-group run info.
func (h *Handler) HarvestStatusOverview(c *fiber.Ctx) error {
	configs := h.Harvester.Store().ListConfigs()

	type GroupStatus struct {
		IsRunning bool                    `json:"is_running"`
		Progress  *harvester.ProgressInfo `json:"progress,omitempty"`
		LatestRun *harvester.HarvestRun   `json:"latest_run,omitempty"`
	}

	type ConfigStatus struct {
		Config    harvester.HarvestConfig `json:"config"`
		LatestRun *harvester.HarvestRun   `json:"latest_run,omitempty"`
		IsRunning bool                    `json:"is_running"`
		Progress  *harvester.ProgressInfo `json:"progress,omitempty"`
		Groups    map[string]*GroupStatus `json:"groups,omitempty"`
	}

	var statuses []ConfigStatus
	for _, cfg := range configs {
		cs := ConfigStatus{
			Config: cfg,
			Groups: make(map[string]*GroupStatus),
		}

		if run, ok := h.Harvester.Store().LatestRun(cfg.ID); ok {
			cs.LatestRun = &run
		}

		cs.IsRunning = h.Harvester.IsRunning(cfg.ID)
		if cs.IsRunning {
			if p, ok := h.Harvester.GetProgress(cfg.ID); ok {
				cs.Progress = &p
			}
		}

		for _, group := range []string{"arm", "graph"} {
			if !cfg.HasGroup(group) {
				continue
			}
			gs := &GroupStatus{}
			gs.IsRunning = h.Harvester.IsGroupRunning(cfg.ID, group)
			if gs.IsRunning {
				if p, ok := h.Harvester.GetGroupProgress(cfg.ID, group); ok {
					gs.Progress = &p
				}
			}
			if run, ok := h.Harvester.Store().LatestRun(cfg.ID, group); ok {
				gs.LatestRun = &run
			}
			cs.Groups[group] = gs
		}

		// Blob container groups
		if cfg.Blob != nil {
			for _, cont := range cfg.Blob.Containers {
				group := "blob:" + cont.Name
				gs := &GroupStatus{}
				gs.IsRunning = h.Harvester.IsGroupRunning(cfg.ID, group)
				if gs.IsRunning {
					if p, ok := h.Harvester.GetGroupProgress(cfg.ID, group); ok {
						gs.Progress = &p
					}
				}
				if run, ok := h.Harvester.Store().LatestRun(cfg.ID, group); ok {
					gs.LatestRun = &run
				}
				cs.Groups[group] = gs
			}
		}

		statuses = append(statuses, cs)
	}

	return c.JSON(statuses)
}

// ListDiscoveredSubscriptions calls the ARM API to discover available subscriptions.
func (h *Handler) ListDiscoveredSubscriptions(c *fiber.Ctx) error {
	connID := c.Query("connection_id")
	if connID == "" {
		return c.Status(400).JSON(fiber.Map{"error": "connection_id is required"})
	}

	tokenFunc := func() (string, error) {
		return h.ConnMgr.GetAccessToken(connID)
	}

	arm := harvester.NewARMClient(tokenFunc)
	subs, err := arm.ListSubscriptions()
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	type SubInfo struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
		State       string `json:"state"`
	}

	var result []SubInfo
	for _, s := range subs {
		si := SubInfo{
			ID: getString(s, "subscriptionId"),
		}
		if name, ok := s["displayName"].(string); ok {
			si.DisplayName = name
		}
		if state, ok := s["state"].(string); ok {
			si.State = state
		}
		if si.ID != "" {
			result = append(result, si)
		}
	}

	return c.JSON(result)
}

// getString is a local helper for extracting strings from untyped maps.
func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// ─── Blob Storage Endpoints ──────────────────────────────────────────

// StartBlobContainerHarvest triggers a blob import for a specific container.
func (h *Handler) StartBlobContainerHarvest(c *fiber.Ctx) error {
	id := c.Params("id")
	container := c.Params("container")

	if container == "" {
		return c.Status(400).JSON(fiber.Map{"error": "container name is required"})
	}

	runID, err := h.Harvester.StartBlobHarvest(id, container)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"status":    "started",
		"group":     "blob:" + container,
		"container": container,
		"run_id":    runID,
	})
}

// ListStorageAccounts discovers storage accounts in the subscription for blob config.
func (h *Handler) ListStorageAccounts(c *fiber.Ctx) error {
	connID := c.Query("connection_id")
	if connID == "" {
		return c.Status(400).JSON(fiber.Map{"error": "connection_id is required"})
	}

	conn, ok := h.ConnMgr.Get(connID)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "connection not found"})
	}

	tokenFunc := func() (string, error) {
		return h.ConnMgr.GetAccessToken(connID)
	}
	arm := harvester.NewARMClient(tokenFunc)

	accounts, err := harvester.ListStorageAccounts(arm, conn.SubscriptionID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(accounts)
}

// ListBlobContainers lists containers in a storage account.
func (h *Handler) ListBlobContainers(c *fiber.Ctx) error {
	connID := c.Query("connection_id")
	account := c.Query("account")

	if connID == "" || account == "" {
		return c.Status(400).JSON(fiber.Map{"error": "connection_id and account are required"})
	}

	conn, ok := h.ConnMgr.Get(connID)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "connection not found"})
	}

	tokenFunc := func() (string, error) {
		return h.ConnMgr.GetAccessToken(connID)
	}
	arm := harvester.NewARMClient(tokenFunc)

	// Find the storage account's resource group
	accounts, err := harvester.ListStorageAccounts(arm, conn.SubscriptionID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	var accountInfo *harvester.StorageAccountInfo
	for i, a := range accounts {
		if a.Name == account {
			accountInfo = &accounts[i]
			break
		}
	}
	if accountInfo == nil {
		return c.Status(404).JSON(fiber.Map{"error": "storage account not found"})
	}

	storageKey, err := harvester.GetStorageAccountKey(arm, conn.SubscriptionID, accountInfo.ResourceGroup, account)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	blobClient := harvester.NewBlobClient(account, storageKey)
	containers, err := blobClient.ListContainers()
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	// Enrich containers with auto-matched schema names
	type ContainerResult struct {
		Name          string `json:"name"`
		MatchedSchema string `json:"matched_schema,omitempty"` // Built-in schema name if auto-matched
	}

	var results []ContainerResult
	for _, cont := range containers {
		cr := ContainerResult{Name: cont.Name}
		if schemaName, matched := harvester.MatchContainerSchemaWithPlugins(cont.Name, h.Harvester.Plugins()); matched {
			cr.MatchedSchema = schemaName
		}
		results = append(results, cr)
	}

	return c.JSON(results)
}

// ─── Schema Management Endpoints ─────────────────────────────────────

// ListSchemas returns all available .kql schema files.
func (h *Handler) ListSchemas(c *fiber.Ctx) error {
	schemas, err := harvester.ListSchemasWithPlugins(h.Harvester.Store().DataDir(), h.Harvester.Plugins())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if schemas == nil {
		schemas = []harvester.SchemaInfo{}
	}
	return c.JSON(schemas)
}

// GetSchemaContent returns the raw content of a schema file.
func (h *Handler) GetSchemaContent(c *fiber.Ctx) error {
	name := c.Params("name")
	content, err := harvester.GetSchemaContentWithPlugins(h.Harvester.Store().DataDir(), name, h.Harvester.Plugins())
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{
		"name":    name,
		"content": content,
	})
}

// SaveSchemaContent creates or updates a schema file.
func (h *Handler) SaveSchemaContent(c *fiber.Ctx) error {
	var req struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid request body"})
	}

	if req.Name == "" || req.Content == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name and content are required"})
	}

	if err := harvester.SaveSchema(h.Harvester.Store().DataDir(), req.Name, req.Content); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	// Parse and return schema info
	info, err := harvester.GetSchema(h.Harvester.Store().DataDir(), req.Name)
	if err != nil {
		return c.JSON(fiber.Map{"status": "saved", "name": req.Name})
	}
	return c.JSON(info)
}

// DeleteSchemaFile removes a schema file.
func (h *Handler) DeleteSchemaFile(c *fiber.Ctx) error {
	name := c.Params("name")
	if err := harvester.DeleteSchema(h.Harvester.Store().DataDir(), name); err != nil {
		return c.Status(404).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "deleted", "name": name})
}

// GetSchemaCatalogue returns built-in schemas organised by category.
func (h *Handler) GetSchemaCatalogue(c *fiber.Ctx) error {
	return c.JSON(harvester.GetSchemaCatalogueWithPlugins(h.Harvester.Plugins()))
}

// DeploySchema deploys a schema to a target database.
// Creates tables (Raw + Final), JSON mapping, expand function, and update policy.
// Uses .create-merge which is additive — existing data is preserved.
// Non-critical failures (update policy enable on column order mismatch) are warnings.
//
// POST /api/harvester/schemas/:name/deploy
// { "database": "AzureInventory" }
func (h *Handler) DeploySchema(c *fiber.Ctx) error {
	name := c.Params("name")

	var req struct {
		Database string `json:"database"`
	}
	if err := c.BodyParser(&req); err != nil || req.Database == "" {
		return c.Status(400).JSON(fiber.Map{"error": "database is required"})
	}

	// Read schema content (user-uploaded → built-in → plugin)
	dataDir := h.Harvester.Store().DataDir()
	content, err := harvester.GetSchemaContentWithPlugins(dataDir, name, h.Harvester.Plugins())
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": err.Error()})
	}

	// Parse schema info for the response (try normal path first, then plugin)
	info, _ := harvester.GetSchema(dataDir, name)

	// Execute all schema commands against the target database
	ing := harvester.NewIngester(h.Kusto)
	result := harvester.DeploySchema(ing, req.Database, content)

	resp := fiber.Map{
		"status":    "deployed",
		"schema":    name,
		"database":  req.Database,
		"succeeded": result.Succeeded,
		"failed":    result.Failed,
		"total":     result.Total,
	}
	if info != nil {
		resp["raw_table"] = info.RawTable
		resp["final_table"] = info.FinalTable
		resp["has_function"] = info.HasFunction
		resp["has_policy"] = info.HasPolicy
	}
	if len(result.Warnings) > 0 {
		resp["warnings"] = result.Warnings
	}

	if result.Error != "" {
		resp["status"] = "failed"
		resp["error"] = result.Error
		return c.Status(500).JSON(resp)
	}

	if result.Failed > 0 {
		resp["status"] = "partial"
	}

	return c.JSON(resp)
}
