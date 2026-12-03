import { Check } from 'lucide-react'
import { useId, useState, type FormEvent } from 'react'
import { Link } from 'react-router'

import { useSaveReport } from '@/api/queries'
import type { SavedReport } from '@/api/types'

import { Button } from './ui/button'

/**
 * SaveReport is a function that saves a snapshot of the cluster's findings so it can be reopened and 
 * compared later.
 */
export function SaveReport({ context, namespace }: { context: string | null; namespace: string | null }) {
  const [open, setOpen] = useState(false)
  const [title, setTitle] = useState('')
  const [notes, setNotes] = useState('')
  const [saved, setSaved] = useState<SavedReport | null>(null)
  const save = useSaveReport()
  const titleId = useId()
  const notesId = useId()

  const submit = (event: FormEvent) => {
    event.preventDefault()
    save.mutate(
      { context, namespace, notes, title },
      {
        onSuccess: (report) => {
          setSaved(report)
          setOpen(false)
          setTitle('')
          setNotes('')
        },
      },
    )
  }

  const close = () => {
    setOpen(false)
    save.reset()
  }

  return (
    <div className="space-y-3">
      {!open && (
        <div className="flex flex-wrap items-center gap-3">
          <Button
            onClick={() => {
              setSaved(null)
              setOpen(true)
            }}
          >
            Save report
          </Button>
          {saved && (
            <p role="status" className="flex items-center gap-2 text-sm text-primary">
              <Check aria-hidden className="size-4 text-good" />
              Saved “{saved.title}”.{' '}
              <Link to={`/reports/${saved.id}`} className="text-accent underline underline-offset-2">
                Open it
              </Link>
            </p>
          )}
        </div>
      )}

      {open && (
        <form onSubmit={submit} aria-label="Save report" className="space-y-3 rounded-xl border border-border bg-surface p-4">
          <p className="text-sm text-secondary">
            Saves what is wrong in {context ?? 'the current cluster'}
            {namespace ? ` (namespace ${namespace})` : ''} right now, so you can come back to it or compare it with a later look.
          </p>

          <div>
            <label htmlFor={titleId} className="block text-xs text-secondary">
              Title (optional)
            </label>
            <input
              id={titleId}
              value={title}
              maxLength={120}
              onChange={(event) => setTitle(event.target.value)}
              placeholder="Named after the cluster and time if left empty"
              className="mt-1 h-9 w-full rounded-lg border border-border bg-surface px-2 text-sm text-primary"
            />
          </div>

          <div>
            <label htmlFor={notesId} className="block text-xs text-secondary">
              Notes (optional)
            </label>
            <textarea
              id={notesId}
              value={notes}
              maxLength={10000}
              rows={3}
              onChange={(event) => setNotes(event.target.value)}
              className="mt-1 w-full rounded-lg border border-border bg-surface px-2 py-1.5 text-sm text-primary"
            />
          </div>

          {save.isError && (
            <p role="alert" className="break-words text-sm text-critical">
              {save.error.message}
            </p>
          )}

          <div className="flex gap-2">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? 'Saving…' : 'Save'}
            </Button>
            <Button variant="ghost" onClick={close} disabled={save.isPending}>
              Cancel
            </Button>
          </div>
        </form>
      )}
    </div>
  )
}