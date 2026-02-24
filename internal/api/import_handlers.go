// REFACTORED IMPORT HANDLER - DATA SOURCES
// This file contains the data import handlers that use the importer package.
// Supports CSV, TSV, JSON, and Parquet file formats.

package api

import (
	"encoding/json"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/importer"
)

// ImportFile handles file upload and data ingestion for all supported formats.
func (h *Handler) ImportFile(c *fiber.Ctx) error {
	// Parse multipart form
	file, err := c.FormFile("file")
	if err != nil {
		log.Printf("Error reading file: %v", err)
		return c.Status(400).JSON(fiber.Map{
			"error": "No file uploaded",
		})
	}

	database := c.FormValue("database")
	table := c.FormValue("table")
	firstRowHeader := c.FormValue("firstRowHeader") == "true"
	schemaJSON := c.FormValue("schema")

	if database == "" || table == "" {
		return c.Status(400).JSON(fiber.Map{
			"error": "Database and table name are required",
		})
	}

	log.Printf("Import file: %s -> %s.%s (firstRowHeader=%v)",
		file.Filename, database, table, firstRowHeader)

	// Parse schema (may be empty — JSON/Parquet can auto-detect)
	var schema []importer.ColumnSchema
	if schemaJSON != "" {
		if err := json.Unmarshal([]byte(schemaJSON), &schema); err != nil {
			log.Printf("Error parsing schema: %v", err)
			return c.Status(400).JSON(fiber.Map{
				"error": "Invalid schema format",
			})
		}
	}

	// Read file content
	fileHandle, err := file.Open()
	if err != nil {
		log.Printf("Error opening file: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to open uploaded file",
		})
	}
	defer fileHandle.Close()

	fileContent := make([]byte, file.Size)
	if _, err = fileHandle.Read(fileContent); err != nil {
		log.Printf("Error reading file content: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to read file content",
		})
	}

	// Determine file format from extension
	format := detectFormat(file.Filename)

	// Transform data based on format — all paths produce CSV for .ingest inline
	var transformedData string
	var detectedSchema []importer.ColumnSchema

	switch format {
	case "json":
		importService := importer.NewImportService(",")
		transformedData, detectedSchema, err = importService.TransformJSONData(fileContent, schema)
		if err != nil {
			log.Printf("Error transforming JSON data: %v", err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to transform JSON data: " + err.Error(),
			})
		}
		if len(schema) == 0 {
			schema = detectedSchema
		}

	case "parquet":
		importService := importer.NewImportService(",")
		transformedData, detectedSchema, err = importService.TransformParquetData(fileContent, schema)
		if err != nil {
			log.Printf("Error transforming Parquet data: %v", err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to transform Parquet data: " + err.Error(),
			})
		}
		if len(schema) == 0 {
			schema = detectedSchema
		}

	case "csv", "tsv":
		delimiter := ","
		if format == "tsv" {
			delimiter = "\t"
		}
		importService := importer.NewImportService(delimiter)
		transformedData, err = importService.TransformCSVData(
			string(fileContent),
			schema,
			firstRowHeader,
		)
		if err != nil {
			log.Printf("Error transforming CSV data: %v", err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to transform data: " + err.Error(),
			})
		}

	default:
		return c.Status(400).JSON(fiber.Map{
			"error": "Unsupported file format. Supported: CSV, TSV, JSON, Parquet",
		})
	}

	// Check if table exists
	tables, err := h.Kusto.ListTables(database)
	tableExists := false
	if err == nil {
		for _, t := range tables {
			if t.Name == table {
				tableExists = true
				break
			}
		}
	}

	// Create table if needed
	if !tableExists && len(schema) > 0 {
		createCmd := importer.BuildCreateTableCommand(table, schema)
		log.Printf("Creating table with schema: %s", createCmd)

		if _, err := h.Kusto.ExecuteManagement("", createCmd); err != nil {
			log.Printf("Error creating table: %v", err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to create table: " + err.Error(),
			})
		}
	}

	// Build and execute ingest command
	ingestCmd := importer.BuildIngestCommand(table, transformedData)
	log.Printf("Executing ingest command with %d bytes of data", len(ingestCmd))

	result, err := h.Kusto.ExecuteManagement("", ingestCmd)
	if err != nil {
		log.Printf("Error ingesting data: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to ingest data: " + err.Error(),
		})
	}

	log.Printf("Successfully ingested data into %s.%s", database, table)
	return c.JSON(fiber.Map{
		"message": "Data imported successfully",
		"result":  result,
	})
}

