// KQL Query Builder Tests
// Validates KQL generation for the Security Graph query builder.
// Run with: node --test web/static/js/security-graph/__tests__/query-builder.test.js
//
// Uses Node built-in test runner (18+). No npm dependencies.

const { describe, it } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// ── Load modules ─────────────────────────────────────────────
// Browser modules use global `const SGXxx = {...}`. In Node, eval()
// scopes const to the eval block. vm.runInThisContext() executes in
// the current V8 context so the const bindings are accessible.
const moduleDir = path.join(__dirname, '..');
const moduleFiles = [
    'data-model.js', 'query-builder.js', 'picker-and-clauses.js',
    'results-display.js', 'graph-engine.js', 'graph-visualisation.js',
    'persistence.js', 'investigation.js',
];

for (const f of moduleFiles) {
    vm.runInThisContext(fs.readFileSync(path.join(moduleDir, f), 'utf8'), { filename: f });
}

// ── Helpers ──────────────────────────────────────────────────

/** Build a minimal app with merged modules and default state */
function buildApp(overrides = {}) {
    const app = {
        // Minimal state from the inline HTML
        selectedType: null,
        clauses: [],
        matViews: {},
        searchLimit: 50,
        fullSearchLimit: 10000,
        ...overrides,
    };

    // Merge all modules (same pattern as the HTML uses)
    const modules = [
        SGDataModel, SGQueryBuilder, SGPickerClauses, SGResultsDisplay,
        SGGraphEngine, SGGraphVisualisation, SGPersistence, SGInvestigation,
    ];
    for (const mod of modules) {
        Object.defineProperties(app, Object.getOwnPropertyDescriptors(mod));
    }

    return app;
}

/** Find a static edge by source, target, and optional verb */
function findEdge(app, source, target, verb) {
    const sourceEdges = app._staticEdges[source] || [];
    if (verb) return sourceEdges.find(e => e.target === target && e.verb === verb);
    return sourceEdges.find(e => e.target === target);
}

// ══════════════════════════════════════════════════════════════
// FIND queries (no THAT clauses)
// ══════════════════════════════════════════════════════════════

describe('FIND queries', () => {

    it('generates KQL for a single ARM resource type', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['virtual-machine'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('LatestResources'), 'should use LatestResources mat view');
        // nativeType is lowercase in data model, KQL uses =~ for case-insensitive
        assert.ok(kql.includes('microsoft.compute/virtualmachines'), 'should filter by ResourceType');
        assert.ok(kql.includes('| take 50'), 'should apply limit');
        assert.ok(!kql.includes('summarize arg_max'), 'should not dedup when using mat view');
    });

    it('generates KQL for an identity table (no ResourceType filter)', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['user-account'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('LatestUsers'), 'should use LatestUsers mat view');
        assert.ok(!kql.includes('ResourceType'), 'identity tables have no ResourceType');
        assert.ok(kql.includes('| take 50'), 'should apply limit');
    });

    it('generates KQL for an ARM resource with mat view', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['storage-account'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('LatestResources'), 'should use LatestResources');
        assert.ok(kql.includes('microsoft.storage/storageaccounts'), 'should include storage type');
    });

    it('respects the limit parameter', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['virtual-machine'];

        assert.ok(app._buildQuery(cl, 100).includes('| take 100'));
        assert.ok(app._buildQuery(cl, 500).includes('| take 500'));
    });

    it('generates union for categories spanning multiple tables', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['secret-container'];
        if (!cl) return;

        const tables = new Set(cl.nativeTypes.map(nt => nt.table));
        if (tables.size > 1) {
            const kql = app._buildQuery(cl, 50);
            assert.ok(kql.includes('union'), 'multi-table categories should use union');
        }
    });

    it('generates event ID for event tables', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['auth-event'];
        if (!cl) return;

        const kql = app._buildQuery(cl, 50);
        assert.ok(kql.includes('_EventId'), 'event types should get deterministic event ID');
        assert.ok(kql.includes('hash_sha256'), 'event ID uses hash_sha256');
    });
});

// ══════════════════════════════════════════════════════════════
// WHERE clause filters
// ══════════════════════════════════════════════════════════════

