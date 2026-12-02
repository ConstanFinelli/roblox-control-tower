import { CheckCircle2, Clock, MinusCircle, XCircle } from 'lucide-react';
import type { Checks } from '../types';

interface ChecksBarProps {
  checks: Checks;
  compact?: boolean;
}

function statusMeta(status: string) {
  switch (status) {
    case 'pass':
      return {
        color: 'text-emerald-400 bg-emerald-500/10 border-emerald-500/25',
        Icon: CheckCircle2,
      };
    case 'fail':
      return {
        color: 'text-rose-400 bg-rose-500/10 border-rose-500/25',
        Icon: XCircle,
      };
    case 'skipped':
      return {
        color: 'text-zinc-400 bg-zinc-800/60 border-zinc-700/60',
        Icon: MinusCircle,
      };
    default:
      return {
        color: 'text-amber-300/90 bg-amber-500/10 border-amber-500/20',
        Icon: Clock,
      };
  }
}

export function ChecksBar({ checks, compact = true }: ChecksBarProps) {
  const items = [
    { label: 'stylua', value: checks.stylua },
    { label: 'luau-lsp', value: checks.luau_lsp },
    ...(checks.map_audit ? [{ label: 'map', value: checks.map_audit }] : []),
    ...(checks.asset_budget ? [{ label: '3d-budget', value: checks.asset_budget }] : []),
    { label: 'mobile', value: checks.mobile_audit },
    { label: 'rojo', value: checks.rojo_build },
    { label: 'playtest', value: checks.playtest_mcp },
  ];

  const strictParts = (checks.strict_scripts || '0/0').split('/');
  const strictOk =
    strictParts.length === 2 &&
    Number(strictParts[1]) > 0 &&
    strictParts[0] === strictParts[1];

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span
        className={`inline-flex items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[11px] ${
          strictOk
            ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-300'
            : 'border-zinc-700 bg-zinc-800/70 text-zinc-300'
        }`}
        title="Scripts con directiva --!strict"
      >
        strict {checks.strict_scripts || '0/0'}
      </span>

      {items.map((item) => {
        const { color, Icon } = statusMeta(item.value);
        return (
          <span
            key={item.label}
            className={`inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-[11px] font-medium ${color}`}
            title={`${item.label}: ${item.value}`}
          >
            <Icon className="h-3 w-3 shrink-0" />
            <span>{compact ? item.label : `${item.label}: ${item.value}`}</span>
          </span>
        );
      })}
    </div>
  );
}
