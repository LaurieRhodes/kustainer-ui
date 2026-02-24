# Data harvester

![](../images/data-harvester.png)

The Data Harvester collects identity and infrastructure data from an Azure tenant and ingests it into a local Kustainer database.  This is the primary mechanism for populating the tables that drive the Security Graph, Reports, and Investigation features.  The harvester pulls from two Azure API surfaces — ARM and Microsoft Graph — each represented as a configuration group with independently selectable stages.

## ARM group

The ARM group collects subscription-level infrastructure data through a Resource Graph connection.  Five stages are available.

**Management Groups** harvests the management group hierarchy — the organisational structure above subscriptions that defines governance scope.  **Subscription Resources** enumerates virtual machines, storage accounts, networks, and other Azure resources across the target subscriptions.  **Resource Groups** collects organisational containers and their tags.  **RBAC Role Assignments** records who has access to what at which scope — management group, subscription, resource group, or individual resource.  **RBAC Role Definitions** captures the permission sets that those assignments reference.

## Graph group

The Graph group collects Entra ID identity data through the Microsoft Graph API, authenticating via a separate device code flow.  Eleven stages cover the identity plane comprehensively.

**Users** harvests identity properties, licensing state, and directory sync status.  **Groups** collects security groups, Microsoft 365 groups, and dynamic membership groups.  **Group Memberships** resolves the member lists.  **Service Principals** captures enterprise applications and managed identities.  **App Registrations** records tenant-owned application definitions.  **App Role Assignments** maps API permissions granted to service principals.  **Directory Roles** collects Global Admin, User Admin, and other directory-level role memberships.  **OAuth2 Permission Grants** records delegated consent given to applications.  **Conditional Access Policies** harvests the security controls and sign-in policies configured in the tenant.  **Application Owners** identifies who owns each app registration and service principal.  **Identity Credentials** enumerates certificates and secrets attached to service principals and applications, including expiry dates.

## Blob storage group

The optional **Streaming Logs (Blob Storage)** group ingests diagnostic logs exported to an Azure Storage account.  It requires an ARM connection with Storage Blob Data Reader permissions on the target account.  Entering the storage account name and clicking **Discover** lists available blob containers; each container can be individually enabled.  This workflow is documented in detail in **[Log Ingestion](log-ingestion.md)**.

## Creating a harvest configuration

Navigate to the Data Harvester page and click **New Configuration**.  Enter a name and select the target database — the default is `AzureInventory`, but any database works.

For the ARM group, select the Resource Graph connection to use and optionally scope the harvest to specific subscriptions.  If no subscriptions are selected, all accessible subscriptions are collected.  Choose which of the four ARM stages to include.

For the Graph group, either select an existing connection with Graph API scopes or create a new one directly from the form by providing a name and tenant ID.  Authentication uses the device code flow — a code and URL appear for browser-based sign-in.  Choose which of the eleven Graph stages to include.

Click **Save** to persist the configuration.

## Running a harvest

The **Start** button on a configuration card runs a full harvest across all enabled groups and stages.  Stages execute sequentially, with progress indicators and row counts updating as data arrives.  Individual groups or stages can also be run selectively by clicking the run button next to a specific item in the expanded configuration view.  The **Cancel** button stops a running harvest.

The status panel shows real-time progress: which stage is executing, how many records have been collected, and whether any errors occurred.

## Harvest history

Each configuration tracks its run history.  The bottom section of the page shows previous runs with timestamps, duration, record counts per stage, and success or failure status.

## Schema management

The harvester uses predefined table schemas for each data source type.  Tables are created automatically in the target database if they do not already exist.  The **Schemas** section, accessible from the overflow menu, lists the registered table schemas.  Built-in schemas cover all ARM and Graph data source types; custom schemas can be added for additional sources.

## Data lifecycle

Harvested data lands in the target database in tables named by source type — `Users`, `Groups`, `ServicePrincipals`, `RoleAssignments`, `Resources`, and so on.  Each harvest performs a full refresh, replacing the previous data for that source type rather than appending to it.  This ensures the local database reflects the current state of the Azure tenant.

The Security Graph and Reports features query these tables directly.  The unified node and edge views that power graph visualisation are assembled from these tables via KQL union queries.

## Prerequisites

The ARM group requires at least one Resource Graph connection configured on the Data Sources page.  The Graph group requires an Entra ID account with directory read permissions — `Directory.Read.All` or equivalent.  The Blob Storage group requires `Storage Blob Data Reader` on the target storage account.  For ARM stages, `Reader` on the target subscriptions is sufficient.  The authentication model and required permissions for each connection type are documented in **[Azure App Registration and Permissions](azure-app-registration.md)**.

## Next steps

- **[Security Graph](security-graph.md)** — Explore the harvested data as an interactive relationship graph
- **[Reports](reports.md)** — Run pre-built security reports against the inventory
- **[Log Ingestion](log-ingestion.md)** — Import diagnostic logs from Azure Storage
