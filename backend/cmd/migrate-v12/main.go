package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/scanner"
)

const stateMarker = "Actualización Obligatoria de `.agents/state.json`"

type stateJSONOutput struct {
	ProjectID       string         `json:"project_id"`
	ProjectName     string         `json:"project_name"`
	HarnessVersion  string         `json:"harness_version"`
	Iteration       int            `json:"iteration"`
	Phase           string         `json:"phase"`
	PhaseLabel      string         `json:"phase_label"`
	PendingGate     *string        `json:"pending_gate"`
	ContractsFrozen bool           `json:"contracts_frozen"`
	SchemaVersion   int            `json:"schema_version"`
	Roblox          map[string]any `json:"roblox"`
	Checks          any            `json:"checks"`
	Artifacts       map[string]any `json:"artifacts"`
	UpdatedAt       string         `json:"updated_at"`
	UpdatedBySkill  string         `json:"updated_by_skill"`
}

func main() {
	homeDir, _ := os.UserHomeDir()
	rootDir := flag.String("root", homeDir, "Root directory containing Roblox repositories")
	dryRun := flag.Bool("dry-run", false, "Preview changes without writing files")
	force := flag.Bool("force", false, "Overwrite existing .agents/state.json")
	flag.Parse()

	absRoot, err := filepath.Abs(*rootDir)
	if err != nil {
		log.Fatalf("invalid root: %v", err)
	}

	dirs, err := scanner.DiscoverProjects(absRoot)
	if err != nil {
		log.Fatalf("discover projects: %v", err)
	}

	fmt.Printf("Migrando %d proyecto(s) bajo %s (dry-run=%v)\n\n", len(dirs), absRoot, *dryRun)

	for _, dir := range dirs {
		proj, st, err := scanner.ScanProject(dir)
		if err != nil {
			log.Printf("[ERROR] %s: %v", dir, err)
			continue
		}

		statePath := filepath.Join(dir, ".agents", "state.json")
		stateAction := "unchanged"
		if _, err := os.Stat(statePath); os.IsNotExist(err) || *force {
			var pendingGate *string
			if st.PendingGate != "" {
				pg := st.PendingGate
				pendingGate = &pg
			}

			out := stateJSONOutput{
				ProjectID:       proj.ID,
				ProjectName:     proj.Name,
				HarnessVersion:  "1.2",
				Iteration:       st.Iteration,
				Phase:           st.Phase,
				PhaseLabel:      st.PhaseLabel,
				PendingGate:     pendingGate,
				ContractsFrozen: st.ContractsFrozen,
				SchemaVersion:   st.SchemaVersion,
				Roblox: map[string]any{
					"universe_id":      proj.RobloxUniverseID,
					"staging_place_id": proj.StagingPlaceID,
					"prod_place_id":    proj.ProdPlaceID,
				},
				Checks: st.Checks,
				Artifacts: map[string]any{
					"plan":             nullableStr(st.Artifacts.Plan),
					"interfaces":       nullableStr(st.Artifacts.Interfaces),
					"build_report":     nullableStr(st.Artifacts.BuildReport),
					"mobile_audit":     nullableStr(st.Artifacts.MobileAudit),
					"playtest_report":  nullableStr(st.Artifacts.PlaytestReport),
					"iteration_report": nullableStr(st.Artifacts.IterationReport),
				},
				UpdatedAt:      time.Now().UTC().Format(time.RFC3339),
				UpdatedBySkill: "/migrate-v1.2",
			}

			raw, err := json.MarshalIndent(out, "", "  ")
			if err != nil {
				log.Printf("[ERROR] marshal %s: %v", proj.ID, err)
				continue
			}
			raw = append(raw, '\n')
			if !*dryRun {
				if err := os.WriteFile(statePath, raw, 0o644); err != nil {
					log.Printf("[ERROR] write %s: %v", statePath, err)
					continue
				}
			}
			stateAction = "created"
		}

		updatedSkills := migrateSkills(dir, *dryRun)
		fmt.Printf("- %-20s | state.json: %-9s | phase=%-10s iter=%-2d | skills actualizadas (%d): %s\n",
			proj.ID,
			stateAction,
			st.Phase,
			st.Iteration,
			len(updatedSkills),
			strings.Join(updatedSkills, ", "),
		)
	}
}

func migrateSkills(projectDir string, dryRun bool) []string {
	skillsDir := filepath.Join(projectDir, ".agents", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil
	}

	var updated []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillName := entry.Name()
		skillPath := filepath.Join(skillsDir, skillName, "SKILL.md")
		raw, err := os.ReadFile(skillPath)
		if err != nil {
			continue
		}
		content := string(raw)
		if strings.Contains(content, stateMarker) {
			continue
		}

		snippet := skillTelemetrySnippet(skillName)
		if snippet == "" {
			continue
		}

		newContent := strings.TrimRight(content, "\r\n") + "\n\n" + snippet
		if !dryRun {
			if err := os.WriteFile(skillPath, []byte(newContent), 0o644); err != nil {
				continue
			}
		}
		updated = append(updated, skillName)
	}
	sort.Strings(updated)
	return updated
}

