package liveops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

func TestLiveOps_GuardsDryRunAndOpenCloud(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	proj := models.ProjectSummary{
		Project: models.Project{
			ID:               "muta-run",
			Name:             "MUTA-RUN",
			RobloxUniverseID: "555111",
			LastScannedAt:    time.Now().UTC(),
		},
		State: models.ProjectState{
			ProjectID:     "muta-run",
			SchemaVersion: 1,
		},
	}

	client := &Client{BaseURL: "https://invalid.local", APIKey: ""}

	// 1. Broadcast size guard (> 1024 bytes)
	_, err = client.PublishMessage(context.Background(), store, proj, models.BroadcastRequest{
		Topic:   "events",
		Message: strings.Repeat("x", 1025),
		DryRun:  true,
	})
	if err == nil {
		t.Fatalf("expected error for >1024 byte broadcast message")
	}

	// 2. Dry-run broadcast succeeds without API key and logs audit
	res, err := client.PublishMessage(context.Background(), store, proj, models.BroadcastRequest{
		Topic:   "double_xp",
		Message: `{"active":true}`,
		DryRun:  true,
	})
	if err != nil || !res.Audit.DryRun || res.Audit.Status != "success" {
		t.Fatalf("expected dry-run broadcast success, got res=%+v err=%v", res, err)
	}

	// 3. Live action without confirm=true is rejected
	_, err = client.ApplyUserRestriction(context.Background(), store, proj, models.UserRestrictionRequest{
		UserID:        "123456",
		Active:        true,
		DisplayReason: "Exploit detected",
		DryRun:        false,
		Confirm:       false,
	})
	if err == nil {
		t.Fatalf("expected error when confirm is false in live mode")
	}

	// 4. Live DataStore GET against httptest server checks x-api-key header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "live-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"value":{"Coins":999}}`))
	}))
	defer srv.Close()

	liveClient := &Client{
		BaseURL:    srv.URL,
		APIKey:     "live-secret",
		HTTPClient: srv.Client(),
	}
	dsRes, err := liveClient.InspectDataStoreEntry(context.Background(), store, proj, models.DataStoreGetRequest{
		DataStoreName: "PlayerData",
		Scope:         "global",
		EntryKey:      "player_42",
		DryRun:        false,
	})
	if err != nil || dsRes.Audit.Status != "success" {
		t.Fatalf("expected live datastore get success, got res=%+v err=%v", dsRes, err)
	}

	audits, err := store.ListLiveOpsAudit("muta-run", 10)
	if err != nil || len(audits) != 2 {
		t.Fatalf("expected 2 audit records, got %d (err=%v)", len(audits), err)
	}
}
