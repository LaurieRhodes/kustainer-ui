// Package connections manages connection profiles with encrypted token storage.
// Supports ADX clusters, Sentinel/Log Analytics workspaces, and Security Data Lake.
package connections

import (
	"time"
)

// ConnectionType identifies the service type of a connection.
type ConnectionType string

const (
	ConnADX            ConnectionType = "adx"
	ConnSentinel       ConnectionType = "sentinel"       // Log Analytics workspace (Sentinel SIEM)
	ConnDataLake       ConnectionType = "datalake"       // Sentinel Security Data Lake
	ConnEventHouse     ConnectionType = "eventhouse"     // Fabric EventHouse (KQL database)
	ConnResourceGraph  ConnectionType = "resource-graph" // Azure Resource Graph
	ConnDefenderXDR    ConnectionType = "defender"       // Microsoft Defender XDR Advanced Hunting
	ConnMicrosoftGraph ConnectionType = "graph"          // Microsoft Graph API (Entra ID users, groups)
)

// AuthMethod identifies how a connection authenticates.
type AuthMethod string

const (
	AuthDeviceCode       AuthMethod = "device_code"
	AuthServicePrincipal AuthMethod = "service_principal" // future
)

// AuthStatus represents the current authentication state.
type AuthStatus string

const (
	StatusDisconnected AuthStatus = "disconnected"
	StatusAuthPending  AuthStatus = "auth_pending"
	StatusConnected    AuthStatus = "connected"
	StatusExpired      AuthStatus = "expired"
	StatusError        AuthStatus = "error"
)

// Capabilities describes what a connection type supports.
type Capabilities struct {
	CanQuery        bool   `json:"can_query"`
	CanManage       bool   `json:"can_manage"`
	CanIngest       bool   `json:"can_ingest"`
	CanCloneSchema  bool   `json:"can_clone_schema"`
	CanImportRules  bool   `json:"can_import_rules"` // Can import analytics/detection rules
	SchemaDiscovery string `json:"schema_discovery"` // "kusto" | "loganalytics" | "defender"
	DatabaseConcept bool   `json:"database_concept"`
}

// CapabilitiesForType returns the capability set for a given connection type.
func CapabilitiesForType(ct ConnectionType) Capabilities {
	switch ct {
	case ConnSentinel:
		return Capabilities{
			CanQuery:        true,
			CanManage:       false,
			CanIngest:       false,
			CanCloneSchema:  true, // table-level via getschema
			CanImportRules:  true, // Sentinel analytics rules via ARM API
			SchemaDiscovery: "loganalytics",
			DatabaseConcept: false,
		}
	case ConnDataLake:
		return Capabilities{
			CanQuery:        true,
			CanManage:       false,
			CanIngest:       false,
			CanCloneSchema:  true,
			SchemaDiscovery: "datalake",
			DatabaseConcept: true, // Data Lake has databases (Default + workspace-linked)
		}
	case ConnEventHouse:
		return Capabilities{
			CanQuery:        true,
			CanManage:       true,  // Standard Kusto management commands
			CanIngest:       false, // Not via UI for now
			CanCloneSchema:  true,
			SchemaDiscovery: "kusto", // Standard ADX schema discovery
			DatabaseConcept: true,    // EventHouse has KQL databases
		}
	case ConnResourceGraph:
		return Capabilities{
			CanQuery:        true,
			CanManage:       false,
			CanIngest:       false,
			CanCloneSchema:  false,
			SchemaDiscovery: "resource-graph",
			DatabaseConcept: false, // Resource Graph is flat — queries span subscriptions
		}
	case ConnDefenderXDR:
		return Capabilities{
			CanQuery:        true,
			CanManage:       false,
			CanIngest:       false,
			CanCloneSchema:  false,
			SchemaDiscovery: "defender-xdr",
			DatabaseConcept: false,
		}
	case ConnMicrosoftGraph:
		return Capabilities{
			CanQuery:        false,
			CanManage:       false,
			CanIngest:       false,
			CanCloneSchema:  false,
			SchemaDiscovery: "",
			DatabaseConcept: false,
		}
	default: // ConnADX
		return Capabilities{
			CanQuery:        true,
			CanManage:       true,
			CanIngest:       true,
			CanCloneSchema:  true,
			SchemaDiscovery: "kusto",
			DatabaseConcept: true,
		}
	}
}

// Connection represents a saved connection profile.
type Connection struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Type ConnectionType `json:"type"`

	// ADX-specific
	ClusterURI string `json:"cluster_uri,omitempty"`

	// Sentinel / Log Analytics / Data Lake
	WorkspaceID    string `json:"workspace_id,omitempty"`
	SubscriptionID string `json:"subscription_id,omitempty"` // Azure subscription GUID (for Sentinel Management API)
	ResourceGroup  string `json:"resource_group,omitempty"`  // ARM resource group name
	WorkspaceName  string `json:"workspace_name,omitempty"`  // ARM workspace name (not the GUID)

	// Data Lake-specific
	DataLakeRegion string `json:"datalake_region,omitempty"` // e.g. "PROD", "PROD_AE" — maps to regional API endpoint

	// EventHouse-specific (Fabric) — display name only; uses ClusterURI for query endpoint
	EventhouseName string `json:"eventhouse_name,omitempty"` // Optional display name

	// DBNameMap maps friendly database names to GUIDs (Fabric EventHouse only, not persisted)
	DBNameMap map[string]string `json:"-"`

	// Shared auth fields
	TenantID   string     `json:"tenant_id"`
	ClientID   string     `json:"client_id"`
	AuthMethod AuthMethod `json:"auth_method"`

	// Encrypted token fields — never stored in plaintext
	EncryptedAccessToken  string    `json:"encrypted_access_token,omitempty"`
	EncryptedRefreshToken string    `json:"encrypted_refresh_token,omitempty"`
	TokenExpiry           time.Time `json:"token_expiry,omitempty"`
	Scope                 string    `json:"scope,omitempty"`

	// Encrypted management token (Sentinel only — for ARM/Management API)
	EncryptedMgmtAccessToken  string    `json:"encrypted_mgmt_access_token,omitempty"`
	EncryptedMgmtRefreshToken string    `json:"encrypted_mgmt_refresh_token,omitempty"`
	MgmtTokenExpiry           time.Time `json:"mgmt_token_expiry,omitempty"`

	// Metadata
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at,omitempty"`
	LastError  string    `json:"last_error,omitempty"`
}

