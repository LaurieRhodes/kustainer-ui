package connections

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"kustainer-ui/internal/auth"
	"kustainer-ui/internal/kusto"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const connectionsFile = "connections.json"

// Manager handles connection lifecycle: CRUD, auth, and token management.
type Manager struct {
	mu          sync.RWMutex
	connections map[string]*Connection
	vault       *auth.Vault
	dataDir     string

	// Active auth flows keyed by connection ID
	pendingFlows map[string]context.CancelFunc
}

// NewManager creates a connection manager backed by encrypted file storage.
func NewManager(dataDir string) (*Manager, error) {
	vault, err := auth.NewVault(dataDir)
	if err != nil {
		return nil, fmt.Errorf("initialize vault: %w", err)
	}

	m := &Manager{
		connections:  make(map[string]*Connection),
		vault:        vault,
		dataDir:      dataDir,
		pendingFlows: make(map[string]context.CancelFunc),
	}

	if err := m.load(); err != nil {
		log.Printf("Warning: could not load connections: %v (starting fresh)", err)
	}

	return m, nil
}

// List returns UI-safe info for all connections.
func (m *Manager) List() []ConnectionInfo {
	// already holding write lock — access directly

	infos := make([]ConnectionInfo, 0, len(m.connections))
	for _, c := range m.connections {
		infos = append(infos, c.ToInfo())
	}
	return infos
}

// Get returns a single connection by ID.
func (m *Manager) Get(id string) (*Connection, bool) {
	// already holding write lock — access directly
	c, ok := m.connections[id]
	return c, ok
}

