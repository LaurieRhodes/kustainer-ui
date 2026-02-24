/* exported SGQueryBuilder */
// Security Graph — Query Builder
// KQL generation engine: builds queries from selected types, THAT clause
// joins (bridge, unified, self-edge, event), and count queries.
//
// Merged into securityGraphApp() via spread operator.

const SGQueryBuilder = {
async search(fullSearch = false) {
    if (!this.selectedType) return;
    const cl = this.categoryLabels[this.selectedType];
    // Update tab label with query context
    const activeTab = this.tabs.find(t => t.id === this.activeTabId);
    if (activeTab) {
        activeTab.label = (cl.icon || '') + ' ' + (cl.name || 'Query').slice(0, 18);
    }
    const limit = fullSearch ? this.fullSearchLimit : this.searchLimit;

    const q = this._buildQuery(cl, limit);
    this.lastQuery = q;
    this.loading = true;
    this.searched = true;
    this.errorMsg = '';

    try {
        const res = await this.kql(q);
        if (res) {
            this.results = res.rows;
            this.fullSearchDone = fullSearch;
            if (!fullSearch) this.countTotal(cl);
            else this.totalCount = this.results.length;
        } else {
            this.results = [];
        }
    } catch (e) {
        console.error('Search failed:', e);
        this.errorMsg = String(e.message || e);
        this.results = [];
    }
    this.loading = false;

    // Update report run stats if loaded from a saved report
    if (this.loadedReportId && this.results.length > 0) {
        fetch('/api/reports/' + this.loadedReportId + '/run-stats', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ count: this.totalCount || this.results.length }),
        }).catch(() => {});
    }
},

/** Identity key column(s) per table for deduplication */
_tableKey(table) {
    const keys = {
        'Resources':          'Id',
        'Users':              'Id',
        'Groups':             'Id',
        'GroupMembers':       'GroupId, MemberId',
        'RoleAssignments':    'Id',
        'ResourceGroups':     'Id',
        'ServicePrincipals':  'Id',
        'Applications':       'Id',
        'AppRoleAssignments': 'Id',
        'DirectoryRoles':     'RoleId, MemberId',
        'OAuth2Grants':       'Id',
        'ConditionalAccessPolicies': 'Id',
        'AppOwners':          'ObjectId, OwnerId',
        'RoleDefinitions':    'Id',
        'Credentials':        'KeyId',
        'ASimAuthenticationEventLogs': 'TimeGenerated, ActorUserId',
    };
    return keys[table] || 'Id';
},

/** Build dedup clause: take latest harvest per unique object */
/** Tables that are event streams — no HarvestTimestamp, no dedup needed */
_isEventTable(table) {
    return table === 'ASimAuthenticationEventLogs';
},

/** Map raw table to materialized view name (if available) */
_matViewName(table) {
    const map = {
        'Users': 'LatestUsers',
        'Groups': 'LatestGroups',
        'GroupMembers': 'LatestGroupMembers',
        'RoleAssignments': 'LatestRoleAssignments',
        'RoleDefinitions': 'LatestRoleDefinitions',
        'Resources': 'LatestResources',
        'ResourceGroups': 'LatestResourceGroups',
        'DirectoryRoles': 'LatestDirectoryRoles',
        'ServicePrincipals': 'LatestServicePrincipals',
        'OAuth2Grants': 'LatestOAuth2Grants',
        'AppOwners': 'LatestAppOwners',
        'AppRoleAssignments': 'LatestAppRoleAssignments',
        'Applications': 'LatestApplications',
        'Credentials': 'LatestCredentials',
        'ConditionalAccessPolicies': 'LatestConditionalAccessPolicies',
        'ManagementGroups': 'LatestManagementGroups',
    };
    return map[table] || null;
},

_dedupKql(table) {
    if (this._isEventTable(table)) return '';
    // Use materialized view — dedup already handled
    if (this._matViewName(table)) return '';
    return '\n| summarize arg_max(HarvestTimestamp, *) by ' + this._tableKey(table);
},

/** Return the query source: materialized view name or raw table */
_querySource(table) {
    return this._matViewName(table) || table;
},

