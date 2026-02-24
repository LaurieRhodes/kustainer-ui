# Plugin Architecture: Modular Platform Support

**Status:** Phases 1–3 implemented (fragment extraction, plugin store, data ingestion).  Phase 4 (active harvesting) is future work.  
**Date:** 2026-02-23  
**Author:** Architecture review session

---

## 1. Current Platform Coupling — Complete Audit

The codebase has **seven coupling layers** where Azure/M365 logic is hardwired. A plugin system must address each one. The good news: the core graph schema is already platform-agnostic.

### 1.1 Table Definitions & Materialized Views (`ingest.go`)

`EnsureTables()` creates **17 Azure-specific tables** with hardcoded column schemas plus 16 `Latest*` materialized views. These table names and column definitions are Azure's data model embedded directly in Go string literals.

**Plugin impact:** Each platform needs its own raw tables. An AWS plugin would need `AWSIAMUsers`, `AWSIAMRoles`, etc. The materialized view pattern (dedup by latest harvest) is universal and should be generated automatically.

### 1.2 Ingestion Functions (`ingest.go`)

Fourteen `IngestXxx()` methods each contain Azure-specific JSON field extraction, tightly coupled to Azure ARM/Graph API response shapes.

**Plugin impact:** Each platform's harvester needs its own field extraction. This is the primary reason active harvesting requires compiled Go code rather than zip-deployed KQL.

### 1.3 Harvest Engine Stages (`engine.go`)

`buildStageList()` returns a hardcoded list of 16 Azure stages. The stage-to-group mapping (`arm`, `graph`, `blob`) is also Azure-specific.

**Plugin impact:** Active harvesting stages are compiled Go. Zip plugins cannot contribute active harvesters — only schemas, nodes, and edges.

### 1.4 Unified Graph Functions (`fragments.go`, assembled in `ingest.go`)

**This is the convergence point and the most critical coupling layer.**

`UnifiedNodes()` (17 fragments, ~8800 chars) and `UnifiedEdges()` (15 fragments, ~5400 chars) union all entity-specific tables into a platform-agnostic graph schema:

```
UnifiedNodes: (id, tier, plane, object_type, label, source_table, properties)
UnifiedEdges: (source, target, relationship, plane, weight, temporal, attack_phase, controls, evidence)
```

**Status: EXTRACTED** — As of Phase 1, these functions are assembled from named fragments in `fragments.go` via `buildUnifiedEdgesKQL()` and `buildUnifiedNodesKQL()`, which accept `extraFragments ...string` for future plugin contributions.

### 1.5 Schema Catalogue (`catalogue.go`)

66 embedded `.kql` schema files. The catalogue already supports a user-upload overlay (`~/.kustainer/schemas/`). The `DeploySchema()` function is schema-agnostic.

### 1.6 Connection Model (`connections/model.go`)

Seven Azure-specific connection types. This is a Phase 2+ concern — zip plugins don't harvest.

### 1.7 Security Graph UI (`web/static/js/security-graph/`)

`categoryLabels` and `_staticEdges` define Azure entity types and relationships. However, the query builder and graph engine are already generic — they operate on `UnifiedEdges()` by relationship name regardless of source platform. Dynamic pivot discovery auto-discovers edges at runtime.

---

## 2. Key Insight: The Graph Model Is Already Platform-Agnostic

The entire visualization and query layer operates on the `UnifiedNodes`/`UnifiedEdges` schema without knowing anything about Azure. An AWS IAM Role and an Azure Service Principal are just different `object_type` strings.

**A plugin that contributes rows to these two functions immediately participates in:**
- Security graph queries (FIND ... THAT ...)
- Graph visualization
- Dynamic pivot discovery
- Insight functions (if relationships use standard weights)
- RBAC analysis

---

## 3. Plugin Format (Proposed)

```
aws-iam-1.0.0.zip
├── manifest.json              # Plugin identity, version, dependencies
├── schemas/                   # KQL table definitions (.kql files)
├── nodes/                     # KQL fragments → UnifiedNodes()
├── edges/                     # KQL fragments → UnifiedEdges()
├── functions/                 # Standalone stored functions (optional)
└── ui/types.json              # Entity labels, icons, categories
```