// Create adds a new connection profile (unauthenticated).
func (m *Manager) Create(opts CreateOptions) (*ConnectionInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Normalize inputs
	name := strings.TrimSpace(opts.Name)
	clusterURI := strings.TrimSpace(opts.ClusterURI)
	workspaceID := strings.TrimSpace(opts.WorkspaceID)
	tenantID := strings.TrimSpace(opts.TenantID)
	clientID := strings.TrimSpace(opts.ClientID)
	connType := opts.Type
	datalakeRegion := strings.TrimSpace(opts.DataLakeRegion)
	subscriptionID := strings.TrimSpace(opts.SubscriptionID)
	resourceGroup := strings.TrimSpace(opts.ResourceGroup)
	workspaceName := strings.TrimSpace(opts.WorkspaceName)

	if name == "" {
		return nil, fmt.Errorf("connection name is required")
	}

	if connType == "" {
		connType = ConnADX
	}

	// Validate type-specific fields
	switch connType {
	case ConnADX:
		clusterURI = strings.TrimRight(clusterURI, "/")
		if !strings.HasPrefix(clusterURI, "https://") {
			return nil, fmt.Errorf("cluster URI must start with https://")
		}
	case ConnSentinel:
		if workspaceID == "" {
			return nil, fmt.Errorf("workspace ID is required for Sentinel connections")
		}
	case ConnDataLake:
		if datalakeRegion == "" {
			datalakeRegion = "PROD"
		}
	case ConnEventHouse:
		// EventHouse uses ClusterURI for the Fabric Query URI (e.g. https://xyz.z6.kusto.fabric.microsoft.com)
		clusterURI = strings.TrimRight(clusterURI, "/")
		if !strings.HasPrefix(clusterURI, "https://") {
			return nil, fmt.Errorf("EventHouse Query URI must start with https:// (find it in the Fabric portal)")
		}
		// Reject Fabric portal URLs — users need the Kusto Query URI, not the browser URL
		if strings.Contains(clusterURI, "app.fabric.microsoft.com") || strings.Contains(clusterURI, "app.powerbi.com") {
			return nil, fmt.Errorf("this is a Fabric portal URL, not the Query URI. In Fabric portal, go to EventHouse → Settings or use KQL: print current_cluster_endpoint()")
		}
		if !strings.Contains(clusterURI, "kusto.fabric.microsoft.com") && !strings.Contains(clusterURI, "kusto.windows.net") {
			return nil, fmt.Errorf("EventHouse Query URI should be like https://<guid>.z6.kusto.fabric.microsoft.com (find it in EventHouse settings)")
		}
		// Auto-discover auth metadata (client app ID + resource) from the Kusto endpoint
		meta, err := kusto.DiscoverKustoAuthMetadata(clusterURI)
		if err != nil {
			log.Printf("[EventHouse] Warning: auth metadata discovery failed: %v (will use defaults)", err)
		} else {
			if clientID == "" && meta.AzureAD.KustoClientAppID != "" {
				clientID = meta.AzureAD.KustoClientAppID
			}
		}
	case ConnResourceGraph:
		if subscriptionID == "" {
			return nil, fmt.Errorf("subscription ID is required for Resource Graph connections")
		}
		if tenantID == "" || tenantID == "common" || tenantID == "organizations" {
			// Try to borrow tenant ID from an existing connection
			for _, c := range m.connections {
				if c.TenantID != "" && c.TenantID != "common" && c.TenantID != "organizations" {
					tenantID = c.TenantID
					break
				}
			}
			if tenantID == "" || tenantID == "common" || tenantID == "organizations" {
				return nil, fmt.Errorf("Resource Graph requires your Azure tenant ID (GUID). Find it in Azure Portal → Microsoft Entra ID → Overview")
			}
		}
	case ConnDefenderXDR:
		// Defender XDR needs a real tenant ID for the security.microsoft.com scope
		if tenantID == "" || tenantID == "common" || tenantID == "organizations" {
			for _, c := range m.connections {
				if c.TenantID != "" && c.TenantID != "common" && c.TenantID != "organizations" {
					tenantID = c.TenantID
					break
				}
			}
			if tenantID == "" || tenantID == "common" || tenantID == "organizations" {
				return nil, fmt.Errorf("Defender XDR requires your Azure tenant ID (GUID). Find it in Azure Portal → Microsoft Entra ID → Overview")
			}
		}
	case ConnMicrosoftGraph:
		// Microsoft Graph needs a real tenant ID
		if tenantID == "" || tenantID == "common" || tenantID == "organizations" {
			for _, c := range m.connections {
				if c.TenantID != "" && c.TenantID != "common" && c.TenantID != "organizations" {
					tenantID = c.TenantID
					break
				}
			}
			if tenantID == "" || tenantID == "common" || tenantID == "organizations" {
				return nil, fmt.Errorf("Microsoft Graph requires your Azure tenant ID (GUID). Find it in Azure Portal → Microsoft Entra ID → Overview")
			}
		}
	default:
		return nil, fmt.Errorf("unsupported connection type: %s", connType)
	}

	if tenantID == "" {
		if connType == ConnEventHouse {
			// EventHouse requires a real tenant GUID — try to detect from existing connections
			// already holding write lock — access directly
			for _, c := range m.connections {
				if c.TenantID != "" && c.TenantID != "common" && c.TenantID != "organizations" {
					tenantID = c.TenantID
					break
				}
			}
			if tenantID == "" {
				return nil, fmt.Errorf("EventHouse requires your Azure tenant ID (GUID). Find it in Azure Portal → Microsoft Entra ID → Overview")
			}
		} else {
			tenantID = auth.DefaultTenantID
		}
	}
	if clientID == "" {
		if connType == ConnDataLake {
			clientID = auth.DataLakeClientID // Security Platform scope requires Sentinel extension client
		} else if connType == ConnMicrosoftGraph {
			clientID = auth.GraphClientID // Graph PowerShell — pre-consented for Graph API in most tenants
		} else if connType == ConnDefenderXDR {
			// Defender XDR requires the user's own app registration — first-party clients
			// don't have preauthorization for the M365 Defender resource.
			// Try to borrow from an existing connection that has a custom client ID.
			for _, c := range m.connections {
				if c.ClientID != "" && c.ClientID != auth.DefaultClientID && c.ClientID != auth.DataLakeClientID {
					clientID = c.ClientID
					break
				}
			}
			if clientID == "" {
				return nil, fmt.Errorf("Defender XDR requires your own app registration Client ID. Create one in Entra ID with Microsoft Threat Protection → AdvancedHunting.Read permission (see Step 3f in CONNECTIONS.md)")
			}
		} else {
			clientID = auth.DefaultClientID
		}
	}

	conn := &Connection{
		ID:             generateID(),
		Name:           name,
		Type:           connType,
		ClusterURI:     clusterURI,
		WorkspaceID:    workspaceID,
		SubscriptionID: subscriptionID,
		ResourceGroup:  resourceGroup,
		WorkspaceName:  workspaceName,
		DataLakeRegion: datalakeRegion,
		TenantID:       tenantID,
		ClientID:       clientID,
		AuthMethod:     opts.AuthMethod,
		CreatedAt:      time.Now(),
	}
	conn.Scope = conn.DeriveScope()

	m.connections[conn.ID] = conn

	if err := m.save(); err != nil {
		delete(m.connections, conn.ID)
		return nil, fmt.Errorf("save connections: %w", err)
	}

	info := conn.ToInfo()
	return &info, nil
}

