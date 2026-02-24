package importer

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
)

// ParseResult holds the parsed output from a JSON or Parquet file
type ParseResult struct {
	Columns []ColumnSchema
	Rows    [][]string
}

// JSONParser handles parsing JSON arrays and JSON Lines format
type JSONParser struct{}

// NewJSONParser creates a new JSON parser
func NewJSONParser() *JSONParser {
	return &JSONParser{}
}

// Parse reads JSON content (array of objects or JSON Lines) and returns
// structured rows with auto-detected column schema.
func (p *JSONParser) Parse(data []byte) (*ParseResult, error) {
	objects, err := p.parseObjects(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	if len(objects) == 0 {
		return &ParseResult{}, nil
	}

	// Collect all column names in stable order
	columns := p.discoverColumns(objects)

	// Detect types from sample values
	schema := p.detectSchema(columns, objects)

	// Convert objects to string rows
	rows := make([][]string, 0, len(objects))
	for _, obj := range objects {
		row := make([]string, len(columns))
		for j, col := range columns {
			val, exists := obj[col]
			if !exists || val == nil {
				row[j] = ""
				continue
			}
			row[j] = valueToString(val)
		}
		rows = append(rows, row)
	}

	log.Printf("JSON parsed: %d rows, %d columns", len(rows), len(columns))

	return &ParseResult{
		Columns: schema,
		Rows:    rows,
	}, nil
}

// parseObjects tries JSON array first, then JSON Lines, then single object
func (p *JSONParser) parseObjects(data []byte) ([]map[string]interface{}, error) {
	trimmed := strings.TrimSpace(string(data))
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty JSON data")
	}

	// Try JSON array: [{"a":1}, {"a":2}]
	if trimmed[0] == '[' {
		var arr []map[string]interface{}
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			return arr, nil
		}
	}

	// Try JSON Lines or single object
	if trimmed[0] == '{' {
		lines := strings.Split(trimmed, "\n")
		var objects []map[string]interface{}
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var obj map[string]interface{}
			if err := json.Unmarshal([]byte(line), &obj); err == nil {
				objects = append(objects, obj)
			}
		}
		if len(objects) > 0 {
			return objects, nil
		}
	}

	return nil, fmt.Errorf("JSON must be an array of objects or JSON Lines (one object per line)")
}

// discoverColumns collects all keys across all objects, preserving first-seen order
func (p *JSONParser) discoverColumns(objects []map[string]interface{}) []string {
	seen := make(map[string]bool)
	var ordered []string

	for _, obj := range objects {
		// Sort keys within each object for determinism
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			if !seen[k] {
				seen[k] = true
				ordered = append(ordered, k)
			}
		}
	}
	return ordered
}

// detectSchema infers Kusto types from JSON values
func (p *JSONParser) detectSchema(columns []string, objects []map[string]interface{}) []ColumnSchema {
	schema := make([]ColumnSchema, len(columns))
	for i, col := range columns {
		schema[i] = ColumnSchema{
			Name: col,
			Type: p.inferType(col, objects),
		}
	}
	return schema
}

// inferType checks sample values to determine the Kusto type
func (p *JSONParser) inferType(column string, objects []map[string]interface{}) string {
	// Sample up to 20 rows
	limit := 20
	if len(objects) < limit {
		limit = len(objects)
	}

	var hasFloat, hasInt, hasBool, hasObject bool
	samples := 0

	for i := 0; i < limit; i++ {
		val, exists := objects[i][column]
		if !exists || val == nil {
			continue
		}
		samples++

		switch v := val.(type) {
		case bool:
			hasBool = true
		case float64:
			// JSON numbers are always float64; check if integer
			if v == float64(int64(v)) {
				hasInt = true
			} else {
				hasFloat = true
			}
		case map[string]interface{}, []interface{}:
			hasObject = true
		}
	}

	if samples == 0 {
		return "string"
	}
	if hasObject {
		return "dynamic"
	}
	if hasBool && !hasFloat && !hasInt {
		return "bool"
	}
	if hasFloat {
		return "real"
	}
	if hasInt && !hasBool {
		return "long"
	}
	return "string"
}

// valueToString converts a JSON value to its string representation for CSV output.
// Objects and arrays are serialised as compact JSON strings.
func valueToString(val interface{}) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		// Preserve integer representation where possible
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%g", v)
	case map[string]interface{}, []interface{}:
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(b)
	default:
		return fmt.Sprintf("%v", v)
	}
}
