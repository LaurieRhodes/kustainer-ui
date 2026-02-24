/* exported SGPickerClauses */
// Security Graph — Picker & Clause Management
// Three-column entity pickers (FIND, ADD, filter), clause CRUD,
// filter value discovery, multi-select toggles, and operator changes.
//
// Merged into securityGraphApp() via spread operator.

const SGPickerClauses = {
// ═══════════════════════════════════════════════════════════════
// FILTERS
// ═══════════════════════════════════════════════════════════════
getFilterableColumns() {
    return this.getColumnsForType().filter(c => c.filterable);
},

// ═══════════════════════════════════════════════════════════════
// UNIFIED THREE-COLUMN PICKER
// ═══════════════════════════════════════════════════════════════
openPicker(context) {
    if (this.pickerContext === context) { this.closePicker(); return; }
    this.pickerContext = context;
    this.pickerCat = 'popular';
    this.pickerSearch = '';
    this.pickerHover = null;
    // Eagerly trigger dynamic edge discovery for current type
    if (this.selectedType && this._dynamicPivotCache[this.selectedType] === undefined) {
        this._discoverDynamicPivots(this.selectedType);
    }
    this.$nextTick(() => {
        const ref = context === 'find' ? this.$refs.findPickerSearch : this.$refs.addPickerSearch;
        if (ref) ref.focus();
    });
},

closePicker() {
    this.pickerContext = null;
    this.pickerSearch = '';
    this.pickerHover = null;
},

// Get all edges for a source type: static edges + dynamic RBAC→Resource edges
getEdges(sourceType) {
    const edges = [...(this._staticEdges[sourceType] || [])];
    // ── RBAC access edges via RbacAccessEdges() stored function ──
    // Replaces the legacy rbac/rbac-reverse join modes with unified mode
    // that pre-joins assigned_role through scope hierarchy and resolves
    // group membership transitivity.
    const _rbacEdgeColumns = [
        { alias: 'RoleName', label: 'Role Name', field: 'rolename' },
        { alias: 'AccessLevel', label: 'Access Level', field: 'accesslevel' },
    ];
    const _rbacEdgeExtract = '| extend rolename = tostring(evidence.roleName), accesslevel = tostring(evidence.accessLevel)';
    // Forward: identity → "has access to" → resource
    if (this._rbacSourceTypes.includes(sourceType)) {
        for (const [key, cl] of Object.entries(this.categoryLabels)) {
            const nt = cl.nativeTypes?.[0];
            if (!nt || nt.table !== 'Resources') continue;
            if (edges.some(e => e.target === key)) continue;
            edges.push({
                verb: 'has access to', target: key,
                joinMode: 'unified', relationship: 'has_access_to',
                edgeFunction: 'RbacAccessEdges()',
                sourceField: 'Id', targetField: 'Id',
                targetDisplayField: 'Name',
                edgeExtract: _rbacEdgeExtract,
                edgeColumns: _rbacEdgeColumns,
            });
        }
    }
    // Reverse: resource → "accessible by" → identity
    const nt0 = this.categoryLabels[sourceType]?.nativeTypes?.[0];
    if (nt0 && nt0.table === 'Resources') {
        for (const identityType of this._rbacSourceTypes) {
            const cl = this.categoryLabels[identityType];
            if (!cl) continue;
            edges.push({
                verb: 'accessible by', target: identityType,
                joinMode: 'unified', relationship: 'has_access_to',
                reverse: true,
                edgeFunction: 'RbacAccessEdges()',
                sourceField: 'Id', targetField: 'Id',
                targetDisplayField: 'DisplayName',
                edgeExtract: _rbacEdgeExtract,
                edgeColumns: _rbacEdgeColumns,
            });
        }
    }
    return edges;
},

// Find all types that have edges pointing TO the given target type (for pivot)
/** Map categoryLabels key → UnifiedNodes object_type values for edge queries */
_categoryToNodeTypes(categoryKey) {
    const identityMap = {
        'user-account': ['User'], 'service-account': ['ServicePrincipal'],
        'group': ['Group'], 'application': ['Application'],
        'access-role': ['DirectoryRole'], 'identity-credential': ['Credential'],
        'resource-group': ['ResourceGroup'], 'conditional-access': ['ConditionalAccessPolicy'],
    };
    if (identityMap[categoryKey]) return identityMap[categoryKey];
    const cl = this.categoryLabels[categoryKey];
    if (!cl?.nativeTypes) return [];
    return cl.nativeTypes.filter(nt => nt.table === 'Resources' && nt.nativeType).map(nt => nt.nativeType);
},

/** Reverse map: UnifiedNodes object_type → categoryLabels key (cached) */
_objectTypeToCategoryKey(objectType) {
    if (!this.__objTypeToCatCache) {
        this.__objTypeToCatCache = {
            'User': 'user-account', 'ServicePrincipal': 'service-account',
            'Group': 'group', 'Application': 'application',
            'DirectoryRole': 'access-role', 'Credential': 'identity-credential',
            'ResourceGroup': 'resource-group', 'ConditionalAccessPolicy': 'conditional-access',
        };
        for (const [key, cl] of Object.entries(this.categoryLabels)) {
            for (const nt of (cl.nativeTypes || [])) {
                if (nt.table === 'Resources' && nt.nativeType) {
                    this.__objTypeToCatCache[nt.nativeType] = key;
                    this.__objTypeToCatCache[nt.nativeType.toLowerCase()] = key;
                }
            }
        }
    }
    return this.__objTypeToCatCache[objectType] || this.__objTypeToCatCache[(objectType || '').toLowerCase()] || null;
},

/** Infer peer category from relationship verb when peerType is unknown */
_inferPeerCategory(relationship, direction) {
    // Based on edge architecture: verb → typical peer type
    const outbound = {
        'member_of': 'group', 'assigned_role': 'access-role', 'owns': 'application',
        'consents_to': 'service-account', 'delegates_to': 'service-account',
        'authenticates_to': 'identity-credential', 'uses_identity': 'service-account',
        'scope_contains': 'resource-group', 'attached_to': null, 'routes_to': null,
        'exposes': null, 'filters': null, 'references': null,
    };
    const inbound = {
        'member_of': 'user-account', 'assigned_role': 'user-account', 'owns': 'user-account',
        'consents_to': 'user-account', 'delegates_to': 'application',
        'authenticates_to': 'service-account', 'uses_identity': null,
        'scope_contains': null, 'attached_to': 'virtual-machine', 'routes_to': null,
        'exposes': null, 'filters': null, 'references': null,
    };
    return direction === 'outbound' ? outbound[relationship] || null : inbound[relationship] || null;
},

/** Discover dynamic pivots from actual graph edges for a category type */
async _discoverDynamicPivots(categoryKey) {
    if (this._dynamicPivotCache[categoryKey] !== undefined) return;
    // Per-type loading guard (not global)
    if (this._dynamicPivotCache['_loading_' + categoryKey]) return;

    const nodeTypes = this._categoryToNodeTypes(categoryKey);
    if (!nodeTypes.length) { this._dynamicPivotCache = { ...this._dynamicPivotCache, [categoryKey]: [] }; return; }

    this._dynamicPivotCache = { ...this._dynamicPivotCache, ['_loading_' + categoryKey]: true };
    try {
        const typeFilter = nodeTypes.map(t => '"' + t + '"').join(', ');
        // Use UnifiedEdges() (lighter) instead of UnifiedEdgesEnriched() (has CA joins)
        const q = 'let _typeIds = UnifiedNodes() | where object_type in~ (' + typeFilter + ') | project id;\n' +
            'let _out = UnifiedEdges() | where source in (_typeIds) | project relationship, _peerId=target | extend _dir="outbound";\n' +
            'let _in = UnifiedEdges() | where target in (_typeIds) | project relationship, _peerId=source | extend _dir="inbound";\n' +
            'union _out, _in\n' +
            '| join kind=leftouter (UnifiedNodes() | project _peerId=id, _peerType=object_type) on _peerId\n' +
            '| summarize Count=count() by relationship, _dir, _peerType\n' +
            '| sort by Count desc';

        const r = await this.kql(q);
        const results = (r?.rows || []).map(row => ({
            relationship: row.relationship,
            direction: row._dir,
            peerType: row._peerType || '', // preserve empty string for null types
            count: row.Count,
        }));
        this._dynamicPivotCache = { ...this._dynamicPivotCache,
            [categoryKey]: results,
            ['_loading_' + categoryKey]: undefined,
        };
    } catch (e) {
        console.warn('Dynamic pivot discovery failed for', categoryKey, e);
        this._dynamicPivotCache = { ...this._dynamicPivotCache,
            [categoryKey]: [],
            ['_loading_' + categoryKey]: undefined,
        };
    }
},

/** Get target table display field for a category key */
_pivotDisplayField(catKey) {
    const cl = this.categoryLabels[catKey];
    if (!cl?.nativeTypes?.length) return 'DisplayName';
    const table = cl.nativeTypes[0].table;
    // Tables that use Name instead of DisplayName
    if (table === 'Resources' || table === 'ResourceGroups') return 'Name';
    // RoleDefinitions uses RoleName
    if (table === 'RoleDefinitions') return 'RoleName';
    return 'DisplayName';
},

/** Convert an outbound edge verb to its inbound/passive form for display */
_invertVerb(verb) {
    const map = {
        'scope contains': 'belongs to',
        'member of': 'contains',
        'assigned role': 'assigned to',
        'owns': 'owned by',
        'consents to': 'consented by',
        'delegates to': 'delegated by',
        'authenticates to': 'authenticated by',
        'uses identity': 'used by',
        'attached to': 'has attached',
        'routes to': 'routed from',
        'exposes': 'exposed by',
        'filters': 'filtered by',
        'references': 'referenced by',
    };
    return map[verb] || verb + ' (by)';
},

_reverseEdgeTypes(targetType) {
    const results = [];
    const seen = new Set();
    for (const [srcType, cl] of Object.entries(this.categoryLabels)) {
        if (srcType === targetType) continue;
        const edges = this.getEdges(srcType);
        for (const edge of edges) {
            if (edge.target === targetType && !seen.has(srcType)) {
                seen.add(srcType);
                results.push({ sourceType: srcType, edge: edge, cl: cl });
            }
        }
    }
    return results;
},

// The type context for the current picker scope
_pickerScopeType() {
    if (!this.pickerContext) return this.selectedType;
    if (this.pickerContext === 'source' || this.pickerContext === 'find') return this.selectedType;
    if (this.pickerContext?.startsWith?.('that:')) {
        const idx = parseInt(this.pickerContext.split(':')[1]);
        const c = this.clauses[idx];
        return c ? c.targetType : this.selectedType;
    }
    return this.selectedType;
},

// Get the target type of the THAT clause the picker is scoped to (for chaining relations)
_pickerThatTargetType() {
    if (!this.pickerContext?.startsWith?.('that:')) return null;
    const idx = parseInt(this.pickerContext.split(':')[1]);
    const c = this.clauses[idx];
    return c ? c.targetType : null;
},

// Compute chain depth for visual indentation (0 = first THAT, 1 = chained from first, etc.)
_chainDepth(tc) {
    let depth = 0;
    let current = tc;
    while (current && current.chainFromIdx !== null) {
        depth++;
        current = this.clauses[current.chainFromIdx];
        if (depth > 10) break;  // safety
    }
    return depth;
},

// ── FIND picker ──────────────────────────────────────────────
findPickerCategories() {
    const cats = [{ key: 'popular', name: 'Popular', icon: '⭐' }];
    for (const root of this.rootCategoryOrder) {
        const hasTypes = Object.entries(this.categoryLabels).some(([key, cl]) =>
            cl.root === root && (this.typeCounts[key] > 0 || this.pickerSearch)
        );
        if (hasTypes) {
            cats.push({ key: root.toLowerCase(), name: root, icon: this._rootIcon(root) });
        }
    }
    return cats;
},

findPickerItems() {
    const search = this.pickerSearch.toLowerCase();
    const isPopular = this.pickerCat === 'popular';

    let typeList = Object.entries(this.categoryLabels)
        .map(([key, cl]) => ({
            key, name: cl.name, icon: cl.icon, root: cl.root,
            count: this.typeCounts[key] || 0,
            nativeHint: cl.nativeTypes.length === 1
                ? (cl.nativeTypes[0].nativeType || cl.nativeTypes[0].table)
                : cl.nativeTypes.length + ' native types',
        }))
        .filter(t => t.count > 0 || search);

    if (search) {
        typeList = typeList.filter(t =>
            t.name.toLowerCase().includes(search) || t.root.toLowerCase().includes(search) || t.key.includes(search)
        );
    }

    if (isPopular || search) {
        typeList.sort((a, b) => b.count - a.count);
        const groups = {};
        for (const t of typeList) {
            if (!groups[t.root]) groups[t.root] = { root: t.root, types: [] };
            groups[t.root].types.push(t);
        }
        return this.rootCategoryOrder.filter(r => groups[r]).map(r => groups[r]);
    } else {
        const filtered = typeList.filter(t => t.root.toLowerCase() === this.pickerCat);
        filtered.sort((a, b) => b.count - a.count);
        const rootName = this.pickerCat.charAt(0).toUpperCase() + this.pickerCat.slice(1);
        return filtered.length > 0 ? [{ root: rootName, types: filtered }] : [];
    }
},

// ── ADD (+) picker — universal query constructor ─────────────
addPickerCategories() {
    const isTarget = this.pickerContext?.startsWith?.('that:');
    if (isTarget) {
        const clauseIdx = parseInt(this.pickerContext.split(':')[1]);
        const tc = this.clauses[clauseIdx];
        const targetType = tc?.targetType;
        const cats = [
            { key: 'popular',    name: 'Popular',    icon: '⭐' },
            { key: 'properties', name: 'Properties', icon: '🔲' },
        ];
        // Add relation categories from the THAT's target type (for chaining)
        if (targetType) {
            const edges = this.getEdges(targetType);
            const edgeRoots = new Set();
            for (const edge of edges) {
                const cl = this.categoryLabels[edge.target];
                if (cl) edgeRoots.add(cl.root);
            }
            // Include dynamic edge roots (both directions)
            const dynEdges = this._dynamicPivotCache[targetType] || [];
            for (const dp of dynEdges) {
                let catKey = this._objectTypeToCategoryKey(dp.peerType);
                if (!catKey && dp.peerType) catKey = this._objectTypeToCategoryKey(dp.peerType.toLowerCase());
                if (!catKey) catKey = this._inferPeerCategory(dp.relationship, dp.direction);
                if (catKey) {
                    const cl = this.categoryLabels[catKey];
                    if (cl) edgeRoots.add(cl.root);
                }
            }
            for (const root of this.rootCategoryOrder) {
                if (edgeRoots.has(root)) {
                    cats.push({ key: 'rel:' + root.toLowerCase(), name: root, icon: this._rootIcon(root) });
                }
            }
        }
        return cats;
    }
    const cats = [
        { key: 'popular',    name: 'Popular',    icon: '⭐' },
        { key: 'properties', name: 'Properties', icon: '🔲' },
    ];
    // Add root categories only for types reachable via edges from current selection
    const edges = this.getEdges(this.selectedType);
    const edgeRoots = new Set();
    for (const edge of edges) {
        const cl = this.categoryLabels[edge.target];
        if (cl) edgeRoots.add(cl.root);
    }
    // Include dynamic edge roots from graph discovery (both directions)
    const dynEdges = this._dynamicPivotCache[this.selectedType] || [];
    for (const dp of dynEdges) {
        let catKey = this._objectTypeToCategoryKey(dp.peerType);
        if (!catKey && dp.peerType) catKey = this._objectTypeToCategoryKey(dp.peerType.toLowerCase());
        if (!catKey) catKey = this._inferPeerCategory(dp.relationship, dp.direction);
        if (catKey) {
            const cl = this.categoryLabels[catKey];
            if (cl) edgeRoots.add(cl.root);
        }
    }
    for (const root of this.rootCategoryOrder) {
        if (edgeRoots.has(root)) {
            cats.push({ key: 'rel:' + root.toLowerCase(), name: root, icon: this._rootIcon(root) });
        }
    }
    // Add Pivot category if any types have edges TO current selection
    // Check both static reverse edges and dynamic inbound edges
    const hasStaticPivots = this._reverseEdgeTypes(this.selectedType).length > 0;
    const hasInboundDynamic = dynEdges.some(dp => dp.direction === 'inbound');
    if (hasStaticPivots || hasInboundDynamic) {
        cats.push({ key: 'pivot', name: 'Pivot', icon: '🔄' });
    }
    return cats;
},

addPickerItems() {
    const search = this.pickerSearch.toLowerCase();
    const cat = this.pickerCat;
    const sections = [];
    const isTarget = this.pickerContext?.startsWith?.('that:');

    if (cat === 'popular' || search) {

        const props = this._propertyItems().filter(p => !search || p.label.toLowerCase().includes(search) || p.descField?.toLowerCase().includes(search));
        if (props.length) sections.push({ title: 'Properties', items: props.slice(0, 8) });
        // Show relations: from source type, or from THAT target type if chaining
        const relSourceType = isTarget ? this._pickerThatTargetType() : null;
        const rels = this._relationItems(null, relSourceType).filter(r => !search || r.label.toLowerCase().includes(search));
        if (rels.length) sections.push({ title: 'Relations', items: rels.slice(0, 6) });
        // Show pivot options in popular/search
        if (!isTarget) {
            const pivots = this._pivotItems().filter(p => !search || p.label.toLowerCase().includes(search));
            if (pivots.length) sections.push({ title: 'Pivot', items: pivots.slice(0, 4) });
        }

    } else if (cat === 'properties') {
        const props = this._propertyItems().filter(p => !search || p.label.toLowerCase().includes(search));
        sections.push({ title: '', items: props });

    } else if (cat.startsWith('rel:')) {
        const rootName = cat.substring(4);
        const relSourceType = isTarget ? this._pickerThatTargetType() : null;
        const rels = this._relationItems(rootName, relSourceType);
        sections.push({ title: '', items: rels });

    } else if (cat === 'pivot') {
        const pivots = this._pivotItems().filter(p => !search || p.label.toLowerCase().includes(search));
        sections.push({ title: 'Prepend a new FIND type — current becomes first THAT', items: pivots });
    }

    return sections.filter(s => s.items.length > 0);
},



_propertyItems() {
    // Build complete property list from typeColumns definitions + actual result data
    const scopeType = this._pickerScopeType();
    const items = [];
    const seen = new Set();
    const hiddenFields = new Set(['HarvestTimestamp', 'HarvestRunId']);

    // 1. Start with defined typeColumns for the scope type
    let defined = this.typeColumns[scopeType];
    if (!defined) {
        // Check if scope type is an event type using the shared column set
        const scopeCl = this.categoryLabels[scopeType];
        if (scopeCl?.isEvent && scopeCl.nativeTypes[0]?.table === 'ASimAuthenticationEventLogs') {
            defined = this.typeColumns['_asim-auth'];
        }
    }
    if (!defined) defined = this.getColumnsForType();
    for (const col of defined) {
        if (hiddenFields.has(col.field)) continue;
        if (seen.has(col.field)) continue;
        seen.add(col.field);
        items.push({
            id: 'prop:' + col.field, kind: 'property', icon: '', label: col.label || col.field,
            hint: col.filterable ? 'Common filter' : '',
            descType: this._fieldType(col.field), description: 'Filter by ' + (col.label || col.field).toLowerCase() + '.',
            descField: col.kqlField || col.field, badge: this._fieldType(col.field), field: col.field,
            kqlField: col.kqlField,
        });
    }

    // 2. Discover additional columns from actual result data (source type only)
    if (scopeType === this.selectedType && this.results.length > 0) {
        for (const key of Object.keys(this.results[0])) {
            if (hiddenFields.has(key) || seen.has(key)) continue;
            seen.add(key);
            items.push({
                id: 'prop:' + key, kind: 'property', icon: '', label: this._fieldLabel(key),
                hint: '',
                descType: this._fieldType(key), description: 'Filter by ' + this._fieldLabel(key).toLowerCase() + '.',
                descField: key, badge: this._fieldType(key), field: key,
            });
        }

        // 2b. Surface Properties sub-fields as selectable columns (ARM Resources)
        // Picks up _group:'config' columns discovered by _allColumns()
        const allCols = this._allColumns();
        for (const col of allCols) {
            if (col._group !== 'config') continue;
            if (seen.has(col.field)) continue;
            seen.add(col.field);
            items.push({
                id: 'prop:' + col.field, kind: 'property', icon: '⚙', label: col.label,
                hint: 'Configuration',
                descType: 'Properties field', description: 'Filter by Properties.' + col._propKey + '.',
                descField: col.kqlField, badge: 'Config', field: col.field,
                kqlField: col.kqlField,
            });
        }
    }

    // 3. Inject edge columns when picker is scoped to a THAT clause
    if (this.pickerContext?.startsWith?.('that:')) {
        const clauseIdx = parseInt(this.pickerContext.split(':')[1]);
        const tc = this.clauses[clauseIdx];
        if (tc && tc.edge && tc.edge.edgeColumns) {
            for (const ec of tc.edge.edgeColumns) {
                if (seen.has(ec.alias)) continue;
                seen.add(ec.alias);
                items.push({
                    id: 'edgeprop:' + ec.alias, kind: 'edge-property', icon: '🔗', label: ec.label,
                    hint: 'Edge property',
                    descType: 'Edge column', description: 'Filter by ' + ec.label.toLowerCase() + ' on the relationship.',
                    descField: ec.alias, badge: 'Edge', field: ec.alias,
                    kqlField: ec.field.toLowerCase(),
                });
            }
        }
    }

    // 4. Sort: common filters first, then alphabetical
    items.sort((a, b) => {
        if (a.hint && !b.hint) return -1;
        if (!a.hint && b.hint) return 1;
        return a.label.localeCompare(b.label);
    });

    return items;
},

// Infer a human-readable label from a field name (e.g. "AppDisplayName" → "App Display Name")
_fieldLabel(field) {
    return field.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2');
},

// Infer field type from name and sample data
_fieldType(field) {
    if (this.results.length > 0) {
        const sample = this.results[0][field];
        if (sample === true || sample === false) return 'Boolean';
        if (typeof sample === 'object' && sample !== null) return 'Dynamic (JSON)';
        if (typeof sample === 'number') return 'Number';
        if (typeof sample === 'string' && /^\d{4}-\d{2}-\d{2}T/.test(sample)) return 'DateTime';
    }
    if (/enabled|required|synced/i.test(field)) return 'Boolean';
    if (/date|time|created|modified|expiry/i.test(field)) return 'DateTime';
    if (/credentials|properties|tags|roles|scopes|uris|names/i.test(field)) return 'Dynamic (JSON)';
    return 'Text property';
},

_isDateTimeField(field) {
    return this._fieldType(field) === 'DateTime';
},

// Reverse-lookup: match a display label back to a raw item key
_reverseFieldName(item, label) {
    if (!item || !label) return label;
    // Direct match
    for (const k of Object.keys(item)) {
        if (k === label) return k;
        if (this._fieldLabel(k) === label) return k;
    }
    // Condensed match (remove spaces)
    const condensed = label.replace(/\s+/g, '');
    for (const k of Object.keys(item)) {
        if (k.toLowerCase() === condensed.toLowerCase()) return k;
    }
    return label;
},

_relationItems(rootFilter, overrideSourceType) {
    const sourceType = overrideSourceType || this.selectedType;
    if (!sourceType) return [];
    const edges = this.getEdges(sourceType);
    const items = [];
    const seenKeys = new Set();

    // Static relations (existing)
    for (const edge of edges) {
        const cl = this.categoryLabels[edge.target];
        if (!cl) continue;
        const count = this.typeCounts[edge.target] || 0;
        if (rootFilter && cl.root.toLowerCase() !== rootFilter) continue;
        seenKeys.add(edge.target + ':' + (edge.relationship || edge.verb));
        items.push({
            id: 'rel:' + edge.target + ':' + edge.verb, kind: 'relation',
            icon: cl.icon, label: cl.name,
            hint: edge.verb,
            descType: edge.verb + ' → ' + cl.root + ' object',
            description: 'Find ' + (this.categoryLabels[sourceType]?.name || '') + ' that ' + edge.verb + ' ' + cl.name + '.',
            descField: edge.edgeTable,
            badge: count > 0 ? String(count) : '',
            targetType: edge.target,
            edge: edge,
            _chainFrom: overrideSourceType ? sourceType : null,
        });
    }

    // Dynamic forward relations from graph edge cache
    if (this._dynamicPivotCache[sourceType] === undefined) {
        this._discoverDynamicPivots(sourceType);
    }
    const dynamic = this._dynamicPivotCache[sourceType] || [];
    for (const dp of dynamic) {
        const isInbound = dp.direction === 'inbound';
        const isOutbound = dp.direction === 'outbound';
        if (!isOutbound && !isInbound) continue;

        let catKey = this._objectTypeToCategoryKey(dp.peerType);
        if (!catKey && dp.peerType) catKey = this._objectTypeToCategoryKey(dp.peerType.toLowerCase());
        if (!catKey) catKey = this._inferPeerCategory(dp.relationship, dp.direction);
        if (!catKey) continue;
        const dedupKey = catKey + ':' + dp.relationship + ':' + dp.direction;
        if (seenKeys.has(dedupKey)) continue;
        seenKeys.add(dedupKey);
        const cl = this.categoryLabels[catKey];
        if (!cl) continue;
        if (rootFilter && cl.root.toLowerCase() !== rootFilter) continue;

        const rawVerb = dp.relationship.replace(/_/g, ' ');
        // Inbound edges: flip verb to passive/reverse form for clarity
        const verb = isInbound ? this._invertVerb(rawVerb) : rawVerb;
        const edge = {
            verb: verb, target: catKey, joinMode: 'unified',
            relationship: dp.relationship, reverse: isInbound,
            sourceField: 'Id', targetField: 'Id',
            targetDisplayField: this._pivotDisplayField(catKey),
            edgeColumns: [
                { alias: 'Weight', label: 'Risk Weight', field: 'weight' },
                { alias: 'Plane', label: 'Security Plane', field: 'plane' },
            ],
        };
        items.push({
            id: 'dynrel:' + catKey + ':' + dp.relationship + ':' + dp.direction, kind: 'relation',
            icon: cl.icon, label: cl.name,
            hint: verb + (isOutbound ? ' →' : ' ←'),
            descType: (isInbound ? 'Inbound edge ← ' : 'Graph edge → ') + cl.root,
            description: dp.count + ' ' + dp.relationship + ' edge' + (dp.count > 1 ? 's' : '') + (isInbound ? ' (inbound)' : ''),
            badge: String(dp.count),
            targetType: catKey,
            edge: edge,
            _chainFrom: overrideSourceType ? sourceType : null,
        });
    }
    return items;
},

_pivotItems() {
    const currentType = this.selectedType;
    if (!currentType) return [];
    const reverseTypes = this._reverseEdgeTypes(currentType);
    const items = [];
    const seenKeys = new Set();

    // Static pivots (existing logic from _staticEdges + RBAC auto-gen)
    for (const { sourceType, edge, cl } of reverseTypes) {
        const count = this.typeCounts[sourceType] || 0;
        seenKeys.add(sourceType + ':' + (edge.relationship || edge.verb) + ':inbound');
        items.push({
            id: 'pivot:' + sourceType, kind: 'pivot',
            icon: cl.icon, label: cl.name,
            hint: edge.verb + ' →',
            descType: 'Pivot query',
            description: 'FIND ' + cl.name + ' THAT ' + edge.verb + ' ' + (this.categoryLabels[currentType]?.name || '') + '.',
            descField: edge.edgeTable,
            badge: count > 0 ? String(count) : '',
            pivotSourceType: sourceType,
            pivotEdge: edge,
        });
    }

    // Dynamic pivots from actual graph edges — trigger lazy discovery
    if (this._dynamicPivotCache[currentType] === undefined) {
        this._discoverDynamicPivots(currentType);
    }

    const dynamic = this._dynamicPivotCache[currentType] || [];
    for (const dp of dynamic) {
        // Resolve peer category: from UnifiedNodes type, or infer from relationship
        let catKey = this._objectTypeToCategoryKey(dp.peerType);
        if (!catKey && dp.peerType) {
            // peerType is a resource type like 'Microsoft.Web/sites' — try lowercase
            catKey = this._objectTypeToCategoryKey(dp.peerType.toLowerCase());
        }
        if (!catKey) {
            // Peer not in UnifiedNodes — infer from relationship verb
            catKey = this._inferPeerCategory(dp.relationship, dp.direction);
        }
        if (!catKey) continue; // truly unresolvable
        const dedupKey = catKey + ':' + dp.relationship + ':' + dp.direction;
        if (seenKeys.has(dedupKey)) continue;
        seenKeys.add(dedupKey);
        const cl = this.categoryLabels[catKey];
        if (!cl) continue;

        // Build human-readable verb
        const verb = dp.relationship.replace(/_/g, ' ');
        const hintDir = dp.direction === 'outbound' ? ' →' : ' ←';

        // Build compatible unified edge object for pivot execution
        // direction='inbound' means peer→us (normal traversal), 'outbound' means us→peer (reverse)
        const edge = {
            verb: verb,
            target: currentType,
            joinMode: 'unified',
            relationship: dp.relationship,
            reverse: dp.direction === 'outbound',
            sourceField: 'Id',
            targetField: 'Id',
            targetDisplayField: this._pivotDisplayField(currentType),
            edgeColumns: [
                { alias: 'Weight', label: 'Risk Weight', field: 'weight' },
                { alias: 'Plane', label: 'Security Plane', field: 'plane' },
            ],
        };

        items.push({
            id: 'dynpivot:' + catKey + ':' + dp.relationship,
            kind: 'pivot',
            icon: cl.icon,
            label: cl.name,
            hint: verb + hintDir,
            descType: 'Graph edge',
            description: dp.count + ' ' + dp.relationship + ' edge' + (dp.count > 1 ? 's' : '') + ' (' + dp.direction + ')',
            badge: String(dp.count),
            pivotSourceType: catKey,
            pivotEdge: edge,
        });
    }

    return items;
},

addPickerSelect(item) {
    if (item.kind === 'property' || item.kind === 'edge-property') {
        const isTarget = this.pickerContext?.startsWith?.('that:');
        if (isTarget) {
            const clauseIdx = parseInt(this.pickerContext.split(':')[1]);
            const tc = this.clauses[clauseIdx];
            if (!tc) { this.closePicker(); return; }
            // Edge properties go to edgeFilters, target properties to targetFilters
            const isEdge = item.kind === 'edge-property';
            const arr = isEdge ? 'edgeFilters' : 'targetFilters';
            if (!tc[arr]) tc[arr] = [];
            // For edge properties, default to 'in' (multi-select) and auto-open dropdown
            const defaultOp = isEdge ? 'in' : 'contains';
            const defaultOpLabel = isEdge ? 'equals one of' : 'contains';
            const tfi = tc[arr].length;
            tc[arr].push({
                column: item.label, field: item.field, kqlField: item.kqlField,
                op: defaultOp, opLabel: defaultOpLabel,
                value: '', values: [], displayValue: '...', kql: '', _new: true,
                isEdge: isEdge,
            });
            this.closePicker();
            this.$nextTick(() => {
                const filterKey = clauseIdx + ':' + arr + ':' + tfi;
                this.editingTargetFilter = filterKey;
                if (isEdge) {
                    // Auto-open multi-select dropdown and trigger value discovery
                    const table = this._thatFilterTable(tc, { _isEdge: true });
                    this.toggleMultiSelect('that:' + filterKey, item.field, table);
                }
            });
        } else {
            // Add as source WHERE clause
            this.closePicker();
            const idx = this.clauses.length;
            const isDateTime = this._isDateTimeField(item.field);
            if (isDateTime) {
                // DateTime: default to "last 24 hours" — auto-commit
                const c = {
                    type: 'where',
                    column: item.label, field: item.field,
                    op: 'ago24h', opLabel: 'last 24h',
                    value: '24h', displayValue: '24h',
                    kql: item.field + ' >= ago(24h)',
                };
                this.clauses.push(c);
                this.search();
            } else {
                this.clauses.push({
                    type: 'where',
                    column: item.label, field: item.field,
                    op: 'contains', opLabel: 'contains',
                    value: '', displayValue: '...', kql: '', _new: true,
                });
                this.$nextTick(() => {
                    this.editingClauseIdx = idx;
                });
            }
        }
    } else if (item.kind === 'relation') {
        // Add THAT clause with edge definition
        const isChained = this.pickerContext?.startsWith?.('that:');
        let chainFromIdx = null;
        if (isChained) {
            chainFromIdx = parseInt(this.pickerContext.split(':')[1]);
        }
        this.closePicker();
        const cl = this.categoryLabels[item.targetType];
        const newThat = {
            type: 'that',
            verb: item.edge.verb,
            targetType: item.targetType,
            targetLabel: cl.name,
            targetIcon: cl.icon,
            edge: item.edge,
            targetFilters: [],
            edgeFilters: [],
            chainFromIdx: chainFromIdx,  // null = chains from FIND, number = chains from THAT at that clause index
        };
        if (chainFromIdx !== null) {
            // Insert right after the parent THAT clause
            this.clauses.splice(chainFromIdx + 1, 0, newThat);
            // Fix up any chainFromIdx references that shifted
            for (const c of this.clauses) {
                if (c.type === 'that' && c.chainFromIdx !== null && c.chainFromIdx !== undefined && c !== newThat && c.chainFromIdx > chainFromIdx) {
                    c.chainFromIdx++;
                }
            }
        } else {
            this.clauses.push(newThat);
        }
        this.search();
    } else if (item.kind === 'pivot') {
        // Pivot: prepend new FIND type, demote current FIND to first THAT
        this.closePicker();
        const oldType = this.selectedType;
        const oldCl = this.categoryLabels[oldType];
        const newType = item.pivotSourceType;
        const edge = item.pivotEdge;

        // Collect existing WHERE clauses and remove from clauses array
        const oldWheres = this.clauses.filter(c => c.type === 'where');
        this.clauses = this.clauses.filter(c => c.type !== 'where');

        // Create new THAT clause: new FIND type → old FIND type via the edge
        const newThat = {
            type: 'that',
            verb: edge.verb,
            targetType: oldType,
            targetLabel: oldCl.name,
            targetIcon: oldCl.icon,
            edge: edge,
            targetFilters: [],
            edgeFilters: [],
            chainFromIdx: null,  // chains from new FIND
        };

        // Convert old WHERE clauses to targetFilters on the new THAT
        for (const w of oldWheres) {
            if (w.kql) {
                newThat.targetFilters.push({
                    column: w.column, field: w.field, kqlField: w.kqlField,
                    op: w.op, opLabel: w.opLabel,
                    value: w.value, values: w.values,
                    displayValue: w.displayValue, kql: w.kql,
                    isEdge: false,
                });
            }
        }

        // Insert new THAT at position 0 (before existing THAT clauses)
        this.clauses.unshift(newThat);

        // Fix chainFromIdx: existing THATs with null (was from FIND) now chain from index 0
        for (let i = 1; i < this.clauses.length; i++) {
            const c = this.clauses[i];
            if (c.type === 'that') {
                if (c.chainFromIdx === null || c.chainFromIdx === undefined) {
                    c.chainFromIdx = 0;  // chain from new first THAT
                } else {
                    c.chainFromIdx++;  // shift by 1 due to unshift
                }
            }
        }

        // Switch FIND to the new pivot type
        this.selectedType = newType;
        this.search();
    }
},

// ── Clause management ────────────────────────────────────────
commitClause(idx) {
    if (idx === null || idx === undefined) return;
    const c = this.clauses[idx];
    if (!c) return;
    if (c._new) {
        delete c._new;
        return;
    }
    if (c.type === 'where') {
        // DateTime ago presets always have a value
        if ((!c.value || !c.value.trim()) && !c.op.startsWith('ago')) {
            this.clauses.splice(idx, 1);
            this.editingClauseIdx = null;
            return;
        }
        c.value = c.value.trim();
        this.updateClauseKql(idx);
    }
    this.editingClauseIdx = null;
    this.search();
},

updateClauseKql(idx) {
    const c = this.clauses[idx];
    if (!c || c.type !== 'where') return;
    const fld = c.kqlField || c.field;

    // DateTime operators
    if (c.op.startsWith('ago')) {
        const agoMap = { ago1h: '1h', ago24h: '24h', ago7d: '7d', ago30d: '30d' };
        const period = agoMap[c.op] || '30d';
        c.kql = fld + ' >= ago(' + period + ')';
        c.opLabel = 'last ' + period;
        c.displayValue = period;
        c.value = period;
        return;
    }
    if (c.op === 'dt>=') {
        if (!c.value) { c.kql = ''; c.opLabel = 'after'; c.displayValue = '...'; return; }
        c.kql = fld + ' >= datetime("' + c.value + '")';
        c.opLabel = 'after';
        c.displayValue = c.value.replace('T', ' ');
        return;
    }
    if (c.op === 'dt<=') {
        if (!c.value) { c.kql = ''; c.opLabel = 'before'; c.displayValue = '...'; return; }
        c.kql = fld + ' <= datetime("' + c.value + '")';
        c.opLabel = 'before';
        c.displayValue = c.value.replace('T', ' ');
        return;
    }
    if (c.op === 'dtbetween') {
        if (!c.value && !c.valueTo) { c.kql = ''; c.opLabel = 'between'; c.displayValue = '...'; return; }
        const from = c.value || '';
        const to = c.valueTo || '';
        if (from && to) {
            c.kql = fld + ' between (datetime("' + from + '") .. datetime("' + to + '"))';
            c.displayValue = from.slice(5).replace('T', ' ') + ' → ' + to.slice(5).replace('T', ' ');
        } else if (from) {
            c.kql = fld + ' >= datetime("' + from + '")';
            c.displayValue = 'from ' + from.replace('T', ' ');
        } else {
            c.kql = fld + ' <= datetime("' + to + '")';
            c.displayValue = 'to ' + to.replace('T', ' ');
        }
        c.opLabel = 'between';
        return;
    }

    // Multi-value operators
    if (c.op === 'in' || c.op === '!in') {
        const vals = c.values || [];
        if (vals.length === 0) { c.kql = ''; c.displayValue = '...'; c.opLabel = c.op === 'in' ? 'equals one of' : 'not one of'; return; }
        const escaped = vals.map(v => '"' + v.replace(/"/g, '\\"') + '"').join(', ');
        c.kql = fld + (c.op === '!in' ? ' !in' : ' in') + ' (' + escaped + ')';
        c.displayValue = vals.length === 1 ? vals[0] : vals.length + ' options';
        c.opLabel = c.op === 'in' ? 'equals one of' : 'not one of';
        c.value = vals.join(', ');
        return;
    }
    if (!c.value) return;
    const escaped = c.value.replace(/"/g, '\\"');
    const opLabels = {
        'contains': 'contains', '!contains': 'not contains',
        '==': 'equals', '!=': 'not equals',
        'startswith': 'starts with', 'endswith': 'ends with'
    };
    c.opLabel = opLabels[c.op] || c.op;
    c.displayValue = c.value.length > 25 ? c.value.substring(0, 25) + '…' : c.value;

    if (c.op === 'contains') {
        c.kql = fld + ' contains "' + escaped + '"';
    } else if (c.op === '!contains') {
        c.kql = fld + ' !contains "' + escaped + '"';
    } else if (c.op === 'startswith') {
        c.kql = fld + ' startswith "' + escaped + '"';
    } else if (c.op === 'endswith') {
        c.kql = fld + ' endswith "' + escaped + '"';
    } else if (c.value === 'true' || c.value === 'false') {
        c.kql = fld + ' ' + c.op + ' ' + c.value;
    } else {
        c.kql = fld + ' ' + c.op + ' "' + escaped + '"';
    }
},

removeClause(idx) {
    this.clauses.splice(idx, 1);
    this.editingClauseIdx = null;
    this.search();
},

// Clause accessors for multi-row template (annotate with _idx for original position)
sourceWhereClauses() {
    return this.clauses
        .map((c, i) => { c._idx = i; return c; })
        .filter(c => c.type === 'where');
},
getThatClauses() {
    return this.clauses
        .map((c, i) => { c._idx = i; return c; })
        .filter(c => c.type === 'that');
},

// Merge target + edge filters into a single display array
allThatFilters(tc) {
    const items = [];
    const clauseIdx = tc._idx;
    const realTc = this.clauses[clauseIdx];
    if (realTc.targetFilters) {
        for (let i = 0; i < realTc.targetFilters.length; i++) {
            const tf = realTc.targetFilters[i];
            items.push(Object.assign(tf, { _key: clauseIdx + ':targetFilters:' + i, _isEdge: false }));
        }
    }
    if (realTc.edgeFilters) {
        for (let i = 0; i < realTc.edgeFilters.length; i++) {
            const ef = realTc.edgeFilters[i];
            items.push(Object.assign(ef, { _key: clauseIdx + ':edgeFilters:' + i, _isEdge: true }));
        }
    }
    return items;
},

// Parse compound key "clauseIdx:arrayName:filterIdx"
_parseThatFilterKey(key) {
    const parts = key.split(':');
    return { clauseIdx: parseInt(parts[0]), arr: parts[1], filterIdx: parseInt(parts[2]) };
},

commitThatFilter(key) {
    const { clauseIdx, arr, filterIdx } = this._parseThatFilterKey(key);
    const tc = this.clauses[clauseIdx];
    if (!tc || !tc[arr]) return;
    const tf = tc[arr][filterIdx];
    if (!tf) return;
    if (tf._new) { delete tf._new; return; }
    if (!tf.value || !tf.value.trim()) {
        tc[arr].splice(filterIdx, 1);
    } else {
        this._updateFilterKql(tf);
        tf.displayValue = tf.value.length > 25 ? tf.value.substring(0, 25) + '…' : tf.value;
    }
    this.editingTargetFilter = null;
    this.search();
},
removeThatFilter(key) {
    const { clauseIdx, arr, filterIdx } = this._parseThatFilterKey(key);
    const tc = this.clauses[clauseIdx];
    if (!tc || !tc[arr]) return;
    tc[arr].splice(filterIdx, 1);
    this.editingTargetFilter = null;
    this.search();
},
updateThatFilterKql(key) {
    const { clauseIdx, arr, filterIdx } = this._parseThatFilterKey(key);
    const tc = this.clauses[clauseIdx];
    if (!tc || !tc[arr]) return;
    this._updateFilterKql(tc[arr][filterIdx]);
},
// Shared KQL builder for both source and target filters
_updateFilterKql(f) {
    const fld = f.kqlField || f.field;
    // DateTime operators
    if (f.op.startsWith('ago')) {
        const agoMap = { ago1h: '1h', ago24h: '24h', ago7d: '7d', ago30d: '30d' };
        const period = agoMap[f.op] || '30d';
        f.kql = fld + ' >= ago(' + period + ')';
        f.opLabel = 'last ' + period;
        f.displayValue = period;
        f.value = period;
        return;
    }
    if (f.op === 'dt>=') {
        if (!f.value) { f.kql = ''; f.opLabel = 'after'; f.displayValue = '...'; return; }
        f.kql = fld + ' >= datetime("' + f.value + '")';
        f.opLabel = 'after'; f.displayValue = f.value.replace('T', ' ');
        return;
    }
    if (f.op === 'dt<=') {
        if (!f.value) { f.kql = ''; f.opLabel = 'before'; f.displayValue = '...'; return; }
        f.kql = fld + ' <= datetime("' + f.value + '")';
        f.opLabel = 'before'; f.displayValue = f.value.replace('T', ' ');
        return;
    }
    if (f.op === 'dtbetween') {
        const from = f.value || '', to = f.valueTo || '';
        if (!from && !to) { f.kql = ''; f.opLabel = 'between'; f.displayValue = '...'; return; }
        if (from && to) {
            f.kql = fld + ' between (datetime("' + from + '") .. datetime("' + to + '"))';
            f.displayValue = from.slice(5).replace('T', ' ') + ' → ' + to.slice(5).replace('T', ' ');
        } else if (from) {
            f.kql = fld + ' >= datetime("' + from + '")'; f.displayValue = 'from ' + from.replace('T', ' ');
        } else {
            f.kql = fld + ' <= datetime("' + to + '")'; f.displayValue = 'to ' + to.replace('T', ' ');
        }
        f.opLabel = 'between';
        return;
    }
    // Multi-value operators
    if (f.op === 'in' || f.op === '!in') {
        const vals = f.values || [];
        if (vals.length === 0) { f.kql = ''; f.displayValue = '...'; return; }
        const escaped = vals.map(v => '"' + v.replace(/"/g, '\\"') + '"').join(', ');
        f.kql = fld + (f.op === '!in' ? ' !in' : ' in') + ' (' + escaped + ')';
        f.displayValue = vals.length === 1 ? vals[0] : vals.length + ' options';
        f.opLabel = f.op === 'in' ? 'equals one of' : 'not one of';
        f.value = vals.join(', ');  // for display compat
        return;
    }
    if (!f || !f.value) { f.kql = ''; return; }
    const v = f.value.trim();
    if (v === 'true' || v === 'false') {
        f.kql = fld + ' == ' + v;
    } else if (f.op === '==' || f.op === '!=') {
        f.kql = fld + ' ' + f.op + ' "' + v.replace(/"/g, '\\"') + '"';
    } else if (f.op === '!contains') {
        f.kql = 'not(' + fld + ' contains "' + v.replace(/"/g, '\\"') + '")';
    } else {
        f.kql = fld + ' ' + f.op + ' "' + v.replace(/"/g, '\\"') + '"';
    }
    f.opLabel = f.op === '==' ? 'equals' : f.op === '!=' ? 'not equals' : f.op === '!contains' ? 'not contains' : f.op;
},

// Discover distinct values for a field from the database
async _discoverValues(table, field, nativeTypeFilter) {
    const key = table + ':' + (nativeTypeFilter || '') + ':' + field;
    if (this._valuesCache[key]) return this._valuesCache[key].values;
    this._valuesCache[key] = { values: [], loading: true };
    try {
        let q;
        if (table === '__unified__') {
            // Edge property values from UnifiedEdgesEnriched
            const colMap = { Weight: 'weight', Plane: 'plane', Controls: 'controls' };
            const col = colMap[field] || field.toLowerCase();
            q = 'UnifiedEdgesEnriched() | where isnotempty(' + col + ') | summarize count() by _v=tostring(' + col + ') | top 100 by count_ desc | project ' + field + '=_v';
        } else {
            q = this._querySource(table) + this._dedupKql(table);
            if (nativeTypeFilter) q += ' | where ResourceType =~ "' + nativeTypeFilter + '"';
            q += ' | where isnotempty(' + field + ') | summarize count() by ' + field + ' | top 100 by count_ desc | project ' + field;
        }
        const r = await this.kql(q);
        const vals = r && r.rows ? r.rows.map(row => String(row[field] ?? '')).filter(v => v) : [];
        this._valuesCache[key] = { values: vals, loading: false };
        return vals;
    } catch (err) {
        console.error('Value discovery failed:', err);
        this._valuesCache[key] = { values: [], loading: false };
        return [];
    }
},

// Get the cache key for value discovery (includes nativeType filter for Resources)
_valuesCacheKey(table, field, typeKey) {
    let nativeType = '';
    if (typeKey) {
        const cl = this.categoryLabels[typeKey];
        if (cl && cl.nativeTypes.length === 1 && cl.nativeTypes[0].nativeType) {
            nativeType = cl.nativeTypes[0].nativeType;
        }
    }
    return table + ':' + nativeType + ':' + field;
},

// Resolve the table name for a type key
_tableForType(typeKey) {
    const cl = this.categoryLabels[typeKey];
    if (!cl) return null;
    return cl.nativeTypes[0]?.table || null;
},

// Resolve table for a THAT filter's value discovery
_thatFilterTable(tc, tf) {
    if (tf._isEdge && tc.edge?.roleDefJoin) return 'RoleDefinitions';
    if (tf._isEdge && tc.edge?.joinMode === 'unified') return '__unified__';
    if (tf._isEdge) return tc.edge?.edgeTable || '';
    return this._tableForType(tc.targetType) || '';
},

// Resolve type key for THAT filter's value discovery (for target filters)
_thatFilterType(tc, tf) {
    if (tf._isEdge) return null;  // edge props use table directly
    return tc.targetType;
},

// Toggle multi-select dropdown open, triggering value discovery
async toggleMultiSelect(key, field, tableOrType) {
    this.multiSelectSearch = '';
    if (this.multiSelectOpen === key) {
        this.multiSelectOpen = null;
        return;
    }
    this.multiSelectOpen = key;
    // Resolve table and optional nativeType filter
    let table = tableOrType;
    let nativeType = null;
    if (tableOrType && this.categoryLabels[tableOrType]) {
        table = this._tableForType(tableOrType);
        const cl = this.categoryLabels[tableOrType];
        if (cl.nativeTypes.length === 1 && cl.nativeTypes[0].nativeType) {
            nativeType = cl.nativeTypes[0].nativeType;
        }
    }
    if (table && field) {
        await this._discoverValues(table, field, nativeType);
    }
},

// Toggle a value in/out of a filter's values array
toggleMultiValue(filter, val) {
    if (!filter.values) filter.values = [];
    const idx = filter.values.indexOf(val);
    if (idx >= 0) {
        filter.values.splice(idx, 1);
    } else {
        filter.values.push(val);
    }
},

// When operator changes to in/!in on a source WHERE, auto-discover values
async onOpChange(clause, msKey, typeKey) {
    if (clause.op === 'in' || clause.op === '!in') {
        if (!clause.values) clause.values = [];
        // If switching from equals with a value, seed into values array
        if (clause.value && clause.values.length === 0) {
            clause.values.push(clause.value);
        }
        this.multiSelectSearch = '';
        this.multiSelectOpen = msKey;
        const table = this._tableForType(typeKey);
        let nativeType = null;
        if (typeKey) {
            const cl = this.categoryLabels[typeKey];
            if (cl && cl.nativeTypes.length === 1 && cl.nativeTypes[0].nativeType) {
                nativeType = cl.nativeTypes[0].nativeType;
            }
        }
        if (table && clause.field) {
            await this._discoverValues(table, clause.field, nativeType);
        }
    } else {
        this.multiSelectOpen = null;
    }
},

// When operator changes to in/!in on a THAT filter, auto-discover values
async onThatOpChange(tf, tc) {
    if (tf.op === 'in' || tf.op === '!in') {
        if (!tf.values) tf.values = [];
        if (tf.value && tf.values.length === 0) {
            tf.values.push(tf.value);
        }
        this.multiSelectSearch = '';
        this.multiSelectOpen = 'that:' + tf._key;
        const table = this._thatFilterTable(tc, tf);
        if (table && tf.field) {
            await this._discoverValues(table, tf.field);
        }
    } else {
        this.multiSelectOpen = null;
    }
},

// Detail panel quick-filter (adds WHERE clause directly)
addFilterFromDetail(field, value, label) {
    const escaped = value.replace(/"/g, '\\"');
    const isDateTime = this._isDateTimeField(field);
    const kql = isDateTime
        ? field + ' == datetime("' + value + '")'
        : (value === 'true' || value === 'false')
            ? field + ' == ' + value
            : field + ' == "' + escaped + '"';
    const dv = value.length > 25 ? value.substring(0, 25) + '…' : value;

    // If detail panel is showing a target entity, add filter to matching THAT clause
    if (this.detailTypeOverride) {
        const tc = this.clauses.find(c => c.type === 'that' && c.targetType === this.detailTypeOverride);
        if (tc) {
            if (!tc.targetFilters) tc.targetFilters = [];
            tc.targetFilters.push({ column: label, field, op: '==', opLabel: 'equals', value, displayValue: dv, kql });
            this.search();
            return;
        }
    }

    this.clauses.push({ type: 'where', column: label, field, op: '==', opLabel: 'equals', value, displayValue: dv, kql });
    this.search();
},

};
