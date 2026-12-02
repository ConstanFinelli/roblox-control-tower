package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/models"

	"gopkg.in/yaml.v3"
)

var (
	reIterPlan    = regexp.MustCompile(`^iteration-(\d+).*\.md$`)
	reIterPlay    = regexp.MustCompile(`^playtest-(\d+)\.md$`)
	reIterReport  = regexp.MustCompile(`^iteration-(\d+).*\.md$`)
	reSchemaVer   = regexp.MustCompile(`SCHEMA_VERSION\s*=\s*(\d+)`)
	reSlugClean   = regexp.MustCompile(`[^a-z0-9]+`)
	phaseLabels   = map[string]string{
		"1-planning":      "Planificación",
		"2-freeze":        "Congelación de Interfaces",
		"2b-map-design":   "Diseño de Mapa & Blockout",
		"3a-execution":    "Ejecución Paralela",
		"3b-mobile-audit": "Auditoría Móvil",
		"4-qa":            "Build, Playtest & QA",
		"4b-commit":       "Commits Atómicos",
		"5-report":        "Cierre de Iteración",
		"idle":            "En Espera",
	}
)

// stateFileSchema mirrors .agents/state.json (Harness v1.2).
type stateFileSchema struct {
	ProjectID       string            `json:"project_id"`
	ProjectName     string            `json:"project_name"`
	HarnessVersion  string            `json:"harness_version"`
	Iteration       int               `json:"iteration"`
	Phase           string            `json:"phase"`
	PhaseLabel      string            `json:"phase_label"`
	PendingGate     *string           `json:"pending_gate"`
	ContractsFrozen *bool             `json:"contracts_frozen"`
	SchemaVersion   *int              `json:"schema_version"`
	Roblox          *models.RobloxIDs `json:"roblox"`
	Checks          *models.Checks    `json:"checks"`
	Artifacts       *models.Artifacts `json:"artifacts"`
	UpdatedAt       string            `json:"updated_at"`
	UpdatedBySkill  string            `json:"updated_by_skill"`
}

