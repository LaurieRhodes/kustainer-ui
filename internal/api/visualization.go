package api

import (
	"encoding/json"
	"log"
	"regexp"
	"strings"

	"kustainer-ui/internal/models"
)

// graphToTableRE matches "graph-to-table" followed by optional mode keywords.
// Captures the mode list: "nodes", "edges", "nodes, edges", etc.
var graphToTableRE = regexp.MustCompile(`(?i)graph-to-table\s+((?:nodes|edges)(?:\s*,\s*(?:nodes|edges))*)`)

// detectVisualization checks if query results contain a visualization
func detectVisualization(result *models.QueryResponse) (bool, map[string]interface{}) {
	if result == nil || len(result.Tables) < 2 {
		return false, nil
	}

	// Look for visualization table (Table_1 with single "Value" column)
	for _, table := range result.Tables {
		if len(table.Columns) == 1 &&
			table.Columns[0].Name == "Value" &&
			len(table.Rows) > 0 {

			// Try to parse the JSON visualization config
			vizString, ok := table.Rows[0][0].(string)
			if !ok {
				continue
			}

			var config map[string]interface{}
			if err := json.Unmarshal([]byte(vizString), &config); err != nil {
				continue
			}

			// Check if Visualization field exists and is not null
			if vizType, hasViz := config["Visualization"]; hasViz && vizType != nil {
				log.Printf("Visualization detected: %v", vizType)
				return true, config
			}
		}
	}

	return false, nil
}

// filterResultTables removes visualization and metadata tables, keeping only data table
func filterResultTables(result *models.QueryResponse) {
	if result == nil || len(result.Tables) <= 1 {
		return
	}

	// Keep only the first table (data table)
	result.Tables = result.Tables[:1]
}

// GraphConfig holds metadata about a graph-to-table result for the frontend.
type GraphConfig struct {
	Mode string `json:"mode"` // "edges", "nodes", or "both"
}

// detectGraphResult checks if the query used graph-to-table and returns
// a configuration telling the frontend how to interpret the result columns.
//
// KQL graph-to-table output conventions:
//   - "edges" mode: first two columns are source and target node IDs,
//     remaining columns are edge properties.
//   - "nodes" mode: first column is the node ID (the key from the
//     "with <table> on <col>" clause), remaining columns are node properties.
func detectGraphResult(query string) (bool, *GraphConfig) {
	m := graphToTableRE.FindStringSubmatch(query)
	if m == nil {
		return false, nil
	}

	modeStr := strings.ToLower(m[1])
	var mode string
	hasNodes := strings.Contains(modeStr, "nodes")
	hasEdges := strings.Contains(modeStr, "edges")
	switch {
	case hasNodes && hasEdges:
		mode = "both"
	case hasEdges:
		mode = "edges"
	case hasNodes:
		mode = "nodes"
	default:
		return false, nil
	}

	log.Printf("Graph result detected: mode=%s", mode)
	return true, &GraphConfig{Mode: mode}
}
