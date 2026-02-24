package api

import (
	"errors"
	"fmt"
	"log"
	"net"
	"strings"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/connections"
	"kustainer-ui/internal/kusto"
)

// friendlyConnectionError translates raw network/HTTP errors into user-facing messages.
func friendlyConnectionError(err error) string {
	msg := err.Error()

	// DNS resolution failure — cluster is offline or URI is wrong
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return fmt.Sprintf("Cluster unreachable — %q could not be resolved. Check that the cluster is running and the URI is correct.", dnsErr.Name)
	}
	if strings.Contains(msg, "no such host") {
		return "Cluster unreachable — hostname could not be resolved. Check that the cluster is running and the URI is correct."
	}

	// TCP connection refused — host exists but service is down
	var opErr *net.OpError
	if errors.As(err, &opErr) && strings.Contains(msg, "connection refused") {
		return "Cluster unreachable — connection refused. The cluster may be stopped or the port is blocked."
	}

	// Timeout
	if strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded") {
		return "Cluster unreachable — connection timed out. Check network connectivity and firewall rules."
	}

	// TLS errors
	if strings.Contains(msg, "certificate") || strings.Contains(msg, "tls") {
		return "Cluster connection failed — TLS/certificate error. Check the cluster URI uses the correct HTTPS endpoint."
	}

	return msg
}

// resolveQueryEngine returns the appropriate query engine for a connection ID.
// Empty connection_id or "local" returns the local Kustainer client.
// Returns (engine, isLocal, error).
func (h *Handler) resolveQueryEngine(connectionID string) (kusto.QueryEngine, bool, error) {
	if connectionID == "" || connectionID == "local" {
		return h.Kusto, true, nil
	}

	if h.ConnMgr == nil {
		return nil, false, fmt.Errorf("connection manager not available")
	}

	engine, err := h.ConnMgr.GetQueryEngine(connectionID)
	if err != nil {
		return nil, false, err
	}

	return engine, false, nil
}

// ListConnections returns all connections (safe info only).
func (h *Handler) ListConnections(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	conns := h.ConnMgr.List()

	if c.Get("HX-Request") != "" {
		return c.Render("components/connections-list", fiber.Map{
			"Connections": conns,
		})
	}

	return c.JSON(conns)
}

// CreateConnection adds a new connection profile.
func (h *Handler) CreateConnection(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	var req struct {
		Type           string `json:"type" form:"type"`
		Name           string `json:"name" form:"name"`
		ClusterURI     string `json:"cluster_uri" form:"cluster_uri"`
		WorkspaceID    string `json:"workspace_id" form:"workspace_id"`
		SubscriptionID string `json:"subscription_id" form:"subscription_id"`
		ResourceGroup  string `json:"resource_group" form:"resource_group"`
		WorkspaceName  string `json:"workspace_name" form:"workspace_name"`
		DataLakeRegion string `json:"datalake_region" form:"datalake_region"`
		TenantID       string `json:"tenant_id" form:"tenant_id"`
		ClientID       string `json:"client_id" form:"client_id"`
	}

	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}

	connType := connections.ConnectionType(req.Type)
	if connType == "" {
		connType = connections.ConnADX
	}

	if req.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "Connection name is required"})
	}

	switch connType {
	case connections.ConnADX:
		if req.ClusterURI == "" {
			return c.Status(400).JSON(fiber.Map{"error": "Cluster URI is required for ADX connections"})
		}
	case connections.ConnSentinel:
		if req.WorkspaceID == "" {
			return c.Status(400).JSON(fiber.Map{"error": "Workspace ID is required for Sentinel connections"})
		}
	case connections.ConnDataLake:
		if req.DataLakeRegion == "" {
			req.DataLakeRegion = "PROD" // default to global endpoint
		}
	case connections.ConnEventHouse:
		if req.ClusterURI == "" {
			return c.Status(400).JSON(fiber.Map{"error": "EventHouse Query URI is required (find it in Fabric portal → EventHouse → Properties)"})
		}
	}

	info, err := h.ConnMgr.Create(connections.CreateOptions{
		Type:           connType,
		Name:           req.Name,
		ClusterURI:     req.ClusterURI,
		WorkspaceID:    req.WorkspaceID,
		SubscriptionID: req.SubscriptionID,
		ResourceGroup:  req.ResourceGroup,
		WorkspaceName:  req.WorkspaceName,
		DataLakeRegion: req.DataLakeRegion,
		TenantID:       req.TenantID,
		ClientID:       req.ClientID,
		AuthMethod:     connections.AuthDeviceCode,
	})
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}

	// For HTMX, re-render the full list
	if c.Get("HX-Request") != "" {
		conns := h.ConnMgr.List()
		c.Set("HX-Trigger", "connectionCreated")
		return c.Render("components/connections-list", fiber.Map{
			"Connections": conns,
		})
	}

	return c.Status(201).JSON(info)
}

