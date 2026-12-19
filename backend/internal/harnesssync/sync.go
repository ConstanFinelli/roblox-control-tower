package harnesssync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/models"
)

const coreVersionTargetRel = ".agents/VERSION"

type syncEntry struct {
	srcRel          string
	dstRel          string
	createIfMissing bool
}

var (
	syncableSubdirs = []string{"agents", "commands", "rules", "skills", "scripts"}
	syncableExts    = map[string]bool{
		".md":   true,
		".luau": true,
	}
	// Lista explícita de archivos obsoletos de v1.x a retirar en v2.0 sin tocar skills custom del proyecto.
	deprecatedCorePaths = []string{
		".agents/agents/director.md",
		".agents/agents/design-lead.md",
		".agents/agents/mobile-ui-dev.md",
		".agents/agents/git-keeper.md",
		".agents/commands/plan.md",
	}
	protectedPaths = []string{
		".agents/config.yaml",
		".agents/state.json",
		"default.project.json",
		"src/**",
		"docs/**",
	}
	createIfMissingEntries = []syncEntry{
		{
			srcRel:          "templates/lessons.md.tmpl",
			dstRel:          "docs/lessons.md",
			createIfMissing: true,
		},
	}
)

// ReadCoreVersion reads VERSION from harness-core.
func ReadCoreVersion(coreDir string) string {
	raw, err := os.ReadFile(filepath.Join(coreDir, "VERSION"))
	if err != nil {
		return "2.0.0"
	}
	v := strings.TrimSpace(string(raw))
	if v == "" {
		return "2.0.0"
	}
	return v
}

// ListCoreSyncFiles returns relative paths (e.g. ".agents/rules/luau-style.md",
// ".agents/scripts/state.luau") that exist directly at filepath.Join(coreDir, rel).
func ListCoreSyncFiles(coreDir string) ([]string, error) {
	agentsRoot := filepath.Join(coreDir, ".agents")
	if info, err := os.Stat(agentsRoot); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("harness-core inválido: no existe %s", agentsRoot)
	}
	var files []string

	rootSyncFiles := []string{"AGENTS.md"} // podés sumar "CLAUDE.md" si usás un stub que apunte a AGENTS.md
	for _, name := range rootSyncFiles {
		full := filepath.Join(coreDir, name)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			files = append(files, name)
		}
	}

	for _, sub := range syncableSubdirs {
		subDir := filepath.Join(agentsRoot, sub)
		if info, err := os.Stat(subDir); err != nil || !info.IsDir() {
			continue
		}
		err := filepath.WalkDir(subDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(name))
			if !syncableExts[ext] {
				return nil
			}
			rel, err := filepath.Rel(coreDir, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

// listCoreSyncEntries incluye el mapeo VERSION -> .agents/VERSION además de ListCoreSyncFiles.
func listCoreSyncEntries(coreDir string) ([]syncEntry, error) {
	files, err := ListCoreSyncFiles(coreDir)
	if err != nil {
		return nil, err
	}
	entries := make([]syncEntry, 0, len(files)+1)
	if info, err := os.Stat(filepath.Join(coreDir, "VERSION")); err == nil && !info.IsDir() {
		entries = append(entries, syncEntry{
			srcRel: "VERSION",
			dstRel: coreVersionTargetRel,
		})
	}
	for _, rel := range files {
		entries = append(entries, syncEntry{
			srcRel: rel,
			dstRel: rel,
		})
	}
	for _, entry := range createIfMissingEntries {
		full := filepath.Join(coreDir, filepath.FromSlash(entry.srcRel))
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			entries = append(entries, entry)
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].dstRel < entries[j].dstRel
	})
	return entries, nil
}

