package importer

import (
	"strings"
)

// CSVParser handles parsing CSV lines with proper quote handling
type CSVParser struct {
	delimiter rune
}

// NewCSVParser creates a new CSV parser with the specified delimiter
func NewCSVParser(delimiter string) *CSVParser {
	if delimiter == "" {
		delimiter = ","
	}
	return &CSVParser{
		delimiter: rune(delimiter[0]),
	}
}

// ParseLine parses a single CSV line, respecting quoted fields and escaped quotes
func (p *CSVParser) ParseLine(line string) []string {
	fields := []string{}
	currentField := ""
	inQuotes := false

	chars := []rune(line)

	for i := 0; i < len(chars); i++ {
		char := chars[i]
		nextChar := rune(0)
		if i+1 < len(chars) {
			nextChar = chars[i+1]
		}

		if char == '"' {
			if inQuotes && nextChar == '"' {
				// Escaped quote - add one quote and skip the next
				currentField += "\""
				i++ // Skip the next character
			} else {
				// Toggle quote state (don't add the quote to the field)
				inQuotes = !inQuotes
			}
		} else if char == p.delimiter && !inQuotes {
			// Field separator
			fields = append(fields, currentField)
			currentField = ""
		} else {
			currentField += string(char)
		}
	}

	// Add last field
	fields = append(fields, currentField)
	return fields
}

// EscapeField properly escapes a field for CSV format
func (p *CSVParser) EscapeField(field string) string {
	// If field contains delimiter, quote, or newline, it needs to be quoted
	needsQuoting := strings.ContainsRune(field, p.delimiter) ||
		strings.Contains(field, "\"") ||
		strings.Contains(field, "\n") ||
		strings.Contains(field, "\r")

	if needsQuoting {
		// Escape quotes by doubling them
		escaped := strings.ReplaceAll(field, "\"", "\"\"")
		return "\"" + escaped + "\""
	}
	return field
}
