import type { UseQueryResult } from '@tanstack/react-query'
import { Link } from 'react-router'

import type { HealthReport, UnavailableDeployment } from '@/api/types'
import { searchWithContext } from '@/lib/context'
import { degradedReasons } from '@/lib/health'
import { useActiveContext } from '@/lib/useActiveContext'

import { ErrorNotice, LoadingStatus, Skeleton } from './Feedback'
import { Meter } from './Meter'
import { StatTile } from './StatTile'
import { StatusIndicator, type Tone } from './StatusIndicator'
import { Card, CardContent, CardHeader, CardTitle } from './ui/card'

function overall(status: string): { tone: Tone; headline: string } {
  if (status === 'Healthy') return { tone: 'good', headline: 'Healthy' }
  if (status === 'Degraded') return { tone: 'warning', headline: 'Degraded' }

  return { tone: 'neutral', headline: status || 'Unknown' }
}

function StatusBanner({ report, className }: { report: HealthReport; className?: string }) {
  const { tone, headline } = overall(report.status)
  const reasons = degradedReasons(report)

  return (
    <Card className={className}>
      <CardContent className="flex flex-wrap items-center justify-between gap-x-8 gap-y-2 pt-5">
        <div>
          <div className="text-xs text-secondary">Overall status</div>
          <StatusIndicator tone={tone} label={headline} className="mt-1 text-2xl font-semibold [&>svg]:size-6" />
        </div>
        <p className="text-sm text-secondary">{reasons.length > 0 ? reasons.join(' · ') : 'All health checks are passing.'}</p>
      </CardContent>
    </Card>
  )
}

/** HealthSection is a function that renders the status banner, readiness meters and pod counts for a health query. */
export function HealthSection({ query }: { query: UseQueryResult<HealthReport> }) {
  if (query.isPending) return <HealthSkeleton />
  if (query.isError) return <ErrorNotice error={query.error} onRetry={() => void query.refetch()} />

  const report = query.data

  return (
    <>
      <StatusBanner report={report} className="lg:col-span-2" />

      <div className="space-y-4">
        <Card>
          <CardHeader>
            <CardTitle>Readiness</CardTitle>
          </CardHeader>
          <CardContent className="space-y-5">
            <Meter label="Nodes" value={report.readyNodes} total={report.totalNodes} noun="ready" />
            <Meter
              label="Deployments"
              value={report.healthyDeployments}
              total={report.totalDeployments}
              noun="available"
              details={<UnavailableList deployments={report.unavailableDeployments ?? []} />}
            />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Pods</CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <StatTile label="Total" value={report.totalPods} />
            <StatTile label="Running" value={report.runningPods} />
            <StatTile label="With restarts" value={report.restartingPods} />
            <StatTile label="Pending" value={report.pendingPods} attention="warning" attentionLabel="Not started" />
            <StatTile label="Failed" value={report.failedPods} attention="critical" attentionLabel="Needs attention" />
            <StatTile label="Crash-looping" value={report.crashLoopingPods} attention="critical" attentionLabel="Needs attention" />
          </CardContent>
        </Card>
      </div>
    </>
  )
}

// UnavailableList is a function that renders a list of deployments that are not fully available.
function UnavailableList({ deployments }: { deployments: UnavailableDeployment[] }) {
  const context = useActiveContext()

  if (deployments.length === 0) return null

  return (
    <>
      <p className="mb-2 text-xs text-secondary">Select a deployment to see it in the cluster's topology.</p>
      <ul aria-label="Unavailable deployments" className="max-h-48 space-y-1 overflow-auto">
        {deployments.map((d) => (
          <li key={`${d.namespace}/${d.name}`}>
            <Link
              to={{ pathname: '/topology', search: searchWithContext(`?view=all&namespace=${encodeURIComponent(d.namespace)}&select=${encodeURIComponent(`Deployment/${d.namespace}/${d.name}`)}`, context) }}
              className="flex items-baseline justify-between gap-3 text-sm text-primary underline-offset-2 hover:underline"
            >
              <span className="break-all">
                {d.namespace}/{d.name}
              </span>
              <span className="shrink-0 text-xs text-secondary">
                {d.availableReplicas}/{d.desiredReplicas} available
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </>
  )
}

function HealthSkeleton() {
  return (
    <>
      <LoadingStatus>Loading health</LoadingStatus>
      <Skeleton className="h-20 lg:col-span-2" />
      <div className="space-y-4">
        <Skeleton className="h-36" />
        <Skeleton className="h-52" />
      </div>
    </>
  )
}