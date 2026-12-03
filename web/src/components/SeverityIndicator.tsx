import { AlertTriangle, CircleDot, Info, OctagonAlert, XCircle } from 'lucide-react'

import type { Severity } from '@/api/types'
import { severityLabels } from '@/lib/severity'
import { cn } from '@/lib/utils'

const icons = { critical: XCircle, high: OctagonAlert, medium: AlertTriangle, low: Info, info: CircleDot } as const

const iconColor: Record<Severity, string> = {
  critical: 'text-critical',
  high: 'text-serious',
  medium: 'text-warning',
  low: 'text-secondary',
  info: 'text-secondary',
}

// SeverityIndicator is a function that shows a severity as an icon and a label.
export function SeverityIndicator({ severity, label, className }: { severity: Severity; label?: string; className?: string }) {
  const Icon = icons[severity]

  return (
    <span className={cn('inline-flex items-center gap-1.5 text-sm text-primary', className)}>
      <Icon aria-hidden className={cn('size-4 shrink-0', iconColor[severity])} />
      {label ?? severityLabels[severity]}
    </span>
  )
}