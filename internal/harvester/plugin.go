package harvester

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ═══════════════════════════════════════════════════════════════════════
// Plugin System — manages installable platform plugins that contribute
// schemas, node/edge fragments, and UI type metadata to the security graph.
//
// Plugins are zip files containing a manifest.json and KQL files.
// See docs/engineering/PLUGIN_ARCHITECTURE.md for the full design.
// ═══════════════════════════════════════════════════════════════════════

// PluginManifest describes a plugin's identity and capabilities.
type PluginManifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Platform    string `json:"platform"`
	Description string `json:"description"`
	Author      string `json:"author,omitempty"`
	MinVersion  string `json:"min_app_version,omitempty"`

	SchemaCategory    *PluginCategory   `json:"schema_category,omitempty"`
	RequiredTables    []string          `json:"required_tables,omitempty"`
	ConflictsWith     []string          `json:"conflicts_with,omitempty"`
	ContainerMappings map[string]string `json:"container_mappings,omitempty"` // blob container name → schema name
}

// PluginCategory groups plugin schemas in the catalogue.
type PluginCategory struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// Plugin represents an installed plugin with all its loaded content.
type Plugin struct {
	Manifest      PluginManifest  `json:"manifest"`
	Schemas       []string        `json:"-"` // Raw .kql file contents
	SchemaNames   []string        `json:"-"` // Schema file names (without .kql extension)
	NodeFragments []string        `json:"-"` // KQL union arms for UnifiedNodes
	EdgeFragments []string        `json:"-"` // KQL union arms for UnifiedEdges
	Functions     []string        `json:"-"` // Standalone stored function definitions
	UITypes       json.RawMessage `json:"ui_types,omitempty"`
	InstalledAt   time.Time       `json:"installed_at"`
	Dir           string          `json:"dir"` // On-disk directory path
}

// PluginInfo is the safe view returned to the UI.
type PluginInfo struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Version        string          `json:"version"`
	Platform       string          `json:"platform"`
	Description    string          `json:"description"`
	Author         string          `json:"author,omitempty"`
	InstalledAt    string          `json:"installed_at"`
	SchemaCount    int             `json:"schema_count"`
	NodeFragCount  int             `json:"node_fragment_count"`
	EdgeFragCount  int             `json:"edge_fragment_count"`
	FunctionCount  int             `json:"function_count"`
	UITypes        json.RawMessage `json:"ui_types,omitempty"`
	SchemaCategory *PluginCategory `json:"schema_category,omitempty"`
}

// ToInfo converts a Plugin to a UI-safe PluginInfo.
func (p *Plugin) ToInfo() PluginInfo {
	return PluginInfo{
		ID:             p.Manifest.ID,
		Name:           p.Manifest.Name,
		Version:        p.Manifest.Version,
		Platform:       p.Manifest.Platform,
		Description:    p.Manifest.Description,
		Author:         p.Manifest.Author,
		InstalledAt:    p.InstalledAt.Format(time.RFC3339),
		SchemaCount:    len(p.Schemas),
		NodeFragCount:  len(p.NodeFragments),
		EdgeFragCount:  len(p.EdgeFragments),
		FunctionCount:  len(p.Functions),
		UITypes:        p.UITypes,
		SchemaCategory: p.Manifest.SchemaCategory,
	}
}

// PluginStore manages installed plugins on disk.
type PluginStore struct {
	mu      sync.RWMutex
	plugins map[string]*Plugin
	dataDir string // ~/.kustainer/plugins/
}

// NewPluginStore creates a plugin store, loading existing plugins from disk.
func NewPluginStore(dataDir string) (*PluginStore, error) {
	pluginsDir := filepath.Join(dataDir, "plugins")
	if err := os.MkdirAll(pluginsDir, 0700); err != nil {
		return nil, fmt.Errorf("create plugins dir: %w", err)
	}

	ps := &PluginStore{
		plugins: make(map[string]*Plugin),
		dataDir: pluginsDir,
	}

	ps.loadAll()
	return ps, nil
}

// List returns all installed plugins sorted by name.
func (ps *PluginStore) List() []*Plugin {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	result := make([]*Plugin, 0, len(ps.plugins))
	for _, p := range ps.plugins {
		result = append(result, p)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Manifest.Name < result[j].Manifest.Name
	})
	return result
}

// Get returns a plugin by ID.
func (ps *PluginStore) Get(id string) (*Plugin, bool) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	p, ok := ps.plugins[id]
	return p, ok
}

// AllNodeFragments returns all plugin-contributed node fragments.
func (ps *PluginStore) AllNodeFragments() []string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	var frags []string
	for _, p := range ps.plugins {
		frags = append(frags, p.NodeFragments...)
	}
	return frags
}

// AllEdgeFragments returns all plugin-contributed edge fragments.
func (ps *PluginStore) AllEdgeFragments() []string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	var frags []string
	for _, p := range ps.plugins {
		frags = append(frags, p.EdgeFragments...)
	}
	return frags
}

