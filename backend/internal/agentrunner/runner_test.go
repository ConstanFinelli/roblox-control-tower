package agentrunner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

func TestParseUsageAndRemoteControlStatus(t *testing.T) {
	usageRaw := "Gemini Models\tWeekly Limit Remaining\t65%\t2027-01-03T00:06:40Z\nClaude and GPT models\tFive Hour Limit Remaining\t100%\t\n"
	entries := parseUsageOutput(usageRaw)
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d: %+v", len(entries), entries)
	}
	if entries[0].Group != "Gemini Models" || entries[0].Remaining != "65%" || entries[0].ResetAt != "2027-01-03T00:06:40Z" {
		t.Fatalf("unexpected entry[0]: %+v", entries[0])
	}
	if entries[1].ResetAt != "" {
		t.Fatalf("expected empty reset_at, got %q", entries[1].ResetAt)
	}

	if got := parseRemoteControlStatus("Daemon status: not running"); got != "stopped" {
		t.Fatalf("expected stopped, got %q", got)
	}
	if got := parseRemoteControlStatus("Daemon status: running"); got != "running" {
		t.Fatalf("expected running, got %q", got)
	}
}

func TestEnqueueAndRun_FakeAgyAndCancel(t *testing.T) {
	dir := t.TempDir()
	fakeAgy := filepath.Join(dir, "fake-agy")
	script := `#!/bin/sh
echo "starting fake agy"
if echo "$@" | grep -q "sleep-long"; then
  sleep 10
fi
echo "args: $@"
echo "done"
`
	if err := os.WriteFile(fakeAgy, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	runner := New(store, fakeAgy, nil)
	proj := models.ProjectSummary{
		Project: models.Project{ID: "ecoforge", Name: "EcoForge", LocalPath: dir},
		State:   models.ProjectState{Iteration: 2},
	}

	// 1. Complete task
	task, err := runner.EnqueueAndRun(context.Background(), proj, models.CreateAgentTaskRequest{
		ProjectID: "ecoforge",
		Skill:     "/build",
		Prompt:    "check",
		Mode:      "plan",
		Sandbox:   true,
	})
	if err != nil {
		t.Fatalf("EnqueueAndRun: %v", err)
	}

	var doneTask *models.AgentTask
	for i := 0; i < 40; i++ {
		doneTask, err = store.GetAgentTask(task.ID)
		if err == nil && doneTask != nil && doneTask.Status != "running" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if doneTask == nil || doneTask.Status != "completed" {
		t.Fatalf("expected completed task, got %+v", doneTask)
	}
	if !strings.Contains(doneTask.OutputLog, "--sandbox") || !strings.Contains(doneTask.OutputLog, "/build check") {
		t.Fatalf("unexpected output log: %q", doneTask.OutputLog)
	}
	run, err := store.GetAgentRun(doneTask.RunID, db.DefaultAgentStaleAfter)
	if err != nil || run == nil || run.Status != "completed" {
		t.Fatalf("expected linked agent_run completed, got %+v (err=%v)", run, err)
	}

	// 2. Concurrent guard + Cancel
	longTask, err := runner.EnqueueAndRun(context.Background(), proj, models.CreateAgentTaskRequest{
		ProjectID: "ecoforge",
		Prompt:    "sleep-long",
		Mode:      "plan",
	})
	if err != nil {
		t.Fatalf("EnqueueAndRun long: %v", err)
	}
	if _, err := runner.EnqueueAndRun(context.Background(), proj, models.CreateAgentTaskRequest{
		ProjectID: "ecoforge",
		Prompt:    "should-reject",
		Mode:      "plan",
	}); err == nil {
		t.Fatalf("expected error for second concurrent task on same project")
	}
	if err := runner.Cancel(longTask.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	var cancelledTask *models.AgentTask
	for i := 0; i < 40; i++ {
		cancelledTask, err = store.GetAgentTask(longTask.ID)
		if err == nil && cancelledTask != nil && cancelledTask.Status != "running" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if cancelledTask == nil || cancelledTask.Status != "cancelled" {
		t.Fatalf("expected cancelled task, got %+v", cancelledTask)
	}
}
