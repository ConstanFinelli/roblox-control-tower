package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanProject_ConfigFormatsAndFallback(t *testing.T) {
	tmp := t.TempDir()

	// Project A: string project name, v1.1 inferred state
	projA := filepath.Join(tmp, "EcoForge")
	mustMkdir(t, filepath.Join(projA, ".agents"))
	mustMkdir(t, filepath.Join(projA, "docs", "plans"))
	mustMkdir(t, filepath.Join(projA, "docs", "qa"))
	mustMkdir(t, filepath.Join(projA, "docs", "architecture"))
	mustMkdir(t, filepath.Join(projA, "src", "ReplicatedStorage"))

	mustWrite(t, filepath.Join(projA, ".agents", "config.yaml"), `
project: EcoForge
title: "EcoForge — Bestias de Pulso"
version: 0.3.0
`)
	mustWrite(t, filepath.Join(projA, "docs", "plans", "iteration-3.md"), "# Plan 3\n")
	mustWrite(t, filepath.Join(projA, "docs", "qa", "build-report.md"), "Build PASS ✅\n")
	mustWrite(t, filepath.Join(projA, "docs", "qa", "playtest-3.md"), "Playtest PASS\n")
	mustWrite(t, filepath.Join(projA, "docs", "architecture", "interfaces.md"), "# Interfaces\n")
	mustWrite(t, filepath.Join(projA, "src", "ReplicatedStorage", "Types.luau"), "--!strict\nreturn {}\n")
	mustWrite(t, filepath.Join(projA, "src", "ReplicatedStorage", "Remotes.luau"), "--!strict\nreturn {}\n")
	mustWrite(t, filepath.Join(projA, "src", "ReplicatedStorage", "DataSchema.luau"), "--!strict\nlocal SCHEMA_VERSION = 2\nreturn {}\n")
	mustWrite(t, filepath.Join(projA, "src", "ReplicatedStorage", "Helper.lua"), "-- legacy\nreturn {}\n")

	p, st, err := ScanProject(projA)
	if err != nil {
		t.Fatalf("ScanProject failed: %v", err)
	}
	if p.Name != "EcoForge — Bestias de Pulso" {
		t.Fatalf("expected name 'EcoForge — Bestias de Pulso', got %q", p.Name)
	}
	if st.StateSource != "inferred" {
		t.Fatalf("expected inferred state, got %q", st.StateSource)
	}
	if st.Iteration != 3 {
		t.Fatalf("expected iteration 3, got %d", st.Iteration)
	}
	if st.Phase != "4-qa" || st.PendingGate != "integration" {
		t.Fatalf("expected phase 4-qa / gate integration, got %q / %q", st.Phase, st.PendingGate)
	}
	if !st.ContractsFrozen || st.SchemaVersion != 2 {
		t.Fatalf("expected frozen contracts & schema_version 2, got %v / %d", st.ContractsFrozen, st.SchemaVersion)
	}
	if st.Checks.StrictScripts != "3/4" {
		t.Fatalf("expected strict_scripts 3/4, got %q", st.Checks.StrictScripts)
	}
	if st.Checks.RojoBuild != "pass" || st.Checks.PlaytestMCP != "pass" {
		t.Fatalf("expected pass checks, got rojo=%s playtest=%s", st.Checks.RojoBuild, st.Checks.PlaytestMCP)
	}
}

func TestScanProject_StateJSONTakesPrecedence(t *testing.T) {
	tmp := t.TempDir()
	projB := filepath.Join(tmp, "muta_run")
	mustMkdir(t, filepath.Join(projB, ".agents"))
	mustMkdir(t, filepath.Join(projB, "src", "ReplicatedStorage"))

	mustWrite(t, filepath.Join(projB, ".agents", "config.yaml"), `
project:
  name: "MutaRun"
  display_name: "MUTA-RUN"
  genre: "Tactical Mutation Endless Runner"
`)
	mustWrite(t, filepath.Join(projB, ".agents", "state.json"), `{
  "project_id": "muta-run",
  "project_name": "MUTA-RUN",
  "harness_version": "1.2",
  "iteration": 10,
  "phase": "4-qa",
  "phase_label": "Build, Playtest & QA",
  "pending_gate": "integration",
  "contracts_frozen": true,
  "schema_version": 1,
  "roblox": {
    "universe_id": "12345",
    "staging_place_id": "67890",
    "prod_place_id": "99999"
  },
  "checks": {
    "strict_scripts": "21/21",
    "stylua": "pass",
    "luau_lsp": "pass",
    "deprecated_api_scan": "pass",
    "rojo_build": "pass",
    "mobile_audit": "pass",
    "playtest_mcp": "pass"
  },
  "updated_at": "2026-11-26T20:45:00Z",
  "updated_by_skill": "/playtest"
}`)

	p, st, err := ScanProject(projB)
	if err != nil {
		t.Fatalf("ScanProject failed: %v", err)
	}
	if p.Name != "MUTA-RUN" || p.HarnessVersion != "1.2" {
		t.Fatalf("unexpected project metadata: %+v", p)
	}
	if p.RobloxUniverseID != "12345" || p.StagingPlaceID != "67890" || p.ProdPlaceID != "99999" {
		t.Fatalf("expected roblox IDs from state.json, got %+v", p)
	}
	if st.StateSource != "state.json" || st.Iteration != 10 || st.PendingGate != "integration" {
		t.Fatalf("unexpected state: %+v", st)
	}
	if st.UpdatedBySkill != "/playtest" {
		t.Fatalf("expected updated_by_skill /playtest, got %q", st.UpdatedBySkill)
	}
}

func TestSafeResolvePath_BlocksTraversal(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "docs"))
	mustWrite(t, filepath.Join(root, "docs", "gdd.md"), "# GDD")

	resolved, err := SafeResolvePath(root, "docs/gdd.md")
	if err != nil {
		t.Fatalf("expected valid path, got error: %v", err)
	}
	if filepath.Base(resolved) != "gdd.md" {
		t.Fatalf("unexpected resolved path: %s", resolved)
	}

	badPaths := []string{
		"../etc/passwd",
		"docs/../../secret.txt",
		"/etc/passwd",
		"",
	}
	for _, bp := range badPaths {
		if _, err := SafeResolvePath(root, bp); err == nil {
			t.Fatalf("expected error for traversal path %q, got nil", bp)
		}
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, content string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
