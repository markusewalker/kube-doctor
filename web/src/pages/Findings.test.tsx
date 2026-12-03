import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { contextList, savedReport, savedReportSummary, json, report } from '@/test/fixtures'
import { currentAddress, renderApp, sent, server } from '@/test/helpers'

const DIAGNOSE = '/api/v1/diagnose'

describe('Findings page', () => {
  it('shows the count, the severity breakdown, and both lists', async () => {
    server({ [DIAGNOSE]: () => json(report()) })
    renderApp('/findings')

    expect(await screen.findByText('3 findings')).toBeInTheDocument()

    const breakdown = screen.getByRole('list', { name: 'Findings by severity' })
    expect(within(breakdown).getAllByRole('listitem').map((li) => li.textContent)).toEqual(['1 critical', '1 high', '1 low'])

    expect(screen.getByRole('heading', { name: 'What is wrong' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Why / What to do' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Deployment has unavailable replicas' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '1. ImagePullFailure' })).toBeInTheDocument()
  })

  it('says "1 finding", not "1 findings"', async () => {
    const one = report({ findings: [report().findings[0]!], rootCauses: [], summary: { critical: 1, high: 0, info: 0, low: 0, medium: 0, total: 1 } })
    server({ [DIAGNOSE]: () => json(one) })
    renderApp('/findings')

    expect(await screen.findByText('1 finding')).toBeInTheDocument()
  })

  it('asks for everything by default, adding nothing to the request', async () => {
    const requested = server({ [DIAGNOSE]: () => json(report()) })
    renderApp('/findings')
    await screen.findByText('3 findings')

    expect(requested.filter((u) => u.startsWith(DIAGNOSE))).toEqual([DIAGNOSE])
    expect(requested).not.toContain('/api/v1/health') // the dashboard's data is not loaded here
  })

  it('reads context and filters from the address, in a fixed request order', async () => {
    const requested = server({ [`${DIAGNOSE}?context=alpha&namespace=shop&minSeverity=high`]: () => json(report()) })
    renderApp('/findings?minSeverity=high&namespace=shop&context=alpha')

    expect(await screen.findByText('3 findings')).toBeInTheDocument()
    expect(requested).toContain(`${DIAGNOSE}?context=alpha&namespace=shop&minSeverity=high`)
    expect(screen.getByLabelText('Severity')).toHaveValue('high')
    expect(screen.getByLabelText('Namespace')).toHaveValue('shop')
  })

  it('filters by severity, keeping it in the address and requesting only that', async () => {
    const requested = server({
      [DIAGNOSE]: () => json(report()),
      [`${DIAGNOSE}?minSeverity=high`]: () => json(report({ findings: report().findings.slice(0, 2), summary: { critical: 1, high: 1, info: 0, low: 0, medium: 0, total: 2 } })),
    })
    renderApp('/findings')
    await screen.findByText('3 findings')

    await userEvent.selectOptions(screen.getByLabelText('Severity'), 'high')

    expect(await screen.findByText('2 findings')).toBeInTheDocument()
    expect(currentAddress()).toBe('/findings?minSeverity=high')
    expect(requested).toContain(`${DIAGNOSE}?minSeverity=high`)

    await userEvent.selectOptions(screen.getByLabelText('Severity'), 'info')
    expect(currentAddress()).toBe('/findings') // back to the default: nothing left in the address
    expect(await screen.findByText('3 findings')).toBeInTheDocument()
  })

  it('filters by namespace', async () => {
    const requested = server({
      [DIAGNOSE]: () => json(report()),
      [`${DIAGNOSE}?namespace=shop`]: () => json(report({ findings: [report().findings[0]!], rootCauses: [], summary: { critical: 1, high: 0, info: 0, low: 0, medium: 0, total: 1 } })),
    })
    renderApp('/findings')
    await screen.findByText('3 findings')

    await userEvent.type(screen.getByLabelText('Namespace'), 'shop{Enter}')

    expect(await screen.findByText('1 finding')).toBeInTheDocument()
    expect(currentAddress()).toBe('/findings?namespace=shop')
    expect(requested).toContain(`${DIAGNOSE}?namespace=shop`)
  })

  it('combines filters with the selected context, and keeps the context when a filter changes', async () => {
    const requested = server({
      [`${DIAGNOSE}?context=alpha`]: () => json(report()),
      [`${DIAGNOSE}?context=alpha&minSeverity=critical`]: () => json(report()),
    })
    renderApp('/findings?context=alpha')
    await screen.findByText('3 findings')

    await userEvent.selectOptions(screen.getByLabelText('Severity'), 'critical')

    await waitFor(() => expect(requested).toContain(`${DIAGNOSE}?context=alpha&minSeverity=critical`))
    expect(currentAddress()).toBe('/findings?context=alpha&minSeverity=critical')
  })

  it('does not request an invalid namespace, and says why', async () => {
    const requested = server({ [DIAGNOSE]: () => json(report()) })
    renderApp('/findings')
    await screen.findByText('3 findings')

    await userEvent.type(screen.getByLabelText('Namespace'), 'Bad_NS{Enter}')

    expect(screen.getByText(/Not a valid namespace name/)).toBeInTheDocument()
    expect(requested.filter((u) => u.startsWith(DIAGNOSE))).toEqual([DIAGNOSE])
    expect(currentAddress()).toBe('/findings')
  })

  it('ignores an invalid namespace in the address instead of sending it', async () => {
    const requested = server({ [DIAGNOSE]: () => json(report()) })
    renderApp('/findings?namespace=Bad_NS')

    expect(await screen.findByText('3 findings')).toBeInTheDocument()
    expect(requested.filter((u) => u.startsWith(DIAGNOSE))).toEqual([DIAGNOSE])
    expect(screen.getByText(/Not a valid namespace name/)).toBeInTheDocument()
  })

  it('treats an unknown severity in the address as "all"', async () => {
    const requested = server({ [DIAGNOSE]: () => json(report()) })
    renderApp('/findings?minSeverity=urgent')

    expect(await screen.findByText('3 findings')).toBeInTheDocument()
    expect(requested.filter((u) => u.startsWith(DIAGNOSE))).toEqual([DIAGNOSE])
    expect(screen.getByLabelText('Severity')).toHaveValue('info')
  })
})