func skillTelemetrySnippet(skillName string) string {
	switch {
	case skillName == "game-plan" || strings.HasSuffix(skillName, "-plan"):
		return fmt.Sprintf(`## %s (Harness v1.2)
Al finalizar, actualiza `+"`.agents/state.json`"+` preservando campos existentes y estableciendo:
- `+"`harness_version`"+`: `+"`\"1.2\"`"+`
- `+"`iteration`"+`: `+"`{N}`"+`
- `+"`phase`"+`: `+"`\"1-planning\"`"+`
- `+"`phase_label`"+`: `+"`\"Planificación\"`"+`
- `+"`pending_gate`"+`: `+"`\"planning\"`"+`
- `+"`contracts_frozen`"+`: `+"`false`"+`
- `+"`artifacts.plan`"+`: `+"`\"docs/plans/iteration-{N}.md\"`"+`
- `+"`updated_at`"+`: timestamp ISO-8601 UTC actual
- `+"`updated_by_skill`"+`: `+"`\"/%s\"`"+`
`, stateMarker, skillName)

	case skillName == "freeze":
		return fmt.Sprintf(`## %s (Harness v1.2)
Al finalizar, actualiza `+"`.agents/state.json`"+` estableciendo:
- `+"`phase`"+`: `+"`\"2-freeze\"`"+`
- `+"`phase_label`"+`: `+"`\"Congelación de Interfaces\"`"+`
- `+"`pending_gate`"+`: `+"`\"interface-freeze\"`"+`
- `+"`contracts_frozen`"+`: `+"`true`"+`
- `+"`schema_version`"+`: valor entero de `+"`SCHEMA_VERSION`"+`
- `+"`artifacts.interfaces`"+`: `+"`\"docs/architecture/interfaces.md\"`"+`
- `+"`updated_at`"+`: timestamp ISO-8601 UTC actual
- `+"`updated_by_skill`"+`: `+"`\"/freeze\"`"+`
`, stateMarker)

	case skillName == "mobile-audit":
		return fmt.Sprintf(`## %s (Harness v1.2)
Al finalizar, actualiza `+"`.agents/state.json`"+` estableciendo:
- `+"`phase`"+`: `+"`\"3b-mobile-audit\"`"+`
- `+"`phase_label`"+`: `+"`\"Auditoría Móvil\"`"+`
- `+"`checks.mobile_audit`"+`: `+"`\"pass\"`"+` | `+"`\"fail\"`"+`
- `+"`artifacts.mobile_audit`"+`: `+"`\"docs/qa/mobile-ui-audit.md\"`"+`
- `+"`updated_at`"+`: timestamp ISO-8601 UTC actual
- `+"`updated_by_skill`"+`: `+"`\"/mobile-audit\"`"+`
`, stateMarker)

	case skillName == "build":
		return fmt.Sprintf(`## %s (Harness v1.2)
Al finalizar, actualiza `+"`.agents/state.json`"+` estableciendo:
- `+"`phase`"+`: `+"`\"4-qa\"`"+`
- `+"`phase_label`"+`: `+"`\"Build, Playtest & QA\"`"+`
- `+"`checks.strict_scripts`"+`: `+"`\"X/Y\"`"+`
- `+"`checks.stylua`"+`: `+"`\"pass\"`"+` | `+"`\"fail\"`"+`
- `+"`checks.luau_lsp`"+`: `+"`\"pass\"`"+` | `+"`\"fail\"`"+`
- `+"`checks.deprecated_api_scan`"+`: `+"`\"pass\"`"+` | `+"`\"fail\"`"+`
- `+"`checks.rojo_build`"+`: `+"`\"pass\"`"+` | `+"`\"fail\"`"+`
- `+"`artifacts.build_report`"+`: `+"`\"docs/qa/build-report.md\"`"+`
- `+"`updated_at`"+`: timestamp ISO-8601 UTC actual
- `+"`updated_by_skill`"+`: `+"`\"/build\"`"+`
`, stateMarker)

	case skillName == "playtest":
		return fmt.Sprintf(`## %s (Harness v1.2)
Al finalizar, actualiza `+"`.agents/state.json`"+` estableciendo:
- `+"`phase`"+`: `+"`\"4-qa\"`"+`
- `+"`phase_label`"+`: `+"`\"Build, Playtest & QA\"`"+`
- `+"`pending_gate`"+`: `+"`\"integration\"`"+`
- `+"`checks.playtest_mcp`"+`: `+"`\"pass\"`"+` | `+"`\"fail\"`"+`
- `+"`artifacts.playtest_report`"+`: `+"`\"docs/qa/playtest-{N}.md\"`"+`
- `+"`updated_at`"+`: timestamp ISO-8601 UTC actual
- `+"`updated_by_skill`"+`: `+"`\"/playtest\"`"+`
`, stateMarker)

	case skillName == "commit":
		return fmt.Sprintf(`## %s (Harness v1.2)
Al finalizar, actualiza `+"`.agents/state.json`"+` estableciendo:
- `+"`phase`"+`: `+"`\"4b-commit\"`"+`
- `+"`phase_label`"+`: `+"`\"Commits Atómicos\"`"+`
- `+"`pending_gate`"+`: `+"`\"push-approval\"`"+` (si hay commits locales listos para promover) o `+"`null`"+`
- `+"`updated_at`"+`: timestamp ISO-8601 UTC actual
- `+"`updated_by_skill`"+`: `+"`\"/commit\"`"+`
`, stateMarker)

	case skillName == "report":
		return fmt.Sprintf(`## %s (Harness v1.2)
Al finalizar, actualiza `+"`.agents/state.json`"+` estableciendo:
- `+"`phase`"+`: `+"`\"5-report\"`"+`
- `+"`phase_label`"+`: `+"`\"Cierre de Iteración\"`"+`
- `+"`pending_gate`"+`: `+"`\"monetization\"`"+`
- `+"`artifacts.iteration_report`"+`: `+"`\"docs/reports/iteration-{N}.md\"`"+`
- `+"`updated_at`"+`: timestamp ISO-8601 UTC actual
- `+"`updated_by_skill`"+`: `+"`\"/report\"`"+`
`, stateMarker)

	default:
		return ""
	}
}

func nullableStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
