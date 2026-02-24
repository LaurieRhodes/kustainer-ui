package harvester

import (
	"os"
	"testing"
)

// TestPluginSchemaDiscovery verifies that plugin schemas are discoverable
// through the catalogue, schema listing, and content resolution paths.
func TestPluginSchemaDiscovery(t *testing.T) {
	dir := t.TempDir()
	ps, err := NewPluginStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Install sample plugin
	f, err := os.Open("/tmp/aws-iam-0.2.0.zip")
	if err != nil {
		t.Skipf("Sample plugin not found: %v", err)
	}
	defer f.Close()
	stat, _ := f.Stat()

	plugin, err := ps.InstallFromZip(f, stat.Size())
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	// 1. SchemaNames populated
	if len(plugin.SchemaNames) != 3 {
		t.Errorf("Expected 3 schema names, got %d: %v", len(plugin.SchemaNames), plugin.SchemaNames)
	}
	t.Logf("Schema names: %v", plugin.SchemaNames)

	// 2. AllSchemasInfo returns parsed schemas
	infos := ps.AllSchemasInfo()
	if len(infos) != 3 {
		t.Errorf("Expected 3 schema infos, got %d", len(infos))
	}
	for _, info := range infos {
		if info.PluginID != "aws-iam" {
			t.Errorf("Expected plugin_id 'aws-iam', got '%s'", info.PluginID)
		}
		if info.Category != "aws-iam" {
			t.Errorf("Expected category 'aws-iam', got '%s'", info.Category)
		}
		t.Logf("  Schema: %s (raw=%s final=%s func=%v policy=%v)",
			info.Name, info.RawTable, info.FinalTable, info.HasFunction, info.HasPolicy)
	}

	// 3. GetPluginSchemaContent resolves by name
	content, ok := ps.GetPluginSchemaContent("AWSIAMUsers")
	if !ok {
		t.Error("GetPluginSchemaContent('AWSIAMUsers') returned false")
	}
	if len(content) < 100 {
		t.Errorf("Schema content too short: %d chars", len(content))
	}

	// Case insensitive
	_, ok = ps.GetPluginSchemaContent("awsiamusers")
	if !ok {
		t.Error("GetPluginSchemaContent should be case-insensitive")
	}

	// Not found
	_, ok = ps.GetPluginSchemaContent("NonExistentSchema")
	if ok {
		t.Error("GetPluginSchemaContent should return false for unknown schemas")
	}

	// 4. PluginSchemaCategories
	cats := ps.PluginSchemaCategories()
	if len(cats) != 1 {
		t.Fatalf("Expected 1 plugin category, got %d", len(cats))
	}
	if cats[0].ID != "aws-iam" {
		t.Errorf("Expected category ID 'aws-iam', got '%s'", cats[0].ID)
	}
	if cats[0].Label != "AWS IAM" {
		t.Errorf("Expected label 'AWS IAM', got '%s'", cats[0].Label)
	}
	if len(cats[0].Schemas) != 3 {
		t.Errorf("Expected 3 schemas in category, got %d", len(cats[0].Schemas))
	}
	t.Logf("Plugin category: %s (%s) — %d schemas", cats[0].ID, cats[0].Label, len(cats[0].Schemas))
}

