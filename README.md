# Kustainer UI

**A cross-platform web interface for Microsoft's [Kusto Emulator](https://learn.microsoft.com/azure/data-explorer/kusto-emulator-overview).  Develop KQL queries, experiment with graph semantics, and build Kusto applications locally — without provisioning Azure resources or incurring cluster costs.**

[![CI](https://github.com/LaurieRhodes/kustainer-ui/actions/workflows/ci.yml/badge.svg)](https://github.com/LaurieRhodes/kustainer-ui/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/LaurieRhodes/kustainer-ui)](https://github.com/LaurieRhodes/kustainer-ui/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

![](./docs/images/query-render.png)


## The Problem

Microsoft's Kusto Emulator brings the full KQL engine to your laptop as a Docker container — but it ships without any user interface.  Today, your options are Kusto.Explorer (Windows-only desktop app requiring manual connection string editing), the Kusto CLI, or raw SDK calls.  There is no cross-platform, browser-based way to work with the emulator.

If you are building Kusto applications, developing KQL queries for Azure Data Explorer, Microsoft Sentinel, Microsoft Fabric Eventhouse, or Defender XDR, you currently need either a live Azure cluster (with associated costs) or the limited free cluster to iterate on your work.

Kustainer UI fills this gap.


## What Kustainer UI Provides

**A familiar, browser-based development environment** that runs alongside the Kusto Emulator on any platform — Linux, macOS, or Windows.  One `docker compose up` gives you a full KQL workbench with a Monaco editor, database browser, results grid, and chart rendering.

**A KQL graph semantics playground.**  KQL's `graph-match`, `graph-shortest-paths`, and `make-graph` operators are among the most powerful features in the Kusto platform, and Microsoft is [investing heavily](https://learn.microsoft.com/azure/data-explorer/graph-overview) in graph analytics across ADX, Sentinel, and Fabric.  Kustainer UI lets you develop and visualise graph queries locally with interactive D3 force-directed layouts, before deploying them to production clusters.

**A complete, working application built on Kusto.**  Rather than shipping an empty shell, Kustainer UI includes a fully realised security posture analysis application that demonstrates what you can build when you combine KQL's analytics engine with its graph operators.  This security use case serves as both a reference architecture and a genuinely useful tool.

The included security application can harvest identity and infrastructure data from your Azure tenant, map relationships in an interactive graph, analyse blast radius and attack paths using the Kusto engine's native graph operators, and surface findings through pre-built reports — all running locally on your own hardware.  Your data never leaves your network.


## Quick Start

### Docker Compose (recommended)

Runs both the Kusto engine and the UI with one command.  Requires [Docker](https://docs.docker.com/get-docker/) or [Podman](https://podman.io/).

Kustainer UI uses Microsoft's [Kusto Emulator](https://learn.microsoft.com/azure/data-explorer/kusto-emulator-overview) as its analytics engine.  The emulator is distributed under [Microsoft's own license terms](https://aka.ms/KustoEmulatorEula) — read and accept them before proceeding.  The `ACCEPT_EULA=Y` environment variable confirms your acceptance; the emulator will not start without it.

```bash
git clone https://github.com/LaurieRhodes/kustainer-ui.git
cd kustainer-ui
ACCEPT_EULA=Y docker compose up
```

Open [http://localhost:3000](http://localhost:3000) once both containers are healthy.

To use different ports:

```bash
KUSTO_HOST_PORT=19080 UI_HOST_PORT=4000 ACCEPT_EULA=Y docker compose up
```

See the [Getting Started Guide](docs/getting-started.md) for standalone Docker, binary releases, Windows setup, and building from source.

> **Licensing:** Kustainer UI is MIT-licensed open source.  The Kusto Emulator it depends on is a separate Microsoft product distributed under [its own license terms](https://aka.ms/KustoEmulatorEula).  You must read and accept Microsoft's terms independently before using the emulator.


## Features

### KQL Query Editor

Full-featured Kusto Query Language editor for developing queries against the local emulator — the same queries you would run on Azure Data Explorer, Sentinel, Fabric Eventhouse, or Defender XDR.

![](./docs/images/query.png)

- **Monaco Editor** with KQL syntax highlighting and IntelliSense
- **Database browser** with expandable tables, columns, and data types
- **Sortable, resizable results** with datetime-aware column sorting
- **Chart rendering** — bar, line, area, pie, scatter, and more
- **Query history, saved queries, and reusable snippets** with variable substitution
- **Multi-connection support** — query the local emulator or connect to live ADX, Sentinel, Data Lake, EventHouse, Resource Graph, and Defender XDR endpoints

### Graph Query Development

KQL graph semantics (`graph-match`, `graph-shortest-paths`, `make-graph`) are core to [Microsoft's graph analytics strategy](https://learn.microsoft.com/azure/data-explorer/graph-overview) across Azure Data Explorer, Sentinel, and Fabric.  Kustainer UI provides an interactive environment to develop and visualise these graph queries locally.

![](./docs/images/security-graph-blast-radius.png)

- **Interactive D3 visualisation** of graph query results with force-directed layouts
- **Blast radius analysis** — map everything reachable from a starting node through relationship traversal
- **Shortest path queries** — find minimal paths between any two entities
- **All-paths enumeration** — discover every route between entities
- **FIND → THAT → THAT clause builder** — compose multi-hop graph queries without writing KQL by hand
- **View generated KQL** — see the exact `make-graph | graph-match` query behind every visual result, then copy it to your own codebase

The graph queries Kustainer UI generates use standard KQL operators.  Anything you develop locally will run unmodified on a production ADX cluster, Sentinel workspace, or Fabric Eventhouse.


### Security Application (Included Use Case)

Kustainer UI ships with a complete Azure security posture analysis application that demonstrates building on the Kusto platform.  This is both a reference implementation and a practical tool.

**Data Harvester** — Automated collection of identity and infrastructure data from your Azure tenant via Microsoft Graph and ARM APIs using device code authentication.  Harvests users, groups, service principals, role assignments, resources, Conditional Access policies, management groups, credentials, and more.  See the [Data Harvester Guide](docs/user-guide/data-harvester.md) and [Azure App Registration](docs/user-guide/azure-app-registration.md) for setup.

**Security Graph** — Interactive query builder for exploring entity relationships across identity, infrastructure, and security planes.  Select an entity type, add relationship traversals, apply filters, and switch between table and graph views.  See the [Security Graph Guide](docs/user-guide/security-graph.md) and [Investigation Guide](docs/user-guide/investigation.md).

**Reports Dashboard** — Pre-built security reports covering privileged access risks, credential hygiene, policy coverage gaps, and network exposure.  Each report generates KQL queries against harvested data and presents findings with severity ratings and trend tracking.  See the [Reports Guide](docs/user-guide/reports.md).

**Security Log Ingestion** — Ingest diagnostic logs from Azure Storage accounts (Sentinel and Defender export targets) with automatic schema matching for over 60 table types.  See the [Log Ingestion Guide](docs/user-guide/log-ingestion.md).

**Multi-plane Investigation** — One-click deep investigation from any entity.  Resolves the identity behind an event, maps their access across identity, network, and application planes, correlates cross-plane activity, and builds a risk-scored graph.  See the [Investigation Guide](docs/user-guide/investigation.md).

**Detection Rules** — Create and test KQL detection rules with MITRE ATT&CK mapping, import existing Sentinel analytics rules, and validate against live data.  See the [Detections Guide](docs/user-guide/detections.md).


## How It Works

```
┌──────────────────────────────────────────────────────────┐
│  Browser (Alpine.js + D3.js + Monaco Editor)             │
│  ┌──────────┐ ┌─────────────┐ ┌────────┐ ┌───────────┐  │
│  │  Query   │ │  Security   │ │Reports │ │ Harvester │  │
│  │  Editor  │ │   Graph     │ │Dashboard│ │  Control  │  │
│  └────┬─────┘ └──────┬──────┘ └───┬────┘ └─────┬─────┘  │
│       │              │            │             │         │
├───────┴──────────────┴────────────┴─────────────┴────────┤
│  Go (Fiber)  — API + Template Rendering                  │
│  ┌────────────────────────┐  ┌─────────────────────────┐ │
│  │  Kusto REST Client     │  │  Graph + ARM Clients    │ │
│  │  (query / management)  │  │  (device code auth)     │ │
│  └───────────┬────────────┘  └────────────┬────────────┘ │
├──────────────┴────────────────────────────┴──────────────┤
│  Microsoft Kusto Emulator (Kustainer)                    │
│  Full KQL engine: graph-match, graph-shortest-paths,     │
│  materialized views, functions, update policies          │
└──────────────────────────────────────────────────────────┘
```

The application runs as two containers (or two processes locally):

1. **Kustainer** — Microsoft's Kusto Emulator providing the full KQL analytics engine
2. **Kustainer UI** — Go web server (single binary, web assets embedded via `go:embed`)

All state is persisted as JSON files in `~/.kustainer/`.  Database files are stored in `~/.kustainer/data/`.  The UI is a thin layer that translates user actions into KQL queries — the Kusto engine does all the heavy lifting.


## Configuration

Configuration loads in layers: **defaults → config.json → environment variables**.  Environment variables always win — this is the standard pattern for containerised deployment.

| Variable             | Default                 | Description                                                                                                                                                    |
| -------------------- | ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KUSTO_URL`          | `http://localhost:9080` | Kusto engine endpoint.  In docker-compose this is set to `http://kustainer:8080` automatically                                                                |
| `PORT`               | `3000`                  | UI server port                                                                                                                                                 |
| `STATE_DIR`          | `~/.kustainer`          | State persistence directory                                                                                                                                    |
| `KUSTAINER_DATA_DIR` | `{STATE_DIR}/data`      | Path to Kusto engine's persistent storage (for database compaction)                                                                                           |
| `DATA_PATH`          | (same as STATE_DIR)     | Shared data path for external tables                                                                                                                           |
| `ENV`                | `production`            | Environment (`development` enables template reload)                                                                                                            |


## Documentation

| Section | Description |
| ------- | ----------- |
| [Getting Started](docs/getting-started.md) | Prerequisites, all installation methods, first run |
| [User Guide](docs/README.md#user-guide) | One page per application feature |
| [Engineering](docs/README.md#engineering) | Architecture, graph model, plugin system, contributor reference |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to contribute |
| [SECURITY.md](SECURITY.md) | Security model and deployment guidance |
| [CHANGELOG.md](CHANGELOG.md) | Release history |


## Development

```bash
make build        # Build binary (requires Go 1.24+)
make run          # Build and start server
make test         # Run all tests (Go + JS)
make test-go      # Go tests only
make test-js      # KQL query builder tests only (Node 18+)
make vet          # Go vet
make dev          # Hot reload (requires github.com/cosmtrek/air)
```

See the [Development Guide](docs/engineering/development.md) for project structure, conventions, and test coverage.


## Extending

Kustainer UI includes a [plugin architecture](docs/engineering/PLUGIN_ARCHITECTURE.md) for adding support for additional cloud platforms beyond Azure.  Plugins are self-contained zip archives that inject node and edge fragments, KQL schemas, and sample data into the graph model.  A sample AWS IAM plugin is included as a reference.


## Contributing

Contributions are welcome.  The Security Graph JS modules are the most active area of development — each module has a clear responsibility and can be worked on independently.  See the [Architecture docs](docs/engineering/architecture.md) for design context and the [Graph Model](docs/engineering/graph-model.md) for the node/edge taxonomy.

The KQL query builder test suite (`make test-js`) validates all generated queries.  Run it before submitting changes to `query-builder.js` or `data-model.js`.


## License

MIT — see [LICENSE](LICENSE).


## Author

**Laurie Rhodes** — [@LaurieRhodes](https://github.com/LaurieRhodes)