// AllSchemas returns all plugin-contributed schema file contents.
func (ps *PluginStore) AllSchemas() []string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	var schemas []string
	for _, p := range ps.plugins {
		schemas = append(schemas, p.Schemas...)
	}
	return schemas
}

// AllFunctions returns all plugin-contributed standalone function definitions.
func (ps *PluginStore) AllFunctions() []string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	var funcs []string
	for _, p := range ps.plugins {
		funcs = append(funcs, p.Functions...)
	}
	return funcs
}

// AllUITypes returns merged UI type metadata from all plugins.
func (ps *PluginStore) AllUITypes() []json.RawMessage {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	var types []json.RawMessage
	for _, p := range ps.plugins {
		if len(p.UITypes) > 0 {
			types = append(types, p.UITypes)
		}
	}
	return types
}

// AllSchemasInfo returns SchemaInfo metadata for all plugin schemas across all plugins.
func (ps *PluginStore) AllSchemasInfo() []SchemaInfo {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	var infos []SchemaInfo
	for _, p := range ps.plugins {
		category := ""
		if p.Manifest.SchemaCategory != nil {
			category = p.Manifest.SchemaCategory.ID
		}
		for i, content := range p.Schemas {
			name := ""
			if i < len(p.SchemaNames) {
				name = p.SchemaNames[i]
			}
			info := parseSchema(name, content)
			if info != nil {
				info.Category = category
				info.PluginID = p.Manifest.ID
				infos = append(infos, *info)
			}
		}
	}
	return infos
}

// GetPluginSchemaContent finds a schema by name across all installed plugins.
// Returns the content and true if found, or empty string and false if not.
func (ps *PluginStore) GetPluginSchemaContent(name string) (string, bool) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	target := strings.TrimSuffix(strings.ToLower(name), ".kql")
	for _, p := range ps.plugins {
		for i, sn := range p.SchemaNames {
			if strings.EqualFold(sn, target) && i < len(p.Schemas) {
				return p.Schemas[i], true
			}
		}
	}
	return "", false
}

// AllContainerMappings returns merged container→schema name mappings from all plugins.
func (ps *PluginStore) AllContainerMappings() map[string]string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	result := make(map[string]string)
	for _, p := range ps.plugins {
		for container, schema := range p.Manifest.ContainerMappings {
			result[strings.ToLower(container)] = schema
		}
	}
	return result
}

// PluginSchemaCategories returns SchemaCategory entries for each plugin that has one.
func (ps *PluginStore) PluginSchemaCategories() []SchemaCategory {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	var categories []SchemaCategory
	for _, p := range ps.plugins {
		if p.Manifest.SchemaCategory == nil || len(p.Schemas) == 0 {
			continue
		}

		category := ""
		if p.Manifest.SchemaCategory != nil {
			category = p.Manifest.SchemaCategory.ID
		}

		sc := SchemaCategory{
			ID:          p.Manifest.SchemaCategory.ID,
			Label:       p.Manifest.SchemaCategory.Label,
			Description: p.Manifest.SchemaCategory.Description,
		}
		for i, content := range p.Schemas {
			name := ""
			if i < len(p.SchemaNames) {
				name = p.SchemaNames[i]
			}
			info := parseSchema(name, content)
			if info != nil {
				info.Category = category
				info.PluginID = p.Manifest.ID
				sc.Schemas = append(sc.Schemas, *info)
			}
		}
		if len(sc.Schemas) > 0 {
			categories = append(categories, sc)
		}
	}
	return categories
}

// InstallFromZip extracts a plugin zip, validates the manifest, and installs it.
func (ps *PluginStore) InstallFromZip(r io.ReaderAt, size int64) (*Plugin, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}

	// Pass 1: Find and parse manifest
	var manifest PluginManifest
	var foundManifest bool
	for _, f := range zr.File {
		if filepath.Base(f.Name) == "manifest.json" && !f.FileInfo().IsDir() {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("open manifest: %w", err)
			}
			defer rc.Close()
			if err := json.NewDecoder(rc).Decode(&manifest); err != nil {
				return nil, fmt.Errorf("parse manifest: %w", err)
			}
			foundManifest = true
			break
		}
	}
	if !foundManifest {
		return nil, fmt.Errorf("no manifest.json found in zip")
	}

	if manifest.ID == "" {
		return nil, fmt.Errorf("manifest.id is required")
	}
	if manifest.Name == "" {
		return nil, fmt.Errorf("manifest.name is required")
	}

	// Check for conflicts
	ps.mu.RLock()
	for _, c := range manifest.ConflictsWith {
		if _, exists := ps.plugins[c]; exists {
			ps.mu.RUnlock()
			return nil, fmt.Errorf("conflicts with installed plugin: %s", c)
		}
	}
	ps.mu.RUnlock()

	// Extract to disk
	pluginDir := filepath.Join(ps.dataDir, manifest.ID)
	// Remove previous version if upgrading
	os.RemoveAll(pluginDir)
	if err := os.MkdirAll(pluginDir, 0700); err != nil {
		return nil, fmt.Errorf("create plugin dir: %w", err)
	}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			os.MkdirAll(filepath.Join(pluginDir, f.Name), 0700)
			continue
		}
		targetPath := filepath.Join(pluginDir, f.Name)
		// Security: prevent zip slip
		if !strings.HasPrefix(filepath.Clean(targetPath), filepath.Clean(pluginDir)) {
			continue
		}
		os.MkdirAll(filepath.Dir(targetPath), 0700)

		out, err := os.Create(targetPath)
		if err != nil {
			os.RemoveAll(pluginDir)
			return nil, fmt.Errorf("extract %s: %w", f.Name, err)
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			os.RemoveAll(pluginDir)
			return nil, fmt.Errorf("open %s: %w", f.Name, err)
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		out.Close()
		if copyErr != nil {
			os.RemoveAll(pluginDir)
			return nil, fmt.Errorf("copy %s: %w", f.Name, copyErr)
		}
	}

	// Load the plugin from its extracted directory
	plugin, err := ps.loadPlugin(pluginDir)
	if err != nil {
		os.RemoveAll(pluginDir)
		return nil, fmt.Errorf("load plugin: %w", err)
	}

	ps.mu.Lock()
	ps.plugins[plugin.Manifest.ID] = plugin
	ps.mu.Unlock()

	log.Printf("[Plugin] Installed %s v%s (%d schemas, %d nodes, %d edges, %d functions)",
		plugin.Manifest.Name, plugin.Manifest.Version,
		len(plugin.Schemas), len(plugin.NodeFragments),
		len(plugin.EdgeFragments), len(plugin.Functions))

	return plugin, nil
}

