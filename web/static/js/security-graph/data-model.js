/* exported SGDataModel */
// Security Graph — Data Model
// Taxonomy (root categories → category labels → native types),
// column definitions, ASIM event columns, and edge registry.
//
// Merged into securityGraphApp() via spread operator.

const SGDataModel = {
// Root categories aligned with Wiz taxonomy for Azure
rootCategoryOrder: ['AI', 'Compute', 'Data', 'Events', 'Identity', 'Kubernetes', 'Management', 'Network', 'Secrets'],

// Category Labels — keyed by slug, what users select in FIND
// Each maps to one or more Native Types (ARM resource types or dedicated tables)
categoryLabels: {
    // ═══ AI ═══
    'ai-service':       { name: 'AI Service',              root: 'AI',      icon: '🤖', nativeTypes: [
                            { name: 'Azure Cognitive Services Account', nativeType: 'microsoft.cognitiveservices/accounts',            table: 'Resources' },
                        ]},
    'ai-ml-workspace':  { name: 'AI/ML Workspace',         root: 'AI',      icon: '🧪', nativeTypes: [
                            { name: 'Azure Machine Learning Workspace', nativeType: 'microsoft.machinelearningservices/workspaces',    table: 'Resources' },
                        ]},

    // ═══ Compute ═══
    'virtual-machine':  { name: 'Virtual Machine',         root: 'Compute', icon: '🖥️', nativeTypes: [
                            { name: 'Azure Virtual Machine',            nativeType: 'microsoft.compute/virtualmachines',               table: 'Resources' },
                        ]},
    'vmss':             { name: 'VM Scale Set',            root: 'Compute', icon: '📊', nativeTypes: [
                            { name: 'Azure VM Scale Set',               nativeType: 'microsoft.compute/virtualmachinescalesets',       table: 'Resources' },
                        ]},
    'disk':             { name: 'Disk',                    root: 'Compute', icon: '💿', nativeTypes: [
                            { name: 'Azure Managed Disk',               nativeType: 'microsoft.compute/disks',                        table: 'Resources' },
                        ]},
    'availability-set': { name: 'Availability Set',        root: 'Compute', icon: '🔲', nativeTypes: [
                            { name: 'Azure Availability Set',           nativeType: 'microsoft.compute/availabilitysets',              table: 'Resources' },
                        ]},
    'app-service':      { name: 'App Service',             root: 'Compute', icon: '🌐', nativeTypes: [
                            { name: 'Azure App Service',                nativeType: 'microsoft.web/sites',                             table: 'Resources' },
                        ]},
    'app-service-plan': { name: 'App Service Plan',        root: 'Compute', icon: '📐', nativeTypes: [
                            { name: 'Azure App Service Plan',           nativeType: 'microsoft.web/serverfarms',                       table: 'Resources' },
                        ]},
    'function-app':     { name: 'Function App',            root: 'Compute', icon: '⚡', nativeTypes: [
                            { name: 'Azure Function App',               nativeType: 'microsoft.web/sites',                             table: 'Resources' },
                        ]},
    'logic-app':        { name: 'Logic App',               root: 'Compute', icon: '🔄', nativeTypes: [
                            { name: 'Azure Logic App',                  nativeType: 'microsoft.logic/workflows',                       table: 'Resources' },
                        ]},
    'container-service':{ name: 'Container Service',       root: 'Compute', icon: '📦', nativeTypes: [
                            { name: 'Azure Container App',              nativeType: 'microsoft.app/containerapps',                     table: 'Resources' },
                            { name: 'Azure Container Instance',         nativeType: 'microsoft.containerinstance/containergroups',     table: 'Resources' },
                        ]},
    'batch-account':    { name: 'Batch Account',           root: 'Compute', icon: '⚙️', nativeTypes: [
                            { name: 'Azure Batch Account',              nativeType: 'microsoft.batch/batchaccounts',                   table: 'Resources' },
                        ]},
    'backup-recovery':  { name: 'Backup and Recovery Service', root: 'Compute', icon: '🔁', nativeTypes: [
                            { name: 'Azure Recovery Services Vault',    nativeType: 'microsoft.recoveryservices/vaults',               table: 'Resources' },
                            { name: 'Azure Backup Vault',               nativeType: 'microsoft.dataprotection/backupvaults',           table: 'Resources' },
                        ]},

    // ═══ Data ═══
    'storage-account':  { name: 'Storage Account',         root: 'Data',    icon: '🗄️', nativeTypes: [
                            { name: 'Azure Storage Account',            nativeType: 'microsoft.storage/storageaccounts',               table: 'Resources' },
                        ]},
    'database':         { name: 'Database',                root: 'Data',    icon: '🗃️', nativeTypes: [
                            { name: 'Azure SQL Server',                 nativeType: 'microsoft.sql/servers',                           table: 'Resources' },
                            { name: 'Azure SQL Database',               nativeType: 'microsoft.sql/servers/databases',                 table: 'Resources' },
                            { name: 'Azure Cosmos DB Account',          nativeType: 'microsoft.documentdb/databaseaccounts',           table: 'Resources' },
                            { name: 'Azure Database for MySQL Server',  nativeType: 'microsoft.dbformysql/servers',                    table: 'Resources' },
                            { name: 'Azure Database for MySQL Flexible', nativeType: 'microsoft.dbformysql/flexibleservers',           table: 'Resources' },
                            { name: 'Azure Database for PostgreSQL Server', nativeType: 'microsoft.dbforpostgresql/servers',           table: 'Resources' },
                            { name: 'Azure Database for PostgreSQL Flexible', nativeType: 'microsoft.dbforpostgresql/flexibleservers', table: 'Resources' },
                            { name: 'Azure Redis Cache',                nativeType: 'microsoft.cache/redis',                           table: 'Resources' },
                            { name: 'Azure Data Explorer Cluster',      nativeType: 'microsoft.kusto/clusters',                        table: 'Resources' },
                            { name: 'Azure Synapse Workspace',          nativeType: 'microsoft.synapse/workspaces',                    table: 'Resources' },
                        ]},
    'messaging-service':{ name: 'Messaging Service',       root: 'Data',    icon: '📨', nativeTypes: [
                            { name: 'Azure Event Hub Namespace',        nativeType: 'microsoft.eventhub/namespaces',                   table: 'Resources' },
                            { name: 'Azure Event Grid Topic',           nativeType: 'microsoft.eventgrid/topics',                      table: 'Resources' },
                            { name: 'Azure Event Grid Domain',          nativeType: 'microsoft.eventgrid/domains',                     table: 'Resources' },
                            { name: 'Azure Service Bus Namespace',      nativeType: 'microsoft.servicebus/namespaces',                 table: 'Resources' },
                        ]},
    'data-workflow':    { name: 'Data Workflow',            root: 'Data',    icon: '🔀', nativeTypes: [
                            { name: 'Azure Data Factory',               nativeType: 'microsoft.datafactory/factories',                 table: 'Resources' },
                            { name: 'Azure Stream Analytics Job',       nativeType: 'microsoft.streamanalytics/streamingjobs',         table: 'Resources' },
                            { name: 'Azure Databricks Workspace',       nativeType: 'microsoft.databricks/workspaces',                 table: 'Resources' },
                        ]},
    'file-system':      { name: 'File System Service',     root: 'Data',    icon: '📂', nativeTypes: [
                            { name: 'Azure Data Lake Store',            nativeType: 'microsoft.datalakestore/accounts',                table: 'Resources' },
                            { name: 'Azure File Share',                 nativeType: 'microsoft.storage/storageaccounts/fileservices',  table: 'Resources' },
                        ]},
    'log-analytics':    { name: 'Log Analytics Workspace', root: 'Data',    icon: '📈', nativeTypes: [
                            { name: 'Azure Log Analytics Workspace',    nativeType: 'microsoft.operationalinsights/workspaces',        table: 'Resources' },
                        ]},
    'snapshot':         { name: 'Snapshot',                root: 'Data',    icon: '📸', nativeTypes: [
                            { name: 'Azure Snapshot',                   nativeType: 'microsoft.compute/snapshots',                     table: 'Resources' },
                        ]},

    // ═══ Identity ═══
    'user-account':     { name: 'User Account',            root: 'Identity', icon: '👤', nativeTypes: [
                            { name: 'Azure Microsoft EntraID User',     nativeType: null, table: 'Users' },
                        ]},
    'service-account':  { name: 'Service Account',         root: 'Identity', icon: '🤖', nativeTypes: [
                            { name: 'Azure Entra ID Service Principal', nativeType: null, table: 'ServicePrincipals' },
                        ]},
    'application':      { name: 'Application',             root: 'Identity', icon: '📱', nativeTypes: [
                            { name: 'Azure Entra ID App Registration',  nativeType: null, table: 'Applications' },
                        ]},
    'group':            { name: 'Group',                   root: 'Identity', icon: '👥', nativeTypes: [
                            { name: 'Azure Microsoft Entra ID Group',   nativeType: null, table: 'Groups' },
                        ]},
    'iam-binding':      { name: 'IAM Binding',             root: 'Identity', icon: '🔗', nativeTypes: [
                            { name: 'Azure Microsoft Entra ID Group Membership', nativeType: null, table: 'GroupMembers' },
                        ]},
    'access-role':      { name: 'Access Role',             root: 'Identity', icon: '🎭', nativeTypes: [
                            { name: 'Azure Entra ID Directory Role',    nativeType: null, table: 'DirectoryRoles' },
                        ]},
    'access-role-binding': { name: 'Access Role Binding',  root: 'Identity', icon: '🎫', nativeTypes: [
                            { name: 'Azure RBAC Binding',               nativeType: null, table: 'RoleAssignments' },
                            { name: 'Azure App Role Assignment',        nativeType: null, table: 'AppRoleAssignments' },
                        ]},
    'access-permission':{ name: 'Access Permission',       root: 'Identity', icon: '🔑', nativeTypes: [
                            { name: 'Azure OAuth2 Permission Grant',    nativeType: null, table: 'OAuth2Grants' },
                        ]},
    'app-owner':        { name: 'Application Owner',       root: 'Identity', icon: '👑', nativeTypes: [
                            { name: 'Azure App/SP Ownership',           nativeType: null, table: 'AppOwners' },
                        ]},

    // ═══ Events ═══
    'auth-event':         { name: 'Auth Event',              root: 'Events',  icon: '🔑', nativeTypes: [
                            { name: 'ASIM Authentication Event', table: 'ASimAuthenticationEventLogs' },
                        ], isEvent: true },
    'auth-failure':       { name: 'Auth Failure',            root: 'Events',  icon: '🚫', nativeTypes: [
                            { name: 'ASIM Auth Failure', table: 'ASimAuthenticationEventLogs', eventFilter: 'EventResult == "Failure"' },
                        ], isEvent: true },
    'auth-suspicious':    { name: 'Auth Suspicious Geo',     root: 'Events',  icon: '⚠️', nativeTypes: [
                            { name: 'ASIM Auth Suspicious Geo', table: 'ASimAuthenticationEventLogs', eventFilter: 'SrcGeoCountry !in ("AU","NZ","US","GB")' },
                        ], isEvent: true },
    'audit-event':        { name: 'Audit Event',             root: 'Events',  icon: '📋', nativeTypes: [
                            { name: 'ASIM Audit Event', table: 'ASimAuditEventLogs' },
                        ], isEvent: true },
    'audit-change':       { name: 'Audit Config Change',     root: 'Events',  icon: '🔧', nativeTypes: [
                            { name: 'ASIM Audit Config Change', table: 'ASimAuditEventLogs', eventFilter: 'EventType in ("Set","Delete")' },
                        ], isEvent: true },

    // ═══ Kubernetes ═══
    'kubernetes-cluster': { name: 'Kubernetes Cluster',    root: 'Kubernetes', icon: '☸️', nativeTypes: [
                            { name: 'Azure Kubernetes Service',         nativeType: 'microsoft.containerservice/managedclusters',      table: 'Resources' },
                        ]},
    'container-registry': { name: 'Container Registry',    root: 'Kubernetes', icon: '📋', nativeTypes: [
                            { name: 'Azure Container Registry',         nativeType: 'microsoft.containerregistry/registries',          table: 'Resources' },
                        ]},

    // ═══ Management ═══
    'resource-group':      { name: 'Resource Group',       root: 'Management', icon: '📁', nativeTypes: [
                            { name: 'Azure Resource Group',             nativeType: null, table: 'ResourceGroups' },
                        ]},
    'governance-policy':   { name: 'Governance Policy',    root: 'Management', icon: '📜', nativeTypes: [
                            { name: 'Azure Policy Definition',          nativeType: 'microsoft.authorization/policydefinitions',       table: 'Resources' },
                            { name: 'Azure Policy Set Definition',      nativeType: 'microsoft.authorization/policysetdefinitions',    table: 'Resources' },
                        ]},
    'management-server':   { name: 'Management Server',    root: 'Management', icon: '🔧', nativeTypes: [
                            { name: 'Azure Automation Account',         nativeType: 'microsoft.automation/automationaccounts',         table: 'Resources' },
                        ]},
    'cloud-log-config':    { name: 'Cloud Log Configuration', root: 'Management', icon: '📋', nativeTypes: [
                            { name: 'Azure Diagnostic Setting',         nativeType: 'microsoft.insights/diagnosticsettings',           table: 'Resources' },
                            { name: 'Azure Activity Log Alert',         nativeType: 'microsoft.insights/activitylogalerts',            table: 'Resources' },
                        ]},
    'conditional-access': { name: 'Conditional Access Policy', root: 'Management', icon: '🚦', nativeTypes: [
                            { name: 'Azure Conditional Access Policy',  nativeType: null, table: 'ConditionalAccessPolicies' },
                        ]},

    // ═══ Network ═══
    'virtual-network':  { name: 'Virtual Network',         root: 'Network', icon: '🔗', nativeTypes: [
                            { name: 'Azure Virtual Network',            nativeType: 'microsoft.network/virtualnetworks',               table: 'Resources' },
                        ]},
    'firewall':         { name: 'Firewall',                root: 'Network', icon: '🛡️', nativeTypes: [
                            { name: 'Azure Network Security Group',     nativeType: 'microsoft.network/networksecuritygroups',         table: 'Resources' },
                            { name: 'Azure Firewall',                   nativeType: 'microsoft.network/azurefirewalls',                table: 'Resources' },
                            { name: 'Azure WAF Policy',                 nativeType: 'microsoft.network/applicationgatewaywebapplicationfirewallpolicies', table: 'Resources' },
                        ]},
    'nic':              { name: 'Network Interface',       root: 'Network', icon: '🔌', nativeTypes: [
                            { name: 'Azure Network Interface',          nativeType: 'microsoft.network/networkinterfaces',             table: 'Resources' },
                        ]},
    'ip-address':       { name: 'IP Address',              root: 'Network', icon: '🌍', nativeTypes: [
                            { name: 'Azure Public IP Address',          nativeType: 'microsoft.network/publicipaddresses',             table: 'Resources' },
                        ]},
    'load-balancer':    { name: 'Load Balancer',           root: 'Network', icon: '⚖️', nativeTypes: [
                            { name: 'Azure Load Balancer',              nativeType: 'microsoft.network/loadbalancers',                 table: 'Resources' },
                        ]},
    'gateway':          { name: 'Gateway',                 root: 'Network', icon: '🚪', nativeTypes: [
                            { name: 'Azure Application Gateway',        nativeType: 'microsoft.network/applicationgateways',           table: 'Resources' },
                            { name: 'Azure VPN Gateway',                nativeType: 'microsoft.network/vpngateways',                   table: 'Resources' },
                            { name: 'Azure Virtual Network Gateway',    nativeType: 'microsoft.network/virtualnetworkgateways',        table: 'Resources' },
                            { name: 'Azure ExpressRoute Gateway',       nativeType: 'microsoft.network/expressroutegateways',          table: 'Resources' },
                        ]},
    'cdn':              { name: 'Content Delivery Network', root: 'Network', icon: '🌐', nativeTypes: [
                            { name: 'Azure CDN Profile',                nativeType: 'microsoft.cdn/profiles',                          table: 'Resources' },
                            { name: 'Azure Front Door',                 nativeType: 'microsoft.network/frontdoors',                    table: 'Resources' },
                        ]},
    'dns-zone':         { name: 'DNS Zone',                root: 'Network', icon: '📡', nativeTypes: [
                            { name: 'Azure DNS Zone',                   nativeType: 'microsoft.network/dnszones',                      table: 'Resources' },
                            { name: 'Azure Private DNS Zone',           nativeType: 'microsoft.network/privatednszones',               table: 'Resources' },
                        ]},
    'private-link':     { name: 'Private Link',            root: 'Network', icon: '🔒', nativeTypes: [
                            { name: 'Azure Private Endpoint',           nativeType: 'microsoft.network/privateendpoints',              table: 'Resources' },
                            { name: 'Azure Private Link Service',       nativeType: 'microsoft.network/privatelinkservices',           table: 'Resources' },
                        ]},
    'network-watcher':  { name: 'Network Watcher',         root: 'Network', icon: '👁️', nativeTypes: [
                            { name: 'Azure Network Watcher',            nativeType: 'microsoft.network/networkwatchers',               table: 'Resources' },
                        ]},

    // ═══ Secrets ═══
    'secret-container': { name: 'Secret Container',        root: 'Secrets', icon: '🔐', nativeTypes: [
                            { name: 'Azure Key Vault',                  nativeType: 'microsoft.keyvault/vaults',                       table: 'Resources' },
                            { name: 'Azure KeyVault Managed HSM',       nativeType: 'microsoft.keyvault/managedhsms',                  table: 'Resources' },
                        ]},
    'encryption-key':    { name: 'Encryption Key',           root: 'Secrets', icon: '🔑', nativeTypes: [
                            { name: 'Azure Key Vault Key',              nativeType: 'microsoft.keyvault/vaults/keys',                  table: 'Resources' },
                            { name: 'Azure Managed HSM Key',            nativeType: 'microsoft.keyvault/managedhsms/keys',             table: 'Resources' },
                        ]},
    'managed-certificate': { name: 'Managed Certificate',   root: 'Secrets', icon: '📜', nativeTypes: [
                            { name: 'Azure Key Vault Certificate',      nativeType: 'microsoft.keyvault/vaults/certificates',           table: 'Resources' },
                        ]},
    'secret':            { name: 'Secret',                   root: 'Secrets', icon: '🔒', nativeTypes: [
                            { name: 'Azure Key Vault Secret',           nativeType: 'microsoft.keyvault/vaults/secrets',                table: 'Resources' },
                            { name: 'Azure SSH Key Pair',               nativeType: 'microsoft.compute/sshpublickeys',                 table: 'Resources' },
                        ]},
    'identity-credential': { name: 'Identity Credential',    root: 'Secrets', icon: '🗝️', nativeTypes: [
                            { name: 'Identity Credential',              nativeType: null,                                               table: 'Credentials' },
                        ]},
},

// Namespace → Root Category for auto-discovery of unmapped ARM resource types
namespaceRoots: {
    // AI
    'microsoft.cognitiveservices':       'AI',
    'microsoft.machinelearningservices': 'AI',
    'microsoft.search':                  'AI',
    'microsoft.botservice':              'AI',
    // Compute
    'microsoft.compute':                 'Compute',
    'microsoft.web':                     'Compute',
    'microsoft.batch':                   'Compute',
    'microsoft.servicefabric':           'Compute',
    'microsoft.logic':                   'Compute',
    'microsoft.app':                     'Compute',
    'microsoft.containerinstance':        'Compute',
    'microsoft.desktopvirtualization':   'Compute',
    'microsoft.devtestlab':              'Compute',
    'microsoft.recoveryservices':         'Compute',
    'microsoft.dataprotection':          'Compute',
    // Data
    'microsoft.storage':                 'Data',
    'microsoft.sql':                     'Data',
    'microsoft.documentdb':              'Data',
    'microsoft.dbformysql':              'Data',
    'microsoft.dbforpostgresql':         'Data',
    'microsoft.dbformariadb':            'Data',
    'microsoft.kusto':                   'Data',
    'microsoft.synapse':                 'Data',
    'microsoft.datafactory':             'Data',
    'microsoft.datalakestore':           'Data',
    'microsoft.datalakeanalytics':       'Data',
    'microsoft.eventhub':                'Data',
    'microsoft.servicebus':              'Data',
    'microsoft.cache':                   'Data',
    'microsoft.operationalinsights':     'Data',
    'microsoft.streamanalytics':         'Data',
    'microsoft.purview':                 'Data',
    'microsoft.databricks':              'Data',
    'microsoft.eventgrid':               'Data',
    'microsoft.media':                   'Data',
    'microsoft.signalrservice':          'Data',
    // Identity
    'microsoft.managedidentity':         'Identity',
    'microsoft.aad':                     'Identity',
    'microsoft.azureactivedirectory':    'Identity',
    // Kubernetes
    'microsoft.containerservice':        'Kubernetes',
    'microsoft.containerregistry':       'Kubernetes',
    'microsoft.kubernetes':              'Kubernetes',
    // Management
    'microsoft.authorization':           'Management',
    'microsoft.resources':               'Management',
    'microsoft.management':              'Management',
    'microsoft.monitor':                 'Management',
    'microsoft.insights':                'Management',
    'microsoft.security':                'Management',
    'microsoft.automation':              'Management',
    'microsoft.advisor':                 'Management',
    'microsoft.policyinsights':          'Management',
    'microsoft.costmanagement':          'Management',
    'microsoft.blueprint':               'Management',
    'microsoft.portal':                  'Management',
    'microsoft.operationsmanagement':    'Management',
    'microsoft.alertsmanagement':        'Management',
    'microsoft.migrate':                 'Management',
    // Network
    'microsoft.network':                 'Network',
    'microsoft.cdn':                     'Network',
    'microsoft.frontdoor':               'Network',
    'microsoft.apimanagement':           'Network',
    'microsoft.relay':                   'Network',
    // Secrets
    'microsoft.keyvault':                'Secrets',
},

// Column definitions per category label
typeColumns: {
    '_resources': [
        { field: 'Name',           label: 'Name',           primary: true },
        { field: 'ResourceGroup',  label: 'Resource Group', filterable: true },
        { field: 'Location',       label: 'Location',       filterable: true },
        { field: 'SubscriptionId', label: 'Subscription',   filterable: true },
        { field: 'Kind',           label: 'Kind',           filterable: true },
    ],
    'storage-account': [
        { field: 'Name',           label: 'Name',           primary: true },
        { field: 'ResourceGroup',  label: 'Resource Group', filterable: true },
        { field: 'Location',       label: 'Location',       filterable: true },
        { field: 'SubscriptionId', label: 'Subscription',   filterable: true },
        { field: 'Kind',           label: 'Kind',           filterable: true },
        { field: 'Id',             label: 'Resource ID' },
        { field: '_sku_name',      label: 'SKU',            filterable: true, accessor: r => { try { const s = typeof r.Sku === 'string' ? JSON.parse(r.Sku) : r.Sku; return s?.name || ''; } catch { return ''; } },
          kqlField: 'tostring(Sku.name)' },
        { field: '_httpsOnly',     label: 'HTTPS Only',     filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return String(p?.supportsHttpsTrafficOnly ?? ''); } catch { return ''; } },
          kqlField: 'tostring(Properties.supportsHttpsTrafficOnly)' },
        { field: '_allowPublic',   label: 'Public Access',  filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.allowBlobPublicAccess !== undefined ? String(p.allowBlobPublicAccess) : ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.allowBlobPublicAccess)' },
        { field: '_tlsVersion',    label: 'Min TLS Version', filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.minimumTlsVersion || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.minimumTlsVersion)' },
        { field: '_networkDefault', label: 'Network Default Action', filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.networkAcls?.defaultAction || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.networkAcls.defaultAction)' },
    ],
    'virtual-machine': [
        { field: 'Name',           label: 'Name',           primary: true },
        { field: 'ResourceGroup',  label: 'Resource Group', filterable: true },
        { field: 'Location',       label: 'Location',       filterable: true },
        { field: 'SubscriptionId', label: 'Subscription',   filterable: true },
        { field: 'Id',             label: 'Resource ID' },
        { field: '_vmSize',        label: 'VM Size',        filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.hardwareProfile?.vmSize || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.hardwareProfile.vmSize)' },
        { field: '_osType',        label: 'OS Type',        filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.storageProfile?.osDisk?.osType || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.storageProfile.osDisk.osType)' },
        { field: '_provState',     label: 'Provisioning State', filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.provisioningState || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.provisioningState)' },
        { field: '_computerName',  label: 'Computer Name',  accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.osProfile?.computerName || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.osProfile.computerName)' },
        { field: '_adminUser',     label: 'Admin Username', accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.osProfile?.adminUsername || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.osProfile.adminUsername)' },
    ],
    'user-account': [
        { field: 'DisplayName',        label: 'Display Name',  primary: true },
        { field: 'UserPrincipalName',  label: 'UPN' },
        { field: 'AccountEnabled',     label: 'Enabled',       filterable: true },
        { field: 'Department',         label: 'Department',    filterable: true },
        { field: 'JobTitle',           label: 'Job Title',     filterable: true },
        { field: 'UserType',           label: 'User Type',     filterable: true },
    ],
    'group': [
        { field: 'DisplayName',    label: 'Display Name',   primary: true },
        { field: 'Mail',           label: 'Mail' },
        { field: 'SecurityEnabled',label: 'Security',        filterable: true },
        { field: 'MailEnabled',    label: 'Mail Enabled',    filterable: true },
        { field: 'Visibility',     label: 'Visibility',      filterable: true },
    ],
    'iam-binding': [
        { field: 'GroupId',                 label: 'Group ID' },
        { field: 'MemberDisplayName',       label: 'Member',      primary: true },
        { field: 'MemberUserPrincipalName', label: 'Member UPN' },
        { field: 'MemberType',              label: 'Type',        filterable: true },
        { field: 'OdataType',               label: 'Object Type', filterable: true },
    ],
    'access-role-binding': [
        { field: 'PrincipalType',     label: 'Principal Type', filterable: true },
        { field: 'PrincipalId',       label: 'Principal ID' },
        { field: 'RoleDefinitionId',  label: 'Role Def ID' },
        { field: 'Scope',             label: 'Scope' },
        { field: 'Description',       label: 'Description' },
    ],
    'resource-group': [
        { field: 'Name',              label: 'Name',           primary: true },
        { field: 'Location',          label: 'Location',       filterable: true },
        { field: 'SubscriptionId',    label: 'Subscription',   filterable: true },
        { field: 'ProvisioningState', label: 'State',          filterable: true },
    ],
    'service-account': [
        { field: 'DisplayName',            label: 'Display Name',      primary: true },
        { field: 'ServicePrincipalType',   label: 'SP Type',           filterable: true },
        { field: 'AccountEnabled',         label: 'Enabled',           filterable: true },
        { field: 'AppDisplayName',         label: 'App Name' },
        { field: 'SignInAudience',         label: 'Audience',          filterable: true },
        { field: 'AppId',                  label: 'App ID' },
    ],
    'application': [
        { field: 'DisplayName',        label: 'Display Name',  primary: true },
        { field: 'AppId',              label: 'App ID' },
        { field: 'SignInAudience',     label: 'Audience',      filterable: true },
        { field: 'PublisherDomain',    label: 'Publisher',     filterable: true },
        { field: 'CreatedDateTime',    label: 'Created' },
    ],
    'access-role': [
        { field: 'RoleDisplayName',    label: 'Role',            primary: true },
        { field: 'RoleDescription',    label: 'Description' },
        { field: 'MemberDisplayName',  label: 'Member' },
        { field: 'MemberUserPrincipalName', label: 'Member UPN' },
    ],
    'access-permission': [
        { field: 'ClientId',       label: 'Client SP ID' },
        { field: 'ConsentType',    label: 'Consent Type',  filterable: true },
        { field: 'PrincipalId',    label: 'Principal ID' },
        { field: 'ResourceId',     label: 'Resource SP ID' },
        { field: 'Scope',          label: 'Scopes' },
    ],
    'conditional-access': [
        { field: 'DisplayName',        label: 'Policy Name',   primary: true },
        { field: 'State',              label: 'State',         filterable: true },
        { field: 'ModifiedDateTime',   label: 'Modified' },
    ],
    'app-owner': [
        { field: 'ObjectType',             label: 'Object Type',   filterable: true },
        { field: 'ObjectDisplayName',      label: 'Object Name',   primary: true },
        { field: 'OwnerDisplayName',       label: 'Owner' },
        { field: 'OwnerUserPrincipalName', label: 'Owner UPN' },
    ],
    'secret-container': [
        { field: 'Name',           label: 'Name',           primary: true },
        { field: 'ResourceGroup',  label: 'Resource Group', filterable: true },
        { field: 'Location',       label: 'Location',       filterable: true },
        { field: 'SubscriptionId', label: 'Subscription',   filterable: true },
        { field: '_skuName',       label: 'SKU',            filterable: true, accessor: r => { try { const p = typeof r.Sku === 'string' ? JSON.parse(r.Sku) : r.Sku; return p?.name || ''; } catch { return ''; } },
          kqlField: 'tostring(Sku.name)' },
        { field: '_softDelete',    label: 'Soft Delete',    filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return String(p?.enableSoftDelete ?? ''); } catch { return ''; } },
          kqlField: 'tostring(Properties.enableSoftDelete)' },
        { field: '_purgeProtect',  label: 'Purge Protection', filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return String(p?.enablePurgeProtection ?? ''); } catch { return ''; } },
          kqlField: 'tostring(Properties.enablePurgeProtection)' },
        { field: '_rbacAuth',      label: 'RBAC Auth',      filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return String(p?.enableRbacAuthorization ?? ''); } catch { return ''; } },
          kqlField: 'tostring(Properties.enableRbacAuthorization)' },
        { field: '_networkDefault', label: 'Network Default', filterable: true, accessor: r => { try { const p = typeof r.Properties === 'string' ? JSON.parse(r.Properties) : r.Properties; return p?.networkAcls?.defaultAction || ''; } catch { return ''; } },
          kqlField: 'tostring(Properties.networkAcls.defaultAction)' },
    ],
    'encryption-key': [
        { field: 'Name',           label: 'Name',           primary: true },
        { field: 'ResourceGroup',  label: 'Resource Group', filterable: true },
        { field: 'Location',       label: 'Location',       filterable: true },
        { field: 'SubscriptionId', label: 'Subscription',   filterable: true },
    ],
    'managed-certificate': [
        { field: 'Name',           label: 'Name',           primary: true },
        { field: 'ResourceGroup',  label: 'Resource Group', filterable: true },
        { field: 'Location',       label: 'Location',       filterable: true },
        { field: 'SubscriptionId', label: 'Subscription',   filterable: true },
    ],
    'secret': [
        { field: 'Name',           label: 'Name',           primary: true },
        { field: 'ResourceGroup',  label: 'Resource Group', filterable: true },
        { field: 'Location',       label: 'Location',       filterable: true },
        { field: 'SubscriptionId', label: 'Subscription',   filterable: true },
    ],
    'identity-credential': [
        { field: 'ParentDisplayName', label: 'Parent',          primary: true },
        { field: 'CredentialType',    label: 'Type',            filterable: true },
        { field: 'KeyType',           label: 'Key Type',        filterable: true },
        { field: 'Usage',             label: 'Usage',           filterable: true },
        { field: 'IsExpired',         label: 'Expired',         filterable: true },
        { field: 'DaysToExpiry',      label: 'Days to Expiry' },
        { field: 'KeyAge',            label: 'Key Age (days)' },
        { field: 'StartDateTime',     label: 'Valid From' },
        { field: 'EndDateTime',       label: 'Valid Until' },
        { field: 'DisplayName',       label: 'Credential Name' },
        { field: 'Thumbprint',        label: 'Thumbprint' },
    ],
    // ═══ ASIM Event columns (shared by all auth event types) ═══
    '_asim-auth': [
        { field: 'TimeGenerated',       label: 'Time',            primary: true },
        { field: 'EventSubType',        label: 'Sub Type',        filterable: true },
        { field: 'EventResult',         label: 'Result',          filterable: true },
        { field: 'EventResultDetails',  label: 'Result Details',  filterable: true },
        { field: 'EventSeverity',       label: 'Severity',        filterable: true },
        { field: 'ActorUsername',        label: 'Actor',           filterable: true },
        { field: 'TargetAppName',       label: 'Target App',      filterable: true },
        { field: 'SrcIpAddr',           label: 'Source IP',       filterable: true },
        { field: 'SrcGeoCountry',       label: 'Source Country',  filterable: true },
        { field: 'SrcGeoCity',          label: 'Source City',     filterable: true },
        { field: 'LogonMethod',         label: 'Logon Method',    filterable: true },
        { field: 'LogonProtocol',       label: 'Logon Protocol',  filterable: true },
        { field: 'EventType', defaultHidden: true,           label: 'Event Type',      filterable: true },
        { field: 'EventProduct', defaultHidden: true,        label: 'Product' },
        { field: 'EventVendor', defaultHidden: true,         label: 'Vendor' },
        { field: 'ActorUserId', defaultHidden: true,         label: 'Actor ID' },
        { field: 'ActorUserType', defaultHidden: true,       label: 'Actor Type',      filterable: true },
        { field: 'TargetUserId', defaultHidden: true,        label: 'Target User ID' },
        { field: 'TargetUsername', defaultHidden: true,       label: 'Target User' },
        { field: 'TargetUserType', defaultHidden: true,      label: 'Target User Type', filterable: true },
        { field: 'TargetAppId', defaultHidden: true,         label: 'Target App ID' },
        { field: 'TargetAppType', defaultHidden: true,       label: 'Target App Type', filterable: true },
        { field: 'SrcGeoLatitude', defaultHidden: true,      label: 'Latitude' },
        { field: 'SrcGeoLongitude', defaultHidden: true,     label: 'Longitude' },
        { field: '_EventId', defaultHidden: true,            label: 'Event ID' },
    ],
    // ═══ ASIM Audit Event columns (shared by audit event types) ═══
    '_asim-audit': [
        { field: 'TimeGenerated',       label: 'Time',            primary: true },
        { field: 'EventType',           label: 'Event Type',      filterable: true },
        { field: 'EventResult',         label: 'Result',          filterable: true },
        { field: 'EventSeverity',       label: 'Severity',        filterable: true },
        { field: 'Operation',           label: 'Operation',       filterable: true },
        { field: 'Object',             label: 'Object' },
        { field: 'ObjectType',         label: 'Object Type',     filterable: true },
        { field: 'ActorUsername',       label: 'Actor',           filterable: true },
        { field: 'SrcIpAddr',          label: 'Source IP',       filterable: true },
        { field: 'SrcGeoCountry',      label: 'Source Country',  filterable: true },
        { field: 'TargetAppName',      label: 'Target App',      filterable: true },
        { field: 'EventResultDetails', defaultHidden: true, label: 'Result Details',  filterable: true },
        { field: 'EventProduct', defaultHidden: true,       label: 'Product' },
        { field: 'ActorUserId', defaultHidden: true,        label: 'Actor ID' },
        { field: 'ActorUserType', defaultHidden: true,      label: 'Actor Type',      filterable: true },
        { field: 'HttpUserAgent', defaultHidden: true,      label: 'User Agent' },
        { field: '_EventId', defaultHidden: true,           label: 'Event ID' },
    ],
},

