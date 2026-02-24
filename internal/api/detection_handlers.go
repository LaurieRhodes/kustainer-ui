package api

import (
	"fmt"
	"log"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/connections"
	"kustainer-ui/internal/detections"
)

// ListDetections returns all detection rules.
func (h *Handler) ListDetections(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.JSON([]detections.DetectionRule{})
	}
	return c.JSON(h.Detections.List())
}

// GetDetection returns a single detection rule.
func (h *Handler) GetDetection(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.Status(404).JSON(fiber.Map{"error": "Not found"})
	}
	rule, ok := h.Detections.Get(c.Params("id"))
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Not found"})
	}
	return c.JSON(rule)
}

// CreateDetection creates a new detection rule.
func (h *Handler) CreateDetection(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Detection store not initialized"})
	}
	var r detections.DetectionRule
	if err := c.BodyParser(&r); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}
	if r.Name == "" || r.Query == "" {
		return c.Status(400).JSON(fiber.Map{"error": "Name and query required"})
	}
	return c.Status(201).JSON(h.Detections.Create(r))
}

// UpdateDetection modifies an existing detection rule.
func (h *Handler) UpdateDetection(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Detection store not initialized"})
	}
	var r detections.DetectionRule
	if err := c.BodyParser(&r); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}
	updated, ok := h.Detections.Update(c.Params("id"), r)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Not found"})
	}
	return c.JSON(updated)
}

// DeleteDetection removes a detection rule.
func (h *Handler) DeleteDetection(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Detection store not initialized"})
	}
	if !h.Detections.Delete(c.Params("id")) {
		return c.Status(404).JSON(fiber.Map{"error": "Not found"})
	}
	return c.JSON(fiber.Map{"deleted": true})
}

// RunDetectionTests executes test cases for a detection rule.
func (h *Handler) RunDetectionTests(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Detection store not initialized"})
	}

	id := c.Params("id")
	rule, ok := h.Detections.Get(id)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Not found"})
	}

	database := rule.Database
	if database == "" {
		database = c.Query("database", "")
	}
	if database == "" {
		return c.Status(400).JSON(fiber.Map{"error": "No database specified"})
	}

	type TestResult struct {
		TestID string `json:"test_id"`
		Name   string `json:"name"`
		Status string `json:"status"`
		Result string `json:"result"`
		Rows   int    `json:"rows"`
	}

	var results []TestResult

	for _, tc := range rule.TestCases {
		// Run setup query if provided
		if tc.SetupQuery != "" {
			log.Printf("Detection test %s: running setup query", tc.Name)
			if _, err := h.Kusto.ExecuteManagement(database, tc.SetupQuery); err != nil {
				status := "fail"
				result := "Setup failed: " + err.Error()
				h.Detections.UpdateTestStatus(id, tc.ID, status, result)
				results = append(results, TestResult{tc.ID, tc.Name, status, result, 0})
				continue
			}
		}

		// Run detection query
		log.Printf("Detection test %s: running detection query", tc.Name)
		queryResult, err := h.Kusto.ExecuteQuery(database, rule.Query)
		if err != nil {
			status := "fail"
			result := "Query failed: " + err.Error()
			h.Detections.UpdateTestStatus(id, tc.ID, status, result)
			results = append(results, TestResult{tc.ID, tc.Name, status, result, 0})
			continue
		}

		// Count result rows
		rowCount := 0
		if len(queryResult.Tables) > 0 {
			rowCount = len(queryResult.Tables[0].Rows)
		}

		// Evaluate expected rows
		status := "pass"
		result := fmt.Sprintf("%d rows returned", rowCount)

		if tc.ExpectedRows == -1 {
			// Expect any rows > 0
			if rowCount == 0 {
				status = "fail"
				result = "Expected rows > 0, got 0"
			}
		} else if tc.ExpectedRows >= 0 {
			if rowCount != tc.ExpectedRows {
				status = "fail"
				result = fmt.Sprintf("Expected %d rows, got %d", tc.ExpectedRows, rowCount)
			}
		}

		// Check expected columns if specified and rows exist
		if status == "pass" && len(tc.ExpectedColumns) > 0 && rowCount > 0 && len(queryResult.Tables) > 0 {
			table := queryResult.Tables[0]
			colIndex := make(map[string]int)
			for i, col := range table.Columns {
				colIndex[col.Name] = i
			}
			for colName, expectedVal := range tc.ExpectedColumns {
				idx, exists := colIndex[colName]
				if !exists {
					status = "fail"
					result += fmt.Sprintf("; column '%s' not found", colName)
					continue
				}
				actualVal := fmt.Sprintf("%v", table.Rows[0][idx])
				if actualVal != expectedVal {
					status = "fail"
					result += fmt.Sprintf("; %s: expected '%s', got '%s'", colName, expectedVal, actualVal)
				}
			}
		}

		h.Detections.UpdateTestStatus(id, tc.ID, status, result)
		results = append(results, TestResult{tc.ID, tc.Name, status, result, rowCount})
	}

	// Count pass/fail
	passed := 0
	failed := 0
	for _, r := range results {
		if r.Status == "pass" {
			passed++
		} else {
			failed++
		}
	}

	return c.JSON(fiber.Map{
		"results": results,
		"passed":  passed,
		"failed":  failed,
		"total":   len(results),
	})
}

