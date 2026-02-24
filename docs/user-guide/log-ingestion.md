# Log ingestion

Log ingestion imports diagnostic and security logs from Azure Storage blob containers into a local Kustainer database.  This is distinct from live connections (which query remote services in real time) and from local file import (which uploads individual files from the desktop).  Log ingestion is designed for bulk import of Azure diagnostic log exports — the JSON blobs that Azure services write to storage accounts when diagnostic settings are configured.

## How it works

![](../images/data-harvester.png)

Azure diagnostic settings export logs as JSON blobs organised by resource provider, date, and log category.  The Data Harvester's **Streaming Logs (Blob Storage)** group connects to the storage account, discovers available blob containers, and scans each enabled container for diagnostic log blobs.

Each blob is matched against a built-in catalogue of over sixty Azure diagnostic log schemas.  The matching process inspects the blob path structure and content format to determine which schema applies.  When a match is found, the data is ingested into the corresponding table in the target database, with automatic table and schema creation if the table does not already exist.  Blobs that do not match any known schema are skipped.

## Configuration

Log ingestion is configured as part of a Data Harvester configuration under the **Streaming Logs (Blob Storage)** group.  Enable the group, select the ARM connection to use for storage access, enter the storage account name, and click **Discover** to list available containers.  Enable the containers to ingest and save the configuration.

When the harvest runs, blob ingestion stages execute alongside the ARM and Graph stages — or independently, depending on which groups are enabled.

## Schema catalogue

The schema catalogue is accessible from the Data Harvester's overflow menu under **Schemas**.  It lists every registered table schema with its target table name and source mapping.  Built-in schemas cover the common Azure diagnostic log types: NSG flow logs, Key Vault audit events, Azure Firewall logs, App Service access logs, and dozens more.

Custom schemas can be created for log types not covered by the built-in catalogue.  Each schema defines the raw table structure, an expansion function that transforms the raw JSON into typed columns, and an update policy that triggers the expansion automatically on ingestion.

## Storage account requirements

The ARM connection's identity needs the **Storage Blob Data Reader** role (or equivalent) on the storage account or the specific containers targeted for ingestion.

Diagnostic log exports write blobs in a hierarchical path structure:

```
resourceId=/SUBSCRIPTIONS/{sub}/RESOURCEGROUPS/{rg}/PROVIDERS/{provider}/{type}/{name}/
  y={year}/m={month}/d={day}/h={hour}/m={minute}/
    PT1H.json
```

The harvester parses this structure and uses it alongside the blob content to match schemas.

## External tables as an alternative

![](../images/data-sources-external-tables.png)

For very large datasets where full ingestion would consume too much local storage, external tables offer an alternative.  External tables define a schema over files in the `~/.kustainer/external/` directory and query them in place without importing.

The trade-off is performance.  External table scans are slower than queries against ingested data, and external tables cannot participate in materialised views or update policies.  For security analysis workloads that involve repeated queries, aggregation, and graph joins, ingestion into the emulator is the better path.

## Next steps

- **[Data Harvester](data-harvester.md)** — Full harvester documentation including ARM and Graph groups
- **[Data Sources](data-sources.md)** — Local file import and external tables
- **[Query Editor](query-editor.md)** — Query ingested logs
