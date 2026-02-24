// Package models defines data structures for the application.
package models

import (
	"encoding/json"
	"time"
)

// Database represents a Kusto database.
type Database struct {
	Name              string
	PersistentStorage bool
	Size              int64
	CreatedAt         time.Time
}

// Table represents a Kusto table.
type Table struct {
	Name     string
	Database string
	RowCount int64
	Size     int64
	Columns  []Column
}

// Column represents a table column.
type Column struct {
	Name     string `json:"ColumnName"`
	Type     string `json:"ColumnType"`
	DataType string `json:"DataType"`
}

// QueryRequest represents a KQL query request.
type QueryRequest struct {
	Database string `json:"db"`
	Query    string `json:"csl"`
}

// QueryResponse represents the Kustainer API response.
type QueryResponse struct {
	Tables []TableResult `json:"Tables"`
}

// TableResult represents a single table in the query response.
// Uses custom unmarshaling to handle Kustainer appending error objects
// as rows when result sets exceed size limits.
type TableResult struct {
	TableName  string          `json:"TableName"`
	Columns    []Column        `json:"Columns"`
	Rows       [][]interface{} `json:"-"`
	Truncated  bool            `json:"-"`
	Exceptions []string        `json:"-"`
}

// UnmarshalJSON handles Kustainer responses where the last row may be an
// error object (e.g. {"Exceptions":[...]}) instead of a data array.
func (t *TableResult) UnmarshalJSON(data []byte) error {
	// Intermediate struct with raw rows
	var raw struct {
		TableName string            `json:"TableName"`
		Columns   []Column          `json:"Columns"`
		Rows      []json.RawMessage `json:"Rows"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	t.TableName = raw.TableName
	t.Columns = raw.Columns

	for _, rowMsg := range raw.Rows {
		// Try to decode as a normal row (array)
		var row []interface{}
		if err := json.Unmarshal(rowMsg, &row); err == nil {
			t.Rows = append(t.Rows, row)
			continue
		}

		// Try to decode as an error/metadata object
		var obj map[string]interface{}
		if err := json.Unmarshal(rowMsg, &obj); err == nil {
			t.Truncated = true
			if exceptions, ok := obj["Exceptions"].([]interface{}); ok {
				for _, e := range exceptions {
					if s, ok := e.(string); ok {
						t.Exceptions = append(t.Exceptions, s)
					}
				}
			}
		}
		// Skip rows that are neither arrays nor recognizable objects
	}

	return nil
}

// MarshalJSON serializes TableResult including the Rows field
// (which uses json:"-" to support custom UnmarshalJSON).
func (t TableResult) MarshalJSON() ([]byte, error) {
	rows := t.Rows
	if rows == nil {
		rows = [][]interface{}{}
	}
	return json.Marshal(struct {
		TableName string          `json:"TableName"`
		Columns   []Column        `json:"Columns"`
		Rows      [][]interface{} `json:"Rows"`
	}{
		TableName: t.TableName,
		Columns:   t.Columns,
		Rows:      rows,
	})
}