// DeleteConnection removes a connection profile.
func (h *Handler) DeleteConnection(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	if err := h.ConnMgr.Delete(id); err != nil {
		return c.Status(404).JSON(fiber.Map{"error": err.Error()})
	}

	if c.Get("HX-Request") != "" {
		conns := h.ConnMgr.List()
		return c.Render("components/connections-list", fiber.Map{
			"Connections": conns,
		})
	}

	return c.JSON(fiber.Map{"status": "deleted"})
}

// AuthenticateConnection initiates device code auth flow.
func (h *Handler) AuthenticateConnection(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	dcResp, err := h.ConnMgr.StartDeviceCodeAuth(id)
	if err != nil {
		log.Printf("Error starting device code auth: %v", err)
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	// Return the device code info for the UI to display
	return c.JSON(fiber.Map{
		"user_code":        dcResp.UserCode,
		"verification_uri": dcResp.VerificationURI,
		"message":          dcResp.Message,
		"expires_in":       dcResp.ExpiresIn,
	})
}

// ConnectionStatus returns the current auth status of a connection.
func (h *Handler) ConnectionStatus(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	conn, ok := h.ConnMgr.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Connection not found"})
	}

	info := conn.ToInfo()

	// If connected, try to fetch databases
	if info.Status == connections.StatusConnected {
		if conn.Type == connections.ConnSentinel {
			info.Databases = []string{"workspace"}
		} else if conn.Type == connections.ConnResourceGraph {
			info.Databases = []string{"resources"}
		} else if conn.Type == connections.ConnDefenderXDR {
			info.Databases = []string{"advanced-hunting"}
		} else if conn.Type == connections.ConnMicrosoftGraph {
			info.Databases = []string{} // Harvester-only — no queryable databases
		} else if conn.Type == connections.ConnDataLake {
			dlClient, err := h.ConnMgr.GetDataLakeClient(id)
			if err != nil {
				log.Printf("Error getting Data Lake client for %s: %v", info.Name, err)
				info.LastError = friendlyConnectionError(err)
				info.Status = "unreachable"
			} else {
				dbs, err := dlClient.ListDatabases()
				if err != nil {
					log.Printf("Error fetching Data Lake databases for %s: %v", info.Name, err)
					info.LastError = friendlyConnectionError(err)
					info.Status = "unreachable"
				} else {
					var dbNames []string
					for _, db := range dbs {
						if db.SupportedDatabaseTier == "Analytics" || db.SentinelWorkspace != nil {
							continue
						}
						dbNames = append(dbNames, db.DatabaseName)
					}
					if dbNames == nil {
						dbNames = []string{}
					}
					info.Databases = dbNames
				}
			}
		} else {
			dbs, err := h.getRemoteDatabases(id)
			if err != nil {
				log.Printf("Error fetching databases for %s: %v", info.Name, err)
				info.LastError = friendlyConnectionError(err)
				info.Status = "unreachable"
			} else {
				info.Databases = dbs
			}
		}
	}

	return c.JSON(info)
}

// DisconnectConnection clears tokens for a connection.
func (h *Handler) DisconnectConnection(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	if err := h.ConnMgr.ClearTokens(id); err != nil {
		return c.Status(404).JSON(fiber.Map{"error": err.Error()})
	}

	if c.Get("HX-Request") != "" {
		conns := h.ConnMgr.List()
		return c.Render("components/connections-list", fiber.Map{
			"Connections": conns,
		})
	}

	return c.JSON(fiber.Map{"status": "disconnected"})
}

