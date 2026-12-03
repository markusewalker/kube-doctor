import { useSearchParams } from 'react-router'
import { useDiagnose } from '@/api/queries'
import type { Severity } from '@/api/types'
import { ErrorNotice, LoadingStatus, Skeleton } from '@/components/Feedback'
import { FindingsFilters } from '@/components/FindingsFilters'
import { ReportView } from '@/components/ReportView'
import { SaveReport } from '@/components/SaveReport'
import { isValidNamespace, parseSeverity } from '@/lib/severity'
import { useActiveContext } from '@/lib/useActiveContext'

// Findings is a function that runs the diagnostic rules and shows what is wrong, why and what to do about it.
export function Findings() {
  const context = useActiveContext()
  const [params, setParams] = useSearchParams()

  // The filters live in the address, so a reload or a shared link shows the same view.
  const minSeverity = parseSeverity(params.get('minSeverity'))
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

  const query = useDiagnose(context, { namespace, minSeverity })
  const filtered = minSeverity !== 'info' || namespace !== null

  return (
    <main className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <h2 className="text-lg font-semibold text-primary">Findings</h2>
        <FindingsFilters
          minSeverity={minSeverity}
          namespace={appliedNamespace}
          onMinSeverity={(severity: Severity) => setParam('minSeverity', severity === 'info' ? null : severity)}
          onNamespace={(value) => setParam('namespace', value || null)}
        />
      </div>

      <SaveReport context={context} namespace={namespace} />

      {query.isPending && <FindingsSkeleton />}
      {query.isError && <ErrorNotice error={query.error} onRetry={() => void query.refetch()} />}
      {query.isSuccess && <ReportView report={query.data} filtered={filtered} />}
    </main>
  )
}

function FindingsSkeleton() {
  return (
    <>
      <LoadingStatus>Loading findings</LoadingStatus>
      <Skeleton className="h-6 w-1/3" />
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <div className="space-y-3">
          <Skeleton className="h-28" />
          <Skeleton className="h-28" />
        </div>
        <Skeleton className="h-64" />
      </div>
    </>
  )
}