// Delete removes a connection and cancels any pending auth flow.
func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.connections[id]; !ok {
		return fmt.Errorf("connection not found: %s", id)
	}

	// Cancel any pending auth flow
	if cancel, ok := m.pendingFlows[id]; ok {
		cancel()
		delete(m.pendingFlows, id)
	}

	delete(m.connections, id)
	return m.save()
}

// StartDeviceCodeAuth initiates device code flow for a connection.
// Returns the DeviceCodeResponse (with user_code and verification_uri).
func (m *Manager) StartDeviceCodeAuth(id string) (*auth.DeviceCodeResponse, error) {
	m.mu.Lock()
	conn, ok := m.connections[id]
	if !ok {
		m.mu.Unlock()
		return nil, fmt.Errorf("connection not found: %s", id)
	}

	// Cancel any existing flow for this connection
	if cancel, ok := m.pendingFlows[id]; ok {
		cancel()
	}

	flow := auth.NewDeviceCodeFlowWithScope(conn.Scope, conn.TenantID, conn.ClientID)
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)

	dcResp, err := flow.RequestCode(ctx)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("request device code: %w", err)
	}

	m.mu.Lock()
	m.pendingFlows[id] = cancel
	m.mu.Unlock()

	// Poll in background
	go func() {
		defer cancel()

		tokenResp, err := flow.PollForToken(ctx, dcResp.DeviceCode, dcResp.Interval)

		m.mu.Lock()
		defer m.mu.Unlock()

		delete(m.pendingFlows, id)

		conn, ok := m.connections[id]
		if !ok {
			return // Connection was deleted during auth
		}

		if err != nil {
			conn.LastError = err.Error()
			log.Printf("Device code auth failed for %s: %v", conn.Name, err)
			m.save()
			return
		}

		// Encrypt and store tokens
		if err := m.storeTokens(conn, tokenResp); err != nil {
			conn.LastError = fmt.Sprintf("encrypt tokens: %v", err)
			log.Printf("Failed to store tokens for %s: %v", conn.Name, err)
			m.save()
			return
		}

		conn.LastError = ""
		log.Printf("Device code auth successful for %s", conn.Name)

		m.save()
	}()

	return dcResp, nil
}

