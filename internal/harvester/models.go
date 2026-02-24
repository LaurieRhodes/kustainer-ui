// Package harvester provides Azure resource and identity data harvesting
// into the local Kusto engine. It calls ARM and Graph REST APIs directly,
// transforms the results, and ingests them via .ingest inline commands.
package harvester

import "time"

// HarvestType identifies the category of data being harvested.
type HarvestType string

const (
	HarvestResources          HarvestType = "resources"
	HarvestResourceGroups     HarvestType = "resource_groups"
	HarvestRoleAssignments    HarvestType = "role_assignments"
	HarvestUsers              HarvestType = "users"
	HarvestGroups             HarvestType = "groups"
	HarvestGroupMembers       HarvestType = "group_members"
	HarvestServicePrincipals  HarvestType = "service_principals"
	HarvestApplications       HarvestType = "applications"
	HarvestAppRoleAssignments HarvestType = "app_role_assignments"
	HarvestDirectoryRoles     HarvestType = "directory_roles"
	HarvestOAuth2Grants       HarvestType = "oauth2_grants"
	HarvestConditionalAccess  HarvestType = "conditional_access"
	HarvestAppOwners          HarvestType = "app_owners"
	HarvestRoleDefinitions    HarvestType = "role_definitions"
	HarvestCredentials        HarvestType = "credentials"
	HarvestManagementGroups   HarvestType = "management_groups"
)

// ARMStages classifies which stages require an ARM (Resource Graph) connection.
var ARMStages = map[string]bool{
	"resources": true, "resource_groups": true,
	"role_assignments": true, "role_definitions": true,
	"management_groups": true,
}

var GraphStages = map[string]bool{
	"users": true, "groups": true, "group_members": true,
	"service_principals": true, "applications": true, "app_role_assignments": true,
	"directory_roles": true, "oauth2_grants": true,
	"conditional_access": true, "app_owners": true, "credentials": true,
}

// HarvestStatus represents the state of a harvest job.
type HarvestStatus string

const (
	StatusPending   HarvestStatus = "pending"
	StatusRunning   HarvestStatus = "running"
	StatusCompleted HarvestStatus = "completed"
	StatusFailed    HarvestStatus = "failed"
	StatusCancelled HarvestStatus = "cancelled"
)

// ─── Config with stage groups ────────────────────────────────────────

