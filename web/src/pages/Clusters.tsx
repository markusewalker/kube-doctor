import { AlertTriangle } from 'lucide-react'
import { useState } from 'react'

import { useClusterChecks, useContexts } from '@/api/queries'
import { ContextCard } from '@/components/ContextCard'
import { ErrorNotice, LoadingStatus, Skeleton } from '@/components/Feedback'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { warningsFor } from '@/lib/context'
import { useActiveContext } from '@/lib/useActiveContext'
import { useSelectedContext } from '@/lib/useSelectedContext'

/**
 * Clusters is a function that lists every context in the kubeconfig. Nothing contacts a cluster until asked: a
 * connection check per context, or all at once, reports whether it is reachable and what it runs.
 * The page is read-only; it never changes the kubeconfig.
 */
export function Clusters() {
  const contexts = useContexts()
  const active = useActiveContext()
  const [, select] = useSelectedContext()
  const [requested, setRequested] = useState<ReadonlySet<string>>(new Set())

  const list = contexts.data
  const names = list?.contexts.map((c) => c.name) ?? []
  const checks = useClusterChecks(names, requested)

  const activeName = active ?? list?.current

  const check = (name: string, index: number) => {
    if (requested.has(name)) void checks[index]?.refetch()
    else setRequested(new Set(requested).add(name))
  }

  const checkAll = () => {
    names.forEach((name, index) => {
      if (requested.has(name)) void checks[index]?.refetch()
    })
    setRequested(new Set(names))
  }

  const anyBusy = checks.some((c) => c.isFetching)

  return (
    <main className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-primary">Clusters</h2>
          <p className="text-sm text-secondary">The contexts in your kubeconfig. Nothing is contacted until you check a connection.</p>
        </div>
        <Button onClick={checkAll} disabled={names.length === 0 || anyBusy}>
          Check all
        </Button>
      </div>

      {contexts.isPending && <ClustersSkeleton />}
      {contexts.isError && <ErrorNotice error={contexts.error} onRetry={() => void contexts.refetch()} />}

      {list && list.contexts.length === 0 && (
        <Card className="p-6 text-center">
          <p className="text-sm font-medium text-primary">No contexts found.</p>
          <p className="mt-1 text-sm text-secondary">Point KubeDoctor at a kubeconfig with --kubeconfig, or set KUBECONFIG.</p>
        </Card>
      )}

      {list && list.warnings.length > 0 && (
        <section id="kubeconfig-problems" aria-labelledby="problems-heading" className="space-y-3">
          <h2 id="problems-heading" className="flex items-center gap-2 text-sm font-semibold text-primary">
            <AlertTriangle aria-hidden className="size-4 text-warning" />
            Kubeconfig problems
          </h2>
          {list.warnings.map((warning) => (
            <Card key={warning.message} className="p-4">
              <p className="break-words text-sm text-primary">{warning.message}</p>
              <p className="mt-2 flex flex-wrap items-center gap-1.5 text-xs text-secondary">
                Affects:
                {warning.contexts.map((name) => (
                  <Badge key={name}>{name}</Badge>
                ))}
              </p>
            </Card>
          ))}
        </section>
      )}

      {list && list.contexts.length > 0 && (
        <ul aria-label="Contexts" className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {list.contexts.map((info, index) => (
            <li key={info.name} className="min-w-0">
              <ContextCard
                info={info}
                isActive={info.name === activeName}
                warnings={warningsFor(list, info.name)}
                check={checks[index]!}
                onCheck={() => check(info.name, index)}
                onUse={() => select(info.name === list.current ? null : info.name)}
              />
            </li>
          ))}
        </ul>
      )}
    </main>
  )
}

function ClustersSkeleton() {
  return (
    <>
      <LoadingStatus>Loading contexts</LoadingStatus>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Skeleton className="h-48" />
        <Skeleton className="h-48" />
      </div>
    </>
  )
}