# Kustainer UI Documentation

Kustainer UI is a cross-platform web interface for Microsoft's [Kusto Emulator](https://learn.microsoft.com/azure/data-explorer/kusto-emulator-overview).  It provides a browser-based KQL development environment with a Monaco editor, database browser, chart rendering, and interactive graph visualisation — giving developers a familiar Azure Data Explorer experience for local Kusto development.

The project includes a complete security posture analysis application that demonstrates building graph-powered analytics on the Kusto platform, with automated Azure tenant harvesting, blast radius analysis, attack path discovery, and pre-built security reports.

This documentation is organised into three sections.

## Getting Started

New to Kustainer UI?  Start here.

- **[Getting Started](getting-started.md)** — Prerequisites, installation (Docker Compose, binary release, or build from source), first run, and verifying that everything is working.

## User Guide

One page per application feature, following the sidebar navigation.

| Page           | Document                                          | Description                                                                       |
| -------------- | ------------------------------------------------- | --------------------------------------------------------------------------------- |
| Home           | *(covered in Getting Started)*                    | Welcome page and health status                                                    |
| Databases      | [databases.md](user-guide/databases.md)           | Create and manage databases, tables, and schema                                   |
| Query          | [query-editor.md](user-guide/query-editor.md)     | KQL editor with Monaco, database tree, results, and history                       |
| Data Sources   | [data-sources.md](user-guide/data-sources.md)     | Connect to ADX, Sentinel, Data Lake, EventHouse, Resource Graph, and Defender XDR |
| Detections     | [detections.md](user-guide/detections.md)         | Detection rules, the test framework, and MITRE ATT&CK mapping                     |
| Code Snippets  | [snippets.md](user-guide/snippets.md)             | Reusable KQL snippets with variables and connection scoping                       |
| Data Harvester | [data-harvester.md](user-guide/data-harvester.md) | Automated collection of Entra ID and Azure infrastructure via device code auth    |
| Security Graph | [security-graph.md](user-guide/security-graph.md) | FIND/THAT query builder, graph visualisation, blast radius, and shortest paths    |
| Reports        | [reports.md](user-guide/reports.md)               | Pre-built security reports with severity ratings, findings, and trend tracking    |
| Settings       | [settings.md](user-guide/settings.md)             | Hunting query registry — built-in and custom parameterised KQL templates          |

Additional user-facing topics that span multiple pages:

| Topic         | Document                                        | Description                                                                         |
| ------------- | ----------------------------------------------- | ----------------------------------------------------------------------------------- |
| Investigation | [investigation.md](user-guide/investigation.md) | Multi-plane investigation across identity, network, and application security planes |
| Log Ingestion | [log-ingestion.md](user-guide/log-ingestion.md) | Importing diagnostic logs from Azure Storage with automatic schema matching         |
| App Registration | [azure-app-registration.md](user-guide/azure-app-registration.md) | OAuth2 device code flow, client IDs, API permissions, and scopes per connection type |

## Engineering

Architecture and contributor reference for developers working on the codebase.

| Document                                         | Description                                                                                |
| ------------------------------------------------ | ------------------------------------------------------------------------------------------ |
| [architecture.md](engineering/architecture.md)   | System design — Go/Fiber backend, Kusto engine, Alpine.js/D3 frontend, embedded web assets |
| [connections.md](engineering/connections.md)     | Connection lifecycle, OAuth2 scopes, token management, and query engine abstraction        |
| [graph-model.md](engineering/graph-model.md)     | Edge/node taxonomy, synthetic objects, the unified edge table, and KQL graph operators     |
| [investigation.md](engineering/investigation.md) | Multi-plane investigation engine — identity, network, and application plane resolution     |
| [development.md](engineering/development.md)     | Build from source, run tests, project layout, and contribution guidelines                  |
| [PLUGIN_ARCHITECTURE.md](engineering/PLUGIN_ARCHITECTURE.md) | Modular platform support — plugin format, fragment injection, install lifecycle, data ingestion |

## Screenshots

Screenshots are stored in [images/](images/) and referenced from the guides above.  See [images/SCREENSHOTS.md](images/SCREENSHOTS.md) for the screenshot catalogue.
