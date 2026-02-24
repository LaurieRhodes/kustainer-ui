# Databases

![](../images/databases.png)

Kustainer UI stores all data — harvested identity records, imported logs, detection results — inside Kusto databases running on the local emulator.  At least one database must exist before any other feature can operate.  The Databases page manages database creation and deletion.

## Creating a database

The **Create Database** button in the top-right corner opens a dialog with two fields: a name and a persistent storage toggle.  Database names follow Kusto naming conventions — alphanumeric characters, hyphens, and underscores.  Enabling persistent storage writes data to disk under `~/.kustainer/data`, which means it survives emulator restarts.  Without persistence, data lives only in memory and is lost when the container stops.

## Database list

The page displays every database in the emulator with its name and storage type.  The list refreshes automatically after creation or deletion.  The Data Harvester defaults to a database called `AzureInventory`, but any name works — the harvester configuration lets you choose the target database explicitly.

## Deleting a database

The **Delete** action on each row removes the database and everything it contains: tables, functions, materialised views, and all ingested data.  A confirmation dialog prevents accidental deletion.  There is no undo.

## Next steps

- **[Data Sources](data-sources.md)** — Import files or connect to live Azure services
- **[Data Harvester](data-harvester.md)** — Harvest identity and infrastructure data into a database
- **[Query Editor](query-editor.md)** — Run KQL queries against your databases