### Node/Edge Contract

Plugins contribute bare KQL expressions producing rows matching:

**Nodes:** `(id:string, tier:string, plane:string, object_type:string, label:string, source_table:string, properties:dynamic)`

**Edges:** `(source:string, target:string, relationship:string, plane:string, weight:real, temporal:dynamic, attack_phase:string, controls:dynamic, evidence:dynamic)`

### Reserved Relationships

| Relationship | Meaning | Weight guidance |
|---|---|---|
| `member_of` | Group/role membership | 0.5 |
| `assigned_role` | RBAC role assignment | 0.3–1.0 |
| `owns` | Ownership | 0.8 |
| `authenticates_to` | Auth credential link | 0.5 |
| `has_access_to` | Resolved RBAC access | 0.3–1.0 |
| `scope_contains` | Hierarchy containment | 0.0 |
| `uses_identity` | Managed identity binding | 0.6 |
| `assumes_role` | Cross-account assumption (AWS) | 0.8 |

---

## 4. Implementation Phases

### Phase 1: Fragment Extraction ✅ COMPLETE

Extracted Azure-specific KQL from monolithic `UnifiedNodes()` and `UnifiedEdges()` into named constants in `fragments.go`. Assembly functions accept `extraFragments ...string` for future plugin contributions.

**Files:**
- `fragments.go` — 15 edge fragments, 17 node fragments, 2 assembly functions
- `fragments_test.go` — Structural validation, fragment counts, extra-fragment injection
- `ingest.go` — Calls `buildUnifiedEdgesKQL()` and `buildUnifiedNodesKQL()`

### Phase 2: Plugin Store & Zip Install ✅ COMPLETE

PluginStore manages plugin lifecycle in `~/.kustainer/plugins/`. REST API at `/api/plugins`. UI tab in Data Sources page.

**New files:**
- `plugin.go` — 536 lines: PluginStore, PluginManifest, zip extraction, fragment loading, schema discovery, container mapping, persistence
- `plugin_test.go` — 238 lines: Install, uninstall, persistence, fragment injection, manifest validation, upgrade
- `plugin_handlers.go` — 71 lines: List, Get, Install (zip upload), Uninstall, UI types endpoint

**Modified files:**
- `engine.go` — `NewEngine()` accepts `*PluginStore`, `Plugins()` accessor
- `ingest.go` — `EnsureTables()` deploys plugin schemas, passes fragments to assembly functions
- `main.go` — Creates PluginStore from dataDir, passes to engine
- `data-sources.html` — Plugins management tab with install/uninstall UI

**API endpoints:**
```
GET    /api/plugins         → list installed plugins
POST   /api/plugins         → upload zip, install
GET    /api/plugins/types   → merged UI type metadata
GET    /api/plugins/:id     → single plugin info
DELETE /api/plugins/:id     → uninstall
```

**Sample plugin:** `docs/engineering/aws-iam-0.2.0.zip` (3 schemas, 2 nodes, 1 edge)

### Phase 3: Data Ingestion for Plugins ✅ COMPLETE

Three integration points enable plugin data to flow through the existing infrastructure:

**1. Schema Discovery** — Plugin schemas appear in all catalogue/listing/content-resolution APIs:
- `ListSchemasWithPlugins()` — merges plugin schemas into the schema browser
- `GetSchemaContentWithPlugins()` — resolves user → built-in → plugin schemas
- `GetSchemaCatalogueWithPlugins()` — appends plugin categories to the schema catalogue
- `PluginSchemaCategories()` — returns structured category metadata for plugin schemas

**2. Blob Container Matching** — `MatchContainerSchemaWithPlugins()` checks plugin `container_mappings` after built-in mappings, enabling auto-discovery during blob import (e.g. `aws-cloudtrail-logs` → `AWSCloudTrailEvents`).

