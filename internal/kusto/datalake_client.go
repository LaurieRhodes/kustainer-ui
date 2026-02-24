package kusto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"kustainer-ui/internal/models"
	"log"
	"net/http"
	"strings"
	"time"
)

// DataLakeRegions maps region codes to Sentinel Data Lake API base URLs.
// Source: Microsoft Sentinel extension client + public documentation.
var DataLakeRegions = map[string]string{
	"PROD":      "https://api.securityplatform.microsoft.com",
	"PROD_AE":   "https://australiaeast.api.securityplatform.microsoft.com",
	"PROD_CC":   "https://canadacentral.api.securityplatform.microsoft.com",
	"PROD_CUS":  "https://centralus.api.securityplatform.microsoft.com",
	"PROD_EUS":  "https://eastus.api.securityplatform.microsoft.com",
	"PROD_EUS2": "https://eastus2.api.securityplatform.microsoft.com",
	"PROD_FC":   "https://francecentral.api.securityplatform.microsoft.com",
	"PROD_JPE":  "https://japaneast.api.securityplatform.microsoft.com",
	"PROD_NEU":  "https://northeurope.api.securityplatform.microsoft.com",
	"PROD_SCUS": "https://southcentralus.api.securityplatform.microsoft.com",
	"PROD_UKS":  "https://uksouth.api.securityplatform.microsoft.com",
	"PROD_WEU":  "https://westeurope.api.securityplatform.microsoft.com",
	"PROD_WUS2": "https://westus2.api.securityplatform.microsoft.com",
	"NOE":       "https://norwayeast.api.securityplatform.microsoft.com",
	"DEV":       "https://dev.api.securityplatform.microsoft.com",
	"CANARY":    "https://eastus2euap.api.securityplatform.microsoft.com",
}

// DataLakeClient handles access to the Microsoft Sentinel Security Data Lake.
//
// The Data Lake uses three API surfaces:
//   - REST metadata: /lake/databases, /lake/tables (schema browsing)
//   - KQL queries: /lake/kql (ADX wire protocol, uses external_table())
//   - KQL jobs: /lake/kql/jobs (async, for long-running queries — future)
type DataLakeClient struct {
	APIBase   string // Regional API base URL
	TokenFunc func() (string, error)
	HTTP      *http.Client
}

// NewDataLakeClient creates a client for the Sentinel Security Data Lake.
// region is a key from DataLakeRegions (e.g. "PROD", "PROD_AE").
func NewDataLakeClient(region string, tokenFunc func() (string, error)) *DataLakeClient {
	apiBase, ok := DataLakeRegions[region]
	if !ok {
		apiBase = DataLakeRegions["PROD"]
	}
	return &DataLakeClient{
		APIBase:   apiBase,
		TokenFunc: tokenFunc,
		HTTP: &http.Client{
			Timeout: 300 * time.Second, // Data Lake queries can be slow
		},
	}
}

// ── REST Metadata API ─────────────────────────────────────────────

// DataLakeDatabase represents a database returned by the /lake/databases endpoint.
type DataLakeDatabase struct {
	DatabaseName          string                 `json:"databaseName"`
	SupportedDatabaseTier string                 `json:"supportedDatabaseTier"`
	SentinelWorkspace     *DataLakeWorkspaceInfo `json:"sentinelWorkspace,omitempty"`
}

