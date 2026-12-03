export type CheckStatus = 'pass' | 'fail' | 'pending' | 'skipped';

export interface Checks {
  strict_scripts: string;
  stylua: CheckStatus | string;
  luau_lsp: CheckStatus | string;
  deprecated_api_scan: CheckStatus | string;
  rojo_build: CheckStatus | string;
  mobile_audit: CheckStatus | string;
  map_audit?: CheckStatus | string;
  asset_budget?: CheckStatus | string;
  playtest_mcp: CheckStatus | string;
}

export interface Artifacts {
  plan?: string;
  interfaces?: string;
  map_layout?: string;
  asset_manifest?: string;
  asset_pipeline?: string;
  build_report?: string;
  mobile_audit?: string;
  playtest_report?: string;
  iteration_report?: string;
}

export interface ProjectState {
  project_id: string;
  iteration: number;
  phase: string;
  phase_label: string;
  pending_gate?: string;
  state_source: 'state.json' | 'inferred' | string;
  contracts_frozen: boolean;
  schema_version: number;
  checks: Checks;
  artifacts: Artifacts;
  git_branch?: string;
  git_dirty: boolean;
  dirty_files: number;
  unpushed_commits: number;
  last_commit_sha?: string;
  last_commit_msg?: string;
  updated_by_skill?: string;
  updated_at: string;
}

export interface GateEvent {
  id: number;
  project_id: string;
  iteration: number;
  gate_name: string;
  status: 'pending' | 'approved' | 'rejected' | string;
  notes?: string;
  decided_at?: string;
}

export interface ProjectSummary {
  id: string;
  name: string;
  genre?: string;
  local_path: string;
  git_remote_url?: string;
  harness_version: string;
  roblox_universe_id?: string;
  staging_place_id?: string;
  prod_place_id?: string;
  build_mode: string;
  last_scanned_at: string;
  state: ProjectState;
  latest_gate_decision?: GateEvent;
}

export interface DocEntry {
  path: string;
  name: string;
  category: string;
  mod_time: string;
}

export interface ScreenshotEntry {
  path: string;
  name: string;
  mod_time: string;
}

export interface ProjectDetail extends ProjectSummary {
  docs: DocEntry[];
  screenshots: ScreenshotEntry[];
  gate_history: GateEvent[];
}

export interface GateInboxItem {
  project_id: string;
  project_name: string;
  harness_version: string;
  state_source: string;
  iteration: number;
  phase: string;
  gate_name: string;
  status: 'pending' | 'approved' | 'rejected' | string;
  artifacts: Artifacts;
  checks: Checks;
  screenshots: ScreenshotEntry[];
  last_decision?: GateEvent;
  updated_at: string;
}

export interface WSEvent {
  type:
    | 'connected'
    | 'project_updated'
    | 'gate_updated'
    | 'scan_completed'
    | 'deployment_updated'
    | 'analytics_updated'
    | 'telemetry_updated'
    | 'liveops_updated'
    | string;
  project_id?: string;
  timestamp: string;
}

export interface SyncFileDiff {
  path: string;
  status: 'added' | 'modified' | 'unchanged' | string;
  diff?: string;
}

export interface SyncPlan {
  project_id: string;
  project_name: string;
  current_version: string;
  core_version: string;
  added_count: number;
  modified_count: number;
  unchanged_count: number;
  protected_files: string[];
  files: SyncFileDiff[];
}

export interface HarnessProjectStatus {
  project_id: string;
  project_name: string;
  current_version: string;
  state_source: string;
  added_count: number;
  modified_count: number;
  unchanged_count: number;
  up_to_date: boolean;
}

export interface SyncApplyOptions {
  create_branch: boolean;
  auto_commit: boolean;
  auto_push: boolean;
  confirm_push: boolean;
}

export interface SyncApplyResult {
  project_id: string;
  core_version: string;
  branch_created?: string;
  updated_files: string[];
  skipped_protected: string[];
  commit_sha?: string;
  commit_message?: string;
  pushed?: boolean;
  push_output?: string;
}

export interface SyncAllResult {
  core_version: string;
  results: SyncApplyResult[];
  errors?: string[];
}

export interface ScaffoldRequest {
  slug: string;
  display_name: string;
  genre: string;
  build_mode: 'code-only' | 'map-injection';
  init_git: boolean;
  run_rojo_build: boolean;
  include_ci: boolean;
}

export interface ScaffoldResult {
  project_id: string;
  local_path: string;
  files_created: string[];
  git_initialized: boolean;
  rojo_build_status: 'pass' | 'fail' | 'skipped' | string;
  rojo_build_output?: string;
}

export interface Deployment {
  id: number;
  project_id: string;
  environment: 'staging' | 'production' | string;
  version_tag?: string;
  git_commit_sha: string;
  roblox_revision_id?: string;
  status: 'running' | 'success' | 'failed' | string;
  triggered_at: string;
  finished_at?: string;
}

export interface GitPushResult {
  branch: string;
  output: string;
  pushed: boolean;
}

export interface DeployResult {
  deployment: Deployment;
  dry_run: boolean;
  build_output?: string;
  message: string;
}

export interface CITemplateFile {
  name: string;
  content: string;
}

export interface AnalyticsDaily {
  project_id: string;
  metric_date: string;
  dau: number;
  retention_d1: number;
  retention_d7: number;
  revenue_robux: number;
  raw_payload_json?: string;
}

export interface AnalyticsSummary {
  total_dau: number;
  avg_retention_d1: number;
  avg_retention_d7: number;
  total_revenue_robux: number;
  days_count: number;
}

export interface TelemetryEvent {
  id: number;
  project_id: string;
  server_id: string;
  event_name: string;
  player_count: number;
  payload_json: string;
  received_at: string;
}

export interface LiveOpsAudit {
  id: number;
  project_id: string;
  action_type: string;
  target: string;
  payload_json: string;
  dry_run: boolean;
  status: string;
  response_summary: string;
  executed_at: string;
}

export interface LiveOpsActionResult {
  audit: LiveOpsAudit;
  data?: unknown;
  message: string;
}
