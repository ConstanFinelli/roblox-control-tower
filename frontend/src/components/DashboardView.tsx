import { useMemo, useState } from 'react';
import { FolderGit2, Gamepad2, GitCommitHorizontal, ShieldAlert } from 'lucide-react';
import type { ProjectSummary } from '../types';
import { ProjectCard } from './ProjectCard';

interface DashboardViewProps {
  projects: ProjectSummary[];
  onSelectProject: (project: ProjectSummary) => void;
  onOpenGate: (project: ProjectSummary) => void;
}

type FilterMode = 'all' | 'pending-gate' | 'git-changes';

export function DashboardView({
  projects,
  onSelectProject,
  onOpenGate,
}: DashboardViewProps) {
  const [filter, setFilter] = useState<FilterMode>('all');
  const [query, setQuery] = useState('');

  const metrics = useMemo(() => {
    const pendingGates = projects.filter(
      (p) => Boolean(p.state.pending_gate) && p.latest_gate_decision?.status !== 'approved',
    ).length;
    const dirtyRepos = projects.filter((p) => p.state.git_dirty).length;
    const unpushedTotal = projects.reduce((acc, p) => acc + (p.state.unpushed_commits || 0), 0);
    return {
      total: projects.length,
      pendingGates,
      dirtyRepos,
      unpushedTotal,
    };
  }, [projects]);

  const filteredProjects = useMemo(() => {
    return projects.filter((p) => {
      if (query.trim()) {
        const q = query.toLowerCase();
        const hay = `${p.name} ${p.genre ?? ''} ${p.id}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      if (filter === 'pending-gate') {
        return Boolean(p.state.pending_gate) && p.latest_gate_decision?.status !== 'approved';
      }
      if (filter === 'git-changes') {
        return p.state.git_dirty || p.state.unpushed_commits > 0;
      }
      return true;
    });
  }, [projects, filter, query]);

  return (
    <div className="space-y-6">
      {/* KPI strip */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard
          label="Juegos Detectados"
          value={metrics.total}
          icon={<Gamepad2 className="h-4 w-4 text-indigo-400" />}
        />
        <StatCard
          label="Gates Pendientes"
          value={metrics.pendingGates}
          accent={metrics.pendingGates > 0 ? 'amber' : 'emerald'}
          icon={<ShieldAlert className="h-4 w-4 text-amber-400" />}
        />
        <StatCard
          label="Repos con Cambios"
          value={metrics.dirtyRepos}
          icon={<FolderGit2 className="h-4 w-4 text-cyan-400" />}
        />
        <StatCard
          label="Commits Locales (sin push)"
          value={metrics.unpushedTotal}
          icon={<GitCommitHorizontal className="h-4 w-4 text-violet-400" />}
        />
      </div>

      {/* Filters */}
      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div className="flex flex-wrap items-center gap-2">
          <FilterButton active={filter === 'all'} onClick={() => setFilter('all')}>
            Todos ({projects.length})
          </FilterButton>
          <FilterButton
            active={filter === 'pending-gate'}
            onClick={() => setFilter('pending-gate')}
          >
            Gate Pendiente ({metrics.pendingGates})
          </FilterButton>
          <FilterButton
            active={filter === 'git-changes'}
            onClick={() => setFilter('git-changes')}
          >
            Cambios Git ({projects.filter((p) => p.state.git_dirty || p.state.unpushed_commits > 0).length})
          </FilterButton>
        </div>

        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Buscar juego o género..."
          className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-indigo-500 focus:outline-none sm:w-64"
        />
      </div>

      {/* Grid */}
      {filteredProjects.length === 0 ? (
        <div className="rounded-xl border border-dashed border-zinc-800 bg-zinc-900/40 p-10 text-center text-sm text-zinc-400">
          No hay proyectos que coincidan con el filtro actual.
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          {filteredProjects.map((project) => (
            <ProjectCard
              key={project.id}
              project={project}
              onSelect={onSelectProject}
              onOpenGate={onOpenGate}
            />
          ))}
        </div>
      )}
    </div>
  );
}

function StatCard({
  label,
  value,
  icon,
  accent,
}: {
  label: string;
  value: number;
  icon: React.ReactNode;
  accent?: 'amber' | 'emerald';
}) {
  return (
    <div className="rounded-xl border border-zinc-800/90 bg-zinc-900/60 p-4">
      <div className="flex items-center justify-between text-xs text-zinc-400">
        <span>{label}</span>
        {icon}
      </div>
      <div
        className={`mt-2 text-2xl font-bold tracking-tight ${
          accent === 'amber'
            ? 'text-amber-300'
            : accent === 'emerald'
              ? 'text-emerald-300'
              : 'text-zinc-100'
        }`}
      >
        {value}
      </div>
    </div>
  );
}

function FilterButton({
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
      className={`rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors ${
        active
          ? 'border-indigo-500/60 bg-indigo-500/15 text-indigo-200'
          : 'border-zinc-800 bg-zinc-900 text-zinc-400 hover:border-zinc-700 hover:text-zinc-200'
      }`}
    >
      {children}
    </button>
  );
}
