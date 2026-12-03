import { AlertTriangle, CheckCircle2, CircleHelp, XCircle } from 'lucide-react'

import { cn } from '@/lib/utils'

export type Tone = 'good' | 'warning' | 'critical' | 'neutral'

const icons = { good: CheckCircle2, warning: AlertTriangle, critical: XCircle, neutral: CircleHelp } as const

const iconColor: Record<Tone, string> = {
  good: 'text-good',
  warning: 'text-warning',
  critical: 'text-critical',
  neutral: 'text-secondary',
}

// StatusIndicator is a function that shows a status as an icon and a text label.
export function StatusIndicator({ tone, label, className }: { tone: Tone; label: string; className?: string }) {
  const Icon = icons[tone]

  return (
    <span className={cn('inline-flex items-center gap-1.5 text-sm text-primary', className)}>
      <Icon aria-hidden className={cn('size-4 shrink-0', iconColor[tone])} />
      {label}
    </span>
  )
}

// nodeTone is a function that maps a node status from the API to a tone; anything unrecognised is neutral.
export function nodeTone(status: string): Tone {
  switch (status) {
    case 'Ready':
      return 'good'
    case 'NotReady':
      return 'critical'
    case 'Unknown':
      return 'warning'
    default:
      return 'neutral'
  }
}