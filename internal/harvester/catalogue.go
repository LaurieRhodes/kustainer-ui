package harvester

import (
	"embed"
	"path/filepath"
	"strings"
)

//go:embed schemas/*.kql
var embeddedSchemas embed.FS

// ─── Schema Categories ───────────────────────────────────────────────

// SchemaCategory groups related schemas for UI presentation.
type SchemaCategory struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	Description string       `json:"description"`
	Schemas     []SchemaInfo `json:"schemas"`
}

var schemaCategories = []struct {
	ID          string
	Label       string
	Description string
	Prefixes    []string // schema name prefixes that belong to this category
}{
	{
		ID:          "entra-id",
		Label:       "Entra ID (Azure AD)",
		Description: "Sign-in logs, audit logs, provisioning, risk events, and identity data",
		Prefixes:    []string{"Signin", "AuditLogs", "AAD", "Identity"},
	},
	{
		ID:          "defender-xdr",
		Label:       "Microsoft Defender XDR",
		Description: "Device, email, alert, and cloud app security events",
		Prefixes:    []string{"Device", "Email", "Alert", "CloudApp", "UrlClick"},
	},
	{
		ID:          "asim",
		Label:       "ASIM (Normalised)",
		Description: "Advanced Security Information Model normalised tables",
		Prefixes:    []string{"ASim"},
	},
	{
		ID:          "sentinel",
		Label:       "Microsoft Sentinel",
		Description: "Security alerts, incidents, syslog, Windows events, and analytics",
		Prefixes: []string{
			"Security", "CommonSecurity", "Syslog", "WindowsEvent",
			"Anomalies", "Behavior", "Hunting", "ThreatIntelligence",
			"Watchlist", "Confidential", "OfficeActivity", "UserPeer",
			"AzureActivity", "MicrosoftGraph", "DnsAudit",
		},
	},
	{
		ID:          "aws",
		Label:       "Amazon Web Services",
		Description: "CloudTrail, CloudWatch, GuardDuty, and VPC Flow logs",
		Prefixes:    []string{"AWS"},
	},
}

// ─── Container-to-Schema Mapping ─────────────────────────────────────

