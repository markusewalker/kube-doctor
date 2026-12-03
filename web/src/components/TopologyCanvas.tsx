import { Controls, ReactFlow, type Edge } from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { useMemo, type CSSProperties } from 'react'

import type { Topology } from '@/api/types'
import { canvasHeight, edgeEmphasis, initialViewNodes, layoutTopology, type Emphasis } from '@/lib/topologyLayout'
import { statusLabels } from '@/lib/topology'

import { ResourceNode, type ResourceFlowNode } from './ResourceNode'

const nodeTypes = { resource: ResourceNode }

const emphasisStyle: Record<Emphasis, CSSProperties> = {
  dim: { strokeOpacity: 0.3 },
  normal: {},
  selected: { stroke: 'var(--accent)', strokeWidth: 2.5 },
}

// TopologyCanvas is a function that draws the graph, left to right: owners, replica sets, pods, nodes. 
export default function TopologyCanvas({ topology, selectedId, onSelect }: { topology: Topology; selectedId: string | null; onSelect: (id: string | null) => void }) {
  const layout = useMemo(() => layoutTopology(topology), [topology])

  const nodes = useMemo<ResourceFlowNode[]>(
    () =>
      layout.placed.map((p) => ({
        ariaLabel: `${p.node.kind} ${p.node.name}, ${p.node.detail ?? statusLabels[p.node.status]}`,
        data: { resource: p.node },
        draggable: false,
        id: p.id,
        position: { x: p.x, y: p.y },
        selected: p.id === selectedId,
        type: 'resource',
      })),
    [layout, selectedId],
  )

  const edges = useMemo<Edge[]>(
    () =>
      layout.edges.map((e) => ({
        id: `${e.from}->${e.to}`,
        source: e.from,
        style: { ...emphasisStyle[edgeEmphasis(e, selectedId)], ...(e.kind === 'runsOn' ? { strokeDasharray: '6 4' } : {}) },
        target: e.to,
        type: 'default',
      })),
    [layout, selectedId],
  )

  // A tall graph starts on its first rows at a readable size; the fit button shows all of it.
  const focus = useMemo(() => initialViewNodes(layout).map((id) => ({ id })), [layout])

  return (
    <div className="rounded-xl border border-border bg-surface" style={{ height: canvasHeight(layout.rows) }} role="group" aria-label="Resource graph">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        fitView
        fitViewOptions={{ padding: 0.15, nodes: focus }}
        minZoom={0.2}
        nodesDraggable={false}
        nodesConnectable={false}
        onNodeClick={(_, node) => onSelect(node.id)}
        onPaneClick={() => onSelect(null)}
      >
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  )
}