import { lazy, Suspense, useState } from 'react'
import { useSearchParams } from 'react-router'

import { useTopology } from '@/api/queries'
import type { Topology as TopologyData } from '@/api/types'
import { ErrorNotice, LoadingStatus, Skeleton } from '@/components/Feedback'
import { NodeDetails } from '@/components/NodeDetails'
import { StatusIndicator } from '@/components/StatusIndicator'
import { TopologyFilters, type TopologyViewChoice } from '@/components/TopologyFilters'
import { TopologyList } from '@/components/TopologyList'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { isValidNamespace } from '@/lib/severity'
import { summarize } from '@/lib/topology'
import { useActiveContext } from '@/lib/useActiveContext'
import { cn, plural } from '@/lib/utils'

const TopologyCanvas = lazy(() => import('@/components/TopologyCanvas'))

type Display = 'graph' | 'list'

/**
 * Topology is a function that shows how resources relate (deployments, replica sets, pods and nodes), 
 * with their health and findings. */
export function Topology() {
  const context = useActiveContext()
  const [params, setParams] = useSearchParams()

  const view: TopologyViewChoice = params.get('view') === 'all' ? 'all' : 'findings'
  const display: Display = params.get('display') === 'list' ? 'list' : 'graph'
  const appliedNamespace = params.get('namespace') ?? ''
  const namespace = appliedNamespace !== '' && isValidNamespace(appliedNamespace) ? appliedNamespace : null

  const setParam = (name: string, value: string | null) =>
    setParams(
      (previous) => {
        const next = new URLSearchParams(previous)

        if (value) next.set(name, value)
        else next.delete(name)

        return next
      },
      { replace: true },
    )

  const initialSelection = params.get('select')

  const query = useTopology(context, { namespace, view })

  return (
    <main className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <h2 className="text-lg font-semibold text-primary">Topology</h2>
        <TopologyFilters
          view={view}
          namespace={appliedNamespace}
          onView={(choice) => setParam('view', choice === 'findings' ? null : choice)}
          onNamespace={(value) => setParam('namespace', value || null)}
        />
      </div>

      {query.isPending && <TopologySkeleton />}
      {query.isError && <ErrorNotice error={query.error} onRetry={() => void query.refetch()} />}
      {query.isSuccess && (
        <Loaded
          topology={query.data}
          view={view}
          display={display}
          onDisplay={(next) => setParam('display', next === 'graph' ? null : next)}
          context={context}
          initialSelection={initialSelection}
        />
      )}
    </main>
  )
}

function Loaded({ topology, view, display, onDisplay, context, initialSelection }: { topology: TopologyData; view: TopologyViewChoice; display: Display; onDisplay: (display: Display) => void; context: string | null; initialSelection: string | null }) {
  // A link can open the page with one resource already selected (?select=Deployment/shop/api).
  const [selectedId, setSelectedId] = useState<string | null>(initialSelection)
  const selected = topology.nodes.find((n) => n.id === selectedId) ?? null

  if (topology.nodes.length === 0) {
    return (
      <Card className="p-6 text-center">
        <p className="text-sm font-medium text-primary">{view === 'findings' ? 'Nothing to show: there are no findings.' : 'No resources found.'}</p>
        <p className="mt-1 text-sm text-secondary">
          {view === 'findings' ? 'Choose "All resources" to see every deployment, pod and node.' : 'There is nothing in this namespace or cluster yet.'}
        </p>
      </Card>
    )
  }

  const { attention, resources } = summarize(topology)

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-secondary">
          {plural(resources, 'resource')}, {attention === 0 ? 'none needing attention' : `${attention} needing attention`}
        </p>
        <div role="group" aria-label="Display" className="flex gap-1">
          {(['graph', 'list'] as const).map((choice) => (
            <Button key={choice} onClick={() => onDisplay(choice)} aria-pressed={display === choice} className={cn(display === choice && 'border-accent bg-page')}>
              {choice === 'graph' ? 'Graph' : 'List'}
            </Button>
          ))}
        </div>
      </div>

      {topology.omitted > 0 && (
        <p role="note" className="text-sm text-secondary">
          {plural(topology.omitted, 'pod')} {topology.omitted === 1 ? 'is' : 'are'} not shown, to keep the picture readable. Pods that need attention are always shown; choose a namespace to see more.
        </p>
      )}

      <div className={cn('grid grid-cols-1 gap-4', display === 'list' && 'lg:grid-cols-[2fr_1fr] lg:items-start')}>
        <div className="min-w-0 space-y-2">
          {display === 'graph' ? (
            <Suspense fallback={<Skeleton className="h-[420px] sm:h-[560px]" />}>
              <TopologyCanvas topology={topology} selectedId={selectedId} onSelect={setSelectedId} />
            </Suspense>
          ) : (
            <TopologyList topology={topology} selectedId={selectedId} onSelect={setSelectedId} />
          )}
          <Legend />
        </div>

        <div className="min-w-0">
          {selected ? (
            <NodeDetails topology={topology} node={selected} context={context} />
          ) : (
            <Card className="p-4">
              <p className="text-sm text-secondary">{display === 'graph' ? 'Select a resource in the graph to see its details.' : 'Select a resource to see its details.'}</p>
            </Card>
          )}
        </div>
      </div>
    </>
  )
}

function Legend() {
  return (
    <ul aria-label="Legend" className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-secondary">
      <li>
        <StatusIndicator tone="good" label="Healthy" className="text-xs" />
      </li>
      <li>
        <StatusIndicator tone="warning" label="Needs a look" className="text-xs" />
      </li>
      <li>
        <StatusIndicator tone="critical" label="Unhealthy" className="text-xs" />
      </li>
      <li>
        <StatusIndicator tone="neutral" label="Idle or unknown" className="text-xs" />
      </li>
      <li>Solid line: owns</li>
      <li>Dashed line: runs on</li>
    </ul>
  )
}

function TopologySkeleton() {
  return (
    <>
      <LoadingStatus>Loading topology</LoadingStatus>
      <Skeleton className="h-[420px] sm:h-[560px]" />
    </>
  )
}