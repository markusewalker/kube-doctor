import { useId } from 'react'

import type { Severity } from '@/api/types'
import { severities } from '@/lib/severity'

import { NamespaceField } from './NamespaceField'

const minSeverityLabels: Record<Severity, string> = {
  info: 'All severities',
  low: 'Low and above',
  medium: 'Medium and above',
  high: 'High and above',
  critical: 'Critical only',
}

// FindingsFilters is a function that filters by minimum severity and by namespace
export function FindingsFilters({
  minSeverity,
  namespace,
  onMinSeverity,
  onNamespace,
}: {
  minSeverity: Severity
  namespace: string
  onMinSeverity: (severity: Severity) => void
  onNamespace: (namespace: string) => void
}) {
  const severityId = useId()

  return (
    <div className="flex flex-wrap items-end gap-3">
      <div>
        <label htmlFor={severityId} className="block text-xs text-secondary">
          Severity
        </label>
        <select
          id={severityId}
          value={minSeverity}
          onChange={(event) => onMinSeverity(event.target.value as Severity)}
          className="mt-1 h-9 rounded-lg border border-border bg-surface px-2 text-sm text-primary"
        >
          {severities
            .slice()
            .reverse()
            .map((severity) => (
              <option key={severity} value={severity}>
                {minSeverityLabels[severity]}
              </option>
            ))}
        </select>
      </div>

      <NamespaceField value={namespace} onChange={onNamespace} />
    </div>
  )
}