// TestPluginContainerMappings verifies that plugin container_mappings
// are returned and used for blob container auto-discovery.
func TestPluginContainerMappings(t *testing.T) {
	dir := t.TempDir()
	ps, err := NewPluginStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	f, err := os.Open("/tmp/aws-iam-0.2.0.zip")
	if err != nil {
		t.Skipf("Sample plugin not found: %v", err)
	}
	defer f.Close()
	stat, _ := f.Stat()

	if _, err := ps.InstallFromZip(f, stat.Size()); err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	// 1. AllContainerMappings
	mappings := ps.AllContainerMappings()
	if len(mappings) != 2 {
		t.Errorf("Expected 2 container mappings, got %d: %v", len(mappings), mappings)
	}
	if mappings["aws-cloudtrail-logs"] != "AWSCloudTrailEvents" {
		t.Errorf("Expected 'aws-cloudtrail-logs' → 'AWSCloudTrailEvents', got '%s'", mappings["aws-cloudtrail-logs"])
	}
	t.Logf("Container mappings: %v", mappings)

	// 2. MatchContainerSchemaWithPlugins — built-in still works
	if name, ok := MatchContainerSchemaWithPlugins("insights-logs-signinlogs", nil); !ok || name != "SigninLogs" {
		t.Errorf("Built-in match failed: got %s, %v", name, ok)
	}

	// 3. MatchContainerSchemaWithPlugins — plugin mapping works
	if name, ok := MatchContainerSchemaWithPlugins("aws-cloudtrail-logs", ps); !ok || name != "AWSCloudTrailEvents" {
		t.Errorf("Plugin container match failed: got %s, %v", name, ok)
	}

	// 4. Unknown container returns false
	if _, ok := MatchContainerSchemaWithPlugins("completely-unknown-container", ps); ok {
		t.Error("Should not match unknown container")
	}
}

// TestPluginSchemaContentResolution verifies the WithPlugins content
// resolution chain: user → built-in → plugin.
func TestPluginSchemaContentResolution(t *testing.T) {
	dir := t.TempDir()
	ps, err := NewPluginStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	f, err := os.Open("/tmp/aws-iam-0.2.0.zip")
	if err != nil {
		t.Skipf("Sample plugin not found: %v", err)
	}
	defer f.Close()
	stat, _ := f.Stat()

	if _, err := ps.InstallFromZip(f, stat.Size()); err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	// 1. Built-in schema resolves without plugin (normal path)
	content, err := GetSchemaContentWithPlugins(dir, "SigninLogs", nil)
	if err != nil {
		t.Errorf("Built-in schema should resolve: %v", err)
	}
	if len(content) == 0 {
		t.Error("Built-in schema content should not be empty")
	}

	// 2. Plugin schema resolves via WithPlugins
	content, err = GetSchemaContentWithPlugins(dir, "AWSIAMRoles", ps)
	if err != nil {
		t.Fatalf("Plugin schema should resolve: %v", err)
	}
	if len(content) < 50 {
		t.Errorf("Plugin schema content too short: %d", len(content))
	}
	t.Logf("Resolved AWSIAMRoles: %d chars", len(content))

	// 3. Plugin schema does NOT resolve without plugin store
	_, err = GetSchemaContentWithPlugins(dir, "AWSIAMRoles", nil)
	if err == nil {
		t.Error("Plugin schema should not resolve without plugin store")
	}

	// 4. Unknown schema fails everywhere
	_, err = GetSchemaContentWithPlugins(dir, "TotallyFakeSchema", ps)
	if err == nil {
		t.Error("Unknown schema should fail")
	}
}

// TestPluginSchemaCatalogueMerge verifies that plugin categories appear
// alongside built-in categories.
func TestPluginSchemaCatalogueMerge(t *testing.T) {
	dir := t.TempDir()
	ps, err := NewPluginStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Catalogue without plugins
	builtinCats := GetSchemaCatalogueWithPlugins(nil)
	builtinCount := len(builtinCats)
	t.Logf("Built-in categories: %d", builtinCount)

	// Install plugin
	f, err := os.Open("/tmp/aws-iam-0.2.0.zip")
	if err != nil {
		t.Skipf("Sample plugin not found: %v", err)
	}
	defer f.Close()
	stat, _ := f.Stat()

	if _, err := ps.InstallFromZip(f, stat.Size()); err != nil {
		t.Fatal(err)
	}

	// Catalogue with plugins
	allCats := GetSchemaCatalogueWithPlugins(ps)
	if len(allCats) != builtinCount+1 {
		t.Errorf("Expected %d categories (builtin + 1 plugin), got %d", builtinCount+1, len(allCats))
	}

	// Last category should be the plugin
	last := allCats[len(allCats)-1]
	if last.ID != "aws-iam" {
		t.Errorf("Expected last category 'aws-iam', got '%s'", last.ID)
	}
	t.Logf("Merged catalogue: %d categories (%d built-in + 1 plugin)", len(allCats), builtinCount)
}