// ComputeSyncPlan compares harness-core syncable files against a target project without mutating anything.
func ComputeSyncPlan(coreDir, projectPath, projectID, projectName, currentVersion string) (models.SyncPlan, error) {
	coreVersion := ReadCoreVersion(coreDir)
	coreEntries, err := listCoreSyncEntries(coreDir)
	if err != nil {
		return models.SyncPlan{}, err
	}

	plan := models.SyncPlan{
		ProjectID:      projectID,
		ProjectName:    projectName,
		CurrentVersion: currentVersion,
		CoreVersion:    coreVersion,
		ProtectedFiles: append([]string{}, protectedPaths...),
		Files:          make([]models.SyncFileDiff, 0, len(coreEntries)+len(deprecatedCorePaths)),
	}

	for _, entry := range coreEntries {
		rel := entry.dstRel
		srcPath := filepath.Join(coreDir, filepath.FromSlash(entry.srcRel))
		dstPath := filepath.Join(projectPath, filepath.FromSlash(entry.dstRel))

		srcBytes, err := os.ReadFile(srcPath)
		if err != nil {
			return models.SyncPlan{}, fmt.Errorf("read core file %s: %w", entry.srcRel, err)
		}

		dstBytes, err := os.ReadFile(dstPath)
		if os.IsNotExist(err) {
			plan.AddedCount++
			plan.Files = append(plan.Files, models.SyncFileDiff{
				Path:   rel,
				Status: "added",
				Diff:   formatAddedPreview(srcBytes),
			})
			continue
		}
		if err != nil {
			return models.SyncPlan{}, fmt.Errorf("read project file %s: %w", rel, err)
		}

		// Si el archivo ya existe y es create-if-missing, nunca reportar diff ni sobrescribir.
		if entry.createIfMissing {
			plan.UnchangedCount++
			plan.Files = append(plan.Files, models.SyncFileDiff{
				Path:   rel,
				Status: "unchanged",
			})
			continue
		}

		if sha256.Sum256(srcBytes) == sha256.Sum256(dstBytes) {
			plan.UnchangedCount++
			plan.Files = append(plan.Files, models.SyncFileDiff{
				Path:   rel,
				Status: "unchanged",
			})
			continue
		}

		plan.ModifiedCount++
		plan.Files = append(plan.Files, models.SyncFileDiff{
			Path:   rel,
			Status: "modified",
			Diff:   computeLineDiff(dstBytes, srcBytes),
		})
	}

	// Reportar archivos obsoletos de v1.x presentes en el proyecto destino.
	for _, rel := range deprecatedCorePaths {
		dstPath := filepath.Join(projectPath, filepath.FromSlash(rel))
		dstBytes, err := os.ReadFile(dstPath)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return models.SyncPlan{}, fmt.Errorf("read deprecated file %s: %w", rel, err)
		}
		plan.ModifiedCount++
		plan.Files = append(plan.Files, models.SyncFileDiff{
			Path:   rel,
			Status: "deleted",
			Diff:   formatDeletedPreview(dstBytes),
		})
	}

	return plan, nil
}

// ApplySync copies syncable harness-core files into projectPath while leaving protected files untouched.
func ApplySync(coreDir, projectPath string, createBranch bool) (models.SyncApplyResult, error) {
	return ApplySyncWithOptions(coreDir, projectPath, models.SyncApplyRequest{
		CreateBranch: createBranch,
	})
}

