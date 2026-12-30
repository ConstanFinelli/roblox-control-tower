package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"roblox-control-tower/backend/internal/models"

	_ "modernc.org/sqlite"
)

// Store wraps SQLite persistence for projects, states, gates, and deployments.
type Store struct {
	conn *sql.DB
}

// Open initializes a SQLite database at dbPath, enabling WAL mode and running migrations.
func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1)

	if _, err := conn.Exec(`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;`); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("configure sqlite pragmas: %w", err)
	}

	s := &Store{conn: conn}
	if err := s.migrate(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.conn.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS projects (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    genre TEXT DEFAULT '',
    local_path TEXT NOT NULL UNIQUE,
    git_remote_url TEXT DEFAULT '',
    harness_version TEXT DEFAULT '',
    roblox_universe_id TEXT DEFAULT '',
    staging_place_id TEXT DEFAULT '',
    prod_place_id TEXT DEFAULT '',
    build_mode TEXT DEFAULT 'code-only',
    last_scanned_at DATETIME
);

CREATE TABLE IF NOT EXISTS project_states (
    project_id TEXT PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    iteration INTEGER NOT NULL,
    phase TEXT NOT NULL,
    phase_label TEXT DEFAULT '',
    pending_gate TEXT DEFAULT '',
    state_source TEXT DEFAULT 'inferred',
    contracts_frozen BOOLEAN DEFAULT FALSE,
    schema_version INTEGER DEFAULT 0,
    checks_json TEXT NOT NULL,
    artifacts_json TEXT NOT NULL DEFAULT '{}',
    git_branch TEXT DEFAULT '',
    git_dirty BOOLEAN DEFAULT FALSE,
    dirty_files INTEGER DEFAULT 0,
    unpushed_commits INTEGER DEFAULT 0,
    last_commit_sha TEXT DEFAULT '',
    last_commit_msg TEXT DEFAULT '',
    updated_by_skill TEXT DEFAULT '',
    updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS gate_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    iteration INTEGER NOT NULL,
    gate_name TEXT NOT NULL,
    status TEXT NOT NULL,
    notes TEXT DEFAULT '',
    decided_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_gate_events_project ON gate_events(project_id, iteration, gate_name);

CREATE TABLE IF NOT EXISTS deployments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    environment TEXT NOT NULL,
    version_tag TEXT DEFAULT '',
    git_commit_sha TEXT NOT NULL,
    roblox_revision_id TEXT DEFAULT '',
    status TEXT NOT NULL,
    triggered_at DATETIME NOT NULL,
    finished_at DATETIME
);

CREATE TABLE IF NOT EXISTS analytics_daily (
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    metric_date DATE NOT NULL,
    dau INTEGER,
    retention_d1 REAL,
    retention_d7 REAL,
    revenue_robux INTEGER,
    raw_payload_json TEXT,
    PRIMARY KEY (project_id, metric_date)
);

CREATE TABLE IF NOT EXISTS telemetry_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL,
    server_id TEXT DEFAULT '',
    event_name TEXT NOT NULL,
    player_count INTEGER DEFAULT 0,
    payload_json TEXT DEFAULT '{}',
    received_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_telemetry_project_time ON telemetry_events(project_id, received_at DESC);

CREATE TABLE IF NOT EXISTS liveops_audit (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL,
    action_type TEXT NOT NULL,
    target TEXT DEFAULT '',
    payload_json TEXT DEFAULT '{}',
    dry_run BOOLEAN DEFAULT TRUE,
    status TEXT NOT NULL,
    response_summary TEXT DEFAULT '',
    executed_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_liveops_project_time ON liveops_audit(project_id, executed_at DESC);

CREATE TABLE IF NOT EXISTS social_accounts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    platform TEXT NOT NULL,
    project_id TEXT DEFAULT '',
    external_id TEXT NOT NULL,
    display_name TEXT NOT NULL,
    handle TEXT DEFAULT '',
    avatar_url TEXT DEFAULT '',
    scopes TEXT DEFAULT '',
    access_token_enc TEXT NOT NULL,
    refresh_token_enc TEXT DEFAULT '',
    token_expires_at DATETIME,
    status TEXT NOT NULL DEFAULT 'connected',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE(platform, external_id)
);

CREATE TABLE IF NOT EXISTS social_posts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT DEFAULT '',
    account_id INTEGER NOT NULL REFERENCES social_accounts(id) ON DELETE CASCADE,
    platform TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT DEFAULT '',
    tags_json TEXT DEFAULT '[]',
    category_id TEXT DEFAULT '20',
    privacy_status TEXT DEFAULT 'private',
    made_for_kids BOOLEAN DEFAULT FALSE,
    publish_mode TEXT NOT NULL DEFAULT 'draft',
    media_path TEXT NOT NULL,
    media_filename TEXT DEFAULT '',
    media_size_bytes INTEGER DEFAULT 0,
    thumbnail_path TEXT DEFAULT '',
    scheduled_at DATETIME,
    published_at DATETIME,
    status TEXT NOT NULL DEFAULT 'draft',
    remote_video_id TEXT DEFAULT '',
    remote_url TEXT DEFAULT '',
    error_message TEXT DEFAULT '',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_social_posts_status_sched ON social_posts(status, scheduled_at);
CREATE INDEX IF NOT EXISTS idx_social_posts_project ON social_posts(project_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL,
    agent_role TEXT DEFAULT '',
    skill TEXT DEFAULT '',
    iteration INTEGER DEFAULT 1,
    milestone TEXT DEFAULT '',
    status TEXT NOT NULL DEFAULT 'running',
    summary TEXT DEFAULT '',
    conversation_id TEXT DEFAULT '',
    started_at DATETIME NOT NULL,
    heartbeat_at DATETIME NOT NULL,
    finished_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_agent_runs_project_time ON agent_runs(project_id, heartbeat_at DESC);
CREATE INDEX IF NOT EXISTS idx_agent_runs_status ON agent_runs(status, heartbeat_at DESC);

CREATE TABLE IF NOT EXISTS agent_tasks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL,
    skill TEXT DEFAULT '',
    prompt TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'plan',
    model TEXT DEFAULT '',
    sandbox BOOLEAN DEFAULT TRUE,
    status TEXT NOT NULL DEFAULT 'queued',
    output_log TEXT DEFAULT '',
    exit_code INTEGER DEFAULT 0,
    error_message TEXT DEFAULT '',
    run_id INTEGER DEFAULT 0,
    created_at DATETIME NOT NULL,
    started_at DATETIME,
    finished_at DATETIME
);

CREATE INDEX IF NOT EXISTS idx_agent_tasks_project_time ON agent_tasks(project_id, created_at DESC);
`
	if _, err := s.conn.Exec(schema); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}
	return nil
}

// UpsertProject inserts or updates a project record.
func (s *Store) UpsertProject(p models.Project) error {
	if p.BuildMode == "" {
		p.BuildMode = "code-only"
	}
	_, err := s.conn.Exec(`
INSERT INTO projects (
    id, name, genre, local_path, git_remote_url, harness_version,
    roblox_universe_id, staging_place_id, prod_place_id, build_mode, last_scanned_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    name = excluded.name,
    genre = excluded.genre,
    local_path = excluded.local_path,
    git_remote_url = excluded.git_remote_url,
    harness_version = excluded.harness_version,
    roblox_universe_id = excluded.roblox_universe_id,
    staging_place_id = excluded.staging_place_id,
    prod_place_id = excluded.prod_place_id,
    build_mode = excluded.build_mode,
    last_scanned_at = excluded.last_scanned_at;
`,
		p.ID, p.Name, p.Genre, p.LocalPath, p.GitRemoteURL, p.HarnessVersion,
		p.RobloxUniverseID, p.StagingPlaceID, p.ProdPlaceID, p.BuildMode, p.LastScannedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("upsert project %s: %w", p.ID, err)
	}
	return nil
}

// UpsertProjectState inserts or updates the state snapshot for a project.
func (s *Store) UpsertProjectState(st models.ProjectState) error {
	checksBytes, err := json.Marshal(st.Checks)
	if err != nil {
		return fmt.Errorf("marshal checks: %w", err)
	}
	artifactsBytes, err := json.Marshal(st.Artifacts)
	if err != nil {
		return fmt.Errorf("marshal artifacts: %w", err)
	}

	_, err = s.conn.Exec(`
INSERT INTO project_states (
    project_id, iteration, phase, phase_label, pending_gate, state_source,
    contracts_frozen, schema_version, checks_json, artifacts_json,
    git_branch, git_dirty, dirty_files, unpushed_commits,
    last_commit_sha, last_commit_msg, updated_by_skill, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(project_id) DO UPDATE SET
    iteration = excluded.iteration,
    phase = excluded.phase,
    phase_label = excluded.phase_label,
    pending_gate = excluded.pending_gate,
    state_source = excluded.state_source,
    contracts_frozen = excluded.contracts_frozen,
    schema_version = excluded.schema_version,
    checks_json = excluded.checks_json,
    artifacts_json = excluded.artifacts_json,
    git_branch = excluded.git_branch,
    git_dirty = excluded.git_dirty,
    dirty_files = excluded.dirty_files,
    unpushed_commits = excluded.unpushed_commits,
    last_commit_sha = excluded.last_commit_sha,
    last_commit_msg = excluded.last_commit_msg,
    updated_by_skill = excluded.updated_by_skill,
    updated_at = excluded.updated_at;
`,
		st.ProjectID, st.Iteration, st.Phase, st.PhaseLabel, st.PendingGate, st.StateSource,
		st.ContractsFrozen, st.SchemaVersion, string(checksBytes), string(artifactsBytes),
		st.GitBranch, st.GitDirty, st.DirtyFiles, st.UnpushedCommits,
		st.LastCommitSHA, st.LastCommitMsg, st.UpdatedBySkill, st.UpdatedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("upsert state %s: %w", st.ProjectID, err)
	}
	return nil
}

// PruneMissingProjects deletes projects not present in the active IDs slice.
func (s *Store) PruneMissingProjects(activeIDs []string) error {
	if len(activeIDs) == 0 {
		return nil
	}
	rows, err := s.conn.Query(`SELECT id FROM projects`)
	if err != nil {
		return err
	}
	defer rows.Close()

	active := make(map[string]struct{}, len(activeIDs))
	for _, id := range activeIDs {
		active[id] = struct{}{}
	}
	var toDelete []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if _, ok := active[id]; !ok {
			toDelete = append(toDelete, id)
		}
	}
	for _, id := range toDelete {
		if _, err := s.conn.Exec(`DELETE FROM projects WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// ListProjectSummaries returns all projects joined with their latest scanned state.
func (s *Store) ListProjectSummaries() ([]models.ProjectSummary, error) {
	rows, err := s.conn.Query(`
SELECT
    p.id, p.name, p.genre, p.local_path, p.git_remote_url, p.harness_version,
    p.roblox_universe_id, p.staging_place_id, p.prod_place_id, p.build_mode, p.last_scanned_at,
    ps.iteration, ps.phase, ps.phase_label, ps.pending_gate, ps.state_source,
    ps.contracts_frozen, ps.schema_version, ps.checks_json, ps.artifacts_json,
    ps.git_branch, ps.git_dirty, ps.dirty_files, ps.unpushed_commits,
    ps.last_commit_sha, ps.last_commit_msg, ps.updated_by_skill, ps.updated_at
FROM projects p
JOIN project_states ps ON ps.project_id = p.id
ORDER BY LOWER(p.name) ASC;
`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	var list []models.ProjectSummary
	for rows.Next() {
		item, err := scanProjectSummary(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range list {
		if list[i].State.PendingGate != "" {
			ev, err := s.LatestGateEvent(list[i].ID, list[i].State.Iteration, list[i].State.PendingGate)
			if err == nil && ev != nil {
				list[i].LatestGateDecision = ev
			}
		}
	}
	return list, nil
}

// GetProjectSummary fetches a single project summary by ID.
func (s *Store) GetProjectSummary(id string) (*models.ProjectSummary, error) {
	row := s.conn.QueryRow(`
SELECT
    p.id, p.name, p.genre, p.local_path, p.git_remote_url, p.harness_version,
    p.roblox_universe_id, p.staging_place_id, p.prod_place_id, p.build_mode, p.last_scanned_at,
    ps.iteration, ps.phase, ps.phase_label, ps.pending_gate, ps.state_source,
    ps.contracts_frozen, ps.schema_version, ps.checks_json, ps.artifacts_json,
    ps.git_branch, ps.git_dirty, ps.dirty_files, ps.unpushed_commits,
    ps.last_commit_sha, ps.last_commit_msg, ps.updated_by_skill, ps.updated_at
FROM projects p
JOIN project_states ps ON ps.project_id = p.id
WHERE p.id = ?;
`, id)

	item, err := scanProjectSummary(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get project %s: %w", id, err)
	}
	if item.State.PendingGate != "" {
		ev, err := s.LatestGateEvent(item.ID, item.State.Iteration, item.State.PendingGate)
		if err == nil && ev != nil {
			item.LatestGateDecision = ev
		}
	}
	return &item, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProjectSummary(r rowScanner) (models.ProjectSummary, error) {
	var p models.Project
	var st models.ProjectState
	var checksJSON, artifactsJSON string

	err := r.Scan(
		&p.ID, &p.Name, &p.Genre, &p.LocalPath, &p.GitRemoteURL, &p.HarnessVersion,
		&p.RobloxUniverseID, &p.StagingPlaceID, &p.ProdPlaceID, &p.BuildMode, &p.LastScannedAt,
		&st.Iteration, &st.Phase, &st.PhaseLabel, &st.PendingGate, &st.StateSource,
		&st.ContractsFrozen, &st.SchemaVersion, &checksJSON, &artifactsJSON,
		&st.GitBranch, &st.GitDirty, &st.DirtyFiles, &st.UnpushedCommits,
		&st.LastCommitSHA, &st.LastCommitMsg, &st.UpdatedBySkill, &st.UpdatedAt,
	)
	if err != nil {
		return models.ProjectSummary{}, err
	}
	st.ProjectID = p.ID
	_ = json.Unmarshal([]byte(checksJSON), &st.Checks)
	_ = json.Unmarshal([]byte(artifactsJSON), &st.Artifacts)

	return models.ProjectSummary{
		Project: p,
		State:   st,
	}, nil
}

// InsertGateEvent stores a gate decision event.
func (s *Store) InsertGateEvent(ev models.GateEvent) (models.GateEvent, error) {
	now := time.Now().UTC()
	if ev.DecidedAt != nil {
		now = ev.DecidedAt.UTC()
	}
	res, err := s.conn.Exec(`
INSERT INTO gate_events (project_id, iteration, gate_name, status, notes, decided_at)
VALUES (?, ?, ?, ?, ?, ?);
`, ev.ProjectID, ev.Iteration, ev.GateName, ev.Status, ev.Notes, now)
	if err != nil {
		return ev, fmt.Errorf("insert gate event: %w", err)
	}
	id, _ := res.LastInsertId()
	ev.ID = id
	ev.DecidedAt = &now
	return ev, nil
}

// LatestGateEvent returns the most recent decision for a specific project/iteration/gate.
func (s *Store) LatestGateEvent(projectID string, iteration int, gateName string) (*models.GateEvent, error) {
	row := s.conn.QueryRow(`
SELECT id, project_id, iteration, gate_name, status, notes, decided_at
FROM gate_events
WHERE project_id = ? AND iteration = ? AND gate_name = ?
ORDER BY id DESC
LIMIT 1;
`, projectID, iteration, gateName)

	var ev models.GateEvent
	var decided sql.NullTime
	err := row.Scan(&ev.ID, &ev.ProjectID, &ev.Iteration, &ev.GateName, &ev.Status, &ev.Notes, &decided)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if decided.Valid {
		t := decided.Time
		ev.DecidedAt = &t
	}
	return &ev, nil
}

// ListGateEventsByProject returns gate history for a single project, newest first.
func (s *Store) ListGateEventsByProject(projectID string) ([]models.GateEvent, error) {
	rows, err := s.conn.Query(`
SELECT id, project_id, iteration, gate_name, status, notes, decided_at
FROM gate_events
WHERE project_id = ?
ORDER BY id DESC;
`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGateEvents(rows)
}

// ListAllGateEvents returns all gate decisions across projects, newest first.
func (s *Store) ListAllGateEvents() ([]models.GateEvent, error) {
	rows, err := s.conn.Query(`
SELECT id, project_id, iteration, gate_name, status, notes, decided_at
FROM gate_events
ORDER BY id DESC
LIMIT 100;
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGateEvents(rows)
}

func scanGateEvents(rows *sql.Rows) ([]models.GateEvent, error) {
	var out []models.GateEvent
	for rows.Next() {
		var ev models.GateEvent
		var decided sql.NullTime
		if err := rows.Scan(&ev.ID, &ev.ProjectID, &ev.Iteration, &ev.GateName, &ev.Status, &ev.Notes, &decided); err != nil {
			return nil, err
		}
		if decided.Valid {
			t := decided.Time
			ev.DecidedAt = &t
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// InsertDeployment records a new deployment run in the deployments table.
func (s *Store) InsertDeployment(d models.Deployment) (models.Deployment, error) {
	if d.TriggeredAt.IsZero() {
		d.TriggeredAt = time.Now().UTC()
	}
	var finished sql.NullTime
	if d.FinishedAt != nil {
		finished = sql.NullTime{Time: d.FinishedAt.UTC(), Valid: true}
	}
	res, err := s.conn.Exec(`
INSERT INTO deployments (
    project_id, environment, version_tag, git_commit_sha, roblox_revision_id,
    status, triggered_at, finished_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?);
`, d.ProjectID, d.Environment, d.VersionTag, d.GitCommitSHA, d.RobloxRevisionID, d.Status, d.TriggeredAt.UTC(), finished)
	if err != nil {
		return d, fmt.Errorf("insert deployment: %w", err)
	}
	id, _ := res.LastInsertId()
	d.ID = id
	return d, nil
}

// UpdateDeployment updates status, revision ID, and finish timestamp for a deployment.
func (s *Store) UpdateDeployment(id int64, status, revisionID string, finishedAt time.Time) error {
	_, err := s.conn.Exec(`
UPDATE deployments
SET status = ?, roblox_revision_id = ?, finished_at = ?
WHERE id = ?;
`, status, revisionID, finishedAt.UTC(), id)
	if err != nil {
		return fmt.Errorf("update deployment %d: %w", id, err)
	}
	return nil
}

// ListDeploymentsByProject returns deployments for a single project, newest first.
func (s *Store) ListDeploymentsByProject(projectID string) ([]models.Deployment, error) {
	rows, err := s.conn.Query(`
SELECT id, project_id, environment, version_tag, git_commit_sha, roblox_revision_id,
       status, triggered_at, finished_at
FROM deployments
WHERE project_id = ?
ORDER BY id DESC
LIMIT 50;
`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDeployments(rows)
}

// ListRecentDeployments returns the latest deployments across all projects.
func (s *Store) ListRecentDeployments(limit int) ([]models.Deployment, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.conn.Query(`
SELECT id, project_id, environment, version_tag, git_commit_sha, roblox_revision_id,
       status, triggered_at, finished_at
FROM deployments
ORDER BY id DESC
LIMIT ?;
`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDeployments(rows)
}

func scanDeployments(rows *sql.Rows) ([]models.Deployment, error) {
	var out []models.Deployment
	for rows.Next() {
		var d models.Deployment
		var finished sql.NullTime
		if err := rows.Scan(
			&d.ID, &d.ProjectID, &d.Environment, &d.VersionTag, &d.GitCommitSHA,
			&d.RobloxRevisionID, &d.Status, &d.TriggeredAt, &finished,
		); err != nil {
			return nil, err
		}
		if finished.Valid {
			t := finished.Time
			d.FinishedAt = &t
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// UpsertAnalyticsDaily inserts or updates a cached daily analytics snapshot.
func (s *Store) UpsertAnalyticsDaily(row models.AnalyticsDaily) error {
	_, err := s.conn.Exec(`
INSERT INTO analytics_daily (
    project_id, metric_date, dau, retention_d1, retention_d7, revenue_robux, raw_payload_json
) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(project_id, metric_date) DO UPDATE SET
    dau = excluded.dau,
    retention_d1 = excluded.retention_d1,
    retention_d7 = excluded.retention_d7,
    revenue_robux = excluded.revenue_robux,
    raw_payload_json = excluded.raw_payload_json;
`, row.ProjectID, row.MetricDate, row.DAU, row.RetentionD1, row.RetentionD7, row.RevenueRobux, row.RawPayloadJSON)
	if err != nil {
		return fmt.Errorf("upsert analytics_daily %s/%s: %w", row.ProjectID, row.MetricDate, err)
	}
	return nil
}

// ListAnalyticsDaily returns daily snapshots ordered ascending by metric_date.
func (s *Store) ListAnalyticsDaily(projectID string, days int) ([]models.AnalyticsDaily, error) {
	if days <= 0 {
		days = 14
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02")

	var rows *sql.Rows
	var err error
	if projectID == "" || projectID == "all" {
		rows, err = s.conn.Query(`
SELECT project_id, metric_date, COALESCE(dau, 0), COALESCE(retention_d1, 0),
       COALESCE(retention_d7, 0), COALESCE(revenue_robux, 0), COALESCE(raw_payload_json, '')
FROM analytics_daily
WHERE metric_date >= ?
ORDER BY metric_date ASC, project_id ASC;
`, cutoff)
	} else {
		rows, err = s.conn.Query(`
SELECT project_id, metric_date, COALESCE(dau, 0), COALESCE(retention_d1, 0),
       COALESCE(retention_d7, 0), COALESCE(revenue_robux, 0), COALESCE(raw_payload_json, '')
FROM analytics_daily
WHERE project_id = ? AND metric_date >= ?
ORDER BY metric_date ASC;
`, projectID, cutoff)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.AnalyticsDaily
	for rows.Next() {
		var r models.AnalyticsDaily
		if err := rows.Scan(&r.ProjectID, &r.MetricDate, &r.DAU, &r.RetentionD1, &r.RetentionD7, &r.RevenueRobux, &r.RawPayloadJSON); err != nil {
			return nil, err
		}
		if len(r.MetricDate) >= 10 {
			r.MetricDate = r.MetricDate[:10]
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// InsertTelemetryBatch persists a batch of HttpService telemetry events in a single transaction.
func (s *Store) InsertTelemetryBatch(projectID, serverID string, events []models.TelemetryEventInput) (int, error) {
	tx, err := s.conn.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
INSERT INTO telemetry_events (project_id, server_id, event_name, player_count, payload_json, received_at)
VALUES (?, ?, ?, ?, ?, ?);
`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	now := time.Now().UTC()
	inserted := 0
	for _, ev := range events {
		payloadStr := "{}"
		if len(ev.Payload) > 0 {
			if b, err := json.Marshal(ev.Payload); err == nil {
				payloadStr = string(b)
			}
		}
		if _, err := stmt.Exec(projectID, serverID, ev.EventName, ev.PlayerCount, payloadStr, now); err != nil {
			return inserted, err
		}
		inserted++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

// ListRecentTelemetry returns recent batched telemetry events, newest first.
func (s *Store) ListRecentTelemetry(projectID string, limit int) ([]models.TelemetryEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if projectID == "" || projectID == "all" {
		rows, err = s.conn.Query(`
SELECT id, project_id, server_id, event_name, player_count, payload_json, received_at
FROM telemetry_events
ORDER BY id DESC
LIMIT ?;
`, limit)
	} else {
		rows, err = s.conn.Query(`
SELECT id, project_id, server_id, event_name, player_count, payload_json, received_at
FROM telemetry_events
WHERE project_id = ?
ORDER BY id DESC
LIMIT ?;
`, projectID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.TelemetryEvent
	for rows.Next() {
		var ev models.TelemetryEvent
		if err := rows.Scan(&ev.ID, &ev.ProjectID, &ev.ServerID, &ev.EventName, &ev.PlayerCount, &ev.PayloadJSON, &ev.ReceivedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// InsertLiveOpsAudit stores an audit log entry for a Live-Ops execution.
func (s *Store) InsertLiveOpsAudit(entry models.LiveOpsAudit) (models.LiveOpsAudit, error) {
	if entry.ExecutedAt.IsZero() {
		entry.ExecutedAt = time.Now().UTC()
	}
	res, err := s.conn.Exec(`
INSERT INTO liveops_audit (project_id, action_type, target, payload_json, dry_run, status, response_summary, executed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);
`, entry.ProjectID, entry.ActionType, entry.Target, entry.PayloadJSON, entry.DryRun, entry.Status, entry.ResponseSummary, entry.ExecutedAt.UTC())
	if err != nil {
		return entry, fmt.Errorf("insert liveops_audit: %w", err)
	}
	id, _ := res.LastInsertId()
	entry.ID = id
	return entry, nil
}

// ListLiveOpsAudit returns recent Live-Ops audit entries, newest first.
func (s *Store) ListLiveOpsAudit(projectID string, limit int) ([]models.LiveOpsAudit, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if projectID == "" || projectID == "all" {
		rows, err = s.conn.Query(`
SELECT id, project_id, action_type, target, payload_json, dry_run, status, response_summary, executed_at
FROM liveops_audit
ORDER BY id DESC
LIMIT ?;
`, limit)
	} else {
		rows, err = s.conn.Query(`
SELECT id, project_id, action_type, target, payload_json, dry_run, status, response_summary, executed_at
FROM liveops_audit
WHERE project_id = ?
ORDER BY id DESC
LIMIT ?;
`, projectID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.LiveOpsAudit
	for rows.Next() {
		var a models.LiveOpsAudit
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.ActionType, &a.Target, &a.PayloadJSON, &a.DryRun, &a.Status, &a.ResponseSummary, &a.ExecutedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteDemoAnalytics deletes synthetic demo snapshots from analytics_daily.
func (s *Store) DeleteDemoAnalytics() (int64, error) {
	res, err := s.conn.Exec(`DELETE FROM analytics_daily WHERE raw_payload_json LIKE '%"demo"%'`)
	if err != nil {
		return 0, fmt.Errorf("delete demo analytics: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
