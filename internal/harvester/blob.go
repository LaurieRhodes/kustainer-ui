package harvester

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ─── Storage account discovery (via ARM) ─────────────────────────────

// StorageAccountInfo holds basic info about a storage account.
type StorageAccountInfo struct {
	Name          string `json:"name"`
	ResourceGroup string `json:"resource_group"`
	Location      string `json:"location"`
	Kind          string `json:"kind"`
	ID            string `json:"id"`
}

// ListStorageAccounts returns all storage accounts in the subscription.
func ListStorageAccounts(arm *ARMClient, subscriptionID string) ([]StorageAccountInfo, error) {
	url := fmt.Sprintf("%s/subscriptions/%s/providers/Microsoft.Storage/storageAccounts?api-version=2023-05-01",
		armBaseURL, subscriptionID)

	results, err := arm.paginatedGet(url, "storage accounts")
	if err != nil {
		return nil, err
	}

	var accounts []StorageAccountInfo
	for _, r := range results {
		name, _ := r["name"].(string)
		id, _ := r["id"].(string)
		location, _ := r["location"].(string)
		kind, _ := r["kind"].(string)

		accounts = append(accounts, StorageAccountInfo{
			Name:          name,
			ResourceGroup: extractResourceGroup(id),
			Location:      location,
			Kind:          kind,
			ID:            id,
		})
	}

	return accounts, nil
}

