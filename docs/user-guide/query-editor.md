# Query editor

The Query page is a KQL editor built on Monaco — the same editor engine used in VS Code and the Azure Data Explorer web UI.  It queries the local Kustainer emulator and any connected Azure service from a single interface, with syntax highlighting, IntelliSense autocomplete, bracket matching, and multi-cursor editing.

Kusto's full rendering pipeline is supported, including chart visualisations and native graph rendering.

![](../images/query-render.png)

![](../images/query.png)

## Page layout

The page is divided into three areas.  The **connections panel** on the left lists the local Kustainer instance and any remote connections (ADX, Sentinel, Data Lake, EventHouse, Resource Graph, Defender XDR).  Each connection expands to show its databases and tables.  Clicking a connection makes it the active query target; a green dot indicates a healthy connection.

The **editor** occupies the centre of the page.  Queries are written here and executed with **Run** or Ctrl+Enter.  The toolbar above the editor shows the active connection and database, so the execution context is always visible.

The **results panel** below the editor displays query output as a sortable table with typed column headers.  Chart rendering and graph visualisation appear in the same panel when the query produces renderable output.

## Running queries

Select a connection from the left panel, choose a database from the toolbar dropdown or the tree, type a KQL query, and press Ctrl+Enter.  A spinner and "Executing..." indicator appear while the query runs.  Management commands (`.show databases`, `.create table`, and similar) require the local Kustainer connection or an ADX/EventHouse connection — read-only connections like Sentinel and Data Lake accept only KQL queries.

## Slide-out panels

Three panels are accessible from the right-hand toolbar.  **Saved Queries** (Ctrl+L) contains the query library, organised into folders with tags for filtering.  Clicking an entry loads it into the editor.  **Code Snippets** (Ctrl+K) offers reusable KQL fragments filtered by the active connection type, so only snippets relevant to the current data source appear.  **History** (Ctrl+H) is a chronological log of every executed query with timestamps; clicking an entry reloads it.

Pressing Ctrl+S saves the current editor contents as a named query with an optional description, folder, and tags.  Saved queries persist across sessions in the local state directory.

## Context menus

Right-clicking items in the connections tree exposes context-sensitive actions.  On a database: show details, export the full schema as a KQL script, compare schemas between local and remote databases, or clone a remote schema to the local instance.  On a table: sample 100 rows, count rows, show the schema, generate a `.create table` script, or insert the table name at the cursor.  On a column: insert the column name, or generate a `distinct` or `summarize count()` query for that column.

## Advanced features

**Incident Replay** copies a time-windowed slice of log data from a remote Sentinel or ADX workspace into a local database for offline investigation.  The dialog accepts a source database, target local database, table selection, and time window.  This is available from the overflow menu when a remote connection is active.

**Schema Diff** compares the table schemas of a remote connection and the local database, highlighting tables and columns that exist in one but not the other.  It is accessed from the database context menu and is useful for verifying that local table structures match production before importing data.

**Schema Clone** copies table definitions (without data) from a remote ADX or EventHouse database into the local emulator.  This sets up the table structure needed to receive imported or replayed data.

**Mapping Wizard** generates ingestion column mappings for CSV, JSON, or Parquet files.  It handles column reordering and type conversion, producing the `.create ingestion mapping` command ready to execute.

**Update Policy Wizard** creates KQL update policies that transform data automatically as it lands in a staging table.  This is the mechanism Kustainer uses to normalise raw log blobs into structured ASIM-aligned tables.

## Keyboard shortcuts

| Shortcut | Action |
| --- | --- |
| Ctrl+Enter | Run query |
| F5 | Run query (alternative) |
| Ctrl+S | Save current query |
| Ctrl+L | Toggle Saved Queries panel |
| Ctrl+K | Toggle Code Snippets panel |
| Ctrl+H | Toggle History panel |
| Ctrl+Shift+E | Toggle Export menu |
| Escape | Close any open panel or modal |

## Next steps

- **[Code Snippets](snippets.md)** — Create reusable KQL fragments with variables
- **[Data Sources](data-sources.md)** — Add remote connections to query live Azure data
- **[Detections](detections.md)** — Write detection rules that reference your queries