// ApplySyncWithOptions copies syncable harness-core files, prunes deprecated v1.x files,
// and optionally creates an isolated atomic commit for .agents/ files and/or executes
// an explicitly confirmed git push.
func ApplySyncWithOptions(coreDir, projectPath string, opts models.SyncApplyRequest) (models.SyncApplyResult, error) {
	if opts.AutoPush && !opts.ConfirmPush {
		return models.SyncApplyResult{}, errors.New("auto_push requiere confirmación explícita (confirm_push: true)")
	}
	if opts.AutoPush && !opts.AutoCommit {
		return models.SyncApplyResult{}, errors.New("auto_push requiere auto_commit: true")
	}

	coreVersion := ReadCoreVersion(coreDir)
	coreEntries, err := listCoreSyncEntries(coreDir)
	if err != nil {
		return models.SyncApplyResult{}, err
	}

	res := models.SyncApplyResult{
		CoreVersion:      coreVersion,
		SkippedProtected: append([]string{}, protectedPaths...),
	}

	hasGitRepo := false
	if _, err := os.Stat(filepath.Join(projectPath, ".git")); err == nil {
		hasGitRepo = true
	}

	if opts.CreateBranch {
		branchName := "chore/harness-sync-v" + coreVersion
		if err := ensureCleanAndSwitchBranch(projectPath, branchName); err != nil {
			return res, err
		}
		res.BranchCreated = branchName
	}

	var writtenFiles []string
	var deletedTrackedFiles []string

	for _, entry := range coreEntries {
		rel := entry.dstRel
		srcPath := filepath.Join(coreDir, filepath.FromSlash(entry.srcRel))
		dstPath := filepath.Join(projectPath, filepath.FromSlash(entry.dstRel))

		if entry.createIfMissing {
			if _, err := os.Stat(dstPath); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return res, fmt.Errorf("stat project file %s: %w", entry.dstRel, err)
			}
		}

		srcBytes, err := os.ReadFile(srcPath)
		if err != nil {
			return res, err
		}
		if dstBytes, err := os.ReadFile(dstPath); err == nil && sha256.Sum256(srcBytes) == sha256.Sum256(dstBytes) {
			continue
		}

		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(dstPath, srcBytes, 0o644); err != nil {
			return res, err
		}
		writtenFiles = append(writtenFiles, rel)
		res.UpdatedFiles = append(res.UpdatedFiles, rel)
	}

	// Retirar archivos obsoletos de v1.x (solo la lista explícita).
	for _, rel := range deprecatedCorePaths {
		dstPath := filepath.Join(projectPath, filepath.FromSlash(rel))
		if _, err := os.Stat(dstPath); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return res, err
		}

		wasTracked := hasGitRepo && isTrackedInGit(projectPath, rel)
		if err := os.Remove(dstPath); err != nil {
			return res, fmt.Errorf("remove deprecated file %s: %w", rel, err)
		}
		if wasTracked {
			deletedTrackedFiles = append(deletedTrackedFiles, rel)
		}
		res.UpdatedFiles = append(res.UpdatedFiles, rel)
	}

	if opts.AutoCommit && (len(writtenFiles) > 0 || len(deletedTrackedFiles) > 0) {
		if !hasGitRepo {
			return res, errors.New("el proyecto no es un repositorio git; no se pudo hacer commit")
		}
		if len(writtenFiles) > 0 {
			addArgs := append([]string{"add", "--"}, writtenFiles...)
			if _, err := runGit(projectPath, addArgs...); err != nil {
				return res, fmt.Errorf("git add falló: %w", err)
			}
		}
		if len(deletedTrackedFiles) > 0 {
			rmArgs := append([]string{"rm", "--cached", "--ignore-unmatch", "--"}, deletedTrackedFiles...)
			if _, err := runGit(projectPath, rmArgs...); err != nil {
				return res, fmt.Errorf("git rm --cached falló: %w", err)
			}
		}
		commitMsg := fmt.Sprintf("chore(harness): sync harness-core v%s", coreVersion)
		if _, err := runGit(projectPath, "commit", "-m", commitMsg); err != nil {
			return res, fmt.Errorf("git commit falló: %w", err)
		}
		if sha, err := runGit(projectPath, "rev-parse", "--short", "HEAD"); err == nil {
			res.CommitSHA = strings.TrimSpace(sha)
		}
		res.CommitMessage = commitMsg
	}

	if opts.AutoPush && opts.ConfirmPush && res.CommitSHA != "" {
		var pushArgs []string
		if res.BranchCreated != "" {
			pushArgs = []string{"push", "-u", "origin", res.BranchCreated}
		} else {
			pushArgs = []string{"push"}
		}
		out, err := runGitWithTimeout(projectPath, 30*time.Second, pushArgs...)
		if err != nil {
			return res, fmt.Errorf("git push falló: %w", err)
		}
		res.Pushed = true
		res.PushOutput = strings.TrimSpace(out)
	}

	return res, nil
}

