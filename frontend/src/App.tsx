import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  BarChart3,
  Bot,
  LayoutGrid,
  Radio,
  RefreshCw,
  Rocket,
  ShieldCheck,
  Sliders,
  TerminalSquare,
  Video,
  Wrench,
} from 'lucide-react';
import { fetchGates, fetchProjects, triggerScan, useControlTowerWS } from './api';
import { AgentsView } from './components/AgentsView';
import { AnalyticsView } from './components/AnalyticsView';
import { DashboardView } from './components/DashboardView';
import { GateInboxView } from './components/GateInboxView';
import { HarnessView } from './components/HarnessView';
import { LiveOpsView } from './components/LiveOpsView';
import { ProjectDetailModal } from './components/ProjectDetailModal';
import { ReleasesView } from './components/ReleasesView';
import { SocialView } from './components/SocialView';
import type { GateEvent, GateInboxItem, ProjectSummary } from './types';

type NavTab = 'dashboard' | 'agents' | 'gates' | 'harness' | 'releases' | 'analytics' | 'liveops' | 'social';

function initialNavTab(): NavTab {
  const param = new URLSearchParams(window.location.search).get('tab');
  if (
    param === 'dashboard' ||
    param === 'agents' ||
    param === 'gates' ||
    param === 'harness' ||
    param === 'releases' ||
    param === 'analytics' ||
    param === 'liveops' ||
    param === 'social'
  ) {
    return param;
  }
  return 'dashboard';
}