// GetAccessToken returns a valid access token for a connection, refreshing if needed.
func (m *Manager) GetAccessToken(id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	conn, ok := m.connections[id]
	if !ok {
		return "", fmt.Errorf("connection not found: %s", id)
	}

	if conn.EncryptedAccessToken == "" {
		return "", fmt.Errorf("not authenticated — initiate device code flow first")
	}

	// Check if token is still valid (with 5 minute buffer)
	if time.Now().Add(5 * time.Minute).Before(conn.TokenExpiry) {
		token, err := m.vault.Decrypt(conn.EncryptedAccessToken)
		if err != nil {
			return "", fmt.Errorf("decrypt access token: %w", err)
		}
		conn.LastUsedAt = time.Now()
		return token, nil
	}

	// Token expired — try to refresh
	if conn.EncryptedRefreshToken == "" {
		conn.EncryptedAccessToken = ""
		conn.LastError = "token expired, no refresh token available"
		m.save()
		return "", fmt.Errorf("token expired and no refresh token — re-authenticate")
	}

	refreshToken, err := m.vault.Decrypt(conn.EncryptedRefreshToken)
	if err != nil {
		return "", fmt.Errorf("decrypt refresh token: %w", err)
	}

	log.Printf("Refreshing access token for %s", conn.Name)

	tokenResp, err := auth.RefreshAccessToken(
		context.Background(),
		conn.TenantID, conn.ClientID,
		refreshToken, conn.Scope,
	)
	if err != nil {
		conn.LastError = fmt.Sprintf("token refresh failed: %v", err)
		conn.EncryptedAccessToken = ""
		conn.EncryptedRefreshToken = ""
		m.save()
		return "", fmt.Errorf("refresh failed — re-authenticate: %w", err)
	}

	if err := m.storeTokens(conn, tokenResp); err != nil {
		return "", fmt.Errorf("store refreshed tokens: %w", err)
	}

	conn.LastError = ""
	conn.LastUsedAt = time.Now()
	m.save()

	return tokenResp.AccessToken, nil
}

// storeTokens encrypts and stores token data on a connection. Caller must hold mu.
func (m *Manager) storeTokens(conn *Connection, tokenResp *auth.TokenResponse) error {
	encAccess, err := m.vault.Encrypt(tokenResp.AccessToken)
	if err != nil {
		return fmt.Errorf("encrypt access token: %w", err)
	}

	conn.EncryptedAccessToken = encAccess
	conn.TokenExpiry = time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	if tokenResp.RefreshToken != "" {
		encRefresh, err := m.vault.Encrypt(tokenResp.RefreshToken)
		if err != nil {
			return fmt.Errorf("encrypt refresh token: %w", err)
		}
		conn.EncryptedRefreshToken = encRefresh
	}

	return nil
}

// Sentinel Management API token support (separate scope from query tokens)

const mgmtScope = "https://management.azure.com/.default offline_access"

// StartMgmtDeviceCodeAuth starts a device code flow for the Azure Management API scope.
// This is used for Sentinel management operations (listing analytics rules, etc.)
func (m *Manager) StartMgmtDeviceCodeAuth(id string) (*auth.DeviceCodeResponse, error) {
	m.mu.Lock()
	conn, ok := m.connections[id]
	if !ok {
		m.mu.Unlock()
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnSentinel {
		m.mu.Unlock()
		return nil, fmt.Errorf("management auth is only supported for Sentinel connections")
	}

	// Cancel any existing mgmt flow
	mgmtFlowKey := id + ":mgmt"
	if cancel, ok := m.pendingFlows[mgmtFlowKey]; ok {
		cancel()
	}

	flow := auth.NewDeviceCodeFlowWithScope(mgmtScope, conn.TenantID, conn.ClientID)
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)

	dcResp, err := flow.RequestCode(ctx)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("request device code: %w", err)
	}

	m.mu.Lock()
	m.pendingFlows[mgmtFlowKey] = cancel
	m.mu.Unlock()

	// Poll in background
	go func() {
		defer cancel()

		tokenResp, err := flow.PollForToken(ctx, dcResp.DeviceCode, dcResp.Interval)

		m.mu.Lock()
		defer m.mu.Unlock()

		delete(m.pendingFlows, mgmtFlowKey)

		conn, ok := m.connections[id]
		if !ok {
			return
		}

		if err != nil {
			conn.LastError = fmt.Sprintf("management auth: %v", err)
			log.Printf("Management auth failed for %s: %v", conn.Name, err)
			m.save()
			return
		}

		if err := m.storeMgmtTokens(conn, tokenResp); err != nil {
			conn.LastError = fmt.Sprintf("encrypt mgmt tokens: %v", err)
			m.save()
			return
		}

		conn.LastError = ""
		log.Printf("Management auth successful for %s", conn.Name)
		m.save()
	}()

	return dcResp, nil
}

