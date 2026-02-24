# Investigation Engine

The investigation engine provides one-click security analysis workflows that progressively expand the security graph around a selected entity.  It operates across three security planes: identity, network, and application.


## Overview

When a user clicks "Investigate" on any entity in the security graph, the engine:

1. Determines the entity type and selects the appropriate investigation plane
2. Executes a series of KQL queries to expand relationships around the entity
3. Renders a focused graph with colour-coded planes and weighted edges
4. Provides contextual actions for cross-plane pivoting


## Security Planes

### Identity Plane

Starts from a User, Service Principal, or Group and expands:

- Group memberships (direct and transitive)
- RBAC role assignments and directory role assignments
- Application ownership and API consent grants
- Credential status (expired vs active)
- Authentication events (ASIM logs — geo-anomalies, failed logins, off-hours access)

### Network Plane

Starts from a Resource, Subnet, or VM and expands:

- Resource hierarchy (management group → subscription → resource group → resource)
- Network topology (VNet → subnet → NIC → VM)
- NSG rules and exposure analysis
- Public IP associations and exposed endpoints
- Managed identity links back to the identity plane

### Application Plane

Starts from an Application or Service Principal and expands:

- App registrations and associated service principals
- API permissions (delegated and application)
- OAuth2 grants and consent history
- Credential lifecycle (certificates, secrets, expiry)
- Users and groups with access to the application


## Cross-Plane Pivoting

The investigation panel offers pivot actions when relationships cross plane boundaries:

- **Identity → Network**: "Show resources this identity can access" (via RBAC role assignments)
- **Network → Identity**: "Show identities with access to this resource" (via RBAC + managed identity)
- **Identity → Application**: "Show apps this identity consents to" (via app role assignments)
- **Application → Identity**: "Show who owns this application" (via ownership edges)


## Risk Scoring

Each investigated entity receives a contextual risk score based on:

- **Edge weight accumulation** — paths through high-weight edges (Owner, Global Admin) score higher
- **Credential exposure** — active credentials with no rotation increase risk
- **Authentication anomalies** — geo-impossible travel, brute force patterns, off-hours access
- **Blast radius** — number of reachable resources from the entity


## Implementation

The investigation engine is implemented in `web/static/js/security-graph/investigation.js` (~1,930 lines).  It uses the graph engine (`graph-engine.js`) for KQL generation and D3 force-directed layout (`graph-visualisation.js`) for rendering.

Backend support comes from the `UnifiedNodes()` / `UnifiedEdges()` functions.  Hunting queries (parameterised KQL templates bound to entity types) are defined client-side — built-in queries ship in the Settings page JavaScript, and custom queries are stored in the browser's localStorage.


## Hunting Queries

The Settings page exposes a hunting query registry — parameterised KQL templates that bind to entity types.  When investigating a User, for example, the engine can run "Sign-in activity for user", "Role assignments for user", or any custom query registered for the `User` entity type.

Queries are stored in `~/.kustainer/queries.json` and can be built-in or user-defined.