// HarvestConfig defines what to harvest and from which connections.
// Each group (ARM, Graph, Blob) is optional and can run independently.
type HarvestConfig struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Database string `json:"database"` // Kusto database name (default: AzureInventory)

	// Target connection — where harvested data lives and queries should run.
	// Empty or "local" means the embedded Kustainer instance.
	// Set to a remote connection ID (ADX/EventHouse) to query remote data.
	TargetConnectionID string `json:"target_connection_id,omitempty"`

	// Stage groups — each has its own connection and stages
	ARM   *ARMGroupConfig   `json:"arm,omitempty"`
	Graph *GraphGroupConfig `json:"graph,omitempty"`
	Blob  *BlobGroupConfig  `json:"blob,omitempty"`

	// ── Legacy flat fields (populated by migration, used for engine compat) ──
	// Populated by populateLegacyFields() from groups. NOT serialised to disk.
	ConnectionID      string   `json:"-"`
	GraphConnectionID string   `json:"-"`
	Enabled           []string `json:"-"`
	SubscriptionIDs   []string `json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ARMGroupConfig defines ARM (Resource Graph) harvest stages.
type ARMGroupConfig struct {
	ConnectionID    string   `json:"connection_id"`              // Resource Graph connection
	Enabled         []string `json:"enabled"`                    // ["resources", "resource_groups", "role_assignments", "role_definitions"]
	SubscriptionIDs []string `json:"subscription_ids,omitempty"` // Override: specific subscriptions
}

// GraphGroupConfig defines Microsoft Graph harvest stages.
type GraphGroupConfig struct {
	ConnectionID string   `json:"connection_id"` // Microsoft Graph connection
	Enabled      []string `json:"enabled"`       // ["users", "groups", "group_members", ...]
}

// BlobGroupConfig defines blob storage log import settings.
type BlobGroupConfig struct {
	ConnectionID   string                `json:"connection_id"`   // ARM connection (reused for storage key retrieval)
	StorageAccount string                `json:"storage_account"` // e.g. "exportedsecuritylogs"
	Containers     []BlobContainerConfig `json:"containers"`
}

// BlobContainerConfig defines import settings for a single blob container.
type BlobContainerConfig struct {
	Name        string `json:"name"`         // e.g. "insights-logs-signinlogs"
	TargetTable string `json:"target_table"` // Kusto table name, e.g. "SignInLogs"
	SchemaFile  string `json:"schema_file"`  // path to .kql schema relative to ~/.kustainer/schemas/
	Enabled     bool   `json:"enabled"`
	DateFrom    string `json:"date_from,omitempty"` // ISO date, e.g. "2026-02-01"
	DateTo      string `json:"date_to,omitempty"`   // ISO date, empty = today
}

// ── Helper methods ──

// AllEnabled returns the combined list of all enabled stages across groups.
func (cfg *HarvestConfig) AllEnabled() []string {
	var all []string
	if cfg.ARM != nil {
		all = append(all, cfg.ARM.Enabled...)
	}
	if cfg.Graph != nil {
		all = append(all, cfg.Graph.Enabled...)
	}
	return all
}

// ARMConnectionID returns the ARM connection ID (from group or legacy).
func (cfg *HarvestConfig) ARMConnectionID() string {
	if cfg.ARM != nil {
		return cfg.ARM.ConnectionID
	}
	return cfg.ConnectionID
}

// GraphConnectionIDValue returns the Graph connection ID (from group or legacy).
func (cfg *HarvestConfig) GraphConnectionIDValue() string {
	if cfg.Graph != nil {
		return cfg.Graph.ConnectionID
	}
	return cfg.GraphConnectionID
}

// ResolveSubscriptionIDs returns subscription IDs (from group or legacy).
func (cfg *HarvestConfig) ResolveSubscriptionIDs() []string {
	if cfg.ARM != nil {
		return cfg.ARM.SubscriptionIDs
	}
	return cfg.SubscriptionIDs
}

// HasGroup returns true if the config has any stages in the given group.
func (cfg *HarvestConfig) HasGroup(group string) bool {
	switch group {
	case "arm":
		return cfg.ARM != nil && len(cfg.ARM.Enabled) > 0
	case "graph":
		return cfg.Graph != nil && len(cfg.Graph.Enabled) > 0
	case "blob":
		return cfg.Blob != nil && len(cfg.Blob.Containers) > 0
	}
	return false
}

// populateLegacyFields fills the legacy in-memory fields from groups so that
// the engine's existing harvestXxx functions continue to work without changes.
func (cfg *HarvestConfig) populateLegacyFields() {
	if cfg.ARM != nil {
		cfg.ConnectionID = cfg.ARM.ConnectionID
		cfg.SubscriptionIDs = cfg.ARM.SubscriptionIDs
	}
	if cfg.Graph != nil {
		cfg.GraphConnectionID = cfg.Graph.ConnectionID
	}
	cfg.Enabled = cfg.AllEnabled()
}

// ─── Legacy config structure for JSON migration ──────────────────────

// legacyHarvestConfig is the old flat config structure used for reading
// existing harvest_configs.json files.
type legacyHarvestConfig struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	ConnectionID      string    `json:"connection_id"`
	GraphConnectionID string    `json:"graph_connection_id,omitempty"`
	Database          string    `json:"database"`
	Enabled           []string  `json:"enabled"`
	SubscriptionIDs   []string  `json:"subscription_ids,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// ─── Run tracking ────────────────────────────────────────────────────

// HarvestRun records the outcome of a single harvest execution.
type HarvestRun struct {
	ID           string        `json:"id"`
	ConfigID     string        `json:"config_id"`
	Group        string        `json:"group,omitempty"` // "arm", "graph", "blob:<container>", "all", or "" (legacy)
	Status       HarvestStatus `json:"status"`
	StartedAt    time.Time     `json:"started_at"`
	CompletedAt  time.Time     `json:"completed_at,omitempty"`
	Error        string        `json:"error,omitempty"`
	Statistics   HarvestStats  `json:"statistics"`
	StageResults []StageResult `json:"stage_results,omitempty"`
}

// HarvestStats aggregates metrics across all stages.
type HarvestStats struct {
	TotalRecords       int     `json:"total_records"`
	Resources          int     `json:"resources"`
	ResourceGroups     int     `json:"resource_groups"`
	RoleAssignments    int     `json:"role_assignments"`
	Users              int     `json:"users"`
	Groups             int     `json:"groups"`
	GroupMembers       int     `json:"group_members"`
	ServicePrincipals  int     `json:"service_principals"`
	Applications       int     `json:"applications"`
	AppRoleAssignments int     `json:"app_role_assignments"`
	DirectoryRoles     int     `json:"directory_roles"`
	OAuth2Grants       int     `json:"oauth2_grants"`
	ConditionalAccess  int     `json:"conditional_access"`
	AppOwners          int     `json:"app_owners"`
	RoleDefinitions    int     `json:"role_definitions"`
	Credentials        int     `json:"credentials"`
	ManagementGroups   int     `json:"management_groups"`
	DurationSeconds    float64 `json:"duration_seconds"`
	Errors             int     `json:"errors"`
}

