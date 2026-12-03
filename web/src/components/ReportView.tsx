import type { DiagnosticReport } from '@/api/types'
import { severities, severityLabels } from '@/lib/severity'

import { FindingList } from './FindingList'
import { RootCauseList } from './RootCauseList'
import { SeverityIndicator } from './SeverityIndicator'
import { Card } from './ui/card'

/**
 * ReportView is a function that shows a diagnostic report: what is wrong on one side, why and what to do 
 * on the other. It is used for a live diagnosis and for a saved report. `filtered` only changes what an 
 * empty report says.
 */
export function ReportView({ report, filtered }: { report: DiagnosticReport; filtered: boolean }) {
  if (report.findings.length === 0) {
    return (
      <Card className="p-6 text-center">
        <p className="text-sm font-medium text-primary">{filtered ? 'No findings match these filters.' : 'No issues found.'}</p>
        <p className="mt-1 text-sm text-secondary">
          {filtered ? 'Widen the severity or namespace to see more.' : 'None of the diagnostic rules found a problem in this cluster.'}
        </p>
      </Card>
    )
  }

  const { summary } = report

  return (
    <>
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <p className="text-sm text-secondary">
          {summary.total} {summary.total === 1 ? 'finding' : 'findings'}
        </p>
        <ul aria-label="Findings by severity" className="flex flex-wrap gap-x-5 gap-y-1">
          {severities
            .filter((severity) => summary[severity] > 0)
            .map((severity) => (
              <li key={severity}>
                <SeverityIndicator severity={severity} label={`${summary[severity]} ${severityLabels[severity].toLowerCase()}`} />
              </li>
            ))}
        </ul>
      </div>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2 lg:items-start">
        <section aria-labelledby="findings-heading" className="min-w-0 space-y-3">
          <h2 id="findings-heading" className="text-sm font-semibold text-primary">
            What is wrong
          </h2>
          <FindingList findings={report.findings} causes={report.rootCauses} />
        </section>

        <section aria-labelledby="causes-heading" className="min-w-0 space-y-3">
          <h2 id="causes-heading" className="text-sm font-semibold text-primary">
            Why / What to do
          </h2>
          {report.rootCauses.length > 0 ? (
            <RootCauseList causes={report.rootCauses} findings={report.findings} />
          ) : (
            <p className="text-sm text-secondary">No probable cause could be identified for these findings.</p>
          )}
        </section>
      </div>
    </>
  )
}