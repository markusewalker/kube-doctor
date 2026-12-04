import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { savedReportSummary, json } from '@/test/fixtures'
import { currentAddress, renderApp, sent, server } from '@/test/helpers'

const LIST = '/api/v1/reports'
const newer = savedReportSummary({ id: 'b'.repeat(32), title: 'After the upgrade', namespace: 'shop', createdAt: '2026-12-03T10:00:00Z', findings: { critical: 0, high: 0, info: 0, low: 0, medium: 0, total: 0 } })
const older = savedReportSummary()

describe('Reports page', () => {
  it('lists each report with its cluster, namespace, time and findings', async () => {
    server({ [LIST]: () => json([newer, older]) })
    renderApp('/reports')

    const list = await screen.findByRole('list', { name: 'Saved reports' })
    const [first, second] = within(list).getAllByRole('listitem')

    expect(within(first!).getByRole('link', { name: 'After the upgrade' })).toHaveAttribute('href', `/reports/${'b'.repeat(32)}`)
    expect(first).toHaveTextContent('beta · namespace shop')
    expect(first).toHaveTextContent('No findings.')

    expect(second).toHaveTextContent('Before the upgrade')
    expect(within(second!).getByRole('list', { name: 'Findings by severity' }).textContent).toBe('1 critical1 high1 low')
  })

  it('says how to save one when there are none', async () => {
    server({ [LIST]: () => json([]) })
    renderApp('/reports')

    expect(await screen.findByText('No saved reports yet.')).toBeInTheDocument()
    expect(within(screen.getByRole('main')).getByRole('link', { name: 'Findings' })).toHaveAttribute('href', '/findings')
    expect(screen.queryByRole('list', { name: 'Saved reports' })).not.toBeInTheDocument()
  })

  it('shows the error and retries', async () => {
    let fail = true
    server({ [LIST]: () => (fail ? json({ error: 'could not access report storage' }, 500) : json([older])) })
    renderApp('/reports')

    expect(await screen.findByRole('alert')).toHaveTextContent('could not access report storage')

    fail = false
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))

    expect(await screen.findByRole('link', { name: 'Before the upgrade' })).toBeInTheDocument()
  })

  it('compares exactly two: the button waits for two and rejects a third', async () => {
    const third = savedReportSummary({ id: 'c'.repeat(32), title: 'Third' })
    server({ [LIST]: () => json([newer, older, third]) })
    renderApp('/reports')

    await screen.findByRole('list', { name: 'Saved reports' })
    const compare = screen.getByRole('button', { name: /Compare selected/ })
    const box = (title: string) => screen.getByRole('checkbox', { name: `Select ${title}` })

    expect(compare).toBeDisabled()

    await userEvent.click(box('After the upgrade'))
    expect(compare).toBeDisabled()
    expect(compare).toHaveTextContent('(1/2)')

    await userEvent.click(box('Before the upgrade'))
    expect(compare).toBeEnabled()

    await userEvent.click(box('Third'))
    expect(compare).toBeDisabled()

    await userEvent.click(box('Third'))
    expect(compare).toBeEnabled()
  })

  it('opens the comparison of the two chosen', async () => {
    server({ [LIST]: () => json([newer, older]), [`${LIST}/${'a'.repeat(32)}`]: () => json({}, 404), [`${LIST}/${'b'.repeat(32)}`]: () => json({}, 404) })
    renderApp('/reports')

    await userEvent.click(await screen.findByRole('checkbox', { name: 'Select Before the upgrade' }))
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select After the upgrade' }))
    await userEvent.click(screen.getByRole('button', { name: /Compare selected/ }))

    await waitFor(() => expect(currentAddress()).toBe(`/reports/compare?a=${'a'.repeat(32)}&b=${'b'.repeat(32)}`))
  })

  it('only lets reports of the same cluster be compared', async () => {
    const elsewhere = savedReportSummary({ id: 'd'.repeat(32), title: 'Other cluster', clusterName: 'alpha' })
    server({ [LIST]: () => json([newer, older, elsewhere]) })
    renderApp('/reports')

    const box = async (title: string) => screen.findByRole('checkbox', { name: `Select ${title}` })

    await userEvent.click(await box('Before the upgrade'))
    await userEvent.click(await box('Other cluster'))

    expect(screen.getByText(/Different clusters cannot compare/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Compare selected/ })).toBeDisabled()

    await userEvent.click(await box('Other cluster'))
    expect(screen.queryByText(/Different clusters cannot compare/)).not.toBeInTheDocument()
  })

  it('deletes several selected reports at once after confirming', async () => {
    let listed = [newer, older]
    const gone: string[] = []
    server({
      [LIST]: () => json(listed),
      [`DELETE ${LIST}/${'a'.repeat(32)}`]: () => { gone.push('a'); listed = listed.filter((r) => r.id !== 'a'.repeat(32)); return new Response(null, { status: 204 }) },
      [`DELETE ${LIST}/${'b'.repeat(32)}`]: () => { gone.push('b'); listed = listed.filter((r) => r.id !== 'b'.repeat(32)); return new Response(null, { status: 204 }) },
    })
    renderApp('/reports')

    const del = await screen.findByRole('button', { name: /Delete selected/ })
    expect(del).toBeDisabled()
    await userEvent.click(await screen.findByRole('checkbox', { name: 'Select Before the upgrade' }))
    await userEvent.click(screen.getByRole('checkbox', { name: 'Select After the upgrade' }))
    await userEvent.click(del)
    await userEvent.click(within(screen.getByRole('alertdialog', { name: 'Delete 2 reports?' })).getByRole('button', { name: 'Delete reports' }))

    await waitFor(() => expect(gone.sort()).toEqual(['a', 'b']))
    expect(await screen.findByText('No saved reports yet.')).toBeInTheDocument()
  })

  it('has its own tab, marked when open', async () => {
    server({ [LIST]: () => json([]) })
    renderApp('/reports')

    expect(await screen.findByRole('link', { name: 'Reports' })).toHaveAttribute('aria-current', 'page')
  })

  describe('deleting from the list', () => {
    const one = (id: string) => `${LIST}/${id}`

    it('asks first, and does nothing when cancelled', async () => {
      server({ [LIST]: () => json([newer, older]) })
      renderApp('/reports')

      await userEvent.click(await screen.findByRole('button', { name: 'Delete Before the upgrade' }))
      expect(screen.getByRole('alertdialog', { name: 'Delete Before the upgrade?' })).toHaveTextContent('This cannot be undone.')

      await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))

      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
      expect(sent().filter((r) => r.method === 'DELETE')).toEqual([])
      expect(screen.getByRole('button', { name: 'Delete Before the upgrade' })).toBeInTheDocument()
    })

    it('deletes only that one and the list updates', async () => {
      let deleted = false
      server({
        [LIST]: () => json(deleted ? [newer] : [newer, older]),
        [`DELETE ${one(older.id)}`]: () => {
          deleted = true

          return new Response(null, { status: 204 })
        },
      })
      renderApp('/reports')

      await userEvent.click(await screen.findByRole('button', { name: 'Delete Before the upgrade' }))
      await userEvent.click(screen.getByRole('button', { name: 'Delete report' }))

      await waitFor(() => expect(screen.queryByRole('link', { name: 'Before the upgrade' })).not.toBeInTheDocument())
      expect(screen.getByRole('link', { name: 'After the upgrade' })).toBeInTheDocument()
      expect(sent().filter((r) => r.method === 'DELETE').map((r) => r.url)).toEqual([one(older.id)])
    })

    it('stops counting a deleted report as chosen for comparing', async () => {
      let deleted = false
      server({
        [LIST]: () => json(deleted ? [newer] : [newer, older]),
        [`DELETE ${one(older.id)}`]: () => {
          deleted = true

          return new Response(null, { status: 204 })
        },
      })
      renderApp('/reports')

      await userEvent.click(await screen.findByRole('checkbox', { name: 'Select Before the upgrade' }))
      expect(screen.getByRole('button', { name: /Compare selected/ })).toHaveTextContent('(1/2)')

      await userEvent.click(screen.getByRole('button', { name: 'Delete Before the upgrade' }))
      await userEvent.click(screen.getByRole('button', { name: 'Delete report' }))

      await waitFor(() => expect(screen.getByRole('button', { name: /Compare selected/ })).not.toHaveTextContent('(1/2)'))
    })

    it('stays and says why when the delete fails', async () => {
      server({ [LIST]: () => json([older]), [`DELETE ${one(older.id)}`]: () => json({ error: 'could not access report storage' }, 500) })
      renderApp('/reports')

      await userEvent.click(await screen.findByRole('button', { name: 'Delete Before the upgrade' }))
      await userEvent.click(screen.getByRole('button', { name: 'Delete report' }))

      expect(await screen.findByRole('alert')).toHaveTextContent('could not access report storage')
      expect(screen.getByRole('link', { name: 'Before the upgrade' })).toBeInTheDocument()
    })
  })
})