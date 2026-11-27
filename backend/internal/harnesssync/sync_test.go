package harnesssync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestComputeAndApplySync_ProtectsProjectFiles(t *testing.T) {
	coreDir := filepath.Join("..", "..", "..", "harness-core")
	projDir := t.TempDir()

	// Seed an outdated rule, an unchanged rule, and protected files.
	if err := os.MkdirAll(filepath.Join(projDir, ".agents", "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, ".agents", "rules", "luau-style.md"), []byte("# old rule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origConfig := "project: MyProtectedGame\n"
	origState := `{"project_id":"my-game","iteration":5}`
	if err := os.WriteFile(filepath.Join(projDir, ".agents", "config.yaml"), []byte(origConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, ".agents", "state.json"), []byte(origState), 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := ComputeSyncPlan(coreDir, projDir, "my-game", "MyGame", "1.1")
	if err != nil {
		t.Fatalf("ComputeSyncPlan failed: %v", err)
	}
	if plan.CoreVersion != "1.2.0" {
		t.Fatalf("expected core version 1.2.0, got %q", plan.CoreVersion)
	}
	if plan.ModifiedCount != 1 {
		t.Fatalf("expected 1 modified file (luau-style.md), got %d", plan.ModifiedCount)
	}
	if plan.AddedCount == 0 {
		t.Fatalf("expected added files from harness-core, got 0")
	}

	res, err := ApplySync(coreDir, projDir, false)
	if err != nil {
		t.Fatalf("ApplySync failed: %v", err)
	}
	if len(res.UpdatedFiles) == 0 {
		t.Fatalf("expected updated files, got 0")
	}

	// Verify protected files were untouched.
	gotConfig, _ := os.ReadFile(filepath.Join(projDir, ".agents", "config.yaml"))
	gotState, _ := os.ReadFile(filepath.Join(projDir, ".agents", "state.json"))
	if string(gotConfig) != origConfig {
		t.Fatalf("config.yaml was modified: %q", string(gotConfig))
	}
	if string(gotState) != origState {
		t.Fatalf("state.json was modified: %q", string(gotState))
	}

	// Second sync plan should report 0 changes.
	plan2, err := ComputeSyncPlan(coreDir, projDir, "my-game", "MyGame", "1.2")
	if err != nil {
		t.Fatalf("second ComputeSyncPlan failed: %v", err)
	}
	if plan2.AddedCount != 0 || plan2.ModifiedCount != 0 {
		t.Fatalf("expected 0 pending changes after sync, got added=%d modified=%d", plan2.AddedCount, plan2.ModifiedCount)
	}
}
