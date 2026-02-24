# Connections

Kustainer UI can query remote Azure services alongside the local Kusto Emulator.  This document covers the connection model, authentication, and query routing.


## Connection Types

| Type | Key | Service | OAuth2 Scope | Query Client |
|---|---|---|---|---|
| Azure Data Explorer | `adx` | Remote ADX cluster | `https://{cluster}/.default` | `adx_client.go` |
| Sentinel / Log Analytics | `sentinel` | Log Analytics workspace | `https://api.loganalytics.io/.default` | `sentinel_client.go` |
| Security Data Lake | `datalake` | Fabric Security Lake | Sentinel extension scope | `datalake_client.go` |
| Fabric EventHouse | `eventhouse` | Fabric KQL database | `https://kusto.kusto.windows.net/.default` | `adx_client.go` |
| Resource Graph | `resource-graph` | Azure Resource Graph | `https://management.azure.com/.default` | `resource_graph_client.go` |
| Defender XDR | `defender` | Advanced Hunting | `https://security.microsoft.com/.default` | `defender_xdr_client.go` |
| Microsoft Graph | `graph` | Entra ID directory | `https://graph.microsoft.com/.default` | Used by harvester |


## Authentication Flow

All connections use Azure AD **device code flow** (`internal/auth/devicecode.go`):

1. User initiates connection in the UI
2. Backend requests a device code from Azure AD
3. User visits `https://microsoft.com/devicelogin` and enters the code
4. Backend polls for token completion
5. Tokens (access + refresh) are encrypted and stored in `connections.json`
6. Refresh tokens are used automatically when access tokens expire

Well-known public client IDs are used (Azure CLI, Graph PowerShell, Sentinel extension) because they are pre-consented in most tenants and support device code flow without app registration.


## Query Routing

The `QueryEngine` interface (`internal/kusto/engine.go`) abstracts the backend:

```go
type QueryEngine interface {
    ExecuteQuery(database, query string) (*models.QueryResponse, error)
    ExecuteManagement(database, command string) (*models.QueryResponse, error)
}
```

The local Kusto client and each remote client implement this interface.  API handlers use `resolveQueryEngine(connectionID)` to route queries to the correct backend based on the connection ID in the request.


## Connection Lifecycle

Connections are stored in `~/.kustainer/connections.json`.  The `connections.Manager` handles:

- Creating connections (type, cluster URL, workspace ID, etc.)
- Token storage with AES encryption at rest
- Token refresh on demand
- Connection status tracking (disconnected → auth_pending → connected → expired)
- Deletion and cleanup

Tokens never leave the local machine.  The encryption key is a random 32-byte AES-256 key generated on first use and stored in `~/.kustainer/.keyfile` (mode 0600).


## Adding a New Connection Type

1. Add a `Conn*` constant to `internal/connections/model.go`
2. Implement the `QueryEngine` interface in `internal/kusto/`
3. Add scope resolution in `Connection.DeriveScope()`
4. Add client creation in `api/connection_handlers.go` `resolveQueryEngine()`
5. Update the Data Sources UI in `web/templates/pages/data-sources.html`

For the OAuth2 scopes, client IDs, and permission requirements, see [Azure App Registration and Permissions](../user-guide/azure-app-registration.md).