// GetMgmtAccessToken returns a valid management API token, refreshing if needed.
func (m *Manager) GetMgmtAccessToken(id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	conn, ok := m.connections[id]
	if !ok {
		return "", fmt.Errorf("connection not found: %s", id)
	}

	if conn.EncryptedMgmtAccessToken == "" {
		return "", fmt.Errorf("management_auth_required")
	}

	// Check if token is still valid (5-minute buffer)
	if time.Now().Add(5 * time.Minute).Before(conn.MgmtTokenExpiry) {
		token, err := m.vault.Decrypt(conn.EncryptedMgmtAccessToken)
		if err != nil {
			return "", fmt.Errorf("decrypt mgmt token: %w", err)
		}
		return token, nil
	}

	// Try to refresh
	if conn.EncryptedMgmtRefreshToken == "" {
		conn.EncryptedMgmtAccessToken = ""
		m.save()
		return "", fmt.Errorf("management_auth_required")
	}

	refreshToken, err := m.vault.Decrypt(conn.EncryptedMgmtRefreshToken)
	if err != nil {
		return "", fmt.Errorf("decrypt mgmt refresh token: %w", err)
	}

	log.Printf("Refreshing management token for %s", conn.Name)

	tokenResp, err := auth.RefreshAccessToken(
		context.Background(),
		conn.TenantID, conn.ClientID,
		refreshToken, mgmtScope,
	)
	if err != nil {
		conn.EncryptedMgmtAccessToken = ""
		conn.EncryptedMgmtRefreshToken = ""
		m.save()
		return "", fmt.Errorf("management_auth_required")
	}

	if err := m.storeMgmtTokens(conn, tokenResp); err != nil {
		return "", err
	}
	m.save()

	return tokenResp.AccessToken, nil
}

// HasMgmtToken returns true if the connection has a management token (may be expired but refreshable).
func (m *Manager) HasMgmtToken(id string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	conn, ok := m.connections[id]
	if !ok {
		return false
	}
	return conn.EncryptedMgmtAccessToken != "" || conn.EncryptedMgmtRefreshToken != ""
}

// storeMgmtTokens encrypts and stores management token data. Caller must hold mu.
func (m *Manager) storeMgmtTokens(conn *Connection, tokenResp *auth.TokenResponse) error {
	encAccess, err := m.vault.Encrypt(tokenResp.AccessToken)
	if err != nil {
		return fmt.Errorf("encrypt mgmt access token: %w", err)
	}
	conn.EncryptedMgmtAccessToken = encAccess
	conn.MgmtTokenExpiry = time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	if tokenResp.RefreshToken != "" {
		encRefresh, err := m.vault.Encrypt(tokenResp.RefreshToken)
		if err != nil {
			return fmt.Errorf("encrypt mgmt refresh token: %w", err)
		}
		conn.EncryptedMgmtRefreshToken = encRefresh
	}
	return nil
}

// GetSentinelMgmtClient returns a SentinelMgmtClient for a Sentinel connection.
func (m *Manager) GetSentinelMgmtClient(id string) (*kusto.SentinelMgmtClient, error) {
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnSentinel {
		return nil, fmt.Errorf("connection %s is not a Sentinel connection", id)
	}
	if conn.SubscriptionID == "" || conn.ResourceGroup == "" || conn.WorkspaceName == "" {
		return nil, fmt.Errorf("Sentinel connection %q is missing ARM resource details (Subscription ID, Resource Group, Workspace Name) — update the connection in Data Sources", conn.Name)
	}

	tokenFunc := func() (string, error) {
		return m.GetMgmtAccessToken(id)
	}

	return kusto.NewSentinelMgmtClient(conn.SubscriptionID, conn.ResourceGroup, conn.WorkspaceName, tokenFunc), nil
}

