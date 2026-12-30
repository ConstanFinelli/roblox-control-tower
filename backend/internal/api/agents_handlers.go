package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"roblox-control-tower/backend/internal/agentrunner"
	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

// SetAgentRunner attaches the local `agy` task runner to the HTTP server.
func (s *Server) SetAgentRunner(r *agentrunner.Runner) {
	s.agentRunner = r
}

func (s *Server) requireAgentRunner(w http.ResponseWriter) bool {
	if s.agentRunner == nil {
		writeError(w, http.StatusServiceUnavailable, "runner de agentes agy no inicializado")
		return false
	}
	return true
}

func (s *Server) handleAgentsCLIStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgentRunner(w) {
		return
	}
	writeJSON(w, http.StatusOK, s.agentRunner.CLIStatus(r.Context()))
}

func (s *Server) handleAgentsRemoteControl(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgentRunner(w) {
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	st, err := s.agentRunner.ControlRemote(r.Context(), req.Action)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Broadcast("agent_updated", "")
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleListAgentTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	tasks, err := s.store.ListAgentTasks(
		strings.TrimSpace(q.Get("project_id")),
		strings.TrimSpace(q.Get("status")),
		limit,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (s *Server) handleCreateAgentTask(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgentRunner(w) {
		return
	}
	var req models.CreateAgentTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	summary, ok := s.lookupProjectOrError(w, strings.TrimSpace(req.ProjectID))
	if !ok {
		return
	}
	task, err := s.agentRunner.EnqueueAndRun(s.appCtx, *summary, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) handleCancelAgentTask(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgentRunner(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de tarea inválido")
		return
	}
	if err := s.agentRunner.Cancel(id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"cancelling": true, "id": id})
}

func (s *Server) handleDeleteAgentTask(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de tarea inválido")
		return
	}
	if err := s.store.DeleteAgentTask(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Broadcast("agent_updated", "")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

var reBacklogCheckbox = regexp.MustCompile(`^\s*[-*]\s+\[([ xX])\]\s+(.+)$`)
var reBacklogHeading = regexp.MustCompile(`^\s*#{1,3}\s+(.+)$`)

func (s *Server) handleAgentsOverview(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjectSummaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	runs, err := s.store.ListAgentRuns("", "", 100, db.DefaultAgentStaleAfter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	latestByProject := make(map[string]models.AgentRun)
	activeByProject := make(map[string]models.AgentRun)
	for _, run := range runs {
		if _, exists := latestByProject[run.ProjectID]; !exists {
			latestByProject[run.ProjectID] = run
		}
		if run.Status == "running" {
			if _, exists := activeByProject[run.ProjectID]; !exists {
				activeByProject[run.ProjectID] = run
			}
		}
	}

	resp := models.AgentsOverviewResponse{
		Projects:   make([]models.ProjectAgentStatus, 0, len(projects)),
		RecentRuns: runs,
	}

	for _, p := range projects {
		milestones := parseBacklogMilestones(filepath.Join(p.LocalPath, "docs", "backlog.md"))
		doneCount := 0
		for _, m := range milestones {
			if m.Done {
				doneCount++
			}
		}

		ps := models.ProjectAgentStatus{
			ProjectID:      p.ID,
			ProjectName:    p.Name,
			Iteration:      p.State.Iteration,
			Phase:          p.State.Phase,
			PhaseLabel:     p.State.PhaseLabel,
			PendingGate:    p.State.PendingGate,
			UpdatedBySkill: p.State.UpdatedBySkill,
			UpdatedAt:      p.State.UpdatedAt,
			AgentState:     "idle",
			MilestonesDone: doneCount,
			MilestonesAll:  len(milestones),
			Milestones:     milestones,
		}

		if active, ok := activeByProject[p.ID]; ok {
			copyActive := active
			ps.ActiveRun = &copyActive
			ps.LastRun = &copyActive
			if active.Stale {
				ps.AgentState = "stale"
			} else {
				ps.AgentState = "running"
				resp.RunningCount++
			}
		} else if latest, ok := latestByProject[p.ID]; ok {
			copyLatest := latest
			ps.LastRun = &copyLatest
			switch latest.Status {
			case "blocked":
				ps.AgentState = "blocked"
			case "failed":
				ps.AgentState = "failed"
			default:
				ps.AgentState = "idle"
			}
		}

		if ps.AgentState == "idle" && p.State.PendingGate != "" {
			ps.AgentState = "blocked"
		}
		if ps.AgentState == "blocked" {
			resp.BlockedCount++
		}
		if ps.AgentState == "failed" {
			resp.FailedCount++
		}

		resp.MilestonesDone += doneCount
		resp.MilestonesAll += len(milestones)
		resp.Projects = append(resp.Projects, ps)
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListAgentRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	runs, err := s.store.ListAgentRuns(
		strings.TrimSpace(q.Get("project_id")),
		strings.TrimSpace(q.Get("status")),
		limit,
		db.DefaultAgentStaleAfter,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	var req models.AgentHeartbeatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	run, err := s.store.UpsertAgentHeartbeat(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Broadcast("agent_updated", run.ProjectID)
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleFinishAgentRun(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de ejecución inválido")
		return
	}
	var req struct {
		Status  string `json:"status"`
		Summary string `json:"summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if strings.TrimSpace(req.Status) == "" {
		req.Status = "completed"
	}
	run, err := s.store.FinishAgentRun(id, req.Status, req.Summary)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if run == nil {
		writeError(w, http.StatusNotFound, "ejecución no encontrada")
		return
	}
	s.Broadcast("agent_updated", run.ProjectID)
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleDeleteAgentRun(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de ejecución inválido")
		return
	}
	if err := s.store.DeleteAgentRun(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Broadcast("agent_updated", "")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func parseBacklogMilestones(path string) []models.BacklogMilestone {
	raw, err := os.ReadFile(path)
	if err != nil {
		return []models.BacklogMilestone{}
	}
	out := make([]models.BacklogMilestone, 0)
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		if hm := reBacklogHeading.FindStringSubmatch(line); hm != nil {
			section = strings.TrimSpace(hm[1])
			continue
		}
		if cm := reBacklogCheckbox.FindStringSubmatch(line); cm != nil {
			done := strings.EqualFold(cm[1], "x")
			text := strings.TrimSpace(cm[2])
			if text != "" {
				out = append(out, models.BacklogMilestone{
					Section: section,
					Text:    text,
					Done:    done,
				})
			}
			if len(out) >= 60 {
				break
			}
		}
	}
	return out
}