// StageResult records the outcome of a single harvest stage.
type StageResult struct {
	Type        HarvestType `json:"type"`
	Status      string      `json:"status"` // "completed", "failed", "skipped"
	RecordCount int         `json:"record_count"`
	Error       string      `json:"error,omitempty"`
	DurationMs  int64       `json:"duration_ms"`
}

// ─── ARM data models ─────────────────────────────────────────────────

// ARMResource is the common shape returned by Azure Resource Manager list endpoints.
type ARMResource struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Type           string                 `json:"type"`
	Location       string                 `json:"location"`
	ResourceGroup  string                 `json:"resourceGroup,omitempty"`
	SubscriptionID string                 `json:"subscriptionId,omitempty"`
	Tags           map[string]string      `json:"tags,omitempty"`
	Kind           string                 `json:"kind,omitempty"`
	SKU            map[string]interface{} `json:"sku,omitempty"`
	Properties     map[string]interface{} `json:"properties,omitempty"`

	HarvestTimestamp time.Time `json:"_harvestTimestamp"`
	HarvestRunID     string    `json:"_harvestRunId"`
}

// ARMResourceGroup represents an Azure resource group.
type ARMResourceGroup struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Location          string            `json:"location"`
	SubscriptionID    string            `json:"subscriptionId"`
	Tags              map[string]string `json:"tags,omitempty"`
	ProvisioningState string            `json:"provisioningState,omitempty"`
	ManagedBy         string            `json:"managedBy,omitempty"`

	HarvestTimestamp time.Time `json:"_harvestTimestamp"`
	HarvestRunID     string    `json:"_harvestRunId"`
}

// ARMRoleAssignment represents an Azure RBAC role assignment.
type ARMRoleAssignment struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Type             string `json:"type"`
	PrincipalID      string `json:"principalId"`
	PrincipalType    string `json:"principalType"`
	RoleDefinitionID string `json:"roleDefinitionId"`
	Scope            string `json:"scope"`
	Description      string `json:"description,omitempty"`
	SubscriptionID   string `json:"subscriptionId"`

	HarvestTimestamp time.Time `json:"_harvestTimestamp"`
	HarvestRunID     string    `json:"_harvestRunId"`
}

// ARMListResponse is the standard ARM REST API paginated response envelope.
// Some ARM endpoints use "nextLink" while others (particularly Microsoft.Authorization)
// use "@odata.nextLink". Both are captured and resolved in ResolveNextLink().
type ARMListResponse struct {
	Value         []map[string]interface{} `json:"value"`
	NextLink      string                   `json:"nextLink,omitempty"`
	ODataNextLink string                   `json:"@odata.nextLink,omitempty"`
}

// ResolveNextLink returns whichever next-page URL is present in the response.
func (r *ARMListResponse) ResolveNextLink() string {
	if r.NextLink != "" {
		return r.NextLink
	}
	return r.ODataNextLink
}

// ─── Constants ───────────────────────────────────────────────────────

// DefaultDatabase is the local Kusto database used for harvested data.
const DefaultDatabase = "AzureInventory"

// Table names in the harvest database.
const (
	TableResources          = "Resources"
	TableResourceGroups     = "ResourceGroups"
	TableRoleAssignments    = "RoleAssignments"
	TableUsers              = "Users"
	TableGroups             = "Groups"
	TableGroupMembers       = "GroupMembers"
	TableServicePrincipals  = "ServicePrincipals"
	TableApplications       = "Applications"
	TableAppRoleAssignments = "AppRoleAssignments"
	TableDirectoryRoles     = "DirectoryRoles"
	TableOAuth2Grants       = "OAuth2Grants"
	TableConditionalAccess  = "ConditionalAccessPolicies"
	TableAppOwners          = "AppOwners"
	TableRoleDefinitions    = "RoleDefinitions"
	TableCredentials        = "Credentials"
	TableManagementGroups   = "ManagementGroups"
	TableHarvestLog         = "HarvestLog"
)
