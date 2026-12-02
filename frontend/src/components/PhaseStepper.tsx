interface PhaseStepperProps {
  phase: string;
}

const PHASES = [
  { id: '1-planning', label: 'Plan', match: ['1-planning'] },
  { id: '2-freeze', label: 'Freeze/Map', match: ['2-freeze', '2b-map-design'] },
  { id: '3-exec', label: 'Exec/3D/Mob', match: ['3a-execution', '3b-mobile-audit'] },
  { id: '4-qa', label: 'QA/Commit', match: ['4-qa', '4b-commit'] },
  { id: '5-report', label: 'Report', match: ['5-report'] },
];

function getPhaseIndex(phase: string): number {
  return PHASES.findIndex((p) => p.match.includes(phase));
}

export function PhaseStepper({ phase }: PhaseStepperProps) {
  const activeIdx = getPhaseIndex(phase);

  return (
    <div className="w-full">
      <div className="grid grid-cols-5 gap-1.5">
        {PHASES.map((step, idx) => {
          const isDone = activeIdx > idx;
          const isCurrent = activeIdx === idx;
          return (
            <div key={step.id} className="flex flex-col gap-1">
              <div
                className={`h-1.5 rounded-full transition-colors ${
                  isCurrent
                    ? 'bg-indigo-400 shadow-[0_0_8px_rgba(129,140,248,0.65)]'
                    : isDone
                      ? 'bg-emerald-500/80'
                      : 'bg-zinc-800'
                }`}
              />
              <span
                className={`truncate text-[10px] font-medium tracking-tight ${
                  isCurrent
                    ? 'text-indigo-300'
                    : isDone
                      ? 'text-emerald-400/90'
                      : 'text-zinc-500'
                }`}
              >
                {step.label}
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
}
