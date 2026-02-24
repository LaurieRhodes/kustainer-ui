/* exported SGInvestigation */
// Security Graph — Investigation Mode
// One-click investigation workflows: identity, network, and application
// plane investigations with progressive graph expansion, scope chain
// management, event pivot actions (cross-plane), risk scoring,
// and investigation context panel.
//
// Merged into securityGraphApp() via spread operator.

const SGInvestigation = {
// ── Investigation lifecycle helpers ──────────────────

// Kill any running D3 simulation and clear the investigation SVG.
// Uses getElementById instead of $refs because $refs can be stale
// during Alpine's reactive batch processing (e.g. after newTab()).
_killInvestigationGraph() {
    if (this._graphVisSim) { this._graphVisSim.stop(); this._graphVisSim = null; }
    if (this._invResizeObs) { this._invResizeObs.disconnect(); this._invResizeObs = null; }
    const svg = document.getElementById('invGraphSvg');
    if (svg) {
        // D3 cleanup + nuclear innerHTML clear as belt-and-suspenders
        d3.select(svg).selectAll('*').remove();
        svg.innerHTML = '';
    }
},

_exitInvestigation() {
    this._killInvestigationGraph();
    this.investigationActive = false;
    this.investigationData = null;
    this._invExpandedNodes = new Set();
    this._invIsolation = null;
    // Restore pre-investigation view
    const prev = this._preInvestigationState;
    if (prev) {
        this.viewMode = prev.viewMode || 'table';
        this.graphViewMode = prev.graphViewMode || 'visual';
        // Restore tab label
        if (prev.tabLabel) {
            const tab = this.tabs.find(t => t.id === this.activeTabId);
            if (tab) tab.label = prev.tabLabel;
        }
        this._preInvestigationState = null;
    } else {
        this.viewMode = 'table';
    }
},

_canInvestigate(item, typeKey) {
    if (!item || !typeKey) return false;
    const cl = this.categoryLabels[typeKey];
    if (!cl) return false;
    // Events: investigate the actor
    if (cl.isEvent) return !!item.ActorUserId;
    // Identity types: investigate directly
    const table = cl.nativeTypes[0]?.table;
    if (table === 'Users' || table === 'ServicePrincipals') return true;
    // Application type: investigate as application
    if (table === 'Applications') return true;
    return false;
},

async investigateFrom(item, typeKey) {
    const cl = this.categoryLabels[typeKey];
    if (!cl) return;
    const table = cl.nativeTypes[0]?.table;

    // ── Route: Application investigation ──
    if (table === 'Applications') {
        const appName = item.DisplayName || '';
        const appId = item.AppId || '';
        const activeTab = this.tabs.find(t => t.id === this.activeTabId);
        if (activeTab) {
            activeTab.label = '📱 ' + (appName || 'App').slice(0, 18);
            activeTab.icon = '📱';
        }
        return this._invStartAppInvestigation(appName, appId, null);
    }

    // ── Route: Identity investigation (users, SPs, events) ──
    const isEvent = cl.isEvent;
    let userId, userName, originEvent = null;

    if (isEvent) {
        userId = item.ActorUserId;
        userName = item.ActorUsername || item.ActorUserId;
        originEvent = item;
    } else {
        userId = item.Id;
        userName = item.DisplayName || item.UserPrincipalName || item.Id;
    }

    if (!userId) return;

    // Save pre-investigation state for back button
    const currentTab = this.tabs.find(t => t.id === this.activeTabId);
    this._preInvestigationState = {
        viewMode: this.viewMode,
        graphViewMode: this.graphViewMode,
        tabLabel: currentTab?.label,
    };

    // Update tab label for investigation
    const activeTab = this.tabs.find(t => t.id === this.activeTabId);
    if (activeTab) {
        activeTab.label = '🔍 ' + (userName || 'Investigation').slice(0, 18);
        activeTab.icon = '🔍';
    }

    // Switch to graph view and show investigation
    // Kill old D3 state synchronously BEFORE any await so stale
    // simulation ticks cannot repaint old content during the gap
    this._killInvestigationGraph();

    this.viewMode = 'graph';
    this.graphViewMode = 'visual';
    this.investigationActive = true;
    this.loading = true;
    this.errorMsg = '';
    this.graphResults = [];
    this._invExpandedNodes = new Set();
    this._invIsolation = null;
    this._invGeneration++;
    this.investigationData = {
        origin: { id: userId, name: userName, type: isEvent ? 'event' : typeKey, event: originEvent },
        nodes: [], edges: [],
        phases: {
            identity:  { status: 'pending', count: 0 },
            roles:     { status: 'pending', count: 0 },
            groups:    { status: 'pending', count: 0 },
            rbac:      { status: 'pending', count: 0 },
            resources: { status: 'pending', count: 0 },
        },
    };
    this.investigationPhase = 'Resolving identity...';
    // Clear stale SVG: nextTick for Alpine DOM, then rAF for browser layout
    await this.$nextTick();
    await new Promise(r => requestAnimationFrame(r));
    this._renderInvestigationGraph();

    const _gen = this._invGeneration;
    try {
        await this._runInvestigation(userId, userName, originEvent, _gen);
    } catch (e) {
        console.error('Investigation failed:', e);
        if (_gen === this._invGeneration) this.errorMsg = 'Investigation failed: ' + String(e.message || e);
    } finally {
        if (_gen === this._invGeneration) { this.loading = false; this.investigationPhase = ''; }
    }
},

async _runInvestigation(userId, userName, originEvent, gen) {
    const inv = this.investigationData;
    const nodes = inv.nodes;
    const edges = inv.edges;
    const nodeSet = new Set();
    const stale = () => this._invGeneration !== gen;

    const addNode = (id, name, type, ring, extra) => {
        if (nodeSet.has(id)) {
            // Update count + accumulate scopes on existing resource-type nodes
            if (type === 'resource-type') {
                const existing = nodes.find(n => n.id === id);
                if (existing) {
                    if (extra?.count) {
                        existing.count = (existing.count || 0) + extra.count;
                        existing.name = (existing.name || '').replace(/\(\d+\)/, '(' + existing.count + ')');
                    }
                    if (extra?.scopes) {
                        if (!existing.scopes) existing.scopes = [];
                        for (const s of extra.scopes) {
                            if (!existing.scopes.includes(s)) existing.scopes.push(s);
                        }
                    }
                }
            }
            return;
        }
        nodeSet.add(id);
        nodes.push({ id, name: name || id, type, ring, ...extra });
    };
    const addEdge = (src, tgt, label, riskTier) => {
        edges.push({ source: src, target: tgt, label: label || '', riskTier: riskTier || 'low' });
    };

    // ── Ring 0: Origin (event or identity) ──────────────
    if (originEvent) {
        const evId = originEvent._EventId || 'event-origin';
        addNode(evId, (originEvent.EventResult || 'Auth') + ' · ' + (originEvent.TimeGenerated || '').replace('T',' ').slice(0,19),
            'event', 0, { result: originEvent.EventResult, severity: originEvent.EventSeverity,
                ip: originEvent.SrcIpAddr, country: originEvent.SrcGeoCountry, app: originEvent.TargetAppName, appId: originEvent.TargetAppId });
    }

    // ── Ring 1: Identity ────────────────────────────────
    this.investigationPhase = 'Resolving identity...';
    inv.phases.identity.status = 'running';
    try {
        // Try Users first, then ServicePrincipals
        let userResult = await this.kql(
            'LatestUsers | where Id == "' + userId + '"');
        let userType = 'user';
        if (!userResult || userResult.rows.length === 0) {
            userResult = await this.kql(
                'LatestServicePrincipals | where Id == "' + userId + '"');
            userType = 'service-principal';
        }
        if (userResult && userResult.rows.length > 0) {
            const u = userResult.rows[0];
            const displayName = u.DisplayName || u.UserPrincipalName || userId;
            addNode(userId, displayName, userType, 1, {
                upn: u.UserPrincipalName, department: u.Department, jobTitle: u.JobTitle,
                enabled: u.AccountEnabled, userType: u.UserType });
            if (originEvent) {
                addEdge(originEvent._EventId || 'event-origin', userId, 'actor', 'info');
            }
            inv.phases.identity.count = 1;
        } else {
            addNode(userId, userName, 'unknown-identity', 1);
            if (originEvent) {
                addEdge(originEvent._EventId || 'event-origin', userId, 'actor', 'info');
            }
        }
        inv.phases.identity.status = 'done';
    } catch (e) {
        console.warn('Identity resolution failed:', e);
        addNode(userId, userName, 'unknown-identity', 1);
        if (originEvent) addEdge(originEvent._EventId || 'event-origin', userId, 'actor', 'info');
        inv.phases.identity.status = 'error';
    }
    await this.$nextTick();
    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 2: Direct permissions (parallel) ───────────
    if (stale()) return;
    this.investigationPhase = 'Discovering permissions...';
    inv.phases.roles.status = 'running';
    inv.phases.groups.status = 'running';

    const [rolesResult, groupsResult, oauthResult, ownerResult] = await Promise.allSettled([
        // Directory Roles
        this.kql('LatestDirectoryRoles | where MemberId == "' + userId + '"'),
        // Group Memberships
        this.kql('LatestGroupMembers | where MemberId == "' + userId + '" | join kind=inner (LatestGroups | project GroupId=Id, GroupName=DisplayName, SecurityEnabled) on GroupId | project GroupId, GroupName, SecurityEnabled'),
        // OAuth Grants
        this.kql('LatestOAuth2Grants | where PrincipalId == "' + userId + '"'),
        // App Ownership
        this.kql('LatestAppOwners | where OwnerId == "' + userId + '"'),
    ]);

    // Process Directory Roles
    const highPrivRoles = new Set(['Global Administrator', 'Privileged Role Administrator',
        'Privileged Authentication Administrator', 'Partner Tier2 Support',
        'Application Administrator', 'Cloud Application Administrator',
        'Exchange Administrator', 'SharePoint Administrator',
        'User Administrator', 'Groups Administrator',
        'Authentication Administrator', 'Password Administrator']);
    const criticalRoles = new Set(['Global Administrator', 'Privileged Role Administrator',
        'Privileged Authentication Administrator', 'Partner Tier2 Support']);

    if (rolesResult.status === 'fulfilled' && rolesResult.value?.rows) {
        for (const r of rolesResult.value.rows) {
            const roleId = 'role:' + r.RoleId;
            const roleName = r.RoleDisplayName || r.RoleId;
            const tier = criticalRoles.has(roleName) ? 'critical' : highPrivRoles.has(roleName) ? 'high' : 'medium';
            addNode(roleId, roleName, 'directory-role', 2, { riskTier: tier });
            addEdge(userId, roleId, 'has role', tier);
        }
        inv.phases.roles.count = rolesResult.value.rows.length;
    }
    inv.phases.roles.status = 'done';
    await this.$nextTick(); this._renderInvestigationGraph();

    // Process Groups
    const groupIds = [];
    if (groupsResult.status === 'fulfilled' && groupsResult.value?.rows) {
        for (const g of groupsResult.value.rows) {
            addNode('group:' + g.GroupId, g.GroupName || g.GroupId, 'group', 2, { security: g.SecurityEnabled });
            addEdge(userId, 'group:' + g.GroupId, 'member of', 'low');
            groupIds.push(g.GroupId);
        }
        inv.phases.groups.count = groupsResult.value.rows.length;
    }
    inv.phases.groups.status = 'done';
    await this.$nextTick(); this._renderInvestigationGraph();

    // Process OAuth Grants
    if (oauthResult.status === 'fulfilled' && oauthResult.value?.rows) {
        for (const o of oauthResult.value.rows) {
            const grantId = 'oauth:' + o.Id;
            addNode(grantId, 'OAuth: ' + (o.Scope || 'grant'), 'oauth-grant', 2, { scope: o.Scope, consentType: o.ConsentType });
            addEdge(userId, grantId, 'consented', 'medium');
        }
    }

    // Process App Ownership
    if (ownerResult.status === 'fulfilled' && ownerResult.value?.rows) {
        for (const o of ownerResult.value.rows) {
            const appId = 'owned-app:' + o.ObjectId;
            addNode(appId, o.ObjectDisplayName || o.ObjectId, 'owned-app', 2, { riskTier: 'high' });
            addEdge(userId, appId, 'owns', 'high');
        }
    }
    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 3: RBAC Assignments (direct + group-inherited) ──
    if (stale()) return;
    this.investigationPhase = 'Resolving RBAC assignments...';
    inv.phases.rbac.status = 'running';

    // Collect all principal IDs (user + groups)
    const principalIds = ['"' + userId + '"'];
    for (const gid of groupIds) principalIds.push('"' + gid + '"');
    const principalList = principalIds.join(', ');

    try {
        const rbacQ = 'LatestRoleAssignments'
            + ' | where PrincipalId in (' + principalList + ')'
            + ' | extend _roleDefId = tolower(RoleDefinitionId)'
            + ' | join kind=inner (LatestRoleDefinitions | project _roleDefId=tolower(Id), RoleName, AccessLevel) on _roleDefId'
            + ' | project PrincipalId, PrincipalType, Scope, RoleName, AccessLevel, RoleDefinitionId';
        const rbacResult = await this.kql(rbacQ);
        if (rbacResult?.rows) {
            const scopes = new Set();
            for (const r of rbacResult.rows) {
                const assignId = 'rbac:' + r.Scope + ':' + r.RoleName;
                const isOwnerContrib = /Owner|Contributor/i.test(r.RoleName);
                const tier = isOwnerContrib ? 'high' : /Reader/i.test(r.RoleName) ? 'low' : 'medium';
                const scopeLabel = r.Scope.split('/').slice(-2).join('/') || r.Scope;
                addNode(assignId, r.RoleName + ' @ ' + scopeLabel, 'rbac-assignment', 3,
                    { scope: r.Scope, roleName: r.RoleName, accessLevel: r.AccessLevel, riskTier: tier });

                // Edge from principal (user or group)
                const fromId = r.PrincipalId === userId ? userId : 'group:' + r.PrincipalId;
                addEdge(fromId, assignId, r.RoleName, tier);
                scopes.add(r.Scope);
            }
            inv.phases.rbac.count = rbacResult.rows.length;
            inv.phases.rbac.status = 'done';
            await this.$nextTick(); this._renderInvestigationGraph();

            // ── Ring 4: Resources at each scope (scope-aware) ──
            if (stale()) return;
            this.investigationPhase = 'Mapping resource reach...';
            inv.phases.resources.status = 'running';

            // Build scope → RBAC node mapping
            const scopeToRbac = {};
            for (const n of nodes) {
                if (n.type !== 'rbac-assignment' || !n.scope) continue;
                if (!scopeToRbac[n.scope]) scopeToRbac[n.scope] = [];
                scopeToRbac[n.scope].push(n);
            }

            if (Object.keys(scopeToRbac).length > 0) {
                let totalResources = 0;
                const scopeList = Object.keys(scopeToRbac);

                // Limit parallel queries to avoid overload (max 8 scopes)
                const queryScopes = scopeList.slice(0, 8);
                const resPromises = queryScopes.map(async (scope) => {
                    const sl = scope.toLowerCase();
                    let pred;
                    if (sl === '/') {
                        pred = '1 == 1';
                    } else if (/\/resourcegroups\/[^/]+$/i.test(scope)) {
                        pred = 'tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)) == "' + sl + '"';
                    } else if (/^\/subscriptions\/[^/]+$/i.test(scope)) {
                        pred = 'SubscriptionId =~ "' + scope.split('/')[2] + '"';
                    } else {
                        pred = 'tolower(Id) == "' + sl + '"';
                    }
                    try {
                        const q = 'LatestResources'
                            + ' | where ' + pred
                            + ' | summarize Count=count() by ResourceType'
                            + ' | top 10 by Count desc';
                        const r = await this.kql(q);
                        return { scope, rows: r?.rows || [] };
                    } catch { return { scope, rows: [] }; }
                });

                const results = await Promise.allSettled(resPromises);
                for (const r of results) {
                    if (r.status !== 'fulfilled') continue;
                    const { scope, rows } = r.value;
                    const rbacNodes = scopeToRbac[scope] || [];
                    for (const row of rows) {
                        const typeSlug = row.ResourceType.split('/').pop().toLowerCase();
                        const resNodeId = 'restype:' + typeSlug;
                        const friendly = this._friendlyName(typeSlug);
                        addNode(resNodeId, friendly + ' (' + row.Count + ')', 'resource-type', 4,
                            { count: row.Count, resourceType: row.ResourceType, scopes: [scope] });
                        totalResources += row.Count;
                        // Connect only RBAC assignments at this scope
                        for (const rbac of rbacNodes) {
                            addEdge(rbac.id, resNodeId, 'reaches', rbac.riskTier || 'low');
                        }
                    }
                }
                inv.phases.resources.count = totalResources;
                if (scopeList.length > 8) {
                    console.warn('Investigation truncated: ' + (scopeList.length - 8) + ' scopes not expanded');
                }
            }
            inv.phases.resources.status = 'done';
        } else {
            inv.phases.rbac.status = 'done';
            inv.phases.resources.status = 'done';
        }
    } catch (e) {
        console.warn('RBAC query failed:', e);
        inv.phases.rbac.status = 'error';
        inv.phases.resources.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();
},

// ═══════════════════════════════════════════════════════
// ══ Network Plane Investigation ════════════════════════
// ═══════════════════════════════════════════════════════

async _invStartNetworkInvestigation(ip, originEvent) {
    if (!ip) return;

    // Kill old D3 state synchronously BEFORE any await
    this._killInvestigationGraph();

    this.viewMode = 'graph';
    this.graphViewMode = 'visual';
    this.investigationActive = true;
    this.loading = true;
    this.errorMsg = '';
    this.graphResults = [];
    this._invExpandedNodes = new Set();
    this._invIsolation = null;
    this._invGeneration++;
    this.investigationData = {
        origin: { id: 'ip:' + ip, name: ip, type: 'ip-address', plane: 'network' },
        nodes: [], edges: [],
        phases: {
            origin:     { status: 'pending', count: 0 },
            identities: { status: 'pending', count: 0 },
            apps:       { status: 'pending', count: 0 },
            cooccur:    { status: 'pending', count: 0 },
        },
    };
    this.investigationPhase = 'Resolving network origin...';
    // Clear stale SVG: nextTick for Alpine DOM, then rAF for browser layout
    await this.$nextTick();
    await new Promise(r => requestAnimationFrame(r));
    this._renderInvestigationGraph();

    const _gen = this._invGeneration;
    try {
        await this._runNetworkInvestigation(ip, originEvent, _gen);
    } catch (e) {
        console.error('Network investigation failed:', e);
        if (_gen === this._invGeneration) this.errorMsg = 'Network investigation failed: ' + String(e.message || e);
    } finally {
        if (_gen === this._invGeneration) { this.loading = false; this.investigationPhase = ''; }
    }
},

async _runNetworkInvestigation(ip, originEvent, gen) {
    const inv = this.investigationData;
    const nodes = inv.nodes;
    const edges = inv.edges;
    const nodeSet = new Set();
    const stale = () => this._invGeneration !== gen;

    const addNode = (id, name, type, ring, extra) => {
        if (nodeSet.has(id)) return;
        nodeSet.add(id);
        nodes.push({ id, name: name || id, type, ring, ...extra });
    };
    const addEdge = (src, tgt, label, riskTier) => {
        edges.push({ source: src, target: tgt, label: label || '', riskTier: riskTier || 'low' });
    };

    // ── Ring 0: IP address origin ──────────────────────
    this.investigationPhase = 'Resolving network origin...';
    inv.phases.origin.status = 'running';

    try {
        // Summary stats for this IP
        const summaryQ = 'ASimAuthenticationEventLogs'
            + ' | where SrcIpAddr == "' + ip.replace(/"/g, '\\"') + '"'
            + ' | summarize EventCount=count(),'
            + ' SuccessCount=countif(EventResult == "Success"),'
            + ' FailureCount=countif(EventResult == "Failure"),'
            + ' DistinctUsers=dcount(ActorUserId),'
            + ' DistinctApps=dcount(TargetAppName),'
            + ' FirstSeen=min(TimeGenerated),'
            + ' LastSeen=max(TimeGenerated),'
            + ' Countries=make_set(SrcGeoCountry),'
            + ' Cities=make_set(SrcGeoCity)'
            + ' by SrcIpAddr';
        const summaryResult = await this.kql(summaryQ);
        const s = summaryResult?.rows?.[0];

        let ipLabel = ip;
        let geoInfo = '';
        let failureRate = 0;
        if (s) {
            const countries = s.Countries || [];
            const cities = s.Cities || [];
            geoInfo = (cities[0] || '') + (countries[0] ? ', ' + countries[0] : '');
            if (geoInfo) ipLabel = ip + '\n' + geoInfo;
            failureRate = s.EventCount > 0 ? s.FailureCount / s.EventCount : 0;
        }

        // Risk assessment for the IP
        let ipRisk = 'low';
        if (s) {
            if (failureRate > 0.8 && s.DistinctUsers > 3) ipRisk = 'critical';    // credential spray
            else if (failureRate > 0.5 && s.DistinctUsers > 2) ipRisk = 'high';   // brute force
            else if (s.DistinctUsers > 10) ipRisk = 'medium';                       // shared/VPN IP
            else if (failureRate > 0.3) ipRisk = 'medium';
        }

        addNode('ip:' + ip, ipLabel, 'ip-address', 0, {
            ip: ip,
            eventCount: s?.EventCount || 0,
            successCount: s?.SuccessCount || 0,
            failureCount: s?.FailureCount || 0,
            distinctUsers: s?.DistinctUsers || 0,
            distinctApps: s?.DistinctApps || 0,
            firstSeen: s?.FirstSeen || '',
            lastSeen: s?.LastSeen || '',
            riskTier: ipRisk,
        });

        // Geo node
        if (geoInfo) {
            addNode('geo:' + ip, geoInfo, 'geo-location', 0, { country: (s?.Countries || [])[0] });
            addEdge('ip:' + ip, 'geo:' + ip, 'located', 'info');
        }

        inv.phases.origin.status = 'done';
        inv.phases.origin.count = 1;
    } catch (e) {
        console.warn('Network origin query failed:', e);
        // Fallback: just add the IP node without stats
        addNode('ip:' + ip, ip, 'ip-address', 0, { ip: ip, riskTier: 'low' });
        inv.phases.origin.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 1: Identities from this IP ────────────────
    if (stale()) return;
    this.investigationPhase = 'Finding identities...';
    inv.phases.identities.status = 'running';

    try {
        const identQ = 'ASimAuthenticationEventLogs'
            + ' | where SrcIpAddr == "' + ip.replace(/"/g, '\\"') + '"'
            + ' | summarize EventCount=count(),'
            + ' SuccessCount=countif(EventResult == "Success"),'
            + ' FailureCount=countif(EventResult == "Failure"),'
            + ' DistinctApps=dcount(TargetAppName),'
            + ' FirstSeen=min(TimeGenerated),'
            + ' LastSeen=max(TimeGenerated)'
            + ' by ActorUserId, ActorUsername'
            + ' | top 50 by EventCount desc';
        const identResult = await this.kql(identQ);

        if (identResult?.rows) {
            for (const r of identResult.rows) {
                if (!r.ActorUserId) continue;
                const uid = r.ActorUserId;
                const uname = r.ActorUsername || uid.slice(0, 12);
                const failRate = r.EventCount > 0 ? r.FailureCount / r.EventCount : 0;
                let risk = 'low';
                if (failRate > 0.8) risk = 'high';
                else if (failRate > 0.4) risk = 'medium';

                addNode('ip-user:' + uid, uname, 'ip-identity', 1, {
                    userId: uid,
                    eventCount: r.EventCount,
                    successCount: r.SuccessCount,
                    failureCount: r.FailureCount,
                    riskTier: risk,
                });
                addEdge('ip:' + ip, 'ip-user:' + uid,
                    r.EventCount + ' events' + (r.FailureCount > 0 ? ' (' + r.FailureCount + ' fail)' : ''),
                    risk);
            }
            inv.phases.identities.count = identResult.rows.length;
        }
        inv.phases.identities.status = 'done';
    } catch (e) {
        console.warn('Identity fan-out query failed:', e);
        inv.phases.identities.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 2: Applications accessed from this IP ─────
    if (stale()) return;
    this.investigationPhase = 'Finding target applications...';
    inv.phases.apps.status = 'running';

    try {
        const appQ = 'ASimAuthenticationEventLogs'
            + ' | where SrcIpAddr == "' + ip.replace(/"/g, '\\"') + '"'
            + ' | summarize EventCount=count(),'
            + ' DistinctUsers=dcount(ActorUserId),'
            + ' SuccessCount=countif(EventResult == "Success"),'
            + ' FailureCount=countif(EventResult == "Failure")'
            + ' by TargetAppName, TargetAppId'
            + ' | top 30 by EventCount desc';
        const appResult = await this.kql(appQ);

        if (appResult?.rows) {
            for (const r of appResult.rows) {
                if (!r.TargetAppName) continue;
                const appId = r.TargetAppId || r.TargetAppName;
                const nodeId = 'ip-app:' + appId;
                addNode(nodeId, r.TargetAppName, 'ip-app', 2, {
                    app: r.TargetAppName,
                    appId: r.TargetAppId,
                    eventCount: r.EventCount,
                    distinctUsers: r.DistinctUsers,
                });
                addEdge('ip:' + ip, nodeId,
                    r.EventCount + ' events (' + r.DistinctUsers + ' users)', 'info');
            }
            inv.phases.apps.count = appResult.rows.length;
        }
        inv.phases.apps.status = 'done';
    } catch (e) {
        console.warn('Application fan-out query failed:', e);
        inv.phases.apps.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 3: Co-occurring IPs ───────────────────────
    if (stale()) return;
    this.investigationPhase = 'Correlating other IPs...';
    inv.phases.cooccur.status = 'running';

    try {
        const coQ = 'let _usersFromIp = ASimAuthenticationEventLogs'
            + ' | where SrcIpAddr == "' + ip.replace(/"/g, '\\"') + '"'
            + ' | distinct ActorUserId;'
            + ' ASimAuthenticationEventLogs'
            + ' | where ActorUserId in (_usersFromIp)'
            + ' | where SrcIpAddr != "' + ip.replace(/"/g, '\\"') + '"'
            + ' | summarize EventCount=count(), DistinctUsers=dcount(ActorUserId)'
            + ' by SrcIpAddr, SrcGeoCountry, SrcGeoCity'
            + ' | top 20 by DistinctUsers desc';
        const coResult = await this.kql(coQ);

        if (coResult?.rows) {
            for (const r of coResult.rows) {
                if (!r.SrcIpAddr) continue;
                const coId = 'co-ip:' + r.SrcIpAddr;
                const coLabel = r.SrcIpAddr + (r.SrcGeoCountry ? '\n' + (r.SrcGeoCity || '') + ', ' + r.SrcGeoCountry : '');
                addNode(coId, coLabel, 'co-ip', 3, {
                    ip: r.SrcIpAddr,
                    country: r.SrcGeoCountry,
                    eventCount: r.EventCount,
                    distinctUsers: r.DistinctUsers,
                });

                // Connect co-IPs to the identities they share
                // Edge goes from identity → co-ip (identity uses both IPs)
                addEdge('ip:' + ip, coId,
                    r.DistinctUsers + ' shared users', 'info');
            }
            inv.phases.cooccur.count = coResult.rows.length;
        }
        inv.phases.cooccur.status = 'done';
    } catch (e) {
        console.warn('Co-IP query failed:', e);
        inv.phases.cooccur.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();
},

// ═══════════════════════════════════════════════════════
// ══ Application Plane Investigation ════════════════════
// ═══════════════════════════════════════════════════════

async _invStartAppInvestigation(appName, appId, originEvent) {
    if (!appName && !appId) return;

    // Kill old D3 state synchronously BEFORE any await
    this._killInvestigationGraph();

    this.viewMode = 'graph';
    this.graphViewMode = 'visual';
    this.investigationActive = true;
    this.loading = true;
    this.errorMsg = '';
    this.graphResults = [];
    this._invExpandedNodes = new Set();
    this._invIsolation = null;
    this._invGeneration++;
    this.investigationData = {
        origin: { id: 'app:' + (appId || appName), name: appName || appId, type: 'app-subject', plane: 'application' },
        nodes: [], edges: [],
        phases: {
            app:        { status: 'pending', count: 0 },
            perms:      { status: 'pending', count: 0 },
            users:      { status: 'pending', count: 0 },
            controls:   { status: 'pending', count: 0 },
        },
    };
    this.investigationPhase = 'Resolving application...';
    // Clear stale SVG: nextTick for Alpine DOM, then rAF for browser layout
    await this.$nextTick();
    await new Promise(r => requestAnimationFrame(r));
    this._renderInvestigationGraph();

    const _gen = this._invGeneration;
    try {
        await this._runAppInvestigation(appName, appId, originEvent, _gen);
    } catch (e) {
        console.error('Application investigation failed:', e);
        if (_gen === this._invGeneration) this.errorMsg = 'Application investigation failed: ' + String(e.message || e);
    } finally {
        if (_gen === this._invGeneration) { this.loading = false; this.investigationPhase = ''; }
    }
},

async _runAppInvestigation(appName, appId, originEvent, gen) {
    const inv = this.investigationData;
    const nodes = inv.nodes;
    const edges = inv.edges;
    const nodeSet = new Set();
    const stale = () => this._invGeneration !== gen;

    const addNode = (id, name, type, ring, extra) => {
        if (nodeSet.has(id)) return;
        nodeSet.add(id);
        nodes.push({ id, name: name || id, type, ring, ...extra });
    };
    const addEdge = (src, tgt, label, riskTier) => {
        edges.push({ source: src, target: tgt, label: label || '', riskTier: riskTier || 'low' });
    };

    // ── Ring 0: Resolve Application Identity ──────────
    this.investigationPhase = 'Resolving application...';
    inv.phases.app.status = 'running';

    let spId = '';      // ServicePrincipal object Id
    let appObjId = '';  // Application registration object Id
    let resolvedAppId = appId || ''; // The AppId (shared between SP and App reg)

    try {
        // Find ServicePrincipal by AppId or DisplayName
        let spFilter = '';
        if (appId) spFilter = 'AppId == "' + appId.replace(/"/g, '\\"') + '"';
        else spFilter = 'DisplayName =~ "' + appName.replace(/"/g, '\\"') + '"';

        const spQ = this._querySource('ServicePrincipals') + this._dedupKql('ServicePrincipals')
            + ' | where ' + spFilter
            + ' | take 1';
        const spResult = await this.kql(spQ);
        const sp = spResult?.rows?.[0];

        if (sp) {
            spId = sp.Id;
            resolvedAppId = sp.AppId || resolvedAppId;
            if (!appName) appName = sp.DisplayName || sp.AppDisplayName || appId;
            addNode('app:sp:' + spId, sp.DisplayName || appName, 'app-subject', 0, {
                app: sp.DisplayName, appId: resolvedAppId,
                spType: sp.ServicePrincipalType,
                enabled: sp.AccountEnabled,
            });
        }

        // Find Application registration
        let appFilter = '';
        if (resolvedAppId) appFilter = 'AppId == "' + resolvedAppId.replace(/"/g, '\\"') + '"';
        else appFilter = 'DisplayName =~ "' + appName.replace(/"/g, '\\"') + '"';

        const appQ = this._querySource('Applications') + this._dedupKql('Applications')
            + ' | where ' + appFilter
            + ' | take 1';
        const appResult = await this.kql(appQ);
        const appReg = appResult?.rows?.[0];

        if (appReg) {
            appObjId = appReg.Id;
            resolvedAppId = appReg.AppId || resolvedAppId;
            if (!appName) appName = appReg.DisplayName || appId;
            const regNodeId = 'app:reg:' + appObjId;
            addNode(regNodeId, (appReg.DisplayName || appName) + '\n(App Registration)', 'app-registration', 0, {
                app: appReg.DisplayName, appId: resolvedAppId,
                audience: appReg.SignInAudience,
                publisher: appReg.PublisherDomain,
            });
            if (spId) addEdge('app:sp:' + spId, regNodeId, 'registration', 'info');
        }

        // If neither found, create a placeholder from the name
        if (!spId && !appObjId) {
            addNode('app:' + (resolvedAppId || appName), appName || appId, 'app-subject', 0, {
                app: appName, appId: resolvedAppId,
            });
        }

        // Update origin name
        inv.origin.name = appName || appId;
        inv.phases.app.status = 'done';
        inv.phases.app.count = (spId ? 1 : 0) + (appObjId ? 1 : 0);
    } catch (e) {
        console.warn('App identity query failed:', e);
        addNode('app:' + (resolvedAppId || appName), appName || appId, 'app-subject', 0, {
            app: appName, appId: resolvedAppId,
        });
        inv.phases.app.status = 'error';
    }

    // Determine anchor node for edges
    const anchor = spId ? 'app:sp:' + spId : (appObjId ? 'app:reg:' + appObjId : 'app:' + (resolvedAppId || appName));

    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 1: Permissions, Credentials, Owners ──────
    if (stale()) return;
    this.investigationPhase = 'Mapping permissions...';
    inv.phases.perms.status = 'running';

    let permCount = 0;
    try {
        // AppRoleAssignments (application permissions) — PrincipalId = SP objectId
        if (spId) {
            const arQ = this._querySource('AppRoleAssignments') + this._dedupKql('AppRoleAssignments')
                + ' | where PrincipalId == "' + spId + '"'
                + ' | project ResourceDisplayName, PrincipalDisplayName, AppRoleId, CreatedDateTime';
            const arResult = await this.kql(arQ);
            if (arResult?.rows) {
                for (const r of arResult.rows) {
                    const permId = 'app-perm:ar:' + (r.ResourceDisplayName || '') + ':' + r.AppRoleId;
                    addNode(permId, r.ResourceDisplayName + '\n(App Role)', 'app-permission', 1, {
                        permType: 'Application',
                        resource: r.ResourceDisplayName,
                        roleId: r.AppRoleId,
                    });
                    addEdge(anchor, permId, 'has permission', 'medium');
                    permCount++;
                }
            }
        }

        // OAuth2Grants (delegated permissions) — ClientId = SP objectId
        if (spId) {
            const oaQ = this._querySource('OAuth2Grants') + this._dedupKql('OAuth2Grants')
                + ' | where ClientId == "' + spId + '"'
                + ' | project Scope, ConsentType, ResourceId, ExpiryTime';
            const oaResult = await this.kql(oaQ);
            if (oaResult?.rows) {
                for (const r of oaResult.rows) {
                    const scopes = (r.Scope || '').split(' ').filter(s => s);
                    for (const scope of scopes) {
                        const grantId = 'app-perm:oa:' + scope + ':' + (r.ResourceId || '');
                        addNode(grantId, scope + '\n(Delegated)', 'app-permission', 1, {
                            permType: 'Delegated',
                            consentType: r.ConsentType,
                            resource: r.ResourceId,
                        });
                        addEdge(anchor, grantId, r.ConsentType || 'consent', 'low');
                        permCount++;
                    }
                }
            }
        }

        // Credentials — for both SP and App registration
        const credParents = [];
        if (spId) credParents.push(spId);
        if (appObjId && appObjId !== spId) credParents.push(appObjId);
        if (credParents.length > 0) {
            const parentList = credParents.map(p => '"' + p + '"').join(', ');
            const credQ = this._querySource('Credentials') + this._dedupKql('Credentials')
                + ' | where ParentObjectId in (' + parentList + ')'
                + ' | project KeyId, ParentDisplayName, CredentialType, DisplayName, KeyType, Usage, IsExpired, DaysToExpiry, StartDateTime, EndDateTime';
            const credResult = await this.kql(credQ);
            if (credResult?.rows) {
                for (const r of credResult.rows) {
                    let credRisk = 'low';
                    if (r.IsExpired) credRisk = 'high';
                    else if (r.DaysToExpiry !== null && r.DaysToExpiry < 30) credRisk = 'medium';
                    const credId = 'app-cred:' + r.KeyId;
                    addNode(credId,
                        (r.DisplayName || r.CredentialType || 'Credential') +
                        (r.IsExpired ? '\n⚠️ EXPIRED' : r.DaysToExpiry !== null && r.DaysToExpiry < 30 ? '\n⚠️ ' + r.DaysToExpiry + 'd to expiry' : ''),
                        'app-credential', 1, {
                            credType: r.CredentialType,
                            keyType: r.KeyType,
                            isExpired: r.IsExpired,
                            daysToExpiry: r.DaysToExpiry,
                            validFrom: r.StartDateTime,
                            validUntil: r.EndDateTime,
                            riskTier: credRisk,
                        });
                    addEdge(anchor, credId, r.CredentialType || 'credential', credRisk);
                    permCount++;
                }
            }
        }

        // Owners — ObjectId = App registration object Id
        if (appObjId) {
            const ownerQ = this._querySource('AppOwners') + this._dedupKql('AppOwners')
                + ' | where ObjectId == "' + appObjId + '"'
                + ' | project OwnerId, OwnerDisplayName, OwnerUserPrincipalName';
            const ownerResult = await this.kql(ownerQ);
            if (ownerResult?.rows) {
                for (const r of ownerResult.rows) {
                    if (!r.OwnerId) continue;
                    const ownerId = 'app-owner:' + r.OwnerId;
                    addNode(ownerId, r.OwnerDisplayName || r.OwnerUserPrincipalName || r.OwnerId, 'app-owner', 1, {
                        userId: r.OwnerId,
                        upn: r.OwnerUserPrincipalName,
                    });
                    addEdge(anchor, ownerId, 'owned by', 'info');
                    permCount++;
                }
            }
        }

        inv.phases.perms.count = permCount;
        inv.phases.perms.status = 'done';
    } catch (e) {
        console.warn('App permissions query failed:', e);
        inv.phases.perms.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 2: Users (who authenticates to this app) ──
    if (stale()) return;
    this.investigationPhase = 'Finding users...';
    inv.phases.users.status = 'running';

    try {
        let authFilter = '';
        if (resolvedAppId) authFilter = 'TargetAppId == "' + resolvedAppId.replace(/"/g, '\\"') + '"';
        else authFilter = 'TargetAppName =~ "' + (appName || '').replace(/"/g, '\\"') + '"';

        const userQ = 'ASimAuthenticationEventLogs'
            + ' | where ' + authFilter
            + ' | summarize EventCount=count(),'
            + ' SuccessCount=countif(EventResult == "Success"),'
            + ' FailureCount=countif(EventResult == "Failure"),'
            + ' DistinctIPs=dcount(SrcIpAddr),'
            + ' FirstSeen=min(TimeGenerated),'
            + ' LastSeen=max(TimeGenerated)'
            + ' by ActorUserId, ActorUsername'
            + ' | top 50 by EventCount desc';
        const userResult = await this.kql(userQ);

        if (userResult?.rows) {
            for (const r of userResult.rows) {
                if (!r.ActorUserId) continue;
                const uid = r.ActorUserId;
                const uname = r.ActorUsername || uid.slice(0, 12);
                const failRate = r.EventCount > 0 ? r.FailureCount / r.EventCount : 0;
                let risk = 'low';
                if (failRate > 0.8) risk = 'high';
                else if (failRate > 0.4) risk = 'medium';

                addNode('app-user:' + uid, uname, 'app-user', 2, {
                    userId: uid,
                    eventCount: r.EventCount,
                    successCount: r.SuccessCount,
                    failureCount: r.FailureCount,
                    distinctIPs: r.DistinctIPs,
                    firstSeen: r.FirstSeen,
                    lastSeen: r.LastSeen,
                    riskTier: risk,
                });
                addEdge(anchor, 'app-user:' + uid,
                    r.EventCount + ' events' + (r.FailureCount > 0 ? ' (' + r.FailureCount + ' fail)' : ''),
                    risk);
            }
            inv.phases.users.count = userResult.rows.length;
        }
        inv.phases.users.status = 'done';
    } catch (e) {
        console.warn('App users query failed:', e);
        inv.phases.users.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();

    // ── Ring 3: Governance (Conditional Access) ────────
    if (stale()) return;
    this.investigationPhase = 'Checking governance...';
    inv.phases.controls.status = 'running';

    try {
        // Find CA policies that target this app (or "All" apps)
        // Query CA policies targeting this app or "All" apps
        // Use extend + has for Kustainer compatibility (tostring in where / contains may not be supported)
        const safeAppId = (resolvedAppId || '').replace(/"/g, '\\"');
        const caQ = this._querySource('ConditionalAccessPolicies') + this._dedupKql('ConditionalAccessPolicies')
            + ' | where State in ("enabled", "enabledForReportingButNotEnforced")'
            + ' | extend _apps = tostring(ConditionApplications)'
            + ' | where _apps has "' + safeAppId + '" or _apps has "All"'
            + ' | project Id, DisplayName, State, GrantControls, SessionControls, ModifiedDateTime';
        const caResult = await this.kql(caQ);

        if (caResult?.rows && caResult.rows.length > 0) {
            for (const r of caResult.rows) {
                const caId = 'ca-policy:' + r.Id;
                let grants = '';
                if (r.GrantControls) {
                    const gc = typeof r.GrantControls === 'string' ? JSON.parse(r.GrantControls || '{}') : (r.GrantControls || {});
                    const builtIn = gc.builtInControls || [];
                    grants = builtIn.join(', ');
                }
                addNode(caId,
                    r.DisplayName + (grants ? '\n(' + grants + ')' : ''),
                    'ca-policy', 3, {
                        state: r.State,
                        grants: grants,
                        modified: r.ModifiedDateTime,
                    });
                addEdge(anchor, caId, r.State === 'enabledForReportingButNotEnforced' ? 'report-only' : 'enforced', 'info');
            }
            inv.phases.controls.count = caResult.rows.length;
        } else {
            // No CA policy found — this is a risk indicator
            addNode('ca-policy:none', '⚠️ No CA Policy', 'ca-policy', 3, {
                state: 'missing',
                riskTier: 'high',
            });
            addEdge(anchor, 'ca-policy:none', 'unprotected', 'high');
            inv.phases.controls.count = 0;
        }
        inv.phases.controls.status = 'done';
    } catch (e) {
        console.warn('CA policy query failed:', e);
        inv.phases.controls.status = 'error';
    }

    await this.$nextTick(); this._renderInvestigationGraph();
},

_invInvestigateNode(d) {
    if (!d) return;
    this.invContextNode = null;
    const rawId = this._invRawId(d);
    // Build a fake item with Id for investigateFrom
    const fakeItem = { Id: rawId, DisplayName: d.name };
    // Determine the type key
    let typeKey;
    if (d.type === 'user' || d.type === 'role-member') typeKey = 'user-account';
    else if (d.type === 'service-principal') typeKey = 'service-account';
    else if (d.type === 'group') {
        // For groups, we investigate by expanding RBAC/roles of the group
        // but the full investigation expects a user ID. Let's use the group ID.
        typeKey = 'group';
        // Groups aren't directly investigatable via the standard path,
        // so expand them instead
        this._invExpandNode(d);
        return;
    }
    else return;
    this.investigateFrom(fakeItem, typeKey);
},

_invFindInTable(d) {
    if (!d) return;
    this.invContextNode = null;
    const rawId = this._invRawId(d);

    // Map node type to FIND category and filter
    let typeKey, filterField, filterValue;
    if (d.type === 'user' || d.type === 'role-member') {
        typeKey = 'user-account'; filterField = 'Id'; filterValue = rawId;
    } else if (d.type === 'service-principal') {
        typeKey = 'service-account'; filterField = 'Id'; filterValue = rawId;
    } else if (d.type === 'group') {
        typeKey = 'group'; filterField = 'Id'; filterValue = rawId;
    } else if (d.type === 'directory-role') {
        typeKey = 'access-role'; filterField = 'RoleId'; filterValue = rawId;
    } else if (d.type === 'rbac-assignment') {
        // RBAC assignment — show role assignments at this scope
        const name = (d.roleName || 'RBAC').slice(0, 18);
        this.newTab('📋 ' + name, '📋');
        this.selectedType = 'access-role-binding';
        this.clauses = [];
        if (d.scope) {
            const escaped = d.scope.replace(/"/g, '\\"');
            this.clauses.push({
                type: 'where', column: 'Scope', field: 'Scope',
                op: '==', opLabel: 'equals', value: d.scope,
                displayValue: d.scope.length > 30 ? d.scope.substring(0, 30) + '…' : d.scope,
                kql: 'Scope == "' + escaped + '"',
            });
        }
        this.viewMode = 'table';
        this.search();
        return;
    } else if (d.type === 'grp-member') {
        // Group member — treat as user
        typeKey = 'user-account'; filterField = 'Id'; filterValue = rawId;
    } else if (d.type === 'resource') {
        // Individual resource — filter by ID
        if (d.resourceType) {
            for (const [key, cl] of Object.entries(this.categoryLabels)) {
                if (cl.nativeTypes.some(nt => nt.nativeType?.toLowerCase() === d.resourceType?.toLowerCase())) {
                    typeKey = key; break;
                }
            }
        }
        if (!typeKey) return;
        filterField = 'Id'; filterValue = rawId;
    } else if (d.type === 'resource-type') {
        // Resource-type aggregate — scope-aware query
        if (d.resourceType) {
            for (const [key, cl] of Object.entries(this.categoryLabels)) {
                if (cl.nativeTypes.some(nt => nt.nativeType?.toLowerCase() === d.resourceType?.toLowerCase())) {
                    typeKey = key; break;
                }
            }
        }
        if (!typeKey) return;

        // Build scope-aware query in a new tab
        const name = (d.name || rawId).slice(0, 18);
        this.newTab('📋 ' + name, '📋');
        this.selectedType = typeKey;
        this.clauses = [];

        // Add scope predicates from investigation context
        if (d.scopes && d.scopes.length > 0) {
            let hasRootScope = false;
            let hasMgmtGroupScope = false;
            const scopePredicates = [];
            const subIds = new Set();

            for (const s of d.scopes) {
                const sl = s.toLowerCase();
                if (sl === '/') {
                    hasRootScope = true;
                } else if (sl.startsWith('/providers/microsoft.management/managementgroups/')) {
                    hasMgmtGroupScope = true;
                    // Management group scope — need to resolve subscriptions under it
                    // For now treat as wide scope (similar to root for query purposes)
                } else if (/^\/subscriptions\/[^/]+$/i.test(s)) {
                    const subId = s.split('/')[2];
                    subIds.add(subId);
                    scopePredicates.push('SubscriptionId =~ "' + subId + '"');
                } else if (/\/resourcegroups\/[^/]+$/i.test(s)) {
                    const parts = s.split('/');
                    const subId = parts[2];
                    const rg = parts[4];
                    scopePredicates.push('(SubscriptionId =~ "' + subId + '" and ResourceGroup =~ "' + rg + '")');
                }
            }

            if (hasRootScope || hasMgmtGroupScope) {
                // Root or management group scope = user can reach all resources of this type
                // Add informational clause so the analyst sees WHY there's no filter
                const scopeLabel = hasRootScope ? 'Root scope (/) — full tenant access'
                    : 'Management group scope — wide access';
                this.clauses.push({
                    type: 'where', column: 'RBAC Scope', field: '_scope',
                    op: 'custom', opLabel: 'includes', value: scopeLabel,
                    displayValue: scopeLabel,
                    kql: '1 == 1',  // no-op predicate — all resources accessible
                });
            } else if (scopePredicates.length > 0) {
                const kql = scopePredicates.length === 1 ? scopePredicates[0] : '(' + scopePredicates.join(' or ') + ')';
                const label = subIds.size === 1 ? 'subscription ' + [...subIds][0].substring(0, 8) + '…'
                    : d.scopes.length + ' scopes';
                this.clauses.push({
                    type: 'where', column: 'RBAC Scope', field: '_scope',
                    op: 'custom', opLabel: 'within', value: label,
                    displayValue: label.length > 30 ? label.substring(0, 30) + '…' : label,
                    kql: kql,
                });
            }
        }
        this.viewMode = 'table';
        this.search();
        return;
    } else return;

    // Open in new tab to preserve investigation
    const name = (d.name || rawId).slice(0, 18);
    this.newTab('📋 ' + name, '📋');
    this.selectedType = typeKey;
    this.clauses = [];
    if (filterValue) {
        const escaped = filterValue.replace(/"/g, '\\"');
        this.clauses.push({
            type: 'where', column: this._fieldLabel(filterField), field: filterField,
            op: '==', opLabel: 'equals', value: filterValue,
            displayValue: filterValue.length > 25 ? filterValue.substring(0, 25) + '…' : filterValue,
            kql: filterField + ' == "' + escaped + '"',
        });
    }
    this.viewMode = 'table';
    this.search();
},

_invShowAuthEvents(d) {
    if (!d) return;
    this.invContextNode = null;
    // For ip-identity nodes, use the stored userId; otherwise use raw id
    const userId = d.userId || this._invRawId(d);
    const name = (d.name || userId).slice(0, 18);

    // Open in new tab to preserve investigation
    this.newTab('🔑 ' + name, '🔑');
    this.selectedType = 'auth-event';
    this.clauses = [{
        type: 'where', column: 'Actor User Id', field: 'ActorUserId',
        op: '==', opLabel: 'equals', value: userId,
        displayValue: name,
        kql: 'ActorUserId == "' + userId.replace(/"/g, '\\"') + '"',
    }];
    this.viewMode = 'table';
    this.search();
},

// ── Event pivot actions (cross-plane) ─────────────────────

async _invInvestigateIp(d) {
    if (!d?.ip) return;
    this.invContextNode = null;
    const ip = d.ip;
    this.newTab('🌐 ' + ip, '🌐', { forInvestigation: true });
    this._invStartNetworkInvestigation(ip, null);
},

_invFindEventsFromIp(d) {
    if (!d?.ip) return;
    this.invContextNode = null;
    const ip = d.ip;
    this.newTab('📋 IP:' + ip, '📋');
    this.selectedType = 'auth-event';
    this.clauses = [{
        type: 'where', column: 'Source IP', field: 'SrcIpAddr',
        op: '==', opLabel: 'equals', value: ip,
        displayValue: ip,
        kql: 'SrcIpAddr == "' + ip.replace(/"/g, '\\"') + '"',
    }];
    this.viewMode = 'table';
    this.search();
},

_invFindEventsFromCountry(d) {
    if (!d?.country) return;
    this.invContextNode = null;
    const country = d.country;
    this.newTab('📋 ' + country, '📋');
    this.selectedType = 'auth-event';
    this.clauses = [{
        type: 'where', column: 'Source Country', field: 'SrcGeoCountry',
        op: '==', opLabel: 'equals', value: country,
        displayValue: country,
        kql: 'SrcGeoCountry == "' + country.replace(/"/g, '\\"') + '"',
    }];
    this.viewMode = 'table';
    this.search();
},

async _invInvestigateApp(d) {
    if (!d?.app) return;
    this.invContextNode = null;
    const app = d.app;
    const appId = d.appId || '';
    this.newTab('📱 ' + app.slice(0, 18), '📱', { forInvestigation: true });
    this._invStartAppInvestigation(app, appId, null);
},

_invFindEventsForApp(d) {
    if (!d?.app) return;
    this.invContextNode = null;
    const app = d.app;
    this.newTab('📋 ' + app.slice(0, 18), '📋');
    this.selectedType = 'auth-event';
    this.clauses = [{
        type: 'where', column: 'Target App', field: 'TargetAppName',
        op: '==', opLabel: 'equals', value: app,
        displayValue: app.length > 25 ? app.slice(0, 25) + '…' : app,
        kql: 'TargetAppName == "' + app.replace(/"/g, '\\"') + '"',
    }];
    this.viewMode = 'table';
    this.search();
},

        _invShowAccessPaths(d) {
    if (!d) return;
    this.invContextNode = null;
    const rawId = this._invRawId(d);
    const name = (d.name || rawId).slice(0, 18);

    // Open graph mode: blast radius to this resource type
    this.newTab('🛡️ ' + name, '🛡️');
    // Find the resource type and set up a reverse path query
    if (d.resourceType) {
        const typeKey = Object.entries(this.categoryLabels).find(([, cl]) =>
            cl.nativeTypes.some(nt => nt.nativeType?.toLowerCase() === d.resourceType?.toLowerCase()))?.[0];
        if (typeKey) {
            this.selectedType = typeKey;
            this.clauses = [];
            this.viewMode = 'table';
            this.search();
            return;
        }
    }
    // Fallback: search resources
    this.selectedType = 'resource';
    this.clauses = [];
    this.viewMode = 'table';
    this.search();
},

_invIsolateNode(d) {
    if (!d || !this.investigationData) return;
    this.invContextNode = null;

    // Trace all paths from ring 0/1 to this node via BFS backwards
    const inv = this.investigationData;
    const targetId = d.id;
    const pathNodeIds = new Set([targetId]);
    const pathEdges = new Set();

    // Build adjacency: target → [sources]
    const inbound = {};
    for (const e of inv.edges) {
        const srcId = typeof e.source === 'object' ? e.source.id : e.source;
        const tgtId = typeof e.target === 'object' ? e.target.id : e.target;
        if (!inbound[tgtId]) inbound[tgtId] = [];
        inbound[tgtId].push({ srcId, edge: e });
    }

    // BFS backwards from target to ring 0/1 nodes
    const queue = [targetId];
    const visited = new Set([targetId]);
    while (queue.length > 0) {
        const current = queue.shift();
        for (const { srcId, edge } of (inbound[current] || [])) {
            pathNodeIds.add(srcId);
            pathEdges.add(edge);
            if (!visited.has(srcId)) {
                visited.add(srcId);
                queue.push(srcId);
            }
        }
    }

    // Store isolation state and re-render
    this._invIsolation = pathNodeIds;
    this._renderInvestigationGraph();
},

_invClearIsolation() {
    this._invIsolation = null;
    this._renderInvestigationGraph();
},

_invCanExpand(d) {
    if (this._invExpandedNodes.has(d.id)) return false;
    return d.type === 'group' || d.type === 'directory-role' || d.type === 'rbac-assignment';
},

/** Strip all known investigation ID prefixes to get raw entity ID */
_invRawId(d) {
    return (d.id || '').replace(/^(group:|grp-member:|role-member:|role:|rbac:|oauth:|owned-app:|res:|restype:)/, '');
},


async _invExpandNode(d) {
    if (!d || !this.investigationData) return;
    if (this._invExpandedNodes.has(d.id)) return;
    if (!this._invCanExpand(d)) return;

    this._invExpandedNodes.add(d.id);
    const inv = this.investigationData;
    const nodes = inv.nodes;
    const nodeSet = new Set(nodes.map(n => n.id));

    const addNode = (id, name, type, ring, extra) => {
        if (nodeSet.has(id)) {
            if (type === 'resource-type') {
                const existing = nodes.find(n => n.id === id);
                if (existing) {
                    if (extra?.count) {
                        existing.count = (existing.count || 0) + extra.count;
                        existing.name = (existing.name || '').replace(/\(\d+\)/, '(' + existing.count + ')');
                    }
                    if (extra?.scopes) {
                        if (!existing.scopes) existing.scopes = [];
                        for (const s of extra.scopes) {
                            if (!existing.scopes.includes(s)) existing.scopes.push(s);
                        }
                    }
                }
            }
            return;
        }
        nodeSet.add(id);
        nodes.push({ id, name: name || id, type, ring, ...extra });
    };
    const addEdge = (src, tgt, label, riskTier) => {
        // Deduplicate
        const srcMatch = (s) => (typeof s === 'object' ? s.id : s);
        if (inv.edges.some(e => srcMatch(e.source) === src && srcMatch(e.target) === tgt)) return;
        inv.edges.push({ source: src, target: tgt, label: label || '', riskTier: riskTier || 'low' });
    };

    const highPrivRoles = new Set(['Global Administrator', 'Privileged Role Administrator',
        'Privileged Authentication Administrator', 'Partner Tier2 Support',
        'Application Administrator', 'Cloud Application Administrator',
        'Exchange Administrator', 'SharePoint Administrator',
        'User Administrator', 'Groups Administrator',
        'Authentication Administrator', 'Password Administrator']);
    const criticalRoles = new Set(['Global Administrator', 'Privileged Role Administrator',
        'Privileged Authentication Administrator', 'Partner Tier2 Support']);

    this.investigationPhase = 'Expanding ' + (d.name || d.id).slice(0, 30) + '...';
    this.loading = true;

    try {
        if (d.type === 'group') {
            // Expand group: members + RBAC assignments + directory roles
            const groupId = this._invRawId(d);
            debug.log('[Investigate] Expanding group:', groupId, d.name);

            const [membersR, rbacR, rolesR] = await Promise.allSettled([
                // Group members (columns already in GroupMembers table)
                this.kql('LatestGroupMembers'
                    + ' | where GroupId == "' + groupId + '"'
                    + ' | project MemberId, MemberDisplayName, MemberUserPrincipalName, MemberType'
                    + ' | take 30'),
                // RBAC assignments where this group is the principal
                this.kql('LatestRoleAssignments'
                    + ' | where PrincipalId == "' + groupId + '"'
                    + ' | extend _roleDefId = tolower(RoleDefinitionId)'
                    + ' | join kind=inner (LatestRoleDefinitions | project _roleDefId=tolower(Id), RoleName, AccessLevel) on _roleDefId'
                    + ' | project PrincipalId, Scope, RoleName, AccessLevel'),
                // Directory roles where this group is a member
                this.kql('LatestDirectoryRoles'
                    + ' | where MemberId == "' + groupId + '"'),
            ]);

            // Process group members (always show these)
            if (membersR.status === 'fulfilled' && membersR.value?.rows) {
                debug.log('[Investigate] Group members:', membersR.value.rows.length);
                for (const m of membersR.value.rows) {
                    const memberId = 'grp-member:' + m.MemberId;
                    const memberName = m.MemberDisplayName || m.MemberUserPrincipalName || m.MemberId;
                    // Don't re-add the investigated user as a separate node
                    const isInvestigatedUser = nodes.some(n => n.id === m.MemberId && n.ring <= 1);
                    if (!isInvestigatedUser) {
                        const memberType = (m.MemberType || '').toLowerCase().includes('group') ? 'group' : 'user';
                        addNode(memberId, memberName, memberType, 2,
                            { dimmed: true, upn: m.MemberUserPrincipalName });
                        addEdge(d.id, memberId, 'member', 'info');
                    }
                }
            } else {
                console.warn('[Investigate] Group members query failed:', membersR);
            }

            // Process group RBAC assignments
            if (rbacR.status === 'fulfilled' && rbacR.value?.rows?.length > 0) {
                debug.log('[Investigate] Group RBAC:', rbacR.value.rows.length);
                const scopes = new Set();
                for (const r of rbacR.value.rows) {
                    const assignId = 'rbac:' + r.Scope + ':' + r.RoleName;
                    const isOwnerContrib = /Owner|Contributor/i.test(r.RoleName);
                    const tier = isOwnerContrib ? 'high' : /Reader/i.test(r.RoleName) ? 'low' : 'medium';
                    const scopeLabel = r.Scope.split('/').slice(-2).join('/') || r.Scope;
                    addNode(assignId, r.RoleName + ' @ ' + scopeLabel, 'rbac-assignment', 3,
                        { scope: r.Scope, roleName: r.RoleName, accessLevel: r.AccessLevel, riskTier: tier });
                    addEdge(d.id, assignId, r.RoleName, tier);
                    scopes.add(r.Scope);
                }
                // Expand resources at each scope
                for (const scope of [...scopes].slice(0, 4)) {
                    const sl = scope.toLowerCase();
                    let pred;
                    if (sl === '/') { pred = '1 == 1'; }
                    else if (/\/resourcegroups\/[^/]+$/i.test(scope)) {
                        pred = 'tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)) == "' + sl + '"';
                    } else if (/^\/subscriptions\/[^/]+$/i.test(scope)) {
                        pred = 'SubscriptionId =~ "' + scope.split('/')[2] + '"';
                    } else { pred = 'tolower(Id) == "' + sl + '"'; }
                    try {
                        const resR = await this.kql('LatestResources'
                            + ' | where ' + pred + ' | summarize Count=count() by ResourceType | top 10 by Count desc');
                        if (resR?.rows) {
                            for (const row of resR.rows) {
                                const typeSlug = row.ResourceType.split('/').pop().toLowerCase();
                                const resNodeId = 'restype:' + typeSlug;
                                addNode(resNodeId, this._friendlyName(typeSlug) + ' (' + row.Count + ')', 'resource-type', 4,
                                    { count: row.Count, resourceType: row.ResourceType, scopes: [scope] });
                                for (const n of nodes.filter(n => n.type === 'rbac-assignment' && n.scope === scope)) {
                                    addEdge(n.id, resNodeId, 'reaches', n.riskTier || 'low');
                                }
                            }
                        }
                    } catch { /* ignored */ }
                }
            } else {
                debug.log('[Investigate] No RBAC assignments for group');
            }

            // Process group directory roles
            if (rolesR.status === 'fulfilled' && rolesR.value?.rows?.length > 0) {
                debug.log('[Investigate] Group directory roles:', rolesR.value.rows.length);
                for (const r of rolesR.value.rows) {
                    const roleId = 'role:' + r.RoleId;
                    const roleName = r.RoleDisplayName || r.RoleId;
                    const tier = criticalRoles.has(roleName) ? 'critical' : highPrivRoles.has(roleName) ? 'high' : 'medium';
                    addNode(roleId, roleName, 'directory-role', 2, { riskTier: tier });
                    addEdge(d.id, roleId, 'has role (inherited)', tier);
                }
            } else {
                debug.log('[Investigate] No directory roles for group');
            }

        } else if (d.type === 'directory-role') {
            // Expand directory role: show all members (names already in table)
            const roleId = this._invRawId(d);
            debug.log('[Investigate] Expanding role:', roleId);
            const membersR = await this.kql(
                'LatestDirectoryRoles'
                + ' | where RoleId == "' + roleId + '"'
                + ' | project MemberId, MemberDisplayName, MemberUserPrincipalName'
                + ' | take 20');
            if (membersR?.rows) {
                debug.log('[Investigate] Role members:', membersR.rows.length);
                for (const m of membersR.rows) {
                    // Skip the investigated user
                    const isInvestigatedUser = nodes.some(n => n.id === m.MemberId && n.ring <= 1);
                    if (isInvestigatedUser) continue;
                    const memberId = 'role-member:' + m.MemberId;
                    const memberName = m.MemberDisplayName || m.MemberUserPrincipalName || m.MemberId;
                    addNode(memberId, memberName, 'user', 2, { dimmed: true, upn: m.MemberUserPrincipalName });
                    addEdge(d.id, memberId, 'member', 'info');
                }
            }

        } else if (d.type === 'rbac-assignment') {
            // Expand RBAC: show individual resources at this scope
            const scope = d.scope;
            if (!scope) return;
            const sl = scope.toLowerCase();
            let pred;
            if (sl === '/') { pred = '1 == 1'; }
            else if (/\/resourcegroups\/[^/]+$/i.test(scope)) {
                pred = 'tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)) == "' + sl + '"';
            } else if (/^\/subscriptions\/[^/]+$/i.test(scope)) {
                pred = 'SubscriptionId =~ "' + scope.split('/')[2] + '"';
            } else { pred = 'tolower(Id) == "' + sl + '"'; }

            const resR = await this.kql('LatestResources'
                + ' | where ' + pred + ' | project Name, ResourceType, Id | take 25');
            if (resR?.rows) {
                for (const r of resR.rows) {
                    const resId = 'res:' + r.Id;
                    const catKey = Object.entries(this.categoryLabels).find(([, cl]) =>
                        cl.nativeTypes.some(nt => nt.nativeType?.toLowerCase() === r.ResourceType?.toLowerCase()));
                    const icon = catKey ? this.categoryLabels[catKey[0]]?.icon : '☁️';
                    addNode(resId, r.Name || r.Id, 'resource', 4, { resourceType: r.ResourceType, icon });
                    addEdge(d.id, resId, '', d.riskTier || 'low');
                }
            }
        }
    } catch (e) {
        console.warn('Expand failed:', e);
    } finally {
        this.loading = false;
        this.investigationPhase = '';
    }

    await this.$nextTick();
    this._renderInvestigationGraph();
},

        _renderInvestigationGraph() {
    if (typeof d3 === 'undefined' || !this.investigationData) return;
    // Use getElementById as primary access — $refs can be stale during
    // Alpine reactive batching (e.g. after newTab forInvestigation).
    const container = document.getElementById('invGraphContainer') || this.$refs.invGraphContainer;
    const svg = document.getElementById('invGraphSvg') || this.$refs.invGraphSvg;
    if (!container || !svg) return;

    const inv = this.investigationData;

    if (this._graphVisSim) { this._graphVisSim.stop(); this._graphVisSim = null; }
    d3.select(svg).selectAll('*').remove();

    if (!inv.nodes.length) return;

    // If the container has no dimensions yet (flex layout not resolved after
    // x-show transition), use ResizeObserver to re-render once sized
    if (!container.clientWidth || !container.clientHeight) {
        if (this._invResizeObs) { this._invResizeObs.disconnect(); this._invResizeObs = null; }
        this._invResizeObs = new ResizeObserver((entries) => {
            const e = entries[0];
            if (e && e.contentRect.width > 0 && e.contentRect.height > 0) {
                this._invResizeObs.disconnect();
                this._invResizeObs = null;
                this._renderInvestigationGraph();
            }
        });
        this._invResizeObs.observe(container);
        return;
    }

    const width = container.clientWidth;
    const height = container.clientHeight;
    const cx = width / 2, cy = height / 2;
    const svgSel = d3.select(svg).attr('viewBox', [0, 0, width, height]);

    // Colour palette
    const tierColour = { critical: '#dc2626', high: '#ea580c', medium: '#d97706', low: '#6b7280', info: '#3b82f6' };
    const typeColour = {
        'event': '#ef4444', 'user': '#3b82f6', 'service-principal': '#8b5cf6',
        'unknown-identity': '#6b7280', 'directory-role': '#f59e0b', 'group': '#10b981',
        'oauth-grant': '#ec4899', 'owned-app': '#f97316',
        'rbac-assignment': '#8b5cf6', 'resource-type': '#06b6d4',
        'resource': '#0891b2', 'role-member': '#94a3b8',
        'ip-address': '#0d9488', 'geo-location': '#0ea5e9', 'ip-identity': '#64748b',
        'ip-app': '#a855f7', 'co-ip': '#94a3b8',
        'app-subject': '#7c3aed', 'app-registration': '#8b5cf6',
        'app-permission': '#d97706', 'app-credential': '#dc2626',
        'app-user': '#64748b', 'app-owner': '#ea580c', 'ca-policy': '#059669',
    };
    const typeIcon = {
        'event': '\u{1F511}', 'user': '\u{1F464}', 'service-principal': '\u2699\uFE0F',
        'unknown-identity': '\u2753', 'directory-role': '\u{1F6E1}\uFE0F', 'group': '\u{1F465}',
        'oauth-grant': '\u{1F513}', 'owned-app': '\u{1F4F1}',
        'rbac-assignment': '\u{1F510}', 'resource-type': '\u2601\uFE0F',
        'resource': '\u{1F4E6}', 'role-member': '\u{1F464}',
        'ip-address': '\u{1F310}', 'geo-location': '\u{1F4CD}', 'ip-identity': '\u{1F464}',
        'ip-app': '\u{1F4F1}', 'co-ip': '\u{1F310}',
        'app-subject': '\u{1F4F1}', 'app-registration': '\u{1F4CB}',
        'app-permission': '\u{1F512}', 'app-credential': '\u{1F511}',
        'app-user': '\u{1F464}', 'app-owner': '\u{1F451}', 'ca-policy': '\u{1F6E1}\uFE0F',
    };

    // Ring radii (proportion of min dimension)
    const ringR = [0, 0.10, 0.24, 0.38, 0.52];
    const minDim = Math.min(width, height);

    // Assign initial positions — preserve existing positions from prior render
    const ringCounts = {};
    for (const n of inv.nodes) { ringCounts[n.ring] = (ringCounts[n.ring] || 0) + 1; }
    const ringIndex = {};
    for (const n of inv.nodes) {
        if (n.x !== undefined && n.y !== undefined && n._placed) {
            // Keep existing position from prior simulation
            ringIndex[n.ring || 0] = (ringIndex[n.ring || 0] || 0) + 1;
            continue;
        }
        const ri = n.ring || 0;
        if (!ringIndex[ri]) ringIndex[ri] = 0;
        const count = ringCounts[ri] || 1;
        const angle = (ringIndex[ri] / count) * 2 * Math.PI - Math.PI / 2;
        const r = (ringR[ri] || 0.5) * minDim * 0.42;
        n.x = cx + r * Math.cos(angle);
        n.y = cy + r * Math.sin(angle);
        n._placed = true;
        ringIndex[ri]++;
    }

    // Build D3-compatible links (deduplicate, handle object refs from prior render)
    const nodeMap = new Map(inv.nodes.map(n => [n.id, n]));
    const linkSet = new Set();
    const links = [];
    for (const e of inv.edges) {
        const srcId = typeof e.source === 'object' ? e.source.id : e.source;
        const tgtId = typeof e.target === 'object' ? e.target.id : e.target;
        if (!nodeMap.has(srcId) || !nodeMap.has(tgtId)) continue;
        const key = srcId + '>' + tgtId;
        if (linkSet.has(key)) continue;
        linkSet.add(key);
        links.push({ source: srcId, target: tgtId, label: e.label, riskTier: e.riskTier });
    }

    // ── Risk tier filtering ──────────────────────────────
    const rf = this.invRiskFilters;
    const tierVisible = (tier) => {
        if (tier === 'critical') return rf.critical;
        if (tier === 'high') return rf.high;
        if (tier === 'medium') return rf.medium;
        if (tier === 'low' || tier === 'info') return rf.low;  // low checkbox controls both
        return true;
    };
    // Filter links
    let visibleLinks = links.filter(l => tierVisible(l.riskTier));
    // Nodes: always show ring 0-1, otherwise only if connected by a visible link
    const connectedIds = new Set();
    for (const l of visibleLinks) { connectedIds.add(l.source); connectedIds.add(l.target); }
    let visibleNodes = inv.nodes.filter(n => n.ring <= 1 || connectedIds.has(n.id));

    // Apply isolation filter if active
    if (this._invIsolation) {
        const iso = this._invIsolation;
        visibleNodes = visibleNodes.filter(n => iso.has(n.id));
        // Also filter links to only those between isolated nodes
        const isoNodeSet = new Set(visibleNodes.map(n => n.id));
        visibleLinks = visibleLinks.filter(l => isoNodeSet.has(l.source) && isoNodeSet.has(l.target));
    }

    // Zoom
    const g = svgSel.append('g');
    const zoom = d3.zoom().scaleExtent([0.2, 5]).on('zoom', ev => g.attr('transform', ev.transform));
    svgSel.call(zoom).on('click', () => { this.invContextNode = null; });
    this._graphVisZoom = zoom;

    // Arrow markers per tier
    const defs = svgSel.append('defs');
    for (const [tier, colour] of Object.entries(tierColour)) {
        defs.append('marker')
            .attr('id', 'inv-arrow-' + tier)
            .attr('viewBox', '0 -5 10 10')
            .attr('refX', 22).attr('refY', 0)
            .attr('markerWidth', 5).attr('markerHeight', 5)
            .attr('orient', 'auto')
            .append('path').attr('d', 'M0,-4L10,0L0,4').attr('fill', colour);
    }

    // Ring guide circles
    const ringLabels = ['', 'Identity', 'Permissions', 'RBAC', 'Resources'];
    for (let ri = 1; ri <= 4; ri++) {
        const r = (ringR[ri] || 0.5) * minDim * 0.42;
        g.append('circle').attr('cx', cx).attr('cy', cy).attr('r', r)
            .attr('fill', 'none').attr('stroke', '#e5e7eb').attr('stroke-width', 0.5)
            .attr('stroke-dasharray', '4,4');
        g.append('text').attr('x', cx + r + 4).attr('y', cy - 4)
            .attr('font-size', '9px').attr('fill', '#d1d5db').text(ringLabels[ri] || '');
    }

    // Links
    const link = g.selectAll('.inv-link').data(visibleLinks).join('line')
        .attr('class', 'inv-link')
        .attr('stroke', d => tierColour[d.riskTier] || '#94a3b8')
        .attr('stroke-width', d => d.riskTier === 'critical' ? 3 : d.riskTier === 'high' ? 2.5 : 1.5)
        .attr('stroke-opacity', d => d.riskTier === 'critical' ? 0.9 : 0.6)
        .attr('marker-end', d => 'url(#inv-arrow-' + (d.riskTier || 'low') + ')');

    // Edge labels
    const edgeLabel = g.selectAll('.inv-edge-label').data(visibleLinks).join('text')
        .attr('class', 'inv-edge-label')
        .attr('font-size', '8px').attr('fill', '#9ca3af')
        .attr('text-anchor', 'middle').attr('dy', -4)
        .text(d => d.label || '');

    // Node sizes
    const nodeSize = d => {
        if (d.ring === 0) return 20;
        if (d.ring === 1) return 16;
        if (d.type === 'resource-type') return 10 + Math.min(Math.sqrt(d.count || 1) * 2, 14);
        if (d.type === 'resource') return 8;
        if (d.dimmed) return 8;
        if (d.riskTier === 'critical') return 14;
        return 11;
    };

    // Nodes
    const node = g.selectAll('.inv-node').data(visibleNodes).join('g')
        .attr('class', 'inv-node').attr('cursor', 'pointer')
        .call(d3.drag()
            .on('start', (ev, d) => { if (!ev.active) sim.alphaTarget(0.1).restart(); d.fx = d.x; d.fy = d.y; })
            .on('drag', (ev, d) => { d.fx = ev.x; d.fy = ev.y; })
            .on('end', (ev, d) => { if (!ev.active) sim.alphaTarget(0); d.fx = null; d.fy = null; }))
        .on('click', (ev, d) => { ev.stopPropagation(); this.invContextNode = d; });

    // Tooltips
    node.append('title').text(d => {
        let tip = d.name || d.id;
        if (d.type === 'rbac-assignment' && d.scope) tip += '\nScope: ' + d.scope;
        if (d.type === 'resource-type') tip += '\n' + d.count + ' resources';
        if (d.ip) tip += '\nIP: ' + d.ip;
        if (d.country) tip += '\nCountry: ' + d.country;
        if (d.upn) tip += '\n' + d.upn;
        if (this._invCanExpand(d)) tip += '\n\nClick to expand';
        return tip;
    });

    // Visual indicator for expandable nodes (small + badge)
    node.filter(d => this._invCanExpand(d))
        .append('circle')
        .attr('cx', d => nodeSize(d) * 0.7).attr('cy', d => -nodeSize(d) * 0.7)
        .attr('r', 5).attr('fill', '#3b82f6').attr('stroke', '#fff').attr('stroke-width', 1);
    node.filter(d => this._invCanExpand(d))
        .append('text')
        .attr('x', d => nodeSize(d) * 0.7).attr('y', d => -nodeSize(d) * 0.7)
        .attr('text-anchor', 'middle').attr('dy', '0.35em')
        .attr('font-size', '7px').attr('fill', '#fff').attr('font-weight', '700')
        .text('+');

    node.append('circle')
        .attr('r', d => nodeSize(d))
        .attr('fill', d => d.riskTier === 'critical' ? '#fef2f2' : d.riskTier === 'high' ? '#fff7ed' : '#f8fafc')
        .attr('stroke', d => typeColour[d.type] || '#94a3b8')
        .attr('stroke-width', d => d.ring === 0 ? 3 : d.riskTier === 'critical' ? 2.5 : 1.5)
        .attr('opacity', d => d.dimmed ? 0.5 : 1);

    node.append('text')
        .attr('text-anchor', 'middle').attr('dy', '0.35em')
        .attr('font-size', d => d.ring <= 1 ? '14px' : '11px')
        .text(d => d.icon || typeIcon[d.type] || '\u2022');

    // Name labels — two lines for event/identity, single for others
    node.each(function(d) {
        const g = d3.select(this);
        const name = d.name || '';
        const r = nodeSize(d);
        if (d.ring <= 1 && name.includes(' · ')) {
            // Event/identity: split on ' · ' for two-line label
            const parts = name.split(' · ');
            g.append('text').attr('text-anchor', 'middle').attr('dy', r + 11)
                .attr('font-size', '9px').attr('fill', '#374151').attr('font-weight', '600')
                .text(parts[0].length > 36 ? parts[0].slice(0, 34) + '\u2026' : parts[0]);
            if (parts[1]) {
                g.append('text').attr('text-anchor', 'middle').attr('dy', r + 22)
                    .attr('font-size', '8px').attr('fill', '#6b7280')
                    .text(parts[1].length > 36 ? parts[1].slice(0, 34) + '\u2026' : parts[1]);
            }
        } else {
            const maxLen = d.ring <= 1 ? 36 : 28;
            g.append('text').attr('text-anchor', 'middle').attr('dy', r + 12)
                .attr('font-size', '9px').attr('fill', '#374151')
                .attr('font-weight', d.ring <= 1 ? '600' : '400')
                .text(name.length > maxLen ? name.slice(0, maxLen - 2) + '\u2026' : name);
        }
    });

    // Force simulation — radial constraint keeps rings structured
    const sim = d3.forceSimulation(visibleNodes)
        .force('link', d3.forceLink(visibleLinks).id(d => d.id).distance(d => {
            const sr = (typeof d.source === 'object' ? d.source : nodeMap.get(d.source))?.ring || 0;
            const tr = (typeof d.target === 'object' ? d.target : nodeMap.get(d.target))?.ring || 0;
            return Math.abs(tr - sr) * minDim * 0.16 + 60;
        }).strength(0.25))
        .force('radial', d3.forceRadial(d => (ringR[d.ring] || 0.5) * minDim * 0.42, cx, cy).strength(0.7))
        .force('collide', d3.forceCollide(d => nodeSize(d) + 30))
        .force('charge', d3.forceManyBody().strength(-200))
        .alphaDecay(0.03)
        .on('tick', () => {
            link.attr('x1', d => d.source.x).attr('y1', d => d.source.y)
                .attr('x2', d => d.target.x).attr('y2', d => d.target.y);
            edgeLabel.attr('x', d => (d.source.x + d.target.x) / 2)
                     .attr('y', d => (d.source.y + d.target.y) / 2);
            node.attr('transform', d => 'translate(' + d.x + ',' + d.y + ')');
        });

    this._graphVisSim = sim;

    // Auto-fit: run at multiple intervals so graph fills the viewport
    const autoFit = () => {
        const bounds = g.node().getBBox();
        if (bounds.width > 0 && bounds.height > 0) {
            const pad = 40;
            const scale = Math.max(0.4, Math.min((width - pad * 2) / bounds.width, (height - pad * 2) / bounds.height));
            const tx = width / 2 - (bounds.x + bounds.width / 2) * scale;
            const ty = height / 2 - (bounds.y + bounds.height / 2) * scale;
            svgSel.transition().duration(400).call(zoom.transform, d3.zoomIdentity.translate(tx, ty).scale(scale));
        }
    };
    // Fit early, mid-settle, and after settling
    setTimeout(autoFit, 300);
    setTimeout(autoFit, 1200);
    setTimeout(autoFit, 2500);
},

_exportInvestigationPng() {
    const svg = document.getElementById('invGraphSvg') || this.$refs.invGraphSvg;
    if (!svg) return;
    const svgData = new XMLSerializer().serializeToString(svg);
    const canvas = document.createElement('canvas');
    const container = document.getElementById('invGraphContainer') || this.$refs.invGraphContainer;
    canvas.width = (container?.clientWidth || 800) * 2;
    canvas.height = (container?.clientHeight || 500) * 2;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    const img = new Image();
    img.onload = () => {
        ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
        const a = document.createElement('a');
        const name = (this.investigationData?.origin?.name || 'investigation').replace(/[^a-zA-Z0-9]/g, '_');
        a.download = 'investigation_' + name + '_' + new Date().toISOString().slice(0, 10) + '.png';
        a.href = canvas.toDataURL('image/png');
        a.click();
    };
    img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svgData);
},

async kql(query) {
    const payload = { database: this.database, query: query };
    if (this.connectionId) {
        payload.connection_id = this.connectionId;
    }
    const resp = await fetch('/api/query', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
    });
    if (!resp.ok) {
        const errText = await resp.text();
        throw new Error(errText || 'Query failed: ' + resp.status);
    }
    const data = await resp.json();
    if (!data.Tables || data.Tables.length === 0) return null;
    const t = data.Tables[0];
    const columns = t.Columns.map(c => c.ColumnName);
    const rows = (t.Rows || []).map(r => {
        const obj = {};
        columns.forEach((col, i) => {
            let val = r[i];
            if (typeof val === 'string' && val.length > 0 && (val[0] === '{' || val[0] === '[')) {
                try { val = JSON.parse(val); } catch { /* ignored */ }
            }
            obj[col] = val;
        });
        return obj;
    });
    return { columns, rows };
},

};
