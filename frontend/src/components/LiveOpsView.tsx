import { useCallback, useEffect, useState } from 'react';
import {
  Ban,
  CheckCircle2,
  Database,
  Megaphone,
  Search,
  ShieldAlert,
  XCircle,
} from 'lucide-react';
import {
  applyLiveOpsRestriction,
  fetchLiveOpsStatus,
  getLiveOpsDataStore,
  sendLiveOpsBroadcast,
  setLiveOpsDataStore,
} from '../api';
import type { LiveOpsAudit, ProjectSummary } from '../types';

interface LiveOpsViewProps {
  projects: ProjectSummary[];
  refreshToken: number;
}

export function LiveOpsView({ projects, refreshToken }: LiveOpsViewProps) {
  const [projectId, setProjectId] = useState<string>(projects[0]?.id || '');
  const [dryRun, setDryRun] = useState<boolean>(true);
  const [keyConfigured, setKeyConfigured] = useState(false);
  const [audit, setAudit] = useState<LiveOpsAudit[]>([]);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  // Broadcast state
  const [topic, setTopic] = useState('global_event');
  const [broadcastMsg, setBroadcastMsg] = useState('{"event":"double_xp","minutes":30}');

  // DataStore state
  const [dsName, setDsName] = useState('PlayerData');
  const [dsScope, setDsScope] = useState('global');
  const [dsKey, setDsKey] = useState('player_1');
  const [dsValue, setDsValue] = useState('{"SchemaVersion":1,"Coins":1500}');
  const [dsOutput, setDsOutput] = useState<string>('');

  // Moderation state
  const [userId, setUserId] = useState('');
  const [restrictActive, setRestrictActive] = useState(true);
  const [displayReason, setDisplayReason] = useState('Violación de reglas competitivas');
  const [privateReason, setPrivateReason] = useState('Revisado en Control Tower');
  const [durationSec, setDurationSec] = useState(86400);

  useEffect(() => {
    if (!projectId && projects.length > 0) {
      setProjectId(projects[0].id);
    }
  }, [projectId, projects]);

  const loadAudit = useCallback(async () => {
    try {
      const res = await fetchLiveOpsStatus(projectId);
      setKeyConfigured(res.liveops_key_configured);
      setAudit(res.audit);
    } catch {
      // ignore transient errors
    }
  }, [projectId]);

  useEffect(() => {
    void loadAudit();
  }, [loadAudit, refreshToken]);

  const selectedProject = projects.find((p) => p.id === projectId);

  const confirmIfLive = (actionLabel: string): boolean => {
    if (dryRun) return true;
    return window.confirm(
      `¿Confirmas ejecutar "${actionLabel}" en LIVE Open Cloud sobre ${selectedProject?.name || projectId}?`,
    );
  };

  const handleBroadcast = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!projectId || !confirmIfLive(`Broadcast '${topic}'`)) return;
    setBusy(true);
    setFeedback(null);
    try {
      const res = await sendLiveOpsBroadcast(projectId, {
        topic,
        message: broadcastMsg,
        dry_run: dryRun,
        confirm: !dryRun,
      });
      setFeedback({ ok: true, text: res.message });
      await loadAudit();
    } catch (err) {
      setFeedback({
        ok: false,
        text: err instanceof Error ? err.message : 'Error en broadcast',
      });
      await loadAudit();
    } finally {
      setBusy(false);
    }
  };

  const handleDataStoreGet = async () => {
    if (!projectId || !confirmIfLive(`DataStore GET ${dsName}/${dsKey}`)) return;
    setBusy(true);
    setFeedback(null);
    try {
      const res = await getLiveOpsDataStore(projectId, {
        data_store_name: dsName,
        scope: dsScope,
        entry_key: dsKey,
        dry_run: dryRun,
      });
      setDsOutput(JSON.stringify(res.data, null, 2));
      setFeedback({ ok: true, text: res.message });
      await loadAudit();
    } catch (err) {
      setFeedback({
        ok: false,
        text: err instanceof Error ? err.message : 'Error leyendo DataStore',
      });
      await loadAudit();
    } finally {
      setBusy(false);
    }
  };

  const handleDataStoreSet = async () => {
    if (!projectId || !confirmIfLive(`DataStore SET ${dsName}/${dsKey}`)) return;
    setBusy(true);
    setFeedback(null);
    try {
      const res = await setLiveOpsDataStore(projectId, {
        data_store_name: dsName,
        scope: dsScope,
        entry_key: dsKey,
        value_json: dsValue,
        dry_run: dryRun,
        confirm: !dryRun,
      });
      setFeedback({ ok: true, text: res.message });
      await loadAudit();
    } catch (err) {
      setFeedback({
        ok: false,
        text: err instanceof Error ? err.message : 'Error escribiendo DataStore',
      });
      await loadAudit();
    } finally {
      setBusy(false);
    }
  };

  const handleRestriction = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!projectId || !confirmIfLive(`Restricción user:${userId}`)) return;
    setBusy(true);
    setFeedback(null);
    try {
      const res = await applyLiveOpsRestriction(projectId, {
        user_id: userId,
        active: restrictActive,
        display_reason: displayReason,
        private_reason: privateReason,
        duration_seconds: durationSec,
        dry_run: dryRun,
        confirm: !dryRun,
      });
      setFeedback({ ok: true, text: res.message });
      await loadAudit();
    } catch (err) {
      setFeedback({
        ok: false,
        text: err instanceof Error ? err.message : 'Error aplicando restricción',
      });
      await loadAudit();
    } finally {
      setBusy(false);
    }
  };

  const byteLen = new TextEncoder().encode(broadcastMsg).length;

  return (
    <div className="space-y-6">
      {/* Header & Target Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">
            Consola Live-Ops Multi-Juego (Open Cloud v2)
          </h2>
          <p className="text-xs text-zinc-400">
            MessagingService, DataStores v2 y User Restrictions con auditoría completa y modo Dry-Run seguro.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <select
            value={projectId}
            onChange={(e) => setProjectId(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs text-zinc-100"
          >
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>

          <label className="flex cursor-pointer items-center gap-2 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs">
            <input
              type="checkbox"
              checked={dryRun}
              onChange={(e) => setDryRun(e.target.checked)}
            />
            <span className={dryRun ? 'font-semibold text-cyan-300' : 'font-semibold text-amber-300'}>
              {dryRun ? 'Modo Dry-Run (Seguro)' : 'Modo LIVE (Open Cloud)'}
            </span>
          </label>
        </div>
      </div>

      {/* Status strip */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-zinc-800 bg-zinc-900/50 px-4 py-2.5 text-xs text-zinc-400">
        <div>
          Universe ID:{' '}
          <strong className="font-mono text-zinc-200">
            {selectedProject?.roblox_universe_id || 'No configurado'}
          </strong>
        </div>
        <div>
          <code className="text-zinc-200">ROBLOX_OPEN_CLOUD_KEY_LIVEOPS</code>:{' '}
          <strong className={keyConfigured ? 'text-emerald-300' : 'text-amber-300'}>
            {keyConfigured ? 'Configurada' : 'No configurada (usa Dry-Run)'}
          </strong>
        </div>
      </div>

      {feedback && (
        <div
          className={`rounded-xl border px-4 py-3 text-xs ${
            feedback.ok
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {feedback.text}
        </div>
      )}

      {/* 3 Modules */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        {/* MessagingService */}
        <form
          onSubmit={handleBroadcast}
          className="flex flex-col justify-between space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-xs"
        >
          <div className="space-y-3">
            <h3 className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
              <Megaphone className="h-4 w-4 text-indigo-400" />
              MessagingService Broadcast
            </h3>
            <div>
              <label className="mb-1 block text-zinc-400">Topic</label>
              <input
                required
                value={topic}
                onChange={(e) => setTopic(e.target.value)}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-zinc-100"
              />
            </div>
            <div>
              <div className="mb-1 flex justify-between text-zinc-400">
                <span>Payload / Mensaje</span>
                <span className={byteLen > 1024 ? 'text-rose-400' : 'text-zinc-500'}>
                  {byteLen}/1024 B
                </span>
              </div>
              <textarea
                required
                rows={4}
                value={broadcastMsg}
                onChange={(e) => setBroadcastMsg(e.target.value)}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </div>
          </div>

          <button
            type="submit"
            disabled={busy || byteLen > 1024}
            className="w-full rounded-lg bg-indigo-600 px-3 py-2 font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
          >
            {dryRun ? 'Simular Broadcast' : 'Enviar Broadcast Live'}
          </button>
        </form>

        {/* DataStores v2 */}
        <div className="flex flex-col justify-between space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-xs">
          <div className="space-y-2.5">
            <h3 className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
              <Database className="h-4 w-4 text-cyan-400" />
              DataStores v2 Inspector
            </h3>
            <div className="grid grid-cols-2 gap-2">
              <input
                value={dsName}
                onChange={(e) => setDsName(e.target.value)}
                placeholder="DataStore"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
              <input
                value={dsScope}
                onChange={(e) => setDsScope(e.target.value)}
                placeholder="Scope"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
            </div>
            <input
              value={dsKey}
              onChange={(e) => setDsKey(e.target.value)}
              placeholder="Entry Key (ej. player_1)"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
            />
            <textarea
              rows={3}
              value={dsValue}
              onChange={(e) => setDsValue(e.target.value)}
              placeholder="JSON para SET"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
            />
            {dsOutput && (
              <pre className="max-h-24 overflow-auto rounded border border-zinc-800 bg-zinc-950 p-2 font-mono text-[11px] text-cyan-200">
                {dsOutput}
              </pre>
            )}
          </div>

          <div className="grid grid-cols-2 gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={handleDataStoreGet}
              className="inline-flex items-center justify-center gap-1 rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 font-medium text-zinc-200 hover:border-cyan-500/50 disabled:opacity-50"
            >
              <Search className="h-3.5 w-3.5" />
              Inspeccionar
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={handleDataStoreSet}
              className="rounded-lg bg-cyan-600 px-3 py-2 font-semibold text-white hover:bg-cyan-500 disabled:opacity-50"
            >
              Guardar JSON
            </button>
          </div>
        </div>

        {/* User Restrictions */}
        <form
          onSubmit={handleRestriction}
          className="flex flex-col justify-between space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-xs"
        >
          <div className="space-y-2.5">
            <h3 className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
              <Ban className="h-4 w-4 text-rose-400" />
              Moderación (User Restrictions)
            </h3>
            <div className="grid grid-cols-2 gap-2">
              <input
                required
                pattern="^[0-9]+$"
                value={userId}
                onChange={(e) => setUserId(e.target.value)}
                placeholder="Roblox UserId"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
              <input
                type="number"
                min={0}
                value={durationSec}
                onChange={(e) => setDurationSec(Number(e.target.value))}
                placeholder="Duración (seg)"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
            </div>
            <input
              required={restrictActive}
              value={displayReason}
              onChange={(e) => setDisplayReason(e.target.value)}
              placeholder="Motivo visible al jugador"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100"
            />
            <input
              value={privateReason}
              onChange={(e) => setPrivateReason(e.target.value)}
              placeholder="Nota interna de moderación"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100"
            />
            <label className="flex items-center gap-2 text-zinc-300">
              <input
                type="checkbox"
                checked={restrictActive}
                onChange={(e) => setRestrictActive(e.target.checked)}
              />
              Activar restricción (desmarcar para levantar ban)
            </label>
          </div>

          <button
            type="submit"
            disabled={busy}
            className="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-rose-500/40 bg-rose-500/20 px-3 py-2 font-semibold text-rose-200 hover:bg-rose-500/30 disabled:opacity-50"
          >
            <ShieldAlert className="h-3.5 w-3.5" />
            {dryRun ? 'Simular Restricción' : 'Aplicar Restricción Live'}
          </button>
        </form>
      </div>

      {/* Audit Log */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
        <h3 className="mb-3 text-sm font-semibold text-zinc-100">
          Auditoría Live-Ops ({audit.length})
        </h3>
        {audit.length === 0 ? (
          <p className="text-xs text-zinc-500">
            No se ejecutaron operaciones Live-Ops aún.
          </p>
        ) : (
          <div className="max-h-64 space-y-1.5 overflow-y-auto pr-1">
            {audit.map((a) => (
              <div
                key={a.id}
                className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950/70 px-3 py-2 text-xs"
              >
                <div className="flex flex-wrap items-center gap-2">
                  {a.status === 'success' ? (
                    <CheckCircle2 className="h-3.5 w-3.5 text-emerald-400" />
                  ) : (
                    <XCircle className="h-3.5 w-3.5 text-rose-400" />
                  )}
                  <span className="font-mono font-semibold text-zinc-200">{a.action_type}</span>
                  <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[10px] text-zinc-300">
                    {a.target}
                  </span>
                  {a.dry_run && (
                    <span className="rounded bg-cyan-500/15 px-1.5 py-0.5 text-[10px] font-medium text-cyan-300">
                      dry-run
                    </span>
                  )}
                  <span className="text-zinc-400">{a.response_summary}</span>
                </div>
                <span className="text-[11px] text-zinc-500">
                  {new Date(a.executed_at).toLocaleString()}
                </span>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
