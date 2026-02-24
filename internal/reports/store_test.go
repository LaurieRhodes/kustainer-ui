package reports

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s := &Store{
		filePath: filepath.Join(dir, "reports.json"),
	}
	return s
}

func TestBuiltinSeeding(t *testing.T) {
	s := testStore(t)
	s.seedBuiltins()

	list := s.List("")
	if len(list) != len(builtinReports) {
		t.Fatalf("Expected %d built-in reports, got %d", len(builtinReports), len(list))
	}

	for _, b := range builtinReports {
		found := false
		for _, r := range list {
			if r.ID == b.ID {
				found = true
				if r.Name != b.Name {
					t.Errorf("Report %s: name %q, want %q", r.ID, r.Name, b.Name)
				}
				if r.Category != b.Category {
					t.Errorf("Report %s: category %q, want %q", r.ID, r.Category, b.Category)
				}
				if r.Severity != b.Severity {
					t.Errorf("Report %s: severity %q, want %q", r.ID, r.Severity, b.Severity)
				}
				if !r.IsBuiltin {
					t.Errorf("Report %s: IsBuiltin should be true", r.ID)
				}
				break
			}
		}
		if !found {
			t.Errorf("Built-in report %s not found", b.ID)
		}
	}
}

func TestBuiltinSeedingIdempotent(t *testing.T) {
	s := testStore(t)
	s.seedBuiltins()
	s.seedBuiltins()
	s.seedBuiltins()

	list := s.List("")
	if len(list) != len(builtinReports) {
		t.Fatalf("Expected %d reports after 3 seeds, got %d", len(builtinReports), len(list))
	}
}

func TestBuiltinSeedingUpdatesDefinitions(t *testing.T) {
	s := testStore(t)
	s.seedBuiltins()

	// Manually corrupt a built-in's name
	s.mu.Lock()
	for i, r := range s.reports {
		if r.ID == "builtin_uncontrolled_admins" {
			s.reports[i].Name = "Old Name"
			break
		}
	}
	s.mu.Unlock()

	// Re-seed should fix it
	s.seedBuiltins()
	r, ok := s.Get("builtin_uncontrolled_admins")
	if !ok {
		t.Fatal("Report not found after re-seed")
	}
	if r.Name == "Old Name" {
		t.Error("Seed should have updated the name")
	}
}

func TestBuiltinsProtected(t *testing.T) {
	s := testStore(t)
	s.seedBuiltins()

	// Cannot delete built-in
	if s.Delete("builtin_uncontrolled_admins") {
		t.Error("Should not be able to delete a built-in report")
	}

	// Cannot update built-in
	_, ok := s.Update("builtin_uncontrolled_admins", SavedReport{Name: "Hacked"})
	if ok {
		t.Error("Should not be able to update a built-in report")
	}
}

func TestCreateAndGet(t *testing.T) {
	s := testStore(t)

	r := s.Create(SavedReport{
		Name:      "My Custom Report",
		Category:  "privileged-access",
		Severity:  "high",
		QueryType: "insight",
		Query:     json.RawMessage(`{"fn":"MyCustomFn()"}`),
	})

	if r.ID == "" {
		t.Error("Created report should have an ID")
	}

	got, ok := s.Get(r.ID)
	if !ok {
		t.Fatal("Could not retrieve created report")
	}
	if got.Name != "My Custom Report" {
		t.Errorf("Name: got %q, want %q", got.Name, "My Custom Report")
	}
	if got.Category != "privileged-access" {
		t.Errorf("Category: got %q, want %q", got.Category, "privileged-access")
	}
}

func TestUpdateUserReport(t *testing.T) {
	s := testStore(t)

	r := s.Create(SavedReport{Name: "Original"})

	updated, ok := s.Update(r.ID, SavedReport{Name: "Updated"})
	if !ok {
		t.Fatal("Update should succeed for user reports")
	}
	if updated.Name != "Updated" {
		t.Errorf("Name: got %q, want %q", updated.Name, "Updated")
	}

	// CreatedAt should be preserved
	if updated.CreatedAt != r.CreatedAt {
		t.Error("CreatedAt should be preserved on update")
	}
}

func TestDeleteUserReport(t *testing.T) {
	s := testStore(t)

	r := s.Create(SavedReport{Name: "Deleteme"})
	if !s.Delete(r.ID) {
		t.Error("Delete should succeed for user reports")
	}

	_, ok := s.Get(r.ID)
	if ok {
		t.Error("Deleted report should not be retrievable")
	}
}

func TestRunStatsTracking(t *testing.T) {
	s := testStore(t)
	s.seedBuiltins()

	id := "builtin_uncontrolled_admins"

	// First run
	if !s.UpdateRunStats(id, 47) {
		t.Fatal("UpdateRunStats should succeed")
	}
	r, _ := s.Get(id)
	if r.LastCount != 47 {
		t.Errorf("LastCount: got %d, want 47", r.LastCount)
	}
	if r.PreviousCount != 0 {
		t.Errorf("PreviousCount should be 0 on first run, got %d", r.PreviousCount)
	}
	if r.LastRunAt == nil {
		t.Error("LastRunAt should be set")
	}

	// Second run — PreviousCount should capture the old LastCount
	if !s.UpdateRunStats(id, 52) {
		t.Fatal("UpdateRunStats should succeed on second run")
	}
	r, _ = s.Get(id)
	if r.LastCount != 52 {
		t.Errorf("LastCount: got %d, want 52", r.LastCount)
	}
	if r.PreviousCount != 47 {
		t.Errorf("PreviousCount: got %d, want 47", r.PreviousCount)
	}
}

func TestPersistence(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "reports.json")

	// Create store and add data
	s1 := &Store{filePath: fp}
	s1.seedBuiltins()
	s1.Create(SavedReport{Name: "Persistent Report"})

	// Create new store from same file — should load
	s2 := &Store{filePath: fp}
	s2.load()

	list := s2.List("")
	if len(list) != len(builtinReports)+1 {
		t.Errorf("Expected %d reports after reload, got %d", len(builtinReports)+1, len(list))
	}

	// Verify file exists on disk
	if _, err := os.Stat(fp); os.IsNotExist(err) {
		t.Error("Reports file should exist on disk")
	}
}

func TestBuiltinQueryPayload(t *testing.T) {
	s := testStore(t)
	s.seedBuiltins()

	for _, r := range s.List("") {
		if !r.IsBuiltin {
			continue
		}
		var q map[string]string
		if err := json.Unmarshal(r.Query, &q); err != nil {
			t.Errorf("Report %s: query is not valid JSON: %v", r.ID, err)
			continue
		}
		fn, ok := q["fn"]
		if !ok || fn == "" {
			t.Errorf("Report %s: query missing 'fn' field", r.ID)
			continue
		}
		// Should be a function call ending with ()
		if fn[len(fn)-2:] != "()" {
			t.Errorf("Report %s: fn %q should end with '()'", r.ID, fn)
		}
	}
}
