# Data sources

The Data Sources page is the central point for getting data into Kustainer.  It covers five workflows — local file import, live Azure connections, external table definitions, import history, and plugin management — each exposed as a tab.

![](../images/data-sources.png)

## Importing data

The Import Data tab accepts CSV, JSON, Parquet, and TSV files from the local machine.  Clicking **Upload File** opens a dialog where the file, target database, and target table are selected.  Kustainer infers a schema from the file contents and displays it for review before ingestion.

If the target table does not exist, it is created automatically with the inferred schema.  If it does exist, the data is appended — column names and types must be compatible with the existing table definition.  A mismatch produces an ingestion error rather than silently dropping columns.

The **Recent Imports** section below the upload card logs previous imports with their status, row counts, and timestamps.

## Connections

![](../images/data-sources-connections.png)

Connections allow the Query Editor to query live Azure services alongside the local emulator.  Six connection types are supported, each targeting a different Azure data plane.

| Type           | Badge  | Service                                 | Query model                      |
| -------------- | ------ | --------------------------------------- | -------------------------------- |
| ADX Cluster    | `ADX`  | Azure Data Explorer                     | Full KQL and management commands |
| Sentinel       | `SIEM` | Microsoft Sentinel / Log Analytics      | KQL queries (read-only)          |
| Data Lake      | `LAKE` | Microsoft Sentinel Security Data Lake   | KQL queries (read-only)          |
| EventHouse     | `EVTH` | Microsoft Fabric EventHouse             | Full KQL and management commands |
| Resource Graph | `ARG`  | Azure Resource Graph                    | KQL queries (read-only)          |
| Defender XDR   | `XDR`  | Microsoft Defender XDR Advanced Hunting | KQL queries (read-only)          |

All connections authenticate via the OAuth2 device code flow.  The user signs in through a browser, and Kustainer stores encrypted tokens locally for subsequent requests.  Tokens are refreshed automatically until they expire or are revoked.

![](../images/data-sources-connections-complete.png)

### Adding a connection

Clicking **Add Connection** presents six cards, one per connection type.  The form fields adapt to the selected type.  ADX and EventHouse require a cluster URL, database name, client ID, and tenant ID.  Sentinel requires a workspace ID.  Resource Graph requires a subscription ID.  All types require a client ID and tenant ID that correspond to an app registration in Microsoft Entra ID.

After submitting the form, a device code and URL appear.  Opening the URL in a browser and entering the code completes the authentication.  The connection then appears in the list and is immediately available in the Query Editor.

### App registration prerequisites

Most connection types use well-known Microsoft public client applications and require no custom app registration.  Defender XDR is the exception — it requires a dedicated app registration with admin-consented API permissions.  The full details of which client ID, scope, and permissions each connection type requires are documented in **[Azure App Registration and Permissions](azure-app-registration.md)**.

### Managing connections

Each connection card displays its status (connected, expired, or error), type badge, and configuration details.  Four actions are available: **Re-authenticate** refreshes expired tokens with a new device code flow; **Authorise Rule Import** grants the management scope needed for Sentinel analytics rule import on the Detections page; **Test** verifies the connection is working; and **Delete** removes the connection and its stored tokens.

## External tables

![](../images/data-sources-external-tables.png)

External tables let the Kusto engine query files on disk without importing them into the database.  The files sit in the `~/.kustainer/external/` directory, which is mounted read-only into the emulator container.

Creating an external table requires a sample file (CSV, TSV, JSON, Parquet, Avro, or ORC), a table name, and a target database.  Kustainer infers the schema from the sample and registers the external table definition.  The table then appears in the Query Editor's database tree and can be queried like any regular table.

External tables are suited to large reference datasets that need to be joined against without consuming emulator storage, or to files that are updated outside of Kustainer on a regular schedule.  The trade-off is query performance — external table scans are slower than queries against ingested data, and external tables cannot participate in materialised views or update policies.

## Plugins

The Plugins tab manages platform extensions that contribute additional entity types and relationships to the Security Graph.  Plugins are distributed as zip files containing KQL table schemas, graph node and edge fragments, and UI metadata.

Installing a plugin uploads and extracts the zip.  The plugin's schemas become available in the schema browser, its node and edge fragments are injected into the `UnifiedNodes()` and `UnifiedEdges()` graph functions at the next schema deployment, and its entity types appear in the Security Graph's type picker.  Data for plugin tables arrives through the same three paths as built-in tables: file import, blob container ingestion, or the generic JSON push API (`POST /api/ingest/:database/:table`).

Each installed plugin card shows its name, version, platform, and the number of schemas, nodes, and edges it contributes.  The **Uninstall** button removes the plugin and its fragments — table data already ingested into the database is not deleted.

The plugin architecture is documented in [Plugin Architecture](../engineering/PLUGIN_ARCHITECTURE.md).

## History

The History tab logs every data import operation with its timestamp, source file name, target database, row count, and success or failure status.

## Next steps

- **[Query Editor](query-editor.md)** — Query data from connections and imported tables
- **[Data Harvester](data-harvester.md)** — Automate Azure inventory collection using Resource Graph and Graph API connections
- **[Log Ingestion](log-ingestion.md)** — Import diagnostic logs from Azure Storage blob containers
