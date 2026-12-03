import { describe, expect, it } from 'vitest'

import type { Topology, TopologyEdge, TopologyNode, TopologyStatus } from '@/api/types'

import { buildTree, relationsOf, statusLabels, statusTone, summarize } from './topology'

const node = (kind: string, name: string, status: TopologyStatus = 'healthy'): TopologyNode => ({ findings: [], id: `${kind}/${name}`, kind, name, status })
const owns = (from: string, to: string): TopologyEdge => ({ from, kind: 'owns', to })
const runsOn = (from: string, to: string): TopologyEdge => ({ from, kind: 'runsOn', to })
const topology = (nodes: TopologyNode[], edges: TopologyEdge[] = []): Topology => ({ clusterName: 'c', edges, nodes, omitted: 0, view: 'all' })

describe('statusTone', () => {
  it('draws health in the status colors, and anything else as neutral', () => {
    expect(statusTone('healthy')).toBe('good')
    expect(statusTone('warning')).toBe('warning')
    expect(statusTone('critical')).toBe('critical')
    expect(statusTone('idle')).toBe('neutral')
    expect(statusTone('unknown')).toBe('neutral')
  })

  it('has a plain-language label for every status', () => {
    for (const status of ['healthy', 'warning', 'critical', 'idle', 'unknown'] as const) expect(statusLabels[status]).toBeTruthy()
  })
})

describe('buildTree', () => {
  const full = topology(
    [node('Deployment', 'd'), node('ReplicaSet', 'rs'), node('Pod', 'p1'), node('Pod', 'p2'), node('Node', 'n1'), node('DaemonSet', 'agent'), node('Pod', 'a1')],
    [owns('Deployment/d', 'ReplicaSet/rs'), owns('ReplicaSet/rs', 'Pod/p1'), owns('ReplicaSet/rs', 'Pod/p2'), owns('DaemonSet/agent', 'Pod/a1'), runsOn('Pod/p1', 'Node/n1')],
  )

  it('roots the tree at resources nothing owns, with the nodes listed apart', () => {
    const { roots, nodes } = buildTree(full)

    expect(roots.map((r) => r.node.id)).toEqual(['Deployment/d', 'DaemonSet/agent'])
    expect(nodes.map((n) => n.id)).toEqual(['Node/n1'])
  })

  it('nests replica sets and pods under what owns them', () => {
    const { roots } = buildTree(full)

    expect(roots[0]!.children.map((c) => c.node.id)).toEqual(['ReplicaSet/rs'])
    expect(roots[0]!.children[0]!.children.map((c) => c.node.id)).toEqual(['Pod/p1', 'Pod/p2'])
    expect(roots[1]!.children.map((c) => c.node.id)).toEqual(['Pod/a1'])
  })

  it('notes the node a pod runs on', () => {
    const pod = buildTree(full).roots[0]!.children[0]!.children[0]!

    expect(pod.runsOn?.id).toBe('Node/n1')
    expect(buildTree(full).roots[0]!.children[0]!.children[1]!.runsOn).toBeUndefined()
  })

  it('shows a pod that has no owner as a root', () => {
    expect(buildTree(topology([node('Pod', 'loose')])).roots.map((r) => r.node.id)).toEqual(['Pod/loose'])
  })

  it('ignores an edge to something that is not in the graph', () => {
    const { roots } = buildTree(topology([node('Deployment', 'd')], [owns('Deployment/d', 'ReplicaSet/gone')]))

    expect(roots[0]!.children).toEqual([])
  })

  it('cannot be sent round in circles by a cycle in the data', () => {
    const cyclic = topology([node('ReplicaSet', 'a'), node('ReplicaSet', 'b'), node('Pod', 'root')], [owns('ReplicaSet/a', 'ReplicaSet/b'), owns('ReplicaSet/b', 'ReplicaSet/a'), owns('Pod/root', 'ReplicaSet/a')])

    expect(() => buildTree(cyclic)).not.toThrow()
  })

  it('handles an empty graph', () => {
    expect(buildTree(topology([]))).toEqual({ nodes: [], roots: [] })
  })
})

describe('summarize', () => {
  it('counts the resources and those needing attention, leaving out the "+N more" placeholder', () => {
    const t = topology([node('Pod', 'a', 'healthy'), node('Pod', 'b', 'warning'), node('Pod', 'c', 'critical'), node('Node', 'n', 'idle'), node('More', 'm', 'idle')])

    expect(summarize(t)).toEqual({ attention: 2, resources: 4 })
  })

  it('does not count idle or unknown as needing attention', () => {
    expect(summarize(topology([node('Deployment', 'd', 'idle'), node('DaemonSet', 'x', 'unknown')]))).toEqual({ attention: 0, resources: 2 })
  })

  it('handles an empty graph', () => {
    expect(summarize(topology([]))).toEqual({ attention: 0, resources: 0 })
  })
})

describe('relationsOf', () => {
  const t = topology(
    [node('Deployment', 'd'), node('ReplicaSet', 'rs'), node('Pod', 'p'), node('Node', 'n')],
    [owns('Deployment/d', 'ReplicaSet/rs'), owns('ReplicaSet/rs', 'Pod/p'), runsOn('Pod/p', 'Node/n')],
  )

  it('says what owns a resource, what it owns, where it runs, and what runs on it', () => {
    const names = (nodes: TopologyNode[]) => nodes.map((n) => n.id)

    expect(names(relationsOf(t, 'ReplicaSet/rs').ownedBy)).toEqual(['Deployment/d'])
    expect(names(relationsOf(t, 'ReplicaSet/rs').owns)).toEqual(['Pod/p'])
    expect(names(relationsOf(t, 'Pod/p').runsOn)).toEqual(['Node/n'])
    expect(names(relationsOf(t, 'Node/n').hosts)).toEqual(['Pod/p'])
  })

  it('is empty for a resource with no relations, or one that is not there', () => {
    expect(relationsOf(t, 'Deployment/d').ownedBy).toEqual([])
    expect(relationsOf(t, 'Nope/x')).toEqual({ hosts: [], owns: [], ownedBy: [], runsOn: [] })
  })
})