_buildQuery(cl, limit) {
    const nts = cl.nativeTypes;

    // Group native types by table
    const byTable = {};
    for (const nt of nts) {
        if (!byTable[nt.table]) byTable[nt.table] = [];
        byTable[nt.table].push(nt);
    }

    const tables = Object.keys(byTable);
    let lets = '';
    let mainQ;

    // ── THAT clauses → let statements with join to target table ──
    const thatClauses = this.clauses.filter(c => c.type === 'that' && c.edge);
    // Map clause array index → thatClauses array index (for chaining)
    const thatIdxMap = {};
    for (let i = 0; i < thatClauses.length; i++) {
        thatIdxMap[this.clauses.indexOf(thatClauses[i])] = i;
    }

    for (let i = 0; i < thatClauses.length; i++) {
        const tc = thatClauses[i];
        const e = tc.edge;
        const targetCl = this.categoryLabels[tc.targetType];
        const targetTable = targetCl.nativeTypes[0].table;
        const targetLabel = targetCl.name.replace(/\s+/g, '');  // e.g. 'Group'
        const isSelfEdge = e.edgeTable === targetTable || e.selfEdge;
        const hopId = '_hop' + i + 'Id';  // carried-forward target entity Id for chaining

        if (e.joinMode === 'rbac') {
            // RBAC scope-expanding join: Resources → mv-expand scope hierarchy → RoleAssignments
            lets += 'let _target' + i + ' = ' + this._querySource(targetTable);
            lets += this._dedupKql(targetTable);
            const targetNts = targetCl.nativeTypes;
            if (targetNts.length === 1 && targetNts[0].nativeType) {
                lets += '\n| where ResourceType =~ "' + targetNts[0].nativeType + '"';
            } else if (targetNts.length > 1) {
                const types = targetNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
                if (types.length > 0) lets += '\n| where ResourceType in~ (' + types.join(', ') + ')';
            }
            if (tc.targetFilters && tc.targetFilters.length) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) lets += '\n| where ' + tf.kql;
                }
            }
            lets += '\n| extend _scopes = pack_array(';
            lets += 'tolower(Id), ';
            lets += 'tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)), ';
            lets += 'tolower(strcat("/subscriptions/", SubscriptionId)), ';
            lets += '"/"';
            lets += ')';
            lets += '\n| mv-expand _scope = _scopes to typeof(string)';
            lets += '\n| project _scope, _T' + i + 'Id=Id, ' + targetLabel + '=' + (e.targetDisplayField || 'Name') + ';\n';
            if (e.roleDefJoin) {
                lets += 'let _roles' + i + ' = LatestRoleDefinitions';
                lets += '\n| project _RoleDefId=tolower(Id), RoleName, AccessLevel;\n';
            }
            lets += 'let _bridge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (e.edgeFilter) lets += '\n| where ' + e.edgeFilter;
            lets += '\n| extend _scope = tolower(Scope)';
            const eCols = e.edgeColumns || [];
            if (e.roleDefJoin) {
                lets += '\n| extend _roleDefId = tolower(RoleDefinitionId)';
                lets += '\n| join kind=inner (_roles' + i + ') on $left._roleDefId == $right._RoleDefId';
            } else {
                for (const ec of eCols) {
                    if (ec.expr) lets += '\n| extend ' + ec.alias + ' = ' + ec.expr;
                }
            }
            if (tc.edgeFilters && tc.edgeFilters.length) {
                for (const ef of tc.edgeFilters) {
                    if (ef.kql) lets += '\n| where ' + ef.kql;
                }
            }
            lets += '\n| join kind=inner (_target' + i + ') on _scope';
            const bridgeCols = [e.edgeSourceField, hopId + '=_T' + i + 'Id', targetLabel];
            for (const ec of eCols) bridgeCols.push(ec.alias);
            lets += '\n| project ' + bridgeCols.join(', ');
            lets += '\n| distinct *;\n';

        } else if (e.joinMode === 'rbac-reverse') {
            // ── Reverse RBAC: Resource → scope hierarchy → RoleAssignments → Principal ──
            // Target: identity principals (Users/SPs/Groups)
            lets += 'let _target' + i + ' = ' + this._querySource(targetTable);
            lets += this._dedupKql(targetTable);
            if (tc.targetFilters && tc.targetFilters.length) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) lets += '\n| where ' + tf.kql;
                }
            }
            lets += '\n| project _T' + i + 'Id=Id, ' + targetLabel + '=' + (e.targetDisplayField || 'DisplayName');
            lets += '\n| distinct *;\n';
            // Role definitions
            lets += 'let _roles' + i + ' = LatestRoleDefinitions\n| project _RoleDefId=tolower(Id), RoleName, AccessLevel;\n';
            // Bridge: RoleAssignments → roles → target principals
            lets += 'let _bridge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            lets += '\n| extend _scope = tolower(Scope)';
            lets += '\n| extend _roleDefId = tolower(RoleDefinitionId)';
            lets += '\n| join kind=inner (_roles' + i + ') on $left._roleDefId == $right._RoleDefId';
            if (tc.edgeFilters && tc.edgeFilters.length) {
                for (const ef of tc.edgeFilters) {
                    if (ef.kql) lets += '\n| where ' + ef.kql;
                }
            }
            lets += '\n| join kind=inner (_target' + i + ') on $left.PrincipalId == $right._T' + i + 'Id';
            lets += '\n| project _scope, PrincipalId, ' + hopId + '=_T' + i + 'Id, ' + targetLabel + ', RoleName, AccessLevel';
            lets += '\n| distinct *;\n';

        } else if (e.joinMode === 'unified') {
            // ── Unified edge: bridge via UnifiedEdgesEnriched() ──
            const rev = !!e.reverse; // reverse traversal: target→source instead of source→target
            lets += 'let _target' + i + ' = ' + this._querySource(targetTable);
            lets += this._dedupKql(targetTable);
            const targetNtsU = targetCl.nativeTypes;
            if (targetNtsU.length === 1 && targetNtsU[0].nativeType) {
                lets += '\n| where ResourceType =~ "' + targetNtsU[0].nativeType + '"';
            } else if (targetNtsU.length > 1) {
                const typesU = targetNtsU.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
                if (typesU.length > 0) lets += '\n| where ResourceType in~ (' + typesU.join(', ') + ')';
            }
            if (tc.targetFilters && tc.targetFilters.length) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) lets += '\n| where ' + tf.kql;
                }
            }
            lets += '\n| project _T' + i + 'Id=' + (e.targetField || 'Id') + ', ' + targetLabel + '=' + (e.targetDisplayField || 'DisplayName')
                + '\n| distinct *;\n';

            lets += 'let _bridge' + i + ' = ' + (e.edgeFunction || 'UnifiedEdgesEnriched()');
            lets += '\n| where relationship == "' + e.relationship + '"';
            // Optional column extraction (e.g. evidence bag → named columns)
            if (e.edgeExtract) lets += '\n' + e.edgeExtract;
            if (tc.edgeFilters && tc.edgeFilters.length) {
                // Build alias→rawField map for column name normalization
                // Edge filters may use aliases (e.g. 'Plane') but stored function
                // returns raw names (e.g. 'plane') — filters applied before project
                const aliasMap = {};
                for (const ec of (e.edgeColumns || [])) {
                    if (ec.alias !== ec.field) aliasMap[ec.alias] = ec.field;
                }
                for (const ef of tc.edgeFilters) {
                    if (!ef.kql) continue;
                    let kql = ef.kqlField ? ef.kql.replace(ef.field, ef.kqlField) : ef.kql;
                    // Fallback: replace any remaining aliases with raw field names
                    for (const [alias, raw] of Object.entries(aliasMap)) {
                        kql = kql.replace(new RegExp('\\b' + alias + '\\b', 'g'), raw);
                    }
                    lets += '\n| where ' + kql;
                }
            }
            // Normal: edge.target matches target entity, project source for main join
            // Reverse: edge.source matches target entity, project target for main join
            // UnifiedEdges stores IDs in tolower(), so wrap both sides for safety
            const edgeMatchCol = rev ? 'source' : 'target';
            const edgeProjectCol = rev ? 'target' : 'source';
            lets += '\n| extend _eMatch' + i + ' = tolower(' + edgeMatchCol + ')';
            lets += '\n| join kind=inner (_target' + i + ' | extend _T' + i + 'Id = tolower(_T' + i + 'Id)) on $left._eMatch' + i + ' == $right._T' + i + 'Id';
            const eCols = (e.edgeColumns || []).map(ec => ec.alias + '=' + ec.field.toLowerCase()).join(', ');
            lets += '\n| project ' + edgeProjectCol + ', ' + hopId + '=' + edgeMatchCol + ', ' + targetLabel + (eCols ? ', ' + eCols : '') + ';\n';

        } else if (e.joinMode === 'event') {
            // ── Event join mode ──────────────────────────────────
            const isTargetEvent = targetCl.isEvent;

            if (isTargetEvent) {
                // Identity → Event: event table is the bridge
                lets += 'let _bridge' + i + ' = ' + this._querySource(targetTable);
                // Apply event filters from target category (e.g. EventResult == "Failure")
                for (const nt of targetCl.nativeTypes) {
                    if (nt.eventFilter) lets += '\n| where ' + nt.eventFilter;
                }
                if (tc.targetFilters && tc.targetFilters.length) {
                    for (const tf of tc.targetFilters) {
                        if (tf.kql) lets += '\n| where ' + tf.kql;
                    }
                }
                // Optional enrichment KQL (e.g. resolve ActorUsername → UserId via UPN lookup)
                if (e.eventEnrichKql) lets += '\n' + e.eventEnrichKql;
                const evCols = [e.eventJoinField, hopId + '=TimeGenerated'];
                evCols.push(targetLabel + '=' + (e.targetDisplayField || 'TargetAppName'));
                if (e.eventColumns) {
                    for (const ec of e.eventColumns) {
                        if (ec !== e.eventJoinField && ec !== 'TimeGenerated' && ec !== (e.targetDisplayField || 'TargetAppName')) {
                            evCols.push(ec);
                        }
                    }
                }
                lets += '\n| project ' + evCols.join(', ') + ';\n';
            } else {
                // Event → Identity: identity table is the target, no bridge needed
                lets += 'let _target' + i + ' = ' + this._querySource(targetTable);
                lets += this._dedupKql(targetTable);
                if (tc.targetFilters && tc.targetFilters.length) {
                    for (const tf of tc.targetFilters) {
                        if (tf.kql) lets += '\n| where ' + tf.kql;
                    }
                }
                lets += '\n| project _T' + i + 'Id=' + e.targetField + ', ' + targetLabel + '=' + (e.targetDisplayField || 'DisplayName') + ';\n';
            }

        } else if (isSelfEdge) {
            lets += 'let _bridge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (e.edgeFilter) lets += '\n| where ' + e.edgeFilter;
            if (tc.targetFilters && tc.targetFilters.length) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) lets += '\n| where ' + tf.kql;
                }
            }
            // Enrichment join (e.g. resolve AppRoleId → permission name)
            if (e.enrichKql) lets += '\n' + e.enrichKql;
            // Project edge columns (same mechanism as unified bridges)
            const selfECols = (e.edgeColumns || []).map(ec => ec.alias + '=' + ec.field).join(', ');
            const extraCols = (e.extraProjections || []).join(', ');
            lets += '\n| project ' + e.edgeSourceField + ', ' + hopId + '=' + e.edgeTargetField + ', ' + targetLabel + '=' + (e.targetDisplayField || 'DisplayName') + (selfECols ? ', ' + selfECols : '') + (extraCols ? ', ' + extraCols : '') + ';\n';
        } else {
            lets += 'let _target' + i + ' = ' + this._querySource(targetTable);
            lets += this._dedupKql(targetTable);
            const targetNts = targetCl.nativeTypes;
            if (targetNts.length === 1 && targetNts[0].nativeType) {
                lets += '\n| where ResourceType =~ "' + targetNts[0].nativeType + '"';
            } else if (targetNts.length > 1) {
                const types = targetNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
                if (types.length > 0) lets += '\n| where ResourceType in~ (' + types.join(', ') + ')';
            }
            if (tc.targetFilters && tc.targetFilters.length) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) lets += '\n| where ' + tf.kql;
                }
            }
            lets += '\n| project _T' + i + 'Id=' + e.targetField + ', ' + targetLabel + '=' + (e.targetDisplayField || 'DisplayName') + ';\n';

            lets += 'let _bridge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (e.edgeFilter) lets += '\n| where ' + e.edgeFilter;
            lets += '\n| join kind=inner (_target' + i + ') on $left.' + e.edgeTargetField + ' == $right._T' + i + 'Id';
            lets += '\n| project ' + e.edgeSourceField + ', ' + hopId + '=_T' + i + 'Id, ' + targetLabel + ';\n';
        }
    }

    if (tables.length === 1) {
        const table = tables[0];
        const tableNts = byTable[table];
        mainQ = this._querySource(table);
        if (tableNts.length === 1 && tableNts[0].nativeType) {
            mainQ += '\n| where ResourceType =~ "' + tableNts[0].nativeType + '"';
        } else if (tableNts.length > 1) {
            const types = tableNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
            if (types.length > 0) mainQ += '\n| where ResourceType in~ (' + types.join(', ') + ')';
        }
        // Apply event filters (e.g. EventResult == "Failure")
        for (const nt of tableNts) {
            if (nt.eventFilter) mainQ += '\n| where ' + nt.eventFilter;
        }
        // Add deterministic event ID for event tables
        if (this._isEventTable(table)) {
            mainQ += '\n| extend _EventId = hash_sha256(strcat(tostring(TimeGenerated), ActorUserId, TargetAppId, SrcIpAddr, EventResultDetails))';
        }
        mainQ += this._dedupKql(table);
    } else {
        const unions = tables.map(table => {
            const tableNts = byTable[table];
            let sub = this._querySource(table);
            if (tableNts.length === 1 && tableNts[0].nativeType) {
                sub += ' | where ResourceType =~ "' + tableNts[0].nativeType + '"';
            } else if (tableNts.length > 1) {
                const types = tableNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
                if (types.length > 0) sub += ' | where ResourceType in~ (' + types.join(', ') + ')';
            }
            for (const nt of tableNts) {
                if (nt.eventFilter) sub += ' | where ' + nt.eventFilter;
            }
            if (this._isEventTable(table)) {
                sub += ' | extend _EventId = hash_sha256(strcat(tostring(TimeGenerated), ActorUserId, TargetAppId, SrcIpAddr, EventResultDetails))';
            }
            sub += this._dedupKql(table);
            return '(' + sub + ')';
        });
        mainQ = 'union ' + unions.join(', ');
    }

    // Apply user filters (WHERE clauses on source)
    for (const f of this.clauses.filter(c => c.type === 'where' && c.kql)) {
        mainQ += '\n| where ' + f.kql;
    }

    // Apply THAT edge joins (inner join brings target columns into results)
    // Non-chained: join on source entity field (e.g. $left.Id == $right.PrincipalId)
    // Chained: join on parent hop's carried-forward target Id (e.g. $left._hop0Id == $right.GroupId)
    for (let i = 0; i < thatClauses.length; i++) {
        const tc = thatClauses[i];
        const e = tc.edge;
        const parentThatIdx = tc.chainFromIdx !== null ? thatIdxMap[tc.chainFromIdx] : null;

        if (e.joinMode === 'unified') {
            // ── Unified edge join ─────────────────────────────────
            // UnifiedEdges uses tolower() on source/target IDs, so we must
            // wrap the left join key in tolower() for case-insensitive match
            const revMain = !!e.reverse;
            const mainJoinCol = revMain ? 'target' : 'source';
            if (parentThatIdx !== null) {
                mainQ += '\n| join kind=inner (_bridge' + i + ') on $left._hop' + parentThatIdx + 'Id == $right.' + mainJoinCol;
            } else {
                mainQ += '\n| extend _joinKey' + i + ' = tolower(' + e.sourceField + ')';
                mainQ += '\n| join kind=inner (_bridge' + i + ') on $left._joinKey' + i + ' == $right.' + mainJoinCol;
                mainQ += '\n| project-away _joinKey' + i;
            }
            mainQ += '\n| project-away ' + mainJoinCol;
        } else if (e.joinMode === 'rbac-reverse') {
            // ── Reverse RBAC join: expand source resource scopes, join to bridge ──
            if (parentThatIdx !== null) {
                // Chained: scope expansion from parent hop's target (must be a resource)
                mainQ += '\n| extend _scopes' + i + ' = pack_array(tolower(_hop' + parentThatIdx + 'Id))';
            } else {
                mainQ += '\n| extend _scopes' + i + ' = pack_array(tolower(Id), tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)), tolower(strcat("/subscriptions/", SubscriptionId)), "/")';
            }
            mainQ += '\n| mv-expand _scope' + i + ' = _scopes' + i + ' to typeof(string)';
            mainQ += '\n| join kind=inner (_bridge' + i + ') on $left._scope' + i + ' == $right._scope';
            mainQ += '\n| project-away _scopes' + i + ', _scope' + i + ', _scope, PrincipalId';
        } else if (e.joinMode === 'event') {
            // ── Event join ───────────────────────────────────────
            const isTargetEvent = this.categoryLabels[tc.targetType]?.isEvent;
            if (isTargetEvent) {
                // Identity → Event: join source.Id to bridge's event join field
                if (parentThatIdx !== null) {
                    mainQ += '\n| join kind=inner (_bridge' + i + ') on $left._hop' + parentThatIdx + 'Id == $right.' + e.eventJoinField;
                } else {
                    mainQ += '\n| join kind=inner (_bridge' + i + ') on $left.' + e.sourceField + ' == $right.' + e.eventJoinField;
                }
                mainQ += '\n| project-away ' + e.eventJoinField;
            } else {
                // Event → Identity: direct join to target
                mainQ += '\n| join kind=inner (_target' + i + ') on $left.' + e.eventJoinField + ' == $right._T' + i + 'Id';
                mainQ += '\n| project-away _T' + i + 'Id';
            }
        } else if (parentThatIdx !== null) {
            // Chained: join on the parent hop's target entity Id
            mainQ += '\n| join kind=inner (_bridge' + i + ') on $left._hop' + parentThatIdx + 'Id == $right.' + e.edgeSourceField;
        } else {
            // Direct: join on the FIND source entity
            mainQ += '\n| join kind=inner (_bridge' + i + ') on $left.' + e.sourceField + ' == $right.' + e.edgeSourceField;
        }
        // When source key == bridge join key, KQL suffixes the right column with '1'
        if (!e.joinMode && e.sourceField === e.edgeSourceField) {
            mainQ += '\n| project-away ' + e.edgeSourceField + '1';
        } else if (!e.joinMode) {
            mainQ += '\n| project-away ' + e.edgeSourceField;
        }
    }

    // Remove internal hop Id columns used for chaining
    // Skip event→identity joins (no bridge, so no hop column)
    const hopCols = [];
    for (let i = 0; i < thatClauses.length; i++) {
        const tc = thatClauses[i];
        const e = tc.edge;
        if (e.joinMode === 'event' && !this.categoryLabels[tc.targetType]?.isEvent) continue;
        hopCols.push('_hop' + i + 'Id');
    }
    if (hopCols.length > 0) {
        mainQ += '\n| project-away ' + hopCols.join(', ');
    }

    mainQ += '\n| take ' + limit;

    return lets + mainQ;
},

