import { describe, expect, it } from 'vitest'

import { withParams } from './path'

describe('withParams', () => {
  it('leaves the path alone when there is nothing to add', () => {
    expect(withParams('/api/v1/diagnose', {})).toBe('/api/v1/diagnose')
  })

  it('leaves out parameters that are null, undefined or empty', () => {
    expect(withParams('/p', { context: null, namespace: undefined, minSeverity: '' })).toBe('/p')
    expect(withParams('/p', { context: 'a', namespace: null, minSeverity: 'high' })).toBe('/p?context=a&minSeverity=high')
  })

  it('keeps parameters in the order given', () => {
    expect(withParams('/p', { b: '2', a: '1' })).toBe('/p?b=2&a=1')
  })

  it('encodes names and values so a value cannot alter the request', () => {
    expect(withParams('/p', { context: 'a&namespace=kube-system' })).toBe('/p?context=a%26namespace%3Dkube-system')
    expect(withParams('/p', { context: 'arn:aws:eks/prod' })).toBe('/p?context=arn%3Aaws%3Aeks%2Fprod')
    expect(withParams('/p', { 'a b': 'c d' })).toBe('/p?a%20b=c%20d')
    expect(withParams('/p', { context: '#frag?x=1' })).toBe('/p?context=%23frag%3Fx%3D1')
  })

  it('keeps a literal zero or false-looking string', () => {
    expect(withParams('/p', { n: '0', f: 'false' })).toBe('/p?n=0&f=false')
  })
})