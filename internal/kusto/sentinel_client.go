package kusto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"kustainer-ui/internal/models"
	"net/http"
	"time"
)

const logAnalyticsBaseURL = "https://api.loganalytics.io/v1/workspaces"

// SentinelClient handles authenticated KQL queries against a Log Analytics workspace
// (used by Microsoft Sentinel and standalone Log Analytics).
type SentinelClient struct {
	WorkspaceID string
	TokenFunc   func() (string, error)
	HTTP        *http.Client
}

// NewSentinelClient creates a client for a Log Analytics workspace.
func NewSentinelClient(workspaceID string, tokenFunc func() (string, error)) *SentinelClient {
	return &SentinelClient{
		WorkspaceID: workspaceID,
		TokenFunc:   tokenFunc,
		HTTP: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// ExecuteQuery runs a KQL query against the Log Analytics workspace.
// The database parameter is ignored for Sentinel/LA (workspaces are flat).
func (c *SentinelClient) ExecuteQuery(database, query string) (*models.QueryResponse, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	reqBody := map[string]string{
		"query": query,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/%s/query", logAnalyticsBaseURL, c.WorkspaceID)

	httpReq, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Prefer", "wait=120")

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
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("Log Analytics authentication failed — please re-authenticate the connection from Data Sources")
		}
		return nil, fmt.Errorf("Log Analytics query error: %s", parseLAError(body))
	}

	// Parse Log Analytics response and normalise to QueryResponse
	return normaliseLAResponse(body)
}

// ExecuteManagement is not supported for Sentinel/Log Analytics connections.
func (c *SentinelClient) ExecuteManagement(database, command string) (*models.QueryResponse, error) {
	return nil, fmt.Errorf("management commands are not supported for Sentinel/Log Analytics connections")
}

// Log Analytics response structures (different casing from ADX)
type laResponse struct {
	Tables []laTable `json:"tables"`
	Error  *laError  `json:"error,omitempty"`
}

type laTable struct {
	Name    string     `json:"name"`
	Columns []laColumn `json:"columns"`
	Rows    [][]any    `json:"rows"`
}

type laColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type laError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// normaliseLAResponse converts a Log Analytics API response to our standard QueryResponse.
func normaliseLAResponse(body []byte) (*models.QueryResponse, error) {
	var la laResponse
	if err := json.Unmarshal(body, &la); err != nil {
		return nil, fmt.Errorf("decode Log Analytics response: %w", err)
	}

	if la.Error != nil {
		return nil, fmt.Errorf("[%s] %s", la.Error.Code, la.Error.Message)
	}

	result := &models.QueryResponse{}

	for _, t := range la.Tables {
		table := models.TableResult{
			TableName: t.Name,
		}

		// Convert columns: LA uses "name"/"type", ADX uses "ColumnName"/"DataType"/"ColumnType"
		for _, col := range t.Columns {
			table.Columns = append(table.Columns, models.Column{
				Name:     col.Name,
				DataType: mapLATypeToDataType(col.Type),
				Type:     col.Type,
			})
		}

		// Convert rows — LA returns [][]any which matches our format
		table.Rows = append(table.Rows, t.Rows...)

		result.Tables = append(result.Tables, table)
	}

	return result, nil
}

// mapLATypeToDataType maps Log Analytics types to .NET System types.
func mapLATypeToDataType(laType string) string {
	switch laType {
	case "string":
		return "System.String"
	case "datetime":
		return "System.DateTime"
	case "bool":
		return "System.Boolean"
	case "int":
		return "System.Int32"
	case "long":
		return "System.Int64"
	case "real", "double":
		return "System.Double"
	case "decimal":
		return "System.Data.SqlTypes.SqlDecimal"
	case "timespan":
		return "System.TimeSpan"
	case "guid":
		return "System.Guid"
	case "dynamic":
		return "System.Object"
	default:
		return "System.String"
	}
}

// TableInfo holds table metadata returned by the Log Analytics metadata API.
type TableInfo struct {
	Name     string `json:"name"`
	Category string `json:"category"`
}

// FunctionInfo holds function metadata returned by the Log Analytics metadata API.
type FunctionInfo struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Body        string `json:"body,omitempty"`
}

// ListTables returns the available tables in the workspace via the LA metadata API.
// Each table includes a category (e.g. "Security", "LogManagement") for UI grouping.
func (c *SentinelClient) ListTables() ([]TableInfo, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	url := fmt.Sprintf("%s/%s/metadata", logAnalyticsBaseURL, c.WorkspaceID)

	httpReq, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("metadata API error (%d): %s", resp.StatusCode, parseLAError(body))
	}

	var meta struct {
		Tables []struct {
			Name       string `json:"name"`
			Category   string `json:"category"`
			IsTutorial bool   `json:"isTutorial"`
		} `json:"tables"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("decode metadata: %w", err)
	}

	var tables []TableInfo
	for _, t := range meta.Tables {
		if t.IsTutorial {
			continue
		}
		cat := t.Category
		tables = append(tables, TableInfo{
			Name:     t.Name,
			Category: cat,
		})
	}
	return tables, nil
}

// ListFunctions returns saved functions from the workspace via the LA metadata API.
func (c *SentinelClient) ListFunctions() ([]FunctionInfo, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	url := fmt.Sprintf("%s/%s/metadata", logAnalyticsBaseURL, c.WorkspaceID)

	httpReq, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("metadata API error (%d): %s", resp.StatusCode, parseLAError(body))
	}

	var meta struct {
		Functions []struct {
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
			Body        string `json:"body"`
		} `json:"functions"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("decode metadata: %w", err)
	}

	var functions []FunctionInfo
	for _, f := range meta.Functions {
		name := f.DisplayName
		if name == "" {
			name = f.Name
		}
		functions = append(functions, FunctionInfo{
			Name:        name,
			DisplayName: f.DisplayName,
			Body:        f.Body,
		})
	}
	return functions, nil
}

// parseLAError extracts a readable error from a Log Analytics error response.
func parseLAError(body []byte) string {
	var errResp struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &errResp); err != nil || errResp.Error.Message == "" {
		s := string(body)
		if len(s) > 200 {
			s = s[:200] + "..."
		}
		return s
	}
	return fmt.Sprintf("[%s] %s", errResp.Error.Code, errResp.Error.Message)
}
