import { useId, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router'

import { useDeleteReport, useReport, useUpdateReport } from '@/api/queries'
import { ApiError } from '@/api/client'
import type { SavedReport } from '@/api/types'
import { ErrorNotice, LoadingStatus, Skeleton } from '@/components/Feedback'
import { ReportView } from '@/components/ReportView'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { formatTime } from '@/lib/format'

/** ReportDetail is a function that shows one saved report: its notes, and the report exactly as it was found. */
export function ReportDetail() {
  const { id = '' } = useParams()
  const query = useReport(id)

  return (
    <main className="space-y-4">
      <Link to="/reports" className="text-sm text-accent underline underline-offset-2">
        ← All reports
      </Link>

      {query.isPending && (
        <>
          <LoadingStatus>Loading report</LoadingStatus>
          <Skeleton className="h-8 w-1/2" />
          <Skeleton className="h-40" />
        </>
      )}
      {query.isError &&
        (query.error instanceof ApiError && query.error.status === 404 ? (
          <Card className="p-6 text-center">
            <p className="text-sm font-medium text-primary">This report no longer exists.</p>
            <p className="mt-1 text-sm text-secondary">It may have been deleted.</p>
          </Card>
        ) : (
          <ErrorNotice error={query.error} onRetry={() => void query.refetch()} />
        ))}
      {query.isSuccess && <Loaded savedReport={query.data} />}
    </main>
  )
}

function Loaded({ savedReport }: { savedReport: SavedReport }) {
  const [editing, setEditing] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const remove = useDeleteReport(savedReport.id)
  const navigate = useNavigate()

  const { diagnosis } = savedReport

  return (
    <>
      <div className="space-y-2">
        <h2 className="break-words text-lg font-semibold text-primary">{savedReport.title}</h2>
        <p className="break-words text-sm text-secondary">
          {diagnosis.clusterName}
          {diagnosis.namespace && ` · namespace ${diagnosis.namespace}`} · captured {formatTime(savedReport.createdAt)}
        </p>

        {!editing && (
          <>
            {savedReport.notes ? (
              <p className="whitespace-pre-wrap break-words text-sm text-primary">{savedReport.notes}</p>
            ) : (
              <p className="text-sm text-secondary">No notes.</p>
            )}

            <div className="flex flex-wrap items-center gap-2">
              <Button onClick={() => setEditing(true)}>Edit details</Button>
              {!confirming && (
                <Button variant="ghost" onClick={() => setConfirming(true)}>
                  Delete
                </Button>
              )}
            </div>
          </>
        )}

        {confirming && (
          <div role="alertdialog" aria-label="Delete this report?" className="space-y-2 rounded-lg border border-border p-3">
            <p className="text-sm text-primary">Delete “{savedReport.title}”? This cannot be undone.</p>
            {remove.isError && (
              <p role="alert" className="break-words text-sm text-critical">
                {remove.error.message}
              </p>
            )}
            <div className="flex gap-2">
              <Button disabled={remove.isPending} onClick={() => remove.mutate(undefined, { onSuccess: () => navigate('/reports', { replace: true }) })}>
                {remove.isPending ? 'Deleting…' : 'Delete report'}
              </Button>
              <Button variant="ghost" disabled={remove.isPending} onClick={() => setConfirming(false)}>
                Cancel
              </Button>
            </div>
          </div>
        )}

        {editing && <EditForm savedReport={savedReport} onDone={() => setEditing(false)} />}
      </div>

      <ReportView report={diagnosis} filtered={false} />
    </>
  )
}

function EditForm({ savedReport, onDone }: { savedReport: SavedReport; onDone: () => void }) {
  const [title, setTitle] = useState(savedReport.title)
  const [notes, setNotes] = useState(savedReport.notes)
  const update = useUpdateReport(savedReport.id)
  const titleId = useId()
  const notesId = useId()

  const submit = (event: FormEvent) => {
    event.preventDefault()

    // Only what changed is sent.
    const change: { notes?: string; title?: string } = {}
    if (title !== savedReport.title) change.title = title
    if (notes !== savedReport.notes) change.notes = notes

    if (Object.keys(change).length === 0) return onDone()

    update.mutate(change, { onSuccess: onDone })
  }

  return (
    <form onSubmit={submit} aria-label="Edit report" className="space-y-3 rounded-xl border border-border bg-surface p-4">
      <div>
        <label htmlFor={titleId} className="block text-xs text-secondary">
          Title
        </label>
        <input
          id={titleId}
          value={title}
          maxLength={120}
          onChange={(event) => setTitle(event.target.value)}
          className="mt-1 h-9 w-full rounded-lg border border-border bg-surface px-2 text-sm text-primary"
        />
      </div>
      <div>
        <label htmlFor={notesId} className="block text-xs text-secondary">
          Notes
        </label>
        <textarea
          id={notesId}
          value={notes}
          maxLength={10000}
          rows={4}
          onChange={(event) => setNotes(event.target.value)}
          className="mt-1 w-full rounded-lg border border-border bg-surface px-2 py-1.5 text-sm text-primary"
        />
      </div>

      {update.isError && (
        <p role="alert" className="break-words text-sm text-critical">
          {update.error.message}
        </p>
      )}

      <div className="flex gap-2">
        <Button type="submit" disabled={update.isPending}>
          {update.isPending ? 'Saving…' : 'Save changes'}
        </Button>
        <Button variant="ghost" onClick={onDone} disabled={update.isPending}>
          Cancel
        </Button>
      </div>
    </form>
  )
}