**3. API Push Endpoint** — Generic JSON ingestion for external tools and scripts:
```
POST /api/ingest/:database/:table
Body: [{"UserId":"123","UserName":"alice"}, ...]
```
Pushes records into any Raw table via `.set-or-append`. Update policies fire automatically to expand into final tables — the same pattern used by the Azure blob ingester and ASIM seeder.

**Plugin manifest extension:**
```json
{
  "container_mappings": {
    "aws-cloudtrail-logs": "AWSCloudTrailEvents",
    "aws-iam-export": "AWSIAMUsers"
  }
}
```

**Modified files:**
- `schema.go` — Three `WithPlugins` variants for schema discovery
- `catalogue.go` — `GetSchemaCatalogueWithPlugins()` merges plugin categories
- `plugin.go` — `AllSchemasInfo()`, `GetPluginSchemaContent()`, `AllContainerMappings()`, `PluginSchemaCategories()`
- `import_handlers.go` — `IngestJSON()` generic push handler
- `harvester_handlers.go` — Five call sites updated to use plugin-aware variants
- `routes.go` — `POST /api/ingest/:database/:table`

**Tests:** 4 dedicated tests (schema discovery, container mappings, content resolution, catalogue merge) + existing 5 plugin tests = 9 total

### Phase 4: Active Harvesting via Subprocess (Future)

Plugin zip includes a binary that speaks JSON-over-stdio. Kustainer spawns it, feeds config, reads NDJSON records.

---

## 5. Current Fragment Registry

### Edge Fragments (15)

| Constant | Relationship | Source → Target |
|---|---|---|
| `edgeAzureGroupMembership` | member_of | User/SP → Group |
| `edgeAzureRoleAssignment` | assigned_role | Principal → Scope |
| `edgeAzureDirectoryRole` | assigned_role | Member → DirectoryRole |
| `edgeAzureAppOwnership` | owns | Owner → App/SP |
| `edgeAzureAppRoleAssignment` | consents_to | Principal → Resource |
| `edgeAzureOAuth2Grant` | delegates_to | Client → Resource |
| `edgeAzureCredential` | authenticates_to | Parent → Credential |
| `edgeAzureMgmtGroupHierarchy` | scope_contains | MG → Child |
| `edgeAzureRootMgmtGroup` | scope_contains | / → Root MG |
| `edgeAzureResourceHierarchy` | scope_contains | Sub → RG → Resource |
| `edgeAzureSystemManagedIdentity` | uses_identity | Resource → SP |
| `edgeAzureUserManagedIdentity` | uses_identity | Resource → SP (UAI) |
| `edgeAzureASIMAuth` | authenticates_to | Identity → Target (temporal) |
| `edgeAzureNetworkEdges` | (various) | NetworkEdges() call |
| `edgeAzurePropertyRefEdges` | (various) | PropertyReferenceEdges() call |

### Node Fragments (17)

| Constant | Object Type | Tier |
|---|---|---|
| `nodeAzureUsers` | User | T1 |
| `nodeAzureGroups` | Group | T1 |
| `nodeAzureServicePrincipals` | ServicePrincipal | T1 |
| `nodeAzureApplications` | Application | T1 |
| `nodeAzureResources` | (ARM type) | T1 |
| `nodeAzureResourceGroups` | ResourceGroup | T1 |
| `nodeAzureRoleDefinitions` | RoleDefinition | T1 |
| `nodeAzureDirectoryRoles` | DirectoryRole | T1 |
| `nodeAzureCredentials` | Credential | T1 |
| `nodeAzureConditionalAccess` | ConditionalAccessPolicy | T1 |
| `nodeAzureManagementGroups` | ManagementGroup | T1 |
| `nodeAzureSubscriptions` | Subscription | T1 |
| `nodeAzureSubnets` | Subnet | T2 |
| `nodeAzureExposedEndpoint` | ExposedEndpoint | T2 |
| `nodeAzurePrivilegedIdentity` | PrivilegedIdentity | T2 |
| `nodeAzureServiceIdentity` | ServiceIdentity | T2 |
| `nodeAzureExternalIdentity` | ExternalIdentity | T2 |