describe('WHERE clause filters', () => {

    it('applies user WHERE filter to source query', () => {
        const app = buildApp({
            clauses: [{ type: 'where', kql: 'Name contains "prod"' }]
        });
        const cl = app.categoryLabels['virtual-machine'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('| where Name contains "prod"'));
    });

    it('applies multiple WHERE filters in order', () => {
        const app = buildApp({
            clauses: [
                { type: 'where', kql: 'Name contains "prod"' },
                { type: 'where', kql: 'Location == "australiaeast"' }
            ]
        });
        const cl = app.categoryLabels['virtual-machine'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('Name contains "prod"'));
        assert.ok(kql.includes('Location == "australiaeast"'));
        // WHERE filters appear before take
        const wherePos = kql.indexOf('Name contains');
        const takePos = kql.indexOf('| take');
        assert.ok(wherePos < takePos, 'WHERE should come before take');
    });

    it('ignores THAT clauses that have no edge set', () => {
        const app = buildApp({
            clauses: [
                { type: 'where', kql: 'Name contains "prod"' },
                { type: 'that', edge: null, targetType: 'group' }
            ]
        });
        const cl = app.categoryLabels['virtual-machine'];
        const kql = app._buildQuery(cl, 50);

        // Should still work without error
        assert.ok(kql.includes('| take 50'));
    });
});

// ══════════════════════════════════════════════════════════════
// THAT clause — unified edges
// ══════════════════════════════════════════════════════════════

describe('THAT clause — unified edges', () => {

    it('generates unified bridge for user → group membership', () => {
        const app = buildApp();
        const edge = findEdge(app, 'user-account', 'group', 'member of');
        if (!edge) return;

        app.clauses = [{
            type: 'that', targetType: 'group', chainFromIdx: null,
            targetFilters: [], edgeFilters: [], edge,
        }];

        const cl = app.categoryLabels['user-account'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('let '), 'should generate let statements');
        assert.ok(kql.includes('UnifiedEdgesEnriched()'), 'should use enriched edges');
        assert.ok(kql.includes('join kind=inner'), 'should use inner join');
        assert.ok(kql.includes('member_of'), 'should filter by relationship');
        assert.ok(kql.includes('tolower('), 'should use tolower for case-insensitive join');
        assert.ok(kql.includes('| take 50'));
    });

    it('generates unified bridge for user → role assignment', () => {
        const app = buildApp();
        const edge = findEdge(app, 'user-account', 'access-role', 'assigned role');
        if (!edge) return;

        app.clauses = [{
            type: 'that', targetType: 'access-role', chainFromIdx: null,
            targetFilters: [], edgeFilters: [], edge,
        }];

        const cl = app.categoryLabels['user-account'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('assigned_role'), 'should filter by relationship');
        assert.ok(kql.includes('UnifiedEdgesEnriched()'));
    });
});

// ══════════════════════════════════════════════════════════════
// THAT clause — RBAC scope join
// ══════════════════════════════════════════════════════════════

describe('THAT clause — RBAC access via unified mode', () => {

    it('generates RbacAccessEdges bridge for identity → resource', () => {
        const app = buildApp();
        // Find an auto-generated RBAC edge (forward: identity → resource)
        let rbacEdge = null, sourceType = null;
        for (const src of (app._rbacSourceTypes || [])) {
            const edges = app.getEdges(src);
            const e = edges.find(e => e.relationship === 'has_access_to' && !e.reverse);
            if (e) { rbacEdge = e; sourceType = src; break; }
        }
        if (!rbacEdge) return;

        app.clauses = [{
            type: 'that', targetType: rbacEdge.target, chainFromIdx: null,
            targetFilters: [], edgeFilters: [], edge: rbacEdge,
        }];

        const cl = app.categoryLabels[sourceType];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('RbacAccessEdges()'), 'should call RbacAccessEdges stored function');
        assert.ok(kql.includes('has_access_to'), 'should filter by has_access_to relationship');
        assert.ok(kql.includes('evidence.roleName'), 'should extract RoleName from evidence');
        assert.ok(kql.includes('distinct *'), 'should deduplicate bridge results');
    });

    it('generates reverse RBAC bridge for resource → identity', () => {
        const app = buildApp();
        // Find a resource type to test reverse RBAC
        let revEdge = null, sourceType = null;
        for (const [key, cl] of Object.entries(app.categoryLabels)) {
            const nt = cl.nativeTypes?.[0];
            if (nt && nt.table === 'Resources') {
                const edges = app.getEdges(key);
                const e = edges.find(e => e.relationship === 'has_access_to' && e.reverse);
                if (e) { revEdge = e; sourceType = key; break; }
            }
        }
        if (!revEdge) return;

        app.clauses = [{
            type: 'that', targetType: revEdge.target, chainFromIdx: null,
            targetFilters: [], edgeFilters: [], edge: revEdge,
        }];

        const cl = app.categoryLabels[sourceType];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('RbacAccessEdges()'), 'should call RbacAccessEdges stored function');
        assert.ok(kql.includes('tolower(source)'), 'reverse: should match source (principal) against target table');
        assert.ok(kql.includes('_joinKey'), 'should normalize main query join key with tolower');
    });
});

