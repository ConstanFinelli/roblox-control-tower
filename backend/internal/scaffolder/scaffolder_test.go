package scaffolder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"roblox-control-tower/backend/internal/harnesssync"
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
		".agents/VERSION",
		".agents/scripts/state.luau",
		".agents/skills/build/scripts/check-code-health.luau",
		".agents/skills/cloud-sync/SKILL.md",
		".agents/skills/storefront-kit/SKILL.md",
		"rokit.toml",
		"stylua.toml",
		"selene.toml",
		".gitignore",
		"docs/lessons.md",
		"src/StarterPlayerScripts/VFX/init.meta.json",
		"assets/exports/marketing/.gitkeep",
	} {
		if _, err := os.Stat(filepath.Join(res.LocalPath, filepath.FromSlash(mustExist))); err != nil {
			t.Fatalf("missing expected scaffolded file %s: %v", mustExist, err)
		}
	}

	// Verify AGENTS.md is generic (no unrendered Go template placeholders)
	agentsRaw, err := os.ReadFile(filepath.Join(res.LocalPath, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(agentsRaw), "{{.") {
		t.Fatalf("AGENTS.md contains unrendered template placeholders")
	}

	// Verify .agents/config.yaml contains v2.1 references & budgets
	cfgRaw, err := os.ReadFile(filepath.Join(res.LocalPath, ".agents", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfgText := string(cfgRaw)
	if !strings.Contains(cfgText, "roblox_brain:") || !strings.Contains(cfgText, "budgets:") {
		t.Fatalf("config.yaml missing v2.1 blocks:\n%s", cfgText)
	}

	// Verify .agents/state.json is valid JSON and matches harness-core VERSION
	expectedVersion := harnesssync.ReadCoreVersion(coreDir)
	stateRaw, err := os.ReadFile(filepath.Join(res.LocalPath, ".agents", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(stateRaw, &parsed); err != nil {
		t.Fatalf("invalid state.json: %v", err)
	}
	if parsed["project_id"] != "sky-forge" || parsed["harness_version"] != expectedVersion {
		t.Fatalf("unexpected state.json fields (want version %q): %+v", expectedVersion, parsed)
	}
}

func TestScaffoldGame_InitGitCommitsBuildSkill(t *testing.T) {
	rootDir := t.TempDir()
	coreDir := filepath.Join("..", "..", "..", "harness-core")
	ciDir := filepath.Join("..", "..", "..", "ci-templates")

	res, err := ScaffoldGame(rootDir, coreDir, ciDir, models.ScaffoldRequest{
		Slug:         "git-check",
		DisplayName:  "Git Check",
		BuildMode:    "code-only",
		InitGit:      true,
		RunRojoBuild: false,
		IncludeCI:    false,
	})
	if err != nil {
		t.Fatalf("ScaffoldGame failed: %v", err)
	}
	if !res.GitInitialized {
		t.Fatalf("expected GitInitialized=true, got false")
	}
	if _, err := os.Stat(filepath.Join(res.LocalPath, ".git")); err != nil {
		t.Fatalf("expected .git directory to exist: %v", err)
	}
}
