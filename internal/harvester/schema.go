package harvester

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SchemaInfo holds parsed metadata from a .kql schema file.
type SchemaInfo struct {
	Name        string `json:"name"`                // File name without extension, e.g. "SigninLogs"
	RawTable    string `json:"raw_table"`           // The staging table (first .create-merge table), e.g. "SigninLogsRaw"
	FinalTable  string `json:"final_table"`         // The destination table (second .create-merge table), e.g. "SigninLogs"
	HasMapping  bool   `json:"has_mapping"`         // True if .create-or-alter ingestion mapping exists
	HasFunction bool   `json:"has_function"`        // True if .create-or-alter function exists
	HasPolicy   bool   `json:"has_policy"`          // True if .alter table policy update exists
	Builtin     bool   `json:"builtin"`             // True if from embedded catalogue (not user-uploaded)
	Category    string `json:"category,omitempty"`  // Category ID for UI grouping
	PluginID    string `json:"plugin_id,omitempty"` // Plugin that contributed this schema (empty for built-in/user)
}

var (
	reCreateTable  = regexp.MustCompile(`(?i)\.create-merge\s+table\s+(\w+)`)
	reMapping      = regexp.MustCompile(`(?i)\.create-or-alter\s+table\s+\w+\s+ingestion\s+`)
	reFunction     = regexp.MustCompile(`(?i)\.create-or-alter\s+function\s+`)
	reUpdatePolicy = regexp.MustCompile(`(?i)\.alter\s+table\s+\w+\s+policy\s+update\s+`)
)

// schemasDir returns the path to the schemas directory.
func schemasDir(dataDir string) string {
	return filepath.Join(dataDir, "schemas")
}

// ListSchemas returns all available schemas — user-uploaded merged with built-in.
// User schemas override built-in schemas with the same name.
func ListSchemas(dataDir string) ([]SchemaInfo, error) {
	// Start with built-in schemas
	builtinMap := make(map[string]SchemaInfo)
	for _, s := range ListBuiltinSchemas() {
		builtinMap[s.Name] = s
	}

	// Layer user schemas on top (override built-in)
	dir := schemasDir(dataDir)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read schemas dir: %w", err)
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".kql") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		info := parseSchema(e.Name(), string(content))
		info.Builtin = false
		builtinMap[info.Name] = *info // override built-in
	}

	// Collect and sort
	var result []SchemaInfo
	for _, s := range builtinMap {
		result = append(result, s)
	}
	sortSchemas(result)
	return result, nil
}

// sortSchemas sorts schemas alphabetically by name.
func sortSchemas(schemas []SchemaInfo) {
	for i := 1; i < len(schemas); i++ {
		for j := i; j > 0 && schemas[j].Name < schemas[j-1].Name; j-- {
			schemas[j], schemas[j-1] = schemas[j-1], schemas[j]
		}
	}
}

// GetSchema reads and parses a schema file. Checks user schemas first, then built-in.
func GetSchema(dataDir, name string) (*SchemaInfo, error) {
	content, err := GetSchemaContent(dataDir, name)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(strings.ToLower(name), ".kql") {
		name = name + ".kql"
	}
	info := parseSchema(name, content)

	// Determine if this came from user or built-in
	userPath := filepath.Join(schemasDir(dataDir), name)
	if _, statErr := os.Stat(userPath); statErr != nil {
		info.Builtin = true // not on disk → came from built-in
	}

	return info, nil
}

// GetSchemaContent returns the raw content of a schema file.
// Checks user-uploaded schemas first (~/.kustainer/schemas/), then built-in catalogue.
func GetSchemaContent(dataDir, name string) (string, error) {
	if !strings.HasSuffix(strings.ToLower(name), ".kql") {
		name = name + ".kql"
	}

	// 1. Check user schemas
	userPath := filepath.Join(schemasDir(dataDir), name)
	if data, err := os.ReadFile(userPath); err == nil {
		return string(data), nil
	}

	// 2. Fall back to built-in
	if content, ok := GetBuiltinSchema(name); ok {
		return content, nil
	}

	return "", fmt.Errorf("schema %s not found (checked user schemas and built-in catalogue)", name)
}

// SaveSchema writes a schema file to the schemas directory.
func SaveSchema(dataDir, name, content string) error {
	if !strings.HasSuffix(strings.ToLower(name), ".kql") {
		name = name + ".kql"
	}
	dir := schemasDir(dataDir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create schemas dir: %w", err)
	}
	path := filepath.Join(dir, name)
	return os.WriteFile(path, []byte(content), 0600)
}

// DeleteSchema removes a schema file.
func DeleteSchema(dataDir, name string) error {
	if !strings.HasSuffix(strings.ToLower(name), ".kql") {
		name = name + ".kql"
	}
	path := filepath.Join(schemasDir(dataDir), name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("schema %s not found", name)
	}
	return os.Remove(path)
}

// parseSchema extracts metadata from schema file content.
func parseSchema(name, content string) *SchemaInfo {
	info := &SchemaInfo{
		Name: strings.TrimSuffix(name, ".kql"),
	}

	// Find table names — first is raw, second is final
	matches := reCreateTable.FindAllStringSubmatch(content, -1)
	if len(matches) >= 1 {
		info.RawTable = matches[0][1]
	}
	if len(matches) >= 2 {
		info.FinalTable = matches[1][1]
	}

	info.HasMapping = reMapping.MatchString(content)
	info.HasFunction = reFunction.MatchString(content)
	info.HasPolicy = reUpdatePolicy.MatchString(content)

	return info
}