// ExportSentinelRule exports a detection rule as a Sentinel analytics rule ARM template fragment.
func (h *Handler) ExportSentinelRule(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Detection store not initialized"})
	}

	rule, ok := h.Detections.Get(c.Params("id"))
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Not found"})
	}

	// Build Sentinel analytics rule structure, using stored deployment spec where available
	qf := rule.QueryFrequency
	if qf == "" {
		qf = "PT5H"
	}
	qp := rule.QueryPeriod
	if qp == "" {
		qp = "PT5H"
	}
	trigOp := rule.TriggerOperator
	if trigOp == "" {
		trigOp = "GreaterThan"
	}
	sd := rule.SuppressionDuration
	if sd == "" {
		sd = "PT5H"
	}

	template := fiber.Map{
		"type":       "Microsoft.SecurityInsights/alertRules",
		"apiVersion": "2024-03-01",
		"kind":       "Scheduled",
		"properties": fiber.Map{
			"displayName":         rule.Name,
			"description":         rule.Description,
			"severity":            rule.Severity,
			"query":               rule.Query,
			"queryFrequency":      qf,
			"queryPeriod":         qp,
			"triggerOperator":     trigOp,
			"triggerThreshold":    rule.TriggerThreshold,
			"suppressionDuration": sd,
			"suppressionEnabled":  rule.SuppressionEnabled,
			"tactics":             rule.MitreTactics,
			"techniques":          rule.MitreTechniques,
			"enabled":             true,
		},
	}

	// Add entity mappings if present
	if len(rule.EntityMappings) > 0 {
		template["properties"].(fiber.Map)["entityMappings"] = rule.EntityMappings
	}
	if len(rule.CustomDetails) > 0 {
		template["properties"].(fiber.Map)["customDetails"] = rule.CustomDetails
	}
	if rule.EventGrouping != "" {
		template["properties"].(fiber.Map)["eventGroupingSettings"] = fiber.Map{
			"aggregationKind": rule.EventGrouping,
		}
	}

	return c.JSON(template)
}

// ListSentinelRules retrieves analytics rules from a Sentinel connection via the Management API.
func (h *Handler) ListSentinelRules(c *fiber.Ctx) error {
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	connID := c.Params("connId")
	conn, ok := h.ConnMgr.Get(connID)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Connection not found"})
	}

	if conn.Type != connections.ConnSentinel {
		return c.Status(400).JSON(fiber.Map{"error": "Only Sentinel connections support analytics rule import"})
	}

	// Check ARM resource fields are configured
	if conn.SubscriptionID == "" || conn.ResourceGroup == "" || conn.WorkspaceName == "" {
		return c.Status(400).JSON(fiber.Map{
			"error":   "Sentinel connection missing ARM resource details",
			"details": "Update the connection with Subscription ID, Resource Group, and Workspace Name to enable rule import",
		})
	}

	// Get the management client (will fail if no management token)
	mgmtClient, err := h.ConnMgr.GetSentinelMgmtClient(connID)
	if err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error":   "Management authentication required",
			"details": err.Error(),
		})
	}

	// Fetch all analytics rules
	rules, err := mgmtClient.ListAnalyticsRules()
	if err != nil {
		log.Printf("Error fetching Sentinel analytics rules for %s: %v", conn.Name, err)
		return c.Status(502).JSON(fiber.Map{"error": "Failed to fetch analytics rules: " + err.Error()})
	}

	// Get already-imported IDs to mark them
	importedIDs := map[string]bool{}
	if h.Detections != nil {
		importedIDs = h.Detections.ImportedSentinelRuleIDs()
	}

	// Build response — only include Scheduled rules (the ones with KQL queries)
	type RuleSummary struct {
		ID              string   `json:"id"` // ARM resource name (GUID)
		DisplayName     string   `json:"display_name"`
		Description     string   `json:"description"`
		Severity        string   `json:"severity"`
		Enabled         bool     `json:"enabled"`
		Kind            string   `json:"kind"`
		Tactics         []string `json:"tactics"`
		Techniques      []string `json:"techniques"`
		QueryPreview    string   `json:"query_preview"` // First 200 chars of query
		QueryFrequency  string   `json:"query_frequency"`
		QueryPeriod     string   `json:"query_period"`
		TemplateName    string   `json:"template_name,omitempty"`
		LastModified    string   `json:"last_modified"`
		AlreadyImported bool     `json:"already_imported"`
	}

	var summaries []RuleSummary
	for _, r := range rules {
		// Only include rules that have KQL queries (Scheduled, NRT)
		if r.Properties.Query == "" {
			continue
		}

		preview := r.Properties.Query
		if len(preview) > 200 {
			preview = preview[:200] + "..."
		}

		summaries = append(summaries, RuleSummary{
			ID:              r.Name,
			DisplayName:     r.Properties.DisplayName,
			Description:     r.Properties.Description,
			Severity:        r.Properties.Severity,
			Enabled:         r.Properties.Enabled,
			Kind:            r.Kind,
			Tactics:         r.Properties.Tactics,
			Techniques:      r.Properties.Techniques,
			QueryPreview:    preview,
			QueryFrequency:  r.Properties.QueryFrequency,
			QueryPeriod:     r.Properties.QueryPeriod,
			TemplateName:    r.Properties.AlertRuleTemplateName,
			LastModified:    r.Properties.LastModifiedUtc,
			AlreadyImported: importedIDs[r.Name],
		})
	}

	return c.JSON(fiber.Map{
		"rules":      summaries,
		"total":      len(summaries),
		"connection": conn.Name,
		"workspace":  conn.WorkspaceName,
	})
}