async countTotal(cl) {
    // If any THAT clause is chained, fall back to full query count
    const hasChained = this.clauses.some(c => c.type === 'that' && c.chainFromIdx !== null);
    if (hasChained) {
        try {
            const countQ = this._buildQuery(cl, 10000).replace(/\| take \d+$/, '| count');
            const r = await this.kql(countQ);
            if (r && r.rows.length > 0) {
                this.totalCount = r.rows[0][r.columns[0]];
            }
        } catch { /* ignored */ }
        return;
    }
    const nts = cl.nativeTypes;
    const byTable = {};
    for (const nt of nts) {
        if (!byTable[nt.table]) byTable[nt.table] = [];
        byTable[nt.table].push(nt);
    }
    const tables = Object.keys(byTable);
    let q;

    if (tables.length === 1) {
        const table = tables[0];
        const tableNts = byTable[table];
        q = this._querySource(table);
        if (tableNts.length === 1 && tableNts[0].nativeType) {
            q += ' | where ResourceType =~ "' + tableNts[0].nativeType + '"';
        } else if (tableNts.length > 1) {
            const types = tableNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
            if (types.length > 0) q += ' | where ResourceType in~ (' + types.join(', ') + ')';
        }
        for (const nt of tableNts) {
            if (nt.eventFilter) q += ' | where ' + nt.eventFilter;
        }
        q += this._dedupKql(table);
    } else {
        const unions = tables.map(table => {
            const tableNts = byTable[table];
            let sub = this._querySource(table);
            if (tableNts.length === 1 && tableNts[0].nativeType) {
                sub += ' | where ResourceType =~ "' + tableNts[0].nativeType + '"';
            } else if (tableNts.length > 1) {
                const types = tableNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
                if (types.length > 0) sub += ' | where ResourceType in~ (' + types.join(', ') + ')';
            }
            for (const nt of tableNts) {
                if (nt.eventFilter) sub += ' | where ' + nt.eventFilter;
            }
            if (this._isEventTable(table)) {
                sub += ' | extend _EventId = hash_sha256(strcat(tostring(TimeGenerated), ActorUserId, TargetAppId, SrcIpAddr, EventResultDetails))';
            }
            sub += this._dedupKql(table);
            return '(' + sub + ')';
        });
        q = 'union ' + unions.join(', ');
    }
    for (const f of this.clauses.filter(c => c.type === 'where' && c.kql)) q += ' | where ' + f.kql;

    // THAT edge joins for count (semi-join — no target columns needed)
    const thatClauses = this.clauses.filter(c => c.type === 'that' && c.edge);
    let lets = '';
    for (let i = 0; i < thatClauses.length; i++) {
        const tc = thatClauses[i];
        const e = tc.edge;
        const targetCl = this.categoryLabels[tc.targetType];
        const targetTable = targetCl.nativeTypes[0].table;
        const isSelfEdge = e.edgeTable === targetTable || e.selfEdge;
        const targetNts = targetCl.nativeTypes;
        const hasNativeFilter = targetNts.some(nt => nt.nativeType);

        if (e.joinMode === 'rbac') {
            // RBAC scope-expanding semi-join for count
            let targetLet = 'let _ctarget' + i + ' = ' + this._querySource(targetTable);
            targetLet += this._dedupKql(targetTable);
            if (targetNts.length === 1 && targetNts[0].nativeType) {
                targetLet += ' | where ResourceType =~ "' + targetNts[0].nativeType + '"';
            } else if (targetNts.length > 1) {
                const types = targetNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
                if (types.length > 0) targetLet += ' | where ResourceType in~ (' + types.join(', ') + ')';
            }
            if (tc.targetFilters) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) targetLet += ' | where ' + tf.kql;
                }
            }
            targetLet += ' | extend _scopes = pack_array(tolower(Id), tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)), tolower(strcat("/subscriptions/", SubscriptionId)), "/")';
            targetLet += ' | mv-expand _scope = _scopes to typeof(string)';
            targetLet += ' | distinct _scope; ';
            lets += targetLet;
            lets += 'let _edge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (e.edgeFilter) lets += ' | where ' + e.edgeFilter;
            // Join RoleDefinitions if edge filters need it
            if (e.roleDefJoin && tc.edgeFilters && tc.edgeFilters.length) {
                lets += ' | extend _roleDefId = tolower(RoleDefinitionId)';
                let rolesLet = 'let _croles' + i + ' = ' + this._querySource('RoleDefinitions');
                rolesLet += this._dedupKql('RoleDefinitions');
                rolesLet += ' | project _RoleDefId=tolower(Id), RoleName, AccessLevel; ';
                lets = rolesLet + lets;
                lets += ' | join kind=inner (_croles' + i + ') on $left._roleDefId == $right._RoleDefId';
                for (const ef of tc.edgeFilters) {
                    if (ef.kql) lets += ' | where ' + ef.kql;
                }
            }
            lets += ' | where tolower(Scope) in (_ctarget' + i + ')';
            lets += ' | distinct ' + e.edgeSourceField + '; ';
        } else if (e.joinMode === 'rbac-reverse') {
            // Reverse RBAC semi-join for count: find source resources that have any role assignments
            // Target principals matching filters
            let targetLet = 'let _ctarget' + i + ' = ' + this._querySource(targetTable);
            targetLet += this._dedupKql(targetTable);
            if (tc.targetFilters) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) targetLet += ' | where ' + tf.kql;
                }
            }
            targetLet += ' | project _cTid=Id; ';
            lets += targetLet;
            // Role assignments scoped to match source resources
            lets += 'let _edge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (tc.edgeFilters) {
                for (const ef of tc.edgeFilters) {
                    if (ef.kql) {
                        lets += ' | extend _roleDefId = tolower(RoleDefinitionId)';
                        let rolesLet = 'let _croles' + i + ' = ' + this._querySource('RoleDefinitions');
                        rolesLet += this._dedupKql('RoleDefinitions');
                        rolesLet += ' | project _RoleDefId=tolower(Id), RoleName, AccessLevel; ';
                        lets = rolesLet + lets;
                        lets += ' | join kind=inner (_croles' + i + ') on $left._roleDefId == $right._RoleDefId';
                        lets += ' | where ' + ef.kql;
                    }
                }
            }
            lets += ' | where PrincipalId in (_ctarget' + i + ')';
            lets += ' | distinct tolower(Scope); ';
        } else if (e.joinMode === 'unified') {
            // Unified edge semi-join for count
            const revCount = !!e.reverse;
            lets += 'let _edge' + i + ' = ' + (e.edgeFunction || 'UnifiedEdgesEnriched()');
            lets += ' | where relationship == "' + e.relationship + '"';
            if (e.edgeExtract) lets += ' ' + e.edgeExtract;
            if (tc.edgeFilters) {
                for (const ef of tc.edgeFilters) {
                    if (ef.kql) lets += ' | where ' + ef.kql;
                }
            }
            if (tc.targetFilters && tc.targetFilters.length) {
                const targetNtsU = targetCl.nativeTypes;
                let tq = 'let _ctarget' + i + ' = ' + this._querySource(targetTable);
                tq += this._dedupKql(targetTable);
                if (targetNtsU.length === 1 && targetNtsU[0].nativeType) {
                    tq += ' | where ResourceType =~ "' + targetNtsU[0].nativeType + '"';
                }
                for (const tf of tc.targetFilters) {
                    if (tf.kql) tq += ' | where ' + tf.kql;
                }
                tq += ' | project _cTid=' + (e.targetField || 'Id') + '; ';
                lets = tq + lets;
                // Reverse: target entity matches edge.source; Forward: matches edge.target
                lets += ' | where ' + (revCount ? 'source' : 'target') + ' in (_ctarget' + i + ')';
            }
            // Reverse: main entity matches edge.target; Forward: matches edge.source
            lets += ' | distinct ' + (revCount ? 'target' : 'source') + '; ';
        } else if (e.joinMode === 'event') {
            // Event semi-join for count
            const isTargetEvent = targetCl.isEvent;
            if (isTargetEvent) {
                // Identity → Event: distinct join field values from event table
                lets += 'let _edge' + i + ' = ' + this._querySource(targetTable);
                for (const nt of targetNts) {
                    if (nt.eventFilter) lets += ' | where ' + nt.eventFilter;
                }
                if (tc.targetFilters) {
                    for (const tf of tc.targetFilters) {
                        if (tf.kql) lets += ' | where ' + tf.kql;
                    }
                }
                lets += ' | distinct ' + e.eventJoinField + '; ';
            } else {
                // Event → Identity: distinct target IDs from identity table
                lets += 'let _edge' + i + ' = ' + this._querySource(targetTable);
                lets += this._dedupKql(targetTable);
                if (tc.targetFilters) {
                    for (const tf of tc.targetFilters) {
                        if (tf.kql) lets += ' | where ' + tf.kql;
                    }
                }
                lets += ' | distinct ' + e.targetField + '; ';
            }
        } else if (isSelfEdge) {
            // Self-edge: filter edge table directly
            lets += 'let _edge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (e.edgeFilter) lets += ' | where ' + e.edgeFilter;
            if (tc.targetFilters && tc.targetFilters.length) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) lets += ' | where ' + tf.kql;
                }
            }
            lets += ' | distinct ' + e.edgeSourceField + '; ';
        } else if (hasNativeFilter || (tc.targetFilters && tc.targetFilters.some(tf => tf.kql))) {
            // Bridge edge needing target table filter (nativeType or user filters)
            let targetLet = 'let _ctarget' + i + ' = ' + this._querySource(targetTable);
            targetLet += this._dedupKql(targetTable);
            if (targetNts.length === 1 && targetNts[0].nativeType) {
                targetLet += ' | where ResourceType =~ "' + targetNts[0].nativeType + '"';
            } else if (targetNts.length > 1) {
                const types = targetNts.filter(nt => nt.nativeType).map(nt => '"' + nt.nativeType + '"');
                if (types.length > 0) targetLet += ' | where ResourceType in~ (' + types.join(', ') + ')';
            }
            if (tc.targetFilters) {
                for (const tf of tc.targetFilters) {
                    if (tf.kql) targetLet += ' | where ' + tf.kql;
                }
            }
            targetLet += ' | distinct ' + e.targetField + '; ';
            lets += targetLet;
            lets += 'let _edge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (e.edgeFilter) lets += ' | where ' + e.edgeFilter;
            lets += ' | where ' + e.edgeTargetField + ' in (_ctarget' + i + ')';
            lets += ' | distinct ' + e.edgeSourceField + '; ';
        } else {
            // Simple bridge edge without target filters (e.g. GroupMembers)
            lets += 'let _edge' + i + ' = ' + this._querySource(e.edgeTable);
            lets += this._dedupKql(e.edgeTable);
            if (e.edgeFilter) lets += ' | where ' + e.edgeFilter;
            lets += ' | distinct ' + e.edgeSourceField + '; ';
        }
    }
    for (let i = 0; i < thatClauses.length; i++) {
        const tc = thatClauses[i];
        const e = tc.edge;
        if (e.joinMode === 'event') {
            const isTargetEvent = this.categoryLabels[tc.targetType]?.isEvent;
            if (isTargetEvent) {
                // Identity → Event: source Id must be in event join field values
                q += ' | where ' + e.sourceField + ' in (_edge' + i + ')';
            } else {
                // Event → Identity: event join field must be in target Ids
                q += ' | where ' + e.eventJoinField + ' in (_edge' + i + ')';
            }
        } else if (e.joinMode === 'rbac-reverse') {
            // Reverse RBAC: _edge contains scopes — check if any scope level matches
            q += ' | where tolower(Id) in (_edge' + i + ')';
            q += ' or tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)) in (_edge' + i + ')';
            q += ' or tolower(strcat("/subscriptions/", SubscriptionId)) in (_edge' + i + ')';
            q += ' or "/" in (_edge' + i + ')';
        } else {
            q += ' | where ' + e.sourceField + ' in (_edge' + i + ')';
        }
    }
    q = lets + q + ' | count';

    try {
        const r = await this.kql(q);
        if (r && r.rows.length > 0) {
            this.totalCount = r.rows[0][r.columns[0]];
        }
    } catch { /* ignored */ }
},

};
