package kusto

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
)

const fabricAPIBase = "https://api.fabric.microsoft.com/v1"

// KustoAuthMetadata contains the authentication metadata returned by a Kusto cluster endpoint.
type KustoAuthMetadata struct {
	AzureAD struct {
		LoginEndpoint          string `json:"LoginEndpoint"`
		KustoClientAppID       string `json:"KustoClientAppId"`
		KustoClientRedirectURI string `json:"KustoClientRedirectUri"`
		KustoServiceResourceID string `json:"KustoServiceResourceId"`
	} `json:"AzureAD"`
}

// DiscoverKustoAuthMetadata fetches the authentication metadata from a Kusto endpoint.
// This returns the correct client app ID and resource/scope to use for token acquisition.
// Works for both ADX and Fabric EventHouse endpoints.
func DiscoverKustoAuthMetadata(clusterURI string) (*KustoAuthMetadata, error) {
	url := clusterURI + "/v1/rest/auth/metadata"

	log.Printf("[KustoAuth] GET %s", url)

	resp, err := http.DefaultClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("metadata endpoint error (%d): %s", resp.StatusCode, string(body))
	}

	var meta KustoAuthMetadata
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("decode metadata: %w", err)
	}

	log.Printf("[KustoAuth] Discovered: ClientAppID=%s, ServiceResourceID=%s",
		meta.AzureAD.KustoClientAppID, meta.AzureAD.KustoServiceResourceID)

	return &meta, nil
}

// FabricEventhouse represents an Eventhouse item returned by the Fabric API.
type FabricEventhouse struct {
	ID          string                `json:"id"`
	DisplayName string                `json:"displayName"`
	Description string                `json:"description,omitempty"`
	WorkspaceID string                `json:"workspaceId"`
	Properties  FabricEventhouseProps `json:"properties"`
}

// FabricEventhouseProps contains the Eventhouse connection URIs.
type FabricEventhouseProps struct {
	QueryServiceURI     string   `json:"queryServiceUri"`
	IngestionServiceURI string   `json:"ingestionServiceUri"`
	DatabasesItemIDs    []string `json:"databasesItemIds"`
}

// FabricEventhouseList is the response from listing eventhouses.
type FabricEventhouseList struct {
	Value []FabricEventhouse `json:"value"`
}

// DiscoverEventhouse retrieves a specific Eventhouse by workspace ID and eventhouse ID.
// Returns the Eventhouse metadata including the queryServiceUri needed for KQL queries.
func DiscoverEventhouse(fabricToken, workspaceID, eventhouseID string) (*FabricEventhouse, error) {
	url := fmt.Sprintf("%s/workspaces/%s/eventhouses/%s", fabricAPIBase, workspaceID, eventhouseID)

	log.Printf("[Fabric] GET %s", url)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+fabricToken)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	log.Printf("[Fabric] Response (%d): %s", resp.StatusCode, truncate(string(body), 500))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Fabric API error (%d): %s", resp.StatusCode, string(body))
	}

	var eh FabricEventhouse
	if err := json.Unmarshal(body, &eh); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &eh, nil
}

// ListEventhouses returns all Eventhouses in a Fabric workspace.
func ListEventhouses(fabricToken, workspaceID string) ([]FabricEventhouse, error) {
	url := fmt.Sprintf("%s/workspaces/%s/eventhouses", fabricAPIBase, workspaceID)

	log.Printf("[Fabric] GET %s", url)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+fabricToken)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	log.Printf("[Fabric] Response (%d): %s", resp.StatusCode, truncate(string(body), 500))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Fabric API error (%d): %s", resp.StatusCode, string(body))
	}

	var list FabricEventhouseList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return list.Value, nil
}
