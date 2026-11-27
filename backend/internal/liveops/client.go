package liveops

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
	"regexp"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

const DefaultBaseURL = "https://apis.roblox.com"

var reDigitsOnly = regexp.MustCompile(`^[0-9]+$`)

// Client executes audited Live-Ops actions against Roblox Open Cloud v2 (or simulates them in dry_run).
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// NewClient builds a Live-Ops client backed by ROBLOX_OPEN_CLOUD_KEY_LIVEOPS.
func NewClient() *Client {
	return &Client{
		BaseURL:    DefaultBaseURL,
		APIKey:     os.Getenv("ROBLOX_OPEN_CLOUD_KEY_LIVEOPS"),
		HTTPClient: &http.Client{Timeout: 20 * time.Second},
	}
}

// PublishMessage sends a global broadcast via Open Cloud MessagingService.
func (c *Client) PublishMessage(ctx context.Context, store *db.Store, proj models.ProjectSummary, req models.BroadcastRequest) (models.LiveOpsActionResult, error) {
	topic := strings.TrimSpace(req.Topic)
	msg := strings.TrimSpace(req.Message)
	if topic == "" || msg == "" {
		return models.LiveOpsActionResult{}, errors.New("topic y message son obligatorios")
	}
	if len(msg) > 1024 {
		return models.LiveOpsActionResult{}, errors.New("el mensaje supera el límite de 1024 bytes de MessagingService")
	}

	payloadBytes, _ := json.Marshal(map[string]string{"topic": topic, "message": msg})
	if req.DryRun {
		audit, err := store.InsertLiveOpsAudit(models.LiveOpsAudit{
			ProjectID:       proj.ID,
			ActionType:      "broadcast",
			Target:          topic,
			PayloadJSON:     string(payloadBytes),
			DryRun:          true,
			Status:          "success",
			ResponseSummary: "Simulación dry-run validada (MessagingService)",
		})
		if err != nil {
			return models.LiveOpsActionResult{}, err
		}
		return models.LiveOpsActionResult{
			Audit:   audit,
			Message: fmt.Sprintf("Dry-run OK: broadcast '%s' (%d bytes)", topic, len(msg)),
		}, nil
	}

	if err := c.requireLivePreconditions(req.Confirm, proj); err != nil {
		return models.LiveOpsActionResult{}, err
	}

	endpoint := fmt.Sprintf("%s/cloud/v2/universes/%s:publishMessage", c.baseURL(), url.PathEscape(proj.RobloxUniverseID))
	bodyBytes, _ := json.Marshal(map[string]string{"topic": topic, "message": msg})
	respCode, respBody, callErr := c.doJSON(ctx, http.MethodPost, endpoint, bodyBytes)

	status := "success"
	summary := fmt.Sprintf("HTTP %d", respCode)
	if callErr != nil {
		status = "failed"
		summary = callErr.Error()
	}
	audit, _ := store.InsertLiveOpsAudit(models.LiveOpsAudit{
		ProjectID:       proj.ID,
		ActionType:      "broadcast",
		Target:          topic,
		PayloadJSON:     string(payloadBytes),
		DryRun:          false,
		Status:          status,
		ResponseSummary: summary,
	})
	if callErr != nil {
		return models.LiveOpsActionResult{Audit: audit, Message: callErr.Error()}, callErr
	}
	return models.LiveOpsActionResult{
		Audit:   audit,
		Data:    string(respBody),
		Message: fmt.Sprintf("Broadcast publicado en topic '%s'", topic),
	}, nil
}