// DiscoverProjects finds all immediate subdirectories under rootDir that contain a .agents directory.
func DiscoverProjects(rootDir string) ([]string, error) {
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return nil, fmt.Errorf("read root dir %s: %w", rootDir, err)
	}
	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == "roblox-control-tower" {
			continue
		}
		candidate := filepath.Join(rootDir, name)
		agentsDir := filepath.Join(candidate, ".agents")
		info, err := os.Stat(agentsDir)
		if err == nil && info.IsDir() {
			paths = append(paths, candidate)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// ScanProject reads .agents/config.yaml, .agents/state.json (or infers v1.1 state),
// Luau strict counts, docs, QA screenshots, and read-only Git metadata.
func ScanProject(projectPath string) (models.Project, models.ProjectState, error) {
	absPath, err := filepath.Abs(projectPath)
	if err != nil {
		return models.Project{}, models.ProjectState{}, err
	}

	now := time.Now().UTC()
	dirName := filepath.Base(absPath)
	id := slugify(dirName)

	proj := models.Project{
		ID:             id,
		Name:           dirName,
		LocalPath:      absPath,
		HarnessVersion: "1.1",
		BuildMode:      "code-only",
		LastScannedAt:  now,
	}

	// 1. Parse .agents/config.yaml flexibly.
	cfgPath := filepath.Join(absPath, ".agents", "config.yaml")
	if rawCfg, err := os.ReadFile(cfgPath); err == nil {
		applyConfigYAML(rawCfg, &proj)
	}

	// 2. Gather objective filesystem metrics regardless of state.json presence.
	strictCount, totalScripts := countStrictLuauScripts(absPath)
	strictStr := fmt.Sprintf("%d/%d", strictCount, totalScripts)
	contractsFrozen, schemaVer := inspectContracts(absPath)
	artifacts, maxIter := discoverArtifacts(absPath)

	// 3. Read .agents/state.json if available, else infer from artifacts.
	var st models.ProjectState
	statePath := filepath.Join(absPath, ".agents", "state.json")
	if rawState, err := os.ReadFile(statePath); err == nil {
		var sf stateFileSchema
		if jsonErr := json.Unmarshal(rawState, &sf); jsonErr == nil {
			st = stateFromJSON(proj.ID, sf, strictStr, contractsFrozen, schemaVer, artifacts, now)
			if sf.ProjectName != "" {
				proj.Name = sf.ProjectName
			}
			if sf.HarnessVersion != "" {
				proj.HarnessVersion = sf.HarnessVersion
			}
			if sf.Roblox != nil {
				if sf.Roblox.UniverseID != "" {
					proj.RobloxUniverseID = sf.Roblox.UniverseID
				}
				if sf.Roblox.StagingPlaceID != "" {
					proj.StagingPlaceID = sf.Roblox.StagingPlaceID
				}
				if sf.Roblox.ProdPlaceID != "" {
					proj.ProdPlaceID = sf.Roblox.ProdPlaceID
				}
			}
		} else {
			st = inferState(absPath, proj.ID, maxIter, strictStr, contractsFrozen, schemaVer, artifacts, now)
		}
	} else {
		st = inferState(absPath, proj.ID, maxIter, strictStr, contractsFrozen, schemaVer, artifacts, now)
	}

	// 4. Read-only Git status.
	gitInfo := readGitInfo(absPath)
	if gitInfo.RemoteURL != "" {
		proj.GitRemoteURL = gitInfo.RemoteURL
	}
	st.GitBranch = gitInfo.Branch
	st.GitDirty = gitInfo.Dirty
	st.DirtyFiles = gitInfo.DirtyFiles
	st.UnpushedCommits = gitInfo.UnpushedCommits
	st.LastCommitSHA = gitInfo.LastSHA
	st.LastCommitMsg = gitInfo.LastMsg

	return proj, st, nil
}

func stateFromJSON(
	projectID string,
	sf stateFileSchema,
	strictStr string,
	contractsFrozen bool,
	schemaVer int,
	discoveredArtifacts models.Artifacts,
	now time.Time,
) models.ProjectState {
	st := models.ProjectState{
		ProjectID:       projectID,
		Iteration:       sf.Iteration,
		Phase:           sf.Phase,
		PhaseLabel:      sf.PhaseLabel,
		StateSource:     "state.json",
		ContractsFrozen: contractsFrozen,
		SchemaVersion:   schemaVer,
		Artifacts:       discoveredArtifacts,
		UpdatedBySkill:  sf.UpdatedBySkill,
		UpdatedAt:       now,
	}
	if st.Phase == "" {
		st.Phase = "idle"
	}
	if st.PhaseLabel == "" {
		st.PhaseLabel = phaseLabels[st.Phase]
	}
	if sf.PendingGate != nil {
		st.PendingGate = *sf.PendingGate
	}
	if sf.ContractsFrozen != nil {
		st.ContractsFrozen = *sf.ContractsFrozen
	}
	if sf.SchemaVersion != nil {
		st.SchemaVersion = *sf.SchemaVersion
	}
	if sf.Checks != nil {
		st.Checks = *sf.Checks
	}
	if st.Checks.StrictScripts == "" {
		st.Checks.StrictScripts = strictStr
	}
	normalizeChecks(&st.Checks)
	if sf.Artifacts != nil {
		if sf.Artifacts.Plan != "" {
			st.Artifacts.Plan = sf.Artifacts.Plan
		}
		if sf.Artifacts.Interfaces != "" {
			st.Artifacts.Interfaces = sf.Artifacts.Interfaces
		}
		if sf.Artifacts.MapLayout != "" {
			st.Artifacts.MapLayout = sf.Artifacts.MapLayout
		}
		if sf.Artifacts.AssetManifest != "" {
			st.Artifacts.AssetManifest = sf.Artifacts.AssetManifest
		}
		if sf.Artifacts.AssetPipeline != "" {
			st.Artifacts.AssetPipeline = sf.Artifacts.AssetPipeline
		}
		if sf.Artifacts.BuildReport != "" {
			st.Artifacts.BuildReport = sf.Artifacts.BuildReport
		}
		if sf.Artifacts.MobileAudit != "" {
			st.Artifacts.MobileAudit = sf.Artifacts.MobileAudit
		}
		if sf.Artifacts.PlaytestReport != "" {
			st.Artifacts.PlaytestReport = sf.Artifacts.PlaytestReport
		}
		if sf.Artifacts.IterationReport != "" {
			st.Artifacts.IterationReport = sf.Artifacts.IterationReport
		}
	}
	if sf.UpdatedAt != "" {
		if parsed, err := time.Parse(time.RFC3339, sf.UpdatedAt); err == nil {
			st.UpdatedAt = parsed.UTC()
		}
	}
	return st
}

func inferState(
	projectPath, projectID string,
	maxIter int,
	strictStr string,
	contractsFrozen bool,
	schemaVer int,
	artifacts models.Artifacts,
	now time.Time,
) models.ProjectState {
	checks := models.Checks{
		StrictScripts:     strictStr,
		Stylua:            "pending",
		LuauLSP:           "pending",
		DeprecatedAPIScan: "pending",
		RojoBuild:         "pending",
		MobileAudit:       "pending",
		PlaytestMCP:       "pending",
	}

	if artifacts.BuildReport != "" {
		status := inspectReportStatus(filepath.Join(projectPath, artifacts.BuildReport))
		checks.RojoBuild = status
		checks.Stylua = status
		checks.LuauLSP = status
		checks.DeprecatedAPIScan = status
	}
	if artifacts.MobileAudit != "" {
		checks.MobileAudit = inspectReportStatus(filepath.Join(projectPath, artifacts.MobileAudit))
	}
	if artifacts.PlaytestReport != "" {
		checks.PlaytestMCP = inspectReportStatus(filepath.Join(projectPath, artifacts.PlaytestReport))
	}

	phase := "idle"
	pendingGate := ""

	switch {
	case artifacts.IterationReport != "":
		phase = "5-report"
		pendingGate = "monetization"
	case artifacts.PlaytestReport != "" || artifacts.BuildReport != "" || artifacts.MobileAudit != "":
		phase = "4-qa"
		pendingGate = "integration"
	case contractsFrozen && hasGameplayOrUICode(projectPath):
		phase = "3a-execution"
	case contractsFrozen:
		phase = "2-freeze"
		pendingGate = "interface-freeze"
	case artifacts.Plan != "":
		phase = "1-planning"
		pendingGate = "planning"
	}

	return models.ProjectState{
		ProjectID:       projectID,
		Iteration:       maxIter,
		Phase:           phase,
		PhaseLabel:      phaseLabels[phase],
		PendingGate:     pendingGate,
		StateSource:     "inferred",
		ContractsFrozen: contractsFrozen,
		SchemaVersion:   schemaVer,
		Checks:          checks,
		Artifacts:       artifacts,
		UpdatedAt:       newestArtifactModTime(projectPath, artifacts, now),
	}
}

func normalizeChecks(c *models.Checks) {
	if c.Stylua == "" {
		c.Stylua = "pending"
	}
	if c.LuauLSP == "" {
		c.LuauLSP = "pending"
	}
	if c.DeprecatedAPIScan == "" {
		c.DeprecatedAPIScan = "pending"
	}
	if c.RojoBuild == "" {
		c.RojoBuild = "pending"
	}
	if c.MobileAudit == "" {
		c.MobileAudit = "pending"
	}
	if c.PlaytestMCP == "" {
		c.PlaytestMCP = "pending"
	}
}

func applyConfigYAML(raw []byte, proj *models.Project) {
	var data map[string]any
	if err := yaml.Unmarshal(raw, &data); err != nil {
		return
	}

	if v := getString(data, "version"); v != "" {
		proj.HarnessVersion = normalizeHarnessVersion(v)
	}
	if v := getString(data, "harness_version"); v != "" {
		proj.HarnessVersion = normalizeHarnessVersion(v)
	}
	if v := getString(data, "build_mode"); v != "" {
		proj.BuildMode = v
	}

	switch p := data["project"].(type) {
	case string:
		if strings.TrimSpace(p) != "" {
			proj.Name = strings.TrimSpace(p)
		}
	case map[string]any:
		if dn := getString(p, "display_name"); dn != "" {
			proj.Name = dn
		} else if n := getString(p, "name"); n != "" {
			proj.Name = n
		}
		if g := getString(p, "genre"); g != "" {
			proj.Genre = g
		}
		if hv := getString(p, "harness_version"); hv != "" {
			proj.HarnessVersion = normalizeHarnessVersion(hv)
		} else if v := getString(p, "version"); v != "" && proj.HarnessVersion == "1.1" {
			proj.HarnessVersion = normalizeHarnessVersion(v)
		}
		if pid := getString(p, "place_id"); pid != "" {
			proj.StagingPlaceID = pid
		}
		if uid := getString(p, "universe_id"); uid != "" {
			proj.RobloxUniverseID = uid
		}
	}

	if title := getString(data, "title"); title != "" && (proj.Name == "" || proj.Name == filepath.Base(proj.LocalPath)) {
		proj.Name = title
	}

	if r, ok := data["roblox"].(map[string]any); ok {
		if uid := getString(r, "universe_id"); uid != "" {
			proj.RobloxUniverseID = uid
		}
		if sp := getString(r, "staging_place_id"); sp != "" {
			proj.StagingPlaceID = sp
		}
		if pp := getString(r, "prod_place_id"); pp != "" {
			proj.ProdPlaceID = pp
		}
	}
}

func normalizeHarnessVersion(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "1" || v == "1.0" {
		return "1.0"
	}
	return v
}

func getString(m map[string]any, key string) string {
	val, ok := m[key]
	if !ok || val == nil {
		return ""
	}
	switch t := val.(type) {
	case string:
		return strings.TrimSpace(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", t), "0"), ".")
	default:
		return fmt.Sprintf("%v", t)
	}
}

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = reSlugClean.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "project"
	}
	return s
}

