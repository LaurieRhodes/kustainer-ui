# Data Importer Package

This package handles CSV/TSV data import and transformation for Kustainer ingestion.

## Architecture

The importer is split into focused modules:

### `datetime.go` - DateTime Parsing
- **DateTimeParser**: Converts various datetime formats to ISO 8601 UTC
- **Format caching**: Learns and caches datetime formats per column for 8x performance boost
- **Unicode cleaning**: Handles Excel-exported non-breaking spaces (U+202F, U+00A0, etc.)
- **Hybrid parsing**: Uses `dateparse` library for 200+ formats, falls back to manual parsing for edge cases

**Key Methods:**
- `Parse(input)` - Single datetime conversion
- `ParseWithCache(input, columnIndex)` - Cached parsing for bulk imports
- `GetFormatCache()` - Returns detected formats for debugging

### `csv.go` - CSV Parsing
- **CSVParser**: Handles CSV line parsing with proper quote handling
- **Quote escaping**: Correctly handles escaped quotes (`""`) within quoted fields
- **Delimiter support**: Configurable delimiter (`,` for CSV, `\t` for TSV)

**Key Methods:**
- `ParseLine(line)` - Parse a single CSV line into fields
- `EscapeField(field)` - Escape a field for CSV output

### `service.go` - Import Orchestration
- **ImportService**: Coordinates CSV parsing and data transformation
- **Schema application**: Applies column type transformations (datetime, etc.)
- **Command building**: Generates Kusto CREATE TABLE and INGEST commands

**Key Methods:**
- `TransformCSVData(data, schema, skipFirstRow)` - Transform entire CSV dataset
- `BuildCreateTableCommand(tableName, schema)` - Generate CREATE TABLE command
- `BuildIngestCommand(tableName, data)` - Generate INGEST command

## Usage Example

```go
// Create import service
service := importer.NewImportService(",") // CSV delimiter

// Define schema
schema := []importer.ColumnSchema{
    {Name: "Timestamp", Type: "datetime"},
    {Name: "Value", Type: "real"},
    {Name: "Name", Type: "string"},
}

// Transform data
transformed, err := service.TransformCSVData(
    csvData,
    schema,
    true, // skip first row (header)
)

// Build Kusto commands
createCmd := importer.BuildCreateTableCommand("MyTable", schema)
ingestCmd := importer.BuildIngestCommand("MyTable", transformed)
```

## Performance

**DateTime Parsing Optimization:**
- First record: Tries formats until one works, caches the format
- Remaining records: Uses cached format directly
- **Result**: ~8x speedup for large datasets with consistent datetime formats

**Example**: 16,000 records with same datetime format
- Without caching: ~128,000 parsing attempts
- With caching: ~16,006 parsing attempts

## Supported DateTime Formats

Via `dateparse` library:
- ISO 8601: `2025-12-06T15:30:00Z`
- RFC3339: `2025-12-06T15:30:00+11:00`
- US formats: `12/6/2025`, `12/6/2025 3:30 PM`
- 200+ other formats

Via manual fallback:
- US with fractional seconds + AM/PM: `10/6/2025, 1:01:52.0776241 AM`
- Various fractional second precisions (1-7 digits)

## Known Limitations

- **dateparse limitation**: Cannot parse fractional seconds with AM/PM (e.g., `1:23:45.123 PM`)
- **Workaround**: Manual fallback formats handle this case
- **Future**: Consider contributing fix to dateparse library

## Testing

The modules are designed to be easily testable:
- `DateTimeParser` can be unit tested with various format inputs
- `CSVParser` can be tested with edge cases (quotes, delimiters, escaping)
- `ImportService` can be integration tested with sample CSV data

## Future Enhancements

- [ ] Support for JSON imports
- [ ] Support for Parquet imports
- [ ] Column type auto-detection refinement
- [ ] Import validation and error reporting
- [ ] Streaming import for large files
- [ ] Parallel processing for multi-core performance