// InspectDataStoreEntry reads an entry from Open Cloud DataStores v2 (or returns a simulated snapshot in dry_run).
func (c *Client) InspectDataStoreEntry(ctx context.Context, store *db.Store, proj models.ProjectSummary, req models.DataStoreGetRequest) (models.LiveOpsActionResult, error) {
	dsName := strings.TrimSpace(req.DataStoreName)
	key := strings.TrimSpace(req.EntryKey)
	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		scope = "global"
	}
	if dsName == "" || key == "" {
		return models.LiveOpsActionResult{}, errors.New("data_store_name y entry_key son obligatorios")
	}

	target := fmt.Sprintf("%s/%s/%s", dsName, scope, key)
	if req.DryRun {
		sample := map[string]any{
			"SchemaVersion": proj.State.SchemaVersion,
			"Coins":         1250,
			"Scope":         scope,
			"DryRun":        true,
		}
		audit, err := store.InsertLiveOpsAudit(models.LiveOpsAudit{
			ProjectID:       proj.ID,
			ActionType:      "datastore_get",
			Target:          target,
			PayloadJSON:     "{}",
			DryRun:          true,
			Status:          "success",
			ResponseSummary: "Lectura DataStore simulada (dry-run)",
		})
		if err != nil {
			return models.LiveOpsActionResult{}, err
		}
		return models.LiveOpsActionResult{
			Audit:   audit,
			Data:    sample,
			Message: fmt.Sprintf("Dry-run DataStore GET '%s'", target),
		}, nil
	}

	if err := c.requireLivePreconditions(true, proj); err != nil {
		return models.LiveOpsActionResult{}, err
	}

	endpoint := fmt.Sprintf(
		"%s/cloud/v2/universes/%s/data-stores/%s/scopes/%s/entries/%s",
		c.baseURL(),
		url.PathEscape(proj.RobloxUniverseID),
		url.PathEscape(dsName),
		url.PathEscape(scope),
		url.PathEscape(key),
	)
	respCode, respBody, callErr := c.doJSON(ctx, http.MethodGet, endpoint, nil)

	status := "success"
	summary := fmt.Sprintf("HTTP %d", respCode)
	if callErr != nil {
		status = "failed"
		summary = callErr.Error()
	}
	audit, _ := store.InsertLiveOpsAudit(models.LiveOpsAudit{
		ProjectID:       proj.ID,
		ActionType:      "datastore_get",
		Target:          target,
		PayloadJSON:     "{}",
		DryRun:          false,
		Status:          status,
		ResponseSummary: summary,
	})
	if callErr != nil {
		return models.LiveOpsActionResult{Audit: audit, Message: callErr.Error()}, callErr
	}
	var parsed any
	if json.Unmarshal(respBody, &parsed) != nil {
		parsed = string(respBody)
	}
	return models.LiveOpsActionResult{
		Audit:   audit,
		Data:    parsed,
		Message: fmt.Sprintf("Entrada '%s' leída", target),
	}, nil
}

// UpdateDataStoreEntry writes a validated JSON value to Open Cloud DataStores v2.
func (c *Client) UpdateDataStoreEntry(ctx context.Context, store *db.Store, proj models.ProjectSummary, req models.DataStoreSetRequest) (models.LiveOpsActionResult, error) {
	dsName := strings.TrimSpace(req.DataStoreName)
	key := strings.TrimSpace(req.EntryKey)
	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		scope = "global"
	}
	if dsName == "" || key == "" {
		return models.LiveOpsActionResult{}, errors.New("data_store_name y entry_key son obligatorios")
	}
	if !json.Valid([]byte(req.ValueJSON)) {
		return models.LiveOpsActionResult{}, errors.New("value_json debe ser un JSON válido")
	}

	target := fmt.Sprintf("%s/%s/%s", dsName, scope, key)
	if req.DryRun {
		audit, err := store.InsertLiveOpsAudit(models.LiveOpsAudit{
			ProjectID:       proj.ID,
			ActionType:      "datastore_set",
			Target:          target,
			PayloadJSON:     req.ValueJSON,
			DryRun:          true,
			Status:          "success",
			ResponseSummary: "Validación JSON y actualización DataStore simulada (dry-run)",
		})
		if err != nil {
			return models.LiveOpsActionResult{}, err
		}
		return models.LiveOpsActionResult{
			Audit:   audit,
			Message: fmt.Sprintf("Dry-run DataStore SET '%s' válido", target),
		}, nil
	}

	if err := c.requireLivePreconditions(req.Confirm, proj); err != nil {
		return models.LiveOpsActionResult{}, err
	}

	var valueAny any
	_ = json.Unmarshal([]byte(req.ValueJSON), &valueAny)
	patchBody, _ := json.Marshal(map[string]any{"value": valueAny})
	endpoint := fmt.Sprintf(
		"%s/cloud/v2/universes/%s/data-stores/%s/scopes/%s/entries/%s?allowMissing=true",
		c.baseURL(),
		url.PathEscape(proj.RobloxUniverseID),
		url.PathEscape(dsName),
		url.PathEscape(scope),
		url.PathEscape(key),
	)
	respCode, respBody, callErr := c.doJSON(ctx, http.MethodPatch, endpoint, patchBody)

	status := "success"
	summary := fmt.Sprintf("HTTP %d", respCode)
	if callErr != nil {
		status = "failed"
		summary = callErr.Error()
	}
	audit, _ := store.InsertLiveOpsAudit(models.LiveOpsAudit{
		ProjectID:       proj.ID,
		ActionType:      "datastore_set",
		Target:          target,
		PayloadJSON:     req.ValueJSON,
		DryRun:          false,
		Status:          status,
		ResponseSummary: summary,
	})
	if callErr != nil {
		return models.LiveOpsActionResult{Audit: audit, Message: callErr.Error()}, callErr
	}
	return models.LiveOpsActionResult{
		Audit:   audit,
		Data:    string(respBody),
		Message: fmt.Sprintf("Entrada '%s' actualizada", target),
	}, nil
}

