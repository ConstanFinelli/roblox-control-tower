package models

import "time"

// Checks mirrors the check fields of .agents/state.json (Harness v1.2/v1.3).
type Checks struct {
	StrictScripts     string `json:"strict_scripts"`
	Stylua            string `json:"stylua"`
	LuauLSP           string `json:"luau_lsp"`
	DeprecatedAPIScan string `json:"deprecated_api_scan"`
	RojoBuild         string `json:"rojo_build"`
	MobileAudit       string `json:"mobile_audit"`
	MapAudit          string `json:"map_audit,omitempty"`
	AssetBudget       string `json:"asset_budget,omitempty"`
	PlaytestMCP       string `json:"playtest_mcp"`
}

// Artifacts references the key documents produced during a harness iteration.
type Artifacts struct {
	Plan            string `json:"plan,omitempty"`
	Interfaces      string `json:"interfaces,omitempty"`
	MapLayout       string `json:"map_layout,omitempty"`
	AssetManifest   string `json:"asset_manifest,omitempty"`
	AssetPipeline   string `json:"asset_pipeline,omitempty"`
	BuildReport     string `json:"build_report,omitempty"`
	MobileAudit     string `json:"mobile_audit,omitempty"`
	PlaytestReport  string `json:"playtest_report,omitempty"`
	IterationReport string `json:"iteration_report,omitempty"`
}

// RobloxIDs stores Roblox identifiers configured for a project.
type RobloxIDs struct {
	UniverseID     string `json:"universe_id,omitempty"`
	StagingPlaceID string `json:"staging_place_id,omitempty"`
	ProdPlaceID    string `json:"prod_place_id,omitempty"`
}

// Project corresponds to a row in the projects table.
type Project struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Genre            string    `json:"genre,omitempty"`
	LocalPath        string    `json:"local_path"`
	GitRemoteURL     string    `json:"git_remote_url,omitempty"`
	HarnessVersion   string    `json:"harness_version"`
	RobloxUniverseID string    `json:"roblox_universe_id,omitempty"`
	StagingPlaceID   string    `json:"staging_place_id,omitempty"`
	ProdPlaceID      string    `json:"prod_place_id,omitempty"`
	BuildMode        string    `json:"build_mode"`
	LastScannedAt    time.Time `json:"last_scanned_at"`
}

// ProjectState corresponds to a row in the project_states table.
type ProjectState struct {
	ProjectID      string    `json:"project_id"`
	Iteration      int       `json:"iteration"`
	Phase          string    `json:"phase"`
	PhaseLabel     string    `json:"phase_label"`
	PendingGate    string    `json:"pending_gate,omitempty"`
	StateSource    string    `json:"state_source"` // "state.json" or "inferred"
	ContractsFrozen bool     `json:"contracts_frozen"`
	SchemaVersion  int       `json:"schema_version"`
	Checks         Checks    `json:"checks"`
	Artifacts      Artifacts `json:"artifacts"`
	GitBranch      string    `json:"git_branch,omitempty"`
	GitDirty       bool      `json:"git_dirty"`
	DirtyFiles     int       `json:"dirty_files"`
	UnpushedCommits int      `json:"unpushed_commits"`
	LastCommitSHA  string    `json:"last_commit_sha,omitempty"`
	LastCommitMsg  string    `json:"last_commit_msg,omitempty"`
	UpdatedBySkill string    `json:"updated_by_skill,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// GateEvent corresponds to a row in the gate_events table.
type GateEvent struct {
	ID        int64      `json:"id"`
	ProjectID string     `json:"project_id"`
	Iteration int        `json:"iteration"`
	GateName  string     `json:"gate_name"`
	Status    string     `json:"status"` // "pending" | "approved" | "rejected"
	Notes     string     `json:"notes,omitempty"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
}

