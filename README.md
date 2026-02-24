# Kustainer UI

**Self-hosted Azure security posture analysis. Harvest your Entra ID and Azure infrastructure, map identity relationships, analyse attack paths, and surface misconfigurations — all running locally on your own hardware.**

[![CI](https://github.com/LaurieRhodes/kustainer-ui/actions/workflows/ci.yml/badge.svg)](https://github.com/LaurieRhodes/kustainer-ui/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/LaurieRhodes/kustainer-ui)](https://github.com/LaurieRhodes/kustainer-ui/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

<!-- Screenshot: Security Graph showing identity-to-resource blast radius -->
<!-- ![Security Graph](docs/images/security-graph.png) -->

## Why Kustainer UI?

Most Azure security tools are SaaS products that require sending your identity and access data to a third party. Kustainer UI runs entirely on your machine using Microsoft's official [Kusto Emulator](https://learn.microsoft.com/azure/data-explorer/kusto-emulator-overview) as its analytics engine. Your data never leaves your network.

> **Licensing:** Kustainer UI is MIT-licensed open source.  The Kusto Emulator it depends on is a separate Microsoft product distributed under [its own license terms](https://aka.ms/KustoEmulatorEula).  You must read and accept Microsoft's terms independently before using the emulator.

**What it does:**

- **Harvests** users, groups, service principals, role assignments, resources, credentials, Conditional Access policies, and management groups from your Azure tenant via Microsoft Graph and ARM APIs
- **Maps relationships** across identity, infrastructure, and security planes in an interactive graph
- **Analyses attack paths** — blast radius from any identity, shortest paths between entities, RBAC scope expansion chains
- **Surfaces findings** — pre-built security reports with severity ratings and trend tracking for privileged access risks, credential hygiene issues, policy gaps, and network exposure
- **Ingests security logs** from Azure Storage (Sentinel/Defender diagnostic exports) with automatic schema detection for 60+ log types

## Quick Start

### Docker Compose (recommended)

Runs both the Kusto engine and UI with one command. Requires [Docker](https://docs.docker.com/get-docker/) or [Podman](https://podman.io/).

Kustainer UI uses Microsoft's [Kusto Emulator](https://learn.microsoft.com/azure/data-explorer/kusto-emulator-overview) as its analytics engine.  The emulator is distributed under [Microsoft's own license terms](https://aka.ms/KustoEmulatorEula) — read and accept them before proceeding.  The `ACCEPT_EULA=Y` environment variable confirms your acceptance; the emulator will not start without it.

```bash
git clone https://github.com/LaurieRhodes/kustainer-ui.git
cd kustainer-ui
ACCEPT_EULA=Y docker compose up
```

Open [http://localhost:3000](http://localhost:3000) once both containers are healthy.

To use different ports (e.g. if 9080 or 3000 are already in use):

```bash
KUSTO_HOST_PORT=19080 UI_HOST_PORT=4000 ACCEPT_EULA=Y docker compose up
```

### Standalone UI with existing Kustainer

If you already have Microsoft's Kusto Emulator running (or any compatible Kusto endpoint), you can run just the UI container.  The Kusto Emulator's [license terms](https://aka.ms/KustoEmulatorEula) still apply.

> **Note:** No pre-built container image is published yet.  Build locally with `docker build -t kustainer-ui .` and substitute `kustainer-ui:latest` in the commands below, or use `docker compose up` from the [Docker Compose](#docker-compose-recommended) section.

Point `KUSTO_URL` at your existing instance:

```bash
# If kustainer is running on the host at port 9080
docker run -d --name kustainer-ui \
  -p 3000:3000 \
  -e KUSTO_URL=http://host.docker.internal:9080 \
  -v ~/.kustainer:/data/state \
  ghcr.io/laurierhodes/kustainer-ui:latest
```

On Linux, `host.docker.internal` may not resolve. Use `--add-host` or the host IP:

```bash
docker run -d --name kustainer-ui \
  -p 3000:3000 \
  -e KUSTO_URL=http://172.17.0.1:9080 \
  -v ~/.kustainer:/data/state \
  ghcr.io/laurierhodes/kustainer-ui:latest
```

Replace `9080` with whatever port your Kusto Emulator is listening on. The UI will connect on startup and show the engine status on the home dashboard.

To also share the persistent volume for database compaction (recommended):

```bash
docker run -d --name kustainer-ui \
  -p 3000:3000 \
  -e KUSTO_URL=http://host.docker.internal:9080 \
  -e KUSTAINER_DATA_DIR=/data/state/data \
  -v ~/.kustainer:/data/state \
  ghcr.io/laurierhodes/kustainer-ui:latest
```

### Download a release

Grab a pre-built binary from [Releases](https://github.com/LaurieRhodes/kustainer-ui/releases). Each archive is self-contained.

**Linux / macOS:**
```bash
tar xzf kustainer-ui-v*.tar.gz
cd kustainer-ui-v*/
./setup-kustainer.sh          # Prompts to accept Microsoft's license terms, then sets up the emulator
./kustainer-ui                # Start the UI → http://localhost:3000
```

**Windows (requires WSL2 or Docker Desktop for the Kusto Emulator):**

Read and accept [Microsoft's license terms](https://aka.ms/KustoEmulatorEula) before starting the emulator.

```powershell
# Start the Kusto Emulator in Docker Desktop
docker run -e ACCEPT_EULA=Y -m 4G -d -p 9080:8080 -t mcr.microsoft.com/azuredataexplorer/kustainer-linux:latest

# Extract and run the UI
Expand-Archive kustainer-ui-v*.zip
cd kustainer-ui-v*\
.\kustainer-ui.exe            # Start the UI → http://localhost:3000
```

### Build from source

```bash
git clone https://github.com/LaurieRhodes/kustainer-ui.git
cd kustainer-ui
make build                    # Requires Go 1.24+
./setup-kustainer.sh          # Prompts to accept Microsoft's license terms, then sets up the emulator
make run                      # → http://localhost:3000
```

## Features

### Security Graph

Interactive query builder for exploring entity relationships across your Azure environment. Select an entity type, add relationship traversals (THAT clauses), apply filters, and visualise the results as a graph or table.

<!-- ![Security Graph — Query Builder](docs/images/query-builder.png) -->

- **FIND → THAT → THAT** clause chaining builds multi-hop queries without writing KQL
- **Unified edge model** covering identity membership, RBAC assignments, resource ownership, credential bindings, and security events
- **Dynamic type discovery** — new ARM resource types appear automatically after harvest
- **Column picker** with filterable values and multi-select operators

### Graph Visualisation & Attack Path Analysis

Switch to graph mode to visualise identity-to-resource relationships using the Kusto engine's native `graph-match` and `graph-shortest-paths` operators.

<!-- ![Blast Radius Analysis](docs/images/blast-radius.png) -->

- **Blast radius** — map everything an identity can reach through RBAC, group membership, and application consent
- **Shortest paths** — find the minimal path between any two entities
- **All paths** — enumerate every path between entities
- **Temporal overlay** — layer Defender/Sentinel security events onto the graph to correlate access with activity

### Investigation Mode

One-click deep investigation from any entity. Automatically resolves the identity behind an event, maps their access, correlates across planes, and builds a risk-scored graph.

<!-- ![Investigation Mode](docs/images/investigation.png) -->

- **Identity plane** — group memberships, directory roles, application consents
- **Network plane** — IP geolocation, related hosts, concurrent sessions
- **Application plane** — service principal permissions, credential exposure, owner chains
- **Cross-plane pivoting** — jump from an IP address to the identity behind it, then to everything they can access

### Reports Dashboard

Pre-built security insight reports with severity indicators, finding counts, and trend tracking. Expand any report inline to see full results, then pivot to the Security Graph for investigation.

<!-- ![Reports Dashboard](docs/images/reports.png) -->

| Report | Category | Severity |
|--------|----------|----------|
| Uncontrolled Admin Access | Privileged Access | Critical |
| Ownership Kill Chains | Privileged Access | High |
| No Enforced Controls | Policy Coverage | High |
| Report-Only Policies | Policy Coverage | Medium |
| Credential Hygiene | Identity Hygiene | Medium |
| Exposed Endpoints | Network Exposure | High |

### Azure / Entra ID Harvester

Automated collection of identity and infrastructure data via device code authentication.

| Data Source | Records |
|-------------|---------|
| Entra ID Users | All user objects with properties |
| Security Groups | Groups + full membership chains |
| Service Principals | Enterprise apps + app registrations |
| App Role Assignments | API permission grants (resolved to names) |
| Role Assignments | Azure RBAC across all subscriptions |
| Role Definitions | Built-in + custom role definitions |
| Conditional Access | All CA policies with conditions/grants |
| Credentials | Key + certificate expiry for all identities |
| OAuth2 Grants | Delegated permission consents |
| Directory Roles | Entra built-in admin role memberships |
| Application Owners | Ownership chains for all app registrations |
| Management Groups | Full management group hierarchy |
| Subscription Resources | All ARM resources across subscriptions |
| Resource Groups | All resource groups with locations |

### Security Log Ingestion

Ingest diagnostic logs from Azure Storage accounts (Sentinel/Defender export targets) with automatic schema matching for 60+ table types including `SigninLogs`, `AuditLogs`, `AADServicePrincipalSignInLogs`, `DeviceEvents`, `CloudAppEvents`, and all Advanced Hunting tables.

### KQL Query Editor

Full-featured Kusto Query Language editor for ad-hoc analysis.

- **Monaco Editor** with KQL syntax highlighting and IntelliSense
- **Database tree** with expandable tables, columns, and functions
- **Sortable, resizable results** with datetime-aware column sorting
- **Query history, saved queries, and snippets**
- **Multiple result views** — table, stats, and visual

## Architecture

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
2. **Kustainer UI** — Go web server (single binary, web assets embedded via go:embed)

All state is persisted as JSON files in `~/.kustainer/`. Database files are stored in `~/.kustainer/data/`.

## Configuration

Configuration loads in layers: **defaults → config.json → environment variables**. Environment variables always win — this is the standard pattern for containerised deployment.

| Variable | Default | Description |
|----------|---------|-------------|
| `KUSTO_URL` | `http://localhost:9080` | Kusto engine endpoint. In docker-compose this is set to `http://kustainer:8080` automatically. For standalone docker, use `http://host.docker.internal:<port>` |
| `PORT` | `3000` | UI server port |
| `STATE_DIR` | `~/.kustainer` | State persistence directory |
| `KUSTAINER_DATA_DIR` | `{STATE_DIR}/data` | Path to Kusto engine's persistent storage (for database compaction). Only needed when the UI container shares a volume with the engine |
| `DATA_PATH` | (same as STATE_DIR) | Shared data path for external tables |
| `ENV` | `production` | Environment (development enables template reload) |

```bash
cp config.json.example config.json    # For local development
```

## Development

```bash
make build        # Build binary
make run          # Build and start server
make dev          # Hot reload (requires github.com/cosmtrek/air)
make test         # Run all tests (Go + JS)
make test-go      # Go tests only
make test-js      # KQL query builder tests only (Node 18+)
make vet          # Go vet
```

### Project Structure

```
kustainer-ui/
├── cmd/server/                     # Entry point, version injection
├── internal/
│   ├── api/                        # HTTP handlers and routes
│   ├── auth/                       # Encrypted credential vault
│   ├── config/                     # Layered configuration
│   ├── connections/                # Azure connection lifecycle
│   ├── harvester/                  # Graph + ARM data collection
│   │   └── schemas/                # 66 embedded KQL schema definitions
│   ├── reports/                    # Security findings store
│   └── kusto/                      # Kustainer REST client
├── web/
│   ├── static/js/security-graph/   # 8 modular JS components
│   │   ├── data-model.js           # Taxonomy, columns, edge registry
│   │   ├── query-builder.js        # KQL generation engine
│   │   ├── picker-and-clauses.js   # FIND/THAT clause lifecycle
│   │   ├── results-display.js      # Table rendering, detail panel
│   │   ├── graph-engine.js         # Graph queries (graph-match)
│   │   ├── graph-visualisation.js  # D3 rendering and interaction
│   │   ├── persistence.js          # Save/load, tabs, CSV export
│   │   └── investigation.js        # Multi-plane IR workflow
│   └── templates/                  # Go HTML templates
├── Dockerfile                      # Multi-stage build
├── docker-compose.yml              # Full-stack deployment
├── Makefile                        # Build, test, run commands
└── setup-kustainer.sh              # Kusto Emulator container setup
```

### Test Coverage

| Suite | Tests | Scope |
|-------|------:|-------|
| `internal/config` | 5 | Configuration layering and env var overrides |
| `internal/reports` | 10 | Report store CRUD, seeding, trend tracking |
| `internal/harvester` | 15 | Embedded schema loading, matching, plugin system, fragment injection |
| `web/.../query-builder.test.js` | 30 | KQL generation for all query patterns |

## Contributing

Contributions are welcome. The Security Graph JS modules are the most active area of development — each module has a clear responsibility and can be worked on independently. See the [Architecture docs](docs/) for design context.

The KQL query builder test suite (`make test-js`) validates all generated queries. Run it before submitting changes to `query-builder.js` or `data-model.js`.

## License

MIT — see [LICENSE](LICENSE).

## Author

**Laurie Rhodes** — [@LaurieRhodes](https://github.com/LaurieRhodes)
