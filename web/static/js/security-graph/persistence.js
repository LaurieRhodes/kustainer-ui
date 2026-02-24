/* exported SGPersistence */
// Security Graph — Persistence
// Query serialisation/deserialisation, save dialog, report loading,
// CSV/clipboard export, session persistence (sessionStorage),
// and tab state management.
//
// Merged into securityGraphApp() via spread operator.

const SGPersistence = {
        // ═══════════════════════════════════════════════════════════════
// SAVE / LOAD / EXPORT
// ═══════════════════════════════════════════════════════════════

_serializeQuery() {
    // Serialize the current query state — enough to reconstruct it
    // Handle graph mode
    if (this.viewMode === 'graph') {
        return {
            viewMode: 'graph',
            graphSource: this.graphSource,
            graphTarget: this.graphTarget,
            graphTargetType: this.graphTargetType,
            graphTargetResourceType: this.graphTargetResourceType,
            graphDepth: this.graphDepth,
            graphMode: this.graphMode,
            graphEdgeFilters: this.graphEdgeFilters,
        };
    }
    const cl = this.categoryLabels[this.selectedType];
    const clauseData = this.clauses.map(c => {
        if (c.type === 'where') {
            return {
                type: 'where', column: c.column, field: c.field, kqlField: c.kqlField,
                op: c.op, opLabel: c.opLabel, value: c.value, values: c.values,
                displayValue: c.displayValue, kql: c.kql,
            };
        }
        if (c.type === 'that') {
            return {
                type: 'that', verb: c.verb, targetType: c.targetType,
                targetLabel: c.targetLabel, targetIcon: c.targetIcon,
                edgeKey: c.edge ? (c.targetType + ':' + c.verb) : null,
                chainFromIdx: c.chainFromIdx,
                targetFilters: (c.targetFilters || []).map(tf => ({
                    column: tf.column, field: tf.field, kqlField: tf.kqlField,
                    op: tf.op, opLabel: tf.opLabel, value: tf.value, values: tf.values,
                    displayValue: tf.displayValue, kql: tf.kql, isEdge: tf.isEdge,
                })),
                edgeFilters: (c.edgeFilters || []).map(ef => ({
                    column: ef.column, field: ef.field, kqlField: ef.kqlField,
                    op: ef.op, opLabel: ef.opLabel, value: ef.value, values: ef.values,
                    displayValue: ef.displayValue, kql: ef.kql, isEdge: ef.isEdge,
                })),
            };
        }
        return c;
    });
    return {
        selectedType: this.selectedType,
        typeLabel: cl ? cl.name : this.selectedType,
        clauses: clauseData,
        hiddenColumns: this.hiddenColumns[this.selectedType] || {},
    };
},

_resolveEdge(sourceType, targetType, verb) {
    const edges = this.getEdges(sourceType);
    return edges.find(e => e.target === targetType && e.verb === verb) || null;
},

async _loadReport(reportId) {
    try {
        const resp = await fetch('/api/reports/' + reportId);
        if (!resp.ok) return;
        const report = await resp.json();
        const q = typeof report.query === 'string' ? JSON.parse(report.query) : report.query;
        if (!q) return;

        this.loadedReportId = reportId;

        // Handle graph mode reports
        if (q.viewMode === 'graph') {
            this.viewMode = 'graph';
            this.graphSource = q.graphSource || null;
            this.graphTarget = q.graphTarget || null;
            this.graphTargetType = q.graphTargetType || null;
            this.graphTargetResourceType = q.graphTargetResourceType || null;
            this.graphDepth = q.graphDepth || 4;
            this.graphMode = q.graphMode || 'all-paths';
            this.graphEdgeFilters = q.graphEdgeFilters || null;
            this.graphSearchTerm = '';
            this.graphTargetSearchTerm = '';
            window.history.replaceState({}, '', '/security-graph');
            // Auto-run the graph query
            if (this.graphSource) this.executeGraphQuery();
            return;
        }

        if (!q.selectedType) return;
        this.viewMode = 'table';
        this.selectedType = q.selectedType;
        this.clauses = [];

        // Reconstruct clauses
        for (const c of (q.clauses || [])) {
            if (c.type === 'where') {
                this.clauses.push({
                    type: 'where', column: c.column, field: c.field, kqlField: c.kqlField,
                    op: c.op, opLabel: c.opLabel, value: c.value, values: c.values || [],
                    displayValue: c.displayValue, kql: c.kql,
                });
            } else if (c.type === 'that') {
                // Resolve edge from sourceType (or chained parent's targetType)
                let edgeSourceType = this.selectedType;
                if (c.chainFromIdx !== null && q.clauses[c.chainFromIdx]) {
                    edgeSourceType = q.clauses[c.chainFromIdx].targetType;
                }
                const edge = this._resolveEdge(edgeSourceType, c.targetType, c.verb);
                if (edge) {
                    this.clauses.push({
                        type: 'that', verb: c.verb, targetType: c.targetType,
                        targetLabel: c.targetLabel, targetIcon: c.targetIcon,
                        edge: edge, chainFromIdx: c.chainFromIdx,
                        targetFilters: c.targetFilters || [],
                        edgeFilters: c.edgeFilters || [],
                    });
                }
            }
        }

        // Restore hidden columns
        if (q.hiddenColumns && Object.keys(q.hiddenColumns).length > 0) {
            this.hiddenColumns[q.selectedType] = q.hiddenColumns;
        }

        // Run the query
        this.search();

        // Update URL without ?report= to allow clean re-saves
        window.history.replaceState({}, '', '/security-graph');
    } catch (e) {
        console.error('Failed to load report:', e);
    }
},

async openSaveDialog() {
    // Pre-fill from loaded report or generate default name
    const cl = this.categoryLabels[this.selectedType];
    const typeName = cl ? cl.name : this.selectedType;

    if (this.loadedReportId) {
        // Editing existing report — pre-fill from saved data
        try {
            const resp = await fetch('/api/reports/' + this.loadedReportId);
            if (resp.ok) {
                const r = await resp.json();
                this.saveForm.name = r.name || '';
                this.saveForm.description = r.description || '';
                this.saveForm.folder = r.folder || '';
            }
        } catch { /* ignored */ }
    } else if (this.viewMode === 'graph') {
        // Graph mode — generate name from graph settings
        const src = this.graphSource?.name || 'entity';
        const modeLabel = this.graphMode === 'blast-radius' ? 'Blast radius' :
                          this.graphMode === 'shortest' ? 'Shortest path' : 'All paths';
        const dst = this.graphMode === 'shortest' ? (this.graphTarget?.name || '?') :
                    (this.graphTargetResourceType ? this.graphTargetResourceType.split('/').pop() : (this.graphTargetType || 'any'));
        this.saveForm.name = modeLabel + ' from ' + src + ' to ' + dst;
        this.saveForm.description = '';
        this.saveForm.folder = '';
    } else {
        // New report — generate name from query
        const parts = ['FIND ' + typeName];
        for (const c of this.clauses) {
            if (c.type === 'that') parts.push('THAT ' + c.verb + ' ' + (c.targetLabel || ''));
        }
        this.saveForm.name = parts.join(' ');
        this.saveForm.description = '';
        this.saveForm.folder = '';
    }

    // Load existing folders for autocomplete
    try {
        const resp = await fetch('/api/reports/folders');
        if (resp.ok) this.saveForm._folders = (await resp.json()) || [];
    } catch { /* ignored */ }

    this.saveDialogOpen = true;
    this.$nextTick(() => {
        if (this.$refs.saveNameInput) this.$refs.saveNameInput.select();
    });
},

async submitSave() {
    if (!this.saveForm.name.trim()) return;
    const body = {
        name: this.saveForm.name.trim(),
        description: this.saveForm.description.trim(),
        folder: this.saveForm.folder.trim(),
        query: this._serializeQuery(),
        query_type: this.viewMode === 'graph' ? 'graph' : 'query-builder',
    };

    try {
        let resp;
        if (this.loadedReportId) {
            resp = await fetch('/api/reports/' + this.loadedReportId, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
        } else {
            resp = await fetch('/api/reports', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
        }

        if (resp.ok) {
            const saved = await resp.json();
            this.loadedReportId = saved.id;
            this.saveDialogOpen = false;

            // Update run stats with current result count
            if (this.results.length > 0) {
                await fetch('/api/reports/' + saved.id + '/run-stats', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ count: this.totalCount || this.results.length }),
                });
            }
        }
    } catch (e) {
        console.error('Failed to save report:', e);
    }
},