func countStrictLuauScripts(projectPath string) (strict int, total int) {
	srcDir := filepath.Join(projectPath, "src")
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return 0, 0
	}
	_ = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".luau") || strings.HasSuffix(d.Name(), ".lua") {
			total++
			if hasStrictDirective(path) {
				strict++
			}
		}
		return nil
	})
	return strict, total
}

func hasStrictDirective(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 256)
	n, _ := f.Read(buf)
	head := string(buf[:n])
	lines := strings.SplitN(head, "\n", 4)
	limit := len(lines)
	if limit > 3 {
		limit = 3
	}
	for i := 0; i < limit; i++ {
		if strings.Contains(lines[i], "--!strict") {
			return true
		}
	}
	return false
}

func inspectContracts(projectPath string) (frozen bool, schemaVersion int) {
	typesOK := fileExists(filepath.Join(projectPath, "src", "ReplicatedStorage", "Types.luau"))
	remotesOK := fileExists(filepath.Join(projectPath, "src", "ReplicatedStorage", "Remotes.luau"))
	schemaPath := filepath.Join(projectPath, "src", "ReplicatedStorage", "DataSchema.luau")
	schemaOK := fileExists(schemaPath)
	interfacesOK := fileExists(filepath.Join(projectPath, "docs", "architecture", "interfaces.md"))

	frozen = typesOK && remotesOK && schemaOK && interfacesOK
	if schemaOK {
		if raw, err := os.ReadFile(schemaPath); err == nil {
			if m := reSchemaVer.FindSubmatch(raw); len(m) == 2 {
				if v, err := strconv.Atoi(string(m[1])); err == nil {
					schemaVersion = v
				}
			}
		}
	}
	return frozen, schemaVersion
}

