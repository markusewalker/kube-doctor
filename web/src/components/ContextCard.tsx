import type { UseQueryResult } from '@tanstack/react-query'
import { AlertTriangle, RefreshCw } from 'lucide-react'

import type { ClusterInfo, ContextInfo, ContextWarning } from '@/api/types'
import { cn, plural } from '@/lib/utils'

import { StatusIndicator, type Tone } from './StatusIndicator'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Card } from './ui/card'

interface CheckStatus {
  busy: boolean
  detail?: string
  label: string
  tone: Tone
}

// describeCheck is a function that turns the state of a connection check into what the card shows.
export function describeCheck(check: UseQueryResult<ClusterInfo>): CheckStatus {
  if (check.isFetching) return { busy: true, label: 'Checking', tone: 'neutral' }

  if (check.isError) return { busy: false, detail: check.error.message, label: 'Unreachable', tone: 'critical' }

  if (check.data) {
    const { distribution, readyNodes, totalNodes, version } = check.data

    return {
      busy: false,
      detail: `${version} · ${distribution.name} · ${readyNodes} of ${plural(totalNodes, 'node')} ready`,
      label: 'Reachable',
      // Reachable but with nodes that are not ready is worth a second look.
      tone: readyNodes < totalNodes ? 'warning' : 'good',
    }
  }

  return { busy: false, label: 'Not checked', tone: 'neutral' }
}

/* ContextCard is a function that shows one kubeconfig context: where it points, whether it is the default or the one
   on screen, any kubeconfig problem that affects it, and an on-demand connection check. */
export function ContextCard({
  info,
  isActive,
  warnings,
  check,
  onCheck,
  onUse,
}: {
  info: ContextInfo
  isActive: boolean
  warnings: ContextWarning[]
  check: UseQueryResult<ClusterInfo>
  onCheck: () => void
  onUse: () => void
}) {
  const status = describeCheck(check)
  const checkable = info.server !== ''

  return (
    <Card className="p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="break-all text-sm font-semibold text-primary">{info.name}</h3>
        <div className="flex gap-2">
          {info.current && <Badge title="The kubeconfig's current context">default</Badge>}
          {isActive && <Badge variant="outline">showing</Badge>}
        </div>
      </div>

      <dl className="mt-3 grid grid-cols-[6rem_1fr] gap-x-3 gap-y-1 text-sm">
        <dt className="text-secondary">Cluster</dt>
        <dd className="break-words text-primary">{info.cluster}</dd>
        <dt className="text-secondary">Server</dt>
        <dd className="break-all font-mono text-xs text-primary">{info.server || 'not defined'}</dd>
        <dt className="text-secondary">User</dt>
        <dd className="break-words text-primary">{info.user || 'none'}</dd>
        {info.namespace && (
          <>
            <dt className="text-secondary">Namespace</dt>
            <dd className="break-words text-primary">{info.namespace}</dd>
          </>
        )}
      </dl>

      {warnings.length > 0 && (
        <p className="mt-3 flex items-center gap-1.5 text-xs text-primary">
          <AlertTriangle aria-hidden className="size-4 shrink-0 text-warning" />
          Affected by a kubeconfig problem (see above)
        </p>
      )}

      <div aria-live="polite" className="mt-3 min-h-10">
        <StatusIndicator tone={status.tone} label={status.label} />
        {status.detail && <p className="mt-1 break-words text-xs text-secondary">{status.detail}</p>}
        {!checkable && <p className="text-xs text-secondary">Its cluster is not defined in the kubeconfig, so it cannot be checked or used.</p>}
      </div>

      <div className="mt-3 flex flex-wrap gap-2">
        <Button onClick={onCheck} disabled={!checkable || status.busy} aria-label={`${check.data || check.isError ? 'Check again' : 'Check connection'}: ${info.name}`}>
          <RefreshCw aria-hidden className={cn('size-4', status.busy && 'animate-spin motion-reduce:animate-none')} />
          {check.data || check.isError ? 'Check again' : 'Check connection'}
        </Button>
        {!isActive && (
          <Button onClick={onUse} disabled={!checkable} aria-label={`Use context: ${info.name}`}>
            Use this context
          </Button>
        )}
      </div>
    </Card>
  )
}