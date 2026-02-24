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

const resourceGraphURL = "https://management.azure.com/providers/Microsoft.ResourceGraph/resources?api-version=2024-04-01"

// ResourceGraphClient handles KQL queries against Azure Resource Graph.
type ResourceGraphClient struct {
	SubscriptionID string
	TokenFunc      func() (string, error)
	HTTP           *http.Client
}

// NewResourceGraphClient creates a client for Azure Resource Graph queries.
func NewResourceGraphClient(subscriptionID string, tokenFunc func() (string, error)) *ResourceGraphClient {
	return &ResourceGraphClient{
		SubscriptionID: subscriptionID,
		TokenFunc:      tokenFunc,
		HTTP: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// resourceGraphRequest is the POST body for Resource Graph queries.
type resourceGraphRequest struct {
	Subscriptions []string                     `json:"subscriptions"`
	Query         string                       `json:"query"`
	Options       *resourceGraphRequestOptions `json:"options,omitempty"`
}

type resourceGraphRequestOptions struct {
	ResultFormat string `json:"resultFormat"` // "table" or "objectArray"
}

// resourceGraphResponse is the JSON response from Resource Graph.
type resourceGraphResponse struct {
	TotalRecords    int                 `json:"totalRecords"`
	Count           int                 `json:"count"`
	ResultTruncated string              `json:"resultTruncated"`
	Data            resourceGraphData   `json:"data"`
	Error           *resourceGraphError `json:"error,omitempty"`
}

type resourceGraphData struct {
	Columns []resourceGraphColumn `json:"columns"`
	Rows    [][]any               `json:"rows"`
}

type resourceGraphColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type resourceGraphError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"details,omitempty"`
}

// ExecuteQuery runs a KQL query against Azure Resource Graph.
// The database parameter is ignored — queries span the subscription.
func (c *ResourceGraphClient) ExecuteQuery(database, query string) (*models.QueryResponse, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	reqBody := resourceGraphRequest{
		Subscriptions: []string{c.SubscriptionID},
		Query:         query,
		Options:       &resourceGraphRequestOptions{ResultFormat: "table"},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", resourceGraphURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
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

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("Resource Graph authentication failed — please re-authenticate the connection from Data Sources")
		}
		return nil, fmt.Errorf("Resource Graph query error: %s", parseRGError(body))
	}

	return normaliseRGResponse(body)
}

// ExecuteManagement is not supported for Resource Graph.
func (c *ResourceGraphClient) ExecuteManagement(database, command string) (*models.QueryResponse, error) {
	return nil, fmt.Errorf("management commands are not supported for Resource Graph connections — use KQL queries only")
}

// normaliseRGResponse converts a Resource Graph API response to our standard QueryResponse.
func normaliseRGResponse(body []byte) (*models.QueryResponse, error) {
	var rg resourceGraphResponse
	if err := json.Unmarshal(body, &rg); err != nil {
		return nil, fmt.Errorf("decode Resource Graph response: %w", err)
	}

	if rg.Error != nil {
		msg := rg.Error.Message
		if len(rg.Error.Details) > 0 {
			msg += ": " + rg.Error.Details[0].Message
		}
		return nil, fmt.Errorf("[%s] %s", rg.Error.Code, msg)
	}

	table := models.TableResult{
		TableName: "PrimaryResult",
	}

	for _, col := range rg.Data.Columns {
		table.Columns = append(table.Columns, models.Column{
			Name:     col.Name,
			DataType: mapRGTypeToDataType(col.Type),
			Type:     col.Type,
		})
	}

	table.Rows = append(table.Rows, rg.Data.Rows...)

	return &models.QueryResponse{
		Tables: []models.TableResult{table},
	}, nil
}

// mapRGTypeToDataType maps Resource Graph types to .NET System types.
func mapRGTypeToDataType(rgType string) string {
	switch rgType {
	case "string":
		return "System.String"
	case "integer":
		return "System.Int64"
	case "number":
		return "System.Double"
	case "boolean":
		return "System.Boolean"
	case "object":
		return "System.Object"
	default:
		return "System.String"
	}
}

// parseRGError extracts a readable error from a Resource Graph error response.
func parseRGError(body []byte) string {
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
