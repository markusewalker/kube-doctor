import { describe, expect, it } from 'vitest'

import type { Topology, TopologyEdge, TopologyNode } from '@/api/types'

import { COLUMN_WIDTH, INITIAL_ROWS, ROW_HEIGHT, canvasHeight, edgeEmphasis, initialViewNodes, layoutTopology } from './topologyLayout'

const node = (kind: string, name: string): TopologyNode => ({ findings: [], id: `${kind}/${name}`, kind, name, status: 'healthy' })
const owns = (from: string, to: string): TopologyEdge => ({ from, kind: 'owns', to })
const runsOn = (from: string, to: string): TopologyEdge => ({ from, kind: 'runsOn', to })

function topology(nodes: TopologyNode[], edges: TopologyEdge[] = []): Topology {
  return { clusterName: 'c', edges, nodes, omitted: 0, view: 'all' }
}

const at = (layout: ReturnType<typeof layoutTopology>, id: string) => layout.placed.find((p) => p.id === id)!

describe('layoutTopology', () => {
  it('puts owners, replica sets, pods and nodes in columns, left to right', () => {
    const layout = layoutTopology(
      topology(
        [node('Node', 'n1'), node('Pod', 'p1'), node('ReplicaSet', 'rs'), node('Deployment', 'd')],
        [owns('Deployment/d', 'ReplicaSet/rs'), owns('ReplicaSet/rs', 'Pod/p1'), runsOn('Pod/p1', 'Node/n1')],
      ),
    )

    expect(layout.columns).toBe(4)
    expect(['Deployment/d', 'ReplicaSet/rs', 'Pod/p1', 'Node/n1'].map((id) => at(layout, id).x)).toEqual([0, 1, 2, 3].map((c) => c * COLUMN_WIDTH))
  })

  it('treats any owner kind as an owner column, and the "+N more" placeholder as a pod', () => {
    const layout = layoutTopology(
      topology([node('DaemonSet', 'agent'), node('StatefulSet', 'db'), node('Pod', 'p'), node('More', 'm')]),
    )

    expect(at(layout, 'DaemonSet/agent').column).toBe(0)
    expect(at(layout, 'StatefulSet/db').column).toBe(0)
    expect(at(layout, 'Pod/p').column).toBe(at(layout, 'More/m').column)
    expect(at(layout, 'Pod/p').column).toBe(1)
  })

  it('drops a column nobody needs, so there is no gap', () => {
    // A job owns its pods directly: no replica sets.
    const layout = layoutTopology(topology([node('Job', 'j'), node('Pod', 'p'), node('Node', 'n')], [owns('Job/j', 'Pod/p'), runsOn('Pod/p', 'Node/n')]))

    expect(layout.columns).toBe(3)
    expect([at(layout, 'Job/j').x, at(layout, 'Pod/p').x, at(layout, 'Node/n').x]).toEqual([0, COLUMN_WIDTH, 2 * COLUMN_WIDTH])
  })

  it('stacks the resources in a column in rows', () => {
    const layout = layoutTopology(topology([node('Pod', 'a'), node('Pod', 'b'), node('Pod', 'c')]))

    expect(layout.placed.map((p) => p.y)).toEqual([0, ROW_HEIGHT, 2 * ROW_HEIGHT])
    expect(layout.rows).toBe(3)
  })

  it('places each resource next to what it connects to, to avoid crossing lines', () => {
    // The server lists pods alphabetically, but p-b belongs to the first deployment and p-a to the second.
    const layout = layoutTopology(
      topology(
        [node('Deployment', 'first'), node('Deployment', 'second'), node('Pod', 'p-a'), node('Pod', 'p-b')],
        [owns('Deployment/first', 'Pod/p-b'), owns('Deployment/second', 'Pod/p-a')],
      ),
    )

    expect(at(layout, 'Pod/p-b').row).toBe(at(layout, 'Deployment/first').row)
    expect(at(layout, 'Pod/p-a').row).toBe(at(layout, 'Deployment/second').row)
  })

  it('places a node near the pods that run on it', () => {
    const layout = layoutTopology(
      topology(
        [node('Pod', 'p1'), node('Pod', 'p2'), node('Pod', 'p3'), node('Node', 'n-alpha'), node('Node', 'n-beta')],
        [runsOn('Pod/p1', 'Node/n-beta'), runsOn('Pod/p2', 'Node/n-alpha'), runsOn('Pod/p3', 'Node/n-alpha')],
      ),
    )

    // n-beta carries only the first pod (row 0); n-alpha carries rows 1 and 2, so it sits below.
    expect(at(layout, 'Node/n-beta').row).toBeLessThan(at(layout, 'Node/n-alpha').row)
  })

  it('keeps the given order for resources it has nothing to go on for', () => {
    const layout = layoutTopology(topology([node('Deployment', 'd'), node('Pod', 'z'), node('Pod', 'a'), node('Pod', 'm')]))

    expect(layout.placed.filter((p) => p.node.kind === 'Pod').map((p) => p.node.name)).toEqual(['z', 'a', 'm'])
  })

  it('does not depend on how it is called: the same input gives the same layout', () => {
    const input = topology(
      [node('Deployment', 'd'), node('ReplicaSet', 'rs'), node('Pod', 'p2'), node('Pod', 'p1'), node('Node', 'n')],
      [owns('Deployment/d', 'ReplicaSet/rs'), owns('ReplicaSet/rs', 'Pod/p1'), owns('ReplicaSet/rs', 'Pod/p2'), runsOn('Pod/p1', 'Node/n'), runsOn('Pod/p2', 'Node/n')],
    )

    expect(layoutTopology(input)).toEqual(layoutTopology(input))
  })

  it('does not modify its input', () => {
    const input = topology([node('Deployment', 'd'), node('Pod', 'b'), node('Pod', 'a')], [owns('Deployment/d', 'Pod/a')])
    const before = JSON.stringify(input)

    layoutTopology(input)

    expect(JSON.stringify(input)).toBe(before)
  })

  it('ignores an edge to something that is not in the graph', () => {
    const layout = layoutTopology(topology([node('Pod', 'p')], [owns('Deployment/gone', 'Pod/p'), runsOn('Pod/p', 'Node/gone')]))

    expect(layout.edges).toEqual([])
    expect(layout.placed).toHaveLength(1)
  })

  it('handles an empty graph', () => {
    expect(layoutTopology(topology([]))).toEqual({ columns: 0, edges: [], placed: [], rows: 0 })
  })

  it('keeps edges between resources that are present', () => {
    const edges = [owns('Deployment/d', 'Pod/p')]

    expect(layoutTopology(topology([node('Deployment', 'd'), node('Pod', 'p')], edges)).edges).toEqual(edges)
  })
})