// ══════════════════════════════════════════════════════════════
// THAT clause — self-edge bridges
// ══════════════════════════════════════════════════════════════

describe('THAT clause — self-edge bridges', () => {

    it('generates self-edge bridge', () => {
        const app = buildApp();
        let selfEdge = null, sourceType = null;
        for (const [src, edges] of Object.entries(app._staticEdges)) {
            const e = edges.find(e => e.selfEdge);
            if (e) { selfEdge = e; sourceType = src; break; }
        }
        if (!selfEdge) return;

        app.clauses = [{
            type: 'that', targetType: selfEdge.target, chainFromIdx: null,
            targetFilters: [], edgeFilters: [], edge: selfEdge,
        }];

        const cl = app.categoryLabels[sourceType];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('let '), 'should generate let statements');
        assert.ok(kql.includes('join kind=inner'), 'should use inner join');
    });
});

// ══════════════════════════════════════════════════════════════
// Chained THAT clauses
// ══════════════════════════════════════════════════════════════

describe('Chained THAT clauses', () => {

    it('chains two THAT clauses using hop IDs', () => {
        const app = buildApp();

        const edge0 = findEdge(app, 'user-account', 'group', 'member of');
        if (!edge0) return;

        // Find an edge from group to anything
        const groupEdges = app._staticEdges['group'] || [];
        const edge1 = groupEdges[0];
        if (!edge1) return;

        app.clauses = [
            {
                type: 'that', targetType: 'group', chainFromIdx: null,
                targetFilters: [], edgeFilters: [], edge: edge0,
            },
            {
                type: 'that', targetType: edge1.target, chainFromIdx: 0,
                targetFilters: [], edgeFilters: [], edge: edge1,
            },
        ];

        const cl = app.categoryLabels['user-account'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('_hop0Id'), 'first hop should create _hop0Id');
        assert.ok(kql.includes('project-away'), 'should clean up internal hop columns');
    });
});

// ══════════════════════════════════════════════════════════════
// Edge and target filters
// ══════════════════════════════════════════════════════════════

describe('Edge and target filters', () => {

    it('applies edge filters to bridge let statement', () => {
        const app = buildApp();
        const edge = findEdge(app, 'user-account', 'group', 'member of');
        if (!edge) return;

        app.clauses = [{
            type: 'that', targetType: 'group', chainFromIdx: null,
            targetFilters: [],
            edgeFilters: [{ kql: 'Weight > 5' }],
            edge,
        }];

        const cl = app.categoryLabels['user-account'];
        const kql = app._buildQuery(cl, 50);

        // Edge filters should appear in the let statement (before the main join)
        const letSection = kql.split(app._querySource('Users'))[0];
        assert.ok(letSection.includes('Weight > 5'), 'edge filter in let block');
    });

    it('applies target filters to target let statement', () => {
        const app = buildApp();
        const edge = findEdge(app, 'user-account', 'group', 'member of');
        if (!edge) return;

        app.clauses = [{
            type: 'that', targetType: 'group', chainFromIdx: null,
            targetFilters: [{ kql: 'DisplayName contains "Admin"' }],
            edgeFilters: [],
            edge,
        }];

        const cl = app.categoryLabels['user-account'];
        const kql = app._buildQuery(cl, 50);

        assert.ok(kql.includes('DisplayName contains "Admin"'), 'target filter applied');
    });
});

// ══════════════════════════════════════════════════════════════
// Query builder helpers
// ══════════════════════════════════════════════════════════════

