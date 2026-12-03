import { StatusIndicator, type Tone } from './StatusIndicator'

/* StatTile is a function that shows one headline number. A zero is plain; a non-zero count of something 
 * wrong adds astatus indicator so the attention it needs is visible without relying on color. */
export function StatTile({
  label,
  value,
  attention,
  attentionLabel,
}: {
  label: string
  value: number
  attention?: Exclude<Tone, 'good' | 'neutral'>
  attentionLabel?: string
}) {
  const flagged = attention !== undefined && value > 0

  return (
    <div className="rounded-lg border border-border px-4 py-3">
      <div className="text-xs text-secondary">{label}</div>
      <div className="mt-1 text-2xl font-semibold text-primary">{value.toLocaleString()}</div>
      <div className="mt-1 min-h-5">
        {flagged && attention && <StatusIndicator tone={attention} label={attentionLabel ?? 'Needs attention'} className="text-xs" />}
      </div>
    </div>
  )
}