// Deployment corresponds to a row in the deployments table.
type Deployment struct {
	ID               int64      `json:"id"`
	ProjectID        string     `json:"project_id"`
	Environment      string     `json:"environment"`
	VersionTag       string     `json:"version_tag,omitempty"`
	GitCommitSHA     string     `json:"git_commit_sha"`
	RobloxRevisionID string     `json:"roblox_revision_id,omitempty"`
	Status           string     `json:"status"`
	TriggeredAt      time.Time  `json:"triggered_at"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
}

// DocEntry describes a Markdown document under a project's docs/ folder.
type DocEntry struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Category string    `json:"category"`
	ModTime  time.Time `json:"mod_time"`
}

// ScreenshotEntry describes a QA screenshot image under docs/qa/.
type ScreenshotEntry struct {
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	ModTime time.Time `json:"mod_time"`
}

// ProjectSummary combines a Project with its current ProjectState and effective gate status.
type ProjectSummary struct {
	Project
	State            ProjectState `json:"state"`
	LatestGateDecision *GateEvent `json:"latest_gate_decision,omitempty"`
}

// ProjectDetail extends ProjectSummary with docs, screenshots, and gate history.
type ProjectDetail struct {
	ProjectSummary
	Docs        []DocEntry        `json:"docs"`
	Screenshots []ScreenshotEntry `json:"screenshots"`
	GateHistory []GateEvent       `json:"gate_history"`
}

// GateInboxItem represents an actionable gate item in the Gate Inbox queue.
type GateInboxItem struct {
	ProjectID      string            `json:"project_id"`
	ProjectName    string            `json:"project_name"`
	HarnessVersion string            `json:"harness_version"`
	StateSource    string            `json:"state_source"`
	Iteration      int               `json:"iteration"`
	Phase          string            `json:"phase"`
	GateName       string            `json:"gate_name"`
	Status         string            `json:"status"` // "pending" | "approved" | "rejected"
	Artifacts      Artifacts         `json:"artifacts"`
	Checks         Checks            `json:"checks"`
	Screenshots    []ScreenshotEntry `json:"screenshots"`
	LastDecision   *GateEvent        `json:"last_decision,omitempty"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// GateDecisionRequest is the JSON payload for POST /api/projects/{id}/gates.
type GateDecisionRequest struct {
	Iteration int    `json:"iteration"`
	GateName  string `json:"gate_name"`
	Status    string `json:"status"`
	Notes     string `json:"notes"`
}

// SyncFileDiff describes the diff status of a single harness template file.
type SyncFileDiff struct {
	Path   string `json:"path"`
	Status string `json:"status"` // "added" | "modified" | "unchanged"
	Diff   string `json:"diff,omitempty"`
}

// SyncPlan summarizes how a project compares to harness-core.
type SyncPlan struct {
	ProjectID      string         `json:"project_id"`
	ProjectName    string         `json:"project_name"`
	CurrentVersion string         `json:"current_version"`
	CoreVersion    string         `json:"core_version"`
	AddedCount     int            `json:"added_count"`
	ModifiedCount  int            `json:"modified_count"`
	UnchangedCount int            `json:"unchanged_count"`
	ProtectedFiles []string       `json:"protected_files"`
	Files          []SyncFileDiff `json:"files"`
}

// HarnessProjectStatus provides an overview row for GET /api/harness/status.
type HarnessProjectStatus struct {
	ProjectID      string `json:"project_id"`
	ProjectName    string `json:"project_name"`
	CurrentVersion string `json:"current_version"`
	StateSource    string `json:"state_source"`
	AddedCount     int    `json:"added_count"`
	ModifiedCount  int    `json:"modified_count"`
	UnchangedCount int    `json:"unchanged_count"`
	UpToDate       bool   `json:"up_to_date"`
}

// SyncApplyRequest configures how Template Sync is applied to a project.
type SyncApplyRequest struct {
	CreateBranch bool `json:"create_branch"`
	AutoCommit   bool `json:"auto_commit"`
	AutoPush     bool `json:"auto_push"`
	ConfirmPush  bool `json:"confirm_push"`
}

// SyncApplyResult reports which files were updated by Template Sync.
type SyncApplyResult struct {
	ProjectID        string   `json:"project_id"`
	CoreVersion      string   `json:"core_version"`
	BranchCreated    string   `json:"branch_created,omitempty"`
	UpdatedFiles     []string `json:"updated_files"`
	SkippedProtected []string `json:"skipped_protected"`
	CommitSHA        string   `json:"commit_sha,omitempty"`
	CommitMessage    string   `json:"commit_message,omitempty"`
	Pushed           bool     `json:"pushed"`
	PushOutput       string   `json:"push_output,omitempty"`
}

// ScaffoldRequest defines parameters for generating a new Roblox game repository.
type ScaffoldRequest struct {
	Slug         string `json:"slug"`
	DisplayName  string `json:"display_name"`
	Genre        string `json:"genre"`
	BuildMode    string `json:"build_mode"` // "code-only" | "map-injection"
	InitGit      bool   `json:"init_git"`
	RunRojoBuild bool   `json:"run_rojo_build"`
	IncludeCI    bool   `json:"include_ci"`
}

// ScaffoldResult returns the created repository paths and verification status.
type ScaffoldResult struct {
	ProjectID       string   `json:"project_id"`
	LocalPath       string   `json:"local_path"`
	FilesCreated    []string `json:"files_created"`
	GitInitialized  bool     `json:"git_initialized"`
	RojoBuildStatus string   `json:"rojo_build_status"` // "pass" | "fail" | "skipped"
	RojoBuildOutput string   `json:"rojo_build_output,omitempty"`
}

// GitPushRequest requires explicit human confirmation before running git push.
type GitPushRequest struct {
	Confirm bool `json:"confirm"`
}

// GitPushResult captures the result of an authorized git push.
type GitPushResult struct {
	Branch string `json:"branch"`
	Output string `json:"output"`
	Pushed bool   `json:"pushed"`
}

// DeployRequest triggers a Rojo build and optional Open Cloud upload.
type DeployRequest struct {
	Environment string `json:"environment"` // "staging" | "production"
	VersionTag  string `json:"version_tag"`
	DryRun      bool   `json:"dry_run"`
	Confirm     bool   `json:"confirm"`
}

// DeployResult summarizes a deployment execution.
type DeployResult struct {
	Deployment  Deployment `json:"deployment"`
	DryRun      bool       `json:"dry_run"`
	BuildOutput string     `json:"build_output,omitempty"`
	Message     string     `json:"message"`
}

// CITemplateFile represents a template inside ci-templates/.
type CITemplateFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// AnalyticsDaily mirrors a cached row in analytics_daily.
type AnalyticsDaily struct {
	ProjectID      string  `json:"project_id"`
	MetricDate     string  `json:"metric_date"` // YYYY-MM-DD
	DAU            int     `json:"dau"`
	RetentionD1    float64 `json:"retention_d1"`
	RetentionD7    float64 `json:"retention_d7"`
	RevenueRobux   int     `json:"revenue_robux"`
	RawPayloadJSON string  `json:"raw_payload_json,omitempty"`
}

// AnalyticsSummary aggregates daily metrics across the requested window.
type AnalyticsSummary struct {
	TotalDAU          int     `json:"total_dau"`
	AvgRetentionD1    float64 `json:"avg_retention_d1"`
	AvgRetentionD7    float64 `json:"avg_retention_d7"`
	TotalRevenueRobux int     `json:"total_revenue_robux"`
	DaysCount         int     `json:"days_count"`
}

// AnalyticsSyncRequest configures POST /api/analytics/sync.
type AnalyticsSyncRequest struct {
	Mode string `json:"mode"` // "open-cloud" | "seed-demo"
	Days int    `json:"days"`
}

// TelemetryEventInput is a single batched event sent by HttpService from a Roblox game server.
type TelemetryEventInput struct {
	EventName   string         `json:"event_name"`
	PlayerCount int            `json:"player_count"`
	Payload     map[string]any `json:"payload,omitempty"`
}

// TelemetryBatchRequest is the payload for POST /api/telemetry/ingest.
type TelemetryBatchRequest struct {
	ProjectID string                `json:"project_id"`
	ServerID  string                `json:"server_id"`
	Events    []TelemetryEventInput `json:"events"`
}

// TelemetryEvent corresponds to a row in telemetry_events.
type TelemetryEvent struct {
	ID          int64     `json:"id"`
	ProjectID   string    `json:"project_id"`
	ServerID    string    `json:"server_id"`
	EventName   string    `json:"event_name"`
	PlayerCount int       `json:"player_count"`
	PayloadJSON string    `json:"payload_json"`
	ReceivedAt  time.Time `json:"received_at"`
}

// LiveOpsAudit records every Live-Ops action (dry-run or live) executed from the Control Tower.
type LiveOpsAudit struct {
	ID              int64     `json:"id"`
	ProjectID       string    `json:"project_id"`
	ActionType      string    `json:"action_type"` // "broadcast" | "datastore_get" | "datastore_set" | "user_restriction"
	Target          string    `json:"target"`
	PayloadJSON     string    `json:"payload_json"`
	DryRun          bool      `json:"dry_run"`
	Status          string    `json:"status"` // "success" | "failed"
	ResponseSummary string    `json:"response_summary"`
	ExecutedAt      time.Time `json:"executed_at"`
}

// BroadcastRequest triggers Open Cloud MessagingService publishMessage.
type BroadcastRequest struct {
	Topic   string `json:"topic"`
	Message string `json:"message"`
	DryRun  bool   `json:"dry_run"`
	Confirm bool   `json:"confirm"`
}

// DataStoreGetRequest reads an entry via Open Cloud DataStores v2.
type DataStoreGetRequest struct {
	DataStoreName string `json:"data_store_name"`
	Scope         string `json:"scope"`
	EntryKey      string `json:"entry_key"`
	DryRun        bool   `json:"dry_run"`
}

// DataStoreSetRequest updates an entry via Open Cloud DataStores v2.
type DataStoreSetRequest struct {
	DataStoreName string `json:"data_store_name"`
	Scope         string `json:"scope"`
	EntryKey      string `json:"entry_key"`
	ValueJSON     string `json:"value_json"`
	DryRun        bool   `json:"dry_run"`
	Confirm       bool   `json:"confirm"`
}

// UserRestrictionRequest applies or lifts a ban via Open Cloud User Restrictions API.
type UserRestrictionRequest struct {
	UserID          string `json:"user_id"`
	Active          bool   `json:"active"`
	DisplayReason   string `json:"display_reason"`
	PrivateReason   string `json:"private_reason"`
	DurationSeconds int    `json:"duration_seconds"`
	DryRun          bool   `json:"dry_run"`
	Confirm         bool   `json:"confirm"`
}

// LiveOpsActionResult wraps the audit entry and any returned data payload.
type LiveOpsActionResult struct {
	Audit   LiveOpsAudit `json:"audit"`
	Data    any          `json:"data,omitempty"`
	Message string       `json:"message"`
}

// UpdateRobloxIDsRequest updates Roblox Universe/Place IDs inside a project's .agents/state.json.
type UpdateRobloxIDsRequest struct {
	UniverseID     string `json:"universe_id"`
	StagingPlaceID string `json:"staging_place_id"`
	ProdPlaceID    string `json:"prod_place_id"`
}

// SocialAccount stores a connected YouTube channel or TikTok account (tokens encrypted at rest).
type SocialAccount struct {
	ID              int64      `json:"id"`
	Platform        string     `json:"platform"` // "youtube" | "tiktok"
	ProjectID       string     `json:"project_id"`
	ExternalID      string     `json:"external_id"`
	DisplayName     string     `json:"display_name"`
	Handle          string     `json:"handle,omitempty"`
	AvatarURL       string     `json:"avatar_url,omitempty"`
	Scopes          string     `json:"scopes,omitempty"`
	AccessTokenEnc  string     `json:"-"`
	RefreshTokenEnc string     `json:"-"`
	TokenExpiresAt  *time.Time `json:"token_expires_at,omitempty"`
	Status          string     `json:"status"` // "connected" | "expired" | "error"
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// SocialPost represents a promotional video post (draft, scheduled, uploading, published, or failed).
type SocialPost struct {
	ID             int64      `json:"id"`
	ProjectID      string     `json:"project_id"`
	AccountID      int64      `json:"account_id"`
	AccountName    string     `json:"account_name,omitempty"`
	Platform       string     `json:"platform"` // "youtube" | "tiktok"
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Tags           []string   `json:"tags"`
	CategoryID     string     `json:"category_id"`
	PrivacyStatus  string     `json:"privacy_status"` // "public" | "unlisted" | "private"
	MadeForKids    bool       `json:"made_for_kids"`
	PublishMode    string     `json:"publish_mode"` // "draft" | "publish_now" | "youtube_native_schedule" | "worker_schedule" | "tiktok_inbox"
	MediaPath      string     `json:"media_path"`
	MediaFilename  string     `json:"media_filename"`
	MediaSizeBytes int64      `json:"media_size_bytes"`
	ThumbnailPath  string     `json:"thumbnail_path,omitempty"`
	ScheduledAt    *time.Time `json:"scheduled_at,omitempty"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
	Status         string     `json:"status"` // "draft" | "scheduled" | "uploading" | "published" | "failed"
	RemoteVideoID  string     `json:"remote_video_id,omitempty"`
	RemoteURL      string     `json:"remote_url,omitempty"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// SocialStatusResponse summarizes OAuth readiness and connected social accounts.
type SocialStatusResponse struct {
	YouTubeConfigured  bool            `json:"youtube_configured"`
	YouTubeRedirectURI string          `json:"youtube_redirect_uri"`
	TikTokConfigured   bool            `json:"tiktok_configured"`
	TikTokRedirectURI  string          `json:"tiktok_redirect_uri"`
	MediaDir           string          `json:"media_dir"`
	Accounts           []SocialAccount `json:"accounts"`
}

// CreateSocialPostRequest is the payload for POST /api/social/posts.
type CreateSocialPostRequest struct {
	ProjectID      string   `json:"project_id"`
	AccountID      int64    `json:"account_id"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	Tags           []string `json:"tags"`
	CategoryID     string   `json:"category_id"`
	PrivacyStatus  string   `json:"privacy_status"`
	MadeForKids    bool     `json:"made_for_kids"`
	PublishMode    string   `json:"publish_mode"` // "draft" | "publish_now" | "youtube_native_schedule"
	MediaPath      string   `json:"media_path"`
	MediaFilename  string   `json:"media_filename"`
	MediaSizeBytes int64    `json:"media_size_bytes"`
	ThumbnailPath  string   `json:"thumbnail_path"`
	ScheduledAt    string   `json:"scheduled_at"` // RFC3339 timestamp when scheduling
}

// SocialMediaUploadResult returns local metadata for an uploaded video or thumbnail file.
type SocialMediaUploadResult struct {
	Kind      string `json:"kind"` // "video" | "thumbnail"
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"size_bytes"`
}

// ProjectMarketingFile describes a video or image discovered in a game repo's assets/exports/marketing/.
type ProjectMarketingFile struct {
	Kind      string `json:"kind"` // "video" | "thumbnail"
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	SizeBytes int64  `json:"size_bytes"`
}

// AgentRun tracks an execution or heartbeat reported by a harness agent/skill.
type AgentRun struct {
	ID             int64      `json:"id"`
	ProjectID      string     `json:"project_id"`
	AgentRole      string     `json:"agent_role"`
	Skill          string     `json:"skill"`
	Iteration      int        `json:"iteration"`
	Milestone      string     `json:"milestone,omitempty"`
	Status         string     `json:"status"` // "running" | "blocked" | "completed" | "failed"
	Summary        string     `json:"summary,omitempty"`
	ConversationID string     `json:"conversation_id,omitempty"`
	Stale          bool       `json:"stale"`
	StartedAt      time.Time  `json:"started_at"`
	HeartbeatAt    time.Time  `json:"heartbeat_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

// AgentHeartbeatRequest is sent to POST /api/agents/heartbeat by the harness or automation.
type AgentHeartbeatRequest struct {
	RunID          int64  `json:"run_id,omitempty"`
	ProjectID      string `json:"project_id"`
	AgentRole      string `json:"agent_role"`
	Skill          string `json:"skill"`
	Iteration      int    `json:"iteration"`
	Milestone      string `json:"milestone"`
	Status         string `json:"status"` // "running" | "blocked" | "completed" | "failed"
	Summary        string `json:"summary"`
	ConversationID string `json:"conversation_id"`
}

// BacklogMilestone represents a parsed checklist item from a project's docs/backlog.md.
type BacklogMilestone struct {
	Section string `json:"section,omitempty"`
	Text    string `json:"text"`
	Done    bool   `json:"done"`
}

// ProjectAgentStatus combines project harness state, backlog milestones, and active/latest agent run.
type ProjectAgentStatus struct {
	ProjectID      string             `json:"project_id"`
	ProjectName    string             `json:"project_name"`
	Iteration      int                `json:"iteration"`
	Phase          string             `json:"phase"`
	PhaseLabel     string             `json:"phase_label"`
	PendingGate    string             `json:"pending_gate"`
	UpdatedBySkill string             `json:"updated_by_skill"`
	UpdatedAt      time.Time          `json:"updated_at"`
	AgentState     string             `json:"agent_state"` // "running" | "stale" | "blocked" | "failed" | "idle"
	ActiveRun      *AgentRun          `json:"active_run,omitempty"`
	LastRun        *AgentRun          `json:"last_run,omitempty"`
	MilestonesDone int                `json:"milestones_done"`
	MilestonesAll  int                `json:"milestones_total"`
	Milestones     []BacklogMilestone `json:"milestones"`
}

// AgentsOverviewResponse is returned by GET /api/agents/overview.
type AgentsOverviewResponse struct {
	RunningCount   int                  `json:"running_count"`
	BlockedCount   int                  `json:"blocked_count"`
	FailedCount    int                  `json:"failed_count"`
	MilestonesDone int                  `json:"milestones_done"`
	MilestonesAll  int                  `json:"milestones_total"`
	Projects       []ProjectAgentStatus `json:"projects"`
	RecentRuns     []AgentRun           `json:"recent_runs"`
}

// AgentTask represents a task queued/launched from Control Tower via the local agy CLI.
type AgentTask struct {
	ID         int64      `json:"id"`
	ProjectID  string     `json:"project_id"`
	Skill      string     `json:"skill"`
	Prompt     string     `json:"prompt"`
	Mode       string     `json:"mode"`  // "plan" | "accept-edits" | "auto"
	Model      string     `json:"model"` // optional
	Sandbox    bool       `json:"sandbox"`
	Status     string     `json:"status"` // "queued" | "running" | "completed" | "failed" | "cancelled"
	OutputLog  string     `json:"output_log"`
	ExitCode   int        `json:"exit_code"`
	ErrorMsg   string     `json:"error_message,omitempty"`
	RunID      int64      `json:"run_id,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// CreateAgentTaskRequest is the payload for POST /api/agents/tasks.
type CreateAgentTaskRequest struct {
	ProjectID string `json:"project_id"`
	Skill     string `json:"skill"`
	Prompt    string `json:"prompt"`
	Mode      string `json:"mode"`    // "plan" | "accept-edits" | "auto"
	Model     string `json:"model"`   // optional
	Sandbox   bool   `json:"sandbox"` // passes --sandbox
}

// CLIQuotaEntry is a single parsed line from `agy usage`.
type CLIQuotaEntry struct {
	Group     string `json:"group"`
	LimitName string `json:"limit_name"`
	Remaining string `json:"remaining"`
	ResetAt   string `json:"reset_at,omitempty"`
}

// AgentsCLIStatusResponse reports local agy availability, quota usage, and Remote Control status.
type AgentsCLIStatusResponse struct {
	Installed           bool            `json:"installed"`
	BinaryPath          string          `json:"binary_path,omitempty"`
	RemoteControlStatus string          `json:"remote_control_status"` // "running" | "stopped" | "unknown"
	RemoteControlRaw    string          `json:"remote_control_raw,omitempty"`
	Quota               []CLIQuotaEntry `json:"quota"`
	QuotaError          string          `json:"quota_error,omitempty"`
}

