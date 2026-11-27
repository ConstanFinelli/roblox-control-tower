import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  BarChart3,
  Coins,
  Copy,
  Database,
  RefreshCw,
  Send,
  Sparkles,
  Trash2,
  Users,
} from 'lucide-react';
import {
  clearDemoAnalytics,
  fetchAnalytics,
  fetchTelemetry,
  sendTelemetryBatch,
  syncAnalytics,
} from '../api';
import type {
  AnalyticsDaily,
  AnalyticsSummary,
  ProjectSummary,
  TelemetryEvent,
} from '../types';

interface AnalyticsViewProps {
  projects: ProjectSummary[];
  refreshToken: number;
}

const LUAU_BATCH_SNIPPET = `--!strict
-- TelemetryBatcher.luau (ServerScriptService)
-- Respeta cuota HttpService (<500 req/min) enviando lotes cada 45s.
local HttpService = game:GetService("HttpService")
local Players = game:GetService("Players")

local ENDPOINT = "http://localhost:8090/api/telemetry/ingest"
local PROJECT_ID = "muta-run"
local queue: { { event_name: string, player_count: number, payload: { [string]: any } } } = {}

local function trackEvent(name: string, payload: { [string]: any })
	table.insert(queue, {
		event_name = name,
		player_count = #Players:GetPlayers(),
		payload = payload,
	})
end

task.spawn(function()
	while true do
		task.wait(45)
		if #queue > 0 then
			local batch = table.clone(queue)
			table.clear(queue)
			pcall(function()
				HttpService:PostAsync(ENDPOINT, HttpService:JSONEncode({
					project_id = PROJECT_ID,
					server_id = game.JobId ~= "" and game.JobId or "studio-local",
					events = batch,
				}), Enum.HttpContentType.ApplicationJson)
			end)
		end
	end
end)`;

