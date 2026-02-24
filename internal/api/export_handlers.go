package api

import (
	"fmt"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/importer"
)

// ExportToLocal executes a source query and ingests the results into a local Kustainer table.
func (h *Handler) ExportToLocal(c *fiber.Ctx) error {
	var req struct {
		SourceQuery      string `json:"source_query"`
		SourceDatabase   string `json:"source_database"`
		SourceConnection string `json:"source_connection_id"`
		TargetDatabase   string `json:"target_database"`
		TargetTable      string `json:"target_table"`
		CreateIfMissing  bool   `json:"create_if_missing"`
	}

	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}

	if req.SourceQuery == "" || req.TargetDatabase == "" || req.TargetTable == "" {
		return c.Status(400).JSON(fiber.Map{"error": "source_query, target_database, and target_table are required"})
	}

	log.Printf("Export to local: %s/%s → local/%s.%s", req.SourceConnection, req.SourceDatabase, req.TargetDatabase, req.TargetTable)

	// 1. Execute source query
	engine, _, err := h.resolveQueryEngine(req.SourceConnection)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Cannot resolve source connection: " + err.Error()})
	}

	result, err := engine.ExecuteQuery(req.SourceDatabase, req.SourceQuery)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Source query failed: " + err.Error()})
	}

	// Find the primary data table (skip metadata tables)
	var dataTable *struct {
		Columns []struct{ Name, Type string }
		Rows    [][]interface{}
	}
	for _, t := range result.Tables {
		if t.TableName == "PrimaryResult" || t.TableName == "" || !strings.HasPrefix(t.TableName, "@") {
			cols := make([]struct{ Name, Type string }, len(t.Columns))
			for i, col := range t.Columns {
				cols[i] = struct{ Name, Type string }{col.Name, mapADXType(col.DataType, col.Type)}
			}
			dataTable = &struct {
				Columns []struct{ Name, Type string }
				Rows    [][]interface{}
			}{cols, t.Rows}
			break
		}
	}

	if dataTable == nil || len(dataTable.Rows) == 0 {
		return c.JSON(fiber.Map{
			"rows_exported": 0,
			"table_created": false,
			"message":       "Source query returned no data",
		})
	}

	log.Printf("Source returned %d columns, %d rows", len(dataTable.Columns), len(dataTable.Rows))

	// 2. Create target table if needed
	tableCreated := false
	if req.CreateIfMissing {
		// Build schema for .create-merge (idempotent — creates or adds columns)
		schemaParts := make([]string, len(dataTable.Columns))
		for i, col := range dataTable.Columns {
			schemaParts[i] = fmt.Sprintf("%s: %s", escapeKQLName(col.Name), col.Type)
		}
		createCmd := fmt.Sprintf(".create-merge table %s (%s)", escapeKQLName(req.TargetTable), strings.Join(schemaParts, ", "))

		log.Printf("Creating/merging table: %s", createCmd)
		if _, err := h.Kusto.ExecuteManagement(req.TargetDatabase, createCmd); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": "Failed to create table: " + err.Error()})
		}
		tableCreated = true
	}

	// 3. Ingest rows in batches
	const batchSize = 500
	totalIngested := 0

	for start := 0; start < len(dataTable.Rows); start += batchSize {
		end := start + batchSize
		if end > len(dataTable.Rows) {
			end = len(dataTable.Rows)
		}
		batch := dataTable.Rows[start:end]

		csvLines := make([]string, len(batch))
		for i, row := range batch {
			csvLines[i] = rowToCSV(row)
		}
		csvData := strings.Join(csvLines, "\n")

		ingestCmd := importer.BuildIngestCommand(req.TargetTable, csvData)
		if _, err := h.Kusto.ExecuteManagement(req.TargetDatabase, ingestCmd); err != nil {
			log.Printf("Ingest batch %d-%d failed: %v", start, end, err)
			return c.Status(500).JSON(fiber.Map{
				"error":         fmt.Sprintf("Ingest failed at row %d: %s", start, err.Error()),
				"rows_exported": totalIngested,
				"table_created": tableCreated,
			})
		}
		totalIngested += len(batch)
	}

	log.Printf("Export complete: %d rows → %s.%s", totalIngested, req.TargetDatabase, req.TargetTable)

	return c.JSON(fiber.Map{
		"rows_exported":   totalIngested,
		"table_created":   tableCreated,
		"target_database": req.TargetDatabase,
		"target_table":    req.TargetTable,
	})
}

// mapADXType normalises ADX column types to Kustainer-compatible types.
// ADX responses use DataType ("System.String") or ColumnType ("string").
func mapADXType(dataType, colType string) string {
	// Prefer ColumnType if present (already KQL type name)
	if colType != "" {
		return normaliseKQLType(colType)
	}
	// Map .NET type names
	switch dataType {
	case "System.String":
		return "string"
	case "System.DateTime":
		return "datetime"
	case "System.Int32":
		return "int"
	case "System.Int64":
		return "long"
	case "System.Double":
		return "real"
	case "System.Boolean":
		return "bool"
	case "System.Guid":
		return "guid"
	case "System.TimeSpan":
		return "timespan"
	case "System.Object", "System.SByte":
		return "dynamic"
	default:
		return "string"
	}
}

func normaliseKQLType(t string) string {
	switch strings.ToLower(t) {
	case "string", "datetime", "int", "long", "real", "bool", "guid", "timespan", "dynamic", "decimal":
		return strings.ToLower(t)
	case "int32":
		return "int"
	case "int64":
		return "long"
	case "double", "float":
		return "real"
	case "boolean":
		return "bool"
	default:
		return "string"
	}
}

// escapeKQLName wraps identifiers that contain special characters.
func escapeKQLName(name string) string {
	// Valid unquoted: starts with letter/underscore, contains only letters/digits/underscores
	for i, ch := range name {
		if i == 0 {
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_') {
				return "['" + name + "']"
			}
		} else {
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_') {
				return "['" + name + "']"
			}
		}
	}
	return name
}

// rowToCSV converts a single result row to a CSV line suitable for .ingest inline.
func rowToCSV(row []interface{}) string {
	fields := make([]string, len(row))
	for i, val := range row {
		fields[i] = escapeCSVField(val)
	}
	return strings.Join(fields, ",")
}

func escapeCSVField(val interface{}) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case float64:
		// JSON numbers come as float64 — output as int if whole number
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%g", v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	case string:
		// Escape quotes and wrap if the field contains commas, quotes, or newlines
		if strings.ContainsAny(v, ",\"\n\r") {
			return "\"" + strings.ReplaceAll(v, "\"", "\"\"") + "\""
		}
		return v
	default:
		s := fmt.Sprintf("%v", v)
		if strings.ContainsAny(s, ",\"\n\r") {
			return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
		}
		return s
	}
}