// ConnectionDatabases returns the database list for a connection.
func (h *Handler) ConnectionDatabases(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")

	conn, ok := h.ConnMgr.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Connection not found"})
	}

	switch conn.Type {
	case connections.ConnSentinel:
		return c.JSON([]string{"workspace"})

	case connections.ConnResourceGraph:
		return c.JSON([]string{"resources"})

	case connections.ConnDefenderXDR:
		return c.JSON([]string{"advanced-hunting"})

	case connections.ConnMicrosoftGraph:
		return c.JSON([]string{}) // Harvester-only — no queryable databases

	case connections.ConnDataLake:
		dlClient, err := h.ConnMgr.GetDataLakeClient(id)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		dbs, err := dlClient.ListDatabases()
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": friendlyConnectionError(err)})
		}
		// Only show Lake tier databases — Analytics tier databases should be
		// queried through a Sentinel connection instead.
		var dbNames []string
		for _, db := range dbs {
			if db.SupportedDatabaseTier == "Analytics" || db.SentinelWorkspace != nil {
				wsName := ""
				if db.SentinelWorkspace != nil {
					wsName = db.SentinelWorkspace.Name
				}
				log.Printf("[DataLake] Skipping Analytics-tier database %q (workspace: %s) — query via Sentinel connection", db.DatabaseName, wsName)
				continue
			}
			dbNames = append(dbNames, db.DatabaseName)
		}
		if dbNames == nil {
			dbNames = []string{}
		}
		return c.JSON(dbNames)

	default: // ADX
		dbs, err := h.getRemoteDatabases(id)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		return c.JSON(dbs)
	}
}

// ConnectionCapabilities returns the capability set for a connection.
func (h *Handler) ConnectionCapabilities(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	conn, ok := h.ConnMgr.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Connection not found"})
	}

	return c.JSON(conn.Capabilities())
}

// ConnectionTables returns the list of tables for a connection.
// For ADX it runs .show tables; for Sentinel/DataLake it uses the LA metadata API
// and includes category information for grouped display.
func (h *Handler) ConnectionTables(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	conn, ok := h.ConnMgr.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Connection not found"})
	}

	database := c.Query("database", "")
	// Resolve friendly database name to GUID for Fabric EventHouse
	database = h.ConnMgr.ResolveDatabaseName(id, database)

	switch conn.Type {
	case connections.ConnSentinel:
		client, err := h.ConnMgr.GetSentinelClient(id)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		tables, err := client.ListTables()
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		return c.JSON(fiber.Map{
			"type":   "sentinel",
			"tables": tables,
		})

	case connections.ConnDataLake:
		dlClient, err := h.ConnMgr.GetDataLakeClient(id)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		dlTables, err := dlClient.ListTables(database)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": friendlyConnectionError(err)})
		}
		// Convert to the same shape the UI expects: [{Name, Category}]
		type tableEntry struct {
			Name     string `json:"Name"`
			Category string `json:"Category"`
		}
		tables := make([]tableEntry, len(dlTables))
		for i, t := range dlTables {
			cat := t.TableType
			if cat == "" {
				cat = "General"
			}
			tables[i] = tableEntry{Name: t.Name, Category: cat}
		}
		return c.JSON(fiber.Map{
			"type":   "datalake",
			"tables": tables,
		})

	case connections.ConnResourceGraph:
		// Resource Graph has well-known virtual tables
		type tableEntry struct {
			Name     string `json:"name"`
			Category string `json:"category"`
		}
		rgTables := []tableEntry{
			{Name: "Resources", Category: "Core"},
			{Name: "ResourceContainers", Category: "Core"},
			{Name: "AdvisorResources", Category: "Advisor"},
			{Name: "AlertsManagementResources", Category: "Alerts"},
			{Name: "ExtendedLocationResources", Category: "Extended"},
			{Name: "GuestConfigurationResources", Category: "Guest Config"},
			{Name: "HealthResources", Category: "Health"},
			{Name: "IoTSecurityResources", Category: "IoT Security"},
			{Name: "KubernetesConfigurationResources", Category: "Kubernetes"},
			{Name: "MaintenanceResources", Category: "Maintenance"},
			{Name: "PatchAssessmentResources", Category: "Patch"},
			{Name: "PatchInstallationResources", Category: "Patch"},
			{Name: "PolicyResources", Category: "Policy"},
			{Name: "RecoveryServicesResources", Category: "Recovery"},
			{Name: "SecurityResources", Category: "Security"},
			{Name: "ServiceHealthResources", Category: "Service Health"},
			{Name: "SpotResources", Category: "Spot"},
			{Name: "WorkloadMonitorResources", Category: "Workload Monitor"},
		}
		return c.JSON(fiber.Map{
			"type":   "resource-graph",
			"tables": rgTables,
		})

	case connections.ConnDefenderXDR:
		type tableEntry struct {
			Name     string `json:"name"`
			Category string `json:"category"`
		}
		xdrTables := kusto.DefenderXDRTables()
		tables := make([]tableEntry, len(xdrTables))
		for i, t := range xdrTables {
			tables[i] = tableEntry{Name: t.Name, Category: t.Category}
		}
		return c.JSON(fiber.Map{
			"type":   "defender",
			"tables": tables,
		})

	case connections.ConnMicrosoftGraph:
		return c.JSON(fiber.Map{
			"type":   "graph",
			"tables": []string{},
		})

	default: // ADX or EventHouse
		if database == "" {
			return c.Status(400).JSON(fiber.Map{"error": "database query parameter required for ADX connections"})
		}
		var adxClient *kusto.ADXClient
		var adxErr error
		if conn.Type == connections.ConnEventHouse {
			adxClient, adxErr = h.ConnMgr.GetEventHouseClient(id)
		} else {
			adxClient, adxErr = h.ConnMgr.GetADXClient(id)
		}
		if adxErr != nil {
			return c.Status(500).JSON(fiber.Map{"error": adxErr.Error()})
		}
		resp, err := adxClient.ExecuteManagement(database, ".show tables | project TableName")
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		var names []string
		if len(resp.Tables) > 0 {
			for _, row := range resp.Tables[0].Rows {
				if len(row) > 0 {
					if name, ok := row[0].(string); ok {
						names = append(names, name)
					}
				}
			}
		}
		type adxTable struct {
			Name string `json:"name"`
		}
		tables := make([]adxTable, len(names))
		for i, n := range names {
			tables[i] = adxTable{Name: n}
		}
		return c.JSON(fiber.Map{
			"type":   "adx",
			"tables": tables,
		})
	}
}

