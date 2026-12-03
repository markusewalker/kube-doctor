import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { savedReport, savedReportSummary, json } from '@/test/fixtures'
import { currentAddress, renderApp, sent, server } from '@/test/helpers'

const ID = 'a'.repeat(32)
const ONE = `/api/v1/reports/${ID}`
const LIST = '/api/v1/reports'

describe('SavedReport detail', () => {
  it('shows the title, where and when it was captured, the notes and the saved report', async () => {
    server({ [ONE]: () => json(savedReport({ diagnosis: { ...savedReport().diagnosis, namespace: 'shop' } })) })
    renderApp(`/reports/${ID}`)

    expect(await screen.findByRole('heading', { name: 'Before the upgrade' })).toBeInTheDocument()
    expect(screen.getByText(/beta · namespace shop · captured/)).toBeInTheDocument()
    expect(screen.getByText(/Seen by on-call\./)).toHaveTextContent('Waiting on the registry team.')
    expect(screen.getByRole('heading', { name: 'Deployment has unavailable replicas' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '1. ImagePullFailure' })).toBeInTheDocument()
  })

  it('says so when there are no notes', async () => {
    server({ [ONE]: () => json(savedReport({ notes: '' })) })
    renderApp(`/reports/${ID}`)

    expect(await screen.findByText('No notes.')).toBeInTheDocument()
  })

  it('says when the report no longer exists, rather than showing a retry', async () => {
    server({ [ONE]: () => json({ error: 'report not found' }, 404) })
    renderApp(`/reports/${ID}`)

    expect(await screen.findByText('This report no longer exists.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: '← All reports' })).toHaveAttribute('href', '/reports')
  })

  it('shows other failures with a retry', async () => {
    server({ [ONE]: () => json({ error: 'could not access report storage' }, 500) })
    renderApp(`/reports/${ID}`)

    expect(await screen.findByRole('alert')).toHaveTextContent('could not access report storage')
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })

  describe('editing', () => {
    it('sends only what changed, then shows it', async () => {
      server({ [ONE]: () => json(savedReport()), [`PATCH ${ONE}`]: () => json(savedReport({ title: 'Renamed' })) })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Edit details' }))
      const title = screen.getByLabelText('Title')
      await userEvent.clear(title)
      await userEvent.type(title, 'Renamed')
      await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))

      expect(await screen.findByRole('heading', { name: 'Renamed' })).toBeInTheDocument()
      expect(sent().filter((r) => r.method === 'PATCH')).toEqual([expect.objectContaining({ body: { title: 'Renamed' }, url: ONE })])
      expect(screen.queryByRole('form', { name: 'Edit report' })).not.toBeInTheDocument()
    })

    it('can clear the notes', async () => {
      server({ [ONE]: () => json(savedReport()), [`PATCH ${ONE}`]: () => json(savedReport({ notes: '' })) })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Edit details' }))
      await userEvent.clear(screen.getByLabelText('Notes'))
      await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))

      expect(await screen.findByText('No notes.')).toBeInTheDocument()
      expect(sent().find((r) => r.method === 'PATCH')?.body).toEqual({ notes: '' })
    })

    it('sends nothing when nothing changed', async () => {
      server({ [ONE]: () => json(savedReport()) })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Edit details' }))
      await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))

      expect(screen.queryByRole('form', { name: 'Edit report' })).not.toBeInTheDocument()
      expect(sent().filter((r) => r.method === 'PATCH')).toEqual([])
    })

    it("keeps the form open and shows the server's reason when it is refused", async () => {
      server({ [ONE]: () => json(savedReport()), [`PATCH ${ONE}`]: () => json({ error: 'invalid report: a title is required' }, 400) })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Edit details' }))
      await userEvent.clear(screen.getByLabelText('Title'))
      await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))

      expect(await screen.findByRole('alert')).toHaveTextContent('a title is required')
      expect(screen.getByRole('form', { name: 'Edit report' })).toBeInTheDocument()
    })

    it('cancels without sending anything', async () => {
      server({ [ONE]: () => json(savedReport()) })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Edit details' }))
      await userEvent.type(screen.getByLabelText('Title'), ' changed')
      await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))

      expect(screen.getByRole('heading', { name: 'Before the upgrade' })).toBeInTheDocument()
      expect(sent().filter((r) => r.method === 'PATCH')).toEqual([])
    })
  })

  describe('deleting', () => {
    it('asks first, and does nothing when cancelled', async () => {
      server({ [ONE]: () => json(savedReport()) })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
      expect(screen.getByRole('alertdialog', { name: 'Delete this report?' })).toHaveTextContent('Delete “Before the upgrade”? This cannot be undone.')

      await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))

      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
      expect(sent().filter((r) => r.method === 'DELETE')).toEqual([])
    })

    it('deletes and returns to a list that no longer has it', async () => {
      let deleted = false
      server({
        [ONE]: () => json(savedReport()),
        [LIST]: () => json(deleted ? [] : [savedReportSummary()]),
        [`DELETE ${ONE}`]: () => {
          deleted = true

          return new Response(null, { status: 204 })
        },
      })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
      await userEvent.click(screen.getByRole('button', { name: 'Delete report' }))

      expect(await screen.findByText('No saved reports yet.')).toBeInTheDocument()
      expect(currentAddress()).toBe('/reports')
      expect(sent().filter((r) => r.method === 'DELETE')).toHaveLength(1)
    })

    it('stays and says why when the delete fails', async () => {
      server({ [ONE]: () => json(savedReport()), [`DELETE ${ONE}`]: () => json({ error: 'could not access report storage' }, 500) })
      renderApp(`/reports/${ID}`)

      await userEvent.click(await screen.findByRole('button', { name: 'Delete' }))
      await userEvent.click(screen.getByRole('button', { name: 'Delete report' }))

      expect(await screen.findByRole('alert')).toHaveTextContent('could not access report storage')
      await waitFor(() => expect(currentAddress()).toBe(`/reports/${ID}`))
    })
  })
})