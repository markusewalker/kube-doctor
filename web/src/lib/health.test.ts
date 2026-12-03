import { describe, expect, it } from 'vitest'

import { health } from '@/test/fixtures'

import { degradedReasons, meterState, runtimeLabel } from './health'
import { plural } from './utils'

describe('degradedReasons', () => {
  it('is empty for a healthy cluster', () => {
    expect(degradedReasons(health())).toEqual([])
  })

  it('lists every problem in plain words', () => {
    const reasons = degradedReasons(
      health({ readyNodes: 2, pendingPods: 2, failedPods: 1, crashLoopingPods: 3, healthyDeployments: 1 }),
    )

    expect(reasons).toEqual(['1 node not ready', '2 pending pods', '1 failed pod', '3 crash-looping pods', '3 deployments unavailable'])
  })

  it('does not treat restarts alone as a problem, matching the server', () => {
    expect(degradedReasons(health({ restartingPods: 5 }))).toEqual([])
  })
})

describe('meterState', () => {
  it.each([
    [3, 3, 'ok'],
    [0, 0, 'none'],
    [2, 3, 'warning'],
    [1, 2, 'warning'], // exactly half is still a warning
    [1, 3, 'critical'],
    [0, 3, 'critical'],
    [5, 3, 'ok'], // never over-reports
  ] as const)('%i of %i is %s', (value, total, expected) => {
    expect(meterState(value, total)).toBe(expected)
  })
})

describe('runtimeLabel', () => {
  it('separates the runtime from its version', () => {
    expect(runtimeLabel('containerd://1.7.0')).toBe('containerd 1.7.0')
    expect(runtimeLabel('cri-o://1.28.0')).toBe('cri-o 1.28.0')
  })

  it('leaves anything else alone', () => {
    expect(runtimeLabel('docker')).toBe('docker')
    expect(runtimeLabel('')).toBe('')
  })
})

describe('plural', () => {
  it('pluralizes by count', () => {
    expect(plural(1, 'node')).toBe('1 node')
    expect(plural(0, 'node')).toBe('0 nodes')
    expect(plural(2, 'pending pod')).toBe('2 pending pods')
    expect(plural(2, 'mouse', 'mice')).toBe('2 mice')
  })
})