// Persistence

func (m *Manager) load() error {
	path := filepath.Join(m.dataDir, connectionsFile)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var conns []*Connection
	if err := json.Unmarshal(data, &conns); err != nil {
		return fmt.Errorf("parse connections: %w", err)
	}

	for _, c := range conns {
		// Migration: connections without a type default to ADX
		if c.Type == "" {
			c.Type = ConnADX
		}
		// Migration: re-derive scope if empty
		if c.Scope == "" {
			c.Scope = c.DeriveScope()
		}
		m.connections[c.ID] = c
	}

	log.Printf("Loaded %d connection(s) from %s", len(conns), path)
	return nil
}

func (m *Manager) save() error {
	conns := make([]*Connection, 0, len(m.connections))
	for _, c := range m.connections {
		conns = append(conns, c)
	}

	data, err := json.MarshalIndent(conns, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal connections: %w", err)
	}

	path := filepath.Join(m.dataDir, connectionsFile)
	return os.WriteFile(path, data, 0600)
}

// ClearTokens removes stored tokens for a connection (disconnect).
func (m *Manager) ClearTokens(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	conn, ok := m.connections[id]
	if !ok {
		return fmt.Errorf("connection not found: %s", id)
	}

	// Cancel any pending auth flow
	if cancel, ok := m.pendingFlows[id]; ok {
		cancel()
		delete(m.pendingFlows, id)
	}

	conn.EncryptedAccessToken = ""
	conn.EncryptedRefreshToken = ""
	conn.TokenExpiry = time.Time{}
	conn.LastError = ""

	return m.save()
}

// GetADXClient returns an ADXClient wired to this connection's token management.
func (m *Manager) GetADXClient(id string) (*kusto.ADXClient, error) {
	// already holding write lock — access directly
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnADX && conn.Type != "" {
		return nil, fmt.Errorf("connection %s is not an ADX connection (type: %s)", id, conn.Type)
	}
	clusterURI := conn.ClusterURI

	tokenFunc := func() (string, error) {
		return m.GetAccessToken(id)
	}

	return kusto.NewADXClient(clusterURI, tokenFunc), nil
}

// GetSentinelClient returns a SentinelClient for a Sentinel/Log Analytics connection.
func (m *Manager) GetSentinelClient(id string) (*kusto.SentinelClient, error) {
	// already holding write lock — access directly
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnSentinel {
		return nil, fmt.Errorf("connection %s is not a Sentinel connection (type: %s)", id, conn.Type)
	}
	workspaceID := conn.WorkspaceID

	tokenFunc := func() (string, error) {
		return m.GetAccessToken(id)
	}

	return kusto.NewSentinelClient(workspaceID, tokenFunc), nil
}

// GetDataLakeClient returns a DataLakeClient for a Security Data Lake connection.
func (m *Manager) GetDataLakeClient(id string) (*kusto.DataLakeClient, error) {
	// already holding write lock — access directly
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnDataLake {
		return nil, fmt.Errorf("connection %s is not a Data Lake connection (type: %s)", id, conn.Type)
	}
	region := conn.DataLakeRegion

	tokenFunc := func() (string, error) {
		return m.GetAccessToken(id)
	}

	return kusto.NewDataLakeClient(region, tokenFunc), nil
}

// GetEventHouseClient returns an ADXClient configured for a Fabric EventHouse connection.
// EventHouse uses standard ADX REST endpoints with the Fabric-hosted Query URI as the cluster.
func (m *Manager) GetEventHouseClient(id string) (*kusto.ADXClient, error) {
	// already holding write lock — access directly
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnEventHouse {
		return nil, fmt.Errorf("connection %s is not an EventHouse connection (type: %s)", id, conn.Type)
	}
	if conn.ClusterURI == "" {
		return nil, fmt.Errorf("EventHouse %q has no Query URI — provide it when creating the connection", conn.Name)
	}
	queryURI := conn.ClusterURI

	tokenFunc := func() (string, error) {
		return m.GetAccessToken(id)
	}

	return kusto.NewADXClient(queryURI, tokenFunc), nil
}

