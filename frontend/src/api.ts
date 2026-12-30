import { useEffect, useRef, useState } from 'react';
import type {
  AgentRun,
  AgentTask,
  AgentsCLIStatusResponse,
  AgentsOverviewResponse,
  AnalyticsDaily,
  CreateAgentTaskRequest,
  AnalyticsSummary,
  CITemplateFile,
  DeployResult,
  Deployment,
  GateEvent,
  GateInboxItem,
  GitPushResult,
  HarnessProjectStatus,
  LiveOpsActionResult,
  LiveOpsAudit,
  ProjectDetail,
  ProjectMarketingFile,
  ProjectSummary,
  ScaffoldRequest,
  ScaffoldResult,
  SocialAccount,
  SocialMediaUploadResult,
  SocialPost,
  SocialStatusResponse,
  CreateSocialPostRequest,
  SyncAllResult,
  SyncApplyOptions,
  SyncApplyResult,
  SyncPlan,
  TelemetryEvent,
  WSEvent,
} from './types';

export async function fetchProjects(): Promise<{ projects: ProjectSummary[]; root_dir: string }> {
  const res = await fetch('/api/projects');
  if (!res.ok) throw new Error(`Error ${res.status} al cargar proyectos`);
  return res.json();
}

export async function triggerScan(): Promise<{ projects: ProjectSummary[]; count: number }> {
  const res = await fetch('/api/scan', { method: 'POST' });
  if (!res.ok) throw new Error(`Error ${res.status} al re-escanear`);
  return res.json();
}

export async function fetchProjectDetail(id: string): Promise<ProjectDetail> {
  const res = await fetch(`/api/projects/${encodeURIComponent(id)}`);
  if (!res.ok) throw new Error(`Error ${res.status} al cargar detalle de ${id}`);
  return res.json();
}

export async function fetchProjectDoc(
  id: string,
  docPath: string,
): Promise<{ project_id: string; path: string; content: string }> {
  const res = await fetch(
    `/api/projects/${encodeURIComponent(id)}/doc?path=${encodeURIComponent(docPath)}`,
  );
  if (!res.ok) throw new Error(`No se pudo leer ${docPath}`);
  return res.json();
}

export async function fetchGates(): Promise<{ items: GateInboxItem[]; history: GateEvent[] }> {
  const res = await fetch('/api/gates');
  if (!res.ok) throw new Error(`Error ${res.status} al cargar gates`);
  return res.json();
}

export async function submitGateDecision(
  projectId: string,
  payload: {
    iteration: number;
    gate_name: string;
    status: 'approved' | 'rejected';
    notes: string;
  },
): Promise<GateEvent> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/gates`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export function assetUrl(projectId: string, relPath: string): string {
  return `/api/projects/${encodeURIComponent(projectId)}/asset?path=${encodeURIComponent(relPath)}`;
}

export async function fetchHarnessStatus(): Promise<{
  core_version: string;
  projects: HarnessProjectStatus[];
}> {
  const res = await fetch('/api/harness/status');
  if (!res.ok) throw new Error(`Error ${res.status} al cargar estado del harness`);
  return res.json();
}

export async function fetchSyncPlan(projectId: string): Promise<SyncPlan> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/sync-plan`);
  if (!res.ok) throw new Error(`Error ${res.status} al calcular diff`);
  return res.json();
}

export async function applyProjectSync(
  projectId: string,
  opts: SyncApplyOptions,
): Promise<SyncApplyResult> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/sync`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(opts),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function syncAllProjects(opts: SyncApplyOptions): Promise<SyncAllResult> {
  const res = await fetch('/api/harness/sync-all', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(opts),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function scaffoldProject(payload: ScaffoldRequest): Promise<ScaffoldResult> {
  const res = await fetch('/api/scaffold', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function fetchDeployments(): Promise<{ deployments: Deployment[] }> {
  const res = await fetch('/api/deployments');
  if (!res.ok) throw new Error(`Error ${res.status} al cargar despliegues`);
  return res.json();
}

export async function triggerGitPush(projectId: string): Promise<GitPushResult> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/git-push`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ confirm: true }),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function triggerDeploy(
  projectId: string,
  payload: { environment: 'staging' | 'production'; version_tag: string; dry_run: boolean },
): Promise<DeployResult> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/deploy`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...payload, confirm: !payload.dry_run }),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function fetchCITemplates(): Promise<{ templates: CITemplateFile[] }> {
  const res = await fetch('/api/ci-templates');
  if (!res.ok) throw new Error(`Error ${res.status} al cargar plantillas CI/CD`);
  return res.json();
}

export async function fetchAnalytics(
  projectId: string,
  days: number,
): Promise<{
  rows: AnalyticsDaily[];
  summary: AnalyticsSummary;
  analytics_key_configured: boolean;
  has_demo_data: boolean;
  demo_rows_count: number;
  projects_with_universe_id: number;
}> {
  const res = await fetch(
    `/api/analytics?project_id=${encodeURIComponent(projectId)}&days=${days}`,
  );
  if (!res.ok) throw new Error(`Error ${res.status} al cargar analíticas`);
  return res.json();
}

export async function syncAnalytics(
  mode: 'open-cloud' | 'seed-demo',
  days = 14,
): Promise<{
  mode: string;
  rows_upserted: number;
  projects_synced?: number;
  errors?: string[];
}> {
  const res = await fetch('/api/analytics/sync', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ mode, days }),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function clearDemoAnalytics(): Promise<{ deleted: number }> {
  const res = await fetch('/api/analytics/demo', { method: 'DELETE' });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function updateProjectRobloxIDs(
  projectId: string,
  payload: { universe_id: string; staging_place_id: string; prod_place_id: string },
): Promise<ProjectSummary> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/roblox-ids`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function fetchTelemetry(
  projectId: string,
  limit = 40,
): Promise<{ events: TelemetryEvent[] }> {
  const res = await fetch(
    `/api/telemetry?project_id=${encodeURIComponent(projectId)}&limit=${limit}`,
  );
  if (!res.ok) throw new Error(`Error ${res.status} al cargar telemetría`);
  return res.json();
}

