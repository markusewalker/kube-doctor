import type { Topology, TopologyEdge, TopologyNode } from '@/api/types'

export const COLUMN_WIDTH = 300
export const ROW_HEIGHT = 110

export interface PlacedNode {
  column: number
  id: string
  node: TopologyNode
  row: number
  x: number
  y: number
}

export interface Layout {
  columns: number
  edges: TopologyEdge[]
  placed: PlacedNode[]
  rows: number
}

function kindRank(kind: string): number {
  switch (kind) {
    case 'ReplicaSet':
      return 1
    case 'Pod':
    case 'More':
      return 2
    case 'Node':
      return 3
    default:
      return 0
  }
}

/**
 * layoutTopology is a function that places the graph in columns by kind, left to right: owners, replica sets, pods,
 * nodes. A column nobody needs (no replica sets, say) is dropped so there is no gap. Within a column,
 * each resource sits near the average position of what it connects to in the columns before it,
 * which keeps most lines from crossing. The result depends only on the input, never on chance.
 */
export function layoutTopology(topology: Topology): Layout {
  const known = new Set(topology.nodes.map((n) => n.id))
  const edges = topology.edges.filter((e) => known.has(e.from) && known.has(e.to))

  const ranks = [...new Set(topology.nodes.map((n) => kindRank(n.kind)))].sort((a, b) => a - b)
  const columns: TopologyNode[][] = ranks.map((rank) => topology.nodes.filter((n) => kindRank(n.kind) === rank))

  const neighbours = new Map<string, string[]>()
  for (const { from, to } of edges) {
    neighbours.set(from, [...(neighbours.get(from) ?? []), to])
    neighbours.set(to, [...(neighbours.get(to) ?? []), from])
  }

  const rowOf = new Map<string, number>()

  columns.forEach((column, index) => {
    if (index > 0) {
      const average = (id: string) => {
        const rows = (neighbours.get(id) ?? []).filter((n) => rowOf.has(n)).map((n) => rowOf.get(n)!)

        return rows.length === 0 ? Infinity : rows.reduce((sum, r) => sum + r, 0) / rows.length
      }

      // Array.prototype.sort is stable, so resources with the same average keep the server's order.
      column.sort((a, b) => average(a.id) - average(b.id))
    }

    column.forEach((node, row) => rowOf.set(node.id, row))
  })

  const placed = columns.flatMap((column, columnIndex) =>
    column.map((node, row) => ({ column: columnIndex, id: node.id, node, row, x: columnIndex * COLUMN_WIDTH, y: row * ROW_HEIGHT })),
  )

  return { columns: columns.length, edges, placed, rows: Math.max(0, ...columns.map((c) => c.length)) }
}

const MIN_HEIGHT = 260
const MAX_HEIGHT = 640
const HEIGHT_PADDING = 110

/** canvasHeight is a function that sizes the graph to fit its tallest column, within sensible limits, so a small graph is not lost in empty space. */
export function canvasHeight(rows: number): number {
  return Math.min(MAX_HEIGHT, Math.max(MIN_HEIGHT, rows * ROW_HEIGHT + HEIGHT_PADDING))
}

export const INITIAL_ROWS = 6

/* initialViewNodes is a function that picks the resources the graph first zooms to. */
export function initialViewNodes(layout: Layout, maxRows = INITIAL_ROWS): string[] {
  return layout.placed.filter((p) => p.row < maxRows).map((p) => p.id)
}

export type Emphasis = 'normal' | 'dim' | 'selected'

/** edgeEmphasis is a function that decides how prominent a line is. */
export function edgeEmphasis(edge: TopologyEdge, selectedId: string | null): Emphasis {
  if (selectedId !== null) return edge.from === selectedId || edge.to === selectedId ? 'selected' : 'dim'

  return edge.kind === 'runsOn' ? 'dim' : 'normal'
}