export function AnalyticsView({ projects, refreshToken }: AnalyticsViewProps) {
  const [selectedProject, setSelectedProject] = useState<string>('all');
  const [days, setDays] = useState<number>(14);
  const [rows, setRows] = useState<AnalyticsDaily[]>([]);
  const [summary, setSummary] = useState<AnalyticsSummary>({
    total_dau: 0,
    avg_retention_d1: 0,
    avg_retention_d7: 0,
    total_revenue_robux: 0,
    days_count: 0,
  });
  const [keyConfigured, setKeyConfigured] = useState(false);
  const [hasDemoData, setHasDemoData] = useState(false);
  const [demoRowsCount, setDemoRowsCount] = useState(0);
  const [projectsWithUniverseID, setProjectsWithUniverseID] = useState(0);
  const [syncErrors, setSyncErrors] = useState<string[]>([]);
  const [telemetry, setTelemetry] = useState<TelemetryEvent[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null);
  const [copied, setCopied] = useState(false);

  const loadData = useCallback(async () => {
    try {
      const [anRes, telRes] = await Promise.all([
        fetchAnalytics(selectedProject, days),
        fetchTelemetry(selectedProject, 30),
      ]);
      setRows(anRes.rows);
      setSummary(anRes.summary);
      setKeyConfigured(anRes.analytics_key_configured);
      setHasDemoData(anRes.has_demo_data);
      setDemoRowsCount(anRes.demo_rows_count);
      setProjectsWithUniverseID(anRes.projects_with_universe_id);
      setTelemetry(telRes.events);
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : 'Error cargando analíticas',
      });
    }
  }, [selectedProject, days]);

  useEffect(() => {
    void loadData();
  }, [loadData, refreshToken]);

  // Aggregate by date when viewing "all"
  const dailySeries = useMemo(() => {
    const map = new Map<
      string,
      { date: string; dau: number; revenue: number; d1Sum: number; d7Sum: number; n: number }
    >();
    for (const r of rows) {
      const dateKey = r.metric_date.slice(0, 10);
      const cur = map.get(dateKey) || {
        date: dateKey,
        dau: 0,
        revenue: 0,
        d1Sum: 0,
        d7Sum: 0,
        n: 0,
      };
      cur.dau += r.dau;
      cur.revenue += r.revenue_robux;
      cur.d1Sum += r.retention_d1;
      cur.d7Sum += r.retention_d7;
      cur.n += 1;
      map.set(dateKey, cur);
    }
    return Array.from(map.values()).sort((a, b) => a.date.localeCompare(b.date));
  }, [rows]);

  const perGameBreakdown = useMemo(() => {
    const nameById = new Map(projects.map((p) => [p.id, p.name]));
    const map = new Map<
      string,
      {
        projectId: string;
        name: string;
        days: number;
        dau: number;
        d1Sum: number;
        d7Sum: number;
        revenue: number;
      }
    >();
    for (const r of rows) {
      const cur = map.get(r.project_id) || {
        projectId: r.project_id,
        name: nameById.get(r.project_id) || r.project_id,
        days: 0,
        dau: 0,
        d1Sum: 0,
        d7Sum: 0,
        revenue: 0,
      };
      cur.days += 1;
      cur.dau += r.dau;
      cur.d1Sum += r.retention_d1;
      cur.d7Sum += r.retention_d7;
      cur.revenue += r.revenue_robux;
      map.set(r.project_id, cur);
    }
    return Array.from(map.values()).sort((a, b) => b.dau - a.dau);
  }, [rows, projects]);

  const handleSync = async (mode: 'open-cloud' | 'seed-demo') => {
    setBusy(true);
    setMessage(null);
    setSyncErrors([]);
    try {
      const res = await syncAnalytics(mode, days);
      if (res.errors && res.errors.length > 0) {
        setSyncErrors(res.errors);
      }
      setMessage({
        ok: true,
        text:
          mode === 'seed-demo'
            ? `Generados ${res.rows_upserted} snapshots demo en SQLite.`
            : `Sincronización Open Cloud: ${res.projects_synced || 0} juego(s), ${res.rows_upserted} fila(s).`,
      });
      await loadData();
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : 'Error en sincronización',
      });
    } finally {
      setBusy(false);
    }
  };

  const handleClearDemo = async () => {
    setBusy(true);
    setMessage(null);
    try {
      const res = await clearDemoAnalytics();
      setMessage({
        ok: true,
        text: `Eliminados ${res.deleted} snapshot(s) demo de SQLite.`,
      });
      await loadData();
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : 'Error limpiando datos demo',
      });
    } finally {
      setBusy(false);
    }
  };

  const handleSendTestTelemetry = async () => {
    const target =
      selectedProject === 'all' ? projects[0]?.id || 'muta-run' : selectedProject;
    setBusy(true);
    try {
      const res = await sendTelemetryBatch({
        project_id: target,
        server_id: 'studio-smoke-01',
        events: [
          { event_name: 'run_completed', player_count: 14, payload: { distance: 1840, coins: 95 } },
          { event_name: 'mutation_fused', player_count: 14, payload: { hybrid: 'Plasma' } },
        ],
      });
      setMessage({
        ok: true,
        text: `Lote batch recibido (${res.accepted} eventos para ${target}).`,
      });
      await loadData();
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : 'Error enviando telemetría',
      });
    } finally {
      setBusy(false);
    }
  };

  const handleCopySnippet = async () => {
    await navigator.clipboard.writeText(LUAU_BATCH_SNIPPET);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1800);
  };

  return (
    <div className="space-y-6">
      {/* Header & Controls */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">
            Analíticas Open Cloud & Telemetría Multi-Juego
          </h2>
          <p className="text-xs text-zinc-400">
            Lectura exclusiva desde caché SQLite (<code className="text-indigo-300">analytics_daily</code>) + receptor batch cada 30–60s.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <select
            value={selectedProject}
            onChange={(e) => setSelectedProject(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs text-zinc-100"
          >
            <option value="all">Todos los juegos ({projects.length})</option>
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>

          <select
            value={days}
            onChange={(e) => setDays(Number(e.target.value))}
            className="rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs text-zinc-100"
          >
            <option value={7}>7 días</option>
            <option value={14}>14 días</option>
            <option value={30}>30 días</option>
          </select>

          <button
            type="button"
            disabled={busy}
            onClick={() => handleSync('seed-demo')}
            className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:border-indigo-500/50 disabled:opacity-50"
          >
            <Sparkles className="h-3.5 w-3.5 text-amber-300" />
            Generar Datos Demo
          </button>

          <button
            type="button"
            disabled={busy}
            onClick={() => handleSync('open-cloud')}
            className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${busy ? 'animate-spin' : ''}`} />
            Sync Open Cloud
          </button>
        </div>
      </div>

      {/* API Key indicator + Feedback */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-zinc-800 bg-zinc-900/50 px-4 py-2.5 text-xs">
        <span className="text-zinc-400">
          Estado llave{' '}
          <code className="text-zinc-200">ROBLOX_OPEN_CLOUD_KEY_ANALYTICS</code>:{' '}
          <strong className={keyConfigured ? 'text-emerald-300' : 'text-amber-300'}>
            {keyConfigured ? 'Configurada' : 'No configurada (usa Datos Demo en local)'}
          </strong>
          {' · '}
          Juegos con Universe ID:{' '}
          <strong className="text-zinc-200">
            {projectsWithUniverseID}/{projects.length}
          </strong>
        </span>
        <span className="font-mono text-[11px] text-zinc-500">
          Snapshots cacheados: {rows.length}
        </span>
      </div>

      {hasDemoData && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-xs text-amber-200">
          <div className="flex items-center gap-2">
            <AlertTriangle className="h-4 w-4 shrink-0 text-amber-400" />
            <span>
              <strong>DATOS DEMO (Simulados):</strong> hay {demoRowsCount} snapshot(s) de prueba
              en las gráficas.
            </span>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={handleClearDemo}
            className="inline-flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-zinc-950/60 px-2.5 py-1 text-xs font-medium text-amber-200 hover:bg-amber-500/20 disabled:opacity-50"
          >
            <Trash2 className="h-3.5 w-3.5" />
            Limpiar Demo
          </button>
        </div>
      )}

      {syncErrors.length > 0 && (
        <div className="space-y-1 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-xs text-amber-200">
          <div className="font-semibold">Errores parciales al sincronizar Open Cloud:</div>
          <ul className="list-disc pl-5 font-mono text-[11px]">
            {syncErrors.map((e, idx) => (
              <li key={idx}>{e}</li>
            ))}
          </ul>
        </div>
      )}

      {message && (
        <div
          className={`rounded-xl border px-4 py-3 text-xs ${
            message.ok
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {message.text}
        </div>
      )}

      {/* KPI Strip */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <KpiCard
          label="DAU Acumulado (Ventana)"
          value={summary.total_dau.toLocaleString()}
          icon={<Users className="h-4 w-4 text-indigo-400" />}
        />
        <KpiCard
          label="Retención D1 Promedio"
          value={`${summary.avg_retention_d1.toFixed(1)}%`}
          icon={<Activity className="h-4 w-4 text-emerald-400" />}
        />
        <KpiCard
          label="Retención D7 Promedio"
          value={`${summary.avg_retention_d7.toFixed(1)}%`}
          icon={<BarChart3 className="h-4 w-4 text-cyan-400" />}
        />
        <KpiCard
          label="Ingresos (Robux)"
          value={`R$ ${summary.total_revenue_robux.toLocaleString()}`}
          icon={<Coins className="h-4 w-4 text-amber-400" />}
        />
      </div>

      {/* Charts */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <AnalyticsBarChart
          title="DAU Diario (Usuarios Activos)"
          data={dailySeries.map((d) => ({ date: d.date, value: d.dau }))}
          barColor="#818cf8"
          valueFormatter={(v) => v.toLocaleString('es-AR')}
          unitLabel="DAU"
          emptyZeroNote="Sin usuarios activos registrados en esta ventana."
        />
        <AnalyticsBarChart
          title="Ingresos Diarios (Robux)"
          data={dailySeries.map((d) => ({ date: d.date, value: d.revenue }))}
          barColor="#34d399"
          valueFormatter={(v) => `R$ ${v.toLocaleString('es-AR')}`}
          unitLabel="Robux"
          emptyZeroNote="Sin ingresos registrados en esta ventana."
        />
      </div>

      {/* Per-game breakdown */}
      {perGameBreakdown.length > 0 && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <h3 className="mb-3 text-sm font-semibold text-zinc-100">
            Desglose por Juego ({perGameBreakdown.length})
          </h3>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-zinc-800 text-[11px] uppercase tracking-wider text-zinc-400">
                  <th className="pb-2 pr-4 font-medium">Juego</th>
                  <th className="pb-2 pr-4 text-right font-medium">Días</th>
                  <th className="pb-2 pr-4 text-right font-medium">DAU Total</th>
                  <th className="pb-2 pr-4 text-right font-medium">Retención D1</th>
                  <th className="pb-2 pr-4 text-right font-medium">Retención D7</th>
                  <th className="pb-2 text-right font-medium">Ingresos</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-800/70">
                {perGameBreakdown.map((g) => (
                  <tr key={g.projectId} className="hover:bg-zinc-950/50">
                    <td className="py-2 pr-4 font-medium text-zinc-100">{g.name}</td>
                    <td className="py-2 pr-4 text-right font-mono text-zinc-400">{g.days}</td>
                    <td className="py-2 pr-4 text-right font-mono text-indigo-300">
                      {g.dau.toLocaleString('es-AR')}
                    </td>
                    <td className="py-2 pr-4 text-right font-mono text-emerald-300">
                      {(g.d1Sum / g.days).toFixed(1)}%
                    </td>
                    <td className="py-2 pr-4 text-right font-mono text-cyan-300">
                      {(g.d7Sum / g.days).toFixed(1)}%
                    </td>
                    <td className="py-2 text-right font-mono text-amber-300">
                      R$ {g.revenue.toLocaleString('es-AR')}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* Telemetry Batch Section */}
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-12">
        <section className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 xl:col-span-7">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
              <Database className="h-4 w-4 text-cyan-400" />
              Eventos Batch Recibidos ({telemetry.length})
            </h3>
            <button
              type="button"
              disabled={busy}
              onClick={handleSendTestTelemetry}
              className="inline-flex items-center gap-1.5 rounded-lg border border-cyan-500/35 bg-cyan-500/10 px-2.5 py-1.5 text-xs font-medium text-cyan-200 hover:bg-cyan-500/20 disabled:opacity-50"
            >
              <Send className="h-3.5 w-3.5" />
              Enviar Lote de Prueba
            </button>
          </div>

          {telemetry.length === 0 ? (
            <p className="text-xs text-zinc-500">
              Aún no llegaron eventos a <code>POST /api/telemetry/ingest</code>.
            </p>
          ) : (
            <div className="max-h-64 space-y-1.5 overflow-y-auto pr-1">
              {telemetry.map((ev) => (
                <div
                  key={ev.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950/70 px-3 py-2 text-xs"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="rounded bg-indigo-500/15 px-1.5 py-0.5 font-mono text-[11px] text-indigo-300">
                      {ev.project_id}
                    </span>
                    <span className="font-mono font-semibold text-zinc-100">{ev.event_name}</span>
                    <span className="text-zinc-400">({ev.player_count} jug.)</span>
                    <span className="truncate font-mono text-[11px] text-zinc-500">
                      {ev.payload_json}
                    </span>
                  </div>
                  <span className="text-[11px] text-zinc-500">
                    {new Date(ev.received_at).toLocaleTimeString()}
                  </span>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 xl:col-span-5">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-zinc-100">
              Snippet Luau `HttpService` (Batching 45s)
            </h3>
            <button
              type="button"
              onClick={handleCopySnippet}
              className="inline-flex items-center gap-1 rounded border border-zinc-700 bg-zinc-950 px-2 py-1 text-[11px] text-zinc-300 hover:text-white"
            >
              <Copy className="h-3 w-3" />
              {copied ? 'Copiado' : 'Copiar'}
            </button>
          </div>
          <pre className="max-h-64 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px] leading-relaxed text-indigo-200">
            {LUAU_BATCH_SNIPPET}
          </pre>
        </section>
      </div>
    </div>
  );
}

function KpiCard({
  label,
  value,
  icon,
}: {
  label: string;
  value: string;
  icon: React.ReactNode;
}) {
  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="flex items-center justify-between text-xs text-zinc-400">
        <span>{label}</span>
        {icon}
      </div>
      <div className="mt-2 text-2xl font-bold tracking-tight text-zinc-100">{value}</div>
    </div>
  );
}

const shortDateFmt = new Intl.DateTimeFormat('es-AR', {
  day: '2-digit',
  month: 'short',
  timeZone: 'UTC',
});

const fullDateFmt = new Intl.DateTimeFormat('es-AR', {
  day: '2-digit',
  month: 'short',
  year: 'numeric',
  timeZone: 'UTC',
});

function parseUTCDate(iso: string): Date | null {
  const day = iso.slice(0, 10);
  const d = new Date(`${day}T00:00:00Z`);
  return Number.isNaN(d.getTime()) ? null : d;
}

function formatShortDate(iso: string): string {
  const d = parseUTCDate(iso);
  return d ? shortDateFmt.format(d).replace('.', '') : iso.slice(0, 10);
}

function formatFullDate(iso: string): string {
  const d = parseUTCDate(iso);
  return d ? fullDateFmt.format(d).replace('.', '') : iso.slice(0, 10);
}

function AnalyticsBarChart({
  title,
  data,
  barColor,
  valueFormatter,
  unitLabel,
  emptyZeroNote,
}: {
  title: string;
  data: { date: string; value: number }[];
  barColor: string;
  valueFormatter: (v: number) => string;
  unitLabel: string;
  emptyZeroNote: string;
}) {
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);

  const realMax = data.reduce((acc, d) => (d.value > acc ? d.value : acc), 0);
  const scaleMax = realMax > 0 ? realMax : 1;

  // Chart geometry inside SVG viewBox
  const width = 620;
  const height = 210;
  const padLeft = 44;
  const padRight = 14;
  const padTop = 22;
  const padBottom = 30;
  const plotW = width - padLeft - padRight;
  const plotH = height - padTop - padBottom;

  const yTicks =
    realMax > 0
      ? [
          { value: realMax, y: padTop },
          { value: Math.round(realMax / 2), y: padTop + plotH / 2 },
          { value: 0, y: padTop + plotH },
        ]
      : [{ value: 0, y: padTop + plotH }];

  const labelStep = data.length > 16 ? Math.ceil(data.length / 8) : 1;
  const hovered = hoveredIdx !== null ? data[hoveredIdx] : null;

  return (
    <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-zinc-100">{title}</h3>
        <div className="flex items-center gap-3 font-mono text-xs">
          {hovered ? (
            <span className="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-0.5 text-zinc-100">
              {formatFullDate(hovered.date)} ·{' '}
              <strong style={{ color: barColor }}>{valueFormatter(hovered.value)}</strong>{' '}
              <span className="text-zinc-500">{unitLabel}</span>
            </span>
          ) : (
            data.length > 0 && (
              <span className="text-zinc-400">Máx: {valueFormatter(realMax)}</span>
            )
          )}
        </div>
      </div>

      {data.length === 0 ? (
        <div className="flex h-48 items-center justify-center rounded-lg border border-dashed border-zinc-800 text-xs text-zinc-500">
          Sin datos aún. Pulsa "Sync Open Cloud" o "Generar Datos Demo".
        </div>
      ) : (
        <div className="relative">
          <svg
            viewBox={`0 0 ${width} ${height}`}
            className="h-52 w-full select-none overflow-visible"
            onMouseLeave={() => setHoveredIdx(null)}
          >
            {/* Horizontal gridlines + Y labels */}
            {yTicks.map((tick, i) => (
              <g key={`${tick.value}-${i}`}>
                <line
                  x1={padLeft}
                  x2={width - padRight}
                  y1={tick.y}
                  y2={tick.y}
                  stroke="#27272a"
                  strokeDasharray={tick.value === 0 ? undefined : '3 3'}
                />
                <text
                  x={padLeft - 8}
                  y={tick.y + 4}
                  textAnchor="end"
                  fill="#71717a"
                  fontSize={10}
                  fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
                >
                  {tick.value.toLocaleString('es-AR')}
                </text>
              </g>
            ))}

            {/* Bars + Value labels + X-axis date labels */}
            {data.map((pt, idx) => {
              const slotW = plotW / data.length;
              const barW = Math.min(44, Math.max(8, slotW * 0.55));
              const cx = padLeft + idx * slotW + slotW / 2;
              const x = cx - barW / 2;
              const isZero = pt.value <= 0;
              const barH = isZero ? 2 : Math.max(4, (pt.value / scaleMax) * plotH);
              const y = padTop + plotH - barH;
              const isHovered = hoveredIdx === idx;
              const showXLabel = idx % labelStep === 0 || idx === data.length - 1;

              return (
                <g
                  key={pt.date}
                  onMouseEnter={() => setHoveredIdx(idx)}
                  className="cursor-pointer"
                >
                  {/* Full-height invisible hover column */}
                  <rect
                    x={padLeft + idx * slotW}
                    y={padTop}
                    width={slotW}
                    height={plotH + padBottom}
                    fill={isHovered ? '#27272a' : 'transparent'}
                    fillOpacity={isHovered ? 0.35 : 0}
                    rx={4}
                  />

                  {/* Bar */}
                  <rect
                    x={x}
                    y={y}
                    width={barW}
                    height={barH}
                    rx={isZero ? 1 : 4}
                    fill={barColor}
                    fillOpacity={isZero ? 0.25 : isHovered ? 1 : 0.85}
                  />

                  {/* Value above bar */}
                  {(data.length <= 16 || isHovered) && (
                    <text
                      x={cx}
                      y={Math.max(12, y - 6)}
                      textAnchor="middle"
                      fill={isZero ? '#52525b' : isHovered ? '#fafafa' : '#a1a1aa'}
                      fontSize={10}
                      fontWeight={isHovered ? 600 : 400}
                      fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
                    >
                      {pt.value.toLocaleString('es-AR')}
                    </text>
                  )}

                  {/* X-axis formatted date */}
                  {showXLabel && (
                    <text
                      x={cx}
                      y={padTop + plotH + 18}
                      textAnchor="middle"
                      fill={isHovered ? '#e4e4e7' : '#71717a'}
                      fontSize={10}
                      fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
                    >
                      {formatShortDate(pt.date)}
                    </text>
                  )}
                </g>
              );
            })}
          </svg>

          {realMax === 0 && (
            <div className="mt-1 text-center text-[11px] text-zinc-500">{emptyZeroNote}</div>
          )}
        </div>
      )}
    </div>
  );
}
