package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"roblox-control-tower/backend/internal/agentrunner"
	"roblox-control-tower/backend/internal/analytics"
	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/deployer"
	"roblox-control-tower/backend/internal/harnesssync"
	"roblox-control-tower/backend/internal/liveops"
	"roblox-control-tower/backend/internal/models"
	"roblox-control-tower/backend/internal/scaffolder"
	"roblox-control-tower/backend/internal/scanner"
	"roblox-control-tower/backend/internal/social"

	"github.com/gorilla/websocket"
)

// WSEvent is broadcast to connected frontend clients on state/gate updates.
type WSEvent struct {
	Type      string `json:"type"`
	ProjectID string `json:"project_id,omitempty"`
	Timestamp string `json:"timestamp"`
}

// Hub manages active WebSocket connections and broadcasts events.
type Hub struct {
	mu      sync.RWMutex
	clients map[*websocket.Conn]struct{}
}

func newHub() *Hub {
	return &Hub{clients: make(map[*websocket.Conn]struct{})}
}

func (h *Hub) add(c *websocket.Conn) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) remove(c *websocket.Conn) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	_ = c.Close()
}

// Broadcast sends an event payload to all connected WebSocket clients.
func (h *Hub) Broadcast(ev WSEvent) {
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}

	h.mu.RLock()
	conns := make([]*websocket.Conn, 0, len(h.clients))
	for c := range h.clients {
		conns = append(conns, c)
	}
	h.mu.RUnlock()

	for _, c := range conns {
		_ = c.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if err := c.WriteMessage(websocket.TextMessage, payload); err != nil {
			h.remove(c)
		}
	}
}

// Server exposes the REST API, WebSocket endpoint, and optional static frontend bundle.
type Server struct {
	store     *db.Store
	rootDir   string
	staticDir string
	coreDir     string
	ciDir       string
	socialSvc   *social.Service
	agentRunner *agentrunner.Runner
	appCtx      context.Context
	hub         *Hub
	onRescan  func() ([]models.ProjectSummary, error)
	upgrader  websocket.Upgrader
}

