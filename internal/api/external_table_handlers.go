package api

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// ListExternalTables returns external tables for a database.
func (h *Handler) ListExternalTables(c *fiber.Ctx) error {
	dbName := c.Params("name")

	log.Printf("Fetching external tables for database: %s", dbName)

	result, err := h.Kusto.ExecuteQuery(dbName, ".show external tables")
	if err != nil {
		log.Printf("Error listing external tables for %s: %v", dbName, err)
		return c.JSON([]map[string]string{})
	}

	externalTables := []map[string]string{}
	if len(result.Tables) > 0 && len(result.Tables[0].Rows) > 0 {
		for _, row := range result.Tables[0].Rows {
			if len(row) > 0 {
				tableName := fmt.Sprintf("%v", row[0])
				externalTables = append(externalTables, map[string]string{
					"Name": tableName,
				})
			}
		}
	}

	log.Printf("Found %d external tables in database %s", len(externalTables), dbName)
	return c.JSON(externalTables)
}

// rewriteExternalTableQuery rewrites external_table() calls to externaldata()
func (h *Handler) rewriteExternalTableQuery(database, query string) (string, error) {
	// Extract table name from external_table("TableName") or external_table('TableName')
	tableName := ""
	if strings.Contains(query, `external_table("`) {
		start := strings.Index(query, `external_table("`) + len(`external_table("`)
		end := strings.Index(query[start:], `"`)
		if end > 0 {
			tableName = query[start : start+end]
		}
	} else if strings.Contains(query, `external_table('`) {
		start := strings.Index(query, `external_table('`) + len(`external_table('`)
		end := strings.Index(query[start:], `'`)
		if end > 0 {
			tableName = query[start : start+end]
		}
	}

	if tableName == "" {
		return "", fmt.Errorf("could not extract table name from external_table() call")
	}

	log.Printf("Extracted table name: %s", tableName)

	// Get external table metadata
	result, err := h.Kusto.ExecuteQuery(database, fmt.Sprintf(".show external table %s", tableName))
	if err != nil {
		return "", fmt.Errorf("failed to get external table metadata: %w", err)
	}

	if len(result.Tables) == 0 || len(result.Tables[0].Rows) == 0 {
		return "", fmt.Errorf("external table %s not found", tableName)
	}

	// Parse connection strings and properties from metadata
	row := result.Tables[0].Rows[0]
	var connectionStrings []string
	var properties map[string]interface{}

	// ConnectionStrings is at index 5
	if len(row) > 5 {
		if connStrs, ok := row[5].([]interface{}); ok {
			for _, cs := range connStrs {
				if str, ok := cs.(string); ok {
					connectionStrings = append(connectionStrings, str)
				}
			}
		}
	}

	// Properties is at index 4
	if len(row) > 4 {
		if propsStr, ok := row[4].(string); ok {
			json.Unmarshal([]byte(propsStr), &properties)
		}
	}

	if len(connectionStrings) == 0 {
		return "", fmt.Errorf("no connection strings found for external table %s", tableName)
	}

	// Get table schema
	schemaResult, err := h.Kusto.ExecuteQuery(database, fmt.Sprintf(".show external table %s schema as json", tableName))
	if err != nil {
		return "", fmt.Errorf("failed to get schema: %w", err)
	}

	// Build schema string for externaldata
	schema := ""
	if len(schemaResult.Tables) > 0 && len(schemaResult.Tables[0].Rows) > 0 {
		if len(schemaResult.Tables[0].Rows[0]) > 1 {
			if schemaJSON, ok := schemaResult.Tables[0].Rows[0][1].(string); ok {
				var schemaObj map[string]interface{}
				if err := json.Unmarshal([]byte(schemaJSON), &schemaObj); err == nil {
					if columns, ok := schemaObj["OrderedColumns"].([]interface{}); ok {
						schemaParts := []string{}
						for _, col := range columns {
							if colMap, ok := col.(map[string]interface{}); ok {
								name := colMap["Name"].(string)
								ctype := colMap["CslType"].(string)
								schemaParts = append(schemaParts, fmt.Sprintf("%s:%s", name, ctype))
							}
						}
						schema = strings.Join(schemaParts, ", ")
					}
				}
			}
		}
	}

	if schema == "" {
		return "", fmt.Errorf("could not determine schema for table %s", tableName)
	}

	log.Printf("Parsed schema: %s", schema)

	// Determine format and options
	format := "csv"
	ignoreFirst := false
	if props, ok := properties["Format"].(string); ok {
		format = strings.ToLower(props)
	}
	if headers, ok := properties["IncludeHeaders"].(string); ok {
		ignoreFirst = strings.ToLower(headers) == "firstfile"
	}

	// Build externaldata query
	withClause := fmt.Sprintf(`with (format="%s"`, format)
	if ignoreFirst {
		withClause += `, ignoreFirstRecord=true`
	}
	withClause += `)`

	externalDataCall := fmt.Sprintf("externaldata(%s)\n[\n    h@'%s'\n]\n%s",
		schema,
		connectionStrings[0],
		withClause)

	// Replace external_table(...) with externaldata(...)
	rewritten := strings.Replace(query,
		fmt.Sprintf(`external_table("%s")`, tableName),
		externalDataCall, 1)
	rewritten = strings.Replace(rewritten,
		fmt.Sprintf(`external_table('%s')`, tableName),
		externalDataCall, 1)

	return rewritten, nil
}