// Uninstall removes a plugin by ID.
func (ps *PluginStore) Uninstall(id string) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	p, ok := ps.plugins[id]
	if !ok {
		return fmt.Errorf("plugin not found: %s", id)
	}

	if err := os.RemoveAll(p.Dir); err != nil {
		return fmt.Errorf("remove plugin dir: %w", err)
	}

	delete(ps.plugins, id)
	log.Printf("[Plugin] Uninstalled %s", id)
	return nil
}

// loadAll scans the plugins directory and loads each plugin.
func (ps *PluginStore) loadAll() {
	entries, err := os.ReadDir(ps.dataDir)
	if err != nil {
		log.Printf("[Plugin] Warning: could not read plugins dir: %v", err)
		return
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pluginDir := filepath.Join(ps.dataDir, entry.Name())
		plugin, err := ps.loadPlugin(pluginDir)
		if err != nil {
			log.Printf("[Plugin] Warning: could not load plugin from %s: %v", entry.Name(), err)
			continue
		}
		ps.plugins[plugin.Manifest.ID] = plugin
		log.Printf("[Plugin] Loaded %s v%s (%d schemas, %d nodes, %d edges)",
			plugin.Manifest.Name, plugin.Manifest.Version,
			len(plugin.Schemas), len(plugin.NodeFragments), len(plugin.EdgeFragments))
	}
}

// loadPlugin reads a plugin from its extracted directory on disk.
func (ps *PluginStore) loadPlugin(dir string) (*Plugin, error) {
	// Read manifest
	manifestPath := filepath.Join(dir, "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}

	plugin := &Plugin{
		Manifest:    manifest,
		InstalledAt: fileModTime(manifestPath),
		Dir:         dir,
	}

	// Load schemas (with names for catalogue integration)
	plugin.SchemaNames, plugin.Schemas = loadKQLDirNamed(filepath.Join(dir, "schemas"))

	// Load node fragments
	plugin.NodeFragments = loadKQLDir(filepath.Join(dir, "nodes"))

	// Load edge fragments
	plugin.EdgeFragments = loadKQLDir(filepath.Join(dir, "edges"))

	// Load standalone functions
	plugin.Functions = loadKQLDir(filepath.Join(dir, "functions"))

	// Load UI types
	uiPath := filepath.Join(dir, "ui", "types.json")
	if data, err := os.ReadFile(uiPath); err == nil {
		plugin.UITypes = json.RawMessage(data)
	}

	return plugin, nil
}

// loadKQLDir reads all .kql files from a directory, sorted alphabetically.
func loadKQLDir(dir string) []string {
	_, contents := loadKQLDirNamed(dir)
	return contents
}

// loadKQLDirNamed reads all .kql files from a directory, sorted alphabetically.
// Returns parallel slices of names (without .kql extension) and file contents.
func loadKQLDirNamed(dir string) (names []string, contents []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}

	var fileNames []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".kql") {
			fileNames = append(fileNames, e.Name())
		}
	}
	sort.Strings(fileNames)

	for _, fname := range fileNames {
		data, err := os.ReadFile(filepath.Join(dir, fname))
		if err != nil {
			log.Printf("[Plugin] Warning: could not read %s: %v", fname, err)
			continue
		}
		content := strings.TrimSpace(string(data))
		if content != "" {
			names = append(names, strings.TrimSuffix(fname, ".kql"))
			contents = append(contents, content)
		}
	}
	return names, contents
}

// fileModTime returns the modification time of a file, or now if unknown.
func fileModTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Now()
	}
	return info.ModTime()
}
