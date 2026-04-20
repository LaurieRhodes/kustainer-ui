# Changelog

All notable changes to Kustainer UI will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [0.9.2] - 2026-04-20

### Fixed
- Materialized views are now created with `autoUpdateSchema=true`. Kusto's default (`false`) freezes the MV's backing table at the schema that existed when the view was created; any subsequent `.alter-merge` or `.create-merge` on the source table that adds a column causes the next MV refresh to fail with a generic `General_BadRequest`, after which Kusto auto-disables the view (`IsEnabled=0`) and every downstream consumer silently breaks. This is the same failure mode that surfaced as broken graph-match queries in v0.9.1 even after the column-casing fix. Applied to all 16 `Latest*` materialized views the harvester creates, so any future harvester column additions are tracked automatically rather than requiring manual MV recreation.

### Migration
- Fresh databases built from this release are unaffected.
- Databases carrying a disabled or broken `Latest*` materialized view from an earlier release need a one-time drop and recreate. Check with:
  ```kql
  .show materialized-views | where IsEnabled == false or LastRunResult == "Failed" | project Name, LastRunResult, IsEnabled
  ```
  For each affected view, drop it and let the next harvester run recreate it with the correct policy, or recreate manually:
  ```kql
  .drop materialized-view LatestCredentials
  .create async materialized-view with (autoUpdateSchema=true) LatestCredentials on table Credentials
  { Credentials | summarize arg_max(HarvestTimestamp, *) by KeyId }
  ```

## [0.9.1] - 2026-04-20

### Fixed
- Harvester declared the `Credentials` table with `KeyID` / `ParentObjectID` (capital D) while `UnifiedEdges`, `UnifiedNodes`, the security-graph frontend, and the unit tests all read `KeyId` / `ParentObjectId` (lowercase d). KQL is case-sensitive on column names, so the mismatch prevented `LatestCredentials` from being readable by any graph-match query. On databases seeded by an earlier harvester that used lowercase, the later `.create-merge` appended two empty `KeyID` / `ParentObjectID` columns to the schema; the next MV refresh then failed with `General_BadRequest` and Kusto auto-disabled the view, which in turn broke every `UnifiedEdges`-based graph query (blast radius, attack paths, FIND/THAT traversals). Aligned the harvester DDL, materialized-view creation, Go struct, and CSV writer to the lowercase casing used by the rest of the codebase.

### Migration
- Fresh databases built from this release are unaffected.
- Databases that were previously harvested by an earlier version may carry orphan `KeyID` / `ParentObjectID` columns and a disabled `LatestCredentials` materialized view. One-time cleanup:
  ```kql
  .drop column Credentials.KeyID
  .drop column Credentials.ParentObjectID
  .drop materialized-view LatestCredentials
  ```
  Let the next harvester run recreate the materialized view, or recreate it manually:
  ```kql
  .create materialized-view LatestCredentials on table Credentials
  { Credentials | summarize arg_max(HarvestTimestamp, *) by KeyId }
  ```

## [0.9.0] - 2026-02-24

### Added
- Security Graph with FIND/THAT query builder and D3 force-directed visualisation
- Blast radius and shortest path analysis via KQL graph operators
- Multi-plane investigation engine (identity, network, application)
- Reports dashboard with built-in security reports and trend tracking
- Azure / Entra ID data harvester with device code authentication
- ASIM log ingestion with automatic schema matching from blob storage
- KQL query editor with Monaco, multi-tab, chart rendering, and query history
- Detection rules with MITRE ATT&CK mapping and test framework
- Code snippets with variable substitution and connection scoping
- Multi-connection support (ADX, Sentinel, Data Lake, EventHouse, Resource Graph, Defender XDR)
- Database management with defragmentation tooling
- Docker Compose deployment with Kusto Emulator
- Cross-platform binary releases (Linux, macOS, Windows)
- **Plugin architecture** — Zip-based plugin system for extending the security graph with additional cloud platforms (Phases 1–3)
  - Named KQL fragment extraction from monolithic UnifiedNodes/UnifiedEdges
  - PluginStore with install, uninstall, upgrade, and persistence
  - REST API for plugin management (`/api/plugins`)
  - Plugin UI tab in Data Sources page
  - Schema discovery, catalogue merge, and blob container auto-matching for plugin schemas
  - Generic JSON push endpoint (`POST /api/ingest/:database/:table`) for external data ingestion
  - Sample AWS IAM plugin demonstrating the format
- Engineering documentation — architecture overview, development guide, plugin specification
- User guide — one page per application feature
- CONTRIBUTING.md and SECURITY.md
