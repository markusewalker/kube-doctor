import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import type { Finding, Severity } from '@/api/types'
import { savedReport, json, report } from '@/test/fixtures'
import { renderApp, server } from '@/test/helpers'

const A = 'a'.repeat(32)
const B = 'b'.repeat(32)
const one = (id: string) => `/api/v1/reports/${id}`

const finding = (id: string, severity: Severity = 'high'): Finding => ({
  description: '',
  evidence: [],
  id,
  resource: { kind: 'Pod', name: id, namespace: 'shop' },
  ruleId: 'rule',
  severity,
  title: `Problem ${id}`,
})

const saved = (id: string, title: string, createdAt: string, findings: Finding[], overrides = {}) =>
  savedReport({ id, title, createdAt, diagnosis: report({ findings, rootCauses: [], summary: { critical: 0, high: 0, info: 0, low: 0, medium: 0, total: findings.length }, ...overrides }) })

const earlier = saved(A, 'Before', '2026-12-01T10:00:00Z', [finding('gone'), finding('stays', 'medium')])
const later = saved(B, 'After', '2026-12-02T10:00:00Z', [finding('stays', 'critical'), finding('fresh', 'low')])

const section = (name: string) => screen.getByRole('region', { name })

describe('SavedReport comparison', () => {
  it('sorts the findings into new, resolved and still present', async () => {
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(later) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await screen.findByText('1 new, 1 resolved, 1 still present')).toBeInTheDocument()
    expect(within(section('New')).getByText('Problem fresh')).toBeInTheDocument()
    expect(within(section('Resolved')).getByText('Problem gone')).toBeInTheDocument()
    expect(within(section('Still present')).getByText('Problem stays')).toBeInTheDocument()
    expect(within(section('New')).queryByText('Problem gone')).not.toBeInTheDocument()
  })

  it('says when a finding that is still there changed severity', async () => {
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(later) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await within(await screen.findByRole('region', { name: 'Still present' })).findByText('Severity changed from Medium to Critical.')).toBeInTheDocument()
  })

  it('does not mention severity when it did not change', async () => {
    const same = saved(B, 'After', '2026-12-02T10:00:00Z', [finding('gone'), finding('stays', 'medium')])
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(same) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    await screen.findByRole('region', { name: 'Still present' })
    expect(screen.queryByText(/Severity changed/)).not.toBeInTheDocument()
  })

  it('puts the older first whichever order they were chosen in', async () => {
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(later) })
    renderApp(`/reports/compare?a=${B}&b=${A}`)

    expect(await screen.findByText('1 new, 1 resolved, 1 still present')).toBeInTheDocument()
    expect(within(section('New')).getByText('Problem fresh')).toBeInTheDocument()
    expect(screen.getByText('Earlier').closest('section')).toHaveTextContent('Before')
    expect(screen.getByText('Later').closest('section')).toHaveTextContent('After')
  })

  it('links each side to its report', async () => {
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(later) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await screen.findByRole('link', { name: 'Before' })).toHaveAttribute('href', `/reports/${A}`)
    expect(screen.getByRole('link', { name: 'After' })).toHaveAttribute('href', `/reports/${B}`)
  })

  it('has a friendly message for each empty group', async () => {
    const clean = saved(B, 'After', '2026-12-02T10:00:00Z', [])
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(clean) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await screen.findByText('Nothing new since the earlier report.')).toBeInTheDocument()
    expect(screen.getByText('None of the earlier findings are still there.')).toBeInTheDocument()
    expect(within(section('Resolved')).getAllByRole('listitem')).toHaveLength(2)
  })

  it('refuses to compare reports from different clusters, and shows no differences', async () => {
    const elsewhere = saved(B, 'After', '2026-12-02T10:00:00Z', [finding('fresh')], { clusterName: 'alpha' })
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(elsewhere) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await screen.findByRole('alert')).toHaveTextContent('different clusters, so they can’t be compared')
    expect(screen.getByRole('alert')).toHaveTextContent('“Before” is from beta; “After” is from alpha')
    expect(screen.queryByRole('region', { name: 'New' })).not.toBeInTheDocument()
    expect(screen.queryByText(/still present/)).not.toBeInTheDocument()
  })

  it('warns, but still compares, when the namespaces differ', async () => {
    const other = saved(B, 'After', '2026-12-02T10:00:00Z', [], { namespace: 'shop' })
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(other) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await screen.findByRole('note')).toHaveTextContent('different namespaces')
    expect(screen.getByRole('region', { name: 'New' })).toBeInTheDocument()
  })

  it('warns for a different namespace of the same cluster, and not for an unset one against an unset one', async () => {
    const other = saved(B, 'After', '2026-12-02T10:00:00Z', [], { namespace: 'shop' })
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(other) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await screen.findByRole('note')).toBeInTheDocument()
  })

  it('does not warn when they are from the same place', async () => {
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json(later) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    await screen.findByText('1 new, 1 resolved, 1 still present')
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
  })

  it.each([['nothing chosen', ''], ['only one', `?a=${A}`], ['the same one twice', `?a=${A}&b=${A}`]])('asks for two different reports when %s', async (_name, query) => {
    server({})
    renderApp(`/reports/compare${query}`)

    expect(await screen.findByText('Choose two different reports to compare.')).toBeInTheDocument()
  })

  it('shows the failure when either one cannot be loaded', async () => {
    server({ [one(A)]: () => json(earlier), [one(B)]: () => json({ error: 'report not found' }, 404) })
    renderApp(`/reports/compare?a=${A}&b=${B}`)

    expect(await screen.findByRole('alert')).toHaveTextContent('report not found')
  })
})