// ConnectionFunctions returns functions for a given connection.
func (h *Handler) ConnectionFunctions(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	conn, ok := h.ConnMgr.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Connection not found"})
	}

	switch conn.Type {
	case connections.ConnSentinel:
		client, err := h.ConnMgr.GetSentinelClient(id)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
		functions, err := client.ListFunctions()
		if err != nil {
			return c.JSON(fiber.Map{"functions": []interface{}{}}) // non-fatal
		}
		return c.JSON(fiber.Map{"functions": functions})

	default:
		// Defender XDR: functions exist (Built-in, Shared) but are only accessible
		// via the portal's internal proxy (security.microsoft.com/apiproxy/mtp/
		// huntingService/schema/functions) which requires a portal session cookie,
		// not a standard OAuth bearer token. Not exposed on the public API.
		return c.JSON(fiber.Map{"functions": []interface{}{}})
	}
}

// getRemoteDatabases queries an ADX cluster for its database list.
func (h *Handler) getRemoteDatabases(connID string) ([]string, error) {
	conn, ok := h.ConnMgr.Get(connID)
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", connID)
	}

	var client *kusto.ADXClient
	var err error
	if conn.Type == connections.ConnEventHouse {
		client, err = h.ConnMgr.GetEventHouseClient(connID)
	} else {
		client, err = h.ConnMgr.GetADXClient(connID)
	}
	if err != nil {
		return nil, err
	}

	resp, err := client.ExecuteManagement("", ".show databases | project DatabaseName, PrettyName")
	if err != nil {
		return nil, err
	}

	var dbs []string
	if len(resp.Tables) > 0 && len(resp.Tables[0].Rows) > 0 {
		nameMap := make(map[string]string) // PrettyName → GUID (for EventHouse)
		for _, row := range resp.Tables[0].Rows {
			if len(row) > 0 {
				guid, _ := row[0].(string)
				displayName := guid
				// Fabric EventHouse returns GUIDs as DatabaseName; PrettyName has the friendly name
				if len(row) > 1 {
					if pretty, ok := row[1].(string); ok && pretty != "" {
						displayName = pretty
						nameMap[pretty] = guid
					}
				}
				if displayName != "" {
					dbs = append(dbs, displayName)
				}
			}
		}
		// Store the mapping for query-time resolution
		if len(nameMap) > 0 {
			h.ConnMgr.SetDBNameMap(connID, nameMap)
		}
	}

	return dbs, nil
}

