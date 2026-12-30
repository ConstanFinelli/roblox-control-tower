package harnesssync

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"roblox-control-tower/backend/internal/models"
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
	wantVersion := ReadCoreVersion(coreDir)
	if plan.CoreVersion != wantVersion {
		t.Fatalf("expected core version %q, got %q", wantVersion, plan.CoreVersion)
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

func TestApplySyncWithOptions_AutoCommitIsolatedAndPushGuard(t *testing.T) {
	coreDir := filepath.Join("..", "..", "..", "harness-core")
	projDir := t.TempDir()

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", projDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	run("init")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test User")

	if err := os.MkdirAll(filepath.Join(projDir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "README.md"), []byte("# Init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "init")

	// Uncommitted work in src/ must NEVER be included in the harness sync commit.
	if err := os.WriteFile(filepath.Join(projDir, "src", "WIP.luau"), []byte("--!strict\nreturn {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Guard: AutoPush without ConfirmPush must be rejected.
	if _, err := ApplySyncWithOptions(coreDir, projDir, models.SyncApplyRequest{
		AutoCommit:  true,
		AutoPush:    true,
		ConfirmPush: false,
	}); err == nil {
		t.Fatalf("expected error when AutoPush=true and ConfirmPush=false")
	}

	// 2. AutoCommit commits only .agents/ files and leaves src/WIP.luau untouched in working tree.
	res, err := ApplySyncWithOptions(coreDir, projDir, models.SyncApplyRequest{
		AutoCommit: true,
	})
	if err != nil {
		t.Fatalf("ApplySyncWithOptions failed: %v", err)
	}
	wantVersion := ReadCoreVersion(coreDir)
	if res.CommitSHA == "" || !strings.Contains(res.CommitMessage, wantVersion) {
		t.Fatalf("expected commit sha and v%s message, got sha=%q msg=%q", wantVersion, res.CommitSHA, res.CommitMessage)
	}

	outBytes, err := exec.Command("git", "-C", projDir, "status", "--porcelain", "-uall").Output()
	if err != nil {
		t.Fatal(err)
	}
	status := string(outBytes)
	if !strings.Contains(status, "?? src/WIP.luau") {
		t.Fatalf("expected src/WIP.luau to stay untracked outside commit, status:\n%s", status)
	}
	if strings.Contains(status, ".agents/") {
		t.Fatalf("expected .agents/ files to be committed cleanly, status:\n%s", status)
	}
}
