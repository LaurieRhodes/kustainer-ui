# Changelog

All notable changes to Kustainer UI will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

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
