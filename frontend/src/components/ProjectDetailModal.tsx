import { useEffect, useState } from 'react';
import Markdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import {
  BookOpen,
  CheckCircle2,
  FileCode2,
  FolderOpen,
  GitBranch,
  Globe,
  Image as ImageIcon,
  Layers,
  Save,
  X,
} from 'lucide-react';
import {
  assetUrl,
  fetchProjectDetail,
  fetchProjectDoc,
  updateProjectRobloxIDs,
} from '../api';
import type { DocEntry, ProjectDetail } from '../types';
import { ChecksBar } from './ChecksBar';
import { PhaseStepper } from './PhaseStepper';

interface ProjectDetailModalProps {
  projectId: string | null;
  onClose: () => void;
  onJumpToGate: (projectId: string) => void;
}

type DetailTab = 'overview' | 'qa' | 'docs';

export function ProjectDetailModal({
  projectId,
  onClose,
  onJumpToGate,
}: ProjectDetailModalProps) {
  const [detail, setDetail] = useState<ProjectDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [tab, setTab] = useState<DetailTab>('overview');
  const [selectedDoc, setSelectedDoc] = useState<DocEntry | null>(null);
  const [docContent, setDocContent] = useState('');
  const [loadingDoc, setLoadingDoc] = useState(false);
  const [universeId, setUniverseId] = useState('');
  const [stagingPlaceId, setStagingPlaceId] = useState('');
  const [prodPlaceId, setProdPlaceId] = useState('');
  const [savingIds, setSavingIds] = useState(false);
  const [idsFeedback, setIdsFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (!projectId) {
      setDetail(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setTab('overview');
    setIdsFeedback(null);
    fetchProjectDetail(projectId)
      .then((res) => {
        if (cancelled) return;
        setDetail(res);
        setUniverseId(res.roblox_universe_id || '');
        setStagingPlaceId(res.staging_place_id || '');
        setProdPlaceId(res.prod_place_id || '');
        if (res.docs.length > 0) {
          setSelectedDoc(res.docs[0]);
        } else {
          setSelectedDoc(null);
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [projectId]);

  useEffect(() => {
    if (!detail || !selectedDoc) {
      setDocContent('');
      return;
    }
    let cancelled = false;
    setLoadingDoc(true);
    fetchProjectDoc(detail.id, selectedDoc.path)
      .then((res) => {
        if (!cancelled) setDocContent(res.content);
      })
      .catch((err) => {
        if (!cancelled) setDocContent(`Error: ${String(err)}`);
      })
      .finally(() => {
        if (!cancelled) setLoadingDoc(false);
      });
    return () => {
      cancelled = true;
    };
  }, [detail?.id, selectedDoc?.path]);

  if (!projectId) return null;

  const handleSaveIDs = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!detail) return;
    setSavingIds(true);
    setIdsFeedback(null);
    try {
      const updated = await updateProjectRobloxIDs(detail.id, {
        universe_id: universeId,
        staging_place_id: stagingPlaceId,
        prod_place_id: prodPlaceId,
      });
      setDetail((prev) => (prev ? { ...prev, ...updated } : prev));
      setIdsFeedback({
        ok: true,
        text: 'IDs guardados en .agents/state.json y sincronizados.',
      });
    } catch (err) {
      setIdsFeedback({
        ok: false,
        text: err instanceof Error ? err.message : 'Error guardando IDs',
      });
    } finally {
      setSavingIds(false);
    }
  };

  return (
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/75 p-4 backdrop-blur-xs">
      <div className="flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-950 shadow-2xl">
        {/* Modal Header */}
        <div className="flex items-start justify-between gap-4 border-b border-zinc-800 bg-zinc-900/70 px-5 py-4">
          <div className="min-w-0">
            <div className="flex items-center gap-2.5">
              <h2 className="truncate text-lg font-bold text-zinc-100">
                {detail?.name || projectId}
              </h2>
              {detail && (
                <span className="rounded-full border border-zinc-700 bg-zinc-800 px-2 py-0.5 text-xs text-zinc-300">
                  Harness v{detail.harness_version} ({detail.state.state_source})
                </span>
              )}
            </div>
            {detail && (
              <p className="mt-1 flex items-center gap-2 truncate text-xs text-zinc-400">
                <FolderOpen className="h-3.5 w-3.5 shrink-0" />
                <span className="font-mono">{detail.local_path}</span>
              </p>
            )}
          </div>

          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-zinc-800 bg-zinc-900 p-1.5 text-zinc-400 hover:text-zinc-100"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Tabs */}
        <div className="flex items-center gap-2 border-b border-zinc-800 bg-zinc-900/40 px-5 py-2.5">
          <TabButton active={tab === 'overview'} onClick={() => setTab('overview')}>
            <Layers className="h-3.5 w-3.5" />
            Resumen & Checks
          </TabButton>
          <TabButton active={tab === 'qa'} onClick={() => setTab('qa')}>
            <ImageIcon className="h-3.5 w-3.5" />
            Gate & QA ({detail?.screenshots.length || 0})
          </TabButton>
          <TabButton active={tab === 'docs'} onClick={() => setTab('docs')}>
            <BookOpen className="h-3.5 w-3.5" />
            Docs Explorer ({detail?.docs.length || 0})
          </TabButton>
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto p-5">
          {loading || !detail ? (
            <div className="py-12 text-center text-sm text-zinc-400">
              Cargando detalles del proyecto...
            </div>
          ) : tab === 'overview' ? (
            <div className="space-y-5">
              <div className="rounded-xl border border-zinc-800 bg-zinc-900/50 p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div className="text-sm font-semibold text-zinc-200">
                    Iteración {detail.state.iteration} · {detail.state.phase_label || detail.state.phase}
                  </div>
                  {detail.state.pending_gate && (
                    <button
                      type="button"
                      onClick={() => onJumpToGate(detail.id)}
                      className="rounded-lg border border-amber-500/40 bg-amber-500/15 px-3 py-1 text-xs font-semibold text-amber-200 hover:bg-amber-500/25"
                    >
                      Ir a Gate: {detail.state.pending_gate} →
                    </button>
                  )}
                </div>
                <PhaseStepper phase={detail.state.phase} />
              </div>

              <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                <div className="rounded-xl border border-zinc-800 bg-zinc-900/50 p-4 space-y-3">
                  <h3 className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                    <CheckCircle2 className="h-3.5 w-3.5" />
                    Semáforo Técnico
                  </h3>
                  <ChecksBar checks={detail.state.checks} compact={false} />
                  <div className="pt-2 text-xs text-zinc-400">
                    Contratos congelados:{' '}
                    <strong className="text-zinc-200">
                      {detail.state.contracts_frozen ? 'Sí' : 'No'}
                    </strong>{' '}
                    · Schema v{detail.state.schema_version || 0}
                  </div>
                </div>

                <div className="rounded-xl border border-zinc-800 bg-zinc-900/50 p-4 space-y-2 text-xs">
                  <h3 className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                    <GitBranch className="h-3.5 w-3.5" />
                    Estado Git Local
                  </h3>
                  <div className="text-zinc-300">
                    Rama: <span className="font-mono text-indigo-300">{detail.state.git_branch || 'N/A'}</span>
                  </div>
                  <div className="text-zinc-300">
                    Working tree:{' '}
                    <span className={detail.state.git_dirty ? 'text-amber-300' : 'text-emerald-300'}>
                      {detail.state.git_dirty ? `${detail.state.dirty_files} archivo(s) sin commitear` : 'Limpio'}
                    </span>
                  </div>
                  <div className="text-zinc-300">
                    Commits locales pendientes de push:{' '}
                    <span className="font-mono text-zinc-100">{detail.state.unpushed_commits}</span>
                  </div>
                  {detail.state.last_commit_sha && (
                    <div className="truncate text-zinc-400">
                      Último commit:{' '}
                      <span className="font-mono text-zinc-200">{detail.state.last_commit_sha}</span>{' '}
                      {detail.state.last_commit_msg}
                    </div>
                  )}
                </div>
              </div>

              <div className="rounded-xl border border-zinc-800 bg-zinc-900/50 p-4">
                <h3 className="mb-2 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                  <FileCode2 className="h-3.5 w-3.5" />
                  Artefactos Activos
                </h3>
                <div className="grid grid-cols-1 gap-2 text-xs sm:grid-cols-2">
                  {Object.entries(detail.state.artifacts).map(([k, v]) => (
                    <div
                      key={k}
                      className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-950/70 px-3 py-2"
                    >
                      <span className="font-mono text-zinc-400">{k}</span>
                      <span className="truncate pl-2 font-mono text-zinc-200">{v || '—'}</span>
                    </div>
                  ))}
                </div>
              </div>

              <form
                onSubmit={handleSaveIDs}
                className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/50 p-4 text-xs"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                    <Globe className="h-3.5 w-3.5" />
                    Identificadores Roblox Open Cloud (.agents/state.json)
                  </h3>
                  <button
                    type="submit"
                    disabled={savingIds}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
                  >
                    <Save className="h-3.5 w-3.5" />
                    {savingIds ? 'Guardando...' : 'Guardar IDs'}
                  </button>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                  <div>
                    <label className="mb-1 block text-zinc-400">Universe ID</label>
                    <input
                      value={universeId}
                      onChange={(e) => setUniverseId(e.target.value)}
                      pattern="^([0-9]+)?$"
                      placeholder="10776639089"
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100 focus:border-indigo-500 focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-zinc-400">Staging Place ID</label>
                    <input
                      value={stagingPlaceId}
                      onChange={(e) => setStagingPlaceId(e.target.value)}
                      pattern="^([0-9]+)?$"
                      placeholder="10776639089"
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100 focus:border-indigo-500 focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-zinc-400">Prod Place ID</label>
                    <input
                      value={prodPlaceId}
                      onChange={(e) => setProdPlaceId(e.target.value)}
                      pattern="^([0-9]+)?$"
                      placeholder="10776639089"
                      className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100 focus:border-indigo-500 focus:outline-none"
                    />
                  </div>
                </div>

                {idsFeedback && (
                  <div
                    className={`rounded-lg border px-3 py-2 ${
                      idsFeedback.ok
                        ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
                        : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
                    }`}
                  >
                    {idsFeedback.text}
                  </div>
                )}
              </form>
            </div>
          ) : tab === 'qa' ? (
            <div className="space-y-5">
              <div>
                <h3 className="mb-2 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                  Capturas de Roblox Studio (docs/qa/)
                </h3>
                {detail.screenshots.length === 0 ? (
                  <p className="text-xs text-zinc-500">
                    No hay capturas de pantalla en docs/qa/ para este juego.
                  </p>
                ) : (
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                    {detail.screenshots.map((shot) => (
                      <a
                        key={shot.path}
                        href={assetUrl(detail.id, shot.path)}
                        target="_blank"
                        rel="noreferrer"
                        className="overflow-hidden rounded-xl border border-zinc-800 bg-zinc-900 hover:border-indigo-500/50"
                      >
                        <img
                          src={assetUrl(detail.id, shot.path)}
                          alt={shot.name}
                          className="h-44 w-full object-cover"
                        />
                        <div className="truncate px-3 py-2 font-mono text-xs text-zinc-300">
                          {shot.path}
                        </div>
                      </a>
                    ))}
                  </div>
                )}
              </div>

              <div>
                <h3 className="mb-2 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                  Historial de Gates ({detail.gate_history.length})
                </h3>
                {detail.gate_history.length === 0 ? (
                  <p className="text-xs text-zinc-500">Sin decisiones registradas aún.</p>
                ) : (
                  <div className="space-y-2">
                    {detail.gate_history.map((ev) => (
                      <div
                        key={ev.id}
                        className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-900/60 px-3 py-2 text-xs"
                      >
                        <div className="flex items-center gap-2">
                          <span
                            className={`rounded px-1.5 py-0.5 font-medium ${
                              ev.status === 'approved'
                                ? 'bg-emerald-500/15 text-emerald-300'
                                : 'bg-rose-500/15 text-rose-300'
                            }`}
                          >
                            {ev.status}
                          </span>
                          <span className="font-mono text-zinc-200">
                            Iter {ev.iteration} · {ev.gate_name}
                          </span>
                          {ev.notes && <span className="text-zinc-400">— {ev.notes}</span>}
                        </div>
                        <span className="text-zinc-500">
                          {ev.decided_at ? new Date(ev.decided_at).toLocaleString() : ''}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
              <div className="max-h-[60vh] space-y-1 overflow-y-auto pr-1 lg:col-span-4">
                {detail.docs.map((doc) => {
                  const active = selectedDoc?.path === doc.path;
                  return (
                    <button
                      key={doc.path}
                      type="button"
                      onClick={() => setSelectedDoc(doc)}
                      className={`flex w-full items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-left text-xs transition-colors ${
                        active
                          ? 'border-indigo-500/60 bg-indigo-500/15 text-indigo-200'
                          : 'border-zinc-800/70 bg-zinc-900/50 text-zinc-300 hover:border-zinc-700'
                      }`}
                    >
                      <span className="truncate font-mono">{doc.path.replace(/^docs\//, '')}</span>
                      <span className="shrink-0 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-400">
                        {doc.category}
                      </span>
                    </button>
                  );
                })}
              </div>

              <div className="max-h-[60vh] overflow-y-auto rounded-xl border border-zinc-800 bg-zinc-900/50 p-4 lg:col-span-8">
                {loadingDoc ? (
                  <p className="text-xs text-zinc-400">Cargando Markdown...</p>
                ) : docContent ? (
                  <div className="markdown-body">
                    <Markdown remarkPlugins={[remarkGfm]}>{docContent}</Markdown>
                  </div>
                ) : (
                  <p className="text-xs text-zinc-500">Selecciona un documento para leerlo.</p>
                )}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function TabButton({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
        active
          ? 'bg-indigo-600 text-white'
          : 'text-zinc-400 hover:bg-zinc-800 hover:text-zinc-200'
      }`}
    >
      {children}
    </button>
  );
}
