import { ArrowRight } from 'lucide-react'
import { Link, useSearchParams } from 'react-router'

import { useReport } from '@/api/queries'
import type { Finding, SavedReport } from '@/api/types'
import { ErrorNotice, LoadingStatus, Skeleton } from '@/components/Feedback'
import { SeverityIndicator } from '@/components/SeverityIndicator'
import { Card } from '@/components/ui/card'
import { compareReports, inOrder, type Comparison } from '@/lib/compare'
import { formatRef, formatTime } from '@/lib/format'
import { severityLabels } from '@/lib/severity'

/** ReportCompare is a function that shows what changed between two saved reports: new, resolved and still present. */
export function ReportCompare() {
  const [params] = useSearchParams()
  const a = params.get('a')
  const b = params.get('b')
  const first = useReport(a)
  const second = useReport(b)

  const back = (
    <Link to="/reports" className="text-sm text-accent underline underline-offset-2">
      ← All reports
    </Link>
  )

  if (!a || !b || a === b) {
    return (
      <main className="space-y-4">
        {back}
        <Card className="p-6 text-center">
          <p className="text-sm font-medium text-primary">Choose two different reports to compare.</p>
          <p className="mt-1 text-sm text-secondary">Tick two on the list, then press “Compare selected”.</p>
        </Card>
      </main>
    )
  }

  const failed = first.isError ? first : second.isError ? second : null

  return (
    <main className="space-y-4">
      {back}
      {(first.isPending || second.isPending) && !failed && (
        <>
          <LoadingStatus>Loading reports</LoadingStatus>
          <Skeleton className="h-8 w-1/2" />
          <Skeleton className="h-40" />
        </>
      )}
      {failed && <ErrorNotice error={failed.error} onRetry={() => void failed.refetch()} />}
      {first.isSuccess && second.isSuccess && <Compared pair={inOrder(first.data, second.data)} />}
    </main>
  )
}

function Compared({ pair: [earlier, later] }: { pair: [SavedReport, SavedReport] }) {
  if (earlier.diagnosis.clusterName !== later.diagnosis.clusterName) {
    return (
      <Card role="alert" className="p-6 text-center">
        <p className="text-sm font-medium text-primary">These reports are from different clusters, so they can’t be compared.</p>
        <p className="mt-1 text-sm text-secondary">
          “{earlier.title}” is from {earlier.diagnosis.clusterName}; “{later.title}” is from {later.diagnosis.clusterName}. Choose two from the same cluster.
        </p>
      </Card>
    )
  }

  const result = compareReports(earlier.diagnosis, later.diagnosis)
  const sameNamespace = (earlier.diagnosis.namespace ?? '') === (later.diagnosis.namespace ?? '')

  return (
    <>
      <h2 className="text-lg font-semibold text-primary">Comparing reports</h2>

      <div className="grid grid-cols-1 items-center gap-3 sm:grid-cols-[1fr_auto_1fr]">
        <Which label="Earlier" savedReport={earlier} />
        <ArrowRight aria-hidden className="hidden size-5 text-secondary sm:block" />
        <Which label="Later" savedReport={later} />
      </div>

      {!sameNamespace && (
        <p role="note" className="rounded-lg border border-border p-3 text-sm text-primary">
          These were taken from different namespaces, so a finding that “appears” or “disappears” may just be somewhere else.
        </p>
      )}

      <p className="text-sm text-secondary">
        {result.added.length} new, {result.resolved.length} resolved, {result.persisting.length} still present
      </p>

      <Group title="New" empty="Nothing new since the earlier report." findings={result.added} />
      <Group title="Resolved" empty="Nothing from the earlier report was resolved." findings={result.resolved} />
      <Persisting items={result.persisting} />
    </>
  )
}

function Which({ label, savedReport }: { label: string; savedReport: SavedReport }) {
  return (
    <Card className="min-w-0 p-3">
      <p className="text-xs text-secondary">{label}</p>
      <Link to={`/reports/${savedReport.id}`} className="break-words text-sm font-semibold text-primary underline-offset-2 hover:underline">
        {savedReport.title}
      </Link>
      <p className="mt-1 break-words text-xs text-secondary">
        {savedReport.diagnosis.clusterName}
        {savedReport.diagnosis.namespace && ` · ${savedReport.diagnosis.namespace}`} · {formatTime(savedReport.createdAt)}
      </p>
    </Card>
  )
}

function FindingRow({ finding, note }: { finding: Finding; note?: string }) {
  return (
    <Card className="p-3">
      <SeverityIndicator severity={finding.severity} />
      <p className="mt-1 text-sm font-semibold text-primary">{finding.title}</p>
      <p className="break-words text-sm text-secondary">{formatRef(finding.resource)}</p>
      {note && <p className="mt-1 text-sm text-primary">{note}</p>}
    </Card>
  )
}

function Group({ title, empty, findings }: { title: string; empty: string; findings: Finding[] }) {
  return (
    <section aria-label={title} className="space-y-2">
      <h3 className="text-sm font-semibold text-primary">
        {title} ({findings.length})
      </h3>
      {findings.length === 0 ? (
        <p className="text-sm text-secondary">{empty}</p>
      ) : (
        <ul className="space-y-2">
          {findings.map((finding) => (
            <li key={finding.id}>
              <FindingRow finding={finding} />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function Persisting({ items }: { items: Comparison['persisting'] }) {
  return (
    <section aria-label="Still present" className="space-y-2">
      <h3 className="text-sm font-semibold text-primary">Still present ({items.length})</h3>
      {items.length === 0 ? (
        <p className="text-sm text-secondary">None of the earlier findings are still there.</p>
      ) : (
        <ul className="space-y-2">
          {items.map(({ earlier, later, severityChanged }) => (
            <li key={later.id}>
              <FindingRow
                finding={later}
                note={severityChanged ? `Severity changed from ${severityLabels[earlier.severity]} to ${severityLabels[later.severity]}.` : undefined}
              />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}