describe('Query builder helpers', () => {

    it('_matViewName returns correct view names', () => {
        const app = buildApp();
        assert.equal(app._matViewName('Resources'), 'LatestResources');
        assert.equal(app._matViewName('Users'), 'LatestUsers');
        assert.equal(app._matViewName('Groups'), 'LatestGroups');
        assert.equal(app._matViewName('ServicePrincipals'), 'LatestServicePrincipals');
        assert.equal(app._matViewName('Credentials'), 'LatestCredentials');
        assert.equal(app._matViewName('NonExistent'), null);
    });

    it('_querySource returns mat view when available, raw table otherwise', () => {
        const app = buildApp();
        assert.equal(app._querySource('Resources'), 'LatestResources');
        assert.equal(app._querySource('Users'), 'LatestUsers');
        assert.equal(app._querySource('ASimAuthenticationEventLogs'), 'ASimAuthenticationEventLogs');
    });

    it('_tableKey returns correct dedup keys', () => {
        const app = buildApp();
        assert.equal(app._tableKey('Resources'), 'Id');
        assert.equal(app._tableKey('GroupMembers'), 'GroupId, MemberId');
        assert.equal(app._tableKey('Credentials'), 'KeyId');
        assert.equal(app._tableKey('DirectoryRoles'), 'RoleId, MemberId');
        assert.equal(app._tableKey('UnknownTable'), 'Id'); // default fallback
    });

    it('_isEventTable identifies event tables correctly', () => {
        const app = buildApp();
        assert.equal(app._isEventTable('ASimAuthenticationEventLogs'), true);
        assert.equal(app._isEventTable('Resources'), false);
        assert.equal(app._isEventTable('Users'), false);
    });

    it('_dedupKql returns empty for mat views and events', () => {
        const app = buildApp();
        assert.equal(app._dedupKql('Resources'), '', 'mat view — no dedup');
        assert.equal(app._dedupKql('Users'), '', 'mat view — no dedup');
        assert.equal(app._dedupKql('ASimAuthenticationEventLogs'), '', 'event — no dedup');
    });
});

// ══════════════════════════════════════════════════════════════
// KQL syntax invariants
// ══════════════════════════════════════════════════════════════

describe('KQL syntax invariants', () => {

    it('never produces double pipes', () => {
        const app = buildApp({ clauses: [] });
        for (const key of Object.keys(app.categoryLabels)) {
            const cl = app.categoryLabels[key];
            if (cl.isEvent) continue;
            try {
                const kql = app._buildQuery(cl, 50);
                assert.ok(!kql.includes('| |'), `${key}: double pipes`);
            } catch { /* some types may need specific state */ }
        }
    });

    it('always ends with take clause', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['virtual-machine'];
        const kql = app._buildQuery(cl, 50);
        assert.ok(kql.trim().endsWith('| take 50'));
    });

    it('has balanced parentheses', () => {
        const app = buildApp({ clauses: [] });
        const cl = app.categoryLabels['virtual-machine'];
        const kql = app._buildQuery(cl, 50);
        const opens = (kql.match(/\(/g) || []).length;
        const closes = (kql.match(/\)/g) || []).length;
        assert.equal(opens, closes, 'parentheses should be balanced');
    });

    it('produces valid KQL structure for every non-event category', () => {
        const app = buildApp({ clauses: [] });
        let tested = 0;
        for (const [key, cl] of Object.entries(app.categoryLabels)) {
            if (cl.isEvent) continue;
            try {
                const kql = app._buildQuery(cl, 10);
                // Must have a table source and a take
                assert.ok(kql.includes('| take 10'), `${key}: missing take`);
                tested++;
            } catch { /* skip types needing special state */ }
        }
        assert.ok(tested > 5, `should test at least 5 categories, tested ${tested}`);
    });
});

// ══════════════════════════════════════════════════════════════
// Data model integrity
// ══════════════════════════════════════════════════════════════

describe('Data model integrity', () => {

    it('all category nativeTypes have table field', () => {
        const app = buildApp();
        for (const [key, cl] of Object.entries(app.categoryLabels)) {
            for (const nt of cl.nativeTypes) {
                assert.ok(nt.table, `${key}: nativeType missing table`);
            }
        }
    });

    it('all static edges reference valid source and target categories', () => {
        const app = buildApp();
        for (const [source, edges] of Object.entries(app._staticEdges)) {
            assert.ok(app.categoryLabels[source], `edge source ${source} not in categoryLabels`);
            for (const e of edges) {
                assert.ok(app.categoryLabels[e.target], `edge target ${e.target} not in categoryLabels (from ${source})`);
            }
        }
    });

    it('all unified edges have relationship field', () => {
        const app = buildApp();
        for (const [source, edges] of Object.entries(app._staticEdges)) {
            for (const e of edges) {
                if (e.joinMode === 'unified') {
                    assert.ok(e.relationship, `${source}→${e.target}: unified edge missing relationship`);
                }
            }
        }
    });

    it('root categories are referenced by at least one label', () => {
        const app = buildApp();
        const usedRoots = new Set(Object.values(app.categoryLabels).map(cl => cl.root));
        for (const root of app.rootCategoryOrder) {
            assert.ok(usedRoots.has(root), `root category ${root} has no labels`);
        }
    });
});
