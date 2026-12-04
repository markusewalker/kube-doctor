import type { ReactNode } from 'react'

import { meterState, type MeterState } from '@/lib/health'
import { cn } from '@/lib/utils'

import { StatusIndicator, type Tone } from './StatusIndicator'

const tone: Record<MeterState, Tone> = { none: 'neutral', ok: 'good', warning: 'warning', critical: 'critical' }
const fill: Record<MeterState, string> = {
  none: 'bg-secondary',
  ok: 'bg-accent',
  warning: 'bg-warning',
  critical: 'bg-critical',
}

const track: Record<MeterState, string> = {
  none: 'bg-border',
  ok: 'bg-[color-mix(in_oklab,var(--accent)_20%,var(--surface-1))]',
  warning: 'bg-[color-mix(in_oklab,var(--status-warning)_22%,var(--surface-1))]',
  critical: 'bg-[color-mix(in_oklab,var(--status-critical)_20%,var(--surface-1))]',
}

/** Meter is a function that renders one row of a meter list: a name, a status, a bar for value of total
 * and the figures. */
export function Meter({
  label,
  value,
  total,
  noun,
  details,
}: {
  label: string
  value: number
  total: number
  noun: string
  details?: ReactNode
}) {
  const state = meterState(value, total)
  const percent = total > 0 ? Math.min(100, Math.round((value / total) * 100)) : 0

  const statusLabel = state === 'none' ? 'None' : state === 'ok' ? 'All ' + noun : value + ' of ' + total + ' ' + noun

  return (
    <div className="group relative" tabIndex={details ? 0 : undefined}>
      <div className="mb-2 flex items-center justify-between gap-3">
        <span className="text-sm text-secondary">{label}</span>
        <StatusIndicator tone={tone[state]} label={statusLabel} />
      </div>

      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={total}
        aria-valuenow={value}
        aria-valuetext={statusLabel}
        className={cn('h-2 overflow-hidden rounded-full', track[state])}
      >
        <div className={cn('h-full rounded-full', fill[state])} style={{ width: `${percent}%` }} />
      </div>

      {details && (
        <div className="invisible absolute inset-x-0 top-full z-10 pt-1 opacity-0 group-focus-within:visible group-focus-within:opacity-100 group-hover:visible group-hover:opacity-100">
          <div className="rounded-lg border border-border bg-surface p-3 shadow-lg">{details}</div>
        </div>
      )}
    </div>
  )
}