import { describe, expect, it } from 'vitest'

import type { Finding, SavedReport, Severity } from '@/api/types'
import { report } from '@/test/fixtures'

import { compareReports, inOrder } from './compare'

const finding = (id: string, severity: Severity = 'high'): Finding => ({
  description: '',
  evidence: [],
  id,
  resource: { kind: 'Pod', name: id },
  ruleId: 'rule',
  severity,
  title: id,
})

const reportOf = (...findings: Finding[]) => report({ findings, summary: { critical: 0, high: 0, info: 0, low: 0, medium: 0, total: findings.length } })
const ids = (findings: Finding[]) => findings.map((f) => f.id)

describe('compareReports', () => {
  it('sorts findings into new, resolved and persisting by id', () => {
    const result = compareReports(reportOf(finding('a'), finding('b')), reportOf(finding('b'), finding('c')))

    expect(ids(result.added)).toEqual(['c'])
    expect(ids(result.resolved)).toEqual(['a'])
    expect(result.persisting.map((p) => p.later.id)).toEqual(['b'])
  })

  it('reports nothing for two identical reports', () => {
    const same = reportOf(finding('a'), finding('b', 'low'))
    const result = compareReports(same, same)

    expect(result.added).toEqual([])
    expect(result.resolved).toEqual([])
    expect(result.persisting).toHaveLength(2)
    expect(result.persisting.every((p) => !p.severityChanged)).toBe(true)
  })

  it('flags a persisting finding whose severity changed, and keeps both versions', () => {
    const change = compareReports(reportOf(finding('a', 'medium')), reportOf(finding('a', 'critical'))).persisting[0]!

    expect(change.severityChanged).toBe(true)
    expect(change.earlier.severity).toBe('medium')
    expect(change.later.severity).toBe('critical')
  })

  it('treats everything as new when the earlier report was clean, and as resolved when the later one is', () => {
    expect(ids(compareReports(reportOf(), reportOf(finding('a'))).added)).toEqual(['a'])
    expect(ids(compareReports(reportOf(finding('a')), reportOf()).resolved)).toEqual(['a'])
  })

  it('lists the most severe first, then by id', () => {
    const result = compareReports(reportOf(), reportOf(finding('z', 'low'), finding('b', 'critical'), finding('a', 'critical'), finding('m', 'high')))

    expect(ids(result.added)).toEqual(['a', 'b', 'm', 'z'])
  })

  it('does not change the reports it is given', () => {
    const earlier = reportOf(finding('b', 'low'), finding('a', 'critical'))
    const snapshot = JSON.stringify(earlier)

    compareReports(earlier, reportOf())

    expect(JSON.stringify(earlier)).toBe(snapshot)
  })
})

describe('inOrder', () => {
  const at = (id: string, createdAt: string) => ({ createdAt, id }) as SavedReport

  it('puts the older report first whichever way they are given', () => {
    const old = at('old', '2026-12-01T10:00:00Z')
    const recent = at('new', '2026-12-02T10:00:00Z')

    expect(inOrder(recent, old).map((i) => i.id)).toEqual(['old', 'new'])
    expect(inOrder(old, recent).map((i) => i.id)).toEqual(['old', 'new'])
  })

  it('keeps the given order when they were captured at the same time', () => {
    const [first, second] = [at('a', '2026-12-02T10:00:00Z'), at('b', '2026-12-02T10:00:00Z')]

    expect(inOrder(first, second).map((i) => i.id)).toEqual(['a', 'b'])
  })
})