func isTrackedInGit(projectPath, rel string) bool {
	_, err := runGit(projectPath, "ls-files", "--error-unmatch", "--", rel)
	return err == nil
}

func ensureCleanAndSwitchBranch(projectPath, branchName string) error {
	if _, err := os.Stat(filepath.Join(projectPath, ".git")); err != nil {
		return errors.New("el proyecto no es un repositorio git; no se puede crear rama")
	}
	statusOut, err := runGit(projectPath, "status", "--porcelain")
	if err != nil {
		return fmt.Errorf("git status falló: %w", err)
	}
	if strings.TrimSpace(statusOut) != "" {
		return errors.New("el repositorio tiene cambios sin commitear; commitea antes de sincronizar en una rama nueva")
	}
	if _, err := runGit(projectPath, "checkout", "-B", branchName); err != nil {
		return fmt.Errorf("no se pudo crear/cambiar a rama %s: %w", branchName, err)
	}
	return nil
}

func runGit(projectPath string, args ...string) (string, error) {
	return runGitWithTimeout(projectPath, 8*time.Second, args...)
}

func runGitWithTimeout(projectPath string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", projectPath}, args...)...)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	combined := strings.TrimSpace(out.String())
	if combined == "" {
		combined = strings.TrimSpace(stderr.String())
	}
	return combined, nil
}

func formatAddedPreview(src []byte) string {
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	limit := len(lines)
	if limit > 30 {
		limit = 30
	}
	var b strings.Builder
	for i := 0; i < limit; i++ {
		b.WriteString("+ ")
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	if len(lines) > limit {
		fmt.Fprintf(&b, "... (+%d líneas más)\n", len(lines)-limit)
	}
	return b.String()
}

func formatDeletedPreview(old []byte) string {
	lines := strings.Split(strings.ReplaceAll(string(old), "\r\n", "\n"), "\n")
	limit := len(lines)
	if limit > 30 {
		limit = 30
	}
	var b strings.Builder
	for i := 0; i < limit; i++ {
		b.WriteString("- ")
		b.WriteString(lines[i])
		b.WriteByte('\n')
	}
	if len(lines) > limit {
		fmt.Fprintf(&b, "... (-%d líneas más)\n", len(lines)-limit)
	}
	return b.String()
}

func computeLineDiff(oldBytes, newBytes []byte) string {
	oldLines := strings.Split(strings.ReplaceAll(string(oldBytes), "\r\n", "\n"), "\n")
	newLines := strings.Split(strings.ReplaceAll(string(newBytes), "\r\n", "\n"), "\n")

	m, n := len(oldLines), len(newLines)
	// Fallback for very large files
	if m*n > 150000 {
		return fmt.Sprintf("--- proyecto (%d líneas)\n+++ harness-core (%d líneas)\n", m, n)
	}

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var b strings.Builder
	i, j := 0, 0
	for i < m && j < n {
		if oldLines[i] == newLines[j] {
			b.WriteString("  ")
			b.WriteString(oldLines[i])
			b.WriteByte('\n')
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			b.WriteString("- ")
			b.WriteString(oldLines[i])
			b.WriteByte('\n')
			i++
		} else {
			b.WriteString("+ ")
			b.WriteString(newLines[j])
			b.WriteByte('\n')
			j++
		}
	}
	for ; i < m; i++ {
		b.WriteString("- ")
		b.WriteString(oldLines[i])
		b.WriteByte('\n')
	}
	for ; j < n; j++ {
		b.WriteString("+ ")
		b.WriteString(newLines[j])
		b.WriteByte('\n')
	}
	return b.String()
}
