# Investigation

![](../images/security-graph-investigations.png)

Investigation mode provides structured, multi-plane security analysis that expands outward from a single entity.  It launches from the Security Graph — via right-click and "Investigate", or from the investigation toolbar — and progressively builds a picture of an entity's access, activity, and risk exposure by running through a series of expansion phases.

Each phase adds a layer of context to the graph.  Progress indicators in the investigation toolbar light up as phases complete, and the graph renders incrementally so analysis can begin before all phases finish.

## Security planes

Investigation operates across three interconnected planes.  The active plane is determined by the type of entity selected as the starting point.

### Identity plane

The identity plane starts from a User Account, Service Principal, or Group and answers the question: what can this identity access, and what did it do?

Four phases execute in sequence.  **Identity** resolves the entity's core properties — display name, UPN, account status, licensing.  **Permissions** maps group memberships, directory role assignments, and application ownership.  **RBAC** enumerates Azure role assignments at each scope level: management group, subscription, resource group, and individual resource.  **Resources** resolves the Azure resources reachable through those RBAC assignments.

The resulting graph shows the complete access chain from identity through permissions to infrastructure, with risk-weighted edges highlighting privileged paths.

### Network plane

The network plane starts from an IP Address and answers the question: what identities use this network location, and is the traffic pattern normal?

Five phases build the picture.  **Network origin** resolves geolocation and counts distinct identities and target applications.  **Temporal pattern** charts event volume over time with first-seen and last-seen timestamps.  **Identity fan-out** enumerates every identity that authenticated from the IP.  **Application fan-out** lists every target application accessed from it.  **Cross-correlation** identifies other IP addresses used by the same identities, revealing lateral movement or shared infrastructure.

### Application plane

The application plane starts from an Application (App Registration) or Service Principal and answers the question: what permissions does this application have, who uses it, and who controls it?

Five phases cover the application's security surface.  **Application identity** resolves the app registration, its service principal, and publisher metadata.  **Permission model** maps API permissions (both application and delegated) and OAuth2 consent grants.  **Ownership and control** identifies application owners and credential holders.  **Consumer base** lists users and groups assigned to the application.  **Resource access** enumerates RBAC assignments held by the application's service principal.

## Cross-plane pivoting

Investigation supports pivoting between planes without losing context.  An identity investigation often surfaces an unfamiliar IP address in the authentication events.  Right-clicking that IP and choosing "Investigate" opens a network plane investigation in a new tab, preserving the original identity investigation.  The investigation toolbar provides tabs to switch between active investigations, each maintaining its own graph state.

## Investigation graph

![](../images/security-graph-analyze.png)

The investigation graph uses the same D3.js visualisation as the Security Graph, with additional capabilities.  Phase filtering toggles individual phases on and off to simplify the view.  Risk tier weighting colours edges by severity — administrative privileges, credential exposure, and similar high-impact relationships are visually distinct.  Clicking any node opens a properties panel showing full entity details and available hunting queries.

![](../images/security-graph-blast-radius.png)

The KQL backing any generated graph can be extracted at any time from the menu bar for custom modification in the query editor.

![](../images/security-graph-analyze-view-kql.png)

## Hunting queries

When a node is selected in the investigation graph, the properties panel lists hunting queries registered for that entity type.  These are parameterised KQL templates defined on the [Settings](settings.md) page.  Clicking a query executes it with the selected entity's properties as parameters, and the results appear inline in the properties panel.

For a User Account node, the available queries include recent sign-in events, failed authentication attempts, privileged role activations, and conditional access policy evaluations.  The query set is extensible — custom hunting queries can be added for any entity type.

## Prerequisites

Investigation requires harvested data in a Kustainer database.  The minimum useful dataset is the identity data from the Data Harvester's Graph group: users, groups, service principals, and role assignments.  Richer investigation across all three planes requires ARM data (resources, RBAC) and imported authentication logs (sign-in events, audit logs).

## Next steps

- **[Security Graph](security-graph.md)** — The graph explorer from which investigations are launched
- **[Settings](settings.md)** — Configure hunting queries that appear in investigation panels
- **[Data Harvester](data-harvester.md)** — Collect the identity and infrastructure data that powers investigation
