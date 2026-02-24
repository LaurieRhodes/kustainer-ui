package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/parquet-go/parquet-go"
)

// ParquetParser handles reading Parquet files
type ParquetParser struct{}

// NewParquetParser creates a new Parquet parser
func NewParquetParser() *ParquetParser {
	return &ParquetParser{}
}

// Parse reads all rows from a Parquet file and returns structured data
func (p *ParquetParser) Parse(data []byte) (*ParseResult, error) {
	file, err := parquet.OpenFile(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("failed to open Parquet file: %w", err)
	}

	schema := p.extractSchema(file)
	rows, err := p.readRows(file, -1)
	if err != nil {
		return nil, err
	}

	log.Printf("Parquet parsed: %d rows, %d columns", len(rows), len(schema))
	return &ParseResult{Columns: schema, Rows: rows}, nil
}

// Preview reads only the first maxRows rows (for UI preview)
func (p *ParquetParser) Preview(data []byte, maxRows int) (*ParseResult, error) {
	file, err := parquet.OpenFile(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("failed to open Parquet file: %w", err)
	}

	schema := p.extractSchema(file)
	rows, err := p.readRows(file, maxRows)
	if err != nil {
		return nil, err
	}
	return &ParseResult{Columns: schema, Rows: rows}, nil
}

// TotalRows returns the total row count from Parquet metadata (fast, no data read)
func (p *ParquetParser) TotalRows(data []byte) (int64, error) {
	file, err := parquet.OpenFile(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return 0, fmt.Errorf("failed to open Parquet file: %w", err)
	}
	return file.NumRows(), nil
}

// extractSchema maps Parquet column types to Kusto types
func (p *ParquetParser) extractSchema(file *parquet.File) []ColumnSchema {
	parquetSchema := file.Schema()
	fields := parquetSchema.Fields()
	schema := make([]ColumnSchema, 0, len(fields))

	for _, field := range fields {
		kustoType := p.mapType(field)
		schema = append(schema, ColumnSchema{
			Name: field.Name(),
			Type: kustoType,
		})
	}
	return schema
}

// mapType converts a Parquet field type to a Kusto type string
func (p *ParquetParser) mapType(field parquet.Field) string {
	node := field.Type()

	// Check logical type annotations first
	lt := node.LogicalType()
	if lt != nil {
		if lt.Timestamp != nil {
			return "datetime"
		}
		if lt.Date != nil {
			return "datetime"
		}
		if lt.Time != nil {
			return "timespan"
		}
		if lt.UTF8 != nil {
			return "string"
		}
		if lt.UUID != nil {
			return "guid"
		}
		if lt.Decimal != nil {
			return "decimal"
		}
		if lt.Json != nil {
			return "dynamic"
		}
		if lt.List != nil || lt.Map != nil {
			return "dynamic"
		}
		if lt.Integer != nil {
			return "long"
		}
	}

	// Fall back to physical type
	switch node.Kind() {
	case parquet.Boolean:
		return "bool"
	case parquet.Int32, parquet.Int64:
		return "long"
	case parquet.Int96:
		return "datetime" // INT96 is legacy timestamp in Parquet
	case parquet.Float, parquet.Double:
		return "real"
	case parquet.ByteArray, parquet.FixedLenByteArray:
		return "string"
	default:
		return "string"
	}
}