// ExecuteSchema runs all commands in a schema file against the database.
// Commands are split on lines starting with '.' and executed sequentially.
func ExecuteSchema(ing *Ingester, dbName, schemaContent string) error {
	commands := splitSchemaCommands(schemaContent)
	for i, cmd := range commands {
		cmd = strings.TrimSpace(cmd)
		if cmd == "" {
			continue
		}
		if _, err := ing.ExecuteCommand(dbName, cmd); err != nil {
			return fmt.Errorf("schema command %d failed: %w\nCommand: %.200s", i+1, err, cmd)
		}
	}
	return nil
}

// splitSchemaCommands splits a .kql file into individual commands.
// Commands start with a '.' at the beginning of a line. Lines starting
// with '//' are comments and are stripped.
func splitSchemaCommands(content string) []string {
	lines := strings.Split(content, "\n")

	var commands []string
	var current strings.Builder

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip blank lines and comments
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		// A line starting with '.' begins a new command
		if strings.HasPrefix(trimmed, ".") && current.Len() > 0 {
			commands = append(commands, current.String())
			current.Reset()
		}

		if current.Len() > 0 {
			current.WriteString("\n")
		}
		current.WriteString(line)
	}

	// Flush last command
	if current.Len() > 0 {
		commands = append(commands, current.String())
	}

	return commands
}

// DeployResult reports the outcome of a schema deployment.
type DeployResult struct {
	Succeeded int      `json:"succeeded"`
	Failed    int      `json:"failed"`
	Total     int      `json:"total"`
	Warnings  []string `json:"warnings,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// DeploySchema executes all commands in a schema file, collecting results.
// Non-critical failures (e.g. enabling update policy when column order differs
// from a prior table version) are reported as warnings rather than hard errors.
// Critical failures (table creation, function creation) stop execution.
func DeploySchema(ing *Ingester, dbName, schemaContent string) DeployResult {
	commands := splitSchemaCommands(schemaContent)

	result := DeployResult{Total: len(commands)}

	for i, cmd := range commands {
		cmd = strings.TrimSpace(cmd)
		if cmd == "" {
			result.Total-- // don't count blank commands
			continue
		}

		_, err := ing.ExecuteCommand(dbName, cmd)
		if err == nil {
			result.Succeeded++
			continue
		}

		// Update policy enable is non-critical — the schema is still usable
		// without it. Column order mismatches from prior table versions cause
		// the enable to fail; data can still be ingested directly.
		if isUpdatePolicyEnable(cmd) {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("Update policy enable failed (command %d): %v. "+
					"This typically means the table column order differs from the "+
					"function output — see ASIM_MIGRATION_PLAN.md for resolution.", i+1, err))
			result.Failed++
			continue
		}

		// Critical failure — stop execution
		result.Failed++
		result.Error = fmt.Sprintf("schema command %d failed: %v\nCommand: %.200s", i+1, err, cmd)
		return result
	}

	return result
}

// isUpdatePolicyEnable returns true if the command enables an update policy.
func isUpdatePolicyEnable(cmd string) bool {
	lower := strings.ToLower(cmd)
	return strings.Contains(lower, "policy update") &&
		strings.Contains(lower, `"isenabled"`) &&
		(strings.Contains(lower, `"true"`) || strings.Contains(lower, `: true`))
}

// ─── Plugin-aware variants ───────────────────────────────────────────────

// ListSchemasWithPlugins returns all schemas: user-saved, built-in, and plugin-contributed.
func ListSchemasWithPlugins(dataDir string, ps *PluginStore) ([]SchemaInfo, error) {
	schemas, err := ListSchemas(dataDir)
	if err != nil {
		return nil, err
	}
	if ps != nil {
		schemas = append(schemas, ps.AllSchemasInfo()...)
	}
	sortSchemas(schemas)
	return schemas, nil
}

// GetSchemaContentWithPlugins resolves schema content: user → built-in → plugin.
func GetSchemaContentWithPlugins(dataDir, name string, ps *PluginStore) (string, error) {
	// Try user + built-in first (existing behaviour)
	content, err := GetSchemaContent(dataDir, name)
	if err == nil {
		return content, nil
	}

	// Fall back to plugin schemas
	if ps != nil {
		if content, ok := ps.GetPluginSchemaContent(name); ok {
			return content, nil
		}
	}

	return "", fmt.Errorf("schema %s not found (checked user schemas, built-in catalogue, and plugins)", name)
}

// MatchContainerSchemaWithPlugins checks built-in mappings then plugin mappings.
func MatchContainerSchemaWithPlugins(containerName string, ps *PluginStore) (string, bool) {
	// Try built-in first
	if name, ok := MatchContainerSchema(containerName); ok {
		return name, true
	}

	// Fall back to plugin container mappings
	if ps != nil {
		lower := strings.ToLower(containerName)
		for container, schema := range ps.AllContainerMappings() {
			if lower == container {
				return schema, true
			}
		}
	}

	return "", false
}
