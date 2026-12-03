import { describe, expect, it } from 'vitest'

import { formatRef } from './format'

describe('formatRef', () => {
  it('includes the namespace when there is one', () => {
    expect(formatRef({ kind: 'Pod', name: 'web-1', namespace: 'shop' })).toBe('Pod shop/web-1')
  })

  it('leaves it out for cluster-scoped resources', () => {
    expect(formatRef({ kind: 'Node', name: 'worker-1' })).toBe('Node worker-1')
    expect(formatRef({ kind: 'Node', name: 'worker-1', namespace: '' })).toBe('Node worker-1')
  })
})