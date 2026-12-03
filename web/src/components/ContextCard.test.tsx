import type { UseQueryResult } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'

import type { ClusterInfo } from '@/api/types'
import { cluster } from '@/test/fixtures'

import { describeCheck } from './ContextCard'

/** result builds just the parts of a query result that describeCheck reads. */
function result(parts: { isFetching?: boolean; isError?: boolean; error?: Error; data?: ClusterInfo }): UseQueryResult<ClusterInfo> {
  return { isFetching: false, isError: false, ...parts } as UseQueryResult<ClusterInfo>
}

describe('describeCheck', () => {
  it('is "Not checked" until a check has been run', () => {
    expect(describeCheck(result({}))).toEqual({ busy: false, label: 'Not checked', tone: 'neutral' })
  })

  it('is busy while checking, whatever it knew before', () => {
    expect(describeCheck(result({ isFetching: true }))).toMatchObject({ busy: true, label: 'Checking' })
    expect(describeCheck(result({ isFetching: true, data: cluster() }))).toMatchObject({ busy: true, label: 'Checking' })
  })

  it('reports an unreachable cluster with the reason', () => {
    expect(describeCheck(result({ isError: true, error: new Error('connection refused') }))).toEqual({
      busy: false,
      detail: 'connection refused',
      label: 'Unreachable',
      tone: 'critical',
    })
  })

  it('reports a healthy cluster as good, with its version, distribution and nodes', () => {
    const info = cluster({ readyNodes: 3, totalNodes: 3 })
    const status = describeCheck(result({ data: info }))

    expect(status).toMatchObject({ busy: false, label: 'Reachable', tone: 'good' })
    expect(status.detail).toBe(`${info.version} · ${info.distribution.name} · 3 of 3 nodes ready`)
  })

  it('flags a reachable cluster with nodes that are not ready', () => {
    const status = describeCheck(result({ data: cluster({ readyNodes: 2, totalNodes: 3 }) }))

    expect(status).toMatchObject({ label: 'Reachable', tone: 'warning' })
    expect(status.detail).toContain('2 of 3 nodes ready')
  })

  it('says "node", not "nodes", for a single-node cluster', () => {
    expect(describeCheck(result({ data: cluster({ readyNodes: 1, totalNodes: 1 }) })).detail).toContain('1 of 1 node ready')
    expect(describeCheck(result({ data: cluster({ readyNodes: 0, totalNodes: 1 }) })).detail).toContain('0 of 1 node ready')
  })

  it('treats a cluster with no nodes as fine rather than flagging it', () => {
    expect(describeCheck(result({ data: cluster({ readyNodes: 0, totalNodes: 0, nodes: [] }) }))).toMatchObject({ tone: 'good' })
  })

  it('prefers the error over stale data after a re-check fails', () => {
    expect(describeCheck(result({ isError: true, error: new Error('now down'), data: cluster() }))).toMatchObject({ label: 'Unreachable' })
  })
})