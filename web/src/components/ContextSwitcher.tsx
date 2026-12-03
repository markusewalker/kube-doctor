import { useId } from 'react'

import type { ContextList } from '@/api/types'

/**
 * ContextSwitcher is a function that picks which kubeconfig context the dashboard shows. `value` is the explicit
 * selection, or null for the server's default; choosing the default again clears the selection.
 */
export function ContextSwitcher({
  list,
  value,
  onChange,
}: {
  list: ContextList
  value: string | null
  onChange: (context: string | null) => void
}) {
  const id = useId()
  const shown = value ?? list.current

  return (
    <div className="flex items-center gap-2">
      <label htmlFor={id} className="text-xs text-secondary">
        Context
      </label>
      <select
        id={id}
        value={shown}
        onChange={(event) => onChange(event.target.value === list.current ? null : event.target.value)}
        className="h-9 max-w-[16rem] rounded-lg border border-border bg-surface px-2 text-sm text-primary"
      >
        {!list.current && (
          <option value="" disabled>
            Choose a context
          </option>
        )}
        {list.contexts.map((context) => (
          <option key={context.name} value={context.name}>
            {context.name}
            {context.name === list.current ? ' (default)' : ''}
          </option>
        ))}
      </select>
    </div>
  )
}