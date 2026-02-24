// Package kusto provides the Sentinel Management API client for analytics rules.
package kusto

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const armBaseURL = "https://management.azure.com"
const sentinelAPIVersion = "2024-03-01"

// SentinelMgmtClient calls the Azure Resource Manager API for Sentinel analytics rules.
type SentinelMgmtClient struct {
	SubscriptionID string
	ResourceGroup  string
	WorkspaceName  string
	TokenFunc      func() (string, error) // returns management.azure.com scoped token
	HTTP           *http.Client
}

// NewSentinelMgmtClient creates a management client for Sentinel analytics rules.
func NewSentinelMgmtClient(subscriptionID, resourceGroup, workspaceName string, tokenFunc func() (string, error)) *SentinelMgmtClient {
	return &SentinelMgmtClient{
		SubscriptionID: subscriptionID,
		ResourceGroup:  resourceGroup,
		WorkspaceName:  workspaceName,
		TokenFunc:      tokenFunc,
		HTTP: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// sentinelBasePath returns the ARM resource path for the Sentinel workspace.
func (c *SentinelMgmtClient) sentinelBasePath() string {
	return fmt.Sprintf(
		"%s/subscriptions/%s/resourceGroups/%s/providers/Microsoft.OperationalInsights/workspaces/%s/providers/Microsoft.SecurityInsights",
		armBaseURL, c.SubscriptionID, c.ResourceGroup, c.WorkspaceName,
	)
}

// SentinelAnalyticsRule represents a Sentinel scheduled analytics rule from the ARM API.
type SentinelAnalyticsRule struct {
	ID         string `json:"id"`
	Name       string `json:"name"` // GUID
	Kind       string `json:"kind"` // "Scheduled", "Fusion", "MicrosoftSecurityIncidentCreation", "MLBehaviorAnalytics"
	Properties struct {
		DisplayName    string `json:"displayName"`
		Description    string `json:"description"`
		Severity       string `json:"severity"` // "High", "Medium", "Low", "Informational"
		Enabled        bool   `json:"enabled"`
		Query          string `json:"query"`
		QueryFrequency string `json:"queryFrequency"` // ISO 8601 duration, e.g. "PT5H"
		QueryPeriod    string `json:"queryPeriod"`    // ISO 8601 duration, e.g. "P2DT1H30M"

		TriggerOperator  string `json:"triggerOperator"` // "GreaterThan", "LessThan", "Equal", "NotEqual"
		TriggerThreshold int    `json:"triggerThreshold"`

		Tactics    []string `json:"tactics"`
		Techniques []string `json:"techniques"`

		SuppressionDuration string `json:"suppressionDuration"`
		SuppressionEnabled  bool   `json:"suppressionEnabled"`

		AlertRuleTemplateName string `json:"alertRuleTemplateName,omitempty"`
		LastModifiedUtc       string `json:"lastModifiedUtc"`

		EventGroupingSettings *EventGroupingSettings `json:"eventGroupingSettings,omitempty"`
		EntityMappings        []EntityMapping        `json:"entityMappings,omitempty"`
		CustomDetails         map[string]string      `json:"customDetails,omitempty"`
	} `json:"properties"`
}

// EventGroupingSettings controls how events are grouped into alerts.
type EventGroupingSettings struct {
	AggregationKind string `json:"aggregationKind"` // "SingleAlert" or "AlertPerResult"
}

// EntityMapping maps query columns to Sentinel entity types.
type EntityMapping struct {
	EntityType    string         `json:"entityType"` // "Account", "Host", "IP", "URL", etc.
	FieldMappings []FieldMapping `json:"fieldMappings"`
}

// FieldMapping maps a query column to an entity field.
type FieldMapping struct {
	Identifier string `json:"identifier"` // Entity field, e.g. "FullName", "Address"
	ColumnName string `json:"columnName"` // KQL column name
}

// ListAnalyticsRules returns all Sentinel analytics rules from the workspace.
func (c *SentinelMgmtClient) ListAnalyticsRules() ([]SentinelAnalyticsRule, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get management token: %w", err)
	}

	url := fmt.Sprintf("%s/alertRules?api-version=%s", c.sentinelBasePath(), sentinelAPIVersion)

	var allRules []SentinelAnalyticsRule

	for url != "" {
		httpReq, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		httpReq.Header.Set("Authorization", "Bearer "+token)
		httpReq.Header.Set("Accept", "application/json")

		resp, err := c.HTTP.Do(httpReq)
		if err != nil {
			return nil, fmt.Errorf("http get: %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("read response: %w", err)
		}

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("not authorized for Sentinel Management API — ensure your app registration has 'Microsoft Sentinel Reader' role on the resource group")
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("Sentinel API error (%d): %s", resp.StatusCode, truncateStr(string(body), 300))
		}

		var page struct {
			Value    []SentinelAnalyticsRule `json:"value"`
			NextLink string                  `json:"nextLink"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("decode response: %w", err)
		}

		allRules = append(allRules, page.Value...)
		url = page.NextLink
	}

	return allRules, nil
}

// GetAnalyticsRule returns a single analytics rule by its GUID.
func (c *SentinelMgmtClient) GetAnalyticsRule(ruleID string) (*SentinelAnalyticsRule, error) {
	token, err := c.TokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get management token: %w", err)
	}

	url := fmt.Sprintf("%s/alertRules/%s?api-version=%s", c.sentinelBasePath(), ruleID, sentinelAPIVersion)

	httpReq, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Accept", "application/json")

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
		return nil, fmt.Errorf("Sentinel API error (%d): %s", resp.StatusCode, truncateStr(string(body), 300))
	}

	var rule SentinelAnalyticsRule
	if err := json.Unmarshal(body, &rule); err != nil {
		return nil, fmt.Errorf("decode rule: %w", err)
	}

	return &rule, nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
