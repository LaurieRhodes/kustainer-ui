package harvester

// ═══════════════════════════════════════════════════════════════════════
// KQL Fragments for UnifiedNodes() and UnifiedEdges()
//
// Each constant is a single union arm (or preamble) that produces rows
// matching the unified graph schema.  These are assembled into the stored
// function bodies by buildUnifiedNodesKQL() and buildUnifiedEdgesKQL().
//
// Extracting fragments into named constants serves two purposes:
//   1. Self-documenting: each fragment has a clear name and purpose.
//   2. Plugin-ready: future platform plugins contribute additional
//      fragments that are appended to these slices before assembly.
// ═══════════════════════════════════════════════════════════════════════

// ─── Edge preamble ───────────────────────────────────────────────────
// Shared let-statements that edge fragments may reference.

const edgePreambleAzure = ` let _spLookup = LatestServicePrincipals | project _appId=AppId, _spObjId=Id;`

// ─── Edge fragments (Azure) ─────────────────────────────────────────

// Group membership: User/SP → Group
const edgeAzureGroupMembership = `   (LatestGroupMembers | project source=MemberId, target=GroupId, relationship="member_of", plane="identity", weight=0.5, temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// RBAC role assignment: Principal → Scope (subscription/RG/resource)
const edgeAzureRoleAssignment = `   (LatestRoleAssignments` +
	`     | extend _roleDefId = tolower(RoleDefinitionId)` +
	`     | join kind=inner (LatestRoleDefinitions | project _roleDefId=tolower(Id), AccessLevel) on _roleDefId` +
	`     | project source=PrincipalId, target=tolower(Scope), relationship="assigned_role", plane="identity",` +
	`       weight=case(AccessLevel=="Admin", real(1.0), AccessLevel=="Write", real(0.8), AccessLevel=="Data", real(0.7), AccessLevel=="Read", real(0.3), real(0.1)),` +
	`       temporal=dynamic(null), attack_phase="privilege_escalation", controls=dynamic([]), evidence=dynamic([]))`

// Entra Directory Role assignment: Member → DirectoryRole
const edgeAzureDirectoryRole = `   (LatestDirectoryRoles | project source=MemberId, target=RoleId, relationship="assigned_role", plane="identity", weight=0.9, temporal=dynamic(null), attack_phase="privilege_escalation", controls=dynamic([]), evidence=dynamic([]))`

// Application/SP ownership: Owner → App/SP
const edgeAzureAppOwnership = `   (LatestAppOwners | project source=OwnerId, target=ObjectId, relationship="owns", plane="identity", weight=0.8, temporal=dynamic(null), attack_phase="persistence", controls=dynamic([]), evidence=dynamic([]))`

// App Role assignment (API permission consent): Principal → Resource
const edgeAzureAppRoleAssignment = `   (LatestAppRoleAssignments | project source=PrincipalId, target=ResourceId, relationship="consents_to", plane="identity", weight=0.5, temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// OAuth2 permission grant (delegated): Client → Resource
const edgeAzureOAuth2Grant = `   (LatestOAuth2Grants | project source=ClientId, target=ResourceId, relationship="delegates_to", plane="identity", weight=0.6, temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// Credential link: Parent (App/SP) → Credential key
const edgeAzureCredential = `   (LatestCredentials | project source=ParentObjectId, target=KeyId, relationship="authenticates_to", plane="identity", weight=iff(IsExpired, real(0.0), real(0.5)), temporal=dynamic(null), attack_phase="credential_access", controls=dynamic([]), evidence=dynamic([]))`

// Management Group → child scope (MG→MG and MG→Subscription)
const edgeAzureMgmtGroupHierarchy = `   (LatestManagementGroups` +
	`     | where isnotempty(ChildId)` +
	`     | project source=tolower(Id), target=tolower(ChildId)` +
	`     | distinct source, target` +
	`     | extend relationship="scope_contains", plane="management", weight=real(0.0), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// Root (/) → tenant root management group(s)
const edgeAzureRootMgmtGroup = `   (LatestManagementGroups` +
	`     | distinct Id` +
	`     | project _id=tolower(Id)` +
	`     | where _id !in (LatestManagementGroups | where ChildType == "Microsoft.Management/managementGroups" | project tolower(ChildId))` +
	`     | project source="/", target=_id` +
	`     | extend relationship="scope_contains", plane="management", weight=real(0.0), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// Subscription/RG/Resource hierarchy from ARM data
const edgeAzureResourceHierarchy = `   (LatestResources` +
	`     | project _sub=tolower(strcat("/subscriptions/", SubscriptionId)),` +
	`       _rg=tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup)),` +
	`       _res=tolower(Id)` +
	`     | mv-expand _edge = pack_array(pack_array("/", _sub), pack_array(_sub, _rg), pack_array(_rg, _res))` +
	`     | extend source = tostring(_edge[0]), target = tostring(_edge[1])` +
	`     | distinct source, target` +
	`     | where not(source == "/" and target in (LatestManagementGroups | where ChildType == "/subscriptions" | project tolower(ChildId)))` +
	`     | extend relationship="scope_contains", plane="management", weight=real(0.0), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// System-assigned managed identity: ARM resource → ServicePrincipal
const edgeAzureSystemManagedIdentity = `   (LatestResources` +
	`     | where isnotempty(Properties.identity.principalId)` +
	`     | project source=tolower(Id), target=tostring(Properties.identity.principalId),` +
	`       relationship="uses_identity", plane="identity", weight=real(0.6),` +
	`       temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// User-assigned managed identity: ARM resource → ServicePrincipal (via UAI key)
const edgeAzureUserManagedIdentity = `   (LatestResources` +
	`     | where isnotempty(Properties.identity.userAssignedIdentities)` +
	`     | mv-expand _uaiKey = bag_keys(Properties.identity.userAssignedIdentities)` +
	`     | extend _pid = tostring(Properties.identity.userAssignedIdentities[tostring(_uaiKey)].principalId)` +
	`     | where isnotempty(_pid)` +
	`     | project source=tolower(Id), target=_pid,` +
	`       relationship="uses_identity", plane="identity", weight=real(0.6),` +
	`       temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

// Temporal authentication edges from ASIM normalised sign-in events
const edgeAzureASIMAuth = `   (ASimAuthenticationEventLogs` +
	`     | extend _srcId = case(EventSubType in ("Interactive","NonInteractive"), ActorUserId, "")` +
	`     | join kind=leftouter (_spLookup | project _actAppId=_appId, _actSpId=_spObjId) on $left.ActingAppId == $right._actAppId` +
	`     | extend _src = iff(isnotempty(_srcId), _srcId, _actSpId)` +
	`     | join kind=leftouter (_spLookup | project _tgtAppId=_appId, _tgtSpId=_spObjId) on $left.TargetAppId == $right._tgtAppId` +
	`     | where isnotempty(_src) and isnotempty(_tgtSpId) and _src != _tgtSpId` +
	`     | summarize _firstSeen=min(TimeGenerated), _lastSeen=max(TimeGenerated), _total=count(), _failures=countif(EventResult=="Failure") by source=_src, target=_tgtSpId` +
	`     | project source, target, relationship="authenticates_to", plane="identity",` +
	`       weight=iff(_failures > 0, real(0.7), real(0.4)),` +
	`       temporal=bag_pack("firstSeen", _firstSeen, "lastSeen", _lastSeen, "count", _total, "failures", _failures),` +
	`       attack_phase=iff(_failures > 0, "credential_access", ""),` +
	`       controls=dynamic([]), evidence=dynamic([]))`

// Sub-function calls
const edgeAzureNetworkEdges = `   (NetworkEdges())`
const edgeAzurePropertyRefEdges = `   (PropertyReferenceEdges())`

// azureEdgeFragments is the ordered list of all Azure edge union arms.
var azureEdgeFragments = []string{
	edgeAzureGroupMembership,
	edgeAzureRoleAssignment,
	edgeAzureDirectoryRole,
	edgeAzureAppOwnership,
	edgeAzureAppRoleAssignment,
	edgeAzureOAuth2Grant,
	edgeAzureCredential,
	edgeAzureMgmtGroupHierarchy,
	edgeAzureRootMgmtGroup,
	edgeAzureResourceHierarchy,
	edgeAzureSystemManagedIdentity,
	edgeAzureUserManagedIdentity,
	edgeAzureASIMAuth,
	edgeAzureNetworkEdges,
	edgeAzurePropertyRefEdges,
}

// ─── Node fragments (Azure) ─────────────────────────────────────────

const nodeAzureUsers = `   (LatestUsers | project id=Id, tier="T1", plane="identity", object_type="User", label=DisplayName, source_table="Users", properties=pack("upn", UserPrincipalName, "enabled", AccountEnabled, "userType", UserType, "department", Department))`
const nodeAzureGroups = `   (LatestGroups | project id=Id, tier="T1", plane="identity", object_type="Group", label=DisplayName, source_table="Groups", properties=pack("securityEnabled", SecurityEnabled, "groupTypes", GroupTypes, "membershipRule", MembershipRule))`
const nodeAzureServicePrincipals = `   (LatestServicePrincipals | project id=Id, tier="T1", plane="identity", object_type="ServicePrincipal", label=DisplayName, source_table="ServicePrincipals", properties=pack("appId", AppId, "type", ServicePrincipalType, "enabled", AccountEnabled))`
const nodeAzureApplications = `   (LatestApplications | project id=Id, tier="T1", plane="identity", object_type="Application", label=DisplayName, source_table="Applications", properties=pack("appId", AppId, "signInAudience", SignInAudience))`
const nodeAzureResources = `   (LatestResources | project id=tolower(Id), tier="T1", plane="management", object_type=ResourceType, label=Name, source_table="Resources", properties=pack("resourceGroup", ResourceGroup, "subscription", SubscriptionId, "location", Location))`
const nodeAzureResourceGroups = `   (LatestResourceGroups | project id=tolower(Id), tier="T1", plane="management", object_type="ResourceGroup", label=Name, source_table="ResourceGroups", properties=pack("subscription", SubscriptionId, "location", Location))`
const nodeAzureRoleDefinitions = `   (LatestRoleDefinitions | project id=Id, tier="T1", plane="identity", object_type="RoleDefinition", label=RoleName, source_table="RoleDefinitions", properties=pack("accessLevel", AccessLevel, "isBuiltIn", IsBuiltIn))`

const nodeAzureDirectoryRoles = `   (LatestDirectoryRoles | distinct RoleId, RoleDisplayName, RoleDescription, RoleTemplateId` +
	`     | project id=RoleId, tier="T1", plane="identity", object_type="DirectoryRole", label=RoleDisplayName, source_table="DirectoryRoles", properties=pack("description", RoleDescription, "templateId", RoleTemplateId))`

const nodeAzureCredentials = `   (LatestCredentials | project id=KeyId, tier="T1", plane="identity", object_type="Credential", label=DisplayName, source_table="Credentials", properties=pack("type", CredentialType, "expired", IsExpired, "daysToExpiry", DaysToExpiry))`
const nodeAzureConditionalAccess = `   (LatestConditionalAccessPolicies | project id=Id, tier="T1", plane="identity", object_type="ConditionalAccessPolicy", label=DisplayName, source_table="ConditionalAccessPolicies", properties=pack("state", State))`

const nodeAzureManagementGroups = `   (LatestManagementGroups | distinct Id, DisplayName, ParentId` +
	`     | project id=tolower(Id), tier="T1", plane="management", object_type="ManagementGroup", label=DisplayName, source_table="ManagementGroups", properties=pack("parentId", ParentId))`

const nodeAzureSubscriptions = `   (LatestManagementGroups | where ChildType == "/subscriptions" and isnotempty(ChildId)` +
	`     | distinct ChildId, ChildDisplayName` +
	`     | project id=tolower(ChildId), tier="T1", plane="management", object_type="Subscription", label=iff(isnotempty(ChildDisplayName), ChildDisplayName, ChildId), source_table="ManagementGroups", properties=dynamic({}))`

const nodeAzureSubnets = `   (LatestResources` +
	`     | where ResourceType == "Microsoft.Network/virtualNetworks"` +
	`     | mv-expand _sn = Properties.subnets` +
	`     | where isnotempty(_sn.id)` +
	`     | project id=tolower(tostring(_sn.id)), tier="T2", plane="network", object_type="Subnet", label=tostring(_sn.name), source_table="Resources",` +
	`       properties=pack("addressPrefix", tostring(_sn.properties.addressPrefix), "vnet", Name, "nsg", tostring(_sn.properties.networkSecurityGroup.id)))`

const nodeAzureExposedEndpoint = `   (LatestResources` +
	`     | where ResourceType == "Microsoft.Compute/virtualMachines"` +
	`     | mv-expand _nic = Properties.networkProfile.networkInterfaces` +
	`     | where isnotempty(_nic.id)` +
	`     | extend vmId=tolower(Id), vmName=Name, nicId=tolower(tostring(_nic.id))` +
	`     | join kind=inner (` +
	`       LatestResources` +
	`       | where ResourceType == "Microsoft.Network/networkInterfaces"` +
	`       | mv-expand _ip = Properties.ipConfigurations` +
	`       | where isnotempty(_ip.properties.publicIPAddress.id)` +
	`       | project nicId=tolower(Id), pipId=tolower(tostring(_ip.properties.publicIPAddress.id)),` +
	`         subnetId=tolower(tostring(_ip.properties.subnet.id)),` +
	`         nsgId=tolower(tostring(Properties.networkSecurityGroup.id))` +
	`     ) on nicId` +
	`     | join kind=leftouter (LatestResources | where ResourceType == "Microsoft.Network/publicIPAddresses" | project pipId=tolower(Id), pipName=Name, pipAddr=tostring(Properties.ipAddress)) on pipId` +
	`     | project id=strcat("synthetic:exposed:", vmId), tier="T2", plane="network", object_type="ExposedEndpoint",` +
	`       label=strcat(vmName, " → ", coalesce(pipAddr, pipName, "?")),` +
	`       source_table="Synthetic",` +
	`       properties=pack("vmId", vmId, "vmName", vmName, "nicId", nicId, "pipId", pipId, "pipName", coalesce(pipName, ""), "pipAddress", coalesce(pipAddr, ""), "subnetId", subnetId, "nsgId", nsgId))`

const nodeAzurePrivilegedIdentity = `   (UnifiedEdgesEnriched()` +
	`     | where relationship == "assigned_role" and weight >= 0.8` +
	`     | summarize AdminRoles=count(), Scopes=dcount(target),` +
	`       MaxWeight=max(weight),` +
	`       HasEnforcedMFA=max(iff(controls has '"effect":"mfa_required"' and controls has '"evaluation":"enforced"', 1, 0)),` +
	`       HasEnforcedDeny=max(iff(controls has '"effect":"deny"' and controls has '"evaluation":"enforced"', 1, 0))` +
	`       by source` +
	`     | join kind=inner (` +
	`       union` +
	`         (LatestUsers | project id=Id, name=DisplayName, principalType="User"),` +
	`         (LatestServicePrincipals | project id=Id, name=DisplayName, principalType="ServicePrincipal"),` +
	`         (LatestGroups | project id=Id, name=DisplayName, principalType="Group")` +
	`     ) on $left.source == $right.id` +
	`     | project id=strcat("synthetic:priv:", source), tier="T2", plane="identity", object_type="PrivilegedIdentity",` +
	`       label=strcat(name, " (", AdminRoles, " admin roles)"),` +
	`       source_table="Synthetic",` +
	`       properties=pack("principalId", source, "principalName", name, "principalType", principalType,` +
	`         "adminRoles", AdminRoles, "scopes", Scopes, "maxWeight", MaxWeight,` +
	`         "mfaEnforced", HasEnforcedMFA == 1, "denyEnforced", HasEnforcedDeny == 1))`

const nodeAzureServiceIdentity = `   (LatestServicePrincipals` +
	`     | extend spId=Id, spName=DisplayName, spType=ServicePrincipalType, spEnabled=AccountEnabled, _appId=AppId` +
	`     | join kind=leftouter (` +
	`       LatestApplications | project _appId=AppId, appObjId=Id, appName=DisplayName` +
	`     ) on _appId` +
	`     | join kind=leftouter (` +
	`       LatestCredentials` +
	`       | summarize spTotalCreds=count(), spExpiredCreds=countif(IsExpired), spActiveCreds=countif(not(IsExpired)) by _spParent=ParentObjectId` +
	`     ) on $left.spId == $right._spParent` +
	`     | join kind=leftouter (` +
	`       LatestCredentials` +
	`       | summarize appTotalCreds=count(), appExpiredCreds=countif(IsExpired), appActiveCreds=countif(not(IsExpired)) by _appParent=ParentObjectId` +
	`     ) on $left.appObjId == $right._appParent` +
	`     | extend _totalCreds = coalesce(spTotalCreds, 0) + coalesce(appTotalCreds, 0),` +
	`       _activeCreds = coalesce(spActiveCreds, 0) + coalesce(appActiveCreds, 0),` +
	`       _expiredCreds = coalesce(spExpiredCreds, 0) + coalesce(appExpiredCreds, 0)` +
	`     | project id=strcat("synthetic:svcid:", spId), tier="T2", plane="identity", object_type="ServiceIdentity",` +
	`       label=strcat(spName, iff(isnotempty(appName), strcat(" [", appName, "]"), ""), " (", _activeCreds, "/", _totalCreds, " creds)"),` +
	`       source_table="Synthetic",` +
	`       properties=pack("spId", spId, "spName", spName, "spType", spType, "spEnabled", spEnabled,` +
	`         "appId", _appId, "appObjId", coalesce(appObjId, ""), "appName", coalesce(appName, ""),` +
	`         "totalCreds", _totalCreds, "activeCreds", _activeCreds, "expiredCreds", _expiredCreds))`

const nodeAzureExternalIdentity = `   (LatestUsers` +
	`     | where UserType == "Guest"` +
	`     | extend _upn = UserPrincipalName` +
	`     | extend _extDomain = iff(_upn has "#EXT#", tostring(split(tostring(split(_upn, "#EXT#")[0]), "_", 1)[0]), "")` +
	`     | join kind=leftouter (` +
	`       UnifiedEdgesEnriched()` +
	`       | where relationship == "assigned_role" and not(relationship startswith "rev_")` +
	`       | summarize _roles=count(), _adminRoles=countif(weight >= 0.8), _maxWeight=max(weight) by source` +
	`     ) on $left.Id == $right.source` +
	`     | join kind=leftouter (` +
	`       UnifiedEdgesEnriched()` +
	`       | where relationship == "member_of" and not(relationship startswith "rev_")` +
	`       | summarize _groups=count() by source` +
	`     ) on $left.Id == $right.source` +
	`     | project id=strcat("synthetic:external:", Id), tier="T2", plane="identity", object_type="ExternalIdentity",` +
	`       label=strcat(DisplayName, " (", _extDomain, ")"),` +
	`       source_table="Synthetic",` +
	`       properties=pack("principalId", Id, "principalName", DisplayName, "email", Mail,` +
	`         "externalDomain", _extDomain, "enabled", AccountEnabled,` +
	`         "roles", coalesce(_roles, 0), "adminRoles", coalesce(_adminRoles, 0),` +
	`         "maxWeight", coalesce(_maxWeight, real(0.0)),` +
	`         "groups", coalesce(_groups, 0)))`

// azureNodeFragments is the ordered list of all Azure node union arms.
var azureNodeFragments = []string{
	nodeAzureUsers,
	nodeAzureGroups,
	nodeAzureServicePrincipals,
	nodeAzureApplications,
	nodeAzureResources,
	nodeAzureResourceGroups,
	nodeAzureRoleDefinitions,
	nodeAzureDirectoryRoles,
	nodeAzureCredentials,
	nodeAzureConditionalAccess,
	nodeAzureManagementGroups,
	nodeAzureSubscriptions,
	nodeAzureSubnets,
	nodeAzureExposedEndpoint,
	nodeAzurePrivilegedIdentity,
	nodeAzureServiceIdentity,
	nodeAzureExternalIdentity,
}

// ─── Assembly functions ──────────────────────────────────────────────

// buildUnifiedEdgesKQL assembles the UnifiedEdges() stored function from
// the Azure edge fragments plus any additional plugin-contributed fragments.
func buildUnifiedEdgesKQL(extraFragments ...string) string {
	allFrags := make([]string, 0, len(azureEdgeFragments)+len(extraFragments))
	allFrags = append(allFrags, azureEdgeFragments...)
	allFrags = append(allFrags, extraFragments...)

	return `.create-or-alter function UnifiedEdges() {` +
		edgePreambleAzure +
		` union` +
		"\n" + joinFragments(allFrags) +
		` }`
}

// buildUnifiedNodesKQL assembles the UnifiedNodes() stored function from
// the Azure node fragments plus any additional plugin-contributed fragments.
func buildUnifiedNodesKQL(extraFragments ...string) string {
	allFrags := make([]string, 0, len(azureNodeFragments)+len(extraFragments))
	allFrags = append(allFrags, azureNodeFragments...)
	allFrags = append(allFrags, extraFragments...)

	return `.create-or-alter function UnifiedNodes() {` +
		` union` +
		"\n" + joinFragments(allFrags) +
		` }`
}

// joinFragments joins union arms with commas.
func joinFragments(frags []string) string {
	result := ""
	for i, f := range frags {
		result += f
		if i < len(frags)-1 {
			result += ","
		}
	}
	return result
}