func hasGameplayOrUICode(projectPath string) bool {
	dirs := []string{
		filepath.Join(projectPath, "src", "ServerScriptService", "Gameplay"),
		filepath.Join(projectPath, "src", "ServerScriptService", "Economy"),
		filepath.Join(projectPath, "src", "ServerScriptService", "World"),
		filepath.Join(projectPath, "src", "StarterPlayerScripts", "UI"),
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".luau") {
				return true
			}
		}
	}
	return false
}

func discoverArtifacts(projectPath string) (models.Artifacts, int) {
	var art models.Artifacts
	maxIter := 0

	var bestPlan string
	bestPlanIter := -1
	if entries, err := os.ReadDir(filepath.Join(projectPath, "docs", "plans")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if m := reIterPlan.FindStringSubmatch(e.Name()); len(m) == 2 {
				n, _ := strconv.Atoi(m[1])
				if n > maxIter {
					maxIter = n
				}
				if n > bestPlanIter {
					bestPlanIter = n
					bestPlan = filepath.ToSlash(filepath.Join("docs", "plans", e.Name()))
				}
			}
		}
	}
	art.Plan = bestPlan

	if fileExists(filepath.Join(projectPath, "docs", "architecture", "interfaces.md")) {
		art.Interfaces = "docs/architecture/interfaces.md"
	}
	if fileExists(filepath.Join(projectPath, "docs", "specs", "map-layout.md")) {
		art.MapLayout = "docs/specs/map-layout.md"
	}
	if fileExists(filepath.Join(projectPath, "docs", "specs", "asset-manifest.md")) {
		art.AssetManifest = "docs/specs/asset-manifest.md"
	}
	if fileExists(filepath.Join(projectPath, "docs", "architecture", "asset-pipeline.md")) {
		art.AssetPipeline = "docs/architecture/asset-pipeline.md"
	}
	if fileExists(filepath.Join(projectPath, "docs", "qa", "build-report.md")) {
		art.BuildReport = "docs/qa/build-report.md"
	}
	if fileExists(filepath.Join(projectPath, "docs", "qa", "mobile-ui-audit.md")) {
		art.MobileAudit = "docs/qa/mobile-ui-audit.md"
	}

	var bestPlay string
	bestPlayIter := -1
	if entries, err := os.ReadDir(filepath.Join(projectPath, "docs", "qa")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if m := reIterPlay.FindStringSubmatch(e.Name()); len(m) == 2 {
				n, _ := strconv.Atoi(m[1])
				if n > maxIter {
					maxIter = n
				}
				if n > bestPlayIter {
					bestPlayIter = n
					bestPlay = filepath.ToSlash(filepath.Join("docs", "qa", e.Name()))
				}
			}
		}
	}
	art.PlaytestReport = bestPlay

	// Only attach iteration report if it matches the latest iteration (or no later plan exists).
	var bestReport string
	bestReportIter := -1
	if entries, err := os.ReadDir(filepath.Join(projectPath, "docs", "reports")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if m := reIterReport.FindStringSubmatch(e.Name()); len(m) == 2 {
				n, _ := strconv.Atoi(m[1])
				if n > maxIter {
					maxIter = n
				}
				if n > bestReportIter {
					bestReportIter = n
					bestReport = filepath.ToSlash(filepath.Join("docs", "reports", e.Name()))
				}
			}
		}
	}
	if bestReportIter >= maxIter && bestReport != "" {
		art.IterationReport = bestReport
	}

	if maxIter == 0 && (art.Interfaces != "" || art.BuildReport != "" || fileExists(filepath.Join(projectPath, "docs", "backlog.md"))) {
		maxIter = 1
	}

	return art, maxIter
}