// CloneSchema clones all table schemas from an ADX database to a local Kustainer database.
func (h *Handler) CloneSchema(c *fiber.Ctx) error {
	connID := c.Params("id")

	var req struct {
		SourceDatabase string `json:"source_database"`
		TargetDatabase string `json:"target_database"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}
	if req.SourceDatabase == "" || req.TargetDatabase == "" {
		return c.Status(400).JSON(fiber.Map{"error": "source_database and target_database required"})
	}

	// Get ADX client
	engine, _, err := h.resolveQueryEngine(connID)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Cannot resolve connection: " + err.Error()})
	}

	// Fetch schema as CSL script from ADX
	schemaQuery := ".show database " + req.SourceDatabase + " schema as csl script"
	log.Printf("Clone schema: executing %s", schemaQuery)

	result, err := engine.ExecuteManagement(req.SourceDatabase, schemaQuery)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to fetch schema: " + err.Error()})
	}

	// Parse the response — each row contains a management command
	if len(result.Tables) == 0 || len(result.Tables[0].Rows) == 0 {
		return c.JSON(fiber.Map{
			"tables_created":    0,
			"functions_created": 0,
			"errors":            []string{},
			"target_database":   req.TargetDatabase,
			"message":           "No schema found in source database",
		})
	}

	tablesCreated := 0
	functionsCreated := 0
	var errors []string

	for _, row := range result.Tables[0].Rows {
		if len(row) == 0 {
			continue
		}
		cmd, ok := row[0].(string)
		if !ok || cmd == "" {
			continue
		}
		cmd = strings.TrimSpace(cmd)

		// Skip empty lines and comments
		if cmd == "" || strings.HasPrefix(cmd, "//") {
			continue
		}

		// Categorise the command
		isTable := strings.HasPrefix(cmd, ".create-merge table ")
		isFunction := strings.HasPrefix(cmd, ".create-or-alter function")

		// Execute against local Kustainer
		log.Printf("Clone schema: executing command (%d chars): %s", len(cmd), truncate(cmd, 120))
		if _, err := h.Kusto.ExecuteManagement(req.TargetDatabase, cmd); err != nil {
			errMsg := fmt.Sprintf("Command failed: %s — %s", truncate(cmd, 80), err.Error())
			log.Printf("Clone schema error: %s", errMsg)
			errors = append(errors, errMsg)
			continue
		}

		if isTable {
			tablesCreated++
		} else if isFunction {
			functionsCreated++
		}
	}

	log.Printf("Clone schema complete: %d tables, %d functions, %d errors",
		tablesCreated, functionsCreated, len(errors))

	return c.JSON(fiber.Map{
		"tables_created":    tablesCreated,
		"functions_created": functionsCreated,
		"errors":            errors,
		"target_database":   req.TargetDatabase,
	})
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// MgmtAuthenticate starts a device code flow for the Azure Management API scope.
// This is needed for Sentinel management operations (importing analytics rules).
func (h *Handler) MgmtAuthenticate(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	dcResp, err := h.ConnMgr.StartMgmtDeviceCodeAuth(id)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{
		"user_code":        dcResp.UserCode,
		"verification_uri": dcResp.VerificationURI,
		"message":          dcResp.Message,
		"expires_in":       dcResp.ExpiresIn,
	})
}

// MgmtAuthStatus checks whether a management token has been acquired.
func (h *Handler) MgmtAuthStatus(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")
	hasMgmt := h.ConnMgr.HasMgmtToken(id)

	// Try to actually get the token to verify it's valid
	if hasMgmt {
		_, err := h.ConnMgr.GetMgmtAccessToken(id)
		if err != nil {
			return c.JSON(fiber.Map{"status": "auth_required", "has_token": false})
		}
		return c.JSON(fiber.Map{"status": "ready", "has_token": true})
	}

	return c.JSON(fiber.Map{"status": "auth_required", "has_token": false})
}

// UpdateConnection updates mutable fields on an existing connection.
func (h *Handler) UpdateConnection(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	id := c.Params("id")

	var body map[string]string
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request body"})
	}

	// Whitelist allowed fields
	allowed := map[string]bool{
		"name": true, "subscription_id": true,
		"resource_group": true, "workspace_name": true,
	}
	fields := make(map[string]string)
	for k, v := range body {
		if allowed[k] {
			fields[k] = v
		}
	}

	if len(fields) == 0 {
		return c.Status(400).JSON(fiber.Map{"error": "No valid fields to update"})
	}

	if err := h.ConnMgr.UpdateConnectionFields(id, fields); err != nil {
		return c.Status(404).JSON(fiber.Map{"error": err.Error()})
	}

	conn, _ := h.ConnMgr.Get(id)
	return c.JSON(conn.ToInfo())
}
