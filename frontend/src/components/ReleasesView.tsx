import { useEffect, useState } from 'react';
import {
  CheckCircle2,
  CloudUpload,
  FileCode,
  GitBranch,
  Hammer,
  Rocket,
  UploadCloud,
  XCircle,
} from 'lucide-react';
import {
  fetchCITemplates,
  fetchDeployments,
  triggerDeploy,
  triggerGitPush,
} from '../api';
import type { CITemplateFile, Deployment, ProjectSummary } from '../types';

interface ReleasesViewProps {
  projects: ProjectSummary[];
  onProjectsChanged: () => void;
}

export function ReleasesView({ projects, onProjectsChanged }: ReleasesViewProps) {
  const [deployments, setDeployments] = useState<Deployment[]>([]);
  const [templates, setTemplates] = useState<CITemplateFile[]>([]);
  const [selectedTemplate, setSelectedTemplate] = useState<string>('');
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const loadData = async () => {
    const [depRes, tplRes] = await Promise.all([fetchDeployments(), fetchCITemplates()]);
    setDeployments(depRes.deployments);
    setTemplates(tplRes.templates);
    if (!selectedTemplate && tplRes.templates.length > 0) {
      setSelectedTemplate(tplRes.templates[0].name);
    }
  };

  useEffect(() => {
    void loadData();
  }, []);

  const handleGitPush = async (p: ProjectSummary) => {
    if (
      !window.confirm(
        `¿Autorizar git push en "${p.name}" (rama ${p.state.git_branch || 'actual'}, ${p.state.unpushed_commits} commit(s) locales)?`,
      )
    ) {
      return;
    }
    setBusyKey(`push-${p.id}`);
    setFeedback(null);
    try {
      const res = await triggerGitPush(p.id);
      setFeedback({
        ok: true,
        text: `git push completado en ${p.name} (${res.branch}): ${res.output || 'OK'}`,
      });
      onProjectsChanged();
    } catch (err) {
      setFeedback({
        ok: false,
        text: err instanceof Error ? err.message : 'Error ejecutando git push',
      });
    } finally {
      setBusyKey(null);
    }
  };

  const handleDeploy = async (
    p: ProjectSummary,
    environment: 'staging' | 'production',
    dryRun: boolean,
  ) => {
    if (!dryRun) {
      const ok = window.confirm(
        `¿Confirmas publicar "${p.name}" en ${environment.toUpperCase()} vía Roblox Open Cloud?`,
      );
      if (!ok) return;
    }

    setBusyKey(`${environment}-${dryRun ? 'dry' : 'live'}-${p.id}`);
    setFeedback(null);
    try {
      const res = await triggerDeploy(p.id, {
        environment,
        version_tag: `iter-${p.state.iteration}`,
        dry_run: dryRun,
      });
      setFeedback({ ok: true, text: res.message });
      await loadData();
    } catch (err) {
      setFeedback({
        ok: false,
        text: err instanceof Error ? err.message : 'Error en despliegue',
      });
      await loadData();
    } finally {
      setBusyKey(null);
    }
  };

  const activeTemplate = templates.find((t) => t.name === selectedTemplate);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">
          Releases, Git Push & Roblox Open Cloud CI/CD
        </h2>
        <p className="text-xs text-zinc-400">
          Ningún <code className="text-indigo-300">git push</code> ni despliegue a Open Cloud ocurre
          sin autorización humana explícita. Usa <strong>Dry-Run Rojo</strong> para validar el{' '}
          <code>.rbxl</code> en local sin API Keys.
        </p>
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

      {/* Release Cards per project */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {projects.map((p) => (
          <div
            key={p.id}
            className="flex flex-col justify-between gap-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4"
          >
            <div>
              <div className="flex items-start justify-between gap-2">
                <div>
                  <h3 className="font-semibold text-zinc-100">{p.name}</h3>
                  <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-zinc-400">
                    <span className="inline-flex items-center gap-1 font-mono text-indigo-300">
                      <GitBranch className="h-3.5 w-3.5" />
                      {p.state.git_branch || 'sin-git'}
                    </span>
                    <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[11px]">
                      {p.state.unpushed_commits} sin push
                    </span>
                    <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[11px]">
                      {p.build_mode}
                    </span>
                  </div>
                </div>
                <span className="font-mono text-[11px] text-zinc-500">
                  Iter {p.state.iteration}
                </span>
              </div>

              <div className="mt-3 grid grid-cols-2 gap-2 text-[11px] text-zinc-400">
                <div className="rounded border border-zinc-800 bg-zinc-950/60 px-2.5 py-1.5">
                  Staging Place:{' '}
                  <strong className="font-mono text-zinc-200">
                    {p.staging_place_id || 'No configurado'}
                  </strong>
                </div>
                <div className="rounded border border-zinc-800 bg-zinc-950/60 px-2.5 py-1.5">
                  Prod Place:{' '}
                  <strong className="font-mono text-zinc-200">
                    {p.prod_place_id || 'No configurado'}
                  </strong>
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 border-t border-zinc-800/80 pt-3">
              <button
                type="button"
                disabled={busyKey === `push-${p.id}` || !p.state.git_branch}
                onClick={() => handleGitPush(p)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 py-1.5 text-xs font-medium text-zinc-200 hover:border-indigo-500/50 disabled:opacity-40"
              >
                <UploadCloud className="h-3.5 w-3.5" />
                Autorizar git push
              </button>

              <button
                type="button"
                disabled={busyKey === `staging-dry-${p.id}`}
                onClick={() => handleDeploy(p, 'staging', true)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-cyan-500/35 bg-cyan-500/10 px-2.5 py-1.5 text-xs font-medium text-cyan-200 hover:bg-cyan-500/20 disabled:opacity-50"
              >
                <Hammer className="h-3.5 w-3.5" />
                Dry-Run Rojo
              </button>

              <button
                type="button"
                disabled={busyKey === `staging-live-${p.id}`}
                onClick={() => handleDeploy(p, 'staging', false)}
                className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                <CloudUpload className="h-3.5 w-3.5" />
                Staging
              </button>

              <button
                type="button"
                disabled={busyKey === `production-live-${p.id}`}
                onClick={() => handleDeploy(p, 'production', false)}
                className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-emerald-500 disabled:opacity-50"
              >
                <Rocket className="h-3.5 w-3.5" />
                Promover Prod
              </button>
            </div>
          </div>
        ))}
      </div>

      {/* Deployments History & CI Templates */}
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-12">
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 xl:col-span-5">
          <h3 className="mb-3 text-sm font-semibold text-zinc-100">
            Historial de Despliegues ({deployments.length})
          </h3>
          {deployments.length === 0 ? (
            <p className="text-xs text-zinc-500">
              Aún no se ejecutaron builds ni despliegues desde el Control Tower.
            </p>
          ) : (
            <div className="max-h-72 space-y-2 overflow-y-auto pr-1">
              {deployments.map((d) => (
                <div
                  key={d.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950/70 px-3 py-2 text-xs"
                >
                  <div className="flex items-center gap-2">
                    {d.status === 'success' ? (
                      <CheckCircle2 className="h-3.5 w-3.5 text-emerald-400" />
                    ) : (
                      <XCircle className="h-3.5 w-3.5 text-rose-400" />
                    )}
                    <span className="font-semibold text-zinc-200">{d.project_id}</span>
                    <span className="rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[10px] text-zinc-300">
                      {d.environment}
                    </span>
                    {d.roblox_revision_id && (
                      <span className="font-mono text-[11px] text-indigo-300">
                        {d.roblox_revision_id}
                      </span>
                    )}
                  </div>
                  <span className="text-[11px] text-zinc-500">
                    {new Date(d.triggered_at).toLocaleString()}
                  </span>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 xl:col-span-7">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
              <FileCode className="h-4 w-4 text-indigo-400" />
              Plantillas CI/CD Reutilizables (`ci-templates/`)
            </h3>
            <div className="flex flex-wrap gap-1.5">
              {templates.map((t) => (
                <button
                  key={t.name}
                  type="button"
                  onClick={() => setSelectedTemplate(t.name)}
                  className={`rounded-lg border px-2.5 py-1 font-mono text-[11px] ${
                    selectedTemplate === t.name
                      ? 'border-indigo-500/60 bg-indigo-500/15 text-indigo-200'
                      : 'border-zinc-800 bg-zinc-950 text-zinc-400 hover:text-zinc-200'
                  }`}
                >
                  {t.name}
                </button>
              ))}
            </div>
          </div>

          <pre className="max-h-72 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px] leading-relaxed text-zinc-300">
            {activeTemplate?.content || 'Selecciona una plantilla.'}
          </pre>
        </section>
      </div>
    </div>
  );
}