func inspectReportStatus(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "pending"
	}
	upper := strings.ToUpper(string(raw))
	if strings.Contains(upper, "FAIL") || strings.Contains(upper, "FALLIDO") || strings.Contains(upper, "❌") || strings.Contains(upper, "BLOCKED") {
		return "fail"
	}
	if strings.Contains(upper, "PASS") || strings.Contains(upper, "APROBADO") || strings.Contains(upper, "✅") || strings.Contains(upper, "EXIT CODE: 0") || strings.Contains(upper, "EXIT CODE 0") {
		return "pass"
	}
	return "pass"
}

func newestArtifactModTime(projectPath string, art models.Artifacts, fallback time.Time) time.Time {
	candidates := []string{art.IterationReport, art.PlaytestReport, art.MobileAudit, art.BuildReport, art.Interfaces, art.Plan}
	var newest time.Time
	for _, rel := range candidates {
		if rel == "" {
			continue
		}
		if info, err := os.Stat(filepath.Join(projectPath, rel)); err == nil {
			if info.ModTime().After(newest) {
				newest = info.ModTime().UTC()
			}
		}
	}
	if newest.IsZero() {
		return fallback
	}
	return newest
}

type gitInfo struct {
	Branch          string
	Dirty           bool
	DirtyFiles      int
	UnpushedCommits int
	RemoteURL       string
	LastSHA         string
	LastMsg         string
}

func readGitInfo(projectPath string) gitInfo {
	if _, err := os.Stat(filepath.Join(projectPath, ".git")); err != nil {
		return gitInfo{}
	}
	var info gitInfo
	if out, err := runGit(projectPath, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		info.Branch = strings.TrimSpace(out)
	}
	if out, err := runGit(projectPath, "status", "--porcelain"); err == nil {
		lines := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
		count := 0
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				count++
			}
		}
		info.DirtyFiles = count
		info.Dirty = count > 0
	}
	if out, err := runGit(projectPath, "rev-list", "--count", "@{u}..HEAD"); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(out)); err == nil {
			info.UnpushedCommits = n
		}
	}
	if out, err := runGit(projectPath, "config", "--get", "remote.origin.url"); err == nil {
		info.RemoteURL = strings.TrimSpace(out)
	}
	if out, err := runGit(projectPath, "log", "-1", "--format=%h|%s"); err == nil {
		parts := strings.SplitN(strings.TrimSpace(out), "|", 2)
		if len(parts) == 2 {
			info.LastSHA = parts[0]
			info.LastMsg = parts[1]
		}
	}
	return info
}

