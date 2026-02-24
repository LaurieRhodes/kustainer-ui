package harvester

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ARMClient provides paginated access to Azure Resource Manager REST APIs.
// It handles pagination via nextLink, rate-limit backoff via Retry-After,
// and exponential retry for transient errors.
type ARMClient struct {
	tokenFunc func() (string, error) // Returns a valid ARM bearer token
	http      *http.Client
}

// NewARMClient creates an ARM REST client using the provided token function.
// The tokenFunc is called before each request; it should handle refresh internally.
func NewARMClient(tokenFunc func() (string, error)) *ARMClient {
	return &ARMClient{
		tokenFunc: tokenFunc,
		http: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

const armBaseURL = "https://management.azure.com"

// ListSubscriptionResources returns all resources in a subscription.
// Uses: GET /subscriptions/{id}/resources?api-version=2021-04-01
func (c *ARMClient) ListSubscriptionResources(subscriptionID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/subscriptions/%s/resources?api-version=2024-03-01", armBaseURL, subscriptionID)
	return c.paginatedGet(url, "resources")
}

// ListResourceGroups returns all resource groups in a subscription.
// Uses: GET /subscriptions/{id}/resourcegroups?api-version=2021-04-01
func (c *ARMClient) ListResourceGroups(subscriptionID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/subscriptions/%s/resourcegroups?api-version=2024-03-01", armBaseURL, subscriptionID)
	return c.paginatedGet(url, "resource groups")
}

// ListRoleAssignments returns all RBAC role assignments in a subscription.
// Uses: GET /subscriptions/{id}/providers/Microsoft.Authorization/roleAssignments?api-version=2022-04-01
func (c *ARMClient) ListRoleAssignments(subscriptionID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/subscriptions/%s/providers/Microsoft.Authorization/roleAssignments?api-version=2022-04-01&$filter=atScope()", armBaseURL, subscriptionID)
	return c.paginatedGet(url, "role assignments")
}

// ListRoleDefinitions returns all RBAC role definitions (built-in + custom) in a subscription.
// Uses: GET /subscriptions/{id}/providers/Microsoft.Authorization/roleDefinitions?api-version=2022-04-01
func (c *ARMClient) ListRoleDefinitions(subscriptionID string) ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/subscriptions/%s/providers/Microsoft.Authorization/roleDefinitions?api-version=2022-04-01", armBaseURL, subscriptionID)
	return c.paginatedGet(url, "role definitions")
}

// ListSubscriptions returns all subscriptions visible to the authenticated identity.
// Uses: GET /subscriptions?api-version=2022-12-01
func (c *ARMClient) ListSubscriptions() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/subscriptions?api-version=2022-12-01", armBaseURL)
	return c.paginatedGet(url, "subscriptions")
}

// ListManagementGroups returns all management groups visible to the authenticated identity.
// Uses: GET /providers/Microsoft.Management/managementGroups?api-version=2021-04-01
func (c *ARMClient) ListManagementGroups() ([]map[string]interface{}, error) {
	url := fmt.Sprintf("%s/providers/Microsoft.Management/managementGroups?api-version=2021-04-01", armBaseURL)
	return c.paginatedGet(url, "management groups")
}

// GetManagementGroupDetails returns a single management group with its children expanded.
// Uses: GET /providers/Microsoft.Management/managementGroups/{id}?api-version=2021-04-01&$expand=children&$recurse=false
func (c *ARMClient) GetManagementGroupDetails(mgName string) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s/providers/Microsoft.Management/managementGroups/%s?api-version=2021-04-01&$expand=children&$recurse=false", armBaseURL, mgName)
	body, err := c.doGet(url)
	if err != nil {
		return nil, err
	}
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshal management group detail: %w", err)
	}
	return result, nil
}

// DiscoverAPIVersions queries the ARM providers endpoint to build a map of
// resource type → latest stable API version for every registered provider.
// Keys are stored in lowercase for case-insensitive lookup.
// This mirrors Get-AzureAPIVersions from the Function App.
func (c *ARMClient) DiscoverAPIVersions(subscriptionID string) (map[string]string, error) {
	url := fmt.Sprintf("%s/subscriptions/%s/providers/?api-version=2021-04-01", armBaseURL, subscriptionID)

	body, err := c.doGet(url)
	if err != nil {
		return nil, fmt.Errorf("discover API versions: %w", err)
	}

	var resp struct {
		Value []struct {
			Namespace     string `json:"namespace"`
			ResourceTypes []struct {
				ResourceType string   `json:"resourceType"`
				APIVersions  []string `json:"apiVersions"`
			} `json:"resourceTypes"`
		} `json:"value"`
	}

	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal providers: %w", err)
	}

	versions := make(map[string]string)
	for _, ns := range resp.Value {
		for _, rt := range ns.ResourceTypes {
			if len(rt.APIVersions) == 0 {
				continue
			}
			// Store lowercase key for case-insensitive matching
			fullType := strings.ToLower(ns.Namespace + "/" + rt.ResourceType)
			latest := pickLatestStableVersion(rt.APIVersions)
			versions[fullType] = latest
		}
	}

	log.Printf("[Harvester] Discovered API versions for %d resource types", len(versions))
	return versions, nil
}