// ContainerSchemaMap maps Azure diagnostic log container names to schema names.
// Container names are lowercase; schema names match the .kql file (PascalCase).
var ContainerSchemaMap = map[string]string{
	// Entra ID
	"insights-logs-signinlogs":                          "SigninLogs",
	"insights-logs-auditlogs":                           "AuditLogs",
	"insights-logs-noninteractiveusersigninlogs":        "AADNonInteractiveUserSignInLogs",
	"insights-logs-managedidentitysigninlogs":           "AADManagedIdentitySignInLogs",
	"insights-logs-serviceprincipalsigninlogs":          "AADServicePrincipalSignInLogs",
	"insights-logs-microsoftserviceprincipalsigninlogs": "AADServicePrincipalSignInLogs",
	"insights-logs-provisioninglogs":                    "AADProvisioningLogs",
	"insights-logs-riskyusers":                          "AADRiskyUsers",
	"insights-logs-userriskevents":                      "AADUserRiskEvents",
	"insights-logs-microsoftgraphactivitylogs":          "MicrosoftGraphActivityLogs",

	// Azure platform
	"insights-activity-logs":      "AzureActivity",
	"insights-logs-azureactivity": "AzureActivity",

	// Sentinel / Security
	"insights-logs-securityalert":     "SecurityAlert",
	"insights-logs-securityevent":     "SecurityEvent",
	"insights-logs-securityincident":  "SecurityIncident",
	"insights-logs-commonsecuritylog": "CommonSecurityLog",
	"insights-logs-syslog":            "Syslog",
	"insights-logs-windowsevent":      "WindowsEvent",

	// Defender XDR (diagnostic settings export)
	"insights-logs-cloudappevents":            "CloudAppEvents",
	"insights-logs-deviceevents":              "DeviceEvents",
	"insights-logs-devicefileevents":          "DeviceFileEvents",
	"insights-logs-deviceimageloadevents":     "DeviceImageLoadEvents",
	"insights-logs-devicelogonevents":         "DeviceLogonEvents",
	"insights-logs-devicenetworkevents":       "DeviceNetworkEvents",
	"insights-logs-devicenetworkinfo":         "DeviceNetworkInfo",
	"insights-logs-deviceprocessevents":       "DeviceProcessEvents",
	"insights-logs-deviceregistryevents":      "DeviceRegistryEvents",
	"insights-logs-deviceinfo":                "DeviceInfo",
	"insights-logs-devicefilecertificateinfo": "DeviceFileCertificateInfo",
	"insights-logs-emailevents":               "EmailEvents",
	"insights-logs-emailattachmentinfo":       "EmailAttachmentInfo",
	"insights-logs-emailpostdeliveryevents":   "EmailPostDeliveryEvents",
	"insights-logs-emailurlinfo":              "EmailUrlInfo",
	"insights-logs-alertinfo":                 "AlertInfo",
	"insights-logs-alertevidence":             "AlertEvidence",
	"insights-logs-urlclickevents":            "UrlClickEvents",
	"insights-logs-officeactivity":            "OfficeActivity",

	// Defender XDR (advanced hunting streaming export)
	"insights-logs-advancedhunting-alertevidence":             "AlertEvidence",
	"insights-logs-advancedhunting-alertinfo":                 "AlertInfo",
	"insights-logs-advancedhunting-cloudappevents":            "CloudAppEvents",
	"insights-logs-advancedhunting-deviceevents":              "DeviceEvents",
	"insights-logs-advancedhunting-devicefilecertificateinfo": "DeviceFileCertificateInfo",
	"insights-logs-advancedhunting-devicefileevents":          "DeviceFileEvents",
	"insights-logs-advancedhunting-deviceimageloadevents":     "DeviceImageLoadEvents",
	"insights-logs-advancedhunting-deviceinfo":                "DeviceInfo",
	"insights-logs-advancedhunting-devicelogonevents":         "DeviceLogonEvents",
	"insights-logs-advancedhunting-devicenetworkevents":       "DeviceNetworkEvents",
	"insights-logs-advancedhunting-devicenetworkinfo":         "DeviceNetworkInfo",
	"insights-logs-advancedhunting-deviceprocessevents":       "DeviceProcessEvents",
	"insights-logs-advancedhunting-deviceregistryevents":      "DeviceRegistryEvents",
	"insights-logs-advancedhunting-emailattachmentinfo":       "EmailAttachmentInfo",
	"insights-logs-advancedhunting-emailevents":               "EmailEvents",
	"insights-logs-advancedhunting-emailpostdeliveryevents":   "EmailPostDeliveryEvents",
	"insights-logs-advancedhunting-emailurlinfo":              "EmailUrlInfo",
	"insights-logs-advancedhunting-identityinfo":              "IdentityInfo",
	"insights-logs-advancedhunting-urlclickevents":            "UrlClickEvents",

	// Analytics monitoring export (am- prefix)
	"am-cloudappevents":        "CloudAppEvents",
	"am-officeactivity":        "OfficeActivity",
	"am-threatintelindicators": "ThreatIntelligenceIndicator",
	"am-userpeeranalytics":     "UserPeerAnalytics",
	"am-watchlist":             "Watchlist",

	// Identity (Defender for Identity)
	"insights-logs-identitydirectoryevents": "IdentityDirectoryEvents",
	"insights-logs-identitylogonevents":     "IdentityLogonEvents",
	"insights-logs-identityqueryevents":     "IdentityQueryEvents",

	// DNS
	"insights-logs-dnsauditevents": "DnsAuditEvents",
}

// ─── Catalogue Functions ─────────────────────────────────────────────

