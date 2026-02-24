# Security graph

The Security Graph is the core analysis surface of Kustainer UI.  It maps the relationships between identities, permissions, applications, and infrastructure in an Azure tenant, exposing them through two complementary interfaces: a structured tabular query builder and an interactive graph visualisation with path analysis.

![](../images/security-graph-table.png)

## Table mode

Table mode presents a structured query builder that reads as a sentence: *FIND entities THAT have a relationship WHERE conditions apply*.

The **FIND** row selects the entity type to search for — User Account, Service Principal, Group, Application, Access Role, or Azure Resource.  Filter clauses narrow the results by specifying a field, operator, and value.  The field picker exposes every column available for the selected entity type, and the value picker offers multi-select drawn from the actual data.

**THAT** rows follow relationships.  Each THAT clause specifies a target entity type and optional edge or target filters.  Multiple THAT rows can be chained.  For example: *FIND User Account THAT has RBAC Assignment THAT targets Azure Resource WHERE ResourceType = "Microsoft.KeyVault/vaults"* returns every user with a role assignment scoped to a Key Vault.

Clicking **Search** executes the query and displays results in a sortable, filterable table.  Entity names in the results are clickable — selecting one opens that entity in graph mode for visual exploration.

## Graph mode

![](../images/security-graph-blast-radius.png)

Graph mode renders an interactive D3.js force-directed layout with three analysis modes.

**All Paths** finds every relationship path between a source entity and an optional target entity or entity type.  This shows the full scope of how two entities are connected — direct assignments, transitive group memberships, and nested role delegations all appear as distinct paths.

**Shortest Path** finds the most direct connection between a source and a specific target.  Both source and target must be selected.

**Blast Radius** starts from a single entity and expands outward through its permissions, group memberships, and role assignments to show everything that entity can reach.  An optional filter restricts the expansion to a specific target entity type or resource type category.  This is the primary tool for assessing the impact scope of a compromised account.

### Using graph mode

Select a source entity by clicking the source picker, which opens a browser organised by category (Users, Groups, Service Principals, Applications, Roles, Resources) with search.  Choose an analysis mode.  For Shortest Path, also select a target entity.  Click **Explore** to run the analysis.

The graph direction button cycles between forward paths (source to target), reverse paths (target to source), and bidirectional exploration.  Nodes are colour-coded by entity type and sized by connectivity.  Edges display the relationship type — member of, assigned to, owns, and so on.

### Graph interaction

Clicking a node selects it and opens a properties panel.  Double-clicking expands it by following its relationships further into the graph.  Right-clicking offers context actions: investigate the entity, set it as the source, or set it as the target for a new analysis.  Nodes can be dragged to reposition them, the scroll wheel zooms, and clicking the background deselects.

## Pivoting from reports

Report findings include clickable entity links that open directly in the Security Graph.  When a report flags a user with excessive privileges, clicking the name loads graph mode with that user as the source entity, positioned for blast radius analysis.

## Entity types

The Security Graph recognises the following entity types, populated by the Data Harvester.

| Category | Entity types |
| --- | --- |
| Identity | User Account, Service Account (Service Principal), Group |
| Application | Application (App Registration), OAuth2 Permission Grant |
| Access | Access Role (Directory Role), RBAC Role Assignment, Role Definition |
| Credential | Identity Credential (certificates and secrets) |
| Infrastructure | Azure Resource, Virtual Machine, IP Address, Host |
| Policy | Conditional Access Policy |

## Next steps

- **[Investigation](investigation.md)** — Multi-plane investigation launched from graph nodes
- **[Reports](reports.md)** — Pre-built security reports that surface findings for graph exploration
- **[Settings](settings.md)** — Configure hunting queries that power entity investigation panels