// ═══════════════════════════════════════════════════════════════
// EDGE REGISTRY — defines traversable relationships between types
// Each source type maps to an array of edges.
// edgeTable:       the bridging table
// sourceField:     field on the source type's table that joins into the edge
// edgeSourceField: field on the edge table that matches the source
// edgeTargetField: field on the edge table that matches the target
// targetField:     field on the target type's table that joins from the edge
// edgeFilter:      optional KQL filter on the edge table (e.g. OdataType)
// ═══════════════════════════════════════════════════════════════
// Static identity edges (group membership, directory roles, etc.)
_staticEdges: {
    'user-account': [
        { verb: 'member of', target: 'group', joinMode: 'unified',
          relationship: 'member_of', sourceField: 'Id', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [
            { alias: 'Weight', label: 'Risk Weight', field: 'Weight' },
            { alias: 'Controls', label: 'Controls', field: 'Controls' },
          ] },
        { verb: 'assigned role', target: 'access-role', joinMode: 'unified',
          relationship: 'assigned_role', sourceField: 'Id', targetField: 'RoleId',
          targetDisplayField: 'RoleDisplayName',
          edgeColumns: [
            { alias: 'Weight', label: 'Risk Weight', field: 'Weight' },
            { alias: 'Plane', label: 'Security Plane', field: 'Plane' },
            { alias: 'Controls', label: 'Controls', field: 'Controls' },
          ] },
        { verb: 'owns', target: 'application', joinMode: 'unified',
          relationship: 'owns', sourceField: 'Id', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [
            { alias: 'Weight', label: 'Risk Weight', field: 'Weight' },
          ] },
        { verb: 'authenticates with', target: 'identity-credential', joinMode: 'unified',
          relationship: 'authenticates_to', sourceField: 'Id', targetField: 'KeyId',
          targetDisplayField: 'DisplayName',
          edgeColumns: [
            { alias: 'Weight', label: 'Risk Weight', field: 'Weight' },
          ] },
        { verb: 'has', target: 'access-role-binding', edgeTable: 'RoleAssignments',
          sourceField: 'Id', edgeSourceField: 'PrincipalId', edgeTargetField: 'Id', targetField: 'Id',
          selfEdge: true, targetDisplayField: 'Name',
          extraProjections: ['Scope', 'RoleDefinitionId'] },
        { verb: 'has', target: 'access-permission', edgeTable: 'AppRoleAssignments',
          sourceField: 'Id', edgeSourceField: 'PrincipalId', edgeTargetField: 'Id', targetField: 'Id',
          selfEdge: true, targetDisplayField: 'ResourceDisplayName',
          enrichKql: '| join kind=leftouter (LatestServicePrincipals | mv-expand _ar = AppRoles | where isnotempty(tostring(_ar.id)) | project _eResId=Id, _eRoleId=tostring(_ar.id), AppRoleName=tostring(_ar.value)) on $left.ResourceId == $right._eResId and $left.AppRoleId == $right._eRoleId | extend AppRoleName = coalesce(AppRoleName, AppRoleId) | project-away _eResId, _eRoleId',
          extraProjections: ['AppRoleName'] },
        { verb: 'has', target: 'auth-event', joinMode: 'event', sourceField: 'Id',
          eventJoinField: 'ActorUserId', targetDisplayField: 'TargetAppName',
          eventColumns: ['EventResult', 'EventSubType', 'SrcIpAddr', 'SrcGeoCountry', 'LogonMethod'] },
        { verb: 'has', target: 'auth-failure', joinMode: 'event', sourceField: 'Id',
          eventJoinField: 'ActorUserId', targetDisplayField: 'TargetAppName',
          eventColumns: ['EventResultDetails', 'SrcIpAddr', 'SrcGeoCountry', 'LogonMethod'] },
        { verb: 'has', target: 'auth-suspicious', joinMode: 'event', sourceField: 'Id',
          eventJoinField: 'ActorUserId', targetDisplayField: 'TargetAppName',
          eventColumns: ['EventResult', 'SrcIpAddr', 'SrcGeoCountry', 'LogonMethod'] },
        { verb: 'has', target: 'audit-event', joinMode: 'event', sourceField: 'Id',
          eventJoinField: 'ActorUserId', targetDisplayField: 'Operation',
          eventEnrichKql: '| join kind=leftouter (LatestUsers | project _upn=UserPrincipalName, _uid=Id) on $left.ActorUsername == $right._upn | extend ActorUserId = iff(isnotempty(ActorUserId), ActorUserId, coalesce(_uid, "")) | project-away _upn, _uid',
          eventColumns: ['EventType', 'EventResult', 'Object', 'ActorUsername'] },
        { verb: 'has', target: 'audit-change', joinMode: 'event', sourceField: 'Id',
          eventJoinField: 'ActorUserId', targetDisplayField: 'Operation',
          eventEnrichKql: '| join kind=leftouter (LatestUsers | project _upn=UserPrincipalName, _uid=Id) on $left.ActorUsername == $right._upn | extend ActorUserId = iff(isnotempty(ActorUserId), ActorUserId, coalesce(_uid, "")) | project-away _upn, _uid',
          eventColumns: ['EventType', 'EventResult', 'Object', 'ActorUsername'] },
    ],
    'group': [
        { verb: 'contains', target: 'user-account', joinMode: 'unified',
          relationship: 'member_of', reverse: true, sourceField: 'Id', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
        { verb: 'contains', target: 'service-account', joinMode: 'unified',
          relationship: 'member_of', reverse: true, sourceField: 'Id', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
        { verb: 'assigned role', target: 'access-role', joinMode: 'unified',
          relationship: 'assigned_role', sourceField: 'Id', targetField: 'RoleId',
          targetDisplayField: 'RoleDisplayName',
          edgeColumns: [
            { field: 'weight', alias: 'Weight', label: 'Weight' },
            { field: 'controls', alias: 'Controls', label: 'Controls' },
          ] },
        { verb: 'has', target: 'access-role-binding', edgeTable: 'RoleAssignments',
          sourceField: 'Id', edgeSourceField: 'PrincipalId', edgeTargetField: 'Id', targetField: 'Id',
          selfEdge: true, targetDisplayField: 'Name',
          extraProjections: ['Scope', 'RoleDefinitionId'] },
        { verb: 'has', target: 'access-permission', edgeTable: 'AppRoleAssignments',
          sourceField: 'Id', edgeSourceField: 'PrincipalId', edgeTargetField: 'Id', targetField: 'Id',
          selfEdge: true, targetDisplayField: 'ResourceDisplayName',
          enrichKql: '| join kind=leftouter (LatestServicePrincipals | mv-expand _ar = AppRoles | where isnotempty(tostring(_ar.id)) | project _eResId=Id, _eRoleId=tostring(_ar.id), AppRoleName=tostring(_ar.value)) on $left.ResourceId == $right._eResId and $left.AppRoleId == $right._eRoleId | extend AppRoleName = coalesce(AppRoleName, AppRoleId) | project-away _eResId, _eRoleId',
          extraProjections: ['AppRoleName'] },
    ],
    'service-account': [
        { verb: 'member of', target: 'group', joinMode: 'unified',
          relationship: 'member_of', sourceField: 'Id', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
        { verb: 'assigned role', target: 'access-role', joinMode: 'unified',
          relationship: 'assigned_role', sourceField: 'Id', targetField: 'RoleId',
          targetDisplayField: 'RoleDisplayName',
          edgeColumns: [
            { field: 'weight', alias: 'Weight', label: 'Weight' },
            { field: 'controls', alias: 'Controls', label: 'Controls' },
          ] },
        { verb: 'authenticates with', target: 'identity-credential', joinMode: 'unified',
          relationship: 'authenticates_to', sourceField: 'Id', targetField: 'KeyId',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
        { verb: 'has', target: 'access-permission', edgeTable: 'AppRoleAssignments',
          sourceField: 'Id', edgeSourceField: 'PrincipalId', edgeTargetField: 'Id', targetField: 'Id',
          selfEdge: true, targetDisplayField: 'ResourceDisplayName',
          enrichKql: '| join kind=leftouter (LatestServicePrincipals | mv-expand _ar = AppRoles | where isnotempty(tostring(_ar.id)) | project _eResId=Id, _eRoleId=tostring(_ar.id), AppRoleName=tostring(_ar.value)) on $left.ResourceId == $right._eResId and $left.AppRoleId == $right._eRoleId | extend AppRoleName = coalesce(AppRoleName, AppRoleId) | project-away _eResId, _eRoleId',
          extraProjections: ['AppRoleName'] },
        { verb: 'has consent for', target: 'access-permission', edgeTable: 'OAuth2Grants',
          sourceField: 'Id', edgeSourceField: 'ClientId', edgeTargetField: 'Id', targetField: 'Id',
          targetDisplayField: 'Scope',
          enrichKql: '| join kind=leftouter (LatestServicePrincipals | project _eResId=Id, ResourceApp=DisplayName) on $left.ResourceId == $right._eResId | extend ResourceApp = coalesce(ResourceApp, ResourceId) | project-away _eResId',
          extraProjections: ['ResourceApp'] },
        { verb: 'has', target: 'auth-event', joinMode: 'event', sourceField: 'Id',
          eventJoinField: 'ActorUserId', targetDisplayField: 'TargetAppName',
          eventColumns: ['EventResult', 'EventSubType', 'SrcIpAddr', 'SrcGeoCountry', 'LogonMethod'] },
        { verb: 'has', target: 'auth-failure', joinMode: 'event', sourceField: 'Id',
          eventJoinField: 'ActorUserId', targetDisplayField: 'TargetAppName',
          eventColumns: ['EventResultDetails', 'SrcIpAddr', 'SrcGeoCountry', 'LogonMethod'] },
    ],
    'application': [
        { verb: 'owned by', target: 'user-account', joinMode: 'unified',
          relationship: 'owns', reverse: true, sourceField: 'Id', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
        { verb: 'authenticated by', target: 'identity-credential', joinMode: 'unified',
          relationship: 'authenticates_to', sourceField: 'Id', targetField: 'KeyId',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
    ],
    'access-role': [
        { verb: 'assigned to', target: 'user-account', joinMode: 'unified',
          relationship: 'assigned_role', reverse: true, sourceField: 'RoleId', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [
            { field: 'weight', alias: 'Weight', label: 'Weight' },
            { field: 'controls', alias: 'Controls', label: 'Controls' },
          ] },
        { verb: 'assigned to', target: 'service-account', joinMode: 'unified',
          relationship: 'assigned_role', reverse: true, sourceField: 'RoleId', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [
            { field: 'weight', alias: 'Weight', label: 'Weight' },
            { field: 'controls', alias: 'Controls', label: 'Controls' },
          ] },
    ],
    'identity-credential': [
        { verb: 'authenticates', target: 'service-account', joinMode: 'unified',
          relationship: 'authenticates_to', reverse: true, sourceField: 'KeyId', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
        { verb: 'authenticates', target: 'application', joinMode: 'unified',
          relationship: 'authenticates_to', reverse: true, sourceField: 'KeyId', targetField: 'Id',
          targetDisplayField: 'DisplayName',
          edgeColumns: [{ field: 'weight', alias: 'Weight', label: 'Weight' }] },
    ],
    'auth-event': [
        { verb: 'authenticates', target: 'user-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName' },
        { verb: 'authenticates', target: 'service-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName' },
        { verb: 'targets app', target: 'application', joinMode: 'event',
          eventJoinField: 'TargetAppId', targetField: 'AppId', targetDisplayField: 'DisplayName' },
    ],
    'auth-failure': [
        { verb: 'authenticates', target: 'user-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName' },
        { verb: 'authenticates', target: 'service-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName' },
        { verb: 'targets app', target: 'application', joinMode: 'event',
          eventJoinField: 'TargetAppId', targetField: 'AppId', targetDisplayField: 'DisplayName' },
    ],
    'auth-suspicious': [
        { verb: 'authenticates', target: 'user-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName' },
        { verb: 'authenticates', target: 'service-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName' },
        { verb: 'targets app', target: 'application', joinMode: 'event',
          eventJoinField: 'TargetAppId', targetField: 'AppId', targetDisplayField: 'DisplayName' },
    ],
    'audit-event': [
        { verb: 'performed by', target: 'user-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName',
          eventEnrichKql: '| join kind=leftouter (LatestUsers | project _upn=UserPrincipalName, _uid=Id) on $left.ActorUsername == $right._upn | extend ActorUserId = iff(isnotempty(ActorUserId), ActorUserId, coalesce(_uid, "")) | project-away _upn, _uid' },
    ],
    'audit-change': [
        { verb: 'performed by', target: 'user-account', joinMode: 'event',
          eventJoinField: 'ActorUserId', targetField: 'Id', targetDisplayField: 'DisplayName',
          eventEnrichKql: '| join kind=leftouter (LatestUsers | project _upn=UserPrincipalName, _uid=Id) on $left.ActorUsername == $right._upn | extend ActorUserId = iff(isnotempty(ActorUserId), ActorUserId, coalesce(_uid, "")) | project-away _upn, _uid' },
    ],
},

// Identity types that get auto-generated RBAC edges to all resource types
_rbacSourceTypes: ['user-account', 'group', 'service-account'],

};
