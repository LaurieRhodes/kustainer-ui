# Development Guide

This document covers building, testing, and contributing to Kustainer UI.


## Prerequisites

- **Go 1.24+** — [install](https://go.dev/dl/)
- **Docker** or **Podman** — for running the Kusto Emulator
- **Node.js 18+** — only needed for running JavaScript tests


## Quick Start

```bash
# Clone
git clone https://github.com/LaurieRhodes/kustainer-ui.git
cd kustainer-ui

# Start the Kusto Emulator (accepts Microsoft's license terms — see https://aka.ms/KustoEmulatorEula)
ACCEPT_EULA=Y docker compose up -d kustainer

# Build and run
make run
# → http://localhost:3000
```


## Building

```bash
# Standard build (output: ./bin/server)
make build

# Build with version tag
go build -ldflags="-s -w -X main.Version=v1.2.3" -o kustainer-ui ./cmd/server

# Cross-compile (web assets are embedded — single binary)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o kustainer-ui ./cmd/server
```

The binary embeds all web templates and static assets via `go:embed` — no external files are needed at runtime.


## Running

**Development mode** reads templates from disk (live reload):

```bash
# Via Makefile
make dev

# Or directly
ENV=development go run ./cmd/server
```

**Production mode** uses embedded assets:

```bash
ENV=production ./kustainer-ui
```


### Configuration

Configuration loads in three layers (last wins):

1. Defaults (`http://localhost:9080`, port `3000`)
2. `config.json` (if present — local dev convenience)
3. Environment variables (container standard)

| Variable | config.json key | Default | Description |
|---|---|---|---|
| `KUSTO_URL` | `kusto_url` | `http://localhost:9080` | Kusto Emulator endpoint |
| `PORT` | `port` | `3000` | HTTP listen port |
| `ENV` | `env` | `production` | `development` for live template reload |
| `STATE_DIR` | `shared_data_path` | `~/.kustainer` | Persistent state directory |


## Testing

```bash
# All Go tests
make test-go
# or: go test ./...

# JavaScript tests (KQL query builder)
make test-js
# or: node --test web/static/js/security-graph/__tests__/query-builder.test.js

# Both
make test

# Go vet
make vet
```

### Test coverage by package

| Package | Coverage | Notes |
|---|---|---|
| `internal/config` | ✅ Good | Config layering, env overrides |
| `internal/harvester` | ✅ Good | Fragments, plugin system, schema catalogue |
| `internal/reports` | ✅ Good | Store CRUD, builtin seeding, persistence |
| `internal/api` | ❌ None | HTTP handlers — needs integration tests |
| `internal/kusto` | ❌ None | Kusto client — requires emulator |
| `internal/connections` | ❌ None | OAuth flows — requires Azure tenant |

Packages that require external services (Kusto emulator, Azure AD) don't have unit tests because they need integration test infrastructure.  Contributions adding testable interfaces with mocks would be valuable.


## Project Layout

```
cmd/server/           Entry point — config, dependency wiring, Fiber setup
internal/
  api/                HTTP handlers and routing (Fiber v2)
    handlers.go         Database, table, and query operations
    harvester_*.go      Harvester control and schema deployment
    connection_*.go     Azure connection lifecycle
    detection_*.go      Detection rule management
    import_*.go         File import and JSON push ingestion
    plugin_*.go         Plugin install/uninstall API
    routes.go           Route registration, Handler struct
  auth/               Azure AD device code flow, token management
  config/             Configuration loading (file → env → defaults)
  connections/        Azure connection store (Sentinel, ADX, EventHouse, etc.)
  detections/         Detection rule store with MITRE ATT&CK mapping
  harvester/          Core harvesting engine
    engine.go           Harvest orchestration, stage execution
    ingest.go           Schema deployment, table/function creation
    arm.go              Azure Resource Manager API client
    fragments.go        Named KQL fragments for UnifiedNodes/UnifiedEdges
    plugin.go           Plugin store, zip install, fragment injection
    schema.go           Schema resolution (user → builtin → plugin)
    catalogue.go        Embedded schema catalogue with container mapping
    schemas/            KQL schema definitions (go:embed)
  history/            Query history store
  importer/           CSV, JSON, Parquet parsers for file import
  kusto/              Kusto HTTP client
    client.go           Core HTTP client for local emulator
    adx_client.go       Azure Data Explorer (remote cluster)
    sentinel_client.go  Log Analytics / Sentinel queries
    datalake_client.go  Security Data Lake (Fabric)
    engine.go           QueryEngine interface
  models/             Shared data types (QueryResponse, Column)
  queries/            Saved query store
  reports/            Report definitions and run tracking
  snippets/           Reusable KQL snippet store
web/
  embed.go            go:embed directive for templates + static
  templates/
    layout/base.html    Page shell, sidebar, CDN deps
    pages/              Full page templates (Alpine.js + HTMX)
    components/         Reusable template fragments
  static/
    js/query/           Query editor modules
    js/security-graph/  Graph engine, visualisation, investigation
    js/monaco/          KQL language support for Monaco editor
docs/
  getting-started.md  Installation and first run
  user-guide/         One page per application feature
  engineering/        Architecture and contributor reference
```


## Architecture Overview

See [architecture.md](architecture.md) for the full system design. Key points for contributors:

- **Backend**: Go + Fiber v2, server-rendered HTML with progressive JS enhancement
- **Frontend**: Alpine.js for state, HTMX for dynamic updates, D3.js for graph visualisation, Monaco for the KQL editor
- **Data**: All data flows through Kusto (local emulator or remote ADX) — there is no separate database
- **State**: JSON files in `~/.kustainer/` for connections, queries, detections, reports, plugins
- **Assets**: Embedded in binary via `go:embed` — development mode reads from disk for live reload


## Coding Conventions

**Go:**
- Standard `gofmt` formatting
- Error wrapping with `fmt.Errorf("context: %w", err)`
- Exported types and functions should have godoc comments
- Handler methods on `*Handler` struct, grouped by domain into separate files
- Use `log.Printf` for operational logging, never `fmt.Printf`

**JavaScript:**
- Vanilla JS with ES module patterns (no build step, no bundler)
- Alpine.js for reactive UI state within templates
- D3.js for graph/chart rendering
- Use `debug.log()` for development logging (gated by `localStorage.debug === 'true'`)
- Direct `console.log` calls should not be committed — use `debug.log` instead

**Templates:**
- Tailwind CSS utility classes (loaded from CDN)
- Alpine.js `x-data`, `x-show`, `@click` for interactivity
- HTMX `hx-get`, `hx-post` for server-driven updates


## Pull Request Process

1. Fork and create a feature branch
2. Ensure `go vet ./...` passes with no warnings
3. Ensure `go test ./...` passes
4. Ensure `go build ./...` succeeds
5. Keep commits focused — one logical change per commit
6. Update documentation if behaviour changes