// PreviewFile handles server-side file preview for binary formats (Parquet)
// and optionally for JSON. Returns schema + sample rows as JSON.
func (h *Handler) PreviewFile(c *fiber.Ctx) error {
	file, err := c.FormFile("file")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "No file uploaded"})
	}

	fileHandle, err := file.Open()
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to open file"})
	}
	defer fileHandle.Close()

	fileContent := make([]byte, file.Size)
	if _, err = fileHandle.Read(fileContent); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to read file"})
	}

	format := detectFormat(file.Filename)

	switch format {
	case "parquet":
		columns, rows, totalRows, err := importer.PreviewParquet(fileContent, 5)
		if err != nil {
			log.Printf("Error previewing Parquet file: %v", err)
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to preview Parquet file: " + err.Error(),
			})
		}

		return c.JSON(fiber.Map{
			"format":    "parquet",
			"columns":   columns,
			"rows":      rows,
			"totalRows": totalRows,
		})

	case "json":
		parser := importer.NewJSONParser()
		result, err := parser.Parse(fileContent)
		if err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to preview JSON file: " + err.Error(),
			})
		}

		previewRows := result.Rows
		if len(previewRows) > 5 {
			previewRows = previewRows[:5]
		}

		return c.JSON(fiber.Map{
			"format":    "json",
			"columns":   result.Columns,
			"rows":      previewRows,
			"totalRows": len(result.Rows),
		})

	default:
		return c.Status(400).JSON(fiber.Map{
			"error": "Server-side preview only needed for Parquet and JSON files",
		})
	}
}

// detectFormat determines the file format from the filename extension
func detectFormat(filename string) string {
	lower := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(lower, ".json") || strings.HasSuffix(lower, ".jsonl"):
		return "json"
	case strings.HasSuffix(lower, ".parquet"):
		return "parquet"
	case strings.HasSuffix(lower, ".tsv"):
		return "tsv"
	default:
		return "csv"
	}
}

// IngestJSON accepts JSON records and pushes them into a raw table.
// This is the primary data path for external tools, scripts, and plugin harvesters.
//
// POST /api/ingest/:database/:table
// Body: JSON array of records, e.g. [{"UserId":"123","UserName":"alice"}, ...]
//
// The target table should have a `records:dynamic` column (the standard Raw table pattern).
// Records are wrapped and pushed via `.set-or-append` so update policies fire automatically.
func (h *Handler) IngestJSON(c *fiber.Ctx) error {
	database := c.Params("database")
	table := c.Params("table")

	if database == "" || table == "" {
		return c.Status(400).JSON(fiber.Map{"error": "database and table are required"})
	}

	// Read raw body
	body := c.Body()
	if len(body) == 0 {
		return c.Status(400).JSON(fiber.Map{"error": "request body is empty"})
	}

	// Validate it's JSON (array or object)
	var raw json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid JSON: " + err.Error()})
	}

	// Wrap single object in array
	trimmed := strings.TrimSpace(string(raw))
	if trimmed[0] == '{' {
		trimmed = "[" + trimmed + "]"
	}

	// Push via .set-or-append into the Raw table
	// The records column holds the full array — the update policy's mv-expand handles the rest
	cmd := ".set-or-append " + table + " <| print records = dynamic(" + trimmed + ")"

	result, err := h.Kusto.ExecuteManagement(database, cmd)
	if err != nil {
		log.Printf("[Ingest] Error pushing to %s.%s: %v", database, table, err)
		return c.Status(500).JSON(fiber.Map{"error": "ingest failed: " + err.Error()})
	}

	// Count records
	var records interface{}
	_ = json.Unmarshal([]byte(trimmed), &records)
	count := 0
	if arr, ok := records.([]interface{}); ok {
		count = len(arr)
	}

	log.Printf("[Ingest] Pushed %d records into %s.%s", count, database, table)
	return c.JSON(fiber.Map{
		"status":   "ok",
		"database": database,
		"table":    table,
		"records":  count,
		"result":   result,
	})
}
