import { describe, expect, it } from 'vitest'

import { contextList } from '@/test/fixtures'

import { contextFromSearch, resolveContext, searchWithContext, warningsFor, withContext } from './context'

describe('contextFromSearch', () => {
  it('reads the context from the query string', () => {
    expect(contextFromSearch('?context=prod')).toBe('prod')
    expect(contextFromSearch('?a=1&context=x%20y&b=2')).toBe('x y')
  })

  it('treats a missing or empty context as "use the default"', () => {
    expect(contextFromSearch('')).toBeNull()
    expect(contextFromSearch('?a=1')).toBeNull()
    expect(contextFromSearch('?context=')).toBeNull()
  })
})

describe('searchWithContext', () => {
  it('sets, replaces and removes the context, keeping other parameters', () => {
    expect(searchWithContext('', 'alpha')).toBe('?context=alpha')
    expect(searchWithContext('?context=alpha', 'beta')).toBe('?context=beta')
    expect(searchWithContext('?a=1&context=alpha', null)).toBe('?a=1')
    expect(searchWithContext('?a=1', 'x')).toBe('?a=1&context=x')
  })

  it('returns an empty string, not a bare "?", when nothing is left', () => {
    expect(searchWithContext('?context=alpha', null)).toBe('')
    expect(searchWithContext('', null)).toBe('')
  })

  // Context names are free text: ARNs, user@cluster, anything a kubeconfig allows.
  it.each([
    'arn:aws:eks:us-east-1:123456789012:cluster/prod',
    'user@cluster.example.com',
    'a b',
    'a&b=c',
    '100%',
    'ünï-çödé',
    'a/b?c#d',
  ])('round-trips %j through the address bar', (name) => {
    expect(contextFromSearch(searchWithContext('', name))).toBe(name)
  })
})

describe('withContext', () => {
  it('leaves the path alone for the default', () => {
    expect(withContext('/api/v1/health', null)).toBe('/api/v1/health')
  })

  it('encodes the name so it cannot alter the request', () => {
    expect(withContext('/api/v1/health', 'prod')).toBe('/api/v1/health?context=prod')
    expect(withContext('/api/v1/health', 'a&namespace=kube-system')).toBe('/api/v1/health?context=a%26namespace%3Dkube-system')
    expect(withContext('/api/v1/health', 'arn:aws:eks/prod')).toBe('/api/v1/health?context=arn%3Aaws%3Aeks%2Fprod')
  })
})

describe('resolveContext', () => {
  const list = contextList()

  it('keeps the default (null)', () => {
    expect(resolveContext(null, list)).toBeNull()
    expect(resolveContext(null, undefined)).toBeNull()
  })

  it('trusts a selection until the list is known', () => {
    expect(resolveContext('alpha', undefined)).toBe('alpha')
  })

  it('keeps a selection that exists', () => {
    expect(resolveContext('alpha', list)).toBe('alpha')
  })

  it('drops a selection that is not in the kubeconfig', () => {
    expect(resolveContext('gone', list)).toBeNull()
  })
})

describe('warningsFor', () => {
  const list = contextList({
    warnings: [
      { contexts: ['alpha', 'beta'], message: 'shared' },
      { contexts: ['gamma'], message: 'dangling' },
    ],
  })

  it('returns only the warnings that mention the context', () => {
    expect(warningsFor(list, 'alpha').map((w) => w.message)).toEqual(['shared'])
    expect(warningsFor(list, 'gamma').map((w) => w.message)).toEqual(['dangling'])
    expect(warningsFor(list, 'beta').map((w) => w.message)).toEqual(['shared'])
  })

  it('returns nothing for an unrelated or unknown context', () => {
    expect(warningsFor(list, 'delta')).toEqual([])
    expect(warningsFor(list, undefined)).toEqual([])
    expect(warningsFor(list, '')).toEqual([])
  })
})