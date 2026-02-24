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

// parseADXError extracts a clean, human-readable error message from ADX's JSON error response.
func parseADXError(body []byte) string {
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"@message"`
			Inner   struct {
				Code    string `json:"@errorCode"`
				Message string `json:"@errorMessage"`
				Line    string `json:"@line"`
				Pos     string `json:"@pos"`
			} `json:"innererror"`
		} `json:"error"`
	}

	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Error.Message == "" {
		s := string(body)
		if len(s) > 200 {
			s = s[:200] + "..."
		}
		return s
	}

	e := envelope.Error
	if e.Inner.Code != "" {
		msg := fmt.Sprintf("[%s] %s", e.Inner.Code, e.Inner.Message)
		if e.Inner.Line != "" && e.Inner.Pos != "" {
			msg += fmt.Sprintf(" (line %s, position %s)", e.Inner.Line, e.Inner.Pos)
		}
		return msg
	}

	return e.Message
}

// ADXClient handles authenticated communication with a real Azure Data Explorer cluster.
type ADXClient struct {
	ClusterURI string
	TokenFunc  func() (string, error) // called per-request to get a valid bearer token
	HTTP       *http.Client
}

// NewADXClient creates a client for an ADX cluster.
// tokenFunc should return a valid access token (handling refresh internally).
func NewADXClient(clusterURI string, tokenFunc func() (string, error)) *ADXClient {
	return &ADXClient{
		ClusterURI: clusterURI,
		TokenFunc:  tokenFunc,
		HTTP: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// ExecuteQuery runs a KQL query against the specified database on the ADX cluster.
func (c *ADXClient) ExecuteQuery(database, query string) (*models.QueryResponse, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	req := models.QueryRequest{
		Database: database,
		Query:    query,
	}

	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", c.ClusterURI+"/v1/rest/query", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("x-ms-app", "kustainer-ui")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("ADX authentication failed — please re-authenticate the connection from Data Sources")
		}
		return nil, fmt.Errorf("ADX query error: %s", parseADXError(body))
	}

	var result models.QueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}

// ExecuteManagement runs a management command against the ADX cluster.
func (c *ADXClient) ExecuteManagement(database, command string) (*models.QueryResponse, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	reqBody := map[string]string{
		"db":  database,
		"csl": command,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequest("POST", c.ClusterURI+"/v1/rest/mgmt", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json; charset=utf-8")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("x-ms-app", "kustainer-ui")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("ADX authentication failed — please re-authenticate the connection from Data Sources")
		}
		return nil, fmt.Errorf("ADX command error: %s", parseADXError(body))
	}

	var result models.QueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}
