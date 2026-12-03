import type { Severity } from '@/api/types'

export const severities: Severity[] = ['critical', 'high', 'medium', 'low', 'info']
export const severityLabels: Record<Severity, string> = {
  critical: 'Critical',
  high: 'High',
  medium: 'Medium',
  low: 'Low',
  info: 'Info',
}

/** parseSeverity is a function that reads a severity from a query parameter. */
export function parseSeverity(value: string | null): Severity {
  return severities.find((s) => s === value) ?? 'info'
}

const namespacePattern = /^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/

/** isValidNamespace is a function that reports whether a string can be a namespace name. */
export function isValidNamespace(value: string): boolean {
  return namespacePattern.test(value)
}