// GetResourceGraphClient returns a ResourceGraphClient for an Azure Resource Graph connection.
func (m *Manager) GetResourceGraphClient(id string) (*kusto.ResourceGraphClient, error) {
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnResourceGraph {
		return nil, fmt.Errorf("connection %s is not a Resource Graph connection (type: %s)", id, conn.Type)
	}
	if conn.SubscriptionID == "" {
		return nil, fmt.Errorf("Resource Graph connection %q has no Subscription ID", conn.Name)
	}

	tokenFunc := func() (string, error) {
		return m.GetAccessToken(id)
	}

	return kusto.NewResourceGraphClient(conn.SubscriptionID, tokenFunc), nil
}

// GetDefenderXDRClient returns a DefenderXDRClient for a Defender XDR Advanced Hunting connection.
func (m *Manager) GetDefenderXDRClient(id string) (*kusto.DefenderXDRClient, error) {
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	if conn.Type != ConnDefenderXDR {
		return nil, fmt.Errorf("connection %s is not a Defender XDR connection (type: %s)", id, conn.Type)
	}

	tokenFunc := func() (string, error) {
		return m.GetAccessToken(id)
	}

	return kusto.NewDefenderXDRClient(tokenFunc), nil
}

// GetQueryEngine returns the appropriate QueryEngine for a connection, regardless of type.
func (m *Manager) GetQueryEngine(id string) (kusto.QueryEngine, error) {
	// already holding write lock — access directly
	conn, ok := m.connections[id]
	if !ok {
		return nil, fmt.Errorf("connection not found: %s", id)
	}
	connType := conn.Type

	switch connType {
	case ConnSentinel:
		return m.GetSentinelClient(id)
	case ConnDataLake:
		return m.GetDataLakeClient(id)
	case ConnEventHouse:
		return m.GetEventHouseClient(id)
	case ConnResourceGraph:
		return m.GetResourceGraphClient(id)
	case ConnDefenderXDR:
		return m.GetDefenderXDRClient(id)
	case ConnMicrosoftGraph:
		return nil, fmt.Errorf("Microsoft Graph connections do not support direct KQL queries — use the Harvester to export data")
	default: // ConnADX or empty (legacy)
		return m.GetADXClient(id)
	}
}

// generateID creates a random 16-byte hex string for connection IDs.
func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ResolveDatabaseName maps a friendly database name to its GUID for Fabric EventHouse connections.
// For non-EventHouse connections, returns the name unchanged.
func (m *Manager) ResolveDatabaseName(connID, dbName string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conn, ok := m.connections[connID]
	if !ok || conn.Type != ConnEventHouse || conn.DBNameMap == nil {
		return dbName
	}

	if guid, ok := conn.DBNameMap[dbName]; ok {
		return guid
	}
	return dbName
}

// SetDBNameMap stores the PrettyName→GUID mapping for a Fabric EventHouse connection.
func (m *Manager) SetDBNameMap(connID string, nameMap map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if conn, ok := m.connections[connID]; ok {
		conn.DBNameMap = nameMap
	}
}

// UpdateConnectionFields updates mutable metadata fields on a connection and persists.
func (m *Manager) UpdateConnectionFields(id string, fields map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	conn, ok := m.connections[id]
	if !ok {
		return fmt.Errorf("connection not found: %s", id)
	}

	for k, v := range fields {
		switch k {
		case "name":
			conn.Name = v
		case "subscription_id":
			conn.SubscriptionID = v
		case "resource_group":
			conn.ResourceGroup = v
		case "workspace_name":
			conn.WorkspaceName = v
		}
	}

	return m.save()
}
