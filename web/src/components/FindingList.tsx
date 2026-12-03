import type { Finding, RootCause } from '@/api/types'
import { formatRef } from '@/lib/format'
import { jumpTo } from '@/lib/jump'

import { SeverityIndicator } from './SeverityIndicator'
import { Card } from './ui/card'

// causeNumbers is a function that maps each finding ID to the numbers of the causes that explain it.
export function causeNumbers(causes: RootCause[]): Map<string, number[]> {
  const numbers = new Map<string, number[]>()

  causes.forEach((cause, index) => {
    for (const id of cause.findingIds) numbers.set(id, [...(numbers.get(id) ?? []), index + 1])
  })

  return numbers
}

/* FindingList is a function that lists findings, most severe first as the server orders them, each 
   pointing at its causes. */
export function FindingList({ findings, causes }: { findings: Finding[]; causes: RootCause[] }) {
  const numbers = causeNumbers(causes)

  return (
    <ol className="space-y-3">
      {findings.map((finding, index) => {
        const explainedBy = numbers.get(finding.id) ?? []
        const evidence = finding.evidence ?? []

        return (
          <li key={finding.id} id={`finding-${index + 1}`}>
            <Card className="p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <SeverityIndicator severity={finding.severity} />
                <span className="font-mono text-xs text-secondary">{finding.ruleId}</span>
              </div>

              <h3 className="mt-2 text-sm font-semibold text-primary">{finding.title}</h3>
              <p className="mt-1 break-words text-sm text-secondary">
                {formatRef(finding.resource)}
                {finding.description && ` - ${finding.description}`}
              </p>

              {explainedBy.length > 0 && (
                <p className="mt-2 text-sm text-primary">
                  {explainedBy.length === 1 ? 'Probable cause: ' : 'Probable causes: '}
                  {explainedBy.map((n, i) => (
                    <span key={n}>
                      {i > 0 && ', '}
                      <a href={`#cause-${n}`} onClick={(e) => jumpTo(e, `cause-${n}`)} className="text-accent underline underline-offset-2">
                        cause {n}
                      </a>
                    </span>
                  ))}
                </p>
              )}

              {evidence.length > 0 && (
                <details className="mt-2 text-sm">
                  <summary className="cursor-pointer text-secondary">Evidence ({evidence.length})</summary>
                  <ul className="mt-2 list-disc space-y-1 pl-5 text-secondary">
                    {evidence.map((line) => (
                      <li key={line} className="break-words">
                        {line}
                      </li>
                    ))}
                  </ul>
                </details>
              )}
            </Card>
          </li>
        )
      })}
    </ol>
  )
}