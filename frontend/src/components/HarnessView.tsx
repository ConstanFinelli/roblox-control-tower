import { useEffect, useState } from 'react';
import {
  CheckCircle2,
  Diff,
  FolderPlus,
  GitBranch,
  GitCommit,
  Lock,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  UploadCloud,
  X,
} from 'lucide-react';
import {
  applyProjectSync,
  fetchHarnessStatus,
  fetchSyncPlan,
  scaffoldProject,
  syncAllProjects,
} from '../api';
import type {
  HarnessProjectStatus,
  ScaffoldResult,
  SyncAllResult,
  SyncApplyOptions,
  SyncApplyResult,
  SyncPlan,
} from '../types';

interface HarnessViewProps {
  onProjectsChanged: () => void;
}

export function HarnessView({ onProjectsChanged }: HarnessViewProps) {
  const [coreVersion, setCoreVersion] = useState('1.2.0');
  const [statuses, setStatuses] = useState<HarnessProjectStatus[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Diff modal & sync options state
  const [activePlan, setActivePlan] = useState<SyncPlan | null>(null);
  const [loadingPlan, setLoadingPlan] = useState(false);
  const [createBranch, setCreateBranch] = useState(false);
  const [autoCommit, setAutoCommit] = useState(true);
  const [autoPush, setAutoPush] = useState(false);
  const [syncingId, setSyncingId] = useState<string | null>(null);
  const [syncingAll, setSyncingAll] = useState(false);
  const [syncResult, setSyncResult] = useState<SyncApplyResult | null>(null);
  const [syncAllResult, setSyncAllResult] = useState<SyncAllResult | null>(null);

  // Scaffolder state
  const [slug, setSlug] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [genre, setGenre] = useState('');
  const [buildMode, setBuildMode] = useState<'code-only' | 'map-injection'>('code-only');
  const [initGit, setInitGit] = useState(true);
  const [runRojoBuild, setRunRojoBuild] = useState(true);
  const [includeCI, setIncludeCI] = useState(true);
  const [scaffolding, setScaffolding] = useState(false);
  const [scaffoldResult, setScaffoldResult] = useState<ScaffoldResult | null>(null);
  const [scaffoldError, setScaffoldError] = useState<string | null>(null);

  const loadStatus = async () => {
    setLoading(true);
    try {
      const res = await fetchHarnessStatus();
      setCoreVersion(res.core_version);
      setStatuses(res.projects);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error cargando estado del harness');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadStatus();
  }, []);

  const handleOpenDiff = async (projectId: string) => {
    setLoadingPlan(true);
    setSyncResult(null);
    try {
      const plan = await fetchSyncPlan(projectId);
      setActivePlan(plan);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error calculando diff');
    } finally {
      setLoadingPlan(false);
    }
  };

  const buildSyncOptions = (): SyncApplyOptions | null => {
    if (autoPush) {
      if (!autoCommit) {
        setError('Para hacer push automático debes activar también Auto-commit .agents/.');
        return null;
      }
      const ok = window.confirm(
        createBranch
          ? '¿Confirmas sincronizar .agents/, commitear en una nueva rama y hacer git push -u origin?'
          : '¿Confirmas sincronizar .agents/, commitear y ejecutar git push al remoto?',
      );
      if (!ok) return null;
    }
    return {
      create_branch: createBranch,
      auto_commit: autoCommit,
      auto_push: autoPush,
      confirm_push: autoPush,
    };
  };

  const handleApplySync = async (projectId: string) => {
    const opts = buildSyncOptions();
    if (!opts) return;
    setSyncingId(projectId);
    setError(null);
    setSyncAllResult(null);
    try {
      const res = await applyProjectSync(projectId, opts);
      setSyncResult(res);
      await loadStatus();
      onProjectsChanged();
      if (activePlan?.project_id === projectId) {
        const refreshed = await fetchSyncPlan(projectId);
        setActivePlan(refreshed);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error aplicando Template Sync');
    } finally {
      setSyncingId(null);
    }
  };

  const handleSyncAll = async () => {
    const opts = buildSyncOptions();
    if (!opts) return;
    setSyncingAll(true);
    setError(null);
    setSyncResult(null);
    try {
      const res = await syncAllProjects(opts);
      setSyncAllResult(res);
      await loadStatus();
      onProjectsChanged();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error en Sincronizar Todos');
    } finally {
      setSyncingAll(false);
    }
  };

  const handleScaffold = async (e: React.FormEvent) => {
    e.preventDefault();
    setScaffolding(true);
    setScaffoldError(null);
    setScaffoldResult(null);
    try {
      const res = await scaffoldProject({
        slug,
        display_name: displayName,
        genre,
        build_mode: buildMode,
        init_git: initGit,
        run_rojo_build: runRojoBuild,
        include_ci: includeCI,
      });
      setScaffoldResult(res);
      setSlug('');
      setDisplayName('');
      setGenre('');
      await loadStatus();
      onProjectsChanged();
    } catch (err) {
      setScaffoldError(err instanceof Error ? err.message : 'Error creando proyecto');
    } finally {
      setScaffolding(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">
            Gobierno del Harness & New Game Scaffolder
          </h2>
          <p className="text-xs text-zinc-400">
            Sincroniza agentes/reglas/skills desde{' '}
            <span className="font-mono text-indigo-300">harness-core v{coreVersion}</span> sin
            sobrescribir configuraciones ni código de cada juego.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {statuses.some((s) => s.added_count + s.modified_count > 0) && (
            <button
              type="button"
              disabled={syncingAll || loading}
              onClick={handleSyncAll}
              className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
            >
              <UploadCloud className={`h-3.5 w-3.5 ${syncingAll ? 'animate-pulse' : ''}`} />
              {syncingAll
                ? 'Sincronizando...'
                : `Sincronizar Todos (${statuses.filter((s) => s.added_count + s.modified_count > 0).length})`}
            </button>
          )}

          <button
            type="button"
            onClick={loadStatus}
            className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:bg-zinc-800"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            Recalcular Diffs
          </button>
        </div>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">
          {error}
        </div>
      )}

      {syncResult && (
        <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-200">
          Sync aplicado a <strong>{syncResult.project_id}</strong> (core v{syncResult.core_version}):{' '}
          {syncResult.updated_files?.length || 0} archivo(s) actualizados
          {syncResult.branch_created ? ` · rama ${syncResult.branch_created}` : ''}
          {syncResult.commit_sha ? ` · commit ${syncResult.commit_sha}` : ''}
          {syncResult.pushed ? ' · push OK' : ''}.
        </div>
      )}

      {syncAllResult && (
        <div className="space-y-1.5 rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-200">
          <div className="font-semibold">
            Sync masivo v{syncAllResult.core_version}: {syncAllResult.results.length} proyecto(s)
            actualizados
          </div>
          {syncAllResult.results.length > 0 && (
            <ul className="space-y-0.5 font-mono text-[11px]">
              {syncAllResult.results.map((r) => (
                <li key={r.project_id}>
                  ✓ {r.project_id}: {r.updated_files?.length || 0} archivos
                  {r.commit_sha ? ` · commit ${r.commit_sha}` : ''}
                  {r.pushed ? ' · push OK' : ''}
                </li>
              ))}
            </ul>
          )}
          {syncAllResult.errors && syncAllResult.errors.length > 0 && (
            <div className="rounded border border-rose-500/40 bg-rose-500/15 px-2.5 py-1.5 text-rose-200">
              Errores: {syncAllResult.errors.join(' | ')}
            </div>
          )}
        </div>
      )}

      <div className="grid grid-cols-1 gap-6 xl:grid-cols-12">
        {/* Template Sync Table */}
        <section className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 xl:col-span-7">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
              <ShieldCheck className="h-4 w-4 text-indigo-400" />
              Template Sync contra harness-core v{coreVersion}
            </h3>
            <div className="flex flex-wrap items-center gap-3 text-xs text-zinc-400">
              <label className="flex cursor-pointer items-center gap-1.5" title="Hace commit solo con los archivos de .agents/ actualizados">
                <input
                  type="checkbox"
                  checked={autoCommit}
                  onChange={(e) => {
                    setAutoCommit(e.target.checked);
                    if (!e.target.checked) setAutoPush(false);
                  }}
                  className="rounded border-zinc-700 bg-zinc-950 text-indigo-500"
                />
                <GitCommit className="h-3.5 w-3.5 text-emerald-400" />
                Auto-commit .agents/
              </label>

              <label className="flex cursor-pointer items-center gap-1.5" title="Ejecuta git push después del commit (pide confirmación)">
                <input
                  type="checkbox"
                  checked={autoPush}
                  disabled={!autoCommit}
                  onChange={(e) => setAutoPush(e.target.checked)}
                  className="rounded border-zinc-700 bg-zinc-950 text-indigo-500 disabled:opacity-40"
                />
                <UploadCloud className="h-3.5 w-3.5 text-cyan-400" />
                Push tras commit
              </label>

              <label className="flex cursor-pointer items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={createBranch}
                  onChange={(e) => setCreateBranch(e.target.checked)}
                  className="rounded border-zinc-700 bg-zinc-950 text-indigo-500"
                />
                <GitBranch className="h-3.5 w-3.5" />
                Crear rama Git
              </label>
            </div>
          </div>

          <div className="space-y-2">
            {statuses.map((st) => {
              const pendingChanges = st.added_count + st.modified_count;
              return (
                <div
                  key={st.project_id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950/70 px-3.5 py-2.5"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-zinc-100">{st.project_name}</span>
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[11px] text-zinc-300">
                        v{st.current_version} · {st.state_source}
                      </span>
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px]">
                      <span className="text-emerald-400">{st.unchanged_count} iguales</span>
                      {st.added_count > 0 && (
                        <span className="text-cyan-300">+{st.added_count} nuevos</span>
                      )}
                      {st.modified_count > 0 && (
                        <span className="text-amber-300">~{st.modified_count} distintos</span>
                      )}
                    </div>
                  </div>

                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={() => handleOpenDiff(st.project_id)}
                      className="inline-flex items-center gap-1 rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-200 hover:border-indigo-500/50"
                    >
                      <Diff className="h-3.5 w-3.5" />
                      Ver Diff
                    </button>

                    {pendingChanges > 0 ? (
                      <button
                        type="button"
                        disabled={syncingId === st.project_id}
                        onClick={() => handleApplySync(st.project_id)}
                        className="inline-flex items-center gap-1 rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
                      >
                        {syncingId === st.project_id ? 'Sincronizando...' : 'Sincronizar'}
                      </button>
                    ) : (
                      <span className="inline-flex items-center gap-1 rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-1 text-xs text-emerald-300">
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        Al día
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </section>

        {/* New Game Scaffolder */}
        <section className="space-y-4 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 xl:col-span-5">
          <div>
            <h3 className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
              <FolderPlus className="h-4 w-4 text-emerald-400" />
              New Game Scaffolder
            </h3>
            <p className="mt-0.5 text-xs text-zinc-400">
              Genera proyecto Rojo 7.7+ + Harness v1.2 previniendo las 7 trampas conocidas.
            </p>
          </div>

          <form onSubmit={handleScaffold} className="space-y-3 text-xs">
            <div>
              <label className="mb-1 block font-medium text-zinc-300">
                Slug de carpeta <span className="text-zinc-500">(ej. sky-forge)</span>
              </label>
              <input
                required
                value={slug}
                onChange={(e) => setSlug(e.target.value)}
                placeholder="sky-forge"
                pattern="^[a-z0-9][a-z0-9_-]*$"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <div>
              <label className="mb-1 block font-medium text-zinc-300">Nombre visible</label>
              <input
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder="Sky Forge"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 focus:border-indigo-500 focus:outline-none"
              />
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label className="mb-1 block font-medium text-zinc-300">Género</label>
                <input
                  value={genre}
                  onChange={(e) => setGenre(e.target.value)}
                  placeholder="Action Roguelite"
                  className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 focus:border-indigo-500 focus:outline-none"
                />
              </div>
              <div>
                <label className="mb-1 block font-medium text-zinc-300">Build Mode</label>
                <select
                  value={buildMode}
                  onChange={(e) =>
                    setBuildMode(e.target.value as 'code-only' | 'map-injection')
                  }
                  className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 focus:border-indigo-500 focus:outline-none"
                >
                  <option value="code-only">code-only (Procedural)</option>
                  <option value="map-injection">map-injection (Lune + base.rbxl)</option>
                </select>
              </div>
            </div>

            <div className="space-y-1.5 rounded-lg border border-zinc-800 bg-zinc-950/60 p-3">
              <label className="flex cursor-pointer items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={runRojoBuild}
                  onChange={(e) => setRunRojoBuild(e.target.checked)}
                />
                Verificar compilación inicial con <code className="text-indigo-300">rojo build</code>
              </label>
              <label className="flex cursor-pointer items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={includeCI}
                  onChange={(e) => setIncludeCI(e.target.checked)}
                />
                Incluir workflow GitHub Actions CI/CD
              </label>
              <label className="flex cursor-pointer items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={initGit}
                  onChange={(e) => setInitGit(e.target.checked)}
                />
                Inicializar repositorio Git local (commit inicial, sin push)
              </label>
            </div>

            {scaffoldError && (
              <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-rose-200">
                {scaffoldError}
              </div>
            )}

            <button
              type="submit"
              disabled={scaffolding}
              className="inline-flex w-full items-center justify-center gap-2 rounded-lg bg-emerald-600 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-500 disabled:opacity-50"
            >
              <Sparkles className="h-4 w-4" />
              {scaffolding ? 'Creando proyecto...' : 'Crear Proyecto Roblox v1.2'}
            </button>
          </form>

          {scaffoldResult && (
            <div className="space-y-1.5 rounded-lg border border-emerald-500/35 bg-emerald-500/10 p-3 text-xs text-emerald-200">
              <div className="font-semibold">
                Proyecto creado en <span className="font-mono">{scaffoldResult.local_path}</span>
              </div>
              <div>
                Archivos generados: {scaffoldResult.files_created.length} · Rojo Build:{' '}
                <strong className="uppercase">{scaffoldResult.rojo_build_status}</strong>
              </div>
              {scaffoldResult.rojo_build_output && (
                <div className="font-mono text-[11px] opacity-85">
                  {scaffoldResult.rojo_build_output}
                </div>
              )}
            </div>
          )}
        </section>
      </div>

      {/* Diff Inspector Modal */}
      {(activePlan || loadingPlan) && (
        <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/75 p-4 backdrop-blur-xs">
          <div className="flex max-h-[88vh] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-950 shadow-2xl">
            <div className="flex items-center justify-between border-b border-zinc-800 bg-zinc-900/70 px-5 py-3.5">
              <div>
                <h3 className="text-sm font-bold text-zinc-100">
                  {activePlan
                    ? `Diff de Template Sync · ${activePlan.project_name} (v${activePlan.current_version} → v${activePlan.core_version})`
                    : 'Calculando diff...'}
                </h3>
                {activePlan && (
                  <p className="mt-0.5 flex items-center gap-1.5 text-[11px] text-zinc-400">
                    <Lock className="h-3 w-3 text-emerald-400" />
                    Protegidos (nunca sobrescritos): {activePlan.protected_files.join(', ')}
                  </p>
                )}
              </div>
              <button
                type="button"
                onClick={() => setActivePlan(null)}
                className="rounded-lg border border-zinc-800 bg-zinc-900 p-1.5 text-zinc-400 hover:text-zinc-100"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="flex-1 space-y-3 overflow-y-auto p-5">
              {loadingPlan ? (
                <p className="text-xs text-zinc-400">Comparando hashes SHA-256...</p>
              ) : (
                activePlan?.files
                  .filter((f) => f.status !== 'unchanged')
                  .map((f) => (
                    <div
                      key={f.path}
                      className="overflow-hidden rounded-xl border border-zinc-800 bg-zinc-900/60"
                    >
                      <div className="flex items-center justify-between border-b border-zinc-800 px-3 py-2 text-xs">
                        <span className="font-mono text-zinc-200">{f.path}</span>
                        <span
                          className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${
                            f.status === 'added'
                              ? 'bg-cyan-500/15 text-cyan-300'
                              : 'bg-amber-500/15 text-amber-300'
                          }`}
                        >
                          {f.status}
                        </span>
                      </div>
                      {f.diff && (
                        <pre className="max-h-60 overflow-auto bg-zinc-950 p-3 font-mono text-[11px] leading-relaxed">
                          {f.diff.split('\n').map((line, idx) => (
                            <div
                              key={idx}
                              className={
                                line.startsWith('+ ')
                                  ? 'text-emerald-300'
                                  : line.startsWith('- ')
                                    ? 'text-rose-300'
                                    : 'text-zinc-500'
                              }
                            >
                              {line}
                            </div>
                          ))}
                        </pre>
                      )}
                    </div>
                  ))
              )}
              {activePlan &&
                activePlan.added_count === 0 &&
                activePlan.modified_count === 0 && (
                  <p className="text-xs text-emerald-300">
                    Todos los archivos sincronizables coinciden exactamente con harness-core.
                  </p>
                )}
            </div>

            {activePlan && (activePlan.added_count > 0 || activePlan.modified_count > 0) && (
              <div className="flex items-center justify-end gap-2 border-t border-zinc-800 bg-zinc-900/50 px-5 py-3">
                <button
                  type="button"
                  disabled={syncingId === activePlan.project_id}
                  onClick={() => handleApplySync(activePlan.project_id)}
                  className="rounded-lg bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
                >
                  {syncingId === activePlan.project_id
                    ? 'Aplicando...'
                    : `Aplicar Sync (${activePlan.added_count + activePlan.modified_count} archivos)`}
                </button>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
