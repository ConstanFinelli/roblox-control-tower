package analytics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

func TestSyncUniverse_Handles202PollingAndSeedDemo(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Now().UTC()
	proj := models.Project{
		ID:               "muta-run",
		Name:             "MUTA-RUN",
		LocalPath:        "/tmp/muta_run",
		RobloxUniverseID: "987654",
		LastScannedAt:    now,
	}
	if err := store.UpsertProject(proj); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertProjectState(models.ProjectState{
		ProjectID: "muta-run",
		Iteration: 10,
		Phase:     "5-report",
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	var pollCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-analytics-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"path":"operations/op-123","done":false}`))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/cloud/v2/operations/op-123" {
			n := pollCalls.Add(1)
			if n == 1 {
				_, _ = w.Write([]byte(`{"path":"operations/op-123","done":false}`))
				return
			}
			today := time.Now().UTC().Format("2006-01-02")
			_, _ = w.Write([]byte(`{"path":"operations/op-123","done":true,"response":{"rows":[{"date":"` + today + `","dau":840,"retention_d1":42.5,"retention_d7":15.1,"revenue_robux":12400}]}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := &Client{
		BaseURL:      srv.URL,
		APIKey:       "test-analytics-key",
		HTTPClient:   srv.Client(),
		PollInterval: 5 * time.Millisecond,
		MaxPolls:     5,
	}

	count, err := client.SyncUniverse(context.Background(), store, "muta-run", "987654", 7)
	if err != nil {
		t.Fatalf("SyncUniverse failed: %v", err)
	}
	if count != 1 || pollCalls.Load() < 2 {
		t.Fatalf("expected 1 row synced with >=2 polls, got count=%d polls=%d", count, pollCalls.Load())
	}

	rows, err := store.ListAnalyticsDaily("muta-run", 7)
	if err != nil || len(rows) != 1 || rows[0].DAU != 840 || rows[0].RevenueRobux != 12400 {
		t.Fatalf("unexpected persisted analytics rows: %+v (err=%v)", rows, err)
	}

	// Verify SeedSampleAnalytics works offline
	summaries, _ := store.ListProjectSummaries()
	seeded, err := SeedSampleAnalytics(store, summaries, 5)
	if err != nil || seeded != 5 {
		t.Fatalf("SeedSampleAnalytics: seeded=%d err=%v", seeded, err)
	}
}
