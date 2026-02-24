package harvester

import (
	"testing"
)

func TestEmbeddedSchemas(t *testing.T) {
	schemas := ListBuiltinSchemas()
	t.Logf("Built-in schemas: %d", len(schemas))
	if len(schemas) == 0 {
		t.Fatal("No built-in schemas found")
	}
	for i, s := range schemas {
		if i < 5 {
			t.Logf("  %s: raw=%s final=%s builtin=%v fn=%v policy=%v", s.Name, s.RawTable, s.FinalTable, s.Builtin, s.HasFunction, s.HasPolicy)
		}
	}

	content, ok := GetBuiltinSchema("SigninLogs")
	t.Logf("Direct read SigninLogs: found=%v len=%d", ok, len(content))
	if !ok {
		t.Fatal("Could not read SigninLogs schema")
	}
}

func TestContainerSchemaMatching(t *testing.T) {
	cases := []struct {
		container string
		schema    string
	}{
		// Standard diagnostic settings
		{"insights-logs-signinlogs", "SigninLogs"},
		{"insights-logs-auditlogs", "AuditLogs"},
		// Advanced hunting streaming
		{"insights-logs-advancedhunting-alertevidence", "AlertEvidence"},
		{"insights-logs-advancedhunting-deviceevents", "DeviceEvents"},
		{"insights-logs-advancedhunting-emailevents", "EmailEvents"},
		{"insights-logs-advancedhunting-identityinfo", "IdentityInfo"},
		// Analytics monitoring
		{"am-cloudappevents", "CloudAppEvents"},
		{"am-officeactivity", "OfficeActivity"},
		{"am-threatintelindicators", "ThreatIntelligenceIndicator"},
		{"am-watchlist", "Watchlist"},
		// Microsoft variant
		{"insights-logs-microsoftserviceprincipalsigninlogs", "AADServicePrincipalSignInLogs"},
		// Fuzzy fallback (no explicit map entry needed)
		{"insights-logs-behavioranalytics", "BehaviorAnalytics"},
	}

	for _, tc := range cases {
		name, matched := MatchContainerSchema(tc.container)
		if !matched {
			t.Errorf("Container %q: expected match to %q, got no match", tc.container, tc.schema)
		} else if name != tc.schema {
			t.Errorf("Container %q: expected %q, got %q", tc.container, tc.schema, name)
		}
	}
}
