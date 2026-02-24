/* exported SGResultsDisplay */
// Security Graph — Results Display
// Column management (picker, visibility, groups), cell formatting,
// sorting, detail panel with properties/edges/timeline, and
// built-in hunting query definitions and execution.
//
// Merged into securityGraphApp() via spread operator.

const SGResultsDisplay = {
// ═══════════════════════════════════════════════════════════════
// COLUMNS
// ═══════════════════════════════════════════════════════════════
getColumnsForType() {
    if (!this.selectedType) return [];
    const specific = this.typeColumns[this.selectedType];
    if (specific) return specific;
    // Default columns based on primary table
    const cl = this.categoryLabels[this.selectedType];
    const primaryTable = cl.nativeTypes[0].table;
    if (primaryTable === 'Resources' || primaryTable === 'ResourceGroups') {
        return this.typeColumns['_resources'];
    }
    // Event tables share ASIM columns by table
    if (cl.isEvent) {
        if (primaryTable === 'ASimAuthenticationEventLogs') return this.typeColumns['_asim-auth'];
        if (primaryTable === 'ASimAuditEventLogs') return this.typeColumns['_asim-audit'];
    }
    // Fallback: infer from first result
    if (this.results.length > 0) {
        return Object.keys(this.results[0])
            .filter(k => !['HarvestTimestamp', 'HarvestRunId'].includes(k))
            .slice(0, 6)
            .map(k => ({ field: k, label: k }));
    }
    return [];
},

get visibleColumns() {
    const cols = this._allColumns();
    // On first view of a type, hide columns marked defaultHidden
    if (this.selectedType && !this.hiddenColumns[this.selectedType]) {
        const defs = {};
        let hasDefaults = false;
        for (const c of cols) {
            if (c.defaultHidden) { defs[c.field] = true; hasDefaults = true; }
        }
        if (hasDefaults) this.hiddenColumns[this.selectedType] = defs;
    }
    const hidden = this.hiddenColumns[this.selectedType] || {};
    return cols.filter(c => c._locked || !hidden[c.field]);
},

// All possible columns for current query (before visibility filtering)
_allColumns() {
    const cols = this.getColumnsForType().map(c => ({
        ...c,
        _locked: !!c.primary,
        _group: 'find',
    }));
    // Inject target columns and edge columns from THAT clauses
    const thatClauses = this.clauses.filter(c => c.type === 'that' && c.edge);
    for (const tc of thatClauses) {
        const targetCl = this.categoryLabels[tc.targetType];
        if (!targetCl) continue;
        const colName = targetCl.name.replace(/\s+/g, '');
        if (!cols.find(c => c.field === colName)) {
            cols.push({
                field: colName,
                label: targetCl.name,
                primary: false,
                isEdgeColumn: true,
                _locked: true,  // entity link columns always visible
                _group: 'that:' + tc.targetType,
            });
        }
        // Inject edge columns (e.g. Role, AccessLevel from RBAC bridge)
        const eCols = tc.edge.edgeColumns || [];
        for (const ec of eCols) {
            if (!cols.find(c => c.field === ec.alias)) {
                cols.push({
                    field: ec.alias,
                    label: ec.label || ec.alias,
                    primary: false,
                    isEdgeColumn: true,
                    isEdgeDataColumn: true,
                    filterable: true,
                    _clauseIdx: this.clauses.indexOf(tc),
                    _locked: false,
                    _group: 'that:' + tc.targetType,
                });
            }
        }
        // Inject extra projections (e.g. AppRoleId, Scope from selfEdge bridges)
        const extraProj = tc.edge.extraProjections || [];
        for (const ep of extraProj) {
            if (!cols.find(c => c.field === ep)) {
                cols.push({
                    field: ep,
                    label: ep.replace(/([A-Z])/g, ' $1').trim(), // camelCase → spaced
                    primary: false,
                    isEdgeColumn: true,
                    isEdgeDataColumn: true,
                    filterable: true,
                    _clauseIdx: this.clauses.indexOf(tc),
                    _locked: false,
                    _group: 'that:' + tc.targetType,
                });
            }
        }
    }
    // Discover Properties sub-fields from actual result data (ARM Resources)
    // Surfaces string/boolean/number config values as selectable columns
    if (this.results.length > 0) {
        const seen = new Set(cols.map(c => c.field));
        // Sample first few results to find consistent Properties fields
        const propFields = {};
        const sampleSize = Math.min(this.results.length, 5);
        for (let s = 0; s < sampleSize; s++) {
            const raw = this.results[s].Properties || this.results[s].properties;
            const props = this._parseJson(raw);
            if (!props || typeof props !== 'object') continue;
            for (const [key, val] of Object.entries(props)) {
                if (val === null || val === undefined) continue;
                if (typeof val === 'object') continue; // skip nested objects/arrays
                if (key === 'identity') continue; // already surfaced as uses_identity edges
                if (!propFields[key]) propFields[key] = 0;
                propFields[key]++;
            }
        }
        // Add fields that appear in at least 1 sampled result
        for (const [key, _count] of Object.entries(propFields)) {
            const fieldId = '_prop_' + key;
            if (seen.has(fieldId)) continue;
            seen.add(fieldId);
            const label = key.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2');
            cols.push({
                field: fieldId,
                label: label,
                primary: false,
                filterable: true,
                defaultHidden: true,
                kqlField: 'tostring(Properties.' + key + ')',
                accessor: (row) => {
                    try {
                        const p = typeof row.Properties === 'string' ? JSON.parse(row.Properties) : (row.Properties || row.properties);
                        return p?.[key] !== undefined ? String(p[key]) : '';
                    } catch { return ''; }
                },
                _propKey: key,
                _group: 'config',
            });
        }
    }
    return cols;
},

// Build grouped column list for the picker panel
_columnPickerGroups() {
    const all = this._allColumns();
    const search = (this.columnPickerSearch || '').toLowerCase();
    const groups = [];

    // Group 1: FIND entity properties
    const findCl = this.categoryLabels[this.selectedType];
    if (findCl) {
        const findCols = all.filter(c => c._group === 'find');
        const filtered = search ? findCols.filter(c => c.label.toLowerCase().includes(search) || c.field.toLowerCase().includes(search)) : findCols;
        if (filtered.length) {
            groups.push({
                key: 'find',
                icon: findCl.icon,
                label: findCl.name,
                hint: 'Source',
                columns: filtered.map(c => ({ field: c.field, label: c.label, locked: !!c._locked })),
            });
        }
    }

    // Group 2: Configuration (Properties sub-fields)
    const configCols = all.filter(c => c._group === 'config');
    const filteredConfig = search ? configCols.filter(c => c.label.toLowerCase().includes(search) || (c._propKey || '').toLowerCase().includes(search)) : configCols;
    if (filteredConfig.length) {
        groups.push({
            key: 'config',
            icon: '⚙',
            label: 'Configuration',
            hint: 'Properties',
            columns: filteredConfig.map(c => ({ field: c.field, label: c.label, locked: false })),
        });
    }

    // Groups 3+: THAT target entities
    const thatClauses = this.clauses.filter(c => c.type === 'that' && c.edge);
    const seenTargets = new Set();
    for (const tc of thatClauses) {
        const targetKey = tc.targetType;
        if (seenTargets.has(targetKey)) continue;
        seenTargets.add(targetKey);
        const targetCl = this.categoryLabels[targetKey];
        if (!targetCl) continue;
        const groupCols = all.filter(c => c._group === 'that:' + targetKey);
        const filtered = search ? groupCols.filter(c => c.label.toLowerCase().includes(search) || c.field.toLowerCase().includes(search)) : groupCols;
        if (filtered.length) {
            groups.push({
                key: 'that:' + targetKey,
                icon: targetCl.icon,
                label: targetCl.name,
                hint: tc.verb,
                columns: filtered.map(c => ({ field: c.field, label: c.label, locked: !!c._locked })),
            });
        }
    }

    return groups;
},

_isColumnHidden(field) {
    const hidden = this.hiddenColumns[this.selectedType] || {};
    return !!hidden[field];
},

toggleColumnVisibility(field) {
    if (!this.selectedType) return;
    if (!this.hiddenColumns[this.selectedType]) {
        this.hiddenColumns[this.selectedType] = {};
    }
    if (this.hiddenColumns[this.selectedType][field]) {
        delete this.hiddenColumns[this.selectedType][field];
    } else {
        this.hiddenColumns[this.selectedType][field] = true;
    }
    // Trigger reactivity
    this.hiddenColumns = { ...this.hiddenColumns };
},

_resetColumns() {
    if (this.selectedType) {
        delete this.hiddenColumns[this.selectedType];
        this.hiddenColumns = { ...this.hiddenColumns };
    }
},

// ═══════════════════════════════════════════════════════════════
// CELL DISPLAY
// ═══════════════════════════════════════════════════════════════
getCellValue(row, field) {
    const val = row[field];
    if (val === null || val === undefined) return '';
    if (typeof val === 'object') return JSON.stringify(val);
    return String(val);
},

getCellDisplay(row, col) {
    if (col.accessor) {
        try { return col.accessor(row) || ''; } catch { return ''; }
    }
    const val = row[col.field];
    if (val === null || val === undefined) return '—';
    if (typeof val === 'boolean') return val ? '✓' : '✗';
    if (typeof val === 'object') return JSON.stringify(val);
    const s = String(val);
    if (col.field === 'SubscriptionId' && s.length > 12) return s.substring(0, 8) + '…';
    return s;
},

/** Return Tailwind colour classes for credential expiry and severity fields */
getCellColorClass(row, col) {
    const f = col.field;
    // Credential expiry: red < 0, amber < 30, green > 90
    if (f === 'IsExpired' && row[f] === true) return 'text-red-600 font-semibold';
    if (f === 'DaysToExpiry') {
        const d = row[f];
        if (d === null) return '';
        if (d <= 0) return 'text-red-600 font-semibold';
        if (d < 30) return 'text-amber-600 font-semibold';
        if (d > 90) return 'text-green-600';
        return '';
    }
    if (f === 'KeyAge') {
        const d = row[f];
        if (d === null) return '';
        if (d > 365) return 'text-red-600';
        if (d > 180) return 'text-amber-600';
        return '';
    }
    // EventResult / EventSeverity
    if (f === 'EventResult') {
        const v = String(row[f] || '');
        if (v === 'Failure') return 'text-red-600';
        if (v === 'Success') return 'text-green-700';
        return '';
    }
    if (f === 'EventSeverity') {
        const v = String(row[f] || '');
        if (v === 'High') return 'text-red-600 font-semibold';
        if (v === 'Medium') return 'text-amber-600';
        if (v === 'Low') return 'text-green-700';
        return '';
    }
    return '';
},

// ═══════════════════════════════════════════════════════════════
// SORTING
// ═══════════════════════════════════════════════════════════════
toggleSort(field) {
    if (this.sortField === field) this.sortAsc = !this.sortAsc;
    else { this.sortField = field; this.sortAsc = true; }
},

get sortedResults() {
    if (!this.sortField) return this.results;
    const f = this.sortField, d = this.sortAsc ? 1 : -1;
    return [...this.results].sort((a, b) => {
        const va = a[f] ?? '', vb = b[f] ?? '';
        if (typeof va === 'number' && typeof vb === 'number') return (va - vb) * d;
        return String(va).localeCompare(String(vb)) * d;
    });
},

// ═══════════════════════════════════════════════════════════════
// DETAIL PANEL
// ═══════════════════════════════════════════════════════════════
openDetail(row, rowIdx) {
    this.detailItem = row;
    this.selectedRow = rowIdx;
    this.detailTab = 'overview';
    this.detailTypeOverride = null;
    this._activityEntityId = null;
    this._detailRelationships = []; this._huntQueries = []; this._huntResults = null;
    this.detailOpen = true;
},

// Open detail panel for a target entity (clicked from an edge column)
async openEdgeDetail(row, col) {
    // Find the THAT clause this edge column belongs to
    const tc = this.clauses.find(c => c.type === 'that' && this.categoryLabels[c.targetType]?.name?.replace(/\s+/g, '') === col.field);
    if (!tc) return;
    const targetCl = this.categoryLabels[tc.targetType];
    const targetTable = targetCl.nativeTypes[0].table;
    const displayField = tc.edge.targetDisplayField || 'DisplayName';
    const cellValue = row[col.field];
    if (!cellValue) return;

    // Query the target table for this entity
    const escaped = cellValue.replace(/"/g, '\\"');
    let q = targetTable + this._dedupKql(targetTable);
    // Apply nativeType filter
    const targetNts = targetCl.nativeTypes;
    if (targetNts.length === 1 && targetNts[0].nativeType) {
        q += '\n| where ResourceType =~ "' + targetNts[0].nativeType + '"';
    }
    q += '\n| where ' + displayField + ' == "' + escaped + '"';
    q += '\n| take 1';
    try {
        const r = await this.kql(q);
        if (r && r.rows.length > 0) {
            this.detailItem = r.rows[0];
            this.detailTypeOverride = tc.targetType;
            this.selectedRow = null;
            this.detailTab = 'overview';
            this._activityEntityId = null;
            this._detailRelationships = []; this._huntQueries = []; this._huntResults = null;
            this.detailOpen = true;
        }
    } catch (err) {
        console.error('Edge detail query failed:', err);
    }
},

// Add filter to a THAT clause from an edge column cell click (target entity column)
addEdgeFilter(col, value) {
    const tc = this.clauses.find(c => c.type === 'that' && this.categoryLabels[c.targetType]?.name?.replace(/\s+/g, '') === col.field);
    if (!tc) return;
    if (!tc.targetFilters) tc.targetFilters = [];
    const displayField = tc.edge.targetDisplayField || 'DisplayName';
    // Accumulate into existing filter for same field
    const existing = tc.targetFilters.find(f => f.field === displayField);
    if (existing) {
        if (existing.op !== 'in') {
            existing.values = existing.value ? [existing.value] : [];
            existing.op = 'in';
        }
        if (!existing.values) existing.values = [];
        if (!existing.values.includes(value)) {
            existing.values.push(value);
        }
        const n = existing.values.length;
        existing.displayValue = n + (n === 1 ? ' option' : ' options');
        existing.opLabel = 'equals one of';
        const escaped = existing.values.map(v => '"' + v.replace(/"/g, '\\"') + '"').join(', ');
        existing.kql = displayField + ' in (' + escaped + ')';
        this.search();
        return;
    }
    const escaped = value.replace(/"/g, '\\"');
    tc.targetFilters.push({
        column: col.label, field: displayField,
        op: '==', opLabel: 'equals',
        value: value, displayValue: value.length > 25 ? value.substring(0, 25) + '…' : value,
        kql: displayField + ' == "' + escaped + '"',
    });
    this.search();
},

// Add filter to a THAT clause from an edge data column click (Role, AccessLevel, etc.)
addEdgeDataFilter(col, value) {
    if (!value) return;
    const tc = col._clauseIdx !== null ? this.clauses[col._clauseIdx]
             : this.clauses.find(c => c.type === 'that');
    if (!tc) return;
    if (!tc.edgeFilters) tc.edgeFilters = [];
    // Accumulate: if there's an existing filter for the same field, add to its values
    const existing = tc.edgeFilters.find(f => f.field === col.field);
    if (existing) {
        // Convert to 'in' if needed
        if (existing.op !== 'in') {
            existing.values = existing.value ? [existing.value] : [];
            existing.op = 'in';
        }
        if (!existing.values) existing.values = [];
        if (!existing.values.includes(value)) {
            existing.values.push(value);
        }
        const n = existing.values.length;
        existing.displayValue = n + (n === 1 ? ' option' : ' options');
        existing.opLabel = 'equals one of';
        const escaped = existing.values.map(v => '"' + v.replace(/"/g, '\\"') + '"').join(', ');
        existing.kql = col.field + ' in (' + escaped + ')';
        this.search();
        return;
    }
    // First filter for this field: create as 'in' with single value
    const escaped = value.replace(/"/g, '\\"');
    tc.edgeFilters.push({
        column: col.label, field: col.field,
        op: 'in', opLabel: 'equals one of',
        value: value, values: [value],
        displayValue: '1 option',
        kql: col.field + ' in ("' + escaped + '")',
        isEdge: true,
    });
    this.search();
},

navigateDetail(dir) {
    if (this.selectedRow === null) return;
    const sorted = this.sortedResults;
    const newIdx = this.selectedRow + dir;
    if (newIdx < 0 || newIdx >= sorted.length) return;
    this.selectedRow = newIdx;
    this.detailItem = sorted[newIdx];
    const rows = document.querySelectorAll('[data-row-idx]');
    if (rows[newIdx]) rows[newIdx].scrollIntoView({ block: 'nearest' });
},

getDetailName(item) {
    // Events: show result + timestamp as name
    if (item.TimeGenerated && item.EventResult) {
        const ts = (item.TimeGenerated || '').replace('T', ' ').replace('Z', '');
        return item.EventResult + ' · ' + ts;
    }
    return item.Name || item.DisplayName || item.RoleDisplayName || item.RoleName || item.MemberDisplayName || item.Id || '—';
},

/** Resolve the friendly native type name for a row */
getNativeTypeName(item) {
    if (!item) return '';
    const typeKey = this.detailTypeOverride || this.selectedType;
    if (!typeKey) return '';
    const cl = this.categoryLabels[typeKey];
    if (!cl) return '';

    // For Resources table items, match by ResourceType
    if (item.ResourceType) {
        const lower = item.ResourceType.toLowerCase();
        for (const nt of cl.nativeTypes) {
            if (nt.nativeType && nt.nativeType.toLowerCase() === lower) return nt.name;
        }
        // Unmapped — build a generic name
        return 'Azure ' + this._friendlyName(item.ResourceType.split('/').pop());
    }

    // For identity/governance tables, single native type
    if (cl.nativeTypes.length === 1) return cl.nativeTypes[0].name;
    return '';
},

/** Adaptive histogram — bins adjust to selected time range */
_activityHistogram() {
    const range = this._activityRange;
    const now = new Date();
    let bins = [];
    let keyFn, startLabel, endLabel;

    if (range === '1h') {
        // 12 bins × 5 min
        for (let i = 11; i >= 0; i--) {
            const t = new Date(now.getTime() - i * 5 * 60000);
            const key = t.toISOString().slice(0, 16); // YYYY-MM-DDTHH:MM
            bins.push({ key, success: 0, fail: 0 });
        }
        keyFn = ts => ts.slice(0, 16);
        startLabel = '60m ago';
        endLabel = 'now';
    } else if (range === '24h') {
        // 24 bins × 1 hour
        for (let i = 23; i >= 0; i--) {
            const t = new Date(now.getTime() - i * 3600000);
            const key = t.toISOString().slice(0, 13); // YYYY-MM-DDTHH
            bins.push({ key, success: 0, fail: 0 });
        }
        keyFn = ts => ts.slice(0, 13);
        startLabel = '24h ago';
        endLabel = 'now';
    } else {
        // Daily bins for 7d, 30d, or custom
        const numDays = range === '7d' ? 7 : 30;
        let startDate = new Date(now);
        startDate.setDate(startDate.getDate() - (numDays - 1));
        if (range === 'custom' && this._activityCustomFrom) {
            startDate = new Date(this._activityCustomFrom);
        }
        let endDate = new Date(now);
        if (range === 'custom' && this._activityCustomTo) {
            endDate = new Date(this._activityCustomTo);
        }
        const daySpan = Math.max(1, Math.ceil((endDate - startDate) / 86400000)) + 1;
        const actualDays = Math.min(daySpan, 60); // cap at 60 bins
        for (let i = actualDays - 1; i >= 0; i--) {
            const d = new Date(endDate);
            d.setDate(d.getDate() - i);
            bins.push({ key: d.toISOString().slice(0, 10), success: 0, fail: 0 });
        }
        keyFn = ts => ts.slice(0, 10);
        startLabel = range === 'custom' ? bins[0]?.key?.slice(5) || '' : numDays + 'd ago';
        endLabel = range === 'custom' ? 'end' : 'today';
    }

    const binMap = {};
    bins.forEach((b, i) => binMap[b.key] = i);
    for (const ev of this._activityEvents) {
        const k = keyFn(ev.TimeGenerated || '');
        if (binMap[k] !== undefined) {
            if (ev.EventResult === 'Failure') bins[binMap[k]].fail++;
            else bins[binMap[k]].success++;
        }
    }
    const maxTotal = Math.max(1, ...bins.map(b => b.success + b.fail));
    const maxH = 32;
    return { startLabel, endLabel, bars: bins.map(b => ({
        total: b.success + b.fail,
        successPx: Math.round((b.success / maxTotal) * maxH),
        failPx: Math.round((b.fail / maxTotal) * maxH),
        label: b.key,
    }))};
},

/** Top 5 source IPs */
_activityTopIPs() {
    const counts = {};
    const geos = {};
    const normalCountries = new Set(['AU', 'NZ', 'US', 'GB']);
    for (const ev of this._activityEvents) {
        const ip = ev.SrcIpAddr;
        if (!ip) continue;
        counts[ip] = (counts[ip] || 0) + 1;
        if (ev.SrcGeoCountry) geos[ip] = ev.SrcGeoCountry;
    }
    return Object.entries(counts)
        .sort((a, b) => b[1] - a[1])
        .slice(0, 5)
        .map(([addr, count]) => ({
            addr,
            count,
            country: geos[addr] || '',
            suspicious: geos[addr] && !normalCountries.has(geos[addr]),
        }));
},

/** Top 5 target apps */
_activityTopApps() {
    const counts = {};
    for (const ev of this._activityEvents) {
        const app = ev.TargetAppName;
        if (!app) continue;
        counts[app] = (counts[app] || 0) + 1;
    }
    return Object.entries(counts)
        .sort((a, b) => b[1] - a[1])
        .slice(0, 5)
        .map(([name, count]) => ({ name, count }));
},

/** Filter pill definitions with counts */
_activityFilters() {
    const s = this._activityStats;
    const highSev = this._activityEvents.filter(e => e.EventSeverity === 'High' || e.EventSeverity === 'Medium').length;
    return [
        { key: 'all', label: 'All', count: this._activityEvents.length },
        { key: 'failures', label: 'Failures', count: s.failure || 0 },
        { key: 'severity', label: 'Med/High', count: highSev },
        { key: 'geo', label: 'Unusual Geo', count: s.suspGeo || 0 },
    ];
},

/** Apply active filter to events */
_filteredActivityEvents() {
    const normalCountries = new Set(['AU', 'NZ', 'US', 'GB']);
    switch (this._activityFilter) {
        case 'failures':
            return this._activityEvents.filter(e => e.EventResult === 'Failure');
        case 'severity':
            return this._activityEvents.filter(e => e.EventSeverity === 'High' || e.EventSeverity === 'Medium');
        case 'geo':
            return this._activityEvents.filter(e => e.SrcGeoCountry && !normalCountries.has(e.SrcGeoCountry));
        default:
            return this._activityEvents;
    }
},

/** Return tab list — include Activity for identity entity types */
_detailTabs() {
    const tabs = [
        { key: 'overview', label: 'Overview' },
        { key: 'relationships', label: 'Relationships' },
        { key: 'hunting', label: 'Hunting' },
        { key: 'properties', label: 'Properties' },
        { key: 'json', label: 'Json' },
    ];
    // Show Activity tab for entity types that have ASIM events
    const typeKey = this.detailTypeOverride || this.selectedType;
    const activityTypes = ['user-account', 'service-account', 'application', 'group'];
    if (activityTypes.includes(typeKey) || this.viewMode === 'graph') {
        tabs.push({ key: 'activity', label: 'Activity' });
    }
    return tabs;
},

/** Load relationships for the current detail entity from UnifiedEdgesEnriched */
async _loadDetailRelationships() {
    if (!this.detailItem) return;
    if (this._detailRelationships.length > 0) return; // already loaded for this entity

    const id = (this.detailItem.Id || this.detailItem.RoleId || this.detailItem.KeyId || '').replace(/"/g, '');
    if (!id) return;

    this._detailRelLoading = true;
    this._detailRelationships = [];

    try {
        const safeId = id.toLowerCase();
        // Query edges where this entity is source or target, resolve peer names via multiple lookups
        const q = `let _id = "${safeId}";
let _edges = UnifiedEdgesEnriched()
| where (source == _id or target == _id) and not(relationship startswith "rev_")
| extend _peerId = iff(source == _id, target, source),
 _direction = iff(source == _id, "outbound", "inbound")
| project _peerId, _direction, relationship, weight, plane, controls;
let _names = union
  (UnifiedNodes() | project _nId=tolower(id), _nName=label, _nType=object_type),
  (LatestDirectoryRoles | distinct RoleId, RoleDisplayName | project _nId=tolower(RoleId), _nName=RoleDisplayName, _nType="DirectoryRole"),
  (LatestRoleDefinitions | project _nId=tolower(Id), _nName=RoleName, _nType="RoleDefinition");
_edges
| join kind=leftouter (_names) on $left._peerId == $right._nId
| project peerId=_peerId, peerName=coalesce(_nName, _peerId), peerType=coalesce(_nType, iff(_peerId startswith "/", "Scope", "Unknown")),
  direction=_direction, relationship, weight, plane,
  hasControls=isnotempty(controls) and controls != "[]"
| sort by plane asc, relationship asc, peerName asc`;

        const r = await this.kql(q);
        if (r && r.rows) {
            this._detailRelationships = r.rows;
        }
    } catch (e) {
        console.warn('Failed to load relationships:', e);
    } finally {
        this._detailRelLoading = false;
    }
},

/** Group relationships by plane for display */
_detailRelGrouped() {
    const groups = {};
    const planeOrder = ['identity', 'network', 'compute', 'management', 'data'];
    for (const edge of this._detailRelationships) {
        const p = edge.plane || 'unknown';
        if (!groups[p]) groups[p] = { plane: p, edges: [] };
        groups[p].edges.push(edge);
    }
    // Sort by plane order
    return planeOrder
        .filter(p => groups[p])
        .map(p => groups[p])
        .concat(Object.entries(groups).filter(([k]) => !planeOrder.includes(k)).map(([, v]) => v));
},

// ── Hunting Queries ──────────────────────────────────────

/** Load hunting queries available for the current detail entity type */
async _loadHuntingQueries() {
    if (!this.detailItem) return;
    // Determine entity type key for matching
    const typeKey = this._huntEntityTypeKey();
    if (!typeKey) { this._huntQueries = []; return; }

    // Load built-in + custom queries for this entity type
    const allQueries = this._huntAllQueries().filter(q => q.entityType === typeKey);

    // Check table availability (cached per session)
    if (!this._huntTableCache) {
        try {
            const resp = await this.kql('.show tables | project TableName');
            this._huntTableCache = new Set((resp?.rows || []).map(r => r.TableName));
        } catch (e) {
            this._huntTableCache = new Set();
        }
    }
    // Tag each query with availability
    for (const q of allQueries) {
        q._tableAvailable = this._huntTableCache.has(q.table);
    }
    // Sort: available first, then by category
    allQueries.sort((a, b) => {
        if (a._tableAvailable !== b._tableAvailable) return a._tableAvailable ? -1 : 1;
        return (a.category || '').localeCompare(b.category || '');
    });
    this._huntQueries = allQueries;
    this._huntResults = null;
},

/** Run a hunting query against the current detail entity */
async _runHuntingQuery(q) {
    if (!q || !this.detailItem) return;
    this._huntLoading = true;
    this._huntResults = null;

    try {
        // Resolve parameters from entity properties
        let kql = q.kqlTemplate;
        if (q.parameters) {
            for (const p of q.parameters) {
                const val = this._resolveHuntParam(p);
                kql = kql.replaceAll('[[' + p.name + ']]', (val || '').replace(/'/g, "\\'"));
            }
        }

        const resp = await this.kql(kql);
        if (resp) {
            this._huntResults = { label: q.label, columns: resp.columns, rows: resp.rows, queryId: q.id };
        } else {
            this._huntResults = { label: q.label, columns: [], rows: [], queryId: q.id };
        }
        // Store query in KQL viewer
        this.lastQuery = kql;
    } catch (e) {
        console.error('Hunting query failed:', e);
        this._huntResults = { label: q.label, columns: ['Error'], rows: [{ Error: String(e) }], queryId: q.id };
    } finally {
        this._huntLoading = false;
    }
},

/** Group hunting queries by category for template rendering */
_huntGrouped() {
    const groups = {};
    for (const q of this._huntQueries) {
        const cat = q.category || 'Other';
        if (!groups[cat]) groups[cat] = { category: cat, queries: [] };
        groups[cat].queries.push(q);
    }
    return Object.values(groups);
},

/** Resolve a hunt parameter from the current detail entity */
_resolveHuntParam(paramDef) {
    if (!this.detailItem || !paramDef) return '';
    // Try source field first, then fallback
    const val = this.detailItem[paramDef.source];
    if (val) return String(val).replace(/^"|"$/g, '');
    if (paramDef.fallback) {
        const fb = this.detailItem[paramDef.fallback];
        if (fb) return String(fb).replace(/^"|"$/g, '');
    }
    return '';
},

/** Map detail entity type to hunting query entityType key */
_huntEntityTypeKey() {
    const typeKey = this.detailTypeOverride || this.selectedType;
    // Direct match for entity browser types
    if (typeKey) return typeKey;
    // Graph mode — infer from entity properties
    const item = this.detailItem;
    if (!item) return null;
    if (item.UserPrincipalName || item._type === 'User') return 'user-account';
    if (item._type === 'ServicePrincipal') return 'service-account';
    if (item._type === 'Group') return 'group';
    if (item._type === 'Application') return 'application';
    if (item._type === 'DirectoryRole') return 'access-role';
    if (item._type === 'VirtualMachine') return 'virtual-machine';
    return null;
},

/** Get all hunting queries: built-in + custom from localStorage */
_huntAllQueries() {
    const queries = [...this._huntBuiltInQueries()];
    try {
        const saved = localStorage.getItem('kustainer_hunting_queries');
        if (saved) {
            const custom = JSON.parse(saved);
            for (const q of custom) {
                if (!queries.find(qq => qq.id === q.id)) queries.push(q);
            }
        }
    } catch (e) { /* ignored */ }
    return queries;
},

/** Built-in hunting queries — same registry as Settings page */
_huntBuiltInQueries() {
    return [
        // ═══ USER ACCOUNT — Authentication ═══
        { id: 'builtin-account-failed-logons', entityType: 'user-account', label: 'Failed logon hosts', description: 'Hosts where this account had failed Windows logons', table: 'SecurityEvent', category: 'Authentication', builtIn: true, parameters: [{ name: 'Account_Name', source: 'DisplayName', fallback: 'UserPrincipalName' }], kqlTemplate: "SecurityEvent\n| where EventID == 4625\n| where AccountType == 'User'\n| where tolower(Account) contains tolower('[[Account_Name]]')\n| summarize FailCount=count(), FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated) by Computer\n| top 10 by FailCount desc" },
        { id: 'builtin-account-successful-logons', entityType: 'user-account', label: 'Successful logon hosts', description: 'Hosts where this account had successful Windows logons', table: 'SecurityEvent', category: 'Authentication', builtIn: true, parameters: [{ name: 'Account_Name', source: 'DisplayName', fallback: 'UserPrincipalName' }], kqlTemplate: "SecurityEvent\n| where EventID == 4624\n| where AccountType == 'User'\n| where tolower(Account) contains tolower('[[Account_Name]]')\n| summarize LogonCount=count(), FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated) by Computer, LogonTypeName\n| top 10 by LogonCount desc" },
        { id: 'builtin-account-signin-hosts', entityType: 'user-account', label: 'Entra sign-in devices', description: 'Devices this account signed into via Entra ID', table: 'SigninLogs', category: 'Authentication', builtIn: true, parameters: [{ name: 'Account_Name', source: 'UserPrincipalName', fallback: 'DisplayName' }], kqlTemplate: "SigninLogs\n| where UserPrincipalName contains '[[Account_Name]]'\n| extend Device = tostring(DeviceDetail.displayName), OS = tostring(DeviceDetail.operatingSystem), Browser = tostring(DeviceDetail.browser)\n| summarize SignIns=count(), FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated), Apps=make_set(AppDisplayName, 5) by Device, OS, Browser\n| top 10 by SignIns desc" },
        { id: 'builtin-account-rare-ips', entityType: 'user-account', label: 'IPs from rare locations', description: 'Sign-in IPs from locations this account rarely uses', table: 'SigninLogs', category: 'Authentication', builtIn: true, parameters: [{ name: 'UPN', source: 'UserPrincipalName', fallback: '' }], kqlTemplate: "let _allSignins = SigninLogs\n| where UserPrincipalName =~ '[[UPN]]';\nlet _locationCounts = _allSignins\n| extend City = tostring(LocationDetails.city), State = tostring(LocationDetails.state)\n| summarize Count=count() by Location, City, State, IPAddress;\nlet _total = toscalar(_allSignins | count);\n_locationCounts\n| extend PctOfActivity = round(100.0 * Count / _total, 1)\n| where PctOfActivity < 10\n| project IPAddress, Location, City, State, Count, PctOfActivity\n| sort by PctOfActivity asc\n| take 10" },
        // ═══ USER ACCOUNT — Alerts & Activity ═══
        { id: 'builtin-account-related-alerts', entityType: 'user-account', label: 'Related security alerts', description: 'Security alerts where this account is referenced as an entity', table: 'SecurityAlert', category: 'Alerts', builtIn: true, parameters: [{ name: 'Account_Name', source: 'DisplayName', fallback: 'UserPrincipalName' }], kqlTemplate: "SecurityAlert\n| summarize arg_max(TimeGenerated, *) by SystemAlertId\n| extend entities = todynamic(Entities)\n| mv-expand entities\n| where entities['Type'] == 'account' and entities['Name'] =~ '[[Account_Name]]'\n| project TimeGenerated, AlertName, AlertSeverity, Description, Status, ProviderName\n| sort by TimeGenerated desc\n| take 20" },
        { id: 'builtin-account-office-activity', entityType: 'user-account', label: 'Office 365 activity IPs', description: 'IP addresses used by this account in Office 365', table: 'OfficeActivity', category: 'Activity', builtIn: true, parameters: [{ name: 'UPN', source: 'UserPrincipalName', fallback: '' }], kqlTemplate: "OfficeActivity\n| where UserId =~ '[[UPN]]'\n| summarize Operations=make_set(Operation, 10), Count=count(), FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated) by ClientIP\n| sort by Count desc\n| take 10" },
        { id: 'builtin-account-new-resource', entityType: 'user-account', label: 'New resource access (UEBA)', description: 'Resources this account accessed for the first time', table: 'BehaviorAnalytics', category: 'Activity', builtIn: true, parameters: [{ name: 'Account_Name', source: 'DisplayName', fallback: 'UserPrincipalName' }], kqlTemplate: "BehaviorAnalytics\n| where ActionType == 'ResourceAccess'\n| where tobool(ActivityInsights.FirstTimeUserLoggedOnToDevice)\n| where UserName =~ '[[Account_Name]]'\n| project TimeGenerated, DestinationDevice, DevicesInsights, ActivityInsights\n| top 10 by TimeGenerated desc" },
        { id: 'builtin-account-services', entityType: 'user-account', label: 'Services created by account', description: 'Windows services created by this account (Event ID 7045)', table: 'Event', category: 'Activity', builtIn: true, parameters: [{ name: 'Account_Name', source: 'DisplayName', fallback: '' }], kqlTemplate: "Event\n| where EventID == 7045\n| extend EventDataParse = parse_xml(EventData)\n| extend ServiceName = tostring(EventDataParse.DataItem.EventData.Data[0]['#text']),\n    ImagePath = tostring(EventDataParse.DataItem.EventData.Data[1]['#text'])\n| where UserName has '[[Account_Name]]'\n| project TimeGenerated, Computer, ServiceName, ImagePath\n| top 10 by TimeGenerated desc" },
        // ═══ IP ADDRESS ═══
        { id: 'builtin-ip-assigned-host', entityType: 'ip-address', label: 'Host assigned with IP', description: 'Hosts reporting this IP via Heartbeat', table: 'Heartbeat', category: 'Resolution', builtIn: true, parameters: [{ name: 'IP_Address', source: 'Address', fallback: 'IPAddress' }], kqlTemplate: "Heartbeat\n| where ComputerIP == '[[IP_Address]]'\n| summarize arg_max(TimeGenerated, *) by Computer\n| project TimeGenerated, Computer, ComputerIP, OSType, OSName" },
        { id: 'builtin-ip-related-alerts', entityType: 'ip-address', label: 'Related security alerts', description: 'Security alerts referencing this IP address', table: 'SecurityAlert', category: 'Alerts', builtIn: true, parameters: [{ name: 'IP_Address', source: 'Address', fallback: 'IPAddress' }], kqlTemplate: "SecurityAlert\n| summarize arg_max(TimeGenerated, *) by SystemAlertId\n| extend entities = todynamic(Entities)\n| mv-expand entities\n| where entities['Type'] == 'ip' and entities['Address'] == '[[IP_Address]]'\n| project TimeGenerated, AlertName, AlertSeverity, Description, Status, ProviderName\n| sort by TimeGenerated desc\n| take 20" },
        { id: 'builtin-ip-signin-accounts', entityType: 'ip-address', label: 'Accounts signing in from IP', description: 'Most active accounts signing in from this IP', table: 'SigninLogs', category: 'Authentication', builtIn: true, parameters: [{ name: 'IP_Address', source: 'Address', fallback: 'IPAddress' }], kqlTemplate: "SigninLogs\n| where IPAddress == '[[IP_Address]]'\n| summarize SignIns=count(), Apps=make_set(AppDisplayName, 5) by UserPrincipalName, UserDisplayName\n| sort by SignIns desc\n| take 10" },
        { id: 'builtin-ip-azure-activity', entityType: 'ip-address', label: 'Azure activity from IP', description: 'Azure management operations from this IP', table: 'AzureActivity', category: 'Activity', builtIn: true, parameters: [{ name: 'IP_Address', source: 'Address', fallback: 'IPAddress' }], kqlTemplate: "AzureActivity\n| where CallerIpAddress == '[[IP_Address]]'\n| summarize Count=count() by Caller, OperationNameValue, ActivityStatusValue\n| sort by Count desc\n| take 10" },
        { id: 'builtin-ip-dns-lookups', entityType: 'ip-address', label: 'DNS lookups for IP', description: 'Client IPs performing DNS lookups that resolved to this IP', table: 'DnsEvents', category: 'Network', builtIn: true, parameters: [{ name: 'IP_Address', source: 'Address', fallback: 'IPAddress' }], kqlTemplate: "DnsEvents\n| where IPAddresses has '[[IP_Address]]'\n| summarize Lookups=count(), FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated) by ClientIP, Name\n| sort by Lookups desc\n| take 10" },
        // ═══ HOST / VIRTUAL MACHINE ═══
        { id: 'builtin-host-related-alerts', entityType: 'virtual-machine', label: 'Related security alerts', description: 'Security alerts referencing this host', table: 'SecurityAlert', category: 'Alerts', builtIn: true, parameters: [{ name: 'HostName', source: 'Name', fallback: 'DisplayName' }], kqlTemplate: "SecurityAlert\n| summarize arg_max(TimeGenerated, *) by SystemAlertId\n| extend entities = todynamic(Entities)\n| mv-expand entities\n| where entities['Type'] == 'host' and entities['HostName'] =~ '[[HostName]]'\n| project TimeGenerated, AlertName, AlertSeverity, Description, Status, ProviderName\n| sort by TimeGenerated desc\n| take 20" },
        { id: 'builtin-host-processes', entityType: 'virtual-machine', label: 'Processes running on host', description: 'Active processes observed on this host (Event ID 4688)', table: 'SecurityEvent', category: 'Activity', builtIn: true, parameters: [{ name: 'HostName', source: 'Name', fallback: 'DisplayName' }], kqlTemplate: "SecurityEvent\n| where EventID == 4688\n| where Computer has '[[HostName]]'\n| summarize StartTime=min(TimeGenerated), EndTime=max(TimeGenerated) by Computer, Account, NewProcessName, CommandLine, ParentProcessName\n| top 10 by StartTime desc" },
        { id: 'builtin-host-account-changes', entityType: 'virtual-machine', label: 'User accounts created/deleted', description: 'Accounts created (4720) or deleted (4726) on this host', table: 'SecurityEvent', category: 'Activity', builtIn: true, parameters: [{ name: 'HostName', source: 'Name', fallback: 'DisplayName' }], kqlTemplate: "SecurityEvent\n| where EventID == 4720 or EventID == 4726\n| where AccountType == 'User'\n| where Computer contains '[[HostName]]'\n| project TimeGenerated, Computer, Activity, TargetAccount, SubjectAccount\n| sort by TimeGenerated desc\n| take 10" },
        { id: 'builtin-host-brute-force', entityType: 'virtual-machine', label: 'Brute force detection', description: 'Accounts with failed logons immediately followed by success', table: 'SecurityEvent', category: 'Authentication', builtIn: true, parameters: [{ name: 'HostName', source: 'Name', fallback: 'DisplayName' }], kqlTemplate: "let BRUTEFORCE_THRESHOLD = 10;\nSecurityEvent\n| where Computer has '[[HostName]]'\n| where AccountType == 'User'\n| extend Fails = (EventID == 4625), Success = (EventID == 4624)\n| extend Account = tolower(Account)\n| summarize SuccessPerMin=countif(Success), FailPerMin=countif(Fails) by Account, bin(TimeGenerated, 1m)\n| where FailPerMin > BRUTEFORCE_THRESHOLD and SuccessPerMin > 0\n| project TimeGenerated, Account, FailPerMin, SuccessPerMin\n| sort by FailPerMin desc\n| take 10" },
        { id: 'builtin-host-services', entityType: 'virtual-machine', label: 'Services created on host', description: 'New Windows services installed on this host (Event ID 7045)', table: 'Event', category: 'Activity', builtIn: true, parameters: [{ name: 'HostName', source: 'Name', fallback: 'DisplayName' }], kqlTemplate: "Event\n| where EventID == 7045\n| where Computer =~ '[[HostName]]'\n| extend EventDataParse = parse_xml(EventData)\n| extend ServiceName = tostring(EventDataParse.DataItem.EventData.Data[0]['#text']),\n    ImagePath = tostring(EventDataParse.DataItem.EventData.Data[1]['#text'])\n| project TimeGenerated, Computer, ServiceName, ImagePath\n| sort by TimeGenerated desc\n| take 10" },
        // ═══ PROCESS ═══
        { id: 'builtin-process-related-alerts', entityType: 'process', label: 'Related security alerts', description: 'Security alerts referencing this process ID', table: 'SecurityAlert', category: 'Alerts', builtIn: true, parameters: [{ name: 'ProcessId', source: 'ProcessId', fallback: '' }], kqlTemplate: "SecurityAlert\n| summarize arg_max(TimeGenerated, *) by SystemAlertId\n| extend entities = todynamic(Entities)\n| mv-expand entities\n| where entities['Type'] == 'process' and entities['ProcessId'] =~ '[[ProcessId]]'\n| project TimeGenerated, AlertName, AlertSeverity, Description, Status, ProviderName\n| sort by TimeGenerated desc\n| take 20" },
        { id: 'builtin-process-windows-hosts', entityType: 'process', label: 'Windows hosts with process', description: 'Windows hosts where this process was observed', table: 'SecurityEvent', category: 'Activity', builtIn: true, parameters: [{ name: 'ProcessName', source: 'ImageFile', fallback: 'Name' }], kqlTemplate: "SecurityEvent\n| where EventID == 4688\n| where NewProcessName has '[[ProcessName]]'\n| summarize FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated), Accounts=make_set(Account, 5) by Computer\n| top 10 by FirstSeen asc" },
        // ═══ FILE ═══
        { id: 'builtin-file-related-alerts', entityType: 'file', label: 'Related security alerts', description: 'Security alerts referencing this file', table: 'SecurityAlert', category: 'Alerts', builtIn: true, parameters: [{ name: 'FileName', source: 'Name', fallback: '' }], kqlTemplate: "SecurityAlert\n| summarize arg_max(TimeGenerated, *) by SystemAlertId\n| extend entities = todynamic(Entities)\n| mv-expand entities\n| where entities['Type'] == 'file' and entities['Name'] =~ '[[FileName]]'\n| project TimeGenerated, AlertName, AlertSeverity, Description, Status, ProviderName\n| sort by TimeGenerated desc\n| take 20" },
        { id: 'builtin-file-hosts-mentioned', entityType: 'file', label: 'Hosts where file was mentioned', description: 'Hosts where this file appeared in security events', table: 'SecurityEvent', category: 'Activity', builtIn: true, parameters: [{ name: 'FileName', source: 'Name', fallback: '' }], kqlTemplate: "SecurityEvent\n| where CommandLine contains '[[FileName]]' or ServiceFileName contains '[[FileName]]'\n| summarize FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated) by Computer\n| sort by FirstSeen desc\n| take 10" },
        // ═══ AZURE RESOURCE ═══
        { id: 'builtin-azresource-related-alerts', entityType: 'azure-resource', label: 'Related security alerts', description: 'Security alerts referencing this Azure resource', table: 'SecurityAlert', category: 'Alerts', builtIn: true, parameters: [{ name: 'ResourceId', source: 'Id', fallback: 'ResourceId' }], kqlTemplate: "SecurityAlert\n| summarize arg_max(TimeGenerated, *) by SystemAlertId\n| extend entities = todynamic(Entities)\n| mv-expand entities\n| where entities['Type'] == 'azure-resource' and entities['ResourceId'] =~ '[[ResourceId]]'\n| project TimeGenerated, AlertName, AlertSeverity, Description, Status, ProviderName\n| sort by TimeGenerated desc\n| take 20" },
        // ═══ SERVICE ACCOUNT ═══
        { id: 'builtin-sp-signin-activity', entityType: 'service-account', label: 'Service principal sign-ins', description: 'Recent sign-in activity for this service principal', table: 'AADServicePrincipalSignInLogs', category: 'Authentication', builtIn: true, parameters: [{ name: 'SP_Name', source: 'DisplayName', fallback: 'AppDisplayName' }], kqlTemplate: "AADServicePrincipalSignInLogs\n| where ServicePrincipalName =~ '[[SP_Name]]'\n| summarize SignIns=count(), Failures=countif(ResultType != '0'), FirstSeen=min(TimeGenerated), LastSeen=max(TimeGenerated), IPs=make_set(IPAddress, 5) by ResourceDisplayName, ResultType\n| sort by SignIns desc\n| take 20" },
        { id: 'builtin-sp-related-alerts', entityType: 'service-account', label: 'Related security alerts', description: 'Security alerts referencing this service principal', table: 'SecurityAlert', category: 'Alerts', builtIn: true, parameters: [{ name: 'SP_Name', source: 'DisplayName', fallback: '' }], kqlTemplate: "SecurityAlert\n| summarize arg_max(TimeGenerated, *) by SystemAlertId\n| where Entities has '[[SP_Name]]'\n| project TimeGenerated, AlertName, AlertSeverity, Description, Status, ProviderName\n| sort by TimeGenerated desc\n| take 20" },
    ];
},

/** Load ASIM authentication events for the current detail entity */
/** Build entity identity filter for ASIM queries */
_activityEntityFilter() {
    if (!this.detailItem) return '';
    const id = (this.detailItem.Id || this.detailItem.RoleId || this.detailItem.KeyId || '').replace(/"/g, '');
    const upn = (this.detailItem.UserPrincipalName || this.detailItem.DisplayName || '').replace(/"/g, '');
    let f = 'ActorUserId == "' + id + '"';
    if (upn) {
        f += ' or ActorUsername == "' + upn + '"';
        f += ' or TargetUserId == "' + id + '"';
        f += ' or TargetUsername == "' + upn + '"';
    }
    return f;
},

/** Build time filter clause from current range selection */
_activityTimeFilter() {
    const presets = { '1h': '1h', '24h': '24h', '7d': '7d', '30d': '30d' };
    if (presets[this._activityRange]) {
        return 'TimeGenerated >= ago(' + presets[this._activityRange] + ')';
    }
    // Custom range
    if (this._activityCustomFrom && this._activityCustomTo) {
        return 'TimeGenerated >= datetime("' + this._activityCustomFrom + '") and TimeGenerated <= datetime("' + this._activityCustomTo + '")';
    }
    if (this._activityCustomFrom) {
        return 'TimeGenerated >= datetime("' + this._activityCustomFrom + '")';
    }
    if (this._activityCustomTo) {
        return 'TimeGenerated <= datetime("' + this._activityCustomTo + '")';
    }
    return 'TimeGenerated >= ago(30d)';
},

/** Load or reload activity events with current range */
async _loadActivityEvents(forceReload) {
    if (!this.detailItem) return;
    const id = this.detailItem.Id || this.detailItem.RoleId || this.detailItem.KeyId || '';
    if (!id) return;
    if (!forceReload && id === this._activityEntityId) return;

    this._activityLoading = true;
    this._activityEvents = [];
    this._activityCount = 0;
    this._activityStats = {};
    this._activityEntityId = id;
    this._activityFilter = 'all';
    if (!forceReload) {
        this._activityRange = '30d';
        this._activityCustomOpen = false;
    }

    try {
        const ef = this._activityEntityFilter();
        const tf = this._activityTimeFilter();

        const q = 'ASimAuthenticationEventLogs'
            + ' | where (' + ef + ')'
            + ' | where ' + tf
            + ' | sort by TimeGenerated desc'
            + ' | take 500';

        const result = await this.kql(q);
        if (result?.rows) {
            this._activityEvents = result.rows;
            this._activityCount = result.rows.length;

            let success = 0, failure = 0, suspGeo = 0;
            const normalCountries = new Set(['AU', 'NZ', 'US', 'GB']);
            for (const ev of result.rows) {
                if (ev.EventResult === 'Success') success++;
                else failure++;
                if (ev.SrcGeoCountry && !normalCountries.has(ev.SrcGeoCountry)) suspGeo++;
            }
            this._activityStats = { success, failure, suspGeo };
        }

        // Compute histogram
        this._activityHisto = this._activityHistogram();

        // Total count for the range
        const countQ = 'ASimAuthenticationEventLogs'
            + ' | where (' + ef + ')'
            + ' | where ' + tf
            + ' | count';
        const countResult = await this.kql(countQ);
        if (countResult?.rows?.[0]?.Count) {
            this._activityCount = countResult.rows[0].Count;
        }
    } catch (e) {
        console.warn('Activity load failed (ASIM table may not exist):', e);
    }
    this._activityLoading = false;
},

/** Change time range and reload */
_activitySetRange(range) {
    this._activityRange = range;
    this._activityCustomOpen = range === 'custom';
    if (range !== 'custom') {
        this._loadActivityEvents(true);
    }
},

/** Apply custom date range */
_activityApplyCustom() {
    if (this._activityCustomFrom || this._activityCustomTo) {
        this._loadActivityEvents(true);
    }
},

/** Format timestamp as relative time */
_activityTimeAgo(ts) {
    if (!ts) return '';
    const d = new Date(ts);
    const now = new Date();
    const secs = Math.floor((now - d) / 1000);
    if (secs < 60) return 'just now';
    if (secs < 3600) return Math.floor(secs / 60) + 'm ago';
    if (secs < 86400) return Math.floor(secs / 3600) + 'h ago';
    if (secs < 604800) return Math.floor(secs / 86400) + 'd ago';
    return d.toLocaleDateString();
},

getDetailSections(item) {
    if (!item) return [];
    const typeKey = this.detailTypeOverride || this.selectedType;
    if (!typeKey) return [];
    const cl = this.categoryLabels[typeKey];
    const primaryTable = cl.nativeTypes[0].table;
    const sections = [];

    if (primaryTable === 'Resources') {
        const core = [];
        if (item.Name) core.push({ label: 'Name', value: item.Name });
        core.push({ label: 'Native Type', value: item.ResourceType || '' });
        if (item.Location) core.push({ label: 'Location', value: item.Location, filterable: true, filterField: 'Location' });
        if (item.ResourceGroup) core.push({ label: 'Resource Group', value: item.ResourceGroup, filterable: true, filterField: 'ResourceGroup' });
        if (item.SubscriptionId) core.push({ label: 'Subscription', value: item.SubscriptionId, filterable: true, filterField: 'SubscriptionId' });
        if (item.Kind) core.push({ label: 'Kind', value: item.Kind, filterable: true, filterField: 'Kind' });
        if (item.Id) core.push({ label: 'Resource ID', value: item.Id, copyable: true });
        if (core.length) sections.push({ title: 'Resource', fields: core });

        const sku = this._parseJson(item.Sku);
        if (sku && typeof sku === 'object') {
            sections.push({ title: 'SKU', fields: Object.entries(sku).map(([k, v]) => ({ label: k, value: String(v) })) });
        }

        const tags = this._parseJson(item.Tags);
        if (tags && typeof tags === 'object' && Object.keys(tags).length > 0) {
            sections.push({ title: 'Tags', fields: Object.entries(tags).map(([k, v]) => ({ label: k, value: String(v) })) });
        }

        const props = this._parseJson(item.Properties);
        if (props && typeof props === 'object') {
            const pf = [];
            for (const [k, v] of Object.entries(props)) {
                if (v === null || v === undefined || typeof v === 'object') continue;
                pf.push({ label: k, value: String(v) });
            }
            if (pf.length) sections.push({ title: 'Configuration', fields: pf.slice(0, 20) });
        }

    } else if (primaryTable === 'Users') {
        const id = [];
        if (item.DisplayName) id.push({ label: 'Display Name', value: item.DisplayName });
        if (item.UserPrincipalName) id.push({ label: 'UPN', value: item.UserPrincipalName });
        if (item.Mail) id.push({ label: 'Email', value: item.Mail });
        if (item.Id) id.push({ label: 'Object ID', value: item.Id, copyable: true });
        id.push({ label: 'Enabled', value: String(item.AccountEnabled) });
        if (item.UserType) id.push({ label: 'User Type', value: item.UserType, filterable: true, filterField: 'UserType' });
        id.push({ label: 'Native Type', value: 'Azure Microsoft EntraID User' });
        if (id.length) sections.push({ title: 'Identity', fields: id });

        const org = [];
        for (const [k, lbl] of [['JobTitle','Job Title'],['Department','Department'],['CompanyName','Company'],['OfficeLocation','Office'],['City','City'],['State','State'],['Country','Country']]) {
            if (item[k]) org.push({ label: lbl, value: item[k], filterable: k === 'Department' || k === 'Country', filterField: k });
        }
        if (org.length) sections.push({ title: 'Organization', fields: org });

        const dir = [];
        if (item.OnPremisesSyncEnabled !== null) dir.push({ label: 'AD Synced', value: String(item.OnPremisesSyncEnabled) });
        if (item.OnPremisesSamAccountName) dir.push({ label: 'SAM Account', value: item.OnPremisesSamAccountName });
        if (item.OnPremisesDomainName) dir.push({ label: 'Domain', value: item.OnPremisesDomainName });
        if (item.CreatedDateTime) dir.push({ label: 'Created', value: item.CreatedDateTime });
        if (item.UsageLocation) dir.push({ label: 'Usage Location', value: item.UsageLocation });
        if (dir.length) sections.push({ title: 'Directory', fields: dir });

    } else if (primaryTable === 'Groups') {
        const info = [];
        if (item.DisplayName) info.push({ label: 'Display Name', value: item.DisplayName });
        if (item.Description) info.push({ label: 'Description', value: item.Description });
        if (item.Mail) info.push({ label: 'Mail', value: item.Mail });
        if (item.Id) info.push({ label: 'Object ID', value: item.Id, copyable: true });
        info.push({ label: 'Security Enabled', value: String(item.SecurityEnabled), filterable: true, filterField: 'SecurityEnabled' });
        info.push({ label: 'Mail Enabled', value: String(item.MailEnabled) });
        if (item.Visibility) info.push({ label: 'Visibility', value: item.Visibility, filterable: true, filterField: 'Visibility' });
        info.push({ label: 'Native Type', value: 'Azure Microsoft Entra ID Group' });
        if (info.length) sections.push({ title: 'Group', fields: info });

    } else if (primaryTable === 'ResourceGroups') {
        const fields = [];
        if (item.Name) fields.push({ label: 'Name', value: item.Name });
        if (item.Location) fields.push({ label: 'Location', value: item.Location, filterable: true, filterField: 'Location' });
        if (item.SubscriptionId) fields.push({ label: 'Subscription', value: item.SubscriptionId, filterable: true, filterField: 'SubscriptionId' });
        if (item.ProvisioningState) fields.push({ label: 'State', value: item.ProvisioningState });
        if (item.Id) fields.push({ label: 'Resource ID', value: item.Id, copyable: true });
        fields.push({ label: 'Native Type', value: 'Azure Resource Group' });
        if (fields.length) sections.push({ title: 'Resource Group', fields });

    } else if (primaryTable === 'Credentials') {
        const identity = [];
        if (item.DisplayName) identity.push({ label: 'Credential Name', value: item.DisplayName, field: 'DisplayName' });
        if (item.CredentialType) identity.push({ label: 'Type', value: item.CredentialType, filterable: true, filterField: 'CredentialType' });
        if (item.KeyType) identity.push({ label: 'Key Type', value: item.KeyType, filterable: true, filterField: 'KeyType' });
        if (item.Usage) identity.push({ label: 'Usage', value: item.Usage, filterable: true, filterField: 'Usage' });
        if (item.KeyId) identity.push({ label: 'Key ID', value: item.KeyId, field: 'KeyId' });
        if (item.Thumbprint) identity.push({ label: 'Thumbprint', value: item.Thumbprint, field: 'Thumbprint' });
        identity.push({ label: 'Native Type', value: 'Identity Credential' });
        if (identity.length) sections.push({ title: 'Credential', fields: identity });

        const parent = [];
        if (item.ParentDisplayName) parent.push({ label: 'Parent Name', value: item.ParentDisplayName, field: 'ParentDisplayName' });
        if (item.ParentObjectType) parent.push({ label: 'Parent Type', value: item.ParentObjectType, filterable: true, filterField: 'ParentObjectType' });
        if (item.ParentObjectId) parent.push({ label: 'Parent Object ID', value: item.ParentObjectId, field: 'ParentObjectId' });
        if (parent.length) sections.push({ title: 'Owner', fields: parent });

        const expiry = [];
        if (item.StartDateTime) expiry.push({ label: 'Valid From', value: item.StartDateTime, field: 'StartDateTime' });
        if (item.EndDateTime) expiry.push({ label: 'Valid Until', value: item.EndDateTime, field: 'EndDateTime' });
        const _isExp = item.IsExpired;
        const _dte = item.DaysToExpiry;
        const _age = item.KeyAge;
        expiry.push({ label: 'Expired', value: String(_isExp), field: 'IsExpired', filterable: true, filterField: 'IsExpired',
            colorClass: _isExp === true ? 'text-red-600 font-semibold' : 'text-green-700' });
        if (_dte !== null) expiry.push({ label: 'Days to Expiry', value: String(_dte), field: 'DaysToExpiry',
            colorClass: _dte <= 0 ? 'text-red-600 font-semibold' : _dte < 30 ? 'text-amber-600 font-semibold' : _dte > 90 ? 'text-green-600' : '' });
        if (_age !== null) expiry.push({ label: 'Key Age (days)', value: String(_age), field: 'KeyAge',
            colorClass: _age > 365 ? 'text-red-600' : _age > 180 ? 'text-amber-600' : '' });
        if (expiry.length) sections.push({ title: 'Validity', fields: expiry });


    } else if (primaryTable === 'ASimAuthenticationEventLogs') {
        // Event Identity — first section, ID for filtering/correlation
        const eid = [];
        if (item._EventId) eid.push({ label: 'Event ID', value: item._EventId, field: '_EventId', filterable: true, filterField: '_EventId', copyable: true });
        if (item.TimeGenerated) eid.push({ label: 'Time', value: item.TimeGenerated, field: 'TimeGenerated' });
        if (eid.length) sections.push({ title: 'Event Identity', fields: eid });

        const event = [];
        if (item.EventType) event.push({ label: 'Event Type', value: item.EventType, field: 'EventType', filterable: true, filterField: 'EventType' });
        if (item.EventSubType) event.push({ label: 'Sub Type', value: item.EventSubType, field: 'EventSubType', filterable: true, filterField: 'EventSubType' });
        if (item.EventResult) event.push({ label: 'Result', value: item.EventResult, field: 'EventResult', filterable: true, filterField: 'EventResult' });
        if (item.EventResultDetails) event.push({ label: 'Reason', value: item.EventResultDetails, field: 'EventResultDetails', filterable: true, filterField: 'EventResultDetails' });
        if (item.EventSeverity) event.push({ label: 'Severity', value: item.EventSeverity, field: 'EventSeverity', filterable: true, filterField: 'EventSeverity' });
        if (item.LogonMethod) event.push({ label: 'Logon Method', value: item.LogonMethod, field: 'LogonMethod', filterable: true, filterField: 'LogonMethod' });
        if (item.LogonProtocol) event.push({ label: 'Protocol', value: item.LogonProtocol, field: 'LogonProtocol', filterable: true, filterField: 'LogonProtocol' });
        if (event.length) sections.push({ title: 'Authentication Event', fields: event });

        const actor = [];
        if (item.ActorUsername) actor.push({ label: 'Actor', value: item.ActorUsername, field: 'ActorUsername' });
        if (item.ActorUserId) actor.push({ label: 'Actor ID', value: item.ActorUserId, field: 'ActorUserId' });
        if (item.ActorUserType) actor.push({ label: 'Actor Type', value: item.ActorUserType, field: 'ActorUserType', filterable: true, filterField: 'ActorUserType' });
        if (actor.length) sections.push({ title: 'Actor', fields: actor });

        const target = [];
        if (item.TargetAppName) target.push({ label: 'Target App', value: item.TargetAppName, field: 'TargetAppName', filterable: true, filterField: 'TargetAppName' });
        if (item.TargetAppId) target.push({ label: 'Target App ID', value: item.TargetAppId, field: 'TargetAppId' });
        if (item.TargetUsername) target.push({ label: 'Target User', value: item.TargetUsername, field: 'TargetUsername' });
        if (item.TargetUserId) target.push({ label: 'Target User ID', value: item.TargetUserId, field: 'TargetUserId' });
        if (target.length) sections.push({ title: 'Target', fields: target });

        const source = [];
        if (item.SrcIpAddr) source.push({ label: 'Source IP', value: item.SrcIpAddr, field: 'SrcIpAddr', filterable: true, filterField: 'SrcIpAddr' });
        if (item.SrcGeoCountry) source.push({ label: 'Country', value: item.SrcGeoCountry, field: 'SrcGeoCountry', filterable: true, filterField: 'SrcGeoCountry' });
        if (item.SrcGeoCity) source.push({ label: 'City', value: item.SrcGeoCity, field: 'SrcGeoCity' });
        if (source.length) sections.push({ title: 'Source', fields: source });
    } else {
        // Generic: show all non-harvest fields
        const fields = [];
        for (const [k, v] of Object.entries(item)) {
            if (['HarvestTimestamp', 'HarvestRunId'].includes(k)) continue;
            if (v === null || v === undefined || v === '') continue;
            const isObj = typeof v === 'object';
            fields.push({ label: this._fieldLabel(k), value: isObj ? JSON.stringify(v) : String(v), field: k, isObject: isObj });
        }
        if (fields.length) sections.push({ title: 'Details', fields });
    }

    // Post-process: ensure every field has `field` (KQL column name) and `isObject`
    for (const section of sections) {
        for (const f of section.fields) {
            if (!f.field) {
                // Derive KQL field name: use filterField, or reverse-lookup from item keys
                f.field = f.filterField || this._reverseFieldName(item, f.label);
            }
            if (f.isObject === undefined) {
                const raw = item[f.field];
                f.isObject = raw !== null && raw !== undefined && typeof raw === 'object';
            }
        }
    }

    return sections;
},

getPropertiesKV(item) {
    if (!item) return [];
    const raw = item.Properties || item.properties;
    const props = this._parseJson(raw);
    if (props && typeof props === 'object') {
        return Object.entries(props)
            .filter(([, v]) => v !== null && v !== undefined)
            .map(([k, v]) => ({ key: k, value: v }));
    }
    return [];
},

_parseJson(val) {
    if (!val) return null;
    if (typeof val === 'object') return val;
    try { return JSON.parse(val); } catch { return null; }
},

};