exportCSV() {
    // Graph mode export
    if (this.viewMode === 'graph' && this.graphResults.length > 0) {
        let cols, rows, filename;
        if (this.graphMode === 'blast-radius') {
            cols = ['Reachable', 'Type', 'Hops', 'Paths', 'MaxRisk'];
            rows = this.graphResults.map(r => [r.Reachable, r.Type, r.Hops, r.Paths, r.MaxRisk]);
            filename = 'blast_radius';
        } else {
            cols = ['Source', 'SourceType', 'Target', 'TargetType', 'Hops', 'Path'];
            rows = this.graphResults.map(r => [
                r.Source, r.SourceType, r.Target, r.TargetType, r.Hops, this._formatGraphPath(r.Path)
            ]);
            filename = this.graphMode === 'shortest' ? 'shortest_path' : 'all_paths';
        }
        const header = cols.map(c => '"' + c + '"').join(',');
        const csvRows = rows.map(r => r.map(v => {
            const s = v === null || v === undefined ? '' : String(v);
            return '"' + s.replace(/"/g, '""') + '"';
        }).join(','));
        const csv = header + '\n' + csvRows.join('\n');
        const blob = new Blob([csv], { type: 'text/csv' });
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = filename + '_' + new Date().toISOString().slice(0, 10) + '.csv';
        a.click();
        URL.revokeObjectURL(url);
        return;
    }

    if (!this.results.length) return;
    const cols = this.visibleColumns;
    const header = cols.map(c => '"' + (c.label || c.field).replace(/"/g, '""') + '"').join(',');
    const rows = this.sortedResults.map(row =>
        cols.map(c => {
            const val = row[c.field];
            if (val === null || val === undefined) return '';
            const s = typeof val === 'object' ? JSON.stringify(val) : String(val);
            return '"' + s.replace(/"/g, '""') + '"';
        }).join(',')
    );
    const csv = header + '\n' + rows.join('\n');
    const blob = new Blob([csv], { type: 'text/csv' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    const cl = this.categoryLabels[this.selectedType];
    a.download = (cl ? cl.name.replace(/\s+/g, '_') : 'export') + '_' + new Date().toISOString().slice(0, 10) + '.csv';
    a.click();
    URL.revokeObjectURL(url);
},

async _copyKql() {
    try {
        await navigator.clipboard.writeText(this.lastQuery);
        this.kqlCopied = true;
        setTimeout(() => { this.kqlCopied = false; }, 2000);
    } catch {
        // Fallback for non-HTTPS contexts
        const ta = document.createElement('textarea');
        ta.value = this.lastQuery;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        document.body.removeChild(ta);
        this.kqlCopied = true;
        setTimeout(() => { this.kqlCopied = false; }, 2000);
    }
},

_highlightKql(kql) {
    if (!kql) return '';
    // Escape HTML first
    let h = kql.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    // Strings (double-quoted)
    h = h.replace(/"([^"\\]|\\.)*"/g, '<span class="text-emerald-600">$&</span>');
    // KQL keywords
    const keywords = ['let', 'union', 'join', 'on', 'project', 'project-away', 'extend', 'where',
                      'summarize', 'count', 'take', 'mv-expand', 'distinct', 'arg_max', 'pack_array',
                      'tolower', 'strcat', 'kind=inner', 'to typeof',
                      'make-graph', 'graph-match', 'graph-shortest-paths', 'graph-to-table',
                      'array_length', 'sort by'];
    for (const kw of keywords) {
        const escaped = kw.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        // Only highlight if not already inside a span tag
        h = h.replace(new RegExp('(?<![\\w>])(' + escaped + ')(?![\\w<])', 'g'), '<span class="text-blue-600 font-semibold">$1</span>');
    }
    // Operators
    h = h.replace(/(?<![\\w>])(==|!=|!in|=~|!contains|contains|startswith|endswith)(?![\\w<])/g, '<span class="text-violet-600">$1</span>');
    // Table/let variable references
    h = h.replace(/\b(_(?:target|bridge|roles|edge|edges|nodes|hop|ctarget|croles|T|scope|scopes|roleDefId|RoleDefId)\w*)\b/g, '<span class="text-amber-600">$1</span>');
    // Pipe operator — subtle styling
    h = h.replace(/\| /g, '<span class="text-gray-400">| </span>');
    return h;
},


// ═══════════════════════════════════════════════════════════════
// INVESTIGATION MODE — one-click expand from event/identity
// ═══════════════════════════════════════════════════════════════

// ── Session persistence ─────────────────────────────────
// Saves/restores Security Graph state to sessionStorage so
// navigating to Query (or any other blade) and back preserves
// tabs, investigations, and results.

_persistSession() {
    try {
        // Snapshot the active tab's live state first
        this._saveTabState(this.activeTabId);

        // Serialise _tabState — convert Sets to arrays
        const tabState = {};
        for (const [id, s] of Object.entries(this._tabState)) {
            tabState[id] = { ...s };
            if (s._invExpandedNodes instanceof Set) {
                tabState[id]._invExpandedNodes = [...s._invExpandedNodes];
            }
            // Strip D3 velocity/index from investigation nodes (not needed for restore)
            if (s.investigationData?.nodes) {
                tabState[id].investigationData = {
                    ...s.investigationData,
                    nodes: s.investigationData.nodes.map(n => {
                        const { vx: _vx, vy: _vy, index: _index, ...rest } = n;
                        return rest;
                    }),
                };
            }
        }

        const payload = {
            tabs: this.tabs,
            activeTabId: this.activeTabId,
            _tabState: tabState,
            hiddenColumns: this.hiddenColumns,
            invRiskFilters: this.invRiskFilters,
            // Path analysis state (component-level, not per-tab)
            graphSource: this.graphSource,
            graphTarget: this.graphTarget,
            graphMode: this.graphMode,
            graphDepth: this.graphDepth,
            graphTargetType: this.graphTargetType,
            graphTargetResourceType: this.graphTargetResourceType,
            _ts: Date.now(),
        };
        sessionStorage.setItem('kustainer_secgraph', JSON.stringify(payload));
    } catch (e) {
        console.warn('[SecurityGraph] Session persist failed:', e.message);
    }
},

_restoreSession() {
    try {
        const raw = sessionStorage.getItem('kustainer_secgraph');
        if (!raw) return;

        const data = JSON.parse(raw);

        // Ignore stale sessions (> 4 hours)
        if (data._ts && Date.now() - data._ts > 4 * 60 * 60 * 1000) {
            sessionStorage.removeItem('kustainer_secgraph');
            return;
        }

        // Restore tab structure
        if (data.tabs?.length) {
            this.tabs = data.tabs;
            this.activeTabId = data.activeTabId || data.tabs[0].id;
            this._tabCounter = Math.max(...data.tabs.map(t => t.id), 0);
        }

        // Restore per-tab state — convert arrays back to Sets
        if (data._tabState) {
            for (const [id, s] of Object.entries(data._tabState)) {
                if (Array.isArray(s._invExpandedNodes)) {
                    s._invExpandedNodes = new Set(s._invExpandedNodes);
                }
                this._tabState[id] = s;
            }
        }

        // Restore preferences
        if (data.hiddenColumns) this.hiddenColumns = data.hiddenColumns;
        if (data.invRiskFilters) this.invRiskFilters = data.invRiskFilters;

        // Restore path analysis state
        if (data.graphSource) this.graphSource = data.graphSource;
        if (data.graphTarget) this.graphTarget = data.graphTarget;
        if (data.graphMode) this.graphMode = data.graphMode;
        if (data.graphDepth) this.graphDepth = data.graphDepth;
        if (data.graphTargetType !== undefined) this.graphTargetType = data.graphTargetType;
        if (data.graphTargetResourceType !== undefined) this.graphTargetResourceType = data.graphTargetResourceType;

        // Apply the active tab's state
        this._restoreTabState(this.activeTabId);

        // Clear consumed session — will be re-persisted on next navigation
        sessionStorage.removeItem('kustainer_secgraph');
        debug.log('[SecurityGraph] Session restored:', this.tabs.length, 'tabs');
    } catch (e) {
        console.warn('[SecurityGraph] Session restore failed:', e.message);
        sessionStorage.removeItem('kustainer_secgraph');
    }
},

// ── Tab management ────────────────────────────────────
_saveTabState(tabId) {
    this._tabState[tabId] = {
        selectedType: this.selectedType,
        clauses: JSON.parse(JSON.stringify(this.clauses.map(c => {
            const cl = { ...c };
            // Strip D3 object refs from edge if present
            if (cl.edge) cl.edge = { ...cl.edge };
            return cl;
        }))),
        results: this.results,
        totalCount: this.totalCount,
        viewMode: this.viewMode,
        graphViewMode: this.graphViewMode,
        investigationActive: this.investigationActive,
        investigationData: this.investigationData,
        investigationPhase: this.investigationPhase,
        _invExpandedNodes: new Set(this._invExpandedNodes),
        errorMsg: this.errorMsg,
        selectedRow: this.selectedRow,
        detailOpen: false,
        invContextNode: null,
    };
},

_restoreTabState(tabId) {
    const s = this._tabState[tabId];
    // Kill any running simulation and clear the SVG cleanly
    this._killInvestigationGraph();
    this.invContextNode = null;
    this.detailOpen = false;
    this.editingClauseIdx = null;

    if (!s) {
        // New empty tab
        this.selectedType = '';
        this.clauses = [];
        this.results = [];
        this.totalCount = 0;
        this.viewMode = 'table';
        this.investigationActive = false;
        this.investigationData = null;
        this.errorMsg = '';
        this.selectedRow = null;
        return;
    }

    this.selectedType = s.selectedType || '';
    this.clauses = s.clauses || [];
    this.results = s.results || [];
    this.totalCount = s.totalCount || 0;
    this.viewMode = s.viewMode || 'table';
    this.graphViewMode = s.graphViewMode || 'visual';
    this.investigationActive = s.investigationActive || false;
    this.investigationData = s.investigationData || null;
    this.investigationPhase = s.investigationPhase || '';
    this._invExpandedNodes = s._invExpandedNodes || new Set();
    this.errorMsg = s.errorMsg || '';
    this.selectedRow = s.selectedRow;

    // Re-render investigation graph if active
    if (this.investigationActive && this.investigationData) {
        this.$nextTick(() => this._renderInvestigationGraph());
    }
},

switchTab(tabId) {
    if (tabId === this.activeTabId) return;
    // Save current tab
    this._saveTabState(this.activeTabId);
    // Switch
    this.activeTabId = tabId;
    this._restoreTabState(tabId);
},

newTab(label, icon, opts) {
    // Save current state first
    this._saveTabState(this.activeTabId);
    const id = ++this._tabCounter;
    const displayNum = this.tabs.length + 1;
    this.tabs.push({ id, label: label || 'Query ' + displayNum, icon: icon || '🔍' });
    this.activeTabId = id;

    if (opts?.forInvestigation) {
        // Investigation pivot from an existing graph: keep viewMode='graph'
        // and investigationActive=true so the container never flickers
        // through display:none (which breaks flex-1 layout).
        // Kill old D3 state via getElementById (not $refs, which can be
        // stale during Alpine's reactive batch processing).
        this._killInvestigationGraph();
        // Reset non-investigation state for a clean tab
        this.selectedType = '';
        this.clauses = [];
        this.results = [];
        this.totalCount = 0;
        this.graphResults = [];
        this.errorMsg = '';
        this.selectedRow = null;
        this.detailOpen = false;
        this.invContextNode = null;
    } else {
        this._restoreTabState(id);  // empty state
    }
    return id;
},

closeTab(tabId) {
    if (this.tabs.length <= 1) return;  // always keep at least one
    const idx = this.tabs.findIndex(t => t.id === tabId);
    if (idx === -1) return;
    this.tabs.splice(idx, 1);
    delete this._tabState[tabId];
    if (this.activeTabId === tabId) {
        // Switch to adjacent tab
        const newIdx = Math.min(idx, this.tabs.length - 1);
        this.activeTabId = this.tabs[newIdx].id;
        this._restoreTabState(this.activeTabId);
    }
},

// Open investigation in a new tab
async _invInvestigateInNewTab(d) {
    if (!d) return;
    this.invContextNode = null;
    const rawId = this._invRawId(d);
    const name = (d.name || rawId).slice(0, 20);
    const _tabId = this.newTab('🔍 ' + name, '🔍', { forInvestigation: true });
    // No $nextTick needed — container stays visible (no state flicker)
    const fakeItem = { Id: rawId, DisplayName: d.name };
    let typeKey;
    if (d.type === 'user' || d.type === 'role-member' || d.id?.startsWith('grp-member:')) typeKey = 'user-account';
    else if (d.type === 'ip-identity' || d.type === 'app-user' || d.type === 'app-owner') {
        typeKey = 'user-account';
        fakeItem.Id = d.userId || rawId.replace(/^(ip-user:|app-user:|app-owner:)/, '');
    }
    else if (d.type === 'service-principal') typeKey = 'service-account';
    else return;
    this.investigateFrom(fakeItem, typeKey);
},

};
