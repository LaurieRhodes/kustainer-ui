# Graph Model

The security graph is built entirely in KQL.  Two stored functions — `UnifiedNodes()` and `UnifiedEdges()` — define the universal contract that the visualisation, query builder, and analysis engine operate against.


## Schema

### UnifiedNodes()

Every entity in the graph is a row in `UnifiedNodes()`:

| Column | Type | Description |
|---|---|---|
| `id` | string | Globally unique identifier (Azure object ID, ARN, etc.) |
| `tier` | string | Complexity tier: `T1` (raw entity), `T2` (synthetic/composite) |
| `plane` | string | Security plane: `identity`, `network`, `application`, `data` |
| `object_type` | string | Entity type: `User`, `Group`, `ServicePrincipal`, `Resource`, etc. |
| `label` | string | Human-readable display name |
| `source_table` | string | Kusto table this entity came from |
| `properties` | dynamic | Type-specific attributes (bag) |

### UnifiedEdges()

Every relationship is a row in `UnifiedEdges()`:

| Column | Type | Description |
|---|---|---|
| `source` | string | Source node ID |
| `target` | string | Target node ID |
| `relationship` | string | Verb: `member_of`, `assigned_role`, `owns`, `authenticates_to`, etc. |
| `plane` | string | Security plane of this relationship |
| `weight` | real | Edge weight 0.0–1.0 (attack path significance) |
| `temporal` | dynamic | Time metadata for event-based edges (ASIM auth logs) |
| `attack_phase` | string | MITRE ATT&CK phase: `privilege_escalation`, `persistence`, etc. |
| `controls` | dynamic | Mitigating controls (Conditional Access policies, MFA, etc.) |
| `evidence` | dynamic | Supporting data for the relationship |


## Relationship Vocabulary

| Relationship | Weight Range | Meaning |
|---|---|---|
| `member_of` | 0.5 | Group/role membership |
| `assigned_role` | 0.3–1.0 | RBAC or directory role assignment (weight scales with access level) |
| `owns` | 0.8 | Application or resource ownership |
| `authenticates_to` | 0.0–0.5 | Credential link (0.0 if expired) |
| `consents_to` | 0.5 | App role assignment (API permission) |
| `delegates_to` | 0.6 | OAuth2 permission grant |
| `scope_contains` | 0.0 | Hierarchy: management group → subscription → resource group → resource |
| `uses_identity` | 0.6 | Managed identity assignment |
| `has_access_to` | 0.3–1.0 | Network access (computed from NSG/firewall rules) |
| `assumes_role` | 0.8 | Cross-account role assumption (reserved for AWS plugins) |


## Node Tiers

**T1 — Raw entities** sourced directly from platform API tables:

Users, Groups, Service Principals, Applications, Resources, Resource Groups, Role Definitions, Directory Roles, Credentials, Conditional Access Policies, Management Groups, Subscriptions

**T2 — Synthetic entities** derived from T1 data through KQL projections:

| Type | Description | Source |
|---|---|---|
| `Subnet` | Network subnet derived from VNet properties | VNet `addressSpace` parsing |
| `ExposedEndpoint` | VM with public IP and permissive NSG | VM + NIC + PIP + NSG composite |
| `PrivilegedIdentity` | Identity with high-weight RBAC roles | RBAC weight ≥ 0.8 |
| `ServiceIdentity` | Service principal with app and credentials | SP + Application + Credentials |
| `ExternalIdentity` | Guest user with external domain | Guest `UserType` + domain extraction |


## Fragment Architecture

`UnifiedNodes()` and `UnifiedEdges()` are assembled from named fragments in `internal/harvester/fragments.go`.  Each fragment is a `const string` representing one `union` arm.  Assembly functions accept variadic extra fragments for plugin contributions:

```go
func buildUnifiedNodesKQL(extraFragments ...string) string
func buildUnifiedEdgesKQL(extraFragments ...string) string
```

The current Azure/Entra platform contributes 17 node fragments and 15 edge fragments.  Plugins add their own fragments at schema deployment time — see [PLUGIN_ARCHITECTURE.md](PLUGIN_ARCHITECTURE.md).


## Frontend Query Patterns

The security graph UI uses KQL's native graph operators:

```kql
// Build the graph
let nodes = UnifiedNodes();
let edges = UnifiedEdges();
edges
| make-graph source --> target with nodes on id
| graph-match (source)-[e]->(target)
  where source.object_type == "User" and e.relationship == "assigned_role"
  project source.label, e.relationship, target.label, e.weight
```

Attack path analysis uses `graph-shortest-paths` to find paths between any two entities, weighted by edge significance.  Blast radius analysis uses outbound traversal from a compromised entity.
