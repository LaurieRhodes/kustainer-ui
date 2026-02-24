# Settings

![](../images/settings-hunting-queries.png)

The Settings page manages the **Hunting Query Registry** — a collection of parameterised KQL templates bound to entity types.  These queries power the investigation panels in the Security Graph: when a node is selected in the graph, the hunting queries registered for that entity type appear in the properties panel, ready to execute with a single click.

## Page layout

The page uses a two-panel layout.  The left panel lists all registered hunting queries grouped by category, filterable by entity type or search text.  Each entry shows its label, entity type, target table, and a badge indicating whether it is built-in or custom.  The table name appears in green if the table exists in the local database, or grey if it does not — a useful indicator of whether the data needed by the query has been ingested.

The right panel displays the selected query's full KQL template, parameter definitions, entity type binding, and description.  Edit and Delete actions are available for custom queries.

## Entity types

Hunting queries are bound to one of thirteen entity types.  The binding determines when the query is offered — it appears in the investigation panel whenever a node of that type is selected.

| Entity type | Scope |
| --- | --- |
| User Account | Entra ID users |
| Service Account | Service principals, managed identities |
| Group | Security groups, Microsoft 365 groups |
| Application | App registrations |
| Access Role | Directory roles (Global Admin, User Admin, etc.) |
| Identity Credential | Certificates and secrets on apps and service principals |
| Virtual Machine | Azure VMs |
| IP Address | Source IPs from sign-in and network events |
| Host | Host names from security events |
| Azure Resource | Any Azure resource (storage accounts, key vaults, etc.) |
| Process | Process execution records |
| File | File entities from endpoint telemetry |
| Network Connection | Network flow records |

## Built-in queries

Kustainer UI ships with built-in hunting queries covering common investigation scenarios.  These are read-only — they cannot be edited or deleted, but custom queries can be created to supplement or override them.

Built-in templates include recent sign-in events for a user account, failed authentication attempts, privileged role activations, conditional access policy evaluations, OAuth2 consent grants for an application, RBAC assignments associated with an IP address, and credential expiry checks for service principals.

## Creating a custom hunting query

Clicking **+ New Hunting Query** opens the editor.  The required fields are a label (the short name shown in the investigation panel), an entity type, a category for grouping in the query list, a target table, and the KQL template.

### Parameters

Each query defines one or more parameters that map entity properties to placeholders in the KQL template.  A parameter has three fields: a name matching the placeholder in the query, a source property to read the value from (e.g., `DisplayName`, `UserPrincipalName`, `ObjectId`), and a fallback property to use if the source is not available on the selected entity.

For example, a query with parameter `Account_Name` sourced from `DisplayName` with fallback `UserPrincipalName` substitutes the user's display name into the KQL, falling back to UPN if the display name is absent.  This fallback mechanism handles the inconsistent property availability across different entity sources.

## How hunting queries execute

When a node is selected in the Security Graph's investigation mode, the properties panel lists every hunting query registered for that node's entity type.  Clicking a query resolves the parameter values from the selected entity's properties, executes the KQL against the local database, and displays the results inline in the properties panel.  The query runs locally — no data leaves the machine.

## Next steps

- **[Security Graph](security-graph.md)** — Where hunting queries surface during investigation
- **[Investigation](investigation.md)** — The multi-plane investigation engine that uses hunting queries
- **[Code Snippets](snippets.md)** — A related concept for reusable KQL in the Query Editor
