import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  Bot,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
  Copy,
  ListChecks,
  Loader2,
  Play,
  Power,
  RefreshCw,
  ShieldAlert,
  Smartphone,
  Square,
  SquareCheck,
  Terminal,
  Trash2,
  WifiOff,
  XCircle,
} from 'lucide-react';
import {
  cancelAgentTask,
  controlRemoteDaemon,
  createAgentTask,
  deleteAgentRun,
  deleteAgentTask,
  fetchAgentsCLIStatus,
  fetchAgentsOverview,
  fetchAgentTasks,
  finishAgentRun,
} from '../api';
import type {
  AgentsCLIStatusResponse,
  AgentsOverviewResponse,
  AgentTask,
  ProjectAgentStatus,
} from '../types';

const SKILL_PRESETS = [
  { value: '', label: 'Instrucción libre' },
  { value: '/game-plan', label: '/game-plan — Planificar iteración' },
  { value: '/build', label: '/build — Pipeline & Rojo build' },
  { value: '/playtest', label: '/playtest — Playtest & QA' },
  { value: '/mobile-audit', label: '/mobile-audit — Auditoría UI móvil' },
  { value: '/refactor-audit', label: '/refactor-audit — Escalabilidad' },
  { value: '/storefront-kit', label: '/storefront-kit — Storefront' },
  { value: '/promo-publish', label: '/promo-publish — Promo YouTube/TikTok' },
  { value: '/cloud-sync', label: '/cloud-sync — Open Cloud sync' },
  { value: '/report', label: '/report — Cierre de iteración' },
];

interface AgentsViewProps {
  refreshToken: number;
  onOpenGate: (projectId: string) => void;
  onOpenProject: (projectId: string) => void;
}

function formatRelative(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const diffSec = Math.max(0, Math.floor((Date.now() - d.getTime()) / 1000));
  if (diffSec < 60) return `hace ${diffSec}s`;
  if (diffSec < 3600) return `hace ${Math.floor(diffSec / 60)}m`;
  if (diffSec < 86400) return `hace ${Math.floor(diffSec / 3600)}h`;
  return `hace ${Math.floor(diffSec / 86400)}d`;
}

function formatDuration(startIso?: string, endIso?: string): string {
  if (!startIso) return '—';
  const start = new Date(startIso).getTime();
  const end = endIso ? new Date(endIso).getTime() : Date.now();
  if (Number.isNaN(start) || Number.isNaN(end) || end < start) return '—';
  const sec = Math.floor((end - start) / 1000);
  if (sec < 60) return `${sec}s`;
  const min = Math.floor(sec / 60);
  if (min < 60) return `${min}m ${sec % 60}s`;
  return `${Math.floor(min / 60)}h ${min % 60}m`;
}

