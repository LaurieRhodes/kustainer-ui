/* exported SGGraphEngine */
// Security Graph — Graph Engine
// KQL execution (JSON API), graph query builders (make-graph,
// graph-match, graph-shortest-paths), graph mode UI, entity pickers
// for source/target, and temporal event overlay.
//
// Merged into securityGraphApp() via spread operator.

const SGGraphEngine = {
// ═══════════════════════════════════════════════════════════════
// KQL EXECUTION (JSON API)
// ═══════════════════════════════════════════════════════════════
// ═══════════════════════════════════════════════════════════════
// GRAPH QUERY BUILDERS (make-graph / graph-match / graph-shortest-paths)
// ═══════════════════════════════════════════════════════════════

/** Unified vocabulary edge labels (GRAPH_EDGE_ARCHITECTURE.md) */
_graphUnifiedEdgeLabels: [
    'member_of', 'assigned_role', 'owns',
    'consents_to', 'delegates_to', 'authenticates_to',
    'uses_identity',
    'scope_contains',
    'attached_to', 'routes_to', 'exposes', 'filters',
],

/** Edge colour palette by relationship type */
_edgeRelColours: {
    member_of: '#22c55e',        // green
    assigned_role: '#ef4444',    // red
    owns: '#f97316',             // orange
    consents_to: '#3b82f6',      // blue
    delegates_to: '#8b5cf6',     // purple
    authenticates_to: '#06b6d4', // cyan
    uses_identity: '#7c3aed',    // violet
    scope_contains: '#d1d5db',   // gray
    attached_to: '#14b8a6',      // teal
    routes_to: '#0ea5e9',        // sky
    exposes: '#f43f5e',          // rose
    filters: '#a3e635',          // lime
},
_hiddenEdgeTypes: {},            // { edgeLabel: true } — edge types hidden via legend toggle

/** Return the active edge label set based on mode */
_activeEdgeLabels() {
    return this._graphUnifiedEdgeLabels;
},

/** Available graph planes for filtering (Unified mode) */
_graphPlanes: [
    { id: 'identity',   label: 'Identity',   icon: '🔐' },
    { id: 'network',    label: 'Network',     icon: '🌐' },
    { id: 'compute',    label: 'Compute',     icon: '🖥️' },
    { id: 'management', label: 'Management',  icon: '📋' },
],

/** Toggle a plane in the filter */
toggleGraphPlaneFilter(planeId) {
    const all = this._graphPlanes.map(p => p.id);
    if (!this.graphPlaneFilters) {
        this.graphPlaneFilters = all.filter(p => p !== planeId);
    } else if (this.graphPlaneFilters.includes(planeId)) {
        this.graphPlaneFilters = this.graphPlaneFilters.filter(p => p !== planeId);
        if (this.graphPlaneFilters.length === 0) this.graphPlaneFilters = null;
    } else {
        this.graphPlaneFilters = [...this.graphPlaneFilters, planeId];
        if (this.graphPlaneFilters.length === all.length) this.graphPlaneFilters = null;
    }
},

/** Load T2 synthetic node counts for the entity picker */
async _loadSynthCounts() {
    try {
        const res = await this.kql('UnifiedNodes() | where tier == "T2" | summarize count() by object_type');
        if (res?.rows) {
            const counts = {};
            for (const r of res.rows) counts[r.object_type] = r.count_;
            this._synthCounts = counts;
        }
    } catch { /* ignored */ }
},

/**
 * Build the unified edges let-statement for make-graph.
 * Normalises all 7 edge tables into: source (string), target (string), label (string)
 * Adds RBAC scope hierarchy containment edges for resource access resolution.
 * @param {string[]|null} edgeFilters — edge labels to include (null = all)
 * @returns {string} KQL let _edges = ...
 */
_buildEdgeUnion(edgeFilters) {
    const include = edgeFilters || this._graphUnifiedEdgeLabels;
    const dir = this._graphTraversalDirection().direction;
    let filters = '';

    // Edge label filter — adjust for direction
    if (include.length < this._graphUnifiedEdgeLabels.length) {
        let labels;
        if (dir === 'outbound') {
            labels = include; // forward only
        } else if (dir === 'inbound') {
            labels = include.map(l => 'rev_' + l); // reverse only
        } else {
            labels = include.flatMap(l => [l, 'rev_' + l]); // both
        }
        filters += '\n| where label in (' + labels.map(l => '"' + l + '"').join(', ') + ')';
    } else {
        // No label filter — still apply direction
        if (dir === 'outbound') {
            filters += '\n| where not(label startswith "rev_")';
        } else if (dir === 'inbound') {
            filters += '\n| where label startswith "rev_"';
        }
        // bidirectional: no filter, include everything
    }

    if (this.graphPlaneFilters && this.graphPlaneFilters.length < this._graphPlanes.length) {
        filters += '\n| where plane in (' + this.graphPlaneFilters.map(p => '"' + p + '"').join(', ') + ')';
    }
    return 'let _edges = UnifiedEdgesEnriched()\n| project source, target, label=relationship, weight, plane, attack_phase, controls, evidence' + filters + ';\n';
},

/**
 * Build the unified nodes let-statement for make-graph.
 * Normalises all entity and scope tables into: nodeId (string), name (string), type (string)
 * @returns {string} KQL let _nodes = ...
 */
_buildNodeUnion() {
    return 'let _nodes = union\n' +
            '  (UnifiedNodes()\n' +
            '    | extend _isResource = (source_table == "Resources")\n' +
            '    | project nodeId=id, name=label, type=iff(_isResource, "Resource", object_type), resourceType=iff(_isResource, object_type, "")),\n' +
            '  (LatestDirectoryRoles | distinct RoleId, RoleDisplayName\n' +
            '    | project nodeId=RoleId, name=RoleDisplayName, type="DirectoryRole", resourceType=""),\n' +
            '  (LatestManagementGroups | distinct Id, DisplayName\n' +
            '    | project nodeId=tolower(Id), name=DisplayName, type="ManagementGroup", resourceType=""),\n' +
            // Subscription scope nodes: prefer friendly name from MG children, fall back to path
            '  (LatestManagementGroups | where ChildType == "/subscriptions" and isnotempty(ChildId)\n' +
            '    | distinct ChildId, ChildDisplayName\n' +
            '    | project nodeId=tolower(ChildId), name=iff(isnotempty(ChildDisplayName), ChildDisplayName, ChildId), type="Scope", resourceType=""),\n' +
            '  (UnifiedNodes()\n' +
            '    | where source_table == "Resources"\n' +
            '    | extend _sub=tolower(strcat("/subscriptions/", tostring(properties.subscription))),\n' +
            '      _rg=tolower(strcat("/subscriptions/", tostring(properties.subscription), "/resourcegroups/", tostring(properties.resourceGroup)))\n' +
            '    | mv-expand _scope = pack_array(_sub, _rg) to typeof(string)\n' +
            '    | distinct _scope\n' +
            '    | project nodeId=_scope, name=_scope, type="Scope", resourceType=""),\n' +
            '  (datatable(nodeId:string, name:string, type:string, resourceType:string)["/", "Root (/)", "Scope", ""]);\n';
},

/**
 * Map high-level type names to node type strings used in _buildNodeUnion.
 * @param {string} categoryType — e.g. 'user-account', 'service-account', 'vm', etc.
 * @returns {string} graph node type string
 */
_graphNodeType(categoryType) {
    const map = {
        'user-account': 'User',
        'service-account': 'ServicePrincipal',
        'group': 'Group',
        'application': 'Application',
        'access-role': 'DirectoryRole',
        'identity-credential': 'Credential',
    };
    // Everything else (VMs, Storage, etc.) maps to "Resource"
    return map[categoryType] || 'Resource';
},

/**
 * Determine the natural traversal direction for the current graph source entity.
 * Identities naturally traverse outbound ("what can this identity reach?").
 * Resources naturally traverse inbound via rev_ edges ("who can reach this?").
 * @returns object with direction ('outbound'|'inbound'|'bidirectional'), icon, label, hint
 */
_graphTraversalDirection() {
    const type = this.graphSource?.type;
    if (!type) return { direction: 'outbound', icon: '→', label: 'Outbound', hint: '', auto: true };

    // Determine auto-detected direction
    const identityTypes = ['User', 'ServicePrincipal', 'Group', 'Application'];
    const resourceTypes = ['Resource'];
    let autoDir = 'bidirectional';
    if (identityTypes.includes(type)) autoDir = 'outbound';
    else if (resourceTypes.includes(type)) autoDir = 'inbound';

    // Apply override if set
    const dir = this.graphDirOverride || autoDir;

    const meta = {
        outbound:      { icon: '→', label: 'Outbound', hint: 'what can this entity reach?' },
        inbound:       { icon: '←', label: 'Inbound',  hint: 'who can reach this entity?' },
        bidirectional: { icon: '↔', label: 'Both',     hint: 'connections in both directions' },
    };
    const m = meta[dir] || meta.outbound;
    return { direction: dir, icon: m.icon, label: m.label, hint: m.hint, auto: !this.graphDirOverride };
},

/** Top risks from blast radius results — sorted by MaxRisk, deduped, top 15 */
_blastRadiusTopRisks() {
    if (this.graphMode !== 'blast-radius' || !this.graphResults.length) return [];
    return [...this.graphResults]
        .sort((a, b) => (b.MaxRisk || 0) - (a.MaxRisk || 0) || (a.Hops || 99) - (b.Hops || 99))
        .slice(0, 15);
},

/** Smart display name for graph entities — resolves scope paths and truncates GUIDs */
_riskDisplayName(item) {
    const name = item.Reachable || item.ReachableId || '';
    if (name.startsWith('/')) {
        const parts = name.split('/').filter(Boolean);
        const provIdx = parts.lastIndexOf('providers');
        if (provIdx >= 0 && parts.length > provIdx + 2) return parts[parts.length - 1];
        const rgIdx = parts.indexOf('resourceGroups');
        if (rgIdx >= 0 && parts.length > rgIdx + 1) return parts[rgIdx + 1];
        if (parts[0] === 'subscriptions' && parts.length >= 2) {
            const subPath = '/subscriptions/' + parts[1];
            return this._subNameCache?.[subPath.toLowerCase()] || ('sub:' + parts[1].slice(0, 8) + '…');
        }
        return parts[parts.length - 1];
    }
    // Truncate raw GUIDs
    if (/^[0-9a-f]{8}-[0-9a-f]{4}/.test(name) && name.length > 20) return name.slice(0, 13) + '…';
    return name.length > 28 ? name.slice(0, 26) + '…' : name;
},

/** Detailed type label for entities — shows ARM type for resources, object type otherwise */
_riskTypeLabel(item) {
    if (item.ResourceType) {
        const rt = item.ResourceType;
        const short = rt.split('/').pop();
        return short || item.Type || 'Unknown';
    }
    return item.Type || 'Unknown';
},

/** Parse edge types from the blast radius result into a human-readable path summary */
_riskEdgeSummary(item) {
    let edgeTypes = item.EdgeTypes;
    if (typeof edgeTypes === 'string') { try { edgeTypes = JSON.parse(edgeTypes); } catch { edgeTypes = null; } }
    if (!Array.isArray(edgeTypes)) return '';
    // Flatten nested arrays and deduplicate
    const flat = new Set();
    for (const e of edgeTypes) {
        if (Array.isArray(e)) e.forEach(x => flat.add(String(x).replace(/^rev_/, '')));
        else flat.add(String(e).replace(/^rev_/, ''));
    }
    flat.delete('');
    return [...flat].map(e => e.replace(/_/g, ' ')).join(' → ');
},

/** Open entity from blast radius as source in a new investigation tab */
_graphInvestigateInNewTab(id, name, type) {
    if (!id) return;
    const displayName = (name || id).slice(0, 20);
    this.newTab('🔍 ' + displayName, '🔍');
    this.$nextTick(() => {
        this.graphSource = { id, name: name || id, type: type || 'Unknown' };
    });
},

/** Cycle direction override: auto → outbound → inbound → both → auto */
_cycleGraphDirection() {
    const cycle = [null, 'outbound', 'inbound', 'bidirectional'];
    const idx = cycle.indexOf(this.graphDirOverride);
    this.graphDirOverride = cycle[(idx + 1) % cycle.length];
},

/**
 * Build a complete graph query.
 * @param {object} opts
 * @param {string} opts.sourceId       — entity ID of the source node
 * @param {string|null} opts.targetId  — entity ID of the target (shortest-path only)
 * @param {string|null} opts.targetType — graph node type filter (e.g. 'Resource')
 * @param {string|null} opts.targetResourceType — ARM resource type (e.g. 'microsoft.compute/virtualmachines')
 * @param {number} opts.maxDepth       — Kleene star upper bound (1–8)
 * @param {string} opts.mode           — 'all-paths' | 'shortest' | 'blast-radius'
 * @param {string[]|null} opts.edgeFilters — edge labels to include (null = all)
 * @returns {string} complete KQL query string
 */
_buildGraphQuery(opts) {
    const {
        sourceId,
        targetId = null,
        targetType = null,
        targetResourceType = null,
        maxDepth = 4,
        mode = 'all-paths',
        edgeFilters = null,
    } = opts;

    let q = '';
    q += this._buildEdgeUnion(edgeFilters);
    q += this._buildNodeUnion();

    const depth = Math.max(1, Math.min(8, maxDepth));

    if (mode === 'shortest' && targetId) {
        // Shortest path between two specific entities
        q += '_edges\n';
        q += '| make-graph source --> target with _nodes on nodeId\n';
        q += '| graph-shortest-paths (src)-[path*1..' + depth + ']->(dst)\n';
        q += '    where src.nodeId == "' + sourceId + '"\n';
        q += '      and dst.nodeId == "' + targetId + '"\n';
        q += '    project SourceId=src.nodeId, Source=coalesce(src.name, src.nodeId), SourceType=src.type,\n';
        q += '      TargetId=dst.nodeId, Target=coalesce(dst.name, dst.nodeId), TargetType=dst.type,\n';
        q += '      Hops=array_length(path), Path=path\n';
    } else if (mode === 'blast-radius') {
        // All reachable entities from source
        q += '_edges\n';
        q += '| make-graph source --> target with _nodes on nodeId\n';
        q += '| graph-match (src)-[path*1..' + depth + ']->(dst)\n';
        q += '    where src.nodeId == "' + sourceId + '"\n';
        if (targetType) {
            q += '      and dst.type == "' + targetType + '"\n';
        }
        if (targetResourceType) {
            q += '      and dst.resourceType == "' + targetResourceType + '"\n';
        }
        q += '    project Reachable=coalesce(dst.name, dst.nodeId), ReachableId=dst.nodeId,\n';
        q += '      Type=dst.type, ResourceType=coalesce(dst.resourceType, ""), Hops=array_length(path), Path=path\n';
        q += '| mv-apply edge = Path on (summarize _maxW = max(toreal(edge.weight)), _labels = make_set(edge.label))\n';
        q += '| summarize Hops=min(Hops), Paths=count(), MaxRisk=max(_maxW), EdgeTypes=make_set(_labels) by Reachable, ReachableId, Type, ResourceType\n';
        q += '| sort by MaxRisk desc, Hops asc, Reachable asc\n';
        q += '| take 500';
    } else {
        // All paths from source to target type
        q += '_edges\n';
        q += '| make-graph source --> target with _nodes on nodeId\n';
        q += '| graph-match (src)-[path*1..' + depth + ']->(dst)\n';
        q += '    where src.nodeId == "' + sourceId + '"\n';
        if (targetType) {
            q += '      and dst.type == "' + targetType + '"\n';
        }
        if (targetResourceType) {
            q += '      and dst.resourceType == "' + targetResourceType + '"\n';
        }
        if (targetId) {
            q += '      and dst.nodeId == "' + targetId + '"\n';
        }
        q += '    project SourceId=src.nodeId, Source=coalesce(src.name, src.nodeId), SourceType=src.type,\n';
        q += '      TargetId=dst.nodeId, Target=coalesce(dst.name, dst.nodeId), TargetType=dst.type,\n';
        q += '      Hops=array_length(path), Path=path\n';
        q += '| sort by Hops asc, Target asc\n';
        q += '| take 500';
    }

    return q;
},

/**
 * Probe whether make-graph is supported on the connected ADX cluster.
 * Caches result in graphSupported.
 * @returns {Promise<boolean>}
 */
async _probeGraphSupport() {
    if (this.graphSupported !== null) return this.graphSupported;
    try {
        const probe = 'datatable(s:string, t:string)[' +
            '"a","b"] | make-graph s --> t | graph-match (n1)-[e]->(n2) ' +
            'project s=n1.s, t=n2.s | take 1';
        await this.kql(probe);
        this.graphSupported = true;
    } catch (e) {
        const msg = String(e.message || e).toLowerCase();
        if (msg.includes('make-graph') || msg.includes('make_graph') ||
            msg.includes('graph-match') || msg.includes('graph_match') ||
            msg.includes('unknown') || msg.includes('not supported')) {
            this.graphSupported = false;
        } else {
            // Some other error — assume supported, let real query surface errors
            this.graphSupported = true;
        }
    }
    return this.graphSupported;
},

/**
 * Execute a graph query and return results.
 * Sets lastQuery for KQL viewer. Sets errorMsg on failure.
 * @param {object} opts — same as _buildGraphQuery
 * @returns {Promise<object[]>} rows
 */
async runGraphQuery(opts) {
    // Clear insight results when running a graph query
    this.insightResults = [];
    this.insightColumns = [];
    this.activeInsight = null;

    const supported = await this._probeGraphSupport();
    if (!supported) {
        this.errorMsg = 'Graph operators (make-graph) are not supported on this ADX cluster. Requires ADX engine v11 or later.';
        return [];
    }

    const q = this._buildGraphQuery(opts);
    this.lastQuery = q;
    this.loading = true;
    this.errorMsg = '';
    this.graphResults = [];
    this.graphExpandedRow = null;
    this.graphVisPlanes = null; this._graphVisPlaneCounts = {}; this._graphExpansionTrail = []; this._graphExpansionCounter = 0;

    try {
        const result = await this.kql(q);
        if (result && result.rows) {
            this.graphResults = result.rows;
            // Resolve Unknown entity types and names from UnifiedNodes
            await this._resolveUnknownEntities();
            // Ensure subscription display name cache for graph rendering
            await this._ensureSubNameCache();
            // Re-render visual if active
            if (this.graphViewMode === 'visual') {
                this.$nextTick(() => this._renderGraphVis());
            }
            // Update report run stats if loaded from a saved report
            if (this.loadedReportId && result.rows.length > 0) {
                fetch('/api/reports/' + this.loadedReportId + '/run-stats', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ count: result.rows.length }),
                }).catch(() => {});
            }
            return result.rows;
        }
        return [];
    } catch (e) {
        this.errorMsg = 'Graph query failed: ' + String(e.message || e);
        return [];
    } finally {
        this.loading = false;
    }
},

