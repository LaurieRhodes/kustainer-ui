// Package importer handles data transformation for CSV, JSON, and Parquet file imports.
package importer

import (
	"fmt"
	"log"
	"strings"
)

// ColumnSchema defines the structure of a table column
type ColumnSchema struct {
	Name string
	Type string
}

// ImportService handles data transformation for import operations
type ImportService struct {
	csvParser      *CSVParser
	dateTimeParser *DateTimeParser
}

// NewImportService creates a new import service
func NewImportService(delimiter string) *ImportService {
	return &ImportService{
		csvParser:      NewCSVParser(delimiter),
		dateTimeParser: NewDateTimeParser(),
	}
}

// TransformCSVData processes CSV data, applying schema transformations
// Returns transformed CSV data ready for ingestion
func (s *ImportService) TransformCSVData(
	data string,
	schema []ColumnSchema,
	skipFirstRow bool,
) (string, error) {
	lines := strings.Split(data, "\n")

	// Determine starting index
	startIdx := 0
	if skipFirstRow && len(lines) > 0 {
		startIdx = 1
	}

	// Build column type map
	colTypeMap := make(map[int]string)
	for i, col := range schema {
		colTypeMap[i] = col.Type
	}

	// Process each line
	transformedLines := []string{}
	dateTimeFieldsProcessed := 0

	for i := startIdx; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		// Parse CSV line
		fields := s.csvParser.ParseLine(line)

		// Transform fields based on schema
		for j, field := range fields {
			if colType, ok := colTypeMap[j]; ok && colType == "datetime" {
				dateTimeFieldsProcessed++
				// Use cached parsing for performance
				if transformed, err := s.dateTimeParser.ParseWithCache(field, j); err == nil {
					fields[j] = transformed
				} else {
					log.Printf("Warning: Failed to convert datetime in column %d, value '%s': %v", j, field, err)
				}
			}
		}

		// Re-escape fields for output
		escapedFields := make([]string, len(fields))
		for j, field := range fields {
			escapedFields[j] = s.csvParser.EscapeField(field)
		}
		transformedLine := strings.Join(escapedFields, ",")
		transformedLines = append(transformedLines, transformedLine)
	}

	transformedData := strings.Join(transformedLines, "\n")

	log.Printf("Transformed %d data lines (%d datetime fields processed)", len(transformedLines), dateTimeFieldsProcessed)
	log.Printf("DateTime format cache: %v", s.dateTimeParser.GetFormatCache())

	return transformedData, nil
}

// BuildCreateTableCommand generates a Kusto CREATE TABLE command from schema
func BuildCreateTableCommand(tableName string, schema []ColumnSchema) string {
	schemaParts := []string{}
	for _, col := range schema {
		schemaParts = append(schemaParts, fmt.Sprintf("%s: %s", col.Name, col.Type))
	}
	return fmt.Sprintf(".create table %s (%s)", tableName, strings.Join(schemaParts, ", "))
}

// TransformJSONData processes JSON data, returning CSV-formatted data and detected schema.
// If schema is nil, it will be auto-detected from the JSON content.
func (s *ImportService) TransformJSONData(
	data []byte,
	schema []ColumnSchema,
) (string, []ColumnSchema, error) {
	parser := NewJSONParser()
	result, err := parser.Parse(data)
	if err != nil {
		return "", nil, err
	}

	// Use provided schema if given, otherwise use detected schema
	if len(schema) == 0 {
		schema = result.Columns
	}

	// Build CSV lines from parsed rows, using the column order from schema
	colIndex := make(map[string]int, len(result.Columns))
	for i, col := range result.Columns {
		colIndex[col.Name] = i
	}

	csvParser := NewCSVParser(",")
	var lines []string
	for _, row := range result.Rows {
		escapedFields := make([]string, len(schema))
		for j, col := range schema {
			val := ""
			if idx, ok := colIndex[col.Name]; ok && idx < len(row) {
				val = row[idx]
			}
			escapedFields[j] = csvParser.EscapeField(val)
		}
		lines = append(lines, strings.Join(escapedFields, ","))
	}

	log.Printf("Transformed %d JSON rows, %d columns", len(lines), len(schema))
	return strings.Join(lines, "\n"), schema, nil
}

// TransformParquetData processes Parquet data, returning CSV-formatted data and detected schema.
func (s *ImportService) TransformParquetData(
	data []byte,
	schema []ColumnSchema,
) (string, []ColumnSchema, error) {
	parser := NewParquetParser()
	result, err := parser.Parse(data)
	if err != nil {
		return "", nil, err
	}

	// Use provided schema if given, otherwise use detected schema
	if len(schema) == 0 {
		schema = result.Columns
	}

	// Build CSV lines
	csvParser := NewCSVParser(",")
	var lines []string
	for _, row := range result.Rows {
		escapedFields := make([]string, len(row))
		for j, field := range row {
			escapedFields[j] = csvParser.EscapeField(field)
		}
		lines = append(lines, strings.Join(escapedFields, ","))
	}

	log.Printf("Transformed %d Parquet rows, %d columns", len(lines), len(schema))
	return strings.Join(lines, "\n"), schema, nil
}

// PreviewParquet returns schema and sample rows without full parsing
func PreviewParquet(data []byte, maxRows int) ([]ColumnSchema, [][]string, int64, error) {
	parser := NewParquetParser()

	totalRows, err := parser.TotalRows(data)
	if err != nil {
		return nil, nil, 0, err
	}

	result, err := parser.Preview(data, maxRows)
	if err != nil {
		return nil, nil, 0, err
	}

	return result.Columns, result.Rows, totalRows, nil
}

// BuildIngestCommand generates a Kusto inline ingest command
func BuildIngestCommand(tableName string, data string) string {
	return fmt.Sprintf(".ingest inline into table %s <|\n%s", tableName, data)
}
