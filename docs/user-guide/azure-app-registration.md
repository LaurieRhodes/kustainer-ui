# Azure app registration and permissions

Kustainer UI authenticates to Azure services using the OAuth2 device code flow.  The device code flow is a public client flow — the user signs in via a browser, and Kustainer receives tokens without needing a client secret.  What varies between connection types is the OAuth2 scope (which API the token grants access to) and the client application identity used to request it.

This page documents exactly which app registration and API permissions each connection type requires.

## How the device code flow works

When a connection is created or re-authenticated, Kustainer requests a device code from the Microsoft identity platform.  The response contains a short alphanumeric code and a URL (typically `https://microsoft.com/devicelogin`).  The user opens that URL in any browser, enters the code, and signs in with their Azure account.  Kustainer polls the token endpoint until authentication completes, then stores the access and refresh tokens locally in encrypted form.

Tokens are refreshed automatically using the refresh token.  If the refresh token expires (typically after 90 days of inactivity), Kustainer prompts for re-authentication via a new device code.

The three inputs that control which token is issued are the **client ID** (the app registration), the **tenant ID** (which Entra ID directory to authenticate against), and the **scope** (which API resource the token is valid for).

## Connection types that use well-known client IDs

Several connection types default to well-known Microsoft public client applications that are pre-registered and pre-consented in most Azure tenants.  These connections work without creating a custom app registration.

### ADX Cluster, Sentinel, Resource Graph, EventHouse

These four types default to the **Azure CLI** public client (`04b07795-a710-4532-b849-546ec1464985`).  This application is registered by Microsoft in every Azure tenant and has broad pre-consent for Azure management and data plane APIs.

| Connection type | OAuth2 scope                               | What it grants                                                       |
| --------------- | ------------------------------------------ | -------------------------------------------------------------------- |
| ADX Cluster     | `https://{cluster-uri}/.default`           | KQL queries and management commands against the specific ADX cluster |
| Sentinel        | `https://api.loganalytics.io/.default`     | KQL queries against the Log Analytics workspace                      |
| Resource Graph  | `https://management.azure.com/.default`    | KQL queries against Azure Resource Graph (cross-subscription)        |
| EventHouse      | `https://kusto.kusto.windows.net/.default` | KQL queries and management commands against the Fabric EventHouse    |

No app registration is needed.  Enter the tenant ID (your Entra ID directory GUID) and leave the client ID field blank — Kustainer fills in the Azure CLI client ID automatically.

For ADX clusters, the client ID field can optionally be set to a cluster-specific application if the cluster's authentication policy restricts which clients are accepted.  Kustainer attempts to auto-discover this from the cluster's metadata endpoint.

### Data Lake

The Data Lake connection uses the **Sentinel extension** client (`4d6257d2-8e40-4f75-8da7-9cc73eab0764`), which is Microsoft's published client for the Security Platform scope.  The scope targets a resource ID rather than a URL:

| Connection type | OAuth2 scope                                    | What it grants                                      |
| --------------- | ----------------------------------------------- | --------------------------------------------------- |
| Data Lake       | `73c2949e-da2d-457a-9607-fcc665198967/.default` | KQL queries against the Sentinel Security Data Lake |

No app registration is needed.  Leave the client ID field blank.

### Microsoft Graph (harvester)

The Graph connection used by the Data Harvester defaults to the **Microsoft Graph PowerShell** client (`14d82eec-204b-4c2f-b7e8-296a70dab67e`).  This application is pre-consented for Graph API access in most tenants, which means no admin consent grant is required for basic directory read operations.

| Connection type | OAuth2 scope                           | What it grants                                                             |
| --------------- | -------------------------------------- | -------------------------------------------------------------------------- |
| Microsoft Graph | `https://graph.microsoft.com/.default` | Read access to Entra ID users, groups, service principals, roles, policies |

No app registration is needed.  The signing-in user must hold sufficient directory read permissions — `Directory.Read.All` or equivalent — for the harvester to retrieve identity data.

