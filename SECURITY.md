# Security Policy

Kustainer UI is a security analysis tool that handles sensitive Azure tenant data.  We take security seriously.


## Reporting Vulnerabilities

If you discover a security vulnerability, please report it responsibly:

1. **Do not** open a public GitHub issue
2. Email the maintainer directly at the address listed in the repository
3. Include a description of the vulnerability, steps to reproduce, and potential impact
4. Allow reasonable time for a fix before public disclosure


## Scope

Kustainer UI runs locally and handles:

- **Azure AD tokens** — OAuth2 access and refresh tokens for Azure service connections, encrypted at rest in `~/.kustainer/connections.json`
- **Tenant data** — Entra ID users, groups, service principals, role assignments, and Azure resource inventory stored in the local Kusto Emulator
- **Authentication logs** — ASIM-formatted sign-in events that may contain IP addresses, user agents, and location data

The application is designed to run on a trusted workstation or within a private network.  It does not implement authentication for the web interface itself — anyone who can reach port 3000 can access the UI and all harvested data.


## Trust Model

### Local Kusto Emulator

The emulator runs as a Docker container with no authentication.  Data is stored in `~/.kustainer/data/` on the host filesystem.  Protect this directory appropriately.

### Azure Connections

Connections use device code flow with well-known Microsoft public client IDs.  Tokens are encrypted with AES before writing to disk.  The encryption key is derived from the state directory path — this provides protection against casual file access but is not a substitute for filesystem-level encryption on sensitive machines.

### Plugins

Plugins (Phase 1–3) contribute KQL strings — table schemas, node/edge fragments, and stored functions.  These are deployed into the Kusto Emulator and cannot access the host filesystem or network.  Phase 4 (future: subprocess harvesters) would execute plugin binaries — this introduces a fundamentally different trust model and will require additional security controls before implementation.


## Recommended Deployment

- Run on a trusted workstation or within a private network
- Do not expose port 3000 to the public internet without adding an authentication proxy
- Use filesystem encryption for `~/.kustainer/` on shared machines
- Review plugin contents before installation (inspect the zip — schemas and fragments are plain KQL text)


## Dependencies

External JavaScript libraries are loaded from CDNs (Tailwind, Alpine.js, HTMX, D3, Chart.js, Monaco).  If operating in an air-gapped environment, these would need to be vendored locally.
