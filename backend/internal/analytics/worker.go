package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

const DefaultBaseURL = "https://apis.roblox.com"

// Client queries Roblox Open Cloud Analytics Query API and caches daily snapshots in SQLite.
type Client struct {
	BaseURL      string
	APIKey       string
	HTTPClient   *http.Client
	PollInterval time.Duration
	MaxPolls     int
}

// NewClient creates an Analytics client using ROBLOX_OPEN_CLOUD_KEY_ANALYTICS.
func NewClient() *Client {
	return &Client{
		BaseURL:      DefaultBaseURL,
		APIKey:       os.Getenv("ROBLOX_OPEN_CLOUD_KEY_ANALYTICS"),
		HTTPClient:   &http.Client{Timeout: 20 * time.Second},
		PollInterval: 3 * time.Second,
		MaxPolls:     15,
	}
}

// SyncUniverse executes an Open Cloud analytics query, handles 202 Accepted polling, and persists rows.
func (c *Client) SyncUniverse(ctx context.Context, store *db.Store, projectID, universeID string, days int) (int, error) {
	if c.APIKey == "" {
		return 0, errors.New("falta la variable de entorno ROBLOX_OPEN_CLOUD_KEY_ANALYTICS")
	}
	if universeID == "" {
		return 0, fmt.Errorf("el proyecto %s no tiene roblox_universe_id configurado", projectID)
	}
	if days <= 0 {
		days = 14
	}

	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	endDate := time.Now().UTC()
	startDate := endDate.AddDate(0, 0, -days)
	queryBody, _ := json.Marshal(map[string]any{
		"startDate": startDate.Format("2006-01-02"),
		"endDate":   endDate.Format("2006-01-02"),
		"metrics":   []string{"DAILY_ACTIVE_USERS", "DAY_1_RETENTION", "DAY_7_RETENTION", "REVENUE_ROBUX"},
	})

	execURL := fmt.Sprintf("%s/cloud/v2/universes/%s/analytics-query-executions", base, universeID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, execURL, bytes.NewReader(queryBody))
	if err != nil {
		return 0, err
	}
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("open cloud analytics request: %w", err)
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 300 {
		return 0, fmt.Errorf("open cloud analytics HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}

	type opPayload struct {
		Path     string `json:"path"`
		Done     bool   `json:"done"`
		Response struct {
			Rows []struct {
				Date         string  `json:"date"`
				DAU          int     `json:"dau"`
				RetentionD1  float64 `json:"retention_d1"`
				RetentionD7  float64 `json:"retention_d7"`
				RevenueRobux int     `json:"revenue_robux"`
			} `json:"rows"`
		} `json:"response"`
		Rows []struct {
			Date         string  `json:"date"`
			DAU          int     `json:"dau"`
			RetentionD1  float64 `json:"retention_d1"`
			RetentionD7  float64 `json:"retention_d7"`
			RevenueRobux int     `json:"revenue_robux"`
		} `json:"rows"`
	}

	var parsed opPayload
	if err := json.Unmarshal(rawResp, &parsed); err != nil {
		return 0, fmt.Errorf("parse analytics response: %w", err)
	}

	// Handle asynchronous 202 Accepted / done=false polling.
	if resp.StatusCode == http.StatusAccepted || (!parsed.Done && parsed.Path != "") {
		pollPath := strings.TrimPrefix(parsed.Path, "/")
		if pollPath == "" {
			return 0, errors.New("respuesta 202 sin path de operación para polling")
		}
		pollURL := fmt.Sprintf("%s/cloud/v2/%s", base, strings.TrimPrefix(pollPath, "cloud/v2/"))
		interval := c.PollInterval
		if interval <= 0 {
			interval = 2 * time.Second
		}
		maxPolls := c.MaxPolls
		if maxPolls <= 0 {
			maxPolls = 15
		}

		for i := 0; i < maxPolls; i++ {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(interval):
			}

			pReq, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
			if err != nil {
				return 0, err
			}
			pReq.Header.Set("x-api-key", c.APIKey)
			pResp, err := client.Do(pReq)
			if err != nil {
				continue
			}
			pBytes, _ := io.ReadAll(pResp.Body)
			_ = pResp.Body.Close()

			if err := json.Unmarshal(pBytes, &parsed); err == nil && parsed.Done {
				rawResp = pBytes
				break
			}
		}
		if !parsed.Done {
			return 0, errors.New("timeout esperando resultado de Open Cloud Analytics Query API")
		}
	}

	rows := parsed.Response.Rows
	if len(rows) == 0 {
		rows = parsed.Rows
	}

	count := 0
	for _, r := range rows {
		if r.Date == "" {
			continue
		}
		err := store.UpsertAnalyticsDaily(models.AnalyticsDaily{
			ProjectID:      projectID,
			MetricDate:     r.Date,
			DAU:            r.DAU,
			RetentionD1:    r.RetentionD1,
			RetentionD7:    r.RetentionD7,
			RevenueRobux:   r.RevenueRobux,
			RawPayloadJSON: string(rawResp),
		})
		if err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// StartBackgroundWorker periodically refreshes analytics snapshots when ROBLOX_OPEN_CLOUD_KEY_ANALYTICS is set.
func StartBackgroundWorker(ctx context.Context, store *db.Store, interval time.Duration, onUpdated func()) {
	if os.Getenv("ROBLOX_OPEN_CLOUD_KEY_ANALYTICS") == "" {
		return
	}
	if interval <= 0 {
		interval = 6 * time.Hour
	}

	runOnce := func() {
		projects, err := store.ListProjectSummaries()
		if err != nil {
			return
		}
		client := NewClient()
		updated := false
		for _, p := range projects {
			if p.RobloxUniverseID == "" {
				continue
			}
			if _, err := client.SyncUniverse(ctx, store, p.ID, p.RobloxUniverseID, 14); err != nil {
				log.Printf("[analytics-worker] sync %s: %v", p.ID, err)
				continue
			}
			updated = true
		}
		if updated && onUpdated != nil {
			onUpdated()
		}
	}

	runOnce()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runOnce()
		}
	}
}

// SeedSampleAnalytics populates deterministic local demo snapshots so multi-game charts work offline.
func SeedSampleAnalytics(store *db.Store, projects []models.ProjectSummary, days int) (int, error) {
	if days <= 0 {
		days = 14
	}
	now := time.Now().UTC()
	inserted := 0
	for _, p := range projects {
		h := fnv.New32a()
		_, _ = h.Write([]byte(p.ID))
		seed := int(h.Sum32() % 700)

		for d := days - 1; d >= 0; d-- {
			day := now.AddDate(0, 0, -d)
			dateStr := day.Format("2006-01-02")
			wave := ((days - d) * 37) + ((seed + d*19) % 180)
			dau := 250 + seed + wave
			retD1 := 34.0 + float64((seed+d*3)%14)
			retD7 := 11.5 + float64((seed+d*2)%9)
			rev := (dau * (14 + (seed % 9))) / 10

			err := store.UpsertAnalyticsDaily(models.AnalyticsDaily{
				ProjectID:      p.ID,
				MetricDate:     dateStr,
				DAU:            dau,
				RetentionD1:    retD1,
				RetentionD7:    retD7,
				RevenueRobux:   rev,
				RawPayloadJSON: `{"source":"demo"}`,
			})
			if err != nil {
				return inserted, err
			}
			inserted++
		}
	}
	return inserted, nil
}