// GetRecentImports returns recent import history.
func (h *Handler) GetRecentImports(c *fiber.Ctx) error {
	// TODO: Implement import history tracking
	// For now, return empty list
	imports := []fiber.Map{}

	if c.Get("HX-Request") != "" {
		return c.Render("components/recent-imports", fiber.Map{
			"Imports": imports,
		})
	}

	return c.JSON(imports)
}

// GetImportForm renders the import form modal.
func (h *Handler) GetImportForm(c *fiber.Ctx) error {
	databases, _ := h.Kusto.ListDatabases()

	return c.Render("components/import-form", fiber.Map{
		"Databases": databases,
	})
}

// NOTE: ImportFile has been moved to import_handlers.go
// All CSV/DateTime helper functions have been moved to internal/importer package

// GetAllExternalTables returns all external tables across all databases.
func (h *Handler) GetAllExternalTables(c *fiber.Ctx) error {
	databases, err := h.Kusto.ListDatabases()
	if err != nil {
		log.Printf("Error listing databases: %v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to list databases",
		})
	}

	allExternalTables := []fiber.Map{}

	for _, db := range databases {
		result, err := h.Kusto.ExecuteQuery(db.Name, ".show external tables")
		if err != nil {
			log.Printf("Error listing external tables for %s: %v", db.Name, err)
			continue
		}

		if len(result.Tables) > 0 && len(result.Tables[0].Rows) > 0 {
			for _, row := range result.Tables[0].Rows {
				if len(row) > 0 {
					tableName := fmt.Sprintf("%v", row[0])
					connectionString := ""
					if len(row) > 5 {
						if connStrs, ok := row[5].([]interface{}); ok && len(connStrs) > 0 {
							if str, ok := connStrs[0].(string); ok {
								connectionString = str
							}
						}
					}

					allExternalTables = append(allExternalTables, fiber.Map{
						"Database":         db.Name,
						"TableName":        tableName,
						"ConnectionString": connectionString,
					})
				}
			}
		}
	}

	if c.Get("HX-Request") != "" {
		return c.Render("components/external-tables-list", fiber.Map{
			"ExternalTables": allExternalTables,
			"Databases":      databases,
		})
	}

	return c.JSON(allExternalTables)
}

// CreateExternalTable creates a new external table.
func (h *Handler) CreateExternalTable(c *fiber.Ctx) error {
	var req struct {
		Database string            `json:"database"`
		Name     string            `json:"name"`
		Format   string            `json:"format"`
		FilePath string            `json:"filePath"`
		Columns  []json.RawMessage `json:"columns"`
	}

	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
	}

	// Validate table name (alphanumeric and underscores only)
	validName := regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	if !validName.MatchString(req.Name) {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid table name. Use letters, numbers, and underscores only."})
	}

	if req.Database == "" || req.FilePath == "" || len(req.Columns) == 0 {
		return c.Status(400).JSON(fiber.Map{"error": "Database, file path, and columns are required"})
	}

	// Build schema from columns
	type colDef struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	schemaParts := []string{}
	for _, raw := range req.Columns {
		var col colDef
		if err := json.Unmarshal(raw, &col); err != nil {
			continue
		}
		schemaParts = append(schemaParts, fmt.Sprintf("%s:%s", col.Name, col.Type))
	}

	if len(schemaParts) == 0 {
		return c.Status(400).JSON(fiber.Map{"error": "At least one valid column is required"})
	}

	schema := strings.Join(schemaParts, ", ")

	// Build the container-side file path
	containerPath := fmt.Sprintf("file:///data/external/%s", req.FilePath)

	// Determine format
	format := strings.ToLower(req.Format)
	if format == "" {
		format = "csv"
	}

	// Build options
	options := ""
	if format == "csv" {
		options = ` with (includeHeaders="FirstFile")`
	}

	cmd := fmt.Sprintf(`.create external table %s (%s) kind=storage dataformat=%s ( @"%s" )%s`,
		req.Name, schema, format, containerPath, options)

	log.Printf("Creating external table: %s", cmd)

	_, err := h.Kusto.ExecuteManagement("", cmd)
	if err != nil {
		log.Printf("Error creating external table: %v", err)
		return c.Status(500).JSON(fiber.Map{"error": fmt.Sprintf("Failed to create external table: %v", err)})
	}

	return c.JSON(fiber.Map{"success": true, "name": req.Name})
}