describe('canvasHeight', () => {
  it('grows with the tallest column', () => {
    expect(canvasHeight(5)).toBeGreaterThan(canvasHeight(3))
    expect(canvasHeight(3)).toBe(3 * ROW_HEIGHT + 110)
  })

  it('never makes a small graph tiny, nor a large one taller than a screen', () => {
    expect(canvasHeight(0)).toBe(260)
    expect(canvasHeight(1)).toBe(260)
    expect(canvasHeight(500)).toBe(640)
  })
})

describe('initialViewNodes', () => {
  const pods = (n: number) => Array.from({ length: n }, (_, i) => node('Pod', `p${i}`))

  it('is every resource when the graph is short enough to read in one view', () => {
    const layout = layoutTopology(topology(pods(4)))

    expect(initialViewNodes(layout)).toHaveLength(4)
  })

  it('is only the first rows of a tall graph, so it starts at a readable size', () => {
    const layout = layoutTopology(topology([...pods(20), node('Deployment', 'd')]))
    const ids = initialViewNodes(layout)

    expect(ids).toHaveLength(INITIAL_ROWS + 1) // six pods and the one deployment, which is in row 0
    expect(ids).toContain('Deployment/d')
    expect(ids).not.toContain('Pod/p19')
  })

  it('takes the number of rows to show', () => {
    expect(initialViewNodes(layoutTopology(topology(pods(10))), 3)).toHaveLength(3)
  })

  it('is empty for an empty graph', () => {
    expect(initialViewNodes(layoutTopology(topology([])))).toEqual([])
  })
})

describe('edgeEmphasis', () => {
  const ownership = owns('Deployment/d', 'Pod/p')
  const running = runsOn('Pod/p', 'Node/n')

  it('fades the "runs on" lines, and not the ownership lines, when nothing is selected', () => {
    expect(edgeEmphasis(ownership, null)).toBe('normal')
    expect(edgeEmphasis(running, null)).toBe('dim')
  })

  it('makes the lines of the selected resource stand out, whatever their kind', () => {
    expect(edgeEmphasis(ownership, 'Pod/p')).toBe('selected')
    expect(edgeEmphasis(running, 'Pod/p')).toBe('selected')
    expect(edgeEmphasis(ownership, 'Deployment/d')).toBe('selected') // either end counts
    expect(edgeEmphasis(running, 'Node/n')).toBe('selected')
  })

  it('fades every other line while something is selected', () => {
    expect(edgeEmphasis(ownership, 'Node/n')).toBe('dim')
    expect(edgeEmphasis(running, 'Deployment/d')).toBe('dim')
  })
})