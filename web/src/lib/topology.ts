import type { Topology, TopologyNode, TopologyStatus } from '@/api/types'

import type { Tone } from '@/components/StatusIndicator'

/** statusTone is a function that maps a resource's health to the tone its indicator is drawn in. */
export function statusTone(status: TopologyStatus): Tone {
  switch (status) {
    case 'healthy':
      return 'good'
    case 'warning':
      return 'warning'
    case 'critical':
      return 'critical'
    default:
      return 'neutral'
  }
}

export const statusLabels: Record<TopologyStatus, string> = {
  critical: 'Unhealthy',
  healthy: 'Healthy',
  idle: 'Idle',
  unknown: 'Unknown',
  warning: 'Needs a look',
}

const PLACEHOLDER = 'More'

export interface TreeNode {
  children: TreeNode[]
  node: TopologyNode
  runsOn?: TopologyNode
}

/**
 * buildTree is a function that arranges the resources by ownership (deployment, replica set, pods), as a list of roots.
 * Nodes are listed separately, since many pods share one.
 */
export function buildTree(topology: Topology): { nodes: TopologyNode[]; roots: TreeNode[] } {
  const byId = new Map(topology.nodes.map((n) => [n.id, n]))
  const children = new Map<string, string[]>()
  const owned = new Set<string>()
  const runsOn = new Map<string, string>()

  for (const edge of topology.edges) {
    if (edge.kind === 'owns') {
      children.set(edge.from, [...(children.get(edge.from) ?? []), edge.to])
      owned.add(edge.to)
    } else {
      runsOn.set(edge.from, edge.to)
    }
  }

  const build = (node: TopologyNode, seen: Set<string>): TreeNode => ({
    children: (children.get(node.id) ?? [])
      .filter((id) => byId.has(id) && !seen.has(id)) // a cycle in bad data must not loop forever
      .map((id) => build(byId.get(id)!, new Set([...seen, id]))),
    node,
    runsOn: byId.get(runsOn.get(node.id) ?? ''),
  })

  return {
    nodes: topology.nodes.filter((n) => n.kind === 'Node'),
    roots: topology.nodes.filter((n) => n.kind !== 'Node' && !owned.has(n.id)).map((n) => build(n, new Set([n.id]))),
  }
}

/** summarize is a function that counts the resources shown and how many of them need attention. */
export function summarize(topology: Topology): { attention: number; resources: number } {
  const resources = topology.nodes.filter((n) => n.kind !== PLACEHOLDER)

  return {
    attention: resources.filter((n) => n.status === 'warning' || n.status === 'critical').length,
    resources: resources.length,
  }
}

/** relationsOf is a function that describes how a resource connects to the others, by name, for the details panel. */
export function relationsOf(topology: Topology, id: string): { hosts: TopologyNode[]; owns: TopologyNode[]; ownedBy: TopologyNode[]; runsOn: TopologyNode[] } {
  const byId = new Map(topology.nodes.map((n) => [n.id, n]))
  const pick = (ids: string[]) => ids.map((i) => byId.get(i)).filter((n): n is TopologyNode => n !== undefined)

  return {
    hosts: pick(topology.edges.filter((e) => e.kind === 'runsOn' && e.to === id).map((e) => e.from)),
    owns: pick(topology.edges.filter((e) => e.kind === 'owns' && e.from === id).map((e) => e.to)),
    ownedBy: pick(topology.edges.filter((e) => e.kind === 'owns' && e.to === id).map((e) => e.from)),
    runsOn: pick(topology.edges.filter((e) => e.kind === 'runsOn' && e.from === id).map((e) => e.to)),
  }
}