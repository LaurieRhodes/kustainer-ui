package harvester

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// createTestPluginZip builds a minimal plugin zip in memory.
func createTestPluginZip(t *testing.T, manifest PluginManifest, schemas, nodes, edges []string, uiTypes json.RawMessage) *bytes.Reader {
	t.Helper()

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)

	// manifest.json
	mw, _ := zw.Create("manifest.json")
	json.NewEncoder(mw).Encode(manifest)

	// schemas/
	for i, s := range schemas {
		w, _ := zw.Create("schemas/" + schemaFileName(i) + ".kql")
		w.Write([]byte(s))
	}

	// nodes/
	for i, n := range nodes {
		w, _ := zw.Create("nodes/" + nodeFileName(i) + ".kql")
		w.Write([]byte(n))
	}

	// edges/
	for i, e := range edges {
		w, _ := zw.Create("edges/" + edgeFileName(i) + ".kql")
		w.Write([]byte(e))
	}

	// ui/types.json
	if len(uiTypes) > 0 {
		w, _ := zw.Create("ui/types.json")
		w.Write(uiTypes)
	}

	zw.Close()
	return bytes.NewReader(buf.Bytes())
}

func schemaFileName(i int) string { return "schema_" + string(rune('a'+i)) }
func nodeFileName(i int) string   { return "010_node_" + string(rune('a'+i)) }
func edgeFileName(i int) string   { return "010_edge_" + string(rune('a'+i)) }

func TestPluginInstallAndUninstall(t *testing.T) {
	tmpDir := t.TempDir()

	store, err := NewPluginStore(tmpDir)
	if err != nil {
		t.Fatalf("NewPluginStore: %v", err)
	}

	manifest := PluginManifest{
		ID:       "test-aws",
		Name:     "Test AWS Plugin",
		Version:  "0.1.0",
		Platform: "aws",
	}

	nodeKQL := `   (TestAWSUsers | project id=Arn, tier="T1", plane="identity", object_type="AWSIAMUser", label=UserName, source_table="AWSIAMUsers", properties=dynamic({}))`
	edgeKQL := `   (TestAWSRoleBindings | project source=UserArn, target=RoleArn, relationship="assumes_role", plane="identity", weight=real(0.8), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`

	reader := createTestPluginZip(t, manifest,
		[]string{".create-merge table TestAWSUsers(Arn:string, UserName:string)"},
		[]string{nodeKQL},
		[]string{edgeKQL},
		json.RawMessage(`{"categories":{}}`),
	)

	// Install
	plugin, err := store.InstallFromZip(reader, int64(reader.Len()))
	if err != nil {
		t.Fatalf("InstallFromZip: %v", err)
	}

	if plugin.Manifest.ID != "test-aws" {
		t.Errorf("Expected plugin ID 'test-aws', got '%s'", plugin.Manifest.ID)
	}

	// Verify loaded content
	if len(plugin.Schemas) != 1 {
		t.Errorf("Expected 1 schema, got %d", len(plugin.Schemas))
	}
	if len(plugin.NodeFragments) != 1 {
		t.Errorf("Expected 1 node fragment, got %d", len(plugin.NodeFragments))
	}
	if len(plugin.EdgeFragments) != 1 {
		t.Errorf("Expected 1 edge fragment, got %d", len(plugin.EdgeFragments))
	}

	// Verify in store
	plugins := store.List()
	if len(plugins) != 1 {
		t.Fatalf("Expected 1 plugin in store, got %d", len(plugins))
	}

	// Verify fragments are accessible
	nodeFrags := store.AllNodeFragments()
	if len(nodeFrags) != 1 || !strings.Contains(nodeFrags[0], "AWSIAMUser") {
		t.Error("Plugin node fragment not returned by AllNodeFragments")
	}
	edgeFrags := store.AllEdgeFragments()
	if len(edgeFrags) != 1 || !strings.Contains(edgeFrags[0], "assumes_role") {
		t.Error("Plugin edge fragment not returned by AllEdgeFragments")
	}

	// Verify on-disk structure
	pluginDir := filepath.Join(tmpDir, "plugins", "test-aws")
	if _, err := os.Stat(filepath.Join(pluginDir, "manifest.json")); err != nil {
		t.Error("manifest.json not on disk")
	}

	// Uninstall
	if err := store.Uninstall("test-aws"); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if len(store.List()) != 0 {
		t.Error("Plugin still in store after uninstall")
	}
	if _, err := os.Stat(pluginDir); !os.IsNotExist(err) {
		t.Error("Plugin directory still on disk after uninstall")
	}
}

