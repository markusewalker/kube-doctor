import type { DiagnosticReport, Finding, SavedReport } from '@/api/types'

import { severities } from './severity'

export interface Persisting {
  earlier: Finding
  later: Finding
  severityChanged: boolean
}

export interface Comparison {
  added: Finding[]
  persisting: Persisting[]
  resolved: Finding[]
}

const rank = (finding: Finding) => severities.indexOf(finding.severity)
const bySeverity = (a: Finding, b: Finding) => rank(a) - rank(b) || a.id.localeCompare(b.id)

/**
 * compareReports is a function that sorts the findings of two reports into new, resolved and persisting. A finding's id is the
 * rule plus the resource it is about, so it is the same problem when it has the same id in both.
 */
export function compareReports(earlier: DiagnosticReport, later: DiagnosticReport): Comparison {
  const before = new Map(earlier.findings.map((finding) => [finding.id, finding]))
  const after = new Map(later.findings.map((finding) => [finding.id, finding]))

  const persisting: Persisting[] = []

  for (const [id, now] of after) {
    const was = before.get(id)
    if (was) persisting.push({ earlier: was, later: now, severityChanged: was.severity !== now.severity })
  }

  return {
    added: [...after.values()].filter((finding) => !before.has(finding.id)).sort(bySeverity),
    persisting: persisting.sort((a, b) => bySeverity(a.later, b.later)),
    resolved: [...before.values()].filter((finding) => !after.has(finding.id)).sort(bySeverity),
  }
}

/** inOrder is a function that returns two reports as [older, newer]; when captured at the same moment, the order given is kept. */
export function inOrder(a: SavedReport, b: SavedReport): [SavedReport, SavedReport] {
  return Date.parse(b.createdAt) < Date.parse(a.createdAt) ? [b, a] : [a, b]
}