func runGit(projectPath string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	fullArgs := append([]string{"-C", projectPath}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

// ListDocs enumerates Markdown files under a project's docs/ directory.
func ListDocs(projectPath string) []models.DocEntry {
	docsDir := filepath.Join(projectPath, "docs")
	info, err := os.Stat(docsDir)
	if err != nil || !info.IsDir() {
		return nil
	}

	var docs []models.DocEntry
	_ = filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		rel, err := filepath.Rel(projectPath, path)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		var modTime time.Time
		if st, err := d.Info(); err == nil {
			modTime = st.ModTime().UTC()
		}
		docs = append(docs, models.DocEntry{
			Path:     relSlash,
			Name:     d.Name(),
			Category: categorizeDoc(relSlash),
			ModTime:  modTime,
		})
		return nil
	})

	sort.Slice(docs, func(i, j int) bool {
		if docs[i].Category != docs[j].Category {
			return categoryWeight(docs[i].Category) < categoryWeight(docs[j].Category)
		}
		return docs[i].Path < docs[j].Path
	})
	return docs
}

func categorizeDoc(relSlash string) string {
	lower := strings.ToLower(relSlash)
	switch {
	case strings.Contains(lower, "gdd") || strings.Contains(lower, "idea_negocio") || strings.Contains(lower, "documento_de_dise"):
		return "gdd"
	case strings.HasSuffix(lower, "/backlog.md"):
		return "backlog"
	case strings.HasPrefix(lower, "docs/architecture/"):
		return "architecture"
	case strings.HasPrefix(lower, "docs/plans/"):
		return "plans"
	case strings.HasPrefix(lower, "docs/qa/"):
		return "qa"
	case strings.HasPrefix(lower, "docs/reports/"):
		return "reports"
	case strings.HasPrefix(lower, "docs/specs/"):
		return "specs"
	default:
		return "other"
	}
}

func categoryWeight(cat string) int {
	switch cat {
	case "gdd":
		return 1
	case "backlog":
		return 2
	case "architecture":
		return 3
	case "plans":
		return 4
	case "specs":
		return 5
	case "qa":
		return 6
	case "reports":
		return 7
	default:
		return 8
	}
}

// ListScreenshots enumerates QA images under docs/qa/.
func ListScreenshots(projectPath string) []models.ScreenshotEntry {
	qaDir := filepath.Join(projectPath, "docs", "qa")
	info, err := os.Stat(qaDir)
	if err != nil || !info.IsDir() {
		return nil
	}

	var shots []models.ScreenshotEntry
	_ = filepath.WalkDir(qaDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		lower := strings.ToLower(d.Name())
		if !strings.HasSuffix(lower, ".png") && !strings.HasSuffix(lower, ".jpg") &&
			!strings.HasSuffix(lower, ".jpeg") && !strings.HasSuffix(lower, ".webp") {
			return nil
		}
		rel, err := filepath.Rel(projectPath, path)
		if err != nil {
			return nil
		}
		var modTime time.Time
		if st, err := d.Info(); err == nil {
			modTime = st.ModTime().UTC()
		}
		shots = append(shots, models.ScreenshotEntry{
			Path:    filepath.ToSlash(rel),
			Name:    d.Name(),
			ModTime: modTime,
		})
		return nil
	})
	sort.Slice(shots, func(i, j int) bool {
		return shots[i].ModTime.After(shots[j].ModTime)
	})
	return shots
}

// SafeResolvePath validates relPath and returns an absolute path strictly contained inside projectRoot.
func SafeResolvePath(projectRoot, relPath string) (string, error) {
	if strings.TrimSpace(relPath) == "" {
		return "", errors.New("empty path")
	}
	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return "", err
	}
	cleanRel := filepath.Clean(filepath.FromSlash(relPath))
	if filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") {
		return "", errors.New("invalid path traversal")
	}
	candidate := filepath.Join(absRoot, cleanRel)

	// Verify lexical containment first.
	relCheck, err := filepath.Rel(absRoot, candidate)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes project root")
	}

	// Verify symlink containment when file exists.
	if resolvedRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		if resolvedTarget, err := filepath.EvalSymlinks(candidate); err == nil {
			relSym, err := filepath.Rel(resolvedRoot, resolvedTarget)
			if err != nil || relSym == ".." || strings.HasPrefix(relSym, ".."+string(filepath.Separator)) {
				return "", errors.New("symlink escapes project root")
			}
			return resolvedTarget, nil
		}
	}
	return candidate, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
