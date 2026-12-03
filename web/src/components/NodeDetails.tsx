import { Link } from 'react-router'

import type { Topology, TopologyNode } from '@/api/types'
import { withParams } from '@/api/path'
import { relationsOf, statusLabels, statusTone } from '@/lib/topology'

import { SeverityIndicator } from './SeverityIndicator'
import { StatusIndicator } from './StatusIndicator'
import { Card } from './ui/card'

function Names({ label, nodes }: { label: string; nodes: TopologyNode[] }) {
  if (nodes.length === 0) return null

  return (
    <>
      <dt className="text-secondary">{label}</dt>
      <dd className="break-words text-primary">{nodes.map((n) => `${n.kind} ${n.name}`).join(', ')}</dd>
    </>
  )
}

/** NodeDetails is a function that explains the selected resource: its health, how it connects to others
 * and the findings about it. */
export function NodeDetails({ topology, node, context }: { topology: Topology; node: TopologyNode; context: string | null }) {
  const relations = relationsOf(topology, node.id)
  const placeholder = node.kind === 'More'
  const findingsHref = withParams('/findings', { context, namespace: node.namespace })

  return (
    <Card className="p-4" aria-label={`Details of ${node.name}`}>
      <h3 className="break-all text-sm font-semibold text-primary">
        {placeholder ? node.name : `${node.kind} ${node.name}`}
      </h3>

      {!placeholder && (
        <div className="mt-2">
          <StatusIndicator tone={statusTone(node.status)} label={node.detail ? `${statusLabels[node.status]}: ${node.detail}` : statusLabels[node.status]} />
        </div>
      )}
      {placeholder && <p className="mt-1 text-sm text-secondary">{node.detail}</p>}

      <dl className="mt-3 grid grid-cols-[7rem_1fr] gap-x-3 gap-y-1 text-sm">
        {node.namespace && (
          <>
            <dt className="text-secondary">Namespace</dt>
            <dd className="break-words text-primary">{node.namespace}</dd>
          </>
        )}
        <Names label="Owned by" nodes={relations.ownedBy} />
        <Names label="Owns" nodes={relations.owns} />
        <Names label="Runs on" nodes={relations.runsOn} />
        <Names label="Hosts" nodes={relations.hosts} />
      </dl>

      {node.findings.length > 0 && (
        <div className="mt-3">
          <h4 className="text-sm font-semibold text-primary">Findings</h4>
          <ul className="mt-1 space-y-1">
            {node.findings.map((finding) => (
              <li key={finding.id} className="flex flex-wrap items-center gap-2 text-sm">
                <SeverityIndicator severity={finding.severity} />
                <span className="text-primary">{finding.title}</span>
              </li>
            ))}
          </ul>
          <Link to={findingsHref} className="mt-2 inline-block text-sm text-accent underline underline-offset-2">
            See these in Findings
          </Link>
        </div>
      )}
    </Card>
  )
}