package harvester

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"kustainer-ui/internal/kusto"
	"kustainer-ui/internal/models"
)

// Ingester handles creating tables and ingesting harvested data into local Kusto.
type Ingester struct {
	client *kusto.Client
}

// NewIngester creates an ingester targeting the local Kusto container.
func NewIngester(client *kusto.Client) *Ingester {
	return &Ingester{client: client}
}

// ExecuteCommand runs an arbitrary management command against the given database.
// Used by schema execution for .create-merge, .create-or-alter function, .alter policy, etc.
func (ing *Ingester) ExecuteCommand(dbName, command string) (*models.QueryResponse, error) {
	return ing.client.ExecuteManagement(dbName, command)
}

// EnsureDatabase creates the harvest database if it doesn't exist.
func (ing *Ingester) EnsureDatabase(dbName string) error {
	// Check if database already exists
	dbs, err := ing.client.ListDatabases()
	if err == nil {
		for _, db := range dbs {
			if db.Name == dbName {
				log.Printf("[Harvester] Database '%s' already exists", dbName)
				return nil
			}
		}
	}

	// Database doesn't exist — create it
	err = ing.client.CreateDatabase(dbName, true)
	if err != nil {
		errStr := err.Error()
		if strings.Contains(errStr, "already exists") ||
			strings.Contains(errStr, "AlreadyExists") ||
			strings.Contains(errStr, "BadRequest") {
			log.Printf("[Harvester] Database '%s' already exists (from error), continuing", dbName)
			return nil
		}
		return fmt.Errorf("create database %s: %w", dbName, err)
	}
	log.Printf("[Harvester] Database '%s' created", dbName)
	return nil
}

