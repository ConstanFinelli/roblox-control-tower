package scaffolder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"roblox-control-tower/backend/internal/models"
)

func TestScaffoldGame_BuildsWithRojo(t *testing.T) {
	rootDir := t.TempDir()
	coreDir := filepath.Join("..", "..", "..", "harness-core")
	ciDir := filepath.Join("..", "..", "..", "ci-templates")

	res, err := ScaffoldGame(rootDir, coreDir, ciDir, models.ScaffoldRequest{
		Slug:         "sky-forge",
		DisplayName:  "Sky Forge",
		Genre:        "Action Adventure",
		BuildMode:    "map-injection",
		InitGit:      false,
		RunRojoBuild: true,
		IncludeCI:    true,
	})
	if err != nil {
		t.Fatalf("ScaffoldGame failed: %v", err)
	}

	if res.ProjectID != "sky-forge" {
		t.Fatalf("unexpected project id: %q", res.ProjectID)
	}
	if res.RojoBuildStatus != "pass" {
		t.Fatalf("expected rojo build pass, got %q (%s)", res.RojoBuildStatus, res.RojoBuildOutput)
	}

	// Verify key scaffolded files and trap prevention
	projJSONRaw, err := os.ReadFile(filepath.Join(res.LocalPath, "default.project.json"))
	if err != nil {
		t.Fatal(err)
	}
	projText := string(projJSONRaw)
	if !strings.Contains(projText, `"StarterPlayerScripts"`) || !strings.Contains(projText, `"SpawnLocation"`) || !strings.Contains(projText, `"Baseplate"`) {
		t.Fatalf("default.project.json missing expected trap-prevention structures:\n%s", projText)
	}

	for _, mustExist := range []string{
		"AGENTS.md",
		".agents/config.yaml",
		".agents/state.json",
		".github/workflows/ci-cd.yml",
		"scripts/inject_map.luau",
		"src/ServerScriptService/Bootstrap.server.luau",
		"src/StarterPlayerScripts/Bootstrap.client.luau",
		"src/ServerScriptService/Gameplay/init.meta.json",
		"src/ServerScriptService/World/init.meta.json",
		"src/ReplicatedStorage/Modules/World/init.meta.json",
		"src/ReplicatedStorage/Assets/Catalog.luau",
		"src/ReplicatedStorage/Types.luau",
		"src/ReplicatedStorage/Remotes.luau",
		"src/ReplicatedStorage/DataSchema.luau",
		"build/SkyForge.rbxlx",
	} {
		if _, err := os.Stat(filepath.Join(res.LocalPath, filepath.FromSlash(mustExist))); err != nil {
			t.Fatalf("missing expected scaffolded file %s: %v", mustExist, err)
		}
	}

	// Verify .agents/state.json is valid JSON
	stateRaw, err := os.ReadFile(filepath.Join(res.LocalPath, ".agents", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(stateRaw, &parsed); err != nil {
		t.Fatalf("invalid state.json: %v", err)
	}
	if parsed["project_id"] != "sky-forge" || parsed["harness_version"] != "1.3" {
		t.Fatalf("unexpected state.json fields: %+v", parsed)
	}
}
