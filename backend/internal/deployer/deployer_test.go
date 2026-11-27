package deployer

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
	"roblox-control-tower/backend/internal/scaffolder"
)

func TestDeployToOpenCloud_DryRunAndGuards(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	rootDir := t.TempDir()
	coreDir := filepath.Join("..", "..", "..", "harness-core")
	ciDir := filepath.Join("..", "..", "..", "ci-templates")

	scRes, err := scaffolder.ScaffoldGame(rootDir, coreDir, ciDir, models.ScaffoldRequest{
		Slug:         "deploy-test",
		DisplayName:  "Deploy Test",
		BuildMode:    "code-only",
		RunRojoBuild: false,
	})
	if err != nil {
		t.Fatalf("ScaffoldGame: %v", err)
	}

	now := time.Now().UTC()
	proj := models.ProjectSummary{
		Project: models.Project{
			ID:               "deploy-test",
			Name:             "Deploy Test",
			LocalPath:        scRes.LocalPath,
			RobloxUniverseID: "111222",
			StagingPlaceID:   "111222", // intentionally equal to universe_id to test guard
			ProdPlaceID:      "333444",
			LastScannedAt:    now,
		},
		State: models.ProjectState{
			ProjectID:     "deploy-test",
			Iteration:     1,
			Phase:         "4-qa",
			LastCommitSHA: "abc1234",
			UpdatedAt:     now,
		},
	}
	if err := store.UpsertProject(proj.Project); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertProjectState(proj.State); err != nil {
		t.Fatal(err)
	}

	// 1. Guard: placeID == universeID rejected in live mode
	t.Setenv("ROBLOX_OPEN_CLOUD_KEY_STAGING", "fake-key")
	_, err = DeployToOpenCloud(store, proj, models.DeployRequest{
		Environment: "staging",
		DryRun:      false,
		Confirm:     true,
	})
	if err == nil || !strings.Contains(err.Error(), "no puede ser igual al universe_id") {
		t.Fatalf("expected error when place_id == universe_id, got %v", err)
	}

	// 2. Dry-Run compiles build/dry-run.rbxl with Rojo and logs deployment
	dryRes, err := DeployToOpenCloud(store, proj, models.DeployRequest{
		Environment: "staging",
		VersionTag:  "iter-1",
		DryRun:      true,
	})
	if err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}
	rbxlPath := filepath.Join(scRes.LocalPath, "build", "dry-run.rbxl")
	stat, statErr := os.Stat(rbxlPath)
	if statErr != nil || stat.Size() == 0 {
		t.Fatalf("expected non-empty %s, stat=%v err=%v", rbxlPath, stat, statErr)
	}
	if !strings.HasPrefix(dryRes.Deployment.RobloxRevisionID, "dry-run (") {
		t.Fatalf("unexpected revision label: %q", dryRes.Deployment.RobloxRevisionID)
	}

	// 3. Live publish hits Place Publishing API v1
	var gotPath, gotMethod, gotContentType, gotKey string
	var gotBodyLen int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.RequestURI()
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		gotKey = r.Header.Get("x-api-key")
		b, _ := io.ReadAll(r.Body)
		gotBodyLen = len(b)
		_, _ = w.Write([]byte(`{"versionNumber":42}`))
	}))
	defer srv.Close()

	origBase := DefaultOpenCloudBaseURL
	DefaultOpenCloudBaseURL = srv.URL
	t.Cleanup(func() { DefaultOpenCloudBaseURL = origBase })
	t.Setenv("ROBLOX_OPEN_CLOUD_KEY_PROD", "prod-secret")

	liveRes, err := DeployToOpenCloud(store, proj, models.DeployRequest{
		Environment: "production",
		VersionTag:  "v1.0.0",
		DryRun:      false,
		Confirm:     true,
	})
	if err != nil {
		t.Fatalf("Live publish failed: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/universes/v1/111222/places/333444/versions?versionType=Published" {
		t.Fatalf("unexpected Open Cloud request: %s %s", gotMethod, gotPath)
	}
	if gotContentType != "application/octet-stream" || gotKey != "prod-secret" || gotBodyLen == 0 {
		t.Fatalf("unexpected headers/body: ct=%q key=%q bodyLen=%d", gotContentType, gotKey, gotBodyLen)
	}
	if liveRes.Deployment.RobloxRevisionID != "v42" {
		t.Fatalf("expected revision v42, got %q", liveRes.Deployment.RobloxRevisionID)
	}
}
