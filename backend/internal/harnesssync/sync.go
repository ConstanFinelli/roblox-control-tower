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

var (
	syncableSubdirs = []string{"agents", "commands", "rules", "skills"}
	protectedPaths  = []string{
		".agents/config.yaml",
		".agents/state.json",
		"default.project.json",
		"src/**",
		"docs/**",
	}
)

// ReadCoreVersion reads VERSION from harness-core.
func ReadCoreVersion(coreDir string) string {
	raw, err := os.ReadFile(filepath.Join(coreDir, "VERSION"))
	if err != nil {
		return "1.2.0"
	}
	v := strings.TrimSpace(string(raw))
	if v == "" {
		return "1.2.0"
	}
	return v
}

// ListCoreSyncFiles returns relative paths (e.g. ".agents/rules/luau-style.md") inside harness-core/.agents.
func ListCoreSyncFiles(coreDir string) ([]string, error) {
	agentsRoot := filepath.Join(coreDir, ".agents")
	var files []string
	for _, sub := range syncableSubdirs {
		subDir := filepath.Join(agentsRoot, sub)
		if info, err := os.Stat(subDir); err != nil || !info.IsDir() {
			continue
		}
		err := filepath.WalkDir(subDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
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

// ComputeSyncPlan compares harness-core syncable files against a target project without mutating anything.
func ComputeSyncPlan(coreDir, projectPath, projectID, projectName, currentVersion string) (models.SyncPlan, error) {
	coreVersion := ReadCoreVersion(coreDir)
	coreFiles, err := ListCoreSyncFiles(coreDir)
	if err != nil {
		return models.SyncPlan{}, err
	}

	plan := models.SyncPlan{
		ProjectID:      projectID,
		ProjectName:    projectName,
		CurrentVersion: currentVersion,
		CoreVersion:    coreVersion,
		ProtectedFiles: append([]string{}, protectedPaths...),
		Files:          make([]models.SyncFileDiff, 0, len(coreFiles)),
	}

	for _, rel := range coreFiles {
		srcPath := filepath.Join(coreDir, filepath.FromSlash(rel))
		dstPath := filepath.Join(projectPath, filepath.FromSlash(rel))

		srcBytes, err := os.ReadFile(srcPath)
		if err != nil {
			return models.SyncPlan{}, fmt.Errorf("read core file %s: %w", rel, err)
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

	return plan, nil
}

// ApplySync copies syncable harness-core files into projectPath while leaving protected files untouched.
func ApplySync(coreDir, projectPath string, createBranch bool) (models.SyncApplyResult, error) {
	return ApplySyncWithOptions(coreDir, projectPath, models.SyncApplyRequest{
		CreateBranch: createBranch,
	})
}

// ApplySyncWithOptions copies syncable harness-core files and optionally creates an isolated
// atomic commit for .agents/ files and/or executes an explicitly confirmed git push.
func ApplySyncWithOptions(coreDir, projectPath string, opts models.SyncApplyRequest) (models.SyncApplyResult, error) {
	if opts.AutoPush && !opts.ConfirmPush {
		return models.SyncApplyResult{}, errors.New("auto_push requiere confirmación explícita (confirm_push: true)")
	}
	if opts.AutoPush && !opts.AutoCommit {
		return models.SyncApplyResult{}, errors.New("auto_push requiere auto_commit: true")
	}

	coreVersion := ReadCoreVersion(coreDir)
	coreFiles, err := ListCoreSyncFiles(coreDir)
	if err != nil {
		return models.SyncApplyResult{}, err
	}

	res := models.SyncApplyResult{
		CoreVersion:      coreVersion,
		SkippedProtected: append([]string{}, protectedPaths...),
	}

	if opts.CreateBranch {
		branchName := "chore/harness-sync-v" + coreVersion
		if err := ensureCleanAndSwitchBranch(projectPath, branchName); err != nil {
			return res, err
		}
		res.BranchCreated = branchName
	}

	for _, rel := range coreFiles {
		srcPath := filepath.Join(coreDir, filepath.FromSlash(rel))
		dstPath := filepath.Join(projectPath, filepath.FromSlash(rel))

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
		res.UpdatedFiles = append(res.UpdatedFiles, rel)
	}

	if opts.AutoCommit && len(res.UpdatedFiles) > 0 {
		if _, err := os.Stat(filepath.Join(projectPath, ".git")); err != nil {
			return res, errors.New("el proyecto no es un repositorio git; no se pudo hacer commit")
		}
		addArgs := append([]string{"add", "--"}, res.UpdatedFiles...)
		if _, err := runGit(projectPath, addArgs...); err != nil {
			return res, fmt.Errorf("git add falló: %w", err)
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