/**
 * Batch-resolve Unknown entities in graphResults using UnifiedNodes.
 * For blast-radius results where dst.type is empty (e.g. management group
 * scopes, role definitions not in nodes table), queries UnifiedNodes to
 * backfill Type and Reachable (display name).
 */
/** Load subscription display names from MG children (cached, one query) */
/** Show scope detail panel with role assignments and child info */
async _showScopeDetail(id, name, type) {
    const safeId = (id || '').replace(/"/g, '');
    const detail = { id: safeId, name: name || safeId, type: type || 'Scope', fullPath: safeId, roles: [], childSummary: '' };

    // Query role assignments on this scope
    try {
        const q = 'LatestRoleAssignments\n' +
            '| where tolower(Scope) == "' + safeId.toLowerCase() + '"\n' +
            '| join kind=leftouter (LatestRoleDefinitions | project RoleDefinitionId=Id, RoleName, AccessLevel) on $left.RoleDefinitionId == $right.RoleDefinitionId\n' +
            '| join kind=leftouter (UnifiedNodes() | project PrincipalId=id, PrincipalDisplay=label) on PrincipalId\n' +
            '| project PrincipalId, PrincipalDisplay=coalesce(PrincipalDisplay, PrincipalId), PrincipalType, RoleName, AccessLevel\n' +
            '| sort by AccessLevel asc, RoleName asc\n' +
            '| take 25';
        const r = await this.kql(q);
        if (r?.rows) detail.roles = r.rows;
    } catch (e) {
        console.warn('Scope role query failed:', e);
    }

    // Query child scope/resource counts
    try {
        const q2 = 'UnifiedEdges() | where relationship == "scope_contains" and tolower(source) == "' + safeId.toLowerCase() + '"\n' +
            '| count';
        const r2 = await this.kql(q2);
        const count = r2?.rows?.[0]?.Count || 0;
        if (count > 0) detail.childSummary = count + ' direct child' + (count > 1 ? 'ren' : '') + ' (scopes + resources)';
    } catch (e) {
        console.warn('Scope child count failed:', e);
    }

    this._scopeDetail = detail;
},

async _ensureSubNameCache() {
    if (this._subNameCache) return;
    this._subNameCache = {};
    try {
        const r = await this.kql('LatestManagementGroups | where ChildType == "/subscriptions" and isnotempty(ChildId) | distinct ChildId, ChildDisplayName');
        if (r?.rows) {
            for (const row of r.rows) {
                if (row.ChildId && row.ChildDisplayName) {
                    this._subNameCache[row.ChildId.toLowerCase()] = row.ChildDisplayName;
                }
            }
        }
    } catch (e) {
        console.warn('Sub name cache failed:', e);
    }
},

async _resolveUnknownEntities() {
    const unknowns = this.graphResults.filter(r =>
        !r.Type || r.Type === 'Unknown' || r.Type === '' || r.Type === 'null'
    );
    if (unknowns.length === 0) return;

    // Collect IDs to look up
    const ids = unknowns.map(r => r.ReachableId).filter(Boolean);
    if (ids.length === 0) return;

    try {
        const idList = ids.map(id => '"' + id.replace(/"/g, '') + '"').join(',');
        const q = 'UnifiedNodes() | where id in~ (' + idList + ') | project id, label, object_type';
        const r = await this.kql(q);
        if (!r?.rows?.length) return;

        // Build lookup map
        const lookup = {};
        for (const row of r.rows) {
            lookup[row.id?.toLowerCase()] = row;
        }

        // Backfill results
        for (const item of unknowns) {
            const match = lookup[item.ReachableId?.toLowerCase()];
            if (match) {
                const objType = match.object_type || '';
                // Map object_type to our type system
                if (objType.includes('/')) {
                    item.Type = 'Resource';
                    item.ResourceType = objType;
                } else if (objType) {
                    item.Type = objType;
                }
                if (match.label && match.label !== item.ReachableId) {
                    item.Reachable = match.label;
                }
            }
        }
    } catch (e) {
        console.warn('Failed to resolve unknown entities:', e);
    }

    // Direct table fallback: check LatestDirectoryRoles for remaining unknowns
    // (handles case where UnifiedNodes stored function hasn't been updated yet)
    const stillUnknown = unknowns.filter(r =>
        !r.Type || r.Type === 'Unknown' || r.Type === '' || r.Type === 'null'
    );
    if (stillUnknown.length > 0) {
        try {
            const ids2 = stillUnknown.map(r => r.ReachableId).filter(Boolean);
            const idList2 = ids2.map(id => '"' + id.replace(/"/g, '') + '"').join(',');
            const q2 = 'LatestDirectoryRoles | where RoleId in (' + idList2 + ') | distinct RoleId, RoleDisplayName';
            const r2 = await this.kql(q2);
            if (r2?.rows?.length) {
                const dirLookup = {};
                for (const row of r2.rows) dirLookup[row.RoleId?.toLowerCase()] = row.RoleDisplayName;
                for (const item of stillUnknown) {
                    const name = dirLookup[item.ReachableId?.toLowerCase()];
                    if (name) {
                        item.Type = 'DirectoryRole';
                        item.Reachable = name;
                    }
                }
            }
        } catch (e) {
            console.warn('DirectoryRoles fallback failed:', e);
        }
    }

    // Fallback: infer type from EdgeTypes for remaining unknowns
    for (const item of unknowns) {
        if (item.Type && item.Type !== 'Unknown' && item.Type !== '' && item.Type !== 'null') continue;
        let edgeTypes = item.EdgeTypes;
        if (typeof edgeTypes === 'string') { try { edgeTypes = JSON.parse(edgeTypes); } catch { edgeTypes = null; } }
        const flat = new Set();
        if (Array.isArray(edgeTypes)) {
            for (const e of edgeTypes) {
                if (Array.isArray(e)) e.forEach(x => flat.add(String(x).replace(/^rev_/, '')));
                else flat.add(String(e).replace(/^rev_/, ''));
            }
        }
        if (flat.has('assigned_role')) item.Type = 'Scope';
        else if (flat.has('member_of')) item.Type = 'Group';
        else if (flat.has('authenticates_to')) item.Type = 'Credential';
        else if (flat.has('uses_identity')) item.Type = 'ServicePrincipal';
        else if (flat.has('consents_to') || flat.has('delegates_to')) item.Type = 'Application';
    }
},

// ═══════════════════════════════════════════════════════════════
// GRAPH MODE UI
// ═══════════════════════════════════════════════════════════════

/** Switch to graph mode, optionally with a source entity from current context */
switchToGraphMode() {
    this.viewMode = 'graph';
    this.columnPickerOpen = false;
    this.kqlViewerOpen = false;
    // If a row is selected in table mode, use it as graph source
    if (this.detailItem && this.selectedType) {
        const item = this.detailItem;
        const nodeType = this._graphNodeType(this.detailTypeOverride || this.selectedType);
        const id = nodeType === 'Resource' ? (item.Id || '').toLowerCase() : (item.Id || item.RoleId || item.KeyId || '');
        const name = item.DisplayName || item.Name || item.RoleDisplayName || item.UserPrincipalName || id;
        if (id) {
            this.graphSource = { id, name, type: nodeType };
            this.graphSearchTerm = '';
        }
    }
},

/** Switch back to table mode */
switchToTableMode() {
    this.viewMode = 'table';
    this.graphEdgePickerOpen = false;
    this.graphPickerOpen = false;
},

// ═══════════════════════════════════════════════════════════════
// THREE-COLUMN ENTITY PICKER (mirrors FIND picker pattern)
// ═══════════════════════════════════════════════════════════════

/** Open the three-column entity picker for source or target */
_openGraphPicker(target) {
    this.graphPickerTarget = target;
    this.graphPickerSearch = '';
    this.graphPickerHover = null;
    this.graphPickerSubCat = null;
    this.graphPickerOpen = true;
    // Default to first category with entities
    const cats = this._graphPickerCategories();
    if (cats.length > 0 && !cats.find(c => c.type === this.graphPickerCat)) {
        this.graphPickerCat = cats[0].type;
    }
    this._loadGraphPickerEntities();
    this.$nextTick(() => {
        if (this.$refs.graphPickerSearchInput) this.$refs.graphPickerSearchInput.focus();
    });
},

/** Categories for the left column of the entity picker */
_graphPickerCategories() {
    // Use the same root category structure as the table FIND picker
    const cats = [];
    for (const root of this.rootCategoryOrder) {
        const subs = Object.entries(this.categoryLabels)
            .filter(([, cl]) => cl.root === root)
            .map(([key, cl]) => ({
                key, name: cl.name, icon: cl.icon,
                nativeTypes: cl.nativeTypes,
                count: this.typeCounts[key] || 0,
            }))
            .filter(s => s.count > 0);
        if (subs.length === 0) continue;
        const totalCount = subs.reduce((sum, s) => sum + s.count, 0);
        cats.push({
            type: 'root:' + root, icon: this._rootIcon(root), name: root,
            isResourceRoot: true, subs, count: totalCount,
        });
    }
    // T2 Synthetic categories
    {
        const synthetics = [
            { key: 'synth:PrivilegedIdentity', name: 'Privileged Identity', icon: '👑', objectType: 'PrivilegedIdentity' },
            { key: 'synth:ExternalIdentity',   name: 'External Identity',   icon: '🌍', objectType: 'ExternalIdentity' },
            { key: 'synth:ExposedEndpoint',     name: 'Exposed Endpoint',    icon: '🌐', objectType: 'ExposedEndpoint' },
            { key: 'synth:ServiceIdentity',     name: 'Service Identity',    icon: '🤖', objectType: 'ServiceIdentity' },
        ];
        const synthSubs = synthetics.map(s => ({
            ...s, count: this._synthCounts?.[s.objectType] || '?',
            isSynthetic: true,
        }));
        cats.push({
            type: 'root:Synthetic', icon: '🔷', name: 'Synthetic',
            isResourceRoot: true, subs: synthSubs,
            count: synthSubs.reduce((sum, s) => sum + (typeof s.count === 'number' ? s.count : 0), 0) || '?',
        });
    }
    return cats;
},

// Table-specific query templates for entity loading
_graphTableSpec: {
    'Users':             { idExpr: 'Id',          nameField: 'DisplayName',     graphType: 'User',             extra: ', UserPrincipalName, Enabled=AccountEnabled' },
    'ServicePrincipals': { idExpr: 'Id',          nameField: 'DisplayName',     graphType: 'ServicePrincipal', extra: ', AppId, ServicePrincipalType' },
    'Groups':            { idExpr: 'Id',          nameField: 'DisplayName',     graphType: 'Group' },
    'Applications':      { idExpr: 'Id',          nameField: 'DisplayName',     graphType: 'Application' },
    'DirectoryRoles':    { idExpr: 'RoleId',      nameField: 'RoleDisplayName', graphType: 'DirectoryRole',    distinct: 'RoleId, RoleDisplayName' },
    'Credentials':       { idExpr: 'KeyId',       nameField: 'DisplayName',     graphType: 'Credential' },
    'Resources':         { idExpr: 'tolower(Id)', nameField: 'Name',            graphType: 'Resource',         extra: ', ResourceType' },
},

/** Load entities for the selected category */
async _loadGraphPickerEntities() {
    this.graphPickerLoading = true;
    this.graphPickerItems = [];
    this.graphPickerHover = null;

    const cat = this._graphPickerCategories().find(c => c.type === this.graphPickerCat);
    if (!cat) { this.graphPickerLoading = false; return; }

    const safe = (this.graphPickerSearch || '').replace(/"/g, '').trim();

    // No subcategory selected — show subcategories list
    if (!this.graphPickerSubCat) {
        let subs = cat.subs || [];
        if (safe) {
            subs = subs.filter(s => s.name.toLowerCase().includes(safe.toLowerCase()));
        }
        this.graphPickerItems = subs.map(s => ({
            Id: '', Name: s.name, Type: '__SubCategory__',
            icon: s.icon, count: s.count, key: s.key,
            nativeTypes: s.nativeTypes,
        }));
        this.graphPickerLoading = false;
        return;
    }

    // T2 Synthetic subcategory — load from UnifiedNodes()
    if (this.graphPickerSubCat?.startsWith('synth:')) {
        const synthType = this.graphPickerSubCat.replace('synth:', '');
        try {
            let q = 'UnifiedNodes() | where tier == "T2" and object_type == "' + synthType + '"';
            if (safe) q += ' | where label contains "' + safe + '"';
            // ResolveId maps synthetic node to its underlying T1 ID for graph traversal
            q += ' | extend _resolveId = case(object_type == "PrivilegedIdentity", tostring(properties.principalId), object_type == "ExternalIdentity", tostring(properties.principalId), object_type == "ExposedEndpoint", tostring(properties.vmId), object_type == "ServiceIdentity", tostring(properties.spId), id)';
            q += ' | project Id=_resolveId, Name=label, Type="' + synthType + '"';
            q += ' | sort by Name asc | take 50';
            const res = await this.kql(q);
            this.graphPickerItems = res?.rows || [];
        } catch (e) {
            console.error('Synthetic entity load failed:', e);
            this.graphPickerItems = [];
        }
        this.graphPickerLoading = false;
        return;
    }

    // Subcategory selected — load entities from the appropriate table
    const cl = this.categoryLabels[this.graphPickerSubCat];
    if (!cl || !cl.nativeTypes.length) { this.graphPickerLoading = false; return; }

    const nt0 = cl.nativeTypes[0];
    const table = nt0.table;
    const spec = this._graphTableSpec[table];
    if (!spec) { this.graphPickerLoading = false; return; }

    try {
        let q = this._querySource(table) + this._dedupKql(table);

        // For Resources, filter by nativeType(s) from the subcategory
        if (table === 'Resources') {
            const types = cl.nativeTypes.map(nt => nt.nativeType).filter(Boolean);
            if (types.length === 1) {
                q += ' | where ResourceType =~ "' + types[0] + '"';
            } else if (types.length > 1) {
                q += ' | where ResourceType in~ (' + types.map(t => '"' + t + '"').join(',') + ')';
            }
        }

        if (spec.distinct) q += ' | distinct ' + spec.distinct;
        if (safe) q += ' | where ' + spec.nameField + ' contains "' + safe + '"';
        q += ' | project Id=' + spec.idExpr + ', Name=' + spec.nameField + ', Type="' + spec.graphType + '"' + (spec.extra || '');
        q += ' | sort by Name asc | take 50';

        const res = await this.kql(q);
        this.graphPickerItems = res?.rows || [];
    } catch (e) {
        console.error('Entity picker load failed:', e);
        this.graphPickerItems = [];
    }
    this.graphPickerLoading = false;
},

/** Select an entity from the picker (or drill into resource type) */
_selectGraphPickerEntity(entity) {
    // Subcategory drill-down: clicking a subcategory shows its entities
    if (entity.Type === '__SubCategory__') {
        this.graphPickerSubCat = entity.key;
        this.graphPickerSearch = '';
        this._loadGraphPickerEntities();
        return;
    }
    const selected = {
        id: entity.Id,
        name: entity.Name,
        type: entity.Type === 'Resource' ? 'Resource' : (entity.Type || this.graphPickerCat),
    };
    if (this.graphPickerTarget === 'source') {
        this.graphSource = selected;
    } else if (this.graphMode === 'shortest') {
        // Shortest path: set specific target entity
        this.graphTarget = selected;
        this.graphTargetType = null;
        this.graphTargetResourceType = null;
    } else {
        // All paths / blast radius: set target entity + type filter
        this.graphTarget = selected;
        this.graphTargetType = selected.type;
        this.graphTargetResourceType = entity.ResourceType || null;
    }
    this.graphPickerOpen = false;
},

/** Display label for the target pill button */
_graphTargetDisplay() {
    if (this.graphMode === 'shortest') {
        return this.graphTarget
            ? { active: true, icon: this._graphEntityIcon(this.graphTarget.type), label: this.graphTarget.name }
            : { active: false };
    }
    if (this.graphTarget) {
        return { active: true, icon: this._graphEntityIcon(this.graphTarget.type), label: this.graphTarget.name };
    }
    if (this.graphTargetResourceType) {
        // Find the subcategory name for this resource type
        const subEntry = Object.entries(this.categoryLabels).find(([, cl]) =>
            cl.nativeTypes.some(nt => nt.nativeType === this.graphTargetResourceType));
        const label = subEntry ? subEntry[1].name : this.graphTargetResourceType.split('/').pop();
        const icon = subEntry ? subEntry[1].icon : '📁';
        return { active: true, icon, label };
    }
    if (this.graphTargetType) {
        // Find the subcategory name for this type
        const spec = Object.entries(this._graphTableSpec).find(([, s]) => s.graphType === this.graphTargetType);
        const subEntry = spec ? Object.entries(this.categoryLabels).find(([, cl]) =>
            cl.nativeTypes.some(nt => nt.table === spec[0])) : null;
        const icon = subEntry ? subEntry[1].icon : this._graphEntityIcon(this.graphTargetType);
        const label = subEntry ? subEntry[1].name : this.graphTargetType;
        return { active: true, icon, label };
    }
    return { active: false };
},

/** Clear all target state */
_clearGraphTarget() {
    this.graphTarget = null;
    this.graphTargetType = null;
    this.graphTargetResourceType = null;
},

/** Select a type filter from the picker (all-paths/blast-radius) */
_selectGraphPickerType(type) {
    this.graphTargetType = type;
    this.graphTargetResourceType = null;
    this.graphTarget = null;
    this.graphPickerOpen = false;
},

/** Select a subcategory as a filter (for all-paths / blast-radius target) */
_selectGraphPickerSubCatFilter(subCatKey) {
    const cl = this.categoryLabels[subCatKey];
    if (!cl) return;
    const nt0 = cl.nativeTypes[0];
    const spec = this._graphTableSpec[nt0.table];
    if (spec) {
        this.graphTargetType = spec.graphType;
        // For Resources, also set the ARM resource type filter
        if (nt0.table === 'Resources' && nt0.nativeType) {
            this.graphTargetResourceType = nt0.nativeType;
        } else {
            this.graphTargetResourceType = null;
        }
    }
    this.graphTarget = null;
    this.graphPickerOpen = false;
},

/** Select a specific resource type filter (legacy) */
_selectGraphPickerResourceType(resourceType) {
    this.graphTargetType = 'Resource';
    this.graphTargetResourceType = resourceType;
    this.graphTarget = null;
    this.graphPickerOpen = false;
},

/** Load entity preview for right column when hovering a subcategory */
async _loadSubCategoryPreview(entity) {
    const key = entity.key;
    if (this._graphPickerResPreviewType === key) return;
    this._graphPickerResPreviewType = key;
    this._graphPickerResPreviewLoading = true;
    this._graphPickerResPreview = [];
    try {
        const nts = entity.nativeTypes || [];
        if (nts.length === 0) { this._graphPickerResPreviewLoading = false; return; }
        const table = nts[0].table;
        const spec = this._graphTableSpec[table];
        if (!spec) { this._graphPickerResPreviewLoading = false; return; }

        let q = this._querySource(table) + this._dedupKql(table);
        if (table === 'Resources') {
            const types = nts.map(nt => nt.nativeType).filter(Boolean);
            if (types.length === 1) q += ' | where ResourceType =~ "' + types[0] + '"';
            else if (types.length > 1) q += ' | where ResourceType in~ (' + types.map(t => '"' + t + '"').join(',') + ')';
        }
        if (spec.distinct) q += ' | distinct ' + spec.distinct;
        q += ' | project Id=' + spec.idExpr + ', Name=' + spec.nameField + ', Type="' + spec.graphType + '"';
        q += ' | sort by Name asc | take 15';
        const res = await this.kql(q);
        if (this._graphPickerResPreviewType === key) {
            this._graphPickerResPreview = res?.rows || [];
        }
    } catch (e) { console.error('Subcategory preview load failed:', e); }
    this._graphPickerResPreviewLoading = false;
},

/** Load actual resources for right-column preview when hovering a resource type */
async _loadResourceTypePreview(resourceType) {
    if (this._graphPickerResPreviewType === resourceType) return;
    this._graphPickerResPreviewType = resourceType;
    this._graphPickerResPreviewLoading = true;
    this._graphPickerResPreview = [];
    try {
        const safe = (resourceType || '').replace(/"/g, '');
        const q = this._querySource('Resources') + this._dedupKql('Resources') +
            ' | where ResourceType == "' + safe + '"' +
            ' | project Id=tolower(Id), Name, Type="Resource", ResourceType' +
            ' | sort by Name asc | take 20';
        const res = await this.kql(q);
        if (this._graphPickerResPreviewType === resourceType) {
            this._graphPickerResPreview = res?.rows || [];
        }
    } catch (e) {
        console.error('Resource preview load failed:', e);
    }
    this._graphPickerResPreviewLoading = false;
},

/** Go back from subcategory drill-down to root category list */
_graphPickerResourceBack() {
    this.graphPickerSubCat = null;
    this.graphPickerSearch = '';
    this._loadGraphPickerEntities();
},

/** Preview properties for the right column of the picker */
_graphPickerPreview(entity) {
    if (!entity) return [];
    // Resource type summary
    if (entity.Type === '__ResourceType__') {
        const props = [{ label: 'Resource Type', value: entity.Name }];
        if (entity.Count) props.push({ label: 'Count', value: String(entity.Count) });
        props.push({ label: 'Action', value: 'Click to browse resources' });
        return props;
    }
    const props = [];
    if (entity.Id) props.push({ label: 'ID', value: entity.Id });
    if (entity.ResourceType) props.push({ label: 'Resource Type', value: entity.ResourceType });
    if (entity.UserPrincipalName) props.push({ label: 'UPN', value: entity.UserPrincipalName });
    if (entity.Enabled !== undefined) props.push({ label: 'Enabled', value: String(entity.Enabled) });
    if (entity.AppId) props.push({ label: 'App ID', value: entity.AppId });
    if (entity.ServicePrincipalType) props.push({ label: 'SP Type', value: entity.ServicePrincipalType });
    return props.slice(0, 4);
},

/** Group search results by entity type for grouped dropdown display */
_groupedSearchResults(results) {
    if (!results || results.length === 0) return [];
    const order = ['User', 'ServicePrincipal', 'Group', 'Application', 'Resource'];
    const groups = {};
    for (const r of results) {
        const t = r.Type || 'Other';
        if (!groups[t]) groups[t] = [];
        groups[t].push(r);
    }
    return order
        .filter(t => groups[t])
        .map(t => ({ type: t, items: groups[t] }))
        .concat(
            Object.keys(groups)
                .filter(t => !order.includes(t))
                .map(t => ({ type: t, items: groups[t] }))
        );
},

/** Icon for graph entity type */
_graphEntityIcon(type) {
    const icons = { User: '👤', ServicePrincipal: '🤖', Group: '👥', Application: '📱',
                    Resource: '☁️', ResourceGroup: '📁', DirectoryRole: '🛡️',
                    Credential: '🔑', Scope: '📂', RoleDefinition: '📋', ManagementGroup: '🏢',
                    PrivilegedIdentity: '👑', ExposedEndpoint: '🌐', ServiceIdentity: '🤖' };
    return icons[type] || '📄';
},

/** Format a graph path array into a readable string */
_formatGraphPath(path) {
    if (!path) return '';
    // path is typically an array of edge objects from graph-match
    // Each edge has label property; in unified mode also weight + controls
    try {
        let edges = path;
        if (typeof path === 'string') {
            edges = JSON.parse(path);
        }
        if (Array.isArray(edges)) {
            return edges.map(e => {
                if (typeof e !== 'object' || e === null) return String(e);
                const label = e.label || e.relationship || '?';
                // In unified mode, show weight as risk indicator
                if (e.weight !== undefined) {
                    const w = parseFloat(e.weight);
                    return label + (w >= 0.8 ? ' 🔴' : w >= 0.5 ? ' 🟠' : w >= 0.3 ? ' 🟡' : w > 0 ? ' 🟢' : ' ⚪');
                }
                return label;
            }).join(' → ');
        }
        return String(path);
    } catch {
        return String(path);
    }
},

/** Extract max weight from a graph path (unified mode) */
_pathMaxWeight(path) {
    try {
        let edges = path;
        if (typeof path === 'string') edges = JSON.parse(path);
        if (!Array.isArray(edges)) return null;
        let max = 0;
        for (const e of edges) {
            if (e && e.weight !== undefined) max = Math.max(max, parseFloat(e.weight));
        }
        return max;
    } catch { return null; }
},

/** Count unprotected hops in a graph path (edges with empty controls array) */
_pathUnprotectedHops(path) {
    try {
        let edges = path;
        if (typeof path === 'string') edges = JSON.parse(path);
        if (!Array.isArray(edges)) return null;
        let count = 0;
        for (const e of edges) {
            if (e && (!e.controls || (Array.isArray(e.controls) && e.controls.length === 0))) count++;
        }
        return count;
    } catch { return null; }
},

/** Search entities for graph source input */
async searchGraphEntities() {
    const term = this.graphSearchTerm.trim();
    if (term.length < 2) { this.graphSearchResults = []; return; }
    this.graphSearchLoading = true;
    try {
        const safe = term.replace(/"/g, '');
        const q = 'union\n' +
            '  (' + this._querySource('Users') + this._dedupKql('Users') + ' | where DisplayName contains "' + safe + '" | project Id, Name=DisplayName, Type="User" | take 5),\n' +
            '  (' + this._querySource('ServicePrincipals') + this._dedupKql('ServicePrincipals') + ' | where DisplayName contains "' + safe + '" | project Id, Name=DisplayName, Type="ServicePrincipal" | take 5),\n' +
            '  (' + this._querySource('Groups') + this._dedupKql('Groups') + ' | where DisplayName contains "' + safe + '" | project Id, Name=DisplayName, Type="Group" | take 5),\n' +
            '  (' + this._querySource('Applications') + this._dedupKql('Applications') + ' | where DisplayName contains "' + safe + '" | project Id, Name=DisplayName, Type="Application" | take 5),\n' +
            '  (' + this._querySource('Resources') + this._dedupKql('Resources') + ' | where Name contains "' + safe + '" | project Id=tolower(Id), Name, Type="Resource" | take 5)\n' +
            '| take 15';
        const res = await this.kql(q);
        this.graphSearchResults = res?.rows || [];
        this.graphSearchOpen = true;
    } catch (e) {
        console.error('Entity search failed:', e);
        this.graphSearchResults = [];
    }
    this.graphSearchLoading = false;
},

/** Search entities for graph target input */
async searchGraphTargetEntities() {
    const term = this.graphTargetSearchTerm.trim();
    if (term.length < 2) { this.graphTargetSearchResults = []; return; }
    try {
        const safe = term.replace(/"/g, '');
        const q = 'union\n' +
            '  (' + this._querySource('Users') + this._dedupKql('Users') + ' | where DisplayName contains "' + safe + '" | project Id, Name=DisplayName, Type="User" | take 5),\n' +
            '  (' + this._querySource('ServicePrincipals') + this._dedupKql('ServicePrincipals') + ' | where DisplayName contains "' + safe + '" | project Id, Name=DisplayName, Type="ServicePrincipal" | take 5),\n' +
            '  (' + this._querySource('Groups') + this._dedupKql('Groups') + ' | where DisplayName contains "' + safe + '" | project Id, Name=DisplayName, Type="Group" | take 5),\n' +
            '  (' + this._querySource('Resources') + this._dedupKql('Resources') + ' | where Name contains "' + safe + '" | project Id=tolower(Id), Name, Type="Resource" | take 5)\n' +
            '| take 15';
        const res = await this.kql(q);
        this.graphTargetSearchResults = res?.rows || [];
        this.graphTargetSearchOpen = true;
    } catch (e) {
        this.graphTargetSearchResults = [];
    }
},

/** Select entity as graph source */
selectGraphSource(entity) {
    this.graphSource = { id: entity.Id, name: entity.Name, type: entity.Type };
    this.graphSearchTerm = '';
    this.graphSearchResults = [];
},

/** Select entity as graph target */
selectGraphTarget(entity) {
    this.graphTarget = { id: entity.Id, name: entity.Name, type: entity.Type };
    this.graphTargetSearchTerm = '';
    this.graphTargetSearchResults = [];
},

/** Security insight presets for Unified mode */
_securityInsightPresets: [
    { fn: 'InsightUncontrolledAdmins()', label: 'Uncontrolled Admin Access', desc: 'Admin RBAC with no enforced MFA or deny — report-only doesn\'t count' },
    { fn: 'InsightOwnershipKillChains()', label: 'Ownership Kill Chains', desc: 'App owners whose service principals have privileged RBAC' },
    { fn: 'InsightControlGaps()', label: 'No Enforced Controls', desc: 'Identity edges with no enforced CA policies (report-only only)' },
    { fn: 'InsightReportOnlyControls()', label: 'Report-Only Policies', desc: 'CA policies in audit mode — not yet enforcing' },
    { fn: 'InsightStaleCredentials()', label: 'Credential Hygiene', desc: 'Credential status: stale, expired, expiring soon, active' },
    { fn: 'InsightExposedEndpoints()', label: 'Exposed Endpoints', desc: 'VMs with public IPs — shows NSG rules, open ports, internet exposure' },
],

/** Run a security insight preset — switches to Table view and executes the stored function */
async runSecurityInsight(preset) {
    this.loading = true;
    this.errorMsg = '';
    this.graphResults = [];
    this.insightResults = [];
    this.insightColumns = [];
    this.activeInsight = preset.label;
    this.lastQuery = preset.fn;
    try {
        const result = await this.kql(preset.fn);
        if (result && result.columns) {
            this.insightColumns = result.columns;
            this.insightResults = result.rows || [];
        }
    } catch (e) {
        this.errorMsg = e.message || String(e);
    } finally {
        this.loading = false;
    }
},

/** Toggle an edge type in the graph filter */
toggleGraphEdgeFilter(label) {
    const allLabels = this._activeEdgeLabels();
    if (!this.graphEdgeFilters) {
        // Currently "all" — switching to individual: remove the clicked one
        this.graphEdgeFilters = allLabels.filter(l => l !== label);
    } else if (this.graphEdgeFilters.includes(label)) {
        this.graphEdgeFilters = this.graphEdgeFilters.filter(l => l !== label);
        if (this.graphEdgeFilters.length === 0) this.graphEdgeFilters = null; // reset to all
    } else {
        this.graphEdgeFilters = [...this.graphEdgeFilters, label];
        if (this.graphEdgeFilters.length === allLabels.length) this.graphEdgeFilters = null;
    }
},

/** Execute graph analysis with current panel settings */
async executeGraphQuery() {
    if (!this.graphSource) return;
    await this.runGraphQuery({
        sourceId: this.graphSource.id,
        targetId: this.graphTarget?.id || null,
        targetType: this.graphTargetType || null,
        targetResourceType: this.graphTargetResourceType || null,
        maxDepth: this.graphDepth,
        mode: this.graphMode,
        edgeFilters: this.graphEdgeFilters,
    });
},

/** Re-centre graph analysis on a different entity (pivot from results) */
_graphPivotEntity(id, name, type) {
    if (!id) return;
    this.graphSearchTerm = '';
    this.graphTarget = null;
    this.graphTargetSearchTerm = '';
    this.graphResults = [];
    this.graphExpandedRow = null;
    // Set source last — $watch triggers auto-execute
    this.graphSource = { id, name, type };
},

/** Expand a node into a target plane — adds edges/nodes to current graph */
async _graphExpandToPlane(planeId) {
    if (!this._ctxNode) return;
    const nodeId = this._ctxNode.id;
    const safe = nodeId.replace(/"/g, '');
    this._expandLoading = planeId;
    const expansionId = ++this._graphExpansionCounter;
    const expandNodeName = this._ctxNode.name || nodeId;
    try {
        // 1. Find edges touching this node in the target plane
        const edgeQ = 'UnifiedEdgesEnriched()'
            + ' | where plane == "' + planeId + '" and not(relationship startswith "rev_")'
            + ' | where source == "' + safe + '" or target == "' + safe + '"'
            + ' | project source, target, label=relationship, weight, plane, controls'
            + ' | take 200';
        const edgeRes = await this.kql(edgeQ);
        const newEdges = edgeRes?.rows || [];
        if (newEdges.length === 0) {
            this.errorMsg = 'No ' + planeId + ' edges from ' + (this._ctxNode.name || nodeId);
            return;
        }

        // 2. Collect unknown node IDs
        const existingIds = new Set((this._graphVisData?.nodes || []).map(n => n.id));
        const unknownIds = new Set();
        for (const e of newEdges) {
            if (!existingIds.has(e.source)) unknownIds.add(e.source);
            if (!existingIds.has(e.target)) unknownIds.add(e.target);
        }

        // 3. Look up names/types for new nodes
        const newNodes = [];
        if (unknownIds.size > 0) {
            const idList = Array.from(unknownIds).map(id => '"' + id.replace(/"/g, '') + '"').join(', ');
            const nodeQ = 'UnifiedNodes() | where id in (' + idList + ')'
                + ' | project id, label, object_type, tier';
            const nodeRes = await this.kql(nodeQ);
            for (const r of (nodeRes?.rows || [])) {
                newNodes.push({
                    id: r.id, name: r.label || r.id, type: r.object_type || 'Unknown',
                    tier: r.tier, _expanded: true, _expansionGroup: expansionId,
                });
                unknownIds.delete(r.id);
            }
            // Any still unknown — add as generic nodes
            for (const uid of unknownIds) {
                const parts = uid.split('/').filter(Boolean);
                const shortName = parts.length > 2 ? parts[parts.length - 1] : uid.slice(0, 30);
                newNodes.push({ id: uid, name: shortName, type: 'Unknown', _expanded: true, _expansionGroup: expansionId });
            }
        }

        // 4. Merge into existing vis data
        const data = this._graphVisData || { nodes: [], edges: [] };
        const nodeMap = new Map(data.nodes.map(n => [n.id, n]));
        for (const n of newNodes) {
            if (!nodeMap.has(n.id)) {
                nodeMap.set(n.id, n);
                data.nodes.push(n);
            }
        }
        const edgeSet = new Set(data.edges.map(e =>
            (typeof e.source === 'object' ? e.source.id : e.source) + '>'
            + (typeof e.target === 'object' ? e.target.id : e.target) + ':' + e.label
        ));
        for (const e of newEdges) {
            const key = e.source + '>' + e.target + ':' + e.label;
            if (!edgeSet.has(key)) {
                edgeSet.add(key);
                data.edges.push({
                    source: e.source, target: e.target, label: e.label,
                    weight: e.weight, plane: e.plane,
                    controls: e.controls, _expanded: true, _expansionGroup: expansionId,
                });
            }
        }

        // 5. Track breadcrumb
        this._graphExpansionTrail.push({
            id: expansionId, planeId, nodeId, nodeName: expandNodeName,
            edgeCount: newEdges.length, nodeCount: newNodes.length,
        });

        // 6. Re-render — normalize edge refs to string IDs for fresh simulation
        const cleanEdges = data.edges.map(e => ({
            ...e,
            source: typeof e.source === 'object' ? e.source.id : e.source,
            target: typeof e.target === 'object' ? e.target.id : e.target,
        }));
        const cleanNodes = data.nodes.map(n => ({
            id: n.id, name: n.name, type: n.type, tier: n.tier,
            fullPath: n.fullPath, _expanded: n._expanded, _expansionGroup: n._expansionGroup,
            _collapsedScopes: n._collapsedScopes,
        }));
        this._graphVisData = { nodes: cleanNodes, edges: cleanEdges };
        this.$nextTick(() => this._renderGraphVis(this._graphVisData));

    } catch (e) {
        this.errorMsg = 'Expand failed: ' + (e.message || String(e));
    } finally {
        this._expandLoading = null;
    }
},

/** Collapse a specific expansion, removing its nodes and edges */
_graphCollapseExpansion(expansionId) {
    if (!this._graphVisData) return;
    const data = this._graphVisData;

    // Remove edges from this expansion group
    data.edges = data.edges.filter(e => e._expansionGroup !== expansionId);

    // Find all still-connected node IDs
    const connectedIds = new Set();
    for (const e of data.edges) {
        connectedIds.add(typeof e.source === 'object' ? e.source.id : e.source);
        connectedIds.add(typeof e.target === 'object' ? e.target.id : e.target);
    }
    // Keep source node always
    if (this.graphSource?.id) connectedIds.add(this.graphSource.id);

    // Remove nodes from this expansion that are now orphaned
    data.nodes = data.nodes.filter(n =>
        n._expansionGroup !== expansionId || connectedIds.has(n.id)
    );

    // Remove from trail (and all later expansions that may depend on it)
    const idx = this._graphExpansionTrail.findIndex(t => t.id === expansionId);
    if (idx >= 0) {
        const laterIds = new Set(this._graphExpansionTrail.slice(idx).map(t => t.id));
        // Also remove edges/nodes from later expansions
        data.edges = data.edges.filter(e => !laterIds.has(e._expansionGroup));
        const connIds2 = new Set();
        for (const e of data.edges) {
            connIds2.add(typeof e.source === 'object' ? e.source.id : e.source);
            connIds2.add(typeof e.target === 'object' ? e.target.id : e.target);
        }
        if (this.graphSource?.id) connIds2.add(this.graphSource.id);
        data.nodes = data.nodes.filter(n => !n._expansionGroup || !laterIds.has(n._expansionGroup) || connIds2.has(n.id));
        this._graphExpansionTrail = this._graphExpansionTrail.slice(0, idx);
    }

    // Normalize and re-render
    const cleanEdges = data.edges.map(e => ({
        ...e,
        source: typeof e.source === 'object' ? e.source.id : e.source,
        target: typeof e.target === 'object' ? e.target.id : e.target,
    }));
    const cleanNodes = data.nodes.map(n => ({ ...n }));
    this._graphVisData = { nodes: cleanNodes, edges: cleanEdges };
    this.$nextTick(() => this._renderGraphVis(this._graphVisData));
},

/** Switch to table mode filtered to a specific entity from graph results */
_graphOpenInTable(id, name, graphType) {
    if (!id) return;
    // Reverse map graph type → categoryLabel key
    const reverseMap = {
        'User': 'user-account',
        'ServicePrincipal': 'service-account',
        'Group': 'group',
        'Application': 'application',
        'DirectoryRole': 'access-role',
        'Credential': 'identity-credential',
    };
    const typeKey = reverseMap[graphType];
    if (!typeKey || !this.categoryLabels[typeKey]) return;
    this.viewMode = 'table';
    this.graphEdgePickerOpen = false;
    this.selectedType = typeKey;
    const safeName = name.replace(/"/g, '');
    this.clauses = [{
        type: 'where',
        column: 'Display Name',
        field: 'DisplayName',
        kqlField: 'DisplayName',
        op: '==',
        opLabel: 'equals',
        value: safeName,
        values: [],
        displayValue: safeName,
        kql: 'DisplayName == "' + safeName + '"',
    }];
    this.$nextTick(() => this.search());
},

/** Open the detail panel for a graph node (query full row from source table) */
async _graphOpenDetail(id, name, type) {
    if (!id) return;
    const typeMap = {
        'User':             { key: 'user-account',       table: 'Users',            idField: 'Id' },
        'ServicePrincipal': { key: 'service-account',    table: 'ServicePrincipals', idField: 'Id' },
        'Group':            { key: 'group',              table: 'Groups',            idField: 'Id' },
        'Application':      { key: 'application',        table: 'Applications',      idField: 'Id' },
        'DirectoryRole':    { key: 'access-role',        table: 'DirectoryRoles',    idField: 'RoleId' },
        'Credential':       { key: 'identity-credential', table: 'Credentials',      idField: 'KeyId' },
        'Resource':         { key: null,                  table: 'Resources',         idField: 'Id', idTransform: 'tolower' },
        'ResourceGroup':    { key: 'resource-group',      table: 'ResourceGroups',   idField: 'Id', idTransform: 'tolower' },
        'Scope':            { key: null,                  table: null },
        'Subscription':     { key: null,                  table: null },
        'RoleDefinition':   { key: null,                  table: 'RoleDefinitions',  idField: 'Id', idTransform: 'tolower' },
        'ManagementGroup':  { key: null,                  table: 'ManagementGroups', idField: 'Id', idTransform: 'tolower' },
    };
    const spec = typeMap[type];
    if (!spec || !spec.table) {
        // Unknown type or Scope — probe multiple sources to resolve
        if (!type || type === 'Unknown' || type === 'Scope') {
            const safeId = id.replace(/"/g, '');

            // Probe 1: UnifiedNodes stored function
            try {
                const probe = 'UnifiedNodes() | where id == "' + safeId + '" or tolower(id) == "' + safeId.toLowerCase() + '" | take 1';
                const r = await this.kql(probe);
                if (r?.rows?.length > 0) {
                    const row = r.rows[0];
                    const resolvedType = row.object_type || row.type || 'Unknown';
                    const resolvedName = row.label || row.name || name;
                    let mappedType = resolvedType;
                    if (resolvedType.includes('/')) mappedType = 'Resource';
                    if (resolvedType === 'ResourceGroup') mappedType = 'ResourceGroup';
                    if (typeMap[mappedType]?.table) {
                        return this._graphOpenDetail(id, resolvedName, mappedType);
                    }
                }
            } catch (e) {
                console.warn('UnifiedNodes probe failed for', id, e);
            }

            // Probe 2: LatestDirectoryRoles (may not be in UnifiedNodes yet)
            try {
                const probe2 = 'LatestDirectoryRoles | where RoleId == "' + safeId + '" | distinct RoleId, RoleDisplayName | take 1';
                const r2 = await this.kql(probe2);
                if (r2?.rows?.length > 0) {
                    return this._graphOpenDetail(id, r2.rows[0].RoleDisplayName || name, 'DirectoryRole');
                }
            } catch (e) {
                console.warn('DirectoryRoles probe failed for', id, e);
            }

            // Probe 3: LatestRoleDefinitions (ARM RBAC roles)
            try {
                const probe3 = 'LatestRoleDefinitions | where Id == "' + safeId + '" or tolower(Id) == "' + safeId.toLowerCase() + '" | take 1';
                const r3 = await this.kql(probe3);
                if (r3?.rows?.length > 0) {
                    return this._graphOpenDetail(id, r3.rows[0].RoleName || name, 'RoleDefinition');
                }
            } catch (e) {
                console.warn('RoleDefinitions probe failed for', id, e);
            }

            // Scope/Subscription/ManagementGroup — show scope detail panel
            if (type === 'Scope' || type === 'Subscription' || type === 'ManagementGroup' ||
                safeId.startsWith('/')) {
                await this._showScopeDetail(id, name, type || 'Scope');
                return;
            }
        }
        return;
    }

    try {
        const safeId = id.replace(/"/g, '');
        let q = this._querySource(spec.table) + this._dedupKql(spec.table);
        if (spec.idTransform === 'tolower') {
            q += '\n| where tolower(' + spec.idField + ') == "' + safeId.toLowerCase() + '"';
        } else {
            q += '\n| where ' + spec.idField + ' == "' + safeId + '"';
        }
        q += '\n| take 1';
        const r = await this.kql(q);
        if (r && r.rows && r.rows.length > 0) {
            this.detailItem = r.rows[0];
            this.selectedRow = null;
            this.detailTab = 'overview';
            this._activityEntityId = null;
            this._detailRelationships = []; this._huntQueries = []; this._huntResults = null;
            // Resolve categoryLabel key for Resource types
            let typeKey = spec.key;
            if (!typeKey && type === 'Resource') {
                const rt = (r.rows[0].ResourceType || '').toLowerCase();
                typeKey = Object.entries(this.categoryLabels).find(([, cl]) =>
                    cl.nativeTypes.some(nt => nt.nativeType && nt.nativeType.toLowerCase() === rt)
                )?.[0] || null;
            }
            this.detailTypeOverride = typeKey || null;
            this.detailOpen = true;
        }
    } catch (e) {
        console.error('Graph detail query failed:', e);
    }
},

// ═══════════════════════════════════════════════════════════════
// TEMPORAL OVERLAY (T3 event nodes from Defender/Sentinel)
// ═══════════════════════════════════════════════════════════════

/** Toggle temporal event overlay on/off */
async _toggleTemporalOverlay() {
    this.temporalEnabled = !this.temporalEnabled;
    if (this.temporalEnabled) {
        // Auto-detect event connection on first enable
        if (!this.temporalConnectionId) {
            await this._detectTemporalConnection();
        }
        if (this.temporalConnectionId) {
            await this._loadTemporalEvents();
        }
    } else {
        // Clear overlay and re-render without events
        this.temporalEvents = [];
        this.temporalEventCount = 0;
        this.$nextTick(() => this._renderGraphVis());
    }
},

/** Auto-detect which connection has Defender/Sentinel event tables */
async _detectTemporalConnection() {
    try {
        const resp = await fetch('/api/connections/');
        if (!resp.ok) return;
        const conns = await resp.json();
        // Priority: Defender XDR > Sentinel > ADX/EventHouse with known tables
        const eventTables = ['SigninLogs', 'AADSignInEventsBeta', 'DeviceLogonEvents', 'AlertInfo'];

        // Check Defender XDR connections first
        for (const conn of conns) {
            if (conn.type === 'defender_xdr') {
                this.temporalConnectionId = conn.id;
                this.temporalTables = eventTables;
                return;
            }
        }
        // Check Sentinel / Log Analytics connections
        for (const conn of conns) {
            if (conn.type === 'sentinel' || conn.type === 'data_lake') {
                this.temporalConnectionId = conn.id;
                this.temporalTables = eventTables;
                return;
            }
        }
        // Fall back: check if local Kustainer has any event tables
        try {
            const r = await this.kql('.show tables | where TableName in ("SigninLogs", "DeviceLogonEvents", "AlertInfo") | project TableName');
            if (r && r.rows && r.rows.length > 0) {
                this.temporalConnectionId = this.connectionId || '_local';
                this.temporalTables = r.rows.map(row => row.TableName);
                return;
            }
        } catch { /* ignored */ }
        console.warn('No Defender/Sentinel event connection found');
    } catch (e) {
        console.warn('Failed to detect temporal connection:', e);
    }
},

/** Build KQL time predicate from temporalRange */
_temporalTimePredicate(timestampCol) {
    if (this.temporalRange === 'custom' && this.temporalFrom && this.temporalTo) {
        return `${timestampCol} between (datetime(${this.temporalFrom}) .. datetime(${this.temporalTo}))`;
    }
    const agoMap = { '1h': '1h', '6h': '6h', '24h': '24h', '7d': '7d', '30d': '30d' };
    const ago = agoMap[this.temporalRange] || '24h';
    return `${timestampCol} > ago(${ago})`;
},

/** Build KQL queries for T3 temporal events relevant to the current graph */
_buildTemporalQueries() {
    // Get all node IDs currently visible in the graph
    const nodeIds = new Set();
    if (this._graphVisData?.nodes) {
        for (const n of this._graphVisData.nodes) {
            if (n.id) nodeIds.add(n.id.toLowerCase());
            if (n.name) nodeIds.add(n.name.toLowerCase()); // UPN matching
        }
    }
    if (nodeIds.size === 0) return [];

    const queries = [];
    const timePred = this._temporalTimePredicate('Timestamp');

    // SigninLogs / AADSignInEventsBeta — User authenticates_to Application
    if (this.temporalTables.some(t => ['SigninLogs', 'AADSignInEventsBeta'].includes(t))) {
        const table = this.temporalTables.includes('SigninLogs') ? 'SigninLogs' : 'AADSignInEventsBeta';
        const userCol = table === 'SigninLogs' ? 'UserPrincipalName' : 'AccountUpn';
        const appCol = table === 'SigninLogs' ? 'AppDisplayName' : 'Application';
        const statusCol = table === 'SigninLogs' ? 'ResultType' : 'ErrorCode';
        queries.push({
            table,
            query: `${table} | where ${this._temporalTimePredicate(table === 'SigninLogs' ? 'TimeGenerated' : 'Timestamp')} | summarize EventCount=count(), LastSeen=max(${table === 'SigninLogs' ? 'TimeGenerated' : 'Timestamp'}), FailCount=countif(${statusCol} != 0) by SourceId=tolower(${userCol}), TargetName=${appCol} | where EventCount > 0 | top 200 by EventCount desc`,
            edgeVerb: 'authenticates_to',
            plane: 'identity',
            attackPhase: 'initial_access',
        });
    }

    // DeviceLogonEvents — User authenticates_to Device
    if (this.temporalTables.includes('DeviceLogonEvents')) {
        queries.push({
            table: 'DeviceLogonEvents',
            query: `DeviceLogonEvents | where ${timePred} | where ActionType == "LogonSuccess" | summarize EventCount=count(), LastSeen=max(Timestamp) by SourceId=tolower(AccountName), TargetName=DeviceName | where EventCount > 0 | top 200 by EventCount desc`,
            edgeVerb: 'authenticates_to',
            plane: 'compute',
            attackPhase: 'lateral_movement',
        });
    }

    // AlertInfo + AlertEvidence — Alerts attached to entities
    if (this.temporalTables.includes('AlertInfo')) {
        queries.push({
            table: 'AlertInfo',
            query: `AlertInfo | where ${timePred} | join kind=inner (AlertEvidence | project AlertId, EntityType, RemoteUrl, AccountUpn, DeviceName, FileName) on AlertId | summarize EventCount=count(), LastSeen=max(Timestamp) by AlertTitle=Title, Severity, SourceId=coalesce(AccountUpn, DeviceName, FileName, "unknown") | top 100 by LastSeen desc`,
            edgeVerb: 'alerts_on',
            plane: 'management',
            attackPhase: '',
        });
    }

    return queries;
},

/** Execute temporal queries and merge results into graph */
async _loadTemporalEvents() {
    if (!this.temporalConnectionId || !this._graphVisData) return;

    this.temporalLoading = true;
    this.temporalEvents = [];
    this.temporalEventCount = 0;

    try {
        const queries = this._buildTemporalQueries();
        const allEvents = [];

        for (const qDef of queries) {
            try {
                let result;
                if (this.temporalConnectionId === '_local' || this.temporalConnectionId === this.connectionId) {
                    result = await this.kql(qDef.query);
                } else {
                    // Query remote connection
                    const payload = { query: qDef.query, connection_id: this.temporalConnectionId };
                    const resp = await fetch('/api/query', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify(payload),
                    });
                    if (!resp.ok) continue;
                    const data = await resp.json();
                    if (!data.Tables || data.Tables.length === 0) continue;
                    const t = data.Tables[0];
                    const columns = t.Columns.map(c => c.ColumnName);
                    result = { rows: t.Rows.map(r => Object.fromEntries(columns.map((c, i) => [c, r[i]]))) };
                }
                if (!result?.rows?.length) continue;

                for (const row of result.rows) {
                    allEvents.push({
                        source: (row.SourceId || '').toLowerCase(),
                        target: row.TargetName || row.AlertTitle || 'unknown',
                        label: qDef.edgeVerb,
                        plane: qDef.plane,
                        attackPhase: qDef.attackPhase,
                        eventCount: row.EventCount || 1,
                        lastSeen: row.LastSeen,
                        failCount: row.FailCount || 0,
                        severity: row.Severity || '',
                        table: qDef.table,
                        temporal: true,
                    });
                }
            } catch (e) {
                console.warn('Temporal query failed for ' + qDef.table + ':', e);
            }
        }

        this.temporalEvents = allEvents;
        this.temporalEventCount = allEvents.length;

        // Re-render graph with temporal overlay
        this.$nextTick(() => this._renderGraphVis());
    } catch (e) {
        console.warn('Temporal overlay failed:', e);
    } finally {
        this.temporalLoading = false;
    }
},

};
