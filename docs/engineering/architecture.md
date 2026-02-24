# Architecture

Kustainer UI is a self-hosted security posture analysis platform.  It runs as a single Go binary alongside Microsoft's Kusto Emulator, providing a web interface for harvesting Azure/Entra ID data, querying it with KQL, visualising security relationships as a graph, and surfacing findings through reports and detections.


## System Overview

```
┌─────────────────────────────────────────────────────────┐
│                      Browser                            │
│   Alpine.js state  ·  HTMX updates  ·  D3 graph viz    │
│   Monaco KQL editor  ·  Chart.js dashboards             │
└──────────────────────────┬──────────────────────────────┘
                           │ HTTP
┌──────────────────────────▼──────────────────────────────┐
│                  Kustainer UI (Go)                       │
│                                                         │
│   cmd/server          Fiber v2 HTTP server              │
│   internal/api        Handlers + routing                │
│   internal/harvester  Azure ARM/Graph harvest engine    │
│   internal/auth       Device code OAuth2                │
│   internal/kusto      Kusto HTTP client (local + remote)│
│   internal/connections Connection store + token mgmt    │
│   web/                Embedded templates + static JS    │
└────────────┬───────────────────────────┬────────────────┘
             │ HTTP :9080                │ HTTPS (optional)
┌────────────▼──────────┐   ┌───────────▼────────────────┐
│   Kusto Emulator      │   │   Remote Azure Services    │
│   (local Docker)      │   │   ADX · Sentinel · Graph   │
│                       │   │   Resource Graph · DataLake │
│   All data stored     │   │   Defender XDR             │
│   here as KQL tables  │   │                            │
└───────────────────────┘   └────────────────────────────┘
```


## Data Flow

### Harvesting

The harvester (`internal/harvester/engine.go`) collects Azure tenant data through a staged pipeline:

1. **Authentication** — Device code flow against Azure AD (`internal/auth/`)
2. **Stage execution** — Sequential API calls to Microsoft Graph and ARM (`engine.go`, `arm.go`)
3. **Schema deployment** — Creates tables + update policies in Kusto (`ingest.go`)
4. **Data ingestion** — Records pushed into Raw tables via `.set-or-append`
5. **Update policies** — Kusto automatically expands Raw → Final tables
6. **Graph functions** — `UnifiedNodes()` and `UnifiedEdges()` assemble all entities and relationships into a universal graph schema

Stages include: Users, Groups, Service Principals, Applications, Credentials, Role Assignments, Directory Roles, Subscriptions, Resources, Conditional Access Policies, Management Groups, Network topology, ASIM authentication logs.

### Graph Model

The security graph is built entirely in KQL.  Two stored functions define the contract:

- **`UnifiedNodes()`** returns `(id, tier, plane, object_type, label, source_table, properties)` — every entity from every platform
- **`UnifiedEdges()`** returns `(source, target, relationship, plane, weight, temporal, attack_phase, controls, evidence)` — every relationship

These functions are assembled from named fragments (`internal/harvester/fragments.go`), each representing one union arm.  Plugins contribute additional fragments via the `buildUnifiedNodesKQL(extraFragments...)` variadic parameter.

The frontend graph engine (`web/static/js/security-graph/`) queries these functions using Kusto's `make-graph` and `graph-match` operators, then renders with D3.js force-directed layout.

### Query Execution

All queries flow through `internal/kusto/`:

- **Local**: Direct HTTP to the Kusto Emulator at `http://localhost:9080`
- **Remote**: Authenticated requests to ADX, Sentinel, Data Lake, EventHouse, Resource Graph, or Defender XDR via `internal/connections/`

The `QueryEngine` interface (`internal/kusto/engine.go`) abstracts the difference — handlers call `ExecuteQuery` or `ExecuteManagement` without knowing the backend.


## State Management

Persistent state lives in `~/.kustainer/` (configurable via `STATE_DIR`):

```
~/.kustainer/
  connections.json        Azure service connections + encrypted tokens
  harvest_configs.json    Harvest configuration (tenant, stages, schedule)
  harvest_runs.json       Harvest execution history and status
  history.json            Query execution history
  queries.json            Saved KQL queries
  detections.json         Detection rules
  snippets.json           Reusable KQL snippets
  reports.json            Report definitions and run stats
  plugins/            Installed plugin directories
    aws-iam/
      manifest.json
      schemas/
      nodes/
      edges/
```

All stores use the same pattern: a JSON file loaded at startup, mutated in memory, written back on change.  There is no external database — Kusto is the only data engine.


## Frontend Architecture

The frontend is server-rendered HTML with progressive enhancement:

- **Fiber + Go templates** render the initial page (layout + page content)
- **Alpine.js** manages reactive state within each page (e.g., tab selection, form state, list filtering)
- **HTMX** handles server-driven updates (e.g., loading import forms, refreshing table lists)
- **D3.js** renders the security graph, force-directed layout, and attack path visualisation
- **Chart.js** renders report dashboards and time-series charts
- **Monaco Editor** provides the KQL editing experience with custom syntax highlighting and IntelliSense

There is no build step, no bundler, and no SPA framework.  JavaScript files are plain ES modules loaded via `<script>` tags.  In production, all assets are embedded in the binary via `go:embed`.

### CDN Dependencies

The following libraries are loaded from CDNs at runtime:

| Library | Version | CDN | Purpose |
|---|---|---|---|
| Tailwind CSS | latest | cdn.tailwindcss.com | Utility-first CSS |
| Alpine.js | 3.13.3 | jsdelivr | Reactive UI state |
| HTMX | 1.9.10 | unpkg | Server-driven updates |
| D3.js | 7.9.0 | jsdelivr | Graph visualisation |
| Chart.js | 4.4.0 | jsdelivr | Dashboards and charts |
| Monaco Editor | 0.45.0 | cdnjs | KQL code editor |

This means the UI requires internet access on first load.  The Kusto Emulator and all data processing work fully offline.


## Plugin Architecture

Plugins extend the graph with additional cloud platforms.  See [PLUGIN_ARCHITECTURE.md](PLUGIN_ARCHITECTURE.md) for the full design.

A plugin is a zip file containing:
- `manifest.json` — identity, platform, version
- `schemas/` — KQL table definitions (.kql files)
- `nodes/` — UnifiedNodes() union arm fragments
- `edges/` — UnifiedEdges() union arm fragments
- `ui/` — Entity type metadata for the frontend

Installed plugins contribute their fragments to `UnifiedNodes()` and `UnifiedEdges()` at schema deployment time, and their tables appear in the schema browser.  Data arrives via file import, blob ingestion, or the generic JSON push API (`POST /api/ingest/:database/:table`).


## Package Dependency Graph

```
cmd/server
  └─ internal/api
       ├─ internal/harvester
       │    ├─ internal/connections
       │    │    ├─ internal/auth
       │    │    └─ internal/kusto
       │    ├─ internal/kusto
       │    └─ internal/models
       ├─ internal/connections
       ├─ internal/kusto
       ├─ internal/importer
       ├─ internal/detections
       │    └─ internal/kusto
       ├─ internal/history
       ├─ internal/queries
       ├─ internal/reports
       ├─ internal/snippets
       ├─ internal/config
       └─ internal/models
  └─ web (go:embed)
```

The dependency flow is strictly downward — `internal/kusto` and `internal/models` are leaf packages with no internal dependencies.  `internal/api` is the only package that imports broadly.