// ApplyUserRestriction creates or removes a user ban via Open Cloud User Restrictions API.
func (c *Client) ApplyUserRestriction(ctx context.Context, store *db.Store, proj models.ProjectSummary, req models.UserRestrictionRequest) (models.LiveOpsActionResult, error) {
	userID := strings.TrimSpace(req.UserID)
	if !reDigitsOnly.MatchString(userID) {
		return models.LiveOpsActionResult{}, errors.New("user_id debe contener solo dígitos")
	}
	if req.Active && strings.TrimSpace(req.DisplayReason) == "" {
		return models.LiveOpsActionResult{}, errors.New("display_reason es obligatorio para activar una restricción")
	}

	gameJoinRestriction := map[string]any{
		"active":        req.Active,
		"displayReason": strings.TrimSpace(req.DisplayReason),
		"privateReason": strings.TrimSpace(req.PrivateReason),
	}
	if req.DurationSeconds > 0 {
		gameJoinRestriction["duration"] = fmt.Sprintf("%ds", req.DurationSeconds)
	}
	payloadBytes, _ := json.Marshal(map[string]any{"gameJoinRestriction": gameJoinRestriction})

	if req.DryRun {
		audit, err := store.InsertLiveOpsAudit(models.LiveOpsAudit{
			ProjectID:       proj.ID,
			ActionType:      "user_restriction",
			Target:          "user:" + userID,
			PayloadJSON:     string(payloadBytes),
			DryRun:          true,
			Status:          "success",
			ResponseSummary: "Moderación User Restrictions simulada (dry-run)",
		})
		if err != nil {
			return models.LiveOpsActionResult{}, err
		}
		return models.LiveOpsActionResult{
			Audit:   audit,
			Message: fmt.Sprintf("Dry-run restricción user:%s (active=%v)", userID, req.Active),
		}, nil
	}

	if err := c.requireLivePreconditions(req.Confirm, proj); err != nil {
		return models.LiveOpsActionResult{}, err
	}

	endpoint := fmt.Sprintf(
		"%s/cloud/v2/universes/%s/user-restrictions/%s",
		c.baseURL(),
		url.PathEscape(proj.RobloxUniverseID),
		url.PathEscape(userID),
	)
	respCode, respBody, callErr := c.doJSON(ctx, http.MethodPatch, endpoint, payloadBytes)

	status := "success"
	summary := fmt.Sprintf("HTTP %d", respCode)
	if callErr != nil {
		status = "failed"
		summary = callErr.Error()
	}
	audit, _ := store.InsertLiveOpsAudit(models.LiveOpsAudit{
		ProjectID:       proj.ID,
		ActionType:      "user_restriction",
		Target:          "user:" + userID,
		PayloadJSON:     string(payloadBytes),
		DryRun:          false,
		Status:          status,
		ResponseSummary: summary,
	})
	if callErr != nil {
		return models.LiveOpsActionResult{Audit: audit, Message: callErr.Error()}, callErr
	}
	return models.LiveOpsActionResult{
		Audit:   audit,
		Data:    string(respBody),
		Message: fmt.Sprintf("Restricción aplicada a user:%s", userID),
	}, nil
}

func (c *Client) requireLivePreconditions(confirm bool, proj models.ProjectSummary) error {
	if !confirm {
		return errors.New("las acciones Live-Ops reales requieren confirmación explícita (confirm: true)")
	}
	if proj.RobloxUniverseID == "" {
		return fmt.Errorf("el proyecto %s no tiene roblox_universe_id configurado", proj.ID)
	}
	if c.APIKey == "" {
		return errors.New("falta la variable de entorno ROBLOX_OPEN_CLOUD_KEY_LIVEOPS")
	}
	return nil
}

func (c *Client) baseURL() string {
	b := strings.TrimRight(c.BaseURL, "/")
	if b == "" {
		return DefaultBaseURL
	}
	return b
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, body []byte) (int, []byte, error) {
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("x-api-key", c.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("open cloud request error: %w", err)
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return resp.StatusCode, respBytes, fmt.Errorf("open cloud HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	return resp.StatusCode, respBytes, nil
}