## Connection types that require a custom app registration

### Defender XDR

Defender XDR does not accept the Azure CLI client.  A custom app registration is required with a specific API permission grant.

**Step 1 — Create the app registration.**  In the Azure Portal, navigate to Microsoft Entra ID, then App registrations, then New registration.  Set a name (e.g., "Kustainer — Defender XDR"), choose "Accounts in this organizational directory only", and register.

**Step 2 — Enable the public client flow.**  Under Authentication, set "Allow public client flows" to Yes.  This enables the device code flow.

**Step 3 — Add the API permission.**  Under API permissions, click "Add a permission", select "APIs my organization uses", and search for `Microsoft Threat Protection`.  Select it, choose Application permissions or Delegated permissions (depending on the tenant's consent model), and add `AdvancedHunting.Read`.

**Step 4 — Grant admin consent.**  An administrator must click "Grant admin consent for [tenant]" on the API permissions page.  Without this, the device code flow will fail with a consent error.

**Step 5 — Copy the identifiers.**  From the app registration's Overview page, copy the Application (client) ID and the Directory (tenant) ID into the Kustainer connection form.

The OAuth2 scope for Defender XDR is `https://api.security.microsoft.com/.default`.

## Sentinel management scope (rule import)

The base Sentinel connection authenticates against the Log Analytics data plane (`api.loganalytics.io`), which supports KQL queries but not management operations.  Importing analytics rules from a Sentinel workspace requires a second token scoped to the Azure Management API (`management.azure.com`).

This second authentication is triggered from the Data Sources page by clicking **Authorise Rule Import** on a Sentinel connection card.  A new device code flow starts using the same client ID and tenant ID as the original connection, but targeting the management scope.  The user signs in again (the same account works), and Kustainer stores the management token alongside the data plane token.

Both tokens refresh independently.  The management token is only needed for the Detections page's "Import from Sentinel" feature — normal KQL queries against the workspace use the data plane token exclusively.

## Summary table

| Connection type        | Default client ID              | App registration needed | Required permission                                                    |
| ---------------------- | ------------------------------ | ----------------------- | ---------------------------------------------------------------------- |
| ADX Cluster            | Azure CLI                      | No                      | Cluster data plane access (user's RBAC role)                           |
| Sentinel               | Azure CLI                      | No                      | Log Analytics Reader on the workspace                                  |
| Sentinel (rule import) | Azure CLI                      | No                      | Additional management scope auth (same client, second token)           |
| Data Lake              | Sentinel extension             | No                      | Security Data Lake access                                              |
| EventHouse             | Azure CLI (or auto-discovered) | No                      | Fabric EventHouse access                                               |
| Resource Graph         | Azure CLI                      | No                      | Reader on target subscriptions                                         |
| Defender XDR           | Custom                         | **Yes**                 | `Microsoft Threat Protection` → `AdvancedHunting.Read` + admin consent |
| Microsoft Graph        | Graph PowerShell               | No                      | `Directory.Read.All` (user's directory role)                           |

## Tenant ID

Every connection requires the tenant ID — the GUID identifying the Entra ID directory.  This is found in the Azure Portal under Microsoft Entra ID, then Overview, then "Tenant ID".

If a tenant ID is not provided, Kustainer attempts to borrow one from an existing connection in the same configuration.  For Resource Graph, Defender XDR, and Microsoft Graph connections, a specific tenant ID is mandatory — the `common` and `organizations` meta-tenants do not work because these APIs require a directory-specific token.

## Permissions and RBAC

The device code flow authenticates as the signing-in user.  The token inherits that user's Azure RBAC assignments and Entra ID directory roles.  Kustainer does not elevate or request additional privileges beyond what the user already holds.

For the Data Harvester's ARM group, the user needs `Reader` on the target subscriptions.  For the Graph group, the user needs directory read access.  For blob ingestion, the user needs `Storage Blob Data Reader` on the storage account.  These are standard read-only roles — no write or admin permissions are required for normal operation.