type DataLakeWorkspaceInfo struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// ListDatabases returns the databases available in the Data Lake.
func (c *DataLakeClient) ListDatabases() ([]DataLakeDatabase, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	url := c.APIBase + "/lake/databases?api-version=2024-07-01"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	log.Printf("[DataLake] ListDatabases response (%d): %s", resp.StatusCode, truncate(string(body), 1000))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Data Lake databases error (%d): %s", resp.StatusCode, parseDataLakeError(body))
	}

	var result struct {
		Value []DataLakeDatabase `json:"value"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode databases: %w", err)
	}

	return result.Value, nil
}

// DataLakeTable represents a table with schema from the /lake/tables endpoint.
type DataLakeTable struct {
	Name         string           `json:"name"`
	DatabaseName string           `json:"databaseName"`
	TableType    string           `json:"tableType"`
	Schema       []DataLakeColumn `json:"schema,omitempty"`
}

type DataLakeColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ListTables returns tables for a given database, handling pagination via nextLink.
func (c *DataLakeClient) ListTables(databaseName string) ([]DataLakeTable, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	url := c.APIBase + "/lake/tables?api-version=2024-05-01-preview"
	if databaseName != "" {
		url += "&databaseName=" + databaseName
	}

	var allTables []DataLakeTable
	nextURL := url

	for nextURL != "" {
		req, err := http.NewRequest("GET", nextURL, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")

		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, fmt.Errorf("http get: %w", err)
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("read tables response: %w", err)
		}

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("Data Lake tables error (%d): %s", resp.StatusCode, parseDataLakeError(body))
		}

		var page struct {
			Items    []DataLakeTable `json:"items"`
			NextLink string          `json:"nextLink"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("decode tables page: %w", err)
		}

		allTables = append(allTables, page.Items...)
		nextURL = page.NextLink
	}

	return allTables, nil
}

// ── KQL Query Execution ───────────────────────────────────────────

// ExecuteQuery runs a KQL query via the Data Lake's ADX-compatible endpoint.
// The database parameter selects which Data Lake database to query against.
func (c *DataLakeClient) ExecuteQuery(database, query string) (*models.QueryResponse, error) {
	log.Printf("[DataLake] ExecuteQuery called — db=%q query=%q", database, truncate(query, 100))

	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	// Data Lake KQL endpoint: v1/rest/query with db + csl + properties (all three required).
	properties := `{"Options":{"servertimeout":"00:08:00","queryconsistency":"weakconsistency"}}`

	reqBody := map[string]string{
		"db":         database,
		"csl":        query,
		"properties": properties,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := c.APIBase + "/lake/kql/v1/rest/query"

	log.Printf("[DataLake] POST %s  db=%s  query=%s", url, database, truncate(query, 80))

	httpReq, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("x-ms-app", "KustainerUI")
	httpReq.Header.Set("x-ms-client-request-id", fmt.Sprintf("KustainerUI;%d", time.Now().UnixNano()))

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		log.Printf("[DataLake] Error response (%d): %s", resp.StatusCode, truncate(string(body), 500))
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("Data Lake authentication failed — please re-authenticate the connection from Data Sources")
		}
		return nil, fmt.Errorf("Data Lake query error (%d): %s", resp.StatusCode, parseDataLakeError(body))
	}

	log.Printf("[DataLake] Success (%d), body length: %d", resp.StatusCode, len(body))

	return normaliseDataLakeResponse(body)
}

// ExecuteManagement runs supported control commands against the Data Lake.
// Only .show version, .show databases, .show database, .show databases entities are supported.
func (c *DataLakeClient) ExecuteManagement(database, command string) (*models.QueryResponse, error) {
	trimmed := strings.TrimSpace(command)
	// Only allow the documented supported commands
	supportedPrefixes := []string{".show version", ".show databases", ".show database"}
	supported := false
	for _, prefix := range supportedPrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			supported = true
			break
		}
	}
	if !supported {
		return nil, fmt.Errorf("management command not supported for Data Lake — only .show version, .show databases, .show database are available")
	}

	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	// Management commands use v1/rest/mgmt
	reqBody := map[string]string{
		"db":  database,
		"csl": trimmed,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := c.APIBase + "/lake/kql/v1/rest/mgmt"

	log.Printf("[DataLake] MGMT POST %s  body: %s", url, string(jsonData))

	httpReq, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("x-ms-app", "KustainerUI")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	log.Printf("[DataLake] MGMT response (%d): %s", resp.StatusCode, truncate(string(body), 1000))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Data Lake management error (%d): %s", resp.StatusCode, parseDataLakeError(body))
	}

	return normaliseDataLakeResponse(body)
}

// ── Response Parsing ──────────────────────────────────────────────