// EnsureTables creates all harvest tables if they don't exist.
// Uses .create-merge table syntax with PascalCase column naming per Microsoft conventions.
func (ing *Ingester) EnsureTables(dbName string, plugins *PluginStore) error {
	commands := []struct {
		Name string
		Cmd  string
	}{
		{
			Name: TableResources,
			Cmd:  ".create-merge table Resources(Id:string, Name:string, ResourceType:string, Location:string, ResourceGroup:string, SubscriptionId:string, Kind:string, Tags:dynamic, Sku:dynamic, Properties:dynamic, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableResourceGroups,
			Cmd:  ".create-merge table ResourceGroups(Id:string, Name:string, Location:string, SubscriptionId:string, Tags:dynamic, ProvisioningState:string, ManagedBy:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableRoleAssignments,
			Cmd:  ".create-merge table RoleAssignments(Id:string, Name:string, AssignmentType:string, PrincipalId:string, PrincipalType:string, RoleDefinitionId:string, Scope:string, Description:string, SubscriptionId:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableHarvestLog,
			Cmd:  ".create-merge table HarvestLog(RunId:string, ConfigId:string, Status:string, StartedAt:datetime, CompletedAt:datetime, TotalRecords:int, Resources:int, ResourceGroups:int, RoleAssignments:int, RoleDefinitions:int, Credentials:int, Users:int, Groups:int, GroupMembers:int, ServicePrincipals:int, Applications:int, AppRoleAssignments:int, DirectoryRoles:int, OAuth2Grants:int, ConditionalAccess:int, AppOwners:int, ManagementGroups:int, DurationSeconds:real, Errors:int, ErrorMessage:string)",
		},
		{
			Name: TableUsers,
			Cmd:  ".create-merge table Users(Id:string, DisplayName:string, UserPrincipalName:string, Mail:string, AccountEnabled:bool, UserType:string, JobTitle:string, Department:string, CompanyName:string, OfficeLocation:string, City:string, State:string, Country:string, UsageLocation:string, CreatedDateTime:string, OnPremisesSyncEnabled:bool, OnPremisesSamAccountName:string, OnPremisesDomainName:string, AssignedLicenses:dynamic, AssignedPlans:dynamic, Properties:dynamic, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableGroups,
			Cmd:  ".create-merge table Groups(Id:string, DisplayName:string, Description:string, Mail:string, MailEnabled:bool, SecurityEnabled:bool, GroupTypes:dynamic, Visibility:string, MembershipRule:string, MembershipRuleProcessingState:string, CreatedDateTime:string, OnPremisesSyncEnabled:bool, OnPremisesSamAccountName:string, OnPremisesDomainName:string, AssignedLicenses:dynamic, Properties:dynamic, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableGroupMembers,
			Cmd:  ".create-merge table GroupMembers(GroupId:string, MemberId:string, MemberDisplayName:string, MemberUserPrincipalName:string, MemberType:string, OdataType:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableServicePrincipals,
			Cmd:  ".create-merge table ServicePrincipals(Id:string, AppId:string, DisplayName:string, ServicePrincipalType:string, AccountEnabled:bool, AppDisplayName:string, SignInAudience:string, AppOwnerOrganizationId:string, ServicePrincipalNames:dynamic, Tags:dynamic, Notes:string, KeyCredentials:dynamic, PasswordCredentials:dynamic, AppRoles:dynamic, AppRoleAssignmentRequired:bool, CreatedDateTime:string, Properties:dynamic, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableApplications,
			Cmd:  ".create-merge table Applications(Id:string, AppId:string, DisplayName:string, Description:string, SignInAudience:string, CreatedDateTime:string, PublisherDomain:string, KeyCredentials:dynamic, PasswordCredentials:dynamic, RequiredResourceAccess:dynamic, Web:dynamic, Spa:dynamic, Api:dynamic, AppRoles:dynamic, IdentifierUris:dynamic, Tags:dynamic, Notes:string, Properties:dynamic, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableAppRoleAssignments,
			Cmd:  ".create-merge table AppRoleAssignments(Id:string, PrincipalId:string, PrincipalDisplayName:string, PrincipalType:string, ResourceId:string, ResourceDisplayName:string, AppRoleId:string, CreatedDateTime:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableDirectoryRoles,
			Cmd:  ".create-merge table DirectoryRoles(RoleId:string, RoleDisplayName:string, RoleDescription:string, RoleTemplateId:string, MemberId:string, MemberDisplayName:string, MemberUserPrincipalName:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableOAuth2Grants,
			Cmd:  ".create-merge table OAuth2Grants(Id:string, ClientId:string, ConsentType:string, PrincipalId:string, ResourceId:string, Scope:string, ExpiryTime:string, StartTime:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableConditionalAccess,
			Cmd:  ".create-merge table ConditionalAccessPolicies(Id:string, DisplayName:string, State:string, CreatedDateTime:string, ModifiedDateTime:string, ConditionUsers:dynamic, ConditionApplications:dynamic, ConditionLocations:dynamic, ConditionPlatforms:dynamic, ConditionRisk:dynamic, GrantControls:dynamic, SessionControls:dynamic, Properties:dynamic, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableAppOwners,
			Cmd:  ".create-merge table AppOwners(ObjectType:string, ObjectId:string, ObjectDisplayName:string, OwnerId:string, OwnerDisplayName:string, OwnerUserPrincipalName:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableRoleDefinitions,
			Cmd:  ".create-merge table RoleDefinitions(Id:string, Name:string, RoleName:string, Description:string, RoleType:string, AccessLevel:string, Actions:dynamic, NotActions:dynamic, DataActions:dynamic, NotDataActions:dynamic, AssignableScopes:dynamic, IsBuiltIn:bool, SubscriptionId:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableCredentials,
			Cmd:  ".create-merge table Credentials(KeyId:string, ParentObjectId:string, ParentObjectType:string, ParentDisplayName:string, CredentialType:string, DisplayName:string, Usage:string, KeyType:string, StartDateTime:string, EndDateTime:string, IsExpired:bool, DaysToExpiry:int, KeyAge:int, Thumbprint:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
		{
			Name: TableManagementGroups,
			Cmd:  ".create-merge table ManagementGroups(Id:string, Name:string, DisplayName:string, ParentId:string, ParentDisplayName:string, ChildType:string, ChildId:string, ChildDisplayName:string, HarvestTimestamp:datetime, HarvestRunId:string)",
		},
	}

	for _, tbl := range commands {
		_, err := ing.client.ExecuteManagement(dbName, tbl.Cmd)
		if err != nil {
			return fmt.Errorf("create table %s: %w", tbl.Name, err)
		}
	}

	log.Printf("[Harvester] All tables ensured in '%s'", dbName)

	// ── Materialized Views (dedup layer) ─────────────────────────────────
	// These provide always-fresh deduplication without arg_max in every query.
	// .create-or-alter is not available for materialized views, so we use
	// .create ifnotexists to avoid errors on subsequent startups.
	matViews := []struct {
		Name, Cmd string
	}{
		{"LatestUsers", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestUsers on table Users { Users | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestGroups", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestGroups on table Groups { Groups | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestGroupMembers", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestGroupMembers on table GroupMembers { GroupMembers | summarize arg_max(HarvestTimestamp, *) by GroupId, MemberId }`},
		{"LatestRoleAssignments", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestRoleAssignments on table RoleAssignments { RoleAssignments | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestRoleDefinitions", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestRoleDefinitions on table RoleDefinitions { RoleDefinitions | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestResources", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestResources on table Resources { Resources | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestDirectoryRoles", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestDirectoryRoles on table DirectoryRoles { DirectoryRoles | summarize arg_max(HarvestTimestamp, *) by RoleId, MemberId }`},
		{"LatestServicePrincipals", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestServicePrincipals on table ServicePrincipals { ServicePrincipals | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestOAuth2Grants", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestOAuth2Grants on table OAuth2Grants { OAuth2Grants | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestAppOwners", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestAppOwners on table AppOwners { AppOwners | summarize arg_max(HarvestTimestamp, *) by ObjectId, OwnerId }`},
		{"LatestAppRoleAssignments", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestAppRoleAssignments on table AppRoleAssignments { AppRoleAssignments | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestApplications", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestApplications on table Applications { Applications | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestCredentials", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestCredentials on table Credentials { Credentials | summarize arg_max(HarvestTimestamp, *) by KeyId }`},
		{"LatestResourceGroups", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestResourceGroups on table ResourceGroups { ResourceGroups | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestConditionalAccessPolicies", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestConditionalAccessPolicies on table ConditionalAccessPolicies { ConditionalAccessPolicies | summarize arg_max(HarvestTimestamp, *) by Id }`},
		{"LatestManagementGroups", `.create ifnotexists materialized-view with (autoUpdateSchema=true) LatestManagementGroups on table ManagementGroups { ManagementGroups | summarize arg_max(HarvestTimestamp, *) by Id, ChildId }`},
	}

	for _, mv := range matViews {
		_, err := ing.client.ExecuteManagement(dbName, mv.Cmd)
		if err != nil {
			// Non-fatal: materialized views may not be supported in all environments
			log.Printf("[Harvester] Warning: materialized view %s: %v", mv.Name, err)
		}
	}
	log.Printf("[Harvester] Materialized views ensured in '%s'", dbName)

	// ── Required ASIM Schemas ────────────────────────────────────────────
	// Deploy ASIM schemas that stored functions depend on (e.g. UnifiedEdges
	// references ASimAuthenticationEventLogs). Three layers must exist in order:
	//
	//   1. Source log tables   — where raw sign-in data lands (SigninLogs, etc.)
	//   2. Target ASIM tables  — the normalised convergence tables
	//   3. Feeder transforms   — functions + update policies that push from 1→2
	//
	// Without the source tables, .alter-merge policy update silently fails
	// because the Source table referenced in the policy doesn't exist yet.
	requiredASIMSchemas := []string{
		// 1. Source log tables (must exist before feeder update policies can bind)
		"SigninLogs",
		"AADNonInteractiveUserSignInLogs",
		"AADServicePrincipalSignInLogs",
		"AADManagedIdentitySignInLogs",
		// AzureActivity is created by the harvest tables block above
		// 2. Target convergence tables (must exist before feeders or stored functions)
		"ASimAuthenticationEventLogs",
		"ASimAuditEventLogs",
		// 3. Feeder transforms (functions + update policies: source → target)
		"ASimAuthFromSigninLogs",
		"ASimAuthFromAADNonInteractive",
		"ASimAuthFromAADServicePrincipal",
		"ASimAuthFromAADManagedIdentity",
		"ASimAuditFromAzureActivity",
	}

	for _, schemaName := range requiredASIMSchemas {
		content, ok := GetBuiltinSchema(schemaName)
		if !ok {
			log.Printf("[Harvester] Warning: required ASIM schema %s not found in embedded schemas", schemaName)
			continue
		}
		result := DeploySchema(ing, dbName, content)
		if result.Error != "" {
			log.Printf("[Harvester] Warning: ASIM schema %s deployment failed: %s", schemaName, result.Error)
		} else {
			log.Printf("[Harvester] ASIM schema %s: %d/%d commands succeeded", schemaName, result.Succeeded, result.Total)
		}
	}
	log.Printf("[Harvester] Required ASIM schemas ensured in '%s'", dbName)

	// ── Plugin Schemas ───────────────────────────────────────────────────
	// Deploy schemas from installed plugins. These define platform-specific
	// tables (e.g. AWSIAMUsers, GCPIAMRoles) before stored functions run.
	if plugins != nil {
		for _, schema := range plugins.AllSchemas() {
			result := DeploySchema(ing, dbName, schema)
			if result.Error != "" {
				log.Printf("[Plugin] Schema deployment warning: %s", result.Error)
			} else if result.Total > 0 {
				log.Printf("[Plugin] Schema deployed: %d/%d commands succeeded", result.Succeeded, result.Total)
			}
		}
		log.Printf("[Harvester] Plugin schemas deployed in '%s'", dbName)
	}

	// Collect plugin fragments for function assembly
	var pluginNodeFrags, pluginEdgeFrags []string
	if plugins != nil {
		pluginNodeFrags = plugins.AllNodeFragments()
		pluginEdgeFrags = plugins.AllEdgeFragments()
	}

	// ── Stored Functions ─────────────────────────────────────────────────
	storedFunctions := []struct {
		Name, Cmd string
	}{
		{
			"EffectiveAccess",
			`.create-or-alter function EffectiveAccess(targetPrincipalId: string) {` +
				` let groupIds = LatestGroupMembers` +
				`   | where MemberId == targetPrincipalId` +
				`   | distinct GroupId;` +
				` LatestRoleAssignments` +
				`   | where PrincipalId == targetPrincipalId or PrincipalId in (groupIds)` +
				`   | extend _roleDefId = tolower(RoleDefinitionId)` +
				`   | join kind=inner (` +
				`     LatestRoleDefinitions` +
				`     | project _roleDefId=tolower(Id), RoleName, AccessLevel` +
				`   ) on _roleDefId` +
				`   | project PrincipalId, Scope, RoleName, AccessLevel,` +
				`     InheritedFrom = iff(PrincipalId != targetPrincipalId, PrincipalId, "direct")` +
				` }`,
		},
		{
			"EffectiveAccessResources",
			`.create-or-alter function EffectiveAccessResources(targetPrincipalId: string) {` +
				` EffectiveAccess(targetPrincipalId)` +
				`   | mv-apply Scope to typeof(string) on (` +
				`     extend ScopeLower = tolower(Scope)` +
				`   )` +
				`   | extend ScopeLower = tolower(Scope)` +
				`   | join kind=inner (` +
				`     LatestResources` +
				`     | extend ResourceScope = tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup))` +
				`     | extend SubScope = tolower(strcat("/subscriptions/", SubscriptionId))` +
				`   ) on ` +
				`     $left.ScopeLower == $right.ResourceScope` +
				`     or $left.ScopeLower == $right.SubScope` +
				`     or Scope == "/"` +
				`   | project PrincipalId, RoleName, AccessLevel, InheritedFrom, Scope,` +
				`     ResourceId=Id, ResourceName=Name, ResourceType, ResourceGroup, SubscriptionId` +
				` }`,
		},
		// ── Unified Graph Functions (GRAPH_EDGE_ARCHITECTURE.md) ──────────
		// These map existing edge/node tables to the canonical vocabulary
		// defined in docs/GRAPH_EDGE_ARCHITECTURE.md without changing any
		// existing tables. They provide the unified view for graph-match queries.
		// Assembled from named fragments in fragments.go for plugin composability.
		// See docs/engineering/PLUGIN_ARCHITECTURE.md for the modularisation design.
		{
			"UnifiedEdges",
			buildUnifiedEdgesKQL(pluginEdgeFrags...),
		},
		{
			"UnifiedNodes",
			buildUnifiedNodesKQL(pluginNodeFrags...),
		},
		{
			"CAControlsSummary",
			`.create-or-alter function CAControlsSummary() {` +
				` let groupExpand = LatestGroupMembers | project GroupId, MemberId;` +
				` LatestConditionalAccessPolicies` +
				` | where State != "disabled"` +
				` | extend` +
				`   evaluation = case(State == "enabled", "enforced", State == "enabledForReportingButNotEnforced", "report_only", "unknown"),` +
				`   includeUsers = ConditionUsers.includeUsers,` +
				`   excludeUsers = ConditionUsers.excludeUsers,` +
				`   includeGroups = ConditionUsers.includeGroups,` +
				`   excludeGroups = ConditionUsers.excludeGroups,` +
				`   includeApps = ConditionApplications.includeApplications,` +
				`   excludeApps = ConditionApplications.excludeApplications,` +
				`   grantControls = GrantControls.builtInControls` +
				` | extend userScope = case(` +
				`     array_length(includeUsers) == 1 and tostring(includeUsers[0]) == "All", "all",` +
				`     array_length(includeUsers) == 1 and tostring(includeUsers[0]) == "None", "none",` +
				`     array_length(includeUsers) == 1 and tostring(includeUsers[0]) == "GuestsOrExternalUsers", "guests",` +
				`     "specific")` +
				` | extend appScope = case(` +
				`     array_length(includeApps) == 1 and tostring(includeApps[0]) == "All", "all",` +
				`     array_length(includeApps) == 1 and tostring(includeApps[0]) == "None", "none",` +
				`     "specific")` +
				` | where userScope != "none" and appScope != "none"` +
				` | mv-expand grant = grantControls to typeof(string)` +
				` | extend effect = case(` +
				`     grant == "mfa", "mfa_required",` +
				`     grant == "compliantDevice", "device_compliance_required",` +
				`     grant == "domainJoinedDevice", "device_compliance_required",` +
				`     grant == "approvedApplication", "app_protection_required",` +
				`     grant == "block", "deny",` +
				`     grant == "passwordChange", "mfa_required",` +
				`     strcat("other:", grant))` +
				` | project` +
				`   policyId = Id,` +
				`   policyName = DisplayName,` +
				`   evaluation,` +
				`   effect,` +
				`   userScope,` +
				`   appScope,` +
				`   includeUsers = iff(userScope == "specific", includeUsers, dynamic([])),` +
				`   excludeUsers,` +
				`   includeGroups,` +
				`   excludeGroups,` +
				`   includeApps = iff(appScope == "specific", includeApps, dynamic([])),` +
				`   excludeApps` +
				` }`,
		},
		{
			"UnifiedEdgesEnriched",
			`.create-or-alter function UnifiedEdgesEnriched() {` +
				// Step 1: Build per-principal CA control arrays
				// "all users" policies → apply to every identity principal
				` let caGlobal = CAControlsSummary()` +
				`   | where userScope == "all" and appScope == "all"` +
				`   | summarize controls=make_list(pack("type", "conditional_access", "id", policyId, "name", policyName, "effect", effect, "evaluation", evaluation));` +
				// "all users, specific apps" policies → keyed by app
				` let caGlobalApps = CAControlsSummary()` +
				`   | where userScope == "all" and appScope == "specific"` +
				`   | mv-expand appID = includeApps to typeof(string)` +
				`   | summarize controls=make_list(pack("type", "conditional_access", "id", policyId, "name", policyName, "effect", effect, "evaluation", evaluation)) by appID;` +
				// "specific users" policies → keyed by user
				` let caSpecificUsers = CAControlsSummary()` +
				`   | where userScope == "specific"` +
				`   | mv-expand userId = includeUsers to typeof(string)` +
				`   | summarize controls=make_list(pack("type", "conditional_access", "id", policyId, "name", policyName, "effect", effect, "evaluation", evaluation)) by userId;` +
				// "specific users via groups" → expand group membership
				` let caGroups = CAControlsSummary()` +
				`   | where array_length(includeGroups) > 0` +
				`   | mv-expand groupId = includeGroups to typeof(string)` +
				`   | join kind=inner (LatestGroupMembers | project GroupId, MemberId) on $left.groupId == $right.GroupId` +
				`   | summarize controls=make_list(pack("type", "conditional_access", "id", policyId, "name", policyName, "effect", effect, "evaluation", evaluation)) by userId=MemberId;` +
				// Step 2: Merge all per-principal controls
				` let caByPrincipal = union` +
				`   (caSpecificUsers),` +
				`   (caGroups)` +
				`   | summarize controls=make_list(controls) by userId` +
				`   | extend controls=array_sort_asc(controls);` +
				// Step 3: Enrich identity edges with resolved controls
				` let _fwd = UnifiedEdges()` +
				` | extend _globalControls = iff(plane == "identity", toscalar(caGlobal), dynamic([]))` +
				` | join kind=leftouter (caByPrincipal) on $left.source == $right.userId` +
				` | extend _principalControls = coalesce(controls1, dynamic([]))` +
				` | extend controls = array_concat(_globalControls, _principalControls)` +
				` | project-away _globalControls, _principalControls, userId, controls1` +
				` | extend _cs = tostring(controls)` +
				` | extend weight = case(` +
				`     _cs contains_cs '"effect":"deny","evaluation":"enforced"', real(0.0),` +
				`     _cs contains_cs '"effect":"mfa_required","evaluation":"enforced"', weight * real(0.5),` +
				`     _cs contains_cs '"effect":"deny","evaluation":"report_only"', weight * real(0.9),` +
				`     _cs contains_cs '"effect":"mfa_required","evaluation":"report_only"', weight * real(0.95),` +
				`     weight)` +
				` | project-away _cs;` +
				// Step 4: Union forward edges with reverse edges for bidirectional traversal.
				// Reverse edges enable "who can reach this resource?" queries — outbound
				// graph-match from any entity naturally follows rev_ edges back to identities.
				` union _fwd, (_fwd | project source=target, target=source, relationship=strcat("rev_", relationship), plane, weight, temporal, attack_phase, controls, evidence)` +
				` }`,
		},
		// ── Network Plane Edges ──────────────────────────────────────
		// Derived from ARM resource Properties — no additional harvesting needed.
		{
			"NetworkEdges",
			`.create-or-alter function NetworkEdges() {` +
				// Pre-compute NSG inbound rules per NIC
				` let nsgRulesPerNic = LatestResources` +
				`   | where ResourceType == "Microsoft.Network/networkInterfaces"` +
				`   | where isnotempty(Properties.networkSecurityGroup.id)` +
				`   | extend nicId=tolower(Id), nsgId=tolower(tostring(Properties.networkSecurityGroup.id))` +
				`   | join kind=inner (` +
				`     LatestResources` +
				`     | where ResourceType == "Microsoft.Network/networkSecurityGroups"` +
				`     | mv-expand _rule = Properties.securityRules` +
				`     | where tostring(_rule.properties.direction) == "Inbound" and tostring(_rule.properties.access) == "Allow"` +
				`     | extend nsgId=tolower(Id)` +
				`     | extend openToInternet = tostring(_rule.properties.sourceAddressPrefix) in ("*", "Internet", "0.0.0.0/0")` +
				`     | project nsgId, rule=pack("type", "nsg_rule", "id", tostring(_rule.name), "name", strcat(tostring(_rule.name), " (", tostring(_rule.properties.destinationPortRange), "/", tostring(_rule.properties.protocol), " from ", tostring(_rule.properties.sourceAddressPrefix), ")"), "effect", iff(openToInternet, "internet_exposed", "restricted"), "evaluation", "enforced")` +
				`   ) on nsgId` +
				`   | summarize controls=make_list(rule), hasInternet=max(iff(tostring(rule.effect) == "internet_exposed", 1, 0)) by nicId, nsgId;` +
				// Pre-compute NICs without NSGs
				` let unprotectedNics = LatestResources` +
				`   | where ResourceType == "Microsoft.Network/networkInterfaces"` +
				`   | where isempty(Properties.networkSecurityGroup.id)` +
				`   | project nicId=tolower(Id);` +
				` union` +
				// VM → attached_to → NIC (compute plane)
				`   (LatestResources` +
				`     | where ResourceType == "Microsoft.Compute/virtualMachines"` +
				`     | mv-expand _nic = Properties.networkProfile.networkInterfaces` +
				`     | where isnotempty(_nic.id)` +
				`     | project source=tolower(Id), target=tolower(tostring(_nic.id)), relationship="attached_to", plane="compute", weight=real(0.5), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([])),` +
				// NIC → routes_to → Subnet (network plane)
				`   (LatestResources` +
				`     | where ResourceType == "Microsoft.Network/networkInterfaces"` +
				`     | mv-expand _ip = Properties.ipConfigurations` +
				`     | where isnotempty(_ip.properties.subnet.id)` +
				`     | project source=tolower(Id), target=tolower(tostring(_ip.properties.subnet.id)), relationship="routes_to", plane="network", weight=real(0.3), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([])),` +
				// NIC → exposes → PublicIP WITH NSG controls resolved
				`   (LatestResources` +
				`     | where ResourceType == "Microsoft.Network/networkInterfaces"` +
				`     | mv-expand _ip = Properties.ipConfigurations` +
				`     | where isnotempty(_ip.properties.publicIPAddress.id)` +
				`     | extend nicId=tolower(Id)` +
				`     | join kind=leftouter nsgRulesPerNic on nicId` +
				`     | extend _controls = coalesce(controls, dynamic([]))` +
				`     | extend weight = case(` +
				`         array_length(_controls) == 0, real(1.0),` + // No NSG = fully exposed
				`         hasInternet == 1, real(0.9),` + // NSG but internet-facing rule
				`         real(0.2))` + // NSG with restricted rules only
				`     | project source=nicId, target=tolower(tostring(_ip.properties.publicIPAddress.id)), relationship="exposes", plane="network", weight, temporal=dynamic(null), attack_phase="initial_access", controls=_controls, evidence=dynamic([])),` +
				// NSG → filters → NIC (network plane, control edge)
				`   (LatestResources` +
				`     | where ResourceType == "Microsoft.Network/networkInterfaces"` +
				`     | where isnotempty(Properties.networkSecurityGroup.id)` +
				`     | project source=tolower(tostring(Properties.networkSecurityGroup.id)), target=tolower(Id), relationship="filters", plane="network", weight=real(0.0), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([])),` +
				// Subnet → routes_to → VNet (network plane, hierarchy)
				`   (LatestResources` +
				`     | where ResourceType == "Microsoft.Network/virtualNetworks"` +
				`     | mv-expand _sn = Properties.subnets` +
				`     | where isnotempty(_sn.id)` +
				`     | project source=tolower(tostring(_sn.id)), target=tolower(Id), relationship="routes_to", plane="network", weight=real(0.0), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([])),` +
				// Subnet → filtered_by → NSG (if subnet-level NSG)
				`   (LatestResources` +
				`     | where ResourceType == "Microsoft.Network/virtualNetworks"` +
				`     | mv-expand _sn = Properties.subnets` +
				`     | where isnotempty(_sn.properties.networkSecurityGroup.id)` +
				`     | project source=tolower(tostring(_sn.properties.networkSecurityGroup.id)), target=tolower(tostring(_sn.id)), relationship="filters", plane="network", weight=real(0.0), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([])),` +
				// VM → attached_to → Disk (OS disk from storageProfile)
				`   (LatestResources` +
				`     | where ResourceType =~ "Microsoft.Compute/virtualMachines"` +
				`     | extend _osDiskId = tolower(tostring(Properties.storageProfile.osDisk.managedDisk.id))` +
				`     | where isnotempty(_osDiskId)` +
				`     | project source=tolower(Id), target=_osDiskId, relationship="attached_to", plane="compute", weight=real(0.5), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([])),` +
				// VM → attached_to → Disk (data disks from storageProfile)
				`   (LatestResources` +
				`     | where ResourceType =~ "Microsoft.Compute/virtualMachines"` +
				`     | where array_length(Properties.storageProfile.dataDisks) > 0` +
				`     | mv-expand _dd = Properties.storageProfile.dataDisks` +
				`     | extend _ddId = tolower(tostring(_dd.managedDisk.id))` +
				`     | where isnotempty(_ddId)` +
				`     | project source=tolower(Id), target=_ddId, relationship="attached_to", plane="compute", weight=real(0.5), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([])),` +
				// VM → attached_to → Extension (parent-child by resource ID)
				`   (LatestResources` +
				`     | where ResourceType =~ "Microsoft.Compute/virtualMachines/extensions"` +
				`     | extend _vmId = tolower(tostring(split(Id, "/extensions/")[0]))` +
				`     | where isnotempty(_vmId)` +
				`     | project source=_vmId, target=tolower(Id), relationship="attached_to", plane="compute", weight=real(0.3), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))` +
				` }`,
		},
		// ── Property Reference Edges ─────────────────────────────────
		// Generic edge miner: extracts ARM resource ID cross-references
		// from Properties fields. Discovers data-plane associations for
		// ALL resource types without per-type code.
		{
			"PropertyReferenceEdges",
			`.create-or-alter function PropertyReferenceEdges() {` +
				` let _nodes = union` +
				`   (LatestResources | project _nid=tolower(Id)),` +
				`   (LatestResourceGroups | project _nid=tolower(Id)),` +
				`   (LatestResources | where ResourceType == "Microsoft.Network/virtualNetworks"` +
				`     | mv-expand _sn = Properties.subnets | where isnotempty(_sn.id)` +
				`     | project _nid=tolower(tostring(_sn.id)))` +
				`   | distinct _nid;` +
				` let _netEdges = NetworkEdges() | distinct source, target;` +
				` LatestResources` +
				` | where tostring(Properties) has "/subscriptions/"` +
				` | extend _src = tolower(Id)` +
				` | extend _refs = extract_all(@'"(/subscriptions/[^"]+)"', tostring(Properties))` +
				` | mv-expand _ref = _refs to typeof(string)` +
				` | extend _ref = tolower(_ref)` +
				` | where _ref != _src and not(_ref startswith _src)` +
				` | where _ref in (_nodes)` +
				` | distinct source=_src, target=_ref` +
				` | join kind=leftanti _netEdges on source, target` +
				` | join kind=leftanti _netEdges on $left.target == $right.source, $left.source == $right.target` +
				` | project source, target,` +
				`   relationship="references",` +
				`   plane="data",` +
				`   weight=real(0.3),` +
				`   temporal=dynamic(null),` +
				`   attack_phase="",` +
				`   controls=dynamic([]),` +
				`   evidence=dynamic([])` +
				` }`,
		},
		// ── RBAC Access Edges (pre-joined for FIND/THAT picker) ─────
		// Expands assigned_role through the scope hierarchy to produce
		// direct principal→resource "has_access_to" edges. Resolves group
		// membership (2 levels) so individual users and service principals
		// appear even when roles are assigned to groups.
		// This is a standalone function — NOT part of UnifiedEdges — to
		// avoid edge explosion in the graph engine (one subscription-level
		// Owner would fan out to every resource).
		{
			"RbacAccessEdges",
			`.create-or-alter function RbacAccessEdges() {` +
				// Step 1: Role assignments with access metadata
				` let _roles = LatestRoleAssignments` +
				`   | extend _roleDefId = tolower(RoleDefinitionId)` +
				`   | join kind=inner (LatestRoleDefinitions | project _roleDefId=tolower(Id), RoleName, AccessLevel) on _roleDefId` +
				`   | project _principal=PrincipalId, _scope=tolower(Scope), RoleName, AccessLevel,` +
				`     _weight=case(AccessLevel=="Admin", real(1.0), AccessLevel=="Write", real(0.8),` +
				`       AccessLevel=="Data", real(0.7), AccessLevel=="Read", real(0.3), real(0.1));` +
				// Step 2: Group membership expansion (2 levels for nested groups)
				` let _m = LatestGroupMembers | project child=MemberId, parent=GroupId;` +
				` let _members = union _m, (_m | join kind=inner _m on $left.child == $right.parent` +
				`   | project child=child1, parent) | distinct child, parent;` +
				// Step 3: Expand role principals through group membership
				` let _expanded = union` +
				`   (_roles | project _ep=_principal, _scope, RoleName, AccessLevel, _weight),` +
				`   (_roles | join kind=inner _members on $left._principal == $right.parent` +
				`     | project _ep=child, _scope, RoleName, AccessLevel, _weight);` +
				// Step 4: Resource scope hierarchy (resource → RG → subscription → root)
				` let _resources = LatestResources` +
				`   | project _resId=tolower(Id),` +
				`     _sub=tolower(strcat("/subscriptions/", SubscriptionId)),` +
				`     _rg=tolower(strcat("/subscriptions/", SubscriptionId, "/resourcegroups/", ResourceGroup))` +
				`   | extend _scopes = pack_array(_resId, _rg, _sub, "/")` +
				`   | mv-expand _scope = _scopes to typeof(string);` +
				// Step 5: Join expanded principals to resources through scope matching
				` _resources` +
				` | join kind=inner _expanded on _scope` +
				` | project source=_ep, target=_resId,` +
				`   relationship="has_access_to", plane="identity", weight=_weight,` +
				`   temporal=dynamic(null), attack_phase="privilege_escalation",` +
				`   controls=dynamic([]),` +
				`   evidence=bag_pack("roleName", RoleName, "accessLevel", AccessLevel)` +
				// NOTE: The Kusto emulator does not support distinct on dynamic columns
				// in stored function definitions. Dedup not needed here because the
				// project already produces a deterministic column set from the joins.
				` }`,
		},
		// ── Security Insight Queries ──────────────────────────────────
		// Pre-built analytical queries that answer common security questions
		// using the unified graph model. Called directly from the UI.
		{
			"InsightUncontrolledAdmins",
			`.create-or-alter function InsightUncontrolledAdmins() {` +
				` let edges = UnifiedEdgesEnriched();` +
				` let nodes = UnifiedNodes();` +
				` edges` +
				` | where relationship == "assigned_role" and weight >= 0.8` +
				` | extend _cs = tostring(controls)` +
				` | where not(_cs contains_cs '"evaluation":"enforced"') or not(_cs contains_cs '"mfa_required"')` +
				` | extend HasEnforcedMFA = _cs contains_cs '"effect":"mfa_required","evaluation":"enforced"'` +
				` | extend HasEnforcedDeny = _cs contains_cs '"effect":"deny","evaluation":"enforced"'` +
				` | where not(HasEnforcedMFA) and not(HasEnforcedDeny)` +
				` | join kind=inner (nodes | project id, PrincipalName=label, PrincipalType=object_type) on $left.source == $right.id` +
				` | extend EnforcedControls = iff(_cs contains_cs '"evaluation":"enforced"', "Partial", "None"),` +
				`   ReportOnlyCount = countof(_cs, '"evaluation":"report_only"')` +
				` | project PrincipalName, PrincipalType, Scope=target, Weight=weight, EnforcedControls, ReportOnlyCount` +
				` | sort by Weight desc, PrincipalName asc` +
				` }`,
		},
		{
			"InsightOwnershipKillChains",
			`.create-or-alter function InsightOwnershipKillChains() {` +
				` let edges = UnifiedEdgesEnriched();` +
				` let nodes = UnifiedNodes();` +
				` let apps = nodes | where object_type == "Application" | project appObjId=id, appID=tostring(properties.appID), appName=label;` +
				` let sps = nodes | where object_type == "ServicePrincipal" | project spId=id, spAppId=tostring(properties.appID), spName=label;` +
				` let owners = nodes | project ownerID=id, ownerName=label, ownerType=object_type;` +
				` let ownEdges = edges | where relationship == "owns";` +
				` let adminEdges = edges | where relationship == "assigned_role" and weight >= 0.5;` +
				` ownEdges` +
				` | join kind=inner apps on $left.target == $right.appObjId` +
				` | join kind=inner sps on $left.appID == $right.spAppId` +
				` | join kind=inner adminEdges on $left.spId == $right.source` +
				` | join kind=inner owners on $left.source == $right.ownerID` +
				` | project Owner=ownerName, OwnerType=ownerType, Application=appName, ServicePrincipal=spName, Scope=target1, RBACWeight=weight1, OwnershipWeight=weight` +
				` | sort by RBACWeight desc, Owner asc` +
				` }`,
		},
		{
			"InsightControlGaps",
			`.create-or-alter function InsightControlGaps() {` +
				` let edges = UnifiedEdgesEnriched();` +
				` let nodes = UnifiedNodes();` +
				` edges` +
				` | where plane == "identity" and relationship !in ("scope_contains") and not(relationship startswith "rev_")` +
				` | extend _cs = tostring(controls)` +
				` | where not(_cs contains_cs '"evaluation":"enforced"')` +
				` | extend ReportOnlyCount = countof(_cs, '"evaluation":"report_only"')` +
				` | join kind=inner (nodes | project id, SourceName=label, SourceType=object_type) on $left.source == $right.id` +
				` | join kind=leftouter (nodes | project id, TargetName=label, TargetType=object_type) on $left.target == $right.id` +
				` | project SourceName, SourceType, Relationship=relationship, TargetName=coalesce(TargetName, target), TargetType=coalesce(TargetType, "Scope"), Weight=weight, ReportOnlyCount` +
				` | sort by Weight desc, SourceName asc` +
				` }`,
		},
		{
			"InsightReportOnlyControls",
			`.create-or-alter function InsightReportOnlyControls() {` +
				` let edges = UnifiedEdgesEnriched();` +
				` let nodes = UnifiedNodes();` +
				` edges` +
				` | where array_length(controls) > 0 and not(relationship startswith "rev_")` +
				` | mv-expand ctrl = controls` +
				` | where tostring(ctrl.evaluation) == "report_only"` +
				` | summarize` +
				`   Policies=make_set(tostring(ctrl.name)),` +
				`   Effects=make_set(tostring(ctrl.effect)),` +
				`   EdgeCount=dcount(strcat(source, "->", target))` +
				`   by PolicyId=tostring(ctrl.id), PolicyName=tostring(ctrl.name), Effect=tostring(ctrl.effect)` +
				` | project PolicyName, Effect, AffectedEdges=EdgeCount` +
				` | sort by AffectedEdges desc` +
				` }`,
		},
		{
			"InsightStaleCredentials",
			`.create-or-alter function InsightStaleCredentials() {` +
				` let nodes = UnifiedNodes();` +
				` let creds = nodes | where object_type == "Credential"` +
				`   | project credId=id, credName=label, credType=tostring(properties.type), expired=tobool(properties.expired), daysToExpiry=toint(properties.daysToExpiry);` +
				` let edges = UnifiedEdgesEnriched();` +
				` let credEdges = edges | where relationship == "authenticates_to";` +
				` let parentNodes = nodes | project id, parentName=label, parentType=object_type;` +
				` credEdges` +
				` | join kind=inner creds on $left.target == $right.credId` +
				` | join kind=inner parentNodes on $left.source == $right.id` +
				` | extend RiskLevel = case(expired and daysToExpiry < -365, "Stale (>1yr)", expired, "Expired", daysToExpiry <= 30, "Expiring Soon", "Active")` +
				` | project ParentName=parentName, ParentType=parentType, CredentialName=credName, CredentialType=credType, RiskLevel, DaysToExpiry=daysToExpiry` +
				` | sort by DaysToExpiry asc` +
				` }`,
		},
		{
			"InsightExposedEndpoints",
			`.create-or-alter function InsightExposedEndpoints() {` +
				` let nodes = UnifiedNodes();` +
				` let edges = UnifiedEdges();` +
				// Find NICs that expose public IPs
				` let exposed = edges | where relationship == "exposes" | project nicId=source, pipId=target;` +
				// Find which VMs own those NICs
				` let vmNic = edges | where relationship == "attached_to" | project vmId=source, nicId=target;` +
				// Find NSG filtering those NICs
				` let nsgNic = edges | where relationship == "filters" | project nsgId=source, nicId=target;` +
				// Find which subnets the NICs route to
				` let nicSubnet = edges | where relationship == "routes_to" and plane == "network" | project nicId=source, subnetId=target;` +
				// Extract NSG inbound rules from Properties
				` let nsgRules = LatestResources` +
				`   | where ResourceType == "Microsoft.Network/networkSecurityGroups"` +
				`   | mv-expand _rule = Properties.securityRules` +
				`   | where tostring(_rule.properties.direction) == "Inbound" and tostring(_rule.properties.access) == "Allow"` +
				`   | extend nsgId=tolower(Id), ruleName=tostring(_rule.name),` +
				`     srcAddr=tostring(_rule.properties.sourceAddressPrefix),` +
				`     dstPort=tostring(_rule.properties.destinationPortRange),` +
				`     protocol=tostring(_rule.properties.protocol)` +
				`   | extend openToInternet = srcAddr in ("*", "Internet", "0.0.0.0/0")` +
				`   | project nsgId, ruleName, srcAddr, dstPort, protocol, openToInternet;` +
				// Join it all together
				` exposed` +
				` | join kind=inner vmNic on nicId` +
				` | join kind=leftouter nsgNic on nicId` +
				` | join kind=leftouter nicSubnet on nicId` +
				` | join kind=inner (nodes | project id, vmName=label) on $left.vmId == $right.id` +
				` | join kind=leftouter (nodes | project id, pipName=label) on $left.pipId == $right.id` +
				` | join kind=leftouter (nodes | project id, nsgName=label) on $left.nsgId == $right.id` +
				` | join kind=leftouter (nodes | project id, subnetName=label) on $left.subnetId == $right.id` +
				` | join kind=leftouter nsgRules on nsgId` +
				` | project VM=vmName, PublicIP=coalesce(pipName, pipId), NSG=coalesce(nsgName, "None"), Subnet=coalesce(subnetName, ""),` +
				`   InboundRule=coalesce(ruleName, "No NSG"), Port=coalesce(dstPort, "*"), Source=coalesce(srcAddr, "*"), OpenToInternet=coalesce(openToInternet, true)` +
				` | sort by OpenToInternet desc, VM asc` +
				` }`,
		},
	}

	for _, fn := range storedFunctions {
		_, err := ing.client.ExecuteManagement(dbName, fn.Cmd)
		if err != nil {
			log.Printf("[Harvester] Warning: stored function %s: %v", fn.Name, err)
		}
	}
	log.Printf("[Harvester] Stored functions ensured in '%s'", dbName)

	// ── Plugin Standalone Functions ──────────────────────────────────────
	if plugins != nil {
		pluginFuncs := plugins.AllFunctions()
		for i, fn := range pluginFuncs {
			_, err := ing.client.ExecuteManagement(dbName, fn)
			if err != nil {
				log.Printf("[Plugin] Warning: function %d deployment failed: %v", i, err)
			}
		}
		if len(pluginFuncs) > 0 {
			log.Printf("[Harvester] %d plugin functions deployed in '%s'", len(pluginFuncs), dbName)
		}
	}

	return nil
}

// IngestResources ingests a batch of ARM resources into the Resources table.
func (ing *Ingester) IngestResources(dbName string, resources []map[string]interface{}, runID string) (int, error) {
	if len(resources) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 100
	for i := 0; i < len(resources); i += batchSize {
		end := i + batchSize
		if end > len(resources) {
			end = len(resources)
		}
		batch := resources[i:end]

		var rows []string
		for _, r := range batch {
			id := getStr(r, "id")
			name := getStr(r, "name")
			rType := getStr(r, "type")
			location := getStr(r, "location")
			rg := extractResourceGroup(id)
			subID := extractSubscriptionID(id)
			kind := getStr(r, "kind")
			tags := toJSONString(r["tags"])
			sku := toJSONString(r["sku"])

			// Merge top-level "identity" into Properties so managed identity
			// relationships are queryable via Properties.identity.*
			propsRaw := r["properties"]
			propsMap, _ := propsRaw.(map[string]interface{})
			if propsMap == nil {
				propsMap = make(map[string]interface{})
			}
			if identity, ok := r["identity"]; ok && identity != nil {
				propsMap["identity"] = identity
			}
			props := toJSONString(propsMap)

			// Column order: Id, Name, ResourceType, Location, ResourceGroup, SubscriptionId, Kind, Tags, Sku, Properties, HarvestTimestamp, HarvestRunId
			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(name), escapeCSV(rType), escapeCSV(location),
				escapeCSV(rg), escapeCSV(subID), escapeCSV(kind),
				escapeCSV(tags), escapeCSV(sku), escapeCSV(props),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableResources, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest resources batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d resources into %s.%s", ingested, dbName, TableResources)
	return ingested, nil
}

// IngestResourceGroups ingests resource group data.
func (ing *Ingester) IngestResourceGroups(dbName string, rgs []map[string]interface{}, runID string) (int, error) {
	if len(rgs) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var rows []string

	for _, rg := range rgs {
		id := getStr(rg, "id")
		name := getStr(rg, "name")
		location := getStr(rg, "location")
		subID := extractSubscriptionID(id)
		tags := toJSONString(rg["tags"])

		props := getMap(rg, "properties")
		provState := ""
		managedBy := getStr(rg, "managedBy")
		if props != nil {
			provState = getStr(props, "provisioningState")
		}

		// Column order: Id, Name, Location, SubscriptionId, Tags, ProvisioningState, ManagedBy, HarvestTimestamp, HarvestRunId
		row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s",
			escapeCSV(id), escapeCSV(name), escapeCSV(location), escapeCSV(subID),
			escapeCSV(tags), escapeCSV(provState), escapeCSV(managedBy),
			escapeCSV(now), escapeCSV(runID),
		)
		rows = append(rows, row)
	}

	cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableResourceGroups, strings.Join(rows, "\n"))
	_, err := ing.client.ExecuteManagement(dbName, cmd)
	if err != nil {
		return 0, fmt.Errorf("ingest resource groups: %w", err)
	}

	log.Printf("[Harvester] Ingested %d resource groups into %s.%s", len(rows), dbName, TableResourceGroups)
	return len(rows), nil
}

// IngestRoleAssignments ingests RBAC role assignment data.
func (ing *Ingester) IngestRoleAssignments(dbName string, assignments []map[string]interface{}, runID string) (int, error) {
	if len(assignments) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 200
	for i := 0; i < len(assignments); i += batchSize {
		end := i + batchSize
		if end > len(assignments) {
			end = len(assignments)
		}
		batch := assignments[i:end]

		var rows []string
		for _, a := range batch {
			id := getStr(a, "id")
			name := getStr(a, "name")
			aType := getStr(a, "type")

			props := getMap(a, "properties")
			principalID := ""
			principalType := ""
			roleDefID := ""
			scope := ""
			desc := ""
			if props != nil {
				principalID = getStr(props, "principalId")
				principalType = getStr(props, "principalType")
				roleDefID = getStr(props, "roleDefinitionId")
				scope = getStr(props, "scope")
				desc = getStr(props, "description")
			}
			subID := extractSubscriptionID(id)

			// Column order: Id, Name, AssignmentType, PrincipalId, PrincipalType, RoleDefinitionId, Scope, Description, SubscriptionId, HarvestTimestamp, HarvestRunId
			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(name), escapeCSV(aType),
				escapeCSV(principalID), escapeCSV(principalType), escapeCSV(roleDefID),
				escapeCSV(scope), escapeCSV(desc), escapeCSV(subID),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableRoleAssignments, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest role assignments batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d role assignments into %s.%s", ingested, dbName, TableRoleAssignments)
	return ingested, nil
}

// classifyAccessLevel determines the effective access level of a role based on its permissions.
// Returns one of: "Admin", "Write", "Data", "Read", "None".
func classifyAccessLevel(actions, notActions, dataActions, notDataActions []string) string {
	// Admin: broad write/delete/action at root or resource-wide scope
	adminPatterns := []string{"*", "*/write", "*/delete", "*/action"}
	for _, a := range actions {
		for _, p := range adminPatterns {
			if a == p {
				return "Admin"
			}
		}
		// Check for broad provider-level wildcard write (e.g. "Microsoft.Compute/*")
		if strings.HasSuffix(a, "/*") && !strings.Contains(a, "/read") {
			return "Admin"
		}
	}

	// Data: has data plane actions
	if len(dataActions) > 0 {
		hasReal := false
		for _, da := range dataActions {
			blocked := false
			for _, nda := range notDataActions {
				if da == nda {
					blocked = true
					break
				}
			}
			if !blocked {
				hasReal = true
				break
			}
		}
		if hasReal {
			// Check if also has write → "Admin" with data
			for _, a := range actions {
				if strings.Contains(a, "/write") || strings.Contains(a, "/delete") || strings.Contains(a, "/action") {
					return "Admin"
				}
			}
			return "Data"
		}
	}

	// Write: has resource-specific write/delete/action
	for _, a := range actions {
		if strings.Contains(a, "/write") || strings.Contains(a, "/delete") || strings.Contains(a, "/action") {
			blocked := false
			for _, na := range notActions {
				if a == na {
					blocked = true
					break
				}
			}
			if !blocked {
				return "Write"
			}
		}
	}

	// Read: has read actions
	for _, a := range actions {
		if strings.Contains(a, "/read") || a == "*/read" {
			return "Read"
		}
	}

	return "None"
}

// IngestRoleDefinitions ingests RBAC role definition data with computed access level.
func (ing *Ingester) IngestRoleDefinitions(dbName string, definitions []map[string]interface{}, runID string) (int, error) {
	if len(definitions) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 200
	for i := 0; i < len(definitions); i += batchSize {
		end := i + batchSize
		if end > len(definitions) {
			end = len(definitions)
		}
		batch := definitions[i:end]

		var rows []string
		for _, d := range batch {
			id := getStr(d, "id")
			name := getStr(d, "name")

			props := getMap(d, "properties")
			roleName := ""
			desc := ""
			roleType := ""
			var actions, notActions, dataActions, notDataActions []string
			var assignableScopes []string

			if props != nil {
				roleName = getStr(props, "roleName")
				desc = getStr(props, "description")
				roleType = getStr(props, "type") // "BuiltInRole" or "CustomRole"

				// Extract permissions (array of permission objects, usually just one)
				if perms, ok := props["permissions"].([]interface{}); ok && len(perms) > 0 {
					for _, p := range perms {
						if pm, ok := p.(map[string]interface{}); ok {
							actions = append(actions, getStrSlice(pm, "actions")...)
							notActions = append(notActions, getStrSlice(pm, "notActions")...)
							dataActions = append(dataActions, getStrSlice(pm, "dataActions")...)
							notDataActions = append(notDataActions, getStrSlice(pm, "notDataActions")...)
						}
					}
				}

				if scopes, ok := props["assignableScopes"].([]interface{}); ok {
					for _, s := range scopes {
						if str, ok := s.(string); ok {
							assignableScopes = append(assignableScopes, str)
						}
					}
				}
			}

			isBuiltIn := roleType == "BuiltInRole"
			accessLevel := classifyAccessLevel(actions, notActions, dataActions, notDataActions)
			subID := extractSubscriptionID(id)

			actionsJSON := toJSONString(actions)
			notActionsJSON := toJSONString(notActions)
			dataActionsJSON := toJSONString(dataActions)
			notDataActionsJSON := toJSONString(notDataActions)
			scopesJSON := toJSONString(assignableScopes)

			// Column order: Id, Name, RoleName, Description, RoleType, AccessLevel, Actions, NotActions, DataActions, NotDataActions, AssignableScopes, IsBuiltIn, SubscriptionId, HarvestTimestamp, HarvestRunId
			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%t,%s,%s,%s",
				escapeCSV(id), escapeCSV(name), escapeCSV(roleName), escapeCSV(desc),
				escapeCSV(roleType), escapeCSV(accessLevel),
				escapeCSV(actionsJSON), escapeCSV(notActionsJSON),
				escapeCSV(dataActionsJSON), escapeCSV(notDataActionsJSON),
				escapeCSV(scopesJSON), isBuiltIn, escapeCSV(subID),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableRoleDefinitions, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest role definitions batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d role definitions into %s.%s", ingested, dbName, TableRoleDefinitions)
	return ingested, nil
}

// IngestHarvestLog writes a summary record for the completed harvest run.
func (ing *Ingester) IngestHarvestLog(dbName string, run HarvestRun) error {
	completedAt := ""
	if !run.CompletedAt.IsZero() {
		completedAt = run.CompletedAt.UTC().Format(time.RFC3339)
	}

	// Column order: RunId, ConfigId, Status, StartedAt, CompletedAt, TotalRecords, Resources, ResourceGroups, RoleAssignments, RoleDefinitions, Credentials, Users, Groups, GroupMembers, ServicePrincipals, Applications, AppRoleAssignments, DirectoryRoles, OAuth2Grants, ConditionalAccess, AppOwners, ManagementGroups, DurationSeconds, Errors, ErrorMessage
	row := fmt.Sprintf("%s,%s,%s,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.2f,%d,%s",
		escapeCSV(run.ID),
		escapeCSV(run.ConfigID),
		escapeCSV(string(run.Status)),
		escapeCSV(run.StartedAt.UTC().Format(time.RFC3339)),
		escapeCSV(completedAt),
		run.Statistics.TotalRecords,
		run.Statistics.Resources,
		run.Statistics.ResourceGroups,
		run.Statistics.RoleAssignments,
		run.Statistics.RoleDefinitions,
		run.Statistics.Credentials,
		run.Statistics.Users,
		run.Statistics.Groups,
		run.Statistics.GroupMembers,
		run.Statistics.ServicePrincipals,
		run.Statistics.Applications,
		run.Statistics.AppRoleAssignments,
		run.Statistics.DirectoryRoles,
		run.Statistics.OAuth2Grants,
		run.Statistics.ConditionalAccess,
		run.Statistics.AppOwners,
		run.Statistics.ManagementGroups,
		run.Statistics.DurationSeconds,
		run.Statistics.Errors,
		escapeCSV(run.Error),
	)

	cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableHarvestLog, row)
	_, err := ing.client.ExecuteManagement(dbName, cmd)
	if err != nil {
		return fmt.Errorf("ingest harvest log: %w", err)
	}
	return nil
}

// IngestUsers ingests Entra ID user data into the Users table.
func (ing *Ingester) IngestUsers(dbName string, users []map[string]interface{}, runID string) (int, error) {
	if len(users) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 100
	for i := 0; i < len(users); i += batchSize {
		end := i + batchSize
		if end > len(users) {
			end = len(users)
		}
		batch := users[i:end]

		var rows []string
		for _, u := range batch {
			// Extract well-known fields; everything else goes into Properties
			id := getStr(u, "id")
			displayName := getStr(u, "displayName")
			upn := getStr(u, "userPrincipalName")
			mail := getStr(u, "mail")
			accountEnabled := getBoolStr(u, "accountEnabled")
			userType := getStr(u, "userType")
			jobTitle := getStr(u, "jobTitle")
			department := getStr(u, "department")
			companyName := getStr(u, "companyName")
			officeLocation := getStr(u, "officeLocation")
			city := getStr(u, "city")
			state := getStr(u, "state")
			country := getStr(u, "country")
			usageLocation := getStr(u, "usageLocation")
			createdDateTime := getStr(u, "createdDateTime")
			onPremSync := getBoolStr(u, "onPremisesSyncEnabled")
			onPremSam := getStr(u, "onPremisesSamAccountName")
			onPremDomain := getStr(u, "onPremisesDomainName")
			assignedLicenses := toJSONString(u["assignedLicenses"])
			assignedPlans := toJSONString(u["assignedPlans"])

			// Properties = full object for KQL dynamic access
			props := toJSONString(u)

			// Column order matches table schema
			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(displayName), escapeCSV(upn), escapeCSV(mail),
				accountEnabled, escapeCSV(userType),
				escapeCSV(jobTitle), escapeCSV(department), escapeCSV(companyName), escapeCSV(officeLocation),
				escapeCSV(city), escapeCSV(state), escapeCSV(country), escapeCSV(usageLocation),
				escapeCSV(createdDateTime),
				onPremSync, escapeCSV(onPremSam), escapeCSV(onPremDomain),
				escapeCSV(assignedLicenses), escapeCSV(assignedPlans),
				escapeCSV(props),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableUsers, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest users batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d users into %s.%s", ingested, dbName, TableUsers)
	return ingested, nil
}

// IngestGroups ingests Entra ID group data into the Groups table.
func (ing *Ingester) IngestGroups(dbName string, groups []map[string]interface{}, runID string) (int, error) {
	if len(groups) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 100
	for i := 0; i < len(groups); i += batchSize {
		end := i + batchSize
		if end > len(groups) {
			end = len(groups)
		}
		batch := groups[i:end]

		var rows []string
		for _, g := range batch {
			id := getStr(g, "id")
			displayName := getStr(g, "displayName")
			description := getStr(g, "description")
			mail := getStr(g, "mail")
			mailEnabled := getBoolStr(g, "mailEnabled")
			securityEnabled := getBoolStr(g, "securityEnabled")
			groupTypes := toJSONString(g["groupTypes"])
			visibility := getStr(g, "visibility")
			membershipRule := getStr(g, "membershipRule")
			membershipRuleState := getStr(g, "membershipRuleProcessingState")
			createdDateTime := getStr(g, "createdDateTime")
			onPremSync := getBoolStr(g, "onPremisesSyncEnabled")
			onPremSam := getStr(g, "onPremisesSamAccountName")
			onPremDomain := getStr(g, "onPremisesDomainName")
			assignedLicenses := toJSONString(g["assignedLicenses"])

			// Properties = full object
			props := toJSONString(g)

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(displayName), escapeCSV(description), escapeCSV(mail),
				mailEnabled, securityEnabled,
				escapeCSV(groupTypes), escapeCSV(visibility),
				escapeCSV(membershipRule), escapeCSV(membershipRuleState),
				escapeCSV(createdDateTime),
				onPremSync, escapeCSV(onPremSam), escapeCSV(onPremDomain),
				escapeCSV(assignedLicenses),
				escapeCSV(props),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableGroups, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest groups batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d groups into %s.%s", ingested, dbName, TableGroups)
	return ingested, nil
}

// IngestGroupMembers ingests group membership relationships into the GroupMembers table.
func (ing *Ingester) IngestGroupMembers(dbName string, members []map[string]interface{}, runID string) (int, error) {
	if len(members) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 200
	for i := 0; i < len(members); i += batchSize {
		end := i + batchSize
		if end > len(members) {
			end = len(members)
		}
		batch := members[i:end]

		var rows []string
		for _, m := range batch {
			groupID := getStr(m, "groupId")
			memberID := getStr(m, "id")
			displayName := getStr(m, "displayName")
			upn := getStr(m, "userPrincipalName")
			userType := getStr(m, "userType")
			odataType := getStr(m, "@odata.type")

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(groupID), escapeCSV(memberID),
				escapeCSV(displayName), escapeCSV(upn),
				escapeCSV(userType), escapeCSV(odataType),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableGroupMembers, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest group members batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d group memberships into %s.%s", ingested, dbName, TableGroupMembers)
	return ingested, nil
}

// IngestServicePrincipals ingests Entra ID service principal data.
func (ing *Ingester) IngestServicePrincipals(dbName string, sps []map[string]interface{}, runID string) (int, error) {
	if len(sps) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 100
	for i := 0; i < len(sps); i += batchSize {
		end := i + batchSize
		if end > len(sps) {
			end = len(sps)
		}
		batch := sps[i:end]

		var rows []string
		for _, sp := range batch {
			id := getStr(sp, "id")
			appID := getStr(sp, "appId")
			displayName := getStr(sp, "displayName")
			spType := getStr(sp, "servicePrincipalType")
			accountEnabled := getBoolStr(sp, "accountEnabled")
			appDisplayName := getStr(sp, "appDisplayName")
			signInAudience := getStr(sp, "signInAudience")
			appOwnerOrgID := getStr(sp, "appOwnerOrganizationId")
			spNames := toJSONString(sp["servicePrincipalNames"])
			tags := toJSONString(sp["tags"])
			notes := getStr(sp, "notes")
			keyCreds := toJSONString(sp["keyCredentials"])
			pwdCreds := toJSONString(sp["passwordCredentials"])
			appRoles := toJSONString(sp["appRoles"])
			appRoleRequired := getBoolStr(sp, "appRoleAssignmentRequired")
			createdDateTime := getStr(sp, "createdDateTime")
			props := toJSONString(sp)

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(appID), escapeCSV(displayName), escapeCSV(spType),
				accountEnabled, escapeCSV(appDisplayName), escapeCSV(signInAudience), escapeCSV(appOwnerOrgID),
				escapeCSV(spNames), escapeCSV(tags), escapeCSV(notes),
				escapeCSV(keyCreds), escapeCSV(pwdCreds), escapeCSV(appRoles), appRoleRequired,
				escapeCSV(createdDateTime), escapeCSV(props),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableServicePrincipals, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest service principals batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d service principals into %s.%s", ingested, dbName, TableServicePrincipals)
	return ingested, nil
}

// IngestApplications ingests Entra ID app registration data.
func (ing *Ingester) IngestApplications(dbName string, apps []map[string]interface{}, runID string) (int, error) {
	if len(apps) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 100
	for i := 0; i < len(apps); i += batchSize {
		end := i + batchSize
		if end > len(apps) {
			end = len(apps)
		}
		batch := apps[i:end]

		var rows []string
		for _, a := range batch {
			id := getStr(a, "id")
			appID := getStr(a, "appId")
			displayName := getStr(a, "displayName")
			description := getStr(a, "description")
			signInAudience := getStr(a, "signInAudience")
			createdDateTime := getStr(a, "createdDateTime")
			publisherDomain := getStr(a, "publisherDomain")
			keyCreds := toJSONString(a["keyCredentials"])
			pwdCreds := toJSONString(a["passwordCredentials"])
			reqAccess := toJSONString(a["requiredResourceAccess"])
			web := toJSONString(a["web"])
			spa := toJSONString(a["spa"])
			api := toJSONString(a["api"])
			appRoles := toJSONString(a["appRoles"])
			identifierUris := toJSONString(a["identifierUris"])
			tags := toJSONString(a["tags"])
			notes := getStr(a, "notes")
			props := toJSONString(a)

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(appID), escapeCSV(displayName), escapeCSV(description),
				escapeCSV(signInAudience), escapeCSV(createdDateTime), escapeCSV(publisherDomain),
				escapeCSV(keyCreds), escapeCSV(pwdCreds), escapeCSV(reqAccess),
				escapeCSV(web), escapeCSV(spa), escapeCSV(api), escapeCSV(appRoles),
				escapeCSV(identifierUris), escapeCSV(tags), escapeCSV(notes),
				escapeCSV(props),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableApplications, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest applications batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d applications into %s.%s", ingested, dbName, TableApplications)
	return ingested, nil
}

// IngestAppRoleAssignments ingests app role assignment relationships.
func (ing *Ingester) IngestAppRoleAssignments(dbName string, assignments []map[string]interface{}, runID string) (int, error) {
	if len(assignments) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 200
	for i := 0; i < len(assignments); i += batchSize {
		end := i + batchSize
		if end > len(assignments) {
			end = len(assignments)
		}
		batch := assignments[i:end]

		var rows []string
		for _, a := range batch {
			id := getStr(a, "id")
			principalID := getStr(a, "principalId")
			principalDisplayName := getStr(a, "principalDisplayName")
			principalType := getStr(a, "principalType")
			resourceID := getStr(a, "resourceId")
			resourceDisplayName := getStr(a, "resourceDisplayName")
			appRoleID := getStr(a, "appRoleId")
			createdDateTime := getStr(a, "createdDateTime")

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(principalID), escapeCSV(principalDisplayName), escapeCSV(principalType),
				escapeCSV(resourceID), escapeCSV(resourceDisplayName), escapeCSV(appRoleID),
				escapeCSV(createdDateTime),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableAppRoleAssignments, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest app role assignments batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d app role assignments into %s.%s", ingested, dbName, TableAppRoleAssignments)
	return ingested, nil
}

// IngestDirectoryRoles ingests directory role → member relationships as denormalized rows.
func (ing *Ingester) IngestDirectoryRoles(dbName string, roles []map[string]interface{}, roleMembers map[string][]map[string]interface{}, runID string) (int, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	var rows []string

	for _, role := range roles {
		roleID := getStr(role, "id")
		roleDisplayName := getStr(role, "displayName")
		roleDescription := getStr(role, "description")
		roleTemplateID := getStr(role, "roleTemplateId")

		members, ok := roleMembers[roleID]
		if !ok || len(members) == 0 {
			// Record the role even if it has no members
			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(roleID), escapeCSV(roleDisplayName), escapeCSV(roleDescription), escapeCSV(roleTemplateID),
				escapeCSV(""), escapeCSV(""), escapeCSV(""),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
			continue
		}

		for _, m := range members {
			memberID := getStr(m, "id")
			memberDisplayName := getStr(m, "displayName")
			memberUpn := getStr(m, "userPrincipalName")

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(roleID), escapeCSV(roleDisplayName), escapeCSV(roleDescription), escapeCSV(roleTemplateID),
				escapeCSV(memberID), escapeCSV(memberDisplayName), escapeCSV(memberUpn),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}
	}

	if len(rows) == 0 {
		return 0, nil
	}

	ingested := 0
	batchSize := 200
	for i := 0; i < len(rows); i += batchSize {
		end := i + batchSize
		if end > len(rows) {
			end = len(rows)
		}
		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableDirectoryRoles, strings.Join(rows[i:end], "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest directory roles batch at offset %d: %w", i, err)
		}
		ingested += end - i
	}

	log.Printf("[Harvester] Ingested %d directory role memberships into %s.%s", ingested, dbName, TableDirectoryRoles)
	return ingested, nil
}

// IngestOAuth2Grants ingests delegated permission grants.
func (ing *Ingester) IngestOAuth2Grants(dbName string, grants []map[string]interface{}, runID string) (int, error) {
	if len(grants) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 200
	for i := 0; i < len(grants); i += batchSize {
		end := i + batchSize
		if end > len(grants) {
			end = len(grants)
		}
		batch := grants[i:end]

		var rows []string
		for _, g := range batch {
			id := getStr(g, "id")
			clientID := getStr(g, "clientId")
			consentType := getStr(g, "consentType")
			principalID := getStr(g, "principalId")
			resourceID := getStr(g, "resourceId")
			scope := getStr(g, "scope")
			expiryTime := getStr(g, "expiryTime")
			startTime := getStr(g, "startTime")

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(clientID), escapeCSV(consentType), escapeCSV(principalID),
				escapeCSV(resourceID), escapeCSV(scope), escapeCSV(expiryTime), escapeCSV(startTime),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableOAuth2Grants, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest oauth2 grants batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d oauth2 permission grants into %s.%s", ingested, dbName, TableOAuth2Grants)
	return ingested, nil
}

// IngestConditionalAccessPolicies ingests Entra ID conditional access policies.
func (ing *Ingester) IngestConditionalAccessPolicies(dbName string, policies []map[string]interface{}, runID string) (int, error) {
	if len(policies) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 50
	for i := 0; i < len(policies); i += batchSize {
		end := i + batchSize
		if end > len(policies) {
			end = len(policies)
		}
		batch := policies[i:end]

		var rows []string
		for _, p := range batch {
			id := getStr(p, "id")
			displayName := getStr(p, "displayName")
			state := getStr(p, "state")
			createdDateTime := getStr(p, "createdDateTime")
			modifiedDateTime := getStr(p, "modifiedDateTime")

			// Extract condition sub-objects
			conditions := getMap(p, "conditions")
			condUsers := "{}"
			condApps := "{}"
			condLocations := "{}"
			condPlatforms := "{}"
			condRisk := "{}"
			if conditions != nil {
				condUsers = toJSONString(conditions["users"])
				condApps = toJSONString(conditions["applications"])
				condLocations = toJSONString(conditions["locations"])
				condPlatforms = toJSONString(conditions["platforms"])
				// Combine signInRiskLevels and userRiskLevels
				risk := map[string]interface{}{
					"signInRiskLevels": conditions["signInRiskLevels"],
					"userRiskLevels":   conditions["userRiskLevels"],
				}
				condRisk = toJSONString(risk)
			}

			grantControls := toJSONString(p["grantControls"])
			sessionControls := toJSONString(p["sessionControls"])
			props := toJSONString(p)

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(id), escapeCSV(displayName), escapeCSV(state),
				escapeCSV(createdDateTime), escapeCSV(modifiedDateTime),
				escapeCSV(condUsers), escapeCSV(condApps), escapeCSV(condLocations),
				escapeCSV(condPlatforms), escapeCSV(condRisk),
				escapeCSV(grantControls), escapeCSV(sessionControls),
				escapeCSV(props),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableConditionalAccess, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest conditional access policies batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d conditional access policies into %s.%s", ingested, dbName, TableConditionalAccess)
	return ingested, nil
}

// IngestAppOwners ingests application and service principal ownership relationships.
func (ing *Ingester) IngestAppOwners(dbName string, owners []map[string]interface{}, runID string) (int, error) {
	if len(owners) == 0 {
		return 0, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	ingested := 0

	batchSize := 200
	for i := 0; i < len(owners); i += batchSize {
		end := i + batchSize
		if end > len(owners) {
			end = len(owners)
		}
		batch := owners[i:end]

		var rows []string
		for _, o := range batch {
			objectType := getStr(o, "_objectType") // "Application" or "ServicePrincipal"
			objectID := getStr(o, "_objectId")
			objectDisplayName := getStr(o, "_objectDisplayName")
			ownerID := getStr(o, "id")
			ownerDisplayName := getStr(o, "displayName")
			ownerUpn := getStr(o, "userPrincipalName")

			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(objectType), escapeCSV(objectID), escapeCSV(objectDisplayName),
				escapeCSV(ownerID), escapeCSV(ownerDisplayName), escapeCSV(ownerUpn),
				escapeCSV(now), escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableAppOwners, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest app owners batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d app ownership records into %s.%s", ingested, dbName, TableAppOwners)
	return ingested, nil
}

// --- Helper functions ---

// escapeCSV escapes a value for Kusto CSV inline ingest.
func escapeCSV(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\"", "\"\"")
	return "\"" + s + "\""
}

// getStr safely extracts a string from a map.
func getStr(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// getMap safely extracts a nested map.
func getMap(m map[string]interface{}, key string) map[string]interface{} {
	if v, ok := m[key]; ok {
		if nested, ok := v.(map[string]interface{}); ok {
			return nested
		}
	}
	return nil
}

// getStrSlice extracts a string slice from a map value ([]interface{} → []string).
func getStrSlice(m map[string]interface{}, key string) []string {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	arr, ok := v.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			result = append(result, s)
		}
	}
	return result
}

// toJSONString serializes a value to a JSON string for dynamic columns.
func toJSONString(v interface{}) string {
	if v == nil {
		return "{}"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// getBoolStr extracts a bool from a map and returns "true"/"false" for Kusto CSV ingest.
func getBoolStr(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			if b {
				return "true"
			}
			return "false"
		}
	}
	return ""
}

// extractSubscriptionID parses the subscription GUID from an ARM resource ID.
func extractSubscriptionID(resourceID string) string {
	parts := strings.Split(strings.ToLower(resourceID), "/subscriptions/")
	if len(parts) < 2 {
		return ""
	}
	remainder := parts[1]
	if idx := strings.Index(remainder, "/"); idx > 0 {
		return remainder[:idx]
	}
	return remainder
}

// extractResourceGroup parses the resource group name from an ARM resource ID.
func extractResourceGroup(resourceID string) string {
	lower := strings.ToLower(resourceID)
	idx := strings.Index(lower, "/resourcegroups/")
	if idx < 0 {
		return ""
	}
	remainder := resourceID[idx+len("/resourcegroups/"):]
	if slashIdx := strings.Index(remainder, "/"); slashIdx > 0 {
		return remainder[:slashIdx]
	}
	return remainder
}

// IngestCredentials flattens keyCredentials and passwordCredentials from ServicePrincipals and
// Applications into a derived Credentials table with computed expiry/age columns.
func (ing *Ingester) IngestCredentials(dbName string, sps []map[string]interface{}, apps []map[string]interface{}, runID string) (int, error) {
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	ingested := 0

	type credRow struct {
		KeyId             string
		ParentObjectId    string
		ParentObjectType  string
		ParentDisplayName string
		CredentialType    string
		DisplayName       string
		Usage             string
		KeyType           string
		StartDateTime     string
		EndDateTime       string
		IsExpired         bool
		DaysToExpiry      int
		KeyAge            int
		Thumbprint        string
	}

	var allCreds []credRow

	// Helper: extract credentials from a parent object
	extractCreds := func(parent map[string]interface{}, parentType string) {
		parentID := getStr(parent, "id")
		parentName := getStr(parent, "displayName")

		// keyCredentials (certificates, symmetric keys)
		if keyCreds, ok := parent["keyCredentials"].([]interface{}); ok {
			for _, kc := range keyCreds {
				cred, ok := kc.(map[string]interface{})
				if !ok {
					continue
				}
				keyID := getStr(cred, "keyId")
				if keyID == "" {
					continue
				}

				keyType := getStr(cred, "type")
				credType := "Certificate"
				if keyType == "Symmetric" {
					credType = "SymmetricKey"
				}

				startDT := getStr(cred, "startDateTime")
				endDT := getStr(cred, "endDateTime")
				isExpired, daysToExpiry, keyAge := computeCredExpiry(startDT, endDT, now)

				allCreds = append(allCreds, credRow{
					KeyId:             keyID,
					ParentObjectId:    parentID,
					ParentObjectType:  parentType,
					ParentDisplayName: parentName,
					CredentialType:    credType,
					DisplayName:       getStr(cred, "displayName"),
					Usage:             getStr(cred, "usage"),
					KeyType:           keyType,
					StartDateTime:     startDT,
					EndDateTime:       endDT,
					IsExpired:         isExpired,
					DaysToExpiry:      daysToExpiry,
					KeyAge:            keyAge,
					Thumbprint:        getStr(cred, "customKeyIdentifier"),
				})
			}
		}

		// passwordCredentials (client secrets)
		if pwdCreds, ok := parent["passwordCredentials"].([]interface{}); ok {
			for _, pc := range pwdCreds {
				cred, ok := pc.(map[string]interface{})
				if !ok {
					continue
				}
				keyID := getStr(cred, "keyId")
				if keyID == "" {
					continue
				}

				startDT := getStr(cred, "startDateTime")
				endDT := getStr(cred, "endDateTime")
				isExpired, daysToExpiry, keyAge := computeCredExpiry(startDT, endDT, now)

				allCreds = append(allCreds, credRow{
					KeyId:             keyID,
					ParentObjectId:    parentID,
					ParentObjectType:  parentType,
					ParentDisplayName: parentName,
					CredentialType:    "Password",
					DisplayName:       getStr(cred, "displayName"),
					Usage:             "",
					KeyType:           "",
					StartDateTime:     startDT,
					EndDateTime:       endDT,
					IsExpired:         isExpired,
					DaysToExpiry:      daysToExpiry,
					KeyAge:            keyAge,
					Thumbprint:        "",
				})
			}
		}
	}

	for _, sp := range sps {
		extractCreds(sp, "ServicePrincipal")
	}
	for _, app := range apps {
		extractCreds(app, "Application")
	}

	if len(allCreds) == 0 {
		log.Printf("[Harvester] No credentials found to ingest")
		return 0, nil
	}

	// Batch ingest
	batchSize := 100
	for i := 0; i < len(allCreds); i += batchSize {
		end := i + batchSize
		if end > len(allCreds) {
			end = len(allCreds)
		}
		batch := allCreds[i:end]

		var rows []string
		for _, c := range batch {
			isExpiredStr := "false"
			if c.IsExpired {
				isExpiredStr = "true"
			}
			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%d,%d,%s,%s,%s",
				escapeCSV(c.KeyId),
				escapeCSV(c.ParentObjectId),
				escapeCSV(c.ParentObjectType),
				escapeCSV(c.ParentDisplayName),
				escapeCSV(c.CredentialType),
				escapeCSV(c.DisplayName),
				escapeCSV(c.Usage),
				escapeCSV(c.KeyType),
				escapeCSV(c.StartDateTime),
				escapeCSV(c.EndDateTime),
				isExpiredStr,
				c.DaysToExpiry,
				c.KeyAge,
				escapeCSV(c.Thumbprint),
				escapeCSV(nowStr),
				escapeCSV(runID),
			)
			rows = append(rows, row)
		}

		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableCredentials, strings.Join(rows, "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest credentials batch at offset %d: %w", i, err)
		}
		ingested += len(batch)
	}

	log.Printf("[Harvester] Ingested %d credentials into %s.%s", ingested, dbName, TableCredentials)
	return ingested, nil
}

// computeCredExpiry calculates expiry state from start/end datetime strings.
func computeCredExpiry(startDT, endDT string, now time.Time) (isExpired bool, daysToExpiry int, keyAge int) {
	// Parse endDateTime
	if endDT != "" {
		if end, err := time.Parse(time.RFC3339, endDT); err == nil {
			daysToExpiry = int(end.Sub(now).Hours() / 24)
			isExpired = now.After(end)
		} else if end, err := time.Parse("2006-01-02T15:04:05Z", endDT); err == nil {
			daysToExpiry = int(end.Sub(now).Hours() / 24)
			isExpired = now.After(end)
		}
	}

	// Parse startDateTime for key age
	if startDT != "" {
		if start, err := time.Parse(time.RFC3339, startDT); err == nil {
			keyAge = int(now.Sub(start).Hours() / 24)
		} else if start, err := time.Parse("2006-01-02T15:04:05Z", startDT); err == nil {
			keyAge = int(now.Sub(start).Hours() / 24)
		}
	}

	return
}

// IngestManagementGroups ingests management group hierarchy as denormalized rows.
// Each management group produces one row per child (MG or subscription).
// MGs with no children produce a single row with empty ChildId.
func (ing *Ingester) IngestManagementGroups(dbName string, mgList []map[string]interface{}, armClient *ARMClient, runID string) (int, error) {
	ts := time.Now().UTC().Format(time.RFC3339)
	var rows []string
	ingested := 0

	for _, mg := range mgList {
		mgID := fmt.Sprintf("%v", mg["id"])     // full path: /providers/Microsoft.Management/managementGroups/{name}
		mgName := fmt.Sprintf("%v", mg["name"]) // short name/GUID
		props, _ := mg["properties"].(map[string]interface{})
		displayName := mgName
		parentID := ""
		parentDisplayName := ""

		if props != nil {
			if dn, ok := props["displayName"].(string); ok && dn != "" {
				displayName = dn
			}
			if details, ok := props["details"].(map[string]interface{}); ok {
				if parent, ok := details["parent"].(map[string]interface{}); ok {
					parentID = fmt.Sprintf("%v", parent["id"])
					if pdn, ok := parent["displayName"].(string); ok {
						parentDisplayName = pdn
					}
				}
			}
		}

		// Fetch children by expanding the MG detail
		var children []interface{}
		if armClient != nil {
			detail, err := armClient.GetManagementGroupDetails(mgName)
			if err != nil {
				log.Printf("[Harvester] Warning: could not expand MG %s: %v", mgName, err)
			} else if dp, ok := detail["properties"].(map[string]interface{}); ok {
				if ch, ok := dp["children"].([]interface{}); ok {
					children = ch
				}
			}
		}

		if len(children) == 0 {
			// No children — still record the MG itself
			row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
				escapeCSV(mgID), escapeCSV(mgName), escapeCSV(displayName),
				escapeCSV(parentID), escapeCSV(parentDisplayName),
				escapeCSV(""), escapeCSV(""), escapeCSV(""),
				escapeCSV(ts), escapeCSV(runID))
			rows = append(rows, row)
		} else {
			for _, ch := range children {
				child, ok := ch.(map[string]interface{})
				if !ok {
					continue
				}
				childID := fmt.Sprintf("%v", child["id"])
				childType := fmt.Sprintf("%v", child["type"])
				childDisplayName := ""
				if cdn, ok := child["displayName"].(string); ok {
					childDisplayName = cdn
				} else if cdn, ok := child["name"].(string); ok {
					childDisplayName = cdn
				}

				row := fmt.Sprintf("%s,%s,%s,%s,%s,%s,%s,%s,%s,%s",
					escapeCSV(mgID), escapeCSV(mgName), escapeCSV(displayName),
					escapeCSV(parentID), escapeCSV(parentDisplayName),
					escapeCSV(childType), escapeCSV(childID), escapeCSV(childDisplayName),
					escapeCSV(ts), escapeCSV(runID))
				rows = append(rows, row)
			}
		}
	}

	if len(rows) == 0 {
		log.Printf("[Harvester] No management group rows to ingest")
		return 0, nil
	}

	// Batch ingest
	batchSize := 500
	for i := 0; i < len(rows); i += batchSize {
		end := i + batchSize
		if end > len(rows) {
			end = len(rows)
		}
		cmd := fmt.Sprintf(".ingest inline into table %s <|\n%s", TableManagementGroups, strings.Join(rows[i:end], "\n"))
		_, err := ing.client.ExecuteManagement(dbName, cmd)
		if err != nil {
			return ingested, fmt.Errorf("ingest management groups batch: %w", err)
		}
		ingested += end - i
	}

	log.Printf("[Harvester] Ingested %d management group rows into %s.%s", ingested, dbName, TableManagementGroups)
	return ingested, nil
}
