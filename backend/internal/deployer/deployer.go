package deployer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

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

// DeployToOpenCloud compiles the project with Rojo and publishes to Roblox Open Cloud (or executes a dry-run).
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
		if placeID == "" {
			return models.DeployResult{}, fmt.Errorf("no hay place_id configurado para %s en .agents/config.yaml o state.json", env)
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

	tmpDir, err := os.MkdirTemp("", "ct-deploy-*")
	if err != nil {
		_ = store.UpdateDeployment(dep.ID, "failed", "", time.Now().UTC())
		return models.DeployResult{}, err
	}
	defer os.RemoveAll(tmpDir)

	rbxlPath := filepath.Join(tmpDir, "release.rbxl")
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

	if req.DryRun {
		now := time.Now().UTC()
		_ = store.UpdateDeployment(dep.ID, "success", "dry-run", now)
		dep.Status = "success"
		dep.RobloxRevisionID = "dry-run"
		dep.FinishedAt = &now
		return models.DeployResult{
			Deployment:  dep,
			DryRun:      true,
			BuildOutput: buildOutput,
			Message:     fmt.Sprintf("Dry-run exitoso: %s compilado con Rojo", filepath.Base(rbxlPath)),
		}, nil
	}

	apiKey := os.Getenv(apiKeyEnv)
	revisionID, err := uploadPlaceAndPoll(placeID, apiKey, rbxlPath)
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
		Message:     fmt.Sprintf("Publicado en %s (Place %s, revisión %s)", env, placeID, revisionID),
	}, nil
}

func uploadPlaceAndPoll(placeID, apiKey, rbxlPath string) (string, error) {
	fileBytes, err := os.ReadFile(rbxlPath)
	if err != nil {
		return "", err
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	reqMeta := fmt.Sprintf(`{"assetType":"Place","assetId":"%s","published":true}`, placeID)
	metaHeader := make(textproto.MIMEHeader)
	metaHeader.Set("Content-Disposition", `form-data; name="request"`)
	metaHeader.Set("Content-Type", "application/json")
	metaPart, err := writer.CreatePart(metaHeader)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(metaPart, reqMeta); err != nil {
		return "", err
	}

	fileHeader := make(textproto.MIMEHeader)
	fileHeader.Set("Content-Disposition", `form-data; name="fileContent"; filename="release.rbxl"`)
	fileHeader.Set("Content-Type", "application/octet-stream")
	filePart, err := writer.CreatePart(fileHeader)
	if err != nil {
		return "", err
	}
	if _, err := filePart.Write(fileBytes); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	client := &http.Client{Timeout: 45 * time.Second}
	url := fmt.Sprintf("https://apis.roblox.com/assets/v1/assets/%s", placeID)
	httpReq, err := http.NewRequest(http.MethodPatch, url, &body)
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("x-api-key", apiKey)
	httpReq.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("open cloud request error: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("open cloud PATCH %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var opResp struct {
		Path     string `json:"path"`
		Done     bool   `json:"done"`
		Response struct {
			RevisionID string `json:"revisionId"`
		} `json:"response"`
	}
	if err := json.Unmarshal(respBytes, &opResp); err != nil {
		return "", fmt.Errorf("parse open cloud response: %w", err)
	}
	if opResp.Done && opResp.Response.RevisionID != "" {
		return opResp.Response.RevisionID, nil
	}
	if opResp.Path == "" {
		return "submitted", nil
	}

	// Poll operation up to 60s
	pollURL := fmt.Sprintf("https://apis.roblox.com/assets/v1/%s", strings.TrimPrefix(opResp.Path, "/"))
	for i := 0; i < 15; i++ {
		time.Sleep(4 * time.Second)
		pollReq, _ := http.NewRequest(http.MethodGet, pollURL, nil)
		pollReq.Header.Set("x-api-key", apiKey)
		pResp, err := client.Do(pollReq)
		if err != nil {
			continue
		}
		pBytes, _ := io.ReadAll(pResp.Body)
		_ = pResp.Body.Close()

		var status struct {
			Done  bool `json:"done"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Response struct {
				RevisionID string `json:"revisionId"`
			} `json:"response"`
		}
		if err := json.Unmarshal(pBytes, &status); err == nil && status.Done {
			if status.Error != nil {
				return "", fmt.Errorf("open cloud operation error: %s", status.Error.Message)
			}
			return status.Response.RevisionID, nil
		}
	}

	return "", errors.New("timeout esperando confirmación de Open Cloud")
}