export async function sendTelemetryBatch(payload: {
  project_id: string;
  server_id: string;
  events: { event_name: string; player_count: number; payload?: Record<string, unknown> }[];
}): Promise<{ accepted: number }> {
  const res = await fetch('/api/telemetry/ingest', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function fetchLiveOpsStatus(projectId = ''): Promise<{
  liveops_key_configured: boolean;
  audit: LiveOpsAudit[];
}> {
  const res = await fetch(
    `/api/liveops/status?project_id=${encodeURIComponent(projectId)}`,
  );
  if (!res.ok) throw new Error(`Error ${res.status} al cargar estado Live-Ops`);
  return res.json();
}

export async function sendLiveOpsBroadcast(
  projectId: string,
  payload: { topic: string; message: string; dry_run: boolean; confirm: boolean },
): Promise<LiveOpsActionResult> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/liveops/broadcast`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function getLiveOpsDataStore(
  projectId: string,
  payload: { data_store_name: string; scope: string; entry_key: string; dry_run: boolean },
): Promise<LiveOpsActionResult> {
  const res = await fetch(
    `/api/projects/${encodeURIComponent(projectId)}/liveops/datastore/get`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    },
  );
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function setLiveOpsDataStore(
  projectId: string,
  payload: {
    data_store_name: string;
    scope: string;
    entry_key: string;
    value_json: string;
    dry_run: boolean;
    confirm: boolean;
  },
): Promise<LiveOpsActionResult> {
  const res = await fetch(
    `/api/projects/${encodeURIComponent(projectId)}/liveops/datastore/set`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    },
  );
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function applyLiveOpsRestriction(
  projectId: string,
  payload: {
    user_id: string;
    active: boolean;
    display_reason: string;
    private_reason: string;
    duration_seconds: number;
    dry_run: boolean;
    confirm: boolean;
  },
): Promise<LiveOpsActionResult> {
  const res = await fetch(
    `/api/projects/${encodeURIComponent(projectId)}/liveops/restrictions`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    },
  );
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function fetchSocialStatus(): Promise<SocialStatusResponse> {
  const res = await fetch('/api/social/status');
  if (!res.ok) throw new Error(`Error ${res.status} al cargar estado Social`);
  return res.json();
}

export async function getYouTubeOAuthUrl(projectId = ''): Promise<string> {
  const res = await fetch(
    `/api/social/oauth/youtube/start?format=json&project_id=${encodeURIComponent(projectId)}`,
  );
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  const data = (await res.json()) as { auth_url: string };
  return data.auth_url;
}

export async function getTikTokOAuthUrl(projectId = ''): Promise<string> {
  const res = await fetch(
    `/api/social/oauth/tiktok/start?format=json&project_id=${encodeURIComponent(projectId)}`,
  );
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  const data = (await res.json()) as { auth_url: string };
  return data.auth_url;
}

export async function updateSocialAccountProject(
  accountId: number,
  projectId: string,
): Promise<SocialAccount> {
  const res = await fetch(`/api/social/accounts/${accountId}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ project_id: projectId }),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function deleteSocialAccount(accountId: number): Promise<void> {
  const res = await fetch(`/api/social/accounts/${accountId}`, { method: 'DELETE' });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
}

export function uploadSocialMedia(
  kind: 'video' | 'thumbnail',
  file: File,
  onProgress?: (pct: number) => void,
): Promise<SocialMediaUploadResult> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', `/api/social/media?kind=${encodeURIComponent(kind)}`);
    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && onProgress) {
        onProgress(Math.round((ev.loaded / ev.total) * 100));
      }
    };
    xhr.onload = () => {
      try {
        const parsed = JSON.parse(xhr.responseText || '{}');
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(parsed as SocialMediaUploadResult);
        } else {
          reject(new Error(parsed.error || `Error HTTP ${xhr.status}`));
        }
      } catch {
        reject(new Error(`Error HTTP ${xhr.status}`));
      }
    };
    xhr.onerror = () => reject(new Error('Error de red al subir el archivo'));
    const form = new FormData();
    form.append('kind', kind);
    form.append('file', file);
    xhr.send(form);
  });
}

