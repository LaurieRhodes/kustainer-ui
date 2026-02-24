package harvester

import (
	"strings"
	"testing"
)

func TestBuildUnifiedEdgesKQL(t *testing.T) {
	kql := buildUnifiedEdgesKQL()

	// Must start with function declaration
	if !strings.HasPrefix(kql, ".create-or-alter function UnifiedEdges()") {
		t.Error("Missing function declaration prefix")
	}

	// Must contain the preamble
	if !strings.Contains(kql, "_spLookup") {
		t.Error("Missing _spLookup preamble")
	}

	// Must contain all 15 edge fragments
	expectedRelationships := []string{
		`"member_of"`, `"assigned_role"`, `"owns"`,
		`"consents_to"`, `"delegates_to"`, `"authenticates_to"`,
		`"scope_contains"`, `"uses_identity"`,
		"NetworkEdges()", "PropertyReferenceEdges()",
	}
	for _, r := range expectedRelationships {
		if !strings.Contains(kql, r) {
			t.Errorf("Missing expected content: %s", r)
		}
	}

	// Must end with closing brace
	if !strings.HasSuffix(strings.TrimSpace(kql), "}") {
		t.Error("Missing closing brace")
	}

	t.Logf("UnifiedEdges KQL: %d chars, %d fragments", len(kql), len(azureEdgeFragments))
}

func TestBuildUnifiedNodesKQL(t *testing.T) {
	kql := buildUnifiedNodesKQL()

	if !strings.HasPrefix(kql, ".create-or-alter function UnifiedNodes()") {
		t.Error("Missing function declaration prefix")
	}

	// Must contain all key object types
	expectedTypes := []string{
		`"User"`, `"Group"`, `"ServicePrincipal"`, `"Application"`,
		`"ResourceGroup"`, `"RoleDefinition"`, `"DirectoryRole"`,
		`"Credential"`, `"ConditionalAccessPolicy"`, `"ManagementGroup"`,
		`"Subscription"`, `"Subnet"`, `"ExposedEndpoint"`,
		`"PrivilegedIdentity"`, `"ServiceIdentity"`, `"ExternalIdentity"`,
	}
	for _, ot := range expectedTypes {
		if !strings.Contains(kql, ot) {
			t.Errorf("Missing expected object_type: %s", ot)
		}
	}

	if !strings.HasSuffix(strings.TrimSpace(kql), "}") {
		t.Error("Missing closing brace")
	}

	t.Logf("UnifiedNodes KQL: %d chars, %d fragments", len(kql), len(azureNodeFragments))
}

func TestBuildWithExtraFragments(t *testing.T) {
	extra := `   (TestTable | project source="a", target="b", relationship="test_rel", plane="test", weight=real(0.5), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

	kql := buildUnifiedEdgesKQL(extra)

	if !strings.Contains(kql, "test_rel") {
		t.Error("Extra fragment not included in assembled KQL")
	}

	// Azure fragments should still be present
	if !strings.Contains(kql, `"member_of"`) {
		t.Error("Azure fragments missing after adding extra")
	}
}

func TestFragmentCounts(t *testing.T) {
	if len(azureEdgeFragments) != 15 {
		t.Errorf("Expected 15 edge fragments, got %d", len(azureEdgeFragments))
	}
	if len(azureNodeFragments) != 17 {
		t.Errorf("Expected 17 node fragments, got %d", len(azureNodeFragments))
	}
}
