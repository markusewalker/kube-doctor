import type { Finding, RootCause } from '@/api/types'
import { formatRef } from '@/lib/format'
import { jumpTo } from '@/lib/jump'

import { CommandBlock } from './CommandBlock'
import { Badge } from './ui/badge'
import { Card } from './ui/card'

// RootCauseList is a function that explains the findings: each cause with its reason, evidence and recommended steps.
export function RootCauseList({ causes, findings }: { causes: RootCause[]; findings: Finding[] }) {
  const position = new Map(findings.map((finding, index) => [finding.id, index + 1]))
  const byId = new Map(findings.map((finding) => [finding.id, finding]))

  return (
    <ol className="space-y-3">
      {causes.map((cause, index) => {
        const evidence = cause.evidence ?? []

        return (
          <li key={cause.id} id={`cause-${index + 1}`}>
            <Card className="p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-sm font-semibold text-primary">
                  {index + 1}. {cause.kind}
                </h3>
                <Badge title={cause.confidenceReason}>{cause.confidence} confidence</Badge>
              </div>

              <p className="mt-1 break-words text-sm text-primary">{cause.summary}</p>
              {cause.reason && (
                <p className="mt-2 break-words text-sm text-primary">
                  <span className="text-secondary">Reason: </span>
                  {cause.reason}
                </p>
              )}
              <p className="mt-1 text-xs text-secondary">
                Found on {formatRef(cause.resource)}. Confidence is {cause.confidence} because {cause.confidenceReason}.
              </p>

              <p className="mt-3 text-sm text-secondary">
                Explains {cause.findingIds.length === 1 ? '1 finding' : `${cause.findingIds.length} findings`}:
              </p>
              <ul className="mt-1 space-y-0.5 text-sm">
                {cause.findingIds.map((id) => (
                  <li key={id}>
                    <a
                      href={`#finding-${position.get(id) ?? ''}`}
                      onClick={(e) => jumpTo(e, `finding-${position.get(id) ?? ''}`)}
                      className="text-accent underline underline-offset-2">
                      {byId.get(id)?.title ?? id}
                    </a>
                    <span className="text-secondary">{byId.get(id) && ` (${formatRef(byId.get(id)!.resource)})`}</span>
                  </li>
                ))}
              </ul>

              {evidence.length > 0 && (
                <details className="mt-3 text-sm">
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

              {cause.remediations.length > 0 && (
                <details className="mt-3 text-sm">
                  <summary className="cursor-pointer font-semibold text-primary">
                    Recommended steps ({cause.remediations.length})
                  </summary>
                  <ol className="mt-2 space-y-3">
                    {cause.remediations.map((step, stepIndex) => (
                      <li key={`${step.title}-${stepIndex}`} className="text-sm">
                        <span className="font-medium text-primary">
                          {stepIndex + 1}. {step.title}
                        </span>
                        {step.description && <p className="mt-1 text-secondary">{step.description}</p>}
                        {step.commands && step.commands.length > 0 && (
                          <div className="mt-2 space-y-2">
                            {step.commands.map((command) => (
                              <CommandBlock key={command.display} command={command.display} />
                            ))}
                          </div>
                        )}
                      </li>
                    ))}
                  </ol>
                </details>
              )}
            </Card>
          </li>
        )
      })}
    </ol>
  )
}