import { useId, useState } from 'react'

import { isValidNamespace } from '@/lib/severity'

/**
 * NamespaceField is a function that renders an input field for selecting a namespace. It validates the 
 * input and calls `onChange` with the new namespace when it is valid.
 */
export function NamespaceField({ value, onChange }: { value: string; onChange: (namespace: string) => void }) {
  const inputId = useId()
  const errorId = useId()
  const [typedInvalid, setTypedInvalid] = useState(false)
  const invalid = typedInvalid || (value !== '' && !isValidNamespace(value))

  const commit = (raw: string) => {
    const next = raw.trim()

    if (next !== '' && !isValidNamespace(next)) {
      setTypedInvalid(true)

      return
    }

    setTypedInvalid(false)
    if (next !== value) onChange(next)
  }

  return (
    <form
      className="flex flex-wrap items-end gap-3"
      onSubmit={(event) => {
        event.preventDefault()
        commit(new FormData(event.currentTarget).get('namespace')?.toString() ?? '')
      }}
    >
      <div>
        <label htmlFor={inputId} className="block text-xs text-secondary">
          Namespace
        </label>
        <input
          key={value}
          id={inputId}
          name="namespace"
          defaultValue={value}
          placeholder="All namespaces"
          autoComplete="off"
          spellCheck={false}
          aria-invalid={invalid}
          aria-describedby={invalid ? errorId : undefined}
          onBlur={(event) => commit(event.target.value)}
          className="mt-1 h-9 w-48 rounded-lg border border-border bg-surface px-2 text-sm text-primary placeholder:text-secondary"
        />
      </div>

      {invalid && (
        <p id={errorId} className="pb-2 text-xs text-primary">
          Not a valid namespace name: use lowercase letters, digits and hyphens.
        </p>
      )}
    </form>
  )
}