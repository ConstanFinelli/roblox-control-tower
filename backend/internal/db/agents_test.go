package db

import (
	"testing"
	"time"

	"roblox-control-tower/backend/internal/models"
)

func TestAgentRuns_HeartbeatLifecycleAndStale(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// 1. Start running heartbeat
	r1, err := store.UpsertAgentHeartbeat(models.AgentHeartbeatRequest{
		ProjectID:      "ecoforge",
		AgentRole:      "tech-lead",
		Skill:          "/build",
		Iteration:      2,
		Milestone:      "MVP Build",
		Status:         "running",
		Summary:        "Compilando Rojo",
		ConversationID: "conv-abc",
	})
	if err != nil {
		t.Fatalf("UpsertAgentHeartbeat start: %v", err)
	}
	if r1.Status != "running" || r1.Stale {
		t.Fatalf("unexpected initial run: %+v", r1)
	}

	// 2. Subsequent heartbeat for same project+conversation updates the same run
	r2, err := store.UpsertAgentHeartbeat(models.AgentHeartbeatRequest{
		ProjectID:      "ecoforge",
		Skill:          "/playtest",
		Status:         "completed",
		Summary:        "Playtest OK",
		ConversationID: "conv-abc",
	})
	if err != nil {
		t.Fatalf("UpsertAgentHeartbeat complete: %v", err)
	}
	if r2.ID != r1.ID {
		t.Fatalf("expected run ID %d to be updated in place, got %d", r1.ID, r2.ID)
	}
	if r2.Status != "completed" || r2.FinishedAt == nil {
		t.Fatalf("expected completed run with FinishedAt, got %+v", r2)
	}

	// 3. Stale detection when heartbeat is old
	r3, err := store.UpsertAgentHeartbeat(models.AgentHeartbeatRequest{
		ProjectID: "goltycoon",
		AgentRole: "map-designer",
		Skill:     "/map-design",
		Status:    "running",
	})
	if err != nil {
		t.Fatal(err)
	}
	gotFresh, err := store.GetAgentRun(r3.ID, 10*time.Minute)
	if err != nil || gotFresh == nil || gotFresh.Stale {
		t.Fatalf("expected fresh run, got %+v (err=%v)", gotFresh, err)
	}
	oldTime := time.Now().UTC().Add(-20 * time.Minute)
	if _, err := store.conn.Exec(`UPDATE agent_runs SET heartbeat_at = ? WHERE id = ?`, oldTime, r3.ID); err != nil {
		t.Fatal(err)
	}
	gotStale, err := store.GetAgentRun(r3.ID, 10*time.Minute)
	if err != nil || gotStale == nil || !gotStale.Stale {
		t.Fatalf("expected stale run, got %+v (err=%v)", gotStale, err)
	}

	// 4. Finish manual & delete
	finished, err := store.FinishAgentRun(r3.ID, "failed", "Cancelado manualmente")
	if err != nil || finished == nil || finished.Status != "failed" || finished.FinishedAt == nil {
		t.Fatalf("FinishAgentRun failed: %+v (err=%v)", finished, err)
	}
	if err := store.DeleteAgentRun(r3.ID); err != nil {
		t.Fatal(err)
	}
	list, err := store.ListAgentRuns("", "", 20, DefaultAgentStaleAfter)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 run left after delete, got %d (err=%v)", len(list), err)
	}
}
