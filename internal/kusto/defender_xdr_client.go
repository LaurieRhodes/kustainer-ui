package kusto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"kustainer-ui/internal/models"
	"log"
	"net/http"
	"time"
)

const defenderAHURL = "https://api.security.microsoft.com/api/advancedhunting/run"

// DefenderXDRClient handles Advanced Hunting queries against Microsoft Defender XDR.
type DefenderXDRClient struct {
	TokenFunc func() (string, error)
	HTTP      *http.Client
}

// NewDefenderXDRClient creates a client for Defender XDR Advanced Hunting.
func NewDefenderXDRClient(tokenFunc func() (string, error)) *DefenderXDRClient {
	return &DefenderXDRClient{
		TokenFunc: tokenFunc,
		HTTP: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// defenderAHRequest is the POST body for Advanced Hunting queries.
type defenderAHRequest struct {
	Query string `json:"Query"`
}

// defenderAHResponse is the JSON response from Advanced Hunting.
type defenderAHResponse struct {
	Schema  []defenderAHColumn `json:"Schema"`
	Results []map[string]any   `json:"Results"`
	Error   *defenderAHError   `json:"error,omitempty"`
}

type defenderAHColumn struct {
	Name string `json:"Name"`
	Type string `json:"Type"`
}

type defenderAHError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ExecuteQuery runs an Advanced Hunting KQL query against Defender XDR.
// The database parameter is ignored — queries span the entire Defender dataset.
func (c *DefenderXDRClient) ExecuteQuery(database, query string) (*models.QueryResponse, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	reqBody := defenderAHRequest{Query: query}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", defenderAHURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		log.Printf("[DefenderXDR] Auth failure (HTTP %d): %s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("Defender XDR auth error (HTTP %d): %s", resp.StatusCode, string(body))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Defender XDR query error (HTTP %d): %s", resp.StatusCode, parseDefenderError(body))
	}

	return normaliseDefenderResponse(body)
}

// ExecuteManagement is not supported for Defender XDR.
func (c *DefenderXDRClient) ExecuteManagement(database, command string) (*models.QueryResponse, error) {
	return nil, fmt.Errorf("management commands are not supported for Defender XDR connections — use KQL queries only")
}

// normaliseDefenderResponse converts a Defender AH response to our standard QueryResponse.
// Defender returns {Schema: [{Name, Type}], Results: [{col: val, ...}]} — row-oriented.
func normaliseDefenderResponse(body []byte) (*models.QueryResponse, error) {
	var ah defenderAHResponse
	if err := json.Unmarshal(body, &ah); err != nil {
		return nil, fmt.Errorf("decode Defender response: %w", err)
	}

	if ah.Error != nil {
		return nil, fmt.Errorf("[%s] %s", ah.Error.Code, ah.Error.Message)
	}

	table := models.TableResult{
		TableName: "PrimaryResult",
	}

	// Build columns from Schema
	for _, col := range ah.Schema {
		table.Columns = append(table.Columns, models.Column{
			Name:     col.Name,
			DataType: mapDefenderTypeToDataType(col.Type),
			Type:     col.Type,
		})
	}

	// Convert row-oriented Results to column-ordered rows
	for _, result := range ah.Results {
		row := make([]any, len(ah.Schema))
		for i, col := range ah.Schema {
			row[i] = result[col.Name]
		}
		table.Rows = append(table.Rows, row)
	}

	return &models.QueryResponse{
		Tables: []models.TableResult{table},
	}, nil
}

// DefenderXDRTables returns the well-known Defender XDR Advanced Hunting tables.
func DefenderXDRTables() []struct {
	Name     string
	Category string
} {
	return []struct {
		Name     string
		Category string
	}{
		// Alerts & Incidents
		{"AlertInfo", "Alerts"},
		{"AlertEvidence", "Alerts"},

		// Device (Defender for Endpoint)
		{"DeviceEvents", "Endpoint"},
		{"DeviceFileEvents", "Endpoint"},
		{"DeviceFileCertificateInfo", "Endpoint"},
		{"DeviceImageLoadEvents", "Endpoint"},
		{"DeviceInfo", "Endpoint"},
		{"DeviceLogonEvents", "Endpoint"},
		{"DeviceNetworkEvents", "Endpoint"},
		{"DeviceNetworkInfo", "Endpoint"},
		{"DeviceProcessEvents", "Endpoint"},
		{"DeviceRegistryEvents", "Endpoint"},
		{"DeviceTvmHardwareFirmware", "Endpoint"},
		{"DeviceTvmInfoGathering", "Endpoint"},
		{"DeviceTvmSecureConfigurationAssessment", "Endpoint"},
		{"DeviceTvmSoftwareInventory", "Endpoint"},
		{"DeviceTvmSoftwareVulnerabilities", "Endpoint"},

		// Email (Defender for Office 365)
		{"EmailAttachmentInfo", "Email"},
		{"EmailEvents", "Email"},
		{"EmailPostDeliveryEvents", "Email"},
		{"EmailUrlInfo", "Email"},
		{"UrlClickEvents", "Email"},

		// Identity (Defender for Identity / Entra ID)
		{"IdentityDirectoryEvents", "Identity"},
		{"IdentityLogonEvents", "Identity"},
		{"IdentityQueryEvents", "Identity"},
		{"AADSignInEventsBeta", "Identity"},
		{"AADSpnSignInEventsBeta", "Identity"},

		// Cloud App (Defender for Cloud Apps)
		{"CloudAppEvents", "Cloud Apps"},

		// Threat Intelligence
		{"BehaviorInfo", "Threat Intel"},
		{"BehaviorEntities", "Threat Intel"},

		// Exposure Management
		{"ExposureGraphNodes", "Exposure"},
		{"ExposureGraphEdges", "Exposure"},
	}
}

// mapDefenderXDRType maps Defender AH types to .NET System types.
// Reuses mapDefenderTypeToDataType from datalake_client.go for common types.

// parseDefenderError extracts a readable error from a Defender AH error response.
func parseDefenderError(body []byte) string {
	var errResp struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &errResp); err != nil || errResp.Error.Message == "" {
		s := string(body)
		if len(s) > 300 {
			s = s[:300] + "..."
		}
		return s
	}
	return fmt.Sprintf("[%s] %s", errResp.Error.Code, errResp.Error.Message)
}