func TestPluginPersistence(t *testing.T) {
	tmpDir := t.TempDir()

	// Install a plugin
	store1, _ := NewPluginStore(tmpDir)
	manifest := PluginManifest{ID: "persist-test", Name: "Persist", Version: "1.0.0"}
	reader := createTestPluginZip(t, manifest, nil, []string{"(T | project id='a', tier='T1', plane='x', object_type='Y', label='z', source_table='T', properties=dynamic({}))"}, nil, nil)
	store1.InstallFromZip(reader, int64(reader.Len()))

	// Reload from disk
	store2, _ := NewPluginStore(tmpDir)
	plugins := store2.List()
	if len(plugins) != 1 {
		t.Fatalf("Expected 1 plugin after reload, got %d", len(plugins))
	}
	if plugins[0].Manifest.ID != "persist-test" {
		t.Errorf("Wrong plugin ID after reload: %s", plugins[0].Manifest.ID)
	}
	if len(plugins[0].NodeFragments) != 1 {
		t.Error("Node fragments not persisted across reload")
	}
}

func TestPluginFragmentInjection(t *testing.T) {
	tmpDir := t.TempDir()
	store, _ := NewPluginStore(tmpDir)

	// Install a plugin with known fragments
	manifest := PluginManifest{ID: "inject-test", Name: "Inject", Version: "1.0.0"}
	nodeKQL := `   (AWSNodes | project id="aws1", tier="T1", plane="identity", object_type="AWSUser", label="test", source_table="AWSNodes", properties=dynamic({}))`
	edgeKQL := `   (AWSEdges | project source="a", target="b", relationship="aws_rel", plane="identity", weight=real(0.5), temporal=dynamic(null), attack_phase="", controls=dynamic([]), evidence=dynamic([]))`
	reader := createTestPluginZip(t, manifest, nil, []string{nodeKQL}, []string{edgeKQL}, nil)
	store.InstallFromZip(reader, int64(reader.Len()))

	// Build assembled functions with plugin fragments
	nodesKQL := buildUnifiedNodesKQL(store.AllNodeFragments()...)
	edgesKQL := buildUnifiedEdgesKQL(store.AllEdgeFragments()...)

	// Azure fragments still present
	if !strings.Contains(nodesKQL, `"User"`) {
		t.Error("Azure User node missing from assembled UnifiedNodes")
	}
	if !strings.Contains(edgesKQL, `"member_of"`) {
		t.Error("Azure member_of edge missing from assembled UnifiedEdges")
	}

	// Plugin fragments injected
	if !strings.Contains(nodesKQL, `"AWSUser"`) {
		t.Error("Plugin AWSUser node missing from assembled UnifiedNodes")
	}
	if !strings.Contains(edgesKQL, `"aws_rel"`) {
		t.Error("Plugin aws_rel edge missing from assembled UnifiedEdges")
	}

	t.Logf("Assembled UnifiedNodes: %d chars (with plugin)", len(nodesKQL))
	t.Logf("Assembled UnifiedEdges: %d chars (with plugin)", len(edgesKQL))
}

func TestPluginManifestValidation(t *testing.T) {
	tmpDir := t.TempDir()
	store, _ := NewPluginStore(tmpDir)

	// Missing ID
	reader := createTestPluginZip(t, PluginManifest{Name: "No ID"}, nil, nil, nil, nil)
	_, err := store.InstallFromZip(reader, int64(reader.Len()))
	if err == nil || !strings.Contains(err.Error(), "id is required") {
		t.Errorf("Expected ID validation error, got: %v", err)
	}

	// Missing Name
	reader = createTestPluginZip(t, PluginManifest{ID: "no-name"}, nil, nil, nil, nil)
	_, err = store.InstallFromZip(reader, int64(reader.Len()))
	if err == nil || !strings.Contains(err.Error(), "name is required") {
		t.Errorf("Expected Name validation error, got: %v", err)
	}
}

func TestPluginUpgrade(t *testing.T) {
	tmpDir := t.TempDir()
	store, _ := NewPluginStore(tmpDir)

	// Install v1
	m1 := PluginManifest{ID: "upgrade-test", Name: "Upgrade", Version: "1.0.0"}
	r1 := createTestPluginZip(t, m1, nil, []string{"(T1 | project id='a', tier='T1', plane='x', object_type='V1', label='z', source_table='T', properties=dynamic({}))"}, nil, nil)
	store.InstallFromZip(r1, int64(r1.Len()))

	if p, _ := store.Get("upgrade-test"); p.Manifest.Version != "1.0.0" {
		t.Fatal("v1 not installed")
	}

	// Install v2 (overwrites)
	m2 := PluginManifest{ID: "upgrade-test", Name: "Upgrade", Version: "2.0.0"}
	r2 := createTestPluginZip(t, m2, nil, []string{"(T2 | project id='b', tier='T1', plane='x', object_type='V2', label='z', source_table='T', properties=dynamic({}))"}, nil, nil)
	store.InstallFromZip(r2, int64(r2.Len()))

	p, ok := store.Get("upgrade-test")
	if !ok || p.Manifest.Version != "2.0.0" {
		t.Error("v2 not installed after upgrade")
	}
	if len(p.NodeFragments) != 1 || !strings.Contains(p.NodeFragments[0], "V2") {
		t.Error("v2 fragments not loaded")
	}
}