// readRows reads rows from the Parquet file, converting all values to strings.
// If maxRows < 0, reads all rows.
func (p *ParquetParser) readRows(file *parquet.File, maxRows int) ([][]string, error) {
	parquetSchema := file.Schema()
	fields := parquetSchema.Fields()
	numCols := len(fields)

	var allRows [][]string
	rowCount := 0

	for _, rg := range file.RowGroups() {
		if maxRows >= 0 && rowCount >= maxRows {
			break
		}

		readers := make([]parquet.Pages, numCols)
		for i, col := range rg.ColumnChunks() {
			readers[i] = col.Pages()
		}
		defer func() {
			for _, r := range readers {
				r.Close()
			}
		}()

		// Read pages from each column in lockstep
		// We buffer all values per column then zip into rows
		colValues := make([][]string, numCols)
		rgRowCount := int64(0)

		for i := 0; i < numCols; i++ {
			var vals []string
			for {
				pg, err := readers[i].ReadPage()
				if err != nil {
					break // end of pages
				}
				if pg == nil {
					break
				}
				values := pg.Values()
				buf := make([]parquet.Value, pg.NumValues())
				n, _ := values.ReadValues(buf)
				for j := 0; j < n; j++ {
					vals = append(vals, p.valueToString(buf[j], fields[i]))
				}
			}
			colValues[i] = vals
			if int64(len(vals)) > rgRowCount {
				rgRowCount = int64(len(vals))
			}
		}

		// Zip columns into rows
		for r := int64(0); r < rgRowCount; r++ {
			if maxRows >= 0 && rowCount >= maxRows {
				break
			}
			row := make([]string, numCols)
			for c := 0; c < numCols; c++ {
				if int64(len(colValues[c])) > r {
					row[c] = colValues[c][r]
				}
			}
			allRows = append(allRows, row)
			rowCount++
		}
	}

	return allRows, nil
}

// valueToString converts a parquet.Value to a string
func (p *ParquetParser) valueToString(val parquet.Value, field parquet.Field) string {
	if val.IsNull() {
		return ""
	}

	node := field.Type()
	lt := node.LogicalType()

	// Handle timestamps
	if lt != nil && lt.Timestamp != nil {
		var t time.Time
		switch {
		case lt.Timestamp.Unit.Millis != nil:
			t = time.UnixMilli(val.Int64())
		case lt.Timestamp.Unit.Micros != nil:
			t = time.UnixMicro(val.Int64())
		case lt.Timestamp.Unit.Nanos != nil:
			sec := val.Int64() / 1e9
			nsec := val.Int64() % 1e9
			t = time.Unix(sec, nsec)
		default:
			t = time.UnixMilli(val.Int64())
		}
		if lt.Timestamp.IsAdjustedToUTC {
			t = t.UTC()
		}
		return t.Format(time.RFC3339Nano)
	}

	// Handle INT96 (legacy Impala timestamps: 12 bytes = 8 nanosOfDay + 4 julianDay)
	if node.Kind() == parquet.Int96 {
		b := val.ByteArray()
		if len(b) == 12 {
			nanosOfDay := int64(b[0]) | int64(b[1])<<8 | int64(b[2])<<16 | int64(b[3])<<24 |
				int64(b[4])<<32 | int64(b[5])<<40 | int64(b[6])<<48 | int64(b[7])<<56
			julianDay := int32(b[8]) | int32(b[9])<<8 | int32(b[10])<<16 | int32(b[11])<<24
			// Julian day 2440588 = Unix epoch (1970-01-01)
			unixDays := int64(julianDay) - 2440588
			t := time.Unix(unixDays*86400+nanosOfDay/1e9, nanosOfDay%1e9).UTC()
			return t.Format(time.RFC3339Nano)
		}
	}

	// Handle dates (days since epoch)
	if lt != nil && lt.Date != nil {
		days := val.Int32()
		t := time.Unix(int64(days)*86400, 0).UTC()
		return t.Format("2006-01-02")
	}

	// Handle nested/complex types
	if lt != nil && (lt.List != nil || lt.Map != nil || lt.Json != nil) {
		b, err := json.Marshal(val.String())
		if err == nil {
			return string(b)
		}
	}

	// Default: use the Value's own string representation
	switch node.Kind() {
	case parquet.Boolean:
		if val.Boolean() {
			return "true"
		}
		return "false"
	case parquet.Int32:
		return fmt.Sprintf("%d", val.Int32())
	case parquet.Int64:
		return fmt.Sprintf("%d", val.Int64())
	case parquet.Float:
		return fmt.Sprintf("%g", val.Float())
	case parquet.Double:
		return fmt.Sprintf("%g", val.Double())
	case parquet.ByteArray, parquet.FixedLenByteArray:
		return string(val.ByteArray())
	default:
		return val.String()
	}
}
