package deployer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

// DefaultOpenCloudBaseURL is the base URL for Roblox Open Cloud APIs.
var DefaultOpenCloudBaseURL = "https://apis.roblox.com"

// GitPush executes git push in projectPath after explicit human authorization.
func GitPush(projectPath string) (models.GitPushResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	branchCmd := exec.CommandContext(ctx, "git", "-C", projectPath, "rev-parse", "--abbrev-ref", "HEAD")
	branchBytes, err := branchCmd.Output()
	if err != nil {
		return models.GitPushResult{}, fmt.Errorf("no se pudo determinar la rama actual: %w", err)
	}
	branch := strings.TrimSpace(string(branchBytes))

	pushCmd := exec.CommandContext(ctx, "git", "-C", projectPath, "push")
	var combined bytes.Buffer
	pushCmd.Stdout = &combined
	pushCmd.Stderr = &combined
	if err := pushCmd.Run(); err != nil {
		return models.GitPushResult{
			Branch: branch,
			Output: strings.TrimSpace(combined.String()),
			Pushed: false,
		}, fmt.Errorf("git push falló: %w (%s)", err, strings.TrimSpace(combined.String()))
	}

	return models.GitPushResult{
		Branch: branch,
		Output: strings.TrimSpace(combined.String()),
		Pushed: true,
	}, nil
}

