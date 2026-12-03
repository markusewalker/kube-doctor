import { useId } from 'react'

import { NamespaceField } from './NamespaceField'

export type TopologyViewChoice = 'findings' | 'all'

const viewLabels: Record<TopologyViewChoice, string> = {
  findings: 'Resources with findings',
  all: 'All resources',
}

/**
 * TopologyFilters is a function that chooses which resources the graph shows: only those involved in findings, 
 * or all of them, optionally within one namespace.
 */
export function TopologyFilters({
  view,
  namespace,
  onView,
  onNamespace,
}: {
  view: TopologyViewChoice
  namespace: string
  onView: (view: TopologyViewChoice) => void
  onNamespace: (namespace: string) => void
}) {
  const viewId = useId()

  return (
    <div className="flex flex-wrap items-end gap-3">
      <div>
        <label htmlFor={viewId} className="block text-xs text-secondary">
          Show
        </label>
        <select
          id={viewId}
          value={view}
          onChange={(event) => onView(event.target.value as TopologyViewChoice)}
          className="mt-1 h-9 rounded-lg border border-border bg-surface px-2 text-sm text-primary"
        >
          {(Object.keys(viewLabels) as TopologyViewChoice[]).map((choice) => (
            <option key={choice} value={choice}>
              {viewLabels[choice]}
            </option>
          ))}
        </select>
      </div>

      <NamespaceField value={namespace} onChange={onNamespace} />
    </div>
  )
}