// DropExternalTable drops an external table.
func (h *Handler) DropExternalTable(c *fiber.Ctx) error {
	database := c.Params("database")
	name := c.Params("name")

	if database == "" || name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "Database and table name are required"})
	}

	// Validate table name
	validName := regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	if !validName.MatchString(name) {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid table name"})
	}

	cmd := fmt.Sprintf(".drop external table %s", name)
	log.Printf("Dropping external table: %s in database %s", name, database)

	_, err := h.Kusto.ExecuteManagement("", cmd)
	if err != nil {
		log.Printf("Error dropping external table: %v", err)
		return c.Status(500).JSON(fiber.Map{"error": fmt.Sprintf("Failed to drop external table: %v", err)})
	}

	return c.JSON(fiber.Map{"success": true})
}

// ListExternalFiles returns files available in the shared external data directory.
func (h *Handler) ListExternalFiles(c *fiber.Ctx) error {
	externalDir := ""
	if h.Config != nil && h.Config.SharedDataPath != "" {
		externalDir = filepath.Join(h.Config.SharedDataPath, "external")
	}

	if externalDir == "" {
		// Fallback: try common paths
		home, _ := os.UserHomeDir()
		externalDir = filepath.Join(home, ".kustainer", "external")
	}

	files := []fiber.Map{}

	entries, err := os.ReadDir(externalDir)
	if err != nil {
		log.Printf("Could not read external directory %s: %v", externalDir, err)
		return c.JSON(files)
	}

	supportedExts := map[string]string{
		".csv":     "CSV",
		".tsv":     "TSV",
		".json":    "JSON",
		".parquet": "Parquet",
		".avro":    "Avro",
		".orc":     "ORC",
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if format, ok := supportedExts[ext]; ok {
			info, _ := entry.Info()
			size := int64(0)
			if info != nil {
				size = info.Size()
			}
			files = append(files, fiber.Map{
				"name":   entry.Name(),
				"format": format,
				"size":   size,
			})
		}
	}

	return c.JSON(files)
}

// UploadExternalFile handles uploading a file to the shared external data directory.
func (h *Handler) UploadExternalFile(c *fiber.Ctx) error {
	file, err := c.FormFile("file")
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "No file provided"})
	}

	// Validate extension
	supportedExts := map[string]bool{
		".csv": true, ".tsv": true, ".json": true,
		".parquet": true, ".avro": true, ".orc": true,
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !supportedExts[ext] {
		return c.Status(400).JSON(fiber.Map{"error": "Unsupported file type. Use CSV, TSV, JSON, Parquet, Avro, or ORC."})
	}

	// Sanitize filename: only allow alphanumeric, dash, underscore, dot
	safeName := regexp.MustCompile(`[^a-zA-Z0-9._-]`).ReplaceAllString(file.Filename, "_")
	if safeName == "" || safeName[0] == '.' {
		safeName = "data" + ext
	}

	// Determine external directory
	externalDir := ""
	if h.Config != nil && h.Config.SharedDataPath != "" {
		externalDir = filepath.Join(h.Config.SharedDataPath, "external")
	}
	if externalDir == "" {
		home, _ := os.UserHomeDir()
		externalDir = filepath.Join(home, ".kustainer", "external")
	}

	// Ensure directory exists
	if err := os.MkdirAll(externalDir, 0755); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to create external directory"})
	}

	destPath := filepath.Join(externalDir, safeName)

	// Don't overwrite existing files — append a suffix
	if _, err := os.Stat(destPath); err == nil {
		base := strings.TrimSuffix(safeName, ext)
		for i := 1; i < 100; i++ {
			candidate := filepath.Join(externalDir, fmt.Sprintf("%s_%d%s", base, i, ext))
			if _, err := os.Stat(candidate); os.IsNotExist(err) {
				destPath = candidate
				safeName = fmt.Sprintf("%s_%d%s", base, i, ext)
				break
			}
		}
	}

	if err := c.SaveFile(file, destPath); err != nil {
		log.Printf("Error saving external file: %v", err)
		return c.Status(500).JSON(fiber.Map{"error": "Failed to save file"})
	}

	log.Printf("Uploaded external file: %s (%d bytes)", safeName, file.Size)

	return c.JSON(fiber.Map{
		"success":  true,
		"filename": safeName,
		"size":     file.Size,
	})
}

// stringifyDynamicCells walks all result rows and converts non-primitive values
// (maps, slices) to JSON strings so the Go template renders them as JSON