// GetStorageAccountKey retrieves the first storage account key via the ARM API.
func GetStorageAccountKey(arm *ARMClient, subscriptionID, resourceGroup, accountName string) (string, error) {
	url := fmt.Sprintf("%s/subscriptions/%s/resourceGroups/%s/providers/Microsoft.Storage/storageAccounts/%s/listKeys?api-version=2023-05-01",
		armBaseURL, subscriptionID, resourceGroup, accountName)

	body, err := arm.doPost(url, nil)
	if err != nil {
		return "", fmt.Errorf("list storage keys: %w", err)
	}

	var resp struct {
		Keys []struct {
			KeyName     string `json:"keyName"`
			Value       string `json:"value"`
			Permissions string `json:"permissions"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("parse storage keys: %w", err)
	}
	if len(resp.Keys) == 0 {
		return "", fmt.Errorf("no storage keys returned for %s", accountName)
	}

	return resp.Keys[0].Value, nil
}

// ─── Blob data plane client (SharedKey auth) ─────────────────────────

// BlobClient provides access to Azure Blob Storage using SharedKey authentication.
type BlobClient struct {
	accountName string
	accountKey  []byte // base64-decoded key
	http        *http.Client
}

// NewBlobClient creates a blob client with SharedKey auth.
func NewBlobClient(accountName, accountKey string) *BlobClient {
	decoded, _ := base64.StdEncoding.DecodeString(accountKey)
	return &BlobClient{
		accountName: accountName,
		accountKey:  decoded,
		http: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

// BlobContainerInfo holds basic container metadata.
type BlobContainerInfo struct {
	Name         string `json:"name" xml:"Name"`
	LastModified string `json:"last_modified,omitempty"`
}

// BlobItem represents a single blob in a container.
type BlobItem struct {
	Name          string `json:"name" xml:"Name"`
	ContentLength int64  `json:"content_length"`
	LastModified  string `json:"last_modified,omitempty"`
}

// ListContainers returns all containers in the storage account.
func (bc *BlobClient) ListContainers() ([]BlobContainerInfo, error) {
	url := fmt.Sprintf("https://%s.blob.core.windows.net/?comp=list", bc.accountName)

	body, err := bc.doGet(url, map[string]string{})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}

	var result struct {
		Containers struct {
			Container []struct {
				Name       string `xml:"Name"`
				Properties struct {
					LastModified string `xml:"Last-Modified"`
				} `xml:"Properties"`
			} `xml:"Container"`
		} `xml:"Containers"`
	}
	if err := xml.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse container list: %w", err)
	}

	var containers []BlobContainerInfo
	for _, c := range result.Containers.Container {
		containers = append(containers, BlobContainerInfo{
			Name:         c.Name,
			LastModified: c.Properties.LastModified,
		})
	}
	return containers, nil
}

// ListBlobs returns all blobs in a container with optional prefix filtering.
// For date-partitioned containers, use prefix like "resourceId=/SUBSCRIPTIONS/.../y=2026/m=02/"
func (bc *BlobClient) ListBlobs(container, prefix string) ([]BlobItem, error) {
	var allBlobs []BlobItem
	marker := ""

	for {
		url := fmt.Sprintf("https://%s.blob.core.windows.net/%s?restype=container&comp=list&maxresults=5000",
			bc.accountName, container)
		if prefix != "" {
			url += "&prefix=" + prefix
		}
		if marker != "" {
			url += "&marker=" + marker
		}

		body, err := bc.doGet(url, map[string]string{})
		if err != nil {
			return nil, fmt.Errorf("list blobs: %w", err)
		}

		var result struct {
			Blobs struct {
				Blob []struct {
					Name       string `xml:"Name"`
					Properties struct {
						ContentLength int64  `xml:"Content-Length"`
						LastModified  string `xml:"Last-Modified"`
					} `xml:"Properties"`
				} `xml:"Blob"`
			} `xml:"Blobs"`
			NextMarker string `xml:"NextMarker"`
		}
		if err := xml.Unmarshal(body, &result); err != nil {
			return nil, fmt.Errorf("parse blob list: %w", err)
		}

		for _, b := range result.Blobs.Blob {
			allBlobs = append(allBlobs, BlobItem{
				Name:          b.Name,
				ContentLength: b.Properties.ContentLength,
				LastModified:  b.Properties.LastModified,
			})
		}

		marker = result.NextMarker
		if marker == "" {
			break
		}
	}

	return allBlobs, nil
}

// DownloadBlob returns a streaming reader for a blob's content.
// The caller must close the returned ReadCloser.
func (bc *BlobClient) DownloadBlob(container, blobName string) (io.ReadCloser, error) {
	url := fmt.Sprintf("https://%s.blob.core.windows.net/%s/%s",
		bc.accountName, container, blobName)

	now := time.Now().UTC().Format(http.TimeFormat)
	headers := map[string]string{
		"x-ms-date":    now,
		"x-ms-version": "2023-11-03",
	}

	authHeader := bc.sharedKeyAuth("GET", url, headers)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", authHeader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := bc.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download blob: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("download blob %s: status %d: %s", blobName, resp.StatusCode, truncateBody(body))
	}

	return resp.Body, nil
}

// ─── HTTP + SharedKey auth ───────────────────────────────────────────

func (bc *BlobClient) doGet(url string, extraHeaders map[string]string) ([]byte, error) {
	now := time.Now().UTC().Format(http.TimeFormat)
	headers := map[string]string{
		"x-ms-date":    now,
		"x-ms-version": "2023-11-03",
	}
	for k, v := range extraHeaders {
		headers[k] = v
	}

	authHeader := bc.sharedKeyAuth("GET", url, headers)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", authHeader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := bc.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("blob storage error %d: %s", resp.StatusCode, truncateBody(body))
	}

	return body, nil
}

// sharedKeyAuth computes the SharedKey Authorization header for Azure Blob Storage.
// Format: SharedKey {account}:{signature}
// See: https://learn.microsoft.com/en-us/rest/api/storageservices/authorize-with-shared-key
func (bc *BlobClient) sharedKeyAuth(method, rawURL string, headers map[string]string) string {
	// Parse URL components
	urlParts := strings.SplitN(rawURL, "?", 2)
	pathPart := ""
	queryPart := ""
	if idx := strings.Index(urlParts[0], ".blob.core.windows.net"); idx > 0 {
		pathPart = urlParts[0][idx+len(".blob.core.windows.net"):]
	}
	if len(urlParts) > 1 {
		queryPart = urlParts[1]
	}

	// Build canonicalized headers (x-ms-* sorted)
	var msHeaders []string
	for k, v := range headers {
		if strings.HasPrefix(strings.ToLower(k), "x-ms-") {
			msHeaders = append(msHeaders, strings.ToLower(k)+":"+v)
		}
	}
	sort.Strings(msHeaders)
	canonicalizedHeaders := strings.Join(msHeaders, "\n")

	// Build canonicalized resource
	canonicalizedResource := "/" + bc.accountName + pathPart
	if queryPart != "" {
		// Parse and sort query params
		params := parseQueryParams(queryPart)
		var keys []string
		for k := range params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			canonicalizedResource += "\n" + strings.ToLower(k) + ":" + params[k]
		}
	}

	// StringToSign for SharedKey (Blob service)
	stringToSign := strings.Join([]string{
		method,                // HTTP verb
		"",                    // Content-Encoding
		"",                    // Content-Language
		"",                    // Content-Length (empty for GET)
		"",                    // Content-MD5
		"",                    // Content-Type
		"",                    // Date (using x-ms-date instead)
		"",                    // If-Modified-Since
		"",                    // If-Match
		"",                    // If-None-Match
		"",                    // If-Unmodified-Since
		"",                    // Range
		canonicalizedHeaders,  // CanonicalizedHeaders
		canonicalizedResource, // CanonicalizedResource
	}, "\n")

	// HMAC-SHA256 signature
	mac := hmac.New(sha256.New, bc.accountKey)
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	return fmt.Sprintf("SharedKey %s:%s", bc.accountName, signature)
}

// parseQueryParams parses URL query string into a map.
func parseQueryParams(query string) map[string]string {
	params := make(map[string]string)
	for _, pair := range strings.Split(query, "&") {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) == 2 {
			params[kv[0]] = kv[1]
		} else if len(kv) == 1 {
			params[kv[0]] = ""
		}
	}
	return params
}

// ─── Date-range blob filtering ───────────────────────────────────────

// FilterBlobsByDateRange filters blobs by their date-partitioned path.
// Azure diagnostic logs use: .../y=YYYY/m=MM/d=DD/h=HH/m=MM/...
func FilterBlobsByDateRange(blobs []BlobItem, dateFrom, dateTo string) []BlobItem {
	if dateFrom == "" && dateTo == "" {
		return blobs
	}

	var filtered []BlobItem
	for _, b := range blobs {
		blobDate := extractBlobDate(b.Name)
		if blobDate == "" {
			// Can't determine date — include it
			filtered = append(filtered, b)
			continue
		}

		if dateFrom != "" && blobDate < dateFrom {
			continue
		}
		if dateTo != "" && blobDate > dateTo {
			continue
		}
		filtered = append(filtered, b)
	}

	log.Printf("[Blob] Filtered %d → %d blobs for range %s to %s", len(blobs), len(filtered), dateFrom, dateTo)
	return filtered
}

// extractBlobDate pulls a YYYY-MM-DD date from the y=YYYY/m=MM/d=DD path pattern.
func extractBlobDate(blobName string) string {
	parts := strings.Split(blobName, "/")
	var year, month, day string
	for _, p := range parts {
		switch {
		case strings.HasPrefix(p, "y="):
			year = strings.TrimPrefix(p, "y=")
		case strings.HasPrefix(p, "m="):
			month = strings.TrimPrefix(p, "m=")
		case strings.HasPrefix(p, "d="):
			day = strings.TrimPrefix(p, "d=")
		}
	}
	if year == "" || month == "" || day == "" {
		return ""
	}
	// Pad to 2 digits
	if len(month) == 1 {
		month = "0" + month
	}
	if len(day) == 1 {
		day = "0" + day
	}
	return year + "-" + month + "-" + day
}

// BuildDatePrefixes generates blob path prefixes for each day in a date range.
// This enables efficient listing by only scanning relevant date partitions.
func BuildDatePrefixes(dateFrom, dateTo string) []string {
	start, err := time.Parse("2006-01-02", dateFrom)
	if err != nil {
		return nil
	}

	end := time.Now()
	if dateTo != "" {
		if t, err := time.Parse("2006-01-02", dateTo); err == nil {
			end = t
		}
	}

	var prefixes []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		prefix := fmt.Sprintf("y=%d/m=%02d/d=%02d/",
			d.Year(), d.Month(), d.Day())
		prefixes = append(prefixes, prefix)
	}
	return prefixes
}