// normaliseDataLakeResponse handles the ADX v1 response format from /lake/kql.
// The format matches ADX: { "Tables": [{ "Columns": [...], "Rows": [...] }] }
func normaliseDataLakeResponse(body []byte) (*models.QueryResponse, error) {
	// Try standard ADX v1 response format first
	var adxResp struct {
		Tables []struct {
			TableName string `json:"TableName"`
			Columns   []struct {
				ColumnName string `json:"ColumnName"`
				DataType   string `json:"DataType"`
				ColumnType string `json:"ColumnType"`
			} `json:"Columns"`
			Rows [][]interface{} `json:"Rows"`
		} `json:"Tables"`
	}

	if err := json.Unmarshal(body, &adxResp); err == nil && len(adxResp.Tables) > 0 {
		result := &models.QueryResponse{}
		for _, t := range adxResp.Tables {
			table := models.TableResult{TableName: t.TableName}
			for _, col := range t.Columns {
				table.Columns = append(table.Columns, models.Column{
					Name:     col.ColumnName,
					DataType: col.DataType,
					Type:     col.ColumnType,
				})
			}
			table.Rows = t.Rows
			result.Tables = append(result.Tables, table)
		}
		return result, nil
	}

	// Fallback: try Defender-style { "Schema": [...], "Results": [...] }
	var defResp struct {
		Schema []struct {
			Name string `json:"Name"`
			Type string `json:"Type"`
		} `json:"Schema"`
		Results []map[string]interface{} `json:"Results"`
		Error   *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &defResp); err != nil {
		return nil, fmt.Errorf("decode Data Lake response: %w (body: %s)", err, truncate(string(body), 200))
	}

	if defResp.Error != nil {
		return nil, fmt.Errorf("[%s] %s", defResp.Error.Code, defResp.Error.Message)
	}

	table := models.TableResult{TableName: "PrimaryResult"}
	colNames := make([]string, len(defResp.Schema))
	for i, col := range defResp.Schema {
		colNames[i] = col.Name
		table.Columns = append(table.Columns, models.Column{
			Name:     col.Name,
			Type:     mapDefenderTypeToCsl(col.Type),
			DataType: mapDefenderTypeToDataType(col.Type),
		})
	}
	for _, resultObj := range defResp.Results {
		row := make([]interface{}, len(colNames))
		for i, colName := range colNames {
			row[i] = resultObj[colName]
		}
		table.Rows = append(table.Rows, row)
	}

	return &models.QueryResponse{Tables: []models.TableResult{table}}, nil
}

// parseDataLakeError extracts a readable error from a Data Lake API response.
func parseDataLakeError(body []byte) string {
	var errResp struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error.Message != "" {
		return fmt.Sprintf("[%s] %s", errResp.Error.Code, errResp.Error.Message)
	}
	return truncate(string(body), 200)
}

func truncate(s string, maxLen int) string {
	if len(s) > maxLen {
		return s[:maxLen] + "..."
	}
	return s
}

// mapDefenderTypeToCsl maps Defender type names to KQL/CSL type names.
func mapDefenderTypeToCsl(defType string) string {
	switch defType {
	case "DateTime":
		return "datetime"
	case "String":
		return "string"
	case "Int32":
		return "int"
	case "Int64":
		return "long"
	case "Double", "Float":
		return "real"
	case "Boolean":
		return "bool"
	case "TimeSpan":
		return "timespan"
	case "Guid":
		return "guid"
	case "Dynamic":
		return "dynamic"
	default:
		return "string"
	}
}

// mapDefenderTypeToDataType maps Defender type names to .NET System type names.
func mapDefenderTypeToDataType(defType string) string {
	switch defType {
	case "DateTime":
		return "System.DateTime"
	case "String":
		return "System.String"
	case "Int32":
		return "System.Int32"
	case "Int64":
		return "System.Int64"
	case "Double", "Float":
		return "System.Double"
	case "Boolean":
		return "System.Boolean"
	case "TimeSpan":
		return "System.TimeSpan"
	case "Guid":
		return "System.Guid"
	case "Dynamic":
		return "System.Object"
	default:
		return "System.String"
	}
}
