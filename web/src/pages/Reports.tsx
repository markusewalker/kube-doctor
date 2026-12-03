import { useState } from 'react'
import { Link, useNavigate } from 'react-router'

import { useDeleteReport, useReports } from '@/api/queries'
import type { SavedReportSummary } from '@/api/types'
import { ErrorNotice, LoadingStatus, Skeleton } from '@/components/Feedback'
import { SeverityIndicator } from '@/components/SeverityIndicator'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { formatTime } from '@/lib/format'
import { severities, severityLabels } from '@/lib/severity'

/** Reports is a function that lists the saved reports, and lets two be picked to compare. */
export function Reports() {
  const query = useReports()
  const navigate = useNavigate()
  const [picked, setPicked] = useState<string[]>([])

  const pickedCluster = query.data?.find((item) => item.id === picked[0])?.clusterName
  const toggle = (id: string) => setPicked((current) => (current.includes(id) ? current.filter((x) => x !== id) : [...current, id]))
  const compare = () => {
    const [a, b] = picked

    if (a && b) navigate(`/reports/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`)
  }

  return (
    <main className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h2 className="text-lg font-semibold text-primary">Reports</h2>
          <p className="mt-1 text-sm text-secondary">Snapshots of what was wrong at a moment in time. Pick two to see what changed.</p>
        </div>
        <Button onClick={compare} disabled={picked.length !== 2}>
          Compare selected{picked.length > 0 && ` (${picked.length}/2)`}
        </Button>
      </div>

      {query.isPending && (
        <>
          <LoadingStatus>Loading reports</LoadingStatus>
          <Skeleton className="h-20" />
          <Skeleton className="h-20" />
        </>
      )}
      {query.isError && <ErrorNotice error={query.error} onRetry={() => void query.refetch()} />}
      {query.isSuccess && query.data.length === 0 && (
        <Card className="p-6 text-center">
          <p className="text-sm font-medium text-primary">No saved reports yet.</p>
          <p className="mt-1 text-sm text-secondary">
            Open <Link to="/findings" className="text-accent underline underline-offset-2">Findings</Link> and choose “Save report” to keep a snapshot.
          </p>
        </Card>
      )}
      {query.isSuccess && query.data.length > 0 && (
        <ul aria-label="Saved reports" className="space-y-3">
          {query.data.map((item) => (
            <li key={item.id}>
              <Row
                item={item}
                checked={picked.includes(item.id)}
                otherCluster={pickedCluster !== undefined && item.clusterName !== pickedCluster && !picked.includes(item.id)}
                disabled={picked.length >= 2 && !picked.includes(item.id)}
                onToggle={() => toggle(item.id)} onDeleted={() => setPicked((current) => current.filter((x) => x !== item.id))} />
            </li>
          ))}
        </ul>
      )}
    </main>
  )
}

function Row({
  item,
  checked,
  disabled,
  otherCluster,
  onToggle,
  onDeleted,
}: {
  item: SavedReportSummary
  checked: boolean
  disabled: boolean
  otherCluster: boolean
  onToggle: () => void
  onDeleted: () => void
}) {
  const [confirming, setConfirming] = useState(false)
  const remove = useDeleteReport(item.id)
  const found = severities.filter((severity) => item.findings[severity] > 0)

  return (
    <Card className="flex items-start gap-3 p-4">
      <input type="checkbox" checked={checked} disabled={disabled || otherCluster} onChange={onToggle} aria-label={`Select ${item.title} to compare`} className="mt-1 size-4" />
      <div className="min-w-0 flex-1">
        <Link to={`/reports/${item.id}`} className="break-words text-sm font-semibold text-primary underline-offset-2 hover:underline">
          {item.title}
        </Link>
        <p className="mt-1 break-words text-xs text-secondary">
          {item.clusterName}
          {item.namespace && ` · namespace ${item.namespace}`} · {formatTime(item.createdAt)}
        </p>
        {otherCluster && <p className="mt-1 text-xs text-secondary">Different clusters cannot compare reports.</p>}
        {found.length > 0 ? (
          <ul aria-label="Findings by severity" className="mt-2 flex flex-wrap gap-x-5 gap-y-1">
            {found.map((severity) => (
              <li key={severity}>
                <SeverityIndicator severity={severity} label={`${item.findings[severity]} ${severityLabels[severity].toLowerCase()}`} />
              </li>
            ))}
          </ul>
        ) : (
          <p className="mt-2 text-sm text-secondary">No findings.</p>
        )}

        {confirming && (
          <div role="alertdialog" aria-label={`Delete ${item.title}?`} className="mt-3 space-y-2 rounded-lg border border-border p-3">
            <p className="text-sm text-primary">Delete “{item.title}”? This cannot be undone.</p>
            {remove.isError && (
              <p role="alert" className="break-words text-sm text-critical">
                {remove.error.message}
              </p>
            )}
            <div className="flex gap-2">
              <Button disabled={remove.isPending} onClick={() => remove.mutate(undefined, { onSuccess: onDeleted })}>
                {remove.isPending ? 'Deleting…' : 'Delete report'}
              </Button>
              <Button variant="ghost" disabled={remove.isPending} onClick={() => setConfirming(false)}>
                Cancel
              </Button>
            </div>
          </div>
        )}
      </div>
      {!confirming && (
        <Button variant="ghost" onClick={() => setConfirming(true)} aria-label={`Delete ${item.title}`}>
          Delete
        </Button>
      )}
    </Card>
  )
}