// Package api handles HTTP routing and handlers.
package api

import (
	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/config"
	"kustainer-ui/internal/connections"
	"kustainer-ui/internal/detections"
	"kustainer-ui/internal/harvester"
	"kustainer-ui/internal/history"
	"kustainer-ui/internal/kusto"
	"kustainer-ui/internal/queries"
	"kustainer-ui/internal/reports"
	"kustainer-ui/internal/snippets"
)

// Handler holds dependencies for HTTP handlers.
type Handler struct {
	Kusto      *kusto.Client
	Config     *config.Config
	ConnMgr    *connections.Manager
	History    *history.Store
	Queries    *queries.Store
	Detections *detections.Store
	Snippets   *snippets.Store
	Harvester  *harvester.Engine
	Reports    *reports.Store
}

// SetupRoutes configures all application routes.
func SetupRoutes(app *fiber.App, kustoClient *kusto.Client, cfg *config.Config, connMgr *connections.Manager, hist *history.Store, queryStore *queries.Store, detStore *detections.Store, snipStore *snippets.Store, harvEngine *harvester.Engine, rptStore *reports.Store) {
	h := &Handler{
		Kusto:      kustoClient,
		Config:     cfg,
		ConnMgr:    connMgr,
		History:    hist,
		Queries:    queryStore,
		Detections: detStore,
		Snippets:   snipStore,
		Harvester:  harvEngine,
		Reports:    rptStore,
	}

	// Pages (HTML)
	app.Get("/", h.HomePage)
	app.Get("/databases", h.DatabasesPage)
	app.Get("/query", h.QueryPage)
	app.Get("/data-sources", h.DataSourcesPage)
	app.Get("/detections", h.DetectionsPage)
	app.Get("/snippets", h.SnippetsPage)
	app.Get("/harvester", h.HarvesterPage)
	app.Get("/security-graph", h.SecurityGraphPage)
	app.Get("/settings", h.SettingsPage)
	app.Get("/reports", h.ReportsPage)

	// API endpoints
	api := app.Group("/api")
	api.Get("/health", h.HealthCheck)
	api.Get("/databases", h.ListDatabases)
	api.Get("/databases/overview", h.DatabaseOverview)
	api.Post("/databases", h.CreateDatabase)
	api.Delete("/databases/:name", h.DeleteDatabase)
	api.Get("/databases/:name/tables", h.ListTables)
	api.Get("/databases/:name/functions", h.ListFunctions)
	api.Get("/databases/:name/external-tables", h.ListExternalTables)
	api.Get("/databases/:dbname/tables/:tablename/schema", h.GetTableSchema)
	api.Post("/query", h.ExecuteQuery)

	// Data Sources endpoints
	dataSourcesAPI := api.Group("/data-sources")
	dataSourcesAPI.Get("/imports/recent", h.GetRecentImports)
	dataSourcesAPI.Get("/import-form", h.GetImportForm)
	dataSourcesAPI.Post("/import", h.ImportFile)
	dataSourcesAPI.Post("/preview", h.PreviewFile)
	dataSourcesAPI.Get("/external-tables", h.GetAllExternalTables)
	dataSourcesAPI.Post("/external-tables", h.CreateExternalTable)
	dataSourcesAPI.Delete("/external-tables/:database/:name", h.DropExternalTable)
	dataSourcesAPI.Get("/external-files", h.ListExternalFiles)
	dataSourcesAPI.Post("/external-files/upload", h.UploadExternalFile)

	// Connections endpoints
	connectionsAPI := api.Group("/connections")
	connectionsAPI.Get("/", h.ListConnections)
	connectionsAPI.Post("/", h.CreateConnection)
	connectionsAPI.Post("/:id/update", h.UpdateConnection)
	connectionsAPI.Delete("/:id", h.DeleteConnection)
	connectionsAPI.Post("/:id/authenticate", h.AuthenticateConnection)
	connectionsAPI.Get("/:id/status", h.ConnectionStatus)
	connectionsAPI.Post("/:id/disconnect", h.DisconnectConnection)
	connectionsAPI.Get("/:id/databases", h.ConnectionDatabases)
	connectionsAPI.Post("/:id/clone-schema", h.CloneSchema)
	connectionsAPI.Get("/:id/capabilities", h.ConnectionCapabilities)
	connectionsAPI.Get("/:id/tables", h.ConnectionTables)
	connectionsAPI.Get("/:id/functions", h.ConnectionFunctions)
	connectionsAPI.Post("/:id/mgmt-auth", h.MgmtAuthenticate)
	connectionsAPI.Get("/:id/mgmt-auth-status", h.MgmtAuthStatus)

	// History endpoints
	historyAPI := api.Group("/history")
	historyAPI.Get("/", h.ListHistory)
	historyAPI.Delete("/", h.ClearHistory)

	// Export endpoints
	api.Post("/export-to-local", h.ExportToLocal)

	// ASIM mock data
	api.Post("/asim/seed", h.SeedASIMAuthEvents)

	// Schema endpoints
	api.Get("/databases/:name/export-schema", h.ExportSchema)
	api.Post("/schema/compare", h.SchemaCompare)

	// Database maintenance / defrag
	api.Get("/databases/:name/defrag/stats", h.DefragStats)
	api.Get("/databases/:name/defrag", h.DefragDatabase)

	// Saved Queries endpoints
	queriesAPI := api.Group("/queries")
	queriesAPI.Get("/", h.ListQueries)
	queriesAPI.Post("/", h.CreateQuery)
	queriesAPI.Put("/:id", h.UpdateQuery)
	queriesAPI.Delete("/:id", h.DeleteQuery)
	queriesAPI.Get("/folders", h.ListQueryFolders)

	// Detection endpoints
	detectionsAPI := api.Group("/detections")
	detectionsAPI.Get("/", h.ListDetections)
	detectionsAPI.Post("/", h.CreateDetection)
	detectionsAPI.Get("/sentinel-rules/:connId", h.ListSentinelRules)
	detectionsAPI.Post("/import-sentinel", h.ImportSentinelRules)
	detectionsAPI.Get("/:id", h.GetDetection)
	detectionsAPI.Put("/:id", h.UpdateDetection)
	detectionsAPI.Delete("/:id", h.DeleteDetection)
	detectionsAPI.Post("/:id/test", h.RunDetectionTests)
	detectionsAPI.Get("/:id/export-sentinel", h.ExportSentinelRule)

	// Snippet endpoints
	snippetsAPI := api.Group("/snippets")
	snippetsAPI.Get("/", h.ListSnippets)
	snippetsAPI.Post("/", h.CreateSnippet)
	snippetsAPI.Get("/folders", h.ListSnippetFolders)
	snippetsAPI.Get("/tags", h.ListSnippetTags)
	snippetsAPI.Get("/:id", h.GetSnippet)
	snippetsAPI.Put("/:id", h.UpdateSnippet)
	snippetsAPI.Delete("/:id", h.DeleteSnippet)

	// Harvester endpoints
	harvesterAPI := api.Group("/harvester")
	harvesterAPI.Get("/status", h.HarvestStatusOverview)
	harvesterAPI.Get("/subscriptions", h.ListDiscoveredSubscriptions)
	harvesterAPI.Get("/runs", h.ListHarvestRuns)
	harvesterAPI.Get("/runs/:id", h.GetHarvestRun)

	// Schema management (must be before /configs/:id to avoid param capture)
	harvesterAPI.Get("/schema-catalogue", h.GetSchemaCatalogue)
	harvesterAPI.Get("/schemas", h.ListSchemas)
	harvesterAPI.Get("/schemas/:name", h.GetSchemaContent)
	harvesterAPI.Post("/schemas", h.SaveSchemaContent)
	harvesterAPI.Delete("/schemas/:name", h.DeleteSchemaFile)
	harvesterAPI.Post("/schemas/:name/deploy", h.DeploySchema)

	// Blob storage discovery
	harvesterAPI.Get("/blob/storage-accounts", h.ListStorageAccounts)
	harvesterAPI.Get("/blob/containers", h.ListBlobContainers)

	// Config CRUD and execution
	harvesterAPI.Get("/configs", h.ListHarvestConfigs)
	harvesterAPI.Post("/configs", h.CreateHarvestConfig)
	harvesterAPI.Get("/configs/:id", h.GetHarvestConfig)
	harvesterAPI.Put("/configs/:id", h.UpdateHarvestConfig)
	harvesterAPI.Delete("/configs/:id", h.DeleteHarvestConfig)
	harvesterAPI.Post("/configs/:id/start", h.StartHarvest)
	harvesterAPI.Post("/configs/:id/start/blob/:container", h.StartBlobContainerHarvest)
	harvesterAPI.Post("/configs/:id/start/:group", h.StartGroupHarvest)
	harvesterAPI.Post("/configs/:id/cancel", h.CancelHarvest)
	harvesterAPI.Post("/configs/:id/cancel/:group", h.CancelGroupHarvest)
	harvesterAPI.Get("/configs/:id/progress", h.HarvestProgress)
	harvesterAPI.Get("/configs/:id/progress/:group", h.GroupHarvestProgress)

	// Plugin management endpoints
	pluginAPI := api.Group("/plugins")
	pluginAPI.Get("/", h.ListPlugins)
	pluginAPI.Post("/", h.InstallPlugin)
	pluginAPI.Get("/types", h.GetPluginUITypes)
	pluginAPI.Get("/:id", h.GetPlugin)
	pluginAPI.Delete("/:id", h.UninstallPlugin)

	// Data ingestion endpoint — generic JSON push into any raw table
	api.Post("/ingest/:database/:table", h.IngestJSON)

	// Reports endpoints
	reportsAPI := api.Group("/reports")
	reportsAPI.Get("/", h.ListReports)
	reportsAPI.Post("/", h.CreateReport)
	reportsAPI.Get("/folders", h.ListReportFolders)
	reportsAPI.Get("/:id", h.GetReport)
	reportsAPI.Put("/:id", h.UpdateReport)
	reportsAPI.Delete("/:id", h.DeleteReport)
	reportsAPI.Post("/:id/run-stats", h.UpdateReportRunStats)
}
