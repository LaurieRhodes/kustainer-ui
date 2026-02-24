# Code snippets

![](../images/code-snippets.png)

The Code Snippets page manages reusable KQL fragments that can be inserted into the Query Editor.  Snippets support variable placeholders with default values, connection-type scoping, folder organisation, and tagging.  They sit between saved queries (which are complete, standalone KQL statements) and hunting queries (which are parameterised templates bound to entity types) — snippets are building blocks intended for composition.

## Page layout

The page uses a two-panel layout.  The left panel lists all snippets grouped by folder, with a search bar and connection type filter.  Each entry displays its name, connection type badges, and tags.  The right panel shows the selected snippet's KQL, description, variables, connection scoping, and tags.

## Creating a snippet

Clicking **New Snippet** opens the editor.  The required fields are a name and a KQL fragment.  Optional fields include a description, a folder for organisation, comma-separated tags, and connection type scoping.

### Variables

Snippets can contain placeholders using the `{{variable_name}}` syntax.  Each variable has a name (matching the placeholder in the KQL), a description (shown as a prompt when the snippet is inserted), and an optional default value.

When a snippet with variables is inserted into the Query Editor, a dialog prompts for each variable's value before the resolved query is placed at the cursor.

An example snippet for investigating sign-in activity:

```kql
SigninLogs
| where UserPrincipalName == "{{upn}}"
| where TimeGenerated > ago({{lookback}})
| summarize count() by ResultType, AppDisplayName
| order by count_ desc
```

This defines two variables: `upn` (the user principal name to investigate, no default) and `lookback` (the time window, defaulting to `7d`).

### Connection type scoping

Assigning connection types to a snippet restricts where it appears.  A snippet scoped to Sentinel and Data Lake is only offered in the Query Editor's snippet panel when the active connection is one of those two types.  A snippet with no connection types assigned appears for all connections.

This keeps the snippet panel relevant to the data source being queried — Sentinel-specific KQL does not clutter the list when working against a local Kustainer database.

## Using snippets in the Query Editor

The Query Editor's **Snippets** panel (Ctrl+K) lists available snippets filtered by the active connection type.  Snippets are searchable by name, description, and tags.  Clicking a snippet inserts it at the cursor position.  If the snippet has variables, the prompt dialog appears first.

## Next steps

- **[Query Editor](query-editor.md)** — Where snippets are used
- **[Detections](detections.md)** — Detection rules that may use similar query patterns
- **[Settings](settings.md)** — Hunting queries — a related concept of parameterised KQL templates bound to entity types
