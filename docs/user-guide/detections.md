# Detections

![](../images/detections.png)

The Detections page manages detection rules — KQL queries that identify security-relevant patterns in harvested or ingested data.  Each rule carries a severity level, MITRE ATT&CK mapping, and an optional test framework for validating that the detection logic produces the expected results.

## Page layout

The page uses a two-panel layout.  The left panel lists all detection rules grouped by folder, showing each rule's name, severity badge, and test case count.  The right panel displays the selected rule's properties, KQL query, MITRE mapping, and test cases, with Edit, Delete, and Run Tests actions.

An **Import from Sentinel** button at the top of the rule list enables bulk import of analytics rules from a connected Sentinel workspace.

## Creating a detection rule

Clicking **New Rule** opens the editor.  The required fields are a name, a KQL query, a target database, and a severity level (Critical, High, Medium, Low, or Informational).  Optional fields include a description, MITRE ATT&CK tactics and techniques (comma-separated), and a folder for organisation.

The KQL query runs against the local Kustainer database.  It should return rows when the condition being detected is present — the row count becomes the finding count.  Clicking **Save** persists the rule.

## MITRE ATT&CK mapping

Each rule can be tagged with one or more MITRE ATT&CK tactics (e.g., Initial Access, Persistence, Privilege Escalation) and technique IDs (e.g., T1078, T1098).  These mappings appear on the rule card and provide a standardised classification that makes it straightforward to assess detection coverage across the ATT&CK matrix.

## Test framework

Each detection rule can have test cases that validate the detection logic.  A test case consists of three parts: a name describing the scenario, an optional setup query that creates test data (typically a `.set-or-append` command with a `datatable` expression), and an expected row count.

When **Run Tests** is clicked, the test runner executes the setup query to prepare the data, runs the detection query against it, and compares the actual row count to the expected value.  Results appear inline with pass or fail indicators.  Setting the expected row count to `-1` skips the count check and verifies only that the query executes without error.

## Importing from Sentinel

The **Import from Sentinel** button opens a dialog listing scheduled analytics rules from a connected Sentinel workspace.  This requires a Sentinel connection with the management scope authorised — that scope is granted via the "Authorise Rule Import" action on the Data Sources page.  The management scope authentication is documented in **[Azure App Registration and Permissions](azure-app-registration.md)**.

The dialog displays available rules with their names, severities, and import status.  Rules can be selected individually or in bulk.  Imported rules are placed in an "Imported" folder and retain the original Sentinel rule metadata, including the KQL query, severity, and MITRE mappings.

## Next steps

- **[Query Editor](query-editor.md)** — Develop and test detection queries interactively
- **[Reports](reports.md)** — Pre-built reports that complement custom detection rules
- **[Data Sources](data-sources.md)** — Configure Sentinel connections for rule import
