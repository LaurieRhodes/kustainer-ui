package api

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/connections"
)

// HomePage renders the home page.
func (h *Handler) HomePage(c *fiber.Ctx) error {
	return c.Render("pages/home", fiber.Map{
		"Title": "Kustainer UI",
	}, "layout/base")
}

// HealthCheck returns system component status for the dashboard.
func (h *Handler) HealthCheck(c *fiber.Ctx) error {
	result := fiber.Map{}

	// Check Kustainer engine connectivity
	kustoStatus := fiber.Map{"url": h.Config.KustoURL}
	if _, err := h.Kusto.ListDatabases(); err != nil {
		kustoStatus["status"] = "disconnected"
		kustoStatus["error"] = err.Error()
	} else {
		kustoStatus["status"] = "connected"
	}
	result["kustainer"] = kustoStatus

	// Check Azure connection status
	azureStatus := fiber.Map{"status": "not_configured"}
	if h.ConnMgr != nil {
		conns := h.ConnMgr.List()
		if len(conns) > 0 {
			// Find first authenticated connection
			authenticated := false
			for _, conn := range conns {
				if conn.Status == "authenticated" || conn.Status == "connected" {
					authenticated = true
					azureStatus["status"] = "connected"
					azureStatus["connection"] = conn.Name
					break
				}
			}
			if !authenticated {
				azureStatus["status"] = "configured"
				azureStatus["connection"] = conns[0].Name
			}
		}
	}
	result["azure"] = azureStatus

	// Check harvest status
	harvestStatus := fiber.Map{"status": "not_configured"}
	if h.Harvester != nil {
		configs := h.Harvester.Store().ListConfigs()
		if len(configs) > 0 {
			runs := h.Harvester.Store().ListRuns(configs[0].ID, 1)
			if len(runs) > 0 {
				harvestStatus["status"] = "completed"
				harvestStatus["last_run"] = runs[0].StartedAt
				harvestStatus["records"] = runs[0].Statistics.TotalRecords
			} else {
				harvestStatus["status"] = "configured"
			}
		}
	}
	result["harvest"] = harvestStatus

	// Config info
	result["config"] = fiber.Map{
		"data_dir": h.Config.DataDir,
		"port":     h.Config.Port,
		"env":      h.Config.Env,
		"version":  h.Config.Version,
	}

	return c.JSON(result)
}

// DatabasesPage renders the databases list page.
func (h *Handler) DatabasesPage(c *fiber.Ctx) error {
	databases, err := h.Kusto.ListDatabases()
	if err != nil {
		log.Printf("Error listing databases: %v", err)
		return c.Status(500).SendString("Failed to load databases")
	}

	return c.Render("pages/databases", fiber.Map{
		"Title":     "Databases",
		"Databases": databases,
	}, "layout/base")
}

// QueryPage renders the query interface.
func (h *Handler) QueryPage(c *fiber.Ctx) error {
	databases, _ := h.Kusto.ListDatabases()

	// Pass URL query parameters so the editor can be pre-populated
	initialQuery := c.Query("query", "")
	initialDatabase := c.Query("database", "")

	// Get connected ADX connections for the sidebar
	var connInfos []connections.ConnectionInfo
	if h.ConnMgr != nil {
		connInfos = h.ConnMgr.List()
	}

	return c.Render("pages/query", fiber.Map{
		"Title":           "Query",
		"Databases":       databases,
		"Connections":     connInfos,
		"InitialQuery":    initialQuery,
		"InitialDatabase": initialDatabase,
		"KustoURL":        h.Config.KustoURL,
	}, "layout/base")
}

// DataSourcesPage renders the data sources page.
func (h *Handler) DataSourcesPage(c *fiber.Ctx) error {
	databases, _ := h.Kusto.ListDatabases()

	return c.Render("pages/data-sources", fiber.Map{
		"Title":     "Data Sources",
		"Databases": databases,
	}, "layout/base")
}

// DetectionsPage renders the detection rules workbench.
func (h *Handler) DetectionsPage(c *fiber.Ctx) error {
	databases, _ := h.Kusto.ListDatabases()

	return c.Render("pages/detections", fiber.Map{
		"Title":     "Detections",
		"Databases": databases,
	}, "layout/base")
}

// SnippetsPage renders the code snippets page.
func (h *Handler) SnippetsPage(c *fiber.Ctx) error {
	return c.Render("pages/snippets", fiber.Map{
		"Title": "Code Snippets",
	}, "layout/base")
}