// pickLatestStableVersion returns the latest stable API version from the list,
// falling back to the latest preview if no stable versions exist.
// API versions are in YYYY-MM-DD format, sorted descending by string comparison.
func pickLatestStableVersion(versions []string) string {
	bestStable := ""
	bestPreview := ""

	for _, v := range versions {
		isPreview := strings.Contains(v, "-preview") || strings.Contains(v, "-beta") || strings.Contains(v, "-alpha")
		if isPreview {
			if v > bestPreview {
				bestPreview = v
			}
		} else {
			if v > bestStable {
				bestStable = v
			}
		}
	}

	if bestStable != "" {
		return bestStable
	}
	return bestPreview
}

// EnrichResource fetches the full resource body using the type-specific API version.
// On 400 NoRegisteredProviderFound errors, it parses the supported versions from the
// error response, retries with the best match, and updates the apiVersions map so
// subsequent resources of the same type benefit from the correction.
func (c *ARMClient) EnrichResource(resourceID string, apiVersions map[string]string) (map[string]interface{}, error) {
	// Extract resource type from the resource ID
	resourceType := extractResourceTypeFromID(resourceID)
	if resourceType == "" {
		return nil, fmt.Errorf("could not extract resource type from: %s", resourceID)
	}

	apiVersion, ok := apiVersions[strings.ToLower(resourceType)]
	if !ok {
		apiVersion = "2021-04-01"
	}

	result, err := c.GetResourceDetail(resourceID, apiVersion)
	if err == nil {
		return result, nil
	}

	// Check if this is a NoRegisteredProviderFound error with version hints
	errStr := err.Error()
	if !strings.Contains(errStr, "NoRegisteredProviderFound") {
		return nil, err
	}

	// Parse supported versions from the error message
	// Format: "The supported api-versions are '2018-06-01-preview, 2020-02-12, 2021-08-01, ...'"
	correctedVersion := parseVersionsFromError(errStr)
	if correctedVersion == "" {
		return nil, err
	}

	log.Printf("[Harvester] API version correction: %s -> %s for %s", apiVersion, correctedVersion, resourceType)

	// Update the shared map so all subsequent resources of this type use the corrected version
	apiVersions[strings.ToLower(resourceType)] = correctedVersion

	// Retry with the corrected version
	return c.GetResourceDetail(resourceID, correctedVersion)
}

// parseVersionsFromError extracts API versions from a NoRegisteredProviderFound error
// message and returns the latest stable version.
// Expected format: "The supported api-versions are '2018-06-01-preview, 2020-02-12, 2021-08-01'"
func parseVersionsFromError(errMsg string) string {
	marker := "The supported api-versions are '"
	idx := strings.Index(errMsg, marker)
	if idx < 0 {
		return ""
	}

	start := idx + len(marker)
	// Find the closing quote
	rest := errMsg[start:]
	end := strings.Index(rest, "'")
	if end < 0 {
		// Try to find end of the version list before truncation
		end = len(rest)
	}

	versionStr := rest[:end]
	versions := strings.Split(versionStr, ", ")

	// Clean up and pick best version
	var cleaned []string
	for _, v := range versions {
		v = strings.TrimSpace(v)
		if v != "" {
			cleaned = append(cleaned, v)
		}
	}

	if len(cleaned) == 0 {
		return ""
	}

	return pickLatestStableVersion(cleaned)
}

// GetResourceDetail fetches the full resource body using its type-specific API version.
// Uses: GET {resourceId}?api-version={apiVersion}
func (c *ARMClient) GetResourceDetail(resourceID, apiVersion string) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s%s?api-version=%s", armBaseURL, resourceID, apiVersion)

	body, err := c.doGet(url)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshal resource detail: %w", err)
	}
	return result, nil
}

// paginatedGet follows nextLink pagination and collects all results.
func (c *ARMClient) paginatedGet(url string, label string) ([]map[string]interface{}, error) {
	var allResults []map[string]interface{}
	pageCount := 0

	for url != "" {
		pageCount++
		body, err := c.doGet(url)
		if err != nil {
			return allResults, fmt.Errorf("page %d of %s: %w", pageCount, label, err)
		}

		var resp ARMListResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return allResults, fmt.Errorf("unmarshal page %d of %s: %w", pageCount, label, err)
		}

		allResults = append(allResults, resp.Value...)
		url = resp.ResolveNextLink()

		// Log pagination details for debugging incomplete harvests
		log.Printf("[Harvester] %s page %d: %d items (nextLink=%q, @odata.nextLink=%q)",
			label, pageCount, len(resp.Value), resp.NextLink, resp.ODataNextLink)

		if pageCount%5 == 0 {
			log.Printf("[Harvester] %s: %d records across %d pages so far", label, len(allResults), pageCount)
		}
	}

	log.Printf("[Harvester] %s: %d total records (%d pages)", label, len(allResults), pageCount)
	return allResults, nil
}

