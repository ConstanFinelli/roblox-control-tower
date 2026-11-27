import {
  AlertTriangle,
  ArrowUpRight,
  CheckCircle2,
  GitBranch,
  GitCommit,
  Lock,
  ShieldAlert,
  Unlock,
} from 'lucide-react';
import type { ProjectSummary } from '../types';
import { ChecksBar } from './ChecksBar';
import { PhaseStepper } from './PhaseStepper';

interface ProjectCardProps {
  project: ProjectSummary;
  onSelect: (project: ProjectSummary) => void;
  onOpenGate: (project: ProjectSummary) => void;
}

export function ProjectCard({ project, onSelect, onOpenGate }: ProjectCardProps) {
  const { state } = project;
  const isOutdatedHarness = state.state_source === 'inferred' || project.harness_version < '1.2';
  const gateStatus = project.latest_gate_decision?.status;
  const gatePending = Boolean(state.pending_gate) && gateStatus !== 'approved';

  return (
    <article
      onClick={() => onSelect(project)}
      className="group flex cursor-pointer flex-col justify-between rounded-xl border border-zinc-800/90 bg-zinc-900/70 p-4 transition-all hover:border-indigo-500/50 hover:bg-zinc-900"
    >
      <div>
        {/* Header */}
        <div className="mb-3 flex items-start justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h3 className="truncate text-base font-semibold text-zinc-100 group-hover:text-indigo-300">
                {project.name}
              </h3>
              <ArrowUpRight className="h-3.5 w-3.5 shrink-0 text-zinc-500 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-indigo-400" />
            </div>
            <p className="mt-0.5 truncate text-xs text-zinc-400">
              {project.genre || project.local_path}
            </p>
          </div>

          <div className="flex shrink-0 flex-col items-end gap-1">
            <span
              className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium ${
                isOutdatedHarness
                  ? 'border-amber-500/30 bg-amber-500/10 text-amber-300'
                  : 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
              }`}
              title={
                state.state_source === 'inferred'
                  ? 'Sin .agents/state.json (estado inferido v1.1)'
                  : 'Telemetría estructurada .agents/state.json'
              }
            >
              {isOutdatedHarness && <AlertTriangle className="h-3 w-3" />}
              v{project.harness_version || '1.1'}
              {state.state_source === 'inferred' ? ' · inferido' : ''}
            </span>
          </div>
        </div>

        {/* Iteration + Contracts + Phase */}
        <div className="mb-3 flex items-center justify-between text-xs">
          <div className="flex items-center gap-2">
            <span className="rounded bg-zinc-800 px-2 py-0.5 font-mono font-semibold text-zinc-200">
              Iter {state.iteration}
            </span>
            <span className="text-zinc-400">{state.phase_label || state.phase}</span>
          </div>
          <span
            className={`inline-flex items-center gap-1 text-[11px] ${
              state.contracts_frozen ? 'text-cyan-300' : 'text-zinc-500'
            }`}
            title={
              state.contracts_frozen
                ? `Contratos congelados (Schema v${state.schema_version})`
                : 'Contratos aún no congelados'
            }
          >
            {state.contracts_frozen ? (
              <Lock className="h-3 w-3" />
            ) : (
              <Unlock className="h-3 w-3" />
            )}
            {state.contracts_frozen ? `v${state.schema_version || 1}` : 'Sin freeze'}
          </span>
        </div>

        <div className="mb-3">
          <PhaseStepper phase={state.phase} />
        </div>

        {/* Technical checks */}
        <div className="mb-3">
          <ChecksBar checks={state.checks} />
        </div>
      </div>

      {/* Footer: Git & Gate */}
      <div className="mt-1 space-y-2 border-t border-zinc-800/80 pt-3">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-zinc-400">
          <div className="flex items-center gap-2">
            <span className="inline-flex items-center gap-1 font-mono text-zinc-300">
              <GitBranch className="h-3.5 w-3.5 text-zinc-500" />
              {state.git_branch || 'sin-git'}
            </span>
            {state.git_dirty && (
              <span className="rounded bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] text-amber-300">
                {state.dirty_files} dirty
              </span>
            )}
            {state.unpushed_commits > 0 && (
              <span className="inline-flex items-center gap-0.5 rounded bg-indigo-500/15 px-1.5 py-0.5 font-mono text-[10px] text-indigo-300">
                <GitCommit className="h-3 w-3" />
                {state.unpushed_commits} local
              </span>
            )}
          </div>
          {state.last_commit_sha && (
            <span className="font-mono text-[11px] text-zinc-500">
              {state.last_commit_sha}
            </span>
          )}
        </div>

        {state.pending_gate ? (
          <div className="flex items-center justify-between gap-2">
            {gatePending ? (
              <button
                type="button"
                onClick={(e) => {
                  e.stopPropagation();
                  onOpenGate(project);
                }}
                className="flex w-full items-center justify-between rounded-lg border border-amber-500/35 bg-amber-500/10 px-2.5 py-1.5 text-xs font-medium text-amber-200 transition-colors hover:bg-amber-500/20"
              >
                <span className="inline-flex items-center gap-1.5">
                  <ShieldAlert className="h-3.5 w-3.5 text-amber-400" />
                  Gate pendiente: <strong className="font-mono">{state.pending_gate}</strong>
                </span>
                <span className="text-[11px] text-amber-300">Revisar →</span>
              </button>
            ) : (
              <div className="flex w-full items-center justify-between rounded-lg border border-emerald-500/25 bg-emerald-500/10 px-2.5 py-1.5 text-xs text-emerald-300">
                <span className="inline-flex items-center gap-1.5">
                  <CheckCircle2 className="h-3.5 w-3.5" />
                  Gate <strong className="font-mono">{state.pending_gate}</strong> aprobado
                </span>
                <span className="text-[11px] opacity-80">Iter {state.iteration}</span>
              </div>
            )}
          </div>
        ) : (
          <div className="rounded-lg border border-zinc-800 bg-zinc-950/50 px-2.5 py-1.5 text-xs text-zinc-500">
            Sin gates bloqueantes en esta fase
          </div>
        )}
      </div>
    </article>
  );
}