describe('Findings page states', () => {
  const none = report({ findings: [], rootCauses: [], summary: { critical: 0, high: 0, info: 0, low: 0, medium: 0, total: 0 } })

  it('says plainly when nothing is wrong', async () => {
    server({ [DIAGNOSE]: () => json(none) })
    renderApp('/findings')

    expect(await screen.findByText('No issues found.')).toBeInTheDocument()
    expect(screen.queryByText('What is wrong')).not.toBeInTheDocument()
  })

  it('says when nothing matches the filters, rather than claiming the cluster is fine', async () => {
    server({ [`${DIAGNOSE}?minSeverity=critical`]: () => json(none) })
    renderApp('/findings?minSeverity=critical')

    expect(await screen.findByText('No findings match these filters.')).toBeInTheDocument()
    expect(screen.queryByText('No issues found.')).not.toBeInTheDocument()
  })

  it('says so when findings have no identified cause', async () => {
    server({ [DIAGNOSE]: () => json(report({ rootCauses: [] })) })
    renderApp('/findings')

    expect(await screen.findByText('No probable cause could be identified for these findings.')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Deployment has unavailable replicas' })).toBeInTheDocument()
  })

  it('shows a loading state, announced to screen readers', () => {
    server({ [DIAGNOSE]: () => new Promise<Response>(() => {}) })
    renderApp('/findings')

    expect(screen.getByText('Loading findings')).toBeInTheDocument()
    expect(screen.queryByText('No issues found.')).not.toBeInTheDocument()
  })

  it('reports a failure with its reason and lets the user retry', async () => {
    let attempts = 0
    server({ [DIAGNOSE]: () => (++attempts === 1 ? json({ error: 'discovery timed out' }, 502) : json(report())) })
    renderApp('/findings')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('discovery timed out')

    await userEvent.click(within(alert).getByRole('button', { name: 'Retry' }))

    expect(await screen.findByText('3 findings')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('keeps the filters on screen while loading and after an error, so they can be changed', async () => {
    server({ [DIAGNOSE]: () => json({ error: 'boom' }, 500) })
    renderApp('/findings')

    await screen.findByRole('alert')
    expect(screen.getByLabelText('Severity')).toBeInTheDocument()
    expect(screen.getByLabelText('Namespace')).toBeInTheDocument()
  })
})

describe('Findings page with several contexts', () => {
  it('shows the other cluster\'s findings after switching, keeping the filters', async () => {
    const alphaReport = report({
      clusterName: 'alpha',
      findings: [report().findings[2]!],
      rootCauses: [],
      summary: { critical: 0, high: 0, info: 0, low: 1, medium: 0, total: 1 },
    })
    const requested = server({
      '/api/v1/contexts': () => json(contextList()),
      [`${DIAGNOSE}?minSeverity=low`]: () => json(report()),
      [`${DIAGNOSE}?context=alpha&minSeverity=low`]: () => json(alphaReport),
    })
    renderApp('/findings?minSeverity=low')
    await screen.findByText('3 findings')

    await userEvent.selectOptions(await screen.findByLabelText('Context'), 'alpha')

    expect(await screen.findByText('1 finding')).toBeInTheDocument()
    expect(requested).toContain(`${DIAGNOSE}?context=alpha&minSeverity=low`)
    expect(currentAddress()).toBe('/findings?minSeverity=low&context=alpha')
    expect(screen.getByLabelText('Severity')).toHaveValue('low')
  })
})

describe('Saving an report from the Findings page', () => {
  const REPORTS = '/api/v1/reports'
  const saved = { ...savedReport(), id: 'f'.repeat(32), title: 'Saved title' }

  it('is closed until asked for, and Cancel closes it without saving', async () => {
    server({ [DIAGNOSE]: () => json(report()) })
    renderApp('/findings')

    expect(screen.queryByRole('form', { name: 'Save report' })).not.toBeInTheDocument()

    await userEvent.click(await screen.findByRole('button', { name: 'Save report' }))
    expect(screen.getByRole('form', { name: 'Save report' })).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    expect(screen.queryByRole('form', { name: 'Save report' })).not.toBeInTheDocument()
    expect(sent().filter((r) => r.method === 'POST')).toEqual([])
  })

  it('asks the server to save the selected cluster and namespace, with the title and notes', async () => {
    server({
      [`${DIAGNOSE}?context=alpha&namespace=shop`]: () => json(report()),
      '/api/v1/contexts': () => json(contextList()),
      [`POST ${REPORTS}`]: () => json(saved, 201),
    })
    renderApp('/findings?context=alpha&namespace=shop')

    await userEvent.click(await screen.findByRole('button', { name: 'Save report' }))
    await userEvent.type(screen.getByLabelText('Title (optional)'), 'Saved title')
    await userEvent.type(screen.getByLabelText('Notes (optional)'), 'because')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    expect(await screen.findByText(/Saved “Saved title”\./)).toBeInTheDocument()
    expect(sent().filter((r) => r.method === 'POST')).toEqual([
      expect.objectContaining({ url: REPORTS, body: { context: 'alpha', namespace: 'shop', notes: 'because', title: 'Saved title' } }),
    ])
    expect(screen.getByRole('link', { name: 'Open it' })).toHaveAttribute('href', `/reports/${saved.id}`)
    expect(screen.queryByRole('form', { name: 'Save report' })).not.toBeInTheDocument()
  })

  it('leaves the cluster, namespace and title out when none were chosen, and ignores the severity filter', async () => {
    server({ [`${DIAGNOSE}?minSeverity=high`]: () => json(report()), [`POST ${REPORTS}`]: () => json(saved, 201) })
    renderApp('/findings?minSeverity=high')

    await userEvent.click(await screen.findByRole('button', { name: 'Save report' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await screen.findByText(/Saved “/)
    expect(sent().find((r) => r.method === 'POST')?.body).toEqual({ notes: '', title: '' })
  })

  it('keeps the form and shows the reason when saving fails', async () => {
    server({ [DIAGNOSE]: () => json(report()), [`POST ${REPORTS}`]: () => json({ error: 'cross-origin requests are not allowed' }, 403) })
    renderApp('/findings')

    await userEvent.click(await screen.findByRole('button', { name: 'Save report' }))
    await userEvent.type(screen.getByLabelText('Notes (optional)'), 'keep me')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('cross-origin requests are not allowed')
    expect(screen.getByLabelText('Notes (optional)')).toHaveValue('keep me')
  })

  it('refreshes the list so the new report is there', async () => {
    let created = false
    server({
      [DIAGNOSE]: () => json(report()),
      [REPORTS]: () => json(created ? [savedReportSummary({ id: saved.id, title: 'Saved title' })] : []),
      [`POST ${REPORTS}`]: () => {
        created = true

        return json(saved, 201)
      },
    })
    renderApp('/findings')

    await userEvent.click(await screen.findByRole('button', { name: 'Save report' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await userEvent.click(await screen.findByRole('link', { name: 'Open it' }))
    await userEvent.click(await screen.findByRole('link', { name: '← All reports' }))

    expect(await screen.findByRole('link', { name: 'Saved title' })).toBeInTheDocument()
  })

  it('starts empty the next time, and without the last error', async () => {
    let fail = false
    server({ [DIAGNOSE]: () => json(report()), [`POST ${REPORTS}`]: () => (fail ? json({ error: 'boom' }, 500) : json(saved, 201)) })
    renderApp('/findings')

    await userEvent.click(await screen.findByRole('button', { name: 'Save report' }))
    await userEvent.type(screen.getByLabelText('Title (optional)'), 'first')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await screen.findByText(/Saved “/)

    await userEvent.click(screen.getByRole('button', { name: 'Save report' }))
    expect(screen.getByLabelText('Title (optional)')).toHaveValue('')

    fail = true
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))
    await screen.findByRole('alert')
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save report' }))

    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})