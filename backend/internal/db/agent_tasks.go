package db

import (
	"database/sql"
	"time"

	"roblox-control-tower/backend/internal/models"
)

// CreateAgentTask inserts a new agent task row.
func (s *Store) CreateAgentTask(t models.AgentTask) (models.AgentTask, error) {
	now := time.Now().UTC()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	if t.Mode == "" {
		t.Mode = "plan"
	}
	if t.Status == "" {
		t.Status = "queued"
	}

	res, err := s.conn.Exec(`
INSERT INTO agent_tasks (
	project_id, skill, prompt, mode, model, sandbox, status, output_log,
	exit_code, error_message, run_id, created_at, started_at, finished_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, t.ProjectID, t.Skill, t.Prompt, t.Mode, t.Model, t.Sandbox, t.Status, t.OutputLog,
		t.ExitCode, t.ErrorMsg, t.RunID, t.CreatedAt, t.StartedAt, t.FinishedAt)
	if err != nil {
		return t, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return t, err
	}
	got, err := s.GetAgentTask(id)
	if err != nil || got == nil {
		t.ID = id
		return t, err
	}
	return *got, nil
}

// GetAgentTask fetches a single agent task by ID.
func (s *Store) GetAgentTask(id int64) (*models.AgentTask, error) {
	row := s.conn.QueryRow(`
SELECT id, project_id, skill, prompt, mode, model, sandbox, status, output_log,
       exit_code, error_message, run_id, created_at, started_at, finished_at
FROM agent_tasks
WHERE id = ?
`, id)
	t, err := scanAgentTask(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ListAgentTasks returns tasks optionally filtered by projectID and status.
func (s *Store) ListAgentTasks(projectID, status string, limit int) ([]models.AgentTask, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	query := `
SELECT id, project_id, skill, prompt, mode, model, sandbox, status, output_log,
       exit_code, error_message, run_id, created_at, started_at, finished_at
FROM agent_tasks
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
	query += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.AgentTask, 0)
	for rows.Next() {
		t, err := scanAgentTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// UpdateAgentTask updates mutable execution fields on an agent task.
func (s *Store) UpdateAgentTask(t models.AgentTask) error {
	_, err := s.conn.Exec(`
UPDATE agent_tasks
SET status = ?, output_log = ?, exit_code = ?, error_message = ?,
    run_id = ?, started_at = ?, finished_at = ?
WHERE id = ?
`, t.Status, t.OutputLog, t.ExitCode, t.ErrorMsg, t.RunID, t.StartedAt, t.FinishedAt, t.ID)
	return err
}

// DeleteAgentTask removes an agent task record.
func (s *Store) DeleteAgentTask(id int64) error {
	_, err := s.conn.Exec(`DELETE FROM agent_tasks WHERE id = ?`, id)
	return err
}

func scanAgentTask(row socialScanner) (models.AgentTask, error) {
	var t models.AgentTask
	var started, finished sql.NullTime
	err := row.Scan(
		&t.ID, &t.ProjectID, &t.Skill, &t.Prompt, &t.Mode, &t.Model, &t.Sandbox,
		&t.Status, &t.OutputLog, &t.ExitCode, &t.ErrorMsg, &t.RunID,
		&t.CreatedAt, &started, &finished,
	)
	if err != nil {
		return t, err
	}
	if started.Valid {
		ts := started.Time
		t.StartedAt = &ts
	}
	if finished.Valid {
		tf := finished.Time
		t.FinishedAt = &tf
	}
	return t, nil
}
