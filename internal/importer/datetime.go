package importer

import (
	"fmt"
	"strings"
	"time"

	"github.com/araddon/dateparse"
)

// DateTimeParser handles conversion of various datetime formats to ISO 8601 UTC
type DateTimeParser struct {
	// formatCache stores the detected format per column index for performance
	formatCache map[int]string
}

// NewDateTimeParser creates a new parser with caching support
func NewDateTimeParser() *DateTimeParser {
	return &DateTimeParser{
		formatCache: make(map[int]string),
	}
}

// Parse converts a datetime string to ISO 8601 UTC format
func (p *DateTimeParser) Parse(input string) (string, error) {
	result, _, err := p.parseWithFormatDetection(input)
	return result, err
}

// ParseWithCache uses cached format if available, otherwise detects and caches
func (p *DateTimeParser) ParseWithCache(input string, columnIndex int) (string, error) {
	// Try cached format first
	if cachedFormat, ok := p.formatCache[columnIndex]; ok {
		if result, err := p.parseWithKnownFormat(input, cachedFormat); err == nil {
			return result, nil
		}
		// Cache miss - format changed, clear it
		delete(p.formatCache, columnIndex)
	}

	// Detect format and cache it
	result, detectedFormat, err := p.parseWithFormatDetection(input)
	if err == nil && detectedFormat != "" {
		p.formatCache[columnIndex] = detectedFormat
	}
	return result, err
}

// parseWithFormatDetection tries multiple parsing strategies and returns the format that worked
func (p *DateTimeParser) parseWithFormatDetection(input string) (string, string, error) {
	cleaned := cleanDateTimeString(input)

	// Try dateparse library first (handles 200+ formats)
	if t, err := dateparse.ParseAny(cleaned); err == nil {
		return t.UTC().Format(time.RFC3339Nano), "dateparse", nil
	}

	// Fallback to manual formats for dateparse limitations (fractional seconds + AM/PM)
	manualFormats := []string{
		"1/2/2006, 3:04:05.9999999 PM",
		"1/2/2006, 3:04:05.999999 PM",
		"1/2/2006, 3:04:05.99999 PM",
		"1/2/2006, 3:04:05.9999 PM",
		"1/2/2006, 3:04:05.999 PM",
		"1/2/2006, 3:04:05.99 PM",
		"1/2/2006, 3:04:05.9 PM",
		"01/02/2006, 3:04:05.9999999 PM",
		"01/02/2006, 3:04:05.999999 PM",
		"01/02/2006, 3:04:05.99999 PM",
		"01/02/2006, 3:04:05.9999 PM",
		"01/02/2006, 3:04:05.999 PM",
		"01/02/2006, 3:04:05.99 PM",
		"01/02/2006, 3:04:05.9 PM",
	}

	for _, format := range manualFormats {
		if t, err := time.Parse(format, cleaned); err == nil {
			return t.UTC().Format(time.RFC3339Nano), format, nil
		}
	}

	return "", "", fmt.Errorf("unable to parse datetime: %s", input)
}

// parseWithKnownFormat uses a cached format string for fast parsing
func (p *DateTimeParser) parseWithKnownFormat(input string, format string) (string, error) {
	cleaned := cleanDateTimeString(input)

	// Special case for dateparse
	if format == "dateparse" {
		t, err := dateparse.ParseAny(cleaned)
		if err != nil {
			return "", err
		}
		return t.UTC().Format(time.RFC3339Nano), nil
	}

	// Manual format
	t, err := time.Parse(format, cleaned)
	if err != nil {
		return "", err
	}
	return t.UTC().Format(time.RFC3339Nano), nil
}

// cleanDateTimeString removes Unicode whitespace characters that Excel/CSV exports may insert
func cleanDateTimeString(input string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '\u00A0': // NO-BREAK SPACE
			return ' '
		case '\u202F': // NARROW NO-BREAK SPACE
			return ' '
		case '\u2009': // THIN SPACE
			return ' '
		case '\u200B': // ZERO WIDTH SPACE
			return -1 // Remove it
		default:
			return r
		}
	}, input)
	return strings.TrimSpace(cleaned)
}

// GetFormatCache returns the current format cache (useful for debugging/logging)
func (p *DateTimeParser) GetFormatCache() map[int]string {
	return p.formatCache
}
