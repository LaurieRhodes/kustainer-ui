package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultClientID is the Azure CLI public client — universally supports device code flow.
	DefaultClientID = "04b07795-a710-4532-b849-546ec1464985"

	// DataLakeClientID is Microsoft's Sentinel extension client — required for Security Platform scope.
	DataLakeClientID = "4d6257d2-8e40-4f75-8da7-9cc73eab0764"

	// GraphClientID is Microsoft Graph PowerShell — pre-consented in most tenants for Graph API.
	GraphClientID = "14d82eec-204b-4c2f-b7e8-296a70dab67e"

	// DefaultTenantID allows any organizational account to authenticate.
	DefaultTenantID = "common"

	// KustoScope is the OAuth2 scope for Azure Data Explorer / Fabric EventHouse KQL queries.
	KustoScope = "https://api.kusto.windows.net/.default offline_access"

	// FabricAPIScope is the OAuth2 scope for Fabric REST API (EventHouse discovery).
	FabricAPIScope = "https://api.fabric.microsoft.com/.default offline_access"

	microsoftLoginBase = "https://login.microsoftonline.com"
)

// DeviceCodeResponse is the initial response from the device code endpoint.
type DeviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
	Message         string `json:"message"`
}

// TokenResponse is the OAuth2 token response.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`

	// Error fields for polling
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// DeviceCodeFlow manages the Microsoft OAuth2 device code authentication flow.
type DeviceCodeFlow struct {
	ClientID string
	TenantID string
	Scope    string // e.g. "https://mycluster.kusto.windows.net/.default offline_access"
}

// NewDeviceCodeFlow creates a flow for authenticating to an ADX cluster.
func NewDeviceCodeFlow(clusterURI, tenantID, clientID string) *DeviceCodeFlow {
	if clientID == "" {
		clientID = DefaultClientID
	}
	if tenantID == "" {
		tenantID = DefaultTenantID
	}

	// Build the scope: cluster resource + offline_access for refresh tokens
	scope := strings.TrimRight(clusterURI, "/") + "/.default offline_access"

	return &DeviceCodeFlow{
		ClientID: clientID,
		TenantID: tenantID,
		Scope:    scope,
	}
}

// NewDeviceCodeFlowWithScope creates a flow using a pre-built scope string.
// Used by connection types (Sentinel, Data Lake) that don't derive scope from a cluster URI.
func NewDeviceCodeFlowWithScope(scope, tenantID, clientID string) *DeviceCodeFlow {
	if clientID == "" {
		clientID = DefaultClientID
	}
	if tenantID == "" {
		tenantID = DefaultTenantID
	}

	return &DeviceCodeFlow{
		ClientID: clientID,
		TenantID: tenantID,
		Scope:    scope,
	}
}

// RequestCode initiates the device code flow and returns the code for the user to enter.
func (f *DeviceCodeFlow) RequestCode(ctx context.Context) (*DeviceCodeResponse, error) {
	endpoint := fmt.Sprintf("%s/%s/oauth2/v2.0/devicecode", microsoftLoginBase, f.TenantID)

	data := url.Values{
		"client_id": {f.ClientID},
		"scope":     {f.Scope},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request device code: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("device code request failed (%d): %s", resp.StatusCode, string(body))
	}

	var dcResp DeviceCodeResponse
	if err := json.Unmarshal(body, &dcResp); err != nil {
		return nil, fmt.Errorf("decode device code response: %w", err)
	}

	return &dcResp, nil
}

// PollForToken polls the token endpoint until the user authenticates or the code expires.
// It respects the interval from the device code response and the context deadline.
func (f *DeviceCodeFlow) PollForToken(ctx context.Context, deviceCode string, interval int) (*TokenResponse, error) {
	endpoint := fmt.Sprintf("%s/%s/oauth2/v2.0/token", microsoftLoginBase, f.TenantID)

	if interval < 1 {
		interval = 5
	}

	data := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {f.ClientID},
		"device_code": {deviceCode},
	}

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(interval) * time.Second):
		}

		req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(data.Encode()))
		if err != nil {
			return nil, fmt.Errorf("create token request: %w", err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("poll token: %w", err)
		}

		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		var tokenResp TokenResponse
		if err := json.Unmarshal(body, &tokenResp); err != nil {
			return nil, fmt.Errorf("decode token response: %w", err)
		}

		switch tokenResp.Error {
		case "":
			// Success
			return &tokenResp, nil
		case "authorization_pending":
			// User hasn't authenticated yet — keep polling
			log.Printf("Device code auth: waiting for user...")
			continue
		case "slow_down":
			// Back off
			interval += 5
			continue
		case "expired_token":
			return nil, fmt.Errorf("device code expired — user did not authenticate in time")
		default:
			return nil, fmt.Errorf("auth error: %s: %s", tokenResp.Error, tokenResp.ErrorDescription)
		}
	}
}

// RefreshAccessToken uses a refresh token to obtain a new access token.
func RefreshAccessToken(ctx context.Context, tenantID, clientID, refreshToken, scope string) (*TokenResponse, error) {
	if tenantID == "" {
		tenantID = DefaultTenantID
	}
	if clientID == "" {
		clientID = DefaultClientID
	}

	endpoint := fmt.Sprintf("%s/%s/oauth2/v2.0/token", microsoftLoginBase, tenantID)

	data := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"refresh_token": {refreshToken},
		"scope":         {scope},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create refresh request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("refresh token: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, fmt.Errorf("decode refresh response: %w", err)
	}

	if tokenResp.Error != "" {
		return nil, fmt.Errorf("refresh failed: %s: %s", tokenResp.Error, tokenResp.ErrorDescription)
	}

	return &tokenResp, nil
}
