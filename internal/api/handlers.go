package api

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/history"
	"kustainer-ui/internal/models"
)

// ExecuteQuery executes a KQL query against local Kustainer or a remote ADX connection.
func (h *Handler) ExecuteQuery(c *fiber.Ctx) error {
	var req struct {
		Database     string `json:"database" form:"database"`
		Query        string `json:"query" form:"query"`
		ConnectionID string `json:"connection_id" form:"connection_id"`
	}

	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid request",
		})
	}

	log.Printf("Execute query - Connection: %s, Database: %s, Query: %s", req.ConnectionID, req.Database, req.Query)

	// Resolve friendly database name to GUID for Fabric EventHouse
	if req.ConnectionID != "" {
		req.Database = h.ConnMgr.ResolveDatabaseName(req.ConnectionID, req.Database)
	}

	queryStart := time.Now()

	// Check if this is a management command (starts with .)
	trimmedQuery := strings.TrimSpace(req.Query)
	isManagementCommand := strings.HasPrefix(trimmedQuery, ".")

	// Resolve query engine: local Kustainer or remote ADX
	engine, isLocal, err := h.resolveQueryEngine(req.ConnectionID)
	if err != nil {
		errMsg := err.Error()
		if c.Get("HX-Request") != "" {
			return c.Status(401).Render("components/query-error", fiber.Map{"Error": errMsg})
		}
		return c.Status(401).JSON(fiber.Map{"error": errMsg})
	}

	// SHIM: Rewrite external_table() to externaldata() ONLY for local Kustainer
	if isLocal && !isManagementCommand && strings.Contains(trimmedQuery, "external_table(") {
		log.Printf("Detected external_table() call - attempting to rewrite (local only)")
		rewrittenQuery, err := h.rewriteExternalTableQuery(req.Database, trimmedQuery)
		if err != nil {
			log.Printf("Failed to rewrite external_table() query: %v", err)
		} else {
			log.Printf("Rewrote query to use externaldata()")
			trimmedQuery = rewrittenQuery
		}
	}

	// Execute query
	var result *models.QueryResponse

	if isManagementCommand {
		result, err = engine.ExecuteManagement(req.Database, trimmedQuery)
	} else {
		if req.Database == "" {
			err = fmt.Errorf("database is required for queries")
		} else {
			result, err = engine.ExecuteQuery(req.Database, trimmedQuery)
		}
	}

	if err != nil {
		log.Printf("Error executing query: %v", err)

		// Record failed query in history
		h.recordHistory(req.ConnectionID, "", req.Database, trimmedQuery, queryStart, 0, "error", err.Error())

		if c.Get("HX-Request") != "" {
			return c.Status(400).Render("components/query-error", fiber.Map{
				"Error": err.Error(),
			})
		}

		return c.Status(500).JSON(fiber.Map{
			"error": "Query execution failed: " + err.Error(),
		})
	}

	// Record successful query in history
	rowCount := 0
	for _, t := range result.Tables {
		rowCount += len(t.Rows)
	}
	connName := ""
	if req.ConnectionID != "" && req.ConnectionID != "local" && h.ConnMgr != nil {
		conns := h.ConnMgr.List()
		for _, cn := range conns {
			if cn.ID == req.ConnectionID {
				connName = cn.Name
				break
			}
		}
	} else {
		connName = "Kustainer (local)"
	}
	h.recordHistory(req.ConnectionID, connName, req.Database, trimmedQuery, queryStart, rowCount, "success", "")

	// Post-process: convert complex cell values (maps, slices) to JSON strings for display
	stringifyDynamicCells(result)

	// If HTMX request, render HTML with visualization detection
	if c.Get("HX-Request") != "" {
		// Detect visualization
		hasViz, vizConfig := detectVisualization(result)

		// Detect graph-to-table result
		hasGraph, graphConfig := detectGraphResult(trimmedQuery)

		log.Printf("HTMX Response - HasVisualization: %v, HasGraphResult: %v, VizConfig: %+v", hasViz, hasGraph, vizConfig)

		// Filter out visualization/metadata tables if not a management command
		if !isManagementCommand {
			filterResultTables(result)
		}

		// Check for truncated results
		truncationWarning := ""
		for _, table := range result.Tables {
			if table.Truncated && len(table.Exceptions) > 0 {
				msg := table.Exceptions[0]
				// Extract just the first sentence before the stack trace
				if idx := strings.Index(msg, ". ["); idx > 0 {
					msg = msg[:idx+1]
				} else if idx := strings.Index(msg, ".. "); idx > 0 {
					msg = msg[:idx+1]
				}
				truncationWarning = msg
				break
			}
		}

		return c.Render("components/query-results", fiber.Map{
			"Results":           result,
			"HasVisualization":  hasViz,
			"VizConfig":         vizConfig,
			"HasGraphResult":    hasGraph,
			"GraphConfig":       graphConfig,
			"TruncationWarning": truncationWarning,
		})
	}

	return c.JSON(result)
}

// rather than Go's native map[key:value] format.
func stringifyDynamicCells(result *models.QueryResponse) {
	if result == nil {
		return
	}
	for _, table := range result.Tables {
		for rowIdx, row := range table.Rows {
			for cellIdx, cell := range row {
				switch cell.(type) {
				case map[string]interface{}, []interface{}:
					b, err := json.Marshal(cell)
					if err == nil {
						table.Rows[rowIdx][cellIdx] = string(b)
					}
				}
			}
		}
	}
}

// recordHistory adds a query execution entry to the history store.
func (h *Handler) recordHistory(connID, connName, database, query string, start time.Time, rowCount int, status, errMsg string) {
	if h.History == nil {
		return
	}
	h.History.Add(history.Entry{
		Query:          query,
		Database:       database,
		ConnectionID:   connID,
		ConnectionName: connName,
		DurationMs:     time.Since(start).Milliseconds(),
		RowCount:       rowCount,
		Status:         status,
		ErrorMessage:   errMsg,
	})
}