// DeriveScope returns the OAuth2 scope for this connection's type and target.
func (c *Connection) DeriveScope() string {
	switch c.Type {
	case ConnSentinel:
		return "https://api.loganalytics.io/.default offline_access"
	case ConnDataLake:
		return "73c2949e-da2d-457a-9607-fcc665198967/.default offline_access"
	case ConnEventHouse:
		// EventHouse: token scope must target the generic Kusto resource (pre-consented for Azure CLI),
		// NOT the Fabric cluster URI (kusto.fabric.microsoft.com is a different resource app).
		// The Fabric endpoint accepts tokens issued for the generic Kusto audience.
		return "https://kusto.kusto.windows.net/.default offline_access"
	case ConnResourceGraph:
		return "https://management.azure.com/.default offline_access"
	case ConnDefenderXDR:
		return "https://api.security.microsoft.com/.default offline_access"
	case ConnMicrosoftGraph:
		return "https://graph.microsoft.com/.default offline_access"
	default: // ConnADX
		uri := c.ClusterURI
		if uri == "" {
			return ""
		}
		return uri + "/.default offline_access"
	}
}

// Capabilities returns the capability set for this connection.
func (c *Connection) Capabilities() Capabilities {
	return CapabilitiesForType(c.Type)
}

// CreateOptions holds the parameters for creating a new connection.
type CreateOptions struct {
	Type           ConnectionType
	Name           string
	ClusterURI     string
	WorkspaceID    string
	SubscriptionID string
	ResourceGroup  string
	WorkspaceName  string
	DataLakeRegion string
	TenantID       string
	ClientID       string
	AuthMethod     AuthMethod
}

// ConnectionInfo is the safe, non-secret view returned to the UI.
type ConnectionInfo struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Type           ConnectionType `json:"type"`
	ClusterURI     string         `json:"cluster_uri,omitempty"`
	WorkspaceID    string         `json:"workspace_id,omitempty"`
	SubscriptionID string         `json:"subscription_id,omitempty"`
	ResourceGroup  string         `json:"resource_group,omitempty"`
	WorkspaceName  string         `json:"workspace_name,omitempty"`
	DataLakeRegion string         `json:"datalake_region,omitempty"`
	EventhouseName string         `json:"eventhouse_name,omitempty"`
	TenantID       string         `json:"tenant_id"`
	AuthMethod     AuthMethod     `json:"auth_method"`
	Status         AuthStatus     `json:"status"`
	Capabilities   Capabilities   `json:"capabilities"`
	TokenExpiry    string         `json:"token_expiry,omitempty"`
	LastUsedAt     string         `json:"last_used_at,omitempty"`
	LastError      string         `json:"last_error,omitempty"`
	Databases      []string       `json:"databases,omitempty"`
	HasMgmtToken   bool           `json:"has_mgmt_token,omitempty"` // Sentinel: management API auth completed
}

// ToInfo converts a Connection to a UI-safe ConnectionInfo.
func (c *Connection) ToInfo() ConnectionInfo {
	status := StatusDisconnected

	if c.EncryptedAccessToken != "" {
		if time.Now().Before(c.TokenExpiry) {
			status = StatusConnected
		} else if c.EncryptedRefreshToken != "" {
			status = StatusConnected // refresh token available — will refresh transparently
		} else {
			status = StatusExpired
		}
	}

	if c.LastError != "" {
		status = StatusError
	}

	connType := c.Type
	if connType == "" {
		connType = ConnADX // migration: existing connections default to ADX
	}

	info := ConnectionInfo{
		ID:             c.ID,
		Name:           c.Name,
		Type:           connType,
		ClusterURI:     c.ClusterURI,
		WorkspaceID:    c.WorkspaceID,
		SubscriptionID: c.SubscriptionID,
		ResourceGroup:  c.ResourceGroup,
		WorkspaceName:  c.WorkspaceName,
		DataLakeRegion: c.DataLakeRegion,
		EventhouseName: c.EventhouseName,
		TenantID:       c.TenantID,
		AuthMethod:     c.AuthMethod,
		Status:         status,
		Capabilities:   CapabilitiesForType(connType),
	}

	if !c.TokenExpiry.IsZero() {
		info.TokenExpiry = c.TokenExpiry.Format(time.RFC3339)
	}
	if !c.LastUsedAt.IsZero() {
		info.LastUsedAt = c.LastUsedAt.Format(time.RFC3339)
	}
	if c.LastError != "" {
		info.LastError = c.LastError
	}

	// Sentinel: indicate whether management API token exists
	if c.Type == ConnSentinel && c.EncryptedMgmtRefreshToken != "" {
		info.HasMgmtToken = true
	}

	return info
}
