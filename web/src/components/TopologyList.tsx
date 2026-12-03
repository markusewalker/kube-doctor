import type { Topology, TopologyNode } from '@/api/types'
import { buildTree, statusLabels, statusTone, type TreeNode } from '@/lib/topology'
import { cn } from '@/lib/utils'

import { StatusIndicator } from './StatusIndicator'
import { Badge } from './ui/badge'

function Row({ node, runsOn, selectedId, onSelect }: { node: TopologyNode; runsOn?: TopologyNode; selectedId: string | null; onSelect: (id: string) => void }) {
  const placeholder = node.kind === 'More'

  return (
    <div className={cn('flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md px-2 py-1.5', node.id === selectedId && 'bg-page ring-1 ring-accent')}>
      <span className="w-24 shrink-0 text-xs text-secondary">{placeholder ? 'Not shown' : node.kind}</span>
      <button
        type="button"
        onClick={() => onSelect(node.id)}
        aria-pressed={node.id === selectedId}
        className="min-w-0 break-all text-left text-sm font-medium text-primary underline-offset-2 hover:underline"
      >
        {node.name}
      </button>
      {!placeholder && <StatusIndicator tone={statusTone(node.status)} label={node.detail ?? statusLabels[node.status]} className="text-xs" />}
      {node.findings.length > 0 && <Badge>{node.findings.length === 1 ? '1 finding' : `${node.findings.length} findings`}</Badge>}
      {runsOn && <span className="text-xs text-secondary">on {runsOn.name}</span>}
    </div>
  )
}

function Branch({ tree, selectedId, onSelect }: { tree: TreeNode; selectedId: string | null; onSelect: (id: string) => void }) {
  return (
    <li>
      <Row node={tree.node} runsOn={tree.runsOn} selectedId={selectedId} onSelect={onSelect} />
      {tree.children.length > 0 && (
        <ul className="ml-4 border-l border-border pl-3">
          {tree.children.map((child) => (
            <Branch key={child.node.id} tree={child} selectedId={selectedId} onSelect={onSelect} />
          ))}
        </ul>
      )}
    </li>
  )
}

/**
 * TopologyList is a function that renders the text version of the graph: the same resources and relationships as a nested
 * list, with the nodes listed apart. It works with a keyboard and a screen reader, and is easier to
 * scan when there are many resources.
 */
export function TopologyList({ topology, selectedId, onSelect }: { topology: Topology; selectedId: string | null; onSelect: (id: string) => void }) {
  const { roots, nodes } = buildTree(topology)

  return (
    <div className="space-y-4 rounded-xl border border-border bg-surface p-4">
      <section aria-labelledby="workloads-heading">
        <h3 id="workloads-heading" className="mb-1 text-sm font-semibold text-primary">
          Workloads
        </h3>
        {roots.length === 0 ? (
          <p className="text-sm text-secondary">No workloads.</p>
        ) : (
          <ul aria-labelledby="workloads-heading" className="space-y-1">
            {roots.map((tree) => (
              <Branch key={tree.node.id} tree={tree} selectedId={selectedId} onSelect={onSelect} />
            ))}
          </ul>
        )}
      </section>

      {nodes.length > 0 && (
        <section aria-labelledby="nodes-heading">
          <h3 id="nodes-heading" className="mb-1 text-sm font-semibold text-primary">
            Nodes
          </h3>
          <ul aria-labelledby="nodes-heading" className="space-y-1">
            {nodes.map((node) => (
              <li key={node.id}>
                <Row node={node} selectedId={selectedId} onSelect={onSelect} />
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  )
}