// ImportSentinelRules imports selected analytics rules from a Sentinel connection.
func (h *Handler) ImportSentinelRules(c *fiber.Ctx) error {
	if h.Detections == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Detection store not initialized"})
	}
	if h.ConnMgr == nil {
		return c.Status(500).JSON(fiber.Map{"error": "Connection manager not initialized"})
	}

	var req struct {
		ConnectionID string   `json:"connection_id"`
		RuleIDs      []string `json:"rule_ids"` // Sentinel rule GUIDs to import
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if req.ConnectionID == "" || len(req.RuleIDs) == 0 {
		return c.Status(400).JSON(fiber.Map{"error": "connection_id and rule_ids are required"})
	}

	conn, ok := h.ConnMgr.Get(req.ConnectionID)
	if !ok {
		return c.Status(404).JSON(fiber.Map{"error": "Connection not found"})
	}
	if conn.Type != connections.ConnSentinel {
		return c.Status(400).JSON(fiber.Map{"error": "Only Sentinel connections support analytics rule import"})
	}

	mgmtClient, err := h.ConnMgr.GetSentinelMgmtClient(req.ConnectionID)
	if err != nil {
		return c.Status(401).JSON(fiber.Map{
			"error":   "Management authentication required",
			"details": err.Error(),
		})
	}

	// Skip already-imported rules
	importedIDs := h.Detections.ImportedSentinelRuleIDs()
	var toImport []string
	var skipped int
	for _, rid := range req.RuleIDs {
		if importedIDs[rid] {
			skipped++
		} else {
			toImport = append(toImport, rid)
		}
	}

	if len(toImport) == 0 {
		return c.JSON(fiber.Map{
			"imported": 0,
			"skipped":  skipped,
			"message":  "All selected rules have already been imported",
		})
	}

	// Fetch full rules from Sentinel (need full details including entity mappings)
	var converted []detections.DetectionRule
	var errors []string

	for _, rid := range toImport {
		rule, err := mgmtClient.GetAnalyticsRule(rid)
		if err != nil {
			log.Printf("Error fetching Sentinel rule %s: %v", rid, err)
			errors = append(errors, fmt.Sprintf("%s: %s", rid, err.Error()))
			continue
		}
		det := detections.FromSentinelRule(*rule, req.ConnectionID, conn.Name)
		converted = append(converted, det)
	}

	// Bulk import
	count := h.Detections.BulkImport(converted)

	result := fiber.Map{
		"imported": count,
		"skipped":  skipped,
		"total":    len(req.RuleIDs),
	}
	if len(errors) > 0 {
		result["errors"] = errors
	}

	log.Printf("Imported %d Sentinel analytics rules from %s (skipped %d, errors %d)", count, conn.Name, skipped, len(errors))
	return c.Status(201).JSON(result)
}