export async function fetchProjectMarketingMedia(
  projectId: string,
): Promise<{ project_id: string; files: ProjectMarketingFile[] }> {
  const res = await fetch(`/api/social/projects/${encodeURIComponent(projectId)}/media`);
  if (!res.ok) throw new Error(`Error ${res.status} al listar media de ${projectId}`);
  return res.json();
}

export async function fetchSocialPosts(
  projectId = '',
  platform = '',
  status = '',
): Promise<{ posts: SocialPost[] }> {
  const params = new URLSearchParams();
  if (projectId) params.set('project_id', projectId);
  if (platform) params.set('platform', platform);
  if (status) params.set('status', status);
  const res = await fetch(`/api/social/posts?${params.toString()}`);
  if (!res.ok) throw new Error(`Error ${res.status} al cargar publicaciones`);
  return res.json();
}

export async function createSocialPost(payload: CreateSocialPostRequest): Promise<SocialPost> {
  const res = await fetch('/api/social/posts', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function publishSocialPost(postId: number): Promise<void> {
  const res = await fetch(`/api/social/posts/${postId}/publish`, { method: 'POST' });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
}

export async function deleteSocialPost(postId: number): Promise<void> {
  const res = await fetch(`/api/social/posts/${postId}`, { method: 'DELETE' });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
}

export async function fetchAgentsOverview(): Promise<AgentsOverviewResponse> {
  const res = await fetch('/api/agents/overview');
  if (!res.ok) throw new Error(`Error ${res.status} al cargar estado de agentes`);
  return res.json();
}

export async function finishAgentRun(
  runId: number,
  status: 'completed' | 'failed' | 'blocked',
  summary = '',
): Promise<AgentRun> {
  const res = await fetch(`/api/agents/runs/${runId}/finish`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status, summary }),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function deleteAgentRun(runId: number): Promise<void> {
  const res = await fetch(`/api/agents/runs/${runId}`, { method: 'DELETE' });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
}

export async function fetchAgentsCLIStatus(): Promise<AgentsCLIStatusResponse> {
  const res = await fetch('/api/agents/cli-status');
  if (!res.ok) throw new Error(`Error ${res.status} al consultar agy CLI`);
  return res.json();
}

export async function controlRemoteDaemon(
  action: 'start' | 'stop',
): Promise<AgentsCLIStatusResponse> {
  const res = await fetch('/api/agents/remote-control', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action }),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function fetchAgentTasks(projectId = ''): Promise<{ tasks: AgentTask[] }> {
  const params = new URLSearchParams();
  if (projectId) params.set('project_id', projectId);
  const res = await fetch(`/api/agents/tasks?${params.toString()}`);
  if (!res.ok) throw new Error(`Error ${res.status} al cargar tareas`);
  return res.json();
}

export async function createAgentTask(payload: CreateAgentTaskRequest): Promise<AgentTask> {
  const res = await fetch('/api/agents/tasks', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
  return res.json();
}

export async function cancelAgentTask(taskId: number): Promise<void> {
  const res = await fetch(`/api/agents/tasks/${taskId}/cancel`, { method: 'POST' });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
}

export async function deleteAgentTask(taskId: number): Promise<void> {
  const res = await fetch(`/api/agents/tasks/${taskId}`, { method: 'DELETE' });
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Error ${res.status}`);
  }
}

export function useControlTowerWS(onEvent: (ev: WSEvent) => void) {
  const [connected, setConnected] = useState(false);
  const onEventRef = useRef(onEvent);
  onEventRef.current = onEvent;

  useEffect(() => {
    let ws: WebSocket | null = null;
    let reconnectTimer: number | undefined;
    let closedByCleanup = false;

    const connect = () => {
      if (closedByCleanup) return;
      const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      const url = `${proto}//${window.location.host}/ws`;
      ws = new WebSocket(url);

      ws.onopen = () => setConnected(true);
      ws.onclose = () => {
        setConnected(false);
        if (!closedByCleanup) {
          reconnectTimer = window.setTimeout(connect, 2500);
        }
      };
      ws.onerror = () => {
        ws?.close();
      };
      ws.onmessage = (msg) => {
        try {
          const parsed = JSON.parse(msg.data) as WSEvent;
          onEventRef.current(parsed);
        } catch {
          // ignore malformed messages
        }
      };
    };

    connect();

    return () => {
      closedByCleanup = true;
      if (reconnectTimer) window.clearTimeout(reconnectTimer);
      ws?.close();
    };
  }, []);

  return { connected };
}
