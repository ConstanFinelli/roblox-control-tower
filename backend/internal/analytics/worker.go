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
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

const DefaultBaseURL = "https://apis.roblox.com"

// Client queries Roblox Open Cloud Analytics Query API v1 and caches daily snapshots in SQLite.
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

type metricDataPoint struct {
	Time  string  `json:"time"`
	Value float64 `json:"value"`
}

type metricOperationResp struct {
	Path     string `json:"path"`
	Done     bool   `json:"done"`
	Error    *struct {
		Message string `json:"message"`
	} `json:"error"`
	Response struct {
		Values []struct {
			DataPoints []metricDataPoint `json:"dataPoints"`
		} `json:"values"`
	} `json:"response"`
}

// SyncUniverse queries DailyActiveUsers, ForwardD1Retention, ForwardD7Retention, and TotalRevenue
// from Roblox Open Cloud Analytics Query API v1, handles 202 Accepted polling, and persists rows.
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

	endDate := time.Now().UTC().Truncate(24 * time.Hour)
	startDate := endDate.AddDate(0, 0, -days)

	dauPoints, rawDAU, err := c.queryMetric(ctx, universeID, "DailyActiveUsers", startDate, endDate)
	if err != nil {
		return 0, err
	}

	// Secondary metrics are best-effort so a new experience without monetization/D7 data still syncs DAU.
	d1Points, _, _ := c.queryMetric(ctx, universeID, "ForwardD1Retention", startDate, endDate)
	d7Points, _, _ := c.queryMetric(ctx, universeID, "ForwardD7Retention", startDate, endDate)
	revPoints, _, _ := c.queryMetric(ctx, universeID, "TotalRevenue", startDate, endDate)

	byDate := make(map[string]*models.AnalyticsDaily)
	ensureRow := func(dateStr string) *models.AnalyticsDaily {
		if existing, ok := byDate[dateStr]; ok {
			return existing
		}
		row := &models.AnalyticsDaily{
			ProjectID:      projectID,
			MetricDate:     dateStr,
			RawPayloadJSON: rawDAU,
		}
		byDate[dateStr] = row
		return row
	}

	for _, pt := range dauPoints {
		dateStr := normalizeMetricDate(pt.Time)
		if dateStr == "" {
			continue
		}
		ensureRow(dateStr).DAU = int(math.Round(pt.Value))
	}
	for _, pt := range d1Points {
		dateStr := normalizeMetricDate(pt.Time)
		if dateStr == "" {
			continue
		}
		ensureRow(dateStr).RetentionD1 = normalizeRetentionPct(pt.Value)
	}
	for _, pt := range d7Points {
		dateStr := normalizeMetricDate(pt.Time)
		if dateStr == "" {
			continue
		}
		ensureRow(dateStr).RetentionD7 = normalizeRetentionPct(pt.Value)
	}
	for _, pt := range revPoints {
		dateStr := normalizeMetricDate(pt.Time)
		if dateStr == "" {
			continue
		}
		ensureRow(dateStr).RevenueRobux = int(math.Round(pt.Value))
	}

	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	count := 0
	for _, d := range dates {
		if err := store.UpsertAnalyticsDaily(*byDate[d]); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (c *Client) queryMetric(
	ctx context.Context,
	universeID, metric string,
	startDate, endDate time.Time,
) ([]metricDataPoint, string, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	queryBody, _ := json.Marshal(map[string]any{
		"metric":      metric,
		"granularity": "OneDay",
		"startTime":   startDate.Format(time.RFC3339),
		"endTime":     endDate.Format(time.RFC3339),
	})

	execURL := fmt.Sprintf("%s/analytics-query-api/v1/universes/%s/metrics", base, universeID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, execURL, bytes.NewReader(queryBody))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("open cloud analytics request: %w", err)
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("open cloud analytics HTTP %d (%s): %s", resp.StatusCode, metric, strings.TrimSpace(string(rawResp)))
	}

	var parsed metricOperationResp
	if err := json.Unmarshal(rawResp, &parsed); err != nil {
		return nil, "", fmt.Errorf("parse analytics response: %w", err)
	}

	// Handle asynchronous 202 Accepted / done=false polling.
	if resp.StatusCode == http.StatusAccepted || (!parsed.Done && parsed.Path != "") {
		pollPath := strings.TrimPrefix(parsed.Path, "/")
		if pollPath == "" {
			return nil, "", errors.New("respuesta 202 sin path de operación para polling")
		}
		pollURL := fmt.Sprintf("%s/analytics-query-api/%s", base, strings.TrimPrefix(pollPath, "analytics-query-api/"))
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
				return nil, "", ctx.Err()
			case <-time.After(interval):
			}

			pReq, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
			if err != nil {
				return nil, "", err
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
			return nil, "", errors.New("timeout esperando resultado de Open Cloud Analytics Query API")
		}
	}

	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, "", fmt.Errorf("open cloud analytics error (%s): %s", metric, parsed.Error.Message)
	}

	var points []metricDataPoint
	for _, val := range parsed.Response.Values {
		points = append(points, val.DataPoints...)
	}
	return points, string(rawResp), nil
}

func normalizeMetricDate(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ""
}

func normalizeRetentionPct(val float64) float64 {
	if val > 0 && val <= 1.0 {
		return val * 100.0
	}
	return val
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