// DeployToOpenCloud compiles the project with Rojo and publishes via Place Publishing API v1 (or runs a local dry-run).
func DeployToOpenCloud(store *db.Store, proj models.ProjectSummary, req models.DeployRequest) (models.DeployResult, error) {
	env := strings.ToLower(strings.TrimSpace(req.Environment))
	if env != "staging" && env != "production" {
		return models.DeployResult{}, errors.New("environment debe ser 'staging' o 'production'")
	}

	placeID := proj.StagingPlaceID
	apiKeyEnv := "ROBLOX_OPEN_CLOUD_KEY_STAGING"
	if env == "production" {
		placeID = proj.ProdPlaceID
		apiKeyEnv = "ROBLOX_OPEN_CLOUD_KEY_PROD"
	}

	if !req.DryRun {
		if !req.Confirm {
			return models.DeployResult{}, errors.New("despliegue a Open Cloud requiere confirmación explícita (confirm: true)")
		}
		if proj.RobloxUniverseID == "" {
			return models.DeployResult{}, errors.New("falta roblox_universe_id en .agents/config.yaml o state.json")
		}
		if placeID == "" {
			return models.DeployResult{}, fmt.Errorf("no hay place_id configurado para %s en .agents/config.yaml o state.json", env)
		}
		if placeID == proj.RobloxUniverseID {
			return models.DeployResult{}, fmt.Errorf(
				"staging_place_id / prod_place_id (%s) no puede ser igual al universe_id; en Roblox el Place ID (ej. 100512384584006) es distinto al Universe ID. Editalo en el detalle del juego.",
				placeID,
			)
		}
		if os.Getenv(apiKeyEnv) == "" {
			return models.DeployResult{}, fmt.Errorf("falta la variable de entorno %s (solo Open Cloud API Keys permitidas)", apiKeyEnv)
		}
	}

	rojoBin, err := exec.LookPath("rojo")
	if err != nil {
		return models.DeployResult{}, errors.New("rojo no está instalado en PATH")
	}

	commitSHA := proj.State.LastCommitSHA
	if commitSHA == "" {
		commitSHA = "workspace"
	}

	dep, err := store.InsertDeployment(models.Deployment{
		ProjectID:    proj.ID,
		Environment:  env,
		VersionTag:   req.VersionTag,
		GitCommitSHA: commitSHA,
		Status:       "running",
		TriggeredAt:  time.Now().UTC(),
	})
	if err != nil {
		return models.DeployResult{}, err
	}

	var rbxlPath string
	if req.DryRun {
		buildDir := filepath.Join(proj.LocalPath, "build")
		if err := os.MkdirAll(buildDir, 0o755); err != nil {
			_ = store.UpdateDeployment(dep.ID, "failed", "", time.Now().UTC())
			return models.DeployResult{}, err
		}
		rbxlPath = filepath.Join(buildDir, "dry-run.rbxl")
	} else {
		tmpDir, err := os.MkdirTemp("", "ct-deploy-*")
		if err != nil {
			_ = store.UpdateDeployment(dep.ID, "failed", "", time.Now().UTC())
			return models.DeployResult{}, err
		}
		defer os.RemoveAll(tmpDir)
		rbxlPath = filepath.Join(tmpDir, "release.rbxl")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	buildCmd := exec.CommandContext(ctx, rojoBin, "build", "default.project.json", "-o", rbxlPath)
	buildCmd.Dir = proj.LocalPath
	var buildOut bytes.Buffer
	buildCmd.Stdout = &buildOut
	buildCmd.Stderr = &buildOut
	buildErr := buildCmd.Run()
	cancel()

	buildOutput := strings.TrimSpace(buildOut.String())
	if buildErr != nil {
		_ = store.UpdateDeployment(dep.ID, "failed", "", time.Now().UTC())
		dep.Status = "failed"
		return models.DeployResult{
			Deployment:  dep,
			DryRun:      req.DryRun,
			BuildOutput: buildOutput,
			Message:     "rojo build falló",
		}, fmt.Errorf("rojo build falló: %s", buildOutput)
	}

	stat, statErr := os.Stat(rbxlPath)
	if statErr != nil || stat.Size() == 0 {
		_ = store.UpdateDeployment(dep.ID, "failed", "", time.Now().UTC())
		dep.Status = "failed"
		return models.DeployResult{
			Deployment:  dep,
			DryRun:      req.DryRun,
			BuildOutput: buildOutput,
			Message:     "rojo build no generó un archivo .rbxl válido",
		}, errors.New("rojo build no generó un archivo .rbxl válido")
	}

	sizeKB := float64(stat.Size()) / 1024.0
	if req.DryRun {
		now := time.Now().UTC()
		revLabel := fmt.Sprintf("dry-run (%.1f KB)", sizeKB)
		_ = store.UpdateDeployment(dep.ID, "success", revLabel, now)
		dep.Status = "success"
		dep.RobloxRevisionID = revLabel
		dep.FinishedAt = &now
		return models.DeployResult{
			Deployment:  dep,
			DryRun:      true,
			BuildOutput: buildOutput,
			Message:     fmt.Sprintf("Dry-run exitoso: build/dry-run.rbxl compilado (%.1f KB)", sizeKB),
		}, nil
	}

	apiKey := os.Getenv(apiKeyEnv)
	revisionID, err := publishPlaceVersion(DefaultOpenCloudBaseURL, proj.RobloxUniverseID, placeID, apiKey, rbxlPath)
	now := time.Now().UTC()
	if err != nil {
		_ = store.UpdateDeployment(dep.ID, "failed", "", now)
		dep.Status = "failed"
		dep.FinishedAt = &now
		return models.DeployResult{
			Deployment:  dep,
			DryRun:      false,
			BuildOutput: buildOutput,
			Message:     err.Error(),
		}, err
	}

	_ = store.UpdateDeployment(dep.ID, "success", revisionID, now)
	dep.Status = "success"
	dep.RobloxRevisionID = revisionID
	dep.FinishedAt = &now
	return models.DeployResult{
		Deployment:  dep,
		DryRun:      false,
		BuildOutput: buildOutput,
		Message:     fmt.Sprintf("Publicado en %s (Place %s, versión %s, %.1f KB)", env, placeID, revisionID, sizeKB),
	}, nil
}

func publishPlaceVersion(baseURL, universeID, placeID, apiKey, rbxlPath string) (string, error) {
	fileBytes, err := os.ReadFile(rbxlPath)
	if err != nil {
		return "", err
	}

	base := strings.TrimRight(baseURL, "/")
	if base == "" {
		base = DefaultOpenCloudBaseURL
	}
	endpoint := fmt.Sprintf(
		"%s/universes/v1/%s/places/%s/versions?versionType=Published",
		base,
		url.PathEscape(universeID),
		url.PathEscape(placeID),
	)

	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(fileBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("open cloud request error: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("open cloud POST %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var publishResp struct {
		VersionNumber int64 `json:"versionNumber"`
	}
	if err := json.Unmarshal(respBytes, &publishResp); err != nil {
		return "", fmt.Errorf("parse open cloud response: %w", err)
	}
	if publishResp.VersionNumber <= 0 {
		return "published", nil
	}
	return fmt.Sprintf("v%d", publishResp.VersionNumber), nil
}
