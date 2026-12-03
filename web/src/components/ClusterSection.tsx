import type { UseQueryResult } from '@tanstack/react-query'

import type { ClusterInfo, Identification } from '@/api/types'
import { runtimeLabel } from '@/lib/health'

import { ErrorNotice, LoadingStatus, Skeleton } from './Feedback'
import { NodesTable } from './NodesTable'
import { Badge } from './ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from './ui/card'

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[8rem_1fr] gap-3 py-2 text-sm">
      <dt className="text-secondary">{label}</dt>
      <dd className="min-w-0 break-words text-primary">{children}</dd>
    </div>
  )
}

function Detected({ result }: { result: Identification }) {
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      {result.name}
      {result.confidence && <Badge>{result.confidence} confidence</Badge>}
    </span>
  )
}

// ClusterSection is a function that renders the cluster details and the node inventory for a cluster query.
export function ClusterSection({ query }: { query: UseQueryResult<ClusterInfo> }) {
  if (query.isPending) return <ClusterSkeleton />
  if (query.isError) return <ErrorNotice error={query.error} onRetry={() => void query.refetch()} />

  const info = query.data

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>Cluster</CardTitle>
        </CardHeader>
        <CardContent className="pt-2">
          <dl className="divide-y divide-border">
            <Field label="Context">{info.context}</Field>
            <Field label="Cluster">{info.cluster}</Field>
            <Field label="API endpoint">
              <span className="font-mono text-xs">{info.apiEndpoint}</span>
            </Field>
            <Field label="Kubernetes">{info.version}</Field>
            <Field label="Platform">{info.platform}</Field>
            <Field label="Distribution">
              <Detected result={info.distribution} />
            </Field>
            <Field label="Provider">
              <Detected result={info.provider} />
            </Field>
          </dl>
        </CardContent>
      </Card>

      <NodesTable nodes={info.nodes} runtimeLabel={runtimeLabel} className="lg:col-span-2" />
    </>
  )
}

function ClusterSkeleton() {
  return (
    <>
      <LoadingStatus>Loading cluster details</LoadingStatus>
      <Skeleton className="h-96" />
      <Skeleton className="h-40 lg:col-span-2" />
    </>
  )
}