package db

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/models"
)

// DefaultAgentStaleAfter marks running agent runs without heartbeats past this duration as stale.
const DefaultAgentStaleAfter = 15 * time.Minute

// UpsertAgentHeartbeat creates a new agent run or updates an active matching run.
func (s *Store) UpsertAgentHeartbeat(req models.AgentHeartbeatRequest) (models.AgentRun, error) {
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return models.AgentRun{}, errors.New("project_id es obligatorio")
	}
	status := normalizeAgentStatus(req.Status)
	now := time.Now().UTC()

	var targetID int64
	if req.RunID > 0 {
		var existing int64
		err := s.conn.QueryRow(`SELECT id FROM agent_runs WHERE id = ?`, req.RunID).Scan(&existing)
		if err == nil {
			targetID = existing
		}
	} else if convID := strings.TrimSpace(req.ConversationID); convID != "" {
		// Reuse active running/blocked run for the same project + conversation.
		var existing int64
		err := s.conn.QueryRow(`
SELECT id FROM agent_runs
WHERE project_id = ? AND conversation_id = ? AND status IN ('running', 'blocked')
ORDER BY heartbeat_at DESC LIMIT 1
`, projectID, convID).Scan(&existing)
		if err == nil {
			targetID = existing
		}
	} else if req.Skill != "" && status != "running" {
		// Allow closing the latest active run for the same project + skill when conversation_id isn't passed.
		var existing int64
		err := s.conn.QueryRow(`
SELECT id FROM agent_runs
WHERE project_id = ? AND skill = ? AND status IN ('running', 'blocked')
ORDER BY heartbeat_at DESC LIMIT 1
`, projectID, strings.TrimSpace(req.Skill)).Scan(&existing)
		if err == nil {
			targetID = existing
		}
	}

	var finishedAt *time.Time
	if status == "completed" || status == "failed" {
		finishedAt = &now
	}

	iteration := req.Iteration
	if iteration <= 0 {
		iteration = 1
	}

	if targetID > 0 {
		_, err := s.conn.Exec(`
UPDATE agent_runs
SET agent_role = CASE WHEN ? != '' THEN ? ELSE agent_role END,
    skill = CASE WHEN ? != '' THEN ? ELSE skill END,
    iteration = CASE WHEN ? > 0 THEN ? ELSE iteration END,
    milestone = CASE WHEN ? != '' THEN ? ELSE milestone END,
    status = ?,
    summary = CASE WHEN ? != '' THEN ? ELSE summary END,
    conversation_id = CASE WHEN ? != '' THEN ? ELSE conversation_id END,
    heartbeat_at = ?,
    finished_at = ?
WHERE id = ?
`,
			strings.TrimSpace(req.AgentRole), strings.TrimSpace(req.AgentRole),
			strings.TrimSpace(req.Skill), strings.TrimSpace(req.Skill),
			req.Iteration, req.Iteration,
			strings.TrimSpace(req.Milestone), strings.TrimSpace(req.Milestone),
			status,
			strings.TrimSpace(req.Summary), strings.TrimSpace(req.Summary),
			strings.TrimSpace(req.ConversationID), strings.TrimSpace(req.ConversationID),
			now, finishedAt, targetID,
		)
		if err != nil {
			return models.AgentRun{}, err
		}
		got, err := s.GetAgentRun(targetID, DefaultAgentStaleAfter)
		if err != nil || got == nil {
			return models.AgentRun{}, err
		}
		return *got, nil
	}

	res, err := s.conn.Exec(`
INSERT INTO agent_runs (
	project_id, agent_role, skill, iteration, milestone, status, summary,
	conversation_id, started_at, heartbeat_at, finished_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		projectID,
		strings.TrimSpace(req.AgentRole),
		strings.TrimSpace(req.Skill),
		iteration,
		strings.TrimSpace(req.Milestone),
		status,
		strings.TrimSpace(req.Summary),
		strings.TrimSpace(req.ConversationID),
		now, now, finishedAt,
	)
	if err != nil {
		return models.AgentRun{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.AgentRun{}, err
	}
	got, err := s.GetAgentRun(id, DefaultAgentStaleAfter)
	if err != nil || got == nil {
		return models.AgentRun{ID: id, ProjectID: projectID, Status: status, StartedAt: now, HeartbeatAt: now}, err
	}
	return *got, nil
}

// GetAgentRun loads a single agent run by ID.
func (s *Store) GetAgentRun(id int64, staleAfter time.Duration) (*models.AgentRun, error) {
	row := s.conn.QueryRow(`
SELECT id, project_id, agent_role, skill, iteration, milestone, status, summary,
       conversation_id, started_at, heartbeat_at, finished_at
FROM agent_runs
WHERE id = ?
`, id)
	r, err := scanAgentRun(row, staleAfter)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ListAgentRuns returns recent runs, optionally filtered by projectID and status.
func (s *Store) ListAgentRuns(projectID, status string, limit int, staleAfter time.Duration) ([]models.AgentRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	query := `
SELECT id, project_id, agent_role, skill, iteration, milestone, status, summary,
       conversation_id, started_at, heartbeat_at, finished_at
FROM agent_runs
WHERE 1=1`
	var args []any
	if projectID != "" {
		query += ` AND project_id = ?`
		args = append(args, projectID)
	}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY heartbeat_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.AgentRun, 0)
	for rows.Next() {
		r, err := scanAgentRun(rows, staleAfter)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// FinishAgentRun transitions an agent run to a final or blocked status with optional summary.
func (s *Store) FinishAgentRun(id int64, status, summary string) (*models.AgentRun, error) {
	norm := normalizeAgentStatus(status)
	now := time.Now().UTC()
	var finishedAt *time.Time
	if norm == "completed" || norm == "failed" {
		finishedAt = &now
	}
	_, err := s.conn.Exec(`
UPDATE agent_runs
SET status = ?,
    summary = CASE WHEN ? != '' THEN ? ELSE summary END,
    heartbeat_at = ?,
    finished_at = ?
WHERE id = ?
`, norm, strings.TrimSpace(summary), strings.TrimSpace(summary), now, finishedAt, id)
	if err != nil {
		return nil, err
	}
	return s.GetAgentRun(id, DefaultAgentStaleAfter)
}

// DeleteAgentRun deletes an agent run row.
func (s *Store) DeleteAgentRun(id int64) error {
	_, err := s.conn.Exec(`DELETE FROM agent_runs WHERE id = ?`, id)
	return err
}

func normalizeAgentStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "running", "working", "in_progress":
		return "running"
	case "blocked", "waiting", "gate":
		return "blocked"
	case "completed", "done", "pass", "idle":
		return "completed"
	case "failed", "fail", "error":
		return "failed"
	default:
		return "running"
	}
}

func scanAgentRun(row socialScanner, staleAfter time.Duration) (models.AgentRun, error) {
	var r models.AgentRun
	var finished sql.NullTime
	err := row.Scan(
		&r.ID, &r.ProjectID, &r.AgentRole, &r.Skill, &r.Iteration,
		&r.Milestone, &r.Status, &r.Summary, &r.ConversationID,
		&r.StartedAt, &r.HeartbeatAt, &finished,
	)
	if err != nil {
		return r, err
	}
	if finished.Valid {
		t := finished.Time
		r.FinishedAt = &t
	}
	if staleAfter > 0 && r.Status == "running" && time.Since(r.HeartbeatAt) > staleAfter {
		r.Stale = true
	}
	return r, nil
}
