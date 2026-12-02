import { useEffect, useMemo, useState } from 'react';
import Markdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import {
  CheckCircle2,
  FileText,
  History,
  Image as ImageIcon,
  ShieldAlert,
  X,
  XCircle,
} from 'lucide-react';
import { assetUrl, fetchProjectDoc, submitGateDecision } from '../api';
import type { GateEvent, GateInboxItem } from '../types';
import { ChecksBar } from './ChecksBar';

interface GateInboxViewProps {
  items: GateInboxItem[];
  history: GateEvent[];
  initialProjectId?: string | null;
  onDecisionSubmitted: () => void;
}

export function GateInboxView({
  items,
  history,
  initialProjectId,
  onDecisionSubmitted,
}: GateInboxViewProps) {
  const [selectedId, setSelectedId] = useState<string | null>(initialProjectId || null);
  const [showHistory, setShowHistory] = useState(false);
  const [activeArtifactPath, setActiveArtifactPath] = useState<string | null>(null);
  const [docContent, setDocContent] = useState<string>('');
  const [loadingDoc, setLoadingDoc] = useState(false);
  const [notes, setNotes] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);

  useEffect(() => {
    if (initialProjectId) {
      setSelectedId(initialProjectId);
    }
  }, [initialProjectId]);

  const selectedItem = useMemo(() => {
    if (items.length === 0) return null;
    return items.find((i) => i.project_id === selectedId) || items[0];
  }, [items, selectedId]);

  const artifactTabs = useMemo(() => {
    if (!selectedItem) return [];
    const { artifacts } = selectedItem;
    const list: { label: string; path: string }[] = [];
    if (artifacts.plan) list.push({ label: 'Plan', path: artifacts.plan });
    if (artifacts.interfaces) list.push({ label: 'Interfaces', path: artifacts.interfaces });
    if (artifacts.map_layout) list.push({ label: 'Map Layout', path: artifacts.map_layout });
    if (artifacts.asset_manifest) {
      list.push({ label: 'Asset Manifest', path: artifacts.asset_manifest });
    }
    if (artifacts.asset_pipeline) {
      list.push({ label: 'Asset Pipeline', path: artifacts.asset_pipeline });
    }
    if (artifacts.build_report) list.push({ label: 'Build Report', path: artifacts.build_report });
    if (artifacts.mobile_audit) list.push({ label: 'Mobile Audit', path: artifacts.mobile_audit });
    if (artifacts.playtest_report) list.push({ label: 'Playtest', path: artifacts.playtest_report });
    if (artifacts.iteration_report) {
      list.push({ label: 'Cierre Iteración', path: artifacts.iteration_report });
    }
    return list;
  }, [selectedItem]);

  useEffect(() => {
    if (!selectedItem || artifactTabs.length === 0) {
      setActiveArtifactPath(null);
      setDocContent('');
      return;
    }
    // Pick the most relevant artifact for the gate name.
    const preferredOrder: Record<string, string[]> = {
      planning: ['Plan'],
      'interface-freeze': ['Interfaces', 'Plan'],
      integration: ['Playtest', 'Build Report', 'Mobile Audit'],
      monetization: ['Cierre Iteración', 'Playtest', 'Plan'],
    };
    const prefs = preferredOrder[selectedItem.gate_name] || [];
    let nextPath = artifactTabs[0].path;
    for (const prefLabel of prefs) {
      const found = artifactTabs.find((t) => t.label === prefLabel);
      if (found) {
        nextPath = found.path;
        break;
      }
    }
    setActiveArtifactPath(nextPath);
  }, [selectedItem?.project_id, selectedItem?.gate_name, artifactTabs]);

  useEffect(() => {
    if (!selectedItem || !activeArtifactPath) {
      setDocContent('');
      return;
    }
    let cancelled = false;
    setLoadingDoc(true);
    fetchProjectDoc(selectedItem.project_id, activeArtifactPath)
      .then((res) => {
        if (!cancelled) setDocContent(res.content);
      })
      .catch((err) => {
        if (!cancelled) setDocContent(`Error cargando documento: ${String(err)}`);
      })
      .finally(() => {
        if (!cancelled) setLoadingDoc(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedItem?.project_id, activeArtifactPath]);

  const handleDecision = async (status: 'approved' | 'rejected') => {
    if (!selectedItem) return;
    setSubmitting(true);
    setErrorMsg(null);
    try {
      await submitGateDecision(selectedItem.project_id, {
        iteration: selectedItem.iteration,
        gate_name: selectedItem.gate_name,
        status,
        notes,
      });
      setNotes('');
      onDecisionSubmitted();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Error al guardar decisión');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">Bandeja de Puertas Humanas</h2>
          <p className="text-xs text-zinc-400">
            Revisa planes, contratos congelados, builds y capturas de Roblox Studio antes de aprobar.
          </p>
        </div>
        <button
          type="button"
          onClick={() => setShowHistory((v) => !v)}
          className={`inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
            showHistory
              ? 'border-indigo-500/50 bg-indigo-500/15 text-indigo-200'
              : 'border-zinc-800 bg-zinc-900 text-zinc-300 hover:border-zinc-700'
          }`}
        >
          <History className="h-3.5 w-3.5" />
          Historial ({history.length})
        </button>
      </div>

      {showHistory && (
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <h3 className="mb-3 text-sm font-semibold text-zinc-200">Decisiones Recientes</h3>
          {history.length === 0 ? (
            <p className="text-xs text-zinc-500">Aún no se registraron decisiones de gates.</p>
          ) : (
            <div className="max-h-56 space-y-2 overflow-y-auto pr-1">
              {history.map((ev) => (
                <div
                  key={ev.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800/80 bg-zinc-950/60 px-3 py-2 text-xs"
                >
                  <div className="flex items-center gap-2">
                    <span
                      className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-medium ${
                        ev.status === 'approved'
                          ? 'bg-emerald-500/15 text-emerald-300'
                          : 'bg-rose-500/15 text-rose-300'
                      }`}
                    >
                      {ev.status === 'approved' ? (
                        <CheckCircle2 className="h-3 w-3" />
                      ) : (
                        <XCircle className="h-3 w-3" />
                      )}
                      {ev.status}
                    </span>
                    <span className="font-semibold text-zinc-200">{ev.project_id}</span>
                    <span className="font-mono text-zinc-400">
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
      )}

      {items.length === 0 ? (
        <div className="rounded-xl border border-dashed border-zinc-800 bg-zinc-900/40 p-10 text-center text-sm text-zinc-400">
          No hay gates activos en los repositorios escaneados.
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
          {/* Queue list */}
          <div className="space-y-2 lg:col-span-4">
            {items.map((item) => {
              const active = selectedItem?.project_id === item.project_id;
              return (
                <button
                  key={`${item.project_id}-${item.iteration}-${item.gate_name}`}
                  type="button"
                  onClick={() => setSelectedId(item.project_id)}
                  className={`w-full rounded-xl border p-3.5 text-left transition-all ${
                    active
                      ? 'border-indigo-500/60 bg-indigo-500/10'
                      : 'border-zinc-800 bg-zinc-900/60 hover:border-zinc-700'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-semibold text-zinc-100">{item.project_name}</span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                        item.status === 'approved'
                          ? 'bg-emerald-500/15 text-emerald-300'
                          : item.status === 'rejected'
                            ? 'bg-rose-500/15 text-rose-300'
                            : 'bg-amber-500/15 text-amber-300'
                      }`}
                    >
                      {item.status}
                    </span>
                  </div>
                  <div className="mt-1.5 flex items-center gap-2 text-xs text-zinc-400">
                    <ShieldAlert className="h-3.5 w-3.5 text-amber-400" />
                    <span className="font-mono text-zinc-200">{item.gate_name}</span>
                    <span>· Iter {item.iteration}</span>
                  </div>
                </button>
              );
            })}
          </div>

          {/* Inspector & Decision Panel */}
          {selectedItem && (
            <div className="flex flex-col gap-4 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 lg:col-span-8">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800 pb-3">
                <div>
                  <h3 className="text-base font-semibold text-zinc-100">
                    {selectedItem.project_name} · Gate{' '}
                    <span className="font-mono text-amber-300">{selectedItem.gate_name}</span>
                  </h3>
                  <p className="text-xs text-zinc-400">
                    Iteración {selectedItem.iteration} · Fase {selectedItem.phase} (
                    {selectedItem.state_source})
                  </p>
                </div>
                <ChecksBar checks={selectedItem.checks} />
              </div>

              {/* Artifact tabs */}
              <div className="flex flex-wrap gap-1.5">
                {artifactTabs.map((tab) => (
                  <button
                    key={tab.path}
                    type="button"
                    onClick={() => setActiveArtifactPath(tab.path)}
                    className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition-colors ${
                      activeArtifactPath === tab.path
                        ? 'border-indigo-500/60 bg-indigo-500/15 text-indigo-200'
                        : 'border-zinc-800 bg-zinc-950 text-zinc-400 hover:text-zinc-200'
                    }`}
                  >
                    <FileText className="h-3.5 w-3.5" />
                    {tab.label}
                  </button>
                ))}
              </div>

              {/* Markdown Viewer */}
              <div className="max-h-96 overflow-y-auto rounded-lg border border-zinc-800 bg-zinc-950/70 p-4">
                {loadingDoc ? (
                  <p className="text-xs text-zinc-400">Cargando artefacto...</p>
                ) : docContent ? (
                  <div className="markdown-body">
                    <Markdown remarkPlugins={[remarkGfm]}>{docContent}</Markdown>
                  </div>
                ) : (
                  <p className="text-xs text-zinc-500">
                    No se encontró artefacto Markdown asociado a este gate.
                  </p>
                )}
              </div>

              {/* QA Screenshots */}
              {selectedItem.screenshots.length > 0 && (
                <div>
                  <h4 className="mb-2 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                    <ImageIcon className="h-3.5 w-3.5" />
                    Capturas QA ({selectedItem.screenshots.length})
                  </h4>
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                    {selectedItem.screenshots.map((shot) => {
                      const src = assetUrl(selectedItem.project_id, shot.path);
                      return (
                        <button
                          key={shot.path}
                          type="button"
                          onClick={() => setLightboxSrc(src)}
                          className="group overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950 text-left"
                        >
                          <img
                            src={src}
                            alt={shot.name}
                            className="h-24 w-full object-cover transition-transform group-hover:scale-105"
                          />
                          <div className="truncate px-2 py-1 text-[11px] text-zinc-400">
                            {shot.name}
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* Decision bar */}
              <div className="space-y-2 border-t border-zinc-800 pt-3">
                {errorMsg && (
                  <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
                    {errorMsg}
                  </div>
                )}
                <textarea
                  rows={2}
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                  placeholder="Notas de aprobación o motivos de rechazo para el equipo de agentes..."
                  className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-indigo-500 focus:outline-none"
                />
                <div className="flex flex-wrap items-center justify-end gap-2">
                  <button
                    type="button"
                    disabled={submitting}
                    onClick={() => handleDecision('rejected')}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-rose-500/40 bg-rose-500/15 px-3.5 py-2 text-xs font-semibold text-rose-200 transition-colors hover:bg-rose-500/25 disabled:opacity-50"
                  >
                    <XCircle className="h-4 w-4" />
                    Rechazar Gate
                  </button>
                  <button
                    type="button"
                    disabled={submitting}
                    onClick={() => handleDecision('approved')}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-4 py-2 text-xs font-semibold text-white transition-colors hover:bg-emerald-500 disabled:opacity-50"
                  >
                    <CheckCircle2 className="h-4 w-4" />
                    Aprobar Gate
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>
      )}

      {/* Lightbox */}
      {lightboxSrc && (
        <div
          onClick={() => setLightboxSrc(null)}
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/85 p-4"
        >
          <button
            type="button"
            onClick={() => setLightboxSrc(null)}
            className="absolute right-4 top-4 rounded-full bg-zinc-900 p-2 text-zinc-300 hover:text-white"
          >
            <X className="h-5 w-5" />
          </button>
          <img
            src={lightboxSrc}
            alt="Captura QA"
            className="max-h-[90vh] max-w-[90vw] rounded-lg border border-zinc-700 object-contain"
          />
        </div>
      )}
    </div>
  );
}
