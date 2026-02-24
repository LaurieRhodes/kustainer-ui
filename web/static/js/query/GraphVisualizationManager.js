/**
 * GraphVisualizationManager.js
 *
 * Renders graph-to-table query results as a D3 force-directed graph.
 * Supports edges mode (source→target pairs) and nodes mode (node properties).
 *
 * Data flow:
 *   Go backend detects "graph-to-table" in query → sets HasGraphResult + GraphConfig
 *   → template exposes window._graphConfig + window._queryResultData
 *   → this module reads both, extracts nodes/edges, renders D3 force layout.
 */

export const GraphVisualizationManager = (() => {
    // ========================================================================
    // PRIVATE STATE
    // ========================================================================

    let simulation = null;
    let svg = null;
    let zoomBehaviour = null;
    let container = null;
    let showLabels = true;

    // Tableau10 colour palette for node types / clusters
    const PALETTE = [
        '#4e79a7', '#f28e2b', '#e15759', '#76b7b2', '#59a14f',
        '#edc948', '#b07aa1', '#ff9da7', '#9c755f', '#bab0ac',
    ];

    // ========================================================================
    // DATA EXTRACTION
    // ========================================================================

    /**
     * Extract nodes and edges from the query result table.
     *
     * Edges mode: columns[0]=source, columns[1]=target, rest are edge props.
     * Nodes mode: columns[0]=nodeId, rest are node properties.
     */
    function extractGraphData(resultData, config) {
        if (!resultData || !resultData.tables || resultData.tables.length === 0) {
            return { nodes: [], edges: [], columns: [] };
        }

        const table = resultData.tables[0];
        const cols = table.columns;
        const rows = table.rows;
        const mode = config?.mode || 'edges';

        if (mode === 'edges') {
            return extractEdges(cols, rows);
        } else if (mode === 'nodes') {
            return extractNodes(cols, rows);
        }
        return { nodes: [], edges: [], columns: cols };
    }

    /**
     * Extract edges: first two columns are source/target.
     * Derive unique nodes from the edge endpoints.
     */
    function extractEdges(cols, rows) {
        const nodeMap = new Map();
        const edges = [];

        const srcName = cols[0]?.name || 'source';
        const tgtName = cols[1]?.name || 'target';

        for (const row of rows) {
            const src = String(row[0] ?? '');
            const tgt = String(row[1] ?? '');
            if (!src && !tgt) continue;

            // Collect edge properties (columns beyond first two)
            const props = {};
            for (let i = 2; i < cols.length; i++) {
                props[cols[i].name] = row[i];
            }

            if (src && !nodeMap.has(src)) {
                nodeMap.set(src, { id: src, label: smartLabel(src), props: {}, _role: 'source' });
            }
            if (tgt && !nodeMap.has(tgt)) {
                nodeMap.set(tgt, { id: tgt, label: smartLabel(tgt), props: {}, _role: 'target' });
            }

            // Propagate edge properties to source node. If a property has a
            // consistent value across all edges from this source, it becomes
            // a node property (e.g. PrincipalType is always the same per principal).
            const srcNode = nodeMap.get(src);
            for (const [k, v] of Object.entries(props)) {
                if (srcNode.props[k] === undefined) {
                    srcNode.props[k] = v;
                } else if (srcNode.props[k] !== v) {
                    // Inconsistent — mark as mixed so colour assignment skips it
                    srcNode.props[k] = '__mixed__';
                }
            }

            edges.push({ source: src, target: tgt, props });
        }

        // Clean up mixed markers
        for (const node of nodeMap.values()) {
            for (const [k, v] of Object.entries(node.props)) {
                if (v === '__mixed__') delete node.props[k];
            }
        }

        return {
            nodes: Array.from(nodeMap.values()),
            edges,
            columns: cols,
            srcColName: srcName,
            tgtColName: tgtName,
        };
    }

    /**
     * Extract nodes: first column is node ID, rest are properties.
     * No edges in this mode.
     */
    function extractNodes(cols, rows) {
        const nodes = [];
        const idName = cols[0]?.name || 'id';

        for (const row of rows) {
            const id = String(row[0] ?? '');
            if (!id) continue;
            const props = {};
            for (let i = 1; i < cols.length; i++) {
                props[cols[i].name] = row[i];
            }
            nodes.push({ id, label: smartLabel(id), props });
        }

        return { nodes, edges: [], columns: cols, idColName: idName };
    }

    /**
     * Produce a short display label from a potentially long ID.
     * Handles Azure resource paths, GUIDs, and normal strings.
     */
    function smartLabel(id) {
        if (!id) return '';
        // Azure resource path: show last meaningful segment
        if (id.startsWith('/')) {
            const parts = id.split('/').filter(Boolean);
            return parts[parts.length - 1] || id;
        }
        // GUID: show first 8 chars
        if (/^[0-9a-f]{8}-[0-9a-f]{4}-/i.test(id)) {
            return id.slice(0, 8);
        }
        // Long string: truncate
        return id.length > 30 ? id.slice(0, 28) + '…' : id;
    }

    // ========================================================================
    // COLOUR ASSIGNMENT
    // ========================================================================

    /**
     * Assign colours to nodes. If nodes have a property that looks categorical
     * (string with limited cardinality), colour by that. Otherwise use a
     * deterministic hash of the node ID.
     */
    function assignColours(nodes) {
        // Try to find a good categorical property
        const candidateProps = new Map(); // propName → Set of values
        for (const n of nodes) {
            for (const [k, v] of Object.entries(n.props)) {
                if (typeof v === 'string' && v.length < 60) {
                    if (!candidateProps.has(k)) candidateProps.set(k, new Set());
                    candidateProps.get(k).add(v);
                }
            }
        }
        // Pick the property with 2–15 unique values (good for colouring)
        let colourProp = null;
        let colourMap = new Map();
        for (const [prop, vals] of candidateProps) {
            if (vals.size >= 2 && vals.size <= 15) {
                colourProp = prop;
                let i = 0;
                for (const v of vals) {
                    colourMap.set(v, PALETTE[i % PALETTE.length]);
                    i++;
                }
                break;
            }
        }

        for (const n of nodes) {
            if (colourProp && n.props[colourProp] !== null) {
                n.colour = colourMap.get(String(n.props[colourProp])) || '#9ca3af';
            } else {
                // Hash-based fallback
                let hash = 0;
                for (let i = 0; i < n.id.length; i++) hash = ((hash << 5) - hash + n.id.charCodeAt(i)) | 0;
                n.colour = PALETTE[Math.abs(hash) % PALETTE.length];
            }
        }

        return colourProp;
    }

    // ========================================================================
    // D3 RENDERING
    // ========================================================================

    function render() {
        const graphContainer = document.getElementById('graph-container');
        if (!graphContainer) {
            console.warn('GraphViz: graph-container not found');
            return;
        }

        const resultData = window._queryResultData;
        const config = window._graphConfig;
        if (!resultData || !config) {
            console.warn('GraphViz: missing resultData or config', { resultData: !!resultData, config });
            return;
        }

        const data = extractGraphData(resultData, config);
        if (data.nodes.length === 0) {
            graphContainer.innerHTML = '<div class="flex items-center justify-center h-full text-gray-400 text-sm">No graph data found in results</div>';
            return;
        }

        const colourProp = assignColours(data.nodes);

        // Clear previous
        destroy();
        container = graphContainer;

        // Get reliable dimensions from the #results container which has a
        // known flex-computed height. Set explicit pixel dimensions on the
        // entire chain: results-graph-view → wrapper div → graph-container.
        const resultsEl = document.getElementById('results');
        const parentRect = resultsEl ? resultsEl.getBoundingClientRect() : { width: 800, height: 500 };
        const width = parentRect.width || 800;
        const height = parentRect.height || 500;

        const graphView = document.getElementById('results-graph-view');
        if (graphView) {
            graphView.style.width = width + 'px';
            graphView.style.height = height + 'px';
        }
        // The wrapper div (graphContainer's parent) also needs explicit height
        if (graphContainer.parentElement && graphContainer.parentElement !== graphView) {
            graphContainer.parentElement.style.width = width + 'px';
            graphContainer.parentElement.style.height = height + 'px';
        }
        graphContainer.style.width = width + 'px';
        graphContainer.style.height = height + 'px';

        debug.log('GraphViz: rendering', data.nodes.length, 'nodes,', data.edges.length, 'edges in', width, 'x', height);

        // Create SVG
        svg = d3.select(graphContainer)
            .append('svg')
            .attr('width', '100%')
            .attr('height', '100%')
            .attr('viewBox', `0 0 ${width} ${height}`)
            .attr('preserveAspectRatio', 'xMidYMid meet');

        // Arrow marker for directed edges
        svg.append('defs').append('marker')
            .attr('id', 'graph-arrow')
            .attr('viewBox', '0 -5 10 10')
            .attr('refX', 20)
            .attr('refY', 0)
            .attr('markerWidth', 6)
            .attr('markerHeight', 6)
            .attr('orient', 'auto')
            .append('path')
            .attr('d', 'M0,-5L10,0L0,5')
            .attr('fill', '#9ca3af');

        // Zoom group
        const g = svg.append('g');

        zoomBehaviour = d3.zoom()
            .scaleExtent([0.1, 8])
            .on('zoom', (event) => g.attr('transform', event.transform));
        svg.call(zoomBehaviour);

        // Links
        const link = g.append('g')
            .attr('class', 'links')
            .selectAll('line')
            .data(data.edges)
            .join('line')
            .attr('stroke', '#d1d5db')
            .attr('stroke-width', 1.5)
            .attr('stroke-opacity', 0.6)
            .attr('marker-end', 'url(#graph-arrow)');

        // Node group
        const node = g.append('g')
            .attr('class', 'nodes')
            .selectAll('g')
            .data(data.nodes)
            .join('g')
            .attr('cursor', 'grab')
            .call(d3.drag()
                .on('start', dragStarted)
                .on('drag', dragged)
                .on('end', dragEnded));

        // Count edges per node for sizing (must be before simulation resolves IDs)
        for (const e of data.edges) {
            const src = data.nodes.find(n => n.id === e.source);
            const tgt = data.nodes.find(n => n.id === e.target);
            if (src) src.edgeCount = (src.edgeCount || 0) + 1;
            if (tgt) tgt.edgeCount = (tgt.edgeCount || 0) + 1;
        }

        // Node circles (sized by edge count)
        node.append('circle')
            .attr('r', d => 6 + Math.min(4, (d.edgeCount || 0)))
            .attr('fill', d => d.colour)
            .attr('stroke', '#fff')
            .attr('stroke-width', 1.5);

        // Node labels
        node.append('text')
            .attr('class', 'graph-label')
            .attr('dx', 10)
            .attr('dy', 4)
            .attr('font-size', '11px')
            .attr('fill', '#374151')
            .attr('pointer-events', 'none')
            .text(d => d.label)
            .style('display', showLabels ? 'block' : 'none');

        // Tooltip (hover)
        const tooltip = d3.select(graphContainer)
            .append('div')
            .attr('id', 'graph-tooltip')
            .style('position', 'absolute')
            .style('background', 'white')
            .style('border', '1px solid #e5e7eb')
            .style('border-radius', '6px')
            .style('padding', '8px 12px')
            .style('font-size', '12px')
            .style('pointer-events', 'none')
            .style('box-shadow', '0 2px 8px rgba(0,0,0,0.12)')
            .style('display', 'none')
            .style('z-index', '50')
            .style('max-width', '320px');

        node.on('mouseenter', function(event, d) {
            d3.select(this).select('circle')
                .attr('stroke', '#3b82f6')
                .attr('stroke-width', 2.5);

            let html = `<div class="font-semibold text-gray-900 mb-1">${escapeHtml(d.id)}</div>`;
            const propEntries = Object.entries(d.props);
            if (propEntries.length > 0) {
                html += '<div class="text-gray-600">';
                for (const [k, v] of propEntries.slice(0, 8)) {
                    html += `<div><span class="text-gray-400">${escapeHtml(k)}:</span> ${escapeHtml(String(v ?? ''))}</div>`;
                }
                if (propEntries.length > 8) html += `<div class="text-gray-400">… ${propEntries.length - 8} more</div>`;
                html += '</div>';
            }
            tooltip.html(html).style('display', 'block');
        })
        .on('mousemove', function(event) {
            const cr = graphContainer.getBoundingClientRect();
            tooltip
                .style('left', (event.clientX - cr.left + 12) + 'px')
                .style('top', (event.clientY - cr.top - 10) + 'px');
        })
        .on('mouseleave', function(_event, _d) {
            d3.select(this).select('circle')
                .attr('stroke', '#fff')
                .attr('stroke-width', 1.5);
            tooltip.style('display', 'none');
        });

        // Edge hover — highlight and show edge props
        link.on('mouseenter', function(event, d) {
            d3.select(this)
                .attr('stroke', '#6b7280')
                .attr('stroke-width', 2.5)
                .attr('stroke-opacity', 1);

            const propEntries = Object.entries(d.props || {});
            if (propEntries.length > 0) {
                let html = '<div class="text-gray-600">';
                for (const [k, v] of propEntries.slice(0, 6)) {
                    html += `<div><span class="text-gray-400">${escapeHtml(k)}:</span> ${escapeHtml(String(v ?? ''))}</div>`;
                }
                html += '</div>';
                tooltip.html(html).style('display', 'block');
            }
        })
        .on('mousemove', function(event) {
            const cr = graphContainer.getBoundingClientRect();
            tooltip
                .style('left', (event.clientX - cr.left + 12) + 'px')
                .style('top', (event.clientY - cr.top - 10) + 'px');
        })
        .on('mouseleave', function() {
            d3.select(this)
                .attr('stroke', '#d1d5db')
                .attr('stroke-width', 1.5)
                .attr('stroke-opacity', 0.6);
            tooltip.style('display', 'none');
        });

        // Force simulation
        const linkDist = Math.max(60, Math.min(200, 800 / Math.sqrt(data.nodes.length)));
        simulation = d3.forceSimulation(data.nodes)
            .force('link', d3.forceLink(data.edges).id(d => d.id).distance(linkDist))
            .force('charge', d3.forceManyBody().strength(-250))
            .force('center', d3.forceCenter(width / 2, height / 2))
            .force('collision', d3.forceCollide().radius(15))
            .on('tick', () => {
                link
                    .attr('x1', d => d.source.x)
                    .attr('y1', d => d.source.y)
                    .attr('x2', d => d.target.x)
                    .attr('y2', d => d.target.y);
                node.attr('transform', d => `translate(${d.x},${d.y})`);
            });

        // Auto-fit after simulation settles
        simulation.on('end', () => zoomFit(svg, g, width, height));

        // Update stats badge
        const statsEl = document.getElementById('graph-stats');
        if (statsEl) {
            statsEl.textContent = `${data.nodes.length} nodes, ${data.edges.length} edges`;
        }

        // Wire toolbar
        wireToolbar(svg, g, width, height);

        // Build legend if we have a colour property
        if (colourProp) {
            buildLegend(graphContainer, colourProp, data.nodes);
        }
    }

    // ========================================================================
    // DRAG HANDLERS
    // ========================================================================

    function dragStarted(event, d) {
        if (!event.active) simulation.alphaTarget(0.3).restart();
        d.fx = d.x;
        d.fy = d.y;
        d3.select(this).attr('cursor', 'grabbing');
    }

    function dragged(event, d) {
        d.fx = event.x;
        d.fy = event.y;
    }

    function dragEnded(event, d) {
        if (!event.active) simulation.alphaTarget(0);
        d.fx = null;
        d.fy = null;
        d3.select(this).attr('cursor', 'grab');
    }

    // ========================================================================
    // ZOOM HELPERS
    // ========================================================================

    function zoomFit(svgEl, gEl, width, height) {
        const bounds = gEl.node().getBBox();
        if (bounds.width === 0 || bounds.height === 0) return;

        const padding = 40;
        const scale = Math.min(
            (width - padding * 2) / bounds.width,
            (height - padding * 2) / bounds.height,
            2 // max zoom
        );
        const tx = width / 2 - scale * (bounds.x + bounds.width / 2);
        const ty = height / 2 - scale * (bounds.y + bounds.height / 2);

        svgEl.transition().duration(500)
            .call(zoomBehaviour.transform, d3.zoomIdentity.translate(tx, ty).scale(scale));
    }

    // ========================================================================
    // TOOLBAR
    // ========================================================================

    function wireToolbar(svgEl, gEl, width, height) {
        const zoomIn = document.getElementById('graph-zoom-in');
        const zoomOut = document.getElementById('graph-zoom-out');
        const zoomFitBtn = document.getElementById('graph-zoom-fit');
        const toggleLabels = document.getElementById('graph-toggle-labels');
        const exportPng = document.getElementById('graph-export-png');

        if (zoomIn) zoomIn.onclick = () => svgEl.transition().duration(300).call(zoomBehaviour.scaleBy, 1.4);
        if (zoomOut) zoomOut.onclick = () => svgEl.transition().duration(300).call(zoomBehaviour.scaleBy, 0.7);
        if (zoomFitBtn) zoomFitBtn.onclick = () => zoomFit(svgEl, gEl, width, height);
        if (toggleLabels) {
            toggleLabels.onclick = () => {
                showLabels = !showLabels;
                d3.selectAll('.graph-label').style('display', showLabels ? 'block' : 'none');
                toggleLabels.classList.toggle('text-blue-600', showLabels);
                toggleLabels.classList.toggle('text-gray-600', !showLabels);
            };
        }
        if (exportPng) exportPng.onclick = exportPNG;
    }

    // ========================================================================
    // PNG EXPORT
    // ========================================================================

    /**
     * Export the current SVG graph as a PNG image.
     * Serializes the SVG to a canvas, then triggers a download.
     */
    function exportPNG() {
        if (!svg) return;

        const svgNode = svg.node();
        const serializer = new XMLSerializer();
        const svgString = serializer.serializeToString(svgNode);
        const svgBlob = new Blob([svgString], { type: 'image/svg+xml;charset=utf-8' });
        const url = URL.createObjectURL(svgBlob);

        const rect = svgNode.getBoundingClientRect();
        const canvas = document.createElement('canvas');
        canvas.width = rect.width * 2;   // 2x for retina
        canvas.height = rect.height * 2;
        const ctx = canvas.getContext('2d');
        ctx.scale(2, 2);

        const img = new Image();
        img.onload = () => {
            ctx.fillStyle = '#ffffff';
            ctx.fillRect(0, 0, rect.width, rect.height);
            ctx.drawImage(img, 0, 0, rect.width, rect.height);
            URL.revokeObjectURL(url);

            const link = document.createElement('a');
            link.download = 'graph.png';
            link.href = canvas.toDataURL('image/png');
            link.click();
        };
        img.src = url;
    }

    // ========================================================================
    // LEGEND
    // ========================================================================

    function buildLegend(containerEl, propName, nodes) {
        // Collect unique values
        const seen = new Map();
        for (const n of nodes) {
            const v = String(n.props[propName] ?? 'Unknown');
            if (!seen.has(v)) seen.set(v, n.colour);
        }
        if (seen.size < 2) return;

        const legend = document.createElement('div');
        legend.id = 'graph-legend';
        legend.className = 'absolute top-2 left-2 bg-white/90 border border-gray-200 rounded shadow-sm px-3 py-2 text-xs';
        legend.innerHTML = `<div class="text-gray-500 font-medium mb-1">${escapeHtml(propName)}</div>`;
        for (const [val, colour] of seen) {
            legend.innerHTML += `<div class="flex items-center gap-1.5 py-0.5"><span class="inline-block w-2.5 h-2.5 rounded-full" style="background:${colour}"></span>${escapeHtml(val)}</div>`;
        }
        containerEl.appendChild(legend);
    }

    // ========================================================================
    // UTILITIES
    // ========================================================================

    function escapeHtml(str) {
        const div = document.createElement('div');
        div.textContent = str;
        return div.innerHTML;
    }

    function destroy() {
        if (simulation) {
            simulation.stop();
            simulation = null;
        }
        if (container) {
            container.innerHTML = '';
            container = null;
        }
        svg = null;
        zoomBehaviour = null;
    }

    /**
     * Resize the graph to fit the current container dimensions.
     * Called when the editor/results splitter is dragged.
     */
    function resize() {
        if (!svg || !container) return;

        const resultsEl = document.getElementById('results');
        if (!resultsEl) return;

        const rect = resultsEl.getBoundingClientRect();
        const width = rect.width || 800;
        const height = rect.height || 500;

        // Update container chain
        const graphView = document.getElementById('results-graph-view');
        if (graphView) {
            graphView.style.width = width + 'px';
            graphView.style.height = height + 'px';
        }
        if (container.parentElement && container.parentElement !== graphView) {
            container.parentElement.style.width = width + 'px';
            container.parentElement.style.height = height + 'px';
        }
        container.style.width = width + 'px';
        container.style.height = height + 'px';

        // Update SVG viewBox
        svg.attr('viewBox', `0 0 ${width} ${height}`);

        // Re-center the simulation
        if (simulation) {
            simulation.force('center', d3.forceCenter(width / 2, height / 2));
            simulation.alpha(0.1).restart();
        }
    }

    // ========================================================================
    // PUBLIC API
    // ========================================================================

    return {
        render,
        destroy,
        resize,
        exportPNG,
    };
})();