export default function App() {
  const [nav, setNav] = useState<NavTab>(initialNavTab);
  const [projects, setProjects] = useState<ProjectSummary[]>([]);
  const [rootDir, setRootDir] = useState('');
  const [gateItems, setGateItems] = useState<GateInboxItem[]>([]);
  const [gateHistory, setGateHistory] = useState<GateEvent[]>([]);
  const [loading, setLoading] = useState(true);
  const [scanning, setScanning] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selectedProjectId, setSelectedProjectId] = useState<string | null>(null);
  const [gateFocusProjectId, setGateFocusProjectId] = useState<string | null>(null);
  const [phase3RefreshToken, setPhase3RefreshToken] = useState(0);

  const loadAll = useCallback(async () => {
    try {
      const [projRes, gateRes] = await Promise.all([fetchProjects(), fetchGates()]);
      setProjects(projRes.projects);
      setRootDir(projRes.root_dir);
      setGateItems(gateRes.items);
      setGateHistory(gateRes.history);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error conectando con el daemon');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const { connected } = useControlTowerWS(
    useCallback(
      (ev) => {
        if (
          ev.type === 'project_updated' ||
          ev.type === 'gate_updated' ||
          ev.type === 'scan_completed' ||
          ev.type === 'deployment_updated'
        ) {
          void loadAll();
        }
        if (
          ev.type === 'analytics_updated' ||
          ev.type === 'telemetry_updated' ||
          ev.type === 'liveops_updated' ||
          ev.type === 'social_updated' ||
          ev.type === 'agent_updated'
        ) {
          setPhase3RefreshToken((n) => n + 1);
        }
      },
      [loadAll],
    ),
  );

  const handleRescan = async () => {
    setScanning(true);
    try {
      await triggerScan();
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error al re-escanear');
    } finally {
      setScanning(false);
    }
  };

  const pendingCount = useMemo(
    () => gateItems.filter((g) => g.status !== 'approved').length,
    [gateItems],
  );

  return (
    <div className="min-h-screen bg-zinc-950 text-zinc-100">
      {/* Top Navbar */}
      <header className="sticky top-0 z-30 border-b border-zinc-800/90 bg-zinc-950/90 backdrop-blur-md">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-600/20 text-indigo-400 ring-1 ring-indigo-500/40">
              <TerminalSquare className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-sm font-bold tracking-tight text-zinc-100 sm:text-base">
                Roblox Studio Control Tower
              </h1>
              <p className="font-mono text-[11px] text-zinc-500">
                {rootDir || 'Escaneando repositorios locales...'}
              </p>
            </div>
          </div>

          <nav className="flex flex-wrap items-center gap-1">
            <NavButton active={nav === 'dashboard'} onClick={() => setNav('dashboard')}>
              <LayoutGrid className="h-3.5 w-3.5" />
              Dashboard
            </NavButton>

            <NavButton active={nav === 'agents'} onClick={() => setNav('agents')}>
              <Bot className="h-3.5 w-3.5" />
              Agentes
            </NavButton>

            <NavButton active={nav === 'gates'} onClick={() => setNav('gates')}>
              <ShieldCheck className="h-3.5 w-3.5" />
              Gates
              {pendingCount > 0 && (
                <span className="ml-0.5 rounded-full bg-amber-500 px-1.5 py-0.2 text-[10px] font-bold text-zinc-950">
                  {pendingCount}
                </span>
              )}
            </NavButton>

            <NavButton active={nav === 'harness'} onClick={() => setNav('harness')}>
              <Wrench className="h-3.5 w-3.5" />
              Harness
            </NavButton>

            <NavButton active={nav === 'releases'} onClick={() => setNav('releases')}>
              <Rocket className="h-3.5 w-3.5" />
              Releases
            </NavButton>

            <NavButton active={nav === 'analytics'} onClick={() => setNav('analytics')}>
              <BarChart3 className="h-3.5 w-3.5" />
              Analytics
            </NavButton>

            <NavButton active={nav === 'liveops'} onClick={() => setNav('liveops')}>
              <Sliders className="h-3.5 w-3.5" />
              Live-Ops
            </NavButton>

            <NavButton active={nav === 'social'} onClick={() => setNav('social')}>
              <Video className="h-3.5 w-3.5" />
              Social / Promo
            </NavButton>
          </nav>

          <div className="flex items-center gap-2.5">
            <span
              className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                connected
                  ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                  : 'border-zinc-700 bg-zinc-900 text-zinc-400'
              }`}
              title="Conexión WebSocket en tiempo real con el File Watcher"
            >
              <Radio className={`h-3 w-3 ${connected ? 'animate-pulse text-emerald-400' : ''}`} />
              {connected ? 'Live WS' : 'Reconectando'}
            </span>

            <button
              type="button"
              onClick={handleRescan}
              disabled={scanning}
              className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-200 transition-colors hover:border-zinc-700 hover:bg-zinc-800 disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${scanning ? 'animate-spin' : ''}`} />
              Rescan
            </button>
          </div>
        </div>
      </header>

      {/* Main content */}
      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">
        {error && (
          <div className="mb-4 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
            {error}
          </div>
        )}

        {loading ? (
          <div className="py-16 text-center text-sm text-zinc-400">
            Inicializando Control Tower y escaneando repositorios...
          </div>
        ) : nav === 'dashboard' ? (
          <DashboardView
            projects={projects}
            onSelectProject={(p) => setSelectedProjectId(p.id)}
            onOpenGate={(p) => {
              setGateFocusProjectId(p.id);
              setNav('gates');
            }}
          />
        ) : nav === 'agents' ? (
          <AgentsView
            refreshToken={phase3RefreshToken}
            onOpenGate={(id) => {
              setGateFocusProjectId(id);
              setNav('gates');
            }}
            onOpenProject={(id) => setSelectedProjectId(id)}
          />
        ) : nav === 'gates' ? (
          <GateInboxView
            items={gateItems}
            history={gateHistory}
            initialProjectId={gateFocusProjectId}
            onDecisionSubmitted={loadAll}
          />
        ) : nav === 'harness' ? (
          <HarnessView onProjectsChanged={loadAll} />
        ) : nav === 'releases' ? (
          <ReleasesView projects={projects} onProjectsChanged={loadAll} />
        ) : nav === 'analytics' ? (
          <AnalyticsView projects={projects} refreshToken={phase3RefreshToken} />
        ) : nav === 'liveops' ? (
          <LiveOpsView projects={projects} refreshToken={phase3RefreshToken} />
        ) : (
          <SocialView projects={projects} refreshToken={phase3RefreshToken} />
        )}
      </main>

      <ProjectDetailModal
        projectId={selectedProjectId}
        onClose={() => setSelectedProjectId(null)}
        onJumpToGate={(id) => {
          setSelectedProjectId(null);
          setGateFocusProjectId(id);
          setNav('gates');
        }}
      />
    </div>
  );
}

function NavButton({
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
      className={`inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs font-medium transition-colors ${
        active
          ? 'bg-indigo-600 text-white'
          : 'text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200'
      }`}
    >
      {children}
    </button>
  );
}