export function AgentsView({ refreshToken, onOpenGate, onOpenProject }: AgentsViewProps) {
  const [data, setData] = useState<AgentsOverviewResponse | null>(null);
  const [cliStatus, setCliStatus] = useState<AgentsCLIStatusResponse | null>(null);
  const [tasks, setTasks] = useState<AgentTask[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [banner, setBanner] = useState<string | null>(null);
  const [expandedProject, setExpandedProject] = useState<string | null>(null);
  const [expandedTask, setExpandedTask] = useState<number | null>(null);
  const [showRemoteGuide, setShowRemoteGuide] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [filterProject, setFilterProject] = useState('');
  const [filterStatus, setFilterStatus] = useState('');
  const [remoteBusy, setRemoteBusy] = useState(false);

  // Task launcher form
  const [taskProjectId, setTaskProjectId] = useState('');
  const [taskSkill, setTaskSkill] = useState('/build');
  const [taskPrompt, setTaskPrompt] = useState('');
  const [taskMode, setTaskMode] = useState<'plan' | 'accept-edits' | 'auto'>('plan');
  const [taskModel, setTaskModel] = useState('');
  const [taskSandbox, setTaskSandbox] = useState(true);
  const [launching, setLaunching] = useState(false);

  const loadData = useCallback(async () => {
    try {
      const [overviewRes, tasksRes] = await Promise.all([
        fetchAgentsOverview(),
        fetchAgentTasks(),
      ]);
      setData(overviewRes);
      setTasks(tasksRes.tasks);
      if (overviewRes.projects.length > 0) {
        setTaskProjectId((curr) => curr || overviewRes.projects[0].project_id);
      }
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error cargando estado de agentes');
    } finally {
      setLoading(false);
    }
  }, []);

  const loadCLIStatus = useCallback(async () => {
    try {
      const st = await fetchAgentsCLIStatus();
      setCliStatus(st);
    } catch {
      // non-fatal
    }
  }, []);

  useEffect(() => {
    void loadData();
  }, [loadData, refreshToken]);

  useEffect(() => {
    void loadCLIStatus();
  }, [loadCLIStatus]);

  // Refresh relative timestamps & stale detection gently every 30s
  useEffect(() => {
    const id = window.setInterval(() => void loadData(), 30000);
    return () => window.clearInterval(id);
  }, [loadData]);

  const handleToggleRemote = async () => {
    if (!cliStatus?.installed) return;
    const action = cliStatus.remote_control_status === 'running' ? 'stop' : 'start';
    setRemoteBusy(true);
    setError(null);
    try {
      const st = await controlRemoteDaemon(action);
      setCliStatus(st);
      setBanner(`Remote Control ${action === 'start' ? 'iniciado' : 'detenido'}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No se pudo cambiar Remote Control');
    } finally {
      setRemoteBusy(false);
    }
  };

  const handleLaunchTask = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setBanner(null);
    if (!taskProjectId) {
      setError('Seleccioná un proyecto.');
      return;
    }
    if (!taskSkill && !taskPrompt.trim()) {
      setError('Elegí una skill o escribí instrucciones.');
      return;
    }
    setLaunching(true);
    try {
      const created = await createAgentTask({
        project_id: taskProjectId,
        skill: taskSkill,
        prompt: taskPrompt.trim(),
        mode: taskMode,
        model: taskModel.trim(),
        sandbox: taskSandbox,
      });
      setBanner(`Tarea #${created.id} iniciada en ${created.project_id}.`);
      setTaskPrompt('');
      setExpandedTask(created.id);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No se pudo lanzar la tarea');
    } finally {
      setLaunching(false);
    }
  };

  const handleCancelTask = async (id: number) => {
    try {
      await cancelAgentTask(id);
      setBanner(`Cancelando tarea #${id}...`);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No se pudo cancelar la tarea');
    }
  };

  const handleDeleteTask = async (id: number) => {
    try {
      await deleteAgentTask(id);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No se pudo eliminar la tarea');
    }
  };

  const filteredRuns = useMemo(() => {
    const all = data?.recent_runs || [];
    return all.filter((r) => {
      if (filterProject && r.project_id !== filterProject) return false;
      if (filterStatus && r.status !== filterStatus) return false;
      return true;
    });
  }, [data?.recent_runs, filterProject, filterStatus]);

  const handleFinish = async (runId: number, status: 'completed' | 'failed') => {
    try {
      await finishAgentRun(
        runId,
        status,
        status === 'completed' ? 'Cerrado manualmente desde Control Tower' : 'Marcado con error desde Control Tower',
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No se pudo actualizar el run');
    }
  };

  const handleDelete = async (runId: number) => {
    try {
      await deleteAgentRun(runId);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No se pudo eliminar el registro');
    }
  };

  const handleCopy = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(key);
      setTimeout(() => setCopiedId(null), 1600);
    } catch {
      // ignore
    }
  };

  if (loading) {
    return (
      <div className="py-12 text-center text-sm text-zinc-400">
        Cargando estado en vivo de agentes y proyectos...
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-bold text-zinc-100">Agentes, Hitos &amp; Ejecuciones</h2>
          <p className="text-xs text-zinc-400">
            Seguimiento en tiempo real del estado de cada agente (`running` / `blocked` / `stale` / `idle`), iteración actual e hitos de `docs/backlog.md`.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setShowRemoteGuide((v) => !v)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-indigo-500/40 bg-indigo-500/10 px-3 py-1.5 text-xs font-medium text-indigo-200 hover:bg-indigo-500/20"
          >
            <Smartphone className="h-3.5 w-3.5" />
            Control remoto
          </button>
          <button
            type="button"
            onClick={() => void loadData()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:bg-zinc-800"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            Actualizar
          </button>
        </div>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
          {error}
        </div>
      )}

      {banner && (
        <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200">
          {banner}
        </div>
      )}

      {/* Antigravity Account Quota & Remote Control */}
      {cliStatus && (
        <section className="grid gap-4 rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5 lg:grid-cols-12">
          <div className="space-y-2 lg:col-span-5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Power
                  className={`h-4 w-4 ${
                    cliStatus.remote_control_status === 'running'
                      ? 'text-emerald-400'
                      : 'text-zinc-500'
                  }`}
                />
                <h3 className="text-sm font-semibold text-zinc-100">
                  Cuenta Antigravity &amp; Remote Control
                </h3>
              </div>
              <button
                type="button"
                onClick={() => void loadCLIStatus()}
                className="text-[11px] text-indigo-300 hover:text-indigo-200"
              >
                Refrescar cuota
              </button>
            </div>
            <p className="font-mono text-[11px] text-zinc-500">
              CLI: {cliStatus.installed ? cliStatus.binary_path : 'No encontrado en PATH'}
            </p>
            <div className="flex flex-wrap items-center gap-2 pt-1">
              <span
                className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${
                  cliStatus.remote_control_status === 'running'
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-zinc-800 text-zinc-400'
                }`}
              >
                Remote Control:{' '}
                {cliStatus.remote_control_status === 'running' ? 'Activo' : 'Detenido'}
              </span>
              <button
                type="button"
                onClick={() => void handleToggleRemote()}
                disabled={!cliStatus.installed || remoteBusy}
                className={`rounded-lg px-2.5 py-1 text-[11px] font-semibold transition disabled:opacity-40 ${
                  cliStatus.remote_control_status === 'running'
                    ? 'border border-rose-500/40 bg-rose-500/15 text-rose-200 hover:bg-rose-500/25'
                    : 'bg-indigo-600 text-white hover:bg-indigo-500'
                }`}
              >
                {remoteBusy
                  ? 'Procesando...'
                  : cliStatus.remote_control_status === 'running'
                    ? 'Detener Remote'
                    : 'Iniciar Remote'}
              </button>
            </div>
          </div>

          <div className="grid gap-2.5 sm:grid-cols-2 lg:col-span-7">
            {cliStatus.quota.length > 0 ? (
              cliStatus.quota.map((q, idx) => {
                const pct = parseInt(q.remaining.replace(/[^0-9]/g, ''), 10) || 0;
                const barColor =
                  pct <= 20 ? 'bg-rose-500' : pct <= 45 ? 'bg-amber-500' : 'bg-emerald-500';
                return (
                  <div
                    key={idx}
                    className="rounded-xl border border-zinc-800 bg-zinc-950/80 px-3 py-2.5"
                  >
                    <div className="flex items-center justify-between gap-2 text-[11px]">
                      <span className="truncate font-semibold text-zinc-200">{q.group}</span>
                      <span className="font-mono font-semibold text-zinc-100">{q.remaining}</span>
                    </div>
                    <p className="text-[10px] text-zinc-500">{q.limit_name}</p>
                    <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-zinc-800">
                      <div className={`h-full rounded-full ${barColor}`} style={{ width: `${pct}%` }} />
                    </div>
                    {q.reset_at && (
                      <p className="mt-1 font-mono text-[10px] text-zinc-500">
                        Reset: {formatRelative(q.reset_at).replace('hace ', 'en/')} ({q.reset_at.slice(0, 10)})
                      </p>
                    )}
                  </div>
                );
              })
            ) : (
              <div className="col-span-2 rounded-xl border border-dashed border-zinc-800 bg-zinc-950/40 p-3 text-xs text-zinc-500">
                {cliStatus.quota_error || 'Cuotas no disponibles (verificá login en `agy`).'}
              </div>
            )}
          </div>
        </section>
      )}

      {/* Remote Control + Tailscale quick guide */}
      {showRemoteGuide && (
        <div className="rounded-2xl border border-indigo-500/30 bg-indigo-500/10 p-5 text-xs text-indigo-100">
          <h3 className="mb-2 text-sm font-semibold text-indigo-200">
            Cómo controlar Antigravity y Control Tower desde el celular / a distancia
          </h3>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-1.5">
              <p className="font-semibold text-zinc-100">1. Conversaciones en vivo (Antigravity Remote Control)</p>
              <p className="text-indigo-100/80">
                Desde tu terminal, iniciá el acceso remoto oficial de Antigravity para aprobar permisos y hablar con los agentes desde el navegador o celular:
              </p>
              <pre className="rounded-lg bg-zinc-950/80 p-2 font-mono text-[11px] text-zinc-200">
{`agy remote-control start
# o dentro de una sesión: /remote-control`}
              </pre>
            </div>
            <div className="space-y-1.5">
              <p className="font-semibold text-zinc-100">2. Acceso seguro a Control Tower (Tailscale)</p>
              <p className="text-indigo-100/80">
                No expongas el puerto <code>8090</code> directo a Internet (no tiene login). Instalá <strong>Tailscale</strong> en tu Mac y en tu celular y abrí <code>http://&lt;tu-ip-tailscale&gt;:8090</code>.
              </p>
            </div>
          </div>
        </div>
      )}

      {/* Summary KPIs */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <KpiCard
          label="Trabajando ahora"
          value={String(data?.running_count || 0)}
          icon={<Activity className="h-4 w-4 text-emerald-400" />}
          accent={data && data.running_count > 0 ? 'emerald' : 'zinc'}
        />
        <KpiCard
          label="Bloqueados / Gate"
          value={String(data?.blocked_count || 0)}
          icon={<ShieldAlert className="h-4 w-4 text-amber-400" />}
          accent={data && data.blocked_count > 0 ? 'amber' : 'zinc'}
        />
        <KpiCard
          label="Hitos completados"
          value={`${data?.milestones_done || 0} / ${data?.milestones_total || 0}`}
          icon={<ListChecks className="h-4 w-4 text-indigo-400" />}
          accent="indigo"
        />
        <KpiCard
          label="Proyectos con error"
          value={String(data?.failed_count || 0)}
          icon={<AlertTriangle className="h-4 w-4 text-rose-400" />}
          accent={data && data.failed_count > 0 ? 'rose' : 'zinc'}
        />
      </div>

      {/* Task Launcher + Live Logs */}
      <section className="grid gap-6 lg:grid-cols-12">
        <form
          onSubmit={handleLaunchTask}
          className="space-y-3 rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-5"
        >
          <div className="flex items-center gap-2">
            <Terminal className="h-4 w-4 text-indigo-400" />
            <h3 className="text-sm font-semibold text-zinc-100">Lanzar tarea con `agy`</h3>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Proyecto</label>
              <select
                value={taskProjectId}
                onChange={(e) => setTaskProjectId(e.target.value)}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-2 text-xs text-zinc-100"
                required
              >
                {(data?.projects || []).map((p) => (
                  <option key={p.project_id} value={p.project_id}>
                    {p.project_name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Modo de ejecución</label>
              <select
                value={taskMode}
                onChange={(e) =>
                  setTaskMode(e.target.value as 'plan' | 'accept-edits' | 'auto')
                }
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-2 text-xs text-zinc-100"
              >
                <option value="plan">plan (solo lectura / seguro)</option>
                <option value="accept-edits">accept-edits</option>
                <option value="auto">auto</option>
              </select>
            </div>
          </div>

          <div>
            <label className="mb-1 block text-xs text-zinc-400">Skill / Orden</label>
            <select
              value={taskSkill}
              onChange={(e) => setTaskSkill(e.target.value)}
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-2 text-xs text-zinc-100"
            >
              {SKILL_PRESETS.map((s) => (
                <option key={s.value} value={s.value}>
                  {s.label}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="mb-1 block text-xs text-zinc-400">
              Instrucciones adicionales {taskSkill ? '(opcional)' : '(requerido)'}
            </label>
            <textarea
              value={taskPrompt}
              onChange={(e) => setTaskPrompt(e.target.value)}
              rows={3}
              placeholder="Ej: Revisá si hay errores en el build y proponé un plan corto..."
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-zinc-100 placeholder:text-zinc-600"
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="mb-1 block text-xs text-zinc-400">Modelo (opcional)</label>
              <input
                type="text"
                value={taskModel}
                onChange={(e) => setTaskModel(e.target.value)}
                placeholder="default"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-xs text-zinc-100"
              />
            </div>
            <label className="flex items-end gap-2 pb-1.5 text-xs text-zinc-300">
              <input
                type="checkbox"
                checked={taskSandbox}
                onChange={(e) => setTaskSandbox(e.target.checked)}
                className="rounded border-zinc-700 bg-zinc-950"
              />
              Usar `--sandbox`
            </label>
          </div>

          <button
            type="submit"
            disabled={launching || !cliStatus?.installed}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-semibold text-white transition hover:bg-indigo-500 disabled:opacity-40"
          >
            {launching ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Play className="h-3.5 w-3.5" />
            )}
            Lanzar tarea en background
          </button>
        </form>

        <div className="space-y-3 rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-7">
          <h3 className="text-sm font-semibold text-zinc-100">
            Tareas Lanzadas &amp; Logs en Vivo ({tasks.length})
          </h3>
          {tasks.length === 0 ? (
            <div className="rounded-xl border border-dashed border-zinc-800 bg-zinc-950/40 py-10 text-center text-xs text-zinc-500">
              Todavía no lanzaste tareas desde la web.
            </div>
          ) : (
            <div className="space-y-2.5">
              {tasks.map((t) => {
                const isOpen = expandedTask === t.id;
                return (
                  <div
                    key={t.id}
                    className="rounded-xl border border-zinc-800 bg-zinc-950/80 p-3 text-xs"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex min-w-0 flex-wrap items-center gap-2">
                        <AgentStateBadge state={t.status === 'cancelled' ? 'failed' : t.status} />
                        <span className="font-semibold text-zinc-200">{t.project_id}</span>
                        <span className="font-mono text-[10px] text-zinc-400">
                          #{t.id} · {t.mode}
                          {t.sandbox ? ' · sandbox' : ''}
                        </span>
                      </div>
                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          onClick={() => setExpandedTask(isOpen ? null : t.id)}
                          className="rounded border border-zinc-800 px-2 py-0.5 text-[10px] text-zinc-300 hover:border-indigo-500"
                        >
                          {isOpen ? 'Ocultar log' : 'Ver log'}
                        </button>
                        {t.status === 'running' && (
                          <button
                            type="button"
                            onClick={() => void handleCancelTask(t.id)}
                            className="inline-flex items-center gap-1 rounded border border-rose-500/40 bg-rose-500/15 px-2 py-0.5 text-[10px] font-medium text-rose-200 hover:bg-rose-500/25"
                          >
                            <Square className="h-2.5 w-2.5" />
                            Cancelar
                          </button>
                        )}
                        {t.status !== 'running' && (
                          <button
                            type="button"
                            onClick={() => void handleDeleteTask(t.id)}
                            className="rounded p-1 text-zinc-500 hover:text-rose-300"
                            title="Eliminar tarea"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        )}
                      </div>
                    </div>
                    <p className="mt-1 truncate font-mono text-[11px] text-indigo-300">
                      {t.prompt}
                    </p>
                    {t.error_message && (
                      <p className="mt-1 text-[11px] text-rose-300">{t.error_message}</p>
                    )}
                    {isOpen && (
                      <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap rounded-lg border border-zinc-800 bg-black/60 p-2.5 font-mono text-[11px] text-zinc-300">
                        {t.output_log || (t.status === 'running' ? 'Esperando salida de agy...' : '(sin salida)')}
                      </pre>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </section>

      {/* Per-project cards */}
      <section className="grid gap-4 md:grid-cols-2">
        {(data?.projects || []).map((proj) => (
          <ProjectAgentCard
            key={proj.project_id}
            proj={proj}
            expanded={expandedProject === proj.project_id}
            onToggleExpand={() =>
              setExpandedProject((curr) => (curr === proj.project_id ? null : proj.project_id))
            }
            onOpenGate={() => onOpenGate(proj.project_id)}
            onOpenProject={() => onOpenProject(proj.project_id)}
            onFinish={handleFinish}
            onCopyHeartbeat={(cmd) => void handleCopy(`hb-${proj.project_id}`, cmd)}
            copied={copiedId === `hb-${proj.project_id}`}
          />
        ))}
      </section>

      {/* Run History */}
      <section className="space-y-4 rounded-2xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Bot className="h-4 w-4 text-indigo-400" />
            <h3 className="text-sm font-semibold text-zinc-100">
              Historial de Ejecuciones (`agent_runs`: {filteredRuns.length})
            </h3>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <select
              value={filterProject}
              onChange={(e) => setFilterProject(e.target.value)}
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1 text-xs text-zinc-200"
            >
              <option value="">Todos los juegos</option>
              {(data?.projects || []).map((p) => (
                <option key={p.project_id} value={p.project_id}>
                  {p.project_name}
                </option>
              ))}
            </select>
            <select
              value={filterStatus}
              onChange={(e) => setFilterStatus(e.target.value)}
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1 text-xs text-zinc-200"
            >
              <option value="">Todos los estados</option>
              <option value="running">Trabajando</option>
              <option value="blocked">Bloqueado</option>
              <option value="completed">Completado</option>
              <option value="failed">Error</option>
            </select>
          </div>
        </div>

        {filteredRuns.length === 0 ? (
          <div className="rounded-xl border border-dashed border-zinc-800 bg-zinc-950/50 py-10 text-center text-xs text-zinc-500">
            Aún no llegaron heartbeats. Cuando sincronices el harness v2.4 o ejecutes{' '}
            <code>lune run .agents/scripts/state.luau heartbeat ...</code>, aparecerán acá en vivo.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-zinc-800 text-[11px] uppercase text-zinc-500">
                  <th className="py-2 pr-3">Estado</th>
                  <th className="py-2 pr-3">Proyecto</th>
                  <th className="py-2 pr-3">Agente / Skill</th>
                  <th className="py-2 pr-3">Iter.</th>
                  <th className="py-2 pr-3">Resumen</th>
                  <th className="py-2 pr-3">Duración</th>
                  <th className="py-2 pr-3">Último ping</th>
                  <th className="py-2 text-right">Acciones</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-800/70">
                {filteredRuns.map((run) => (
                  <tr key={run.id} className="hover:bg-zinc-950/60">
                    <td className="py-2.5 pr-3">
                      <AgentStateBadge state={run.stale ? 'stale' : run.status} />
                    </td>
                    <td className="py-2.5 pr-3 font-medium text-zinc-200">{run.project_id}</td>
                    <td className="py-2.5 pr-3 font-mono text-[11px] text-zinc-300">
                      {run.agent_role || 'agente'}
                      {run.skill ? <span className="text-indigo-300"> · {run.skill}</span> : null}
                    </td>
                    <td className="py-2.5 pr-3 text-zinc-400">#{run.iteration}</td>
                    <td className="max-w-xs truncate py-2.5 pr-3 text-zinc-400" title={run.summary}>
                      {run.milestone ? `[${run.milestone}] ` : ''}
                      {run.summary || '—'}
                    </td>
                    <td className="py-2.5 pr-3 font-mono text-[11px] text-zinc-400">
                      {formatDuration(run.started_at, run.finished_at)}
                    </td>
                    <td className="py-2.5 pr-3 text-zinc-500">{formatRelative(run.heartbeat_at)}</td>
                    <td className="py-2.5 text-right">
                      <div className="inline-flex items-center gap-1">
                        {(run.status === 'running' || run.status === 'blocked') && (
                          <>
                            <button
                              type="button"
                              onClick={() => void handleFinish(run.id, 'completed')}
                              className="rounded p-1 text-zinc-400 hover:bg-emerald-500/15 hover:text-emerald-300"
                              title="Marcar completado"
                            >
                              <SquareCheck className="h-3.5 w-3.5" />
                            </button>
                            <button
                              type="button"
                              onClick={() => void handleFinish(run.id, 'failed')}
                              className="rounded p-1 text-zinc-400 hover:bg-rose-500/15 hover:text-rose-300"
                              title="Marcar con error"
                            >
                              <XCircle className="h-3.5 w-3.5" />
                            </button>
                          </>
                        )}
                        <button
                          type="button"
                          onClick={() => void handleDelete(run.id)}
                          className="rounded p-1 text-zinc-500 hover:bg-zinc-800 hover:text-rose-300"
                          title="Eliminar log"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}

function ProjectAgentCard({
  proj,
  expanded,
  onToggleExpand,
  onOpenGate,
  onOpenProject,
  onFinish,
  onCopyHeartbeat,
  copied,
}: {
  proj: ProjectAgentStatus;
  expanded: boolean;
  onToggleExpand: () => void;
  onOpenGate: () => void;
  onOpenProject: () => void;
  onFinish: (runId: number, status: 'completed' | 'failed') => Promise<void>;
  onCopyHeartbeat: (cmd: string) => void;
  copied: boolean;
}) {
  const pct =
    proj.milestones_total > 0
      ? Math.round((proj.milestones_done / proj.milestones_total) * 100)
      : 0;
  const hbCmd = `lune run .agents/scripts/state.luau heartbeat --project=${proj.project_id} --agent=tech-lead --skill=/build --status=running --summary="Trabajando en iteración ${proj.iteration}"`;

  return (
    <div className="space-y-3 rounded-2xl border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={onOpenProject}
              className="truncate text-sm font-bold text-zinc-100 hover:text-indigo-300"
            >
              {proj.project_name}
            </button>
            <AgentStateBadge state={proj.agent_state} />
          </div>
          <p className="mt-0.5 text-[11px] text-zinc-400">
            Iteración <strong>#{proj.iteration}</strong> ·{' '}
            {proj.phase_label || proj.phase || 'Sin fase'}
            {proj.updated_by_skill ? (
              <span className="font-mono text-zinc-500"> · {proj.updated_by_skill}</span>
            ) : null}
          </p>
        </div>

        {proj.pending_gate && (
          <button
            type="button"
            onClick={onOpenGate}
            className="rounded-lg border border-amber-500/40 bg-amber-500/15 px-2.5 py-1 text-[11px] font-semibold text-amber-200 hover:bg-amber-500/25"
          >
            Gate: {proj.pending_gate}
          </button>
        )}
      </div>

      {/* Active / latest run info */}
      {proj.last_run ? (
        <div className="rounded-xl border border-zinc-800 bg-zinc-950/80 px-3 py-2.5 text-xs">
          <div className="flex items-center justify-between gap-2">
            <span className="font-mono text-[11px] text-indigo-300">
              {proj.last_run.agent_role || 'agente'}
              {proj.last_run.skill ? ` · ${proj.last_run.skill}` : ''}
            </span>
            <span className="inline-flex items-center gap-1 text-[10px] text-zinc-500">
              <Clock className="h-3 w-3" />
              {formatRelative(proj.last_run.heartbeat_at)}
            </span>
          </div>
          {proj.last_run.summary && (
            <p className="mt-1 text-zinc-300">{proj.last_run.summary}</p>
          )}
          {proj.active_run && (
            <div className="mt-2 flex items-center gap-2">
              <button
                type="button"
                onClick={() => void onFinish(proj.active_run!.id, 'completed')}
                className="rounded border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-medium text-emerald-300 hover:bg-emerald-500/20"
              >
                Marcar terminado
              </button>
              <button
                type="button"
                onClick={() => void onFinish(proj.active_run!.id, 'failed')}
                className="rounded border border-rose-500/30 bg-rose-500/10 px-2 py-0.5 text-[10px] font-medium text-rose-300 hover:bg-rose-500/20"
              >
                Marcar error
              </button>
            </div>
          )}
        </div>
      ) : (
        <div className="flex items-center justify-between rounded-xl border border-dashed border-zinc-800 bg-zinc-950/40 px-3 py-2 text-[11px] text-zinc-500">
          <span>Sin ejecuciones reportadas aún.</span>
          <button
            type="button"
            onClick={() => onCopyHeartbeat(hbCmd)}
            className="inline-flex items-center gap-1 text-zinc-400 hover:text-indigo-300"
          >
            <Copy className="h-3 w-3" />
            {copied ? 'Copiado' : 'Copiar heartbeat'}
          </button>
        </div>
      )}

      {/* Backlog Milestones */}
      <div className="space-y-1.5">
        <div className="flex items-center justify-between text-[11px]">
          <span className="text-zinc-400">
            Hitos (`docs/backlog.md`):{' '}
            <strong className="text-zinc-200">
              {proj.milestones_done}/{proj.milestones_total}
            </strong>
          </span>
          {proj.milestones_total > 0 && (
            <button
              type="button"
              onClick={onToggleExpand}
              className="inline-flex items-center gap-0.5 text-indigo-300 hover:text-indigo-200"
            >
              {expanded ? 'Ocultar' : 'Ver hitos'}
              {expanded ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
            </button>
          )}
        </div>
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-zinc-800">
          <div
            className="h-full rounded-full bg-indigo-500 transition-all"
            style={{ width: `${pct}%` }}
          />
        </div>

        {expanded && proj.milestones.length > 0 && (
          <ul className="mt-2 max-h-48 space-y-1 overflow-y-auto rounded-lg border border-zinc-800 bg-zinc-950/80 p-2.5 text-[11px]">
            {proj.milestones.map((m, idx) => (
              <li key={idx} className="flex items-start gap-2">
                {m.done ? (
                  <CheckCircle2 className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-400" />
                ) : (
                  <span className="mt-1 h-3 w-3 shrink-0 rounded-sm border border-zinc-600" />
                )}
                <span className={m.done ? 'text-zinc-500 line-through' : 'text-zinc-300'}>
                  {m.section ? <em className="mr-1 text-zinc-500">[{m.section}]</em> : null}
                  {m.text}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function KpiCard({
  label,
  value,
  icon,
  accent,
}: {
  label: string;
  value: string;
  icon: React.ReactNode;
  accent: 'emerald' | 'amber' | 'indigo' | 'rose' | 'zinc';
}) {
  const borderClass = {
    emerald: 'border-emerald-500/30',
    amber: 'border-amber-500/30',
    indigo: 'border-indigo-500/30',
    rose: 'border-rose-500/30',
    zinc: 'border-zinc-800',
  }[accent];

  return (
    <div className={`rounded-2xl border ${borderClass} bg-zinc-900/60 p-4`}>
      <div className="flex items-center justify-between">
        <span className="text-xs text-zinc-400">{label}</span>
        {icon}
      </div>
      <p className="mt-2 text-2xl font-bold tracking-tight text-zinc-100">{value}</p>
    </div>
  );
}

function AgentStateBadge({ state }: { state: string }) {
  switch (state) {
    case 'running':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
          <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-400" />
          Trabajando
        </span>
      );
    case 'stale':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-orange-500/15 px-2 py-0.5 text-[10px] font-semibold text-orange-300">
          <WifiOff className="h-3 w-3" />
          Sin señal
        </span>
      );
    case 'blocked':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-300">
          <ShieldAlert className="h-3 w-3" />
          Bloqueado / Gate
        </span>
      );
    case 'failed':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-rose-500/15 px-2 py-0.5 text-[10px] font-semibold text-rose-300">
          <AlertTriangle className="h-3 w-3" />
          Error
        </span>
      );
    case 'completed':
      return (
        <span className="inline-flex items-center gap-1 rounded-full bg-indigo-500/15 px-2 py-0.5 text-[10px] font-semibold text-indigo-300">
          <CheckCircle2 className="h-3 w-3" />
          Completado
        </span>
      );
    default:
      return (
        <span className="rounded-full bg-zinc-800 px-2 py-0.5 text-[10px] font-semibold text-zinc-400">
          En espera
        </span>
      );
  }
}
