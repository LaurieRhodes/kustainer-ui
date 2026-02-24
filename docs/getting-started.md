# Getting Started

This guide walks through installing Kustainer UI, starting the application, and verifying that everything is working.


## Prerequisites

Kustainer UI runs as a web server alongside Microsoft's Kusto Emulator.  You need one of the following container runtimes to run the emulator:

- [Docker](https://docs.docker.com/get-docker/) (recommended) or [Podman](https://podman.io/)

The Kusto Emulator requires at least **4 GB of RAM** allocated to the container.

**Hardware requirements:**

| Component | Minimum | Recommended |
|-----------|---------|-------------|
| RAM | 4 GB (for the emulator alone) | 8 GB total system |
| Disk | 500 MB for images + database storage | 2 GB+ for larger datasets |
| CPU | 2 cores | 4 cores |

**Network:** The UI loads frontend libraries (Tailwind CSS, Alpine.js, D3, Monaco Editor) from CDNs on first page load. All data processing and KQL execution happen locally — your security data never leaves your machine.

**Platform support:**

The Kusto Emulator runs on **Linux** containers.  On Windows, this means Docker Desktop with WSL2 or a Linux VM.  On macOS, Docker Desktop handles this automatically.  On Linux, Docker or Podman works natively.


## Installation

Choose one of three methods.

### Option 1: Docker Compose (recommended)

This runs both the Kusto Emulator and Kustainer UI with a single command.

**Before starting**, read and accept [Microsoft's license terms for the Kusto Emulator](https://aka.ms/KustoEmulatorEula).  The `ACCEPT_EULA=Y` environment variable confirms your acceptance — the Kusto Emulator will not start without it.

```bash
git clone https://github.com/LaurieRhodes/kustainer-ui.git
cd kustainer-ui
ACCEPT_EULA=Y docker compose up
```

Docker Compose will pull both images, start the Kusto Emulator, wait for it to become healthy, and then start the UI.  This typically takes 30–60 seconds on first run.

Open [http://localhost:3000](http://localhost:3000) once both containers report as healthy.

**Customising ports and data location:**

| Variable | Default | Description |
|----------|---------|-------------|
| `KUSTO_HOST_PORT` | `9080` | Host port for the Kusto Emulator |
| `UI_HOST_PORT` | `3000` | Host port for the UI |
| `KUSTAINER_DATA` | `~/.kustainer` | Directory for persistent data |

Example with custom settings:

```bash
ACCEPT_EULA=Y KUSTAINER_DATA=/opt/kustainer UI_HOST_PORT=8080 docker compose up -d
```


### Option 2: Download a release

Pre-built binaries are available from [GitHub Releases](https://github.com/LaurieRhodes/kustainer-ui/releases).  Each archive is self-contained — the web assets are embedded in the binary.

**Linux / macOS:**

```bash
tar xzf kustainer-ui-v*.tar.gz
cd kustainer-ui-v*/
./setup-kustainer.sh          # Sets up the Kusto Emulator container
./kustainer-ui                # Start the UI → http://localhost:3000
```

The setup script auto-detects Docker or Podman, creates the shared data directory at `~/.kustainer/`, pulls the Kusto Emulator image, starts the container with volume mounts, and verifies the API is responding.

**Windows:**

Windows requires WSL2 or Docker Desktop for the Kusto Emulator.  Before starting, read and accept [Microsoft's license terms](https://aka.ms/KustoEmulatorEula).

```powershell
# Start the Kusto Emulator in Docker Desktop
docker run -e ACCEPT_EULA=Y -m 4G -d -p 9080:8080 -t mcr.microsoft.com/azuredataexplorer/kustainer-linux:latest

# Extract and run the UI
Expand-Archive kustainer-ui-v*.zip
cd kustainer-ui-v*\
.\kustainer-ui.exe            # Start the UI → http://localhost:3000
```


### Option 3: Build from source

Requires Go 1.23 or later and Docker/Podman for the Kusto Emulator.

```bash
git clone https://github.com/LaurieRhodes/kustainer-ui.git
cd kustainer-ui
make build                    # Compiles the binary to bin/server
./setup-kustainer.sh          # Starts the Kusto Emulator container
make run                      # Builds and starts the UI → http://localhost:3000
```

For development with hot reload:

```bash
make dev                      # Requires: go install github.com/cosmtrek/air@latest
```


## Configuration

Configuration loads in three layers: **defaults → config.json → environment variables**.  Environment variables always take precedence — this is the standard pattern for containerised deployment.

| Variable | Config key | Default | Description |
|----------|-----------|---------|-------------|
| `KUSTO_URL` | `kusto_url` | `http://localhost:9080` | URL of the Kusto Emulator |
| `PORT` | `port` | `3000` | Port for the UI web server |
| `STATE_DIR` | — | `~/.kustainer` | Directory for persistent state (connections, queries, reports) |
| `DATA_PATH` | `shared_data_path` | *(same as STATE_DIR)* | Shared data path for external tables |
| `ENV` | `env` | `production` | Set to `development` to enable template reloading |

For local development, copy the example config:

```bash
cp config.json.example config.json
```

Edit `config.json` if your Kusto Emulator runs on a different host or port.


## Verifying the installation

Once both services are running, confirm that everything is working:

**1. Check the UI is running**

Open [http://localhost:3000](http://localhost:3000) in your browser.  You should see the Kustainer UI home page with the "Welcome to Kustainer UI" heading, links to Databases and Query, and a Getting Started checklist.

<!-- ![Home page](images/home.png) -->

**2. Check the Kusto Emulator is responding**

From the command line:

```bash
curl -s http://localhost:9080/v1/rest/mgmt \
  -H "Content-Type: application/json" \
  -d '{"csl": ".show databases"}' | head -c 200
```

You should see a JSON response containing a `Tables` array.  If the emulator is still starting, wait 15–30 seconds and try again.

Alternatively, use the health endpoint built into the UI:

```bash
curl -s http://localhost:3000/api/health
```

**3. Create your first database**

Navigate to the **Databases** page from the sidebar.  Click **Create Database**, enter a name (e.g., `AzureInventory`), and confirm.  The database will appear in the list and will be available from the Query page and as a harvesting target.

**4. Run a test query**

Navigate to the **Query** page.  Select your new database from the database tree on the left, then enter a management command to verify connectivity:

```kql
.show database
```

Click **Run** (or press Ctrl+Shift+Enter).  You should see the database metadata in the results panel.


## Persistent data

All state is stored in `~/.kustainer/` by default (override with `STATE_DIR` or `KUSTAINER_DATA`):

```
~/.kustainer/
├── data/          # Kusto Emulator database files (mounted into the container)
├── external/      # External data sources for ingestion
├── config/        # Setup metadata
├── connections/   # Encrypted connection tokens
├── queries/       # Saved queries
├── snippets/      # KQL code snippets
├── reports/       # Report results and trend data
└── detections/    # Detection rules
```

> **Important:** Do not modify files in `data/` while the Kusto Emulator is running.  The emulator manages these files directly.

To start fresh, stop both services and delete `~/.kustainer/`.


## Next steps

With the application running and a database created, typical next steps are:

- **[Data Harvester](user-guide/data-harvester.md)** — Connect to your Azure tenant and harvest identity and infrastructure data
- **[Security Graph](user-guide/security-graph.md)** — Explore entity relationships and analyse attack paths
- **[Data Sources](user-guide/data-sources.md)** — Connect to live Azure services (ADX, Sentinel, Data Lake, and others)
- **[Query Editor](user-guide/query-editor.md)** — Run ad-hoc KQL queries against your data
- **[Log Ingestion](user-guide/log-ingestion.md)** — Import security logs from Azure Storage


## Troubleshooting

**The Kusto Emulator container exits immediately**

Check that you have set `ACCEPT_EULA=Y` and that the container has at least 4 GB of memory.  View logs with `docker logs kustainer`.

**The UI cannot connect to the Kusto Emulator**

Verify the emulator is healthy: `docker ps` should show the container with `(healthy)` status.  If using Docker Compose, the UI waits for the emulator's health check before starting.  If running separately, ensure `KUSTO_URL` (default `http://localhost:9080`) matches the emulator's published port.

**Port conflicts**

If port 3000 or 9080 is already in use, set `UI_HOST_PORT` or `KUSTO_HOST_PORT` environment variables (Docker Compose), or adjust `PORT` and `KUSTO_URL` for standalone use.

**Podman on SELinux systems**

The setup script automatically adds `:Z` volume mount flags for Podman.  If you see permission errors, verify that SELinux is not blocking container access to `~/.kustainer/`.

**Container runtime not found**

The setup script and Docker Compose both require Docker or Podman.  Install one before proceeding.
