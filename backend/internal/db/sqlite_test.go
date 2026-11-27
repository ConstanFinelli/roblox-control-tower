package db

import (
	"testing"
	"time"

	"roblox-control-tower/backend/internal/models"
)

func TestStore_UpsertAndGates(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	defer store.Close()

	now := time.Now().UTC().Truncate(time.Second)
	proj := models.Project{
		ID:             "muta-run",
		Name:           "MUTA-RUN",
		Genre:          "Runner",
		LocalPath:      "/tmp/muta_run",
		HarnessVersion: "1.2",
		BuildMode:      "code-only",
		LastScannedAt:  now,
	}
	if err := store.UpsertProject(proj); err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}

	st := models.ProjectState{
		ProjectID:       "muta-run",
		Iteration:       2,
		Phase:           "4-qa",
		PhaseLabel:      "Build, Playtest & QA",
		PendingGate:     "integration",
		StateSource:     "state.json",
		ContractsFrozen: true,
		SchemaVersion:   1,
		Checks: models.Checks{
			StrictScripts: "21/21",
			RojoBuild:     "pass",
			PlaytestMCP:   "pass",
		},
		Artifacts: models.Artifacts{
			PlaytestReport: "docs/qa/playtest-2.md",
		},
		GitBranch:       "main",
		GitDirty:        true,
		DirtyFiles:      3,
		UnpushedCommits: 2,
		UpdatedAt:       now,
	}
	if err := store.UpsertProjectState(st); err != nil {
		t.Fatalf("UpsertProjectState: %v", err)
	}

	ev, err := store.InsertGateEvent(models.GateEvent{
		ProjectID: "muta-run",
		Iteration: 2,
		GateName:  "integration",
		Status:    "approved",
		Notes:     "Looks smooth at 60fps",
	})
	if err != nil {
		t.Fatalf("InsertGateEvent: %v", err)
	}
	if ev.ID == 0 {
		t.Fatalf("expected non-zero gate event id")
	}

	list, err := store.ListProjectSummaries()
	if err != nil {
		t.Fatalf("ListProjectSummaries: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 project, got %d", len(list))
	}
	if list[0].LatestGateDecision == nil || list[0].LatestGateDecision.Status != "approved" {
		t.Fatalf("expected latest gate decision approved, got %+v", list[0].LatestGateDecision)
	}
	if list[0].State.Checks.StrictScripts != "21/21" {
		t.Fatalf("unexpected checks: %+v", list[0].State.Checks)
	}

	dep, err := store.InsertDeployment(models.Deployment{
		ProjectID:    "muta-run",
		Environment:  "staging",
		VersionTag:   "v0.1.0",
		GitCommitSHA: "abc1234",
		Status:       "running",
		TriggeredAt:  now,
	})
	if err != nil {
		t.Fatalf("InsertDeployment: %v", err)
	}
	if err := store.UpdateDeployment(dep.ID, "success", "rev-42", now.Add(5*time.Second)); err != nil {
		t.Fatalf("UpdateDeployment: %v", err)
	}
	deps, err := store.ListRecentDeployments(10)
	if err != nil {
		t.Fatalf("ListRecentDeployments: %v", err)
	}
	if len(deps) != 1 || deps[0].Status != "success" || deps[0].RobloxRevisionID != "rev-42" {
		t.Fatalf("unexpected deployments: %+v", deps)
	}

	if err := store.UpsertAnalyticsDaily(models.AnalyticsDaily{
		ProjectID:    "muta-run",
		MetricDate:   time.Now().UTC().Format("2006-01-02"),
		DAU:          520,
		RetentionD1:  41.5,
		RetentionD7:  14.2,
		RevenueRobux: 8900,
	}); err != nil {
		t.Fatalf("UpsertAnalyticsDaily: %v", err)
	}
	rows, err := store.ListAnalyticsDaily("muta-run", 7)
	if err != nil || len(rows) != 1 || rows[0].DAU != 520 {
		t.Fatalf("unexpected analytics rows: %+v (err=%v)", rows, err)
	}

	inserted, err := store.InsertTelemetryBatch("muta-run", "srv-1", []models.TelemetryEventInput{
		{EventName: "run_finished", PlayerCount: 12, Payload: map[string]any{"score": 450}},
	})
	if err != nil || inserted != 1 {
		t.Fatalf("InsertTelemetryBatch: %d, %v", inserted, err)
	}
	tel, err := store.ListRecentTelemetry("muta-run", 10)
	if err != nil || len(tel) != 1 || tel[0].EventName != "run_finished" {
		t.Fatalf("unexpected telemetry: %+v (err=%v)", tel, err)
	}

	audit, err := store.InsertLiveOpsAudit(models.LiveOpsAudit{
		ProjectID:       "muta-run",
		ActionType:      "broadcast",
		Target:          "global",
		PayloadJSON:     `{"message":"hola"}`,
		DryRun:          true,
		Status:          "success",
		ResponseSummary: "ok",
	})
	if err != nil || audit.ID == 0 {
		t.Fatalf("InsertLiveOpsAudit: %v", err)
	}
	audits, err := store.ListLiveOpsAudit("muta-run", 10)
	if err != nil || len(audits) != 1 {
		t.Fatalf("ListLiveOpsAudit: %+v (err=%v)", audits, err)
	}
}
