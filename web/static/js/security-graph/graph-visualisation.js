/* exported SGGraphVisualisation */
// Security Graph — Graph Visualisation (D3.js)
// Force-directed graph rendering: node colours, link styling,
// zoom/pan, node labels, cluster collapse, drag behaviour,
// tooltips, and KQL viewer modal.
//
// Merged into securityGraphApp() via spread operator.

const SGGraphVisualisation = {
// ═══════════════════════════════════════════════════════════════
// GRAPH VISUALISATION (D3.js)
// ═══════════════════════════════════════════════════════════════

/** Node colour palette by entity type */
_graphVisColour(type) {
    const colours = {
        User: '#3b82f6', ServicePrincipal: '#8b5cf6', Group: '#22c55e',
        Application: '#f59e0b', Resource: '#06b6d4', ResourceGroup: '#0d9488',
        DirectoryRole: '#ef4444', Credential: '#d97706', Scope: '#6b7280',
        RoleDefinition: '#64748b', ManagementGroup: '#7c3aed', Event: '#7c3aed',
    };
    return colours[type] || '#9ca3af';
},

/** Smart label for graph nodes — extracts last meaningful segment from scope paths */
_graphVisLabel(d) {
    const n = d.name || d.id || '';
    // Scope paths: /subscriptions/.../resourceGroups/.../providers/...
    if (n.startsWith('/')) {
        const parts = n.split('/').filter(Boolean);
        // Find last meaningful segment (skip provider namespaces like microsoft.compute)
        // Pattern: .../providers/Microsoft.Foo/type/name → show "name"
        // Pattern: .../resourceGroups/rgName → show "rgName"
        // Pattern: /subscriptions/guid → show "sub:guid[:8]"
        const provIdx = parts.lastIndexOf('providers');
        if (provIdx >= 0 && parts.length > provIdx + 2) {
            // Resource: show the last segment (resource name)
            return parts[parts.length - 1];
        }
        const rgIdx = parts.indexOf('resourceGroups');
        if (rgIdx >= 0 && parts.length > rgIdx + 1) {
            // Resource group
            return parts[rgIdx + 1];
        }
        if (parts[0] === 'subscriptions' && parts.length >= 2) {
            const subPath = '/subscriptions/' + parts[1];
            return this._subNameCache?.[subPath.toLowerCase()] || ('sub:' + parts[1].slice(0, 8));
        }
        // Fallback: last segment
        return parts[parts.length - 1];
    }
    // Normal names
    return n.length > 28 ? n.slice(0, 26) + '...' : n;
},

/** D3 symbol generator per entity type */
_graphVisSymbol(type) {
    const map = {
        User: d3.symbolCircle, ServicePrincipal: d3.symbolDiamond,
        Group: d3.symbolSquare, Application: d3.symbolTriangle,
        Resource: d3.symbolStar, DirectoryRole: d3.symbolCross,
        Credential: d3.symbolWye,
    };
    return d3.symbol().type(map[type] || d3.symbolCircle).size(200)();
},

/** Extract nodes and edges from graph results for D3 rendering */
_extractGraphData() {
    const nodes = new Map();
    const edges = [];
    const edgeSet = new Set();

    const addNode = (id, name, type, hops) => {
        if (!id) return;
        if (!nodes.has(id)) {
            nodes.set(id, { id, name: name || id, type: type || 'Unknown', hops });
        } else if (name && nodes.get(id).name === id) {
            nodes.get(id).name = name;
        }
    };

    const addEdge = (src, tgt, label, weight, controls, plane) => {
        if (!src || !tgt) return;
        const key = src + '>' + tgt + ':' + label;
        if (edgeSet.has(key)) return;
        edgeSet.add(key);
        edges.push({ source: src, target: tgt, label: label || '', weight: weight ?? null, controls: controls ?? null, plane: plane ?? null });
    };

    if (this.graphMode === 'blast-radius') {
        if (this.graphSource) {
            addNode(this.graphSource.id, this.graphSource.name, this.graphSource.type, 0);
        }
        for (const row of this.graphResults) {
            addNode(row.ReachableId, row.Reachable, row.Type, row.Hops);
            addEdge(this.graphSource?.id, row.ReachableId, row.Hops + ' hop' + (row.Hops > 1 ? 's' : ''));
        }
    } else {
        for (const row of this.graphResults) {
            addNode(row.SourceId, row.Source, row.SourceType, 0);
            addNode(row.TargetId, row.Target, row.TargetType);

            let pathArr = row.Path;
            if (typeof pathArr === 'string') {
                try { pathArr = JSON.parse(pathArr); } catch { pathArr = null; }
            }
            if (Array.isArray(pathArr) && pathArr.length > 0) {
                for (const edge of pathArr) {
                    if (edge && typeof edge === 'object') {
                        const s = edge.source || edge.Source;
                        const t = edge.target || edge.Target;
                        const l = edge.label || edge.Label || '';
                        const w = edge.weight !== undefined ? parseFloat(edge.weight) : null;
                        const c = edge.controls || null;
                        const p = edge.plane || null;
                        if (s) addNode(s, null, null);
                        if (t) addNode(t, null, null);
                        addEdge(s, t, l, w, c, p);
                    }
                }
            } else {
                addEdge(row.SourceId, row.TargetId, '');
            }
        }
    }

    // Clean up scope-path names for better display
    for (const node of nodes.values()) {
        if (node.name && node.name.startsWith('/')) {
            node.fullPath = node.name;
            const parts = node.name.split('/').filter(Boolean);
            const provIdx = parts.lastIndexOf('providers');
            if (provIdx >= 0 && parts.length > provIdx + 2) {
                // Management groups: /providers/Microsoft.Management/managementGroups/{name}
                const provType = (parts[provIdx + 1] + '/' + parts[provIdx + 2]).toLowerCase();
                if (provType === 'microsoft.management/managementgroups') {
                    node.name = parts[parts.length - 1];
                    if (!node.type || node.type === 'Unknown') node.type = 'ManagementGroup';
                } else {
                    node.name = parts[parts.length - 1];
                    if (!node.type || node.type === 'Unknown') node.type = 'Resource';
                }
            } else if (parts.indexOf('resourceGroups') >= 0) {
                node.name = parts[parts.indexOf('resourceGroups') + 1];
                if (!node.type || node.type === 'Unknown') node.type = 'Scope';
            } else if (parts[0] === 'subscriptions' && parts.length <= 2) {
                const subPath = '/' + parts.join('/');
                const cached = this._subNameCache?.[subPath.toLowerCase()];
                node.name = cached || ('sub:' + parts[1].slice(0, 8));
                if (!node.type || node.type === 'Unknown') node.type = 'Scope';
            } else {
                if (!node.type || node.type === 'Unknown') node.type = 'Scope';
            }
        }
    }

    // Infer Unknown types from edge relationships
    for (const e of edges) {
        const srcNode = nodes.get(e.source);
        const tgtNode = nodes.get(e.target);
        const label = (e.label || '').replace(/^rev_/, '');
        if (tgtNode && (!tgtNode.type || tgtNode.type === 'Unknown')) {
            if (label === 'member_of') tgtNode.type = 'Group';
            else if (label === 'authenticates_to') tgtNode.type = 'Credential';
            else if (label === 'assigned_role') tgtNode.type = 'RoleDefinition';
            else if (label === 'uses_identity') tgtNode.type = 'ServicePrincipal';
            else if (label === 'consents_to' || label === 'delegates_to') tgtNode.type = 'Application';
        }
        if (srcNode && (!srcNode.type || srcNode.type === 'Unknown')) {
            if (label === 'owns') srcNode.type = 'User';
            else if (label === 'uses_identity') srcNode.type = 'Resource';
        }
    }

    this._graphVisData = {
        nodes: Array.from(nodes.values()),
        edges: edges,
    };

    // Merge temporal overlay events if enabled
    if (this.temporalEnabled && this.temporalEvents.length > 0) {
        const tempNodes = this._graphVisData.nodes;
        const tempEdges = this._graphVisData.edges;
        const existingNodeIds = new Set(tempNodes.map(n => n.id?.toLowerCase()));
        const existingNodeNames = new Set(tempNodes.map(n => n.name?.toLowerCase()));

        for (const evt of this.temporalEvents) {
            // Match source by ID or name (UPN)
            const srcMatch = existingNodeIds.has(evt.source) || existingNodeNames.has(evt.source);
            if (!srcMatch) continue; // Only show events for entities already in the graph

            // Find the actual source node ID
            let srcId = evt.source;
            if (!existingNodeIds.has(srcId)) {
                const found = tempNodes.find(n => n.name?.toLowerCase() === evt.source);
                if (found) srcId = found.id;
                else continue;
            }

            // Create target event node if not already present
            const tgtId = 'event:' + evt.table + ':' + evt.target;
            if (!existingNodeIds.has(tgtId)) {
                tempNodes.push({
                    id: tgtId,
                    name: evt.target + (evt.eventCount > 1 ? ' (' + evt.eventCount + ')' : ''),
                    type: 'Event',
                    temporal: true,
                    table: evt.table,
                    severity: evt.severity,
                    lastSeen: evt.lastSeen,
                });
                existingNodeIds.add(tgtId);
            }

            // Add temporal edge
            const edgeKey = srcId + '>' + tgtId + ':' + evt.label;
            if (!edgeSet.has(edgeKey)) {
                edgeSet.add(edgeKey);
                tempEdges.push({
                    source: srcId,
                    target: tgtId,
                    label: evt.label,
                    weight: null,
                    controls: null,
                    plane: evt.plane,
                    temporal: true,
                    eventCount: evt.eventCount,
                    failCount: evt.failCount,
                    severity: evt.severity,
                });
            }
        }
    }

    return this._graphVisData;
},

/**
 * Post-process graph data to collapse scope_contains chains.
 * Removes scope_contains edges and any nodes that become orphaned.
 * Nodes that had scope children get a _collapsedScopes count for badge display.
 * @param {Object} data - { nodes: [], edges: [] }
 * @returns {Object} filtered { nodes: [], edges: [] }
 */
_collapseScopes(data) {
    if (!data?.nodes?.length) return data;

    // Separate scope_contains edges from everything else
    const scopeEdges = [];
    const keptEdges = [];
    for (const e of data.edges) {
        if (e.label === 'scope_contains') {
            scopeEdges.push(e);
        } else {
            keptEdges.push(e);
        }
    }
    if (scopeEdges.length === 0) return data;

    // Build set of node IDs that still have non-scope edges
    // Always include the queried source/target so their scope edges are preserved
    const connectedIds = new Set();
    if (this.graphSource?.id) connectedIds.add(this.graphSource.id.toLowerCase());
    if (this.graphTarget?.id) connectedIds.add(this.graphTarget.id.toLowerCase());
    for (const e of keptEdges) {
        const sid = typeof e.source === 'object' ? e.source.id : e.source;
        const tid = typeof e.target === 'object' ? e.target.id : e.target;
        connectedIds.add(sid);
        connectedIds.add(tid);
    }

    // Count collapsed scope children per node that is still connected
    // Walk scope edges: if source is connected but target is not, increment source's badge
    const scopeChildCount = {};
    const visited = new Set();
    const queue = [];

    // Find scope edges whose source is connected (these are exit points to scope hierarchy)
    for (const e of scopeEdges) {
        const sid = typeof e.source === 'object' ? e.source.id : e.source;
        const tid = typeof e.target === 'object' ? e.target.id : e.target;
        if (connectedIds.has(sid) && !connectedIds.has(tid)) {
            // Source is visible, target would be collapsed — count it
            if (!scopeChildCount[sid]) scopeChildCount[sid] = 0;
            scopeChildCount[sid]++;
            // Also queue the target to count its children recursively
            queue.push({ from: sid, nodeId: tid });
            visited.add(tid);
        }
    }

    // BFS through scope chains to count total collapsed descendants
    const scopeBySource = {};
    for (const e of scopeEdges) {
        const sid = typeof e.source === 'object' ? e.source.id : e.source;
        const tid = typeof e.target === 'object' ? e.target.id : e.target;
        if (!scopeBySource[sid]) scopeBySource[sid] = [];
        scopeBySource[sid].push(tid);
    }

    while (queue.length > 0) {
        const { from, nodeId } = queue.shift();
        const children = scopeBySource[nodeId] || [];
        for (const child of children) {
            if (!visited.has(child) && !connectedIds.has(child)) {
                visited.add(child);
                scopeChildCount[from] = (scopeChildCount[from] || 0) + 1;
                queue.push({ from, nodeId: child });
            }
        }
    }

    // Tag connected nodes with their collapsed scope counts
    for (const node of data.nodes) {
        if (scopeChildCount[node.id]) {
            node._collapsedScopes = scopeChildCount[node.id];
        }
    }

    // Keep only nodes that are still referenced by non-scope edges
    const keptNodes = data.nodes.filter(n => connectedIds.has(n.id));

    return { nodes: keptNodes, edges: keptEdges };
},

/** Toggle a plane's visibility in the render filter */
_toggleVisPlane(planeId) {
    if (!this.graphVisPlanes) {
        // Currently showing all — switch to showing all except this one
        this.graphVisPlanes = this._graphPlanes.map(p => p.id).filter(id => id !== planeId);
    } else if (this.graphVisPlanes.includes(planeId)) {
        this.graphVisPlanes = this.graphVisPlanes.filter(id => id !== planeId);
        // If all removed, reset to all visible
        if (this.graphVisPlanes.length === 0) this.graphVisPlanes = null;
    } else {
        this.graphVisPlanes = [...this.graphVisPlanes, planeId];
        // If all planes now visible, reset to null (all)
        if (this.graphVisPlanes.length >= this._graphPlanes.length) this.graphVisPlanes = null;
    }
    this.$nextTick(() => this._renderGraphVis());
},

/**
 * Cluster nodes by type to reduce visual noise.
 * Groups nodes of the same type (or type+resourceType for Resources)
 * into a single cluster node when a group has 3+ members.
 * Preserves: source entity, target entity, hub nodes, temporal nodes.
 */
_clusterByType(data) {
    if (!data?.nodes?.length || data.nodes.length <= 50) return data;

    const srcId = this.graphSource?.id?.toLowerCase();
    const tgtId = this.graphTarget?.id?.toLowerCase();

    // Build edge connectivity map to identify hub nodes
    const edgeCount = {};
    for (const e of data.edges) {
        const s = typeof e.source === 'object' ? e.source.id : e.source;
        const t = typeof e.target === 'object' ? e.target.id : e.target;
        edgeCount[s] = (edgeCount[s] || 0) + 1;
        edgeCount[t] = (edgeCount[t] || 0) + 1;
    }

    // Determine cluster key for each node
    const clusterKey = (n) => {
        const t = n.type || 'Unknown';
        if (t === 'Resource' && n.fullPath) {
            // Extract ARM resource type from path
            const parts = n.fullPath.split('/').filter(Boolean);
            const provIdx = parts.lastIndexOf('providers');
            if (provIdx >= 0 && parts.length > provIdx + 2) {
                return 'Resource:' + parts[provIdx + 1].toLowerCase() + '/' + parts[provIdx + 2].toLowerCase();
            }
        }
        if (t === 'Scope') return 'Scope';
        return t;
    };

    // Identify protected nodes (never cluster)
    const protectedIds = new Set();
    for (const n of data.nodes) {
        const nid = n.id?.toLowerCase();
        if (nid === srcId || nid === tgtId) { protectedIds.add(n.id); continue; }
        if (n.temporal) { protectedIds.add(n.id); continue; }
        if (n._isCluster) { protectedIds.add(n.id); continue; }
        if (n.hops === 0) { protectedIds.add(n.id); continue; }
        // Hub nodes: connected to 5+ edges stay individual
        if ((edgeCount[n.id] || 0) >= 5) { protectedIds.add(n.id); continue; }
    }

    // Group eligible nodes by cluster key
    const groups = {};
    for (const n of data.nodes) {
        if (protectedIds.has(n.id)) continue;
        const key = clusterKey(n);
        if (!groups[key]) groups[key] = [];
        groups[key].push(n);
    }

    // Build replacement map: nodeId → clusterId (only for groups with 3+ members)
    const replaceMap = {};
    const clusterNodes = [];
    for (const [key, members] of Object.entries(groups)) {
        if (members.length < 3) continue;

        const clusterId = 'cluster:' + key;
        // Skip if this cluster has been expanded by the user
        if (this._expandedClusters[clusterId]) continue;
        const typeParts = key.split(':');
        const displayType = typeParts[0];
        let displayName;
        if (typeParts.length > 1) {
            // Resource type: show short ARM type
            const armType = typeParts[1];
            const short = armType.split('/').pop();
            displayName = short + ' (' + members.length + ')';
        } else {
            displayName = displayType + 's (' + members.length + ')';
        }

        clusterNodes.push({
            id: clusterId,
            name: displayName,
            type: displayType,
            _isCluster: true,
            _clusterCount: members.length,
            _clusterMembers: members.map(m => m.id),
            hops: Math.min(...members.map(m => m.hops ?? 99)),
        });

        for (const m of members) {
            replaceMap[m.id] = clusterId;
        }
    }

    if (Object.keys(replaceMap).length === 0) return data;

    // Build new node list: keep protected + unclustered + add cluster nodes
    const clusteredIds = new Set(Object.keys(replaceMap));
    const newNodes = data.nodes.filter(n => !clusteredIds.has(n.id)).concat(clusterNodes);

    // Redirect edges and deduplicate
    const edgeSet = new Set();
    const newEdges = [];
    for (const e of data.edges) {
        let s = typeof e.source === 'object' ? e.source.id : e.source;
        let t = typeof e.target === 'object' ? e.target.id : e.target;
        s = replaceMap[s] || s;
        t = replaceMap[t] || t;
        if (s === t) continue; // self-loop after clustering
        const key = s + '>' + t + ':' + (e.label || '');
        if (edgeSet.has(key)) continue;
        edgeSet.add(key);
        newEdges.push({ ...e, source: s, target: t });
    }

    return { nodes: newNodes, edges: newEdges };
},

/** Expand a cluster node back into its individual members */
_expandCluster(clusterNode) {
    if (!clusterNode?._isCluster) return;
    this._expandedClusters[clusterNode.id] = true;
    this.$nextTick(() => this._renderGraphVis());
},

/**
 * Filter graph data to only show edges from visible planes.
 * Removes edges whose plane is not in the visible set, then removes orphaned nodes.
 * Edges with no plane (null) are always kept.
 */
_filterByPlane(data, visiblePlanes) {
    if (!visiblePlanes || !data?.edges?.length) return data;
    const planeSet = new Set(visiblePlanes);

    const keptEdges = data.edges.filter(e => !e.plane || planeSet.has(e.plane));

    const connectedIds = new Set();
    for (const e of keptEdges) {
        connectedIds.add(typeof e.source === 'object' ? e.source.id : e.source);
        connectedIds.add(typeof e.target === 'object' ? e.target.id : e.target);
    }
    // Always keep the source node even if it has no edges in visible planes
    if (this.graphSource?.id) connectedIds.add(this.graphSource.id);

    const keptNodes = data.nodes.filter(n => connectedIds.has(n.id));
    return { nodes: keptNodes, edges: keptEdges };
},

/** Render the D3 force-directed graph */
_renderGraphVis(preBuiltData) {
    if (typeof d3 === 'undefined') { console.error('D3.js not loaded'); return; }
    const container = this.$refs.graphVisContainer;
    const svg = this.$refs.graphVisSvg;
    if (!container || !svg) return;

    let data = preBuiltData || this._extractGraphData();
    if (this.graphCollapseScopes) {
        data = this._collapseScopes(data);
    }
    if (this.graphClusterNodes) {
        data = this._clusterByType(data);
    }

    // Compute per-plane edge counts (after scope collapse, before plane filter)
    const planeCounts = {};
    for (const e of (data.edges || [])) {
        if (e.plane) planeCounts[e.plane] = (planeCounts[e.plane] || 0) + 1;
    }
    this._graphVisPlaneCounts = planeCounts;

    // Apply render-level plane filter
    if (this.graphVisPlanes) {
        data = this._filterByPlane(data, this.graphVisPlanes);
    }

    // Apply edge type visibility filter (from legend toggles)
    const hiddenTypes = Object.keys(this._hiddenEdgeTypes).filter(k => this._hiddenEdgeTypes[k]);
    if (hiddenTypes.length > 0) {
        const hiddenSet = new Set(hiddenTypes);
        const keptEdges = data.edges.filter(e => {
            const baseLabel = (e.label || '').replace(/^rev_/, '');
            return !hiddenSet.has(baseLabel);
        });
        const connectedIds = new Set();
        for (const e of keptEdges) {
            connectedIds.add(typeof e.source === 'object' ? e.source.id : e.source);
            connectedIds.add(typeof e.target === 'object' ? e.target.id : e.target);
        }
        // Keep source entity even if orphaned
        if (this.graphSource?.id) connectedIds.add(this.graphSource.id);
        data = {
            nodes: data.nodes.filter(n => connectedIds.has(n.id)),
            edges: keptEdges,
        };
    }
    // Compute per-edge-type counts for legend
    const edgeTypeCounts = {};
    for (const e of (data.edges || [])) {
        const baseLabel = (e.label || '').replace(/^rev_/, '');
        if (baseLabel) edgeTypeCounts[baseLabel] = (edgeTypeCounts[baseLabel] || 0) + 1;
    }
    this._graphVisEdgeTypeCounts = edgeTypeCounts;

    if (!data.nodes.length) return;

    if (this._graphVisSim) { this._graphVisSim.stop(); this._graphVisSim = null; }
    d3.select(svg).selectAll('*').remove();

    const self = this;
    const width = container.clientWidth || 800;
    const height = container.clientHeight || 500;
    const svgSel = d3.select(svg).attr('viewBox', [0, 0, width, height]);

    const isUnified = true;

    // Edge weight colour scale (unified mode)
    const _relColours = self._edgeRelColours;
    const _edgeColour = (d) => {
        if (d.temporal) return '#7c3aed';
        const baseLabel = (d.label || '').replace(/^rev_/, '');
        return _relColours[baseLabel] || '#cbd5e1';
    };
    const _edgeWidth = (d) => {
        if (d.temporal) return 1.5;
        if (!isUnified || d.weight === null || d.weight === undefined) return 1.5;
        return 1 + d.weight * 3;
    };

    // Arrow markers — one per edge relationship colour
    const defs = svgSel.append('defs');
    const arrowColours = { default: '#cbd5e1' };
    if (isUnified) {
        for (const [rel, colour] of Object.entries(_relColours)) {
            arrowColours[rel] = colour;
        }
        arrowColours['temporal'] = '#7c3aed';
    }
    Object.entries(arrowColours).forEach(([key, fill]) => {
        defs.append('marker')
            .attr('id', 'graph-arrow-' + key)
            .attr('viewBox', '0 -5 10 10')
            .attr('refX', 20).attr('refY', 0)
            .attr('markerWidth', 6).attr('markerHeight', 6)
            .attr('orient', 'auto')
            .append('path').attr('d', 'M0,-4L10,0L0,4').attr('fill', fill);
    });
    const _arrowId = (d) => {
        if (d.temporal) return 'url(#graph-arrow-temporal)';
        if (!isUnified) return 'url(#graph-arrow-default)';
        const baseLabel = (d.label || '').replace(/^rev_/, '');
        if (arrowColours[baseLabel]) return 'url(#graph-arrow-' + baseLabel + ')';
        return 'url(#graph-arrow-default)';
    };

    const g = svgSel.append('g');

    const zoom = d3.zoom()
        .scaleExtent([0.1, 8])
        .on('zoom', (e) => g.attr('transform', e.transform));
    svgSel.call(zoom).on('click', () => { this._ctxMenuOpen = false; });
    this._graphVisZoom = zoom;

    const nodeCount = data.nodes.length;
    const linkDist = Math.max(60, Math.min(150, 600 / Math.sqrt(nodeCount)));

    const sim = d3.forceSimulation(data.nodes)
        .force('link', d3.forceLink(data.edges).id(d => d.id).distance(linkDist))
        .force('charge', d3.forceManyBody().strength(-300))
        .force('center', d3.forceCenter(width / 2, height / 2))
        .force('collision', d3.forceCollide().radius(25));
    this._graphVisSim = sim;

    const linkGroup = g.append('g').attr('class', 'links');
    const link = linkGroup.selectAll('line')
        .data(data.edges)
        .join('line')
        .attr('stroke', d => _edgeColour(d))
        .attr('stroke-width', d => _edgeWidth(d))
        .attr('marker-end', d => _arrowId(d))
        .attr('stroke-dasharray', d => d.temporal ? '5,3' : d._expanded ? '6,3' : null)
        .attr('stroke-opacity', d => {
            if (d.temporal) return 0.6;
            if (d.label === 'scope_contains' || d.label === 'rev_scope_contains') return 0.15;
            if (d.label && d.label.startsWith('rev_')) return 0.4;
            if (d.weight === null || d.weight === undefined) return 0.3;
            if (d.weight >= 0.8) return 1.0;
            if (d.weight >= 0.5) return 0.8;
            if (d.weight >= 0.3) return 0.5;
            return 0.25;
        });

    // Invisible wider hit targets for edge hover
    const linkHit = linkGroup.selectAll('.link-hit')
        .data(data.edges)
        .join('line')
        .attr('class', 'link-hit')
        .attr('stroke', 'transparent')
        .attr('stroke-width', 14)
        .style('cursor', 'pointer');

    // Edge hover popover (unified mode: show weight + controls)
    if (isUnified) {
        const tooltip = this.$refs.edgeTooltip;
        const tooltipContent = this.$refs.edgeTooltipContent;
        const container = this.$refs.graphVisContainer;
        const linkSel = link; // reference to visible links

        linkHit.on('mouseenter', function(event, d) {
            let html;

            if (d.temporal) {
                // Temporal event edge tooltip
                html = '<div class="flex items-center gap-2 mb-1">'
                    + '<span class="font-semibold text-violet-300">' + (d.label || 'event') + '</span>'
                    + '<span class="text-violet-400 font-mono font-bold">' + (d.eventCount || 0) + ' events</span>'
                    + '</div>';
                if (d.plane) html += '<div class="text-gray-400 text-[10px] mb-1">Plane: ' + d.plane + (d.attackPhase ? ' · ' + d.attackPhase : '') + '</div>';
                if (d.failCount > 0) html += '<div class="text-red-400 text-[10px]">⚠️ ' + d.failCount + ' failures</div>';
                if (d.severity) html += '<div class="text-amber-400 text-[10px]">Severity: ' + d.severity + '</div>';
            } else {
            // Standard edge tooltip
            const w = ((d.weight || 0) * 100).toFixed(0);
            const wClass = d.weight >= 0.8 ? 'text-red-400' : d.weight >= 0.5 ? 'text-orange-400' : d.weight >= 0.3 ? 'text-amber-400' : 'text-green-400';

            html = '<div class="flex items-center gap-2 mb-1">'
                + '<span class="font-semibold text-white">' + (d.label || '') + '</span>'
                + '<span class="' + wClass + ' font-mono font-bold">' + w + '%</span>'
                + '</div>';

            if (d.plane) html += '<div class="text-gray-400 text-[10px] mb-1">Plane: ' + d.plane + (d.attack_phase ? ' · ' + d.attack_phase : '') + '</div>';

            let controls = d.controls;
            if (typeof controls === 'string') { try { controls = JSON.parse(controls); } catch { controls = null; } }
            if (controls && Array.isArray(controls) && controls.length > 0) {
                html += '<div class="border-t border-gray-700 mt-1 pt-1">';
                html += '<div class="text-[10px] text-gray-400 font-semibold mb-0.5">Controls (' + controls.length + ')</div>';
                for (const c of controls.slice(0, 6)) {
                    const icon = c.effect === 'deny' ? '🚫' : c.effect === 'mfa_required' ? '🔐' : c.effect === 'internet_exposed' ? '⚠️' : c.effect === 'restricted' ? '🛡️' : '📋';
                    const evalBadge = c.evaluation === 'enforced'
                        ? '<span class="text-green-400">enforced</span>'
                        : '<span class="text-amber-400">report-only</span>';
                    html += '<div class="flex items-start gap-1 mt-0.5">'
                        + '<span>' + icon + '</span>'
                        + '<span class="flex-1">' + (c.name || c.id || c.effect || '?') + ' · ' + evalBadge + '</span>'
                        + '</div>';
                }
                if (controls.length > 6) html += '<div class="text-gray-500 text-[10px] mt-0.5">+' + (controls.length - 6) + ' more</div>';
                html += '</div>';
            } else {
                html += '<div class="text-[10px] text-amber-400 mt-1">⚠️ No controls</div>';
            }
            } // end else (non-temporal)

            tooltipContent.innerHTML = html;
            tooltip.classList.remove('hidden');

            const rect = container.getBoundingClientRect();
            let x = event.clientX - rect.left + 12;
            let y = event.clientY - rect.top - 10;
            if (x + 260 > rect.width) x = x - 280;
            if (y + 150 > rect.height) y = y - 120;
            tooltip.style.left = x + 'px';
            tooltip.style.top = y + 'px';

            // Highlight corresponding visible link
            const idx = data.edges.indexOf(d);
            linkSel.filter((_, i) => i === idx)
                .attr('stroke-width', dd => Math.max(_edgeWidth(dd) + 2, 4))
                .attr('stroke-opacity', 1);
        })
        .on('mousemove', function(event) {
            const rect = container.getBoundingClientRect();
            let x = event.clientX - rect.left + 12;
            let y = event.clientY - rect.top - 10;
            if (x + 260 > rect.width) x = x - 280;
            if (y + 150 > rect.height) y = y - 120;
            tooltip.style.left = x + 'px';
            tooltip.style.top = y + 'px';
        })
        .on('mouseleave', function(event, d) {
            tooltip.classList.add('hidden');
            const idx = data.edges.indexOf(d);
            linkSel.filter((_, i) => i === idx)
                .attr('stroke-width', dd => _edgeWidth(dd))
                .attr('stroke-opacity', null);
        });
    }

    const labelGroup = g.append('g').attr('class', 'edge-labels');
    const edgeLabel = labelGroup.selectAll('text')
        .data(data.edges)
        .join('text')
        .text(d => {
            let t = d.label;
            if (isUnified && d.weight !== null && d.weight !== undefined) {
                t += ' (' + (d.weight * 100).toFixed(0) + '%)';
            }
            return t;
        })
        .attr('font-size', '9px')
        .attr('fill', d => isUnified ? _edgeColour(d) : '#94a3b8')
        .attr('font-weight', d => isUnified && d.weight >= 0.8 ? '600' : '400')
        .attr('text-anchor', 'middle')
        .attr('dy', -4)
        .style('display', this.graphVisShowLabels && data.edges.length <= 50 ? null : 'none');

    const nodeGroup = g.append('g').attr('class', 'nodes');
    const node = nodeGroup.selectAll('g')
        .data(data.nodes)
        .join('g')
        .attr('cursor', 'pointer')
        .call(d3.drag()
            .on('start', (e, d) => { if (!e.active) sim.alphaTarget(0.3).restart(); d.fx = d.x; d.fy = d.y; })
            .on('drag', (e, d) => { d.fx = e.x; d.fy = e.y; })
            .on('end', (e, d) => { if (!e.active) sim.alphaTarget(0); d.fx = null; d.fy = null; })
        );

    node.append('path')
        .attr('d', d => self._graphVisSymbol(d.type))
        .attr('fill', d => self._graphVisColour(d.type))
        .attr('stroke', '#fff')
        .attr('stroke-width', 1.5);

    // T2 synthetic nodes: dashed outer ring (double border per Panel 4)
    node.filter(d => d.tier === 'T2')
        .append('circle')
        .attr('r', 14)
        .attr('fill', 'none')
        .attr('stroke', '#818cf8')
        .attr('stroke-width', 2)
        .attr('stroke-dasharray', '4,3');

    // T3 temporal event nodes: diamond shape + violet pulsing ring
    node.filter(d => d.temporal)
        .append('circle')
        .attr('r', 12)
        .attr('fill', 'none')
        .attr('stroke', '#7c3aed')
        .attr('stroke-width', 1.5)
        .attr('stroke-dasharray', '3,2')
        .attr('opacity', 0.6);

    // Expanded nodes (from expand-to-plane): subtle indigo ring
    node.filter(d => d._expanded && d.tier !== 'T2')
        .append('circle')
        .attr('r', 12)
        .attr('fill', 'none')
        .attr('stroke', '#a5b4fc')
        .attr('stroke-width', 1.5)
        .attr('stroke-dasharray', '3,3');

    // ── Label visibility: auto-hide at high node counts, respect manual toggle ──
    const _showLabels = this.graphVisShowLabels && data.nodes.length <= 40;
    const _labelSel = node.append('text')
        .text(d => self._graphVisLabel(d))
        .attr('font-size', d => (self.graphSource && d.id === self.graphSource.id) ? '11px' : '10px')
        .attr('font-weight', d => (self.graphSource && d.id === self.graphSource.id) ? 'bold' : 'normal')
        .attr('dx', 12)
        .attr('dy', 3)
        .attr('fill', '#374151')
        .attr('opacity', d => {
            if (!self.graphVisShowLabels) return 0; // manual override off
            if (self.graphSource && d.id === self.graphSource.id) return 1; // always show source
            return _showLabels ? 1 : 0;
        });

    // Show labels on hover when auto-hidden
    if (!_showLabels) {
        node.on('mouseenter.label', function() {
            d3.select(this).select('text').attr('opacity', 1);
        }).on('mouseleave.label', function(e, d) {
            const keep = (self.graphSource && d.id === self.graphSource.id);
            d3.select(this).select('text').attr('opacity', keep ? 1 : 0);
        });
    }

    // Collapsed scopes badge — shows count of hidden scope hierarchy nodes
    node.filter(d => d._collapsedScopes > 0)
        .append('circle')
        .attr('cx', -8).attr('cy', -10).attr('r', 7)
        .attr('fill', '#f59e0b').attr('stroke', '#fff').attr('stroke-width', 1);
    node.filter(d => d._collapsedScopes > 0)
        .append('text')
        .text(d => d._collapsedScopes)
        .attr('x', -8).attr('y', -7)
        .attr('font-size', '8px').attr('font-weight', 'bold')
        .attr('fill', '#fff').attr('text-anchor', 'middle');

    // ── Source node visual dominance: larger symbol + pulsing ring ──
    if (this.graphSource) {
        const srcSel = node.filter(d => d.id === self.graphSource.id);
        srcSel.select('path')
            .attr('d', d3.symbol().type(d3.symbolCircle).size(450)())
            .attr('stroke', '#1d4ed8')
            .attr('stroke-width', 3);
        // Outer glow ring
        srcSel.insert('circle', ':first-child')
            .attr('r', 18)
            .attr('fill', 'none')
            .attr('stroke', '#3b82f6')
            .attr('stroke-width', 2)
            .attr('stroke-opacity', 0.4);
    }

    if (this.graphMode === 'blast-radius') {
        node.select('path').attr('fill', d => {
            if (d.hops === 0) return '#1d4ed8';
            if (d.hops === 1) return '#ef4444';
            if (d.hops === 2) return '#f97316';
            if (d.hops === 3) return '#eab308';
            return '#22c55e';
        });
    }

    // ── Cluster nodes: larger symbol, teal ring, count badge ──
    const clusterSel = node.filter(d => d._isCluster);
    clusterSel.select('path')
        .attr('d', d3.symbol().type(d3.symbolSquare).size(400)());
    clusterSel.insert('circle', ':first-child')
        .attr('r', 16)
        .attr('fill', 'none')
        .attr('stroke', '#0d9488')
        .attr('stroke-width', 2)
        .attr('stroke-dasharray', '4,2');
    // Count badge
    clusterSel.append('circle')
        .attr('cx', 10).attr('cy', -10).attr('r', 8)
        .attr('fill', '#0d9488').attr('stroke', '#fff').attr('stroke-width', 1.5);
    clusterSel.append('text')
        .text(d => d._clusterCount > 99 ? '99+' : d._clusterCount)
        .attr('x', 10).attr('y', -7)
        .attr('font-size', '7px').attr('font-weight', 'bold')
        .attr('fill', '#fff').attr('text-anchor', 'middle');

    // Dashed ring for nodes added by expansion
    node.filter(d => d._expanded)
        .insert('circle', ':first-child')
        .attr('r', 14)
        .attr('fill', 'none')
        .attr('stroke', '#818cf8')
        .attr('stroke-width', 1.5)
        .attr('stroke-dasharray', '3,2')
        .attr('opacity', 0.7);

    // Tooltip on hover (show full path for scope nodes)
    node.append('title')
        .text(d => {
            if (d._isCluster) return d.name + ' — ' + d._clusterCount + ' ' + d.type + ' entities (click to browse, double-click to expand)';
            return (d.fullPath || d.name) + ' (' + d.type + ')';
        });

    // Hover highlight
    node.on('mouseenter', function() {
        d3.select(this).select('path').attr('stroke-width', 3).attr('stroke', '#1e40af');
    }).on('mouseleave', function(e, d) {
        const isSource = self.graphSource && d.id === self.graphSource.id;
        d3.select(this).select('path')
            .attr('stroke-width', isSource ? 3 : 1.5)
            .attr('stroke', isSource ? '#1d4ed8' : '#fff');
    });

    node.on('click', (e, d) => {
        e.stopPropagation();
        self._ctxMenuOpen = false;
        self._graphOpenDetail(d.id, d.name, d.type);
    });

    node.on('dblclick', (e, d) => {
        e.stopPropagation();
        if (d._isCluster) {
            self._expandCluster(d);
        } else {
            self._graphPivotEntity(d.id, d.name, d.type);
        }
    });

    node.on('contextmenu', function(e, d) {
        e.preventDefault();
        e.stopPropagation();
        const rect = self.$refs.graphVisContainer.getBoundingClientRect();
        self._ctxNode = { id: d.id, name: d.name || d.id, type: d.type };
        self._ctxPos = {
            x: e.clientX - rect.left,
            y: e.clientY - rect.top,
        };
        self._ctxMenuOpen = true;
    });

    sim.on('tick', () => {
        link
            .attr('x1', d => d.source.x).attr('y1', d => d.source.y)
            .attr('x2', d => d.target.x).attr('y2', d => d.target.y);
        linkHit
            .attr('x1', d => d.source.x).attr('y1', d => d.source.y)
            .attr('x2', d => d.target.x).attr('y2', d => d.target.y);
        edgeLabel
            .attr('x', d => (d.source.x + d.target.x) / 2)
            .attr('y', d => (d.source.y + d.target.y) / 2);
        node.attr('transform', d => 'translate(' + d.x + ',' + d.y + ')');
    });

    sim.on('end', () => self._graphVisZoomFit());
},

/** Zoom to fit all nodes */
_graphVisZoomFit() {
    const svg = this.$refs.graphVisSvg;
    if (!svg || !this._graphVisData?.nodes?.length) return;
    const svgSel = d3.select(svg);
    const g = svgSel.select('g');
    const bounds = g.node()?.getBBox();
    if (!bounds || bounds.width === 0) return;

    const container = this.$refs.graphVisContainer;
    const w = container?.clientWidth || 800;
    const h = container?.clientHeight || 500;
    const pad = 40;
    const scale = Math.min(
        (w - pad * 2) / bounds.width,
        (h - pad * 2) / bounds.height,
        2
    );
    const tx = w / 2 - (bounds.x + bounds.width / 2) * scale;
    const ty = h / 2 - (bounds.y + bounds.height / 2) * scale;

    svgSel.transition().duration(500)
        .call(this._graphVisZoom.transform, d3.zoomIdentity.translate(tx, ty).scale(scale));
},

/** Toggle edge label visibility */
_graphVisToggleLabels() {
    this.graphVisShowLabels = !this.graphVisShowLabels;
    const svg = this.$refs.graphVisSvg;
    if (!svg) return;
    // Toggle edge labels
    d3.select(svg).selectAll('.edge-labels text')
        .style('display', this.graphVisShowLabels ? null : 'none');
    // Toggle node labels (except source node which always shows)
    const srcId = this.graphSource?.id;
    d3.select(svg).selectAll('.node text')
        .attr('opacity', d => {
            if (!this.graphVisShowLabels) return 0;
            if (srcId && d.id === srcId) return 1;
            return 1;
        });
},

/** Export graph as PNG */
_graphVisExportPng() {
    const svg = this.$refs.graphVisSvg;
    if (!svg) return;
    const svgData = new XMLSerializer().serializeToString(svg);
    const canvas = document.createElement('canvas');
    const container = this.$refs.graphVisContainer;
    canvas.width = (container?.clientWidth || 800) * 2;
    canvas.height = (container?.clientHeight || 500) * 2;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    const img = new Image();
    img.onload = () => {
        ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
        const a = document.createElement('a');
        a.download = 'graph_' + new Date().toISOString().slice(0, 10) + '.png';
        a.href = canvas.toDataURL('image/png');
        a.click();
    };
    img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svgData);
},

/** Open graph mode with a specific entity as source (context pivot from table) */
analysePathsFrom(item, typeKey) {
    const nodeType = this._graphNodeType(typeKey);
    const id = nodeType === 'Resource' ? (item.Id || '').toLowerCase() : (item.Id || item.RoleId || item.KeyId || '');
    const name = item.DisplayName || item.Name || item.RoleDisplayName || item.UserPrincipalName || id;
    if (!id) return;
    this.graphSource = { id, name, type: nodeType };
    this.graphSearchTerm = '';
    this.graphTarget = null;
    this.graphTargetSearchTerm = '';
    this.graphTargetType = null;
    this.graphResults = [];
    this.viewMode = 'graph';
    this.columnPickerOpen = false;
    this.kqlViewerOpen = false;
},

};