// doGet executes a single GET request with auth, retry, and rate-limit handling.
func (c *ARMClient) doGet(url string) ([]byte, error) {
	const maxRetries = 3

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			log.Printf("[Harvester] Retry %d/%d after %v for %s", attempt, maxRetries, backoff, truncateURL(url))
			time.Sleep(backoff)
		}

		token, err := c.tokenFunc()
		if err != nil {
			return nil, fmt.Errorf("acquire token: %w", err)
		}

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")

		resp, err := c.http.Do(req)
		if err != nil {
			if attempt < maxRetries {
				continue // transient network error
			}
			return nil, fmt.Errorf("http get: %w", err)
		}

		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusOK:
			return body, nil

		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == 503:
			// Rate limited — respect Retry-After header
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			log.Printf("[Harvester] Rate limited (%d), waiting %v", resp.StatusCode, retryAfter)
			time.Sleep(retryAfter)
			continue

		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return nil, fmt.Errorf("auth error %d: %s", resp.StatusCode, truncateBody(body))

		case resp.StatusCode == http.StatusNotFound:
			return nil, fmt.Errorf("not found (404): %s", truncateURL(url))

		case resp.StatusCode >= 500:
			if attempt < maxRetries {
				continue // transient server error
			}
			return nil, fmt.Errorf("server error %d: %s", resp.StatusCode, truncateBody(body))

		default:
			return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, truncateBody(body))
		}
	}

	return nil, fmt.Errorf("exhausted retries for %s", truncateURL(url))
}

// doPost performs an HTTP POST with Bearer auth, retry, and rate-limit handling.
// Used for ARM operations like listKeys that require POST.
func (c *ARMClient) doPost(url string, body io.Reader) ([]byte, error) {
	const maxRetries = 3

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			log.Printf("[Harvester] Retry %d/%d after %v for POST %s", attempt, maxRetries, backoff, truncateURL(url))
			time.Sleep(backoff)
		}

		token, err := c.tokenFunc()
		if err != nil {
			return nil, fmt.Errorf("acquire token: %w", err)
		}

		req, err := http.NewRequest("POST", url, body)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Length", "0")

		resp, err := c.http.Do(req)
		if err != nil {
			if attempt < maxRetries {
				continue
			}
			return nil, fmt.Errorf("http post: %w", err)
		}

		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusOK:
			return respBody, nil

		case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == 503:
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			log.Printf("[Harvester] Rate limited (%d), waiting %v", resp.StatusCode, retryAfter)
			time.Sleep(retryAfter)
			continue

		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return nil, fmt.Errorf("auth error %d: %s", resp.StatusCode, truncateBody(respBody))

		case resp.StatusCode >= 500:
			if attempt < maxRetries {
				continue
			}
			return nil, fmt.Errorf("server error %d: %s", resp.StatusCode, truncateBody(respBody))

		default:
			return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, truncateBody(respBody))
		}
	}

	return nil, fmt.Errorf("exhausted retries for POST %s", truncateURL(url))
}

// parseRetryAfter extracts a duration from the Retry-After header.
// Supports both integer seconds and HTTP-date format.
func parseRetryAfter(header string) time.Duration {
	if header == "" {
		return 10 * time.Second // Default backoff
	}

	// Try integer seconds first
	if secs, err := strconv.Atoi(header); err == nil {
		return time.Duration(secs) * time.Second
	}

	// Try HTTP-date format
	if t, err := time.Parse(time.RFC1123, header); err == nil {
		delay := time.Until(t)
		if delay > 0 {
			return delay
		}
	}

	return 10 * time.Second
}

// truncateURL returns a shortened URL for log readability.
func truncateURL(url string) string {
	if len(url) > 120 {
		return url[:120] + "..."
	}
	return url
}

// truncateBody returns a shortened response body for error messages.
func truncateBody(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) > 1000 {
		return s[:1000] + "..."
	}
	return s
}

// extractResourceTypeFromID parses the resource type (e.g. "Microsoft.Compute/virtualMachines")
// from an ARM resource ID by finding the last "providers" segment.
func extractResourceTypeFromID(resourceID string) string {
	parts := strings.Split(resourceID, "/")
	lastProviderIdx := -1
	for i, p := range parts {
		if strings.EqualFold(p, "providers") {
			lastProviderIdx = i
		}
	}
	if lastProviderIdx == -1 || lastProviderIdx+2 >= len(parts) {
		return ""
	}
	return parts[lastProviderIdx+1] + "/" + parts[lastProviderIdx+2]
}
