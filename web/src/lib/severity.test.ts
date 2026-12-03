import { describe, expect, it } from 'vitest'

import { isValidNamespace, parseSeverity, severities, severityLabels } from './severity'

describe('severities', () => {
  it('lists every severity, most severe first, each with a label', () => {
    expect(severities).toEqual(['critical', 'high', 'medium', 'low', 'info'])
    for (const severity of severities) expect(severityLabels[severity]).toBeTruthy()
  })
})

describe('parseSeverity', () => {
  it('reads a known severity', () => {
    for (const severity of severities) expect(parseSeverity(severity)).toBe(severity)
  })

  it('treats anything else as "info", which shows everything', () => {
    for (const value of [null, '', 'urgent', 'HIGH', 'high ', 'constructor', '__proto__']) {
      expect(parseSeverity(value)).toBe('info')
    }
  })
})

// The same rule as the server (a DNS label); the server rejects anything this lets through.
describe('isValidNamespace', () => {
  it.each(['default', 'kube-system', 'a', 'a1', '1a', 'team-a-prod', 'x'.repeat(63)])('accepts %j', (value) => {
    expect(isValidNamespace(value)).toBe(true)
  })

  it.each(['', 'Default', 'bad_ns', 'a b', '-a', 'a-', 'a/b', '../x', 'a.b', 'x;rm', 'x'.repeat(64), 'ünï'])('rejects %j', (value) => {
    expect(isValidNamespace(value)).toBe(false)
  })
})