// NewServer constructs an HTTP handler for the Control Tower backend.
func NewServer(
	store *db.Store,
	rootDir string,
	staticDir string,
	coreDir string,
	ciDir string,
	onRescan func() ([]models.ProjectSummary, error),
) *Server {
	return &Server{
		store:     store,
		rootDir:   rootDir,
		staticDir: staticDir,
		coreDir:   coreDir,
		ciDir:     ciDir,
		appCtx:    context.Background(),
		hub:       newHub(),
		onRescan:  onRescan,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// SetAppContext assigns the server lifecycle context for background agent tasks.
func (s *Server) SetAppContext(ctx context.Context) {
	if ctx != nil {
		s.appCtx = ctx
	}
}

// Broadcast sends an update notification over WebSockets.
func (s *Server) Broadcast(evType, projectID string) {
	s.hub.Broadcast(WSEvent{
		Type:      evType,
		ProjectID: projectID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
}

// Handler returns the configured http.Handler with routes and CORS middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/projects", s.handleListProjects)
	mux.HandleFunc("POST /api/scan", s.handleScan)
	mux.HandleFunc("GET /api/projects/{id}", s.handleGetProject)
	mux.HandleFunc("GET /api/projects/{id}/doc", s.handleGetDoc)
	mux.HandleFunc("GET /api/projects/{id}/asset", s.handleGetAsset)
	mux.HandleFunc("GET /api/gates", s.handleListGates)
	mux.HandleFunc("POST /api/projects/{id}/gates", s.handleDecideGate)
	mux.HandleFunc("GET /api/harness/status", s.handleHarnessStatus)
	mux.HandleFunc("POST /api/harness/sync-all", s.handleSyncAll)
	mux.HandleFunc("GET /api/projects/{id}/sync-plan", s.handleSyncPlan)
	mux.HandleFunc("POST /api/projects/{id}/sync", s.handleApplySync)
	mux.HandleFunc("POST /api/scaffold", s.handleScaffold)
	mux.HandleFunc("GET /api/deployments", s.handleListDeployments)
	mux.HandleFunc("GET /api/projects/{id}/deployments", s.handleListProjectDeployments)
	mux.HandleFunc("POST /api/projects/{id}/git-push", s.handleGitPush)
	mux.HandleFunc("POST /api/projects/{id}/deploy", s.handleDeploy)
	mux.HandleFunc("GET /api/ci-templates", s.handleCITemplates)
	mux.HandleFunc("GET /api/analytics", s.handleGetAnalytics)
	mux.HandleFunc("POST /api/analytics/sync", s.handleSyncAnalytics)
	mux.HandleFunc("DELETE /api/analytics/demo", s.handleDeleteDemoAnalytics)
	mux.HandleFunc("POST /api/projects/{id}/roblox-ids", s.handleUpdateRobloxIDs)
	mux.HandleFunc("POST /api/telemetry/ingest", s.handleTelemetryIngest)
	mux.HandleFunc("GET /api/telemetry", s.handleGetTelemetry)
	mux.HandleFunc("GET /api/liveops/status", s.handleLiveOpsStatus)
	mux.HandleFunc("POST /api/projects/{id}/liveops/broadcast", s.handleLiveOpsBroadcast)
	mux.HandleFunc("POST /api/projects/{id}/liveops/datastore/get", s.handleLiveOpsDataStoreGet)
	mux.HandleFunc("POST /api/projects/{id}/liveops/datastore/set", s.handleLiveOpsDataStoreSet)
	mux.HandleFunc("POST /api/projects/{id}/liveops/restrictions", s.handleLiveOpsRestrictions)
	mux.HandleFunc("GET /api/social/status", s.handleSocialStatus)
	mux.HandleFunc("GET /api/social/oauth/youtube/start", s.handleSocialOAuthYouTubeStart)
	mux.HandleFunc("GET /api/social/oauth/youtube/callback", s.handleSocialOAuthYouTubeCallback)
	mux.HandleFunc("GET /api/social/oauth/tiktok/start", s.handleSocialOAuthTikTokStart)
	mux.HandleFunc("GET /api/social/oauth/tiktok/callback", s.handleSocialOAuthTikTokCallback)
	mux.HandleFunc("PATCH /api/social/accounts/{id}", s.handleSocialUpdateAccount)
	mux.HandleFunc("DELETE /api/social/accounts/{id}", s.handleSocialDeleteAccount)
	mux.HandleFunc("POST /api/social/media", s.handleSocialUploadMedia)
	mux.HandleFunc("GET /api/social/projects/{id}/media", s.handleSocialListProjectMedia)
	mux.HandleFunc("GET /api/social/posts", s.handleSocialListPosts)
	mux.HandleFunc("POST /api/social/posts", s.handleSocialCreatePost)
	mux.HandleFunc("POST /api/social/posts/{id}/publish", s.handleSocialPublishPost)
	mux.HandleFunc("DELETE /api/social/posts/{id}", s.handleSocialDeletePost)
	mux.HandleFunc("GET /api/agents/overview", s.handleAgentsOverview)
	mux.HandleFunc("GET /api/agents/runs", s.handleListAgentRuns)
	mux.HandleFunc("POST /api/agents/heartbeat", s.handleAgentHeartbeat)
	mux.HandleFunc("POST /api/agents/runs/{id}/finish", s.handleFinishAgentRun)
	mux.HandleFunc("DELETE /api/agents/runs/{id}", s.handleDeleteAgentRun)
	mux.HandleFunc("GET /api/agents/cli-status", s.handleAgentsCLIStatus)
	mux.HandleFunc("POST /api/agents/remote-control", s.handleAgentsRemoteControl)
	mux.HandleFunc("GET /api/agents/tasks", s.handleListAgentTasks)
	mux.HandleFunc("POST /api/agents/tasks", s.handleCreateAgentTask)
	mux.HandleFunc("POST /api/agents/tasks/{id}/cancel", s.handleCancelAgentTask)
	mux.HandleFunc("DELETE /api/agents/tasks/{id}", s.handleDeleteAgentTask)
	mux.HandleFunc("GET /ws", s.handleWS)

	if s.staticDir != "" {
		if info, err := os.Stat(s.staticDir); err == nil && info.IsDir() {
			mux.Handle("/", spaHandler(s.staticDir))
		}
	}

	return withCORS(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"root_dir": s.rootDir,
		"time":     time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjectSummaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if projects == nil {
		projects = []models.ProjectSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"projects": projects,
		"root_dir": s.rootDir,
	})
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	if s.onRescan == nil {
		writeError(w, http.StatusServiceUnavailable, "rescan handler unavailable")
		return
	}
	projects, err := s.onRescan()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Broadcast("scan_completed", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"projects": projects,
		"count":    len(projects),
	})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	docs := scanner.ListDocs(summary.LocalPath)
	if docs == nil {
		docs = []models.DocEntry{}
	}
	shots := scanner.ListScreenshots(summary.LocalPath)
	if shots == nil {
		shots = []models.ScreenshotEntry{}
	}
	history, err := s.store.ListGateEventsByProject(id)
	if err != nil {
		history = []models.GateEvent{}
	}
	if history == nil {
		history = []models.GateEvent{}
	}

	detail := models.ProjectDetail{
		ProjectSummary: *summary,
		Docs:           docs,
		Screenshots:    shots,
		GateHistory:    history,
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleGetDoc(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	relPath := r.URL.Query().Get("path")
	resolved, err := scanner.SafeResolvePath(summary.LocalPath, relPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	raw, err := os.ReadFile(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "document not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project_id": id,
		"path":       relPath,
		"content":    string(raw),
	})
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	relPath := r.URL.Query().Get("path")
	resolved, err := scanner.SafeResolvePath(summary.LocalPath, relPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ext := strings.ToLower(filepath.Ext(resolved))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
	default:
		writeError(w, http.StatusBadRequest, "unsupported asset extension")
		return
	}
	if _, err := os.Stat(resolved); os.IsNotExist(err) {
		writeError(w, http.StatusNotFound, "asset not found")
		return
	}
	http.ServeFile(w, r, resolved)
}

func (s *Server) handleListGates(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjectSummaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	history, err := s.store.ListAllGateEvents()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if history == nil {
		history = []models.GateEvent{}
	}

	var items []models.GateInboxItem
	for _, p := range projects {
		if p.State.PendingGate == "" {
			continue
		}
		status := "pending"
		if p.LatestGateDecision != nil {
			status = p.LatestGateDecision.Status
		}
		shots := scanner.ListScreenshots(p.LocalPath)
		if shots == nil {
			shots = []models.ScreenshotEntry{}
		}
		items = append(items, models.GateInboxItem{
			ProjectID:      p.ID,
			ProjectName:    p.Name,
			HarnessVersion: p.HarnessVersion,
			StateSource:    p.State.StateSource,
			Iteration:      p.State.Iteration,
			Phase:          p.State.Phase,
			GateName:       p.State.PendingGate,
			Status:         status,
			Artifacts:      p.State.Artifacts,
			Checks:         p.State.Checks,
			Screenshots:    shots,
			LastDecision:   p.LatestGateDecision,
			UpdatedAt:      p.State.UpdatedAt,
		})
	}
	if items == nil {
		items = []models.GateInboxItem{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":   items,
		"history": history,
	})
}

func (s *Server) handleDecideGate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	var req models.GateDecisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if req.Status != "approved" && req.Status != "rejected" {
		writeError(w, http.StatusBadRequest, "status must be 'approved' or 'rejected'")
		return
	}
	if req.GateName == "" {
		req.GateName = summary.State.PendingGate
	}
	if req.GateName == "" {
		writeError(w, http.StatusBadRequest, "gate_name is required")
		return
	}
	if req.Iteration == 0 {
		req.Iteration = summary.State.Iteration
	}

	ev, err := s.store.InsertGateEvent(models.GateEvent{
		ProjectID: id,
		Iteration: req.Iteration,
		GateName:  req.GateName,
		Status:    req.Status,
		Notes:     strings.TrimSpace(req.Notes),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.Broadcast("gate_updated", id)
	writeJSON(w, http.StatusCreated, ev)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws] upgrade error: %v", err)
		return
	}
	s.hub.add(conn)
	defer s.hub.remove(conn)

	_ = conn.WriteJSON(WSEvent{
		Type:      "connected",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
}

func spaHandler(staticDir string) http.Handler {
	fs := http.FileServer(http.Dir(staticDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(filepath.Clean(r.URL.Path), "/")
		target := filepath.Join(staticDir, rel)
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(staticDir, "index.html"))
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Telemetry-Token")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) handleHarnessStatus(w http.ResponseWriter, r *http.Request) {
	coreVersion := harnesssync.ReadCoreVersion(s.coreDir)
	projects, err := s.store.ListProjectSummaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	statuses := make([]models.HarnessProjectStatus, 0, len(projects))
	for _, p := range projects {
		plan, err := harnesssync.ComputeSyncPlan(s.coreDir, p.LocalPath, p.ID, p.Name, p.HarnessVersion)
		if err != nil {
			continue
		}
		statuses = append(statuses, models.HarnessProjectStatus{
			ProjectID:      p.ID,
			ProjectName:    p.Name,
			CurrentVersion: p.HarnessVersion,
			StateSource:    p.State.StateSource,
			AddedCount:     plan.AddedCount,
			ModifiedCount:  plan.ModifiedCount,
			UnchangedCount: plan.UnchangedCount,
			UpToDate:       plan.AddedCount == 0 && plan.ModifiedCount == 0 && p.State.StateSource == "state.json",
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"core_version": coreVersion,
		"projects":     statuses,
	})
}

func (s *Server) handleSyncPlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	plan, err := harnesssync.ComputeSyncPlan(s.coreDir, summary.LocalPath, summary.ID, summary.Name, summary.HarnessVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleApplySync(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	var req models.SyncApplyRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	result, err := harnesssync.ApplySyncWithOptions(s.coreDir, summary.LocalPath, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	result.ProjectID = id

	if proj, st, err := scanner.ScanProject(summary.LocalPath); err == nil {
		_ = s.store.UpsertProject(proj)
		_ = s.store.UpsertProjectState(st)
	}
	s.Broadcast("project_updated", id)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleSyncAll(w http.ResponseWriter, r *http.Request) {
	var req models.SyncApplyRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.AutoPush && !req.ConfirmPush {
		writeError(w, http.StatusBadRequest, "auto_push requiere confirmación explícita (confirm_push: true)")
		return
	}

	projects, err := s.store.ListProjectSummaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	coreVersion := harnesssync.ReadCoreVersion(s.coreDir)
	results := make([]models.SyncApplyResult, 0)
	var errs []string

	for _, p := range projects {
		plan, err := harnesssync.ComputeSyncPlan(s.coreDir, p.LocalPath, p.ID, p.Name, p.HarnessVersion)
		if err != nil {
			errs = append(errs, p.ID+": "+err.Error())
			continue
		}
		if plan.AddedCount == 0 && plan.ModifiedCount == 0 {
			continue
		}
		res, err := harnesssync.ApplySyncWithOptions(s.coreDir, p.LocalPath, req)
		res.ProjectID = p.ID
		if err != nil {
			errs = append(errs, p.ID+": "+err.Error())
		} else {
			results = append(results, res)
		}
		if proj, st, scanErr := scanner.ScanProject(p.LocalPath); scanErr == nil {
			_ = s.store.UpsertProject(proj)
			_ = s.store.UpsertProjectState(st)
		}
	}

	s.Broadcast("scan_completed", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"core_version": coreVersion,
		"results":      results,
		"errors":       errs,
	})
}

func (s *Server) handleScaffold(w http.ResponseWriter, r *http.Request) {
	var req models.ScaffoldRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	res, err := scaffolder.ScaffoldGame(s.rootDir, s.coreDir, s.ciDir, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if s.onRescan != nil {
		_, _ = s.onRescan()
	}
	s.Broadcast("scan_completed", res.ProjectID)
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleListDeployments(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListRecentDeployments(50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []models.Deployment{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deployments": list})
}

func (s *Server) handleListProjectDeployments(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list, err := s.store.ListDeploymentsByProject(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []models.Deployment{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deployments": list})
}

func (s *Server) handleGitPush(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	var req models.GitPushRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusBadRequest, "git push requiere confirmación explícita (confirm: true)")
		return
	}

	res, err := deployer.GitPush(summary.LocalPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if proj, st, err := scanner.ScanProject(summary.LocalPath); err == nil {
		_ = s.store.UpsertProject(proj)
		_ = s.store.UpsertProjectState(st)
	}
	s.Broadcast("project_updated", id)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeploy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	var req models.DeployRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	res, err := deployer.DeployToOpenCloud(s.store, *summary, req)
	s.Broadcast("deployment_updated", id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCITemplates(w http.ResponseWriter, r *http.Request) {
	if s.ciDir == "" {
		writeJSON(w, http.StatusOK, map[string]any{"templates": []models.CITemplateFile{}})
		return
	}
	var templates []models.CITemplateFile
	_ = filepath.WalkDir(s.ciDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(s.ciDir, path)
		if err != nil {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		templates = append(templates, models.CITemplateFile{
			Name:    filepath.ToSlash(rel),
			Content: string(raw),
		})
		return nil
	})
	sort.Slice(templates, func(i, j int) bool {
		return templates[i].Name < templates[j].Name
	})
	if templates == nil {
		templates = []models.CITemplateFile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": templates})
}

func (s *Server) handleGetAnalytics(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	days := 14
	if rawDays := r.URL.Query().Get("days"); rawDays != "" {
		if n, err := strconv.Atoi(rawDays); err == nil && n > 0 && n <= 90 {
			days = n
		}
	}

	rows, err := s.store.ListAnalyticsDaily(projectID, days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rows == nil {
		rows = []models.AnalyticsDaily{}
	}

	var sum models.AnalyticsSummary
	uniqueDates := make(map[string]struct{})
	var d1Total, d7Total float64
	demoRowsCount := 0
	for _, row := range rows {
		sum.TotalDAU += row.DAU
		sum.TotalRevenueRobux += row.RevenueRobux
		d1Total += row.RetentionD1
		d7Total += row.RetentionD7
		uniqueDates[row.MetricDate] = struct{}{}
		if strings.Contains(row.RawPayloadJSON, `"demo"`) {
			demoRowsCount++
		}
	}
	sum.DaysCount = len(uniqueDates)
	if len(rows) > 0 {
		sum.AvgRetentionD1 = d1Total / float64(len(rows))
		sum.AvgRetentionD7 = d7Total / float64(len(rows))
	}

	projectsWithUniverseID := 0
	if projects, err := s.store.ListProjectSummaries(); err == nil {
		for _, p := range projects {
			if p.RobloxUniverseID != "" {
				projectsWithUniverseID++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"rows":                      rows,
		"summary":                   sum,
		"analytics_key_configured":  os.Getenv("ROBLOX_OPEN_CLOUD_KEY_ANALYTICS") != "",
		"has_demo_data":             demoRowsCount > 0,
		"demo_rows_count":           demoRowsCount,
		"projects_with_universe_id": projectsWithUniverseID,
	})
}

func (s *Server) handleDeleteDemoAnalytics(w http.ResponseWriter, r *http.Request) {
	deleted, err := s.store.DeleteDemoAnalytics()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Broadcast("analytics_updated", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted": deleted,
	})
}

func (s *Server) handleSyncAnalytics(w http.ResponseWriter, r *http.Request) {
	var req models.AnalyticsSyncRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Days <= 0 {
		req.Days = 14
	}
	if req.Mode == "" {
		req.Mode = "open-cloud"
	}

	projects, err := s.store.ListProjectSummaries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if req.Mode == "seed-demo" {
		count, err := analytics.SeedSampleAnalytics(s.store, projects, req.Days)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.Broadcast("analytics_updated", "")
		writeJSON(w, http.StatusOK, map[string]any{
			"mode":          "seed-demo",
			"rows_upserted": count,
		})
		return
	}

	client := analytics.NewClient()
	if client.APIKey == "" {
		writeError(w, http.StatusBadRequest, "falta ROBLOX_OPEN_CLOUD_KEY_ANALYTICS; usa mode='seed-demo' para probar gráficas en local")
		return
	}

	eligible := 0
	total := 0
	syncedProjects := 0
	var syncErrors []string
	for _, p := range projects {
		if p.RobloxUniverseID == "" {
			continue
		}
		eligible++
		n, err := client.SyncUniverse(r.Context(), s.store, p.ID, p.RobloxUniverseID, req.Days)
		if err != nil {
			syncErrors = append(syncErrors, p.ID+": "+err.Error())
			continue
		}
		total += n
		syncedProjects++
	}
	if eligible == 0 {
		writeError(w, http.StatusBadRequest, "ningún proyecto tiene roblox_universe_id configurado; editalo en el detalle del juego")
		return
	}
	s.Broadcast("analytics_updated", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":            "open-cloud",
		"projects_synced": syncedProjects,
		"rows_upserted":   total,
		"errors":          syncErrors,
	})
}

var reNumericID = regexp.MustCompile(`^[0-9]+$`)

func (s *Server) handleUpdateRobloxIDs(w http.ResponseWriter, r *http.Request) {
	summary, ok := s.lookupProjectOrError(w, r.PathValue("id"))
	if !ok {
		return
	}

	var req models.UpdateRobloxIDsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.UniverseID = strings.TrimSpace(req.UniverseID)
	req.StagingPlaceID = strings.TrimSpace(req.StagingPlaceID)
	req.ProdPlaceID = strings.TrimSpace(req.ProdPlaceID)

	for _, pair := range []struct {
		name string
		val  string
	}{
		{"universe_id", req.UniverseID},
		{"staging_place_id", req.StagingPlaceID},
		{"prod_place_id", req.ProdPlaceID},
	} {
		if pair.val != "" && !reNumericID.MatchString(pair.val) {
			writeError(w, http.StatusBadRequest, pair.name+" debe contener solo dígitos")
			return
		}
	}

	statePath := filepath.Join(summary.LocalPath, ".agents", "state.json")
	stateMap := map[string]any{}
	if raw, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(raw, &stateMap)
	}
	if len(stateMap) == 0 {
		stateMap = map[string]any{
			"project_id":      summary.ID,
			"project_name":    summary.Name,
			"harness_version": "1.2",
			"iteration":       summary.State.Iteration,
			"phase":           summary.State.Phase,
			"phase_label":     summary.State.PhaseLabel,
			"checks":          summary.State.Checks,
		}
	}
	stateMap["roblox"] = map[string]string{
		"universe_id":      req.UniverseID,
		"staging_place_id": req.StagingPlaceID,
		"prod_place_id":    req.ProdPlaceID,
	}
	stateMap["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	stateMap["updated_by_skill"] = "/control-tower-ui"

	encoded, err := json.MarshalIndent(stateMap, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(statePath, append(encoded, '\n'), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	proj, st, err := scanner.ScanProject(summary.LocalPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.UpsertProject(proj)
	_ = s.store.UpsertProjectState(st)
	s.Broadcast("project_updated", summary.ID)

	updated, _ := s.store.GetProjectSummary(summary.ID)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleTelemetryIngest(w http.ResponseWriter, r *http.Request) {
	if secret := os.Getenv("CONTROL_TOWER_TELEMETRY_SECRET"); secret != "" {
		if r.Header.Get("X-Telemetry-Token") != secret {
			writeError(w, http.StatusUnauthorized, "invalid telemetry token")
			return
		}
	}

	var req models.TelemetryBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if req.ProjectID == "" || len(req.Events) == 0 {
		writeError(w, http.StatusBadRequest, "project_id y al menos un evento son obligatorios")
		return
	}
	if len(req.Events) > 200 {
		writeError(w, http.StatusBadRequest, "máximo 200 eventos por lote")
		return
	}

	inserted, err := s.store.InsertTelemetryBatch(req.ProjectID, strings.TrimSpace(req.ServerID), req.Events)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Broadcast("telemetry_updated", req.ProjectID)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"accepted": inserted,
	})
}

func (s *Server) handleGetTelemetry(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	limit := 50
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	events, err := s.store.ListRecentTelemetry(projectID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if events == nil {
		events = []models.TelemetryEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (s *Server) handleLiveOpsStatus(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	audit, err := s.store.ListLiveOpsAudit(projectID, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if audit == nil {
		audit = []models.LiveOpsAudit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"liveops_key_configured": os.Getenv("ROBLOX_OPEN_CLOUD_KEY_LIVEOPS") != "",
		"audit":                  audit,
	})
}

func (s *Server) handleLiveOpsBroadcast(w http.ResponseWriter, r *http.Request) {
	summary, ok := s.lookupProjectOrError(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req models.BroadcastRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	res, err := liveops.NewClient().PublishMessage(r.Context(), s.store, *summary, req)
	s.Broadcast("liveops_updated", summary.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLiveOpsDataStoreGet(w http.ResponseWriter, r *http.Request) {
	summary, ok := s.lookupProjectOrError(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req models.DataStoreGetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	res, err := liveops.NewClient().InspectDataStoreEntry(r.Context(), s.store, *summary, req)
	s.Broadcast("liveops_updated", summary.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLiveOpsDataStoreSet(w http.ResponseWriter, r *http.Request) {
	summary, ok := s.lookupProjectOrError(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req models.DataStoreSetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	res, err := liveops.NewClient().UpdateDataStoreEntry(r.Context(), s.store, *summary, req)
	s.Broadcast("liveops_updated", summary.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLiveOpsRestrictions(w http.ResponseWriter, r *http.Request) {
	summary, ok := s.lookupProjectOrError(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req models.UserRestrictionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	res, err := liveops.NewClient().ApplyUserRestriction(r.Context(), s.store, *summary, req)
	s.Broadcast("liveops_updated", summary.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) lookupProjectOrError(w http.ResponseWriter, id string) (*models.ProjectSummary, bool) {
	summary, err := s.store.GetProjectSummary(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return nil, false
	}
	if summary == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return nil, false
	}
	return summary, true
}
