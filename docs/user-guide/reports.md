# Reports

![](../images/reports.png)

The Reports page provides pre-built security reports that query harvested data, surface findings with severity ratings and trend tracking, and link directly to the Security Graph for further investigation.  Reports are the primary mechanism for converting a static inventory snapshot into actionable security posture information.

## Categories

Reports are organised by security domain in a sidebar on the left.  Each category carries a badge showing the total finding count across its reports.

| Category | Focus |
| --- | --- |
| Privileged Access | Over-permissioned accounts, Global Admin exposure, standing privileges |
| Identity Hygiene | Stale accounts, orphaned credentials, disabled users with active permissions |
| Policy Coverage | Conditional access gaps, MFA enforcement, legacy authentication |
| Network Exposure | Public-facing resources, unrestricted network access, exposed management ports |

## Report cards

Each report appears as a card displaying a severity indicator (coloured by security impact: critical, high, medium, or informational), name, description, finding count from the last run, and a trend indicator showing whether findings increased or decreased since the previous run.  A badge distinguishes built-in reports from user-created ones.

## Running reports

The **Run All** button in the header executes every report against the current data.  Reports run sequentially, with loading spinners on each card during execution.  Individual reports can also be run by expanding a card and clicking **Run** or **Refresh**.

Reports query the local Kustainer database directly.  Meaningful results require harvested data from the Data Harvester — running reports against an empty database produces zero findings.

## Viewing results

Expanding a report card reveals a results table listing the entities that match the report's criteria.  Column headers are sortable.  The action bar shows when the report was last run and the finding count.  **Export CSV** downloads the findings for offline analysis or inclusion in governance reporting.

## Pivoting to the Security Graph

Entity names in report results are clickable.  Depending on the column, clicking a name either opens an investigation for that entity or performs a search in the graph explorer.  This is the intended workflow: reports identify broad security findings across the tenant; the Security Graph provides the detailed access-chain analysis for each specific entity.

## Next steps

- **[Security Graph](security-graph.md)** — Investigate individual findings in the graph
- **[Data Harvester](data-harvester.md)** — Refresh data to update report findings
- **[Detections](detections.md)** — Create rules that alert on specific patterns in the data