// ListBuiltinSchemas returns all embedded schema files as SchemaInfo.
func ListBuiltinSchemas() []SchemaInfo {
	entries, err := embeddedSchemas.ReadDir("schemas")
	if err != nil {
		return nil
	}

	var schemas []SchemaInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".kql") {
			continue
		}
		content, err := embeddedSchemas.ReadFile(filepath.Join("schemas", e.Name()))
		if err != nil {
			continue
		}
		info := parseSchema(e.Name(), string(content))
		info.Builtin = true
		schemas = append(schemas, *info)
	}
	return schemas
}

// GetBuiltinSchema returns the content of a built-in schema by name.
// Name can be with or without .kql extension.
func GetBuiltinSchema(name string) (string, bool) {
	if !strings.HasSuffix(strings.ToLower(name), ".kql") {
		name = name + ".kql"
	}
	content, err := embeddedSchemas.ReadFile(filepath.Join("schemas", name))
	if err != nil {
		return "", false
	}
	return string(content), true
}

// GetBuiltinSchemaInfo returns parsed metadata for a built-in schema.
func GetBuiltinSchemaInfo(name string) (*SchemaInfo, bool) {
	content, ok := GetBuiltinSchema(name)
	if !ok {
		return nil, false
	}
	if !strings.HasSuffix(strings.ToLower(name), ".kql") {
		name = name + ".kql"
	}
	info := parseSchema(name, content)
	info.Builtin = true
	return info, true
}

// GetSchemaCatalogue returns all built-in schemas organised by category.
func GetSchemaCatalogue() []SchemaCategory {
	allSchemas := ListBuiltinSchemas()

	assigned := make(map[string]bool)
	var categories []SchemaCategory

	for _, cat := range schemaCategories {
		sc := SchemaCategory{
			ID:          cat.ID,
			Label:       cat.Label,
			Description: cat.Description,
		}
		for _, schema := range allSchemas {
			for _, prefix := range cat.Prefixes {
				if strings.HasPrefix(schema.Name, prefix) && !assigned[schema.Name] {
					sc.Schemas = append(sc.Schemas, schema)
					assigned[schema.Name] = true
					break
				}
			}
		}
		if len(sc.Schemas) > 0 {
			categories = append(categories, sc)
		}
	}

	// Catch uncategorised
	var uncategorised []SchemaInfo
	for _, schema := range allSchemas {
		if !assigned[schema.Name] {
			uncategorised = append(uncategorised, schema)
		}
	}
	if len(uncategorised) > 0 {
		categories = append(categories, SchemaCategory{
			ID:          "other",
			Label:       "Other",
			Description: "Additional security tables",
			Schemas:     uncategorised,
		})
	}

	return categories
}

// MatchContainerSchema returns the built-in schema name for a container, if known.
func MatchContainerSchema(containerName string) (schemaName string, matched bool) {
	// Exact match
	name, ok := ContainerSchemaMap[strings.ToLower(containerName)]
	if ok {
		return name, true
	}

	// Fuzzy: strip known prefixes, match against schema file names
	stripped := strings.ToLower(containerName)
	for _, prefix := range []string{
		"insights-logs-advancedhunting-",
		"insights-logs-",
		"insights-activity-",
		"am-",
	} {
		stripped = strings.TrimPrefix(stripped, prefix)
	}

	entries, err := embeddedSchemas.ReadDir("schemas")
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		schemaBase := strings.TrimSuffix(e.Name(), ".kql")
		if strings.EqualFold(stripped, schemaBase) {
			return schemaBase, true
		}
	}

	return "", false
}

// GetSchemaCatalogueWithPlugins returns the built-in catalogue plus plugin categories.
func GetSchemaCatalogueWithPlugins(ps *PluginStore) []SchemaCategory {
	categories := GetSchemaCatalogue()
	if ps != nil {
		categories = append(categories, ps.PluginSchemaCategories()...)
	}
	return categories
}
